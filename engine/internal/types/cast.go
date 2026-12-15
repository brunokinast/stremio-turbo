package types

import "time"

// CastState is casting as clients show it (state document "cast"): the TVs
// on the network and the cast in progress. Commands go to
// POST /casting/{deviceId}/player, as stremio-core sends them.
type CastState struct {
	// Devices is every TV found, one entry per TV (merged by address).
	Devices []CastTV `json:"devices"`
	// Session is the cast in progress or just ended (null: none).
	Session *CastSession `json:"session"`
	// Searching is true while a discovery round runs.
	Searching bool `json:"searching"`
}

// CastTV is one TV and the ways to play on it, best first.
type CastTV struct {
	// ID is the device id of its first method.
	ID    string `json:"id"`
	Name  string `json:"name"`
	Model string `json:"model"`
	// Host is the TV's address ("" for the TV's browser, which has none).
	Host string `json:"host"`
	// MirrorMAC is the TV's Wi-Fi Direct address when it names one (Samsung):
	// the phone's screen-mirroring scan and second screen see the TV by it.
	MirrorMAC string       `json:"mirrorMac,omitempty"`
	Methods   []CastMethod `json:"methods"`
}

// CastMethod is one way to play on a TV: its device id for commands.
type CastMethod struct {
	// Kind: "dlna" (the TV's own player), "googlecast", "lg" (the LG TV's
	// browser, opened for it), "browser" (the TV's browser, address typed).
	Kind     string `json:"kind"`
	DeviceID string `json:"deviceId"`
}

// CastStatus is where a cast is.
type CastStatus string

const (
	CastConnecting CastStatus = "connecting" // loaded, the TV hasn't started yet
	CastPlaying    CastStatus = "playing"
	CastPaused     CastStatus = "paused"
	CastBuffering  CastStatus = "buffering"
	CastStopped    CastStatus = "stopped" // stopped from this app
	CastEnded      CastStatus = "ended"   // the TV played it to the end
	// The TV stopped before the end (its remote, its own menu): Position is
	// where (the last position seen playing).
	CastStoppedOnTV CastStatus = "stopped_on_tv"
	CastTaken       CastStatus = "taken"  // the TV plays something else now
	CastFailed      CastStatus = "failed" // see Error
)

// CastSession is one cast: what plays where, and where it is.
type CastSession struct {
	// ID counts casts since the engine started.
	ID       int        `json:"id"`
	DeviceID string     `json:"deviceId"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Title    string     `json:"title"`
	Source   string     `json:"source"`
	Status   CastStatus `json:"status"`
	// Position and Duration are the TV's, in seconds (0: not known yet).
	Position float64 `json:"position"`
	Duration float64 `json:"duration"`
	// Format is what the TV gets: "original", or the converted copy
	// ("ts-remux", "ts-h264", "mpeg2-ps", "hls").
	Format string `json:"format"`
	// FormatReason is why the original isn't what the TV gets: "audio" (its
	// DTS/TrueHD plays silent on TVs), "dolby_vision" (profile 5, wrong
	// colours without Dolby Vision), "refused" (the TV refused or failed
	// the better format). Empty when it gets the original.
	FormatReason string `json:"formatReason,omitempty"`
	// Notice is what the TV won't show of the source: "hlg_sdr" (HLG plays
	// without HDR on the TV's own player).
	Notice string `json:"notice,omitempty"`
	// Error is why it failed (Status failed): device_gone, bad_source,
	// not_castable, tv_refused, tv_unsupported (the TV says it can't play
	// any format left), tv_unreachable, tv_no_start, no_lan, ladder_end.
	Error string `json:"error,omitempty"`
	// Volume is the TV's volume, 0-100 (null: the TV won't take it from the
	// app), and Muted its mute: DLNA TVs (POST …/player/volume, …/mute).
	Volume *int `json:"volume"`
	Muted  bool `json:"muted,omitempty"`
	// Address is what to type in the TV's browser (the TV's browser
	// method: the page waits there until someone opens it).
	Address   string    `json:"address,omitempty"`
	StartedAt time.Time `json:"startedAt"`
	// UpdatedAt is when the TV last answered.
	UpdatedAt time.Time `json:"updatedAt"`
}
