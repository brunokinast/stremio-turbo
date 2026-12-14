package play

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// pageWith opens an episode page (background race on) with the given
// streams ("ih:idx:seeders:GB:label").
func pageWith(t *testing.T, s *Service, id, videoID string, episode int, streams []string, background bool) {
	t.Helper()
	groups := addonOf(map[string][]string{videoID: streams}).Streams(context.Background(), "series", videoID)
	for g := range groups {
		for i := range groups[g].Streams {
			groups[g].Streams[i].DeepLinks = &types.DeepLinks{Player: "#/player/x/" + jsEncodeURIComponent(videoID)}
		}
	}
	hour := 3600.0
	s.Update(id, types.PlayRequest{MetaID: "tt1", VideoID: videoID, Groups: groups, Runtime: &hour, Quality: "4k", Background: background,
		Meta: &types.DownloadMeta{MetaID: "tt1", VideoID: videoID, Type: "series", Name: "Show", Season: 1, Episode: episode}})
	waitUntil(t, "the page's tiers", func() bool { return s.Snapshot()[id].Settled })
}

func calls(h *jobHost) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.log, ", ")
}

func jobView(t *testing.T, s *Service, id string) types.DownloadJob {
	t.Helper()
	jobOutcome(t, s, id)
	return s.JobsSnapshot()[id]
}

func TestDownloadReusesTheBackgroundRace(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 20e6, "b": 1e6}, map[string]int{"a": 50, "b": 40})
	s := newJobService(h, nil)
	s.debounce = time.Millisecond
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:1", 1, []string{"a:0:50:10:4k", "b:0:40:10:4k"}, true)
	waitUntil(t, "the background winner", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		r := s.sessions["p1"].run
		return r != nil && r.done && r.result != nil
	})
	before := calls(h)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	v := jobView(t, s, "d1")
	if v.Episodes[0].State != types.JobQueued || v.Episodes[0].Winner.InfoHash != "a" || v.Episodes[0].Blind {
		t.Fatalf("job %+v", v.Episodes[0])
	}
	if got := strings.TrimPrefix(calls(h), before); got != ", renew a:0 kept manual 1001" {
		t.Fatalf("the download tested again: %q", got)
	}
}

func TestDownloadOutlivesItsPage(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 20e6}, map[string]int{"a": 50})
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:2", 2, []string{"a:0:50:10:4k"}, false)
	if err := s.StartJob("d1", types.JobRequest{Kind: types.JobKindEpisode, Page: "p1", Tier: "4k"}); err != nil {
		t.Fatal(err)
	}
	s.End("p1")
	if v := jobView(t, s, "d1"); v.Episodes[0].State != types.JobQueued || v.Episodes[0].Winner.InfoHash != "a" {
		t.Fatalf("job %+v", v.Episodes[0])
	}
	if c := calls(h); !strings.Contains(c, "renew a:0 kept manual 1002") {
		t.Fatalf("calls %s", c)
	}
}

// A download keeps the asked quality's fastest even when it's slower than
// playback needs: it doesn't step down (the owner, 2026-12-10).
func TestDownloadDoesntStepDown(t *testing.T) {
	h := newJobHost(map[string]float64{"slow": 0.5e6, "fast": 50e6}, map[string]int{"slow": 50, "fast": 50})
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:3", 3, []string{"slow:0:50:10:4k", "fast:0:50:3:1080p"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	if v := jobView(t, s, "d1"); v.Episodes[0].State != types.JobQueued || v.Episodes[0].Winner.InfoHash != "slow" || v.Episodes[0].Blind {
		t.Fatalf("job %+v", v.Episodes[0])
	}
}

func TestDownloadBlindIsNamed(t *testing.T) {
	h := newJobHost(map[string]float64{}, map[string]int{"x": 5, "y": 50})
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:4", 4, []string{"x:0:5:10:4k", "y:0:50:10:4k"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	v := jobView(t, s, "d1")
	if v.Episodes[0].Winner.InfoHash != "y" || !v.Episodes[0].Blind {
		t.Fatalf("job %+v", v.Episodes[0])
	}
	// Its test wasn't dropped and added back cold.
	if c := calls(h); strings.Contains(c, "delete y:0") {
		t.Fatalf("calls %s", c)
	}
}

func TestDownloadCancelLeaderAndDismiss(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 1e6, "b": 2e6}, map[string]int{"a": 50, "b": 40})
	h.unread = map[string]bool{"b": true}
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:5", 5, []string{"a:0:50:10:4k", "b:0:40:10:4k"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	if p := s.Snapshot()["p1"]; p.Race == nil || p.Race.Outcome != "download" {
		t.Fatalf("race %+v", p.Race)
	}
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionCancel}); err != nil {
		t.Fatal(err)
	}
	if v := jobView(t, s, "d1"); v.Episodes[0].State != types.JobFailed || v.Episodes[0].Reason != types.JobReasonCancelled {
		t.Fatalf("cancelled job %+v", v.Episodes[0])
	}
	if e, ok := s.EpisodesSnapshot(nil)[types.EpisodeKey("tt1", "tt1:1:5")]; ok {
		t.Fatalf("a cancelled download still shows: %+v", e)
	}
	if err := s.DismissJob("d1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.JobsSnapshot()["d1"]; ok {
		t.Fatal("dismissed job still there")
	}
	// Leader: keeps the leader now.
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", Job: "d2"}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "a leader", func() bool { return s.Command("p1", types.PlayCommand{Action: types.PlayActionLeader}) == nil })
	if v := jobView(t, s, "d2"); v.Episodes[0].State != types.JobQueued || v.Episodes[0].Winner.InfoHash != "a" {
		t.Fatalf("leader job %+v", v.Episodes[0])
	}
}

func TestDownloadAFile(t *testing.T) {
	h := newJobHost(map[string]float64{}, map[string]int{"m": 20})
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:6", 6, []string{"m:0:20:10:4k"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", File: &types.FileRef{InfoHash: "m", FileIdx: 0}, Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	if v := jobView(t, s, "d1"); v.Kind != types.JobKindKeep || v.Episodes[0].Winner.InfoHash != "m" || v.Episodes[0].Blind {
		t.Fatalf("job %+v", v)
	}
	if c := calls(h); c != "add m:0 kept manual 1006" {
		t.Fatalf("calls %s", c)
	}
}

func TestEpisodesView(t *testing.T) {
	h := newJobHost(map[string]float64{"r": 1e6}, map[string]int{"r": 50})
	h.unread = map[string]bool{"r": true}
	s := newJobService(h, nil)
	defer s.Close()
	meta := func(ep int) *types.DownloadMeta {
		return &types.DownloadMeta{MetaID: "tt1", VideoID: "tt1:1:" + itoa(ep), Season: 1, Episode: ep}
	}
	records := []types.Download{
		{InfoHash: "a", FileIdx: 0, Kind: types.DownloadKept, Phase: types.DownloadPhaseFetching, Rate: 2e6, Size: 10e6, BytesCompleted: 4e6, Progress: 0.4, Origins: []string{"manual"}, Meta: meta(1)},
		{InfoHash: "b", FileIdx: 0, Kind: types.DownloadKept, Phase: types.DownloadPhaseComplete, Origins: []string{"play"}, Meta: meta(2)},
		{InfoHash: "c", FileIdx: 0, Kind: types.DownloadKept, Phase: types.DownloadPhasePaused, PauseReason: types.PauseDisk, Meta: meta(3)},
		{InfoHash: "d", FileIdx: 0, Kind: types.DownloadKept, Phase: types.DownloadPhaseStalled, Meta: meta(4)},
		{InfoHash: "e", FileIdx: 0, Kind: types.DownloadKept, Phase: types.DownloadPhaseComplete, Meta: meta(5)},
		{InfoHash: "e2", FileIdx: 0, Kind: types.DownloadKept, Phase: types.DownloadPhaseFetching, Meta: meta(5)},
		{InfoHash: "t", FileIdx: 0, Kind: types.DownloadTemporary, Meta: meta(9)},
	}
	pageWith(t, s, "p1", "tt1:1:6", 6, []string{"r:0:50:10:4k"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "4k", Job: "d6"}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.jobs["f7"] = &job{cancel: func() {}, view: types.DownloadJob{ID: "f7", Kind: types.JobKindEpisode, MetaID: "tt1", State: types.JobDone, Error: "no_space",
		Episodes: []types.JobEpisode{{VideoID: "tt1:1:7", Season: 1, Episode: 7, State: types.JobFailed, Reason: types.JobReasonNoSpace}}}}
	s.mu.Unlock()
	view := s.EpisodesSnapshot(records)
	want := map[int]string{1: "downloading manual", 2: "done play", 3: "paused manual disk", 4: "stuck manual", 5: "downloading manual", 6: "choosing manual", 7: "failed manual no_space"}
	for ep, w := range want {
		e := view[types.EpisodeKey("tt1", "tt1:1:"+itoa(ep))]
		got := strings.TrimSpace(string(e.State) + " " + e.Origin + " " + e.Reason)
		if got != w {
			t.Errorf("E%d: %q, want %q", ep, got, w)
		}
	}
	if e := view[types.EpisodeKey("tt1", "tt1:1:5")]; e.Copies != 2 || e.File.InfoHash != "e2" {
		t.Errorf("copies: %+v", e)
	}
	if e := view[types.EpisodeKey("tt1", "tt1:1:1")]; e.ETA == nil || *e.ETA != 3 {
		t.Errorf("eta: %+v", e)
	}
	if e := view[types.EpisodeKey("tt1", "tt1:1:6")]; e.Race == nil || e.Race.Outcome != "download" || e.Job != "d6" {
		t.Errorf("choosing: %+v", e)
	}
	// A failure beside a copy is said, not hidden.
	s.mu.Lock()
	s.jobs["f1"] = &job{cancel: func() {}, view: types.DownloadJob{ID: "f1", Kind: types.JobKindEpisode, MetaID: "tt1", State: types.JobDone, Error: "no_space",
		Episodes: []types.JobEpisode{{VideoID: "tt1:1:1", Season: 1, Episode: 1, Label: "4k", State: types.JobFailed, Reason: types.JobReasonNoSpace}}}}
	s.mu.Unlock()
	if e := s.EpisodesSnapshot(records)[types.EpisodeKey("tt1", "tt1:1:1")]; e.State != types.EpisodeDownloading || e.Failure == nil || e.Failure.Reason != "no_space" || e.Failure.Job != "f1" {
		t.Errorf("failure beside a copy: %+v", e)
	}
	if _, ok := view[types.EpisodeKey("tt1", "tt1:1:9")]; ok {
		t.Error("a test shows as a download")
	}
}

// A page that comes back (its streams loading again) doesn't replace its
// download's race with a background race (seen on the emulator: the
// returning page's background race cancelled the download).
func TestDownloadSurvivesThePageComingBack(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 1e6, "b": 2e6, "k": 5e6}, map[string]int{"a": 50, "b": 40, "k": 60})
	h.unread = map[string]bool{"b": true}
	s := newJobService(h, nil)
	s.debounce = time.Millisecond
	defer s.Close()
	streams := []string{"a:0:50:2:720p", "b:0:40:2:720p", "k:0:60:10:4k"}
	pageWith(t, s, "p1", "tt1:1:7", 7, streams, true)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "720p", Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	s.End("p1")
	// Back, streams still loading, then loaded: the likely 4k's background race wants to start.
	hour := 3600.0
	s.Update("p1", types.PlayRequest{MetaID: "tt1", VideoID: "tt1:1:7", Runtime: &hour, Quality: "4k", Background: true,
		Meta: &types.DownloadMeta{MetaID: "tt1", VideoID: "tt1:1:7", Type: "series", Name: "Show", Season: 1, Episode: 7}})
	pageWith(t, s, "p1", "tt1:1:7", 7, streams, true)
	if v := jobView(t, s, "d1"); v.Episodes[0].State != types.JobQueued {
		t.Fatalf("job %+v", v.Episodes[0])
	}
}

// Cancelling a season job keeps nothing (it used to keep every episode,
// unmeasured, once its waves returned).
func TestSeasonJobCancelKeepsNothing(t *testing.T) {
	h := newJobHost(map[string]float64{"p": 6e6}, map[string]int{"p": 50})
	h.unread = map[string]bool{"p": true} // the wave runs its full step
	s := newJobService(h, addonOf(map[string][]string{
		"tt1:1:1": {"p:1:50:2:1080p"},
		"tt1:1:2": {"p:2:50:2:1080p"},
	}))
	defer s.Close()
	s.UpdateSeason("c1", types.SeasonRequest{Show: types.JobShow{MetaID: "tt1", Type: "series", Name: "Show"}, Season: 1,
		Videos: []types.JobVideo{{ID: "tt1:1:1", Season: 1, Episode: 1}, {ID: "tt1:1:2", Season: 1, Episode: 2}}})
	waitUntil(t, "the chooser", func() bool { v := s.SeasonsSnapshot()["c1"]; return v.Loaded == 2 && v.Settled })
	if err := s.StartJob("j1", types.JobRequest{Kind: types.JobKindSeason, Season: "c1", Tier: "1080p"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DismissJob("j1"); err != nil {
		t.Fatal(err)
	}
	v := jobView(t, s, "j1")
	for _, e := range v.Episodes {
		if e.State != types.JobFailed || e.Reason != types.JobReasonCancelled {
			t.Fatalf("episode %+v", e)
		}
	}
	if c := calls(h); strings.Contains(c, "kept") {
		t.Fatalf("a cancelled season kept files: %s", c)
	}
}

// Play of another quality while the episode's download chooses is refused
// (it would cancel the download without a word); Cancel on a play riding the
// download's race stops only the play.
func TestPlayDuringADownload(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 1e6, "b": 2e6, "k": 5e6}, map[string]int{"a": 50, "b": 40, "k": 60})
	h.unread = map[string]bool{"b": true}
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:8", 8, []string{"a:0:50:2:720p", "b:0:40:2:720p", "k:0:60:10:4k"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionDownload, Tier: "720p", Job: "d1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "4k"}); err != ErrDownloadChoosing {
		t.Fatalf("play of another quality: %v", err)
	}
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "720p"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionCancel}); err != nil {
		t.Fatal(err)
	}
	if v := jobView(t, s, "d1"); v.Episodes[0].State != types.JobQueued {
		t.Fatalf("the play's cancel cancelled the download: %+v", v.Episodes[0])
	}
}

// A page that comes back to a handoff whose player never opened starts over.
func TestPageBackAfterAnUnopenedHandoff(t *testing.T) {
	h := newJobHost(map[string]float64{"a": 20e6}, map[string]int{"a": 50})
	s := newJobService(h, nil)
	defer s.Close()
	pageWith(t, s, "p1", "tt1:1:9", 9, []string{"a:0:50:2:720p"}, false)
	if err := s.Command("p1", types.PlayCommand{Action: types.PlayActionPlay, Tier: "720p"}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the handoff", func() bool { return s.Snapshot()["p1"].State == types.PlayHandoff })
	s.End("p1")
	pageWith(t, s, "p1", "tt1:1:9", 9, []string{"a:0:50:2:720p"}, false)
	if p := s.Snapshot()["p1"]; p.State != types.PlayIdle || p.Result != nil {
		t.Fatalf("came back to %q %+v", p.State, p.Result)
	}
}

// A kept download counts its file's real size (the torrent's), not the
// add-on's estimate (1.6 GB told for a 1.7 GB file, trip-11).
func TestKeptSizeIsTheFiles(t *testing.T) {
	idx, told := 0, 1.6e9
	src := &RankedSource{InfoHash: "a", FileIdx: &idx, Size: &told}
	if got := keptSize([]types.Download{{InfoHash: "a", FileIdx: 0, Size: 1_700_000_000}}, src); got != 1.7e9 {
		t.Fatalf("got %v", got)
	}
	if got := keptSize(nil, src); got != told {
		t.Fatalf("without a record: %v", got)
	}
}
