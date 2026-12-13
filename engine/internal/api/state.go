package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// The state feed (GET /state, GET /state/stream): the engine's one document
// for clients (types.EngineState), rebuilt while anyone listens and pushed
// as JSON Patch. Each change bumps rev; a client resumes from its last event
// id (bootId:rev) with the patches it missed, or gets a new snapshot when
// they are gone or the engine restarted.
const (
	stateActiveEvery = time.Second     // while anything downloads or plays
	stateIdleEvery   = 5 * time.Second // otherwise
	statePingEvery   = 15 * time.Second
	stateKeepPatches = 64
	stateSubBuffer   = 64
)

type stateFeed struct {
	build func() (types.EngineState, bool) // the document, and whether anything moves

	mu      sync.Mutex
	bootID  string
	rev     uint64
	doc     any // the last document, decoded generically for diffing
	raw     types.EngineState
	builtAt time.Time
	active  bool
	patches []types.StatePatch // the last stateKeepPatches, oldest first
	subs    map[chan []byte]struct{}
	running bool
	kickCh  chan struct{}
}

func newStateFeed(build func() (types.EngineState, bool)) *stateFeed {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &stateFeed{build: build, bootID: hex.EncodeToString(b), subs: map[chan []byte]struct{}{}, kickCh: make(chan struct{}, 1)}
}

// buildState is the server's document.
func (s *server) buildState() (types.EngineState, bool) {
	var st types.EngineState
	active := false
	var records []types.Download
	if dl, ok := s.em.(types.Downloader); ok {
		st.Downloads = map[string]types.Download{}
		fetching := false
		records = dl.Downloads()
		for _, d := range records {
			s.withShowInfo(&d)
			st.Downloads[types.DownloadStateKey(d)] = d
			moving := d.State == types.DownloadDownloading || d.State == types.DownloadQueued
			// Tests are a race's, not downloads: a page's race doesn't keep
			// the device awake.
			fetching = fetching || (moving && d.Kind == types.DownloadKept)
			active = active || moving || d.Streaming
		}
		// A download choosing its source is a download too.
		if fetching || (s.play != nil && s.play.Choosing()) {
			st.KeepAlive = append(st.KeepAlive, "downloads")
		}
		disk := dl.Disk()
		st.Disk = &disk
	}
	if s.cast != nil && s.cfg.EnableDLNA {
		cast, live := s.castState()
		st.Cast = cast
		active = active || live
	}
	if s.cast != nil && s.cast.busy() {
		st.KeepAlive = append(st.KeepAlive, "cast")
		active = true
	}
	if in, ok := s.em.(types.IncomingReporter); ok {
		stats := in.Incoming()
		st.Incoming = &stats
		active = active || stats.ActiveSince != nil
	}
	if s.play != nil {
		st.Playback = s.play.Snapshot()
		st.Seasons = s.play.SeasonsSnapshot()
		st.Jobs = s.play.JobsSnapshot()
		st.Episodes = s.play.EpisodesSnapshot(records)
		active = active || len(st.Playback) > 0 || len(st.Seasons) > 0 || len(st.Jobs) > 0
	}
	return st, active
}

// withShowInfo fills a download's show name, poster and runtime from the
// saved show (the shows store keeps every downloaded show's Cinemeta meta),
// where the client didn't give them.
func (s *server) withShowInfo(d *types.Download) {
	if d.Meta == nil || d.Meta.MetaID == "" || (d.Meta.Name != "" && d.Meta.Poster != "" && d.Meta.Runtime != 0) {
		return
	}
	info, ok := s.shows.Info(d.Meta.MetaID)
	if !ok {
		return
	}
	meta := *d.Meta
	if meta.Name == "" {
		meta.Name = info.Name
	}
	if meta.Poster == "" {
		meta.Poster = info.Poster
	}
	if meta.Runtime == 0 {
		meta.Runtime = info.Runtime
	}
	d.Meta = &meta
}

// refresh rebuilds the document and, when it changed, publishes the patch.
func (f *stateFeed) refresh() {
	st, active := f.build()
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	var doc any
	_ = json.Unmarshal(raw, &doc)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.builtAt, f.active = time.Now(), active
	if f.doc == nil {
		f.doc, f.raw = doc, st
		return
	}
	var ops []types.PatchOp
	diffJSON(f.doc, doc, "", &ops)
	f.doc, f.raw = doc, st
	if len(ops) == 0 {
		return
	}
	f.rev++
	p := types.StatePatch{BootID: f.bootID, Rev: f.rev, Ops: ops}
	f.patches = append(f.patches, p)
	if len(f.patches) > stateKeepPatches {
		f.patches = f.patches[1:]
	}
	ev := sseEvent("patch", f.eventID(f.rev), p)
	for ch := range f.subs {
		select {
		case ch <- ev:
		default: // too far behind: dropped; it reconnects and resumes
			delete(f.subs, ch)
			close(ch)
		}
	}
}

// kick rebuilds soon (a command changed something).
func (f *stateFeed) kick() {
	if f == nil { // a bare server in tests
		return
	}
	select {
	case f.kickCh <- struct{}{}:
	default:
	}
}

// fresh returns the current snapshot, rebuilding it unless built within the
// last fast tick.
func (f *stateFeed) fresh() types.StateSnapshot {
	f.mu.Lock()
	stale := f.doc == nil || time.Since(f.builtAt) >= stateActiveEvery
	f.mu.Unlock()
	if stale {
		f.refresh()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return types.StateSnapshot{BootID: f.bootID, Rev: f.rev, State: f.raw}
}

// run rebuilds every stateActiveEvery while anything moves, stateIdleEvery
// otherwise, and on kicks, until the last listener leaves.
func (f *stateFeed) run() {
	t := time.NewTimer(stateActiveEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
		case <-f.kickCh:
		}
		f.mu.Lock()
		if len(f.subs) == 0 {
			f.running = false
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		f.refresh()
		f.mu.Lock()
		every := stateIdleEvery
		if f.active {
			every = stateActiveEvery
		}
		f.mu.Unlock()
		if !t.Stop() {
			select {
			case <-t.C:
			default:
			}
		}
		t.Reset(every)
	}
}

func (f *stateFeed) eventID(rev uint64) string { return f.bootID + ":" + strconv.FormatUint(rev, 10) }

// subscribe registers a listener and returns the events that bring it up to
// date: the patches after lastID when still kept, else a snapshot.
func (f *stateFeed) subscribe(lastID string) (chan []byte, [][]byte) {
	f.fresh()
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan []byte, stateSubBuffer)
	f.subs[ch] = struct{}{}
	if !f.running {
		f.running = true
		go f.run()
	}
	if boot, revStr, ok := strings.Cut(lastID, ":"); ok && boot == f.bootID {
		if rev, err := strconv.ParseUint(revStr, 10, 64); err == nil && rev <= f.rev {
			var missed [][]byte
			for _, p := range f.patches {
				if p.Rev > rev {
					missed = append(missed, sseEvent("patch", f.eventID(p.Rev), p))
				}
			}
			if rev == f.rev || (len(missed) > 0 && f.patches[len(f.patches)-len(missed)].Rev == rev+1) {
				return ch, missed
			}
		}
	}
	snap := types.StateSnapshot{BootID: f.bootID, Rev: f.rev, State: f.raw}
	return ch, [][]byte{sseEvent("snapshot", f.eventID(f.rev), snap)}
}

func (f *stateFeed) unsubscribe(ch chan []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.subs[ch]; ok {
		delete(f.subs, ch)
		close(ch)
	}
}

func sseEvent(name, id string, v any) []byte {
	data, _ := json.Marshal(v)
	return []byte(fmt.Sprintf("id: %s\nevent: %s\ndata: %s\n\n", id, name, data))
}

// handleState serves GET /state (the snapshot) and GET /state/stream (SSE).
func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	switch strings.Trim(r.URL.Path, "/") {
	case "state":
		writeJSON(w, http.StatusOK, s.feed.fresh())
	case "state/stream":
		s.streamState(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) streamState(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	lastID := r.Header.Get("Last-Event-ID")
	if lastID == "" {
		lastID = r.URL.Query().Get("lastEventId")
	}
	ch, catchUp := s.feed.subscribe(lastID)
	defer s.feed.unsubscribe(ch)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	write := func(b []byte) bool {
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !write([]byte("retry: 1000\n\n")) {
		return
	}
	for _, ev := range catchUp {
		if !write(ev) {
			return
		}
	}
	ping := time.NewTicker(statePingEvery)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok || !write(ev) {
				return
			}
		case <-ping.C:
			if !write([]byte(": ping\n\n")) {
				return
			}
		}
	}
}

// diffJSON appends the JSON Patch operations that turn a into b (both
// decoded generically). Objects are diffed key by key; anything else that
// differs is replaced whole.
func diffJSON(a, b any, path string, ops *[]types.PatchOp) {
	am, aok := a.(map[string]any)
	bm, bok := b.(map[string]any)
	if aok && bok {
		keys := make([]string, 0, len(am)+len(bm))
		for k := range am {
			keys = append(keys, k)
		}
		for k := range bm {
			if _, ok := am[k]; !ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := path + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(k)
			av, inA := am[k]
			bv, inB := bm[k]
			switch {
			case !inB:
				*ops = append(*ops, types.PatchOp{Op: "remove", Path: p})
			case !inA:
				*ops = append(*ops, types.PatchOp{Op: "add", Path: p, Value: mustJSON(bv)})
			default:
				diffJSON(av, bv, p, ops)
			}
		}
		return
	}
	if !reflect.DeepEqual(a, b) {
		*ops = append(*ops, types.PatchOp{Op: "replace", Path: path, Value: mustJSON(b)})
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
