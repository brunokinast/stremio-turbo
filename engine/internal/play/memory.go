package play

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/fsutil"
)

// Each source's last measured rate / bitrate, kept for a day. A swarm's
// health changes over days, not between two plays of an evening: the House
// of the Dragon remux measured 0.02-0.4x its bitrate in all eight plays of
// one evening, while the race waited up to 5 s for a fresh rate before
// passing it over. A remembered ratio stands in only until a live rate
// arrives, and nothing is chosen on it alone. (It was the UI's localStorage;
// the engine keeps it now, so every client of this engine shares it.)
const (
	MemoryTTL        = 24 * time.Hour
	memoryMaxEntries = 200
)

type memoryEntry struct {
	Ratio float64   `json:"ratio"`
	At    time.Time `json:"at"`
}

// RateMemory is the remembered ratios, persisted to a JSON file ("" keeps
// them in memory only). Safe for concurrent use.
type RateMemory struct {
	mu      sync.Mutex
	path    string
	entries map[string]memoryEntry
	now     func() time.Time
}

// OpenRateMemory loads the memory at path (a missing or broken file starts
// empty).
func OpenRateMemory(path string) *RateMemory {
	m := &RateMemory{path: path, entries: map[string]memoryEntry{}, now: time.Now}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &m.entries)
		}
	}
	return m
}

// Remember keeps a source's measured ratio.
func (m *RateMemory) Remember(infoHash string, ratio float64) {
	if m == nil || math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 {
		return
	}
	m.mu.Lock()
	m.entries[infoHash] = memoryEntry{Ratio: ratio, At: m.now()}
	if len(m.entries) > memoryMaxEntries {
		keys := make([]string, 0, len(m.entries))
		for k := range m.entries {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return m.entries[keys[i]].At.After(m.entries[keys[j]].At) })
		for _, k := range keys[memoryMaxEntries:] {
			delete(m.entries, k)
		}
	}
	data, _ := json.Marshal(m.entries)
	m.mu.Unlock()
	if m.path != "" {
		_ = fsutil.WriteFile(m.path, data, 0o600)
	}
}

// Recall is the ratio measured within MemoryTTL, or nil.
func (m *RateMemory) Recall(infoHash string) *float64 {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[infoHash]
	if !ok || m.now().Sub(e.At) >= MemoryTTL {
		return nil
	}
	v := e.Ratio
	return &v
}
