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

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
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

// sinkList is what the device says it plays (cached per device; nil when it
// won't say).
func (c *casting) sinkList(dev *CastingDevice) []string {
	c.mu.Lock()
	sink, ok := c.sinks[dev.ID]
	c.mu.Unlock()
	if ok {
		return sink
	}
	loc, err := url.Parse(dev.Location)
	if err == nil && upnpLocationOK(loc) {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if root, err := goupnp.DeviceByURLCtx(ctx, loc); err == nil {
			if cms, err := av1.NewConnectionManager1ClientsFromRootDevice(root, loc); err == nil && len(cms) > 0 && upnpSameHost(loc, &cms[0].SOAPClient.EndpointURL) {
				cms[0].SOAPClient.HTTPClient = *upnpHTTPClient
				if _, s, err := cms[0].GetProtocolInfoCtx(ctx); err == nil {
					for _, e := range strings.Split(s, ",") {
						if e = strings.TrimSpace(e); e != "" {
							sink = append(sink, e)
						}
					}
				}
			}
		}
	}
	logging.For("casting").Debug("sink list", "device_id", dev.ID, "entries", len(sink))
	c.mu.Lock()
	c.sinks[dev.ID] = sink
	c.mu.Unlock()
	return sink
}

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
	devicesMu.RLock()
	client := deviceClients[id]
	devicesMu.RUnlock()
	var dev *CastingDevice
	for _, d := range s.castDevices() {
		if d.ID == id {
			d := d
			dev = &d
		}
	}
	last, ok := s.cast.lastLoad(id)
	if dev == nil || client == nil || !ok || last.source == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "nothing is casting to that TV", "code": "not_casting"})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	_, _, _, _, relTime, _, _, _, err := client.GetPositionInfoCtx(ctx, 0)
	cancel()
	pos := last.start
	if err == nil {
		pos = reloadAt(last, hhmmssToSecs(relTime)+last.offset)
	}
	formats := []string{formatOriginal}
	if s.canVariant(last.source) {
		formats = ladder(s.cast.sinkList(dev), didlMime(last.source), s.cast.gateway.VariantNames())
	}
	at := max(slices.Index(formats, last.format), 0)
	if at+1 >= len(formats) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "no other format left for this TV", "code": "ladder_end"})
		return
	}
	next := last
	next.format = formats[at+1]
	next.start = pos
	resp, status := s.dlnaLoad(client, dev, next, pos)
	writeJSON(w, status, resp)
}
