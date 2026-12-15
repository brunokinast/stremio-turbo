// Copyright (C) 2017-2026 Smart code 203358507

// Generated from engine/internal/types by engine/internal/tsgen. Do not edit:
// change the Go types and run `mise run gen`.

// Addon is an installed add-on as the engine needs it to ask for streams
// (PUT /addons).
type Addon = {
    transportUrl: string,
    manifest: AddonManifest,
};

type AddonManifest = {
    name: string,
    types?: string[],
    idPrefixes?: string[],
    resources?: AddonResource[],
};

// AddonResource is a manifest resource: a name, or an object narrowing the
// types and id prefixes.
type AddonResource = {
    name: string,
    types?: string[],
    idPrefixes?: string[],
};

// AddonsRequest is PUT /addons: the profile's add-ons.
type AddonsRequest = {
    addons: Addon[] | null,
};

type BehaviorHints = {
    videoSize?: number,
};

// CandidateView is one source in a race. Ratio is rate / need (null while
// unknown, and for a file on disk, whose need is 0).
type CandidateView = {
    id: string,
    infoHash: string,
    fileIdx: number | null,
    size: number | null,
    seeders: number | null,
    need: number | null,
    rate: number | null,
    ratio: number | null,
    // measured now, not remembered
    live: boolean,
    // its rate covers Margin times its need
    healthy: boolean,
};

// CastErrorCode is why a cast command failed, or a cast ended failed.
type CastErrorCode = 'device_gone' | 'bad_source' | 'not_castable' | 'tv_refused' | 'tv_unreachable' | 'tv_no_start' | 'tv_unsupported' | 'not_casting' | 'ladder_end' | 'no_lan' | 'bad_host';

// CastMethod is one way to play on a TV: its device id for commands.
type CastMethod = {
    // Kind: "dlna" (the TV's own player), "googlecast", "lg" (the LG TV's
    // browser, opened for it), "browser" (the TV's browser, address typed).
    kind: string,
    deviceId: string,
};

// CastSession is one cast: what plays where, and where it is.
type CastSession = {
    // ID counts casts since the engine started.
    id: number,
    deviceId: string,
    name: string,
    kind: string,
    title: string,
    source: string,
    status: CastStatus,
    // Position and Duration are the TV's, in seconds (0: not known yet).
    position: number,
    duration: number,
    // Format is what the TV gets: "original", or the converted copy
    // ("ts-remux", "ts-h264", "mpeg2-ps", "hls").
    format: string,
    // FormatReason is why the original isn't what the TV gets: "audio" (its
    // DTS/TrueHD plays silent on TVs), "dolby_vision" (profile 5, wrong
    // colours without Dolby Vision), "refused" (the TV refused or failed
    // the better format). Empty when it gets the original.
    formatReason?: string,
    // Notice is what the TV won't show of the source: "hlg_sdr" (HLG plays
    // without HDR on the TV's own player).
    notice?: string,
    // Error is why it failed (Status failed): device_gone, bad_source,
    // not_castable, tv_refused, tv_unsupported (the TV says it can't play
    // any format left), tv_unreachable, tv_no_start, no_lan, ladder_end.
    error?: string,
    // Volume is the TV's volume, 0-100 (null: the TV won't take it from the
    // app), and Muted its mute: DLNA TVs (POST …/player/volume, …/mute).
    volume: number | null,
    muted?: boolean,
    // Address is what to type in the TV's browser (the TV's browser
    // method: the page waits there until someone opens it).
    address?: string,
    startedAt: string,
    // UpdatedAt is when the TV last answered.
    updatedAt: string,
};

// CastState is casting as clients show it (state document "cast"): the TVs
// on the network and the cast in progress. Commands go to
// POST /casting/{deviceId}/player, as stremio-core sends them.
type CastState = {
    // Devices is every TV found, one entry per TV (merged by address).
    devices: CastTV[] | null,
    // Session is the cast in progress or just ended (null: none).
    session: CastSession | null,
    // Searching is true while a discovery round runs.
    searching: boolean,
};

// CastStatus is where a cast is.
type CastStatus = 'connecting' | 'playing' | 'paused' | 'buffering' | 'stopped' | 'ended' | 'stopped_on_tv' | 'taken' | 'failed';

// CastTV is one TV and the ways to play on it, best first.
type CastTV = {
    // ID is the device id of its first method.
    id: string,
    name: string,
    model: string,
    // Host is the TV's address ("" for the TV's browser, which has none).
    host: string,
    // MirrorMAC is the TV's Wi-Fi Direct address when it names one (Samsung):
    // the phone's screen-mirroring scan and second screen see the TV by it.
    mirrorMac?: string,
    methods: CastMethod[] | null,
};

type DeepLinks = {
    player?: string,
};

// DiskInfo is GET /downloads/disk: the cache volume's free and total bytes,
// and the bytes the records' files occupy on disk.
type DiskInfo = {
    free: number,
    total: number,
    used: number,
    // Low: free space is under 10% of the disk or 20 GB (the one rule every
    // client warns by).
    low: boolean,
    // Spare is the free space a new download must leave (a season download
    // that wouldn't is refused).
    spare: number,
    // SaveError is the last failed write of the downloads registry, empty
    // while writes succeed.
    saveError?: string,
    // WriteError is the last failed write of downloaded data (disk full,
    // drive gone), empty once every torrent it paused is resumed.
    writeError?: string,
    // TooBig lists played files that don't fit in the free space (leaving
    // Spare): they stream but aren't kept or downloaded whole. Only files of
    // loaded torrents; a file leaves the list once it's kept.
    tooBig?: TooBigFile[],
};

// Download is one record (GET /downloads).
type Download = {
    infoHash: string,
    fileIdx: number,
    kind: DownloadKind,
    origins?: string[],
    meta?: DownloadMeta,
    name?: string,
    // Playable: a video a player plays (not an extra: art, NFO, a sample).
    playable: boolean,
    size: number,
    bytesCompleted: number,
    // BytesOnDisk is the space the file's data occupies (allocated, so the
    // holes of a sparse file don't count).
    bytesOnDisk: number,
    // bytes per second, over the last 5 s
    rate: number,
    state: DownloadState,
    // Phase is the one reading of the record's state every client shows.
    phase: DownloadPhase,
    // Progress is BytesCompleted / Size (0 while the size is unknown).
    progress: number,
    // LastProgressAt is when a kept file still to fetch last gained a step of
    // bytes (1% of it, at most 16 MiB: a trickle is stuck too), as far as this
    // engine run has watched it; StalledSince is set while its phase is
    // stalled.
    lastProgressAt?: string,
    stalledSince?: string,
    watched: boolean,
    // PauseReason says why the engine paused the record ("" when the user
    // did): PauseDisk after a write to disk failed.
    pauseReason?: 'disk',
    addedAt: string,
    lastPlayed?: string,
    // Path is an unkept file's path relative to its torrent's folder.
    path?: string,
    // Info is set on an unkept file whose torrent's file list isn't known:
    // DownloadInfoPending or DownloadInfoMissing (Size is then 0).
    info?: 'pending' | 'missing',
    // Streaming is true while a reader has the file open (it's playing).
    streaming?: boolean,
    // Peers is the torrent's connected peers while it's loaded.
    peers?: number,
    // Order is the record's DownloadRequest.Order; First is true on the file
    // of its torrent that downloads first.
    order?: number,
    first?: boolean,
};

// DownloadJob is a job as published (kept a while after it ends, for its
// toast).
type DownloadJob = {
    id: string,
    kind: JobKind,
    metaId: string,
    // Type is the show's: "series", or "movie" (one video, no season).
    type?: string,
    season: number,
    tier: string,
    quality: string,
    // racing or done
    state: JobState,
    // the winners' sizes
    bytes: number,
    videos: JobOutcome[],
    error?: string,
};

// DownloadKind is what a record is kept for.
type DownloadKind = 'kept' | 'temporary' | 'unkept';

// DownloadMeta names the episode a file was added for (the client's ids).
type DownloadMeta = {
    metaId?: string,
    videoId?: string,
    type?: string,
    // What a client shows for the file: the show's name and poster, and the
    // episode's season, number and title.
    name?: string,
    poster?: string,
    season?: number,
    episode?: number,
    title?: string,
    // Runtime is the episode's length in seconds (a client shows bitrate).
    runtime?: number,
    // Quality is the quality row it was downloaded from ("4k HDR"), when a
    // download chose it.
    quality?: string,
};

// DownloadPatch changes a download (PATCH /downloads/:infoHash/:fileIdx); nil fields are kept.
type DownloadPatch = {
    paused?: boolean,
    watched?: boolean,
    // replaces the record's meta
    meta?: DownloadMeta,
};

// DownloadPhase is a record's state as clients show it.
type DownloadPhase = 'queued' | 'fetching' | 'waiting' | 'stalled' | 'paused' | 'complete' | 'testing' | 'partial' | 'unknown';

// DownloadRequest is what a client asks for when adding a file (POST
// /downloads): its kind (kept by default), why (origin), the episode, and
// for a temporary file where playback would start (0-1).
type DownloadRequest = {
    kind?: DownloadKind,
    origin?: string,
    meta?: DownloadMeta,
    startFraction?: number,
    // Order ranks a kept file among its torrent's other kept files: the
    // incomplete one with the lowest order downloads first (High priority),
    // the rest take what it can't use. 0 is unranked (after ranked ones, by
    // when they were added). Clients send season*1000 + episode.
    order?: number,
};

// DownloadState is a download's progress state.
type DownloadState = 'queued' | 'downloading' | 'paused' | 'complete' | 'idle';

// EngineState is the one document every client reads the engine from (GET
// /state, pushed by GET /state/stream): what is on disk and downloading, the
// disk, and whether peers can reach the engine. Clients change it through
// the REST commands; the feed then pushes the change.
type EngineState = {
    // Downloads are the records and unkept files, by DownloadStateKey.
    // Null when the engine keeps no records (RAM-only cache).
    downloads: Record<string, Download> | null,
    // Disk is the cache volume (null without records).
    disk: DiskInfo | null,
    // Incoming is the peers that connected in (null when not counted).
    incoming: IncomingStats | null,
    // Playback is smart play's sessions, by id (null without records).
    playback: Record<string, PlaySession> | null,
    // Seasons is the open season choosers, by id.
    seasons: Record<string, SeasonView> | null,
    // Jobs is the download jobs running or recently ended, by id.
    jobs: Record<string, DownloadJob> | null,
    // Videos is every episode's download with something to show
    // (choosing, downloading, paused, stuck, failed, on disk), by
    // EpisodeKey: what clients show; Downloads and Jobs are the detail.
    videos: Record<string, VideoDownload> | null,
    // Cast is casting: the TVs found and the cast in progress (null when
    // casting is off).
    cast: CastState | null,
    // KeepAlive is why the engine needs its device to keep it running even
    // with the app in the background: "cast" (a TV fetches from it),
    // "downloads" (files are being fetched). Empty when it may be suspended;
    // the Android app runs a foreground service while it isn't.
    keepAlive: string[] | null,
};

// Episode is a video of a series, as a client names it.
type Episode = {
    id: string,
    season?: number,
    episode?: number,
    title?: string,
};

// FileRef names a torrent's file.
type FileRef = {
    infoHash: string,
    fileIdx: number,
};

// IncomingStats is GET /network-info's `incoming`: accepted incoming peer
// connections since start (none after a while means the port is unreachable).
type IncomingStats = {
    count: number,
    lastAt: string | null,
    listenPort: number,
    // ActiveSince is when the longest-loaded torrent was added; null when none is.
    activeSince: string | null,
    // Unreachable: torrents have been loaded for IncomingGrace and no peer
    // ever connected in, so the listening port can't be reached (no router
    // forward), which on small swarms costs most of the speed.
    unreachable: boolean,
};

// JobKind is what a download job does.
type JobKind = 'video' | 'season' | 'keep' | 'retry';

// JobOutcome is an episode of a job.
type JobOutcome = {
    videoId: string,
    season: number,
    episode: number,
    label: string,
    stepped: boolean,
    // racing, queued or failed
    state: JobState,
    // its sources' best measured rate (bytes/s)
    rate: number | null,
    // the kept source
    winner: JobSource | null,
    // Why it failed (JobReason*), when it did.
    reason?: JobReason,
    // Kept without a speed test: nothing was measured, the best seeded won.
    blind?: boolean,
};

// JobReason is why a job's episode failed.
type JobReason = 'no_source' | 'no_space' | 'no_metadata' | 'keep_failed' | 'cancelled' | 'interrupted';

// JobRequest starts a download job (POST /jobs/{id}).
type JobRequest = {
    kind: JobKind,
    // The quality row clicked (episode, keep, season).
    tier?: string,
    // episode, keep: the episode page's session (its sources).
    page?: string,
    // season: the chooser's session.
    season?: string,
    // keep: the chosen source; retry: the stalled record.
    file?: FileRef,
};

// JobShow is the show a download is for (its records' meta).
type JobShow = {
    metaId: string,
    type: string,
    name?: string,
    poster?: string,
};

// JobSource is a source as the download views show it.
type JobSource = {
    infoHash: string,
    fileIdx: number,
    // the description's first line
    release: string,
    size: number | null,
    seeders: number | null,
};

// JobState is a job's or an episode's state.
type JobState = 'racing' | 'done' | 'queued' | 'failed';

// JobVideo is one of a season's episodes.
type JobVideo = {
    id: string,
    season: number,
    episode: number,
    title?: string,
    unaired?: boolean,
};

// PatchOp is one JSON Patch operation: add, remove or replace.
type PatchOp = {
    op: string,
    path: string,
    value?: unknown,
};

// PlannedView is an episode in a season row: the quality it takes and its
// best-seeded source.
type PlannedView = {
    videoId: string,
    season: number,
    episode: number,
    label: string,
    // below the row's quality
    stepped: boolean,
    source: JobSource | null,
};

type PlayAction = 'play' | 'leader' | 'cancel' | 'opened' | 'download';

// PlayCommand is a user's action on a session (POST /play/{id}).
type PlayCommand = {
    action: PlayAction,
    // play: the quality
    tier?: string,
    // play: a healthy pick of exactly this quality becomes the remembered one.
    remember?: boolean,
    // opened: the file the player opened.
    infoHash?: string,
    fileIdx?: number,
    // download: the source to keep (a source's ⬇; none: the quality's race
    // picks), and the download's id (its job).
    file?: FileRef,
    job?: string,
};

// PlayErrorCode is why a play, season or job command was refused.
type PlayErrorCode = 'no_session' | 'already_choosing' | 'already_downloading' | 'on_disk' | 'no_tier' | 'no_episode' | 'no_leader' | 'download_choosing' | 'conflict';

// PlayEvent is something a client says out loud (a toast). Page sessions:
// step-down (from, to, best), weak (size, ratio), on-disk (size). Player
// sessions: the Next slot's ahead-* (episode, quality, size, ratio; lower
// for a lower quality; replaced: oldSize and oldRatio; failed: reason) and
// a mid-episode switch (quality, size, ratio, oldRatio).
type PlayEvent = {
    seq: number,
    kind: PlayEventKind,
    from?: string,
    to?: string,
    best?: number,
    size?: number,
    ratio?: number,
    episode?: Episode,
    quality?: string,
    lower?: boolean,
    oldSize?: number,
    oldRatio?: number,
    // ahead-failed: why (a JobReason).
    reason?: JobReason,
};

type PlayEventKind = 'step-down' | 'weak' | 'on-disk' | 'ahead-queued' | 'ahead-on-disk' | 'ahead-weak' | 'ahead-replaced' | 'ahead-none' | 'ahead-failed' | 'switched';

// PlayRequest is a page's input to its session (PUT /play/{id}): the
// episode, core's streams for it, and where and in which quality it would
// start.
type PlayRequest = {
    metaId: string,
    videoId: string,
    groups: StreamGroup[] | null,
    // every add-on has answered
    streamsDone?: boolean,
    startFraction?: number,
    // seconds
    runtime?: number,
    // The likely quality (the show's remembered one, else the last played).
    quality?: string,
    avoidDV5?: boolean,
    meta?: DownloadMeta,
    // Race the likely quality in the background, so Play is instant.
    background?: boolean,
};

// PlayResult is the source a session plays.
type PlayResult = {
    source: RankedSource,
    step: string,
    label: string,
    // null on disk or unmeasured
    ratio: number | null,
    // No quality had a healthy source: the healthiest seen plays.
    weak: boolean,
    // The user's quality, played: it becomes the remembered one.
    remember: boolean,
    // Start held until a buffer builds (it only just keeps up).
    hold: boolean,
};

// PlaySession is one episode page's smart play, or a player's.
type PlaySession = {
    id: string,
    kind: 'page' | 'player',
    metaId: string,
    videoId: string,
    state: PlayState,
    // The qualities, ranked by live seeders, with the copies on disk.
    tiers: RankedTier[],
    // Every live count has come in.
    settled: boolean,
    // The quality the likely one resolved to (the closest offered).
    likely?: string,
    // while a race runs
    race?: RaceView,
    // from handoff
    result?: PlayResult,
    error?: string,
    // Player: replace the file now (the latest command; Seq grows).
    swap?: SwapCommand,
    // What a client says out loud, oldest first (the last few).
    events: PlayEvent[],
};

// PlayState is where a session is.
type PlayState = 'idle' | 'picking' | 'handoff' | 'playing' | 'failed';

// PlayerFacts is what a player reports on its session (PUT
// /play/{id}/player), every few seconds and on every change: the episode,
// the file core opened, the position, and what the engine may do for it.
type PlayerFacts = {
    metaId: string,
    videoId: string,
    type: string,
    // the show's
    name?: string,
    // the show's
    poster?: string,
    // The episode playing and the next one (core's player.nextVideo).
    episode?: Episode,
    next?: Episode,
    // The torrent file core opened (none for other streams).
    infoHash?: string,
    fileIdx?: number,
    // Position and length in milliseconds.
    time?: number,
    duration?: number,
    paused: boolean,
    // The player waits for data (mpv's paused-for-cache), and how much it
    // has buffered ahead of the position (milliseconds).
    buffering?: boolean,
    buffered?: number,
    // Download the next episode while this one plays (a setting).
    ahead: boolean,
    // The player can replace its file in place (a mid-episode switch).
    canSwap: boolean,
    // The quality background picks start from, and the Dolby Vision 5 rule.
    quality?: string,
    avoidDV5?: boolean,
};

// RaceView is a race in progress.
type RaceView = {
    tier: string,
    label: string,
    steps: StepView[],
    candidates: CandidateView[],
    // a candidate's id
    leader?: string,
    // A candidate is healthy at Margin times its need (the race bar's tick).
    margin: number,
    // What its winner is for: play (the user waits to watch), download
    // (kept), or "" (the page's background race).
    outcome?: 'play' | 'download' | '',
};

// RankedSource is a source with what the engine knows of it.
type RankedSource = StreamSource & {
    // live, nil while unknown
    seeders: number | null,
    // its size when all of it is on disk
    onDisk: number | null,
};

// RankedTier is a quality's sources ordered by live seeders.
type RankedTier = {
    key: string,
    label: string,
    sources: RankedSource[],
    best: number | null,
    weak: boolean,
    progress: number | null,
    // the largest source all on disk
    disk: RankedSource | null,
};

// ScrapeRequest is one torrent to scrape: its info hash plus the trackers the
// caller knows for it (merged with the engine's own tracker list).
type ScrapeRequest = {
    infoHash: string,
    trackers?: string[],
};

// ScrapeResult reports the best (largest) swarm figures any source returned
// for a torrent. Trackers is how many trackers answered, DHT whether DHT
// nodes returned scrape filters, Live whether the figures include an open
// engine's connected peers. With none of them the counts are unknown rather
// than zero.
type ScrapeResult = {
    infoHash: string,
    seeders: number,
    leechers: number,
    completed: number,
    trackers: number,
    dht?: boolean,
    live?: boolean,
};

// SeasonRequest opens a season's chooser (PUT /seasons/{id}): the engine
// asks the add-ons for every aired episode's streams and plans a row per
// quality.
type SeasonRequest = {
    show: JobShow,
    season: number,
    videos: JobVideo[] | null,
};

// SeasonRow is one quality of a season's chooser.
type SeasonRow = {
    key: string,
    label: string,
    episodes: PlannedView[],
    // each episode's best-seeded source
    bytes: number,
    // the weakest episode's best live seeders
    weakest: number | null,
};

// SeasonSkipped counts the episodes a season download leaves out.
type SeasonSkipped = {
    onDisk: number,
    downloading: number,
    unaired: number,
};

// SeasonView is a season chooser as published.
type SeasonView = {
    id: string,
    metaId: string,
    season: number,
    // episodes whose add-ons answered
    loaded: number,
    // aired episodes
    total: number,
    settled: boolean,
    rows: SeasonRow[],
    skipped: SeasonSkipped,
};

// StatePatch takes the document from Rev-1 to Rev (RFC 6902 operations).
type StatePatch = {
    bootId: string,
    rev: number,
    ops: PatchOp[] | null,
};

// StateSnapshot is the whole document at a revision. BootID changes when the
// engine restarts; Rev grows by one with each change within a boot.
type StateSnapshot = {
    bootId: string,
    rev: number,
    state: EngineState,
};

type StepView = {
    key: string,
    label: string,
    result: 'testing' | 'healthy' | 'too-slow',
    best: number | null,
};

// Stream is the part of a Stremio stream object smart play reads.
type Stream = {
    name?: string,
    title?: string,
    description?: string,
    infoHash?: string,
    fileIdx?: number,
    announce?: string[],
    behaviorHints?: BehaviorHints,
    deepLinks?: DeepLinks,
    progress?: number,
};

type StreamAddon = {
    manifest: StreamAddonManifest,
};

type StreamAddonManifest = {
    name: string,
};

// StreamGroup is one add-on's streams (core's shape; only the add-on's name
// is read).
type StreamGroup = {
    addon: StreamAddon,
    streams: Stream[] | null,
};

// StreamSource is one torrent file a quality offers.
type StreamSource = {
    stream: Stream,
    addonName: string,
    infoHash: string,
    fileIdx: number | null,
    trackers: string[],
    // the add-on's (often stale) figure
    listedSeeders: number | null,
    size: number | null,
};

// SwapCommand tells a player to replace its file at its current position.
type SwapCommand = {
    seq: number,
    infoHash: string,
    fileIdx: number,
};

// TooBigFile is a played file the disk has no room to keep (DiskInfo.TooBig).
type TooBigFile = {
    infoHash: string,
    fileIdx: number,
    // Needed is what keeping it would still write: its size less what's on
    // disk.
    needed: number,
};

// VideoDownload is an episode's download: the one reading of it every
// surface shows (the streams page, the episode list, the season button, the
// nav badge, the Android notifications), from the engine's races, jobs and
// records (finding 55: each surface used to work it out its own way).
type VideoDownload = {
    metaId: string,
    videoId: string,
    // "movie", "series"… (the add-on's; guessed when unknown)
    type: string,
    // the show's
    name?: string,
    season: number,
    episode: number,
    state: VideoState,
    // Who started it: manual (a ⬇), season, next (the next-episode
    // download), play (a played file kept whole).
    origin: 'manual' | 'season' | 'next' | 'play',
    // The download job: cancel it while choosing, dismiss it when failed.
    job?: string,
    // The page race choosing it (its outcome is "download").
    race?: RaceView,
    // Quality label (the chosen row's, or the file's tier).
    quality?: string,
    // failed: a JobReason; paused: "disk" when the engine paused it.
    reason?: string,
    // Kept without a speed test (nothing measured; the best seeded).
    blind?: boolean,
    // The record (none while choosing or failed).
    file?: FileRef,
    progress: number,
    bytesCompleted: number,
    size: number,
    // Bytes/s: downloading, or the best measured while a season chooses.
    rate?: number,
    // Seconds left at the current rate.
    eta?: number,
    // Kept copies of the episode (more than one: a duplicate).
    copies: number,
    // A download of it that failed while another copy exists (another
    // quality, or the stuck file a retry replaced): said until dismissed.
    failure?: VideoFailure,
};

// VideoFailure is a failed download of an episode that has a copy anyway.
type VideoFailure = {
    job: string,
    quality?: string,
    reason: string,
};

// VideoState is an episode's download, in the words every client uses.
type VideoState = 'choosing' | 'downloading' | 'waiting' | 'paused' | 'stuck' | 'failed' | 'done';

// WeakSeeders: a source with fewer live seeders is weak (a tier by its best
// source, a season row by its weakest episode).
const WeakSeeders = 10;

export type { Addon, AddonManifest, AddonResource, AddonsRequest, BehaviorHints, CandidateView, CastErrorCode, CastMethod, CastSession, CastState, CastStatus, CastTV, DeepLinks, DiskInfo, Download, DownloadJob, DownloadKind, DownloadMeta, DownloadPatch, DownloadPhase, DownloadRequest, DownloadState, EngineState, Episode, FileRef, IncomingStats, JobKind, JobOutcome, JobReason, JobRequest, JobShow, JobSource, JobState, JobVideo, PatchOp, PlannedView, PlayAction, PlayCommand, PlayErrorCode, PlayEvent, PlayEventKind, PlayRequest, PlayResult, PlaySession, PlayState, PlayerFacts, RaceView, RankedSource, RankedTier, ScrapeRequest, ScrapeResult, SeasonRequest, SeasonRow, SeasonSkipped, SeasonView, StatePatch, StateSnapshot, StepView, Stream, StreamAddon, StreamAddonManifest, StreamGroup, StreamSource, SwapCommand, TooBigFile, VideoDownload, VideoFailure, VideoState };
export { WeakSeeders };
