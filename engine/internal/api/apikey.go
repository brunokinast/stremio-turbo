// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

// The app's key (Config.APIKey; review M8 / apps H3). On a phone every app
// shares 127.0.0.1, and on a PC every session does: without it any of them
// could drive the engine (add or delete downloads, cast, change settings).
// The app passes the key in the engine's environment and sends it with
// every request: the WebView as a cookie the app sets (Android) or a header
// the app adds (Windows), its own calls as the header. Media reads (GET and
// HEAD of a torrent's file, HLS, subtitles; mpv and TVs through the LAN
// gateway load those) and the UI's files stay open.
//
// Before trusting whatever answers on the port, the app asks it to prove it
// knows the key without sending it: GET /identity?nonce=<n> answers
// HMAC-SHA256(key, nonce) (another program on the port can't), and only then
// loads the UI (whose storage holds the Stremio login) or sends the key.

const (
	keyHeader = "X-Turbo-Key"
	keyCookie = "turbo_key"
)

// keyed reports whether r may reach its route: no key is configured, the
// route is open, or r carries the key.
func (s *server) keyed(r *http.Request) bool {
	key := s.cfg.APIKey
	if key == "" || openRoute(r) {
		return true
	}
	got := r.Header.Get(keyHeader)
	if got == "" {
		if c, err := r.Cookie(keyCookie); err == nil {
			got = c.Value
		}
	}
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(key)) == 1
}

// openRoute: what anyone on the device may read without the key: media
// (GET/HEAD; never a torrent's create or remove), subtitles, the UI's files
// and the identity proof.
func openRoute(r *http.Request) bool {
	read := r.Method == http.MethodGet || r.Method == http.MethodHead
	if !read {
		return false
	}
	first, _, _ := strings.Cut(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case mediaRoute(r) && !strings.HasPrefix(r.URL.Path, "/hlsv2/probe"):
		return true
	case strings.HasPrefix(first, "subtitles."), first == "web", first == "identity", first == "favicon.ico":
		return true
	}
	return false
}

// identityProof is HMAC-SHA256(key, nonce), hex.
func identityProof(key, nonce string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(nonce))
	return hex.EncodeToString(m.Sum(nil))
}

// handleIdentity answers GET /identity?nonce=<n>: the proof this engine
// holds the app's key ("" without one), never the key itself.
func (s *server) handleIdentity(w http.ResponseWriter, r *http.Request) {
	nonce := r.URL.Query().Get("nonce")
	if len(nonce) < 16 || len(nonce) > 128 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nonce: 16 to 128 characters"})
		return
	}
	proof := ""
	if s.cfg.APIKey != "" {
		proof = identityProof(s.cfg.APIKey, nonce)
	}
	writeJSON(w, http.StatusOK, map[string]any{"proof": proof})
}
