package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

func TestDiffJSON(t *testing.T) {
	dec := func(s string) any {
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	var ops []types.PatchOp
	diffJSON(dec(`{"a":{"x":1,"y":[1]},"b/c":true,"gone":0}`), dec(`{"a":{"x":2,"y":[1],"z":null},"b/c":false}`), "", &ops)
	got, _ := json.Marshal(ops)
	want := `[{"op":"replace","path":"/a/x","value":2},{"op":"add","path":"/a/z","value":null},{"op":"replace","path":"/b~1c","value":false},{"op":"remove","path":"/gone"}]`
	if string(got) != want {
		t.Fatalf("ops = %s\nwant %s", got, want)
	}
}

// fakeState is a document a test changes between rebuilds.
type fakeState struct {
	mu   sync.Mutex
	disk types.DiskInfo
}

func (f *fakeState) build() (types.EngineState, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.disk
	return types.EngineState{Disk: &d}, false
}

func (f *fakeState) setFree(n int64) {
	f.mu.Lock()
	f.disk.Free = n
	f.mu.Unlock()
}

type sseEv struct{ id, name, data string }

func readEvents(t *testing.T, sc *bufio.Scanner, n int) []sseEv {
	t.Helper()
	var out []sseEv
	var cur sseEv
	for len(out) < n && sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if cur.name != "" {
				out = append(out, cur)
			}
			cur = sseEv{}
		case strings.HasPrefix(line, "id: "):
			cur.id = line[4:]
		case strings.HasPrefix(line, "event: "):
			cur.name = line[7:]
		case strings.HasPrefix(line, "data: "):
			cur.data = line[6:]
		}
	}
	if len(out) < n {
		t.Fatalf("got %d events, want %d (%v)", len(out), n, sc.Err())
	}
	return out
}

// A client gets a snapshot, then each change as a patch; reconnecting with
// its last id resumes with the patches it missed, and an unknown boot gets a
// snapshot.
func TestStateStream(t *testing.T) {
	fs := &fakeState{disk: types.DiskInfo{Free: 1}}
	s := &server{}
	s.feed = newStateFeed(fs.build)
	srv := httptest.NewServer(http.HandlerFunc(s.handleState))
	defer srv.Close()

	open := func(lastID string) (*http.Response, *bufio.Scanner) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/state/stream", nil)
		if lastID != "" {
			req.Header.Set("Last-Event-ID", lastID)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
			t.Fatalf("content type %q", ct)
		}
		return resp, bufio.NewScanner(resp.Body)
	}

	resp, sc := open("")
	snap := readEvents(t, sc, 1)[0]
	if snap.name != "snapshot" || !strings.Contains(snap.data, `"free":1`) {
		t.Fatalf("first event = %+v", snap)
	}
	fs.setFree(2)
	s.feed.kick()
	p := readEvents(t, sc, 1)[0]
	if p.name != "patch" || !strings.Contains(p.data, `{"op":"replace","path":"/disk/free","value":2}`) {
		t.Fatalf("patch = %+v", p)
	}
	_ = resp.Body.Close()

	// Missed one change while away: resumed with just that patch.
	fs.setFree(3)
	s.feed.refresh()
	resp, sc = open(p.id)
	if ev := readEvents(t, sc, 1)[0]; ev.name != "patch" || !strings.Contains(ev.data, `"value":3`) {
		t.Fatalf("resumed with %+v", ev)
	}
	_ = resp.Body.Close()

	resp, sc = open("someotherboot:5")
	if ev := readEvents(t, sc, 1)[0]; ev.name != "snapshot" || !strings.Contains(ev.data, `"free":3`) {
		t.Fatalf("new boot got %+v", ev)
	}
	_ = resp.Body.Close()

	rec := httptest.NewRecorder()
	s.handleState(rec, httptest.NewRequest(http.MethodGet, "/state", nil))
	var got types.StateSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Rev != 2 || got.State.Disk.Free != 3 {
		t.Fatalf("GET /state = %s (%v)", rec.Body, err)
	}
	// The feed stops rebuilding once nobody listens.
	deadline := time.Now().Add(3 * stateIdleEvery)
	for {
		s.feed.mu.Lock()
		running := s.feed.running
		s.feed.mu.Unlock()
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("feed still running with no listener")
		}
		s.feed.kick()
		time.Sleep(20 * time.Millisecond)
	}
}
