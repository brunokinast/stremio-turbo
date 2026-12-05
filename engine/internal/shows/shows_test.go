// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package shows

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// cinemeta serves a show (two episodes, one aired later) and its pictures.
type cinemeta struct {
	srv     *httptest.Server
	aired   atomic.Int32 // episodes listed
	down    atomic.Bool
	fetches atomic.Int32
}

func newCinemeta(t *testing.T) *cinemeta {
	c := &cinemeta{}
	c.aired.Store(1)
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.down.Load() {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		switch {
		case r.URL.Path == "/meta/series/tt1.json":
			c.fetches.Add(1)
			base := "http://" + r.Host
			videos := []map[string]any{{"id": "tt1:1:1", "thumbnail": base + "/img/e1"}}
			if c.aired.Load() > 1 {
				videos = append(videos, map[string]any{"id": "tt1:1:2", "thumbnail": base + "/img/e2"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{
				"id": "tt1", "type": "series", "name": "Show",
				"poster": base + "/img/poster", "background": base + "/img/bg", "videos": videos,
			}})
		case strings.HasPrefix(r.URL.Path, "/img/"):
			_, _ = w.Write([]byte("picture " + r.URL.Path))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func list(w ...Want) func() []Want { return func() []Want { return w } }

func TestSyncSavesInfoAndPictures(t *testing.T) {
	c := newCinemeta(t)
	s := New(filepath.Join(t.TempDir(), "shows"), c.srv.URL, nil)
	if !s.Empty() {
		t.Fatal("a new store isn't empty")
	}
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1"}}))

	raw, ok := s.Meta("tt1")
	if !ok || !strings.Contains(string(raw), `"name":"Show"`) {
		t.Fatalf("Meta = %s %v", raw, ok)
	}
	for _, p := range []string{"/img/poster", "/img/bg", "/img/e1"} {
		got := s.ImagePath(c.srv.URL + p)
		if got == "" {
			t.Fatalf("%s not saved", p)
		}
		if data, _ := os.ReadFile(got); string(data) != "picture "+p {
			t.Fatalf("%s saved as %q", p, data)
		}
	}
	if s.ImagePath(c.srv.URL+"/img/other") != "" || s.NeedsRetry() {
		t.Fatal("an unknown picture is saved, or a full sync asks for a retry")
	}
}

func TestSyncRefetchesForANewEpisodeOnly(t *testing.T) {
	c := newCinemeta(t)
	s := New(t.TempDir(), c.srv.URL, nil)
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1"}}))
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1"}}))
	if n := c.fetches.Load(); n != 1 {
		t.Fatalf("fetched %d times for a saved show", n)
	}
	c.aired.Store(2)
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1", "tt1:1:2"}}))
	if n := c.fetches.Load(); n != 2 || s.ImagePath(c.srv.URL+"/img/e2") == "" {
		t.Fatalf("new episode: %d fetches, thumbnail %q", n, s.ImagePath(c.srv.URL+"/img/e2"))
	}
}

func TestSyncOfflineKeepsTheSavedCopyAndRetries(t *testing.T) {
	c := newCinemeta(t)
	s := New(t.TempDir(), c.srv.URL, nil)
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1"}}))
	c.down.Store(true)
	// A new episode can't be looked up offline: the saved copy stays.
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1", "tt1:1:2"}}))
	if _, ok := s.Meta("tt1"); !ok || s.ImagePath(c.srv.URL+"/img/poster") == "" {
		t.Fatal("the saved copy was lost while offline")
	}
	s.mu.Lock()
	failed := !s.failedAt.IsZero()
	s.mu.Unlock()
	if !failed {
		t.Fatal("a failed sync isn't recorded for a retry")
	}
}

func TestSyncDeletesShowsNoLongerWanted(t *testing.T) {
	c := newCinemeta(t)
	dir := t.TempDir()
	s := New(dir, c.srv.URL, nil)
	s.Sync(context.Background(), list(Want{ID: "tt1", Type: "series", Videos: []string{"tt1:1:1"}}))
	s.Sync(context.Background(), list())
	if _, ok := s.Meta("tt1"); ok {
		t.Fatal("meta kept after its last download went")
	}
	left, _ := os.ReadDir(filepath.Join(dir, "images"))
	if len(left) != 0 {
		t.Fatalf("%d pictures left", len(left))
	}
}

func TestOnlyIMDbIDs(t *testing.T) {
	s := New(t.TempDir(), "http://127.0.0.1:1", nil)
	for _, id := range []string{"../x", "tt1/../../x", "local:abc", ""} {
		if ValidID(id) {
			t.Fatalf("ValidID(%q)", id)
		}
		if _, ok := s.Meta(id); ok {
			t.Fatalf("Meta(%q) answered", id)
		}
	}
}

func TestParseRuntime(t *testing.T) {
	for in, want := range map[string]int{"60 min": 3600, "1h 2min": 3720, "1h": 3600, "52": 3120, "": 0, "n/a": 0} {
		if got := ParseRuntime(in); got != want {
			t.Errorf("ParseRuntime(%q) = %d, want %d", in, got, want)
		}
	}
}
