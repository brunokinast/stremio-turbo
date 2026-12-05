package play

import (
	"sync"
	"time"
)

// RateIntervals is how many recent intervals with a download a rate
// averages over (a preloaded torrent stops once its primed pieces are in).
const RateIntervals = 3

// MinIntervalBytes: smaller interval deltas aren't a download. A torrent
// whose data is already on disk still fetches a few KB (metadata, piece
// checks), which read as a rate far below any bitrate and made a cached
// 11.9 GB file look too slow.
const MinIntervalBytes = 256 * 1024

// minSampleGap: samples closer than this are ignored.
const minSampleGap = 500 * time.Millisecond

type interval struct {
	seconds float64
	bytes   int64
}

// RateMeter is the download rate per torrent from its cumulative downloaded
// count: the average over its last RateIntervals intervals that had a
// download. Safe for concurrent use.
type RateMeter struct {
	mu     sync.Mutex
	last   map[string]sample
	active map[string][]interval
}

type sample struct {
	at    time.Time
	bytes int64
}

// NewRateMeter returns an empty meter.
func NewRateMeter() *RateMeter {
	return &RateMeter{last: map[string]sample{}, active: map[string][]interval{}}
}

// Add records a torrent's downloaded count at a time.
func (m *RateMeter) Add(infoHash string, at time.Time, downloaded int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prev, ok := m.last[infoHash]
	if ok && at.Sub(prev.at) < minSampleGap {
		return
	}
	if ok && downloaded-prev.bytes >= MinIntervalBytes {
		list := append(m.active[infoHash], interval{seconds: at.Sub(prev.at).Seconds(), bytes: downloaded - prev.bytes})
		if len(list) > RateIntervals {
			list = list[len(list)-RateIntervals:]
		}
		m.active[infoHash] = list
	}
	m.last[infoHash] = sample{at: at, bytes: downloaded}
}

// Rate is the torrent's bytes per second, or nil before a download interval.
func (m *RateMeter) Rate(infoHash string) *float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.active[infoHash]
	if len(list) == 0 {
		return nil
	}
	var bytes, seconds float64
	for _, iv := range list {
		bytes += float64(iv.bytes)
		seconds += iv.seconds
	}
	if seconds <= 0 {
		return nil
	}
	v := bytes / seconds
	return &v
}

// NeededRate is the bytes per second a source's whole file needs (size /
// runtime), or nil when either is unknown.
func NeededRate(size, runtime *float64) *float64 {
	if size == nil || runtime == nil || *runtime <= 0 {
		return nil
	}
	v := *size / *runtime
	return &v
}
