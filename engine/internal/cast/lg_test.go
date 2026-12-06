package cast

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeLG is a webOS TV's SSAP endpoint: it asks for pairing unless given
// its key, then opens URLs.
type fakeLG struct {
	mu      sync.Mutex
	prompts int
	opened  []string
	key     string
}

func (f *fakeLG) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		ctx := context.Background()
		write := func(m map[string]any) {
			b, _ := json.Marshal(m)
			_ = c.Write(ctx, websocket.MessageText, b)
		}
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			p, _ := m["payload"].(map[string]any)
			switch m["type"] {
			case "register":
				if p["manifest"] == nil {
					t.Error("register without a manifest")
				}
				f.mu.Lock()
				if p["client-key"] != f.key {
					f.prompts++ // the TV shows "Allow?"; the owner says yes
					write(map[string]any{"type": "response", "id": m["id"], "payload": map[string]any{"pairingType": "PROMPT", "returnValue": true}})
				}
				f.mu.Unlock()
				write(map[string]any{"type": "registered", "id": m["id"], "payload": map[string]any{"client-key": f.key}})
			case "request":
				if m["uri"] == "ssap://system.launcher/open" {
					f.mu.Lock()
					f.opened = append(f.opened, p["target"].(string))
					f.mu.Unlock()
					write(map[string]any{"type": "response", "id": m["id"], "payload": map[string]any{"returnValue": true, "id": "com.webos.app.browser"}})
				}
			}
		}
	}
}

func TestLGOpenPairsOnceThenOpens(t *testing.T) {
	tv := &fakeLG{key: "abc123"}
	srv := httptest.NewServer(tv.handler(t))
	defer srv.Close()
	saved := LGEndpoints
	LGEndpoints = func(string) []string { return []string{"ws://127.0.0.1:1", strings.Replace(srv.URL, "http", "ws", 1)} }
	defer func() { LGEndpoints = saved }()
	keys := NewLGKeys(filepath.Join(t.TempDir(), "lg-keys.json"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		if err := LGOpen(ctx, "10.0.0.5", "http://192.168.0.2:11471/", keys); err != nil {
			t.Fatal(err)
		}
	}
	tv.mu.Lock()
	defer tv.mu.Unlock()
	if tv.prompts != 1 || len(tv.opened) != 2 || tv.opened[0] != "http://192.168.0.2:11471/" || keys.Get("10.0.0.5") != "abc123" {
		t.Fatalf("prompts %d, opened %v, key %q", tv.prompts, tv.opened, keys.Get("10.0.0.5"))
	}
}

func TestLGOpenNoTV(t *testing.T) {
	saved := LGEndpoints
	LGEndpoints = func(string) []string { return []string{"ws://127.0.0.1:1"} }
	defer func() { LGEndpoints = saved }()
	if err := LGOpen(context.Background(), "10.0.0.5", "http://x/", NewLGKeys(filepath.Join(t.TempDir(), "k.json"))); err == nil {
		t.Fatal("opened on no TV")
	}
}
