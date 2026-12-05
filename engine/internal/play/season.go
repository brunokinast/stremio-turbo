package play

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
