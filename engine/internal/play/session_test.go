package play

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// syncClock is a fake clock safe for the service's goroutines: sleeping
// advances it at once.
type syncClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *syncClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *syncClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
	time.Sleep(time.Millisecond) // let commands interleave
	return ctx.Err()
}

type sessionHost struct {
	mu      sync.Mutex
	clock   *syncClock
	speeds  map[string]float64
	since   map[string]time.Time
	records []types.Download
	dropped []string
	tested  []string
	kept    []string
	removed []string
	patched []string
}

func (h *sessionHost) Test(s *RankedSource, _ float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tested = append(h.tested, s.InfoHash)
	if _, ok := h.since[s.InfoHash]; !ok {
		h.since[s.InfoHash] = h.clock.Now()
	}
}

func (h *sessionHost) Drop(s *RankedSource) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropped = append(h.dropped, s.InfoHash)
}

func (h *sessionHost) Downloaded(ih string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	since, ok := h.since[ih]
	if !ok {
		return 0, false
	}
	return int64(h.speeds[ih] * h.clock.Now().Sub(since).Seconds()), true
}

func (h *sessionHost) Completed(string, int) float64 { return 0 }
func (h *sessionHost) Kept(string, int) bool         { return false }
func (h *sessionHost) Records() []types.Download {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]types.Download(nil), h.records...)
}

func (h *sessionHost) Scrape(_ context.Context, reqs []types.ScrapeRequest, on func(types.ScrapeUpdate)) {
	for _, r := range reqs {
		on(types.ScrapeUpdate{ScrapeResult: types.ScrapeResult{InfoHash: r.InfoHash, Seeders: 50, Trackers: 1}, Source: "tracker"})
	}
}

func (h *sessionHost) Keep(s *RankedSource, meta types.DownloadMeta, origin string, _ int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.kept = append(h.kept, s.InfoHash+" "+origin+" "+meta.VideoID)
	return nil
}

func (h *sessionHost) Release(ih string, _ int, _ []string, _ bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removed = append(h.removed, ih)
}

func (h *sessionHost) Patch(ih string, _ int, p types.DownloadPatch) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p.Meta != nil {
		h.patched = append(h.patched, ih+" meta "+p.Meta.VideoID)
	}
	if p.Watched != nil {
		h.patched = append(h.patched, ih+" watched")
	}
	return nil
}

func (h *sessionHost) droppedList() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.dropped...)
}

func stream(ih, quality string, size float64) types.Stream {
	idx := 0
	return types.Stream{Name: "T\n" + quality, InfoHash: &ih, FileIdx: &idx, BehaviorHints: &types.BehaviorHints{VideoSize: &size},
		DeepLinks: &types.DeepLinks{Player: "#/player/x/tt1%3A1%3A1"}}
}

func newTestService(speeds map[string]float64) (*Service, *sessionHost) {
	clock := &syncClock{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	host := &sessionHost{clock: clock, speeds: speeds, since: map[string]time.Time{}}
	s := NewService(host, Options{Memory: OpenRateMemory("")})
	s.clock, s.debounce = clock, time.Millisecond
	return s, host
}

func waitFor(t *testing.T, s *Service, id string, what string, ok func(types.PlaySession) bool) types.PlaySession {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p, found := s.Snapshot()[id]; found && ok(p) {
			return p
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s: %+v", what, s.Snapshot()[id])
	return types.PlaySession{}
}

func request(groups ...types.Stream) types.PlayRequest {
	hour := 3600.0
	return types.PlayRequest{MetaID: "tt1", VideoID: "tt1:1:1", Groups: []types.StreamGroup{{Streams: groups}}, Runtime: &hour, Quality: "4k", Background: true}
}

func TestSessionBackgroundRaceThenPlay(t *testing.T) {
	s, host := newTestService(map[string]float64{"a": 10 * mb, "b": 1 * mb})
	defer s.Close()
	s.Update("p1", request(stream("a", "4K", 10*gb), stream("b", "4K", 10*gb)))
	p := waitFor(t, s, "p1", "ranked tiers", func(p types.PlaySession) bool { return p.Settled && len(p.Tiers) == 1 })
	if p.Likely != "4k" || p.State != types.PlayIdle {
		t.Fatalf("likely %q state %q", p.Likely, p.State)
	}
	// The background race decides; then Play is instant.
	waitFor(t, s, "p1", "background winner", func(types.PlaySession) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		r := s.sessions["p1"].run
		return r != nil && r.result != nil
	})
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "4k", Remember: true}); err != nil {
		t.Fatal(err)
	}
	p = s.Snapshot()["p1"]
	if p.State != types.PlayHandoff || p.Result == nil || p.Result.Source.InfoHash != "a" || !p.Result.Remember || p.Result.Hold {
		t.Fatalf("handoff %+v result %+v", p.State, p.Result)
	}
	// The page goes; the handed-off session stays for the player.
	s.End("p1")
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionOpened, InfoHash: "A", FileIdx: 0}); err != nil {
		t.Fatal(err)
	}
	// Opened, with its page gone: the session ends.
	if p, ok := s.Snapshot()["p1"]; ok {
		t.Fatalf("session left after the player opened it: %+v", p.State)
	}
	if r := s.memory.Recall("a"); r == nil || *r < 3 {
		t.Fatalf("rate memory %v", r)
	}
	for _, ih := range host.droppedList() {
		if ih == "a" {
			t.Fatal("the played winner was deleted")
		}
	}
}

func TestSessionDiskPlaysAtOnce(t *testing.T) {
	s, host := newTestService(nil)
	defer s.Close()
	host.records = []types.Download{{InfoHash: "d", FileIdx: 0, Size: 8e9, Phase: types.DownloadPhaseComplete}}
	req := request(stream("a", "4K", 10*gb), stream("d", "4K", 8*gb))
	req.Background = false
	s.Update("p1", req)
	waitFor(t, s, "p1", "disk tier", func(p types.PlaySession) bool { return len(p.Tiers) == 1 && p.Tiers[0].Disk != nil })
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "4k"}); err != nil {
		t.Fatal(err)
	}
	p := s.Snapshot()["p1"]
	if p.State != types.PlayHandoff || p.Result.Source.InfoHash != "d" || len(p.Events) != 1 || p.Events[0].Kind != "on-disk" {
		t.Fatalf("state %q result %+v events %+v", p.State, p.Result, p.Events)
	}
}

func TestSessionLeaderAndEnd(t *testing.T) {
	// Nobody is healthy for long: the race runs on (20 s virtual per step).
	s, host := newTestService(map[string]float64{"a": 0, "b": 0})
	defer s.Close()
	req := request(stream("a", "4K", 10*gb), stream("b", "4K", 10*gb))
	req.Background = false
	s.Update("p1", req)
	waitFor(t, s, "p1", "tiers", func(p types.PlaySession) bool { return p.Settled })
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionLeader}); err != ErrNoLeader {
		t.Fatalf("leader with no race: %v", err)
	}
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "4k", Remember: true}); err != nil {
		t.Fatal(err)
	}
	if st := s.Snapshot()["p1"].State; st != types.PlayPicking && st != types.PlayHandoff {
		t.Fatalf("state %q", st)
	}
	p := waitFor(t, s, "p1", "weak handoff", func(p types.PlaySession) bool { return p.State == types.PlayHandoff })
	if !p.Result.Weak || !p.Result.Remember { // a weak play of the exact quality keeps it
		t.Fatalf("result %+v", p.Result)
	}
	// Cancel resets; End leaves the session for a return; idle, it closes.
	_ = s.Command("p1", types.PlayCommand{Action: types.PlayActionCancel})
	s.End("p1")
	if _, ok := s.Snapshot()["p1"]; !ok {
		t.Fatal("session closed at once")
	}
	s.clock.(*syncClock).mu.Lock()
	s.clock.(*syncClock).now = s.clock.(*syncClock).now.Add(SessionIdle)
	s.clock.(*syncClock).mu.Unlock()
	s.tick()
	if _, ok := s.Snapshot()["p1"]; ok {
		t.Fatal("session still there")
	}
	_ = host
}

// A page that leaves and comes back finds its race and tests; a Play it
// waited on stops waiting, so nothing plays by itself.
func TestSessionPageComesBack(t *testing.T) {
	s, host := newTestService(map[string]float64{"a": 0, "b": 0})
	defer s.Close()
	req := request(stream("a", "4K", 10*gb), stream("b", "4K", 10*gb))
	s.Update("p1", req)
	waitFor(t, s, "p1", "tiers", func(p types.PlaySession) bool { return p.Settled })
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "4k"}); err != nil {
		t.Fatal(err)
	}
	s.End("p1")
	if p := s.Snapshot()["p1"]; p.State != types.PlayIdle {
		t.Fatalf("a left page's play still waits: %q", p.State)
	}
	s.Update("p1", req)
	// The race goes on as the page's (no handoff, its tests kept).
	waitFor(t, s, "p1", "the race running on", func(p types.PlaySession) bool { return p.Race != nil && p.Race.Outcome == "" })
	if p := s.Snapshot()["p1"]; p.State != types.PlayIdle {
		t.Fatalf("the page came back to %q", p.State)
	}
	for _, ih := range host.droppedList() {
		if ih == "a" || ih == "b" {
			t.Fatalf("a test was dropped when the page left: %v", host.droppedList())
		}
	}
}
