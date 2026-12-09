package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

func reloadHas(t *testing.T, dir string, idx int) bool {
	t.Helper()
	d := newDownloads(dir)
	defer d.closePersister()
	_, ok := d.entries[downloadKey{scanIhOld, idx}]
	return ok
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestRegistrySavedInBackground: saveLocked is written at once by the
// writer, touchLocked only after saveDebounce (or a flush), and close writes
// what's pending.
func TestRegistrySavedInBackground(t *testing.T) {
	dir := t.TempDir()
	d := newDownloads(dir)
	d.mu.Lock()
	d.entries[downloadKey{scanIhOld, 1}] = &downloadEntry{InfoHash: scanIhOld, FileIdx: 1, AddedAt: time.Now()}
	d.saveLocked()
	d.mu.Unlock()
	waitFor(t, "the immediate write", func() bool { return reloadHas(t, dir, 1) })

	d.mu.Lock()
	d.entries[downloadKey{scanIhOld, 2}] = &downloadEntry{InfoHash: scanIhOld, FileIdx: 2, AddedAt: time.Now()}
	d.touchLocked()
	d.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	if reloadHas(t, dir, 2) {
		t.Fatal("a debounced change was written at once")
	}
	waitFor(t, "the debounced write", func() bool { return reloadHas(t, dir, 2) })

	d.mu.Lock()
	d.entries[downloadKey{scanIhOld, 3}] = &downloadEntry{InfoHash: scanIhOld, FileIdx: 3, AddedAt: time.Now()}
	d.touchLocked()
	d.mu.Unlock()
	d.closePersister()
	if !reloadHas(t, dir, 3) {
		t.Fatal("close didn't write the pending change")
	}
}

// TestRegistrySaveError: a failed write is kept for the disk view and
// retried by the next one.
func TestRegistrySaveError(t *testing.T) {
	dir := t.TempDir()
	d := newDownloads(dir)
	defer d.closePersister()
	// A directory where the registry's folder should be: every write fails.
	d.path = filepath.Join(dir, "missing", downloadsFile)
	d.mu.Lock()
	d.entries[downloadKey{scanIhOld, 1}] = &downloadEntry{InfoHash: scanIhOld, FileIdx: 1, AddedAt: time.Now()}
	d.saveLocked()
	d.mu.Unlock()
	d.flush()
	if d.saveError() == nil {
		t.Fatal("no save error after a failed write")
	}
	if err := os.MkdirAll(filepath.Dir(d.path), 0o700); err != nil {
		t.Fatal(err)
	}
	d.flush()
	if err := d.saveError(); err != nil {
		t.Fatalf("save error after a good write: %v", err)
	}
}

// TestAddDownloadDiskFull: a kept file that wouldn't leave diskSpare free is
// refused (and not recorded); a temporary one isn't checked.
func TestAddDownloadDiskFull(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	old := freeSpace
	freeSpace = func(string) (int64, int64) { return diskSpare / 2, 1 << 40 }
	t.Cleanup(func() { freeSpace = old })
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{}); !errors.Is(err, types.ErrDiskFull) {
		t.Fatalf("err = %v; want ErrDiskFull", err)
	}
	if _, ok := recordOf(t, m, e.infoHash, e1); ok {
		t.Fatal("a refused file was recorded")
	}
	if _, ok := m.GetEngine(e.infoHash); !ok {
		t.Fatal("a refusal unloaded a torrent that was already loaded")
	}
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{Kind: types.DownloadTemporary}); err != nil {
		t.Fatalf("temporary refused: %v", err)
	}
	if disk := m.Disk(); !disk.Low || disk.Spare != diskSpare {
		t.Fatalf("disk = %+v; want low with spare", disk)
	}
}

// TestDropRefused: a refused add that loaded the torrent itself unloads it and
// deletes what it wrote; one that found it loaded, or with records, keeps it.
func TestDropRefused(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	m.dropRefused(e.infoHash, true)
	if _, ok := m.GetEngine(e.infoHash); !ok {
		t.Fatal("dropped a torrent that was loaded before the add")
	}
	m.dl.mu.Lock()
	m.dl.entries[downloadKey{e.infoHash, 0}] = &downloadEntry{InfoHash: e.infoHash, FileIdx: 0, AddedAt: time.Now()}
	m.dl.mu.Unlock()
	m.dropRefused(e.infoHash, false)
	if _, ok := m.GetEngine(e.infoHash); !ok {
		t.Fatal("dropped a torrent with a record")
	}
	m.dl.mu.Lock()
	delete(m.dl.entries, downloadKey{e.infoHash, 0})
	m.dl.mu.Unlock()
	m.dropRefused(e.infoHash, false)
	if _, ok := m.GetEngine(e.infoHash); ok {
		t.Fatal("kept the torrent a refused add loaded")
	}
	m.waitPurge(e.infoHash)
	if _, err := os.Stat(filepath.Join(m.cfg.CacheRoot, e.infoHash)); !os.IsNotExist(err) {
		t.Fatalf("its folder is still there: %v", err)
	}
}
