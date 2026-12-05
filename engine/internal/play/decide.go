package play

// Candidate is one source of a quality step being measured.
type Candidate struct {
	Source *RankedSource `json:"-"`
	ID     string        `json:"id"`
	Need   *float64      `json:"need"`
	Rate   *float64      `json:"rate"`
	Ratio  *float64      `json:"ratio"` // rate / need; +Inf on disk; nil while unknown
	// The rate comes from this play's measurement (or the file is on disk),
	// not the rate memory.
	Live bool `json:"live"`
}

// HealthyForMs is how long a source must keep up before a step stops
// waiting for the rest.
const HealthyForMs = 3000

// Decision is a step's outcome: Winner set, or None (nobody healthy), or
// neither (keep measuring).
type Decision struct {
	Winner *Candidate
	None   bool
}

// Decide picks for one step. A copy on disk wins at once. Otherwise, once
// every candidate has a live rate (or the time is up, or one has kept up for
// HealthyForMs), the healthiest healthy one; None when nobody is healthy.
func Decide(candidates []Candidate, timeUp, healthyLongEnough bool) Decision {
	for i := range candidates {
		if c := &candidates[i]; c.Need != nil && *c.Need == 0 {
			return Decision{Winner: c}
		}
	}
	var healthy []*Candidate
	allLive := true
	for i := range candidates {
		c := &candidates[i]
		allLive = allLive && c.Live
		if c.Live && IsHealthy(c.Rate, c.Need) {
			healthy = append(healthy, c)
		}
	}
	if !timeUp && !allLive && !(healthyLongEnough && len(healthy) > 0) {
		return Decision{}
	}
	if len(healthy) == 0 {
		return Decision{None: true}
	}
	best := healthy[0]
	for _, c := range healthy[1:] {
		if ratioOr0(c.Ratio) > ratioOr0(best.Ratio) {
			best = c
		}
	}
	return Decision{Winner: best}
}

func ratioOr0(r *float64) float64 {
	if r == nil {
		return 0
	}
	return *r
}
