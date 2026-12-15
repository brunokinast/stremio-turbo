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

// TestTrickleIsStuck: a few KB now and then don't keep a file "downloading"
// (trip-13's 480p); a step of 1% (at most 16 MiB) does.
func TestTrickleIsStuck(t *testing.T) {
	start := time.Now().Add(-stallAfter)
	const size = 1500 << 20
	en := &downloadEntry{Kind: types.DownloadKept, lastProgressAt: start, progressMark: 3 << 20}
	markProgress(en, 3<<20+130<<10, size, start.Add(9*time.Minute))
	if !en.lastProgressAt.Equal(start) {
		t.Fatal("a 130 KB trickle counted as progress")
	}
	p := fileProgress{loaded: true, known: true, done: 3<<20 + 130<<10, size: size}
	if got := phaseOf(en, p, false, start.Add(stallAfter)); got != types.DownloadPhaseStalled {
		t.Fatalf("trickling file: phase %q, want stalled", got)
	}
	moved := start.Add(5 * time.Minute)
	markProgress(en, 3<<20+progressStepMax, size, moved)
	if !en.lastProgressAt.Equal(moved) || en.progressMark != 3<<20+progressStepMax {
		t.Fatal("a 16 MiB step didn't count as progress")
	}
	if got := progressStep(222 << 20); got != 222<<20/100 {
		t.Fatalf("a small file's step %d, want 1%%", got)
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
