package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestPlayAPI: a page's session over HTTP, published in the state.
func TestPlayAPI(t *testing.T) {
	em := &fakeDownloadsEM{fakeEM: newFakeEM(), entries: map[string]types.Download{}}
	em.entries[dlKey(dlIH, 0)] = types.Download{InfoHash: dlIH, FileIdx: 0, Kind: types.DownloadKept, Size: 8e9, Phase: types.DownloadPhaseComplete}
	h := New(em, &fakeSS{}, &fakeProber{}, types.Config{HTTPPort: 11470, AppPath: t.TempDir()})
	defer func() { _ = h.(interface{ Close() error }).Close() }()

	put := `{"metaId":"tt1","videoId":"tt1:1:1","quality":"4k","runtime":3600,"groups":[{"addon":{"manifest":{"name":"T"}},"streams":[` +
		`{"name":"T\n4K","infoHash":"` + dlIH + `","fileIdx":0,"behaviorHints":{"videoSize":8000000000},"deepLinks":{"player":"#/player/x/tt1%3A1%3A1"}}]}]}`
	if rec := doDL(t, h, http.MethodPut, "/play/page-1", put, true); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	if rec := doDL(t, h, http.MethodPut, "/play/bad.id", put, true); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT bad id = %d", rec.Code)
	}
	if rec := doDL(t, h, http.MethodPost, "/play/page-1", `{"action":"play","tier":"720p"}`, true); rec.Code != http.StatusConflict {
		t.Fatalf("play of a quality not offered = %d %s", rec.Code, rec.Body)
	}
	if rec := doDL(t, h, http.MethodPost, "/play/nope", `{"action":"cancel"}`, true); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session = %d", rec.Code)
	}
	if rec := doDL(t, h, http.MethodPost, "/play/page-1", `{"action":"play","tier":"4k","remember":true}`, true); rec.Code != http.StatusNoContent {
		t.Fatalf("play = %d %s", rec.Code, rec.Body)
	}
	var snap types.StateSnapshot
	deadline := time.Now().Add(3 * time.Second)
	for {
		rec := doDL(t, h, http.MethodGet, "/state", "", true)
		if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
			t.Fatal(err)
		}
		if p, ok := snap.State.Playback["page-1"]; ok && p.State == types.PlayHandoff {
			if p.Result == nil || p.Result.Source.InfoHash != dlIH || !p.Result.Remember || len(p.Events) != 1 {
				t.Fatalf("session %+v", p)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no handoff in %+v", snap.State.Playback)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// The page goes; the handed-off session waits for its player.
	if rec := doDL(t, h, http.MethodDelete, "/play/page-1", "", true); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", rec.Code)
	}
	if rec := doDL(t, h, http.MethodPost, "/play/page-1", `{"action":"opened","infoHash":"`+strings.ToUpper(dlIH)+`","fileIdx":0}`, true); rec.Code != http.StatusNoContent {
		t.Fatalf("opened = %d %s", rec.Code, rec.Body)
	}
}
