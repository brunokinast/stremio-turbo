// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/av1"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// The cast in progress, as the engine sees it (state "cast"). Whoever sends a
// command (core, the UI) goes through playerCommand; a successful load starts
// a session, a stop ends it, and the session reads the TV's own status every
// castPollEvery: the position, play/pause, the end, another app taking the
// TV, a TV that stopped answering. Clients only read the state.

// Error codes in a failed command's {"error","code"} and a failed session.
// (types.CastErrorCode: the UI's text for each is checked against them.)
const (
	codeDeviceGone    = string(types.CastErrDeviceGone)
	codeBadSource     = string(types.CastErrBadSource)
	codeNotCastable   = string(types.CastErrNotCastable)
	codeTVRefused     = string(types.CastErrTVRefused)
	codeTVUnreachable = string(types.CastErrTVUnreachable)
	codeTVNoStart     = string(types.CastErrTVNoStart)
	codeTVUnsupported = string(types.CastErrTVUnsupported)
)

// castFail answers a failed command with its reason code.
func castFail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": msg, "code": code})
}

var ( // tests shorten them
	castPollEvery   = newTunable(2 * time.Second)
	castNoStart     = newTunable(45 * time.Second) // connecting this long: failed
	castBrowserWait = newTunable(5 * time.Minute)  // the TV's browser: someone walks over and types the address
	castUnreachable = newTunable(10 * time.Second) // no answer this long: failed
	castKeepEnded   = newTunable(time.Minute)      // an ended session stays this long in the state
)

// castSessions holds the one cast in progress (one person, one TV at a time).
type castSessions struct {
	trace  castTrace // the last attempt, for GET /cast/report
	mu     sync.Mutex
	cur    *types.CastSession
	ended  time.Time     // when cur stopped being live
	stop   chan struct{} // closes cur's poll
	nextID int
}

func live(st types.CastStatus) bool {
	switch st {
	case types.CastConnecting, types.CastPlaying, types.CastPaused, types.CastBuffering:
		return true
	}
	return false
}

// rediscover runs a discovery round now (or waits for the one running), for
// at most wait. Tests replace it.
var rediscover = func(wait time.Duration) {
	startDiscovery()
	for end := time.Now().Add(wait); discovering() && time.Now().Before(end); {
		time.Sleep(100 * time.Millisecond)
	}
}

const castRetryWait = 6 * time.Second

// castLoadOnce loads on a TV. A TV that restarted answers on another port
// while the list still has the old one (a missed TV stays listed a while):
// a load that can't reach it searches again and, when the TV now answers
// elsewhere, tries there once. Returns the device it loaded on.
func (s *server) castLoadOnce(w http.ResponseWriter, dev *CastingDevice, cmd string, params url.Values) *CastingDevice {
	buf := &bufferedReply{header: http.Header{}}
	s.playerCommand(buf, dev, cmd, params)
	if buf.status >= 400 && dev.Kind == "dlna" && failCode(buf.status, buf.body.String()) == codeTVUnreachable {
		rediscover(castRetryWait)
		if moved := s.castDevice(dev.ID); moved != nil && moved.Location != dev.Location {
			logging.For("casting").Info("the TV answers elsewhere now: trying there", "device", dev.Name, "was", dev.Location, "now", moved.Location)
			buf = &bufferedReply{header: http.Header{}}
			s.playerCommand(buf, moved, cmd, params)
			dev = moved
		}
	}
	for k, v := range buf.header {
		w.Header()[k] = v
	}
	if buf.status != 0 {
		w.WriteHeader(buf.status)
	}
	_, _ = w.Write(buf.body.Bytes())
	return dev
}

// commanded follows a command's outcome into the session.
func (c *casting) commanded(s *server, dev *CastingDevice, cmd string, params url.Values, status int, reply string) {
	ss := &c.sessions
	switch cmd {
	case "load", "seturl":
		if status >= 400 {
			code := failCode(status, reply)
			if code == codeTVUnreachable || code == codeDeviceGone {
				startDiscovery() // a TV that restarted answers elsewhere now: the next try finds it
			}
			ss.fail(dev, params, code)
		} else {
			ss.start(s, dev, params)
		}
	case "stop":
		ss.end(dev.ID, types.CastStopped, "")
		s.endCastHLS(dev.ID, "")
		c.revoke(dev.ID)
	case "play", "pause":
		if status < 400 {
			ss.update(dev.ID, func(cs *types.CastSession) {
				if cmd == "play" {
					cs.Status = types.CastPlaying
				} else {
					cs.Status = types.CastPaused
				}
			})
		}
	case "volume", "mute":
		if status < 400 {
			ss.update(dev.ID, func(cs *types.CastSession) {
				if v, err := strconv.Atoi(params.Get("volume")); err == nil && cmd == "volume" {
					cs.Volume = &v
				}
				if cmd == "mute" {
					cs.Muted, _ = strconv.ParseBool(params.Get("muted"))
				}
			})
		}
	case "seek":
		if status < 400 {
			if secs, ok := parseSecs(params.Get("time")); ok {
				ss.update(dev.ID, func(cs *types.CastSession) { cs.Position = secs })
			}
		}
	default:
		return
	}
	s.kickState()
}

// failCode is a failed command's reason: the engine's code, else by status.
func failCode(status int, reply string) string {
	var body struct {
		Code string `json:"code"`
	}
	if json.Unmarshal([]byte(reply), &body) == nil && body.Code != "" {
		return body.Code
	}
	switch status {
	case http.StatusBadRequest:
		return codeBadSource
	case http.StatusNotFound:
		return codeDeviceGone
	}
	return codeTVRefused
}

func (ss *castSessions) fail(dev *CastingDevice, params url.Values, code string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.closeLocked()
	ss.nextID++
	now := time.Now()
	ss.cur = &types.CastSession{ID: ss.nextID, DeviceID: dev.ID, Name: dev.Name, Kind: dev.Kind, Title: castTitle(params),
		Source: params.Get("source"), Status: types.CastFailed, Error: code, StartedAt: now, UpdatedAt: now}
	ss.ended = now
}

func (ss *castSessions) start(s *server, dev *CastingDevice, params url.Values) {
	ss.mu.Lock()
	ss.closeLocked()
	ss.nextID++
	now := time.Now()
	cs := &types.CastSession{ID: ss.nextID, DeviceID: dev.ID, Name: dev.Name, Kind: dev.Kind, Title: castTitle(params),
		Source: params.Get("source"), Status: types.CastConnecting, Format: formatOriginal, StartedAt: now, UpdatedAt: now}
	if secs, ok := parseSecs(params.Get("time")); ok {
		cs.Position = secs / 1000 // core's load time is in ms
	}
	if dev.Kind == browserType && s.cast.gateway != nil {
		cs.Address = s.cast.gateway.Browser().Address()
	}
	stop := make(chan struct{})
	ss.cur, ss.stop = cs, stop
	ss.mu.Unlock()
	if dev.Kind == "dlna" {
		go ss.readVolume(s, *dev, cs.ID)
	}
	go ss.poll(s, *dev, cs.ID, stop)
}

// readVolume puts the TV's volume in session id (once: the app's own
// changes follow from the commands).
func (ss *castSessions) readVolume(s *server, dev CastingDevice, id int) {
	v, muted, ok := tvVolume(&dev)
	if !ok {
		return
	}
	ss.mu.Lock()
	if ss.cur != nil && ss.cur.ID == id {
		ss.cur.Volume, ss.cur.Muted = &v, muted
	}
	ss.mu.Unlock()
	s.kickState()
}

// supersede stops following the current session: a new load replaces it.
func (ss *castSessions) supersede() {
	ss.mu.Lock()
	ss.closeLocked()
	ss.mu.Unlock()
}

// current reports whether session id is the live one.
func (ss *castSessions) current(id int) bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.cur != nil && ss.cur.ID == id && live(ss.cur.Status)
}

// closeLocked stops the current session's poll.
func (ss *castSessions) closeLocked() {
	if ss.stop != nil {
		close(ss.stop)
		ss.stop = nil
	}
}

// end finishes the live session on deviceID.
func (ss *castSessions) end(deviceID string, st types.CastStatus, code string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.cur == nil || ss.cur.DeviceID != deviceID || !live(ss.cur.Status) {
		return
	}
	ss.closeLocked()
	ss.cur.Status, ss.cur.Error = st, code
	ss.ended = time.Now()
}

func (ss *castSessions) update(deviceID string, f func(*types.CastSession)) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.cur != nil && ss.cur.DeviceID == deviceID && live(ss.cur.Status) {
		f(ss.cur)
	}
}

// view is the session for the state document: the live one, or one that
// ended within castKeepEnded (so clients see how it ended).
func (ss *castSessions) view() (*types.CastSession, bool) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.cur == nil {
		return nil, false
	}
	if !live(ss.cur.Status) && time.Since(ss.ended) > castKeepEnded.get() {
		return nil, false
	}
	cs := *ss.cur
	return &cs, live(cs.Status)
}

// castStatusReply is a status command's answer (DLNA's names, for every kind).
type castStatusReply struct {
	Status          string `json:"status"` // "ok"
	DeviceID        string `json:"deviceId,omitempty"`
	State           string `json:"state"`
	RelTime         string `json:"relTime"`
	TrackDuration   string `json:"trackDuration"`
	TrackURI        string `json:"trackURI"`
	Format          string `json:"format"`
	FormatReason    string `json:"formatReason,omitempty"`
	Notice          string `json:"notice,omitempty"`
	TransportStatus string `json:"transportStatus,omitempty"` // DLNA: OK, ERROR_OCCURRED
}

// poll reads the TV's status until the session ends: every castPollEvery,
// and at once when the TV sends an event (casting_events.go).
func (ss *castSessions) poll(s *server, dev CastingDevice, id int, stop chan struct{}) {
	tick := time.NewTicker(castPollEvery.get())
	defer tick.Stop()
	wake := s.cast.events.subscribe(dev)
	defer s.cast.events.unsubscribe(dev.ID, wake)
	started, lastAnswer, played, loading := time.Now(), time.Now(), false, false
	// Where it last was while playing: the TV's remote Stop resets the
	// position it reports, and only near the end is a stop the end.
	playedTo := 0.0
	noStart := castNoStart.get()
	if dev.Kind == browserType {
		noStart = castBrowserWait.get()
	}
	lastState := ""
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		case <-wake:
		}
		r, ok := s.castStatusOf(dev)
		now := time.Now()
		var end types.CastStatus
		code, failedLoad := "", false
		ss.mu.Lock()
		cs := ss.cur
		if cs == nil || cs.ID != id || !live(cs.Status) {
			ss.mu.Unlock()
			return
		}
		switch {
		case !ok:
			if now.Sub(lastAnswer) > castUnreachable.get() {
				end, code = types.CastFailed, codeTVUnreachable
			}
		default:
			lastAnswer = now
			cs.UpdatedAt = now
			cs.Position, cs.Duration = hhmmssToSecs(r.RelTime), hhmmssToSecs(r.TrackDuration)
			if r.Format != "" {
				cs.Format, cs.FormatReason, cs.Notice = r.Format, r.FormatReason, r.Notice
			}
			if st := r.State + "/" + r.TransportStatus; st != lastState {
				lastState = st
				ss.trace.note("TV status", "state", r.State, "status", r.TransportStatus, "position", r.RelTime, "duration", r.TrackDuration)
			}
			switch r.State {
			case "PLAYING":
				cs.Status, played = types.CastPlaying, true
				playedTo = max(playedTo, cs.Position)
			case "PAUSED_PLAYBACK":
				cs.Status, played = types.CastPaused, true
				playedTo = max(playedTo, cs.Position)
			case "TRANSITIONING":
				loading = true
				if played {
					cs.Status = types.CastBuffering
				}
			case "STOPPED", "NO_MEDIA_PRESENT":
				if played {
					end = stopKind(playedTo, cs.Duration)
					cs.Position = playedTo
				}
			}
			// The TV gave up on the load: it says so (ERROR_OCCURRED, Samsung
			// ~3 s after Play), or stops after starting to load, or never
			// starts. The next format goes at once, not after castNoStart.
			failedLoad = !played && dev.Kind == "dlna" && (r.TransportStatus == "ERROR_OCCURRED" ||
				((r.State == "STOPPED" || r.State == "NO_MEDIA_PRESENT") && (loading || now.Sub(started) > castStoppedNoStart.get())))
			if end == "" && played && r.TrackURI != "" && !s.cast.ours(r.TrackURI, cs.Source) {
				end = types.CastTaken
			}
			if end == "" && !failedLoad && !played && now.Sub(started) > noStart {
				end, code = types.CastFailed, codeTVNoStart
			}
		}
		if end != "" {
			cs.Status, cs.Error = end, code
			ss.ended = now
			ss.closeLocked()
			ss.trace.note("cast ended", "status", end, "error", code)
		}
		ss.mu.Unlock()
		if end != "" && end != types.CastStopped {
			s.cast.endedOnTV(dev.ID, id)
		}
		if failedLoad {
			if !ss.advance(s, dev, id) {
				s.cast.endedOnTV(dev.ID, id)
				s.kickState()
				return
			}
			started, played, loading, lastState = time.Now(), false, false, ""
		}
		s.kickState()
		if end != "" {
			return
		}
	}
}

// castEndSlack is how close to the end a stop counts as the end: TVs stop a
// few seconds early (credits, a last partial segment).
const castEndSlack = 30 * time.Second

// stopKind is a TV's stop after playing to position: the end, or stopped
// on the TV (its remote) before it. An unknown duration: the end.
func stopKind(position, duration float64) types.CastStatus {
	if duration <= 0 || position >= duration-castEndSlack.Seconds() {
		return types.CastEnded
	}
	return types.CastStoppedOnTV
}

// castStoppedNoStart is how long a TV may sit STOPPED after a load before it
// counts as failed (some report STOPPED for a moment before loading).
var castStoppedNoStart = newTunable(8 * time.Second)

// advance follows a load the TV failed: the next format down the ladder,
// which the session names (formatReason "refused"), or the end of the cast
// with why (Samsung tells: ERR_NOT_SUPPORTED_FORMAT). False when it ended.
func (ss *castSessions) advance(s *server, dev CastingDevice, id int) bool {
	devicesMu.RLock()
	client := deviceClients[dev.ID]
	devicesMu.RUnlock()
	why := ""
	if client != nil {
		why = stoppedReason(client)
	}
	ss.trace.note("the TV failed the load", "device", dev.Name, "reason", why)
	lane := s.cast.lane(dev.ID)
	lane.Lock()
	if !ss.current(id) {
		lane.Unlock()
		return false // a newer load (or a stop) took the TV meanwhile
	}
	resp, status := s.nextFormat(dev.ID)
	lane.Unlock()
	ss.mu.Lock()
	defer ss.mu.Unlock()
	cs := ss.cur
	if cs == nil || cs.ID != id || !live(cs.Status) {
		return false
	}
	if status < 400 {
		cs.Status, cs.Position = types.CastConnecting, 0
		if f, _ := resp["format"].(string); f != "" {
			cs.Format, cs.FormatReason = f, reasonRefused
		}
		ss.trace.note("trying the next format", "format", cs.Format)
		return true
	}
	code := codeTVRefused
	if strings.Contains(why, "NOT_SUPPORTED") {
		code = codeTVUnsupported
	}
	cs.Status, cs.Error = types.CastFailed, code
	ss.ended = time.Now()
	ss.closeLocked()
	ss.trace.note("cast failed", "error", code, "ladder", resp["code"])
	return false
}

// castStatusOf is what the TV says it plays, for any kind.
func (s *server) castStatusOf(dev CastingDevice) (castStatusReply, bool) {
	if dev.Kind == "dlna" {
		devicesMu.RLock()
		client := deviceClients[dev.ID]
		devicesMu.RUnlock()
		if client == nil {
			return castStatusReply{}, false
		}
		r, err := s.dlnaStatus(client, dev.ID)
		return r, err == nil
	}
	// The other kinds answer through their HTTP-shaped handlers.
	w := &bufferedReply{header: http.Header{}}
	s.playerCommand(w, &dev, "status", url.Values{})
	var r castStatusReply
	ok := w.status < 400 && json.Unmarshal(w.body.Bytes(), &r) == nil
	return r, ok
}

// ours: the TV plays what this engine gave it (the gateway, or the remote
// source itself).
func (c *casting) ours(trackURI, source string) bool {
	base := c.gateway.Base()
	return (base != "" && strings.HasPrefix(trackURI, base)) || trackURI == source || withoutQuery(trackURI) == withoutQuery(source)
}

// withoutQuery is a URL without its query: a remote source reaches the TV
// with the subtitles the engine added (?subtitles=…), still the same file.
func withoutQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String()
}

// bufferedReply is an in-memory ResponseWriter: the session runs commands
// through the same handlers clients use.
type bufferedReply struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedReply) Header() http.Header { return b.header }
func (b *bufferedReply) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}

func (b *bufferedReply) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

func parseSecs(s string) (float64, bool) {
	var v float64
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return 0, false
	}
	return v, true
}

func (s *server) kickState() {
	if s.feed != nil {
		s.feed.kick()
	}
}

// castState is the state document's "cast": TVs merged by address (one TV
// answering DLNA and Google Cast, or an LG with its browser launcher, is one
// entry with its methods best first) and the session. It reads the device
// cache only: it never waits on discovery.
func (s *server) castState() (*types.CastState, bool) {
	st := &types.CastState{Devices: []types.CastTV{}, Searching: discovering()}
	byHost := map[string]int{}
	for _, d := range s.castDevices() {
		host := deviceHost(d)
		m := types.CastMethod{Kind: d.Kind, DeviceID: d.ID}
		if i, ok := byHost[host]; ok && host != "" {
			tv := &st.Devices[i]
			tv.Methods = append(tv.Methods, m)
			if d.Kind == "dlna" || tv.Model == "" {
				tv.Name, tv.Model = d.Name, d.Model // the TV's own name, not "· via its browser"
			}
			if d.MirrorMAC != "" {
				tv.MirrorMAC = d.MirrorMAC
			}
			continue
		}
		byHost[host] = len(st.Devices)
		st.Devices = append(st.Devices, types.CastTV{ID: d.ID, Name: d.Name, Model: d.Model, Host: host, MirrorMAC: d.MirrorMAC, Methods: []types.CastMethod{m}})
	}
	for i := range st.Devices {
		tv := &st.Devices[i]
		sort.SliceStable(tv.Methods, func(a, b int) bool { return methodRank(tv.Methods[a].Kind) < methodRank(tv.Methods[b].Kind) })
		tv.ID = tv.Methods[0].DeviceID
	}
	session, active := s.cast.sessions.view()
	st.Session = session
	return st, active
}

// methodRank orders a TV's methods: its own player (original quality, HDR
// kept when the TV takes the file) before Google Cast (converts MKV), before
// opening its browser.
func methodRank(kind string) int {
	switch kind {
	case "dlna":
		return 0
	case googleCastType:
		return 1
	case lgType:
		return 2
	}
	return 3
}

// deviceHost is the TV's address from its location ("" for the TV's browser).
func deviceHost(d CastingDevice) string {
	if d.Kind == browserType {
		return ""
	}
	u, err := url.Parse(d.Location)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// positionInfo is GetPositionInfo read as strings: goupnp's typed call fails
// on a TV that leaves RelCount/AbsCount empty ("parsing \"\""), and the
// position is all the session needs.
func positionInfo(ctx context.Context, client *av1.AVTransport1) (duration, uri, rel string, err error) {
	req := &struct {
		InstanceID string
	}{InstanceID: "0"}
	resp := &struct {
		TrackDuration string
		TrackURI      string
		RelTime       string
	}{}
	if err := client.SOAPClient.PerformActionCtx(ctx, av1.URN_AVTransport_1, "GetPositionInfo", req, resp); err != nil {
		return "", "", "", err
	}
	return resp.TrackDuration, resp.TrackURI, resp.RelTime, nil
}

// tvErrCode tells a TV that didn't answer from one that refused.
var unreachableText = regexp.MustCompile(`dial tcp|connectex|connection refused|no route to host|Client\.Timeout|deadline exceeded|i/o timeout`)

// A connection that never opened (refused, no route) is unreachable too:
// the TV is off, or answers on another port since it restarted.
func tvErrCode(err error) string {
	var ne net.Error
	var op *net.OpError
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) || (errors.As(err, &op) && op.Op == "dial") ||
		unreachableText.MatchString(err.Error()) { // goupnp flattens its errors (%v)
		return codeTVUnreachable
	}
	return codeTVRefused
}

// castHLS is a new HLS conversion id for deviceID's cast; the one it
// replaces (a new load, a subtitle reload) ends.
func (s *server) castHLS(deviceID string) string {
	id := newHLSID()
	s.endCastHLS(deviceID, id)
	return id
}

// endCastHLS ends deviceID's conversion (Stop): its ffmpeg and segments go
// now, not after the idle reaper. next becomes the device's conversion.
func (s *server) endCastHLS(deviceID, next string) {
	c := s.cast
	c.mu.Lock()
	old := c.hls[deviceID]
	if next == "" {
		delete(c.hls, deviceID)
	} else {
		c.hls[deviceID] = next
	}
	c.mu.Unlock()
	if old != "" && s.prober != nil {
		go func() { _ = s.prober.DeleteHLS(old) }() // gone already: nothing to end
	}
}

// castItem is what TVs are told about load's file: its title, MIME type,
// and for a torrent file its size and duration (the gateway's ffprobe,
// cached per file; nothing without ffmpeg).
func (s *server) castItem(load castLoad) cast.MediaItem {
	it := cast.MediaItem{Title: load.title, Mime: s.mediaMime(load.source)}
	if u, err := url.Parse(load.source); err == nil && s.cast.gateway != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if info, ok := s.cast.gateway.Probe(ctx, u.EscapedPath()); ok {
			it.Size, it.Duration = info.Size, info.Duration
		}
	}
	return it
}
