// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
)

// Arming lists "TV's browser"; casting to it gives the page the file and
// the HLS transcoder on the gateway; controls reach the page; the page's
// reports read as status.
func TestBrowserTarget_ThroughCastingAPI(t *testing.T) {
	devicesMu.Lock()
	deviceCache = []CastingDevice{}
	deviceClients = nil
	deviceCachAt = time.Now()
	devicesMu.Unlock()
	s := newCastingTestServer(t)
	s.cfg.SelfURL = "http://127.0.0.1:11470"
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		seg := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
		if seg[0] == "cast" {
			s.handleCast(w, req, seg)
		} else {
			s.handleCasting(w, req, seg)
		}
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	s.cfg.EnableDLNA = true
	if code, out := call(http.MethodPost, "/cast/browser", ""); code != 200 || !strings.HasSuffix(out["url"].(string), "/") {
		t.Fatalf("arm: %d %v", code, out)
	}
	req := httptest.NewRequest(http.MethodGet, "/casting", nil)
	w := httptest.NewRecorder()
	s.handleCasting(w, req, []string{"casting"})
	if !strings.Contains(w.Body.String(), `"type":"tv","kind":"browser"`) {
		t.Fatalf("not listed: %s", w.Body.String())
	}
	ih := "0123456789abcdef0123456789abcdef01234567"
	if code, out := call(http.MethodPost, "/casting/browser/player", `{"source":"http://127.0.0.1:11470/`+ih+`/0","time":30000}`); code != 200 {
		t.Fatalf("load: %d %v", code, out)
	}
	token, _ := s.cast.gateway.Browser().Armed()
	poll := func(q string) map[string]any {
		res, err := http.Get(s.cast.gateway.Base() + "/c/" + token + "/tv/poll" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		var out map[string]any
		_ = json.Unmarshal(body, &out)
		return out
	}
	media := poll("?seq=0")["media"].(map[string]any)
	if !strings.Contains(media["hls"].(string), "/hlsv2/cast-") || !strings.Contains(media["direct"].(string), "/"+ih+"/0") || media["start"] != 30.0 {
		t.Fatalf("media: %v", media)
	}
	call(http.MethodPost, "/casting/browser/player/pause", "")
	if c := poll("?seq=1&time=31&paused=1&duration=100")["cmds"].([]any); len(c) != 1 || c[0].(map[string]any)["action"] != "pause" {
		t.Fatalf("cmds: %v", c)
	}
	if _, st := call(http.MethodGet, "/casting/browser/player/status", ""); st["state"] != "PAUSED_PLAYBACK" || st["relTime"] != "00:00:31" {
		t.Fatalf("status: %v", st)
	}
	if code, _ := call(http.MethodDelete, "/cast/browser", ""); code != 204 {
		t.Fatalf("disarm: %d", code)
	}
}

// An LG TV found by DLNA is listed again "via its browser"; casting there
// opens the page on the TV by SSAP and plays on the browser target.
func TestLG_ViaItsBrowser(t *testing.T) {
	opened := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			reply := map[string]any{"type": "registered", "id": m["id"], "payload": map[string]any{"client-key": "k"}}
			if m["type"] == "request" {
				opened <- m["payload"].(map[string]any)["target"].(string)
				reply = map[string]any{"type": "response", "id": m["id"], "payload": map[string]any{"returnValue": true}}
			}
			out, _ := json.Marshal(reply)
			_ = c.Write(r.Context(), websocket.MessageText, out)
		}
	}))
	defer srv.Close()
	saved := cast.LGEndpoints
	cast.LGEndpoints = func(string) []string { return []string{strings.Replace(srv.URL, "http", "ws", 1)} }
	defer func() { cast.LGEndpoints = saved }()

	devicesMu.Lock()
	deviceCache = []CastingDevice{{ID: "uuid:lg", Name: "[LG] webOS TV OLED55C1", Kind: "dlna", Type: "tv", Location: "http://192.168.0.77:1373/"}}
	deviceClients = nil
	deviceCachAt = time.Now()
	devicesMu.Unlock()
	s := newCastingTestServer(t)
	s.cfg.SelfURL = "http://127.0.0.1:11470"
	s.cast.lgKeys = cast.NewLGKeys(t.TempDir() + "/lg-keys.json")
	var lg *CastingDevice
	for _, d := range s.castDevices() {
		if d.Kind == lgType {
			d := d
			lg = &d
		}
	}
	if lg == nil || lg.ID != "lg:192.168.0.77" || !strings.Contains(lg.Name, "via its browser") {
		t.Fatalf("LG not listed: %+v", s.castDevices())
	}
	req := newCastingPlayerRequest(lg.ID, `{"source":"http://127.0.0.1:11470/0123456789abcdef0123456789abcdef01234567/0","time":0}`)
	w := httptest.NewRecorder()
	s.handlePlayerControl(w, req, castingSeg(req))
	if w.Code != 200 {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	if page := <-opened; page != s.cast.gateway.Base()+"/" {
		t.Fatalf("opened %q", page)
	}
	if st := s.cast.gateway.Browser().Status(); st.State != "TRANSITIONING" {
		t.Fatalf("browser target not loaded: %+v", st)
	}
}

func TestLGNameNeedsAWord(t *testing.T) {
	for name, want := range map[string]bool{"[LG] webOS TV OLED55C1": true, "LG TV": true, "webOS 6": true, "Kodi (Olga's room)": false, "Bulgarian box": false} {
		if lgName.MatchString(name) != want {
			t.Errorf("%q: want %v", name, want)
		}
	}
}
