package cast

// Format variants for TVs that can't play a file as it is
// (docs/roadmap/casting.md, method 9): ffmpeg reads the engine's own URL
// for the file and streams a TV-friendly copy at /c/<token>/tx/<variant>/
// <file path>. The DLNA ladder walks them from the gentlest (copy the video,
// convert the audio) to the most compatible.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// Variant is a TV-friendly copy of a file.
type Variant struct {
	Name string
	Mime string
	args []string // ffmpeg output arguments
}

// Variants, in ladder order after the original.
var Variants = []Variant{
	// Keeps the picture (4K HDR included); fixes MKV and DTS/TrueHD/E-AC-3
	// on TVs that read TS with AC-3 but not the original.
	{Name: "ts-remux", Mime: "video/mpeg", args: []string{
		"-map", "0:v:0", "-map", "0:a:0?", "-c:v", "copy", "-c:a", "ac3", "-b:a", "640k", "-ac", "6", "-f", "mpegts",
	}},
	// For TVs without HEVC/10-bit: H.264 up to 1080p.
	{Name: "ts-h264", Mime: "video/mpeg", args: []string{
		"-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=-2:'min(1080,ih)',format=yuv420p",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-maxrate", "15M", "-bufsize", "30M", "-g", "48",
		"-c:a", "ac3", "-b:a", "384k", "-ac", "6", "-f", "mpegts",
	}},
	// The last rung: what every DLNA TV since 2008 reads.
	{Name: "mpeg2-ps", Mime: "video/mpeg", args: []string{
		"-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=-2:'min(1080,ih)',format=yuv420p",
		"-c:v", "mpeg2video", "-q:v", "3", "-maxrate", "15M", "-bufsize", "4M", "-g", "15",
		"-c:a", "ac3", "-b:a", "384k", "-ac", "2", "-f", "vob",
	}},
}

// VariantByName finds a variant.
func VariantByName(name string) (Variant, bool) {
	for _, v := range Variants {
		if v.Name == name {
			return v, true
		}
	}
	return Variant{}, false
}

// FFmpegArgs is the command line for v of input, starting at start seconds.
func (v Variant) FFmpegArgs(input string, start float64) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if start > 0 {
		a = append(a, "-ss", strconv.FormatFloat(start, 'f', 3, 64))
	}
	a = append(a, "-i", input, "-sn", "-dn")
	a = append(a, v.args...)
	return append(a, "pipe:1")
}

// UseFFmpeg sets the ffmpeg binary variants run ("" turns them off: Android
// has none yet).
func (g *Gateway) UseFFmpeg(path string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ffmpeg = path
}

// HasVariants reports whether variants can be served.
func (g *Gateway) HasVariants() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.ffmpeg != ""
}

// PublishVariant publishes raw (an engine file URL) as variant: the TV's
// URL, starting at start seconds.
func (g *Gateway) PublishVariant(raw, variant, token string, start float64) (string, error) {
	if _, ok := VariantByName(variant); !ok || !g.HasVariants() {
		return "", fmt.Errorf("no %s variant here", variant)
	}
	u, err := url.Parse(raw)
	if err != nil || !g.isSelf(u) || !isFilePath(u.EscapedPath()) {
		return "", fmt.Errorf("only a torrent's file has variants: %q", raw)
	}
	plain := *u
	plain.RawQuery = ""
	pub, err := g.Publish(plain.String(), token)
	if err != nil {
		return "", err
	}
	prefix := g.Base() + "/c/" + token
	out := prefix + "/tx/" + variant + strings.TrimPrefix(pub, prefix)
	if start > 0 {
		out += "?t=" + strconv.FormatFloat(start, 'f', 1, 64)
	}
	return out, nil
}

// isFilePath is a torrent file's path: /<infoHash>/<fileIdx>[/name].
func isFilePath(escapedPath string) bool {
	seg := strings.Split(strings.Trim(escapedPath, "/"), "/")
	return Allowed(escapedPath) && len(seg) >= 2 && isInfoHash(seg[0])
}

var nptStart = regexp.MustCompile(`^\s*npt\s*=\s*([0-9.:]+)\s*-`)

// parseNPT reads a DLNA npt time (seconds or h:mm:ss[.f]).
func parseNPT(s string) (float64, bool) {
	var secs float64
	for _, part := range strings.Split(s, ":") {
		f, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		secs = secs*60 + f
	}
	return secs, true
}

// serveVariant streams variant name of the file at path (after the token).
// The TV may ask for another start with DLNA's TimeSeekRange header; ffmpeg
// restarts there.
func (g *Gateway) serveVariant(w http.ResponseWriter, r *http.Request, name, filePath string) {
	g.mu.Lock()
	ffmpeg := g.ffmpeg
	g.mu.Unlock()
	v, ok := VariantByName(name)
	if !ok || ffmpeg == "" || !isFilePath(filePath) || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	start, _ := strconv.ParseFloat(r.URL.Query().Get("t"), 64)
	h := w.Header()
	if m := nptStart.FindStringSubmatch(r.Header.Get("TimeSeekRange.dlna.org")); m != nil {
		if s, ok := parseNPT(m[1]); ok {
			start = s
			h.Set("TimeSeekRange.dlna.org", "npt="+strconv.FormatFloat(s, 'f', 3, 64)+"-")
		}
	}
	h.Set("Content-Type", v.Mime)
	h.Set("transferMode.dlna.org", "Streaming")
	h.Set("contentFeatures.dlna.org", "DLNA.ORG_OP=10;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000")
	h.Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, v.FFmpegArgs("http://"+g.selfHost+filePath, start)...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	if err := cmd.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	n, _ := io.Copy(w, out)
	cancel()
	_ = cmd.Wait()
	if n == 0 && stderr.Len() > 0 {
		logging.For("cast").Warn("variant failed", "variant", name, "stderr", stderr.String())
	}
}

type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		_, _ = l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}
