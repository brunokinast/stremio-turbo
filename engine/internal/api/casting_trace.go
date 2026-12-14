// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// The cast report (GET /cast/report): what the last cast attempt did, step by
// step, from the TV's side too: its format list, what was sent, every request
// the TV made to the gateway and what the TV said about its own playback.
// One real attempt then explains itself (docs/roadmap/casting-cleanup/part-6.md);
// every line is also logged at Info.

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// castTraceRequests is how many gateway requests a report lists one by one;
// the rest are counted.
const castTraceRequests = 40

type castTrace struct {
	mu       sync.Mutex
	started  time.Time
	lines    []string
	requests int // gateway requests since begin
	// a run of alike requests (a TV scanning the file: range GETs 2 KB
	// apart) is one line with a count
	lastKey string
	repeats int
	shown   int // request lines written
	hidden  int // requests past castTraceRequests lines
}

// begin starts a new report (a cast attempt).
func (t *castTrace) begin(what string, attrs ...any) {
	t.mu.Lock()
	t.started, t.lines, t.requests, t.lastKey, t.repeats, t.shown, t.hidden = time.Now(), nil, 0, "", 0, 0, 0
	t.mu.Unlock()
	t.note(what, attrs...)
}

// note adds a line (and logs it).
func (t *castTrace) note(what string, attrs ...any) {
	var b strings.Builder
	b.WriteString(what)
	for i := 0; i+1 < len(attrs); i += 2 {
		fmt.Fprintf(&b, " %v=%v", attrs[i], attrs[i+1])
	}
	// the gateway's tokens stay out of the report and the log
	line := redactToken(b.String())
	logging.For("casting").Info(line)
	b.Reset()
	b.WriteString(line)
	t.mu.Lock()
	defer t.mu.Unlock()
	if what != "TV request" {
		t.lastKey = "" // a repeat after another line starts its own line
	}
	if t.started.IsZero() {
		t.started = time.Now()
	}
	t.lines = append(t.lines, fmt.Sprintf("+%6.1fs %s", time.Since(t.started).Seconds(), b.String()))
}

// request records one request a TV made to the gateway.
func (t *castTrace) request(r *http.Request, status int, bytes int64, took time.Duration) {
	key := r.Method + " " + r.URL.Path + " " + fmt.Sprint(status)
	t.mu.Lock()
	t.requests++
	if key == t.lastKey && len(t.lines) > 0 {
		// the same request again: count it on the line already there
		t.repeats++
		last := t.lines[len(t.lines)-1]
		if i := strings.LastIndex(last, " (×"); i >= 0 {
			last = last[:i]
		}
		t.lines[len(t.lines)-1] = fmt.Sprintf("%s (×%d, last range %s)", last, t.repeats+1, r.Header.Get("Range"))
		t.mu.Unlock()
		return
	}
	t.lastKey, t.repeats = key, 0
	if t.shown >= castTraceRequests {
		t.hidden++
		t.lastKey = "" // no line of its own to count repeats on
		t.mu.Unlock()
		return
	}
	t.shown++
	t.mu.Unlock()
	attrs := []any{"method", r.Method, "path", redactToken(r.URL.Path), "status", status, "bytes", bytes, "took", took.Round(time.Millisecond)}
	for _, h := range []string{"Range", "User-Agent", "getcontentFeatures.dlna.org", "getCaptionInfo.sec", "transferMode.dlna.org", "SOAPAction"} {
		if v := r.Header.Get(h); v != "" {
			attrs = append(attrs, strings.ToLower(h), v)
		}
	}
	t.note("TV request", attrs...)
}

func (t *castTrace) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := strings.Join(t.lines, "\n")
	if t.hidden > 0 {
		out += fmt.Sprintf("\n(and %d more TV requests)", t.hidden)
	}
	return out
}

// The gateway's per-device tokens are secrets for the LAN: never in a report.
// (also URL-encoded, in a published URL's ?subtitles=).
var tokenInPath, tokenEncoded = regexp.MustCompile(`/c/[^/"<&\s]+/`), regexp.MustCompile(`(?i)%2Fc%2F[^%"<&\s]+%2F`)

func redactToken(s string) string {
	return tokenEncoded.ReplaceAllString(tokenInPath.ReplaceAllString(s, "/c/…/"), "%2Fc%2F…%2F")
}

// handleCastReport answers GET /cast/report: the last attempt, and the TVs known.
func (s *server) handleCastReport(w http.ResponseWriter) {
	var b strings.Builder
	fmt.Fprintf(&b, "Stremio Turbo cast report, %s\n", time.Now().Format(time.RFC3339))
	if st, _ := s.castState(); st != nil {
		for _, tv := range st.Devices {
			fmt.Fprintf(&b, "TV: %s (%s) at %s, ways:", tv.Name, tv.Model, tv.Host)
			for _, m := range tv.Methods {
				fmt.Fprintf(&b, " %s", m.Kind)
			}
			b.WriteString("\n")
		}
		if cs := st.Session; cs != nil {
			fmt.Fprintf(&b, "Session: %s on %s (%s), %s, format %s, at %.0fs of %.0fs", cs.Title, cs.Name, cs.Kind, cs.Status, cs.Format, cs.Position, cs.Duration)
			if cs.Error != "" {
				fmt.Fprintf(&b, ", error %s", cs.Error)
			}
			b.WriteString("\n")
		}
	}
	if st, _ := s.castState(); st != nil && st.Session != nil {
		s.cast.mu.Lock()
		sink := s.cast.sinks[st.Session.DeviceID]
		s.cast.mu.Unlock()
		if len(sink) > 0 {
			fmt.Fprintf(&b, "The TV's format list (%d): %s\n", len(sink), strings.Join(sink, ","))
		}
	}
	b.WriteString("\n")
	b.WriteString(s.cast.sessions.trace.text())
	b.WriteString("\n")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}
