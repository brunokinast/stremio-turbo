package play

import (
	"encoding/json"
	"os"
	"sync"

	"github.com/rivulet-kodi/rivulet-engine/internal/fsutil"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// JobJournal keeps the download jobs still choosing their source, so one the
// engine's restart cut short (Android stops the engine in the background, an
// update, a crash) shows as failed, "interrupted", instead of vanishing: the
// user pressed Download and must learn it didn't happen. Races aren't
// resumed: their sources were the page's, gone with the restart
// (docs/roadmap/review-2026-12, part 11).
type JobJournal struct {
	mu    sync.Mutex
	path  string
	jobs  map[string]savedJob
	found []savedJob // what the last run left (read once)
}

type savedJob struct {
	View  types.DownloadJob `json:"view"`
	Show  types.JobShow     `json:"show"`
	Video types.JobVideo    `json:"video"`
}

// OpenJobJournal loads the journal at path ("" keeps none).
func OpenJobJournal(path string) *JobJournal {
	jj := &JobJournal{path: path, jobs: map[string]savedJob{}}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			var left map[string]savedJob
			if json.Unmarshal(data, &left) == nil {
				for _, j := range left {
					jj.found = append(jj.found, j)
				}
			}
		}
		jj.saveLocked()
	}
	return jj
}

// interrupted is what the last run left choosing (once).
func (jj *JobJournal) interrupted() []savedJob {
	if jj == nil {
		return nil
	}
	jj.mu.Lock()
	defer jj.mu.Unlock()
	found := jj.found
	jj.found = nil
	return found
}

func (jj *JobJournal) put(j *job) {
	if jj == nil {
		return
	}
	jj.mu.Lock()
	defer jj.mu.Unlock()
	jj.jobs[j.view.ID] = savedJob{View: j.view, Show: j.show, Video: j.video}
	jj.saveLocked()
}

func (jj *JobJournal) drop(id string) {
	if jj == nil {
		return
	}
	jj.mu.Lock()
	defer jj.mu.Unlock()
	if _, ok := jj.jobs[id]; !ok {
		return
	}
	delete(jj.jobs, id)
	jj.saveLocked()
}

func (jj *JobJournal) saveLocked() {
	if jj.path == "" {
		return
	}
	data, _ := json.Marshal(jj.jobs)
	_ = fsutil.WriteFile(jj.path, data, 0o600)
}

// restoreInterruptedLocked publishes the jobs the last run left choosing as
// failed, interrupted, until dismissed.
func (s *Service) restoreInterruptedLocked() {
	for _, saved := range s.journal.interrupted() {
		v := saved.View
		v.State, v.Error = types.JobDone, string(types.JobReasonInterrupted)
		for i := range v.Videos {
			if v.Videos[i].State == types.JobRacing || v.Videos[i].State == "" {
				v.Videos[i].State, v.Videos[i].Reason = types.JobFailed, types.JobReasonInterrupted
			}
		}
		s.jobs[v.ID] = &job{view: v, cancel: func() {}, ended: s.clock.Now(), show: saved.Show, video: saved.Video}
		plog().Info("download job interrupted by a restart", "job", v.ID, "meta", v.MetaID, "videos", len(v.Videos))
	}
}
