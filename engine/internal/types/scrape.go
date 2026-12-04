// Stremio Turbo: swarm scrape types (internal/engine/scrape.go).

package types

// ScrapeRequest is one torrent to scrape: its info hash plus the trackers the
// caller knows for it (merged with the engine's own tracker list).
type ScrapeRequest struct {
	InfoHash string   `json:"infoHash"`
	Trackers []string `json:"trackers,omitempty"`
}

// ScrapeResult reports the best (largest) swarm figures any source returned
// for a torrent. Trackers is how many trackers answered, DHT whether DHT
// nodes returned scrape filters, Live whether the figures include an open
// engine's connected peers. With none of them the counts are unknown rather
// than zero.
type ScrapeResult struct {
	InfoHash  string `json:"infoHash"`
	Seeders   int    `json:"seeders"`
	Leechers  int    `json:"leechers"`
	Completed int    `json:"completed"`
	Trackers  int    `json:"trackers"`
	DHT       bool   `json:"dht,omitempty"`
	Live      bool   `json:"live,omitempty"`
}

// Known reports whether any source answered for the torrent.
func (r ScrapeResult) Known() bool { return r.Trackers > 0 || r.DHT || r.Live }

// ScrapeUpdate is one streamed improvement of a torrent's ScrapeResult, with
// the source that caused it: "cache", "tracker", "dht" or "live".
type ScrapeUpdate struct {
	ScrapeResult
	Source string `json:"source"`
}
