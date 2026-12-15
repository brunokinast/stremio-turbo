package play

import (
	"context"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// Sessions: one per episode page (and, once handed off, the play it
// started). A page posts core's streams (PUT /play/{id}); the engine groups
// them by quality, ranks them by live seeders (its own scrapes), marks the
// copies on disk and races the likely quality in the background, so Play is
// usually instant. A user's Play reuses that race or starts one; the result
// is handed to the player, with whether its start is held. Everything a
// client renders is the published PlaySession (state feed, "playback").

// Session timing.
const (
	// The ranking must hold still this long before the background race
	// starts (live counts can still reorder it).
	PickDebounce = 2 * time.Second
	// A session nobody touches this long ends (its client is gone).
	SessionIdle = 2 * time.Minute
	// Kept tests (a background winner) are re-primed this often.
	renewEvery = 30 * time.Second
	maxEvents  = 8
)

var (
	ErrNoSession = errors.New("no such session")
	ErrNoTier    = errors.New("quality not offered")
	ErrNoLeader  = errors.New("no leader yet")
	// A play while the episode's download chooses its source (of another
	// quality): it would cancel the download.
	ErrDownloadChoosing = errors.New("this episode's download is choosing its source")
)

// Host is what sessions need from the engine.
type Host interface {
	RaceHost
	// Records is the engine's download records (for the copies on disk).
	Records() []types.Download
	// Scrape streams swarm figures for torrents (blocks until done or ctx).
	Scrape(ctx context.Context, reqs []types.ScrapeRequest, onUpdate func(types.ScrapeUpdate))
	// Keep records a source's file as kept (downloaded whole); order ranks
	// it among its torrent's kept files (0: unranked).
	Keep(src *RankedSource, meta types.DownloadMeta, origin string, order int) error
	// Release ends the caller's interest in a record, held through origins:
	// the record and its data are deleted unless something else wants it
	// since (played, downloaded by the user), or keepComplete and it
	// finished; decided by the engine at that moment, not on the caller's
	// snapshot (review M1).
	Release(infoHash string, fileIdx int, origins []string, keepComplete bool)
	// Patch changes a record (its meta, watched).
	Patch(infoHash string, fileIdx int, patch types.DownloadPatch) error
}

// Options are a service's stores.
type Options struct {
	Memory  *RateMemory
	Ahead   *AheadMemory
	Jobs    *JobJournal
	Addons  *Addons
	Changed func() // after every published change
}

// Service runs the sessions.
type Service struct {
	host     Host
	clock    Clock
	debounce time.Duration
	memory   *RateMemory
	ahead    *AheadMemory
	journal  *JobJournal
	addons   *Addons
	changed  func()

	tests testOwners
	// Next-episode downloads whose race runs, by EpisodeKey.
	aheadChoosing map[string]aheadEpisode

	mu       sync.Mutex
	sessions map[string]*session
	seasons  map[string]*seasonSession
	jobs     map[string]*job
	stop     chan struct{}
	once     sync.Once
}

type session struct {
	id      string
	kind    string // "page" or "player"
	ctx     context.Context
	cancel  context.CancelFunc
	req     types.PlayRequest
	ranked  []*RankedTier // by live seeders, without the disk marks
	live    map[string]types.ScrapeResult
	asked   map[string]bool
	pending int
	meter   *RateMeter
	touched time.Time

	state  types.PlayState
	likely string
	run    *run
	result *types.PlayResult
	winner *RankedSource // the result's source
	owned  bool          // the winner is a test this session added
	played bool          // a play started: its winner isn't deleted
	err    string
	events []types.PlayEvent
	seq    int

	bgSig     string
	bgTimer   *time.Timer
	pageEnded bool // the page is gone; the session waits for its player
	left      bool // the page is gone; the session idles out unless it comes back
	runs      int  // runs started (their tests' owners)

	player *player            // a player session's state
	swap   *types.SwapCommand // the latest swap for its player
}

type run struct {
	key      string
	sources  string
	cancel   context.CancelFunc
	progress *Progress
	result   *RaceResult
	done     bool
	waiting  bool // the user waits on it
	remember bool
	download *job          // a download keeps its winner (download.go)
	leader   *RankedSource // played now: kept on cancel
	// Its tests' owner: one per run, so a cancelled run's clean-up can't
	// delete the tests the session's next run uses.
	owner string
}

// NewService starts the service. Close stops it.
func NewService(host Host, o Options) *Service {
	if o.Addons == nil {
		o.Addons = NewAddons(func(context.Context, string) ([]byte, error) { return nil, errors.New("no fetcher") })
	}
	s := &Service{host: host, clock: RealClock, debounce: PickDebounce, memory: o.Memory, ahead: o.Ahead, addons: o.Addons, changed: o.Changed,
		sessions: map[string]*session{}, seasons: map[string]*seasonSession{}, jobs: map[string]*job{}, stop: make(chan struct{}), journal: o.Jobs}
	s.restoreInterruptedLocked()
	go s.loop()
	return s
}

// Close ends every session. Safe to call more than once.
func (s *Service) Close() {
	s.once.Do(func() {
		s.mu.Lock()
		for id := range s.sessions {
			s.closeLocked(id)
		}
		for _, sn := range s.seasons {
			sn.cancel()
		}
		for _, j := range s.jobs {
			j.cancel()
		}
		s.mu.Unlock()
		close(s.stop)
	})
}

func (s *Service) loop() {
	t := time.NewTicker(renewEvery)
	defer t.Stop()
	w := time.NewTicker(WatchEvery)
	defer w.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			s.tick()
		case <-w.C:
			s.watchTick()
		}
	}
}

// tick re-primes kept tests and ends idle sessions.
func (s *Service) tick() {
	s.mu.Lock()
	var renew []*RankedSource
	var renewOwner []string
	var startFraction []float64
	gone := false
	now := s.clock.Now()
	for id, ss := range s.sessions {
		downloading := ss.run != nil && ss.run.download != nil
		if now.Sub(ss.touched) >= SessionIdle && !downloading {
			s.closeLocked(id)
			gone = true
			continue
		}
		if w := ss.keptTest(); w != nil {
			renew = append(renew, w)
			renewOwner = append(renewOwner, ss.run.owner)
			startFraction = append(startFraction, ss.req.StartFraction)
		}
	}
	gone = s.tickJobsLocked(now) || gone
	s.mu.Unlock()
	for i, w := range renew {
		s.owned(renewOwner[i]).Test(w, startFraction[i])
	}
	if gone {
		s.notify()
	}
}

// keptTest is the test a session holds between races: its unplayed
// winner, or the background race's.
func (ss *session) keptTest() *RankedSource {
	if ss.played {
		return nil
	}
	if r := ss.run; r != nil && r.result != nil && r.result.Owned {
		return r.result.Source
	}
	return nil
}

func (s *Service) notify() {
	if s.changed != nil {
		s.changed()
	}
}

// Update creates or updates a page's session.
func (s *Service) Update(id string, req types.PlayRequest) {
	s.mu.Lock()
	ss, ok := s.sessions[id]
	if !ok {
		ctx, cancel := context.WithCancel(context.Background())
		ss = &session{id: id, kind: "page", ctx: ctx, cancel: cancel, live: map[string]types.ScrapeResult{}, asked: map[string]bool{}, meter: NewRateMeter(), state: types.PlayIdle}
		s.sessions[id] = ss
	}
	if ss.req.VideoID != req.VideoID || ss.req.MetaID != req.MetaID {
		// Another episode: start over.
		s.abortRun(ss, nil)
		ss.result, ss.winner, ss.owned, ss.played, ss.err = nil, nil, false, false, ""
		ss.state = types.PlayIdle
	}
	if ss.left || (ss.pageEnded && ss.state == types.PlayHandoff) {
		// The page came back (a page's id is its episode's): it finds its
		// race and tests where it left them.
		ss.left, ss.pageEnded = false, false
		if ss.state == types.PlayHandoff {
			// Its player never opened the file: the page doesn't jump to
			// the player again.
			if ss.owned && ss.winner != nil {
				owner := ss.id
				if ss.run != nil {
					owner = ss.run.owner
				}
				go s.owned(owner).Drop(ss.winner)
			}
			ss.result, ss.winner, ss.owned, ss.played, ss.err = nil, nil, false, false, ""
			ss.state = types.PlayIdle
			ss.bgSig = ""
		}
	}
	ss.req = req
	ss.touched = s.clock.Now()
	ss.ranked = RankTiers(GroupByQuality(req.Groups, req.VideoID), liveOf(ss.live))
	s.scrapeLocked(ss)
	s.backgroundLocked(ss)
	s.mu.Unlock()
	s.notify()
}

func liveOf(m map[string]types.ScrapeResult) Live {
	live := Live{}
	for ih, r := range m {
		if r.Known() {
			live[ih] = r.Seeders
		}
	}
	return live
}

// scrapeLocked asks for the live counts of torrents not asked about yet,
// the likeliest picks first: each tier's sources by the add-on's figure,
// round-robin across tiers.
func (s *Service) scrapeLocked(ss *session) {
	ordered := make([][]*RankedSource, len(ss.ranked))
	rounds := 0
	for i, t := range ss.ranked {
		src := append([]*RankedSource(nil), t.Sources...)
		sort.SliceStable(src, func(a, b int) bool { return or(src[a].ListedSeeders, -1) > or(src[b].ListedSeeders, -1) })
		ordered[i] = src
		if len(src) > rounds {
			rounds = len(src)
		}
	}
	var reqs []types.ScrapeRequest
	index := map[string]int{}
	for r := 0; r < rounds; r++ {
		for _, src := range ordered {
			if r >= len(src) || ss.asked[src[r].InfoHash] {
				continue
			}
			ih := src[r].InfoHash
			if i, ok := index[ih]; ok {
				for _, tr := range src[r].Trackers {
					reqs[i].Trackers = appendNew(reqs[i].Trackers, tr)
				}
				continue
			}
			index[ih] = len(reqs)
			reqs = append(reqs, types.ScrapeRequest{InfoHash: ih, Trackers: append([]string(nil), src[r].Trackers...)})
		}
	}
	if len(reqs) == 0 {
		return
	}
	for _, r := range reqs {
		ss.asked[r.InfoHash] = true
	}
	ss.pending++
	go func() {
		s.host.Scrape(ss.ctx, reqs, func(u types.ScrapeUpdate) {
			s.mu.Lock()
			if known, ok := ss.live[u.InfoHash]; ok && known.Known() && (!u.Known() || u.Seeders < known.Seeders) {
				s.mu.Unlock()
				return
			}
			ss.live[u.InfoHash] = u.ScrapeResult
			ss.ranked = RankTiers(GroupByQuality(ss.req.Groups, ss.req.VideoID), liveOf(ss.live))
			s.backgroundLocked(ss)
			s.mu.Unlock()
			s.notify()
		})
		s.mu.Lock()
		ss.pending--
		s.backgroundLocked(ss)
		s.mu.Unlock()
		s.notify()
	}()
}

func appendNew(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// tiers is the ranking with the copies on disk.
func (s *Service) tiers(ss *session) []*RankedTier {
	return WithDisk(ss.ranked, s.host.Records(), ss.req.VideoID)
}

func findTier(tiers []*RankedTier, key string) *RankedTier {
	for _, t := range tiers {
		if t.Key == key {
			return t
		}
	}
	return nil
}

// likelyTier is the quality the page would play: the likely one, else the
// closest offered.
func likelyTier(tiers []*RankedTier, key string) *RankedTier {
	if t := findTier(tiers, key); t != nil {
		return t
	}
	return FallbackTier(tiers, key)
}

// backgroundLocked starts the likely quality's race once the ranking has
// held still for PickDebounce.
func (s *Service) backgroundLocked(ss *session) {
	tiers := s.tiers(ss)
	t := likelyTier(tiers, ss.req.Quality)
	ss.likely = ""
	if t != nil {
		ss.likely = t.Key
	}
	ready := t != nil && (t.Best != nil || ss.pending == 0 || t.Disk != nil)
	sig := ""
	if ss.req.Background && ready && !ss.played {
		sig = t.Key + "|" + ftoa(ss.req.StartFraction)
	}
	if sig == ss.bgSig {
		return
	}
	ss.bgSig = sig
	if ss.bgTimer != nil {
		ss.bgTimer.Stop()
		ss.bgTimer = nil
	}
	if sig == "" {
		return
	}
	key := t.Key
	ss.bgTimer = time.AfterFunc(s.debounce, func() {
		s.mu.Lock()
		// A race someone waits on (a download, a play) isn't replaced by a
		// background one.
		busy := ss.run != nil && !ss.run.done && (ss.run.download != nil || ss.run.waiting)
		if s.sessions[ss.id] != ss || ss.played || ss.bgSig != sig || (ss.run != nil && ss.run.key == key) || busy {
			s.mu.Unlock()
			return
		}
		s.startRunLocked(ss, key, false, false, ss.req.StartFraction)
		s.mu.Unlock()
		s.notify()
	})
}

func itoa(i int) string { return strconv.Itoa(i) }

func ftoa(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func sourcesOf(steps []Step) string {
	if len(steps) == 0 {
		return ""
	}
	ids := make([]string, len(steps[0].Sources))
	for i, src := range steps[0].Sources {
		ids[i] = sourceKey(src)
	}
	return strings.Join(ids, ",")
}

// startRunLocked starts a race from a quality, replacing any running one.
func (s *Service) startRunLocked(ss *session, key string, waiting, remember bool, startFraction float64) *run {
	return s.startStepsLocked(ss, key, QualitySteps(s.tiers(ss), key, ss.req.AvoidDV5), waiting, remember, startFraction)
}

func firstOr0(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	return d[0]
}

func (s *Service) startStepsLocked(ss *session, key string, steps []Step, waiting, remember bool, startFraction float64, stepTimeout ...time.Duration) *run {
	if len(steps) == 0 {
		return nil
	}
	s.abortRun(ss, nil)
	ctx, cancel := context.WithCancel(ss.ctx)
	ss.runs++
	r := &run{key: key, sources: sourcesOf(steps), cancel: cancel, waiting: waiting, remember: remember, owner: ss.id + "#" + itoa(ss.runs)}
	ss.run = r
	opts := RaceOptions{
		Steps: steps, StartFraction: startFraction, Runtime: ss.req.Runtime, StepTimeout: firstOr0(stepTimeout), KeepFallback: len(stepTimeout) > 0,
		Meter: ss.meter, Memory: s.memory, Clock: s.clock,
		Keep: func() *RankedSource {
			s.mu.Lock()
			defer s.mu.Unlock()
			return r.leader
		},
		OnProgress: func(p Progress) {
			s.mu.Lock()
			r.progress = &p
			s.mu.Unlock()
			s.notify()
		},
		OnStepDown: func(from Step, best *float64, to Step) {
			s.mu.Lock()
			ss.event(types.PlayEvent{Kind: "step-down", From: from.Label, To: to.Label, Best: finite(best)})
			s.mu.Unlock()
		},
	}
	go func() {
		res, err := Race(ctx, s.owned(r.owner), opts)
		s.mu.Lock()
		r.done = true
		s.downloadRaceDoneLocked(r, res, err)
		if err == nil {
			r.result = res
			if r.waiting && ss.run == r {
				s.finishLocked(ss, res.Source, res.Step.Key, res.Step.Label, r.remember && res.Step.Match == MatchExact, res)
			}
		} else if r.waiting && ss.run == r && !errors.Is(err, context.Canceled) {
			ss.state, ss.err = types.PlayFailed, err.Error()
		}
		s.mu.Unlock()
		s.notify()
	}()
	return r
}

// abortRun cancels the running race (keeping leader's test). A finished
// race's winner nobody plays is deleted.
func (s *Service) abortRun(ss *session, leader *RankedSource) {
	r := ss.run
	if r == nil {
		return
	}
	s.cancelDownloadLocked(r)
	ss.run = nil
	r.leader = leader
	r.cancel()
	if res := r.result; res != nil && res.Owned && res.Source != leader && res.Source != ss.winner {
		go s.owned(r.owner).Drop(res.Source)
	}
}

func (ss *session) event(e types.PlayEvent) {
	ss.seq++
	e.Seq = ss.seq
	ss.events = append(ss.events, e)
	if len(ss.events) > maxEvents {
		ss.events = ss.events[len(ss.events)-maxEvents:]
	}
}

func finite(r *float64) *float64 {
	if r == nil || math.IsInf(*r, 0) || math.IsNaN(*r) {
		return nil
	}
	return r
}

// finishLocked hands a source to the player.
func (s *Service) finishLocked(ss *session, src *RankedSource, key, label string, remember bool, res *RaceResult) {
	ss.played = true
	ss.winner = src
	ss.owned = res != nil && res.Owned
	result := &types.PlayResult{Source: *src, Step: key, Label: label, Remember: remember}
	if res != nil {
		result.Ratio = finite(res.Ratio)
		result.Weak = res.Weak
	}
	if src.OnDisk != nil {
		ss.event(types.PlayEvent{Kind: "on-disk", Size: src.OnDisk})
	} else if res != nil && res.Weak {
		ss.event(types.PlayEvent{Kind: "weak", Size: src.Size, Ratio: finite(res.Ratio)})
	}
	// The rate measured feeds the rate memory and the start hold.
	rate := ss.meter.Rate(src.InfoHash)
	need := Need(NeedInput{Size: src.Size, Runtime: ss.req.Runtime, StartFraction: ss.req.StartFraction})
	if rate != nil && need != nil && *need > 0 {
		s.memory.Remember(src.InfoHash, *rate / *need)
		result.Hold = src.OnDisk == nil && ShouldHold(*rate, *need)
	}
	ss.result = result
	ss.state = types.PlayHandoff
}

// Command runs a user's action.
func (s *Service) Command(id string, cmd types.PlayCommand) error {
	s.mu.Lock()
	defer func() {
		s.mu.Unlock()
		s.notify()
	}()
	ss, ok := s.sessions[id]
	if !ok {
		return ErrNoSession
	}
	ss.touched = s.clock.Now()
	switch cmd.Action {
	case types.PlayActionPlay:
		return s.playLocked(ss, cmd.Tier, cmd.Remember)
	case types.PlayActionDownload:
		return s.downloadLocked(ss, cmd.Job, cmd.Tier, cmd.File, s.host.Records())
	case types.PlayActionLeader:
		r := ss.run
		if r == nil || r.progress == nil || r.progress.Leader == nil {
			return ErrNoLeader
		}
		leader := r.progress.Leader.Source
		if j := r.download; j != nil {
			// "Download the fastest now".
			r.download = nil
			// This race's measurement only: a remembered rate isn't one.
			rate := ss.meter.Rate(leader.InfoHash)
			s.abortRun(ss, leader)
			go s.keepDownload(j, leader, rate, false)
			return nil
		}
		s.abortRun(ss, leader)
		s.finishLocked(ss, leader, r.key, labelOf(s.tiers(ss), r.key), true, nil)
		return nil
	case types.PlayActionCancel:
		if r := ss.run; r != nil && r.download != nil && r.waiting {
			// A play riding the download's race stops waiting; the download
			// goes on.
			r.waiting, ss.played = false, false
			ss.state = types.PlayIdle
			return nil
		}
		s.cancelDownloadLocked(ss.run)
		s.abortRun(ss, nil)
		ss.played, ss.result, ss.winner, ss.err = false, nil, nil, ""
		ss.state = types.PlayIdle
		ss.bgSig = ""
		s.backgroundLocked(ss)
		return nil
	case types.PlayActionOpened:
		if w := ss.winner; w != nil && w.InfoHash == strings.ToLower(cmd.InfoHash) && (w.FileIdx == nil || *w.FileIdx == cmd.FileIdx) {
			ss.state = types.PlayPlaying
			if ss.pageEnded {
				// Its player has it now; the page is gone.
				s.closeLocked(id)
			}
		}
		return nil
	}
	return errors.New("unknown action")
}

func labelOf(tiers []*RankedTier, key string) string {
	if t := findTier(tiers, key); t != nil {
		return t.Label
	}
	return key
}

// playLocked plays a quality: its copy on disk directly; else the race for
// it (the background one when it started from this quality and its sources
// still stand).
func (s *Service) playLocked(ss *session, key string, remember bool) error {
	tiers := s.tiers(ss)
	t := findTier(tiers, key)
	if t == nil || len(t.Sources) == 0 {
		return ErrNoTier
	}
	ss.err = ""
	if t.Disk != nil {
		s.abortRun(ss, nil)
		s.finishLocked(ss, t.Disk, key, t.Label, remember, nil)
		return nil
	}
	if r := ss.run; r != nil && r.download != nil && !r.done && r.key != key {
		// The episode's download is choosing its source: starting another
		// race would cancel it without a word.
		return ErrDownloadChoosing
	}
	ss.played = true
	r := ss.run
	if r == nil || r.key != key || (r.result == nil && (r.done || r.sources != sourcesOf(QualitySteps(tiers, key, ss.req.AvoidDV5)))) {
		r = s.startRunLocked(ss, key, true, remember, ss.req.StartFraction)
		if r == nil {
			ss.played = false
			return ErrNoTier
		}
	}
	r.waiting, r.remember = true, remember
	if r.result != nil {
		res := r.result
		s.finishLocked(ss, res.Source, res.Step.Key, res.Step.Label, remember && res.Step.Match == MatchExact, res)
		return nil
	}
	ss.state = types.PlayPicking
	return nil
}

// End says a session's page is gone. A page's session stays until it idles
// out (SessionIdle), so a page that comes back finds its race and tests (a
// page's id is its episode's): a race the user waited on stops waiting, so
// nothing plays by itself. A handed-off session stays until its player
// opens the file. Other sessions close.
func (s *Service) End(id string) {
	s.mu.Lock()
	ss, ok := s.sessions[id]
	if ok && ss.kind == "page" {
		if ss.state == types.PlayHandoff {
			ss.pageEnded = true
		} else {
			ss.left = true
			if r := ss.run; r != nil && r.waiting {
				r.waiting, ss.played = false, false
				ss.state = types.PlayIdle
			}
		}
		s.mu.Unlock()
		s.notify()
		return
	}
	if ok {
		s.closeLocked(id)
	}
	s.mu.Unlock()
	s.notify()
}

func (s *Service) closeLocked(id string) {
	ss := s.sessions[id]
	delete(s.sessions, id)
	if ss.bgTimer != nil {
		ss.bgTimer.Stop()
	}
	s.abortRun(ss, nil)
	ss.cancel()
	if ss.player != nil && ss.player.cancelRace != nil {
		ss.player.cancelRace()
	}
	s.tests.forgetSession(id)
}

// Snapshot is every session as published.
func (s *Service) Snapshot() map[string]types.PlaySession {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]types.PlaySession, len(s.sessions))
	for id, ss := range s.sessions {
		tiers := s.tiers(ss)
		if tiers == nil {
			tiers = []*RankedTier{}
		}
		p := types.PlaySession{ID: id, Kind: ss.kind, Swap: ss.swap, MetaID: ss.req.MetaID, VideoID: ss.req.VideoID, State: ss.state, Tiers: tiers, Settled: ss.pending == 0,
			Likely: ss.likely, Result: ss.result, Error: ss.err, Events: append([]types.PlayEvent{}, ss.events...)}
		if r := ss.run; r != nil && !r.done {
			p.Race = raceView(r, labelOf(p.Tiers, r.key))
			switch {
			case r.download != nil:
				p.Race.Outcome = "download"
			case r.waiting && ss.state == types.PlayPicking:
				p.Race.Outcome = "play"
			}
		}
		out[id] = p
	}
	return out
}

func raceView(r *run, label string) *types.RaceView {
	v := &types.RaceView{Tier: r.key, Label: label, Steps: []types.StepView{}, Candidates: []types.CandidateView{}, Margin: Margin}
	if r.progress == nil {
		return v
	}
	for _, st := range r.progress.Steps {
		v.Steps = append(v.Steps, types.StepView{Key: st.Key, Label: st.Label, Result: string(st.Result), Best: finite(st.Best)})
	}
	for _, c := range r.progress.Candidates {
		v.Candidates = append(v.Candidates, types.CandidateView{ID: c.ID, InfoHash: c.Source.InfoHash, FileIdx: c.Source.FileIdx, Size: c.Source.Size,
			Seeders: c.Source.Seeders, Need: c.Need, Rate: c.Rate, Ratio: finite(c.Ratio), Live: c.Live, Healthy: c.Ratio != nil && *c.Ratio >= Margin})
	}
	if r.progress.Leader != nil {
		v.Leader = r.progress.Leader.ID
	}
	return v
}
