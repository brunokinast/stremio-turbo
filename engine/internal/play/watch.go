package play

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// Player sessions: while an episode plays, its player reports the facts
// (PUT /play/{id}/player) and the engine does the rest on a WatchEvery
// tick, so every client gets the same behaviour:
//
//   - names the played file's record with its episode (the engine records a
//     played file without knowing which episode it is), and marks it
//     watched past WatchedAt;
//   - the Next slot: after PlanAfter of steady playback, the next episode
//     is raced and kept (origin "next"), so it later plays from disk. Its
//     time is what's left of this episode plus its own runtime. It is
//     watched; a download unhealthy for UnhealthyFor is replaced by a new
//     race that skips it;
//   - the swap: the file playing is watched the same way (not before
//     PlanAfter, nor within EndMargin of the end); unhealthy for
//     UnhealthyFor, a race from the current position (skipping the torrent
//     playing) finds a healthy source, and the player replaces its file
//     (a SwapCommand) where the player can (CanSwap). The player's buffer
//     counts too: SafeBuffer ahead is healthy whatever the rate, and a
//     stall while the download is unhealthy swaps at once.
const (
	WatchEvery   = 10 * time.Second
	UnhealthyFor = 30 * time.Second
	PlanAfter    = 60.0 // seconds of steady playback
	EndMargin    = 180.0
	SafeBuffer   = 60.0 // seconds buffered ahead
	WatchedAt    = 0.9
	rateWindow   = 30 * time.Second
	rateMinSpan  = 15 * time.Second
	// The old file is deleted this long after a swap (once the player has
	// closed it: a record deleted while read keeps its data).
	swapRelease = 5 * time.Second
)

// windowRate is a download's rate from its bytes on disk over the last
// rateWindow (a stalled download reads 0, unlike RateMeter, which counts
// only intervals that moved).
type windowRate struct{ samples []sample }

func (w *windowRate) add(at time.Time, bytes int64) {
	if n := len(w.samples); n > 0 && bytes < w.samples[n-1].bytes {
		w.samples = nil // deleted or replaced: start over
	}
	w.samples = append(w.samples, sample{at: at, bytes: bytes})
	for len(w.samples) > 2 && at.Sub(w.samples[1].at) >= rateWindow {
		w.samples = w.samples[1:]
	}
}

func (w *windowRate) rate() *float64 {
	if len(w.samples) == 0 {
		return nil
	}
	first, last := w.samples[0], w.samples[len(w.samples)-1]
	span := last.at.Sub(first.at)
	if span < rateMinSpan {
		return nil
	}
	v := float64(last.bytes-first.bytes) / span.Seconds()
	return &v
}

// healthWatch is true once a source has been unhealthy UnhealthyFor in a
// row; a healthy check resets it, an unknown one leaves it.
type healthWatch struct{ since *time.Time }

func (h *healthWatch) observe(at time.Time, healthy *bool) bool {
	if healthy == nil {
		return false
	}
	if *healthy {
		h.since = nil
		return false
	}
	if h.since == nil {
		t := at
		h.since = &t
	}
	if at.Sub(*h.since) >= UnhealthyFor {
		h.since = nil
		return true
	}
	return false
}

type watched struct {
	key    string
	rate   windowRate
	health healthWatch
}

func watchOf(w **watched, key string) *watched {
	if *w == nil || (*w).key != key {
		*w = &watched{key: key}
	}
	return *w
}

type fileRef struct {
	InfoHash string
	FileIdx  int
}

func (f fileRef) key() string { return f.InfoHash + ":" + itoa(f.FileIdx) }

// player is a player session's state.
type player struct {
	facts      types.PlayerFacts
	factsAt    time.Time
	coreFile   string   // the file core opened, as last reported
	playing    *fileRef // the file playing (core's, until a swap)
	steady     float64  // seconds of steady playback of it
	named      string
	marked     string
	nextWatch  *watched
	nowWatch   *watched
	nextBusy   bool
	nowBusy    bool
	swapSeq    int
	cancelRace context.CancelFunc
}

func healthOf(rate, need *float64) *bool {
	if rate == nil || need == nil {
		return nil
	}
	h := IsHealthy(rate, need)
	return &h
}

func isAutomatic(d types.Download) bool {
	for _, o := range d.Origins {
		if o != "picker" && o != "play" && o != "next" {
			return false
		}
	}
	return true
}

func findRecord(records []types.Download, ih string, idx int) *types.Download {
	for i := range records {
		if records[i].InfoHash == ih && records[i].FileIdx == idx {
			return &records[i]
		}
	}
	return nil
}

// Report takes a player's facts, creating its session.
func (s *Service) Report(id string, f types.PlayerFacts) {
	s.mu.Lock()
	ss, ok := s.sessions[id]
	if !ok {
		ctx, cancel := context.WithCancel(context.Background())
		ss = &session{id: id, kind: "player", ctx: ctx, cancel: cancel, live: map[string]types.ScrapeResult{}, asked: map[string]bool{}, meter: NewRateMeter(), state: types.PlayPlaying}
		s.sessions[id] = ss
	}
	if ss.player == nil {
		ss.player = &player{}
	}
	p := ss.player
	now := s.clock.Now()
	ss.touched = now
	ss.req.MetaID, ss.req.VideoID = f.MetaID, f.VideoID
	f.InfoHash = strings.ToLower(f.InfoHash)
	core := ""
	if f.InfoHash != "" && f.FileIdx != nil {
		core = f.VideoID + "|" + fileRef{f.InfoHash, *f.FileIdx}.key()
	}
	if core != p.coreFile || f.VideoID != p.facts.VideoID {
		// Another file or episode: start over with core's.
		p.coreFile, p.steady, p.nowWatch, p.nextWatch = core, 0, nil, nil
		p.playing = nil
		if core != "" {
			p.playing = &fileRef{f.InfoHash, *f.FileIdx}
		}
		if p.cancelRace != nil {
			p.cancelRace()
		}
	} else if prev := p.facts; prev.Time != nil && f.Time != nil && !f.Paused {
		// Steady playback: the position moving forward by about the wall
		// time passed (a seek jumps further and doesn't count).
		dt, wall := *f.Time-*prev.Time, float64(now.Sub(p.factsAt).Milliseconds())
		if dt > 0 && dt <= wall*2+1000 {
			p.steady += math.Min(dt, wall) / 1000
		}
	}
	p.facts, p.factsAt = f, now
	s.mu.Unlock()
	s.recordFacts(ss)
	s.notify()
}

// recordFacts names the playing file's record and marks it watched.
func (s *Service) recordFacts(ss *session) {
	s.mu.Lock()
	p := ss.player
	f := p.facts
	file := p.playing
	var name, mark bool
	if file != nil && f.Time != nil && *f.Time > 0 && p.named != file.key()+f.VideoID {
		name = true
	}
	if file != nil && f.Time != nil && f.Duration != nil && *f.Duration > 0 && *f.Time / *f.Duration >= WatchedAt && p.marked != file.key() {
		mark = true
	}
	s.mu.Unlock()
	if name {
		meta := types.DownloadMeta{MetaID: f.MetaID, VideoID: f.VideoID, Type: f.Type, Name: f.Name, Poster: f.Poster}
		if e := f.Episode; e != nil {
			meta.Season, meta.Episode, meta.Title = e.Season, e.Episode, e.Title
		}
		if s.host.Patch(file.InfoHash, file.FileIdx, types.DownloadPatch{Meta: &meta}) == nil {
			s.mu.Lock()
			p.named = file.key() + f.VideoID
			s.mu.Unlock()
		}
	}
	if mark {
		watched := true
		if s.host.Patch(file.InfoHash, file.FileIdx, types.DownloadPatch{Watched: &watched}) == nil {
			s.mu.Lock()
			p.marked = file.key()
			s.mu.Unlock()
		}
	}
}

// watchTick runs every player session's Next slot and swap watch.
func (s *Service) watchTick() {
	s.mu.Lock()
	var players []*session
	for _, ss := range s.sessions {
		if ss.player != nil {
			players = append(players, ss)
		}
	}
	s.mu.Unlock()
	if len(players) == 0 {
		return
	}
	records := s.host.Records()
	for _, ss := range players {
		s.watchNext(ss, records)
		s.watchNow(ss, records)
	}
}

func episodeMeta(f types.PlayerFacts, e *types.Episode) types.DownloadMeta {
	return types.DownloadMeta{MetaID: f.MetaID, VideoID: e.ID, Type: f.Type, Name: f.Name, Poster: f.Poster, Season: e.Season, Episode: e.Episode, Title: e.Title}
}

// slotRecord is the Next record of an episode: the kept record named for
// it, else the one remembered for it.
func (s *Service) slotRecord(records []types.Download, metaID, videoID string) *types.Download {
	for i := range records {
		d := &records[i]
		if d.Kind == types.DownloadKept && d.Meta != nil && d.Meta.MetaID == metaID && d.Meta.VideoID == videoID {
			return d
		}
	}
	if e := s.ahead.Get(metaID, videoID); e != nil && e.InfoHash != "" {
		if d := findRecord(records, e.InfoHash, e.FileIdx); d != nil && d.Kind == types.DownloadKept {
			return d
		}
	}
	return nil
}

func (s *Service) watchNext(ss *session, records []types.Download) {
	s.mu.Lock()
	p := ss.player
	f := p.facts
	if !f.Ahead || p.nextBusy || f.Type != "series" || f.Next == nil || f.Time == nil || f.Duration == nil || *f.Duration <= 0 || p.steady < PlanAfter {
		s.mu.Unlock()
		return
	}
	next := *f.Next
	if e := s.ahead.Get(f.MetaID, next.ID); e != nil && e.Cancelled {
		s.mu.Unlock()
		return
	}
	// The time it has: what's left of this episode plus its own runtime.
	seconds := math.Max(0, (*f.Duration-*f.Time)/1000) + *f.Duration/1000
	record := s.slotRecord(records, f.MetaID, next.ID)
	if record == nil {
		p.nextBusy = true
		s.mu.Unlock()
		go s.fillNext(ss, f, next, records, nil, nil)
		return
	}
	// On disk, paused, or the user's own download (never replaced).
	if record.Phase == types.DownloadPhaseComplete || record.State == types.DownloadPaused || !isAutomatic(*record) {
		p.nextWatch = nil
		s.mu.Unlock()
		return
	}
	w := watchOf(&p.nextWatch, fileRef{record.InfoHash, record.FileIdx}.key())
	now := s.clock.Now()
	w.rate.add(now, record.BytesCompleted)
	rate := w.rate.rate()
	size := float64(record.Size)
	need := Need(NeedInput{Size: &size, Completed: float64(record.BytesCompleted), Runtime: &seconds})
	replace := w.health.observe(now, healthOf(rate, need))
	if replace {
		p.nextBusy = true
	}
	s.mu.Unlock()
	if replace {
		old := *record
		go s.fillNext(ss, f, next, records, &old, finite(HealthRatio(rate, need)))
	}
}

// fillNext races the next episode's sources and keeps the winner;
// replacing is the record found too slow (deleted once its replacement is
// kept).
func (s *Service) fillNext(ss *session, f types.PlayerFacts, next types.Episode, records []types.Download, replacing *types.Download, oldRatio *float64) {
	defer func() {
		s.mu.Lock()
		ss.player.nextBusy = false
		s.mu.Unlock()
	}()
	ep := &types.Episode{ID: next.ID, Season: next.Season, Episode: next.Episode, Title: next.Title}
	slow := map[string]bool{}
	if e := s.ahead.Get(f.MetaID, next.ID); e != nil {
		for _, ih := range e.Slow {
			slow[ih] = true
		}
	}
	if replacing != nil {
		slow[replacing.InfoHash] = true
	}
	steps := QualitySteps(EpisodeTiers(s.addons.Streams(ss.ctx, f.Type, next.ID), records, next.ID, slow), f.Quality, f.AvoidDV5)
	if len(steps) == 0 {
		if replacing == nil {
			s.say(ss, types.PlayEvent{Kind: types.EventAheadNone, Episode: ep})
		}
		return
	}
	seconds := math.Max(0, (*f.Duration-*f.Time)/1000) + *f.Duration/1000
	playing := f.InfoHash
	host := s.owned("next:" + ss.id)
	// The episode is choosing: a ⬇ waits, and it shows (episodes).
	aheadKey := types.VideoKey(f.MetaID, next.ID)
	s.mu.Lock()
	if s.aheadChoosing == nil {
		s.aheadChoosing = map[string]aheadEpisode{}
	}
	s.aheadChoosing[aheadKey] = aheadEpisode{metaID: f.MetaID, videoID: next.ID, typ: f.Type, name: f.Name, season: next.Season, episode: next.Episode}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.aheadChoosing, aheadKey)
		s.mu.Unlock()
		s.notify()
	}()
	res, err := Race(ss.ctx, host, RaceOptions{Steps: steps, Runtime: &seconds, Memory: s.memory, Clock: s.clock,
		Trusted: func(src *RankedSource) bool { return src.InfoHash == playing }})
	if err != nil {
		if ss.ctx.Err() == nil {
			plog().Info("next episode's race failed", "err", err)
			s.say(ss, types.PlayEvent{Kind: types.EventAheadFailed, Episode: ep, Reason: types.JobReasonNoSource})
		}
		return
	}
	src := res.Source
	if src.FileIdx == nil {
		return
	}
	// A replacement that isn't healthy either only goes in when it's faster.
	if replacing != nil && res.Weak && ratioOr0(res.Ratio) <= ratioOr0(oldRatio) {
		if res.Owned && !(src.InfoHash == replacing.InfoHash && *src.FileIdx == replacing.FileIdx) {
			host.Drop(src)
		}
		return
	}
	meta := episodeMeta(f, ep)
	meta.Quality = res.Step.Label
	if err := s.host.Keep(src, meta, "next", 0); err != nil {
		plog().Info("next episode couldn't be kept", "err", err)
		s.say(ss, types.PlayEvent{Kind: types.EventAheadFailed, Episode: ep, Reason: keepReason(err)})
		return
	}
	slowList := make([]string, 0, len(slow))
	for ih := range slow {
		slowList = append(slowList, ih)
	}
	s.ahead.Put(f.MetaID, next.ID, AheadEntry{InfoHash: src.InfoHash, FileIdx: *src.FileIdx, Slow: slowList})
	s.mu.Lock()
	ss.player.nextWatch = nil
	s.mu.Unlock()
	size := src.Size
	if src.OnDisk != nil {
		size = src.OnDisk
	}
	ev := types.PlayEvent{Episode: ep, Quality: res.Step.Label, Size: size, Ratio: finite(res.Ratio)}
	switch {
	case replacing != nil:
		s.host.Release(replacing.InfoHash, replacing.FileIdx, replacing.Origins, false)
		old := float64(replacing.Size)
		ev.Kind, ev.OldSize, ev.OldRatio = types.EventAheadReplaced, &old, oldRatio
	case src.OnDisk != nil:
		ev.Kind = types.EventAheadOnDisk
	case res.Weak:
		ev.Kind = types.EventAheadWeak
	default:
		ev.Kind, ev.Lower = types.EventAheadQueued, res.Step.Match == MatchLower
	}
	s.say(ss, ev)
}

func (s *Service) say(ss *session, e types.PlayEvent) {
	s.mu.Lock()
	ss.event(e)
	s.mu.Unlock()
	s.notify()
}

func (s *Service) watchNow(ss *session, records []types.Download) {
	s.mu.Lock()
	p := ss.player
	f := p.facts
	cur := p.playing
	if !f.CanSwap || p.nowBusy || cur == nil || f.Time == nil || f.Duration == nil || *f.Duration <= 0 || f.Paused || p.steady < PlanAfter || (*f.Duration-*f.Time)/1000 < EndMargin {
		s.mu.Unlock()
		return
	}
	record := findRecord(records, cur.InfoHash, cur.FileIdx)
	if record == nil || record.Phase == types.DownloadPhaseComplete {
		s.mu.Unlock()
		return
	}
	w := watchOf(&p.nowWatch, cur.key())
	now := s.clock.Now()
	w.rate.add(now, record.BytesCompleted)
	rate := w.rate.rate()
	size, runtime := float64(record.Size), *f.Duration/1000
	need := Need(NeedInput{Size: &size, Completed: float64(record.BytesCompleted), Runtime: &runtime, StartFraction: *f.Time / *f.Duration})
	healthy := healthOf(rate, need)
	if f.Buffered != nil && *f.Buffered >= SafeBuffer*1000 {
		yes := true
		healthy = &yes
	}
	swap := w.health.observe(now, healthy)
	// A stall the player already shows doesn't wait out UnhealthyFor.
	if f.Buffering && healthy != nil && !*healthy {
		swap = true
	}
	if swap {
		p.nowBusy = true
	}
	s.mu.Unlock()
	if swap {
		old := *record
		go s.swap(ss, f, *cur, finite(HealthRatio(rate, need)), old, records)
	}
}

// swap races the episode's other sources from the current position and,
// when one beats the file playing, tells the player to replace it.
func (s *Service) swap(ss *session, f types.PlayerFacts, cur fileRef, ratio *float64, old types.Download, records []types.Download) {
	defer func() {
		s.mu.Lock()
		ss.player.nowBusy = false
		s.mu.Unlock()
	}()
	steps := QualitySteps(EpisodeTiers(s.addons.Streams(ss.ctx, f.Type, f.VideoID), records, f.VideoID, map[string]bool{cur.InfoHash: true}), f.Quality, f.AvoidDV5)
	if len(steps) == 0 {
		return
	}
	runtime := *f.Duration / 1000
	host := s.owned("swap:" + ss.id)
	res, err := Race(ss.ctx, host, RaceOptions{Steps: steps, StartFraction: *f.Time / *f.Duration, Runtime: &runtime, Memory: s.memory, Clock: s.clock})
	if err != nil {
		return
	}
	src := res.Source
	s.mu.Lock()
	p := ss.player
	still := p.playing != nil && *p.playing == cur && p.facts.VideoID == f.VideoID
	if !still || src.FileIdx == nil || (res.Weak && ratioOr0(res.Ratio) <= ratioOr0(ratio)) {
		s.mu.Unlock()
		if res.Owned && src.FileIdx != nil {
			host.Drop(src)
		}
		return
	}
	p.swapSeq++
	ss.swap = &types.SwapCommand{Seq: p.swapSeq, InfoHash: src.InfoHash, FileIdx: *src.FileIdx}
	p.playing = &fileRef{src.InfoHash, *src.FileIdx}
	p.nowWatch, p.steady = nil, 0
	size := src.Size
	if src.OnDisk != nil {
		size = src.OnDisk
	}
	ss.event(types.PlayEvent{Kind: types.EventSwitched, Quality: res.Step.Label, Size: size, Ratio: finite(res.Ratio), OldRatio: ratio})
	s.mu.Unlock()
	s.notify()
	if old.Phase != types.DownloadPhaseComplete && isAutomatic(old) {
		time.AfterFunc(swapRelease, func() { s.host.Release(old.InfoHash, old.FileIdx, old.Origins, true) })
	}
}

// CancelAhead marks an episode's Next download deleted by the user, so it
// isn't started again by itself.
func (s *Service) CancelAhead(metaID, videoID string) { s.ahead.Cancel(metaID, videoID) }

// SetAddons replaces the add-on list background modes ask for streams.
func (s *Service) SetAddons(list []types.Addon) { s.addons.Set(list) }
