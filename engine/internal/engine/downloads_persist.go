package engine

import (
	"encoding/json"
	"github.com/rivulet-kodi/rivulet-engine/internal/fsutil"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// saveDebounce is how long a minor registry change (a played time, a name or
// size learnt from metadata, completion) waits before it's written, so a
// start or a busy view never waits for the disk.
const saveDebounce = 2 * time.Second

// persister writes the downloads registry from one background goroutine:
// changes mark it dirty (saveLocked: written at once; touchLocked: within
// saveDebounce) and the write happens outside downloads.mu. Writes are
// serialized by writeMu, which also orders the snapshot with its write, so an
// older snapshot never lands after a newer one.
type persister struct {
	writeMu sync.Mutex
	kick    chan struct{}
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once

	// Under downloads.mu.
	dirty     bool
	scheduled bool
	err       error
}

func (d *downloads) startPersister() {
	d.persist.kick = make(chan struct{}, 1)
	d.persist.stop = make(chan struct{})
	d.persist.done = make(chan struct{})
	go func() {
		defer close(d.persist.done)
		for {
			select {
			case <-d.persist.kick:
				d.write()
			case <-d.persist.stop:
				d.write()
				return
			}
		}
	}()
}

// saveLocked marks the registry changed and has it written at once: records
// added, removed, paused, resumed. d.mu held.
func (d *downloads) saveLocked() {
	if d.path == "" {
		return
	}
	d.persist.dirty = true
	d.kickWriter()
}

// touchLocked marks the registry changed and has it written within
// saveDebounce. d.mu held.
func (d *downloads) touchLocked() {
	if d.path == "" {
		return
	}
	d.persist.dirty = true
	if d.persist.scheduled {
		return
	}
	d.persist.scheduled = true
	time.AfterFunc(saveDebounce, func() {
		d.mu.Lock()
		d.persist.scheduled = false
		d.mu.Unlock()
		d.kickWriter()
	})
}

func (d *downloads) kickWriter() {
	select {
	case d.persist.kick <- struct{}{}:
	default: // a write is already due; it takes this change too
	}
}

// write snapshots the registry under d.mu and writes it outside it.
func (d *downloads) write() {
	d.persist.writeMu.Lock()
	defer d.persist.writeMu.Unlock()
	d.mu.Lock()
	if !d.persist.dirty {
		d.mu.Unlock()
		return
	}
	list := make([]downloadEntry, 0, len(d.entries))
	for _, en := range d.entries {
		list = append(list, *en)
	}
	d.persist.dirty = false
	d.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].AddedAt.Before(list[j].AddedAt) })
	raw, err := json.MarshalIndent(list, "", "  ")
	if err == nil {
		err = fsutil.WriteFileAtomic(d.path, func(tmp string) error { return os.WriteFile(tmp, raw, 0o600) })
	}
	d.mu.Lock()
	if err != nil {
		// Kept dirty: the next change, or Close, tries again.
		d.persist.dirty = true
		logging.For("engine").Warn("saving downloads", "path", d.path, "err", err)
	}
	d.persist.err = err
	d.mu.Unlock()
}

// flush writes any pending change now and waits for it.
func (d *downloads) flush() {
	if d.path == "" {
		return
	}
	d.write()
}

// closePersister writes what's pending and stops the writer.
func (d *downloads) closePersister() {
	if d.path == "" {
		return
	}
	d.persist.once.Do(func() { close(d.persist.stop) })
	<-d.persist.done
}

// saveError is the last registry write's error, or nil.
func (d *downloads) saveError() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.persist.err
}
