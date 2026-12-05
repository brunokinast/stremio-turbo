package play

import "math"

// Margin: a source is healthy when its rate covers Margin times its need.
//
//	need    = bytes still missing / seconds until playback reaches the end
//	healthy = rate >= Margin x need
//
// A file all on disk needs nothing (always healthy); a partly downloaded one
// needs less.
const Margin = 1.25

// NeedInput is what a source's need depends on.
type NeedInput struct {
	Size          *float64 `json:"size"`      // bytes, nil when unknown
	Completed     float64  `json:"completed"` // bytes already on disk
	Runtime       *float64 `json:"runtime"`   // seconds, nil when unknown
	StartFraction float64  `json:"startFraction"`
}

// Need is the bytes per second a source must deliver: 0 when nothing is
// missing, nil when the size or runtime is unknown.
func Need(in NeedInput) *float64 {
	if in.Size == nil || *in.Size <= 0 {
		return nil
	}
	size := *in.Size
	zero := 0.0
	if in.Completed >= size {
		return &zero
	}
	if in.Runtime == nil || *in.Runtime <= 0 {
		return nil
	}
	start := math.Min(math.Max(in.StartFraction, 0), 1)
	ahead := size * (1 - start)
	// Downloaded bytes are spread over the file; those past the start count.
	missing := math.Max(0, ahead-in.Completed*(1-start))
	seconds := *in.Runtime * (1 - start)
	if seconds <= 0 {
		return &zero
	}
	v := missing / seconds
	return &v
}

// HealthRatio is rate / need: +Inf when nothing is needed, nil when either
// is unknown.
func HealthRatio(rate, need *float64) *float64 {
	if need != nil && *need == 0 {
		inf := math.Inf(1)
		return &inf
	}
	if rate == nil || need == nil {
		return nil
	}
	v := *rate / *need
	return &v
}

// IsHealthy reports rate >= Margin x need.
func IsHealthy(rate, need *float64) bool {
	r := HealthRatio(rate, need)
	return r != nil && *r >= Margin
}

// Start hold: sources under FastRatio times their bitrate start held until
// StartBufferMs is buffered ahead, for at most HoldCapMs (finding 21: a 4 s
// buffer removed every stall in 25 replayed plays).
const (
	FastRatio     = 2
	StartBufferMs = 4000
	HoldCapMs     = 20000
)

// ShouldHold reports whether a start at rate for need waits for a buffer.
func ShouldHold(rate, need float64) bool { return rate < FastRatio*need }
