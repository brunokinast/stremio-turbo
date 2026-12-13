package types

import (
	"encoding/json"
	"strconv"
)

// EngineState is the one document every client reads the engine from (GET
// /state, pushed by GET /state/stream): what is on disk and downloading, the
// disk, and whether peers can reach the engine. Clients change it through
// the REST commands; the feed then pushes the change.
type EngineState struct {
	// Downloads are the records and unkept files, by DownloadStateKey.
	// Null when the engine keeps no records (RAM-only cache).
	Downloads map[string]Download `json:"downloads"`
	// Disk is the cache volume (null without records).
	Disk *DiskInfo `json:"disk"`
	// Incoming is the peers that connected in (null when not counted).
	Incoming *IncomingStats `json:"incoming"`
	// Playback is smart play's sessions, by id (null without records).
	Playback map[string]PlaySession `json:"playback"`
	// Seasons is the open season choosers, by id.
	Seasons map[string]SeasonView `json:"seasons"`
	// Jobs is the download jobs running or recently ended, by id.
	Jobs map[string]DownloadJob `json:"jobs"`
	// Episodes is every episode's download with something to show
	// (choosing, downloading, paused, stuck, failed, on disk), by
	// EpisodeKey: what clients show; Downloads and Jobs are the detail.
	Episodes map[string]EpisodeDownload `json:"episodes"`
	// Cast is casting: the TVs found and the cast in progress (null when
	// casting is off).
	Cast *CastState `json:"cast"`
	// KeepAlive is why the engine needs its device to keep it running even
	// with the app in the background: "cast" (a TV fetches from it),
	// "downloads" (files are being fetched). Empty when it may be suspended;
	// the Android app runs a foreground service while it isn't.
	KeepAlive []string `json:"keepAlive"`
}

// StateSnapshot is the whole document at a revision. BootID changes when the
// engine restarts; Rev grows by one with each change within a boot.
type StateSnapshot struct {
	BootID string      `json:"bootId"`
	Rev    uint64      `json:"rev"`
	State  EngineState `json:"state"`
}

// StatePatch takes the document from Rev-1 to Rev (RFC 6902 operations).
type StatePatch struct {
	BootID string    `json:"bootId"`
	Rev    uint64    `json:"rev"`
	Ops    []PatchOp `json:"ops"`
}

// PatchOp is one JSON Patch operation: add, remove or replace.
type PatchOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value,omitempty" ts:"unknown"`
}

// DownloadStateKey is a download's key in EngineState.Downloads: infoHash:
// fileIdx for a record, u:infoHash:path for an unkept file.
func DownloadStateKey(d Download) string {
	if d.Kind == DownloadUnkept {
		return "u:" + d.InfoHash + ":" + d.Path
	}
	return d.InfoHash + ":" + strconv.Itoa(d.FileIdx)
}
