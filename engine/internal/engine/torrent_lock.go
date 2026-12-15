package engine

import (
	"os"
	"path/filepath"
)

// lockTorrent gives the caller ih alone, for work on its folder (deleting
// it, a file of it, or rewriting its .part files) and its piece-completion
// rows: a loaded torrent is unloaded, and EnsureEngine waits until unlock,
// so nothing reloads it mid-edit (review M4). When the torrent is being read
// and refuseReading is set, nothing happens and ok is false; unlock is
// otherwise always non-nil and must be called once.
func (m *manager) lockTorrent(ih string, refuseReading bool) (unlock func(), wasLoaded, ok bool) {
	m.mu.Lock()
	for {
		ch := m.purging[ih]
		if ch == nil {
			break
		}
		m.mu.Unlock()
		<-ch
		m.mu.Lock()
	}
	if e, loaded := m.engines[ih]; loaded {
		e.mu.Lock()
		reading := e.openReaders > 0
		e.mu.Unlock()
		if reading && refuseReading {
			m.mu.Unlock()
			return nil, true, false
		}
		m.unloadLocked(ih, e)
		wasLoaded = true
	}
	done := make(chan struct{})
	m.purging[ih] = done
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.purging, ih)
		m.mu.Unlock()
		close(done)
	}, wasLoaded, true
}

// removeFolder deletes ih's folder and its piece-completion rows, holding the
// torrent (lockTorrent). False when it's being read, or has a record again
// (a test or download added since the caller looked).
func (m *manager) removeFolder(ih string) bool {
	unlock, _, ok := m.lockTorrent(ih, true)
	if !ok {
		return false
	}
	defer unlock()
	if m.hasRecords(ih) {
		return false
	}
	_ = os.RemoveAll(filepath.Join(m.cfg.CacheRoot, ih))
	m.forgetTorrent(ih)
	return true
}
