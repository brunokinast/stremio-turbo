package play

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"
)

// The race, one procedure for every mode: walk the quality steps; in each,
// test the top sources start-only at the start point and take the
// healthiest healthy one. A copy on disk needs nothing and wins at once.
// When none in a step is healthy, step down and repeat; when no step has
// one, the healthiest seen plays anyway, flagged weak.
//
// A test is a temporary record (start, end and the window at the start
// point primed). It runs in the engine, so there is no lease to renew while
// it lasts: a step ends within StepTimeout. Losers are deleted as soon as a
// step is decided. A source with a kept record (a manual download, a Next
// pick) is measured as it is and never deleted: the race removes only the
// tests it added.

// Race timing.
const (
	StepTimeout = 20 * time.Second
	RacePoll    = time.Second
)

// ErrNoSources: the race was given no steps.
var ErrNoSources = errors.New("no sources")

// RaceHost is what a race needs from the engine.
type RaceHost interface {
	// Test adds a temporary record of the source's file primed at the start
	// point (an existing record is left as it is).
	Test(src *RankedSource, startFraction float64)
	// Drop deletes a test.
	Drop(src *RankedSource)
	// Downloaded is the torrent's cumulative downloaded bytes, false while
	// the engine doesn't have it open.
	Downloaded(infoHash string) (int64, bool)
	// Completed is the bytes of the file already on disk.
	Completed(infoHash string, fileIdx int) float64
	// Kept reports a kept record of the file (never deleted by a race).
	Kept(infoHash string, fileIdx int) bool
}

// Clock is the race's time (a fake one in tests).
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }
func (realClock) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RealClock is the wall clock.
var RealClock Clock = realClock{}

// StepResult is a step's state in the race.
type StepResult string

const (
	StepTesting StepResult = "testing"
	StepHealthy StepResult = "healthy"
	StepTooSlow StepResult = "too-slow"
)

// StepProgress is one step of the race so far.
type StepProgress struct {
	Key    string     `json:"key"`
	Label  string     `json:"label"`
	Result StepResult `json:"result"`
	Best   *float64   `json:"best"`
}

// Progress is the race so far.
type Progress struct {
	Steps      []StepProgress `json:"steps"`
	Candidates []Candidate    `json:"candidates"`
	// The healthiest candidate so far (for "Play leader now").
	Leader *Candidate `json:"leader"`
}

// Passed is a step passed over, with its best ratio.
type Passed struct {
	Step Step
	Best *float64
}

// RaceResult is a race's choice.
type RaceResult struct {
	Source *RankedSource
	Step   Step
	Ratio  *float64
	// No step had a healthy source: the healthiest seen plays.
	Weak   bool
	Passed []Passed
	// The source is a test the race added (the caller keeps or deletes
	// it); false for a copy on disk or a record that was already kept.
	Owned bool
	// The source's measured rate (nil when unmeasured).
	Rate *float64
}

// RaceOptions are a race's inputs.
type RaceOptions struct {
	Steps         []Step
	StartFraction float64
	Runtime       *float64 // seconds, nil when unknown
	Meter         *RateMeter
	Memory        *RateMemory
	Clock         Clock
	OnProgress    func(Progress)
	OnStepDown    func(from Step, best *float64, to Step)
	// On cancel, the source not to delete (the leader the caller plays).
	Keep func() *RankedSource
	// How long a step can take (0: StepTimeout). A download waits longer
	// than a play: nobody watches the clock, and a cold torrent needs its
	// metadata before a byte can be measured.
	StepTimeout time.Duration
	// Keep the weak fallback's test when no step had a healthy source (a
	// download keeps it: deleting it would drop the torrent, metadata and
	// bytes, only for the download to add it back cold).
	KeepFallback bool
	// Sources taken on trust, as if on disk: another file of the torrent
	// being played, which the engine holds back while it plays, so a test
	// can't measure it.
	Trusted func(*RankedSource) bool
}

func ptr(v float64) *float64 { return &v }

// sourceKey identifies a source's file.
func sourceKey(s *RankedSource) string {
	if s.FileIdx == nil {
		return s.InfoHash
	}
	return s.InfoHash + ":" + strconv.Itoa(*s.FileIdx)
}

// Race runs the race. ctx cancelled ends it with ctx's error, deleting the
// current step's tests except opts.Keep's.
func Race(ctx context.Context, host RaceHost, opts RaceOptions) (*RaceResult, error) {
	if len(opts.Steps) == 0 {
		return nil, ErrNoSources
	}
	clock := opts.Clock
	if clock == nil {
		clock = RealClock
	}
	stepTimeout := opts.StepTimeout
	if stepTimeout <= 0 {
		stepTimeout = StepTimeout
	}
	meter := opts.Meter
	if meter == nil {
		meter = NewRateMeter()
	}
	progress := Progress{}
	report := func() {
		if opts.OnProgress != nil {
			p := progress
			p.Steps = append([]StepProgress(nil), progress.Steps...)
			p.Candidates = append([]Candidate(nil), progress.Candidates...)
			opts.OnProgress(p)
		}
	}
	owns := func(s *RankedSource) bool {
		return s.OnDisk == nil && s.FileIdx != nil && !host.Kept(s.InfoHash, *s.FileIdx)
	}
	completed := func(s *RankedSource) float64 {
		if s.FileIdx == nil {
			return 0
		}
		return host.Completed(s.InfoHash, *s.FileIdx)
	}
	var passed []Passed
	var overall *Candidate
	var overallStep Step

	for i, step := range opts.Steps {
		progress.Steps = append(progress.Steps, StepProgress{Key: step.Key, Label: step.Label, Result: StepTesting})
		tested := step.Sources
		for _, s := range tested {
			if owns(s) {
				host.Test(s, opts.StartFraction)
			}
		}
		started := clock.Now()
		var healthySince *time.Time
		var decision Decision
		var err error
		for {
			now := clock.Now()
			for _, s := range tested {
				if s.OnDisk != nil {
					continue
				}
				if n, ok := host.Downloaded(s.InfoHash); ok {
					meter.Add(s.InfoHash, now, n)
				}
			}
			candidates := make([]Candidate, len(tested))
			for j, s := range tested {
				var needed *float64
				if s.OnDisk != nil || (opts.Trusted != nil && opts.Trusted(s)) {
					needed = ptr(0)
				} else {
					needed = Need(NeedInput{Size: s.Size, Completed: completed(s), Runtime: opts.Runtime, StartFraction: opts.StartFraction})
				}
				live := meter.Rate(s.InfoHash)
				rate := live
				if rate == nil {
					if whole, r := NeededRate(s.Size, opts.Runtime), opts.Memory.Recall(s.InfoHash); whole != nil && r != nil {
						rate = ptr(*r * *whole)
					}
				}
				candidates[j] = Candidate{Source: s, ID: sourceKey(s), Need: needed, Rate: rate, Ratio: HealthRatio(rate, needed), Live: live != nil || (needed != nil && *needed == 0)}
			}
			progress.Candidates = candidates
			var leader *Candidate
			for j := range candidates {
				c := &candidates[j]
				if c.Ratio != nil && (leader == nil || *c.Ratio > ratioOr0(leader.Ratio)) {
					leader = c
				}
			}
			progress.Leader = leader
			if leader != nil && (overall == nil || ratioOr0(leader.Ratio) > ratioOr0(overall.Ratio)) {
				c := *leader
				overall, overallStep = &c, step
			}
			if leader != nil {
				progress.Steps[i].Best = leader.Ratio
			} else {
				progress.Steps[i].Best = nil
			}
			anyHealthy := false
			for _, c := range candidates {
				if c.Live && c.Need != nil && *c.Need > 0 && IsHealthy(c.Rate, c.Need) {
					anyHealthy = true
				}
			}
			if !anyHealthy {
				healthySince = nil
			} else if healthySince == nil {
				t := now
				healthySince = &t
			}
			at := clock.Now()
			decision = Decide(candidates, at.Sub(started) >= stepTimeout, healthySince != nil && at.Sub(*healthySince) >= HealthyForMs*time.Millisecond)
			report()
			if decision.Winner != nil || decision.None {
				break
			}
			if err = clock.Sleep(ctx, RacePoll); err != nil {
				break
			}
		}
		if err != nil {
			// Cancelled (page left, or "Play leader now"): the step's tests
			// go, except the one the caller is about to play.
			var keep *RankedSource
			if opts.Keep != nil {
				keep = opts.Keep()
			}
			for _, s := range tested {
				if owns(s) && s != keep {
					host.Drop(s)
				}
			}
			return nil, err
		}
		// Losers (or the whole step) go now; with KeepFallback, after the
		// last step, the fallback the caller takes keeps its test.
		last := i == len(opts.Steps)-1
		for _, s := range tested {
			if opts.KeepFallback && decision.Winner == nil && last && s == fallbackOf(opts.Steps, overall) {
				continue
			}
			if (decision.Winner == nil || s != decision.Winner.Source) && owns(s) {
				host.Drop(s)
			}
		}
		if w := decision.Winner; w != nil {
			progress.Steps[i].Result = StepHealthy
			report()
			return &RaceResult{Source: w.Source, Step: step, Ratio: w.Ratio, Passed: passed, Owned: owns(w.Source), Rate: meter.Rate(w.Source.InfoHash)}, nil
		}
		progress.Steps[i].Result = StepTooSlow
		passed = append(passed, Passed{Step: step, Best: progress.Steps[i].Best})
		report()
		if i+1 < len(opts.Steps) && opts.OnStepDown != nil {
			opts.OnStepDown(step, progress.Steps[i].Best, opts.Steps[i+1])
		}
	}
	if overall == nil {
		s := opts.Steps[0]
		if len(s.Sources) == 0 {
			return nil, ErrNoSources
		}
		return &RaceResult{Source: s.Sources[0], Step: s, Weak: true, Passed: passed, Owned: opts.KeepFallback && len(opts.Steps) == 1 && owns(s.Sources[0])}, nil
	}
	// The fallback's test was deleted with its step (unless KeepFallback kept
	// it): the caller re-adds it (Owned) when it plays it.
	return &RaceResult{Source: overall.Source, Step: overallStep, Ratio: overall.Ratio, Weak: true, Passed: passed, Owned: owns(overall.Source), Rate: meter.Rate(overall.Source.InfoHash)}, nil
}

// fallbackOf is the source a race with no healthy step returns: the
// healthiest seen, else the first step's best seeded.
func fallbackOf(steps []Step, overall *Candidate) *RankedSource {
	if overall != nil {
		return overall.Source
	}
	if len(steps) > 0 && len(steps[0].Sources) > 0 {
		return steps[0].Sources[0]
	}
	return nil
}

// roundRatio rounds to 2 decimals (for messages and tests).
func roundRatio(r *float64) *float64 {
	if r == nil || math.IsInf(*r, 0) {
		return r
	}
	return ptr(math.Round(*r*100) / 100)
}
