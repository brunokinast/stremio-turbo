package play

import (
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// WeakSeeders: a tier is weak when its best source has fewer live seeders.
const WeakSeeders = 10

// Stream is the part of a Stremio stream object smart play reads.
type Stream struct {
	Name          string         `json:"name,omitempty"`
	Title         string         `json:"title,omitempty"`
	Description   string         `json:"description,omitempty"`
	InfoHash      *string        `json:"infoHash,omitempty"`
	FileIdx       *int           `json:"fileIdx,omitempty"`
	Announce      []string       `json:"announce,omitempty"`
	BehaviorHints *BehaviorHints `json:"behaviorHints,omitempty"`
	DeepLinks     *DeepLinks     `json:"deepLinks,omitempty"`
	Progress      *float64       `json:"progress,omitempty"`
}

type BehaviorHints struct {
	VideoSize *float64 `json:"videoSize,omitempty"`
}

type DeepLinks struct {
	Player string `json:"player,omitempty"`
}

// StreamGroup is one add-on's streams.
type StreamGroup struct {
	Addon struct {
		Manifest struct {
			Name string `json:"name"`
		} `json:"manifest"`
	} `json:"addon"`
	Streams []Stream `json:"streams"`
}

// Source is one torrent file a tier offers.
type Source struct {
	Stream        Stream   `json:"stream"`
	AddonName     string   `json:"addonName"`
	InfoHash      string   `json:"infoHash"`
	FileIdx       *int     `json:"fileIdx"`
	Trackers      []string `json:"trackers"`
	ListedSeeders *int     `json:"listedSeeders"` // the add-on's (often stale) figure
	Size          *float64 `json:"size"`
}

// Tier is a quality label's sources (the 2nd line of stream.name).
type Tier struct {
	Key     string    `json:"key"`
	Label   string    `json:"label"`
	Sources []*Source `json:"sources"`
}

// RankedSource is a source with what the engine knows of it.
type RankedSource struct {
	Source
	Seeders *int     `json:"seeders"` // live, nil while unknown
	OnDisk  *float64 `json:"onDisk"`  // its size when all of it is on disk
}

// RankedTier is a tier ordered by live seeders.
type RankedTier struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Sources  []*RankedSource `json:"sources"`
	Best     *int            `json:"best"`
	Weak     bool            `json:"weak"`
	Progress *float64        `json:"progress"`
	Disk     *RankedSource   `json:"disk"`
}

var (
	reListed = regexp.MustCompile(`👤\s*(\d+)`)
	reSize   = regexp.MustCompile(`💾\s*([\d.]+)\s*(KB|MB|GB|TB)`)
	units    = map[string]float64{"KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}
)

func parseListedSeeders(description string) *int {
	if m := reListed.FindStringSubmatch(description); m != nil {
		n, _ := strconv.Atoi(m[1])
		return &n
	}
	return nil
}

func parseSize(s Stream) *float64 {
	if s.BehaviorHints != nil && s.BehaviorHints.VideoSize != nil {
		v := *s.BehaviorHints.VideoSize
		return &v
	}
	if m := reSize.FindStringSubmatch(s.Description); m != nil {
		n, err := strconv.ParseFloat(m[1], 64)
		if err == nil {
			v := math.Round(n * units[m[2]])
			return &v
		}
	}
	return nil
}

func qualityLabel(s Stream) string {
	lines := strings.Split(s.Name, "\n")
	if len(lines) < 2 {
		return ""
	}
	return strings.TrimSpace(lines[1])
}

// isForVideo: core builds each stream's player link for the video it was
// requested for; right after switching episodes the list can still hold the
// previous one's streams.
func isForVideo(s Stream, videoID string) bool {
	return s.DeepLinks != nil && strings.HasSuffix(s.DeepLinks.Player, "/"+jsEncodeURIComponent(videoID))
}

// jsEncodeURIComponent is JavaScript's encodeURIComponent.
func jsEncodeURIComponent(s string) string {
	e := url.QueryEscape(s)
	e = strings.ReplaceAll(e, "+", "%20")
	for _, c := range []string{"!", "'", "(", ")", "*"} {
		e = strings.ReplaceAll(e, url.QueryEscape(c), c)
	}
	return e
}

// GroupByQuality groups torrent streams by their quality label. videoID ""
// takes every stream (an add-on's own response for one video).
func GroupByQuality(groups []StreamGroup, videoID string) []*Tier {
	var tiers []*Tier
	byKey := map[string]*Tier{}
	for _, g := range groups {
		for _, s := range g.Streams {
			label := qualityLabel(s)
			if label == "" || s.InfoHash == nil || (videoID != "" && !isForVideo(s, videoID)) {
				continue
			}
			key := strings.ToLower(label)
			t := byKey[key]
			if t == nil {
				t = &Tier{Key: key, Label: label}
				byKey[key] = t
				tiers = append(tiers, t)
			}
			ih := strings.ToLower(*s.InfoHash)
			dup := false
			for _, src := range t.Sources {
				if src.InfoHash == ih && eqIdx(src.FileIdx, s.FileIdx) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			trackers := s.Announce
			if trackers == nil {
				trackers = []string{}
			}
			t.Sources = append(t.Sources, &Source{Stream: s, AddonName: g.Addon.Manifest.Name, InfoHash: ih, FileIdx: s.FileIdx,
				Trackers: trackers, ListedSeeders: parseListedSeeders(s.Description), Size: parseSize(s)})
		}
	}
	return tiers
}

func eqIdx(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// Live is a torrent's live seeders, when a source answered.
type Live map[string]int

func bySeeders(a, b *RankedSource) bool {
	if a.Seeders != nil || b.Seeders != nil {
		return or(a.Seeders, -1) > or(b.Seeders, -1)
	}
	return or(a.ListedSeeders, -1) > or(b.ListedSeeders, -1)
}

func or(p *int, d int) int {
	if p == nil {
		return d
	}
	return *p
}

// RankTiers orders each tier's sources by live seeders (unknown ones last,
// by the add-on's figure), keeping the tiers' order.
func RankTiers(tiers []*Tier, live Live) []*RankedTier {
	out := make([]*RankedTier, 0, len(tiers))
	for _, t := range tiers {
		rt := &RankedTier{Key: t.Key, Label: t.Label}
		for _, s := range t.Sources {
			rs := &RankedSource{Source: *s}
			if n, ok := live[s.InfoHash]; ok {
				n := n
				rs.Seeders = &n
			}
			rt.Sources = append(rt.Sources, rs)
		}
		sort.SliceStable(rt.Sources, func(i, j int) bool { return bySeeders(rt.Sources[i], rt.Sources[j]) })
		if len(rt.Sources) > 0 {
			rt.Best = rt.Sources[0].Seeders
		}
		rt.Weak = rt.Best != nil && *rt.Best < WeakSeeders
		for _, s := range rt.Sources {
			if s.Stream.Progress != nil && *s.Stream.Progress > 0 {
				p := *s.Stream.Progress
				rt.Progress = &p
				break
			}
		}
		out = append(out, rt)
	}
	return out
}

var reRes = regexp.MustCompile(`^(\d{3,4})p$`)

// ResolutionOf is the vertical resolution a tier key starts with ("4k dv |
// hdr" -> 2160, "1080p" -> 1080), or 0 when it names none ("web-dl").
func ResolutionOf(key string) int {
	token := key
	if i := strings.IndexAny(key, " \t\n\r\f\v|"); i >= 0 {
		token = key[:i]
	}
	switch token {
	case "8k":
		return 4320
	case "4k":
		return 2160
	}
	if m := reRes.FindStringSubmatch(token); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// FallbackTier is the tier to use when the remembered quality isn't offered:
// the most-seeded tier at lastKey's resolution, else the first tier at 4K or
// below, else the first offered.
func FallbackTier(tiers []*RankedTier, lastKey string) *RankedTier {
	var offered []*RankedTier
	for _, t := range tiers {
		if len(t.Sources) > 0 {
			offered = append(offered, t)
		}
	}
	if lastKey != "" {
		if res := ResolutionOf(lastKey); res != 0 {
			var best *RankedTier
			for _, t := range offered {
				if ResolutionOf(t.Key) == res && (best == nil || or(t.Best, -1) > or(best.Best, -1)) {
					best = t
				}
			}
			if best != nil {
				return best
			}
		}
	}
	for _, t := range offered {
		if r := ResolutionOf(t.Key); r != 0 && r <= 2160 {
			return t
		}
	}
	if len(offered) > 0 {
		return offered[0]
	}
	return nil
}

var (
	dvSeps = regexp.MustCompile(`[._\[\]()|+-]+`)
	reHDRw = regexp.MustCompile(`(?i)\bHDR`)
)

// LikelyDolbyVision5: a release named DV without HDR / HDR10 / HDR10+ has no
// HDR10 base layer (profile 5).
func LikelyDolbyVision5(s Stream) bool {
	text := dvSeps.ReplaceAllString(s.Name+" "+s.Title+" "+s.Description, " ")
	return reDV.MatchString(text) && !reHDRw.MatchString(text)
}

// dolbyVision5Last moves likely-profile-5 releases after the others when the
// target plays them only in software and there is something else.
func dolbyVision5Last(sources []*RankedSource, avoid bool) []*RankedSource {
	if !avoid {
		return sources
	}
	var rest, dv5 []*RankedSource
	for _, s := range sources {
		if LikelyDolbyVision5(s.Stream) {
			dv5 = append(dv5, s)
		} else {
			rest = append(rest, s)
		}
	}
	if len(dv5) == 0 || len(rest) == 0 {
		return sources
	}
	return append(rest, dv5...)
}
