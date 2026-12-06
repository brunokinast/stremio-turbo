package cast

import "testing"

func TestMediaInfoPlaysDirect(t *testing.T) {
	probe := func(format, video, audio string) []byte {
		s := `{"format":{"format_name":"` + format + `"},"streams":[{"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}},{"codec_type":"video","codec_name":"` + video + `"}`
		if audio != "" {
			s += `,{"codec_type":"audio","codec_name":"` + audio + `"}`
		}
		return []byte(s + `]}`)
	}
	for _, c := range []struct {
		format, video, audio string
		want                 bool
	}{
		{"mov,mp4,m4a,3gp,3g2,mj2", "h264", "aac", true}, // Sintel
		{"mov,mp4,m4a,3gp,3g2,mj2", "h264", "", true},
		{"mov,mp4,m4a,3gp,3g2,mj2", "hevc", "aac", false}, // desktop browsers lack HEVC
		{"mov,mp4,m4a,3gp,3g2,mj2", "h264", "eac3", false},
		{"matroska,webm", "h264", "aac", false},
	} {
		m := parseMediaInfo(probe(c.format, c.video, c.audio))
		if m.Video != c.video || m.PlaysDirect() != c.want {
			t.Errorf("%+v: video %q direct %v", c, m.Video, m.PlaysDirect())
		}
	}
	for format, want := range map[string]string{"mov,mp4,m4a,3gp,3g2,mj2": "video/mp4", "matroska,webm": "video/x-matroska", "mpegts": "video/mp2t", "flv": ""} {
		if got := parseMediaInfo(probe(format, "h264", "aac")).Mime(); got != want {
			t.Errorf("%s: %q, want %q", format, got, want)
		}
	}
	if parseMediaInfo([]byte("junk")).PlaysDirect() {
		t.Fatal("junk plays direct")
	}
}
