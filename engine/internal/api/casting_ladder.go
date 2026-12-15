// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// The DLNA format ladder (docs/roadmap/casting.md, method 9): the original
// file first, then TV-friendly copies (internal/cast/transcode.go), chosen
// from what the TV says it plays (ConnectionManager's Sink list) and walked
// down when the TV refuses one.

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/huin/goupnp"
	av1 "github.com/huin/goupnp/dcps/av1"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

const formatOriginal = "original"

// tsMimes are the names TVs give MPEG-TS/PS in their Sink lists.
var tsMimes = []string{"video/mpeg", "video/mp2t", "video/vnd.dlna.mpeg-tts", "video/x-mpeg"}

// mimeAliases are the names TVs give one container in their Sink lists:
// Samsung lists MKV only as video/x-mkv (AU7700, 2021), and plays it.
var mimeAliases = [][]string{
	{"video/x-matroska", "video/x-mkv", "video/mkv"},
	{"video/mp4", "video/mpeg4"},
	{"video/x-msvideo", "video/avi", "video/x-avi"},
}

// aliasesOf is m and its other names.
func aliasesOf(m string) []string {
	for _, names := range mimeAliases {
		for _, n := range names {
			if strings.EqualFold(n, m) {
				return names
			}
		}
	}
	return []string{m}
}

// ladder is the formats to try, best first, for a source of srcMime on a
// TV whose Sink list is sink (nil when unknown: try everything), with the
// variants the gateway can serve.
func ladder(sink []string, srcMime string, variants []string) []string {
	all := append([]string{formatOriginal}, variants...)
	if len(sink) == 0 {
		return all
	}
	takes := func(mimes ...string) bool {
		for _, entry := range sink {
			f := strings.Split(entry, ":")
			if len(f) < 3 {
				continue
			}
			for _, m := range mimes {
				if f[2] == "*" || strings.EqualFold(f[2], m) {
					return true
				}
			}
		}
		return false
	}
	var out []string
	for _, rung := range all {
		switch {
		case rung == formatOriginal && takes(aliasesOf(srcMime)...):
		case rung != formatOriginal && takes(tsMimes...):
		default:
			continue
		}
		out = append(out, rung)
	}
	if len(out) == 0 {
		return []string{formatOriginal} // nothing matches: the TV may still play it
	}
	return out
}

// Why the original was left out of a TV's formats (session formatReason).
const (
	reasonAudio       = "audio"        // DTS/TrueHD: TVs play it without sound
	reasonDolbyVision = "dolby_vision" // profile 5: no HDR10 base, wrong colours
	reasonRefused     = "refused"      // the TV refused or failed the better format

	noticeHLG = "hlg_sdr" // HLG: the TV's own player shows it without HDR
)

// tvFormats is ladder() less what the source's own streams rule out: a TV
// plays DTS/TrueHD silent while reporting PLAYING (measured: Samsung AU7700),
// so the original goes only with audio it sounds; Dolby Vision 5 shows in
// wrong colours as is or remuxed, so only a re-encode goes. reason says why
// the original was left out ("" when it wasn't).
func tvFormats(sink []string, srcMime string, variants []string, info cast.MediaInfo) (formats []string, reason string) {
	formats = ladder(sink, srcMime, variants)
	var drop []string
	switch {
	case info.NoHDR10Base():
		drop, reason = []string{formatOriginal, "ts-remux"}, reasonDolbyVision
	case info.SilentOnTVs():
		drop, reason = []string{formatOriginal}, reasonAudio
	}
	kept := slices.DeleteFunc(slices.Clone(formats), func(f string) bool { return slices.Contains(drop, f) })
	if len(kept) == 0 || len(kept) == len(formats) {
		return formats, "" // nothing better to send: the original after all
	}
	return kept, reason
}

// sinkSpelling is the name the TV's Sink list gives mime's container
// (Samsung: video/x-mkv for video/x-matroska), or mime itself: the TV vets
// the type it's told against that list.
func sinkSpelling(sink []string, mime string) string {
	names := aliasesOf(mime)
	for _, entry := range sink {
		f := strings.Split(entry, ":")
		if len(f) < 3 {
			continue
		}
		for _, n := range names {
			if strings.EqualFold(f[2], n) {
				return f[2]
			}
		}
	}
	return mime
}

// formatsFor is the formats to try for source on dev, best first, and why the
// original isn't among them ("": it is, or the source can't be converted).
func (s *server) formatsFor(dev *CastingDevice, source string) ([]string, string) {
	if !s.canVariant(source) {
		return []string{formatOriginal}, ""
	}
	info, _ := s.probeSource(source)
	return tvFormats(s.cast.sinkList(dev), s.mediaMime(source), s.cast.gateway.VariantNames(), info)
}

// probeSource is the gateway's ffprobe of an engine URL (false: none).
func (s *server) probeSource(source string) (cast.MediaInfo, bool) {
	u, err := url.Parse(source)
	if err != nil || s.cast.gateway == nil {
		return cast.MediaInfo{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s.cast.gateway.Probe(ctx, u.EscapedPath())
}

// sinkList is what the device says it plays (cached per device; nil when it
// won't say).
func (c *casting) sinkList(dev *CastingDevice) []string {
	c.mu.Lock()
	sink, ok := c.sinks[dev.ID]
	failedAt, failed := c.sinkFailed[dev.ID]
	c.mu.Unlock()
	if ok {
		return sink
	}
	if failed && time.Since(failedAt) < sinkRetry {
		return nil
	}
	answered := false
	loc, err := url.Parse(dev.Location)
	if err == nil && upnpLocationOK(loc) {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if root, err := goupnp.DeviceByURLCtx(ctx, loc); err == nil {
			if cms, err := av1.NewConnectionManager1ClientsFromRootDevice(root, loc); err == nil && len(cms) > 0 && upnpSameHost(loc, &cms[0].SOAPClient.EndpointURL) {
				cms[0].SOAPClient.HTTPClient = *upnpHTTPClient
				if _, s, err := cms[0].GetProtocolInfoCtx(ctx); err == nil {
					answered = true
					for _, e := range strings.Split(s, ",") {
						if e = strings.TrimSpace(e); e != "" {
							sink = append(sink, e)
						}
					}
				}
			}
		}
	}
	c.sessions.trace.note("the TV's format list", "device", dev.Name, "entries", len(sink), "answered", answered) // the report lists it once
	c.mu.Lock()
	if answered {
		c.sinks[dev.ID] = sink
		delete(c.sinkFailed, dev.ID)
	} else {
		// A busy TV's slow answer isn't its list: without it the ladder
		// guesses (Samsung's video/x-mkv becomes video/x-matroska, which it
		// refuses), so ask again on a later cast (review M7).
		if c.sinkFailed == nil {
			c.sinkFailed = map[string]time.Time{}
		}
		c.sinkFailed[dev.ID] = time.Now()
	}
	c.mu.Unlock()
	return sink
}

// sinkRetry is how long a TV that didn't give its format list isn't asked
// again (each ask can wait 4 s).
const sinkRetry = time.Minute

// isVariant reports whether a source URL is a torrent file the gateway can
// serve variants of.
func (s *server) canVariant(source string) bool {
	u, err := url.Parse(source)
	if err != nil || !s.cast.gateway.HasVariants() {
		return false
	}
	seg := strings.Split(strings.Trim(u.Path, "/"), "/")
	return len(seg) >= 2 && isHex40(seg[0])
}

func isHex40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

// handleCastRetry answers POST /cast/retry?device=<id> ("Try another way"):
// the device's cast moves one format down the ladder, at the TV's position.
func (s *server) handleCastRetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	id := r.URL.Query().Get("device")
	lane := s.cast.lane(id)
	lane.Lock()
	resp, status := s.nextFormat(id)
	lane.Unlock()
	writeJSON(w, status, resp)
}

// nextFormat moves deviceID's cast one format down the ladder, at the TV's
// position: "Try another way", and a load the TV failed (the session's poll).
func (s *server) nextFormat(id string) (map[string]any, int) {
	devicesMu.RLock()
	client := deviceClients[id]
	devicesMu.RUnlock()
	dev := s.castDevice(id)
	last, ok := s.cast.lastLoad(id)
	if dev == nil || client == nil || !ok || last.source == "" {
		return map[string]any{"error": "nothing is casting to that TV", "code": types.CastErrNotCasting}, http.StatusNotFound
	}
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	_, _, _, _, relTime, _, _, _, err := client.GetPositionInfoCtx(ctx, 0)
	cancel()
	pos := last.start
	if err == nil {
		pos = reloadAt(last, hhmmssToSecs(relTime)+last.offset)
	}
	formats, _ := s.formatsFor(dev, last.source)
	at := max(slices.Index(formats, last.format), 0)
	if at+1 >= len(formats) {
		return map[string]any{"error": "no other format left for this TV", "code": types.CastErrLadderEnd}, http.StatusConflict
	}
	next := last
	next.format, next.reason = formats[at+1], reasonRefused
	next.start = pos
	return s.dlnaLoad(client, dev, next, pos)
}
