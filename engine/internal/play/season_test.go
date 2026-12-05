package play

import (
	"fmt"
	"sort"
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// The download plan (ported from ui/tests/smartPlay/seasonPlan.test.js).

func ps(ih string, idx int, seeders int, size float64) *RankedSource {
	s := &RankedSource{StreamSource: types.StreamSource{InfoHash: ih, Size: &size}, Seeders: &seeders}
	if idx >= 0 {
		s.FileIdx = &idx
	}
	return s
}

func pt(key string, sources ...*RankedSource) *RankedTier {
	t := &RankedTier{Key: key, Label: key, Sources: sources}
	for _, s := range sources {
		if s.OnDisk != nil {
			t.Disk = s
		}
	}
	return t
}

func po(ep int, tiers ...*RankedTier) EpisodeOffer {
	return EpisodeOffer{Video: types.JobVideo{ID: fmt.Sprintf("tt1:1:%d", ep), Season: 1, Episode: ep}, Tiers: tiers}
}

func TestSeasonRows(t *testing.T) {
	rows, _ := SeasonRows([]EpisodeOffer{
		po(1, pt("4k hdr", ps("a", 1, 10, 10e9)), pt("1080p", ps("p", 1, 10, 10e9))),
		po(2, pt("1080p", ps("p", 2, 10, 10e9))),
		po(3, pt("4k hdr", ps("a", 3, 10, 10e9)), pt("1080p", ps("p", 3, 10, 10e9))),
	})
	if len(rows) != 2 || rows[0].Key != "4k hdr" || rows[1].Key != "1080p" {
		t.Fatalf("rows %+v", rows)
	}
	var got []string
	for _, p := range rows[0].Episodes {
		got = append(got, fmt.Sprintf("%d %s %v", p.Video.Episode, p.Label, p.Stepped))
	}
	if fmt.Sprint(got) != "[1 4k hdr false 2 1080p true 3 4k hdr false]" || rows[0].Bytes != 30e9 {
		t.Fatalf("4k row %v %v", got, rows[0].Bytes)
	}

	disk := ps("d", 0, 10, 10e9)
	five := 5e9
	disk.OnDisk = &five
	downloading, unaired, onDisk := po(2, pt("1080p", ps("b", 0, 10, 10e9))), po(3, pt("1080p", ps("c", 0, 10, 10e9))), po(4, pt("1080p", ps("e", 0, 10, 10e9)))
	downloading.Downloading, unaired.Video.Unaired, onDisk.OnDisk = true, true, true
	rows, skipped := SeasonRows([]EpisodeOffer{po(1, pt("1080p", disk)), downloading, unaired, onDisk, po(5, pt("1080p", ps("f", 0, 10, 10e9)))})
	if len(rows[0].Episodes) != 1 || rows[0].Episodes[0].Video.Episode != 5 || skipped != (types.SeasonSkipped{OnDisk: 2, Downloading: 1, Unaired: 1}) {
		t.Fatalf("skips %+v %+v", rows[0].Episodes, skipped)
	}

	rows, _ = SeasonRows([]EpisodeOffer{po(1, pt("1080p", ps("x", -1, 99, 10e9), ps("y", 0, 5, 10e9)))})
	if len(rows[0].Episodes[0].Sources) != 1 || rows[0].Episodes[0].Sources[0].InfoHash != "y" {
		t.Fatal("a source without a file index was planned")
	}

	rows, _ = SeasonRows([]EpisodeOffer{po(1, pt("1080p", ps("a", 0, 40, 10e9))), po(2, pt("1080p", ps("b", 0, 7, 10e9)))})
	if rows[0].Weakest == nil || *rows[0].Weakest != 7 {
		t.Fatalf("weakest %v", rows[0].Weakest)
	}

	// A quality an episode lacks entirely is a step down for it, even when
	// the order starts at its resolution.
	rows, _ = SeasonRows([]EpisodeOffer{po(1, pt("cam", ps("c", 1, 10, 10e9)), pt("4k", ps("k", 1, 10, 10e9))), po(2, pt("4k", ps("k", 2, 10, 10e9)))})
	for _, r := range rows {
		if r.Key != "cam" {
			continue
		}
		got = nil
		for _, p := range r.Episodes {
			got = append(got, fmt.Sprintf("%d %s %v", p.Video.Episode, p.Label, p.Stepped))
		}
		if fmt.Sprint(got) != "[1 cam false 2 4k true]" {
			t.Fatalf("cam row %v", got)
		}
	}
}

func planned(ep int, sources ...*RankedSource) *Planned {
	return &Planned{Video: types.JobVideo{ID: fmt.Sprintf("v%d", ep), Season: 1, Episode: ep}, Label: "4k", Sources: sources}
}

func waveKeys(w []raceTest) []string {
	var out []string
	for _, x := range w {
		out = append(out, x.src.InfoHash)
	}
	sort.Strings(out)
	return out
}

func TestTestWaves(t *testing.T) {
	waves := TestWaves([]*Planned{
		planned(2, ps("pack", 2, 100, 10e9), ps("b2", 0, 20, 10e9)),
		planned(1, ps("pack", 1, 100, 10e9), ps("b1", 0, 30, 10e9)),
	}, MaxTests)
	if len(waves) != 1 || fmt.Sprint(waveKeys(waves[0])) != "[b1 b2 pack]" {
		t.Fatalf("waves %v", waves)
	}
	for _, x := range waves[0] {
		if x.src.InfoHash == "pack" && (x.videoID != "v1" || *x.src.FileIdx != 1) {
			t.Fatalf("pack tested on %s file %d", x.videoID, *x.src.FileIdx)
		}
	}

	// Every episode keeps its top source under the cap.
	var eps []*Planned
	for e := 1; e <= 3; e++ {
		eps = append(eps, planned(e, ps(fmt.Sprint("top", e), 0, 1, 10e9), ps(fmt.Sprint("x", e), 0, 50, 10e9), ps(fmt.Sprint("y", e), 0, 40, 10e9)))
	}
	waves = TestWaves(eps, 4)
	if fmt.Sprint(waveKeys(waves[0])) != "[top1 top2 top3 x1]" {
		t.Fatalf("capped %v", waveKeys(waves[0]))
	}

	// A long season is tested in waves, every episode's top source once.
	eps = nil
	for e := 1; e <= 20; e++ {
		eps = append(eps, planned(e, ps(fmt.Sprint("top", e), 0, 10, 10e9), ps(fmt.Sprint("alt", e), 0, 99, 10e9)))
	}
	waves = TestWaves(eps, 12)
	seen := map[string]bool{}
	for _, w := range waves {
		for _, x := range w {
			if seen[x.src.InfoHash] {
				t.Fatalf("%s tested twice", x.src.InfoHash)
			}
			seen[x.src.InfoHash] = true
		}
	}
	if len(waves) != 2 || len(waves[0]) != 12 || len(waves[1]) != 12 {
		t.Fatalf("wave sizes %d", len(waves))
	}
	for e := 1; e <= 20; e++ {
		if !seen[fmt.Sprint("top", e)] {
			t.Fatalf("top%d untested", e)
		}
	}
	if OrderOf(2, 5) != 2005 || OrderOf(1, 12) >= OrderOf(2, 1) {
		t.Fatal("order")
	}
}
