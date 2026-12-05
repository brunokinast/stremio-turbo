// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

// Package shows keeps a copy of each downloaded show's info and pictures, so
// a client can show the show offline (served by the API's Turbo Downloads
// add-on, /turbo-addon/).
//
// A show is wanted while it has a kept download. Sync fetches a wanted show's
// meta from Cinemeta (the add-on clients use for IMDb ids) and its poster,
// background, logo and the downloaded episodes' thumbnails; it deletes shows
// and pictures nothing wants any more. Saved under one folder:
//
//	{dir}/{id}.json               the meta object, as Cinemeta gives it
//	{dir}/images/{sha1 of URL}    each picture, by its original URL
package shows

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/fsutil"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// CinemetaURL is where show info comes from.
const CinemetaURL = "https://v3-cinemeta.strem.io"

// retryAfter is how long a sync that couldn't fetch everything (offline,
// say) waits before NeedsRetry asks for another.
const retryAfter = 2 * time.Minute

// maxMeta and maxImage bound what one response may write to disk.
const (
	maxMeta  = 8 << 20
	maxImage = 10 << 20
)

var idRe = regexp.MustCompile(`^tt\d{1,12}$`)

// ValidID reports whether id is an IMDb id the store keeps (the only ids it
// accepts, so an id can't name a path outside the folder).
func ValidID(id string) bool { return idRe.MatchString(id) }

// Want is a show to keep: its id, type ("movie" or "series") and the video
// ids of its downloaded episodes (their thumbnails are kept).
type Want struct {
	ID     string
	Type   string
	Videos []string
}

// Store is the folder of saved shows.
type Store struct {
	dir    string
	base   string
	client *http.Client

	mu       sync.Mutex
	running  bool
	again    bool
	failedAt time.Time // last sync that left something unfetched; zero if none
}

// New returns the store under dir, fetching from base (CinemetaURL in the app).
func New(dir, base string, client *http.Client) *Store {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &Store{dir: dir, base: strings.TrimRight(base, "/"), client: client}
}

// meta is the part of a Cinemeta meta object the store reads.
type meta struct {
	Poster     string  `json:"poster"`
	Background string  `json:"background"`
	Logo       string  `json:"logo"`
	Videos     []video `json:"videos"`
}

type video struct {
	ID        string `json:"id"`
	Thumbnail string `json:"thumbnail"`
}

// Meta returns a saved show's meta object.
func (s *Store) Meta(id string) (json.RawMessage, bool) {
	if !ValidID(id) {
		return nil, false
	}
	raw, err := os.ReadFile(s.metaPath(id))
	if err != nil || !json.Valid(raw) {
		return nil, false
	}
	return raw, true
}

// ImagePath is the saved copy of the picture at url, or "".
func (s *Store) ImagePath(url string) string {
	if url == "" {
		return ""
	}
	p := s.imagePath(url)
	if fi, err := os.Stat(p); err != nil || fi.Size() == 0 {
		return ""
	}
	return p
}

// Empty reports whether nothing is saved (the folder doesn't exist).
func (s *Store) Empty() bool {
	_, err := os.Stat(s.dir)
	return err != nil
}

// NeedsRetry reports whether the last sync left something unfetched long
// enough ago to try again.
func (s *Store) NeedsRetry() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.failedAt.IsZero() && time.Since(s.failedAt) >= retryAfter
}

// Sync brings the folder in line with wants() (called again if another Sync
// arrives while this one runs, so a burst of changes runs at most twice).
func (s *Store) Sync(ctx context.Context, wants func() []Want) {
	s.mu.Lock()
	if s.running {
		s.again = true
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	for {
		ok := s.syncOnce(ctx, wants())
		s.mu.Lock()
		if ok {
			s.failedAt = time.Time{}
		} else {
			s.failedAt = time.Now()
		}
		if !s.again {
			s.running = false
			s.mu.Unlock()
			return
		}
		s.again = false
		s.mu.Unlock()
	}
}

// syncOnce fetches what's missing and deletes what isn't wanted; false if a
// fetch failed.
func (s *Store) syncOnce(ctx context.Context, wants []Want) bool {
	if err := os.MkdirAll(filepath.Join(s.dir, "images"), 0o755); err != nil {
		logging.For("shows").Warn("creating the shows folder", "err", err)
		return false
	}
	ok := true
	keepMeta := map[string]bool{}
	keepImages := map[string]bool{}
	for _, w := range wants {
		if !ValidID(w.ID) || (w.Type != "movie" && w.Type != "series") {
			continue
		}
		keepMeta[w.ID+".json"] = true
		m, err := s.ensureMeta(ctx, w)
		if err != nil {
			ok = false
			logging.For("shows").Info("show info not saved yet", "id", w.ID, "err", err)
			if m == nil {
				continue
			}
		}
		for _, u := range pictures(m, w.Videos) {
			keepImages[filepath.Base(s.imagePath(u))] = true
			if s.ImagePath(u) != "" {
				continue
			}
			if err := s.fetchImage(ctx, u); err != nil {
				ok = false
				logging.For("shows").Info("picture not saved yet", "id", w.ID, "err", err)
			}
		}
	}
	s.prune(s.dir, keepMeta, ".json")
	s.prune(filepath.Join(s.dir, "images"), keepImages, "")
	return ok
}

// ensureMeta returns the saved meta, fetching it when missing or when it
// lacks a downloaded episode (a new episode aired since it was saved). On a
// failed refetch the saved copy is returned with the error.
func (s *Store) ensureMeta(ctx context.Context, w Want) (*meta, error) {
	var saved *meta
	if raw, ok := s.Meta(w.ID); ok {
		var m meta
		if json.Unmarshal(raw, &m) == nil {
			saved = &m
			if hasVideos(&m, w.Videos) {
				return saved, nil
			}
		}
	}
	m, err := s.fetchMeta(ctx, w)
	if err != nil {
		return saved, err
	}
	return m, nil
}

func hasVideos(m *meta, ids []string) bool {
	have := map[string]bool{}
	for _, v := range m.Videos {
		have[v.ID] = true
	}
	for _, id := range ids {
		if id != "" && !have[id] && strings.Contains(id, ":") {
			return false
		}
	}
	return true
}

func (s *Store) fetchMeta(ctx context.Context, w Want) (*meta, error) {
	body, err := s.get(ctx, fmt.Sprintf("%s/meta/%s/%s.json", s.base, w.Type, w.ID), maxMeta)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Meta json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Meta) == 0 || string(resp.Meta) == "null" {
		return nil, errors.New("no meta in the response")
	}
	var m meta
	if err := json.Unmarshal(resp.Meta, &m); err != nil {
		return nil, err
	}
	if err := fsutil.WriteFile(s.metaPath(w.ID), resp.Meta, 0o644); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) fetchImage(ctx context.Context, url string) error {
	body, err := s.get(ctx, url, maxImage)
	if err != nil {
		return err
	}
	return fsutil.WriteFile(s.imagePath(url), body, 0o644)
}

func (s *Store) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return nil, fmt.Errorf("not a web address: %q", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, limit)
	}
	return body, nil
}

// pictures lists the show's poster, background and logo, and the thumbnails
// of the given episodes.
func pictures(m *meta, videos []string) []string {
	if m == nil {
		return nil
	}
	var out []string
	for _, u := range []string{m.Poster, m.Background, m.Logo} {
		if u != "" {
			out = append(out, u)
		}
	}
	want := map[string]bool{}
	for _, id := range videos {
		want[id] = true
	}
	for _, v := range m.Videos {
		if want[v.ID] && v.Thumbnail != "" {
			out = append(out, v.Thumbnail)
		}
	}
	return out
}

// prune deletes the files in dir (with suffix, when given) not in keep.
func (s *Store) prune(dir string, keep map[string]bool, suffix string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || (suffix != "" && !strings.HasSuffix(name, suffix)) || keep[name] {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

func (s *Store) metaPath(id string) string { return filepath.Join(s.dir, id+".json") }

func (s *Store) imagePath(url string) string {
	sum := sha1.Sum([]byte(url))
	return filepath.Join(s.dir, "images", hex.EncodeToString(sum[:]))
}

// Info is what clients show for a saved show: its name, poster and episode
// runtime in seconds (0 when unknown).
type Info struct {
	Name    string
	Poster  string
	Runtime int
}

type infoEntry struct {
	mod  time.Time
	info Info
}

var (
	infoMu    sync.Mutex
	infoCache = map[string]infoEntry{}
)

// Info returns a saved show's name, poster and runtime, read from its meta
// (cached until the file changes).
func (s *Store) Info(id string) (Info, bool) {
	if s == nil || !ValidID(id) {
		return Info{}, false
	}
	p := s.metaPath(id)
	fi, err := os.Stat(p)
	if err != nil {
		return Info{}, false
	}
	infoMu.Lock()
	e, ok := infoCache[p]
	infoMu.Unlock()
	if ok && e.mod.Equal(fi.ModTime()) {
		return e.info, true
	}
	raw, ok := s.Meta(id)
	if !ok {
		return Info{}, false
	}
	var m struct {
		Name    string `json:"name"`
		Poster  string `json:"poster"`
		Runtime string `json:"runtime"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return Info{}, false
	}
	info := Info{Name: m.Name, Poster: m.Poster, Runtime: ParseRuntime(m.Runtime)}
	infoMu.Lock()
	infoCache[p] = infoEntry{fi.ModTime(), info}
	infoMu.Unlock()
	return info, true
}

var (
	runtimeHours   = regexp.MustCompile(`(?i)(\d+)\s*h`)
	runtimeMinutes = regexp.MustCompile(`(?i)(\d+)\s*m`)
	runtimeBare    = regexp.MustCompile(`^\s*(\d+)\s*$`)
)

// ParseRuntime reads a Cinemeta runtime ("60 min", "1h 2min", "1h", or a
// bare number of minutes) as seconds; 0 when it can't.
func ParseRuntime(text string) int {
	if m := runtimeBare.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n * 60
	}
	total := 0
	if m := runtimeHours.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		total += n * 60
	}
	if m := runtimeMinutes.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		total += n
	}
	return total * 60
}
