package play

import (
	"path/filepath"
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestInterruptedJobShowsFailed: a download still choosing when the engine
// stopped is published as failed, interrupted, after the restart; one that
// ended isn't (review M6).
func TestInterruptedJobShowsFailed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	jj := OpenJobJournal(path)
	choosing := &job{view: types.DownloadJob{ID: "d1", Kind: types.JobKindVideo, MetaID: "tt1", State: types.JobRacing,
		Videos: []types.JobOutcome{{VideoID: "tt1:1:2", Season: 1, Episode: 2, Label: "1080p", State: types.JobRacing}}},
		show: types.JobShow{MetaID: "tt1", Type: "series", Name: "Show"}, video: types.JobVideo{ID: "tt1:1:2", Season: 1, Episode: 2}}
	done := &job{view: types.DownloadJob{ID: "d2", MetaID: "tt1", State: types.JobRacing}}
	jj.put(choosing)
	jj.put(done)
	jj.drop("d2")

	h := newJobHost(nil, nil)
	s := NewService(h, Options{Jobs: OpenJobJournal(path)})
	defer s.Close()
	jobs := s.JobsSnapshot()
	if _, ok := jobs["d2"]; ok || len(jobs) != 1 {
		t.Fatalf("jobs after the restart: %+v", jobs)
	}
	j := jobs["d1"]
	if j.State != types.JobDone || j.Videos[0].State != types.JobFailed || j.Videos[0].Reason != types.JobReasonInterrupted {
		t.Fatalf("interrupted job: %+v", j)
	}
	if v, ok := s.VideosSnapshot(nil)[types.VideoKey("tt1", "tt1:1:2")]; !ok || v.State != types.VideoFailed || v.Reason != string(types.JobReasonInterrupted) {
		t.Fatalf("the video's reading: %+v (found %v)", v, ok)
	}
	if again := OpenJobJournal(path).interrupted(); len(again) != 0 {
		t.Fatalf("said again on the next start: %+v", again)
	}
}
