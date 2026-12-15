// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// "Open in the TV's media app" (docs/roadmap/casting.md, method 8): what the
// phone plays, listed by a DLNA media server the TV browses.

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// handleMediaServer answers POST /cast/mediaserver {source, title,
// subtitlesSrc?, subtitlesDelay?} (list it: {name, items}) and DELETE (stop).
func (s *server) handleMediaServer(w http.ResponseWriter, r *http.Request) {
	ms := s.cast.gateway.MediaServer()
	switch r.Method {
	case http.MethodDelete:
		ms.Stop()
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPost:
	default:
		http.NotFound(w, r)
		return
	}
	load, errMsg := loadFromParams(castingParams(r))
	if errMsg != "" {
		castFail(w, http.StatusBadRequest, codeBadSource, errMsg)
		return
	}
	tok := ms.Token()
	self := strings.TrimSuffix(s.cfg.SelfURL, "/")
	var subs string
	if load.subtitles != "" {
		srt := self + "/subtitles.srt?from=" + url.QueryEscape(load.subtitles)
		if load.subtitlesDelay != 0 {
			srt += "&offset=" + strconv.Itoa(load.subtitlesDelay)
		}
		subs, _ = s.cast.gateway.Publish(srt, tok)
	}
	orig, err := s.cast.gateway.Publish(load.source, tok)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "can't serve this to the TV: " + err.Error(), "code": codeNotCastable})
		return
	}
	first := s.castItem(load)
	first.URL, first.Features, first.Subtitles = orig, dlnaFeatures, subs
	items := []cast.MediaItem{first}
	if s.canVariant(load.source) {
		for _, v := range []struct{ name, label string }{{"ts-remux", "TV-friendly copy"}, {"ts-h264", "compatible copy, 1080p"}} {
			u, err := s.cast.gateway.PublishVariant(load.source, v.name, tok, 0)
			if err != nil {
				continue
			}
			variant, _ := cast.VariantByName(v.name)
			items = append(items, cast.MediaItem{Title: load.title + " (" + v.label + ")", URL: u, Mime: variant.Mime,
				Features: "DLNA.ORG_OP=10;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000", Subtitles: subs, Duration: first.Duration})
		}
	}
	location, err := ms.Start(items)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error(), "code": types.CastErrNoLAN})
		return
	}
	titles := make([]string, len(items))
	for i, it := range items {
		titles[i] = it.Title
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": cast.MediaServerName, "items": titles, "location": location})
}
