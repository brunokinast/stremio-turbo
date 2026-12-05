package play

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"
)

// fakeClock advances only when the race sleeps; cancelAt (if set) cancels
// the race at that offset.
type fakeClock struct {
	t0, now  time.Time
	cancelAt time.Duration
}

func (c *fakeClock) Now() time.Time { return c.now }
func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	if c.cancelAt > 0 && c.now.Add(d).Sub(c.t0) >= c.cancelAt {
		c.now = c.t0.Add(c.cancelAt)
		return context.Canceled
	}
	c.now = c.now.Add(d)
	return nil
}

type fakeRecord struct {
	kind      string
	completed float64
}

type raceCall struct {
	T        float64 `json:"t"`
	Op       string  `json:"op"`
	InfoHash string  `json:"infoHash"`
}

// fakeHost: each torrent downloads at its speed from its first test.
type fakeHost struct {
	clock   *fakeClock
	speeds  map[string]float64
	records map[string]*fakeRecord
	since   map[string]time.Time
	log     []raceCall
}

func (h *fakeHost) at() float64 {
	return math.Round(float64(h.clock.now.Sub(h.clock.t0).Milliseconds())/100) / 10
}

func (h *fakeHost) Test(s *RankedSource, _ float64) {
	op := "add"
	if _, ok := h.records[s.InfoHash]; ok {
		op = "renew"
	} else {
		h.records[s.InfoHash] = &fakeRecord{kind: "temporary"}
	}
	h.log = append(h.log, raceCall{h.at(), op, s.InfoHash})
	if _, ok := h.since[s.InfoHash]; !ok {
		h.since[s.InfoHash] = h.clock.now
	}
}

func (h *fakeHost) Drop(s *RankedSource) {
	h.log = append(h.log, raceCall{h.at(), "delete", s.InfoHash})
	delete(h.records, s.InfoHash)
}

func (h *fakeHost) Downloaded(ih string) (int64, bool) {
	since, ok := h.since[ih]
	if !ok {
		return 0, false
	}
	return int64(math.Round(h.speeds[ih] * h.clock.now.Sub(since).Seconds())), true
}

func (h *fakeHost) Completed(ih string, _ int) float64 {
	if r, ok := h.records[ih]; ok {
		return r.completed
	}
	return 0
}

func (h *fakeHost) Kept(ih string, _ int) bool {
	r, ok := h.records[ih]
	return ok && r.kind == "kept"
}

const (
	gb = 1e9
	mb = 1e6
)

func src(ih string, size float64, onDisk *float64) *RankedSource {
	idx, seeders := 0, 20
	return &RankedSource{StreamSource: Source{InfoHash: ih, FileIdx: &idx, Size: &size, Trackers: []string{"udp://t"}}, Seeders: &seeders, OnDisk: onDisk}
}

type raceScenario struct {
	name          string
	speeds        map[string]float64
	steps         []Step
	records       map[string]*fakeRecord
	startFraction float64
	runtime       *float64
	cancelAt      time.Duration
	keep          string
	trusted       []string
}

func step(key string, sources ...*RankedSource) Step {
	return Step{Key: key, Label: key, Match: MatchExact, Sources: sources}
}

// The flow-picker vectors: the UI picker's runs against a fake engine
// (ui/tests/smartPlay/flows.test.js), replayed against the engine's race.
func TestRaceMatchesPickerFlows(t *testing.T) {
	var want []struct {
		Name   string `json:"name"`
		Result *struct {
			Source string   `json:"source"`
			Step   string   `json:"step"`
			Ratio  num      `json:"ratio"`
			Weak   bool     `json:"weak"`
			Passed []string `json:"passed"`
			Owned  bool     `json:"owned"`
			Error  string   `json:"error"`
		} `json:"result"`
		Events []struct {
			T        float64  `json:"t"`
			StepDown []string `json:"stepDown"`
		} `json:"events"`
		Calls []raceCall `json:"calls"`
	}
	load(t, "flow-picker", &want)
	hour := 3600.0
	ten := 10 * gb
	scenarios := []raceScenario{
		{name: "fast source wins after healthy long enough", speeds: map[string]float64{"a": 10 * mb, "b": 1 * mb, "c": 0}, steps: []Step{step("4k", src("a", ten, nil), src("b", ten, nil), src("c", ten, nil))}},
		{name: "all measured, best ratio", speeds: map[string]float64{"a": 5 * mb, "b": 8 * mb}, steps: []Step{step("4k", src("a", ten, nil), src("b", ten, nil))}},
		{name: "on disk wins at once", speeds: map[string]float64{"a": 10 * mb}, steps: []Step{step("4k", src("a", ten, nil), src("d", ten, &ten))}},
		{name: "step down when the 4k step is slow", speeds: map[string]float64{"a": 1 * mb, "b": 2 * mb, "p": 6 * mb}, steps: []Step{step("4k", src("a", ten, nil), src("b", ten, nil)), step("1080p", src("p", 3*gb, nil))}},
		{name: "nothing healthy plays the healthiest, weak", speeds: map[string]float64{"a": 1 * mb, "p": 0.5 * mb}, steps: []Step{step("4k", src("a", ten, nil)), step("1080p", src("p", 3*gb, nil))}},
		{name: "kept record is measured, not added or deleted", speeds: map[string]float64{"k": 1 * mb, "t": 9 * mb}, steps: []Step{step("4k", src("k", ten, nil), src("t", ten, nil))}, records: map[string]*fakeRecord{"k": {kind: "kept"}}},
		{name: "bytes already on disk lower the need", speeds: map[string]float64{"a": 2.5 * mb}, steps: []Step{step("4k", src("a", ten, nil))}, records: map[string]*fakeRecord{"a": {kind: "temporary", completed: 5 * gb}}},
		{name: "resume point keeps the per-second need", speeds: map[string]float64{"a": 2 * mb}, steps: []Step{step("4k", src("a", ten, nil))}, startFraction: 0.5},
		{name: "trusted source wins at once", speeds: map[string]float64{"a": 0, "b": 10 * mb}, steps: []Step{step("4k", src("a", ten, nil), src("b", ten, nil))}, trusted: []string{"a"}},
		{name: "cancel keeps the leader played now", speeds: map[string]float64{"a": 0, "b": 2 * mb}, steps: []Step{step("4k", src("a", ten, nil), src("b", ten, nil))}, cancelAt: 5 * time.Second, keep: "b"},
		{name: "unknown runtime waits the step timeout", speeds: map[string]float64{"a": 9 * mb}, steps: []Step{step("4k", src("a", ten, nil))}, runtime: new(float64)},
		{name: "unmeasured step times out at 20 s", speeds: map[string]float64{"a": 0, "b": 0}, steps: []Step{step("4k", src("a", ten, nil), src("b", ten, nil))}},
	}
	if len(scenarios) != len(want) {
		t.Fatalf("%d scenarios, %d vectors", len(scenarios), len(want))
	}
	for i, sc := range scenarios {
		w := want[i]
		t.Run(sc.name, func(t *testing.T) {
			if w.Name != sc.name {
				t.Fatalf("vector %d is %q", i, w.Name)
			}
			t0 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
			clock := &fakeClock{t0: t0, now: t0, cancelAt: sc.cancelAt}
			records := map[string]*fakeRecord{}
			for k, r := range sc.records {
				records[k] = r
			}
			host := &fakeHost{clock: clock, speeds: sc.speeds, records: records, since: map[string]time.Time{}}
			runtime := &hour
			if sc.runtime != nil {
				runtime = nil // the vector's null runtime
			}
			var events [][]string
			opts := RaceOptions{Steps: sc.steps, StartFraction: sc.startFraction, Runtime: runtime, Clock: clock,
				OnStepDown: func(from Step, _ *float64, to Step) { events = append(events, []string{from.Key, to.Key}) }}
			if sc.keep != "" {
				opts.Keep = func() *RankedSource {
					for _, st := range sc.steps {
						for _, s := range st.Sources {
							if s.InfoHash == sc.keep {
								return s
							}
						}
					}
					return nil
				}
			}
			if sc.trusted != nil {
				opts.Trusted = func(s *RankedSource) bool {
					for _, ih := range sc.trusted {
						if s.InfoHash == ih {
							return true
						}
					}
					return false
				}
			}
			got, err := Race(context.Background(), host, opts)
			wr := w.Result
			if wr.Error != "" {
				if err == nil {
					t.Fatalf("want an error, got %+v", got)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				passed := []string{}
				for _, p := range got.Passed {
					passed = append(passed, p.Step.Key)
				}
				if got.Source.InfoHash != wr.Source || got.Step.Key != wr.Step || !eqNum(roundRatio(got.Ratio), wr.Ratio.v) || got.Weak != wr.Weak || got.Owned != wr.Owned || !reflect.DeepEqual(passed, append([]string{}, wr.Passed...)) {
					t.Errorf("result %s %s %v weak=%v owned=%v passed=%v, want %+v", got.Source.InfoHash, got.Step.Key, roundRatio(got.Ratio), got.Weak, got.Owned, passed, *wr)
				}
			}
			if len(events) != len(w.Events) {
				t.Errorf("step-downs %v, want %+v", events, w.Events)
			}
			if !reflect.DeepEqual(host.log, append([]raceCall{}, w.Calls...)) {
				t.Errorf("calls %+v\nwant %+v", host.log, w.Calls)
			}
		})
	}
}

func TestRateMemory(t *testing.T) {
	m := OpenRateMemory("")
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m.Remember("a", 1.5)
	if r := m.Recall("a"); r == nil || *r != 1.5 {
		t.Fatalf("recall %v", r)
	}
	now = now.Add(MemoryTTL)
	if r := m.Recall("a"); r != nil {
		t.Fatalf("expired recall %v", *r)
	}
	var nilMem *RateMemory
	if nilMem.Recall("a") != nil {
		t.Fatal("nil memory recalls")
	}
}
