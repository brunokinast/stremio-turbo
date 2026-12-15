// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package types

import "errors"

// ErrTooManyEngines is returned by EnsureEngine when the active-engine cap is
// reached and no idle engine can be evicted to make room.
var ErrTooManyEngines = errors.New("too many active engines")

// ErrInvalidInfoHash is returned by EnsureEngine for an info hash the torrent
// client cannot track: the all-zero hash (anacrolix/torrent panics on it, which
// used to leave the manager lock held and wedge every later request).
var ErrInvalidInfoHash = errors.New("invalid info hash")

// The codes failed commands carry in {"error", "code"}: clients show each in
// their own words (generated into the UI's types, so a code without its text
// fails the UI's build).

// PlayErrorCode is why a play, season or job command was refused.
type PlayErrorCode string

const (
	PlayErrNoSession          PlayErrorCode = "no_session"          // the page's session ended (left, restarted)
	PlayErrAlreadyChoosing    PlayErrorCode = "already_choosing"    // a download of it is choosing its source
	PlayErrAlreadyDownloading PlayErrorCode = "already_downloading" // it's downloading already
	PlayErrOnDisk             PlayErrorCode = "on_disk"             // it's on disk already
	PlayErrNoTier             PlayErrorCode = "no_tier"             // the quality isn't offered (any more)
	PlayErrNoEpisode          PlayErrorCode = "no_episode"          // the session has no episode for that
	PlayErrNoLeader           PlayErrorCode = "no_leader"           // nothing measured yet to keep
	PlayErrDownloadChoosing   PlayErrorCode = "download_choosing"   // a play would cancel its download's choice
	PlayErrConflict           PlayErrorCode = "conflict"            // anything else refused
)

// CastErrorCode is why a cast command failed, or a cast ended failed.
type CastErrorCode string

const (
	CastErrDeviceGone    CastErrorCode = "device_gone"    // not listed (any more)
	CastErrBadSource     CastErrorCode = "bad_source"     // no usable source URL
	CastErrNotCastable   CastErrorCode = "not_castable"   // the engine can't serve this source to a TV
	CastErrTVRefused     CastErrorCode = "tv_refused"     // the TV answered with an error
	CastErrTVUnreachable CastErrorCode = "tv_unreachable" // the TV stopped answering
	CastErrTVNoStart     CastErrorCode = "tv_no_start"    // loaded, but the TV never started playing
	CastErrTVUnsupported CastErrorCode = "tv_unsupported" // the TV can't play it, and no other format is left
	CastErrNotCasting    CastErrorCode = "not_casting"    // nothing is casting to that TV
	CastErrLadderEnd     CastErrorCode = "ladder_end"     // no other format left for this TV
	CastErrNoLAN         CastErrorCode = "no_lan"         // this device has no local network address
	CastErrBadHost       CastErrorCode = "bad_host"       // not a local network address
)
