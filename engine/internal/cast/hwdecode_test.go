package cast

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/media"
)

// TestMain lets the test binary stand in for ffmpeg and ffprobe
// (CAST_FAKE_FFMPEG=1): a build with hevc_mediacodec whose hardware decoder
// fails with no output, as a phone's might on an odd file.
func TestMain(m *testing.M) {
	if os.Getenv("CAST_FAKE_FFMPEG") == "1" {
		args := strings.Join(os.Args[1:], " ")
		switch {
		case strings.Contains(args, "-decoders"):
			fmt.Println(" V..... hevc_mediacodec      H.265 Android MediaCodec decoder (codec hevc)")
		case strings.Contains(args, "-show_streams"): // ffprobe
			fmt.Println(`{"format":{"format_name":"matroska,webm"},"streams":[{"codec_type":"video","codec_name":"hevc"},{"codec_type":"audio","codec_name":"eac3"}]}`)
		case strings.Contains(args, "hevc_mediacodec"):
			fmt.Fprintln(os.Stderr, "decoder refused")
			os.Exit(1)
		default:
			fmt.Print("TS-BYTES")
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestVariantFallsBackToSoftwareDecoding(t *testing.T) {
	t.Setenv("CAST_FAKE_FFMPEG", "1")
	g := newTestGateway()
	defer g.Close()
	g.UseFFmpeg(os.Args[0], "libx264")
	if media.HWDecodeArgs(os.Args[0], "hevc") == nil {
		t.Fatal("the fake build lists hevc_mediacodec")
	}
	tok := g.NewToken()
	ih := "0123456789abcdef0123456789abcdef01234567"
	if _, err := g.PublishVariant("http://127.0.0.1:11470/"+ih+"/0", "ts-h264", tok, 0); err != nil {
		t.Fatal(err)
	}
	for range 3 { // each request: the hardware attempt fails, software serves it
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/c/"+tok+"/tx/ts-h264/"+ih+"/0", nil))
		if w.Code != 200 || w.Body.String() != "TS-BYTES" {
			t.Fatalf("%d %q", w.Code, w.Body.String())
		}
	}
	if media.HWDecodeArgs(os.Args[0], "hevc") != nil {
		t.Fatal("a decoder that keeps failing is turned off")
	}
	if a := strings.Join(v264().FFmpegArgs("x", 0, "libx264", "", []string{"-c:v", "hevc_mediacodec"}), " "); !strings.Contains(a, "-c:v hevc_mediacodec -i x") {
		t.Fatal("decoder before -i:", a)
	}
	if v, _ := VariantByName("ts-remux"); strings.Contains(strings.Join(v.FFmpegArgs("x", 0, "", "", []string{"-c:v", "hevc_mediacodec"}), " "), "mediacodec") {
		t.Fatal("a remux copies the video: no decoder")
	}
}

func v264() Variant { v, _ := VariantByName("ts-h264"); return v }
