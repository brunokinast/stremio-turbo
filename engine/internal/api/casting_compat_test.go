// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

// Package api — regression tests for COMPAT-2 and CAST-2
// (see review REVIEW-2026-09-22.md): core's null-source Stop and bare
// CastingSubtitles body must not be silently treated as "status", and
// castingLoad must seek to a resume position ("time", ms) after Play.
package api

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/av1"
	"github.com/huin/goupnp/soap"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// soapRecorder is a minimal fake AVTransport:1 SOAP endpoint. It records the
// action name (from the SOAPACTION header) and raw request body for every
// call, and answers every action with an empty-but-valid SOAP envelope.
// That's sufficient for every action castingLoad/castingSeek/castingStop
// issue: SetAVTransportURICtx, PlayCtx, SeekCtx and StopCtx all pass a nil
// outAction to PerformActionCtx, so the response body content is never
// unmarshalled for them.
type soapRecorder struct {
	mu    sync.Mutex
	calls []string
	body  map[string]string // action -> raw request body (last call wins)
	// optional, set before use: inner response XML per action, and actions
	// that fail until their count runs out
	reply map[string]string
	fail  map[string]int
	// state, when set, is the transport state GetTransportInfo answers; Play
	// and Pause change it like a renderer would
	state string
	// status is GetTransportInfo's CurrentTransportStatus ("" answers OK)
	status string
}

func (r *soapRecorder) actionOf(soapAction string) string {
	// SOAPACTION header looks like `"urn:schemas-upnp-org:service:AVTransport:1#Play"`.
	if i := strings.LastIndexByte(soapAction, '#'); i >= 0 {
		return strings.TrimSuffix(soapAction[i+1:], `"`)
	}
	return soapAction
}

func (r *soapRecorder) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		action := r.actionOf(req.Header.Get("SOAPACTION"))
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.calls = append(r.calls, action)
		if r.body == nil {
			r.body = map[string]string{}
		}
		r.body[action] = string(body)
		failing := r.fail[action] > 0
		if failing {
			r.fail[action]--
		}
		inner := r.reply[action]
		if r.state != "" && !failing {
			switch action {
			case "Play":
				r.state = "PLAYING"
			case "Pause":
				r.state = "PAUSED_PLAYBACK"
			case "GetTransportInfo":
				status := r.status
				if status == "" {
					status = "OK"
				}
				inner = "<CurrentTransportState>" + r.state + "</CurrentTransportState><CurrentTransportStatus>" + status + "</CurrentTransportStatus><CurrentSpeed>1</CurrentSpeed>"
			}
		}
		r.mu.Unlock()

		w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
		if failing {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`<?xml version="1.0"?>` +
				`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">` +
				`<s:Body><s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>501</errorCode><errorDescription>Action Failed</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`))
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?>` +
			`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">` +
			`<s:Body><u:` + action + `Response xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">` + inner + `</u:` + action + `Response></s:Body></s:Envelope>`))
	}
}

func (r *soapRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.calls))
	copy(out, r.calls)
	return out
}

func (r *soapRecorder) bodyOf(action string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.body[action]
}

func containsAction(calls []string, action string) bool {
	for _, c := range calls {
		if c == action {
			return true
		}
	}
	return false
}

// newFakeAVTransport builds an *av1.AVTransport1 whose SOAP calls go to an
// httptest server driven by rec. Generated goupnp methods only ever touch
// client.SOAPClient (see PerformActionCtx in goupnp/soap), so RootDevice and
// Service are left nil.
func newFakeAVTransport(t *testing.T, rec *soapRecorder) (*av1.AVTransport1, func()) {
	t.Helper()
	srv := httptest.NewServer(rec.handler())
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	client := &av1.AVTransport1{
		ServiceClient: goupnp.ServiceClient{SOAPClient: soap.NewSOAPClient(*u)},
	}
	return client, srv.Close
}

// seedCastingDevice registers dev/client in the package-level discovery
// cache so handlePlayerControl finds it without running real SSDP discovery.
func seedCastingDevice(dev CastingDevice, client *av1.AVTransport1) {
	devicesMu.Lock()
	deviceCache = []CastingDevice{dev}
	deviceClients = map[string]*av1.AVTransport1{dev.ID: client}
	deviceCachAt = time.Now()
	devicesMu.Unlock()
}

// newCastingTestServer is a server with just the casting gateway, listening
// on loopback.
func newCastingTestServer(t *testing.T) *server {
	t.Helper()
	// No real ffmpeg: its H.264 check would race the tests' own UseFFmpeg,
	// and the tests' "ffmpeg-fake" makes file probes fail at once.
	lookFFmpeg = func(string) (string, error) { return "", exec.ErrNotFound }
	c := newCasting(http.NotFoundHandler(), types.Config{SelfURL: "http://127.0.0.1:11470"})
	c.gateway.UseAddress(func() (net.IP, error) { return net.IPv4(127, 0, 0, 1), nil })
	t.Cleanup(c.gateway.Close)
	resumeWait.set(50 * time.Millisecond)
	resumeCheck.set(10 * time.Millisecond)
	return &server{cast: c}
}

// waitFor waits until rec has seen action (the resume seek runs once the TV plays).
func waitFor(t *testing.T, rec *soapRecorder, action string) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if slices.Contains(rec.snapshot(), action) {
			return
		}
	}
	t.Fatalf("no %s: %v", action, rec.snapshot())
}

func newCastingPlayerRequest(devID, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/casting/"+devID+"/player", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func castingSeg(req *http.Request) []string {
	return strings.Split(strings.Trim(req.URL.Path, "/"), "/")
}

func TestCastingLoad_NullSourceIsStop(t *testing.T) {
	rec := &soapRecorder{}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-null-stop", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)

	req := newCastingPlayerRequest(dev.ID, `{"source":null}`)
	w := httptest.NewRecorder()
	s := newCastingTestServer(t)
	s.handlePlayerControl(w, req, castingSeg(req))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200, body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"action":"stop"`) {
		t.Errorf("body = %s; want action=stop", w.Body.String())
	}
	calls := rec.snapshot()
	if !containsAction(calls, "Stop") {
		t.Errorf("calls = %v; want Stop", calls)
	}
	if containsAction(calls, "SetAVTransportURI") || containsAction(calls, "Play") {
		t.Errorf("calls = %v; null source must not load/play", calls)
	}
}

func TestCastingSubtitles_NotTreatedAsStatus(t *testing.T) {
	rec := &soapRecorder{}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-subs", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)

	req := newCastingPlayerRequest(dev.ID, `{"subtitlesSrc":"http://example.com/subs.vtt","subtitlesDelay":1500}`)
	w := httptest.NewRecorder()
	s := newCastingTestServer(t)
	s.handlePlayerControl(w, req, castingSeg(req))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200, body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"action":"subtitles"`) {
		t.Errorf("body = %s; want action=subtitles (not status)", w.Body.String())
	}
	calls := rec.snapshot()
	if containsAction(calls, "GetPositionInfo") {
		t.Errorf("calls = %v; subtitles body must not poll GetPositionInfo (that's the status command)", calls)
	}
	if len(calls) != 0 {
		t.Errorf("calls = %v; want no AVTransport action for an unsupported subtitle update", calls)
	}
}

func TestCastingSubtitles_NullSrcAcknowledged(t *testing.T) {
	// A cleared subtitle ({"subtitlesSrc":null,"subtitlesDelay":0}) must
	// resolve via subtitlesDelay's presence, not fall through to "status"
	// just because subtitlesSrc round-trips through castingParams as a
	// present-but-null (empty) value.
	rec := &soapRecorder{}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-subs-null", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)

	req := newCastingPlayerRequest(dev.ID, `{"subtitlesSrc":null,"subtitlesDelay":0}`)
	w := httptest.NewRecorder()
	s := newCastingTestServer(t)
	s.handlePlayerControl(w, req, castingSeg(req))

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"action":"subtitles"`) {
		t.Errorf("status=%d body=%s; want 200 action=subtitles", w.Code, w.Body.String())
	}
}

var seekTargetRx = regexp.MustCompile(`<Target>([^<]*)</Target>`)

func TestCastingLoad_TimeTriggersSeek(t *testing.T) {
	rec := &soapRecorder{}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-resume", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)

	// "time" is milliseconds per core's PlayOnDeviceArgs (runtime/msg/action.rs)
	// and cast_request (streaming_server/casting.rs): 12500 ms = 12.5 s.
	req := newCastingPlayerRequest(dev.ID, `{"source":"http://example.com/movie.mp4","time":12500}`)
	w := httptest.NewRecorder()
	s := newCastingTestServer(t)
	s.handlePlayerControl(w, req, castingSeg(req))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200, body=%s", w.Code, w.Body.String())
	}
	waitFor(t, rec, "Seek")
	// The seek waits for the TV to play: position polls come between.
	calls := slices.DeleteFunc(rec.snapshot(), func(c string) bool { return c == "GetPositionInfo" })
	wantOrder := []string{"SetAVTransportURI", "Play", "Seek"}
	if len(calls) < len(wantOrder) {
		t.Fatalf("calls = %v; want at least %v", calls, wantOrder)
	}
	for i, want := range wantOrder {
		if calls[i] != want {
			t.Errorf("calls[%d] = %q; want %q (full: %v)", i, calls[i], want, calls)
		}
	}
	m := seekTargetRx.FindStringSubmatch(rec.bodyOf("Seek"))
	if m == nil {
		t.Fatalf("Seek request body has no <Target>: %s", rec.bodyOf("Seek"))
	}
	if m[1] != "00:00:12" {
		t.Errorf("seek target = %q; want 00:00:12 (12500ms -> 12.5s truncated)", m[1])
	}
	if !strings.Contains(w.Body.String(), `"seek":"00:00:12"`) {
		t.Errorf("response body = %s; want seek target reported", w.Body.String())
	}
}

func TestCastingLoad_ZeroTimeSkipsSeek(t *testing.T) {
	rec := &soapRecorder{}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-fresh", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)

	req := newCastingPlayerRequest(dev.ID, `{"source":"http://example.com/movie.mp4","time":0}`)
	w := httptest.NewRecorder()
	s := newCastingTestServer(t)
	s.handlePlayerControl(w, req, castingSeg(req))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200, body=%s", w.Code, w.Body.String())
	}
	calls := rec.snapshot()
	if containsAction(calls, "Seek") {
		t.Errorf("calls = %v; time=0 must not seek", calls)
	}
}

// The TV gets the engine's file through the LAN gateway (it can't reach
// 127.0.0.1), with DLNA protocolInfo, and a Samsung subtitle sidecar in the
// URL is published too.
func TestCastingLoad_PublishesEngineURLsOnTheLAN(t *testing.T) {
	rec := &soapRecorder{}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-lan", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)
	ih := "0123456789abcdef0123456789abcdef01234567"
	subs := url.QueryEscape("http://127.0.0.1:11470/subtitles.srt?from=x")
	req := newCastingPlayerRequest(dev.ID, `{"source":"http://127.0.0.1:11470/`+ih+`/0?subtitles=`+subs+`","time":0}`)
	w := httptest.NewRecorder()
	s := newCastingTestServer(t)
	s.handlePlayerControl(w, req, castingSeg(req))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	body := rec.bodyOf("SetAVTransportURI")
	base := s.cast.gateway.Base()
	if base == "" || !strings.Contains(body, "<CurrentURI>"+base+"/c/") || !strings.Contains(body, "/"+ih+"/0?subtitles=") {
		t.Fatalf("URI not published (base %q): %s", base, body)
	}
	if !strings.Contains(body, url.QueryEscape(base+"/c/")) {
		t.Errorf("subtitle sidecar not published: %s", body)
	}
	if !strings.Contains(body, `protocolInfo="http-get:*:video/x-matroska:DLNA.ORG_OP=01`) {
		t.Errorf("no protocolInfo in DIDL: %s", body)
	}
	// The API itself is refused.
	req = newCastingPlayerRequest(dev.ID, `{"source":"http://127.0.0.1:11470/settings","time":0}`)
	w = httptest.NewRecorder()
	s.handlePlayerControl(w, req, castingSeg(req))
	if w.Code != http.StatusBadGateway {
		t.Errorf("API URL cast: %d %s", w.Code, w.Body.String())
	}
}

// Subtitles reach the TV: an SRT resource converted by the engine (with the
// delay), Samsung's CaptionInfoEx, all through the gateway; a change while
// casting reloads at the current position, a repeat doesn't.
func TestCastingSubtitles_ReachTheTVAndReloadOnChange(t *testing.T) {
	rec := &soapRecorder{reply: map[string]string{
		"GetPositionInfo": "<Track>1</Track><TrackDuration>00:14:48</TrackDuration><TrackMetaData></TrackMetaData><TrackURI></TrackURI><RelTime>00:02:05</RelTime><AbsTime>00:02:05</AbsTime><RelCount>0</RelCount><AbsCount>0</AbsCount>",
	}}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-subs", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)
	s := newCastingTestServer(t)
	s.cfg.SelfURL = "http://127.0.0.1:11470"
	ih := "0123456789abcdef0123456789abcdef01234567"
	do := func(body string) *httptest.ResponseRecorder {
		req := newCastingPlayerRequest(dev.ID, body)
		w := httptest.NewRecorder()
		s.handlePlayerControl(w, req, castingSeg(req))
		return w
	}
	if w := do(`{"source":"http://127.0.0.1:11470/` + ih + `/0","time":0,"subtitlesSrc":"https://subs.example/en.srt","subtitlesDelay":0}`); w.Code != 200 {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	body := rec.bodyOf("SetAVTransportURI")
	base := s.cast.gateway.Base()
	for _, want := range []string{
		`protocolInfo="http-get:*:text/srt:*"&gt;` + base + `/c/`,
		`sec:CaptionInfoEx sec:type="srt"&gt;` + base + `/c/`,
		"/subtitles.srt?from=https%3A%2F%2Fsubs.example%2Fen.srt",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("DIDL lacks %q: %s", want, body)
		}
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
	if w := do(`{"subtitlesSrc":"https://subs.example/en.srt","subtitlesDelay":0}`); w.Code != 200 || loads() != 1 {
		t.Fatalf("a repeat reloaded: %d loads, %s", loads(), w.Body.String())
	}
	// A minute into the cast, the TV's own position counts.
	s.cast.mu.Lock()
	l := s.cast.loads[dev.ID]
	l.at = l.at.Add(-time.Minute)
	s.cast.loads[dev.ID] = l
	s.cast.mu.Unlock()
	if w := do(`{"subtitlesSrc":"https://subs.example/pt.srt","subtitlesDelay":1500}`); w.Code != 200 || loads() != 2 {
		t.Fatalf("a change didn't reload: %d loads, %s", loads(), w.Body.String())
	}
	if body := rec.bodyOf("SetAVTransportURI"); !strings.Contains(body, "pt.srt%26offset%3D1500") && !strings.Contains(body, "pt.srt&amp;offset=1500") {
		t.Errorf("reload lacks the new subtitles and delay: %s", body)
	}
	waitFor(t, rec, "Seek")
	if m := seekTargetRx.FindStringSubmatch(rec.bodyOf("Seek")); m == nil || m[1] != "00:02:05" {
		t.Errorf("reload didn't return to the TV's position: %v", m)
	}
}

// Kodi and some TVs refuse Seek while paused: the engine plays, seeks and
// pauses again.
func TestCastingSeek_WhilePaused(t *testing.T) {
	rec := &soapRecorder{
		state: "PAUSED_PLAYBACK",
		fail:  map[string]int{"Seek": 1},
	}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-paused", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)
	req := httptest.NewRequest(http.MethodPost, "/casting/"+dev.ID+"/player/seek?time=600", nil)
	w := httptest.NewRecorder()
	newCastingTestServer(t).handlePlayerControl(w, req, castingSeg(req))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	got := strings.Join(rec.snapshot(), ",")
	if got != "Seek,GetTransportInfo,Play,GetTransportInfo,Seek,GetTransportInfo,Pause" {
		t.Fatalf("calls = %s", got)
	}
}

// Core sends the subtitles just after the load, while the TV still reports
// 0:00:00: the reload keeps the resume point.
func TestCastingSubtitles_RightAfterLoadKeepsTheResumePoint(t *testing.T) {
	rec := &soapRecorder{reply: map[string]string{
		"GetPositionInfo": "<Track>1</Track><TrackDuration>0:00:00</TrackDuration><TrackMetaData></TrackMetaData><TrackURI></TrackURI><RelTime>0:00:00</RelTime><AbsTime>0:00:00</AbsTime><RelCount>0</RelCount><AbsCount>0</AbsCount>",
	}}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-early-subs", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)
	s := newCastingTestServer(t)
	s.cfg.SelfURL = "http://127.0.0.1:11470"
	for _, body := range []string{
		`{"source":"http://127.0.0.1:11470/0123456789abcdef0123456789abcdef01234567/0","time":754000}`,
		`{"subtitlesSrc":"https://subs.example/en.srt","subtitlesDelay":0}`,
	} {
		req := newCastingPlayerRequest(dev.ID, body)
		w := httptest.NewRecorder()
		s.handlePlayerControl(w, req, castingSeg(req))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
	waitFor(t, rec, "Seek")
	if m := seekTargetRx.FindStringSubmatch(rec.bodyOf("Seek")); m == nil || m[1] != "00:12:34" {
		t.Fatalf("reload went to %v, want 00:12:34", m)
	}
}

// A TV fetching from the gateway puts "cast" in the state's keepAlive.
func TestCastKeepsTheEngineAlive(t *testing.T) {
	s := newCastingTestServer(t)
	if s.cast.busy() {
		t.Fatal("busy before any cast")
	}
	if _, err := s.cast.publish("dev", "http://127.0.0.1:11470/0123456789abcdef0123456789abcdef01234567/0"); err != nil {
		t.Fatal(err)
	}
	if !s.cast.busy() {
		t.Fatal("not busy right after publishing to a TV")
	}
}
