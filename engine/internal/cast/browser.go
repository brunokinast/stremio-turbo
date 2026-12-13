package cast

// The TV's web browser as a cast target (docs/roadmap/casting.md, method 6):
// when nothing else reaches the TV, its browser opens a short address on the
// phone and plays there. Armed by the user; the address serves only this
// page, only while armed.

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed tv.html
var tvPage string

var tvTemplate = template.Must(template.New("tv").Parse(tvPage))

// BrowserIdle is how long an armed browser target waits unused.
const BrowserIdle = 30 * time.Minute

// BrowserMedia is what the page plays.
type BrowserMedia struct {
	HLS       string  `json:"hls,omitempty"`    // a native-HLS URL (TV browsers, Safari)
	Direct    string  `json:"direct,omitempty"` // the file itself (desktop browsers, MP4)
	Subtitles string  `json:"subtitles,omitempty"`
	Title     string  `json:"title"`
	Start     float64 `json:"start"`
}

type browserCommand struct {
	Seq    int     `json:"seq"`
	Action string  `json:"action"` // play, pause, seek, stop
	Time   float64 `json:"time,omitempty"`
}

// BrowserStatus is what the page last reported.
type BrowserStatus struct {
	State    string // PLAYING, PAUSED_PLAYBACK, TRANSITIONING, STOPPED (DLNA's names)
	Time     float64
	Duration float64
}

// Browser is the armed TV-browser target.
type Browser struct {
	g *Gateway

	mu         sync.Mutex
	token      string
	armedUntil time.Time
	mediaSeq   int
	media      *BrowserMedia
	cmds       []browserCommand // the last few, oldest first: the page applies those it hasn't
	reported   time.Time        // last poll
	time, dur  float64
	paused     bool
	loadedAt   time.Time
	playing    bool // the page reported a position for the current media
}

// Browser returns the gateway's browser target.
func (g *Gateway) Browser() *Browser {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.browser == nil {
		g.browser = &Browser{g: g}
	}
	return g.browser
}

// Arm opens the page's address and returns it (http://<lan ip>:<port>/).
func (b *Browser) Arm() (string, error) {
	b.mu.Lock()
	b.token = b.g.Renew(b.token)
	b.armedUntil = b.g.now().Add(BrowserIdle)
	b.mu.Unlock()
	base, err := b.g.open()
	if err != nil {
		return "", err
	}
	return base + "/", nil
}

// Disarm closes the page.
func (b *Browser) Disarm() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.armedUntil = time.Time{}
	b.media = nil
}

// Armed reports whether the page is open, and its token.
func (b *Browser) Armed() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.token, b.armedLocked()
}

// Address is what to type in the TV's browser while the page is open ("" when it's closed).
func (b *Browser) Address() string {
	if _, ok := b.Armed(); !ok {
		return ""
	}
	base, err := b.g.open()
	if err != nil {
		return ""
	}
	return base + "/"
}

func (b *Browser) armedLocked() bool {
	return b.token != "" && b.g.now().Before(b.armedUntil)
}

// Load gives the page media to play.
func (b *Browser) Load(m BrowserMedia) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.mediaSeq++
	b.media = &m
	b.loadedAt = b.g.now()
	b.playing = false
	b.time, b.dur, b.paused = m.Start, 0, false
	b.armedUntil = b.g.now().Add(BrowserIdle)
}

// Command queues play, pause, seek (time in s) or stop for the page.
func (b *Browser) Command(action string, t float64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	seq := 1
	if n := len(b.cmds); n > 0 {
		seq = b.cmds[n-1].Seq + 1
	}
	b.cmds = append(b.cmds, browserCommand{Seq: seq, Action: action, Time: t})
	if len(b.cmds) > 8 {
		b.cmds = b.cmds[len(b.cmds)-8:]
	}
	switch action {
	case "stop":
		b.media = nil
		b.mediaSeq++ // the page sees a new (empty) media and stops
	case "pause":
		b.paused = true
	case "play":
		b.paused = false
	case "seek":
		b.time = t
	}
}

// Status is the page's last report.
func (b *Browser) Status() BrowserStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := BrowserStatus{Time: b.time, Duration: b.dur}
	switch {
	case b.media == nil:
		st.State = "STOPPED"
	case !b.playing || b.g.now().Sub(b.reported) > 5*time.Second:
		st.State = "TRANSITIONING" // the page hasn't opened (or has gone quiet)
	case b.paused:
		st.State = "PAUSED_PLAYBACK"
	default:
		st.State = "PLAYING"
	}
	return st
}

// servePage answers GET / while armed.
func (b *Browser) servePage(w http.ResponseWriter, r *http.Request) {
	token, armed := b.Armed()
	if !armed || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = tvTemplate.Execute(w, map[string]string{"Poll": "/c/" + token + "/tv/poll"})
}

// servePoll answers the page: it reports where it is (time, duration,
// paused, seq of the media it plays) and gets the media and the last command.
func (b *Browser) servePoll(w http.ResponseWriter, r *http.Request, token string) {
	b.mu.Lock()
	if token != b.token || !b.armedLocked() {
		b.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	b.armedUntil = b.g.now().Add(BrowserIdle)
	if seq, err := strconv.Atoi(q.Get("seq")); err == nil && seq == b.mediaSeq && b.media != nil {
		if t, err := strconv.ParseFloat(q.Get("time"), 64); err == nil {
			b.time = t
			b.playing = true
		}
		if d, err := strconv.ParseFloat(q.Get("duration"), 64); err == nil {
			b.dur = d
		}
		b.paused = q.Get("paused") == "1"
		b.reported = b.g.now()
	}
	out := map[string]any{"seq": b.mediaSeq, "media": b.media, "cmds": b.cmds}
	b.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// route handles the browser's own paths on the gateway; false when path
// isn't one of them.
func (b *Browser) route(w http.ResponseWriter, r *http.Request, token, path string) bool {
	if token == "" && path == "/" {
		b.servePage(w, r)
		return true
	}
	if token != "" && strings.HasPrefix(path, "/tv/") {
		if path == "/tv/poll" {
			b.servePoll(w, r, token)
		} else {
			http.NotFound(w, r)
		}
		return true
	}
	return false
}
