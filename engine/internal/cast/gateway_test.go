package cast

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const ih = "0123456789abcdef0123456789abcdef01234567"

// inner echoes what the engine's handler would see.
func echo() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rg := r.Header.Get("Range"); rg != "" {
			w.Header().Set("X-Range", rg)
		}
		_, _ = io.WriteString(w, r.Host+" "+r.URL.RequestURI())
	})
}

func newTestGateway() *Gateway {
	g := NewGateway(echo(), "http://127.0.0.1:11470", 0)
	g.lanIP = func() (net.IP, error) { return net.IPv4(127, 0, 0, 1), nil }
	return g
}

func TestAllowedOnlyMedia(t *testing.T) {
	for path, want := range map[string]bool{
		"/" + ih + "/0":                 true,
		"/" + ih + "/3/Movie.mkv":       true,
		"/hlsv2/abc/master.m3u8":        true,
		"/subtitles.vtt":                true,
		"/" + ih + "/stats.json":        false,
		"/" + ih + "/create":            false,
		"/" + ih + "/remove":            false,
		"/settings":                     false,
		"/proxy/d=http%3A%2F%2Fx/y":     false,
		"/state":                        false,
		"/casting":                      false,
		"/downloads":                    false,
		"/hlsv2":                        false,
		"/subtitles.vtt/../../settings": false,
		"/" + ih + "/0/../../settings":  false,
		"/" + ih + "/0/%2e%2e/settings": false,
		"/" + ih + "//0":                false,
	} {
		if got := Allowed(path); got != want {
			t.Errorf("Allowed(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestPublishRewritesEngineURLsOnly(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	tok := g.NewToken()
	got, err := g.Publish("http://127.0.0.1:11470/"+ih+"/1?tr=x", tok)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, g.Base()+"/c/"+tok+"/"+ih+"/1?tr=x") {
		t.Fatalf("published %q (base %q)", got, g.Base())
	}
	if out, _ := g.Publish("http://localhost:11470/"+ih+"/1", tok); !strings.Contains(out, "/c/"+tok+"/") {
		t.Fatalf("localhost not published: %q", out)
	}
	remote := "https://cdn.example/video.mp4"
	if out, err := g.Publish(remote, tok); err != nil || out != remote {
		t.Fatalf("remote URL changed: %q %v", out, err)
	}
	if _, err := g.Publish("http://127.0.0.1:11470/settings", tok); err == nil {
		t.Fatal("published the API")
	}
	if _, err := g.Publish("file:///etc/passwd", tok); err == nil {
		t.Fatal("published a file URL")
	}
}

func TestServeNeedsTokenAndMediaPath(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	tok := g.NewToken()
	get := func(path string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	ok := get("/c/"+tok+"/"+ih+"/0", map[string]string{"Range": "bytes=10-", "Origin": "http://evil"})
	if ok.Code != 200 || ok.Body.String() != "127.0.0.1:11470 /"+ih+"/0" || ok.Header().Get("X-Range") != "bytes=10-" {
		t.Fatalf("media: %d %q %q", ok.Code, ok.Body.String(), ok.Header().Get("X-Range"))
	}
	for _, path := range []string{
		"/c/" + strings.Repeat("0", 32) + "/" + ih + "/0", // unknown token
		"/c/" + tok + "/settings",
		"/c/" + tok + "/" + ih + "/stats.json",
		"/" + ih + "/0", // no token
		"/c/" + tok + "/proxy/d=x/y",
	} {
		if w := get(path, nil); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	post := httptest.NewRequest(http.MethodPost, "/c/"+tok+"/"+ih+"/0", nil)
	w := httptest.NewRecorder()
	g.ServeHTTP(w, post)
	if w.Code != 404 {
		t.Fatalf("POST passed: %d", w.Code)
	}
}

func TestTokensExpireAndTheListenerCloses(t *testing.T) {
	g := newTestGateway()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	g.now = func() time.Time { return now }
	tok := g.NewToken()
	if _, err := g.Publish("http://127.0.0.1:11470/"+ih+"/0", tok); err != nil {
		t.Fatal(err)
	}
	now = now.Add(TokenTTL + time.Minute)
	if g.use(tok) {
		t.Fatal("expired token still works")
	}
	g.mu.Lock()
	g.expireLocked()
	if len(g.tokens) == 0 {
		g.closeLocked()
	}
	g.mu.Unlock()
	if g.Base() != "" {
		t.Fatal("listener still open")
	}
}

func TestListenerServesOverTCP(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	tok := g.NewToken()
	u, err := g.Publish("http://127.0.0.1:11470/"+ih+"/2", tok)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || string(body) != "127.0.0.1:11470 /"+ih+"/2" {
		t.Fatalf("%d %q", res.StatusCode, body)
	}
}
