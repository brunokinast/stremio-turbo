// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// downloadsMaxBody caps a /downloads request body.
const downloadsMaxBody = 64 << 10

// addDownloadBody is a POST /downloads body.
type addDownloadBody struct {
	InfoHash string   `json:"infoHash"`
	FileIdx  *int     `json:"fileIdx"`
	Trackers []string `json:"trackers"`
	Sources  []string `json:"sources"`
	types.DownloadRequest
}

// handleDownloads serves the record of every file on disk: /downloads (list,
// add), /downloads/disk (space), /downloads/:infoHash (delete a torrent's
// data, or with ?path= one partial file) and /downloads/:infoHash/:fileIdx
// (change, delete one file).
func (s *server) handleDownloads(w http.ResponseWriter, r *http.Request) {
	dl, ok := s.em.(types.Downloader)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "downloads are not supported by this engine"})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// A change may add or remove a show the Turbo Downloads add-on keeps.
		defer s.syncShows()
	}
	rest := strings.Trim(strings.TrimPrefix(strings.Trim(r.URL.Path, "/"), "downloads"), "/")
	if rest == "" {
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			writeJSON(w, http.StatusOK, dl.Downloads())
		case http.MethodPost:
			s.addDownload(w, r, dl)
		default:
			w.Header().Set("Allow", "GET, HEAD, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		}
		return
	}
	if rest == "exit-when-done" {
		s.exitWhenDone(w, r, dl)
		return
	}
	if rest == "owner" {
		s.setOwner(w, r, dl)
		return
	}
	if rest == "disk" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, dl.Disk())
		return
	}
	seg := strings.Split(rest, "/")
	if len(seg) == 1 && isInfoHash(seg[0]) {
		if r.Method != http.MethodDelete {
			w.Header().Set("Allow", "DELETE")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		if !s.requireWrite(w, r) {
			return
		}
		remove := func() error { return dl.RemoveTorrentData(strings.ToLower(seg[0])) }
		if path := r.URL.Query().Get("path"); path != "" {
			remove = func() error { return dl.RemoveUnkept(strings.ToLower(seg[0]), path) }
		}
		if err := remove(); err != nil {
			writeDownloadErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if len(seg) != 2 || !isInfoHash(seg[0]) {
		http.NotFound(w, r)
		return
	}
	idx, err := strconv.Atoi(seg[1])
	if err != nil || idx < -1 {
		http.NotFound(w, r)
		return
	}
	ih := strings.ToLower(seg[0])
	switch r.Method {
	case http.MethodPatch:
		if !s.requireWrite(w, r) {
			return
		}
		var patch types.DownloadPatch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
			return
		}
		d, err := dl.UpdateDownload(ih, idx, patch)
		if err != nil {
			writeDownloadErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, d)
	case http.MethodDelete:
		if !s.requireWrite(w, r) {
			return
		}
		for _, d := range dl.Downloads() {
			if d.InfoHash == ih && d.FileIdx == idx {
				s.cancelAhead(d)
			}
		}
		if err := dl.RemoveDownload(ih, idx); err != nil {
			writeDownloadErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *server) addDownload(w http.ResponseWriter, r *http.Request, dl types.Downloader) {
	if !s.requireWrite(w, r) {
		return
	}
	var body addDownloadBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body: " + err.Error()})
		return
	}
	if !isInfoHash(body.InfoHash) || body.FileIdx == nil || *body.FileIdx < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "infoHash (40 hex characters) and fileIdx (>= 0) are required"})
		return
	}
	opts := types.AddOptions{Trackers: body.Trackers, Sources: body.Sources}
	d, err := dl.AddDownload(strings.ToLower(body.InfoHash), *body.FileIdx, opts, body.DownloadRequest)
	if err != nil {
		writeDownloadErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// lifecycleBody is POST /lifecycle: the app process the server lives for
// (pid, 0 clears it; see types.Downloader.SetOwner) and/or exit-when-done.
type lifecycleBody struct {
	PID          *int  `json:"pid,omitempty"`
	ExitWhenDone *bool `json:"exitWhenDone,omitempty"`
}

// handleLifecycle serves POST /lifecycle {"pid": n, "exitWhenDone": bool}
// (either or both): how long the server lives.
func (s *server) handleLifecycle(w http.ResponseWriter, r *http.Request) {
	dl, ok := s.em.(types.Downloader)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "lifecycle is not supported by this engine", "code": "unsupported"})
		return
	}
	var body lifecycleBody
	if !s.readLifecycle(w, r, &body) {
		return
	}
	s.applyLifecycle(w, dl, body)
}

// readLifecycle checks the method, the write permission and the body.
func (s *server) readLifecycle(w http.ResponseWriter, r *http.Request, body *lifecycleBody) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return false
	}
	if !s.requireWrite(w, r) {
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(body); err != nil ||
		(body.PID == nil && body.ExitWhenDone == nil) || (body.PID != nil && *body.PID < 0) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": `body must be {"pid": n} and/or {"exitWhenDone": true|false}`, "code": "bad_body"})
		return false
	}
	return true
}

func (s *server) applyLifecycle(w http.ResponseWriter, dl types.Downloader, body lifecycleBody) {
	if body.PID != nil {
		if err := dl.SetOwner(*body.PID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no such process: " + err.Error(), "code": "no_process"})
			return
		}
	}
	if body.ExitWhenDone != nil {
		dl.SetExitWhenDone(*body.ExitWhenDone)
	}
	writeJSON(w, http.StatusOK, body)
}

// exitWhenDone serves the old POST /downloads/exit-when-done {"on": bool}
// (an alias of /lifecycle's exitWhenDone).
func (s *server) exitWhenDone(w http.ResponseWriter, r *http.Request, dl types.Downloader) {
	var old struct {
		On *bool `json:"on"`
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.requireWrite(w, r) {
		return
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, downloadsMaxBody)).Decode(&old); err != nil || old.On == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": `body must be {"on": true|false}`, "code": "bad_body"})
		return
	}
	dl.SetExitWhenDone(*old.On)
	writeJSON(w, http.StatusOK, map[string]any{"on": *old.On})
}

// setOwner serves the old POST /downloads/owner {"pid": n} (an alias of
// /lifecycle's pid; the Windows app moves in cleanup plan Part 6).
func (s *server) setOwner(w http.ResponseWriter, r *http.Request, dl types.Downloader) {
	var body lifecycleBody
	if !s.readLifecycle(w, r, &body) {
		return
	}
	if body.PID == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": `body must be {"pid": n}`, "code": "bad_body"})
		return
	}
	body.ExitWhenDone = nil
	s.applyLifecycle(w, dl, body)
}

// requireWrite answers 403 unless the request may change downloads.
func (s *server) requireWrite(w http.ResponseWriter, r *http.Request) bool {
	if s.settingsWriteAllowed(r) {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "downloads write requires a browser origin, a loopback peer, or api_password", "code": "forbidden"})
	return false
}

// downloadErrs maps the downloads API's errors to a status and a code
// clients can tell apart (the message is for people).
var downloadErrs = []struct {
	err    error
	status int
	code   string
}{
	{types.ErrNoDownload, http.StatusNotFound, "not_found"},
	{types.ErrDownloadKind, http.StatusBadRequest, "bad_kind"},
	{types.ErrDownloadPath, http.StatusBadRequest, "bad_path"},
	{types.ErrDownloadsNeedDisk, http.StatusConflict, "needs_disk"},
	{types.ErrDownloadBusy, http.StatusConflict, "busy"},
	{types.ErrDiskFull, http.StatusInsufficientStorage, "disk_full"},
	{types.ErrTooManyEngines, http.StatusServiceUnavailable, "too_many_torrents"},
	{types.ErrDownloadNoMetadata, http.StatusServiceUnavailable, "no_metadata"},
}

func writeDownloadErr(w http.ResponseWriter, err error) {
	for _, e := range downloadErrs {
		if errors.Is(err, e.err) {
			writeJSON(w, e.status, map[string]any{"error": err.Error(), "code": e.code})
			return
		}
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "code": "internal"})
}
