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
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// Variant is a TV-friendly copy of a file.
type Variant struct {
	Name string
	Mime string
	args []string // ffmpeg output arguments; h264Slot stands for the H.264 encoder's
}

// h264Slot in a variant's arguments is replaced by the H.264 encoder's.
const h264Slot = "{h264}"

// H264Encoders, best first: libx264 (the PC's ffmpeg), then the phone's
// hardware encoder through MediaCodec (Android's ffmpeg is LGPL: no x264).
var H264Encoders = []struct {
	Name string
	args []string
}{
	{"libx264", []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-maxrate", "15M", "-bufsize", "30M"}},
	{"h264_mediacodec", []string{"-c:v", "h264_mediacodec", "-bitrate_mode", "vbr", "-b:v", "12M"}},
}

func h264Args(name string) []string {
	for _, e := range H264Encoders {
		if e.Name == name {
			return e.args
		}
	}
	return nil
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
		h264Slot, "-g", "48",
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

// usesH264 reports whether v needs an H.264 encoder.
func (v Variant) usesH264() bool {
	for _, a := range v.args {
		if a == h264Slot {
			return true
		}
	}
	return false
}

// FFmpegArgs is the command line for v of input, starting at start seconds,
// with h264 the H.264 encoder (H264Encoders) for the variants that need one.
func (v Variant) FFmpegArgs(input string, start float64, h264 string) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if start > 0 {
		a = append(a, "-ss", strconv.FormatFloat(start, 'f', 3, 64))
	}
	a = append(a, "-i", input, "-sn", "-dn")
	for _, arg := range v.args {
		if arg == h264Slot {
			a = append(a, h264Args(h264)...)
		} else {
			a = append(a, arg)
		}
	}
	return append(a, "pipe:1")
}

// UseFFmpeg sets the ffmpeg binary variants run ("" turns them off) and its
// H.264 encoder (ProbeH264; "" leaves out the variants that need one).
func (g *Gateway) UseFFmpeg(path, h264 string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ffmpeg, g.h264 = path, h264
}

// HasVariants reports whether variants can be served.
func (g *Gateway) HasVariants() bool {
	return len(g.VariantNames()) > 0
}

// VariantNames is the variants this gateway can serve, in ladder order.
func (g *Gateway) VariantNames() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for _, v := range Variants {
		if g.ffmpeg != "" && (!v.usesH264() || h264Args(g.h264) != nil) {
			out = append(out, v.Name)
		}
	}
	return out
}

func (g *Gateway) hasVariant(name string) bool {
	for _, n := range g.VariantNames() {
		if n == name {
			return true
		}
	}
	return false
}

// ProbeH264 finds the best H.264 encoder ffmpeg has that works here
// (H264Encoders; "" for none): listed in -encoders, then a one-frame test
// encode, since a listed hardware encoder may still fail to open.
func ProbeH264(ffmpeg string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders").Output()
	if err != nil {
		return ""
	}
	for _, e := range H264Encoders {
		if !strings.Contains(string(out), " "+e.Name+" ") {
			continue
		}
		args := append([]string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=25:duration=1", "-frames:v", "5", "-pix_fmt", "yuv420p"}, e.args...)
		if exec.CommandContext(ctx, ffmpeg, append(args, "-f", "null", "-")...).Run() == nil {
			return e.Name
		}
	}
	return ""
}

// PublishVariant publishes raw (an engine file URL) as variant: the TV's
// URL, starting at start seconds.
func (g *Gateway) PublishVariant(raw, variant, token string, start float64) (string, error) {
	if !g.hasVariant(variant) {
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
	ffmpeg, h264 := g.ffmpeg, g.h264
	g.mu.Unlock()
	v, ok := VariantByName(name)
	if !ok || !g.hasVariant(name) || !isFilePath(filePath) || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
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
	cmd := exec.CommandContext(ctx, ffmpeg, v.FFmpegArgs("http://"+g.selfHost+filePath, start, h264)...)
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
