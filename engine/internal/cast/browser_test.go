package cast

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func get(g *Gateway, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

// The page exists only while armed; its poll carries the token, returns the
// media and commands, and the page's reports become the status.
func TestBrowserTarget(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	b := g.Browser()
	if w := get(g, "/"); w.Code != 404 {
		t.Fatalf("page served unarmed: %d", w.Code)
	}
	u, err := b.Arm()
	if err != nil || u != g.Base()+"/" {
		t.Fatalf("arm: %q %v", u, err)
	}
	page := get(g, "/")
	token, _ := b.Armed()
	if page.Code != 200 || !strings.Contains(page.Body.String(), `"/c/`+token+`/tv/poll"`) {
		t.Fatalf("page: %d %s", page.Code, page.Body.String()[:200])
	}
	if w := get(g, "/c/"+strings.Repeat("0", 32)+"/tv/poll"); w.Code != 404 {
		t.Fatalf("poll without the token: %d", w.Code)
	}
	if st := b.Status(); st.State != "STOPPED" {
		t.Fatalf("status before load: %+v", st)
	}

	b.Load(BrowserMedia{Direct: "http://lan/x.mkv", HLS: "http://lan/m.m3u8", Title: "Sintel", Start: 60})
	poll := func(q string) map[string]any {
		w := get(g, "/c/"+token+"/tv/poll"+q)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	r := poll("?seq=0")
	if r["seq"] != 1.0 || r["media"].(map[string]any)["hls"] != "http://lan/m.m3u8" {
		t.Fatalf("poll: %v", r)
	}
	if st := b.Status(); st.State != "TRANSITIONING" {
		t.Fatalf("status before the page plays: %+v", st)
	}
	poll("?seq=1&time=61.5&paused=0&duration=888")
	if st := b.Status(); st.State != "PLAYING" || st.Time != 61.5 || st.Duration != 888 {
		t.Fatalf("status: %+v", st)
	}
	b.Command("pause", 0)
	b.Command("seek", 300)
	cmds := poll("?seq=1&time=62&paused=1")["cmds"].([]any)
	if len(cmds) != 2 || cmds[0].(map[string]any)["action"] != "pause" || cmds[1].(map[string]any)["action"] != "seek" || cmds[1].(map[string]any)["seq"] != 2.0 {
		t.Fatalf("cmds: %v", cmds)
	}
	if st := b.Status(); st.State != "PAUSED_PLAYBACK" {
		t.Fatalf("paused status: %+v", st)
	}
	// A report for older media doesn't move the status.
	b.Load(BrowserMedia{Direct: "http://lan/y.mp4"})
	poll("?seq=1&time=500&paused=0")
	if st := b.Status(); st.Time == 500 {
		t.Fatalf("stale report applied: %+v", st)
	}
	// Stop: the page gets a new sequence with no media, so it stops playing.
	b.Command("stop", 0)
	if r := poll("?seq=2&time=10&paused=0"); r["seq"] != 3.0 || r["media"] != nil {
		t.Fatalf("stop not seen by the page: %v", r)
	}
	b.Disarm()
	if w := get(g, "/"); w.Code != 404 {
		t.Fatalf("page served after disarm: %d", w.Code)
	}
}

func TestBrowserDisarmsWhenIdle(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	now := time.Now()
	g.now = func() time.Time { return now }
	if _, err := g.Browser().Arm(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(BrowserIdle + time.Minute)
	if _, armed := g.Browser().Armed(); armed {
		t.Fatal("still armed after the idle time")
	}
}
