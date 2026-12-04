// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/shows"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// turboFixture: two kept episodes of tt1 (one complete, one half done), a
// kept movie without saved info, a temporary file and an unkept one, and
// Cinemeta serving tt1.
func turboFixture(t *testing.T) (*server, string) {
	cm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		switch r.URL.Path {
		case "/meta/series/tt1.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{
				"id": "tt1", "type": "series", "name": "Show", "poster": base + "/p",
				"videos": []map[string]any{{"id": "tt1:1:1", "thumbnail": base + "/t1"}, {"id": "tt1:1:9", "thumbnail": base + "/t9"}},
			}})
		case "/p", "/t1":
			_, _ = w.Write([]byte("img"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(cm.Close)
	now := time.Now()
	ep := func(idx int, vid string, size, done int64, state types.DownloadState) types.Download {
		return types.Download{InfoHash: dlIH, FileIdx: idx, Kind: types.DownloadKept, Name: "Show.S01E0" + vid[len(vid)-1:] + ".mkv",
			Size: size, BytesCompleted: done, State: state, AddedAt: now.Add(-time.Hour),
			Meta: &types.DownloadMeta{MetaID: "tt1", VideoID: vid, Type: "series", Name: "Show"}}
	}
	em := &fakeDownloadsEM{fakeEM: newFakeEM(), entries: map[string]types.Download{}}
	for _, d := range []types.Download{
		ep(0, "tt1:1:1", 2e9, 2e9, types.DownloadComplete),
		ep(1, "tt1:1:2", 2e9, 1e9, types.DownloadDownloading),
		{InfoHash: dlIH, FileIdx: 5, Kind: types.DownloadKept, Name: "Film.mkv", Size: 4e9, BytesCompleted: 4e9, State: types.DownloadComplete, AddedAt: now,
			Meta: &types.DownloadMeta{MetaID: "tt2", Type: "movie", Name: "Film", Poster: "https://img.example/film"}},
		{InfoHash: dlIH, FileIdx: 6, Kind: types.DownloadTemporary, Meta: &types.DownloadMeta{MetaID: "tt3", VideoID: "tt3:1:1"}},
		{InfoHash: dlIH, FileIdx: 7, Kind: types.DownloadUnkept, Meta: &types.DownloadMeta{MetaID: "tt4"}},
	} {
		em.entries[dlKey(d.InfoHash, d.FileIdx)] = d
	}
	store := shows.New(t.TempDir(), cm.URL, nil)
	store.Sync(context.Background(), func() []shows.Want { return showWants(em.Downloads()) })
	return &server{em: em, shows: store}, cm.URL
}

func getTurbo(t *testing.T, s *server, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:11470"+path, nil)
	rec := httptest.NewRecorder()
	s.handleTurboAddon(rec, req, strings.Split(strings.Trim(req.URL.Path, "/"), "/"))
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func TestTurboAddonManifest(t *testing.T) {
	s, _ := turboFixture(t)
	_, m := getTurbo(t, s, "/turbo-addon/manifest.json")
	if m["id"] != "turbo.downloads" || len(m["catalogs"].([]any)) != 2 {
		t.Fatalf("manifest = %v", m)
	}
}

func TestTurboAddonCatalog(t *testing.T) {
	s, cm := turboFixture(t)
	_, series := getTurbo(t, s, "/turbo-addon/catalog/series/downloaded.json")
	metas := series["metas"].([]any)
	if len(metas) != 1 {
		t.Fatalf("series = %v", metas)
	}
	show := metas[0].(map[string]any)
	if show["id"] != "tt1" || show["name"] != "Show" || show["poster"] != "http://127.0.0.1:11470/turbo-addon/image?url="+url.QueryEscape(cm+"/p") {
		t.Fatalf("show = %v", show)
	}
	// No saved info (none fetched for tt2): the record's own name and poster.
	_, movies := getTurbo(t, s, "/turbo-addon/catalog/movie/downloaded")
	film := movies["metas"].([]any)[0].(map[string]any)
	if film["id"] != "tt2" || film["name"] != "Film" || film["poster"] != "https://img.example/film" {
		t.Fatalf("film = %v", film)
	}
	if rec, _ := getTurbo(t, s, "/turbo-addon/catalog/series/other.json"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown catalog = %d", rec.Code)
	}
}

func TestTurboAddonMeta(t *testing.T) {
	s, cm := turboFixture(t)
	rec, body := getTurbo(t, s, "/turbo-addon/meta/series/tt1.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("meta = %d", rec.Code)
	}
	m := body["meta"].(map[string]any)
	videos := m["videos"].([]any)
	saved := videos[0].(map[string]any)["thumbnail"]
	notSaved := videos[1].(map[string]any)["thumbnail"]
	if !strings.Contains(saved.(string), "/turbo-addon/image?url=") || notSaved != cm+"/t9" {
		t.Fatalf("thumbnails: %v / %v", saved, notSaved)
	}
	for _, p := range []string{"/turbo-addon/meta/series/tt3.json", "/turbo-addon/meta/movie/tt2.json", "/turbo-addon/meta/series/x.json"} {
		if rec, _ := getTurbo(t, s, p); rec.Code != http.StatusNotFound {
			t.Fatalf("%s = %d", p, rec.Code)
		}
	}
}

func TestTurboAddonStreams(t *testing.T) {
	s, _ := turboFixture(t)
	_, done := getTurbo(t, s, "/turbo-addon/stream/series/tt1:1:1.json")
	streams := done["streams"].([]any)
	if len(streams) != 1 {
		t.Fatalf("streams = %v", streams)
	}
	st := streams[0].(map[string]any)
	if st["infoHash"] != dlIH || st["fileIdx"] != float64(0) || st["name"] != "Downloaded" || st["title"] != "Show.S01E01.mkv\n2.0 GB" {
		t.Fatalf("stream = %v", st)
	}
	_, half := getTurbo(t, s, "/turbo-addon/stream/series/tt1:1:2.json")
	if title := half["streams"].([]any)[0].(map[string]any)["title"]; !strings.HasSuffix(title.(string), "50% downloaded") {
		t.Fatalf("partial title = %v", title)
	}
	_, movie := getTurbo(t, s, "/turbo-addon/stream/movie/tt2.json")
	_, temp := getTurbo(t, s, "/turbo-addon/stream/series/tt3:1:1.json")
	if len(movie["streams"].([]any)) != 1 || len(temp["streams"].([]any)) != 0 {
		t.Fatalf("movie %v, temporary %v", movie, temp)
	}
}

func TestSizeLabel(t *testing.T) {
	for n, want := range map[int64]string{21741069: "22 MB", 999e6: "999 MB", 2e9: "2.0 GB", 7876775051: "7.9 GB"} {
		if got := sizeLabel(n); got != want {
			t.Fatalf("sizeLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTurboAddonImage(t *testing.T) {
	s, cm := turboFixture(t)
	rec, _ := getTurbo(t, s, "/turbo-addon/image?url="+url.QueryEscape(cm+"/p"))
	if rec.Code != http.StatusOK || rec.Body.String() != "img" {
		t.Fatalf("image = %d %q", rec.Code, rec.Body)
	}
	if rec, _ := getTurbo(t, s, "/turbo-addon/image?url="+url.QueryEscape(cm+"/t9")); rec.Code != http.StatusNotFound {
		t.Fatalf("unsaved image = %d", rec.Code)
	}
}
