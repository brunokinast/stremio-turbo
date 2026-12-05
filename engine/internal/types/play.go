// Stremio Turbo: the play service's types (internal/play): the streams a
// client posts, the ranked sources, and the sessions the state feed
// publishes under "playback".

package types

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
}

type PlayAction string

const (
	PlayActionPlay   PlayAction = "play"   // play a quality
	PlayActionLeader PlayAction = "leader" // play the race's leader now
	PlayActionCancel PlayAction = "cancel" // stop waiting
	PlayActionOpened PlayAction = "opened" // the player opened the result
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

// PlaySession is one episode page's smart play.
type PlaySession struct {
	ID      string    `json:"id"`
	MetaID  string    `json:"metaId"`
	VideoID string    `json:"videoId"`
	State   PlayState `json:"state"`
	// The qualities, ranked by live seeders, with the copies on disk.
	Tiers []*RankedTier `json:"tiers" ts:"RankedTier[]"`
	// Every live count has come in.
	Settled bool `json:"settled"`
	// The quality the likely one resolved to (the closest offered).
	Likely string      `json:"likely,omitempty"`
	Race   *RaceView   `json:"race,omitempty"`   // while picking
	Result *PlayResult `json:"result,omitempty"` // from handoff
	Error  string      `json:"error,omitempty"`
	// What a client says out loud, oldest first (the last few).
	Events []PlayEvent `json:"events" ts:"PlayEvent[]"`
}

// RaceView is a race the user waits on.
type RaceView struct {
	Tier       string          `json:"tier"`
	Label      string          `json:"label"`
	Steps      []StepView      `json:"steps" ts:"StepView[]"`
	Candidates []CandidateView `json:"candidates" ts:"CandidateView[]"`
	Leader     string          `json:"leader,omitempty"` // a candidate's id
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
	Live     bool     `json:"live"` // measured now, not remembered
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

// PlayEvent is something a client says out loud (a toast).
type PlayEvent struct {
	Seq  int    `json:"seq"`
	Kind string `json:"kind" ts:"'step-down' | 'weak' | 'on-disk'"`
	// step-down: from and to; weak: the step played.
	From  string   `json:"from,omitempty"`
	To    string   `json:"to,omitempty"`
	Best  *float64 `json:"best,omitempty"`
	Size  *float64 `json:"size,omitempty"`
	Ratio *float64 `json:"ratio,omitempty"`
}
