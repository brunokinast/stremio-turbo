// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// DLNA control (a TV's own player, AVTransport:1): load with the format
// ladder (casting_ladder.go), play, pause, stop, seek, subtitles and status.
// Upstream's handlers, grown for real TVs; kept apart from casting.go
// (discovery and the core-shaped routes) so upstream merges stay easy.

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	av1 "github.com/huin/goupnp/dcps/av1"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// castingLoad sends SetAVTransportURI(source) followed by Play, then seeks
// to "time" (ms) when it's a resume position.
func (s *server) castingLoad(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice, params url.Values) {
	load, errMsg := loadFromParams(params)
	if errMsg != "" {
		castFail(w, http.StatusBadRequest, codeBadSource, errMsg)
		return
	}
	resp, status := s.dlnaLoad(client, dev, load, load.start)
	writeJSON(w, status, resp)
}

// loadFromParams reads a load command: source, title, subtitles and the
// start position.
func loadFromParams(params url.Values) (castLoad, string) {
	source := params.Get("source")
	if source == "" {
		return castLoad{}, "missing source param"
	}
	// Reject non-http(s) schemes before passing the URI to the device.
	if u, err := url.Parse(source); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return castLoad{}, "source must be an http or https URL"
	}
	load := castLoad{source: source, title: castTitle(params)}
	if !isJSONNull(params, "subtitlesSrc") {
		load.subtitles = params.Get("subtitlesSrc")
		load.subtitlesDelay, _ = strconv.Atoi(params.Get("subtitlesDelay"))
	}
	// Core always sends "time" alongside "source" for Play/load
	// (PlayOnDeviceArgs.time in runtime/msg/action.rs; cast_request in
	// casting.rs sends args.time.unwrap_or(0)), in milliseconds — the same
	// unit as the rest of the wire API's resume-position fields (e.g.
	// LibraryItemState.time_offset in models/player.rs). Seek only for an
	// actual resume position; time == 0 means "start from the beginning",
	// which SetAVTransportURI+Play already does.
	if ms, err := strconv.ParseFloat(params.Get("time"), 64); err == nil && ms > 0 && validSeekSecs(ms/1000) {
		load.start = ms / 1000
	}
	return load, ""
}

// castLoad is what was last loaded on a device: a subtitle change reloads it.
type castLoad struct {
	source         string // the player's URL (engine or remote)
	title          string
	subtitles      string    // the subtitle URL the player uses ("" for none)
	subtitlesDelay int       // ms
	start          float64   // s, where it started: the position while the TV still loads
	at             time.Time // when it was loaded
	format         string    // the format it plays, or starts the ladder from: "original" or a cast.Variant
	reason         string    // why the original was left out (reasonAudio, …; "" when it plays)
	notice         string    // what the TV won't show of it (noticeHLG)
	offset         float64   // s: a variant starts the stream here, so the TV's time is relative to it
}

// dlnaLoad publishes load's URLs on the LAN gateway, loads them with DIDL
// metadata a TV understands (protocolInfo, an SRT subtitle resource and
// Samsung's CaptionInfoEx), plays, and seeks to startSecs if > 0. A seek
// failure doesn't fail the load: playback already started.
func (s *server) dlnaLoad(client *av1.AVTransport1, dev *CastingDevice, load castLoad, startSecs float64) (map[string]any, int) {
	source := load.source
	var subsURI string
	if load.subtitles != "" {
		// The engine converts any subtitle to SRT (what TVs read), applying the delay.
		srt := strings.TrimSuffix(s.cfg.SelfURL, "/") + "/subtitles.srt?from=" + url.QueryEscape(load.subtitles)
		if load.subtitlesDelay != 0 {
			srt += "&offset=" + strconv.Itoa(load.subtitlesDelay)
		}
		if u, err := url.Parse(source); err == nil {
			q := u.Query()
			q.Set("subtitles", srt) // Samsung's CaptionInfo.sec header (api.go)
			u.RawQuery = q.Encode()
			source = u.String()
		}
		subsURI = srt
	}
	// The player's URL is the engine on 127.0.0.1, which the TV can't reach:
	// publish it on the LAN gateway.
	mediaURI, err := s.cast.publish(dev.ID, source)
	if err == nil && subsURI != "" {
		subsURI, err = s.cast.publish(dev.ID, subsURI)
	}
	if err != nil {
		return map[string]any{"error": "can't serve this to the TV: " + err.Error(), "code": codeNotCastable}, http.StatusBadGateway
	}
	formats, reason := s.formatsFor(dev, load.source)
	if load.reason == "" {
		load.reason = reason
	}
	if info, ok := s.probeSource(load.source); ok && info.HLG() {
		load.notice = noticeHLG
	}
	// By name: the list grows when the H.264 check finishes after start.
	from := max(slices.Index(formats, load.format), 0)
	s.cast.sessions.trace.note("formats for this TV", "device", dev.Name, "formats", formats, "from", formats[from], "reason", load.reason)
	var lastErr error
	for rung := from; rung < len(formats); rung++ {
		if rung > from {
			load.reason = reasonRefused // the TV refused the better formats: the UI says so
		}
		resp, status, err := s.dlnaLoadFormat(client, dev, load, startSecs, formats[rung], mediaURI, subsURI)
		if err == nil {
			resp["formats"] = formats
			return resp, status
		}
		lastErr = err
		s.cast.sessions.trace.note("TV refused a format, trying the next", "device", dev.Name, "format", formats[rung], "err", err)
	}
	return map[string]any{"error": lastErr.Error(), "code": tvErrCode(lastErr)}, http.StatusBadGateway
}

// dlnaLoadFormat loads one rung of the ladder: the published original, or a
// variant of it starting at startSecs.
func (s *server) dlnaLoadFormat(client *av1.AVTransport1, dev *CastingDevice, load castLoad, startSecs float64, format, mediaURI, subsURI string) (map[string]any, int, error) {
	item := s.castItem(load)
	// The TV's own name for the type, in the DIDL and on the wire.
	mime, features := sinkSpelling(s.cast.sinkList(dev), item.Mime), dlnaFeatures
	if mime != item.Mime {
		s.cast.gateway.SetType(mediaURI, mime)
	}
	load.format, load.offset = format, 0
	if format == formatOriginal && load.reason == reasonRefused {
		load.reason = ""
	}
	if format != formatOriginal {
		s.cast.mu.Lock()
		tok := s.cast.tokens[dev.ID]
		s.cast.mu.Unlock()
		u, err := s.cast.gateway.PublishVariant(load.source, format, tok, startSecs)
		if err != nil {
			return nil, 0, err
		}
		v, _ := cast.VariantByName(format)
		mediaURI, mime = u, v.Mime
		item.Size, item.Duration = 0, max(item.Duration-startSecs, 0) // the copy starts at startSecs
		features = "DLNA.ORG_OP=10;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000"
		load.offset, startSecs = startSecs, 0 // the stream itself starts there
	}

	// The full DIDL string is passed raw to SetAVTransportURI, which goupnp
	// encodes for the SOAP body.
	item.URL, item.Mime, item.Features, item.Subtitles = mediaURI, mime, features, subsURI
	didl := cast.DIDLOpen + item.DIDL(1) + cast.DIDLClose
	s.cast.sessions.trace.note("load", "device", dev.Name, "format", format, "mime", mime, "start", startSecs, "subtitles", subsURI != "", "didl", redactToken(didl))

	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.SetAVTransportURICtx(ctx, 0, mediaURI, didl); err != nil {
		return nil, 0, err
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel2()
	if err := client.PlayCtx(ctx2, 0, "1"); err != nil {
		return map[string]any{"error": "SetAVTransportURI OK but Play failed: " + err.Error(), "code": tvErrCode(err)}, http.StatusBadGateway, nil
	}
	load.at = time.Now()
	s.cast.loaded(dev.ID, load)
	resp := map[string]any{
		"status":   "ok",
		"action":   "load+play",
		"deviceId": dev.ID,
		"uri":      mediaURI,
		"format":   format,
	}
	if load.reason != "" {
		resp["formatReason"] = load.reason
	}
	if startSecs > 0 {
		// TVs ignore a seek until playback has started (measured: Macast;
		// Samsung is known to), and a torrent may take seconds to buffer.
		resp["seek"] = secsToHHMMSS(startSecs)
		go seekOncePlaying(client, dev.ID, startSecs)
	}
	return resp, http.StatusOK, nil
}

// How long a load waits for the TV to start before its resume seek, and how
// long after a seek it checks the TV got there (vars: tests shorten them).
var resumeWait, resumeCheck = newTunable(20 * time.Second), newTunable(1500 * time.Millisecond)

// seekOncePlaying waits (up to resumeWait) until the TV's position moves,
// seeks to secs, and seeks once more if the TV didn't get there.
func seekOncePlaying(client *av1.AVTransport1, deviceID string, secs float64) {
	position := func() (float64, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
		defer cancel()
		_, _, _, _, rel, _, _, _, err := client.GetPositionInfoCtx(ctx, 0)
		return hhmmssToSecs(rel), err == nil
	}
	for end := time.Now().Add(resumeWait.get()); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		if p, ok := position(); ok && p > 0 {
			break
		}
	}
	for try := 0; try < 2; try++ {
		target, err := seekToSecs(client, secs)
		if err != nil {
			logging.For("casting").Debug("resume seek failed", "device_id", deviceID, "target", target, "err", err)
		}
		time.Sleep(resumeCheck.get())
		if p, ok := position(); ok && p >= secs-10 {
			return
		}
	}
	logging.For("casting").Info("the TV didn't go to the resume point", "device_id", deviceID, "target", secs)
}

// castingPlay sends Play(Speed=1).
func (s *server) castingPlay(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.PlayCtx(ctx, 0, "1"); err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "play", "deviceId": dev.ID})
}

// castingPause sends Pause.
func (s *server) castingPause(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.PauseCtx(ctx, 0); err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "pause", "deviceId": dev.ID})
}

// castingStop sends Stop.
func (s *server) castingStop(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.StopCtx(ctx, 0); err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	s.cast.loaded(dev.ID, castLoad{}) // nothing to reload on a subtitle change
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "stop", "deviceId": dev.ID})
}

// castingSubtitles applies a subtitle-track/offset update from core
// (CastingSubtitles{subtitlesSrc, subtitlesDelay}, runtime/msg/action.rs),
// sent bare via cast_request's Command::Subtitles arm in
// streaming_server/casting.rs — no "source" field, so castingCommand routes
// it here instead of falling through to "status".
//
// AVTransport:1 has no action to change the subtitles of a loaded item, so a
// real change reloads what the device plays (dlnaLoad: an SRT resource and
// Samsung's CaptionInfoEx) at its current position: a second of
// interruption, against subtitles never reaching the TV (upstream only
// acknowledged). An update that changes nothing (core repeats the current
// one when the cast starts) touches nothing.
func (s *server) castingSubtitles(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice, params url.Values) {
	resp := map[string]any{"status": "ok", "action": "subtitles", "deviceId": dev.ID}
	last, next, changed := s.cast.subtitleChange(dev.ID, params)
	if !changed {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	// DLNA has no "change subtitles" action: reload at the current position.
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	_, _, _, _, relTime, _, _, _, err := client.GetPositionInfoCtx(ctx, 0)
	cancel()
	if err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	pos := reloadAt(last, hhmmssToSecs(relTime)+last.offset)
	next.start = pos
	out, status := s.dlnaLoad(client, dev, next, pos)
	if status == http.StatusOK {
		out["action"] = "subtitles"
	}
	writeJSON(w, status, out)
}

// subtitleChange reads a subtitles command against what the device plays:
// changed is false when nothing plays or nothing changes.
func (c *casting) subtitleChange(deviceID string, params url.Values) (last, next castLoad, changed bool) {
	last, ok := c.lastLoad(deviceID)
	next = last
	next.subtitles = ""
	if !isJSONNull(params, "subtitlesSrc") {
		next.subtitles = params.Get("subtitlesSrc")
	}
	next.subtitlesDelay, _ = strconv.Atoi(params.Get("subtitlesDelay"))
	changed = ok && last.source != "" && (next.subtitles != last.subtitles || next.subtitlesDelay != last.subtitlesDelay)
	return last, next, changed
}

// reloadAt is where to reload what last loaded, given the position the TV
// reports. Core sends the subtitles right after the load, and a TV still
// loading reports 0:00:00 or even the previous item's position (Kodi), so
// within the first seconds the load's own start is the position.
func reloadAt(last castLoad, reported float64) float64 {
	if reported < 1 || time.Since(last.at) < 10*time.Second {
		return last.start + max(0, time.Since(last.at).Seconds()-2)
	}
	return reported
}

// hhmmssToSecs parses a UPnP H+:MM:SS[.F+] time (0 when it isn't one).
func hhmmssToSecs(t string) float64 {
	parts := strings.Split(t, ":")
	if len(parts) != 3 {
		return 0
	}
	h, e1 := strconv.ParseFloat(parts[0], 64)
	m, e2 := strconv.ParseFloat(parts[1], 64)
	sec, e3 := strconv.ParseFloat(parts[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0
	}
	return h*3600 + m*60 + sec
}

// seekToSecs issues Seek(Unit=REL_TIME) to the given offset (seconds) and
// returns the HH:MM:SS target that was sent, even on error, so callers can
// log/report it. Shared by castingSeek (direct "time" param, seconds) and
// castingLoad (resume position after Play, converted from core's ms unit).
func seekToSecs(client *av1.AVTransport1, secs float64) (string, error) {
	target := secsToHHMMSS(secs)
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	if err := client.SeekCtx(ctx, 0, "REL_TIME", target); err != nil {
		return target, err
	}
	return target, nil
}

// castingSeek sends Seek(Unit=REL_TIME, Target=HH:MM:SS).
// The "time" query/form param is seconds (int or float).
func (s *server) castingSeek(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice, params url.Values) {
	rawTime := params.Get("time")
	if rawTime == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing or invalid time parameter"})
		return
	}
	secs, err := strconv.ParseFloat(rawTime, 64)
	if err != nil || !validSeekSecs(secs) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing or invalid time parameter"})
		return
	}
	if last, ok := s.cast.lastLoad(dev.ID); ok && last.format != "" && last.format != formatOriginal {
		// A converted copy can't seek inside: ffmpeg restarts at the new time.
		last.start = secs
		resp, status := s.dlnaLoad(client, dev, last, secs)
		resp["action"] = "seek"
		writeJSON(w, status, resp)
		return
	}
	target, err := seekToSecs(client, secs)
	if err != nil {
		// Kodi (and some TVs) refuse Seek while paused: play, seek, pause again.
		if state, _ := transportState(client); state == "PAUSED_PLAYBACK" {
			ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
			err = client.PlayCtx(ctx, 0, "1")
			cancel()
			if err == nil {
				// Kodi applies Play and Seek asynchronously: it refuses a Seek until
				// it's playing, and a Pause sent mid-seek is lost.
				waitPlaying(client)
				target, err = seekToSecs(client, secs)
				time.Sleep(300 * time.Millisecond)
				waitPlaying(client)
				ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
				if perr := client.PauseCtx(ctx, 0); err == nil {
					err = perr
				}
				cancel()
			}
		}
	}
	if err != nil {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"action":   "seek",
		"deviceId": dev.ID,
		"target":   target,
	})
}

// castingStatus answers a status command (castStatusReply).
func (s *server) castingStatus(w http.ResponseWriter, client *av1.AVTransport1, dev *CastingDevice) {
	r, err := s.dlnaStatus(client, dev.ID)
	if err != nil {
		castFail(w, http.StatusBadGateway, codeTVUnreachable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, r)
}

// dlnaStatus is what the TV says it plays (GetPositionInfo, GetTransportInfo)
// with what the engine sent it.
func (s *server) dlnaStatus(client *av1.AVTransport1, deviceID string) (castStatusReply, error) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	trackDuration, trackURI, relTime, err := positionInfo(ctx, client)
	if err != nil {
		return castStatusReply{}, err
	}
	r := castStatusReply{Status: "ok", DeviceID: deviceID, TrackDuration: trackDuration, TrackURI: trackURI, Format: formatOriginal}
	r.State, r.TransportStatus = transportInfo(client) // PLAYING, PAUSED_PLAYBACK, STOPPED, TRANSITIONING, NO_MEDIA_PRESENT; OK, ERROR_OCCURRED
	if last, ok := s.cast.lastLoad(deviceID); ok && last.format != "" {
		r.Format, r.FormatReason, r.Notice = last.format, last.reason, last.notice
		if last.offset > 0 {
			// A converted copy starts the stream at offset: the TV counts from there.
			relTime = secsToHHMMSS(hhmmssToSecs(relTime) + last.offset)
		}
	}
	r.RelTime = relTime
	return r, nil
}

// maxSeekSecs bounds accepted seek targets (100 hours).
const maxSeekSecs = 100 * 3600

// validSeekSecs reports whether secs is finite, non-negative and sane.
func validSeekSecs(secs float64) bool {
	return !math.IsNaN(secs) && !math.IsInf(secs, 0) && secs >= 0 && secs <= maxSeekSecs
}

// secsToHHMMSS converts seconds (float) to "HH:MM:SS" for a UPnP Seek target.
// Non-finite or negative values clamp to 0; huge values clamp to maxSeekSecs.
func secsToHHMMSS(secs float64) string {
	if math.IsNaN(secs) || secs < 0 {
		secs = 0
	} else if secs > maxSeekSecs {
		secs = maxSeekSecs
	}
	total := int(secs)
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
}

// dlnaFeatures is the DLNA fourth field for a streamed file: byte seek
// (OP=01), not converted, streaming transfer mode. Samsung and LG refuse
// or won't seek without it.
const dlnaFeatures = "DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"

// transportState is the renderer's AVTransport state ("" on error).
func transportState(client *av1.AVTransport1) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	state, _, _, err := client.GetTransportInfoCtx(ctx, 0)
	return state, err
}

// transportInfo is the renderer's state and status: a load the TV can't
// play shows as STOPPED with ERROR_OCCURRED (Samsung: ~3 s after Play).
func transportInfo(client *av1.AVTransport1) (state, status string) {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	state, status, _, _ = client.GetTransportInfoCtx(ctx, 0)
	return state, status
}

// stoppedReason is why a Samsung stopped (X_GetStoppedReason, e.g.
// STOPPED_ERROR / ERR_NOT_SUPPORTED_FORMAT); "" from other TVs.
func stoppedReason(client *av1.AVTransport1) string {
	ctx, cancel := context.WithTimeout(context.Background(), soapTimeout)
	defer cancel()
	req := &struct{ InstanceID string }{InstanceID: "0"}
	resp := &struct{ StoppedReason, StoppedReasonData string }{}
	if err := client.SOAPClient.PerformActionCtx(ctx, av1.URN_AVTransport_1, "X_GetStoppedReason", req, resp); err != nil {
		return ""
	}
	return strings.Trim(resp.StoppedReason+" "+resp.StoppedReasonData, " ")
}

// waitPlaying waits up to 2 s for the renderer to report PLAYING.
func waitPlaying(client *av1.AVTransport1) {
	for i := 0; i < 20; i++ {
		if st, _ := transportState(client); st == "PLAYING" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
