// Stremio Turbo: the play service's types (internal/play): the streams a
// client posts, the ranked sources, and the sessions the state feed
// publishes under "playback".

package types

import (
	"encoding/json"
	"strings"
)

// Stream is the part of a Stremio stream object smart play reads.
type Stream struct {
	Name          string         `json:"name,omitempty"`
	Title         string         `json:"title,omitempty"`
	Description   string         `json:"description,omitempty"`
	InfoHash      *string        `json:"infoHash,omitempty"`
	FileIdx       *int           `json:"fileIdx,omitempty"`
	Announce      []string       `json:"announce,omitempty"`
	BehaviorHints *BehaviorHints `json:"behaviorHints,omitempty"`
	DeepLinks     *DeepLinks     `json:"deepLinks,omitempty"`
	Progress      *float64       `json:"progress,omitempty"`
}

type BehaviorHints struct {
	VideoSize *float64 `json:"videoSize,omitempty"`
}

type DeepLinks struct {
	Player string `json:"player,omitempty"`
}

// StreamGroup is one add-on's streams (core's shape; only the add-on's name
// is read).
type StreamGroup struct {
	Addon   StreamAddon `json:"addon"`
	Streams []Stream    `json:"streams"`
}

type StreamAddon struct {
	Manifest StreamAddonManifest `json:"manifest"`
}

type StreamAddonManifest struct {
	Name string `json:"name"`
}

// StreamSource is one torrent file a quality offers.
type StreamSource struct {
	Stream        Stream   `json:"stream"`
	AddonName     string   `json:"addonName"`
	InfoHash      string   `json:"infoHash"`
	FileIdx       *int     `json:"fileIdx"`
	Trackers      []string `json:"trackers" ts:"string[]"`
	ListedSeeders *int     `json:"listedSeeders"` // the add-on's (often stale) figure
	Size          *float64 `json:"size"`
}

// RankedSource is a source with what the engine knows of it.
type RankedSource struct {
	StreamSource
	Seeders *int     `json:"seeders"` // live, nil while unknown
	OnDisk  *float64 `json:"onDisk"`  // its size when all of it is on disk
}

// RankedTier is a quality's sources ordered by live seeders.
type RankedTier struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Sources  []*RankedSource `json:"sources" ts:"RankedSource[]"`
	Best     *int            `json:"best"`
	Weak     bool            `json:"weak"`
	Progress *float64        `json:"progress"`
	Disk     *RankedSource   `json:"disk"` // the largest source all on disk
}

// PlayRequest is a page's input to its session (PUT /play/{id}): the
// episode, core's streams for it, and where and in which quality it would
// start.
type PlayRequest struct {
	MetaID        string        `json:"metaId"`
	VideoID       string        `json:"videoId"`
	Groups        []StreamGroup `json:"groups"`
	StreamsDone   bool          `json:"streamsDone,omitempty"` // every add-on has answered
	StartFraction float64       `json:"startFraction,omitempty"`
	Runtime       *float64      `json:"runtime,omitempty"` // seconds
	// The likely quality (the show's remembered one, else the last played).
	Quality  string        `json:"quality,omitempty"`
	AvoidDV5 bool          `json:"avoidDV5,omitempty"`
	Meta     *DownloadMeta `json:"meta,omitempty"`
	// Race the likely quality in the background, so Play is instant.
	Background bool `json:"background,omitempty"`
}

// PlayCommand is a user's action on a session (POST /play/{id}).
type PlayCommand struct {
	Action PlayAction `json:"action"`
	Tier   string     `json:"tier,omitempty"` // play: the quality
	// play: a healthy pick of exactly this quality becomes the remembered one.
	Remember bool `json:"remember,omitempty"`
	// opened: the file the player opened.
	InfoHash string `json:"infoHash,omitempty"`
	FileIdx  int    `json:"fileIdx,omitempty"`
	// download: the source to keep (a source's ⬇; none: the quality's race
	// picks), and the download's id (its job).
	File *FileRef `json:"file,omitempty"`
	Job  string   `json:"job,omitempty"`
}

type PlayAction string

const (
	PlayActionPlay   PlayAction = "play"   // play a quality
	PlayActionLeader PlayAction = "leader" // play the race's leader now
	PlayActionCancel PlayAction = "cancel" // stop waiting
	PlayActionOpened PlayAction = "opened" // the player opened the result
	// Download the episode: the quality's race keeps its winner (or File).
	PlayActionDownload PlayAction = "download"
)

// PlayState is where a session is.
type PlayState string

const (
	PlayIdle    PlayState = "idle"    // the page is open; nothing asked yet
	PlayPicking PlayState = "picking" // the user waits on a race
	PlayHandoff PlayState = "handoff" // chosen: the player is to open it
	PlayPlaying PlayState = "playing" // the player opened it
	PlayFailed  PlayState = "failed"
)

// PlaySession is one episode page's smart play, or a player's.
type PlaySession struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind" ts:"'page' | 'player'"`
	MetaID  string    `json:"metaId"`
	VideoID string    `json:"videoId"`
	State   PlayState `json:"state"`
	// The qualities, ranked by live seeders, with the copies on disk.
	Tiers []*RankedTier `json:"tiers" ts:"RankedTier[]"`
	// Every live count has come in.
	Settled bool `json:"settled"`
	// The quality the likely one resolved to (the closest offered).
	Likely string      `json:"likely,omitempty"`
	Race   *RaceView   `json:"race,omitempty"`   // while a race runs
	Result *PlayResult `json:"result,omitempty"` // from handoff
	Error  string      `json:"error,omitempty"`
	// Player: replace the file now (the latest command; Seq grows).
	Swap *SwapCommand `json:"swap,omitempty"`
	// What a client says out loud, oldest first (the last few).
	Events []PlayEvent `json:"events" ts:"PlayEvent[]"`
}

// RaceView is a race in progress.
type RaceView struct {
	Tier       string          `json:"tier"`
	Label      string          `json:"label"`
	Steps      []StepView      `json:"steps" ts:"StepView[]"`
	Candidates []CandidateView `json:"candidates" ts:"CandidateView[]"`
	Leader     string          `json:"leader,omitempty"` // a candidate's id
	// A candidate is healthy at Margin times its need (the race bar's tick).
	Margin float64 `json:"margin"`
	// What its winner is for: play (the user waits to watch), download
	// (kept), or "" (the page's background race).
	Outcome string `json:"outcome,omitempty" ts:"'play' | 'download' | ''"`
}

type StepView struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Result string   `json:"result" ts:"'testing' | 'healthy' | 'too-slow'"`
	Best   *float64 `json:"best"`
}

// CandidateView is one source in a race. Ratio is rate / need (null while
// unknown, and for a file on disk, whose need is 0).
type CandidateView struct {
	ID       string   `json:"id"`
	InfoHash string   `json:"infoHash"`
	FileIdx  *int     `json:"fileIdx"`
	Size     *float64 `json:"size"`
	Seeders  *int     `json:"seeders"`
	Need     *float64 `json:"need"`
	Rate     *float64 `json:"rate"`
	Ratio    *float64 `json:"ratio"`
	Live     bool     `json:"live"`    // measured now, not remembered
	Healthy  bool     `json:"healthy"` // its rate covers Margin times its need
}

// PlayResult is the source a session plays.
type PlayResult struct {
	Source RankedSource `json:"source"`
	Step   string       `json:"step"`
	Label  string       `json:"label"`
	Ratio  *float64     `json:"ratio"` // null on disk or unmeasured
	// No quality had a healthy source: the healthiest seen plays.
	Weak bool `json:"weak"`
	// The user's quality, played: it becomes the remembered one.
	Remember bool `json:"remember"`
	// Start held until a buffer builds (it only just keeps up).
	Hold bool `json:"hold"`
}

// PlayEvent is something a client says out loud (a toast). Page sessions:
// step-down (from, to, best), weak (size, ratio), on-disk (size). Player
// sessions: the Next slot's ahead-* (episode, quality, size, ratio; lower
// for a lower quality; replaced: oldSize and oldRatio; failed: reason) and
// a mid-episode switch (quality, size, ratio, oldRatio).
type PlayEvent struct {
	Seq      int           `json:"seq"`
	Kind     PlayEventKind `json:"kind"`
	From     string        `json:"from,omitempty"`
	To       string        `json:"to,omitempty"`
	Best     *float64      `json:"best,omitempty"`
	Size     *float64      `json:"size,omitempty"`
	Ratio    *float64      `json:"ratio,omitempty"`
	Episode  *Episode      `json:"episode,omitempty"`
	Quality  string        `json:"quality,omitempty"`
	Lower    bool          `json:"lower,omitempty"`
	OldSize  *float64      `json:"oldSize,omitempty"`
	OldRatio *float64      `json:"oldRatio,omitempty"`
	// ahead-failed: why (a JobReason).
	Reason JobReason `json:"reason,omitempty"`
}

type PlayEventKind string

const (
	EventStepDown      PlayEventKind = "step-down"
	EventWeak          PlayEventKind = "weak"
	EventOnDisk        PlayEventKind = "on-disk"
	EventAheadQueued   PlayEventKind = "ahead-queued"
	EventAheadOnDisk   PlayEventKind = "ahead-on-disk"
	EventAheadWeak     PlayEventKind = "ahead-weak"
	EventAheadReplaced PlayEventKind = "ahead-replaced"
	EventAheadNone     PlayEventKind = "ahead-none"
	EventAheadFailed   PlayEventKind = "ahead-failed"
	EventSwitched      PlayEventKind = "switched"
)

// Episode is a video of a series, as a client names it.
type Episode struct {
	ID      string `json:"id"`
	Season  int    `json:"season,omitempty"`
	Episode int    `json:"episode,omitempty"`
	Title   string `json:"title,omitempty"`
}

// PlayerFacts is what a player reports on its session (PUT
// /play/{id}/player), every few seconds and on every change: the episode,
// the file core opened, the position, and what the engine may do for it.
type PlayerFacts struct {
	MetaID  string `json:"metaId"`
	VideoID string `json:"videoId"`
	Type    string `json:"type"`
	Name    string `json:"name,omitempty"`   // the show's
	Poster  string `json:"poster,omitempty"` // the show's
	// The episode playing and the next one (core's player.nextVideo).
	Episode *Episode `json:"episode,omitempty"`
	Next    *Episode `json:"next,omitempty"`
	// The torrent file core opened (none for other streams).
	InfoHash string `json:"infoHash,omitempty"`
	FileIdx  *int   `json:"fileIdx,omitempty"`
	// Position and length in milliseconds.
	Time     *float64 `json:"time,omitempty"`
	Duration *float64 `json:"duration,omitempty"`
	Paused   bool     `json:"paused"`
	// The player waits for data (mpv's paused-for-cache), and how much it
	// has buffered ahead of the position (milliseconds).
	Buffering bool     `json:"buffering,omitempty"`
	Buffered  *float64 `json:"buffered,omitempty"`
	// Download the next episode while this one plays (a setting).
	Ahead bool `json:"ahead"`
	// The player can replace its file in place (a mid-episode switch).
	CanSwap bool `json:"canSwap"`
	// The quality background picks start from, and the Dolby Vision 5 rule.
	Quality  string `json:"quality,omitempty"`
	AvoidDV5 bool   `json:"avoidDV5,omitempty"`
}

// SwapCommand tells a player to replace its file at its current position.
type SwapCommand struct {
	Seq      int    `json:"seq"`
	InfoHash string `json:"infoHash"`
	FileIdx  int    `json:"fileIdx"`
}

// Addon is an installed add-on as the engine needs it to ask for streams
// (PUT /addons).
type Addon struct {
	TransportURL string        `json:"transportUrl"`
	Manifest     AddonManifest `json:"manifest"`
}

type AddonManifest struct {
	Name       string          `json:"name"`
	Types      []string        `json:"types,omitempty"`
	IDPrefixes []string        `json:"idPrefixes,omitempty"`
	Resources  []AddonResource `json:"resources,omitempty"`
}

// AddonResource is a manifest resource: a name, or an object narrowing the
// types and id prefixes.
type AddonResource struct {
	Name       string   `json:"name"`
	Types      []string `json:"types,omitempty"`
	IDPrefixes []string `json:"idPrefixes,omitempty"`
}

// UnmarshalJSON takes either form.
func (r *AddonResource) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err == nil {
		*r = AddonResource{Name: name}
		return nil
	}
	type plain AddonResource
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*r = AddonResource(p)
	return nil
}

// AddonsRequest is PUT /addons: the profile's add-ons.
type AddonsRequest struct {
	Addons []Addon `json:"addons"`
}

// ---- downloads: the season chooser and download jobs ----

// JobShow is the show a download is for (its records' meta).
type JobShow struct {
	MetaID string `json:"metaId"`
	Type   string `json:"type"`
	Name   string `json:"name,omitempty"`
	Poster string `json:"poster,omitempty"`
}

// JobVideo is one of a season's episodes.
type JobVideo struct {
	ID      string `json:"id"`
	Season  int    `json:"season"`
	Episode int    `json:"episode"`
	Title   string `json:"title,omitempty"`
	Unaired bool   `json:"unaired,omitempty"`
}

// SeasonRequest opens a season's chooser (PUT /seasons/{id}): the engine
// asks the add-ons for every aired episode's streams and plans a row per
// quality.
type SeasonRequest struct {
	Show   JobShow    `json:"show"`
	Season int        `json:"season"`
	Videos []JobVideo `json:"videos"`
}

// JobSource is a source as the download views show it.
type JobSource struct {
	InfoHash string   `json:"infoHash"`
	FileIdx  int      `json:"fileIdx"`
	Release  string   `json:"release"` // the description's first line
	Size     *float64 `json:"size"`
	Seeders  *int     `json:"seeders"`
}

// PlannedView is an episode in a season row: the quality it takes and its
// best-seeded source.
type PlannedView struct {
	VideoID string     `json:"videoId"`
	Season  int        `json:"season"`
	Episode int        `json:"episode"`
	Label   string     `json:"label"`
	Stepped bool       `json:"stepped"` // below the row's quality
	Source  *JobSource `json:"source"`
}

// SeasonSkipped counts the episodes a season download leaves out.
type SeasonSkipped struct {
	OnDisk      int `json:"onDisk"`
	Downloading int `json:"downloading"`
	Unaired     int `json:"unaired"`
}

// GuessVideoType is a video's type when nothing said it: an episode's id
// names its season and episode (tt123:1:2), a film's doesn't.
func GuessVideoType(videoID string) string {
	if strings.Contains(videoID, ":") {
		return "series"
	}
	return "movie"
}

// WeakSeeders: a source with fewer live seeders is weak (a tier by its best
// source, a season row by its weakest episode).
const WeakSeeders = 10

// SeasonRow is one quality of a season's chooser.
type SeasonRow struct {
	Key      string        `json:"key"`
	Label    string        `json:"label"`
	Episodes []PlannedView `json:"episodes" ts:"PlannedView[]"`
	Bytes    float64       `json:"bytes"`   // each episode's best-seeded source
	Weakest  *int          `json:"weakest"` // the weakest episode's best live seeders
}

// SeasonView is a season chooser as published.
type SeasonView struct {
	ID      string        `json:"id"`
	MetaID  string        `json:"metaId"`
	Season  int           `json:"season"`
	Loaded  int           `json:"loaded"` // episodes whose add-ons answered
	Total   int           `json:"total"`  // aired episodes
	Settled bool          `json:"settled"`
	Rows    []SeasonRow   `json:"rows" ts:"SeasonRow[]"`
	Skipped SeasonSkipped `json:"skipped"`
}

// JobKind is what a download job does.
type JobKind string

const (
	JobKindVideo  JobKind = "video"  // race a quality's sources, keep the fastest
	JobKindSeason JobKind = "season" // the same for every episode of a season row
	JobKindKeep   JobKind = "keep"   // keep a chosen source, no race
	JobKindRetry  JobKind = "retry"  // replace a stalled kept file by another source
)

// FileRef names a torrent's file.
type FileRef struct {
	InfoHash string `json:"infoHash"`
	FileIdx  int    `json:"fileIdx"`
}

// JobRequest starts a download job (POST /jobs/{id}).
type JobRequest struct {
	Kind JobKind `json:"kind"`
	// The quality row clicked (episode, keep, season).
	Tier string `json:"tier,omitempty"`
	// episode, keep: the episode page's session (its sources).
	Page string `json:"page,omitempty"`
	// season: the chooser's session.
	Season string `json:"season,omitempty"`
	// keep: the chosen source; retry: the stalled record.
	File *FileRef `json:"file,omitempty"`
}

// JobState is a job's or an episode's state.
type JobState string

const (
	JobRacing JobState = "racing"
	JobDone   JobState = "done"
	JobQueued JobState = "queued"
	JobFailed JobState = "failed"
)

// JobOutcome is an episode of a job.
type JobOutcome struct {
	VideoID string     `json:"videoId"`
	Season  int        `json:"season"`
	Episode int        `json:"episode"`
	Label   string     `json:"label"`
	Stepped bool       `json:"stepped"`
	State   JobState   `json:"state"`  // racing, queued or failed
	Rate    *float64   `json:"rate"`   // its sources' best measured rate (bytes/s)
	Winner  *JobSource `json:"winner"` // the kept source
	// Why it failed (JobReason*), when it did.
	Reason JobReason `json:"reason,omitempty"`
	// Kept without a speed test: nothing was measured, the best seeded won.
	Blind bool `json:"blind,omitempty"`
}

// JobReason is why a job's episode failed.
type JobReason string

const (
	// No source offered the quality or below.
	JobReasonNoSource JobReason = "no_source"
	// The winner doesn't fit on the disk (keeping a spare).
	JobReasonNoSpace JobReason = "no_space"
	// The winner's torrent gave no metadata in time.
	JobReasonNoMetadata JobReason = "no_metadata"
	// Keeping the winner failed otherwise.
	JobReasonKeepFailed JobReason = "keep_failed"
	// The user cancelled it.
	JobReasonCancelled JobReason = "cancelled"
	// The engine restarted while it chose its source.
	JobReasonInterrupted JobReason = "interrupted"
)

// DownloadJob is a job as published (kept a while after it ends, for its
// toast).
type DownloadJob struct {
	ID     string  `json:"id"`
	Kind   JobKind `json:"kind"`
	MetaID string  `json:"metaId"`
	// Type is the show's: "series", or "movie" (one video, no season).
	Type    string       `json:"type,omitempty"`
	Season  int          `json:"season"`
	Tier    string       `json:"tier"`
	Quality string       `json:"quality"`
	State   JobState     `json:"state"` // racing or done
	Bytes   float64      `json:"bytes"` // the winners' sizes
	Videos  []JobOutcome `json:"videos" ts:"JobOutcome[]"`
	Error   string       `json:"error,omitempty"`
}

// VideoState is an episode's download, in the words every client uses.
type VideoState string

const (
	VideoChoosing    VideoState = "choosing"    // a race picks its source
	VideoDownloading VideoState = "downloading" // fetching (or connecting)
	VideoWaiting     VideoState = "waiting"     // behind an earlier episode of its torrent
	VideoPaused      VideoState = "paused"      // by the user, or the disk (Reason "disk")
	VideoStuck       VideoState = "stuck"       // nothing arrived for a while
	VideoFailed      VideoState = "failed"      // its download ended without a file (Reason)
	VideoDone        VideoState = "done"        // on disk
)

// VideoDownload is an episode's download: the one reading of it every
// surface shows (the streams page, the episode list, the season button, the
// nav badge, the Android notifications), from the engine's races, jobs and
// records (finding 55: each surface used to work it out its own way).
type VideoDownload struct {
	MetaID  string     `json:"metaId"`
	VideoID string     `json:"videoId"`
	Type    string     `json:"type"`           // "movie", "series"… (the add-on's; guessed when unknown)
	Name    string     `json:"name,omitempty"` // the show's
	Season  int        `json:"season"`
	Episode int        `json:"episode"`
	State   VideoState `json:"state"`
	// Who started it: manual (a ⬇), season, next (the next-episode
	// download), play (a played file kept whole).
	Origin string `json:"origin" ts:"'manual' | 'season' | 'next' | 'play'"`
	// The download job: cancel it while choosing, dismiss it when failed.
	Job string `json:"job,omitempty"`
	// The page race choosing it (its outcome is "download").
	Race *RaceView `json:"race,omitempty"`
	// Quality label (the chosen row's, or the file's tier).
	Quality string `json:"quality,omitempty"`
	// failed: a JobReason; paused: "disk" when the engine paused it.
	Reason string `json:"reason,omitempty"`
	// Kept without a speed test (nothing measured; the best seeded).
	Blind bool `json:"blind,omitempty"`
	// The record (none while choosing or failed).
	File           *FileRef `json:"file,omitempty"`
	Progress       float64  `json:"progress"`
	BytesCompleted int64    `json:"bytesCompleted"`
	Size           int64    `json:"size"`
	// Bytes/s: downloading, or the best measured while a season chooses.
	Rate *float64 `json:"rate,omitempty"`
	// Seconds left at the current rate.
	ETA *float64 `json:"eta,omitempty"`
	// Kept copies of the episode (more than one: a duplicate).
	Copies int `json:"copies"`
	// A download of it that failed while another copy exists (another
	// quality, or the stuck file a retry replaced): said until dismissed.
	Failure *VideoFailure `json:"failure,omitempty"`
}

// VideoFailure is a failed download of an episode that has a copy anyway.
type VideoFailure struct {
	Job     string `json:"job"`
	Quality string `json:"quality,omitempty"`
	Reason  string `json:"reason"`
}

// VideoKey keys EngineState.Episodes.
func VideoKey(metaID, videoID string) string { return metaID + "|" + videoID }
