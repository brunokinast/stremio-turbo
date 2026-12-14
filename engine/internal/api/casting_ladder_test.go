// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestLadder_FromSinkList(t *testing.T) {
	all := []string{"original", "ts-remux", "ts-h264", "mpeg2-ps"}
	cases := []struct {
		name string
		sink []string
		src  string
		want []string
	}{
		{"unknown sink: everything", nil, "video/x-matroska", all},
		{"Kodi takes anything", []string{"http-get:*:*:*"}, "video/x-matroska", all},
		{"takes MKV and TS", []string{"http-get:*:video/x-matroska:*", "http-get:*:video/mpeg:DLNA.ORG_PN=AVC_TS_HD_50_AC3"}, "video/x-matroska", all},
		{"TS only (older Samsung/LG)", []string{"http-get:*:video/mp4:*", "http-get:*:video/vnd.dlna.mpeg-tts:*"}, "video/x-matroska", all[1:]},
		{"MP4 only: still try the original", []string{"http-get:*:video/mp4:*"}, "video/x-matroska", all[:1]},
	}
	for _, c := range cases {
		if got := ladder(c.sink, c.src, all[1:]); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if got := ladder(nil, "video/x-matroska", nil); !reflect.DeepEqual(got, all[:1]) {
		t.Errorf("no ffmpeg: %v", got)
	}
}

// A TV that refuses the original gets the next format, a converted copy
// that starts at the resume point (no seek after) and reports time from it.
func TestDLNALoad_StepsDownTheLadder(t *testing.T) {
	rec := &soapRecorder{fail: map[string]int{"SetAVTransportURI": 1}, reply: map[string]string{
		"GetPositionInfo": "<Track>1</Track><TrackDuration>00:14:48</TrackDuration><TrackMetaData></TrackMetaData><TrackURI></TrackURI><RelTime>00:00:05</RelTime><AbsTime></AbsTime><RelCount>0</RelCount><AbsCount>0</AbsCount>",
	}}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-ladder", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)
	s := newCastingTestServer(t)
	s.cast.gateway.UseFFmpeg("ffmpeg-fake", "libx264")
	ih := "0123456789abcdef0123456789abcdef01234567"
	req := newCastingPlayerRequest(dev.ID, `{"source":"http://127.0.0.1:11470/`+ih+`/0","time":600000}`)
	w := httptest.NewRecorder()
	s.handlePlayerControl(w, req, castingSeg(req))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"format":"ts-remux"`) || !strings.Contains(w.Body.String(), `"stepped":true`) {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	rec.mu.Lock()
	body := rec.body["SetAVTransportURI"]
	seeks := strings.Count(strings.Join(rec.calls, ","), "Seek")
	rec.mu.Unlock()
	if !strings.Contains(body, "/tx/ts-remux/"+ih+"/0?t=600.0") || !strings.Contains(body, "video/mpeg") || seeks != 0 {
		t.Fatalf("variant load: seeks %d, body %s", seeks, body)
	}
	req = httptest.NewRequest(http.MethodGet, "/casting/"+dev.ID+"/player/status", nil)
	w = httptest.NewRecorder()
	s.handlePlayerControl(w, req, castingSeg(req))
	if !strings.Contains(w.Body.String(), `"relTime":"00:10:05"`) {
		t.Fatalf("status: %s", w.Body.String())
	}
	// A seek on a converted copy reloads it at the new time.
	req = newCastingPlayerRequest(dev.ID+"/seek", `{"time":"120"}`)
	req.URL.Path = "/casting/" + dev.ID + "/player/seek"
	req.URL.RawQuery = "time=120"
	w = httptest.NewRecorder()
	s.handlePlayerControl(w, req, castingSeg(req))
	rec.mu.Lock()
	body = rec.body["SetAVTransportURI"]
	rec.mu.Unlock()
	if w.Code != http.StatusOK || !strings.Contains(body, "?t=120.0") {
		t.Fatalf("seek: %d %s / %s", w.Code, w.Body.String(), body)
	}
	// "Try another way" goes one rung further down.
	w = httptest.NewRecorder()
	s.handleCast(w, httptest.NewRequest(http.MethodPost, "/cast/retry?device="+dev.ID, nil), []string{"cast", "retry"})
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"format":"ts-h264"`) {
		t.Fatalf("retry: %d %s", w.Code, w.Body.String())
	}
}

// The ladder is followed by format name: when the H.264 check finishes after
// a cast stepped down (the list grows), a seek keeps the format it plays.
func TestDLNALoad_FormatSurvivesTheLadderGrowing(t *testing.T) {
	rec := &soapRecorder{fail: map[string]int{"SetAVTransportURI": 1}, reply: map[string]string{
		"GetPositionInfo": "<Track>1</Track><TrackDuration>00:14:48</TrackDuration><TrackMetaData></TrackMetaData><TrackURI></TrackURI><RelTime>00:00:05</RelTime><AbsTime></AbsTime><RelCount>0</RelCount><AbsCount>0</AbsCount>",
	}}
	client, closeSrv := newFakeAVTransport(t, rec)
	defer closeSrv()
	dev := CastingDevice{ID: "dev-grow", Name: "TV", Kind: "dlna", Type: "tv"}
	seedCastingDevice(dev, client)
	s := newCastingTestServer(t)
	s.cast.gateway.UseFFmpeg("ffmpeg-fake", "") // the H.264 check is still running
	ih := "0123456789abcdef0123456789abcdef01234567"
	req := newCastingPlayerRequest(dev.ID, `{"source":"http://127.0.0.1:11470/`+ih+`/0","time":0}`)
	s.handlePlayerControl(httptest.NewRecorder(), req, castingSeg(req))
	w := httptest.NewRecorder()
	s.handleCast(w, httptest.NewRequest(http.MethodPost, "/cast/retry?device="+dev.ID, nil), []string{"cast", "retry"})
	if !strings.Contains(w.Body.String(), `"format":"mpeg2-ps"`) {
		t.Fatalf("retry: %d %s", w.Code, w.Body.String())
	}
	s.cast.gateway.UseFFmpeg("ffmpeg-fake", "libx264") // ts-h264 joins the ladder
	req = newCastingPlayerRequest(dev.ID+"/seek", `{"time":"120"}`)
	req.URL.Path = "/casting/" + dev.ID + "/player/seek"
	req.URL.RawQuery = "time=120"
	s.handlePlayerControl(httptest.NewRecorder(), req, castingSeg(req))
	rec.mu.Lock()
	body := rec.body["SetAVTransportURI"]
	rec.mu.Unlock()
	if !strings.Contains(body, "/tx/mpeg2-ps/") {
		t.Fatalf("seek switched format: %s", body)
	}
}

// A Samsung lists MKV as video/x-mkv only: the original still comes first
// (it plays; the converted copy was what failed, 2026-12-13).
func TestLadder_SamsungMKVName(t *testing.T) {
	sink := []string{"http-get:*:video/mpeg:*", "http-get:*:video/x-mkv:*", "http-get:*:video/mp4:*"}
	got := ladder(sink, "video/x-matroska", []string{"ts-remux"})
	if len(got) == 0 || got[0] != formatOriginal {
		t.Fatalf("ladder = %v, want the original first", got)
	}
}
