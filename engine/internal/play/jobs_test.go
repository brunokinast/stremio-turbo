package play

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// jobHost: records by infoHash:fileIdx; each torrent downloads at its speed
// from its first record. Logs every change as "op ih:idx kind".
type jobHost struct {
	mu      sync.Mutex
	clock   *syncClock
	speeds  map[string]float64
	seeders map[string]int
	since   map[string]time.Time
	records map[string]types.Download
	log     []string
	// Torrents whose bytes can't be read (they never get a rate).
	unread map[string]bool
	// Keep's error, when set.
	keepErr error
}

func newJobHost(speeds map[string]float64, seeders map[string]int, records ...types.Download) *jobHost {
	h := &jobHost{clock: &syncClock{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}, speeds: speeds, seeders: seeders,
		since: map[string]time.Time{}, records: map[string]types.Download{}}
	for _, d := range records {
		h.records[fileRef{d.InfoHash, d.FileIdx}.key()] = d
		h.since[d.InfoHash] = h.clock.Now()
	}
	return h
}

func (h *jobHost) add(ih string, idx int, kind types.DownloadKind, meta *types.DownloadMeta, size *float64) {
	k := fileRef{ih, idx}.key()
	old, ok := h.records[k]
	op := "add"
	if ok {
		op = "renew"
		if old.Kind == types.DownloadKept {
			kind = types.DownloadKept
		}
	}
	h.log = append(h.log, fmt.Sprintf("%s %s %s", op, k, kind))
	// the torrent's own size: the add-on's figure when it told one
	n := int64(10e9)
	if size != nil {
		n = int64(*size)
	}
	h.records[k] = types.Download{InfoHash: ih, FileIdx: idx, Kind: kind, Meta: meta, Size: n}
	if _, ok := h.since[ih]; !ok {
		h.since[ih] = h.clock.Now()
	}
}

func (h *jobHost) Test(s *RankedSource, _ float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.records[fileRef{s.InfoHash, *s.FileIdx}.key()]; ok {
		return // a test of an existing record changes nothing
	}
	h.add(s.InfoHash, *s.FileIdx, types.DownloadTemporary, nil, s.Size)
}

func (h *jobHost) Drop(s *RankedSource) {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := fileRef{s.InfoHash, *s.FileIdx}.key()
	if d, ok := h.records[k]; ok && d.Kind == types.DownloadTemporary {
		h.log = append(h.log, "delete "+k)
		delete(h.records, k)
		h.unloadIfUnused(s.InfoHash)
	}
}

// unloadIfUnused drops a torrent no record uses, as the engine does
// (deleteDownload): its bytes so far are gone with it.
func (h *jobHost) unloadIfUnused(ih string) {
	for _, d := range h.records {
		if d.InfoHash == ih {
			return
		}
	}
	delete(h.since, ih)
}

func (h *jobHost) Downloaded(ih string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	since, ok := h.since[ih]
	if !ok || h.unread[ih] {
		return 0, false
	}
	return int64(h.speeds[ih] * h.clock.Now().Sub(since).Seconds()), true
}

func (h *jobHost) Completed(string, int) float64 { return 0 }
func (h *jobHost) Kept(ih string, idx int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.records[fileRef{ih, idx}.key()].Kind == types.DownloadKept
}

func (h *jobHost) Records() []types.Download {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]types.Download, 0, len(h.records))
	for _, d := range h.records {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InfoHash < out[j].InfoHash })
	return out
}

func (h *jobHost) Scrape(_ context.Context, reqs []types.ScrapeRequest, on func(types.ScrapeUpdate)) {
	for _, r := range reqs {
		on(types.ScrapeUpdate{ScrapeResult: types.ScrapeResult{InfoHash: r.InfoHash, Seeders: h.seeders[r.InfoHash], Trackers: 1}, Source: "tracker"})
	}
}

func (h *jobHost) Keep(s *RankedSource, meta types.DownloadMeta, origin string, order int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.keepErr != nil {
		return h.keepErr
	}
	h.add(s.InfoHash, *s.FileIdx, types.DownloadKept, &meta, s.Size)
	h.log[len(h.log)-1] += fmt.Sprintf(" %s %d", origin, order)
	return nil
}

func (h *jobHost) Release(ih string, idx int, _ []string, _ bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := fileRef{ih, idx}.key()
	h.log = append(h.log, "delete "+k)
	delete(h.records, k)
}

func (h *jobHost) Patch(string, int, types.DownloadPatch) error { return nil }

// addonOf serves streams by video id: "ih:idx:seeders:GB:label" each.
func addonOf(streams map[string][]string) *Addons {
	a := NewAddons(func(_ context.Context, u string) ([]byte, error) {
		id := u[strings.LastIndex(u, "/")+1:]
		id = strings.ReplaceAll(strings.TrimSuffix(id, ".json"), "%3A", ":")
		var out []map[string]any
		for _, s := range streams[id] {
			var ih, label string
			var idx, seeders int
			var gbs float64
			_, _ = fmt.Sscanf(strings.ReplaceAll(s, ":", " "), "%s %d %d %g %s", &ih, &idx, &seeders, &gbs, &label)
			out = append(out, map[string]any{"name": "T\n" + label, "infoHash": ih, "fileIdx": idx,
				"title": fmt.Sprintf("Release %s\n👤 %d 💾 %g GB", ih, seeders, gbs), "sources": []string{"udp://t"}})
		}
		return json.Marshal(map[string]any{"streams": out})
	})
	a.Set([]types.Addon{{TransportURL: "http://addon/manifest.json", Manifest: types.AddonManifest{Name: "T", Types: []string{"series"},
		IDPrefixes: []string{"tt"}, Resources: []types.AddonResource{{Name: "stream"}}}}})
	return a
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func jobOutcome(t *testing.T, s *Service, id string) string {
	t.Helper()
	var v types.DownloadJob
	waitUntil(t, "job "+id, func() bool {
		var ok bool
		v, ok = s.JobsSnapshot()[id]
		return ok && v.State == types.JobDone
	})
	parts := []string{fmt.Sprintf("%s %s %.0f", v.Kind, v.Quality, v.Bytes)}
	for _, e := range v.Videos {
		w := "-"
		if e.Winner != nil {
			w = e.Winner.InfoHash
		}
		parts = append(parts, fmt.Sprintf("%s %s %s", e.VideoID, e.State, w))
	}
	return strings.Join(parts, "; ")
}

func newJobService(h *jobHost, a *Addons) *Service {
	s := NewService(h, Options{Addons: a})
	s.clock = h.clock
	return s
}

func page(s *Service, id, videoID string, episode int, streams []string) {
	a := addonOf(map[string][]string{videoID: streams})
	groups := a.Streams(context.Background(), "series", videoID)
	// Core's player links name the video (a page keeps only its own).
	for g := range groups {
		for i := range groups[g].Streams {
			groups[g].Streams[i].DeepLinks = &types.DeepLinks{Player: "#/player/x/" + jsEncodeURIComponent(videoID)}
		}
	}
	s.Update(id, types.PlayRequest{MetaID: "tt1", VideoID: videoID, Groups: groups,
		Meta: &types.DownloadMeta{MetaID: "tt1", VideoID: videoID, Type: "series", Name: "Show", Season: 1, Episode: episode}})
}

// The download flows of flow-downloads.json (ui/tests/smartPlay/flows.test.js),
// replayed through the engine's jobs.
func TestJobsMatchDownloadFlows(t *testing.T) {
	const mb = 1e6
	check := func(name, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n got  %s\n want %s", name, got, want)
		}
	}
	// The host's calls, read under its lock; a job's last calls (a retry
	// deleting what it replaced) may follow its outcome by a moment.
	checkCalls := func(h *jobHost, want string) {
		t.Helper()
		got := ""
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			h.mu.Lock()
			got = strings.Join(h.log, ", ")
			h.mu.Unlock()
			if got == want {
				return
			}
		}
		t.Errorf("calls:\n got  %s\n want %s", got, want)
	}

	t.Run("season race, pack tested once", func(t *testing.T) {
		h := newJobHost(map[string]float64{"pack": 6 * mb, "e1": 9 * mb, "e2": 1 * mb}, map[string]int{"pack": 50, "e1": 10, "e2": 10})
		s := newJobService(h, addonOf(map[string][]string{
			"tt1:1:1": {"pack:1:50:2:1080p", "e1:0:10:2:1080p"},
			"tt1:1:2": {"pack:2:50:2:1080p", "e2:0:10:2:1080p"},
			"tt1:1:3": {"pack:3:50:2:1080p"},
		}))
		defer s.Close()
		s.UpdateSeason("c1", types.SeasonRequest{Show: types.JobShow{MetaID: "tt1", Type: "series", Name: "Show"}, Season: 1,
			Videos: []types.JobVideo{{ID: "tt1:1:1", Season: 1, Episode: 1}, {ID: "tt1:1:2", Season: 1, Episode: 2}, {ID: "tt1:1:3", Season: 1, Episode: 3}, {ID: "tt1:1:4", Season: 1, Episode: 4, Unaired: true}}})
		var view types.SeasonView
		waitUntil(t, "the chooser", func() bool {
			view = s.SeasonsSnapshot()["c1"]
			return view.Loaded == 3 && view.Settled
		})
		if len(view.Rows) != 1 || view.Rows[0].Key != "1080p" || len(view.Rows[0].Episodes) != 3 || view.Rows[0].Bytes != 6e9 || view.Skipped.Unaired != 1 {
			t.Fatalf("rows %+v skipped %+v", view.Rows, view.Skipped)
		}
		if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindSeason, Season: "c1", Tier: "1080p"}); err != nil {
			t.Fatal(err)
		}
		check("outcome", jobOutcome(t, s, "j1"), "season 1080p 6000000000; tt1:1:1 queued e1; tt1:1:2 queued pack; tt1:1:3 queued pack")
		checkCalls(h, "add pack:1 temporary, add e1:0 temporary, add e2:0 temporary, renew e1:0 kept manual 1001, add pack:2 kept manual 1002, add pack:3 kept manual 1003, delete pack:1, delete e2:0")
	})

	// Divergence from the TS flow (finding 48): a source already kept is
	// measured too (it was skipped, so a slower second copy got kept).
	t.Run("episode race with a kept source", func(t *testing.T) {
		h := newJobHost(map[string]float64{"k": 3 * mb, "t": 1 * mb}, map[string]int{"k": 20, "t": 20},
			types.Download{InfoHash: "k", FileIdx: 0, Kind: types.DownloadKept})
		s := newJobService(h, nil)
		defer s.Close()
		page(s, "p1", "tt1:1:4", 4, []string{"k:0:20:10:4k", "t:0:20:10:4k"})
		if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: "4k"}); err != nil {
			t.Fatal(err)
		}
		check("outcome", jobOutcome(t, s, "j1"), "video 4k 10000000000; tt1:1:4 queued k")
		checkCalls(h, "add t:0 temporary, delete t:0, renew k:0 kept manual 1004")
	})

	t.Run("nothing measured keeps the best seeded", func(t *testing.T) {
		h := newJobHost(map[string]float64{}, map[string]int{"x": 5, "y": 50})
		s := newJobService(h, nil)
		defer s.Close()
		page(s, "p1", "tt1:1:5", 5, []string{"x:0:5:10:4k", "y:0:50:10:4k"})
		waitUntil(t, "live seeders", func() bool { return s.Snapshot()["p1"].Settled })
		if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: "4k"}); err != nil {
			t.Fatal(err)
		}
		check("outcome", jobOutcome(t, s, "j1"), "video 4k 10000000000; tt1:1:5 queued y")
		checkCalls(h, "add y:0 temporary, add x:0 temporary, delete x:0, renew y:0 kept manual 1005")
	})

	t.Run("keep a chosen source", func(t *testing.T) {
		h := newJobHost(map[string]float64{}, map[string]int{"m": 20})
		s := newJobService(h, nil)
		defer s.Close()
		page(s, "p1", "tt1:1:6", 6, []string{"m:0:20:10:4k"})
		if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindKeep, Page: "p1", Tier: "4k", File: &types.FileRef{InfoHash: "m", FileIdx: 0}}); err != nil {
			t.Fatal(err)
		}
		check("outcome", jobOutcome(t, s, "j1"), "keep 4k 10000000000; tt1:1:6 queued m")
		checkCalls(h, "add m:0 kept manual 1006")
	})

	t.Run("retry elsewhere", func(t *testing.T) {
		stalled := types.Download{InfoHash: "stalled", FileIdx: 0, Kind: types.DownloadKept, Size: 10e9, BytesCompleted: 1e9,
			Meta: &types.DownloadMeta{MetaID: "tt1", VideoID: "tt1:1:7", Type: "series", Name: "Show", Season: 1, Episode: 7}}
		h := newJobHost(map[string]float64{"s2": 8 * mb, "s3": 2 * mb}, map[string]int{}, stalled)
		s := newJobService(h, addonOf(map[string][]string{"tt1:1:7": {"stalled:0:90:10:4k", "s2:0:30:10:4k", "s3:0:60:10:4k", "s4:0:99:3:1080p"}}))
		defer s.Close()
		if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindRetry, File: &types.FileRef{InfoHash: "stalled", FileIdx: 0}}); err != nil {
			t.Fatal(err)
		}
		check("outcome", jobOutcome(t, s, "j1"), "retry 4k 10000000000; tt1:1:7 queued s2")
		checkCalls(h, "add s3:0 temporary, add s2:0 temporary, renew s2:0 kept manual 1007, delete s3:0, delete stalled:0")
	})
}

// A page's race and a download job test the same sources: the page ending
// must not delete a test the job still measures (finding 55: S6E6's first
// download lost its tests when its page closed, measured nothing and failed).
func TestPageEndKeepsTestsAJobUses(t *testing.T) {
	const mb = 1e6
	h := newJobHost(map[string]float64{"a": 5 * mb, "b": 5 * mb}, map[string]int{"a": 50, "b": 40})
	h.unread = map[string]bool{"b": true} // the job keeps measuring its full step
	s := newJobService(h, nil)
	s.debounce = time.Millisecond
	defer s.Close()
	groups := addonOf(map[string][]string{"tt1:1:6": {"a:0:50:10:4k", "b:0:40:10:4k"}}).Streams(context.Background(), "series", "tt1:1:6")
	for g := range groups {
		for i := range groups[g].Streams {
			groups[g].Streams[i].DeepLinks = &types.DeepLinks{Player: "#/player/x/" + jsEncodeURIComponent("tt1:1:6")}
		}
	}
	hour := 3600.0
	s.Update("p1", types.PlayRequest{MetaID: "tt1", VideoID: "tt1:1:6", Groups: groups,
		Runtime: &hour, Quality: "4k", Background: true,
		Meta: &types.DownloadMeta{MetaID: "tt1", VideoID: "tt1:1:6", Type: "series", Name: "Show", Season: 1, Episode: 6}})
	waitUntil(t, "the page's test of a", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return strings.Contains(strings.Join(h.log, ", "), "add a:0 temporary")
	})
	if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: "4k"}); err != nil {
		t.Fatal(err)
	}
	// The page leaves and its session closes (as when it idles out).
	s.End("p1")
	s.mu.Lock()
	s.closeLocked("p1")
	s.mu.Unlock()
	jobOutcome(t, s, "j1")
	h.mu.Lock()
	calls := strings.Join(h.log, ", ")
	h.mu.Unlock()
	if strings.Contains(calls, "delete a:0, ") && strings.Index(calls, "delete a:0") < strings.Index(calls, " kept manual") {
		t.Fatalf("the page deleted the job's test before the job kept its winner: %s", calls)
	}
}

func TestTestOwners(t *testing.T) {
	var o testOwners
	idx := 0
	a := &RankedSource{InfoHash: "a", FileIdx: &idx}
	o.add(a, "page")
	o.add(a, "job")
	if o.release(a, "page") {
		t.Fatal("dropped while the job uses it")
	}
	if !o.release(a, "job") {
		t.Fatal("kept with no owner left")
	}
	o.add(a, "page")
	o.forget("page")
	if len(o.owners) != 0 {
		t.Fatalf("forget left %v", o.owners)
	}
}

// One download per episode and quality; another quality is fine.
func TestJobGuards(t *testing.T) {
	const mb = 1e6
	meta := &types.DownloadMeta{MetaID: "tt1", VideoID: "tt1:1:8", Type: "series", Season: 1, Episode: 8}
	streams := []string{"a:0:50:10:4k", "b:0:40:3:1080p"}
	for _, c := range []struct {
		name  string
		phase types.DownloadPhase
		tier  string
		want  error
	}{
		{"downloading", types.DownloadPhaseFetching, "4k", ErrAlreadyDownloading},
		{"on disk", types.DownloadPhaseComplete, "4k", ErrOnDisk},
		{"stalled can be replaced", types.DownloadPhaseStalled, "4k", nil},
		{"another quality", types.DownloadPhaseFetching, "1080p", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newJobHost(map[string]float64{"a": 5 * mb, "b": 5 * mb}, map[string]int{"a": 50, "b": 40},
				types.Download{InfoHash: "a", FileIdx: 0, Kind: types.DownloadKept, Phase: c.phase, Meta: meta})
			s := newJobService(h, nil)
			defer s.Close()
			page(s, "p1", "tt1:1:8", 8, streams)
			if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: c.tier}); err != c.want {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	t.Run("already choosing", func(t *testing.T) {
		h := newJobHost(map[string]float64{"a": 5 * mb}, map[string]int{"a": 50})
		h.unread = map[string]bool{"a": true}
		s := newJobService(h, nil)
		defer s.Close()
		page(s, "p1", "tt1:1:8", 8, streams)
		if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: "4k"}); err != nil {
			t.Fatal(err)
		}
		if err := s.StartJob("j2", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: "1080p"}); err != ErrAlreadyChoosing {
			t.Fatalf("second job: %v", err)
		}
		if !s.Choosing() {
			t.Fatal("a choosing job doesn't keep the device up")
		}
	})
}

// A failed episode says why.
func TestJobFailureReason(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 5e6}, map[string]int{"a": 50})
	h.keepErr = fmt.Errorf("adding: %w", types.ErrDiskFull)
	s := newJobService(h, nil)
	defer s.Close()
	page(s, "p1", "tt1:1:9", 9, []string{"a:0:50:10:4k"})
	if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindVideo, Page: "p1", Tier: "4k"}); err != nil {
		t.Fatal(err)
	}
	jobOutcome(t, s, "j1")
	v := s.JobsSnapshot()["j1"]
	if v.Videos[0].State != types.JobFailed || v.Videos[0].Reason != types.JobReasonNoSpace || v.Error != "no_space" {
		t.Fatalf("job %+v", v)
	}
}
