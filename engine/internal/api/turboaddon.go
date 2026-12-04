// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

// Turbo Downloads: a Stremio add-on at /turbo-addon/* that offers what is
// downloaded, so a client can show and play it offline.
//
//	GET /turbo-addon/manifest.json
//	GET /turbo-addon/catalog/:type/downloaded[.json]  shows with kept downloads, newest first
//	GET /turbo-addon/meta/:type/:id[.json]            a downloaded show's saved info (internal/shows)
//	GET /turbo-addon/stream/:type/:videoId[.json]     the kept files of that episode or movie
//	GET /turbo-addon/image?url=…                      the saved copy of a show's picture
//
// Pictures in the catalog and meta point at /turbo-addon/image, so they load
// offline; a client can also ask it for any picture URL it holds (a library
// poster) and falls back to its own placeholder on 404.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/shows"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

const turboCatalogID = "downloaded"

// newShows returns the store of downloaded shows' info, under the app path
// (nil without one: nothing is saved and the add-on lists no info).
func newShows(cfg types.Config) *shows.Store {
	if cfg.AppPath == "" {
		return nil
	}
	return shows.New(filepath.Join(cfg.AppPath, "shows"), shows.CinemetaURL, nil)
}

// syncShows brings the saved show info in line with the kept downloads, in
// the background. The list is read here, on the caller's goroutine; a sync
// already running picks up the latest list when it finishes.
func (s *server) syncShows() {
	dl, ok := s.em.(types.Downloader)
	if !ok || s.shows == nil {
		return
	}
	wants := showWants(dl.Downloads())
	if len(wants) == 0 && s.shows.Empty() {
		return
	}
	s.showWants.Store(&wants)
	go s.shows.Sync(context.Background(), func() []shows.Want { return *s.showWants.Load() })
}

// showWants lists the shows with kept downloads and their downloaded videos,
// newest download first.
func showWants(list []types.Download) []shows.Want {
	type acc struct {
		want   shows.Want
		latest time.Time
	}
	byID := map[string]*acc{}
	for _, d := range kept(list) {
		id, typ := d.Meta.MetaID, showType(d.Meta)
		a := byID[id]
		if a == nil {
			a = &acc{want: shows.Want{ID: id, Type: typ}}
			byID[id] = a
		}
		if d.Meta.VideoID != "" {
			a.want.Videos = append(a.want.Videos, d.Meta.VideoID)
		}
		if d.AddedAt.After(a.latest) {
			a.latest = d.AddedAt
		}
	}
	all := make([]*acc, 0, len(byID))
	for _, a := range byID {
		all = append(all, a)
	}
	sort.Slice(all, func(i, j int) bool {
		if !all[i].latest.Equal(all[j].latest) {
			return all[i].latest.After(all[j].latest)
		}
		return all[i].want.ID < all[j].want.ID
	})
	out := make([]shows.Want, len(all))
	for i, a := range all {
		out[i] = a.want
	}
	return out
}

// kept lists the kept downloads that name a show by its IMDb id.
func kept(list []types.Download) []types.Download {
	var out []types.Download
	for _, d := range list {
		if d.Kind == types.DownloadKept && d.Meta != nil && shows.ValidID(d.Meta.MetaID) {
			out = append(out, d)
		}
	}
	return out
}

// showType is the record's type, or series when its video id names an episode.
func showType(m *types.DownloadMeta) string {
	switch {
	case m.Type == "movie" || m.Type == "series":
		return m.Type
	case strings.Contains(m.VideoID, ":"):
		return "series"
	default:
		return "movie"
	}
}

func (s *server) handleTurboAddon(w http.ResponseWriter, r *http.Request, seg []string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	dl, _ := s.em.(types.Downloader)
	if dl != nil && s.shows != nil && s.shows.NeedsRetry() {
		s.syncShows()
	}
	if len(seg) == 2 && seg[1] == "manifest.json" {
		turboManifest(w)
		return
	}
	if len(seg) == 2 && seg[1] == "image" {
		s.turboImage(w, r)
		return
	}
	if len(seg) != 4 || dl == nil {
		http.NotFound(w, r)
		return
	}
	typ, id := seg[2], strings.TrimSuffix(seg[3], ".json")
	if typ != "movie" && typ != "series" {
		http.NotFound(w, r)
		return
	}
	base := "http://" + r.Host
	switch seg[1] {
	case "catalog":
		if id != turboCatalogID {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"metas": s.turboCatalog(dl.Downloads(), typ, base)})
	case "meta":
		m, ok := s.turboMeta(dl.Downloads(), typ, id, base)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"meta": nil})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"meta": m})
	case "stream":
		writeJSON(w, http.StatusOK, map[string]any{"streams": turboStreams(dl.Downloads(), typ, id)})
	default:
		http.NotFound(w, r)
	}
}

func turboManifest(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"id":          "turbo.downloads",
		"version":     "1.0.0",
		"name":        "Turbo Downloads",
		"description": "What you downloaded, with its show info, available offline.",
		"types":       []string{"movie", "series"},
		"idPrefixes":  []string{"tt"},
		"resources":   []string{"catalog", "meta", "stream"},
		"catalogs": []map[string]any{
			{"type": "series", "id": turboCatalogID, "name": "Downloaded"},
			{"type": "movie", "id": turboCatalogID, "name": "Downloaded"},
		},
		"behaviorHints": map[string]any{"configurable": false},
	})
}

// turboCatalog lists the downloaded shows of one type: the saved info when
// there is some, else what the download record names.
func (s *server) turboCatalog(list []types.Download, typ, base string) []map[string]any {
	metas := []map[string]any{}
	for _, want := range showWants(list) {
		if want.Type != typ {
			continue
		}
		if m, ok := s.savedMeta(want.ID, base); ok {
			item := map[string]any{"id": want.ID, "type": typ}
			for _, k := range []string{"name", "poster", "posterShape", "background", "logo", "description", "releaseInfo", "imdbRating", "genres"} {
				if v, has := m[k]; has {
					item[k] = v
				}
			}
			metas = append(metas, item)
			continue
		}
		if d := firstOf(list, want.ID); d != nil {
			metas = append(metas, map[string]any{"id": want.ID, "type": typ, "name": d.Meta.Name, "poster": d.Meta.Poster})
		}
	}
	return metas
}

// turboMeta is a downloaded show's saved info with its pictures pointing at
// the saved copies.
func (s *server) turboMeta(list []types.Download, typ, id, base string) (map[string]any, bool) {
	if firstOf(list, id) == nil {
		return nil, false
	}
	m, ok := s.savedMeta(id, base)
	if !ok {
		return nil, false
	}
	m["type"] = typ
	return m, true
}

// savedMeta decodes a saved meta and points its pictures at the saved copies
// (pictures not saved keep their web address).
func (s *server) savedMeta(id, base string) (map[string]any, bool) {
	if s.shows == nil {
		return nil, false
	}
	raw, ok := s.shows.Meta(id)
	if !ok {
		return nil, false
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil, false
	}
	local := func(u any) any {
		str, ok := u.(string)
		if !ok || s.shows.ImagePath(str) == "" {
			return u
		}
		return base + "/turbo-addon/image?url=" + url.QueryEscape(str)
	}
	for _, k := range []string{"poster", "background", "logo"} {
		if v, has := m[k]; has {
			m[k] = local(v)
		}
	}
	if videos, ok := m["videos"].([]any); ok {
		for _, v := range videos {
			if vm, ok := v.(map[string]any); ok {
				if t, has := vm["thumbnail"]; has {
					vm["thumbnail"] = local(t)
				}
			}
		}
	}
	return m, true
}

func firstOf(list []types.Download, id string) *types.Download {
	for _, d := range kept(list) {
		if d.Meta.MetaID == id {
			return &d
		}
	}
	return nil
}

// turboStreams offers each kept file of the video: an episode by its video
// id, a movie by its id.
func turboStreams(list []types.Download, typ, videoID string) []map[string]any {
	streams := []map[string]any{}
	for _, d := range kept(list) {
		match := d.Meta.VideoID == videoID
		if typ == "movie" && !match {
			match = d.Meta.MetaID == videoID && d.Meta.VideoID == ""
		}
		if !match {
			continue
		}
		title := d.Name
		if d.Size > 0 {
			title += "\n" + sizeLabel(d.Size)
			if d.State != types.DownloadComplete {
				title += fmt.Sprintf(" · %d%% downloaded", d.BytesCompleted*100/d.Size)
			}
		}
		streams = append(streams, map[string]any{
			"infoHash":      d.InfoHash,
			"fileIdx":       d.FileIdx,
			"name":          "Downloaded",
			"title":         title,
			"behaviorHints": map[string]any{"filename": d.Name, "bingeGroup": "turbo-downloaded"},
		})
	}
	return streams
}

// sizeLabel is a file size in GB, or MB under one GB.
func sizeLabel(n int64) string {
	if n < 1e9 {
		return fmt.Sprintf("%d MB", (n+5e5)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

func (s *server) turboImage(w http.ResponseWriter, r *http.Request) {
	u := r.URL.Query().Get("url")
	if s.shows == nil || u == "" {
		http.NotFound(w, r)
		return
	}
	p := s.shows.ImagePath(u)
	if p == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, p)
}
