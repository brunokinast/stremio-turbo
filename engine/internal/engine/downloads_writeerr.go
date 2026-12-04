package engine

import (
	"sort"

	"github.com/anacrolix/torrent"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// When writing a torrent's data fails (disk full, drive gone), anacrolix
// calls the torrent's write-error hook. Its default stops the torrent's data
// download silently; here it still does, and the failure becomes visible:
// the torrent's kept files still to fetch are paused with reason disk, and
// the error shows in GET /downloads/disk until they are resumed (resuming
// lets the torrent download again and retries).

func (m *manager) watchWrites(ih string, t *torrent.Torrent) {
	t.SetOnWriteChunkError(func(err error) { m.onWriteError(ih, t, err) })
}

// onWriteError runs on its own goroutine, once per failed chunk.
func (m *manager) onWriteError(ih string, t *torrent.Torrent, err error) {
	t.DisallowDataDownload()
	m.dl.mu.Lock()
	_, known := m.dl.writeFailed[ih]
	if m.dl.writeFailed == nil {
		m.dl.writeFailed = map[string]string{}
	}
	m.dl.writeFailed[ih] = err.Error()
	var paused []int
	for k, en := range m.dl.entries {
		if k.ih == ih && en.kind() == types.DownloadKept && !en.Complete && !en.Paused {
			en.Paused, en.PauseReason = true, types.PauseDisk
			paused = append(paused, k.idx)
		}
	}
	if len(paused) > 0 {
		m.dl.saveLocked()
	}
	m.dl.mu.Unlock()
	if !known {
		logging.For("engine").Warn("writing torrent data failed; its downloads are paused", "info_hash", ih, "paused", len(paused), "err", err)
	}
	if len(paused) == 0 {
		return
	}
	m.mu.RLock()
	e, loaded := m.engines[ih]
	m.mu.RUnlock()
	if loaded && e.t == t {
		for _, idx := range paused {
			e.setKept(idx, false)
		}
	}
}

// retryWrites lets a torrent whose writes failed download again (a record of
// it was resumed).
func (m *manager) retryWrites(ih string) {
	m.dl.mu.Lock()
	_, failed := m.dl.writeFailed[ih]
	delete(m.dl.writeFailed, ih)
	m.dl.mu.Unlock()
	if !failed {
		return
	}
	m.mu.RLock()
	e, loaded := m.engines[ih]
	m.mu.RUnlock()
	if loaded {
		e.t.AllowDataDownload()
	}
}

// writeError is a failed write still unresolved, for DiskInfo.
func (d *downloads) writeError() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.writeFailed) == 0 {
		return ""
	}
	ihs := make([]string, 0, len(d.writeFailed))
	for ih := range d.writeFailed {
		ihs = append(ihs, ih)
	}
	sort.Strings(ihs)
	return d.writeFailed[ihs[0]]
}
