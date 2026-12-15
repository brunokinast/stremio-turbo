// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestAPIKey: with the app's key set, only media reads and the UI's files
// are open; the rest needs the key as a header or cookie; /identity proves
// the key without saying it (review M8).
func TestAPIKey(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	s := &server{cfg: types.Config{APIKey: key}}
	ih := "0123456789abcdef0123456789abcdef01234567"
	req := func(method, path string, with func(*http.Request)) *http.Request {
		r := httptest.NewRequest(method, path, nil)
		if with != nil {
			with(r)
		}
		return r
	}
	header := func(r *http.Request) { r.Header.Set(keyHeader, key) }
	cookie := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: keyCookie, Value: key}) }
	wrong := func(r *http.Request) { r.Header.Set(keyHeader, "nope") }
	for _, c := range []struct {
		r    *http.Request
		want bool
	}{
		{req("GET", "/"+ih+"/0", nil), true},
		{req("HEAD", "/hlsv2/x/master.m3u8", nil), true},
		{req("GET", "/subtitles.vtt?from=x", nil), true},
		{req("GET", "/web/index.html", nil), true},
		{req("GET", "/identity?nonce=x", nil), true},
		{req("POST", "/"+ih+"/create", nil), false},
		{req("GET", "/"+ih+"/remove", nil), false},
		{req("GET", "/settings", nil), false},
		{req("POST", "/downloads", nil), false},
		{req("GET", "/state/stream", nil), false},
		{req("GET", "/hlsv2/probe?mediaURL=x", nil), false},
		{req("GET", "/settings", header), true},
		{req("POST", "/downloads", cookie), true},
		{req("GET", "/settings", wrong), false},
	} {
		if got := s.keyed(c.r); got != c.want {
			t.Errorf("%s %s: keyed %v, want %v", c.r.Method, c.r.URL, got, c.want)
		}
	}
	if !(&server{}).keyed(req("POST", "/downloads", nil)) {
		t.Fatal("without a key configured everything is open (development)")
	}

	w := httptest.NewRecorder()
	s.handleIdentity(w, req("GET", "/identity?nonce=abcdefabcdefabcdef", nil))
	var got struct{ Proof string }
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.Proof != identityProof(key, "abcdefabcdefabcdef") || got.Proof == "" || got.Proof == key {
		t.Fatalf("proof %q", got.Proof)
	}
}

// TestIdentityProofVector: the apps compute the same proof (Android's
// EngineContractTest, Windows' identity test use this vector).
func TestIdentityProofVector(t *testing.T) {
	const want = "bcccae8d683c616b121b42a0cf38ff631160560bf2005e5d62a40c0e044e51e3"
	if got := identityProof("0123456789abcdef0123456789abcdef", "abcdefabcdefabcdef"); got != want {
		t.Fatalf("proof %s", got)
	}
}
