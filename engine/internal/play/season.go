package play

import (
	"sort"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// Downloads, the pure part: what a download in one quality fetches,
// episode by episode, and which torrents its race tests.
//
// Each episode takes the chosen quality, or the first step below it it has
// (QualitySteps). Episodes with a complete copy on disk, already
// downloading, or not aired yet are skipped. The race tests each episode's
// top sources; a torrent shared by several episodes (a season pack) is
// tested once, on its earliest episode's file, and its rate counts for
// every episode it holds.

// MaxTests is how many torrents one wave of a download race tests at once.
const MaxTests = 12

// EpisodeOffer is an episode as a download plans it.
type EpisodeOffer struct {
	Video types.JobVideo
	// A kept record names it: still downloading, or complete.
	Downloading, OnDisk bool
	Tiers               []*RankedTier
}

// Planned is an episode a download fetches.
type Planned struct {
	Video types.JobVideo
	// The step it takes, and whether that's below the chosen quality.
	Label   string
	Stepped bool
	// The sources its race compares, best seeded first (with a file index).
	Sources []*RankedSource
}

func (o EpisodeOffer) hasDisk() bool {
	if o.OnDisk {
		return true
	}
	for _, t := range o.Tiers {
		if t.Disk != nil {
			return true
		}
	}
	return false
}

// PlanEpisode is what a download of quality key fetches for an episode, or
// nil when it offers nothing at or below it.
func PlanEpisode(o EpisodeOffer, key string) *Planned {
	for _, step := range QualitySteps(o.Tiers, key, false) {
		var sources []*RankedSource
		for _, s := range step.Sources {
			if s.FileIdx != nil {
				sources = append(sources, s)
			}
		}
		if len(sources) == 0 {
			continue
		}
		if len(sources) > StepSources {
			sources = sources[:StepSources]
		}
		// A key the episode doesn't offer starts the order at its
		// resolution's labels, which the order calls exact; for a download
		// it's a step down.
		exact := step.Match == MatchExact && step.Key == key
		label := step.Label
		if !exact {
			// Named by the quality of its best-seeded source.
			for _, t := range o.Tiers {
				if containsSource(t.Sources, sources[0]) {
					label = t.Label
					break
				}
			}
		}
		return &Planned{Video: o.Video, Label: label, Stepped: !exact, Sources: sources}
	}
	return nil
}

func containsSource(list []*RankedSource, s *RankedSource) bool {
	for _, x := range list {
		if x == s || (x.InfoHash == s.InfoHash && eqIdx(x.FileIdx, s.FileIdx)) {
			return true
		}
	}
	return false
}

// SeasonPlanRow is one quality of a season download.
type SeasonPlanRow struct {
	Key, Label string
	Episodes   []*Planned
	Bytes      float64
	Weakest    *int
}

// SeasonRows is a season download's rows, one per quality any episode
// offers (highest resolution first, keeping the add-ons' order within a
// resolution), and the episodes every row skips.
func SeasonRows(offers []EpisodeOffer) ([]SeasonPlanRow, types.SeasonSkipped) {
	var skipped types.SeasonSkipped
	var wanted []EpisodeOffer
	for _, o := range offers {
		switch {
		case o.hasDisk():
			skipped.OnDisk++
		case o.Downloading:
			skipped.Downloading++
		case o.Video.Unaired:
			skipped.Unaired++
		default:
			wanted = append(wanted, o)
		}
	}
	type key struct{ key, label string }
	var keys []key
	seen := map[string]bool{}
	for _, o := range offers {
		for _, t := range o.Tiers {
			if len(t.Sources) > 0 && !seen[t.Key] {
				seen[t.Key] = true
				keys = append(keys, key{t.Key, t.Label})
			}
		}
	}
	sort.SliceStable(keys, func(i, j int) bool { return ResolutionOf(keys[i].key) > ResolutionOf(keys[j].key) })
	rows := make([]SeasonPlanRow, 0, len(keys))
	for _, k := range keys {
		row := SeasonPlanRow{Key: k.key, Label: k.label}
		allKnown := true
		for _, o := range wanted {
			p := PlanEpisode(o, k.key)
			if p == nil {
				continue
			}
			row.Episodes = append(row.Episodes, p)
			if p.Sources[0].Size != nil {
				row.Bytes += *p.Sources[0].Size
			}
			if sd := p.Sources[0].Seeders; sd == nil {
				allKnown = false
			} else if row.Weakest == nil || *sd < *row.Weakest {
				v := *sd
				row.Weakest = &v
			}
		}
		if !allKnown || len(row.Episodes) == 0 {
			row.Weakest = nil
		}
		rows = append(rows, row)
	}
	return rows, skipped
}

// raceTest is a torrent a download race tests, on one episode's file.
type raceTest struct {
	src     *RankedSource
	videoID string
}

// TestWaves is the torrents a download race tests, in waves of at most max
// (raced one after the other): every episode's top source (so each has at
// least one measured), earliest episodes first; the last wave is filled with
// the other sources by seeders. Each torrent once, on the file of the
// earliest episode that lists it (a season pack is measured once).
func TestWaves(episodes []*Planned, max int) [][]raceTest {
	ordered := append([]*Planned(nil), episodes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i].Video, ordered[j].Video
		if a.Season != b.Season {
			return a.Season < b.Season
		}
		return a.Episode < b.Episode
	})
	first := map[string]raceTest{}
	for _, p := range ordered {
		for _, s := range p.Sources {
			if _, ok := first[s.InfoHash]; !ok {
				first[s.InfoHash] = raceTest{s, p.Video.ID}
			}
		}
	}
	var tops []string
	seenTop := map[string]bool{}
	for _, p := range ordered {
		if len(p.Sources) > 0 && !seenTop[p.Sources[0].InfoHash] {
			seenTop[p.Sources[0].InfoHash] = true
			tops = append(tops, p.Sources[0].InfoHash)
		}
	}
	var waves [][]raceTest
	inWave := map[string]bool{}
	for i := 0; i < len(tops); i += max {
		end := min(i+max, len(tops))
		var wave []raceTest
		for _, ih := range tops[i:end] {
			wave = append(wave, first[ih])
			inWave[ih] = true
		}
		waves = append(waves, wave)
	}
	if len(waves) == 0 {
		return nil
	}
	var rest []*RankedSource
	for _, p := range ordered {
		if len(p.Sources) > 1 {
			rest = append(rest, p.Sources[1:]...)
		}
	}
	seeders := func(s *RankedSource) int {
		if s.Seeders != nil {
			return *s.Seeders
		}
		return or(s.ListedSeeders, -1)
	}
	sort.SliceStable(rest, func(i, j int) bool { return seeders(rest[i]) > seeders(rest[j]) })
	last := len(waves) - 1
	for _, s := range rest {
		if len(waves[last]) < max && !inWave[s.InfoHash] {
			waves[last] = append(waves[last], first[s.InfoHash])
			inWave[s.InfoHash] = true
		}
	}
	return waves
}

// ChooseWinner is a download's winner among an episode's sources: the one
// that would finish soonest (largest rate / size) among those measured, else
// the best seeded (the first).
func ChooseWinner(sources []*RankedSource, rates map[string]*float64) *RankedSource {
	var best *RankedSource
	bestScore := 0.0
	for _, s := range sources {
		r := rates[s.InfoHash]
		if r == nil || *r <= 0 {
			continue
		}
		size := 1.0
		if s.Size != nil {
			size = *s.Size
		}
		if score := *r / size; best == nil || score > bestScore {
			best, bestScore = s, score
		}
	}
	if best != nil {
		return best
	}
	if len(sources) > 0 {
		return sources[0]
	}
	return nil
}

// OrderOf is the record order the engine ranks a torrent's kept files by
// (earliest episode first).
func OrderOf(season, episode int) int { return season*1000 + episode }
