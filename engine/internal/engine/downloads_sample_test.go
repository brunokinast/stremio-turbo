package engine

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestPhaseOf: one reading of a record's state, in priority order.
func TestPhaseOf(t *testing.T) {
	now := time.Now()
	kept := func(f func(*downloadEntry)) *downloadEntry {
		en := &downloadEntry{Kind: types.DownloadKept}
		if f != nil {
			f(en)
		}
		return en
	}
	fetching := fileProgress{loaded: true, known: true, done: 10, size: 100}
	cases := []struct {
		name    string
		en      *downloadEntry
		p       fileProgress
		waiting bool
		want    types.DownloadPhase
	}{
		{"complete flag", kept(func(en *downloadEntry) { en.Complete = true }), fileProgress{}, false, types.DownloadPhaseComplete},
		{"all bytes in", kept(nil), fileProgress{loaded: true, known: true, done: 100, size: 100}, false, types.DownloadPhaseComplete},
		{"paused", kept(func(en *downloadEntry) { en.Paused = true }), fetching, false, types.DownloadPhasePaused},
		{"temporary", &downloadEntry{Kind: types.DownloadTemporary}, fetching, false, types.DownloadPhaseTesting},
		{"waiting behind", kept(func(en *downloadEntry) { en.lastProgressAt = now.Add(-time.Hour) }), fetching, true, types.DownloadPhaseWaiting},
		{"stalled", kept(func(en *downloadEntry) { en.lastProgressAt = now.Add(-stallAfter) }), fetching, false, types.DownloadPhaseStalled},
		{"stalled while unloaded", kept(func(en *downloadEntry) { en.lastProgressAt = now.Add(-stallAfter) }), fileProgress{}, false, types.DownloadPhaseStalled},
		{"moving", kept(func(en *downloadEntry) { en.lastProgressAt = now.Add(-time.Minute) }), fetching, false, types.DownloadPhaseFetching},
		{"not loaded", kept(nil), fileProgress{}, false, types.DownloadPhaseQueued},
		{"no byte yet, active", kept(func(en *downloadEntry) { en.lastProgressAt = now.Add(-noBytesAfter) }), fileProgress{loaded: true}, false, types.DownloadPhaseStalled},
		{"no byte yet, waiting its turn", kept(func(en *downloadEntry) { en.lastProgressAt = now.Add(-noBytesAfter) }), fileProgress{}, false, types.DownloadPhaseQueued},
		{"no file list yet", kept(nil), fileProgress{loaded: true}, false, types.DownloadPhaseQueued},
	}
	for _, c := range cases {
		if got := phaseOf(c.en, c.p, c.waiting, now); got != c.want {
			t.Errorf("%s: phase %q, want %q", c.name, got, c.want)
		}
	}
}

// TestSchedulerCoalescesKicks: kicks during a run make one more run, and a
// job never runs twice at once.
func TestSchedulerCoalescesKicks(t *testing.T) {
	done := make(chan struct{})
	defer close(done)
	s := newScheduler(done)
	var runs, running, overlap atomic.Int32
	release := make(chan struct{})
	s.add("job", time.Hour, func() {
		if running.Add(1) > 1 {
			overlap.Add(1)
		}
		runs.Add(1)
		<-release
		running.Add(-1)
	})
	s.kick("job")
	waitFor(t, "the first run", func() bool { return runs.Load() == 1 })
	for i := 0; i < 5; i++ {
		s.kick("job")
	}
	release <- struct{}{}
	waitFor(t, "the coalesced run", func() bool { return runs.Load() == 2 })
	release <- struct{}{}
	time.Sleep(50 * time.Millisecond)
	if n := runs.Load(); n != 2 {
		t.Fatalf("%d runs; want 2", n)
	}
	if overlap.Load() != 0 {
		t.Fatal("a job ran twice at once")
	}
	var bare *scheduler
	bare.add("x", time.Second, func() {})
	bare.kick("x")
}
