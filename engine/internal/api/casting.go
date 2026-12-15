// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

// Stremio Turbo owns this file: it began as upstream's DLNA proxy for core and
// was rewritten (846 of its 913 lines; docs/roadmap/review-2026-12, part 13),
// so an upstream change to casting.go is merged by hand, not taken. Finding
// TVs is casting_discovery.go; the session, its lane and the format ladder
// are casting_session.go and casting_ladder.go.
//
// Package api — DLNA/UPnP casting device discovery and AVTransport control.
//
// GET /casting         → discover UPnP MediaRenderers, return
//
//	JSON array [{id, name, type, model, location}] (may be empty)
//
// GET /casting/:id     → single device by UDN/USN id (404 if unknown)
// GET|POST /casting/:id/player[/:cmd] → AVTransport:1 control
//
// Discovery: Uses goupnp to search for urn:schemas-upnp-org:device:MediaRenderer:1
// devices on the LAN. Only devices that expose an AVTransport:1 service are
// listed. Results are cached for 30 seconds; /casting triggers discovery only
// on a cache miss so cache hits never block.
//
// Player control (UPnP AVTransport:1 via goupnp):
//
//	Command → AVTransport action
//	  load / setUrl → SetAVTransportURI(CurrentURI, DIDL-Lite meta) then Play,
//	                   then Seek(REL_TIME) if the body's "time" (ms) > 0
//	  play          → Play(Speed=1)
//	  pause         → Pause
//	  stop          → Stop (core sends this as {"source": null})
//	  seek          → Seek(Unit=REL_TIME, Target=HH:MM:SS from "time" param)
//	  subtitles     → reload at the current position with the new subtitles
//	                   (AVTransport:1 has no action to change them in place)
//	  status        → GetPositionInfo + GetTransportInfo → {state, trackDuration, relTime, trackURI}
//
// Command resolution: (1) path suffix /casting/:id/player/:cmd, (2) ?command=,
// (3) inferred from param presence (source→load, null source→stop,
// subtitlesSrc/subtitlesDelay→subtitles, stop→stop, etc.).
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/cast/googlecast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/media"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// CastingDevice is one UPnP MediaRenderer discovered on the LAN.
// casting holds what a cast needs beyond the device: the LAN gateway the TV
// fetches from (the API stays on loopback) and one token per device, so
// stopping or switching TVs never cuts another TV's stream.
type casting struct {
	gateway *cast.Gateway
	mu      sync.Mutex
	tokens  map[string]string   // device id → gateway token
	loads   map[string]castLoad // device id → what it plays

	googleCast map[string]*googlecast.Session // device id → its Cast session
	lgKeys     *cast.LGKeys                   // LG TVs' pairing keys
	lg         map[string]string              // LG TV host → name
	sinks      map[string][]string            // device id → its Sink list (format ladder)
	sinkFailed map[string]time.Time           // device id → when asking for it last failed

	// lanes serialize what changes what a TV plays (load, the ladder's next
	// format, retry, stop), one TV at a time: a stale poll can't load an
	// older format over a newer load (review M2).
	lanes map[string]*sync.Mutex

	sessions castSessions      // the cast in progress (casting_session.go)
	events   *castEvents       // the session's TV's UPnP events (casting_events.go)
	hls      map[string]string // device id → the HLS conversion its cast plays
}

func (c *casting) addLG(host, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.lg[host]; !ok || name != "LG TV" {
		c.lg[host] = name
	}
}

func (c *casting) lgTVs() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.lg)
}

func (c *casting) loaded(deviceID string, l castLoad) {
	c.mu.Lock()
	c.loads[deviceID] = l
	c.mu.Unlock()
}

func (c *casting) lastLoad(deviceID string) (castLoad, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.loads[deviceID]
	return l, ok
}

// lookFFmpeg finds the ffmpeg format variants run (tests: none).
var lookFFmpeg = exec.LookPath

// castID is this install's own id (made once, kept in the app's data folder):
// the media server announces it, so a TV keeps the same server across restarts
// and two phones on one network stay two servers. Empty: a random id per run.
func castID(appPath string) string {
	if appPath == "" {
		return ""
	}
	p := filepath.Join(appPath, "cast-id")
	if b, err := os.ReadFile(p); err == nil && len(b) >= 16 {
		return string(b)
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	id := hex.EncodeToString(b)
	if err := os.WriteFile(p, []byte(id), 0o600); err != nil {
		return ""
	}
	return id
}

func newCasting(inner http.Handler, cfg types.Config) *casting {
	c := &casting{gateway: cast.NewGateway(inner, cfg.SelfURL, cfg.CastPort), tokens: map[string]string{}, loads: map[string]castLoad{}, googleCast: map[string]*googlecast.Session{},
		lgKeys: cast.NewLGKeys(filepath.Join(cfg.AppPath, "lg-keys.json")), lg: map[string]string{}, sinks: map[string][]string{}, hls: map[string]string{}}
	c.gateway.SetMediaSeed(castID(cfg.AppPath))
	c.events = newCastEvents(c.gateway, func(id string) string {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.tokens[id]
	})
	// Every request a TV makes, into the cast report (GET /cast/report).
	c.gateway.Observe(c.sessions.trace.request)
	// Format variants need ffmpeg (the PC's, or the one the Android app
	// puts on PATH); finding its H.264 encoder runs a test encode, so it
	// happens off the start path.
	if p, err := lookFFmpeg("ffmpeg"); err == nil {
		c.gateway.UseFFmpeg(p, "")
		go func() {
			enc := cast.ProbeH264(p)
			c.gateway.UseFFmpeg(p, enc)
			tm := media.TonemapAvailable(cfg.CastTonemap)
			c.gateway.UseTonemap(tm)
			logging.For("casting").Info("ffmpeg for TV-friendly copies", "path", p, "h264", enc, "tonemap", tm)
		}()
	}
	return c
}

// A cast keeps the engine running (state keepAlive "cast") while a TV used
// the gateway within castTail, or within castIdle while a cast is loaded (a
// paused TV fetches nothing for a while).
const castTail, castIdle = 2 * time.Minute, time.Hour

func (c *casting) busy() bool {
	if c.gateway.UsedWithin(castTail) {
		return true
	}
	c.mu.Lock()
	loaded := false
	for _, l := range c.loads {
		loaded = loaded || l.source != ""
	}
	c.mu.Unlock()
	return loaded && c.gateway.UsedWithin(castIdle)
}

// endedOnTV revokes the device's token once its session id ended on the TV
// (the end, its remote, a failure): unless a newer cast took the device,
// checked in its lane.
func (c *casting) endedOnTV(deviceID string, id int) {
	lane := c.lane(deviceID)
	lane.Lock()
	defer lane.Unlock()
	c.sessions.mu.Lock()
	newer := c.sessions.cur != nil && c.sessions.cur.ID != id
	c.sessions.mu.Unlock()
	if !newer {
		c.revoke(deviceID)
	}
}

// lane is device's command lane (casting.lanes).
func (c *casting) lane(deviceID string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lanes == nil {
		c.lanes = map[string]*sync.Mutex{}
	}
	l, ok := c.lanes[deviceID]
	if !ok {
		l = &sync.Mutex{}
		c.lanes[deviceID] = l
	}
	return l
}

// revoke ends device's gateway token: what its casts published stops
// answering on the LAN; its next cast gets a fresh token.
func (c *casting) revoke(deviceID string) {
	c.mu.Lock()
	tok := c.tokens[deviceID]
	delete(c.tokens, deviceID)
	c.mu.Unlock()
	if tok != "" {
		c.gateway.Revoke(tok)
	}
}

// publish returns the URL device can fetch for an engine URL (remote URLs
// pass through). A Samsung subtitle sidecar in ?subtitles= is published too.
func (c *casting) publish(deviceID, raw string) (string, error) {
	c.mu.Lock()
	tok := c.gateway.Renew(c.tokens[deviceID])
	c.tokens[deviceID] = tok
	c.mu.Unlock()
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if q := u.Query(); q.Get("subtitles") != "" {
		subs, err := c.gateway.Publish(q.Get("subtitles"), tok)
		if err != nil {
			return "", err
		}
		q.Set("subtitles", subs)
		u.RawQuery = q.Encode()
	}
	return c.gateway.Publish(u.String(), tok)
}

// handleCasting dispatches /casting, /casting/:id, /casting/:id/player[/:cmd].
func (s *server) handleCasting(w http.ResponseWriter, r *http.Request, seg []string) {
	// DLNA is opt-in (RIVULET_ENABLE_DLNA). When disabled, advertise no devices
	// so clients show nothing castable, and 404 any device/control sub-route — no
	// SSDP discovery runs in this mode.
	if !s.cfg.EnableDLNA {
		if len(seg) == 1 {
			writeJSON(w, http.StatusOK, []CastingDevice{})
		} else {
			http.NotFound(w, r)
		}
		return
	}
	switch {
	case len(seg) == 1:
		// GET /casting — the devices found so far (POST /cast/search looks again).
		devices := s.castDevices()
		writeJSON(w, http.StatusOK, devices)

	case len(seg) == 2:
		// GET /casting/:id — single device details.
		devID := seg[1]
		devices := s.castDevices()
		var found *CastingDevice
		for i := range devices {
			if devices[i].ID == devID {
				found = &devices[i]
				break
			}
		}
		if found == nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, found)

	case len(seg) >= 3 && seg[2] == "player":
		// GET|POST /casting/:id/player[/:cmd] — AVTransport control.
		s.handlePlayerControl(w, r, seg)

	default:
		http.NotFound(w, r)
	}
}

// handlePlayerControl implements GET|POST /casting/:id/player[/:cmd].
//
// Command dispatch via goupnp AVTransport:1 client. The command may come from:
//   - Path suffix:    /casting/:id/player/play
//   - Query param:    ?command=play
//   - Param inference: ?source=… → load (null → stop), ?stop=1 → stop, ?paused=true → pause, ?time=N → seek
//
// All AVTransport calls time out after 5 s.
func (s *server) handlePlayerControl(w http.ResponseWriter, r *http.Request, seg []string) {
	dev := s.castDevice(seg[1])
	if dev == nil {
		castFail(w, http.StatusNotFound, codeDeviceGone, fmt.Sprintf("device %q not found", seg[1]))
		return
	}
	params := castingParams(r)
	cmd := castingCommand(seg, params)
	rec := &castOutcome{ResponseWriter: w}
	started := time.Now()
	if cmd == "load" || cmd == "seturl" || cmd == "stop" {
		lane := s.cast.lane(dev.ID)
		lane.Lock()
		defer lane.Unlock()
	}
	if cmd == "load" || cmd == "seturl" {
		// The cast it replaces stops following the TV now, not once this
		// load is done: its poll would read this load's STOPPED as its own.
		s.cast.sessions.supersede()
		// A new attempt: the cast report starts here (casting_trace.go).
		s.cast.sessions.trace.begin("cast", "device", dev.Name, "model", dev.Model, "kind", dev.Kind, "title", castTitle(params))
		dev = s.castLoadOnce(rec, dev, cmd, params)
	} else {
		s.playerCommand(rec, dev, cmd, params)
	}
	rec.log(dev, cmd, r.Method, time.Since(started))
	s.cast.commanded(s, dev, cmd, params, rec.status, rec.body.String())
}

// castDevice is the listed device with this id (nil: not listed now).
func (s *server) castDevice(id string) *CastingDevice {
	devices := s.castDevices()
	for i := range devices {
		if devices[i].ID == id {
			return &devices[i]
		}
	}
	return nil
}

// playerCommand runs one command on a device, whoever asked: core, the UI,
// or the session's own status poll (casting_session.go).
func (s *server) playerCommand(w http.ResponseWriter, dev *CastingDevice, cmd string, params url.Values) {
	switch dev.Kind {
	case lgType:
		s.handleLG(w, dev, cmd, params)
		return
	case browserType:
		s.handleBrowser(w, dev, cmd, params)
		return
	case googleCastType:
		s.handleGoogleCast(w, dev, cmd, params)
		return
	}

	// Retrieve the AVTransport client built during discovery.
	devicesMu.RLock()
	client := deviceClients[dev.ID]
	devicesMu.RUnlock()

	if client == nil {
		castFail(w, http.StatusServiceUnavailable, codeDeviceGone, "device has no AVTransport service; either not a MediaRenderer or description XML unavailable")
		return
	}

	switch cmd {
	case "load", "seturl":
		s.castingLoad(w, client, dev, params)
	case "play":
		s.castingPlay(w, client, dev)
	case "pause":
		s.castingPause(w, client, dev)
	case "stop":
		s.castingStop(w, client, dev)
	case "seek":
		s.castingSeek(w, client, dev, params)
	case "subtitles":
		s.castingSubtitles(w, client, dev, params)
	case "volume", "mute":
		s.castingVolume(w, dev, cmd, params) // casting_volume.go
	case "status":
		s.castingStatus(w, client, dev)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": fmt.Sprintf("unknown command %q; valid: load, setUrl, play, pause, stop, seek, subtitles, volume, mute, status", cmd),
		})
	}
}

// castingParams returns consolidated query/form/JSON params for a casting request.
//
// GET → query string. POST → x-www-form-urlencoded form, OR — when the request
// carries Content-Type: application/json (as stremio-core does for
// /casting/{id}/player with {"source","time"}) — the decoded JSON body merged
// onto any query params. Numbers are preserved verbatim via UseNumber so a u64
// `time` is never mangled into float/scientific notation.
func castingParams(r *http.Request) url.Values {
	if r.Method != http.MethodPost {
		return r.URL.Query()
	}
	if ct := r.Header.Get("Content-Type"); strings.Contains(strings.ToLower(ct), "application/json") {
		params := url.Values{}
		for k, vs := range r.URL.Query() {
			params[k] = append(params[k], vs...)
		}
		var obj map[string]any
		dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		dec.UseNumber()
		if err := dec.Decode(&obj); err == nil {
			for k, v := range obj {
				switch val := v.(type) {
				case string:
					params.Set(k, val)
				case json.Number:
					params.Set(k, val.String())
				case bool:
					params.Set(k, strconv.FormatBool(val))
				case nil:
					// Explicit JSON null (core sends Stop as {"source":null}
					// and a cleared subtitlesSrc as {"subtitlesSrc":null,…};
					// see casting.rs:288 and msg/action.rs CastingSubtitles).
					// Record presence with an empty-but-non-nil slice:
					// params.Get can't distinguish "explicit null" from
					// "absent", so isJSONNull checks the map directly.
					params[k] = []string{}
				}
			}
		}
		return params
	}
	_ = r.ParseForm()
	return r.Form
}

// isJSONNull reports whether key was present in the JSON body with an
// explicit null value, as recorded by castingParams. url.Values.Get cannot
// distinguish "explicit null" from "absent" or "empty string", so this
// checks the underlying map for a present-but-zero-length slice.
func isJSONNull(params url.Values, key string) bool {
	vs, ok := params[key]
	return ok && len(vs) == 0
}

// castingCommand resolves the player command from the path suffix or params.
func castingCommand(seg []string, params url.Values) string {
	// RESTful suffix: /casting/:id/player/:cmd
	if len(seg) >= 4 && seg[3] != "" {
		return strings.ToLower(seg[3])
	}
	// Explicit command= param.
	if c := params.Get("command"); c != "" {
		return strings.ToLower(c)
	}
	// Core sends Stop as the bare {"source": null} (casting.rs cast_request);
	// without this check it falls through to "status" instead (COMPAT-2).
	if isJSONNull(params, "source") {
		return "stop"
	}
	// Infer from param presence (mirrors reference PlayerParams semantics).
	if params.Get("source") != "" {
		return "load"
	}
	// Core sends subtitle updates as the bare CastingSubtitles object
	// ({"subtitlesSrc":…,"subtitlesDelay":…}, msg/action.rs), with no
	// source/command/stop/paused/time field of its own.
	if _, ok := params["subtitlesSrc"]; ok {
		return "subtitles"
	}
	if _, ok := params["subtitlesDelay"]; ok {
		return "subtitles"
	}
	if params.Get("stop") != "" {
		return "stop"
	}
	if strings.EqualFold(params.Get("paused"), "true") {
		return "pause"
	}
	if params.Get("time") != "" {
		return "seek"
	}
	return "status"
}

// handleCast serves "Can't find your TV?":
//
//	GET /cast/probe?host=<ip>  what a TV at a private address answers; a DLNA
//	                           TV joins the /casting list
//	GET /cast/network          this device's LAN address and how many devices
//	                           answer an SSDP search (0: the Wi-Fi isolates them)
func (s *server) handleCast(w http.ResponseWriter, r *http.Request, seg []string) {
	if len(seg) == 2 && seg[1] == "browser" {
		s.handleBrowserArm(w, r)
		return
	}
	if len(seg) == 2 && seg[1] == "mediaserver" {
		s.handleMediaServer(w, r)
		return
	}
	if len(seg) == 2 && seg[1] == "retry" {
		s.handleCastRetry(w, r)
		return
	}
	if len(seg) == 2 && seg[1] == "report" && r.Method == http.MethodGet {
		s.handleCastReport(w)
		return
	}
	if len(seg) == 2 && seg[1] == "search" && r.Method == http.MethodPost {
		// A discovery round now (the cast sheet is open); the result comes
		// through the state document's cast.devices.
		startDiscovery()
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if r.Method != http.MethodGet || len(seg) != 2 {
		http.NotFound(w, r)
		return
	}
	switch seg[1] {
	case "probe":
		host := strings.TrimSpace(r.URL.Query().Get("host"))
		ip := net.ParseIP(host)
		if !cast.PrivateHost(ip) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "not a local network address", "code": types.CastErrBadHost})
			return
		}
		host = ip.String()
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		var (
			open map[string]bool
			loc  *url.URL
			wg   sync.WaitGroup
		)
		wg.Add(2)
		go func() { defer wg.Done(); open = cast.OpenServices(ctx, host, cast.Services) }()
		go func() { defer wg.Done(); loc, _ = cast.SSDPLocation(ctx, host, 0) }()
		wg.Wait()
		out := map[string]any{"host": host, "services": open, "dlna": nil}
		if open["lg"] {
			s.cast.addLG(host, "LG TV") // listed as "via its browser"
		}
		if s.cfg.EnableDLNA {
			locs := []*url.URL{}
			if loc != nil {
				locs = append(locs, loc)
			}
			for _, k := range cast.KnownDescriptions {
				if u, err := url.Parse(fmt.Sprintf(k, host)); err == nil {
					locs = append(locs, u)
				}
			}
			for _, loc := range locs {
				dctx, dcancel := context.WithTimeout(r.Context(), 2*time.Second)
				root, err := goupnp.DeviceByURLCtx(dctx, loc)
				dcancel()
				if err != nil {
					continue
				}
				if dev, _, ok := renderer(root, loc, ""); ok {
					addManual(loc)
					out["dlna"] = dev
					break
				}
			}
		}
		writeJSON(w, http.StatusOK, out)
	case "network":
		out := map[string]any{"lanAddress": nil, "responders": 0}
		if ip, err := cast.LANAddress(); err == nil {
			out["lanAddress"] = ip.String()
			n, _ := cast.SSDPResponders(r.Context(), 2*time.Second)
			out["responders"] = n
		}
		writeJSON(w, http.StatusOK, out)
	default:
		http.NotFound(w, r)
	}
}

// sameSubnet reports whether location's host is in lan's /24.
func sameSubnet(lan net.IP, location string) bool {
	u, err := url.Parse(location)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname()).To4()
	l := lan.To4()
	return ip != nil && l != nil && ip[0] == l[0] && ip[1] == l[1] && ip[2] == l[2]
}

// didlMime guesses the MIME the TV is told, from the URL's file name.
func didlMime(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "video/mp4"
	}
	switch {
	case strings.Contains(u.Path, ".m3u8"):
		return "application/vnd.apple.mpegurl"
	case strings.HasPrefix(u.Path, "/hlsv2") || strings.Contains(u.Path, "/hlsv2/"):
		return "application/vnd.apple.mpegurl"
	}
	if m := mimeByName(path.Base(u.Path)); m != "" && m != "application/octet-stream" {
		return m
	}
	return "video/x-matroska" // a torrent file without an extension in its URL: Turbo's 4K sources are mostly MKV
}

// mediaMime is the MIME type of raw (an engine or remote URL) as TVs are
// told it: by its file name, or for a torrent file's URL, which has none,
// by probing the file (didlMime alone would say MKV for an MP4).
func (s *server) mediaMime(raw string) string {
	m := didlMime(raw)
	u, err := url.Parse(raw)
	if err != nil || m != "video/x-matroska" || strings.Contains(path.Base(u.Path), ".") {
		return m
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if info, ok := s.cast.gateway.Probe(ctx, u.EscapedPath()); ok && info.Mime() != "" {
		return info.Mime()
	}
	return m
}

// castTitle is the title shown on the TV ("title" param when the caller sends one).
func castTitle(params url.Values) string {
	if t := params.Get("title"); t != "" {
		return t
	}
	return "Stremio Turbo"
}
