package engine

import (
	"os"
	"path/filepath"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// The sampler (the sampler job, sched.go): every second while a recorded
// torrent is loaded, every idleSample otherwise, it reads each record's
// progress once and keeps what every view reports: the rate over the last
// rateWindow, when the file last gained bytes, completion, the name, size and
// layout learnt from metadata, and the space on disk. Views read these and
// change nothing, so every client sees the same rate whatever its polling.
const (
	idleSample  = 10 * time.Second
	rateWindow  = 5 * time.Second
	onDiskEvery = 10 * time.Second
	stallAfter  = 10 * time.Minute
	// A kept file that hasn't had a single byte (no metadata, no peer: a
	// blind pick of a dead source, trip-11's 480p) says so sooner, once its
	// torrent is active (one waiting for its turn isn't stuck).
	noBytesAfter = 3 * time.Minute
	// Progress counts in steps of 1% of the file, at most progressStepMax: a
	// source that trickles (trip-13's 480p: 3.6 MB of 1.5 GB in 13 min, a
	// few KB now and then) is stuck too, not only one that sends nothing.
	progressStepMax = 16 << 20
	rateSamples     = 6
	minRateSpan     = time.Second
)

type progressSample struct {
	at    time.Time
	bytes int64
}

// fileProgress is a record's file as its loaded torrent sees it.
type fileProgress struct {
	loaded, known bool
	done, size    int64
	name          string
}

func (m *manager) progressOf(k downloadKey) (fileProgress, *engine) {
	m.mu.RLock()
	e, loaded := m.engines[k.ih]
	m.mu.RUnlock()
	p := fileProgress{loaded: loaded}
	if loaded && e.hasInfo() {
		if files := e.t.Files(); k.idx >= 0 && k.idx < len(files) {
			f := files[k.idx]
			p.done, p.size, p.name, p.known = f.BytesCompleted(), f.Length(), f.DisplayPath(), true
		}
	}
	return p, e
}

func (m *manager) sampleDownloads() {
	if m.mem != nil {
		return
	}
	now := time.Now()
	m.dl.mu.Lock()
	keys := make([]downloadKey, 0, len(m.dl.entries))
	for k, en := range m.dl.entries {
		if en.kind() != downloadLeftover {
			keys = append(keys, k)
		}
	}
	idle := now.Sub(m.dl.lastSample) < idleSample
	m.dl.mu.Unlock()
	if idle && !m.anyRecordLoaded(keys) {
		return
	}
	m.dl.mu.Lock()
	m.dl.lastSample = now
	m.dl.mu.Unlock()
	for _, k := range keys {
		m.sampleOne(k, now)
	}
}

func (m *manager) anyRecordLoaded(keys []downloadKey) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, k := range keys {
		if _, ok := m.engines[k.ih]; ok {
			return true
		}
	}
	return false
}

// sampleOne takes one sample of a record.
func (m *manager) sampleOne(k downloadKey, now time.Time) {
	p, e := m.progressOf(k)
	m.dl.mu.Lock()
	en, ok := m.dl.entries[k]
	if !ok || en.kind() == downloadLeftover {
		m.dl.mu.Unlock()
		return
	}
	if p.known {
		if en.Name != p.name || en.Size != p.size || en.Path == "" {
			en.Name, en.Size = p.name, p.size
			en.Path, en.PieceBegin, en.PieceEnd = e.fileLayout(k.idx)
			m.dl.touchLocked()
		}
		if !en.Complete && p.size > 0 && p.done >= p.size {
			en.Complete = true
			m.dl.touchLocked()
		} else if en.Complete && p.size > 0 && p.done < p.size && en.kind() == types.DownloadKept {
			// Complete is what the file was; a loaded torrent tells what it
			// is: pieces lost since (the file removed or cut short, the
			// completion rows gone) are fetched again (review M5).
			en.Complete = false
			m.dl.touchLocked()
			logging.For("engine").Warn("a finished download lost data: fetching it again", "info_hash", k.ih, "file_idx", k.idx, "have", p.done, "size", p.size)
			defer m.kick(jobDownloads)
		}
		last := len(en.samples) - 1
		grew := last < 0 || p.done > en.samples[last].bytes
		en.samples = append(en.samples, progressSample{now, p.done})
		for len(en.samples) > rateSamples || (len(en.samples) > 2 && now.Sub(en.samples[0].at) > rateWindow) {
			en.samples = en.samples[1:]
		}
		if span := en.samples[len(en.samples)-1].at.Sub(en.samples[0].at); span >= minRateSpan {
			en.rate = max(0, float64(en.samples[len(en.samples)-1].bytes-en.samples[0].bytes)/span.Seconds())
		}
		if grew && last >= 0 {
			markProgress(en, p.done, p.size, now)
		}
	} else {
		en.samples, en.rate = nil, 0
	}
	// When it last moved, for the stall rule: watched from the first sample
	// of a kept file still to fetch; reset by a pause or completion.
	if en.kind() != types.DownloadKept || en.Complete || en.Paused {
		en.lastProgressAt = time.Time{}
	} else if en.lastProgressAt.IsZero() {
		en.lastProgressAt, en.progressMark = now, p.done
	}
	en.sampledAt = now
	stat := en.Path != "" && now.Sub(en.onDiskAt) >= onDiskEvery
	path := en.Path
	m.dl.mu.Unlock()
	if stat {
		size := m.onDiskSize(k.ih, path)
		m.dl.mu.Lock()
		if en, ok := m.dl.entries[k]; ok {
			en.onDisk, en.onDiskAt = size, now
		}
		m.dl.mu.Unlock()
	}
}

// markProgress moves a watched file's lastProgressAt once it has gained a
// step (progressStep) since the last mark.
func markProgress(en *downloadEntry, done, size int64, now time.Time) {
	if !en.lastProgressAt.IsZero() && done-en.progressMark >= progressStep(size) {
		en.lastProgressAt, en.progressMark = now, done
	}
}

// progressStep is the gain that counts as progress for a file of size bytes.
func progressStep(size int64) int64 {
	return max(1, min(size/100, progressStepMax))
}

// onDiskSize returns the allocated bytes of a recorded file (its final name
// or its .part).
func (m *manager) onDiskSize(ih, path string) int64 {
	if path == "" || m.cfg.CacheRoot == "" {
		return 0
	}
	p := filepath.Join(m.cfg.CacheRoot, ih, filepath.FromSlash(path))
	for _, f := range []string{p, p + ".part"} {
		if info, err := os.Stat(f); err == nil {
			return allocatedSize(f, info)
		}
	}
	return 0
}

// phaseOf is a record's phase: the one reading of its state every client
// shows. d.mu held.
func phaseOf(en *downloadEntry, p fileProgress, waiting bool, now time.Time) types.DownloadPhase {
	switch {
	case en.Complete || (p.known && p.size > 0 && p.done >= p.size):
		return types.DownloadPhaseComplete
	case en.Paused:
		return types.DownloadPhasePaused
	case en.kind() == types.DownloadTemporary:
		return types.DownloadPhaseTesting
	case waiting:
		return types.DownloadPhaseWaiting
	case !en.lastProgressAt.IsZero() && now.Sub(en.lastProgressAt) >= stallAfter,
		!en.lastProgressAt.IsZero() && p.loaded && p.done == 0 && now.Sub(en.lastProgressAt) >= noBytesAfter:
		return types.DownloadPhaseStalled
	case p.loaded && p.known:
		return types.DownloadPhaseFetching
	}
	return types.DownloadPhaseQueued
}
