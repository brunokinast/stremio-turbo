package cast

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	if _, err := g.Publish("http://127.0.0.1:11470/"+ih+"/0", tok); err != nil {
		t.Fatal(err)
	}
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
	if g.Renew(tok) != tok {
		t.Fatal("a live token is kept")
	}
	now = now.Add(TokenTTL + time.Minute)
	if g.use(tok, "", "") {
		t.Fatal("expired token still works")
	}
	if fresh := g.Renew(tok); fresh == tok || !g.use(fresh, "", "") {
		t.Fatal("an expired token is replaced by a working one")
	}
	g.mu.Lock()
	for k := range g.tokens {
		if k != tok {
			delete(g.tokens, k)
		}
	}
	g.mu.Unlock()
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

func TestPickLAN(t *testing.T) {
	cidr := func(s string) net.Addr { ip, n, _ := net.ParseCIDR(s); n.IP = ip; return n }
	hotspot := []net.Addr{cidr("127.0.0.1/8"), cidr("100.71.4.9/30"), cidr("192.168.94.1/24")}
	for _, c := range []struct {
		route net.IP
		addrs []net.Addr
		want  string
	}{
		{net.ParseIP("192.168.0.20"), hotspot, "192.168.0.20"}, // on Wi-Fi: the route's address
		{net.ParseIP("100.71.4.9"), hotspot, "192.168.94.1"},   // sharing mobile data: the hotspot's
		{nil, hotspot, "192.168.94.1"},                         // hotspot without mobile data
		{net.ParseIP("100.71.4.9"), nil, "100.71.4.9"},         // no private address anywhere
		{nil, nil, "<nil>"},
	} {
		if got := pickLAN(c.route, c.addrs).String(); got != c.want {
			t.Errorf("route %v: %s, want %s", c.route, got, c.want)
		}
	}
}

func TestListenerFollowsTheNetwork(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	tok := g.NewToken()
	ip := net.IPv4(127, 0, 0, 1)
	g.lanIP = func() (net.IP, error) { return ip, nil }
	first, err := g.Publish("http://127.0.0.1:11470/"+ih+"/0", tok)
	if err != nil {
		t.Fatal(err)
	}
	ip = net.IPv4(127, 0, 0, 2)
	second, err := g.Publish("http://127.0.0.1:11470/"+ih+"/0", tok)
	if err != nil || !strings.HasPrefix(second, "http://127.0.0.2:") || first == second {
		t.Fatalf("%s then %s %v", first, second, err)
	}
}

func TestUsableIPv4ForTheSearch(t *testing.T) {
	cidr := func(s string) net.Addr { ip, n, _ := net.ParseCIDR(s); n.IP = ip; return n }
	got := usableIPv4([]net.Addr{cidr("127.0.0.1/8"), cidr("169.254.3.4/16"), cidr("fe80::1/64"), cidr("192.168.0.169/24"), cidr("192.168.94.1/24")})
	if len(got) != 2 || got[0].String() != "192.168.0.169" || got[1].String() != "192.168.94.1" {
		t.Fatal(got)
	}
}

func TestUsedWithin(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	g.now = func() time.Time { return now }
	if g.UsedWithin(time.Hour) {
		t.Fatal("used before any cast")
	}
	tok := g.NewToken()
	if _, err := g.Publish("http://127.0.0.1:11470/"+ih+"/0", tok); err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	if g.UsedWithin(2*time.Minute) || !g.UsedWithin(time.Hour) {
		t.Fatal("five minutes after the TV's last request")
	}
	g.use(tok, "", "")
	if !g.UsedWithin(2 * time.Minute) {
		t.Fatal("not used right after a request")
	}
}

// TestTokenReachesOnlyWhatWasPublished: a token is a capability, not a
// password: one seen on the LAN (the TV page, the media server's listing)
// fetches what was published under it and nothing else (review H1).
func TestTokenReachesOnlyWhatWasPublished(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	other := "fedcba9876543210fedcba9876543210fedcba98"
	tok, stranger := g.NewToken(), g.NewToken()
	self := "http://127.0.0.1:11470"
	media := url.QueryEscape(self + "/" + ih + "/0")
	for _, raw := range []string{
		self + "/" + ih + "/0",
		self + "/hlsv2/cast1/master.m3u8?mediaURL=" + media,
		self + "/subtitles.vtt?from=" + url.QueryEscape("http://addon/sub.srt"),
	} {
		if _, err := g.Publish(raw, tok); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) int {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code
	}
	c := "/c/" + tok
	for path, want := range map[string]int{
		c + "/" + ih + "/0":                                                  200,
		c + "/" + ih + "/0?tr=x":                                             200, // a file by its path
		c + "/hlsv2/cast1/master.m3u8?mediaURL=" + media:                     200,
		c + "/hlsv2/cast1/stream-0.m3u8":                                     200, // the transcode's own files
		c + "/subtitles.vtt?from=" + url.QueryEscape("http://addon/sub.srt"): 200,
		c + "/" + ih + "/1":                                                  404, // another file
		c + "/" + other + "/0":                                               404, // another torrent: no engine, no record
		c + "/hlsv2/cast1/master.m3u8?mediaURL=" + url.QueryEscape("http://example.com/a.mkv"): 404, // a relay
		c + "/hlsv2/other/master.m3u8?mediaURL=" + media:                                       404,
		c + "/subtitles.vtt?from=" + url.QueryEscape("http://example.com/x"):                   404,
		c + "/tx/ts-remux/" + other + "/0":                                                     404,
		"/c/" + stranger + "/" + ih + "/0":                                                     404, // a live token, nothing published
	} {
		if got := get(path); got != want {
			t.Errorf("%s: %d, want %d", path, got, want)
		}
	}
	g.Revoke(tok)
	if got := get(c + "/" + ih + "/0"); got != 404 {
		t.Fatalf("revoked token: %d", got)
	}
	if _, err := g.Publish(self+"/"+ih+"/0", tok); err == nil {
		t.Fatal("published under a revoked token")
	}
}
