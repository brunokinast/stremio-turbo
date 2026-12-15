// Stremio Turbo: smart play's sessions (internal/play) over HTTP.
//
//	PUT    /play/{id}  a page's streams and start point (types.PlayRequest)
//	POST   /play/{id}  a user's action (types.PlayCommand)
//	DELETE /play/{id}  the page is gone
//	PUT    /play/{id}/player  a player's facts (types.PlayerFacts)
//	PUT    /addons     the profile's add-ons (types.AddonsRequest)
//	PUT    /seasons/{id}  a season's download chooser (types.SeasonRequest)
//	DELETE /seasons/{id}  the chooser is closed
//	POST   /jobs/{id}  a download job (types.JobRequest)
//
// Sessions are published in the state feed under "playback", choosers under
// "seasons" and jobs under "jobs".

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/play"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// addonUserAgent names the engine to add-ons.
const addonUserAgent = "StremioTurbo"

// playMaxBody bounds a page's streams (a few hundred streams of ~1 KB).
const playMaxBody = 4 << 20

var reSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// playHost is the engine as sessions see it.
type playHost struct {
	em types.EngineManager
	dl types.Downloader
}

func (h playHost) record(ih string, idx int) (types.Download, bool) {
	return h.dl.Download(ih, idx)
}

func (h playHost) Test(src *play.RankedSource, startFraction float64) {
	if src.FileIdx == nil {
		return
	}
	if _, err := h.dl.AddDownload(src.InfoHash, *src.FileIdx, types.AddOptions{Sources: src.Trackers},
		types.DownloadRequest{Kind: types.DownloadTemporary, Origin: "picker", StartFraction: startFraction}); err != nil {
		logging.For("play").Info("test download refused", "info_hash", src.InfoHash, "file_idx", *src.FileIdx, "err", err)
	}
}

func (h playHost) Drop(src *play.RankedSource) {
	if src.FileIdx == nil {
		return
	}
	// Only a test is deleted: a file kept since (played, or downloaded by
	// the user) stays, decided by the engine at the moment it deletes.
	if h.dl.ReleaseDownload(src.InfoHash, *src.FileIdx, []string{"picker"}, true) {
		logging.For("play").Info("test dropped", "info_hash", src.InfoHash, "file_idx", *src.FileIdx)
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

func (h playHost) Keep(src *play.RankedSource, meta types.DownloadMeta, origin string, order int) error {
	if src.FileIdx == nil {
		return errors.New("no file index")
	}
	sources := src.Trackers
	if len(sources) == 0 {
		sources = []string{"dht:" + src.InfoHash}
	}
	_, err := h.dl.AddDownload(src.InfoHash, *src.FileIdx, types.AddOptions{Sources: sources},
		types.DownloadRequest{Kind: types.DownloadKept, Origin: origin, Meta: &meta, Order: order})
	return err
}

func (h playHost) Release(ih string, idx int, origins []string, keepComplete bool) {
	h.dl.ReleaseDownload(ih, idx, origins, keepComplete)
}

func (h playHost) Patch(ih string, idx int, patch types.DownloadPatch) error {
	_, err := h.dl.UpdateDownload(ih, idx, patch)
	return err
}

// fetchAddon gets an add-on's response (public add-ons only: the proxy
// client refuses private addresses).
func (s *server) fetchAddon(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	// Torrentio's Cloudflare answers 403 to Go's default User-Agent.
	req.Header.Set("User-Agent", addonUserAgent)
	resp, err := s.proxyClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %d", u, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, playMaxBody))
}

func (h playHost) Scrape(ctx context.Context, reqs []types.ScrapeRequest, on func(types.ScrapeUpdate)) {
	h.em.Scrape(ctx, reqs, on)
}

// newPlay starts the sessions when the engine keeps downloads.
func (s *server) newPlay() *play.Service {
	dl, ok := s.em.(types.Downloader)
	if !ok {
		return nil
	}
	rates, ahead, jobs := "", "", ""
	if s.cfg.AppPath != "" {
		rates, ahead, jobs = filepath.Join(s.cfg.AppPath, "rates.json"), filepath.Join(s.cfg.AppPath, "ahead.json"), filepath.Join(s.cfg.AppPath, "jobs.json")
	}
	return play.NewService(playHost{em: s.em, dl: dl}, play.Options{
		Memory:  play.OpenRateMemory(rates),
		Ahead:   play.OpenAheadMemory(ahead),
		Jobs:    play.OpenJobJournal(jobs),
		Addons:  play.NewAddons(s.fetchAddon),
		Changed: s.feed.kick,
	})
}

func (s *server) handlePlay(w http.ResponseWriter, r *http.Request, id string) {
	if s.play == nil {
		http.NotFound(w, r)
		return
	}
	if rest, ok := strings.CutSuffix(id, "/player"); ok {
		s.handlePlayer(w, r, rest)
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
			status, code := playErrorCode(err)
			logging.For("play").Info("play command refused", "session", id, "action", cmd.Action, "code", code, "err", err)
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

// handlePlayer is PUT /play/{id}/player: a player's facts.
func (s *server) handlePlayer(w http.ResponseWriter, r *http.Request, id string) {
	if !reSessionID.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid session id"})
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.requireWrite(w, r) {
		return
	}
	var f types.PlayerFacts
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&f); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
		return
	}
	s.play.Report(id, f)
	w.WriteHeader(http.StatusNoContent)
}

// handleAddons is PUT /addons: the profile's add-ons, which the engine asks
// for streams in background modes.
func (s *server) handleAddons(w http.ResponseWriter, r *http.Request) {
	if s.play == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.requireWrite(w, r) {
		return
	}
	var body types.AddonsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, playMaxBody)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
		return
	}
	s.play.SetAddons(body.Addons)
	w.WriteHeader(http.StatusNoContent)
}

// cancelAhead: a next-episode download the user deletes isn't started
// again by itself.
func (s *server) cancelAhead(d types.Download) {
	if s.play == nil || d.Meta == nil || d.Meta.MetaID == "" || d.Meta.VideoID == "" {
		return
	}
	for _, o := range d.Origins {
		if o == "next" {
			s.play.CancelAhead(d.Meta.MetaID, d.Meta.VideoID)
			return
		}
	}
}

// handleSeasons is PUT and DELETE /seasons/{id}.
func (s *server) handleSeasons(w http.ResponseWriter, r *http.Request, id string) {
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
		var req types.SeasonRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
			return
		}
		s.play.UpdateSeason(id, req)
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		s.play.EndSeason(id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

// playErrorCode is a play or job error's HTTP status and code.
func playErrorCode(err error) (int, types.PlayErrorCode) {
	switch {
	case errors.Is(err, play.ErrNoSession):
		return http.StatusNotFound, types.PlayErrNoSession
	case errors.Is(err, play.ErrAlreadyChoosing):
		return http.StatusConflict, types.PlayErrAlreadyChoosing
	case errors.Is(err, play.ErrAlreadyDownloading):
		return http.StatusConflict, types.PlayErrAlreadyDownloading
	case errors.Is(err, play.ErrOnDisk):
		return http.StatusConflict, types.PlayErrOnDisk
	case errors.Is(err, play.ErrNoTier):
		return http.StatusConflict, types.PlayErrNoTier
	case errors.Is(err, play.ErrNoEpisode):
		return http.StatusConflict, types.PlayErrNoEpisode
	case errors.Is(err, play.ErrNoLeader):
		return http.StatusConflict, types.PlayErrNoLeader
	case errors.Is(err, play.ErrDownloadChoosing):
		return http.StatusConflict, types.PlayErrDownloadChoosing
	}
	return http.StatusConflict, types.PlayErrConflict
}

// handleJobs is POST /jobs/{id} (start) and DELETE /jobs/{id} (cancel a
// job that's choosing, or dismiss a done one).
func (s *server) handleJobs(w http.ResponseWriter, r *http.Request, id string) {
	if s.play == nil {
		http.NotFound(w, r)
		return
	}
	if !reSessionID.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid job id"})
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "POST, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.requireWrite(w, r) {
		return
	}
	if r.Method == http.MethodDelete {
		if err := s.play.DismissJob(id); err != nil {
			status, code := playErrorCode(err)
			writeJSON(w, status, map[string]any{"error": err.Error(), "code": code})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req types.JobRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
		return
	}
	if err := s.play.StartJob(id, req); err != nil {
		status, code := playErrorCode(err)
		logging.For("play").Info("download job refused", "job", id, "kind", req.Kind, "page", req.Page, "tier", req.Tier, "code", code, "err", err)
		writeJSON(w, status, map[string]any{"error": err.Error(), "code": code})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
