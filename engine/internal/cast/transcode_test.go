package cast

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVariantArgs(t *testing.T) {
	v, _ := VariantByName("ts-remux")
	a := strings.Join(v.FFmpegArgs("http://127.0.0.1:11470/x/0", 90), " ")
	if !strings.Contains(a, "-ss 90.000 -i http://127.0.0.1:11470/x/0") || !strings.Contains(a, "-c:v copy -c:a ac3") || !strings.HasSuffix(a, "-f mpegts pipe:1") {
		t.Fatal(a)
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
	g.UseFFmpeg("ffmpeg")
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
