// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package media

import (
	"strings"
	"unicode/utf8"
)

// Subtitle text as it arrives is often damaged (measured on the ten English
// OpenSubtitles files of Peaky Blinders S6E6, already converted to UTF-8 by
// Stremio's subtitle server):
//   - text encoded twice: "Â£10 million", "Johnâ€\u009d." (a "”" read as
//     Windows-1252 and saved as UTF-8 again), with a C1 control character;
//   - ASS overrides inside SRT: "{\an8}" on a cue's first line;
//   - HTML in SRT: <font color="#00ff00ff"> around every line (BBC speaker
//     colours, eight digits), <i>.
//
// A player on the phone or PC reads the original file itself; this text goes
// to TVs (SRT over DLNA, WebVTT for Google Cast and TV browsers) and to the
// web player's cue list, which show such markup as it is.

// decodeSubText turns subtitle bytes into clean UTF-8: a file that isn't
// UTF-8 is read as Windows-1252 (what most non-UTF-8 English and Western
// European subtitles are), text encoded twice is repaired, and control
// characters other than tab and newline are dropped.
func decodeSubText(data []byte) string {
	var s string
	if utf8.Valid(data) {
		s = string(data)
	} else {
		s = decodeCP1252(data)
	}
	s = strings.TrimPrefix(s, "\uFEFF")
	s = repairDoubleEncoded(s)
	return dropControls(s)
}

// cp1252High maps the bytes 0x80–0x9F of Windows-1252 (the rest of the
// upper half equals Latin-1). The five unassigned bytes map to themselves.
var cp1252High = [32]rune{
	'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8D, 'Ž', 0x8F,
	0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9D, 'ž', 'Ÿ',
}

func decodeCP1252(data []byte) string {
	var b strings.Builder
	b.Grow(len(data) + len(data)/8)
	for _, c := range data {
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c < 0xA0:
			b.WriteRune(cp1252High[c-0x80])
		default:
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

// cp1252Byte is the Windows-1252 byte that decodes to r, if any.
func cp1252Byte(r rune) (byte, bool) {
	switch {
	case r < 0x80:
		return byte(r), true
	case r >= 0xA0 && r <= 0xFF:
		return byte(r), true
	}
	for i, x := range cp1252High {
		if x == r {
			return byte(0x80 + i), true
		}
	}
	return 0, false
}

// repairDoubleEncoded undoes UTF-8 that was read as Windows-1252 and encoded
// again: a run of characters whose Windows-1252 bytes form one valid
// multi-byte UTF-8 character ("Â£" → "£", "â€™" → "’", "Ãœ" → "Ü"). Only a
// lead byte followed by exactly its continuation bytes is replaced, so real
// text ("São", "À la", "café") stays as it is.
func repairDoubleEncoded(s string) string {
	if !strings.ContainsAny(s, "ÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞßàáâãäåæçèéêëìíîïðñòóô") {
		return s
	}
	rs := []rune(s)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(rs); {
		if n := doubleEncodedLen(rs[i:]); n > 0 {
			var buf [4]byte
			for k := 0; k < n; k++ {
				buf[k], _ = cp1252Byte(rs[i+k])
			}
			b.Write(buf[:n])
			i += n
			continue
		}
		b.WriteRune(rs[i])
		i++
	}
	return b.String()
}

// doubleEncodedLen is the length of the double-encoded character at the start
// of rs, or 0.
func doubleEncodedLen(rs []rune) int {
	lead, ok := cp1252Byte(rs[0])
	if !ok {
		return 0
	}
	var n int
	switch {
	case lead >= 0xC2 && lead <= 0xDF:
		n = 2
	case lead >= 0xE0 && lead <= 0xEF:
		n = 3
	case lead >= 0xF0 && lead <= 0xF4:
		n = 4
	default:
		return 0
	}
	if len(rs) < n {
		return 0
	}
	buf := []byte{lead}
	for _, r := range rs[1:n] {
		c, ok := cp1252Byte(r)
		if !ok || c < 0x80 || c > 0xBF {
			return 0
		}
		buf = append(buf, c)
	}
	if r, size := utf8.DecodeRune(buf); r == utf8.RuneError || size != n {
		return 0
	}
	return n
}

// dropControls removes C0 and C1 control characters except tab and newline
// (and carriage return, which the parser turns into newlines).
func dropControls(s string) string {
	clean := func(r rune) bool {
		return (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0x7F || (r >= 0x80 && r < 0xA0)
	}
	if strings.IndexFunc(s, clean) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if clean(r) {
			return -1
		}
		return r
	}, s)
}

// stripCueOverrides removes ASS override blocks ("{\an8}", "{\i1}") from an
// SRT or WebVTT cue. Braces that hold no override ("{laughs}") are text.
func stripCueOverrides(s string) string {
	for {
		i := strings.Index(s, "{\\")
		if i < 0 {
			return s
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			return s
		}
		s = s[:i] + s[i+j+1:]
	}
}

// tvCueText is a cue's text for a TV's SRT renderer: only <i>, <b> and <u>
// stay (what SRT renderers draw); <font> and any other tag go, keeping their
// text. A "<" that opens no tag is text.
func tvCueText(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		s = s[i:]
		j := strings.IndexByte(s, '>')
		if j < 0 || !isTag(s[1:j]) {
			b.WriteByte('<')
			s = s[1:]
			continue
		}
		switch strings.ToLower(s[1:j]) {
		case "i", "/i", "b", "/b", "u", "/u":
			b.WriteString(strings.ToLower(s[:j+1]))
		}
		s = s[j+1:]
	}
	return strings.TrimSpace(b.String())
}

// isTag reports whether inner (between "<" and ">") reads as an HTML tag:
// an optional "/", then a letter, then no further "<".
func isTag(inner string) bool {
	inner = strings.TrimPrefix(inner, "/")
	if inner == "" || strings.ContainsRune(inner, '<') {
		return false
	}
	c := inner[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
