// Stremio Turbo: smart play's sessions (internal/play) over HTTP.
//
//	PUT    /play/{id}  a page's streams and start point (types.PlayRequest)
//	POST   /play/{id}  a user's action (types.PlayCommand)
//	DELETE /play/{id}  the page is gone
//
// Sessions are published in the state feed under "playback".

package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"regexp"

	"github.com/rivulet-kodi/rivulet-engine/internal/play"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// playMaxBody bounds a page's streams (a few hundred streams of ~1 KB).
const playMaxBody = 4 << 20

var reSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// playHost is the engine as sessions see it.
type playHost struct {
	em types.EngineManager
	dl types.Downloader
}

func (h playHost) record(ih string, idx int) (types.Download, bool) {
	for _, d := range h.dl.Downloads() {
		if d.InfoHash == ih && d.FileIdx == idx {
			return d, true
		}
	}
	return types.Download{}, false
}

func (h playHost) Test(src *play.RankedSource, startFraction float64) {
	if src.FileIdx == nil {
		return
	}
	_, _ = h.dl.AddDownload(src.InfoHash, *src.FileIdx, types.AddOptions{Sources: src.Trackers},
		types.DownloadRequest{Kind: types.DownloadTemporary, Origin: "picker", StartFraction: startFraction})
}

func (h playHost) Drop(src *play.RankedSource) {
	if src.FileIdx == nil {
		return
	}
	// Only a test is deleted: a file kept since (played, or downloaded by
	// the user) stays.
	if d, ok := h.record(src.InfoHash, *src.FileIdx); ok && d.Kind == types.DownloadTemporary {
		_ = h.dl.RemoveDownload(src.InfoHash, *src.FileIdx)
	}
}

func (h playHost) Downloaded(ih string) (int64, bool) {
	e, ok := h.em.GetEngine(ih)
	if !ok {
		return 0, false
	}
	st := e.Stats(-1)
	if st == nil {
		return 0, false
	}
	return st.Downloaded, true
}

func (h playHost) Completed(ih string, idx int) float64 {
	if d, ok := h.record(ih, idx); ok {
		return float64(d.BytesCompleted)
	}
	return 0
}

func (h playHost) Kept(ih string, idx int) bool {
	d, ok := h.record(ih, idx)
	return ok && d.Kind == types.DownloadKept
}

func (h playHost) Records() []types.Download { return h.dl.Downloads() }

func (h playHost) Scrape(ctx context.Context, reqs []types.ScrapeRequest, on func(types.ScrapeUpdate)) {
	h.em.Scrape(ctx, reqs, on)
}

// newPlay starts the sessions when the engine keeps downloads.
func (s *server) newPlay() *play.Service {
	dl, ok := s.em.(types.Downloader)
	if !ok {
		return nil
	}
	memory := ""
	if s.cfg.AppPath != "" {
		memory = filepath.Join(s.cfg.AppPath, "rates.json")
	}
	return play.NewService(playHost{em: s.em, dl: dl}, play.OpenRateMemory(memory), s.feed.kick)
}

func (s *server) handlePlay(w http.ResponseWriter, r *http.Request, id string) {
	if s.play == nil {
		http.NotFound(w, r)
		return
	}
	if !reSessionID.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid session id"})
		return
	}
	if !s.requireWrite(w, r) {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req types.PlayRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, playMaxBody)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
			return
		}
		s.play.Update(id, req)
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPost:
		var cmd types.PlayCommand
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&cmd); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
			return
		}
		if err := s.play.Command(id, cmd); err != nil {
			status, code := http.StatusConflict, "conflict"
			if errors.Is(err, play.ErrNoSession) {
				status, code = http.StatusNotFound, "no_session"
			}
			writeJSON(w, status, map[string]any{"error": err.Error(), "code": code})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		s.play.End(id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PUT, POST, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}
