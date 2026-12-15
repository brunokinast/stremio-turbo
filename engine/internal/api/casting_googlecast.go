// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

// Google Cast devices behind core's /casting API (docs/roadmap/casting.md,
// method 4): the same commands and JSON shapes as DLNA, so core and the UI
// treat every TV alike.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast/googlecast"
	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

const googleCastType = "googlecast"

var (
	googleCastMu      sync.Mutex
	googleCastDevices = map[string]googlecast.Device{} // CastingDevice id → device
	// discoverGoogleCast is swapped in tests.
	discoverGoogleCast = func(ctx context.Context) ([]googlecast.Device, error) {
		return googlecast.Discover(ctx, 2*time.Second)
	}
)

// googleCastList runs mDNS discovery and returns the receivers as casting
// devices, remembering them for control.
func googleCastList(ctx context.Context) []CastingDevice {
	found, err := discoverGoogleCast(ctx)
	if err != nil {
		logging.For("casting").Debug("google cast discovery failed", "err", err)
		return nil
	}
	out := make([]CastingDevice, 0, len(found))
	googleCastMu.Lock()
	defer googleCastMu.Unlock()
	for _, d := range found {
		id := googleCastType + ":" + d.ID
		googleCastDevices[id] = d
		out = append(out, CastingDevice{ID: id, Name: d.Name, Kind: googleCastType, Type: "chromecast", Model: d.Model, Location: "googlecast://" + d.Addr()})
	}
	return out
}

// directForCast reports whether a browser or the Default Media Receiver plays
// raw as is, and its content type; anything else (MKV, AVI, TS, HEVC) goes
// through the HLS transcoder. By extension when the URL has one; a torrent
// file's URL (/<infoHash>/<index>) has none, so the gateway probes it.
func (s *server) directForCast(raw string) (bool, string) {
	u, err := url.Parse(raw)
	if err != nil {
		return false, ""
	}
	switch ext := strings.ToLower(path.Ext(u.Path)); ext {
	case ".mp4", ".m4v", ".webm", ".mov":
		return true, didlMime(raw)
	case "":
		if strings.HasPrefix(raw, strings.TrimSuffix(s.cfg.SelfURL, "/")+"/") {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if info, ok := s.cast.gateway.Probe(ctx, u.EscapedPath()); ok && info.PlaysDirect() {
				return true, "video/mp4"
			}
		}
	}
	return false, ""
}

func newHLSID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "cast-" + hex.EncodeToString(b)
}

// googleCastMedia builds what the receiver loads: the source as is, or
// through the engine's HLS transcoder (H.264 + AAC, every Chromecast), and
// WebVTT subtitles; all published on the LAN gateway.
func (s *server) googleCastMedia(dev *CastingDevice, load castLoad, viaHLS bool, contentType string) (googlecast.Media, error) {
	self := strings.TrimSuffix(s.cfg.SelfURL, "/")
	src := load.source
	if viaHLS {
		src = self + "/hlsv2/" + s.castHLS(dev.ID) + "/master.m3u8?mediaURL=" + url.QueryEscape(load.source)
		contentType = "application/x-mpegurl"
	}
	media := googlecast.Media{ContentType: contentType, Title: load.title, Start: load.start}
	var err error
	if media.URL, err = s.cast.publish(dev.ID, src); err != nil {
		return media, err
	}
	if load.subtitles != "" {
		vtt := self + "/subtitles.vtt?from=" + url.QueryEscape(load.subtitles)
		if load.subtitlesDelay != 0 {
			vtt += "&offset=" + strconv.Itoa(load.subtitlesDelay)
		}
		if media.Subtitles, err = s.cast.publish(dev.ID, vtt); err != nil {
			return media, err
		}
	}
	return media, nil
}

// googleCastSession is the device's open session, opened (launching the
// Default Media Receiver) if needed.
func (s *server) googleCastSession(dev *CastingDevice, open bool) (*googlecast.Session, error) {
	s.cast.mu.Lock()
	sess := s.cast.googleCast[dev.ID]
	s.cast.mu.Unlock()
	if sess != nil && sess.Alive() {
		return sess, nil
	}
	if !open {
		return nil, errors.New("not casting to this device")
	}
	googleCastMu.Lock()
	d, ok := googleCastDevices[dev.ID]
	googleCastMu.Unlock()
	if !ok {
		return nil, errors.New("device not found")
	}
	sess, err := googlecast.Open(d) // up to 20 s while the TV starts its player: no lock held
	if err != nil {
		return nil, err
	}
	s.cast.mu.Lock()
	if old := s.cast.googleCast[dev.ID]; old != nil {
		old.Close()
	}
	s.cast.googleCast[dev.ID] = sess
	s.cast.mu.Unlock()
	return sess, nil
}

// googleCastLoad loads load on the device: directly when the receiver can
// play the file, else (or when it refuses it) through the HLS transcoder.
func (s *server) googleCastLoad(dev *CastingDevice, load castLoad) (map[string]any, int) {
	sess, err := s.googleCastSession(dev, true)
	if err != nil {
		return map[string]any{"error": "can't reach the TV: " + err.Error(), "code": codeTVUnreachable}, http.StatusBadGateway
	}
	direct, mime := s.directForCast(load.source)
	viaHLS := !direct
	media, err := s.googleCastMedia(dev, load, viaHLS, mime)
	if err == nil {
		err = sess.Load(media)
		if errors.Is(err, googlecast.ErrLoadFailed) && !viaHLS {
			viaHLS = true
			if media, err = s.googleCastMedia(dev, load, true, ""); err == nil {
				err = sess.Load(media)
			}
		}
	}
	if err != nil {
		return map[string]any{"error": err.Error(), "code": tvErrCode(err)}, http.StatusBadGateway
	}
	load.at = time.Now()
	s.cast.loaded(dev.ID, load)
	resp := map[string]any{"status": "ok", "action": "load+play", "deviceId": dev.ID, "uri": media.URL, "transcoded": viaHLS}
	if load.start > 0 {
		resp["seek"] = secsToHHMMSS(load.start)
	}
	return resp, http.StatusOK
}

// handleGoogleCast runs a /casting/:id/player command on a Cast device.
func (s *server) handleGoogleCast(w http.ResponseWriter, dev *CastingDevice, cmd string, params url.Values) {
	fail := func(err error) {
		castFail(w, http.StatusBadGateway, tvErrCode(err), err.Error())
	}
	ok := func(action string) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": action, "deviceId": dev.ID})
	}
	switch cmd {
	case "load", "seturl":
		load, errMsg := loadFromParams(params)
		if errMsg != "" {
			castFail(w, http.StatusBadRequest, codeBadSource, errMsg)
			return
		}
		resp, status := s.googleCastLoad(dev, load)
		writeJSON(w, status, resp)
		return
	case "subtitles":
		last, next, changed := s.cast.subtitleChange(dev.ID, params)
		if !changed {
			ok("subtitles")
			return
		}
		reported := 0.0
		if sess, err := s.googleCastSession(dev, false); err == nil {
			if st, err := sess.Status(); err == nil {
				reported = st.Time
			}
		}
		next.start = reloadAt(last, reported)
		resp, status := s.googleCastLoad(dev, next)
		if status == http.StatusOK {
			resp["action"] = "subtitles"
		}
		writeJSON(w, status, resp)
		return
	}
	sess, err := s.googleCastSession(dev, false)
	if err != nil {
		if cmd == "status" {
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "deviceId": dev.ID, "state": "STOPPED", "relTime": "00:00:00", "trackDuration": "00:00:00"})
			return
		}
		fail(err)
		return
	}
	switch cmd {
	case "play":
		err = sess.Play()
	case "pause":
		err = sess.Pause()
	case "stop":
		err = sess.Stop()
		s.cast.loaded(dev.ID, castLoad{})
		// Its connection (read and heartbeat loops, the receiver on the TV)
		// ends with the cast, not at the next one (review L5).
		s.cast.mu.Lock()
		if s.cast.googleCast[dev.ID] == sess {
			delete(s.cast.googleCast, dev.ID)
		}
		s.cast.mu.Unlock()
		sess.Close()
	case "seek":
		secs, perr := strconv.ParseFloat(params.Get("time"), 64)
		if perr != nil || !validSeekSecs(secs) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing or invalid time parameter"})
			return
		}
		if err = sess.Seek(secs); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "action": "seek", "deviceId": dev.ID, "target": secsToHHMMSS(secs)})
			return
		}
	case "status":
		st, serr := sess.Status()
		if serr != nil {
			fail(serr)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "deviceId": dev.ID, "state": upnpState(st.State),
			"relTime": secsToHHMMSS(st.Time), "trackDuration": secsToHHMMSS(st.Duration),
		})
		return
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown command " + strconv.Quote(cmd)})
		return
	}
	if err != nil {
		fail(err)
		return
	}
	ok(cmd)
}

// upnpState names a Cast player state the way DLNA does, so the UI reads
// both alike.
func upnpState(cast string) string {
	switch cast {
	case "PLAYING":
		return "PLAYING"
	case "PAUSED":
		return "PAUSED_PLAYBACK"
	case "BUFFERING":
		return "TRANSITIONING"
	}
	return "STOPPED"
}
