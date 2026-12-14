// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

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
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/av1"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/cast/googlecast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/media"
	"github.com/rivulet-kodi/rivulet-engine/internal/netguard"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// upnpMaxBody caps any single UPnP description/SOAP response body.
const upnpMaxBody = 1 << 20

// upnpHTTPClient is the only HTTP client used for UPnP description fetches and
// SOAP control. SSDP Location and control URLs are attacker-influenced, so the
// dialer admits only LAN addresses (private/link-local, never loopback,
// unspecified or cloud-metadata), no proxies and no redirects, and response
// bodies are size-bounded.
var upnpHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &limitedBodyTransport{
		rt: &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout: 3 * time.Second,
				Control: upnpDialControl,
			}).DialContext,
			ResponseHeaderTimeout: 5 * time.Second,
			DisableKeepAlives:     true,
		},
		max: upnpMaxBody,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func init() {
	// goupnp fetches device descriptions with this package-level client.
	goupnp.HTTPClientDefault = upnpHTTPClient
}

// validateUPnPIP reports whether ip is an acceptable UPnP peer: a LAN
// (private or link-local) unicast address that is not loopback, unspecified
// or the cloud-metadata address.
func validateUPnPIP(ip net.IP) error {
	switch {
	case ip == nil:
		return fmt.Errorf("upnp: not an IP address")
	case ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast():
		return fmt.Errorf("upnp: blocked address %s", ip)
	case netguard.IsCloudMetadata(ip):
		return fmt.Errorf("upnp: blocked cloud-metadata address %s", ip)
	case !netguard.IsPrivate(ip) && !ip.IsLinkLocalUnicast():
		return fmt.Errorf("upnp: non-LAN address %s", ip)
	}
	return nil
}

// upnpDialControl validates the resolved IP at connect time (rebinding-safe).
func upnpDialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("upnp: cannot parse dial address %q: %w", address, err)
	}
	return validateUPnPIP(net.ParseIP(host))
}

// upnpLocationOK accepts only http(s) Location URLs with a host.
func upnpLocationOK(u *url.URL) bool {
	return u != nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// upnpSameHost reports whether b has the same hostname as a (port may differ,
// devices commonly serve control on another port) and is http(s).
func upnpSameHost(a, b *url.URL) bool {
	if a == nil || b == nil || (b.Scheme != "http" && b.Scheme != "https") {
		return false
	}
	return strings.EqualFold(a.Hostname(), b.Hostname())
}

// limitedBodyTransport caps response bodies at max bytes.
type limitedBodyTransport struct {
	rt  http.RoundTripper
	max int64
}

func (t *limitedBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.rt.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.ContentLength > t.max {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("upnp: response body too large (%d bytes)", resp.ContentLength)
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, t.max), resp.Body}
	return resp, nil
}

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

	sessions castSessions      // the cast in progress (casting_session.go)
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

type CastingDevice struct {
	ID   string `json:"id"`   // USN from SSDP (unique service name) or UDN
	Name string `json:"name"` // friendlyName from device description
	// Type is what stremio-core casts to: "tv" or "chromecast" (core refuses
	// any other type with "Casting device or source is unavailable", without
	// asking the engine). Kind is the method: dlna, googlecast, lg, browser.
	Type     string `json:"type"`
	Kind     string `json:"kind"`
	Model    string `json:"model"`    // modelName from device description
	Location string `json:"location"` // URL of device description
}

// Package-level device cache — shared across all requests.
var (
	devicesMu     sync.RWMutex
	deviceCache   []CastingDevice
	deviceCachAt  time.Time
	deviceClients map[string]*av1.AVTransport1 // device id → AVTransport client
	deviceSeen    map[string]time.Time         // device id → last round it answered

	// discoveringNow is true while a round runs (one at a time).
	discoveringNow atomic.Bool
	// castDevicesChanged is told when a round ends (the state feed's kick).
	castDevicesChanged func()
)

// deviceKeep is how long a TV stays listed without answering: one round can
// miss it (UDP loss, a busy TV), and a command shouldn't find it gone.
const deviceKeep = 2 * time.Minute

const (
	ssdpSearchTarget = "urn:schemas-upnp-org:device:MediaRenderer:1"
	deviceCacheTTL   = 30 * time.Second
	discoverTimeout  = 10 * time.Second // 2 s SSDP + sequential desc fetches
	soapTimeout      = 5 * time.Second
)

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
		// GET /casting — run discovery and return device list.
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
	if cmd == "load" || cmd == "seturl" {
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
	case "status":
		s.castingStatus(w, client, dev)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": fmt.Sprintf("unknown command %q; valid: load, setUrl, play, pause, stop, seek, subtitles, status", cmd),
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

// castingLoad sends SetAVTransportURI(source) followed by Play, then seeks
// to "time" (ms) when it's a resume position.
func (s *server) castingLoad(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice, params url.Values) {
	load, errMsg := loadFromParams(params)
	if errMsg != "" {
		castFail(w, http.StatusBadRequest, codeBadSource, errMsg)
		return
	}
	resp, status := s.dlnaLoad(client, dev, load, load.start)
	writeJSON(w, status, resp)
}

// loadFromParams reads a load command: source, title, subtitles and the
// start position.
func loadFromParams(params url.Values) (castLoad, string) {
	source := params.Get("source")
	if source == "" {
		return castLoad{}, "missing source param"
	}
	// Reject non-http(s) schemes before passing the URI to the device.
	if u, err := url.Parse(source); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return castLoad{}, "source must be an http or https URL"
	}
	load := castLoad{source: source, title: castTitle(params)}
	if !isJSONNull(params, "subtitlesSrc") {
		load.subtitles = params.Get("subtitlesSrc")
		load.subtitlesDelay, _ = strconv.Atoi(params.Get("subtitlesDelay"))
	}
	// Core always sends "time" alongside "source" for Play/load
	// (PlayOnDeviceArgs.time in runtime/msg/action.rs; cast_request in
	// casting.rs sends args.time.unwrap_or(0)), in milliseconds — the same
	// unit as the rest of the wire API's resume-position fields (e.g.
	// LibraryItemState.time_offset in models/player.rs). Seek only for an
	// actual resume position; time == 0 means "start from the beginning",
	// which SetAVTransportURI+Play already does.
	if ms, err := strconv.ParseFloat(params.Get("time"), 64); err == nil && ms > 0 && validSeekSecs(ms/1000) {
		load.start = ms / 1000
	}
	return load, ""
}

// castLoad is what was last loaded on a device: a subtitle change reloads it.
type castLoad struct {
	source         string // the player's URL (engine or remote)
	title          string
	subtitles      string    // the subtitle URL the player uses ("" for none)
	subtitlesDelay int       // ms
	start          float64   // s, where it started: the position while the TV still loads
	at             time.Time // when it was loaded
	format         string    // the format it plays, or starts the ladder from: "original" or a cast.Variant
	offset         float64   // s: a variant starts the stream here, so the TV's time is relative to it
}

// dlnaLoad publishes load's URLs on the LAN gateway, loads them with DIDL
// metadata a TV understands (protocolInfo, an SRT subtitle resource and
// Samsung's CaptionInfoEx), plays, and seeks to startSecs if > 0. A seek
// failure doesn't fail the load: playback already started.
func (s *server) dlnaLoad(client *av1.AVTransport1, dev *CastingDevice, load castLoad, startSecs float64) (map[string]any, int) {
	source := load.source
	var subsURI string
	if load.subtitles != "" {
		// The engine converts any subtitle to SRT (what TVs read), applying the delay.
		srt := strings.TrimSuffix(s.cfg.SelfURL, "/") + "/subtitles.srt?from=" + url.QueryEscape(load.subtitles)
		if load.subtitlesDelay != 0 {
			srt += "&offset=" + strconv.Itoa(load.subtitlesDelay)
		}
		if u, err := url.Parse(source); err == nil {
			q := u.Query()
			q.Set("subtitles", srt) // Samsung's CaptionInfo.sec header (api.go)
			u.RawQuery = q.Encode()
			source = u.String()
		}
		subsURI = srt
	}
	// The player's URL is the engine on 127.0.0.1, which the TV can't reach:
	// publish it on the LAN gateway.
	mediaURI, err := s.cast.publish(dev.ID, source)
	if err == nil && subsURI != "" {
		subsURI, err = s.cast.publish(dev.ID, subsURI)
	}
	if err != nil {
		return map[string]any{"error": "can't serve this to the TV: " + err.Error(), "code": codeNotCastable}, http.StatusBadGateway
	}
	formats := []string{formatOriginal}
	if s.canVariant(load.source) {
		formats = ladder(s.cast.sinkList(dev), s.mediaMime(load.source), s.cast.gateway.VariantNames())
	}
	// By name: the list grows when the H.264 check finishes after start.
	from := max(slices.Index(formats, load.format), 0)
	var lastErr error
	for rung := from; rung < len(formats); rung++ {
		resp, status, err := s.dlnaLoadFormat(client, dev, load, startSecs, formats[rung], mediaURI, subsURI)
		if err == nil {
			if rung > from {
				resp["stepped"] = true // the TV refused the better formats: the UI says so
			}
			resp["formats"] = formats
			return resp, status
		}
		lastErr = err
		logging.For("casting").Info("TV refused a format, trying the next", "device_id", dev.ID, "format", formats[rung], "err", err)
	}
	return map[string]any{"error": lastErr.Error(), "code": tvErrCode(lastErr)}, http.StatusBadGateway
}

// dlnaLoadFormat loads one rung of the ladder: the published original, or a
// variant of it starting at startSecs.
func (s *server) dlnaLoadFormat(client *av1.AVTransport1, dev *CastingDevice, load castLoad, startSecs float64, format, mediaURI, subsURI string) (map[string]any, int, error) {
	item := s.castItem(load)
	mime, features := item.Mime, dlnaFeatures
	load.format, load.offset = format, 0
	if format != formatOriginal {
		s.cast.mu.Lock()
		tok := s.cast.tokens[dev.ID]
		s.cast.mu.Unlock()
		u, err := s.cast.gateway.PublishVariant(load.source, format, tok, startSecs)
		if err != nil {
			return nil, 0, err
		}
		v, _ := cast.VariantByName(format)
		mediaURI, mime = u, v.Mime
		item.Size, item.Duration = 0, max(item.Duration-startSecs, 0) // the copy starts at startSecs
		features = "DLNA.ORG_OP=10;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000"
		load.offset, startSecs = startSecs, 0 // the stream itself starts there
	}

	// The full DIDL string is passed raw to SetAVTransportURI, which goupnp
	// encodes for the SOAP body.
	item.URL, item.Mime, item.Features, item.Subtitles = mediaURI, mime, features, subsURI
	didl := cast.DIDLOpen + item.DIDL(1) + cast.DIDLClose

	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.SetAVTransportURICtx(ctx, 0, mediaURI, didl); err != nil {
		return nil, 0, err
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel2()
	if err := client.PlayCtx(ctx2, 0, "1"); err != nil {
		return map[string]any{"error": "SetAVTransportURI OK but Play failed: " + err.Error(), "code": tvErrCode(err)}, http.StatusBadGateway, nil
	}
	load.at = time.Now()
	s.cast.loaded(dev.ID, load)
	resp := map[string]any{
		"status":   "ok",
		"action":   "load+play",
		"deviceId": dev.ID,
		"uri":      mediaURI,
		"format":   format,
	}
	if startSecs > 0 {
		// TVs ignore a seek until playback has started (measured: Macast;
		// Samsung is known to), and a torrent may take seconds to buffer.
		resp["seek"] = secsToHHMMSS(startSecs)
		go seekOncePlaying(client, dev.ID, startSecs)
	}
	return resp, http.StatusOK, nil
}

// How long a load waits for the TV to start before its resume seek, and how
// long after a seek it checks the TV got there (vars: tests shorten them).
var resumeWait, resumeCheck = 20 * time.Second, 1500 * time.Millisecond

// seekOncePlaying waits (up to resumeWait) until the TV's position moves,
// seeks to secs, and seeks once more if the TV didn't get there.
func seekOncePlaying(client *av1.AVTransport1, deviceID string, secs float64) {
	position := func() (float64, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
		defer cancel()
		_, _, _, _, rel, _, _, _, err := client.GetPositionInfoCtx(ctx, 0)
		return hhmmssToSecs(rel), err == nil
	}
	for end := time.Now().Add(resumeWait); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		if p, ok := position(); ok && p > 0 {
			break
		}
	}
	for try := 0; try < 2; try++ {
		target, err := seekToSecs(client, secs)
		if err != nil {
			logging.For("casting").Debug("resume seek failed", "device_id", deviceID, "target", target, "err", err)
		}
		time.Sleep(resumeCheck)
		if p, ok := position(); ok && p >= secs-10 {
			return
		}
	}
	logging.For("casting").Info("the TV didn't go to the resume point", "device_id", deviceID, "target", secs)
}

// castingPlay sends Play(Speed=1).
func (s *server) castingPlay(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.PlayCtx(ctx, 0, "1"); err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "play", "deviceId": dev.ID})
}

// castingPause sends Pause.
func (s *server) castingPause(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.PauseCtx(ctx, 0); err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "pause", "deviceId": dev.ID})
}

// castingStop sends Stop.
func (s *server) castingStop(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.StopCtx(ctx, 0); err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	s.cast.loaded(dev.ID, castLoad{}) // nothing to reload on a subtitle change
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "stop", "deviceId": dev.ID})
}

// castingSubtitles applies a subtitle-track/offset update from core
// (CastingSubtitles{subtitlesSrc, subtitlesDelay}, runtime/msg/action.rs),
// sent bare via cast_request's Command::Subtitles arm in
// streaming_server/casting.rs — no "source" field, so castingCommand routes
// it here instead of falling through to "status".
//
// AVTransport:1 has no action to change the subtitles of a loaded item, so a
// real change reloads what the device plays (dlnaLoad: an SRT resource and
// Samsung's CaptionInfoEx) at its current position: a second of
// interruption, against subtitles never reaching the TV (upstream only
// acknowledged). An update that changes nothing (core repeats the current
// one when the cast starts) touches nothing.
func (s *server) castingSubtitles(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice, params url.Values) {
	resp := map[string]any{"status": "ok", "action": "subtitles", "deviceId": dev.ID}
	last, next, changed := s.cast.subtitleChange(dev.ID, params)
	if !changed {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	// DLNA has no "change subtitles" action: reload at the current position.
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	_, _, _, _, relTime, _, _, _, err := client.GetPositionInfoCtx(ctx, 0)
	cancel()
	if err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	pos := reloadAt(last, hhmmssToSecs(relTime)+last.offset)
	next.start = pos
	out, status := s.dlnaLoad(client, dev, next, pos)
	if status == http.StatusOK {
		out["action"] = "subtitles"
	}
	writeJSON(w, status, out)
}

// subtitleChange reads a subtitles command against what the device plays:
// changed is false when nothing plays or nothing changes.
func (c *casting) subtitleChange(deviceID string, params url.Values) (last, next castLoad, changed bool) {
	last, ok := c.lastLoad(deviceID)
	next = last
	next.subtitles = ""
	if !isJSONNull(params, "subtitlesSrc") {
		next.subtitles = params.Get("subtitlesSrc")
	}
	next.subtitlesDelay, _ = strconv.Atoi(params.Get("subtitlesDelay"))
	changed = ok && last.source != "" && (next.subtitles != last.subtitles || next.subtitlesDelay != last.subtitlesDelay)
	return last, next, changed
}

// reloadAt is where to reload what last loaded, given the position the TV
// reports. Core sends the subtitles right after the load, and a TV still
// loading reports 0:00:00 or even the previous item's position (Kodi), so
// within the first seconds the load's own start is the position.
func reloadAt(last castLoad, reported float64) float64 {
	if reported < 1 || time.Since(last.at) < 10*time.Second {
		return last.start + max(0, time.Since(last.at).Seconds()-2)
	}
	return reported
}

// hhmmssToSecs parses a UPnP H+:MM:SS[.F+] time (0 when it isn't one).
func hhmmssToSecs(t string) float64 {
	parts := strings.Split(t, ":")
	if len(parts) != 3 {
		return 0
	}
	h, e1 := strconv.ParseFloat(parts[0], 64)
	m, e2 := strconv.ParseFloat(parts[1], 64)
	sec, e3 := strconv.ParseFloat(parts[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0
	}
	return h*3600 + m*60 + sec
}

// seekToSecs issues Seek(Unit=REL_TIME) to the given offset (seconds) and
// returns the HH:MM:SS target that was sent, even on error, so callers can
// log/report it. Shared by castingSeek (direct "time" param, seconds) and
// castingLoad (resume position after Play, converted from core's ms unit).
func seekToSecs(client *av1.AVTransport1, secs float64) (string, error) {
	target := secsToHHMMSS(secs)
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.SeekCtx(ctx, 0, "REL_TIME", target); err != nil {
		return target, err
	}
	return target, nil
}

// castingSeek sends Seek(Unit=REL_TIME, Target=HH:MM:SS).
// The "time" query/form param is seconds (int or float).
func (s *server) castingSeek(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice, params url.Values) {
	rawTime := params.Get("time")
	if rawTime == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing or invalid time parameter"})
		return
	}
	secs, err := strconv.ParseFloat(rawTime, 64)
	if err != nil || !validSeekSecs(secs) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing or invalid time parameter"})
		return
	}
	if last, ok := s.cast.lastLoad(dev.ID); ok && last.format != "" && last.format != formatOriginal {
		// A converted copy can't seek inside: ffmpeg restarts at the new time.
		last.start = secs
		resp, status := s.dlnaLoad(client, dev, last, secs)
		resp["action"] = "seek"
		writeJSON(w, status, resp)
		return
	}
	target, err := seekToSecs(client, secs)
	if err != nil {
		// Kodi (and some TVs) refuse Seek while paused: play, seek, pause again.
		if state, _ := transportState(client); state == "PAUSED_PLAYBACK" {
			ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
			err = client.PlayCtx(ctx, 0, "1")
			cancel()
			if err == nil {
				// Kodi applies Play and Seek asynchronously: it refuses a Seek until
				// it's playing, and a Pause sent mid-seek is lost.
				waitPlaying(client)
				target, err = seekToSecs(client, secs)
				time.Sleep(300 * time.Millisecond)
				waitPlaying(client)
				ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
				if perr := client.PauseCtx(ctx, 0); err == nil {
					err = perr
				}
				cancel()
			}
		}
	}
	if err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"action":   "seek",
		"deviceId": dev.ID,
		"target":   target,
	})
}

// castingStatus sends GetPositionInfo and returns {trackDuration, relTime, trackURI}.
func (s *server) castingStatus(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	trackDuration, trackURI, relTime, err := positionInfo(ctx, client)
	if err != nil {
		castFail(w, http.StatusBadGateway, codeTVUnreachable, err.Error())
		return
	}
	state, _ := transportState(client) // PLAYING, PAUSED_PLAYBACK, STOPPED, TRANSITIONING, NO_MEDIA_PRESENT
	format := formatOriginal
	if last, ok := s.cast.lastLoad(dev.ID); ok && last.format != "" {
		format = last.format
		if last.offset > 0 {
			// A converted copy starts the stream at offset: the TV counts from there.
			relTime = secsToHHMMSS(hhmmssToSecs(relTime) + last.offset)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"deviceId":      dev.ID,
		"state":         state,
		"trackDuration": trackDuration,
		"relTime":       relTime,
		"trackURI":      trackURI,
		"format":        format,
	})
}

// maxSeekSecs bounds accepted seek targets (100 hours).
const maxSeekSecs = 100 * 3600

// validSeekSecs reports whether secs is finite, non-negative and sane.
func validSeekSecs(secs float64) bool {
	return !math.IsNaN(secs) && !math.IsInf(secs, 0) && secs >= 0 && secs <= maxSeekSecs
}

// secsToHHMMSS converts seconds (float) to "HH:MM:SS" for a UPnP Seek target.
// Non-finite or negative values clamp to 0; huge values clamp to maxSeekSecs.
func secsToHHMMSS(secs float64) string {
	if math.IsNaN(secs) || secs < 0 {
		secs = 0
	} else if secs > maxSeekSecs {
		secs = maxSeekSecs
	}
	total := int(secs)
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
}

// refreshDevices returns the cached device list, re-running discovery if the
// cache has expired (or is empty). Never blocks longer than discoverTimeout on
// a miss; cache hits return immediately.
func refreshDevices() []CastingDevice {
	devicesMu.RLock()
	out, fresh := deviceCache, time.Since(deviceCachAt) < deviceCacheTTL
	devicesMu.RUnlock()
	if !fresh {
		startDiscovery()
	}
	if out == nil {
		return []CastingDevice{}
	}
	return out
}

// discovering reports whether a round runs now.
func discovering() bool { return discoveringNow.Load() }

// startDiscovery runs a round in the background (none if one runs): nothing
// waits on discovery, the list and commands read the cache. The new devices
// merge into it: a TV missed by this round stays until unseen for deviceKeep.
func startDiscovery() {
	if !discoveringNow.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer discoveringNow.Store(false)
		devs, clients := discoverDevices()
		mergeDevices(devs, clients, time.Now())
		if f := castDevicesChanged; f != nil {
			f()
		}
	}()
}

func mergeDevices(devs []CastingDevice, clients map[string]*av1.AVTransport1, now time.Time) {
	devicesMu.Lock()
	defer devicesMu.Unlock()
	if deviceSeen == nil {
		deviceSeen = map[string]time.Time{}
	}
	merged := make([]CastingDevice, 0, len(devs)+len(deviceCache))
	mergedClients := make(map[string]*av1.AVTransport1, len(clients))
	for _, d := range devs {
		deviceSeen[d.ID] = now
		merged = append(merged, d)
		if c := clients[d.ID]; c != nil {
			mergedClients[d.ID] = c
		}
	}
	for _, d := range deviceCache {
		if slices.ContainsFunc(merged, func(m CastingDevice) bool { return m.ID == d.ID }) || now.Sub(deviceSeen[d.ID]) > deviceKeep {
			continue
		}
		merged = append(merged, d)
		if c := deviceClients[d.ID]; c != nil {
			mergedClients[d.ID] = c
		}
	}
	deviceCache, deviceClients, deviceCachAt = merged, mergedClients, now
}

// discoverDevices runs goupnp UPnP discovery for MediaRenderer:1 devices,
// filters to those exposing AVTransport:1, and returns the device list paired
// with an id→AVTransport1 client map for control.
//
// On any discovery failure an empty (non-nil) slice is returned so that
// /casting always produces [] rather than null.
func discoverDevices() ([]CastingDevice, map[string]*av1.AVTransport1) {
	ctx, cancel := context.WithTimeout(context.Background(), discoverTimeout)
	defer cancel()
	started := time.Now()
	var responders, skipped []string

	// goupnp.DiscoverDevicesCtx: sends SSDP M-SEARCH (2 s internal window),
	// then fetches and parses the device description XML for each responder.
	// Google Cast receivers answer mDNS while SSDP runs.
	castCh := make(chan []CastingDevice, 1)
	go func() { castCh <- googleCastList(ctx) }()
	maybeDevs, ssdpErr := cast.DiscoverRoots(ctx, ssdpSearchTarget) // on error, still list typed-in TVs

	clients := make(map[string]*av1.AVTransport1)
	devices := make([]CastingDevice, 0, len(maybeDevs))
	lan, _ := cast.LANAddress()

	for _, mrd := range maybeDevs {
		if mrd.Err != nil || mrd.Root == nil {
			if mrd.Location != nil {
				skipped = append(skipped, mrd.Location.Host+": "+fmt.Sprint(mrd.Err))
			}
			continue
		}
		responders = append(responders, mrd.Root.Device.FriendlyName+" ("+mrd.Root.Device.ModelName+")")
		dev, client, ok := renderer(mrd.Root, mrd.Location, mrd.USN)
		if !ok {
			continue
		}
		id := dev.ID
		// A PC with several adapters (VPN, VirtualBox) hears the same TV once per
		// adapter: keep one, preferring the address on the network TVs fetch from.
		if i := slices.IndexFunc(devices, func(d CastingDevice) bool { return d.ID == id }); i >= 0 {
			if lan == nil || sameSubnet(lan, devices[i].Location) || !sameSubnet(lan, dev.Location) {
				continue
			}
			devices[i] = dev
		} else {
			devices = append(devices, dev)
		}
		clients[id] = client
	}

	// TVs typed in under "Can't find your TV?": the network didn't let SSDP
	// find them, so fetch their descriptions directly.
	for _, loc := range manualLocations() {
		if slices.ContainsFunc(devices, func(d CastingDevice) bool { return d.Location == loc.String() }) {
			continue
		}
		dctx, dcancel := context.WithTimeout(ctx, soapTimeout)
		root, err := goupnp.DeviceByURLCtx(dctx, loc)
		dcancel()
		if err != nil {
			continue
		}
		if dev, client, ok := renderer(root, loc, ""); ok && clients[dev.ID] == nil {
			devices = append(devices, dev)
			clients[dev.ID] = client
		}
	}
	// A TV with both (Cast built in, and DLNA) is listed under each: Cast
	// first, it handles more formats.
	googleCast := <-castCh
	devices = append(googleCast, devices...)
	names := make([]string, 0, len(devices))
	for _, d := range devices {
		names = append(names, d.Kind+": "+d.Name)
	}
	// What the network answered, for "why isn't my TV listed?".
	logging.For("casting").Info("discovery", "took", time.Since(started).Round(time.Millisecond), "lan", fmt.Sprint(lan),
		"responders", responders, "unreadable", skipped, "listed", names, "ssdp_err", ssdpErr)
	return devices, clients
}

// renderer turns a UPnP description into a castable device: it needs an
// AVTransport:1 service whose control URL stays on the host that answered.
func renderer(root *goupnp.RootDevice, location *url.URL, usn string) (CastingDevice, *av1.AVTransport1, bool) {
	// av1.NewAVTransport1ClientsFromRootDevice: pure in-memory; searches
	// the device tree for AVTransport:1 services and wraps each in a
	// goupnp.ServiceClient with the resolved control URL.
	avClients, err := av1.NewAVTransport1ClientsFromRootDevice(root, location)
	if err != nil || len(avClients) == 0 {
		return CastingDevice{}, nil, false // a MediaRenderer without AVTransport:1
	}
	// The SOAP control URL comes from the (untrusted) description XML.
	// Require it to stay on the host that answered SSDP and route all
	// control traffic through the LAN-only client.
	if !upnpLocationOK(location) || !upnpSameHost(location, &avClients[0].SOAPClient.EndpointURL) {
		logging.For("casting").Warn("ignoring UPnP device with off-host control URL", "location", location.Redacted())
		return CastingDevice{}, nil, false
	}
	avClients[0].SOAPClient.HTTPClient = *upnpHTTPClient
	d := &root.Device
	id := usn
	if id == "" {
		id = d.UDN
	}
	name := d.FriendlyName
	if name == "" {
		name = location.String()
	}
	return CastingDevice{ID: id, Name: name, Kind: "dlna", Type: "tv", Model: d.ModelName, Location: location.String()}, avClients[0], true
}

var (
	manualMu sync.Mutex
	manual   []*url.URL // description URLs of TVs found by /cast/probe
)

func manualLocations() []*url.URL {
	manualMu.Lock()
	defer manualMu.Unlock()
	return slices.Clone(manual)
}

// addManual remembers a TV found by address, and makes the next /casting
// search again so it's listed at once.
func addManual(loc *url.URL) {
	manualMu.Lock()
	if !slices.ContainsFunc(manual, func(u *url.URL) bool { return u.String() == loc.String() }) {
		manual = append(manual, loc)
	}
	manualMu.Unlock()
	startDiscovery()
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
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "not a local network address", "code": "bad_host"})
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

// dlnaFeatures is the DLNA fourth field for a streamed file: byte seek
// (OP=01), not converted, streaming transfer mode. Samsung and LG refuse
// or won't seek without it.
const dlnaFeatures = "DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"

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

// transportState is the renderer's AVTransport state ("" on error).
func transportState(client *av1.AVTransport1) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	state, _, _, err := client.GetTransportInfoCtx(ctx, 0)
	return state, err
}

// waitPlaying waits up to 2 s for the renderer to report PLAYING.
func waitPlaying(client *av1.AVTransport1) {
	for i := 0; i < 20; i++ {
		if st, _ := transportState(client); st == "PLAYING" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
