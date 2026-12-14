// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A TV scanning the file (range GETs 2 KB apart, the AU7700) is one line
// with a count; tokens never show.
func TestCastTrace_CollapsesRepeats(t *testing.T) {
	var tr castTrace
	tr.begin("cast")
	tr.note("load", "didl", `<res>http://192.168.0.5:11471/c/secret123/abc/0</res>`)
	for i := 0; i < 36; i++ {
		r := httptest.NewRequest("GET", "/c/secret123/abc/0", nil)
		r.Header.Set("Range", "bytes=2028300771-")
		tr.request(r, 206, 4<<20, time.Millisecond)
	}
	out := tr.text()
	if strings.Count(out, "TV request") != 1 || !strings.Contains(out, "(×36") {
		t.Fatalf("not collapsed:\n%s", out)
	}
	if strings.Contains(out, "secret123") {
		t.Fatalf("token in the report:\n%s", out)
	}
}

// A repeat after a status line is a new request line, not a count on the status.
func TestCastTrace_RepeatAfterNote(t *testing.T) {
	var tr castTrace
	tr.begin("cast")
	r := httptest.NewRequest("GET", "/c/tok/abc/0", nil)
	tr.request(r, 206, 1, time.Millisecond)
	tr.note("TV status", "state", "PLAYING")
	tr.request(r, 206, 1, time.Millisecond)
	out := tr.text()
	if strings.Contains(out, "PLAYING (×") || strings.Count(out, "TV request") != 2 {
		t.Fatalf("got:\n%s", out)
	}
}
