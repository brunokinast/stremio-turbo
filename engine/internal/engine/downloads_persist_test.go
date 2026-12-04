package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
