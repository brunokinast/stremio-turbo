// Package cast is the casting side of the engine (docs/roadmap/casting.md):
// how a TV on the Wi-Fi reaches what the engine serves.
//
// The API listens on 127.0.0.1 only, so a TV can't fetch the URLs the local
// player uses. The Gateway is a second listener, on the Wi-Fi address only,
// that serves media and nothing else: every path carries a random token
// (/c/<token>/...), and a token reaches only what was published under it
// (a cast's file, its HLS and converted copies, its subtitles; Publish), so
// a token seen on the LAN (the TV page, the media server's listing) opens
// those and nothing else. The request goes to the engine's own handler as a
// loopback request. It opens on the first cast and closes once every token
// has expired.
package cast

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	pathpkg "path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/wlynxg/anet"
)

// TokenTTL is how long a cast's token keeps working after its last use: a
// paused episode can sit for a while, a TV re-reads the file on seek.
const TokenTTL = 6 * time.Hour

// Gateway publishes engine URLs to the LAN. The zero value isn't usable: use
// NewGateway.
type Gateway struct {
	inner    http.Handler // the engine's API handler
	selfHost string       // host:port the inner handler sees as its own (loopback)
	port     int          // preferred LAN port (0: any)
	lanIP    func() (net.IP, error)
	now      func() time.Time
	// mediaSeed makes the media server's id stable across restarts (the
	// app's data path; empty: random).
	mediaSeed string

	mu     sync.Mutex
	tokens map[string]*grant // token → what it may fetch
	// encoding is each token's running converted copy (its cancel): one
	// ffmpeg per token, the TV's latest request (a seek restarts it).
	encoding map[string]*variantRun
	ln       net.Listener
	srv      *http.Server
	base     string               // http://<lan ip>:<port>, while listening
	browser  *Browser             // the TV-browser target (Browser)
	ffmpeg   string               // the binary format variants run ("" for none)
	h264     string               // its H.264 encoder (H264Encoders; "" for none)
	tonemap  string               // HDR to SDR tone mapping in re-encoded variants ("" off)
	probes   map[string]MediaInfo // file path → its probe (Probe)
	media    *MediaServer
	// observe hears every request a TV makes (the cast report), and types
	// overrides a token's media Content-Type: the TV's own name for it.
	observe func(r *http.Request, status int, bytes int64, took time.Duration)
	types   map[string]string // published path → Content-Type
	// events hears a TV's UPnP event (GENA NOTIFY to /c/<token>/ev/<id>).
	events func(id string, body []byte)
}

// OnEvent sets who hears TVs' UPnP events: a TV subscribed with the callback
// EventURL gave sends each change there.
func (g *Gateway) OnEvent(f func(id string, body []byte)) {
	g.mu.Lock()
	g.events = f
	g.mu.Unlock()
}

// EventURL is where a TV sends its events for subscription id, under token
// (live while the cast's token is); "" while not listening.
func (g *Gateway) EventURL(token, id string) string {
	base := g.Base()
	if base == "" || token == "" {
		return ""
	}
	return base + "/c/" + token + "/ev/" + url.PathEscape(id)
}

// Observe sets who hears the TVs' requests (nil: nobody).
func (g *Gateway) Observe(f func(r *http.Request, status int, bytes int64, took time.Duration)) {
	g.mu.Lock()
	g.observe = f
	g.mu.Unlock()
}

// SetType makes a published URL (Publish) answer with this Content-Type
// ("" resets): a TV vets the type against the one it was told, its own Sink
// list's name for it (Samsung: video/x-mkv, where the engine says
// video/x-matroska).
func (g *Gateway) SetType(published, contentType string) {
	u, err := url.Parse(published)
	if err != nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.types == nil {
		g.types = map[string]string{}
	}
	if contentType == "" {
		delete(g.types, u.EscapedPath())
	} else {
		g.types[u.EscapedPath()] = contentType
	}
}

// grant is a token's capability: when it was last used, and the paths
// published under it (escaped path → the query it was published with).
type grant struct {
	last  time.Time
	paths map[string]string
}

// allows reports whether a request for escapedPath?rawQuery was published
// under this grant: a torrent's file by its path (whatever the query; a
// converted copy of it too), subtitles by path and query (the query names
// what they convert), and an HLS transcode by its id, where every request
// that names a mediaURL names the published one.
func (gr *grant) allows(escapedPath, rawQuery string) bool {
	if q, ok := gr.paths[escapedPath]; ok {
		return isFilePath(escapedPath) || q == rawQuery
	}
	seg := strings.SplitN(strings.TrimPrefix(escapedPath, "/"), "/", 3)
	if len(seg) < 3 || seg[0] != "hlsv2" {
		return false
	}
	media := queryValue(rawQuery, "mediaURL")
	for p, q := range gr.paths {
		ps := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 3)
		if len(ps) == 3 && ps[0] == "hlsv2" && ps[1] == seg[1] && (media == "" || media == queryValue(q, "mediaURL")) {
			return true
		}
	}
	return false
}

func queryValue(rawQuery, key string) string {
	v, _ := url.ParseQuery(rawQuery)
	return v.Get(key)
}

// observed counts what a handler wrote, for the observer.
type observed struct {
	http.ResponseWriter
	status int
	bytes  int64
	ctype  string // replaces the Content-Type the handler sets ("" keeps it)
}

func (o *observed) WriteHeader(code int) {
	if o.status == 0 {
		o.status = code
		if o.ctype != "" && code < 300 {
			o.ResponseWriter.Header().Set("Content-Type", o.ctype)
		}
	}
	o.ResponseWriter.WriteHeader(code)
}

func (o *observed) Write(p []byte) (int, error) {
	if o.status == 0 {
		o.WriteHeader(http.StatusOK)
	}
	n, err := o.ResponseWriter.Write(p)
	o.bytes += int64(n)
	return n, err
}

func (o *observed) Flush() {
	if f, ok := o.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// NewGateway serves inner's media paths on the LAN. selfURL is the engine's
// own loopback base (http://127.0.0.1:11470): URLs under it are published,
// others pass through unchanged. port is the preferred LAN port (0: any).
func NewGateway(inner http.Handler, selfURL string, port int) *Gateway {
	host := selfURL
	if u, err := url.Parse(selfURL); err == nil && u.Host != "" {
		host = u.Host
	}
	return &Gateway{inner: inner, selfHost: host, port: port, lanIP: LANAddress, now: time.Now, tokens: map[string]*grant{}, probes: map[string]MediaInfo{}}
}

// UseAddress makes the gateway listen on what f returns instead of
// LANAddress (tests: loopback).
func (g *Gateway) UseAddress(f func() (net.IP, error)) { g.lanIP = f }

// LANAddress is this device's address on its local network: the source
// address the OS picks for a route to a public IP (no packet is sent: UDP
// "connect" only picks the route). When that isn't a private address (a
// phone sharing its mobile data as a hotspot routes out through the
// carrier), it's the device's private address on another interface: the
// hotspot's. anet lists interfaces where net.Interfaces is blocked (Android 11+).
func LANAddress() (net.IP, error) {
	var route net.IP
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil { // TEST-NET-1: never answered, never sent
		route = c.LocalAddr().(*net.UDPAddr).IP
		_ = c.Close()
	}
	var addrs []net.Addr
	if route != nil && notLAN(interfaceOf(route)) {
		route = nil // mobile data's carrier NAT (10.x is private too) or Wi-Fi Direct
	}
	if route == nil || !route.IsPrivate() {
		addrs = lanAddrs()
	}
	if ip := pickLAN(route, addrs); ip != nil {
		return ip, nil
	}
	return nil, errors.New("no LAN address")
}

// pickLAN is LANAddress's choice: the route's address when private, else
// the first private IPv4 among addrs, else the route's address if usable.
func pickLAN(route net.IP, addrs []net.Addr) net.IP {
	if route != nil && route.IsPrivate() {
		return route
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip := n.IP.To4(); ip != nil && ip.IsPrivate() {
				return ip
			}
		}
	}
	if route == nil || route.IsLoopback() || route.IsUnspecified() {
		return nil
	}
	return route
}

// NewToken returns a fresh token, valid for TokenTTL after its last use.
func (g *Gateway) NewToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	g.mu.Lock()
	g.tokens[t] = &grant{last: g.now(), paths: map[string]string{}}
	g.mu.Unlock()
	return t
}

// Revoke ends token now: what was published under it stops answering (a
// cast stopped; the next one gets a fresh token).
func (g *Gateway) Revoke(token string) {
	g.mu.Lock()
	delete(g.tokens, token)
	g.mu.Unlock()
}

// Renew keeps token alive and returns it, or a new token when it expired
// (TokenTTL without use) or is "": holders of a long-lived token (a TV,
// the browser page, the media server) call it before handing it out again.
func (g *Gateway) Renew(token string) string {
	g.mu.Lock()
	gr, ok := g.tokens[token]
	if ok && g.now().Sub(gr.last) <= TokenTTL {
		gr.last = g.now()
		g.mu.Unlock()
		return token
	}
	delete(g.tokens, token)
	g.mu.Unlock()
	return g.NewToken()
}

// Publish returns the URL a TV can fetch for raw, under token: an engine URL
// (under its loopback base) becomes http://<lan ip>:<port>/c/<token>/<path>,
// and token may fetch it from then on; any other http(s) URL passes through
// (a remote stream the TV fetches itself). Opens the listener if needed.
func (g *Gateway) Publish(raw, token string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("not an http URL: %q", raw)
	}
	if !g.isSelf(u) {
		return raw, nil
	}
	if !Allowed(u.EscapedPath()) {
		return "", fmt.Errorf("not a media path: %s", u.Path)
	}
	base, err := g.open()
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	gr, ok := g.tokens[token]
	if !ok {
		g.mu.Unlock()
		return "", errors.New("the cast's token expired")
	}
	gr.last = g.now()
	gr.paths[u.EscapedPath()] = u.RawQuery
	g.mu.Unlock()
	out := base + "/c/" + token + u.EscapedPath()
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out, nil
}

func (g *Gateway) isSelf(u *url.URL) bool {
	if u.Host == g.selfHost {
		return true
	}
	h, p, err := net.SplitHostPort(u.Host)
	_, sp, serr := net.SplitHostPort(g.selfHost)
	if err != nil || serr != nil || p != sp {
		return false
	}
	ip := net.ParseIP(h)
	return h == "localhost" || (ip != nil && ip.IsLoopback())
}

// Allowed reports whether an engine path may be served to the LAN: a
// torrent's file (/<infoHash>/<fileIdx>[/...]), the HLS transcoder and
// subtitles. Never the API, the proxy or anything that writes.
func Allowed(escapedPath string) bool {
	plain, err := url.PathUnescape(escapedPath)
	if err != nil || pathpkg.Clean("/"+plain) != "/"+strings.Trim(plain, "/") || strings.Contains(plain, "\\") {
		return false // dot segments, doubled or encoded slashes: refuse rather than normalize
	}
	seg := strings.Split(strings.Trim(escapedPath, "/"), "/")
	switch {
	case len(seg) >= 2 && isInfoHash(seg[0]):
		_, err := strconv.Atoi(seg[1])
		return err == nil
	case seg[0] == "hlsv2":
		return len(seg) >= 2
	case strings.HasPrefix(seg[0], "subtitles.") && len(seg) == 1:
		return true
	}
	return false
}

func isInfoHash(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// open starts the LAN listener if it isn't running, and returns its base URL.
func (g *Gateway) open() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ip, err := g.lanIP()
	if g.ln != nil {
		if err != nil || ip.Equal(g.ln.Addr().(*net.TCPAddr).IP) {
			return g.base, nil
		}
		// Another network (Wi-Fi changed, hotspot turned on): listen there instead.
		logging.For("cast").Info("network changed, moving the listener", "from", g.base, "to", ip)
		g.closeLocked()
	}
	if err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(g.port)))
	if err != nil && g.port != 0 {
		ln, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	}
	if err != nil {
		return "", fmt.Errorf("cast listener: %w", err)
	}
	g.ln = ln
	g.base = "http://" + ln.Addr().String()
	g.srv = &http.Server{Handler: g, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	srv := g.srv
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.For("cast").Warn("listener stopped", "err", err)
		}
	}()
	go g.reap(srv)
	logging.For("cast").Info("listening for TVs", "addr", g.base, "interface", interfaceOf(ip), "interfaces", interfaceList())
	return g.base, nil
}

// interfaceOf names the interface holding ip ("wlan0", "swlan0"...), for the
// log: which network the TVs are told to fetch from.
func interfaceOf(ip net.IP) string {
	ifs, _ := anet.Interfaces()
	for i := range ifs {
		addrs, _ := anet.InterfaceAddrsByInterface(&ifs[i])
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				return ifs[i].Name
			}
		}
	}
	return "?"
}

// interfaceList lists the up interfaces with their IPv4 addresses, for the log.
func interfaceList() []string {
	ifs, _ := anet.Interfaces()
	var out []string
	for i := range ifs {
		if ifs[i].Flags&net.FlagUp == 0 || ifs[i].Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := anet.InterfaceAddrsByInterface(&ifs[i])
		for _, ip := range usableIPv4(addrs) {
			out = append(out, ifs[i].Name+"="+ip.String())
		}
	}
	return out
}

// reap closes the listener once no token is left.
func (g *Gateway) reap(srv *http.Server) {
	for {
		time.Sleep(time.Minute)
		g.mu.Lock()
		if g.srv != srv {
			g.mu.Unlock()
			return
		}
		g.expireLocked()
		if len(g.tokens) == 0 {
			g.closeLocked()
			g.mu.Unlock()
			return
		}
		g.mu.Unlock()
	}
}

func (g *Gateway) expireLocked() {
	now := g.now()
	for t, gr := range g.tokens {
		if now.Sub(gr.last) > TokenTTL {
			delete(g.tokens, t)
		}
	}
}

func (g *Gateway) closeLocked() {
	if g.srv != nil {
		_ = g.srv.Close()
		logging.For("cast").Info("stopped listening for TVs")
	}
	g.srv, g.ln, g.base = nil, nil, ""
}

// UsedWithin reports whether a TV used the gateway (a cast, the browser
// page, the media server) within d.
func (g *Gateway) UsedWithin(d time.Duration) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ln == nil {
		return false
	}
	for _, gr := range g.tokens {
		if g.now().Sub(gr.last) < d {
			return true
		}
	}
	return false
}

// Close stops the listener and forgets every token.
func (g *Gateway) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens = map[string]*grant{}
	g.closeLocked()
}

// Base is the LAN base URL while listening ("" otherwise).
func (g *Gateway) Base() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.base
}

// SetMediaSeed makes the media server's id (and so its announced address)
// the same across restarts. Call before the media server's first use.
func (g *Gateway) SetMediaSeed(seed string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mediaSeed = seed
}

// ServeHTTP answers a TV: /c/<token>/<media path>, or 404.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	browser, media, observe, events := g.browser, g.media, g.observe, g.events
	ctype := g.types[r.URL.EscapedPath()]
	g.mu.Unlock()
	if r.Method == "NOTIFY" {
		g.serveEvent(w, r, events)
		return
	}
	if observe != nil || ctype != "" {
		o := &observed{ResponseWriter: w, ctype: ctype}
		w = o
		if observe != nil && !strings.HasSuffix(r.URL.Path, "/tv/poll") { // the TV page polls every second
			start := time.Now()
			defer func() { observe(r, o.status, o.bytes, time.Since(start)) }()
		}
	}
	if browser != nil && r.URL.EscapedPath() == "/" && browser.route(w, r, "", "/") {
		return
	}
	if rest, isMS := strings.CutPrefix(r.URL.EscapedPath(), "/ms/"); isMS && media != nil {
		id, file, _ := strings.Cut(rest, "/")
		media.routeID(w, r, id, file)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/c/")
	token, path, _ := strings.Cut(rest, "/")
	path = "/" + path
	if ok && browser != nil && browser.route(w, r, token, path) {
		return
	}
	if ok && media != nil && media.route(w, r, token, path) {
		return
	}
	if rest, isTx := strings.CutPrefix(path, "/tx/"); ok && isTx {
		name, file, _ := strings.Cut(rest, "/")
		if !g.use(token, "/"+file, "") {
			http.NotFound(w, r)
			return
		}
		g.serveVariant(w, r, token, name, "/"+file)
		return
	}
	if !ok || !Allowed(path) || !g.use(token, path, r.URL.RawQuery) || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	in := r.Clone(r.Context())
	in.URL.RawPath = path
	if p, err := url.PathUnescape(path); err == nil {
		in.URL.Path = p
	} else {
		http.NotFound(w, r)
		return
	}
	in.RequestURI = in.URL.RequestURI()
	in.Host = g.selfHost
	in.Header.Del("Origin")
	in.Header.Del("Referer")
	g.inner.ServeHTTP(w, in)
}

// serveEvent takes a TV's event (NOTIFY /c/<token>/ev/<id>) for a live token.
func (g *Gateway) serveEvent(w http.ResponseWriter, r *http.Request, events func(string, []byte)) {
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/c/")
	token, path, _ := strings.Cut(rest, "/")
	id, isEvent := strings.CutPrefix(path, "ev/")
	if !ok || !isEvent || events == nil || !g.use(token, "", "") {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if p, err := url.PathUnescape(id); err == nil {
		events(p, body)
	}
	w.WriteHeader(http.StatusOK)
}

// use reports whether token is live and may fetch escapedPath?rawQuery
// (path "": just live, for the TV's events), and marks it used.
func (g *Gateway) use(token, escapedPath, rawQuery string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	gr, ok := g.tokens[token]
	if !ok || g.now().Sub(gr.last) > TokenTTL {
		delete(g.tokens, token)
		return false
	}
	if escapedPath != "" && !gr.allows(escapedPath, rawQuery) {
		return false
	}
	gr.last = g.now()
	return true
}
