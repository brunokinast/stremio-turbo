// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// Downloads: the record of every file on disk. Three kinds:
//
//   - kept: downloaded whole in the background and deleted only on request (a
//     client's DELETE). A file the player streams becomes kept (origin
//     "play"), so the episode being watched finishes downloading even after
//     it stops; a client adds the next episode as kept too. A kept download
//     outlives its readers: closing the last stream, or playing another file
//     of the torrent, doesn't drop it to priority None.
//   - temporary: a client measuring candidates. Its start, end and the window
//     at the resume point are primed; it holds a lease the client renews, and
//     is deleted once the lease lapses (also at startup), so a closed or
//     crashed client leaves nothing behind. Playing it makes it kept.
//   - unkept (listed, not stored): data on disk with no record of its own,
//     such as an episode that was streamed and never kept, or a folder from
//     an earlier run (stored only as a leftover marker that keeps the
//     janitor off it). Listed so the user can delete it; never fetched.
//
// The janitor's idle and LRU passes (which delete a torrent's data) leave
// torrents with records alone; they only reclaim torrents nobody recorded. The
// registry is persisted, so incomplete kept files resume after a restart; a
// torrent whose kept files are all complete is unloaded without deleting its
// data, and piece completion makes it play from disk when it's opened again.

// downloadsFile is the registry's file name under the app path.
const downloadsFile = "downloads.json"

// resumeReadyTimeout bounds the wait for a re-added torrent's metadata.
const resumeReadyTimeout = 10 * time.Minute

// addMetadataTimeout bounds AddDownload's wait for a new kept file's
// metadata (to check the file index).
const addMetadataTimeout = 30 * time.Second

// temporaryLease is how long a temporary file lives without its client
// renewing it (re-adding it).
const temporaryLease = 2 * time.Minute

// leftoverIdx is a leftover's file index: the record covers the whole folder.
const leftoverIdx = -1

type downloadKey struct {
	ih  string
	idx int
}

// downloadEntry is one registry record, persisted as JSON.
type downloadEntry struct {
	InfoHash string              `json:"infoHash"`
	FileIdx  int                 `json:"fileIdx"`
	Kind     types.DownloadKind  `json:"kind,omitempty"` // "" (older registries) is kept
	Origins  []string            `json:"origins,omitempty"`
	Meta     *types.DownloadMeta `json:"meta,omitempty"`
	// LastPlayed is when a player last opened the file.
	LastPlayed *time.Time `json:"lastPlayed,omitempty"`
	// Files lists a leftover folder's files.
	Files    []string `json:"files,omitempty"`
	Trackers []string `json:"trackers,omitempty"`
	Paused   bool     `json:"paused,omitempty"`
	// PauseReason is why the engine paused it (types.PauseDisk), "" when
	// the user did.
	PauseReason string    `json:"pauseReason,omitempty"`
	Watched     bool      `json:"watched,omitempty"`
	Complete    bool      `json:"complete,omitempty"`
	AddedAt     time.Time `json:"addedAt"`
	// Order ranks the file among its torrent's kept files (DownloadRequest.Order).
	Order int `json:"order,omitempty"`
	// Filled once the torrent's metadata is known: the display name, size,
	// path on disk (relative to the torrent's cache dir) and the pieces that
	// lie wholly inside the file, so one file of a season pack can be deleted
	// while the torrent is unloaded.
	Name       string `json:"name,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Path       string `json:"path,omitempty"`
	PieceBegin int    `json:"pieceBegin,omitempty"`
	PieceEnd   int    `json:"pieceEnd,omitempty"`

	// The sampler's readings (downloads_sample.go; not persisted): recent
	// progress samples and the rate over them, when the file last gained a
	// progress step and its size then (kept files still to fetch), the last
	// sample, and the space on disk with when it was measured.
	samples        []progressSample
	rate           float64
	lastProgressAt time.Time
	progressMark   int64
	sampledAt      time.Time
	onDisk         int64
	onDiskAt       time.Time

	// A temporary file's lease (not persisted: a temporary file found at
	// startup has lapsed).
	leaseUntil time.Time
}

func (en *downloadEntry) kind() types.DownloadKind {
	if en.Kind == "" {
		return types.DownloadKept
	}
	return en.Kind
}

type downloads struct {
	mu      sync.Mutex
	path    string // "" keeps the registry in memory only
	entries map[downloadKey]*downloadEntry

	// Exit when done (SetExitWhenDone): drained is closed once no download
	// is left to fetch and nothing reads a torrent, and the process exits.
	exitWhenDone bool
	drained      chan struct{}
	drainOnce    sync.Once

	// awake keeps the system from sleeping while downloads are being
	// fetched (systemKeepAwake; replaced in tests). awakeOn is its state.
	awake   func(bool)
	awakeOn bool

	// persist writes the registry in the background (downloads_persist.go).
	persist persister
	// lastSample is when the sampler last read every record.
	lastSample time.Time
	// writeFailed holds the torrents whose data writes failed (with the
	// error), until resumed (downloads_writeerr.go).
	writeFailed map[string]string
	// tooBig holds played files that didn't fit, with the bytes keeping them
	// would still write (notePlayed; DiskInfo.TooBig). Not persisted.
	tooBig map[downloadKey]int64
}

func newDownloads(appPath string) *downloads {
	d := &downloads{entries: map[downloadKey]*downloadEntry{}, drained: make(chan struct{}), awake: systemKeepAwake}
	if appPath == "" {
		return d
	}
	d.path = filepath.Join(appPath, downloadsFile)
	d.startPersister()
	raw, err := os.ReadFile(d.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			logging.For("engine").Warn("reading downloads", "path", d.path, "err", err)
		}
		return d
	}
	var list []*downloadEntry
	if err := json.Unmarshal(raw, &list); err != nil {
		logging.For("engine").Warn("parsing downloads", "path", d.path, "err", err)
		return d
	}
	for _, en := range list {
		if !isHexInfoHash(en.InfoHash) || (en.FileIdx < 0 && (en.FileIdx != leftoverIdx || en.Kind != downloadLeftover)) {
			continue
		}
		en.InfoHash = strings.ToLower(en.InfoHash)
		d.entries[downloadKey{en.InfoHash, en.FileIdx}] = en
	}
	return d
}

func isHexInfoHash(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// hasTorrent reports whether any download belongs to infoHash.
func (d *downloads) hasTorrent(ih string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k := range d.entries {
		if k.ih == ih {
			return true
		}
	}
	return false
}

// background reports whether file idx of infoHash is an active (unpaused) kept download.
func (d *downloads) background(ih string, idx int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	en, ok := d.entries[downloadKey{ih, idx}]
	return ok && en.kind() == types.DownloadKept && !en.Paused
}

// Download errors, aliased from types.
var (
	ErrDownloadsNeedDisk = types.ErrDownloadsNeedDisk
	ErrNoDownload        = types.ErrNoDownload
	ErrDownloadPath      = types.ErrDownloadPath
	ErrDownloadBusy      = types.ErrDownloadBusy
)

// AddDownload records file idx of infoHash, adding the torrent if needed.
// A kept file is downloaded whole in the background; re-adding one unpauses
// it. A temporary file has its start, end and the window at
// req.StartFraction primed, and its lease renewed; adding a temporary file
// that is already kept changes nothing but its origins, and adding a kept one
// that is temporary promotes it. A leftover record of the torrent is dropped:
// its folder is the new record's data.
func (m *manager) AddDownload(infoHash string, idx int, opts types.AddOptions, req types.DownloadRequest) (types.Download, error) {
	if m.mem != nil {
		return types.Download{}, ErrDownloadsNeedDisk
	}
	if idx < 0 {
		return types.Download{}, ErrNoDownload
	}
	kind := req.Kind
	switch kind {
	case "":
		kind = types.DownloadKept
	case types.DownloadKept, types.DownloadTemporary:
	default:
		return types.Download{}, types.ErrDownloadKind
	}
	ih := strings.ToLower(infoHash)
	_, loadedBefore := m.GetEngine(ih)
	eng, err := m.EnsureEngine(ih, opts)
	if err != nil {
		return types.Download{}, err
	}
	e := eng.(*engine)
	key := downloadKey{ih, idx}
	m.dl.mu.Lock()
	existing, exists := m.dl.entries[key]
	becomesKept := kind == types.DownloadKept && (!exists || existing.kind() != types.DownloadKept)
	m.dl.mu.Unlock()
	if becomesKept {
		size, err := m.waitFileSize(e, idx)
		if err == nil && !m.fits(e, idx, size) {
			err = types.ErrDiskFull
		} else if exists {
			err = nil // a size still unknown doesn't block a file already recorded
		}
		if err != nil {
			m.dropRefused(ih, loadedBefore)
			return types.Download{}, err
		}
	}
	trackers := requestTrackers(opts)
	m.dl.mu.Lock()
	if kind == types.DownloadKept {
		delete(m.dl.tooBig, key)
	}
	delete(m.dl.entries, downloadKey{ih, leftoverIdx})
	en, ok := m.dl.entries[key]
	if !ok {
		en = &downloadEntry{InfoHash: ih, FileIdx: idx, Kind: kind, AddedAt: time.Now()}
		m.dl.entries[key] = en
	}
	if kind == types.DownloadKept {
		en.Kind = types.DownloadKept
		en.Paused = false
		en.leaseUntil = time.Time{}
	}
	keep := en.kind() == types.DownloadKept
	if !keep {
		en.leaseUntil = time.Now().Add(temporaryLease)
	}
	if req.Origin != "" {
		en.Origins = mergeStrings(en.Origins, []string{req.Origin})
	}
	if req.Order != 0 {
		en.Order = req.Order
	}
	if req.Meta != nil && (req.Meta.MetaID != "" || req.Meta.VideoID != "") {
		meta := *req.Meta
		en.Meta = &meta
	}
	if len(trackers) > 0 {
		en.Trackers = mergeStrings(en.Trackers, trackers)
	}
	m.dl.saveLocked()
	m.dl.mu.Unlock()
	e.setHeld(idx, !keep)
	if keep {
		m.startDownload(ih, idx)
	} else {
		e.PrimeFile(idx, req.StartFraction)
	}
	m.sampleOne(key, time.Now()) // its name, size and layout, from the metadata it has
	return m.downloadView(key), nil
}

// notePlayed records that a player opened file idx of infoHash: the file
// becomes kept (origin "play") and downloads whole, so an episode that is
// stopped still finishes. Called for every player reader (not probes).
func (m *manager) notePlayed(ih string, idx int) {
	if m.mem != nil || idx < 0 {
		return
	}
	now := time.Now()
	key := downloadKey{ih, idx}
	if needed, tooBig := m.playedTooBig(key); tooBig {
		m.dl.mu.Lock()
		_, seen := m.dl.tooBig[key]
		if m.dl.tooBig == nil {
			m.dl.tooBig = map[downloadKey]int64{}
		}
		m.dl.tooBig[key] = needed
		m.dl.mu.Unlock()
		if !seen {
			logging.For("engine").Info("played file doesn't fit: streaming only", "info_hash", ih, "file_idx", idx, "needed", needed)
		}
		return
	}
	m.dl.mu.Lock()
	delete(m.dl.tooBig, key)
	delete(m.dl.entries, downloadKey{ih, leftoverIdx})
	en, ok := m.dl.entries[key]
	if !ok {
		en = &downloadEntry{InfoHash: ih, FileIdx: idx, Kind: types.DownloadKept, AddedAt: now}
		m.dl.entries[key] = en
	}
	promoted := ok && en.kind() != types.DownloadKept
	en.Kind = types.DownloadKept
	en.leaseUntil = time.Time{}
	en.Origins = mergeStrings(en.Origins, []string{"play"})
	en.LastPlayed = &now
	m.dl.touchLocked()
	m.dl.mu.Unlock()
	m.sampleOne(key, now)
	if !ok || promoted {
		logging.For("engine").Info("keeping played file", "info_hash", ih, "file_idx", idx, "promoted", promoted)
	}
	m.mu.RLock()
	e, loaded := m.engines[ih]
	m.mu.RUnlock()
	if loaded {
		e.setHeld(idx, false)
	}
	m.startDownload(ih, idx)
}

// playedTooBig reports whether keeping a played file would break the free
// space rule (fits), with the bytes it would still write. A file already kept
// stays kept (it was checked when it became kept); a size not yet known
// doesn't block.
func (m *manager) playedTooBig(key downloadKey) (int64, bool) {
	m.dl.mu.Lock()
	en, ok := m.dl.entries[key]
	kept := ok && en.kind() == types.DownloadKept
	m.dl.mu.Unlock()
	if kept {
		return 0, false
	}
	m.mu.RLock()
	e, loaded := m.engines[key.ih]
	m.mu.RUnlock()
	if !loaded || !e.hasInfo() {
		return 0, false
	}
	files := e.t.Files()
	if key.idx >= len(files) {
		return 0, false
	}
	size := files[key.idx].Length()
	if m.fits(e, key.idx, size) {
		return 0, false
	}
	return size - files[key.idx].BytesCompleted(), true
}

func mergeStrings(a, b []string) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range append(append([]string{}, a...), b...) {
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

// startDownload marks the file for background download once the torrent's
// metadata is known (the wait runs in the background).
func (m *manager) startDownload(ih string, idx int) {
	m.mu.RLock()
	e, ok := m.engines[ih]
	m.mu.RUnlock()
	if !ok {
		return
	}
	e.mu.Lock()
	already := e.isKeptLocked(idx)
	e.mu.Unlock()
	if already {
		return
	}
	if e.hasInfo() {
		// Mark it now: a player's reader closing right after (notePlayed)
		// would otherwise demote the file before the goroutine ran.
		if m.dl.background(ih, idx) {
			e.setKept(idx, true)
		}
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), resumeReadyTimeout)
		defer cancel()
		select {
		case <-e.t.GotInfo():
		case <-ctx.Done():
			return
		case <-m.done:
			return
		}
		if m.dl.background(ih, idx) {
			e.setKept(idx, true)
		}
	}()
}

// downloadLeftover marks a cache folder found with no record: stored only,
// to keep the janitor off its data; never listed (its files are unkept).
const downloadLeftover types.DownloadKind = "leftover"

// fileIntent is what a file's records want of it: kept (downloaded whole in
// the background) and/or held (a temporary record's primed pieces, kept when
// another file of the torrent plays). A file with any intent is never demoted.
type fileIntent uint8

const (
	intentKept fileIntent = 1 << iota
	intentHeld
)

// setIntentLocked turns one intent of file idx on or off. e.mu held.
func (e *engine) setIntentLocked(idx int, bit fileIntent, on bool) {
	if e.intent == nil {
		e.intent = map[int]fileIntent{}
	}
	v := e.intent[idx] &^ bit
	if on {
		v |= bit
	}
	if v == 0 {
		delete(e.intent, idx)
	} else {
		e.intent[idx] = v
	}
}

// setKept marks (or unmarks) a file as kept: the whole file at Normal
// priority, which a playing file's readahead window still outranks.
// Unmarking leaves a file that is being played alone.
func (e *engine) setKept(idx int, on bool) {
	files := e.t.Files()
	if idx < 0 || idx >= len(files) {
		return
	}
	e.prioMu.Lock()
	defer e.prioMu.Unlock()
	e.mu.Lock()
	e.setIntentLocked(idx, intentKept, on)
	_, sel := e.selected[idx]
	busy := e.reading[idx] > 0 || sel
	e.mu.Unlock()
	switch {
	case on:
		files[idx].Download()
	case !busy:
		files[idx].SetPriority(torrent.PiecePriorityNone)
	}
}

// isKeptLocked reports whether file idx is kept. e.mu held.
func (e *engine) isKeptLocked(idx int) bool {
	return e.intent[idx]&intentKept != 0
}

// setHeld marks (or unmarks) file idx as a temporary record's file: its primed
// pieces are kept when another file of the torrent is played (a measurement of
// the next episode of the playing pack would otherwise read a demoted file).
func (e *engine) setHeld(idx int, on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setIntentLocked(idx, intentHeld, on)
}

// isWantedLocked reports whether a record keeps file idx from being demoted:
// kept or held. e.mu held.
func (e *engine) isWantedLocked(idx int) bool {
	return e.intent[idx] != 0
}

// release drops every intent of file idx (its record is gone): it stops
// unless it's being played.
func (e *engine) release(idx int) {
	e.setHeld(idx, false)
	e.setKept(idx, false)
}

// releaseAll drops every file's intents (the torrent's records are gone) and
// stops what isn't being read.
func (e *engine) releaseAll() {
	e.mu.Lock()
	e.intent = nil
	e.mu.Unlock()
	e.stopUnwanted()
}

// Download is one record's view.
func (m *manager) Download(infoHash string, fileIdx int) (types.Download, bool) {
	k := downloadKey{strings.ToLower(infoHash), fileIdx}
	m.dl.mu.Lock()
	en, ok := m.dl.entries[k]
	ok = ok && en.kind() != downloadLeftover
	m.dl.mu.Unlock()
	if !ok {
		return types.Download{}, false
	}
	return m.downloadView(k), true
}

// Downloads lists every download with its progress.
func (m *manager) Downloads() []types.Download {
	m.dl.mu.Lock()
	keys := make([]downloadKey, 0, len(m.dl.entries))
	for k, en := range m.dl.entries {
		if en.kind() != downloadLeftover { // a folder marker: its files are listed as unkept
			keys = append(keys, k)
		}
	}
	m.dl.mu.Unlock()
	out := make([]types.Download, 0, len(keys))
	for _, k := range keys {
		out = append(out, m.downloadView(k))
	}
	out = append(out, m.unkeptViews()...)
	sort.Slice(out, func(i, j int) bool { return out[i].AddedAt.Before(out[j].AddedAt) })
	return out
}

// downloadView returns a record's public form: the loaded torrent's live
// progress with the sampler's readings (downloads_sample.go). It changes
// nothing.
func (m *manager) downloadView(k downloadKey) types.Download {
	p, e := m.progressOf(k)
	streaming, peers, first, waiting := false, 0, false, false
	if p.known {
		streaming, peers = e.isReading(k.idx), e.t.Stats().ActivePeers
		first, waiting = e.isFirst(k.idx), e.waitingBehind(k.idx)
	}
	m.dl.mu.Lock()
	en, ok := m.dl.entries[k]
	if !ok {
		m.dl.mu.Unlock()
		return types.Download{InfoHash: k.ih, FileIdx: k.idx}
	}
	if en.kind() == downloadLeftover {
		m.dl.mu.Unlock()
		return types.Download{InfoHash: k.ih, FileIdx: k.idx, Kind: downloadLeftover}
	}
	now := time.Now()
	done, size := p.done, en.Size
	if p.known {
		size = p.size
	}
	phase := phaseOf(en, p, waiting && en.kind() == types.DownloadKept, now)
	complete := phase == types.DownloadPhaseComplete
	if complete && size > 0 {
		done = size
	}
	state := types.DownloadQueued
	switch {
	case complete:
		state = types.DownloadComplete
	case en.Paused:
		state = types.DownloadPaused
	case en.kind() == types.DownloadTemporary:
		state = types.DownloadIdle
		if p.loaded && en.rate > 0 {
			state = types.DownloadDownloading
		}
	case p.loaded && p.known:
		state = types.DownloadDownloading
	}
	rate := en.rate
	if state != types.DownloadDownloading {
		rate = 0
	}
	name := en.Name
	if p.known {
		name = p.name
	}
	d := types.Download{
		InfoHash: en.InfoHash, FileIdx: en.FileIdx, Kind: en.kind(), Origins: append([]string(nil), en.Origins...),
		Name: name, Size: size, BytesCompleted: done, BytesOnDisk: en.onDisk,
		Rate: rate, State: state, Phase: phase, Watched: en.Watched, PauseReason: en.PauseReason, AddedAt: en.AddedAt, LastPlayed: en.LastPlayed,
		Streaming: streaming, Order: en.Order, First: first && !complete && !en.Paused,
		Playable: playableVideo(name) || (en.Path != "" && playableVideo(en.Path)),
	}
	if size > 0 {
		d.Progress = float64(done) / float64(size)
	}
	if !en.lastProgressAt.IsZero() {
		at := en.lastProgressAt
		d.LastProgressAt = &at
		if phase == types.DownloadPhaseStalled {
			d.StalledSince = &at
		}
	}
	if p.loaded {
		d.Peers = peers
	}
	if en.Meta != nil {
		meta := *en.Meta
		if meta.Type == "" && meta.VideoID != "" {
			meta.Type = types.GuessVideoType(meta.VideoID) // older records: the type clients link by
		}
		d.Meta = &meta
	}
	path, measured := en.Path, !en.onDiskAt.IsZero()
	m.dl.mu.Unlock()
	if !measured && path != "" {
		// Not sampled yet (just recorded): measured once here.
		d.BytesOnDisk = m.onDiskSize(k.ih, path)
	}
	return d
}

// waitingBehind reports whether another file of the torrent downloads first
// while file idx waits for the peers it shares with it.
func (e *engine) waitingBehind(idx int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.firstSet && e.first != idx
}

// isReading reports whether a reader has file idx open.
func (e *engine) isReading(idx int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.reading[idx] > 0
}

// UpdateDownload pauses/resumes a download or marks it watched.
func (m *manager) UpdateDownload(infoHash string, idx int, patch types.DownloadPatch) (types.Download, error) {
	k := downloadKey{strings.ToLower(infoHash), idx}
	m.dl.mu.Lock()
	en, ok := m.dl.entries[k]
	if !ok {
		m.dl.mu.Unlock()
		return types.Download{}, ErrNoDownload
	}
	if patch.Watched != nil {
		en.Watched = *patch.Watched
	}
	if patch.Meta != nil {
		meta := *patch.Meta
		en.Meta = &meta
	}
	resume := false
	pause := false
	if patch.Paused != nil && *patch.Paused != en.Paused {
		en.Paused, en.PauseReason = *patch.Paused, ""
		pause, resume = en.Paused, !en.Paused
	}
	m.dl.saveLocked()
	trackers := append([]string{}, en.Trackers...)
	m.dl.mu.Unlock()
	switch {
	case pause:
		m.mu.RLock()
		e, loaded := m.engines[k.ih]
		m.mu.RUnlock()
		if loaded {
			e.setKept(k.idx, false)
		}
	case resume:
		if _, err := m.EnsureEngine(k.ih, types.AddOptions{Trackers: trackers}); err != nil {
			return types.Download{}, err
		}
		m.retryWrites(k.ih)
		m.startDownload(k.ih, k.idx)
	}
	return m.downloadView(k), nil
}

// dropRefused unloads a torrent this refused add loaded, with what it wrote,
// so a file that didn't fit leaves nothing behind (it showed in Downloads as
// an unkept partial). A torrent that was already loaded (a stream playing it)
// or has other records stays.
func (m *manager) dropRefused(ih string, loadedBefore bool) {
	if loadedBefore {
		return
	}
	m.dl.mu.Lock()
	for k := range m.dl.entries {
		if k.ih == ih {
			m.dl.mu.Unlock()
			return
		}
	}
	m.dl.mu.Unlock()
	if err := m.RemoveTorrentData(ih); err != nil && !errors.Is(err, ErrNoDownload) {
		logging.For("engine").Warn("dropping a refused download's torrent", "info_hash", ih, "err", err)
	}
}

// RemoveDownload forgets a download and deletes its data, unless the torrent
// is being read (then the file just stops being a download, and the janitor
// reclaims it later as usual).
func (m *manager) RemoveDownload(infoHash string, idx int) error {
	k := downloadKey{strings.ToLower(infoHash), idx}
	if idx == leftoverIdx {
		return m.RemoveTorrentData(k.ih)
	}
	if e, ok := m.loadedEngine(k.ih); ok && e.isReading(k.idx) {
		return ErrDownloadBusy // the next read would keep it again (review L3)
	}
	if !m.deleteDownload(k, nil) {
		return ErrNoDownload
	}
	// Removals by a client (DELETE /downloads): logged so a record that
	// disappears can be traced (lapsed leases log their own line).
	logging.For("engine").Info("removed download on request", "info_hash", k.ih, "file_idx", k.idx)
	return nil
}

// RemoveTorrentData forgets every record of a torrent and deletes its cache
// folder. A torrent being read keeps its data until the janitor reclaims it
// (it has no record left).
func (m *manager) RemoveTorrentData(infoHash string) error {
	ih := strings.ToLower(infoHash)
	m.dl.mu.Lock()
	found := false
	for k := range m.dl.entries {
		if k.ih == ih {
			delete(m.dl.entries, k)
			found = true
		}
	}
	if found {
		m.dl.saveLocked()
	}
	m.dl.mu.Unlock()
	m.mu.Lock()
	e, loaded := m.engines[ih]
	if loaded {
		e.mu.Lock()
		reading := e.openReaders > 0
		e.mu.Unlock()
		if reading {
			m.mu.Unlock()
			e.releaseAll()
			logging.For("engine").Info("removed torrent records on request (being read; data reclaimed later)", "info_hash", ih)
			return nil
		}
		finish := m.beginPurge(ih, e)
		m.mu.Unlock()
		finish()
		logging.For("engine").Info("removed torrent data on request", "info_hash", ih)
		return nil
	}
	m.mu.Unlock()
	dir := filepath.Join(m.cfg.CacheRoot, ih)
	if _, err := os.Stat(dir); err != nil {
		if found {
			return nil
		}
		return ErrNoDownload
	}
	if !m.removeFolder(ih) {
		logging.For("engine").Info("removed torrent records on request (in use again; data stays)", "info_hash", ih)
		return nil
	}
	logging.For("engine").Info("removed torrent data on request", "info_hash", ih)
	return nil
}

// Disk reports the cache volume's free and total space and the bytes the
// records' files occupy.
func (m *manager) Disk() types.DiskInfo {
	var used int64
	for _, d := range m.Downloads() {
		used += d.BytesOnDisk
	}
	free, total := freeSpace(m.cfg.CacheRoot)
	info := types.DiskInfo{Free: free, Total: total, Used: used, Low: lowDisk(free, total), Spare: diskSpare}
	if err := m.dl.saveError(); err != nil {
		info.SaveError = err.Error()
	}
	info.WriteError = m.dl.writeError()
	info.TooBig = m.tooBigFiles()
	return info
}

// tooBigFiles lists the played files that didn't fit, of loaded torrents.
func (m *manager) tooBigFiles() []types.TooBigFile {
	m.dl.mu.Lock()
	keys := make(map[downloadKey]int64, len(m.dl.tooBig))
	for k, n := range m.dl.tooBig {
		keys[k] = n
	}
	m.dl.mu.Unlock()
	var out []types.TooBigFile
	for k, n := range keys {
		if _, loaded := m.GetEngine(k.ih); loaded {
			out = append(out, types.TooBigFile{InfoHash: k.ih, FileIdx: k.idx, Needed: n})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].InfoHash != out[j].InfoHash {
			return out[i].InfoHash < out[j].InfoHash
		}
		return out[i].FileIdx < out[j].FileIdx
	})
	return out
}

// Free space under lowDiskShare of the disk or lowDiskBytes is low; a new
// download must leave diskSpare free.
const (
	lowDiskShare = 0.1
	lowDiskBytes = 20e9
	diskSpare    = 10e9
)

// freeSpace is diskSpace (replaced in tests).
var freeSpace = diskSpace

// fits reports whether file idx (size bytes) can be fetched whole and still
// leave diskSpare free.
func (m *manager) fits(e *engine, idx int, size int64) bool {
	var done int64
	if files := e.t.Files(); idx < len(files) {
		done = files[idx].BytesCompleted()
	}
	free, total := freeSpace(m.cfg.CacheRoot)
	return total <= 0 || size-done+diskSpare <= free
}

func lowDisk(free, total int64) bool {
	return total > 0 && (float64(free) < lowDiskShare*float64(total) || free < lowDiskBytes)
}

// scanLeftovers records every torrent cache folder that has no record and no
// loaded torrent as a leftover, and drops leftover records whose folder is
// gone. A folder whose videos hold less than testResidueBytes is what a source
// test left (with the extras its pieces wrote): it's deleted, not kept under a
// marker for the user to find (ten such rows on the owner's PC, 2026-12-14).
// Runs at start.
func (m *manager) scanLeftovers() {
	if m.mem != nil || m.cfg.CacheRoot == "" {
		return
	}
	dirs, err := os.ReadDir(m.cfg.CacheRoot)
	if err != nil {
		return
	}
	present := map[string]os.DirEntry{}
	for _, d := range dirs {
		if d.IsDir() && isHexInfoHash(d.Name()) {
			present[strings.ToLower(d.Name())] = d
		}
	}
	m.mu.RLock()
	loaded := make(map[string]bool, len(m.engines))
	for ih := range m.engines {
		loaded[ih] = true
	}
	m.mu.RUnlock()
	// The videos each unloaded folder holds (walked before taking the lock).
	videos := map[string]int64{}
	for ih := range present {
		if !loaded[ih] {
			videos[ih] = m.videoBytes(ih, "")
		}
	}
	var residue []string
	defer func() {
		for _, ih := range residue {
			if m.removeFolder(ih) {
				logging.For("engine").Info("deleted a source test's leftovers", "info_hash", ih)
			}
		}
	}()
	m.dl.mu.Lock()
	defer m.dl.mu.Unlock()
	recorded := map[string]bool{}
	changed := false
	for k, en := range m.dl.entries {
		if en.kind() != downloadLeftover {
			recorded[k.ih] = true
		}
	}
	for k, en := range m.dl.entries {
		if en.kind() == downloadLeftover {
			if _, ok := present[k.ih]; !ok {
				delete(m.dl.entries, k)
				changed = true
			} else if v, walked := videos[k.ih]; walked && !recorded[k.ih] && v < testResidueBytes {
				delete(m.dl.entries, k)
				residue = append(residue, k.ih)
				changed = true
			}
		}
	}
	for ih, d := range present {
		key := downloadKey{ih, leftoverIdx}
		if _, ok := m.dl.entries[key]; ok || recorded[ih] || loaded[ih] || slices.Contains(residue, ih) {
			continue
		}
		if videos[ih] < testResidueBytes {
			residue = append(residue, ih)
			continue
		}
		added := time.Now()
		if info, err := d.Info(); err == nil {
			added = info.ModTime()
		}
		name := ""
		if sub, err := os.ReadDir(filepath.Join(m.cfg.CacheRoot, d.Name())); err == nil && len(sub) == 1 {
			name = strings.TrimSuffix(sub[0].Name(), ".part")
		}
		m.dl.entries[key] = &downloadEntry{InfoHash: ih, FileIdx: leftoverIdx, Kind: downloadLeftover, Name: name, AddedAt: added}
		changed = true
		logging.For("engine").Info("found leftover cache folder", "info_hash", ih)
	}
	if changed {
		m.dl.saveLocked()
	}
}

// deleteDownload forgets a download and deletes its data, when cond (nil:
// always) still holds for its record: checked under the registry's lock, so
// a record kept (played, downloaded) since the caller looked stays (review
// M1). The whole torrent directory goes when no other download of it remains
// and nothing worth keeping is beside it (keepsFolder), otherwise just the
// file (the torrent is unloaded for that, and the file's pieces are marked
// incomplete; boundary pieces shared with a neighbouring file stay). A
// torrent being read keeps its data. Reports whether it forgot the record.
func (m *manager) deleteDownload(k downloadKey, cond func(*downloadEntry) bool) bool {
	m.sampleOne(k, time.Now()) // its layout, if the sampler hasn't learnt it yet
	m.dl.mu.Lock()
	en, ok := m.dl.entries[k]
	if !ok || (cond != nil && !cond(en)) {
		m.dl.mu.Unlock()
		return false
	}
	gone := *en
	delete(m.dl.entries, k)
	m.dl.saveLocked()
	m.dl.mu.Unlock()
	unlock, loaded, free := m.lockTorrent(k.ih, true)
	if !free {
		if e, ok := m.loadedEngine(k.ih); ok {
			e.release(k.idx) // read: its data stays until the janitor reclaims it
		}
		return true
	}
	defer unlock()
	others := m.hasRecords(k.ih)
	if !others && !m.keepsFolder(k.ih, gone.Path) {
		_ = os.RemoveAll(filepath.Join(m.cfg.CacheRoot, k.ih))
		m.forgetTorrent(k.ih)
		m.dl.mu.Lock()
		if _, marked := m.dl.entries[downloadKey{k.ih, leftoverIdx}]; marked {
			delete(m.dl.entries, downloadKey{k.ih, leftoverIdx})
			m.dl.saveLocked()
		}
		m.dl.mu.Unlock()
		return true
	}
	if !others {
		// Videos beside it with data of their own stay (deleted only on
		// request), under a marker.
		m.markFolder(k.ih)
	}
	m.deleteFileData(gone)
	if loaded {
		m.kick(jobDownloads) // reload the torrent for its other downloads
	}
	return true
}

// keepsFolder reports whether ih's folder holds, besides the file at path
// (being deleted), videos worth keeping: with data of their own, and more
// than a test's residue in all. Extras never count (scanLeftovers' rule).
func (m *manager) keepsFolder(ih, path string) bool {
	return m.folderHasOtherData(ih, path) && m.videoBytes(ih, path) >= testResidueBytes
}

// ReleaseDownload ends interest in a record by the origins named: they are
// dropped from it, and the record and its data are deleted when nothing else
// wants it, decided under the registry's lock (review M1). Deleted: a test
// (temporary), or a kept file that held one of origins and holds no other
// (one kept by the user or played since stays), unless keepComplete and it
// finished. A file being read is never deleted. Reports whether it deleted.
func (m *manager) ReleaseDownload(infoHash string, idx int, origins []string, keepComplete bool) bool {
	k := downloadKey{strings.ToLower(infoHash), idx}
	if e, ok := m.loadedEngine(k.ih); ok && e.isReading(idx) {
		return false
	}
	deleted := m.deleteDownload(k, func(en *downloadEntry) bool {
		if en.kind() == types.DownloadTemporary {
			return true
		}
		if en.kind() != types.DownloadKept || (keepComplete && en.Complete) {
			return false
		}
		held, other := false, false
		for _, o := range en.Origins {
			if slices.Contains(origins, o) {
				held = true
			} else {
				other = true
			}
		}
		if held && other {
			en.Origins = slices.DeleteFunc(slices.Clone(en.Origins), func(o string) bool { return slices.Contains(origins, o) })
			m.dl.saveLocked()
		}
		return held && !other
	})
	if deleted {
		logging.For("engine").Info("released download", "info_hash", k.ih, "file_idx", k.idx, "origins", origins)
	}
	return deleted
}

// deleteFileData deletes one file's data from an unloaded torrent's cache dir
// and marks the pieces wholly inside it incomplete.
func (m *manager) deleteFileData(en downloadEntry) {
	if en.Path == "" {
		return
	}
	p := filepath.Join(m.cfg.CacheRoot, en.InfoHash, filepath.FromSlash(en.Path))
	for _, f := range []string{p, p + ".part"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			logging.For("engine").Warn("deleting downloaded file", "path", f, "err", err)
		}
	}
	if m.completion == nil {
		return
	}
	ih := metainfo.NewHashFromHex(en.InfoHash)
	for i := en.PieceBegin; i < en.PieceEnd; i++ {
		if err := m.completion.Set(metainfo.PieceKey{InfoHash: ih, Index: i}, g.Some(false)); err != nil {
			logging.For("engine").Warn("marking piece incomplete", "info_hash", en.InfoHash, "piece", i, "err", err)
			return
		}
	}
}

// fileLayout returns file idx's path relative to the torrent's cache dir and
// the range of pieces lying wholly inside it ([begin, end)).
func (e *engine) fileLayout(idx int) (path string, begin, end int) {
	info := e.t.Info()
	files := e.t.Files()
	if info == nil || idx < 0 || idx >= len(files) || info.PieceLength <= 0 {
		return "", 0, 0
	}
	f := files[idx]
	pl := info.PieceLength
	off, stop := f.Offset(), f.Offset()+f.Length()
	begin = int((off + pl - 1) / pl)
	end = int(stop / pl)
	if stop == info.TotalLength() {
		end = info.NumPieces()
	}
	if end < begin {
		end = begin
	}
	return f.Path(), begin, end
}

// waitFileSize waits (bounded) for the torrent's metadata and returns file
// idx's size.
func (m *manager) waitFileSize(e *engine, idx int) (int64, error) {
	select {
	case <-e.t.GotInfo():
	case <-time.After(addMetadataTimeout):
		return 0, types.ErrDownloadNoMetadata
	case <-m.done:
		return 0, types.ErrDownloadNoMetadata
	}
	files := e.t.Files()
	if idx >= len(files) {
		return 0, ErrNoDownload
	}
	return files[idx].Length(), nil
}

// torrentReading reports whether infoHash is loaded with open readers.
func (m *manager) torrentReading(ih string) bool {
	m.mu.RLock()
	e, ok := m.engines[ih]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.openReaders > 0
}

// waitPurge blocks while infoHash's cache directory is being deleted.
func (m *manager) waitPurge(ih string) {
	m.mu.RLock()
	ch, ok := m.purging[ih]
	m.mu.RUnlock()
	if ok {
		<-ch
	}
}

// tickDownloads re-adds the torrents of incomplete, unpaused downloads
// (after a restart), and unloads torrents whose downloads are all complete
// and that nothing reads. Runs at start and on each janitor tick.
func (m *manager) tickDownloads() {
	if m.mem != nil {
		return
	}
	m.expireTemporary()
	m.dl.mu.Lock()
	type torrentState struct {
		trackers   []string
		incomplete []int
	}
	byTorrent := map[string]*torrentState{}
	ranks := map[downloadKey]fileRank{}
	for k, en := range m.dl.entries {
		if en.kind() != types.DownloadKept {
			continue
		}
		st := byTorrent[k.ih]
		if st == nil {
			st = &torrentState{}
			byTorrent[k.ih] = st
		}
		st.trackers = mergeStrings(st.trackers, en.Trackers)
		if !en.Complete && !en.Paused {
			st.incomplete = append(st.incomplete, k.idx)
			ranks[k] = fileRank{idx: k.idx, order: en.Order, added: en.AddedAt}
		}
	}
	m.dl.mu.Unlock()
	active := false
	for _, st := range byTorrent {
		active = active || len(st.incomplete) > 0
	}
	m.setAwake(active)
	defer m.checkDrained(active)
	for ih, st := range byTorrent {
		m.mu.RLock()
		e, loaded := m.engines[ih]
		m.mu.RUnlock()
		if len(st.incomplete) > 0 {
			if !loaded {
				if _, err := m.EnsureEngine(ih, types.AddOptions{Trackers: st.trackers}); err != nil {
					logging.For("engine").Warn("resuming download", "info_hash", ih, "err", err)
					continue
				}
				logging.For("engine").Info("resumed download", "info_hash", ih, "files", len(st.incomplete))
			}
			for _, idx := range st.incomplete {
				m.startDownload(ih, idx)
			}
			if e, ok := m.loadedEngine(ih); ok && e.hasInfo() {
				rs := make([]fileRank, 0, len(st.incomplete))
				for _, idx := range st.incomplete {
					r := ranks[downloadKey{ih, idx}]
					r.reading = e.isReading(idx)
					rs = append(rs, r)
				}
				e.setFirst(firstFile(rs))
			}
			// Sample now so finished files are noticed.
			for _, idx := range st.incomplete {
				m.sampleOne(downloadKey{ih, idx}, time.Now())
			}
			continue
		}
		if loaded {
			m.unloadIfDone(ih, e)
		}
	}
}

// fileRank is what decides which of a torrent's incomplete kept files
// downloads first.
type fileRank struct {
	idx     int
	order   int
	added   time.Time
	reading bool
}

// firstFile picks the file of a torrent that downloads first: one being
// played, else the lowest order (0, unranked, after every ranked one), else
// the oldest record. -1 for none.
func firstFile(rs []fileRank) int {
	best := -1
	var b fileRank
	less := func(x, y fileRank) bool {
		if x.reading != y.reading {
			return x.reading
		}
		xo, yo := x.order, y.order
		if xo == 0 {
			xo = math.MaxInt
		}
		if yo == 0 {
			yo = math.MaxInt
		}
		if xo != yo {
			return xo < yo
		}
		if !x.added.Equal(y.added) {
			return x.added.Before(y.added)
		}
		return x.idx < y.idx
	}
	for _, r := range rs {
		if best < 0 || less(r, b) {
			best, b = r.idx, r
		}
	}
	return best
}

// setFirst gives background file idx High priority, so peers that have its
// pieces send those first and the other background files take what's left
// (a player's readahead still outranks it); the previous first file goes back
// to Normal. -1 clears it. prioMu keeps a pause (setKept) from landing
// between the check and the SetPriority, which would leave a paused file at
// High.
func (e *engine) setFirst(idx int) {
	files := e.t.Files()
	e.prioMu.Lock()
	defer e.prioMu.Unlock()
	e.mu.Lock()
	prev, had := e.first, e.firstSet
	prevBackground := e.isKeptLocked(prev)
	bg := e.isKeptLocked(idx)
	if idx >= 0 && !bg {
		idx = -1
	}
	e.first, e.firstSet = idx, idx >= 0
	e.mu.Unlock()
	if testHookFirstChecked != nil {
		testHookFirstChecked()
	}
	if had && prev != idx && prevBackground && prev >= 0 && prev < len(files) {
		files[prev].SetPriority(torrent.PiecePriorityNormal)
	}
	if idx >= 0 && idx < len(files) {
		files[idx].SetPriority(torrent.PiecePriorityHigh)
	}
}

// testHookFirstChecked runs in setFirst between its check and SetPriority
// (tests only).
var testHookFirstChecked func()

// isFirst reports whether file idx is its torrent's first file (setFirst).
func (e *engine) isFirst(idx int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.firstSet && e.first == idx
}

// loadedEngine returns ih's engine if it's loaded.
func (m *manager) loadedEngine(ih string) (*engine, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.engines[ih]
	return e, ok
}

// expireTemporary deletes temporary files whose lease lapsed, unless a reader
// has the torrent open (the player is about to make it kept).
func (m *manager) expireTemporary() {
	now := time.Now()
	m.dl.mu.Lock()
	var lapsed []downloadKey
	for k, en := range m.dl.entries {
		if en.kind() == types.DownloadTemporary && now.After(en.leaseUntil) {
			lapsed = append(lapsed, k)
		}
	}
	m.dl.mu.Unlock()
	for _, k := range lapsed {
		if m.torrentReading(k.ih) {
			continue
		}
		if m.deleteDownload(k, stillLapsed) {
			logging.For("engine").Info("removed temporary file (lease lapsed)", "info_hash", k.ih, "file_idx", k.idx)
		}
	}
}

// stillLapsed is expireTemporary's rule, checked again at the delete: a
// test promoted (kept, played) since the list was made stays (review M1).
func stillLapsed(en *downloadEntry) bool {
	return en.kind() == types.DownloadTemporary && time.Now().After(en.leaseUntil)
}

// setAwake keeps the system awake while downloads are being fetched.
func (m *manager) setAwake(active bool) {
	m.dl.mu.Lock()
	changed := m.dl.awakeOn != active
	m.dl.awakeOn = active
	awake := m.dl.awake
	m.dl.mu.Unlock()
	if !changed {
		return
	}
	awake(active)
	if active {
		logging.For("engine").Info("keeping the system awake while downloads run")
	} else {
		logging.For("engine").Info("downloads idle; the system may sleep")
	}
}

// SetExitWhenDone turns exit-when-done on or off: when on, the process exits
// (Drained closes) once no download is left to fetch and no torrent is being
// read. Turning it on checks at once.
func (m *manager) SetExitWhenDone(on bool) {
	m.dl.mu.Lock()
	m.dl.exitWhenDone = on
	m.dl.mu.Unlock()
	if on {
		m.kick(jobDownloads)
	}
}

// Drained is closed when exit-when-done is on and the work is done.
func (m *manager) Drained() <-chan struct{} { return m.dl.drained }

// checkDrained closes drained when exit-when-done is on, no download is
// active and no torrent has an open reader.
func (m *manager) checkDrained(active bool) {
	m.dl.mu.Lock()
	on := m.dl.exitWhenDone
	m.dl.mu.Unlock()
	if !on || active {
		return
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, e := range m.engines {
		e.mu.Lock()
		reading := e.openReaders > 0
		e.mu.Unlock()
		if reading {
			return
		}
	}
	m.dl.drainOnce.Do(func() {
		logging.For("engine").Info("downloads done; exiting (exit when done)")
		close(m.dl.drained)
	})
}

// unloadIfDone drops a torrent whose downloads are all complete and that has
// no readers, keeping its data on disk (unlike beginPurge).
func (m *manager) unloadIfDone(ih string, e *engine) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.engines[ih] != e {
		return
	}
	e.mu.Lock()
	busy := e.openReaders > 0 || time.Since(e.lastAccess) < time.Minute
	e.mu.Unlock()
	if busy {
		return
	}
	m.unloadLocked(ih, e)
	logging.For("engine").Info("unloaded completed downloads", "info_hash", ih)
}

// diagBegin starts a torrent's diagnostics (trace and dial log) as it loads;
// diagForget drops them when it is removed or unloaded. The API's request log
// is keyed by time instead (reqLog.get), so a reload starts it afresh too.
func (m *manager) diagBegin(ih string, at time.Time) {
	m.dials.begin(ih, at)
	m.trace.begin(ih, at)
}

func (m *manager) diagForget(ih string) {
	m.dials.forget(ih)
	m.trace.forget(ih)
}

// unloadLocked drops a torrent without deleting its data. m.mu held.
func (m *manager) unloadLocked(ih string, e *engine) {
	e.t.Drop()
	delete(m.engines, ih)
	m.diagForget(ih)
}

// stopUnwanted drops every file no record wants to priority None, unless it
// is being read: what removing the torrent would have stopped, short of
// deleting its data.
func (e *engine) stopUnwanted() {
	if !e.hasInfo() {
		return
	}
	files := e.t.Files()
	e.mu.Lock()
	var stop []int
	for i := range files {
		if e.reading[i] == 0 && !e.isWantedLocked(i) {
			stop = append(stop, i)
			delete(e.selected, i)
			delete(e.primed, i)
			delete(e.prefetched, i)
		}
	}
	e.mu.Unlock()
	for _, i := range stop {
		files[i].SetPriority(torrent.PiecePriorityNone)
	}
	e.releaseBoundary(stop)
}
