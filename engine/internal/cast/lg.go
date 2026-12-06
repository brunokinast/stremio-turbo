package cast

// LG webOS (docs/roadmap/casting.md, method 7): SSAP, the TV's second-screen
// websocket API, opens a URL in the TV's browser, which then plays like the
// TV-browser target. The first time, the TV asks its owner to allow the
// app; the key it gives is kept so it never asks again.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// LGKeys keeps the client key each LG TV gave, by host, in a JSON file.
type LGKeys struct {
	path string
	mu   sync.Mutex
}

// NewLGKeys stores keys at path (the engine's data folder).
func NewLGKeys(path string) *LGKeys { return &LGKeys{path: path} }

func (k *LGKeys) load() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(k.path); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Get returns host's key ("" for none).
func (k *LGKeys) Get(host string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.load()[host]
}

// Set stores host's key.
func (k *LGKeys) Set(host, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	m := k.load()
	m[host] = key
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.MkdirAll(filepath.Dir(k.path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(k.path, b, 0o600)
}

// lgManifest asks for what opening a URL needs.
var lgManifest = map[string]any{
	"manifestVersion": 1,
	"appVersion":      "1.0",
	"permissions":     []string{"LAUNCH", "LAUNCH_WEBAPP", "APP_TO_APP", "CONTROL_INPUT_MEDIA_PLAYBACK", "READ_RUNNING_APPS"},
}

// LGEndpoints are where webOS listens: wss on 3001 (2022+ firmware requires
// it), ws on 3000 (older). Tests replace them.
var LGEndpoints = func(host string) []string {
	return []string{"wss://" + host + ":3001", "ws://" + host + ":3000"}
}

// ErrLGRefused is a TV that said no (or nobody allowed the prompt in time).
var ErrLGRefused = errors.New("the TV didn't allow Stremio Turbo")

// LGOpen opens url in the browser of the LG TV at host, pairing first if the
// TV doesn't know this app yet (the TV shows a prompt: up to a minute).
func LGOpen(ctx context.Context, host, url string, keys *LGKeys) error {
	var conn *websocket.Conn
	var lastErr error
	for _, ep := range LGEndpoints(host) {
		dctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		c, _, err := websocket.Dial(dctx, ep, &websocket.DialOptions{HTTPClient: &http.Client{Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // webOS presents a self-signed certificate
		}}})
		cancel()
		if err == nil {
			conn = c
			break
		}
		lastErr = err
	}
	if conn == nil {
		return fmt.Errorf("no LG TV at %s: %w", host, lastErr)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	conn.SetReadLimit(1 << 20)

	send := func(m map[string]any) error {
		b, _ := json.Marshal(m)
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return conn.Write(wctx, websocket.MessageText, b)
	}
	read := func(timeout time.Duration) (map[string]any, error) {
		rctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		_, b, err := conn.Read(rctx)
		if err != nil {
			return nil, err
		}
		var m map[string]any
		return m, json.Unmarshal(b, &m)
	}

	payload := map[string]any{"forcePairing": false, "pairingType": "PROMPT", "manifest": lgManifest}
	if key := keys.Get(host); key != "" {
		payload["client-key"] = key
	}
	if err := send(map[string]any{"type": "register", "id": "register_0", "payload": payload}); err != nil {
		return err
	}
	for registered := false; !registered; {
		m, err := read(60 * time.Second) // the owner walks to the TV and presses Allow
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLGRefused, err)
		}
		switch m["type"] {
		case "registered":
			p, _ := m["payload"].(map[string]any)
			if key, _ := p["client-key"].(string); key != "" {
				_ = keys.Set(host, key)
			}
			registered = true
		case "error":
			return fmt.Errorf("%w (%v)", ErrLGRefused, m["error"])
		}
	}
	if err := send(map[string]any{"type": "request", "id": "open_1", "uri": "ssap://system.launcher/open", "payload": map[string]any{"target": url}}); err != nil {
		return err
	}
	for {
		m, err := read(10 * time.Second)
		if err != nil {
			return err
		}
		if m["id"] != "open_1" {
			continue
		}
		p, _ := m["payload"].(map[string]any)
		if m["type"] == "error" || p["returnValue"] == false {
			return fmt.Errorf("the TV didn't open the page (%v)", m["error"])
		}
		return nil
	}
}
