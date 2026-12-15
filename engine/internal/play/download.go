package play

import (
	"context"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// An episode's download from its page is the page's race with another
// outcome: Play hands the winner to the player, Download keeps it. The race
// is the same one (its steps, candidates and published view), so a download
// shows what Play shows, reuses what the page's background race already
// measured, and doesn't race the page for the same tests (finding 55: the
// download jobs ran a race of their own, lost their tests when the page
// closed, and kept sources they never measured). A download is a job in
// s.jobs, the registry of downloads in progress (season and retry jobs run
// their own waves: jobs.go).

// DownloadStepTimeout is how long a download's race measures its sources.
const DownloadStepTimeout = time.Minute

// Download starts a download of a page's episode: of a quality (the page's
// race picks the source) or of one source (kept as asked).
func (s *Service) Download(page, id, tier string, file *types.FileRef) error {
	records := s.host.Records()
	s.mu.Lock()
	ss, ok := s.sessions[page]
	if !ok {
		s.mu.Unlock()
		return ErrNoSession
	}
	err := s.downloadLocked(ss, id, tier, file, records)
	s.mu.Unlock()
	s.notify()
	return err
}

func (s *Service) downloadLocked(ss *session, id, tier string, file *types.FileRef, records []types.Download) error {
	if old, ok := s.jobs[id]; ok && old.view.State == types.JobRacing {
		return nil
	}
	m := ss.req.Meta
	if m == nil || m.MetaID == "" || ss.req.VideoID == "" {
		return ErrNoEpisode
	}
	tiers := s.tiers(ss)
	kind := types.JobKindVideo
	if file != nil {
		kind = types.JobKindKeep
	}
	if err := s.episodeBusyLocked(m.MetaID, ss.req.VideoID, tiers, types.JobRequest{Kind: kind, Tier: tier, File: file}, records); err != nil {
		plog().Info("download refused", "job", id, "video", ss.req.VideoID, "tier", tier, "err", err)
		return err
	}
	var src *RankedSource
	if file != nil {
		if src = findSource(tiers, file); src == nil {
			return ErrNoTier
		}
	} else if t := findTier(tiers, tier); t == nil || len(t.Sources) == 0 {
		return ErrNoTier
	}
	label := labelOf(tiers, tier)
	video := types.JobVideo{ID: ss.req.VideoID, Season: m.Season, Episode: m.Episode, Title: m.Title}
	j := &job{cancel: func() {}, show: types.JobShow{MetaID: m.MetaID, Type: m.Type, Name: m.Name, Poster: m.Poster}, video: video,
		view: types.DownloadJob{ID: id, Kind: kind, MetaID: m.MetaID, Type: m.Type, Season: m.Season, Tier: tier, Quality: label, State: types.JobRacing,
			Videos: []types.JobOutcome{{VideoID: video.ID, Season: video.Season, Episode: video.Episode, Label: label, State: types.JobRacing}}}}
	s.jobs[id] = j
	s.journal.put(j)
	plog().Info("download started", "job", id, "kind", kind, "page", ss.id, "video", video.ID, "tier", tier)
	if src != nil {
		go s.keepDownload(j, src, nil, false)
		return nil
	}
	// A play the user was waiting on gives way.
	if ss.state == types.PlayPicking {
		ss.state, ss.played = types.PlayIdle, false
	}
	// Only the asked quality: a download doesn't step down when its
	// sources are slower than playback needs; it keeps the fastest of them.
	steps := QualitySteps(tiers, tier, ss.req.AvoidDV5)
	if len(steps) == 0 || steps[0].Key != tier {
		delete(s.jobs, id)
		return ErrNoTier
	}
	steps = steps[:1]
	if r := ss.run; r != nil && r.key == tier && !r.waiting && r.done && r.result != nil && r.result.Step.Key == tier {
		// The background race already measured this quality.
		go s.keepDownload(j, r.result.Source, r.result.Rate, r.result.Weak)
		return nil
	}
	// Tests start at the file's start (the whole file is wanted); the
	// session's meter keeps what earlier races measured.
	r := s.startStepsLocked(ss, tier, steps, false, false, 0, DownloadStepTimeout)
	if r == nil {
		delete(s.jobs, id)
		return ErrNoTier
	}
	r.download = j
	return nil
}

// keepDownload keeps a download's winner (outside the lock: Keep can wait
// for the torrent's metadata) and ends its job. rate is what the race
// measured (nil: nothing, the winner is the best seeded: said, not hidden).
func (s *Service) keepDownload(j *job, src *RankedSource, rate *float64, weak bool) {
	meta := types.DownloadMeta{MetaID: j.show.MetaID, VideoID: j.video.ID, Type: j.show.Type, Name: j.show.Name, Poster: j.show.Poster,
		Season: j.video.Season, Episode: j.video.Episode, Title: j.video.Title, Quality: j.view.Quality}
	measured := rate != nil && *rate > 0
	if src.FileIdx == nil {
		s.endJob(j, func(v *types.DownloadJob) { failVideo(v, types.JobReasonNoSource) })
		return
	}
	if s.jobCancelled(j) {
		s.endJob(j, func(v *types.DownloadJob) { failVideo(v, types.JobReasonCancelled) })
		return
	}
	if err := s.host.Keep(src, meta, "manual", OrderOf(j.video.Season, j.video.Episode)); err != nil {
		plog().Info("download couldn't keep its winner", "job", j.view.ID, "video", j.video.ID, "info_hash", src.InfoHash, "file_idx", *src.FileIdx, "measured", measured, "err", err)
		s.endJob(j, func(v *types.DownloadJob) { failVideo(v, keepReason(err)) })
		return
	}
	if s.jobCancelled(j) {
		// Cancelled while Keep waited (metadata): the user doesn't want it.
		s.host.Release(src.InfoHash, *src.FileIdx, []string{"manual"}, false)
		s.endJob(j, func(v *types.DownloadJob) { failVideo(v, types.JobReasonCancelled) })
		return
	}
	plog().Info("download kept", "job", j.view.ID, "video", j.video.ID, "info_hash", src.InfoHash, "file_idx", *src.FileIdx, "measured", measured, "weak", weak, "rate", logRate(rate))
	size := keptSize(s.host.Records(), src)
	s.endJob(j, func(v *types.DownloadJob) {
		e := &v.Videos[0]
		e.State, e.Winner, e.Rate = types.JobQueued, jobSource(src), finite(rate)
		// A chosen source isn't a race's pick: only a race's unmeasured
		// winner is blind.
		e.Blind = v.Kind == types.JobKindVideo && !measured
		v.Bytes += size
	})
}

// keptSize is a kept source's size: its record's (the torrent's own figure,
// once its metadata is in), else the add-on's estimate from the stream's
// title (1.6 GB told for a 1.7 GB file: the toast and the banner disagreed).
func keptSize(records []types.Download, src *RankedSource) float64 {
	for _, r := range records {
		if r.InfoHash == src.InfoHash && src.FileIdx != nil && r.FileIdx == *src.FileIdx && r.Size > 0 {
			return float64(r.Size)
		}
	}
	if src.Size != nil {
		return *src.Size
	}
	return 0
}

func (s *Service) jobCancelled(j *job) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return j.cancelled
}

// failVideo marks a one-episode job's episode failed.
func failVideo(v *types.DownloadJob, reason types.JobReason) {
	v.Videos[0].State, v.Videos[0].Reason = types.JobFailed, reason
	v.Error = string(reason)
}

// downloadRaceDone hands a finished race's winner to its download (under the
// lock; the keeping runs outside it).
func (s *Service) downloadRaceDoneLocked(r *run, res *RaceResult, err error) {
	j := r.download
	if j == nil {
		return
	}
	r.download = nil
	if err != nil {
		reason := types.JobReasonNoSource
		if err == context.Canceled {
			reason = types.JobReasonCancelled
		}
		s.endJobLocked(j, func(v *types.DownloadJob) { failVideo(v, reason) })
		return
	}
	go s.keepDownload(j, res.Source, res.Rate, res.Weak)
}

// cancelDownloadLocked ends a race's download as cancelled (the race goes
// on as the page's, or is aborted by the caller).
func (s *Service) cancelDownloadLocked(r *run) {
	if r == nil || r.download == nil {
		return
	}
	j := r.download
	r.download = nil
	s.endJobLocked(j, func(v *types.DownloadJob) { failVideo(v, types.JobReasonCancelled) })
}

// DismissJob cancels a job that's choosing, or forgets a done one (a failed
// download stays until then).
func (s *Service) DismissJob(id string) error {
	s.mu.Lock()
	j, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		return ErrNoSession
	}
	if j.view.State == types.JobRacing {
		cancelled := false
		for _, ss := range s.sessions {
			if r := ss.run; r != nil && r.download == j {
				s.cancelDownloadLocked(r)
				s.abortRun(ss, nil)
				cancelled = true
			}
		}
		if !cancelled {
			// A page download keeping its winner (keepDownload checks),
			// or a season or retry job (its runner ends it).
			j.cancelled = true
			j.cancel()
		}
	} else {
		delete(s.jobs, id)
	}
	s.mu.Unlock()
	s.notify()
	return nil
}
