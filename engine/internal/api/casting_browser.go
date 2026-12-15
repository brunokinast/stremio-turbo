// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// The TV's web browser as a cast target (docs/roadmap/casting.md, method 6):
// armed from the cast sheet, listed in /casting as "TV's browser" while
// armed, and driven by the same commands as any TV.

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

const (
	browserType = "browser"
	browserID   = "browser"
)

// castDevices is every TV to list: the discovered ones, each LG TV again as
// "via its browser" (opened by SSAP: plays what its DLNA player can't), and
// the TV's browser while it's armed.
func (s *server) castDevices() []CastingDevice {
	devices := refreshDevices()
	out := make([]CastingDevice, 0, len(devices)+2)
	out = append(out, devices...)
	for _, d := range devices {
		if d.Kind == "dlna" && lgName.MatchString(d.Name+" "+d.Model) {
			if u, err := url.Parse(d.Location); err == nil {
				s.cast.addLG(u.Hostname(), d.Name)
			}
		}
	}
	for host, name := range s.cast.lgTVs() {
		out = append(out, CastingDevice{ID: lgType + ":" + host, Name: name + " · via its browser", Kind: lgType, Type: "tv", Model: "LG webOS", Location: "ssap://" + host})
	}
	if _, armed := s.cast.gateway.Browser().Armed(); armed {
		out = append(out, CastingDevice{ID: browserID, Name: "TV's browser", Kind: browserType, Type: "tv", Model: "Web browser", Location: s.cast.gateway.Base() + "/"})
	}
	return out
}

const lgType = "lg"

var lgName = regexp.MustCompile(`(?i)\bLG\b|webos`)

// handleLG runs a command on an LG TV through its browser: a load opens the
// page there by SSAP (pairing the first time), then plays on the browser
// target; everything else is the browser target's.
func (s *server) handleLG(w http.ResponseWriter, dev *CastingDevice, cmd string, params url.Values) {
	browser := &CastingDevice{ID: browserID, Name: dev.Name, Kind: browserType, Type: "tv"}
	if cmd == "load" || cmd == "seturl" {
		page, err := s.cast.gateway.Browser().Arm()
		if err != nil {
			castFail(w, http.StatusServiceUnavailable, codeTVUnreachable, err.Error())
			return
		}
		host := strings.TrimPrefix(dev.ID, lgType+":")
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		err = cast.LGOpen(ctx, host, page, s.cast.lgKeys)
		cancel()
		if err != nil {
			castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
			return
		}
	}
	s.handleBrowser(w, browser, cmd, params)
}

// handleBrowserArm answers POST /cast/browser (open the page: {url}) and
// DELETE /cast/browser (close it).
func (s *server) handleBrowserArm(w http.ResponseWriter, r *http.Request) {
	b := s.cast.gateway.Browser()
	switch r.Method {
	case http.MethodPost:
		u, err := b.Arm()
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error(), "code": types.CastErrNoLAN})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"url": u, "deviceId": browserID})
	case http.MethodDelete:
		b.Disarm()
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// browserMedia publishes load for the page: the file (desktop browsers,
// MP4/WebM) and, for anything a browser can't play as is, the HLS
// transcoder (native HLS in TV browsers); WebVTT subtitles.
func (s *server) browserMedia(load castLoad) (cast.BrowserMedia, error) {
	self := strings.TrimSuffix(s.cfg.SelfURL, "/")
	m := cast.BrowserMedia{Title: load.title, Start: load.start}
	var err error
	if m.Direct, err = s.cast.publish(browserID, load.source); err != nil {
		return m, err
	}
	if direct, _ := s.directForCast(load.source); !direct {
		hls := self + "/hlsv2/" + s.castHLS(browserID) + "/master.m3u8?mediaURL=" + url.QueryEscape(load.source)
		if m.HLS, err = s.cast.publish(browserID, hls); err != nil {
			return m, err
		}
	}
	if load.subtitles != "" {
		vtt := self + "/subtitles.vtt?from=" + url.QueryEscape(load.subtitles)
		if load.subtitlesDelay != 0 {
			vtt += "&offset=" + strconv.Itoa(load.subtitlesDelay)
		}
		if m.Subtitles, err = s.cast.publish(browserID, vtt); err != nil {
			return m, err
		}
	}
	return m, nil
}

// handleBrowser runs a /casting/browser/player command.
func (s *server) handleBrowser(w http.ResponseWriter, dev *CastingDevice, cmd string, params url.Values) {
	b := s.cast.gateway.Browser()
	ok := func(action string) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": action, "deviceId": dev.ID})
	}
	load := func(l castLoad, action string) {
		m, err := s.browserMedia(l)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "can't serve this to the TV: " + err.Error(), "code": codeNotCastable})
			return
		}
		b.Load(m)
		l.at = time.Now()
		s.cast.loaded(dev.ID, l)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": action, "deviceId": dev.ID, "uri": m.Direct})
	}
	switch cmd {
	case "load", "seturl":
		l, errMsg := loadFromParams(params)
		if errMsg != "" {
			castFail(w, http.StatusBadRequest, codeBadSource, errMsg)
			return
		}
		load(l, "load+play")
	case "subtitles":
		last, next, changed := s.cast.subtitleChange(dev.ID, params)
		if !changed {
			ok("subtitles")
			return
		}
		next.start = reloadAt(last, b.Status().Time)
		load(next, "subtitles")
	case "play", "pause":
		b.Command(cmd, 0)
		ok(cmd)
	case "stop":
		b.Command("stop", 0)
		s.cast.loaded(dev.ID, castLoad{})
		ok(cmd)
	case "seek":
		secs, err := strconv.ParseFloat(params.Get("time"), 64)
		if err != nil || !validSeekSecs(secs) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing or invalid time parameter"})
			return
		}
		b.Command("seek", secs)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "seek", "deviceId": dev.ID, "target": secsToHHMMSS(secs)})
	case "status":
		st := b.Status()
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "deviceId": dev.ID, "state": st.State,
			"relTime": secsToHHMMSS(st.Time), "trackDuration": secsToHHMMSS(st.Duration),
		})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown command " + strconv.Quote(cmd)})
	}
}
