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
const (
	codeDeviceGone    = "device_gone"    // not listed (any more)
	codeBadSource     = "bad_source"     // no usable source URL
	codeNotCastable   = "not_castable"   // the engine can't serve this source to a TV
	codeTVRefused     = "tv_refused"     // the TV answered with an error
	codeTVUnreachable = "tv_unreachable" // the TV stopped answering
	codeTVNoStart     = "tv_no_start"    // loaded, but the TV never started playing
)

// castFail answers a failed command with its reason code.
func castFail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": msg, "code": code})
}

var ( // tests shorten them
	castPollEvery   = 2 * time.Second
	castNoStart     = 45 * time.Second // connecting this long: failed
	castBrowserWait = 5 * time.Minute  // the TV's browser: someone walks over and types the address
	castUnreachable = 10 * time.Second // no answer this long: failed
	castKeepEnded   = time.Minute      // an ended session stays this long in the state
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
	go ss.poll(s, *dev, cs.ID, stop)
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
	if !live(ss.cur.Status) && time.Since(ss.ended) > castKeepEnded {
		return nil, false
	}
	cs := *ss.cur
	return &cs, live(cs.Status)
}

// castStatusReply is a status command's answer (DLNA's names, for every kind).
type castStatusReply struct {
	State         string `json:"state"`
	RelTime       string `json:"relTime"`
	TrackDuration string `json:"trackDuration"`
	TrackURI      string `json:"trackURI"`
	Format        string `json:"format"`
}

// poll reads the TV's status until the session ends.
func (ss *castSessions) poll(s *server, dev CastingDevice, id int, stop chan struct{}) {
	tick := time.NewTicker(castPollEvery)
	defer tick.Stop()
	started, lastAnswer, played := time.Now(), time.Now(), false
	noStart := castNoStart
	if dev.Kind == browserType {
		noStart = castBrowserWait
	}
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		w := &bufferedReply{header: http.Header{}}
		s.playerCommand(w, &dev, "status", url.Values{})
		var r castStatusReply
		ok := w.status < 400 && json.Unmarshal(w.body.Bytes(), &r) == nil
		now := time.Now()
		var end types.CastStatus
		code := ""
		ss.mu.Lock()
		cs := ss.cur
		if cs == nil || cs.ID != id || !live(cs.Status) {
			ss.mu.Unlock()
			return
		}
		switch {
		case !ok:
			if now.Sub(lastAnswer) > castUnreachable {
				end, code = types.CastFailed, codeTVUnreachable
			}
		default:
			lastAnswer = now
			cs.UpdatedAt = now
			cs.Position, cs.Duration = hhmmssToSecs(r.RelTime), hhmmssToSecs(r.TrackDuration)
			if r.Format != "" {
				cs.Format = r.Format
			}
			switch r.State {
			case "PLAYING":
				cs.Status, played = types.CastPlaying, true
			case "PAUSED_PLAYBACK":
				cs.Status, played = types.CastPaused, true
			case "TRANSITIONING":
				if played {
					cs.Status = types.CastBuffering
				}
			case "STOPPED", "NO_MEDIA_PRESENT":
				if played {
					end = types.CastEnded
				}
			}
			if end == "" && played && r.TrackURI != "" && !s.cast.ours(r.TrackURI, cs.Source) {
				end = types.CastTaken
			}
			if end == "" && !played && now.Sub(started) > noStart {
				end, code = types.CastFailed, codeTVNoStart
			}
		}
		if end != "" {
			cs.Status, cs.Error = end, code
			ss.ended = now
			ss.closeLocked()
		}
		ss.mu.Unlock()
		s.kickState()
		if end != "" {
			return
		}
	}
}

// ours: the TV plays what this engine gave it (the gateway, or the remote
// source itself).
func (c *casting) ours(trackURI, source string) bool {
	base := c.gateway.Base()
	return (base != "" && strings.HasPrefix(trackURI, base)) || trackURI == source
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
			continue
		}
		byHost[host] = len(st.Devices)
		st.Devices = append(st.Devices, types.CastTV{ID: d.ID, Name: d.Name, Model: d.Model, Host: host, Methods: []types.CastMethod{m}})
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
