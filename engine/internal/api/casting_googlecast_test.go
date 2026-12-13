// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/cast/googlecast"
)

// A Cast device behind core's /casting API: an MKV goes through the HLS
// transcoder on the LAN gateway, an MP4 goes direct and falls back to HLS
// when refused, status reads like DLNA's, a subtitle change reloads with a
// WebVTT track.
func TestGoogleCast_ThroughCastingAPI(t *testing.T) {
	fake, err := googlecast.StartFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Close()
	dev := CastingDevice{ID: googleCastType + ":fake", Name: "Living room", Kind: googleCastType, Type: "chromecast"}
	googleCastMu.Lock()
	googleCastDevices[dev.ID] = fake.Device()
	googleCastMu.Unlock()
	devicesMu.Lock()
	deviceCache = []CastingDevice{dev}
	deviceClients = nil
	deviceCachAt = time.Now()
	devicesMu.Unlock()

	s := newCastingTestServer(t)
	s.cfg.SelfURL = "http://127.0.0.1:11470"
	ih := "0123456789abcdef0123456789abcdef01234567"
	do := func(path, body string) map[string]any {
		t.Helper()
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(http.MethodGet, "/casting/"+dev.ID+"/player"+path, nil)
		} else {
			req = newCastingPlayerRequest(dev.ID, body)
		}
		w := httptest.NewRecorder()
		s.handlePlayerControl(w, req, castingSeg(req))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", path, body, w.Code, w.Body.String())
		}
		return out
	}
	lastLoad := func() map[string]any {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		for i := len(fake.Got) - 1; i >= 0; i-- {
			if fake.Got[i]["type"] == "LOAD" {
				return fake.Got[i]
			}
		}
		return nil
	}
	base := func() string { return s.cast.gateway.Base() }

	out := do("", `{"source":"http://127.0.0.1:11470/`+ih+`/0","time":60000}`)
	media := lastLoad()["media"].(map[string]any)
	if out["transcoded"] != true || media["contentType"] != "application/x-mpegurl" ||
		!strings.HasPrefix(media["contentId"].(string), base()+"/c/") || !strings.Contains(media["contentId"].(string), "/hlsv2/cast-") ||
		lastLoad()["currentTime"] != 60.0 {
		t.Fatalf("MKV load: %v / %v", out, lastLoad())
	}

	fake.Mu.Lock()
	fake.FailLoads = 1
	fake.Mu.Unlock()
	out = do("", `{"source":"http://127.0.0.1:11470/`+ih+`/0/movie.mp4","time":0}`)
	if out["transcoded"] != true || lastLoad()["media"].(map[string]any)["contentType"] != "application/x-mpegurl" {
		t.Fatalf("refused MP4 didn't fall back to HLS: %v", out)
	}

	if st := do("/status", ""); st["state"] != "PLAYING" || st["trackDuration"] != "00:14:48" {
		t.Fatalf("status %v", st)
	}
	do("/pause", "")
	if st := do("/status", ""); st["state"] != "PAUSED_PLAYBACK" {
		t.Fatalf("paused status %v", st)
	}
	do("/seek?time=300", "")
	if st := do("/status", ""); st["relTime"] != "00:05:00" {
		t.Fatalf("seek status %v", st)
	}

	do("", `{"subtitlesSrc":"https://subs.example/en.srt","subtitlesDelay":0}`)
	tracks, _ := lastLoad()["media"].(map[string]any)["tracks"].([]any)
	if len(tracks) != 1 || !strings.HasPrefix(tracks[0].(map[string]any)["trackContentId"].(string), base()+"/c/") ||
		!strings.Contains(tracks[0].(map[string]any)["trackContentId"].(string), "subtitles.vtt") {
		t.Fatalf("subtitle reload: %v", lastLoad())
	}
	do("/stop", "")
}
