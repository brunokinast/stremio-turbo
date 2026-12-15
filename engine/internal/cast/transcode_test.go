package cast

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVariantArgs(t *testing.T) {
	v, _ := VariantByName("ts-remux")
	a := strings.Join(v.FFmpegArgs("http://127.0.0.1:11470/x/0", 90, "", "zscale=x", nil), " ")
	if !strings.Contains(a, "-ss 90.000 -i http://127.0.0.1:11470/x/0") || !strings.Contains(a, "-c:v copy -c:a ac3") || !strings.HasSuffix(a, "-f mpegts pipe:1") {
		t.Fatal(a)
	}
	v, _ = VariantByName("ts-h264")
	for enc, want := range map[string]string{"libx264": "-c:v libx264 -preset veryfast", "h264_mediacodec": "-c:v h264_mediacodec -bitrate_mode vbr -b:v 12M"} {
		if a := strings.Join(v.FFmpegArgs("x", 0, enc, "", nil), " "); !strings.Contains(a, want+" ") || strings.Contains(a, h264Slot) {
			t.Fatal(a)
		}
	}
	if strings.Contains(a, "zscale") || strings.Contains(a, "bt709") {
		t.Fatal("ts-remux copies the video: no tone mapping", a)
	}
	// HDR source: the tonemap chain (which scales to 1080p itself), then 8-bit, tagged BT.709.
	a = strings.Join(v.FFmpegArgs("x", 0, "libx264", "zscale=t=linear,tonemap=tonemap=hable", nil), " ")
	if !strings.Contains(a, "-vf zscale=t=linear,tonemap=tonemap=hable,format=yuv420p ") || !strings.Contains(a, "-color_trc:v bt709") || !strings.Contains(a, "transfer_characteristics=1") {
		t.Fatal(a)
	}
	if a = strings.Join(v.FFmpegArgs("x", 0, "libx264", "", nil), " "); !strings.Contains(a, "-vf scale=-2:'min(1080,ih)',format=yuv420p ") || strings.Contains(a, "bt709") {
		t.Fatal("SDR source:", a)
	}
	r := httptest.NewRequest(http.MethodGet, "/x?t=2400", nil)
	r.Header.Set("TimeSeekRange.dlna.org", "npt=300-")
	if s := variantStart(r); s != 2700 {
		t.Fatal("a TV seek inside a copy that starts at 40:00:", s)
	}
	if s, ok := parseNPT("0:01:30.5"); !ok || s != 90.5 {
		t.Fatal(s, ok)
	}
}

func TestPublishVariant(t *testing.T) {
	g := newTestGateway()
	defer g.Close()
	tok := g.NewToken()
	ih := "0123456789abcdef0123456789abcdef01234567"
	if _, err := g.PublishVariant("http://127.0.0.1:11470/"+ih+"/0", "ts-remux", tok, 0); err == nil {
		t.Fatal("variant without ffmpeg")
	}
	g.UseFFmpeg("ffmpeg", "")
	if got := g.VariantNames(); strings.Join(got, ",") != "ts-remux,mpeg2-ps" {
		t.Fatalf("no H.264 encoder: %v", got)
	}
	if _, err := g.PublishVariant("http://127.0.0.1:11470/"+ih+"/0", "ts-h264", tok, 0); err == nil {
		t.Fatal("ts-h264 without an H.264 encoder")
	}
	g.UseFFmpeg("ffmpeg", "h264_mediacodec")
	u, err := g.PublishVariant("http://127.0.0.1:11470/"+ih+"/0?subtitles=x", "ts-h264", tok, 12)
	if err != nil || u != g.Base()+"/c/"+tok+"/tx/ts-h264/"+ih+"/0?t=12.0" {
		t.Fatalf("%q %v", u, err)
	}
	if _, err := g.PublishVariant("http://127.0.0.1:11470/hlsv2/x/master.m3u8", "ts-h264", tok, 0); err == nil {
		t.Fatal("variant of a non-file")
	}
	// Only a torrent file, only with the token, only a known variant.
	for _, p := range []string{"/c/" + tok + "/tx/ts-h264/hlsv2/x", "/c/" + strings.Repeat("0", 32) + "/tx/ts-h264/" + ih + "/0", "/c/" + tok + "/tx/nope/" + ih + "/0"} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodHead, p, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/c/"+tok+"/tx/ts-h264/"+ih+"/0", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "video/mpeg" || !strings.Contains(w.Header().Get("contentFeatures.dlna.org"), "OP=10") {
		t.Fatalf("HEAD: %d %v", w.Code, w.Header())
	}
}

// The TV's TimeSeekRange answer: end and total, or nothing.
func TestVariantLength_NoProbeNoAnswer(t *testing.T) {
	g := &Gateway{probes: map[string]MediaInfo{}}
	r := httptest.NewRequest(http.MethodHead, "/x?t=38", nil)
	if got := g.variantLength(r, "/nothing"); got != 0 {
		t.Fatalf("variantLength without a probe = %v, want 0", got)
	}
}

// TestOneEncodePerToken: a token's new converted copy stops its earlier one
// (a TV seeked), so a token runs one ffmpeg at most (review H1).
func TestOneEncodePerToken(t *testing.T) {
	g := newTestGateway()
	first, doneFirst := g.oneEncode(context.Background(), "tok")
	other, doneOther := g.oneEncode(context.Background(), "other")
	second, doneSecond := g.oneEncode(context.Background(), "tok")
	if first.Err() == nil {
		t.Fatal("the earlier copy kept running")
	}
	if second.Err() != nil || other.Err() != nil {
		t.Fatal("the latest copy, or another token's, stopped")
	}
	doneFirst() // the stopped one finishing doesn't release the latest
	g.mu.Lock()
	n := len(g.encoding)
	g.mu.Unlock()
	if n != 2 {
		t.Fatalf("%d running, want 2", n)
	}
	doneSecond()
	doneOther()
}
