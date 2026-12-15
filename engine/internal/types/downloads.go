// Stremio Turbo: the downloads registry's API types (internal/engine/downloads.go).

package types

import (
	"errors"
	"time"
)

// Downloader is implemented by engine managers that keep a record of every
// file on disk: kept files (downloaded whole in the background, persisted, and
// deleted only on request), temporary ones (a client measuring candidates:
// primed, leased, deleted when the lease lapses), and lists unkept files
// (data on disk with no record of its own).
type Downloader interface {
	AddDownload(infoHash string, fileIdx int, opts AddOptions, req DownloadRequest) (Download, error)
	Downloads() []Download
	// Download is one record (no unkept files: no disk walk), false when
	// there's none.
	Download(infoHash string, fileIdx int) (Download, bool)
	UpdateDownload(infoHash string, fileIdx int, patch DownloadPatch) (Download, error)
	RemoveDownload(infoHash string, fileIdx int) error
	// ReleaseDownload drops origins from a record and deletes it (with its
	// data) only if nothing else wants it then: a test, or a kept file held
	// by those origins alone (not a finished one when keepComplete).
	// Reports whether it deleted.
	ReleaseDownload(infoHash string, fileIdx int, origins []string, keepComplete bool) bool
	// RemoveTorrentData forgets every record of a torrent and deletes its
	// cache folder (a leftover, or a whole show's group).
	RemoveTorrentData(infoHash string) error
	// RemoveUnkept deletes one unkept file (data on disk with no record)
	// from a torrent's folder, by its path relative to that folder.
	RemoveUnkept(infoHash, path string) error
	// Disk reports the cache volume's space and what the records use.
	Disk() DiskInfo
	// SetExitWhenDone makes the process exit once no kept file is left to
	// fetch and no torrent is being read (the launcher leaves the server
	// running after the player closes to finish downloads).
	SetExitWhenDone(on bool)
	// SetOwner ties the server's lifetime to an app process: when it exits,
	// exit-when-done turns on. A new owner turns it off; 0 clears it.
	SetOwner(pid int) error
}

// DownloadKind is what a record is kept for.
type DownloadKind string

// Download kinds.
const (
	DownloadKept      DownloadKind = "kept"      // downloaded whole; deleted only on request
	DownloadTemporary DownloadKind = "temporary" // primed for a measurement; deleted when its lease lapses
	// A file with data on disk and no record of its own (an episode that was
	// streamed and never kept, a folder from an earlier run). Listed, not
	// stored: found on each listing. Identified by Path; fileIdx is its index
	// when the torrent's file list is known, else -1 (see Download.Info).
	DownloadUnkept DownloadKind = "unkept"
)

// An unkept file's Info while its torrent's file list isn't known (so its
// size and progress aren't either).
const (
	DownloadInfoPending = "pending" // being fetched from the swarm
	DownloadInfoMissing = "missing" // nobody answered; retried at the next start
)

// DownloadMeta names the episode a file was added for (the client's ids).
type DownloadMeta struct {
	MetaID  string `json:"metaId,omitempty"`
	VideoID string `json:"videoId,omitempty"`
	Type    string `json:"type,omitempty"`
	// What a client shows for the file: the show's name and poster, and the
	// episode's season, number and title.
	Name    string `json:"name,omitempty"`
	Poster  string `json:"poster,omitempty"`
	Season  int    `json:"season,omitempty"`
	Episode int    `json:"episode,omitempty"`
	Title   string `json:"title,omitempty"`
	// Runtime is the episode's length in seconds (a client shows bitrate).
	Runtime int `json:"runtime,omitempty"`
	// Quality is the quality row it was downloaded from ("4k HDR"), when a
	// download chose it.
	Quality string `json:"quality,omitempty"`
}

// DownloadRequest is what a client asks for when adding a file (POST
// /downloads): its kind (kept by default), why (origin), the episode, and
// for a temporary file where playback would start (0-1).
type DownloadRequest struct {
	Kind          DownloadKind  `json:"kind,omitempty"`
	Origin        string        `json:"origin,omitempty"`
	Meta          *DownloadMeta `json:"meta,omitempty"`
	StartFraction float64       `json:"startFraction,omitempty"`
	// Order ranks a kept file among its torrent's other kept files: the
	// incomplete one with the lowest order downloads first (High priority),
	// the rest take what it can't use. 0 is unranked (after ranked ones, by
	// when they were added). Clients send season*1000 + episode.
	Order int `json:"order,omitempty"`
}

// DiskInfo is GET /downloads/disk: the cache volume's free and total bytes,
// and the bytes the records' files occupy on disk.
type DiskInfo struct {
	Free  int64 `json:"free"`
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
	// Low: free space is under 10% of the disk or 20 GB (the one rule every
	// client warns by).
	Low bool `json:"low"`
	// Spare is the free space a new download must leave (a season download
	// that wouldn't is refused).
	Spare int64 `json:"spare"`
	// SaveError is the last failed write of the downloads registry, empty
	// while writes succeed.
	SaveError string `json:"saveError,omitempty"`
	// WriteError is the last failed write of downloaded data (disk full,
	// drive gone), empty once every torrent it paused is resumed.
	WriteError string `json:"writeError,omitempty"`
	// TooBig lists played files that don't fit in the free space (leaving
	// Spare): they stream but aren't kept or downloaded whole. Only files of
	// loaded torrents; a file leaves the list once it's kept.
	TooBig []TooBigFile `json:"tooBig,omitempty"`
}

// TooBigFile is a played file the disk has no room to keep (DiskInfo.TooBig).
type TooBigFile struct {
	InfoHash string `json:"infoHash"`
	FileIdx  int    `json:"fileIdx"`
	// Needed is what keeping it would still write: its size less what's on
	// disk.
	Needed int64 `json:"needed"`
}

// PauseDisk is the PauseReason of a record paused because writing its
// torrent's data failed; resuming retries.
const PauseDisk = "disk"

// ErrNoDownload is returned for an unknown download.
var ErrNoDownload = errors.New("no such download")

// ErrDownloadsNeedDisk is returned when the engine keeps pieces in RAM only.
var ErrDownloadsNeedDisk = errors.New("downloads need the disk piece cache")

// ErrDownloadKind is returned for an unknown DownloadRequest.Kind (a client
// can add kept or temporary files only).
var ErrDownloadKind = errors.New(`kind must be "kept" or "temporary"`)

// ErrDownloadBusy is returned when a file can't be deleted because its
// torrent is being read.
var ErrDownloadBusy = errors.New("the torrent is being read; stop playback first")

// ErrDownloadPath is returned for a partial path that isn't an unrecorded
// file inside the torrent's folder.
var ErrDownloadPath = errors.New("path is not an unrecorded file in the torrent's folder")

// ErrDownloadNoMetadata is returned when a new download's torrent metadata
// (needed for the file's size) did not arrive in time; retry later.
var ErrDownloadNoMetadata = errors.New("torrent metadata not available yet")

// ErrDiskFull is returned when a kept file wouldn't fit: what it still
// needs plus DiskInfo.Spare is more than the free space.
var ErrDiskFull = errors.New("not enough free disk space for this file")

// DownloadState is a download's progress state.
type DownloadState string

// Download states.
const (
	DownloadQueued      DownloadState = "queued"      // waiting for the torrent's metadata
	DownloadDownloading DownloadState = "downloading" // fetching in the background
	DownloadPaused      DownloadState = "paused"
	DownloadComplete    DownloadState = "complete"
	DownloadIdle        DownloadState = "idle" // a temporary or leftover file not being fetched
)

// Download is one record (GET /downloads).
type Download struct {
	InfoHash string        `json:"infoHash"`
	FileIdx  int           `json:"fileIdx"`
	Kind     DownloadKind  `json:"kind"`
	Origins  []string      `json:"origins,omitempty"`
	Meta     *DownloadMeta `json:"meta,omitempty"`
	Name     string        `json:"name,omitempty"`
	// Playable: a video a player plays (not an extra: art, NFO, a sample).
	Playable       bool  `json:"playable"`
	Size           int64 `json:"size"`
	BytesCompleted int64 `json:"bytesCompleted"`
	// BytesOnDisk is the space the file's data occupies (allocated, so the
	// holes of a sparse file don't count).
	BytesOnDisk int64         `json:"bytesOnDisk"`
	Rate        float64       `json:"rate"` // bytes per second, over the last 5 s
	State       DownloadState `json:"state"`
	// Phase is the one reading of the record's state every client shows.
	Phase DownloadPhase `json:"phase"`
	// Progress is BytesCompleted / Size (0 while the size is unknown).
	Progress float64 `json:"progress"`
	// LastProgressAt is when a kept file still to fetch last gained a step of
	// bytes (1% of it, at most 16 MiB: a trickle is stuck too), as far as this
	// engine run has watched it; StalledSince is set while its phase is
	// stalled.
	LastProgressAt *time.Time `json:"lastProgressAt,omitempty"`
	StalledSince   *time.Time `json:"stalledSince,omitempty"`
	Watched        bool       `json:"watched"`
	// PauseReason says why the engine paused the record ("" when the user
	// did): PauseDisk after a write to disk failed.
	PauseReason string     `json:"pauseReason,omitempty" ts:"'disk'"`
	AddedAt     time.Time  `json:"addedAt"`
	LastPlayed  *time.Time `json:"lastPlayed,omitempty"`
	// Path is an unkept file's path relative to its torrent's folder.
	Path string `json:"path,omitempty"`
	// Info is set on an unkept file whose torrent's file list isn't known:
	// DownloadInfoPending or DownloadInfoMissing (Size is then 0).
	Info string `json:"info,omitempty" ts:"'pending' | 'missing'"`
	// Streaming is true while a reader has the file open (it's playing).
	Streaming bool `json:"streaming,omitempty"`
	// Peers is the torrent's connected peers while it's loaded.
	Peers int `json:"peers,omitempty"`
	// Order is the record's DownloadRequest.Order; First is true on the file
	// of its torrent that downloads first.
	Order int  `json:"order,omitempty"`
	First bool `json:"first,omitempty"`
}

// DownloadPhase is a record's state as clients show it.
type DownloadPhase string

const (
	// DownloadPhaseQueued: to fetch, its torrent not loaded or its file list not known yet.
	DownloadPhaseQueued DownloadPhase = "queued"
	// DownloadPhaseFetching: downloading.
	DownloadPhaseFetching DownloadPhase = "fetching"
	// DownloadPhaseWaiting: another file of its torrent downloads first (the earliest episode).
	DownloadPhaseWaiting DownloadPhase = "waiting"
	// DownloadPhaseStalled: no byte gained for 10 minutes.
	DownloadPhaseStalled DownloadPhase = "stalled"
	// DownloadPhasePaused: paused by the user.
	DownloadPhasePaused DownloadPhase = "paused"
	// DownloadPhaseComplete: all of the file is on disk (kept or unkept).
	DownloadPhaseComplete DownloadPhase = "complete"
	// DownloadPhaseTesting: a temporary file (smart play measuring a source).
	DownloadPhaseTesting DownloadPhase = "testing"
	// DownloadPhasePartial: an unkept file with part of its data on disk.
	DownloadPhasePartial DownloadPhase = "partial"
	// DownloadPhaseUnknown: an unkept file whose torrent's file list isn't known.
	DownloadPhaseUnknown DownloadPhase = "unknown"
)

// DownloadPatch changes a download (PATCH /downloads/:infoHash/:fileIdx); nil fields are kept.
type DownloadPatch struct {
	Paused  *bool         `json:"paused,omitempty"`
	Watched *bool         `json:"watched,omitempty"`
	Meta    *DownloadMeta `json:"meta,omitempty"` // replaces the record's meta
}
