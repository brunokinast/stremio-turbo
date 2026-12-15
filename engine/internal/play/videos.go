package play

import (
	"slices"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// VideosSnapshot is every episode's download (types.EpisodeDownload), from
// the records (fetched once by the caller, outside the lock), the jobs, the
// page races downloading and the next-episode races.
func (s *Service) VideosSnapshot(records []types.Download) map[string]types.VideoDownload {
	if s == nil {
		return nil
	}
	out := map[string]types.VideoDownload{}
	// Records: the kept copies of each episode; the one shown is the one in
	// progress, else the finished one.
	for _, d := range records {
		if d.Kind != types.DownloadKept || d.Meta == nil || d.Meta.MetaID == "" || d.Meta.VideoID == "" {
			continue
		}
		key := types.VideoKey(d.Meta.MetaID, d.Meta.VideoID)
		e, seen := out[key]
		copies := e.Copies + 1
		if !seen || (e.State == types.VideoDone && d.Phase != types.DownloadPhaseComplete) {
			e = recordVideo(d)
		}
		e.Copies = copies
		out[key] = e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Jobs: choosing (over any copy: another quality may be on disk),
	// failed (until dismissed, when nothing else shows), blind picks.
	for id, j := range s.jobs {
		for _, je := range j.view.Videos {
			key := types.VideoKey(j.view.MetaID, je.VideoID)
			e, seen := out[key]
			switch {
			case je.State == types.JobRacing:
				copies := e.Copies
				e = types.VideoDownload{MetaID: j.view.MetaID, VideoID: je.VideoID, Type: j.show.Type, Name: j.show.Name, Season: je.Season, Episode: je.Episode,
					State: types.VideoChoosing, Origin: jobOrigin(j.view.Kind), Job: id, Quality: je.Label, Rate: je.Rate, Copies: copies}
				if r := s.downloadRunLocked(j); r != nil {
					e.Race = raceView(r.run, r.label)
					e.Race.Outcome = "download"
				}
			// A cancelled download is the user's own doing: nothing to show.
			case je.State == types.JobFailed && je.Reason != types.JobReasonCancelled && seen:
				// Another copy exists: the failure is said beside it.
				e.Failure = &types.VideoFailure{Job: id, Quality: je.Label, Reason: string(je.Reason)}
			case je.State == types.JobFailed && je.Reason != types.JobReasonCancelled:
				e = types.VideoDownload{MetaID: j.view.MetaID, VideoID: je.VideoID, Type: j.show.Type, Name: j.show.Name, Season: je.Season, Episode: je.Episode,
					State: types.VideoFailed, Origin: jobOrigin(j.view.Kind), Job: id, Quality: je.Label, Reason: string(je.Reason)}
			case je.State == types.JobQueued && seen && je.Winner != nil && e.File != nil &&
				e.File.InfoHash == je.Winner.InfoHash && e.File.FileIdx == je.Winner.FileIdx:
				e.Blind, e.Job = je.Blind, id
				if j.view.Kind == types.JobKindSeason {
					e.Origin = "season"
				}
				if e.Quality == "" {
					e.Quality = je.Label
				}
			default:
				continue
			}
			out[key] = e
		}
	}
	// The next episode's download, while its race runs.
	for key, ep := range s.aheadChoosing {
		if e, ok := out[key]; !ok || e.State == types.VideoDone || e.State == types.VideoFailed {
			out[key] = types.VideoDownload{MetaID: ep.metaID, VideoID: ep.videoID, Type: ep.typ, Name: ep.name, Season: ep.season, Episode: ep.episode,
				State: types.VideoChoosing, Origin: "next", Copies: e.Copies}
		}
	}
	// Every reading names its type, for the links clients build.
	for key, e := range out {
		if e.Type == "" {
			e.Type = types.GuessVideoType(e.VideoID)
			out[key] = e
		}
	}
	return out
}

// recordVideo is an episode's download as its record says.
func recordVideo(d types.Download) types.VideoDownload {
	e := types.VideoDownload{MetaID: d.Meta.MetaID, VideoID: d.Meta.VideoID, Type: d.Meta.Type, Name: d.Meta.Name, Season: d.Meta.Season, Episode: d.Meta.Episode,
		Origin: recordOrigin(d.Origins), File: &types.FileRef{InfoHash: d.InfoHash, FileIdx: d.FileIdx}, Quality: d.Meta.Quality,
		Progress: d.Progress, BytesCompleted: d.BytesCompleted, Size: d.Size}
	switch d.Phase {
	case types.DownloadPhaseComplete:
		e.State = types.VideoDone
	case types.DownloadPhasePaused:
		e.State, e.Reason = types.VideoPaused, d.PauseReason
	case types.DownloadPhaseStalled:
		e.State = types.VideoStuck
	case types.DownloadPhaseWaiting:
		e.State = types.VideoWaiting
	default:
		e.State = types.VideoDownloading
	}
	if e.State == types.VideoDownloading && d.Rate > 0 {
		rate := d.Rate
		e.Rate = &rate
		if d.Size > d.BytesCompleted {
			eta := float64(d.Size-d.BytesCompleted) / rate
			e.ETA = &eta
		}
	}
	return e
}

// recordOrigin is who kept a record: a ⬇ over the next-episode download
// over a played file.
func recordOrigin(origins []string) string {
	for _, o := range []string{"manual", "next", "play"} {
		if slices.Contains(origins, o) {
			return o
		}
	}
	return "manual"
}

func jobOrigin(kind types.JobKind) string {
	if kind == types.JobKindSeason {
		return "season"
	}
	return "manual"
}

// downloadRun is a page race downloading for a job, with its row's label.
type downloadRun struct {
	run   *run
	label string
}

func (s *Service) downloadRunLocked(j *job) *downloadRun {
	for _, ss := range s.sessions {
		if r := ss.run; r != nil && r.download == j && !r.done {
			return &downloadRun{run: r, label: labelOf(s.tiers(ss), r.key)}
		}
	}
	return nil
}

// aheadEpisode is a next-episode download whose race runs.
type aheadEpisode struct {
	metaID, videoID, typ, name string
	season, episode            int
}
