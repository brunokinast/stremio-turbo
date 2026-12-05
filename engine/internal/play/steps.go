package play

import (
	"sort"
	"strings"
)

// StepSources is how many sources a step tests.
const StepSources = 3

// Match is how a step relates to the wanted quality.
type Match string

const (
	MatchExact Match = "exact"
	MatchSame  Match = "same"
	MatchLower Match = "lower"
)

// Step is one quality step: the tier key a play of it remembers, its label,
// and its top sources by live seeders.
type Step struct {
	Key     string          `json:"key"`
	Label   string          `json:"label"`
	Match   Match           `json:"match"`
	Sources []*RankedSource `json:"sources"`
}

func stepOf(tiers []*RankedTier, match Match, avoidDV5 bool) Step {
	var all []*RankedSource
	for _, t := range tiers {
		all = append(all, t.Sources...)
	}
	sort.SliceStable(all, func(i, j int) bool { return bySeeders(all[i], all[j]) })
	all = dolbyVision5Last(all, avoidDV5)
	// A copy on disk is always among the tested sources: it wins at once.
	var onDisk, rest []*RankedSource
	for _, s := range all {
		if s.OnDisk != nil {
			onDisk = append(onDisk, s)
		} else {
			rest = append(rest, s)
		}
	}
	top := append(append([]*RankedSource{}, onDisk...), rest...)
	if n := max(StepSources, len(onDisk)); len(top) > n {
		top = top[:n]
	}
	lead := tiers[0]
	for _, t := range tiers {
		if or(t.Best, -1) > or(lead.Best, -1) {
			lead = t
		}
	}
	s := Step{Key: lead.Key, Match: match, Sources: top}
	if match == MatchExact {
		s.Key = tiers[0].Key
	}
	labels := make([]string, len(tiers))
	for i, t := range tiers {
		labels[i] = t.Label
	}
	s.Label = strings.Join(labels, " / ")
	return s
}

// QualitySteps is the order every flow follows from startKey down: the exact
// label, the other labels at its resolution, then each lower resolution. A
// start key not offered begins at its resolution's labels; one with no
// resolution ("web-dl") is its own step, followed by everything at or below
// 4K, best first.
func QualitySteps(tiers []*RankedTier, startKey string, avoidDV5 bool) []Step {
	var offered []*RankedTier
	for _, t := range tiers {
		if len(t.Sources) > 0 {
			offered = append(offered, t)
		}
	}
	var steps []Step
	var exact *RankedTier
	for _, t := range offered {
		if t.Key == startKey {
			exact = t
			break
		}
	}
	if exact != nil {
		steps = append(steps, stepOf([]*RankedTier{exact}, MatchExact, avoidDV5))
	}
	startRes := ResolutionOf(startKey)
	if startRes == 0 {
		startRes = 2160
	}
	var same []*RankedTier
	for _, t := range offered {
		if t != exact && ResolutionOf(t.Key) == startRes {
			same = append(same, t)
		}
	}
	if len(same) > 0 {
		m := MatchExact
		if exact != nil {
			m = MatchSame
		}
		steps = append(steps, stepOf(same, m, avoidDV5))
	}
	seen := map[int]bool{}
	var lower []int
	for _, t := range offered {
		if r := ResolutionOf(t.Key); r != 0 && r < startRes && !seen[r] {
			seen[r] = true
			lower = append(lower, r)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(lower)))
	for _, r := range lower {
		var at []*RankedTier
		for _, t := range offered {
			if ResolutionOf(t.Key) == r {
				at = append(at, t)
			}
		}
		steps = append(steps, stepOf(at, MatchLower, avoidDV5))
	}
	return steps
}
