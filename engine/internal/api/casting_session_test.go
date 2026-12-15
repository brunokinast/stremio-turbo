// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/huin/goupnp/dcps/av1"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// fastSessions makes the session poll and its limits test-sized.
func fastSessions(t *testing.T) {
	t.Helper()
	p, n, u := castPollEvery.get(), castNoStart.get(), castUnreachable.get()
	castPollEvery.set(20 * time.Millisecond)
	castNoStart.set(300 * time.Millisecond)
	castUnreachable.set(200 * time.Millisecond)
	t.Cleanup(func() { castPollEvery.set(p); castNoStart.set(n); castUnreachable.set(u) })
}

// position is a GetPositionInfo answer; no RelCount/AbsCount, as a Samsung
// TV that sends them empty would (goupnp's typed call failed on those).
func position(uri, rel string) string {
	return "<Track>1</Track><TrackDuration>01:00:00</TrackDuration><TrackMetaData></TrackMetaData><TrackURI>" + uri +
		"</TrackURI><RelTime>" + rel + "</RelTime><AbsTime>" + rel + "</AbsTime><RelCount></RelCount><AbsCount></AbsCount>"
}

func (r *soapRecorder) set(state, pos string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state = state
	if r.reply == nil {
		r.reply = map[string]string{}
	}
	r.reply["GetPositionInfo"] = pos
}

func waitSession(t *testing.T, s *server, want types.CastStatus) types.CastSession {
	t.Helper()
	var last *types.CastSession
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		s.cast.sessions.mu.Lock()
		if s.cast.sessions.cur != nil {
			cs := *s.cast.sessions.cur
			last = &cs
		}
		s.cast.sessions.mu.Unlock()
		if last != nil && last.Status == want {
			return *last
		}
	}
	t.Fatalf("session never %s: %+v", want, last)
	return types.CastSession{}
}

func castCmd(t *testing.T, s *server, devID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := newCastingPlayerRequest(devID, body)
	w := httptest.NewRecorder()
	s.handlePlayerControl(w, req, castingSeg(req))
	return w
}

const castSrc = "http://example.com/movie.mp4"

func newSessionTV(t *testing.T, id string) (*server, *soapRecorder, func()) {
	t.Helper()
	fastSessions(t)
	rec := &soapRecorder{}
	rec.set("TRANSITIONING", position("", "00:00:00"))
	client, closeSrv := newFakeAVTransport(t, rec)
	seedCastingDevice(CastingDevice{ID: id, Name: "Living room TV", Kind: "dlna", Type: "tv", Location: "http://192.168.0.50:9197/dmr"}, client)
	return newCastingTestServer(t), rec, closeSrv
}

// A load starts a session; the TV's own status moves it (position, pause),
// and the TV stopping by itself ends it.
func TestCastSession_FollowsTheTV(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-session")
	defer closeSrv()
	if w := castCmd(t, s, "dev-session", `{"source":"`+castSrc+`","title":"Sintel"}`); w.Code != http.StatusOK {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	cs := waitSession(t, s, types.CastConnecting)
	if cs.Title != "Sintel" || cs.Name != "Living room TV" || cs.Kind != "dlna" {
		t.Errorf("session = %+v", cs)
	}
	rec.set("PLAYING", position(castSrc, "00:01:30"))
	cs = waitSession(t, s, types.CastPlaying)
	for end := time.Now().Add(time.Second); cs.Position != 90 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		cs = waitSession(t, s, types.CastPlaying)
	}
	if cs.Position != 90 || cs.Duration != 3600 {
		t.Errorf("position %v / %v; want 90 / 3600", cs.Position, cs.Duration)
	}
	rec.set("PAUSED_PLAYBACK", position(castSrc, "00:01:31"))
	waitSession(t, s, types.CastPaused)
	// The TV's remote stops it mid-film (the TV reports 0:00 then): stopped
	// there, not the end (review UI H1).
	rec.set("STOPPED", position("", "00:00:00"))
	if cs := waitSession(t, s, types.CastStoppedOnTV); cs.Position != 91 {
		t.Errorf("stopped at %v; want 91", cs.Position)
	}

	st, live := s.castState()
	if live || st.Session == nil || st.Session.Status != types.CastStoppedOnTV {
		t.Errorf("state session = %+v (live %v); want the stopped one, not live", st.Session, live)
	}
}

// Played to the end, the TV stops by itself: ended.
func TestCastSession_Ends(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-ends")
	defer closeSrv()
	castCmd(t, s, "dev-ends", `{"source":"`+castSrc+`"}`)
	rec.set("PLAYING", position(castSrc, "00:59:50"))
	waitSession(t, s, types.CastPlaying)
	rec.set("STOPPED", position("", "00:00:00"))
	waitSession(t, s, types.CastEnded)
}

// Another app or phone takes the TV: the session ends as taken.
func TestCastSession_Taken(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-taken")
	defer closeSrv()
	castCmd(t, s, "dev-taken", `{"source":"`+castSrc+`"}`)
	rec.set("PLAYING", position(castSrc, "00:00:05"))
	waitSession(t, s, types.CastPlaying)
	rec.set("PLAYING", position("http://192.168.0.9:8200/other.mkv", "00:00:01"))
	waitSession(t, s, types.CastTaken)
}

// Stop ends the session as stopped; the poll ends with it.
func TestCastSession_Stop(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-stop")
	defer closeSrv()
	castCmd(t, s, "dev-stop", `{"source":"`+castSrc+`"}`)
	rec.set("PLAYING", position(castSrc, "00:00:05"))
	waitSession(t, s, types.CastPlaying)
	castCmd(t, s, "dev-stop", `{"source":null}`)
	waitSession(t, s, types.CastStopped)
}

// A TV that never starts fails as tv_no_start; one that stops answering, as
// tv_unreachable.
func TestCastSession_Failures(t *testing.T) {
	s, rec0, closeSrv := newSessionTV(t, "dev-nostart")
	defer closeSrv()
	castCmd(t, s, "dev-nostart", `{"source":"`+castSrc+`"}`)
	rec0.set("TRANSITIONING", position(castSrc, "00:00:00")) // took Play, never starts
	if cs := waitSession(t, s, types.CastFailed); cs.Error != codeTVNoStart {
		t.Errorf("error = %q; want %s", cs.Error, codeTVNoStart)
	}

	s, rec, closeSrv2 := newSessionTV(t, "dev-gone")
	castCmd(t, s, "dev-gone", `{"source":"`+castSrc+`"}`)
	rec.set("PLAYING", position(castSrc, "00:00:05"))
	waitSession(t, s, types.CastPlaying)
	closeSrv2()
	if cs := waitSession(t, s, types.CastFailed); cs.Error != codeTVUnreachable {
		t.Errorf("error = %q; want %s", cs.Error, codeTVUnreachable)
	}
}

// A refused load answers a reason code, and the session says why.
func TestCastSession_RefusedLoad(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-refuse")
	defer closeSrv()
	rec.fail = map[string]int{"SetAVTransportURI": 99}
	w := castCmd(t, s, "dev-refuse", `{"source":"`+castSrc+`"}`)
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), `"code":"tv_refused"`) {
		t.Fatalf("load: %d %s; want 502 tv_refused", w.Code, w.Body.String())
	}
	if cs := waitSession(t, s, types.CastFailed); cs.Error != codeTVRefused {
		t.Errorf("error = %q; want tv_refused", cs.Error)
	}
	if w := castCmd(t, s, "nobody", `{"source":"`+castSrc+`"}`); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"code":"device_gone"`) {
		t.Errorf("unknown device: %d %s; want 404 device_gone", w.Code, w.Body.String())
	}
}

// Discovery rounds merge: a TV one round misses stays until unseen for
// deviceKeep, so a command doesn't find it gone.
// A TV that restarted answers on another port: the load that can't reach
// the listed address searches again and plays where the TV is now.
func TestCastLoad_FollowsAMovedTV(t *testing.T) {
	fastSessions(t)
	rec := &soapRecorder{}
	rec.set("TRANSITIONING", position("", "00:00:00"))
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	gone, closeGone := newFakeAVTransport(t, &soapRecorder{})
	closeGone() // the old port: nothing answers there now
	seedCastingDevice(CastingDevice{ID: "dev-moved", Name: "Living room TV", Kind: "dlna", Type: "tv", Location: "http://192.168.0.50:9197/dmr"}, gone)
	searched := 0
	old := rediscover
	rediscover = func(time.Duration) {
		searched++
		seedCastingDevice(CastingDevice{ID: "dev-moved", Name: "Living room TV", Kind: "dlna", Type: "tv", Location: "http://192.168.0.50:9198/dmr"}, client)
	}
	t.Cleanup(func() { rediscover = old })
	s := newCastingTestServer(t)
	if w := castCmd(t, s, "dev-moved", `{"source":"`+castSrc+`"}`); w.Code != http.StatusOK {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	if searched != 1 || !slices.Contains(rec.snapshot(), "SetAVTransportURI") {
		t.Fatalf("searched %d times; the moved TV saw the load: %v", searched, slices.Contains(rec.snapshot(), "SetAVTransportURI"))
	}
	waitSession(t, s, types.CastConnecting)
}

func TestMergeDevices_KeepsMissedTVs(t *testing.T) {
	devicesMu.Lock()
	deviceCache, deviceClients, deviceSeen = nil, nil, nil
	devicesMu.Unlock()
	a := CastingDevice{ID: "a", Kind: "dlna"}
	b := CastingDevice{ID: "b", Kind: "dlna"}
	t0 := time.Now()
	mergeDevices([]CastingDevice{a, b}, map[string]*av1.AVTransport1{"a": {}, "b": {}}, t0)
	mergeDevices([]CastingDevice{a}, map[string]*av1.AVTransport1{"a": {}}, t0.Add(time.Minute))
	devicesMu.RLock()
	n, client := len(deviceCache), deviceClients["b"]
	devicesMu.RUnlock()
	if n != 2 || client == nil {
		t.Fatalf("after one miss: %d devices, b's client %v; want both kept", n, client)
	}
	mergeDevices([]CastingDevice{a}, nil, t0.Add(deviceKeep+time.Second))
	devicesMu.RLock()
	ids := []string{}
	for _, d := range deviceCache {
		ids = append(ids, d.ID)
	}
	devicesMu.RUnlock()
	if strings.Join(ids, ",") != "a" {
		t.Errorf("after deviceKeep: %v; want only a", ids)
	}
}

// One TV answering DLNA and Google Cast is one entry, its own player first;
// the TV's browser has no address and stays its own entry.
func TestCastState_MergesByHost(t *testing.T) {
	s := newCastingTestServer(t)
	devicesMu.Lock()
	deviceCache = []CastingDevice{
		{ID: "googlecast:x", Name: "Living room TV", Kind: googleCastType, Type: "chromecast", Location: "googlecast://192.168.0.50:8009"},
		{ID: "uuid:dmr", Name: "[TV] Samsung AU7700", Model: "UE55AU7700", Kind: "dlna", Type: "tv", Location: "http://192.168.0.50:9197/dmr"},
		{ID: "uuid:other", Name: "Kodi", Kind: "dlna", Type: "tv", Location: "http://192.168.0.60:1234/"},
	}
	deviceCachAt = time.Now()
	devicesMu.Unlock()
	st, _ := s.castState()
	if len(st.Devices) != 2 {
		t.Fatalf("devices = %+v; want 2", st.Devices)
	}
	tv := st.Devices[0]
	if tv.Host != "192.168.0.50" || tv.Name != "[TV] Samsung AU7700" || tv.ID != "uuid:dmr" ||
		len(tv.Methods) != 2 || tv.Methods[0].Kind != "dlna" || tv.Methods[1].Kind != googleCastType {
		t.Errorf("merged TV = %+v", tv)
	}
}

func TestTVErrCode(t *testing.T) {
	for msg, want := range map[string]string{
		`goupnp: error performing SOAP HTTP request: Post "http://192.168.0.124:60387/ctl": dial tcp 192.168.0.124:60387: connectex: No connection could be made because the target machine actively refused it.`: codeTVUnreachable,
		`goupnp: error performing SOAP HTTP request: Post "http://tv/ctl": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`:                                                            codeTVUnreachable,
		`goupnp: SOAP request got HTTP 500 Internal Server Error`: codeTVRefused,
	} {
		if got := tvErrCode(errors.New(msg)); got != want {
			t.Errorf("tvErrCode(%q) = %s; want %s", msg, got, want)
		}
	}
}

// A TV that can't play the load says so in seconds (STOPPED with
// ERROR_OCCURRED, Samsung ~3 s after Play): with no other format left the
// session fails at once, with the TV's own reason, not after castNoStart.
func TestCastSession_TVErrorFailsFast(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-error")
	defer closeSrv()
	castNoStart.set(time.Hour)
	rec.mu.Lock()
	rec.reply["X_GetStoppedReason"] = "<StoppedReason>STOPPED_ERROR</StoppedReason><StoppedReasonData>ERR_NOT_SUPPORTED_FORMAT</StoppedReasonData>"
	rec.mu.Unlock()
	castCmd(t, s, "dev-error", `{"source":"`+castSrc+`"}`)
	rec.mu.Lock()
	rec.state, rec.status = "STOPPED", "ERROR_OCCURRED"
	rec.mu.Unlock()
	cs := waitSession(t, s, types.CastFailed)
	if cs.Error != codeTVUnsupported {
		t.Errorf("error %q; want %q", cs.Error, codeTVUnsupported)
	}
}

// A converted copy goes when the TV fails the original: the session names
// it (format, formatReason "refused") and keeps going.
func TestCastSession_TVErrorTriesTheNextFormat(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-next")
	defer closeSrv()
	castNoStart.set(time.Hour)
	s.cast.gateway.UseFFmpeg("ffmpeg-fake", "libx264")
	src := "http://127.0.0.1:11470/0123456789abcdef0123456789abcdef01234567/0"
	if w := castCmd(t, s, "dev-next", `{"source":"`+src+`"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"format":"original"`) {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	rec.mu.Lock()
	rec.state, rec.status = "STOPPED", "ERROR_OCCURRED"
	rec.mu.Unlock()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if strings.Contains(rec.bodyOf("SetAVTransportURI"), "/tx/ts-remux/") {
			break
		}
	}
	rec.mu.Lock()
	rec.status = "OK"
	rec.mu.Unlock()
	if !strings.Contains(rec.bodyOf("SetAVTransportURI"), "/tx/ts-remux/") {
		t.Fatalf("no converted copy loaded: %s", rec.bodyOf("SetAVTransportURI"))
	}
	cs := waitSession(t, s, types.CastPlaying)
	if cs.Format != "ts-remux" || cs.FormatReason != reasonRefused {
		t.Errorf("session %+v; want ts-remux, refused", cs)
	}
}

// A poll of the cast a newer load replaced can't move the TV down the
// ladder: its advance sees it's no longer the TV's cast, in the TV's lane,
// and loads nothing (review M2).
func TestCastSession_StaleAdvanceLoadsNothing(t *testing.T) {
	s, rec, closeSrv := newSessionTV(t, "dev-stale")
	defer closeSrv()
	castCmd(t, s, "dev-stale", `{"source":"`+castSrc+`","title":"A"}`)
	a := waitSession(t, s, types.CastConnecting)
	castCmd(t, s, "dev-stale", `{"source":"http://example.com/b.mp4","title":"B"}`)
	b := waitSession(t, s, types.CastConnecting)
	if b.ID == a.ID || b.Title != "B" {
		t.Fatalf("second load: %+v", b)
	}
	loads := func() int {
		n := 0
		for _, c := range rec.snapshot() {
			if c == "SetAVTransportURI" {
				n++
			}
		}
		return n
	}
	before := loads()
	dev := s.castDevice("dev-stale")
	if s.cast.sessions.advance(s, *dev, a.ID) {
		t.Fatal("the replaced cast's advance went on")
	}
	if n := loads(); n != before {
		t.Fatalf("the replaced cast loaded %d more times", n-before)
	}
	if cs := waitSession(t, s, types.CastConnecting); cs.ID != b.ID || cs.Format != "original" {
		t.Fatalf("the TV's cast is now %+v", cs)
	}
}

// stopKind: a stop near the end (or with no duration) is the end.
func TestStopKind(t *testing.T) {
	for _, c := range []struct {
		pos, dur float64
		want     types.CastStatus
	}{{91, 3600, types.CastStoppedOnTV}, {3590, 3600, types.CastEnded}, {10, 0, types.CastEnded}} {
		if got := stopKind(c.pos, c.dur); got != c.want {
			t.Errorf("stopKind(%v, %v) = %s; want %s", c.pos, c.dur, got, c.want)
		}
	}
}

// A remote source reaches the TV with the subtitles the engine added: still
// ours, not "taken" (found with castrepro and an add-on's subtitles).
func TestOursIgnoresTheAddedQuery(t *testing.T) {
	c := &casting{gateway: newCastingTestServer(t).cast.gateway}
	src := "http://192.168.0.9:8000/film.mp4"
	if !c.ours(src+"?subtitles=http%3A%2F%2Fx%2Fs.srt", src) {
		t.Fatal("the source with its subtitles query isn't ours")
	}
	if c.ours("http://192.168.0.9:8000/other.mp4", src) {
		t.Fatal("another file is ours")
	}
}
