package play

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

func plog() *slog.Logger { return logging.For("play") }

// Choosing reports whether a download job is choosing its sources (the
// device stays up for it, as for a download).
func (s *Service) Choosing() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.view.State == types.JobRacing {
			return true
		}
	}
	return false
}

// episodeBusyLocked refuses a download of an episode that a job is choosing
// for, or that's already downloading or on disk from the asked quality (or
// file). Another quality is fine: a 1080p copy doesn't stop a 4K one.
func (s *Service) episodeBusyLocked(metaID, videoID string, tiers []*RankedTier, req types.JobRequest, records []types.Download) error {
	if s.episodeChoosingLocked(metaID, videoID) {
		return ErrAlreadyChoosing
	}
	label := labelOf(tiers, req.Tier)
	asked := func(d types.Download) bool {
		ih, idx := d.InfoHash, d.FileIdx
		if req.File != nil {
			return req.File.InfoHash == ih && req.File.FileIdx == idx
		}
		// Downloaded from this quality row, whatever its sources are now.
		if d.Meta != nil && d.Meta.Quality != "" && d.Meta.Quality == label {
			return true
		}
		for _, t := range tiers {
			if t.Key != req.Tier {
				continue
			}
			for _, src := range t.Sources {
				if src.InfoHash == ih && src.FileIdx != nil && *src.FileIdx == idx {
					return true
				}
			}
			if t.Disk != nil && t.Disk.InfoHash == ih && t.Disk.FileIdx != nil && *t.Disk.FileIdx == idx {
				return true
			}
		}
		return false
	}
	for _, d := range records {
		if d.Kind != types.DownloadKept || d.Meta == nil || d.Meta.MetaID != metaID || d.Meta.VideoID != videoID || !asked(d) {
			continue
		}
		switch d.Phase {
		case types.DownloadPhaseComplete:
			return ErrOnDisk
		case types.DownloadPhaseStalled:
			// A stalled copy can be replaced.
		default:
			return ErrAlreadyDownloading
		}
	}
	return nil
}

// episodeChoosingLocked reports whether a race is choosing the episode's
// source for a download: a job, or the next-episode race.
func (s *Service) episodeChoosingLocked(metaID, videoID string) bool {
	if _, ok := s.aheadChoosing[types.VideoKey(metaID, videoID)]; ok {
		return true
	}
	for _, j := range s.jobs {
		if j.view.State != types.JobRacing || j.view.MetaID != metaID {
			continue
		}
		for _, e := range j.view.Videos {
			if e.VideoID == videoID {
				return true
			}
		}
	}
	return false
}

// keepReason is why keeping a winner failed.
func keepReason(err error) types.JobReason {
	switch {
	case errors.Is(err, types.ErrDiskFull):
		return types.JobReasonNoSpace
	case errors.Is(err, types.ErrDownloadNoMetadata):
		return types.JobReasonNoMetadata
	}
	return types.JobReasonKeepFailed
}

// logRate is a rate for a log line (nil when unmeasured).
func logRate(r *float64) any {
	if r = finite(r); r == nil {
		return nil
	}
	return *r
}

// Downloads the user asks for: a season's chooser (PUT /seasons/{id}) and
// download jobs (POST /jobs/{id}). An episode or season job races each
// episode's top sources (tests, as a play does; a season pack once for all
// its episodes), then keeps each episode's fastest to finish as a kept
// record with origin "manual" and the episode's order. A keep job keeps a
// chosen source; a retry job replaces a stalled kept file by another source
// of its episode. Once started, a job runs to its end; the Downloads screen
// is where downloads are managed. Jobs are published while they run and
// JobKeep after they end (a client's toast says how one ended).

// JobKeep is how long an ended job stays published.
const JobKeep = 10 * time.Minute

// FailedJobKeep is how long a failed job stays when nobody dismisses it.
const FailedJobKeep = 24 * time.Hour

var ErrNoEpisode = errors.New("the session has no episode")

// One download per episode and quality (finding 55: nothing refused a second
// download of an episode already downloading).
var (
	// A job is already choosing a source for the episode.
	ErrAlreadyChoosing = errors.New("this episode is already choosing a source")
	// The episode is already downloading from this quality (or this file).
	ErrAlreadyDownloading = errors.New("this episode is already downloading in this quality")
	// The episode is already on disk in this quality (or this file).
	ErrOnDisk = errors.New("this episode is already on disk in this quality")
)

type seasonSession struct {
	id      string
	ctx     context.Context
	cancel  context.CancelFunc
	req     types.SeasonRequest
	sig     string
	groups  map[string][]types.StreamGroup
	live    map[string]types.ScrapeResult
	asked   map[string]bool
	pending int
	touched time.Time
}

type job struct {
	view   types.DownloadJob
	cancel context.CancelFunc
	ended  time.Time
	// A page download's episode (download.go).
	show  types.JobShow
	video types.JobVideo
	// Cancelled while its winner was being kept (DismissJob).
	cancelled bool
}

func seasonSig(req types.SeasonRequest) string {
	ids := make([]string, 0, len(req.Videos))
	for _, v := range req.Videos {
		ids = append(ids, v.ID)
	}
	return req.Show.MetaID + "|" + itoa(req.Season) + "|" + strings.Join(ids, ",")
}

// UpdateSeason opens a season's chooser or keeps it alive.
func (s *Service) UpdateSeason(id string, req types.SeasonRequest) {
	s.mu.Lock()
	sn, ok := s.seasons[id]
	if ok && sn.sig != seasonSig(req) {
		sn.cancel()
		ok = false
	}
	if !ok {
		ctx, cancel := context.WithCancel(context.Background())
		sn = &seasonSession{id: id, ctx: ctx, cancel: cancel, sig: seasonSig(req), groups: map[string][]types.StreamGroup{},
			live: map[string]types.ScrapeResult{}, asked: map[string]bool{}}
		s.seasons[id] = sn
		for _, v := range req.Videos {
			if !v.Unaired {
				go s.fetchEpisode(sn, req.Show.Type, v.ID)
			}
		}
	}
	sn.req = req
	sn.touched = s.clock.Now()
	s.mu.Unlock()
	s.notify()
}

// EndSeason closes a chooser (its jobs keep running).
func (s *Service) EndSeason(id string) {
	s.mu.Lock()
	if sn, ok := s.seasons[id]; ok {
		sn.cancel()
		delete(s.seasons, id)
	}
	s.mu.Unlock()
	s.notify()
}

// fetchEpisode asks the add-ons for an episode's streams, then the swarms
// for their live seeders.
func (s *Service) fetchEpisode(sn *seasonSession, typ, videoID string) {
	groups := s.addons.Streams(sn.ctx, typ, videoID)
	if sn.ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	if groups == nil {
		groups = []types.StreamGroup{}
	}
	sn.groups[videoID] = groups
	var reqs []types.ScrapeRequest
	for _, t := range GroupByQuality(groups, "") {
		for _, src := range t.Sources {
			if !sn.asked[src.InfoHash] {
				sn.asked[src.InfoHash] = true
				reqs = append(reqs, types.ScrapeRequest{InfoHash: src.InfoHash, Trackers: append([]string(nil), src.Trackers...)})
			}
		}
	}
	if len(reqs) > 0 {
		sn.pending++
	}
	s.mu.Unlock()
	s.notify()
	if len(reqs) == 0 {
		return
	}
	s.host.Scrape(sn.ctx, reqs, func(u types.ScrapeUpdate) {
		s.mu.Lock()
		if known, ok := sn.live[u.InfoHash]; !ok || !known.Known() || (u.Known() && u.Seeders >= known.Seeders) {
			sn.live[u.InfoHash] = u.ScrapeResult
		}
		s.mu.Unlock()
		s.notify()
	})
	s.mu.Lock()
	sn.pending--
	s.mu.Unlock()
	s.notify()
}

// offersLocked is a chooser's episodes as a download plans them.
func (s *Service) offersLocked(sn *seasonSession, records []types.Download) []EpisodeOffer {
	live := liveOf(sn.live)
	offers := make([]EpisodeOffer, 0, len(sn.req.Videos))
	for _, v := range sn.req.Videos {
		o := EpisodeOffer{Video: v, Tiers: WithDisk(RankTiers(GroupByQuality(sn.groups[v.ID], ""), live), records, v.ID)}
		for _, d := range records {
			if d.Kind == types.DownloadKept && d.Meta != nil && d.Meta.MetaID == sn.req.Show.MetaID && d.Meta.VideoID == v.ID {
				if d.Phase == types.DownloadPhaseComplete {
					o.OnDisk = true
				} else {
					o.Downloading = true
				}
			}
		}
		offers = append(offers, o)
	}
	return offers
}

func jobSource(s *RankedSource) *types.JobSource {
	if s == nil {
		return nil
	}
	idx := -1
	if s.FileIdx != nil {
		idx = *s.FileIdx
	}
	release, _, _ := strings.Cut(s.Stream.Description, "\n")
	size := s.Size
	if s.OnDisk != nil {
		size = s.OnDisk
	}
	return &types.JobSource{InfoHash: s.InfoHash, FileIdx: idx, Release: release, Size: size, Seeders: s.Seeders}
}

func (s *Service) seasonView(sn *seasonSession, records []types.Download) types.SeasonView {
	v := types.SeasonView{ID: sn.id, MetaID: sn.req.Show.MetaID, Season: sn.req.Season, Loaded: len(sn.groups), Settled: sn.pending == 0, Rows: []types.SeasonRow{}}
	for _, vid := range sn.req.Videos {
		if !vid.Unaired {
			v.Total++
		}
	}
	rows, skipped := SeasonRows(s.offersLocked(sn, records))
	v.Skipped = skipped
	for _, r := range rows {
		// Qualities with nothing left to fetch aren't offered.
		if len(r.Episodes) == 0 {
			continue
		}
		row := types.SeasonRow{Key: r.Key, Label: r.Label, Bytes: r.Bytes, Weakest: r.Weakest}
		for _, p := range r.Episodes {
			row.Episodes = append(row.Episodes, types.PlannedView{VideoID: p.Video.ID, Season: p.Video.Season, Episode: p.Video.Episode,
				Label: p.Label, Stepped: p.Stepped, Source: jobSource(p.Sources[0])})
		}
		v.Rows = append(v.Rows, row)
	}
	return v
}

// StartJob starts a download job.
func (s *Service) StartJob(id string, req types.JobRequest) error {
	if req.Kind == types.JobKindVideo || req.Kind == types.JobKindKeep {
		// A page's download: its race's other outcome (download.go).
		file := req.File
		if req.Kind == types.JobKindVideo {
			file = nil
		}
		return s.Download(req.Page, id, req.Tier, file)
	}
	records := s.host.Records()
	s.mu.Lock()
	if old, ok := s.jobs[id]; ok && old.view.State == types.JobRacing {
		s.mu.Unlock()
		return nil
	}
	var show types.JobShow
	var planned []*Planned
	var tier, quality string
	season := 0
	switch req.Kind {
	case types.JobKindSeason:
		sn, ok := s.seasons[req.Season]
		if !ok {
			s.mu.Unlock()
			return ErrNoSession
		}
		rows, _ := SeasonRows(s.offersLocked(sn, records))
		for _, r := range rows {
			if r.Key == req.Tier && len(r.Episodes) > 0 {
				planned, quality = r.Episodes, r.Label
			}
		}
		if planned == nil {
			s.mu.Unlock()
			return ErrNoTier
		}
		// Episodes already choosing (a page's download, the next-episode
		// race, another job) aren't raced again.
		var free []*Planned
		for _, p := range planned {
			if !s.episodeChoosingLocked(sn.req.Show.MetaID, p.Video.ID) {
				free = append(free, p)
			}
		}
		if len(free) == 0 {
			s.mu.Unlock()
			return ErrAlreadyChoosing
		}
		planned = free
		show, tier, season = sn.req.Show, req.Tier, sn.req.Season
	case types.JobKindRetry:
		if req.File == nil {
			s.mu.Unlock()
			return ErrNoEpisode
		}
		d := findRecord(records, req.File.InfoHash, req.File.FileIdx)
		if d == nil || d.Meta == nil || d.Meta.MetaID == "" || d.Meta.VideoID == "" || d.Meta.Type == "" {
			s.mu.Unlock()
			return ErrNoEpisode
		}
		m := d.Meta
		show, season = types.JobShow{MetaID: m.MetaID, Type: m.Type, Name: m.Name, Poster: m.Poster}, m.Season
		// Planned once the add-ons answer.
		planned = []*Planned{{Video: types.JobVideo{ID: m.VideoID, Season: m.Season, Episode: m.Episode, Title: m.Title}}}
	default:
		s.mu.Unlock()
		return errors.New("unknown job kind")
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{cancel: cancel, show: show, view: types.DownloadJob{ID: id, Kind: req.Kind, MetaID: show.MetaID, Season: season, Tier: tier, Quality: quality, State: types.JobRacing}}
	j.view.Videos = episodesView(planned)
	s.jobs[id] = j
	s.journal.put(j)
	s.mu.Unlock()
	s.notify()
	for _, p := range planned {
		plog().Info("download job started", "job", id, "kind", req.Kind, "page", req.Page, "video", p.Video.ID, "tier", tier, "sources", len(p.Sources))
	}
	go s.runJob(ctx, j, req, show, planned)
	return nil
}

func episodesView(planned []*Planned) []types.JobOutcome {
	out := make([]types.JobOutcome, 0, len(planned))
	for _, p := range planned {
		out = append(out, types.JobOutcome{VideoID: p.Video.ID, Season: p.Video.Season, Episode: p.Video.Episode, Label: p.Label, Stepped: p.Stepped, State: types.JobRacing})
	}
	return out
}

func findSource(tiers []*RankedTier, f *types.FileRef) *RankedSource {
	if f == nil {
		return nil
	}
	for _, t := range tiers {
		for _, s := range t.Sources {
			if s.InfoHash == f.InfoHash && s.FileIdx != nil && *s.FileIdx == f.FileIdx {
				return s
			}
		}
	}
	return nil
}

func keptIn(records []types.Download, s *RankedSource) bool {
	d := findRecord(records, s.InfoHash, *s.FileIdx)
	return d != nil && d.Kind == types.DownloadKept
}

func (s *Service) runJob(ctx context.Context, j *job, req types.JobRequest, show types.JobShow, planned []*Planned) {
	var replacing *types.Download
	if req.Kind == types.JobKindRetry {
		records := s.host.Records()
		replacing = findRecord(records, req.File.InfoHash, req.File.FileIdx)
		p := s.planRetry(ctx, show, planned[0].Video, replacing, records)
		if ctx.Err() != nil {
			s.endJobCancelled(j, nil)
			return
		}
		if p == nil {
			plog().Info("download retry found no other source", "job", j.view.ID, "video", planned[0].Video.ID)
			s.endJob(j, func(v *types.DownloadJob) {
				v.Error = "no other source"
				v.Videos[0].State, v.Videos[0].Reason = types.JobFailed, types.JobReasonNoSource
			})
			return
		}
		planned = []*Planned{p}
		s.mu.Lock()
		j.view.Tier, j.view.Quality, j.view.Videos = p.Label, p.Label, episodesView(planned)
		s.mu.Unlock()
		s.notify()
	}
	rates := map[string]*float64{}
	var tested []*RankedSource
	{
		before := s.host.Records()
		// Only tests this job adds are removed: never a copy on disk or a
		// record that was already kept.
		owns := func(src *RankedSource) bool { return src.OnDisk == nil && src.FileIdx != nil && !keptIn(before, src) }
		for _, wave := range TestWaves(planned, MaxTests) {
			var owned []*RankedSource
			var measured []*RankedSource
			for _, t := range wave {
				if t.src.FileIdx == nil || t.src.OnDisk != nil {
					continue
				}
				measured = append(measured, t.src)
				if owns(t.src) {
					owned = append(owned, t.src)
				}
			}
			tested = append(tested, owned...)
			s.raceWave(ctx, j, planned, owned, measured, tested, rates)
			if ctx.Err() != nil {
				// Cancelled (DismissJob): nothing is kept.
				s.endJobCancelled(j, tested)
				return
			}
		}
	}
	kept := map[string]bool{}
	results := make([]*RankedSource, len(planned))
	reasons := make([]types.JobReason, len(planned))
	for i, p := range planned {
		w := ChooseWinner(p.Sources, rates)
		if w == nil || w.FileIdx == nil {
			plog().Info("download found no source", "job", j.view.ID, "video", p.Video.ID)
			reasons[i] = types.JobReasonNoSource
			continue
		}
		measured := rates[w.InfoHash] != nil && *rates[w.InfoHash] > 0
		meta := types.DownloadMeta{MetaID: show.MetaID, VideoID: p.Video.ID, Type: show.Type, Name: show.Name, Poster: show.Poster,
			Season: p.Video.Season, Episode: p.Video.Episode, Title: p.Video.Title, Quality: p.Label}
		if err := s.host.Keep(w, meta, "manual", OrderOf(p.Video.Season, p.Video.Episode)); err != nil {
			plog().Info("download couldn't keep its winner", "job", j.view.ID, "video", p.Video.ID, "info_hash", w.InfoHash, "file_idx", *w.FileIdx, "measured", measured, "err", err)
			reasons[i] = keepReason(err)
			continue
		}
		plog().Info("download kept", "job", j.view.ID, "video", p.Video.ID, "info_hash", w.InfoHash, "file_idx", *w.FileIdx, "measured", measured, "rate", logRate(rates[w.InfoHash]))
		results[i] = w
		kept[fileRef{w.InfoHash, *w.FileIdx}.key()] = true
	}
	// Tests that didn't win go now, not when their lease lapses.
	for _, src := range tested {
		if !kept[fileRef{src.InfoHash, *src.FileIdx}.key()] {
			s.owned(j.view.ID).Drop(src)
		}
	}
	queued := false
	records := s.host.Records()
	s.endJob(j, func(v *types.DownloadJob) {
		for i, w := range results {
			if w == nil {
				v.Videos[i].State, v.Videos[i].Reason = types.JobFailed, reasons[i]
				if v.Error == "" {
					v.Error = string(reasons[i])
				}
				continue
			}
			queued = true
			v.Videos[i].State, v.Videos[i].Winner = types.JobQueued, jobSource(w)
			v.Bytes += keptSize(records, w)
		}
	})
	// A retry that kept a replacement deletes the stalled file (unless it
	// finished meanwhile).
	if replacing != nil && queued {
		if d := findRecord(s.host.Records(), replacing.InfoHash, replacing.FileIdx); d != nil && d.Phase != types.DownloadPhaseComplete {
			s.host.Release(replacing.InfoHash, replacing.FileIdx, d.Origins, true)
		}
	}
}

// planRetry is a stalled file's replacement plan: its episode's sources
// again, its own torrent left out, from the quality it was in.
func (s *Service) planRetry(ctx context.Context, show types.JobShow, video types.JobVideo, d *types.Download, records []types.Download) *Planned {
	if d == nil {
		return nil
	}
	groups := s.addons.Streams(ctx, show.Type, video.ID)
	all := EpisodeTiers(groups, records, video.ID, nil)
	key := ""
	for _, t := range all {
		if findSource([]*RankedTier{t}, &types.FileRef{InfoHash: d.InfoHash, FileIdx: d.FileIdx}) != nil {
			key = t.Key
			break
		}
	}
	others := EpisodeTiers(groups, records, video.ID, map[string]bool{d.InfoHash: true})
	if key == "" && len(all) > 0 {
		key = all[0].Key
	}
	p := PlanEpisode(EpisodeOffer{Video: video, Tiers: others}, key)
	if p == nil || len(p.Sources) == 0 {
		return nil
	}
	return p
}

// raceWave primes the owned tests and samples every measured source's rate
// until each has one or StepTimeout passes.
func (s *Service) raceWave(ctx context.Context, j *job, planned []*Planned, owned, measured, allTested []*RankedSource, rates map[string]*float64) {
	meter := NewRateMeter()
	for _, src := range owned {
		s.owned(j.view.ID).Test(src, 0)
	}
	started := s.clock.Now()
	renewed := started
	for {
		now := s.clock.Now()
		all := true
		for _, src := range measured {
			if d, ok := s.host.Downloaded(src.InfoHash); ok {
				meter.Add(src.InfoHash, now, d)
			}
			rates[src.InfoHash] = meter.Rate(src.InfoHash)
			all = all && rates[src.InfoHash] != nil
		}
		s.mu.Lock()
		for i, p := range planned {
			var best *float64
			for _, src := range p.Sources {
				if r := rates[src.InfoHash]; r != nil && (best == nil || *r > *best) {
					v := *r
					best = &v
				}
			}
			j.view.Videos[i].Rate = best
		}
		s.mu.Unlock()
		s.notify()
		if all || now.Sub(started) >= StepTimeout {
			return
		}
		// Earlier waves' tests outlive their lease otherwise.
		if now.Sub(renewed) >= renewEvery {
			renewed = now
			for _, src := range allTested {
				s.owned(j.view.ID).Test(src, 0)
			}
		}
		if s.clock.Sleep(ctx, RacePoll) != nil {
			return
		}
	}
}

// endJobCancelled ends a season or retry job the user cancelled: its tests
// go, and every episode ends cancelled (shown nowhere: the user's doing).
func (s *Service) endJobCancelled(j *job, tested []*RankedSource) {
	for _, src := range tested {
		s.owned(j.view.ID).Drop(src)
	}
	s.endJob(j, func(v *types.DownloadJob) {
		v.Error = string(types.JobReasonCancelled)
		for i := range v.Videos {
			v.Videos[i].State, v.Videos[i].Reason = types.JobFailed, types.JobReasonCancelled
		}
	})
}

func (s *Service) endJob(j *job, change func(*types.DownloadJob)) {
	s.mu.Lock()
	s.endJobLocked(j, change)
	s.mu.Unlock()
	s.notify()
}

func (s *Service) endJobLocked(j *job, change func(*types.DownloadJob)) {
	// Its winners are kept and its other tests dropped by now.
	s.tests.forget(j.view.ID)
	s.journal.drop(j.view.ID)
	change(&j.view)
	j.view.State = types.JobDone
	j.ended = s.clock.Now()
}

// SeasonsSnapshot is the open choosers.
func (s *Service) SeasonsSnapshot() map[string]types.SeasonView {
	if s == nil {
		return nil
	}
	records := s.host.Records()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]types.SeasonView, len(s.seasons))
	for id, sn := range s.seasons {
		out[id] = s.seasonView(sn, records)
	}
	return out
}

// JobsSnapshot is the jobs running or ended within JobKeep.
func (s *Service) JobsSnapshot() map[string]types.DownloadJob {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]types.DownloadJob, len(s.jobs))
	for id, j := range s.jobs {
		v := j.view
		v.Videos = append([]types.JobOutcome{}, v.Videos...)
		out[id] = v
	}
	return out
}

// tickJobsLocked ends idle choosers and forgets old jobs.
func (s *Service) tickJobsLocked(now time.Time) bool {
	gone := false
	for id, sn := range s.seasons {
		if now.Sub(sn.touched) >= SessionIdle {
			sn.cancel()
			delete(s.seasons, id)
			gone = true
		}
	}
	for id, j := range s.jobs {
		// A failed download stays until dismissed (DismissJob), a day at most.
		keep := JobKeep
		if j.view.Error != "" && j.view.Error != string(types.JobReasonCancelled) {
			keep = FailedJobKeep
		}
		if j.view.State == types.JobDone && now.Sub(j.ended) >= keep {
			delete(s.jobs, id)
			gone = true
		}
	}
	return gone
}
