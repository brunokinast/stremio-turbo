package play

import (
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// Dolby Vision profile 5 guessed from release names (ported from
// ui/tests/smartPlay/dolbyVision.test.js).
func TestDolbyVision5(t *testing.T) {
	cases := []struct {
		name, description string
		dv5               bool
	}{
		{"Torrentio\n4k DV", "Show.S01E01.2160p.ATVP.WEB-DL.DDP5.1.DV.H.265-NTb.mkv", true},
		{"Torrentio\n4k DV", "Show.S01E01.PROPER.MULTI.2160p.DV.HDR10P.WEBRip.x265.mkv", false},
		{"Torrentio\n4k DV | HDR", "Show S01E01 2160p DV HDR10 EAC3", false},
		{"Torrentio\n4k DV | HDR10+", "Show.S01E01.DV.HDR10+.mkv", false},
		{"Torrentio\n4k HDR", "Show.S01E01.2160p.HDR.mkv", false},
		{"Torrentio\n1080p", "Show.S01E01.DVDRip.mkv", false},
	}
	for _, c := range cases {
		if got := LikelyDolbyVision5(Stream{Name: c.name, Description: c.description}); got != c.dv5 {
			t.Errorf("%q: %v", c.description, got)
		}
	}
	src := func(name, desc string) *RankedSource {
		return &RankedSource{StreamSource: types.StreamSource{InfoHash: desc, Stream: Stream{Name: name, Description: desc}}}
	}
	dv5, dv8, hdr := src("4k DV", "A.DV.mkv"), src("4k DV", "B.DV.HDR10.mkv"), src("4k HDR", "C.HDR.mkv")
	order := func(list []*RankedSource) string {
		out := ""
		for _, s := range list {
			out += s.InfoHash[:1]
		}
		return out
	}
	if got := order(dolbyVision5Last([]*RankedSource{dv5, dv8, hdr}, false)); got != "ABC" {
		t.Errorf("hardware order %s", got)
	}
	if got := order(dolbyVision5Last([]*RankedSource{dv5, dv8, hdr}, true)); got != "BCA" {
		t.Errorf("software order %s", got)
	}
	if got := order(dolbyVision5Last([]*RankedSource{dv5}, true)); got != "A" {
		t.Errorf("alone %s", got)
	}
}
