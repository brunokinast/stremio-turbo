// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package media

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The cases come from the English OpenSubtitles files of Peaky Blinders
// S6E6 (2026-12-18), as Stremio's subtitle server delivers them.
func TestDecodeSubText(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"double-encoded pound", []byte("worth Â£10 million."), "worth £10 million."},
		{"double-encoded quote with C1", []byte("Johnâ€\u009d."), "John”."},
		{"double-encoded apostrophe", []byte("I donâ€™t"), "I don’t"},
		{"real accents stay", []byte("Über café, naïve, São, À la, Ñandú"), "Über café, naïve, São, À la, Ñandú"},
		{"double-encoded umlaut", []byte("Ãœber"), "Über"},
		{"windows-1252 file", []byte("Wait\x85 it\x92s \xa35"), "Wait… it’s £5"},
		{"BOM", []byte("\xEF\xBB\xBFHello"), "Hello"},
		{"controls dropped", []byte("a\x00b\x1bc\td\ne"), "abc\td\ne"},
		{"music note stays", []byte("♪ And now I see you ♪"), "♪ And now I see you ♪"},
	}
	for _, tc := range cases {
		if got := decodeSubText(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestStripCueOverrides(t *testing.T) {
	cases := map[string]string{
		`{\an8}There will be a war`: "There will be a war",
		`{\i1}a{\i0} b`:             "a b",
		"{laughs} hi":               "{laughs} hi",
		`open {\an8`:                `open {\an8`,
	}
	for in, want := range cases {
		if got := stripCueOverrides(in); got != want {
			t.Errorf("stripCueOverrides(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTVCueText(t *testing.T) {
	cases := map[string]string{
		`<font color="#00ff00ff">There will be a war,</font>`:                               "There will be a war,",
		`<font color="#00ff00ff">Why sell?</font><font color="#ffffffff"> The Irish</font>`: "Why sell? The Irish",
		`<font color="#ff80c0"><i>NORFOLK PRISON</i>.</font>`:                               "<i>NORFOLK PRISON</i>.",
		"<I>Loud</I> <b>bold</b> <u>u</u>":                                                  "<i>Loud</i> <b>bold</b> <u>u</u>",
		"1 < 2 and 3 > 2":                                                                   "1 < 2 and 3 > 2",
		"<3 you":                                                                            "<3 you",
		`<span style="x">a</span>`:                                                          "a",
	}
	for in, want := range cases {
		if got := tvCueText(in); got != want {
			t.Errorf("tvCueText(%q) = %q, want %q", in, got, want)
		}
	}
}

// What a TV receives for the iPlayer file's first cues, through the real
// WriteSubtitles: no override, no <font>, an emptied cue dropped and the
// rest renumbered, "&" unescaped in SRT and escaped in WebVTT.
func TestWriteSubtitlesForTV(t *testing.T) {
	src := "1\r\n00:00:02,000 --> 00:00:04,480\r\n{\\an8}<font color=\"#00ff00ff\">There will be a war in this family,</font>\r\n<font color=\"#00ff00ff\">and one of you will die.</font>\r\n\r\n" +
		"2\r\n00:00:05,000 --> 00:00:06,000\r\n<font color=\"#ffffffff\"></font>\r\n\r\n" +
		"3\r\n00:00:07,000 --> 00:00:08,000\r\nTommy & Arthur, \u00c2\u00a35\r\n"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, src)
	}))
	defer ts.Close()
	base := stubOpenSubClientTransport(t, ts)
	write := func(ext string) string {
		var buf strings.Builder
		if err := (&prober{}).WriteSubtitles(&buf, base+"/sub.srt", ext, 0); err != nil {
			t.Fatalf("WriteSubtitles(%s): %v", ext, err)
		}
		return buf.String()
	}
	want := "1\n00:00:02,000 --> 00:00:04,480\nThere will be a war in this family,\nand one of you will die.\n\n" +
		"2\n00:00:07,000 --> 00:00:08,000\nTommy & Arthur, £5\n\n"
	if got := write("srt"); got != want {
		t.Errorf("srt:\ngot  %q\nwant %q", got, want)
	}
	if got := write("vtt"); !strings.Contains(got, "Tommy &amp; Arthur, £5") {
		t.Errorf("vtt: %q", got)
	}
}
