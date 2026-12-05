package play

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

func (c *syncClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// playFor reports steady playback for secs, one report per 2 s.
func playFor(s *Service, clock *syncClock, id string, f types.PlayerFacts, from, secs float64) types.PlayerFacts {
	for t := from; t <= from+secs; t += 2 {
		ms := t * 1000
		f.Time = &ms
		s.Report(id, f)
		clock.advance(2 * time.Second)
	}
	return f
}

func addonFetcher(byVideo map[string][]types.Stream) Fetcher {
	return func(_ context.Context, u string) ([]byte, error) {
		for id, streams := range byVideo {
			if strings.HasSuffix(u, "/"+jsEncodeURIComponent(id)+".json") {
				return json.Marshal(map[string]any{"streams": streams})
			}
		}
		return []byte(`{"streams":[]}`), nil
	}
}

func playerFacts() types.PlayerFacts {
	idx, dur := 0, 3600_000.0
	return types.PlayerFacts{MetaID: "tt1", VideoID: "tt1:1:1", Type: "series", Name: "Show",
		Episode:  &types.Episode{ID: "tt1:1:1", Season: 1, Episode: 1},
		Next:     &types.Episode{ID: "tt1:1:2", Season: 1, Episode: 2, Title: "Two"},
		InfoHash: "P", FileIdx: &idx, Duration: &dur, Ahead: true, CanSwap: true, Quality: "4k"}
}

func newWatchService(t *testing.T, speeds map[string]float64, streams map[string][]types.Stream) (*Service, *sessionHost, *syncClock) {
	t.Helper()
	clock := &syncClock{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	host := &sessionHost{clock: clock, speeds: speeds, since: map[string]time.Time{}}
	addons := NewAddons(addonFetcher(streams))
	addons.Set([]types.Addon{{TransportURL: "https://addon.example/manifest.json", Manifest: types.AddonManifest{Name: "T", Types: []string{"series"},
		Resources: []types.AddonResource{{Name: "stream"}}}}})
	s := NewService(host, Options{Memory: OpenRateMemory(""), Ahead: OpenAheadMemory(""), Addons: addons})
	s.clock, s.debounce = clock, time.Millisecond
	t.Cleanup(s.Close)
	return s, host, clock
}

func waitHost(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestPlayerNamesAndMarks(t *testing.T) {
	s, host, clock := newWatchService(t, nil, nil)
	f := playFor(s, clock, "pl", playerFacts(), 3240, 4)
	host.mu.Lock()
	got := strings.Join(host.patched, ",")
	host.mu.Unlock()
	if got != "p meta tt1:1:1,p watched" {
		t.Fatalf("patches %q", got)
	}
	if p := s.sessions["pl"].player; p.steady < 3 {
		t.Fatalf("steady %v", p.steady)
	}
	// A seek doesn't count as playback.
	before := s.sessions["pl"].player.steady
	far := 100_000.0
	f.Time = &far
	s.Report("pl", f)
	if s.sessions["pl"].player.steady != before {
		t.Fatal("a seek counted as playback")
	}
}

func TestNextSlotKeepsTheNextEpisode(t *testing.T) {
	next := map[string][]types.Stream{"tt1:1:2": {stream("n", "4K", 5*gb), stream("m", "4K", 5*gb)}}
	s, host, clock := newWatchService(t, map[string]float64{"n": 10 * mb, "m": 1 * mb}, next)
	playFor(s, clock, "pl", playerFacts(), 0, 62)
	s.watchTick()
	waitHost(t, "a kept next episode", func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return len(host.kept) == 1
	})
	if host.kept[0] != "n next tt1:1:2" {
		t.Fatalf("kept %v", host.kept)
	}
	p := waitFor(t, s, "pl", "the queued event", func(p types.PlaySession) bool { return len(p.Events) == 1 })
	if e := p.Events[0]; e.Kind != types.EventAheadQueued || e.Episode.Episode != 2 || e.Quality != "4K" {
		t.Fatalf("event %+v", e)
	}
	if e := s.ahead.Get("tt1", "tt1:1:2"); e == nil || e.InfoHash != "n" {
		t.Fatalf("ahead memory %+v", e)
	}
	// Cancelled by the user: not started again.
	s.CancelAhead("tt1", "tt1:1:2")
	host.mu.Lock()
	host.kept = nil
	host.mu.Unlock()
	s.watchTick()
	time.Sleep(20 * time.Millisecond)
	host.mu.Lock()
	defer host.mu.Unlock()
	if len(host.kept) != 0 {
		t.Fatalf("a cancelled episode was kept again: %v", host.kept)
	}
}

func TestSwapReplacesAStalledFile(t *testing.T) {
	cur := map[string][]types.Stream{"tt1:1:1": {stream("p", "4K", 10*gb), stream("q", "4K", 10*gb)}}
	s, host, clock := newWatchService(t, map[string]float64{"q": 20 * mb}, cur)
	host.records = []types.Download{{InfoHash: "p", FileIdx: 0, Kind: types.DownloadKept, Origins: []string{"play"}, Size: 10e9, BytesCompleted: 1e9, Phase: types.DownloadPhaseFetching}}
	f := playerFacts()
	f.Ahead = false
	f = playFor(s, clock, "pl", f, 600, 62)
	// The file playing gains nothing for 45 s: unhealthy past 30 s.
	for i := 0; i < 6 && s.Snapshot()["pl"].Swap == nil; i++ {
		s.watchTick()
		clock.advance(WatchEvery)
		f = playFor(s, clock, "pl", f, *f.Time/1000+2, 0)
		time.Sleep(20 * time.Millisecond)
	}
	p := waitFor(t, s, "pl", "a swap", func(p types.PlaySession) bool { return p.Swap != nil })
	if p.Swap.InfoHash != "q" || p.Swap.Seq != 1 || len(p.Events) != 1 || p.Events[0].Kind != types.EventSwitched {
		t.Fatalf("swap %+v events %+v", p.Swap, p.Events)
	}
}

// The watch's rules (ported from ui/tests/smartPlay/watch.test.js).
func TestWindowRate(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	var r windowRate
	r.add(at(0), 0)
	r.add(at(10000), 10e6)
	if r.rate() != nil {
		t.Fatal("known before the samples span 15 s")
	}
	r.add(at(20000), 20e6)
	if v := r.rate(); v == nil || *v != 1e6 {
		t.Fatalf("rate %v", v)
	}
	// A stall reads 0 once the window passes it.
	var s windowRate
	for ms := 0; ms <= 60000; ms += 10000 {
		b := int64(20e6)
		if ms <= 20000 {
			b = int64(ms) * 1000
		}
		s.add(at(ms), b)
	}
	if v := s.rate(); v == nil || *v != 0 {
		t.Fatalf("stalled rate %v", v)
	}
	// Bytes going down (data deleted) start over.
	var d windowRate
	d.add(at(0), 50e6)
	d.add(at(20000), 60e6)
	d.add(at(30000), 1e6)
	if d.rate() != nil {
		t.Fatal("rate across deleted data")
	}
}

func TestHealthWatch(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	no, yes := false, true
	run := func(w *healthWatch, ms []int, h *bool) []bool {
		var out []bool
		for _, m := range ms {
			out = append(out, w.observe(at(m), h))
		}
		return out
	}
	var w healthWatch
	if got := run(&w, []int{0, 10000, 20000, 30000, 40000}, &no); fmt.Sprint(got) != "[false false false true false]" {
		t.Fatalf("fires %v", got)
	}
	var r healthWatch
	run(&r, []int{0, 10000, 20000}, &no)
	if r.observe(at(25000), &yes) {
		t.Fatal("healthy fired")
	}
	if got := run(&r, []int{30000, 50000, 60000}, &no); fmt.Sprint(got) != "[false false true]" {
		t.Fatalf("after reset %v", got)
	}
	var u healthWatch
	if u.observe(at(0), nil) || u.observe(at(10000), &no) || u.observe(at(20000), nil) || !u.observe(at(40000), &no) {
		t.Fatal("an unknown check started or reset it")
	}
}

// The player's buffer: a stall while the download is unhealthy swaps at
// once; SafeBuffer ahead holds off a swap however slow the download.
func TestSwapFollowsThePlayersBuffer(t *testing.T) {
	cur := map[string][]types.Stream{"tt1:1:1": {stream("p", "4K", 10*gb), stream("q", "4K", 10*gb)}}
	run := func(buffering bool, buffered float64) (*types.SwapCommand, int) {
		s, host, clock := newWatchService(t, map[string]float64{"q": 20 * mb}, cur)
		defer s.Close()
		host.records = []types.Download{{InfoHash: "p", FileIdx: 0, Kind: types.DownloadKept, Origins: []string{"play"}, Size: 10e9, BytesCompleted: 1e9, Phase: types.DownloadPhaseFetching}}
		f := playerFacts()
		f.Ahead = false
		f = playFor(s, clock, "pl", f, 600, 62)
		ticks := 0
		for ; ticks < 6 && s.Snapshot()["pl"].Swap == nil; ticks++ {
			f.Buffering, f.Buffered = buffering, &buffered
			s.watchTick()
			clock.advance(WatchEvery)
			f = playFor(s, clock, "pl", f, *f.Time/1000+2, 0)
			time.Sleep(20 * time.Millisecond)
		}
		return s.Snapshot()["pl"].Swap, ticks
	}
	if swap, ticks := run(true, 0); swap == nil || ticks > 3 {
		t.Fatalf("a stall: swap %v after %d ticks", swap, ticks)
	}
	if swap, _ := run(false, 90000); swap != nil {
		t.Fatalf("90 s buffered swapped: %+v", swap)
	}
}
