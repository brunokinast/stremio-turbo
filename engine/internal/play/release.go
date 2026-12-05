package play

import (
	"regexp"
	"strconv"
	"strings"
)

// Quality is what a release name says about its picture and source.
type Quality struct {
	Resolution *string `json:"resolution"` // "2160p", "1080p", …
	HDR        *string `json:"hdr"`        // "DV", "HDR10+", "HDR"
	Source     *string `json:"source"`     // "Remux", "WEB-DL", "WEBRip", "BluRay", "WEB"
	// "x265"/"x264" when the release is a re-encode, not the stream or disc
	// as published.
	Encode *string `json:"encode"`
}

// Release is the show, season, episode and quality a torrent path names.
type Release struct {
	Show    *string `json:"show"`
	Season  *int    `json:"season"`
	Episode *int    `json:"episode"`
	Quality Quality `json:"quality"`
}

var resolutions = []struct {
	re    *regexp.Regexp
	label string
}{
	{regexp.MustCompile(`(?i)\b(2160p|4k|uhd)\b`), "2160p"},
	{regexp.MustCompile(`(?i)\b1080[pi]\b`), "1080p"},
	{regexp.MustCompile(`(?i)\b720p\b`), "720p"},
	{regexp.MustCompile(`(?i)\b(480p|576p|sd)\b`), "480p"},
}

// ResolutionRank orders resolutions, higher better; unknown is 0.
func ResolutionRank(resolution *string) int {
	if resolution == nil {
		return 0
	}
	for i, r := range resolutions {
		if r.label == *resolution {
			return len(resolutions) - i
		}
	}
	return len(resolutions) + 1 // JS: length - (-1)
}

var (
	qualitySeps = regexp.MustCompile(`[._\[\]()]+`)
	reDV        = regexp.MustCompile(`(?i)\b(DV|DoVi|Dolby ?Vision)\b`)
	reHDR10Plus = regexp.MustCompile(`(?i)\bHDR10(\+|Plus)`)
	reHDR       = regexp.MustCompile(`(?i)\bHDR(10)?\b`)
	reRemux     = regexp.MustCompile(`(?i)\bremux\b`)
	reWebDL     = regexp.MustCompile(`(?i)\bweb[ -]?dl\b`)
	reWebRip    = regexp.MustCompile(`(?i)\bweb[ -]?rip\b`)
	reBluRay    = regexp.MustCompile(`(?i)\b(blu[ -]?ray|bdrip|brrip|bd)\b`)
	reWeb       = regexp.MustCompile(`(?i)\bweb\b`)
	reEncoder   = regexp.MustCompile(`(?i)\bx26([45])\b`)
)

func str(s string) *string { return &s }

// ParseQuality reads a release name's quality.
func ParseQuality(path string) Quality {
	text := qualitySeps.ReplaceAllString(path, " ")
	var q Quality
	for _, r := range resolutions {
		if r.re.MatchString(text) {
			q.Resolution = str(r.label)
			break
		}
	}
	switch {
	case reDV.MatchString(text):
		q.HDR = str("DV")
	case reHDR10Plus.MatchString(text):
		q.HDR = str("HDR10+")
	case reHDR.MatchString(text):
		q.HDR = str("HDR")
	}
	switch {
	case reRemux.MatchString(text):
		q.Source = str("Remux")
	case reWebDL.MatchString(text):
		q.Source = str("WEB-DL")
	case reWebRip.MatchString(text):
		q.Source = str("WEBRip")
	case reBluRay.MatchString(text):
		q.Source = str("BluRay")
	case reWeb.MatchString(text):
		q.Source = str("WEB")
	}
	if m := reEncoder.FindStringSubmatch(text); m != nil && (q.Source == nil || (*q.Source != "Remux" && *q.Source != "WEB-DL")) {
		q.Encode = str("x26" + m[1])
	}
	return q
}

var (
	reEpisode   = regexp.MustCompile(`[Ss](\d{1,2})[ ._-]?[Ee](\d{1,3})`)
	reExt       = regexp.MustCompile(`(?i)\.(mkv|mp4|avi|part)$`)
	reUnderDots = regexp.MustCompile(`[._]+`)
	reBracketed = regexp.MustCompile(`[(\[][^)\]]*[)\]]`)
	reYearOn    = regexp.MustCompile(`\b(19|20)\d{2}\b.*$`)
	reTrailDash = regexp.MustCompile(`\s+-\s*$`)
	reSpaces    = regexp.MustCompile(`\s+`)
)

// cleanTitle: "Peaky.Blinders." / "House of the Dragon (2022) [S02]" ->
// "Peaky Blinders" / "House of the Dragon".
func cleanTitle(raw string) string {
	s := reExt.ReplaceAllString(raw, "")
	s = reUnderDots.ReplaceAllString(s, " ")
	s = reBracketed.ReplaceAllString(s, " ")
	if loc := reYearOn.FindStringIndex(s); loc != nil {
		s = s[:loc[0]] + " "
	}
	s = reTrailDash.ReplaceAllString(s, "")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// ParseRelease reads show, season, episode and quality from a torrent file
// path: "Peaky Blinders (2013 - 2022)/season 6/Peaky.Blinders.s06e02.BDRip.
// 1080p.mkv.part" -> Peaky Blinders, 6, 2.
func ParseRelease(path string) Release {
	var parts []string
	for _, p := range strings.Split(path, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	file := ""
	if len(parts) > 0 {
		file = parts[len(parts)-1]
	}
	r := Release{Quality: ParseQuality(path)}
	m := reEpisode.FindStringSubmatchIndex(file)
	inFile := m != nil
	src := file
	if m == nil {
		m = reEpisode.FindStringSubmatchIndex(path)
		src = path
	}
	if m != nil {
		s, _ := strconv.Atoi(src[m[2]:m[3]])
		e, _ := strconv.Atoi(src[m[4]:m[5]])
		r.Season, r.Episode = &s, &e
	}
	fromFile := ""
	if m != nil && m[0] > 0 && inFile {
		fromFile = cleanTitle(file[:m[0]])
	}
	fromFolder := ""
	if len(parts) > 1 {
		fromFolder = cleanTitle(parts[0])
	}
	show := fromFile
	if show == "" {
		show = fromFolder
	}
	if show == "" && m == nil {
		show = cleanTitle(file)
	}
	if show != "" {
		r.Show = &show
	}
	return r
}
