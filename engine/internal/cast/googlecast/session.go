package googlecast

// A media session on the Default Media Receiver: launch, load, control,
// status. One per device; the engine keeps it while the cast lasts.

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

// Media is what to load.
type Media struct {
	URL         string // what the receiver fetches (the LAN gateway's URL)
	ContentType string // video/mp4, application/x-mpegurl, …
	Title       string
	Start       float64 // seconds
	Subtitles   string  // a WebVTT URL ("" for none)
}

// Status is the receiver's player state.
type Status struct {
	State    string  // PLAYING, PAUSED, BUFFERING, IDLE
	Time     float64 // seconds
	Duration float64 // seconds (0 when unknown)
	Idle     string  // why it's idle: FINISHED, ERROR, CANCELLED, INTERRUPTED
}

// ErrLoadFailed is a LOAD the receiver refused (a format it can't play).
var ErrLoadFailed = errors.New("the receiver can't play this")

// Session is a connection with the Default Media Receiver running.
type Session struct {
	conn      *Conn
	transport string // the app's transportId

	mu      sync.Mutex
	mediaID float64 // mediaSessionId of the loaded media
}

const answerTimeout = 10 * time.Second

// Open connects to d and launches the Default Media Receiver (or joins it if
// it already runs).
func Open(d Device) (*Session, error) {
	c, err := Dial(d.Addr(), 5*time.Second)
	if err != nil {
		return nil, err
	}
	st, err := c.request(receiver, nsReceiver, map[string]any{"type": "LAUNCH", "appId": DefaultMediaReceiver}, 20*time.Second)
	if err != nil {
		c.Close()
		return nil, err
	}
	transport := appTransport(st)
	if transport == "" {
		c.Close()
		return nil, fmt.Errorf("the receiver didn't start its player (%v)", st["type"])
	}
	if err := c.send(transport, nsConnection, map[string]any{"type": "CONNECT"}); err != nil {
		c.Close()
		return nil, err
	}
	return &Session{conn: c, transport: transport}, nil
}

// appTransport finds the Default Media Receiver's transportId in a
// RECEIVER_STATUS.
func appTransport(st map[string]any) string {
	status, _ := st["status"].(map[string]any)
	apps, _ := status["applications"].([]any)
	for _, a := range apps {
		app, _ := a.(map[string]any)
		if app["appId"] == DefaultMediaReceiver {
			t, _ := app["transportId"].(string)
			return t
		}
	}
	return ""
}

// Close leaves the receiver as it is (the TV keeps playing until stopped).
func (s *Session) Close() error { return s.conn.Close() }

// Alive reports whether the connection is still up.
func (s *Session) Alive() bool {
	select {
	case <-s.conn.Done():
		return false
	default:
		return true
	}
}

// Load plays m from m.Start, with its subtitles on.
func (s *Session) Load(m Media) error {
	media := map[string]any{
		"contentId":   m.URL,
		"contentType": m.ContentType,
		"streamType":  "BUFFERED",
		"metadata":    map[string]any{"metadataType": 0, "title": m.Title},
	}
	load := map[string]any{"type": "LOAD", "media": media, "autoplay": true, "currentTime": m.Start}
	if m.Subtitles != "" {
		media["tracks"] = []any{map[string]any{
			"trackId": 1, "type": "TEXT", "subtype": "SUBTITLES", "name": "Subtitles",
			"trackContentId": m.Subtitles, "trackContentType": "text/vtt",
		}}
		load["activeTrackIds"] = []int{1}
	}
	r, err := s.conn.request(s.transport, nsMedia, load, 30*time.Second)
	if err != nil {
		return err
	}
	switch r["type"] {
	case "LOAD_FAILED", "LOAD_CANCELLED", "INVALID_REQUEST":
		return fmt.Errorf("%w (%v)", ErrLoadFailed, r["type"])
	}
	if st, ok := firstStatus(r); ok {
		if id, ok := st["mediaSessionId"].(float64); ok {
			s.mu.Lock()
			s.mediaID = id
			s.mu.Unlock()
		}
	}
	return nil
}

func firstStatus(r map[string]any) (map[string]any, bool) {
	list, _ := r["status"].([]any)
	if len(list) == 0 {
		return nil, false
	}
	st, ok := list[0].(map[string]any)
	return st, ok
}

func (s *Session) control(kind string, extra map[string]any) error {
	s.mu.Lock()
	id := s.mediaID
	s.mu.Unlock()
	if id == 0 {
		return errors.New("nothing loaded")
	}
	p := map[string]any{"type": kind, "mediaSessionId": id}
	for k, v := range extra {
		p[k] = v
	}
	r, err := s.conn.request(s.transport, nsMedia, p, answerTimeout)
	if err != nil {
		return err
	}
	if r["type"] == "INVALID_REQUEST" || r["type"] == "INVALID_PLAYER_STATE" {
		return fmt.Errorf("%s refused (%v)", kind, r["reason"])
	}
	return nil
}

// Play resumes.
func (s *Session) Play() error { return s.control("PLAY", nil) }

// Pause pauses.
func (s *Session) Pause() error { return s.control("PAUSE", nil) }

// Seek moves to secs.
func (s *Session) Seek(secs float64) error {
	return s.control("SEEK", map[string]any{"currentTime": math.Max(0, secs)})
}

// Stop ends the media (the receiver goes idle).
func (s *Session) Stop() error { return s.control("STOP", nil) }

// Status asks the receiver where it is.
func (s *Session) Status() (Status, error) {
	r, err := s.conn.request(s.transport, nsMedia, map[string]any{"type": "GET_STATUS"}, answerTimeout)
	if err != nil {
		return Status{}, err
	}
	st, ok := firstStatus(r)
	if !ok {
		return Status{State: "IDLE"}, nil
	}
	out := Status{}
	out.State, _ = st["playerState"].(string)
	out.Time, _ = st["currentTime"].(float64)
	out.Idle, _ = st["idleReason"].(string)
	if media, ok := st["media"].(map[string]any); ok {
		out.Duration, _ = media["duration"].(float64)
	}
	if id, ok := st["mediaSessionId"].(float64); ok {
		s.mu.Lock()
		s.mediaID = id
		s.mu.Unlock()
	}
	return out, nil
}
