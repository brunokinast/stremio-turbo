// Stremio Turbo: diagnostics types (traces, dials, incoming connections).

package types

import "time"

// IncomingStats is GET /network-info's `incoming`: accepted incoming peer
// connections since start (none after a while means the port is unreachable).
type IncomingStats struct {
	Count      int64      `json:"count"`
	LastAt     *time.Time `json:"lastAt"`
	ListenPort int        `json:"listenPort"`
	// ActiveSince is when the longest-loaded torrent was added; null when none is.
	ActiveSince *time.Time `json:"activeSince"`
	// Unreachable: torrents have been loaded for IncomingGrace and no peer
	// ever connected in, so the listening port can't be reached (no router
	// forward), which on small swarms costs most of the speed.
	Unreachable bool `json:"unreachable"`
}

// IncomingGrace is how long torrents must have been loaded with no incoming
// connection before the port counts as unreachable.
const IncomingGrace = 5 * time.Minute

// IncomingReporter is implemented by an engine manager that counts incoming
// peer connections (GET /network-info's `incoming`).
type IncomingReporter interface {
	Incoming() IncomingStats
}

// TraceRequestTagger is implemented by a stream reader that records which
// HTTP request reads it (the trace's per-request access log).
type TraceRequestTagger interface {
	SetTraceRequest(id uint64)
}

// DialRecord is one entry of a torrent's connection log (GET
// /debug/dials/:infoHash).
type DialRecord struct {
	Address string `json:"address"`
	// Source is how the peer was found (anacrolix code, e.g. "Hg" DHT, "Tr"
	// tracker, "X" PEX, "I" incoming).
	Source string `json:"source"`
	// Network is the transport that connected (e.g. "tcp4", "utp6"); empty
	// for a failed attempt.
	Network  string `json:"network"`
	Outgoing bool   `json:"outgoing"`
	// StartedMs is when the attempt started, in ms since the torrent was added.
	StartedMs  int64 `json:"startedMs"`
	DurationMs int64 `json:"durationMs"`
	// WaitMs is the part of DurationMs spent waiting for the client-wide dial
	// rate limit before dialing (RIVULET_DIAL_RATE).
	WaitMs int64  `json:"waitMs"`
	Result string `json:"result"` // DialConnected, DialRefused, DialTimeout, DialHandshake or DialOther
	Error  string `json:"error,omitempty"`
	// Outgoing attempts: the dial timeout used, the torrent's and the client's
	// half-open attempts and the torrent's waiting addresses when it started,
	// each transport's dial, and each protocol handshake tried.
	TimeoutMs       int64          `json:"timeoutMs,omitempty"`
	HalfOpenTorrent int            `json:"halfOpenTorrent,omitempty"`
	HalfOpenClient  int            `json:"halfOpenClient,omitempty"`
	PendingPeers    int            `json:"pendingPeers,omitempty"`
	Legs            []DialLeg      `json:"legs,omitempty"`
	Handshakes      []HandshakeLeg `json:"handshakes,omitempty"`
}

// DialLeg is one transport's dial in an outgoing attempt.
type DialLeg struct {
	Network    string `json:"network"`
	DurationMs int64  `json:"durationMs"`
	Result     string `json:"result"`
	Error      string `json:"error,omitempty"`
}

// HandshakeLeg is one BitTorrent handshake on a dialled connection.
type HandshakeLeg struct {
	Network    string `json:"network"`
	Obfuscated bool   `json:"obfuscated"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error,omitempty"`
}

// Trace is a torrent's diagnostic record (GET /debug/trace/:infoHash): what
// happened during a play, second by second, so a slow start or a stall can be
// explained from one capture. Times are ms since the torrent was added
// (Created); each list is bounded and keeps the newest entries.
type Trace struct {
	Created     time.Time      `json:"created"`
	Events      []TraceEvent   `json:"events"`
	Stalls      []ReadStall    `json:"stalls"`
	Requests    []TraceRequest `json:"requests"`
	PeerSamples []PeerSample   `json:"peerSamples"`
	Storage     StorageTrace   `json:"storage"`
	// Start-up instruments: every read wait with what held up its chunk, critical requests moved
	// between peers, the progress of pieces stream reads were blocked on, useful bytes per file
	// per second, and reads' waits for in-flight piece writes.
	ReaderWaits       []ReaderWait         `json:"readerWaits"`
	CriticalSteals    []CriticalSteal      `json:"criticalSteals"`
	BlockedPieces     []BlockedPieceSample `json:"blockedPieces"`
	FileBytes         []FileBytes          `json:"fileBytes"`
	PendingWriteWaits PendingWriteWaits    `json:"pendingWriteWaits"`
	// How the torrent got its peers: where addresses came from, the dial
	// pipeline second by second, and why connections closed.
	Supply SupplyTrace `json:"supply"`
}

// SupplyTrace is a torrent's peer supply record.
type SupplyTrace struct {
	Samples   []SupplySample    `json:"samples"`
	Announces []TrackerAnnounce `json:"announces"`
	Dht       []DhtBatch        `json:"dht"`
	Closes    []ConnClose       `json:"closes"`
}

// SupplySample is the dial pipeline at one moment: addresses waiting by
// source, attempts in progress, connections, and the addresses offered so far
// by source (new or changed) and repeated (already known).
type SupplySample struct {
	AtMs             int64          `json:"atMs"`
	PendingBySource  map[string]int `json:"pendingBySource"`
	HalfOpen         int            `json:"halfOpen"`
	MaxHalfOpen      int            `json:"maxHalfOpen"`
	Established      int            `json:"established"`
	MaxEstablished   int            `json:"maxEstablished"`
	WantPeers        bool           `json:"wantPeers"`
	DialTimeoutMs    int64          `json:"dialTimeoutMs"`
	OfferedBySource  map[string]int `json:"offeredBySource"`
	RepeatedBySource map[string]int `json:"repeatedBySource"`
	RejectedBySource map[string]int `json:"rejectedBySource,omitempty"`
}

// TrackerAnnounce is one tracker announce and what it returned.
type TrackerAnnounce struct {
	AtMs       int64  `json:"atMs"` // when it started
	URL        string `json:"url"`
	Event      string `json:"event,omitempty"`
	NumWant    int32  `json:"numWant"`
	DurationMs int64  `json:"durationMs"`
	Peers      int    `json:"peers"`
	Added      int    `json:"added"`
	Seeders    int32  `json:"seeders"`
	Leechers   int32  `json:"leechers"`
	IntervalS  int64  `json:"intervalS"`
	Error      string `json:"error,omitempty"`
}

// DhtBatch is one batch of peers from a DHT get_peers lookup.
type DhtBatch struct {
	AtMs  int64 `json:"atMs"`
	Peers int   `json:"peers"`
	Added int   `json:"added"`
}

// ConnClose is a peer connection closing.
type ConnClose struct {
	AtMs       int64  `json:"atMs"`
	Address    string `json:"address"`
	Source     string `json:"source"`
	Network    string `json:"network"`
	Outgoing   bool   `json:"outgoing"`
	Reason     string `json:"reason"`
	Error      string `json:"error,omitempty"`
	LifetimeMs int64  `json:"lifetimeMs"` // since its handshake; 0 if it never completed one
	Downloaded int64  `json:"downloaded"`
	Uploaded   int64  `json:"uploaded"`
}

// ReaderWait is a read that waited at least 20 ms for data, with the state of
// the chunk it waited for when the wait began. Estimates are -1 when unknown.
type ReaderWait struct {
	AtMs      int64   `json:"atMs"`
	File      int     `json:"file"`
	Offset    int64   `json:"offset"`
	WaitedMs  float64 `json:"waitedMs"`
	Requested bool    `json:"requested"`
	// The peer the chunk was requested from, how long before, how many of its
	// requests were ahead, its rate (KiB/s) and its expected delivery.
	Holder           string  `json:"holder,omitempty"`
	HolderNetwork    string  `json:"holderNetwork,omitempty"`
	RequestedAgoMs   float64 `json:"requestedAgoMs"`
	Ahead            int     `json:"ahead"`
	AheadLater       int     `json:"aheadLater,omitempty"`
	AheadOtherPieces int     `json:"aheadOtherPieces,omitempty"`
	HolderRateKiBs   float64 `json:"holderRateKiBs"`
	HolderEstimateMs float64 `json:"holderEstimateMs"`
	// The other peer expected to deliver a new request soonest.
	BestOther           string  `json:"bestOther,omitempty"`
	BestOtherNetwork    string  `json:"bestOtherNetwork,omitempty"`
	BestOtherEstimateMs float64 `json:"bestOtherEstimateMs"`
}

// CriticalSteal is a request a blocked reader needed, moved to a peer expected
// to deliver it sooner.
type CriticalSteal struct {
	AtMs           int64   `json:"atMs"`
	From           string  `json:"from"`
	To             string  `json:"to"`
	FromEstimateMs float64 `json:"fromEstimateMs"`
	ToEstimateMs   float64 `json:"toEstimateMs"`
	// The request had waited longer than its holder should have needed (it was
	// likely dropped); FromEstimateMs is then at least that wait.
	Overdue bool `json:"overdue,omitempty"`
}

// BlockedPieceSample is a once-a-second snapshot of a piece a stream read has
// been waiting on for at least 250 ms.
type BlockedPieceSample struct {
	AtMs         int64 `json:"atMs"`
	File         int   `json:"file"`
	Piece        int   `json:"piece"`
	BlockedMs    int64 `json:"blockedMs"`
	Chunks       int   `json:"chunks"`
	Have         int   `json:"have"`
	Outstanding  int   `json:"outstanding"`
	Requesters   int   `json:"requesters"`
	Availability int   `json:"availability"`
	Priority     int   `json:"priority"`
}

// FileBytes is the useful bytes received for one file in each second since the
// trace began.
type FileBytes struct {
	File      int     `json:"file"`
	PerSecond []int64 `json:"perSecond"`
}

// PendingWriteWaits is the time reads waited for a piece's in-flight writes.
type PendingWriteWaits struct {
	Count   int64   `json:"count"`
	TotalMs float64 `json:"totalMs"`
	MaxMs   float64 `json:"maxMs"`
}

// TraceEvent is a milestone such as "metadata", "first-unchoke" or
// "first-byte-read"; each is recorded once per torrent.
type TraceEvent struct {
	AtMs   int64  `json:"atMs"`
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
}

// ReadStall is a stream read that waited at least 250 ms for data: the
// server-side definition of buffering. First marks the reader's first read
// (time to first byte), which is recorded whatever its length.
type ReadStall struct {
	AtMs       int64  `json:"atMs"`
	DurationMs int64  `json:"durationMs"`
	File       int    `json:"file"`
	Offset     int64  `json:"offset"`
	Piece      int    `json:"piece"`
	Request    uint64 `json:"request,omitempty"`
	First      bool   `json:"first,omitempty"`
}

// TraceRequest is one HTTP request under the torrent's routes (stream,
// create, remove, subtitles), for seeing exactly what a player and the
// server's own helpers read and how long each waited for its first byte.
type TraceRequest struct {
	ID        uint64 `json:"id"`
	AtMs      int64  `json:"atMs"`
	Class     string `json:"class"`
	Method    string `json:"method"`
	Range     string `json:"range,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
	Status    int    `json:"status"`
	// FirstByteMs is the delay to the first body byte; -1 if none was sent.
	FirstByteMs int64 `json:"firstByteMs"`
	Bytes       int64 `json:"bytes"`
	DurationMs  int64 `json:"durationMs"`
	// End is "done", "client-closed" or "error".
	End string `json:"end"`
}

// PeerSample is one peer connection's state, sampled once a second while a
// stream reader is open.
type PeerSample struct {
	AtMs           int64      `json:"atMs"`
	Address        string     `json:"address"`
	Client         string     `json:"client,omitempty"`
	Network        string     `json:"network"`
	Source         string     `json:"source"`
	Outgoing       bool       `json:"outgoing"`
	Downloaded     int64      `json:"downloaded"`
	Pieces         int        `json:"pieces"`
	Outstanding    int        `json:"outstanding"`
	Cancelled      int        `json:"cancelled"`
	MaxRequests    int        `json:"maxRequests"`
	Interested     bool       `json:"interested"`
	PeerChoking    bool       `json:"peerChoking"`
	PeerInterested bool       `json:"peerInterested"`
	Choking        bool       `json:"choking"`
	Snubbed        bool       `json:"snubbed"`
	QueueMs        int64      `json:"queueMs"` // the queue time the request limit is sized to
	RTTMs          int64      `json:"rttMs"`   // round-trip estimate, 0 until known
	UTP            *UTPSample `json:"utp,omitempty"`
	TCP            *TCPSample `json:"tcp,omitempty"`
}

// TCPSample is a TCP connection's kernel state (Windows SIO_TCP_INFO; counters
// cumulative): whether the receive window, the path or the sender limits it.
type TCPSample struct {
	RTTMs          int64  `json:"rttMs"`
	MinRTTMs       int64  `json:"minRttMs"`
	RcvWnd         uint32 `json:"rcvWnd"` // window we advertise
	RcvBuf         uint32 `json:"rcvBuf"` // receive buffer (auto-tuned)
	BytesIn        uint64 `json:"bytesIn"`
	BytesReordered uint32 `json:"bytesReordered"`
	DupAcksIn      uint32 `json:"dupAcksIn"`
	BytesRetrans   uint32 `json:"bytesRetrans"` // ours (requests), for completeness
	Timeouts       uint32 `json:"timeouts"`
}

// UTPSample is a uTP connection's transport state (cumulative counters).
type UTPSample struct {
	RTTMs                  int64  `json:"rttMs"`
	RTOMs                  int64  `json:"rtoMs"`
	InOrder                uint64 `json:"inOrder"`
	Duplicates             uint64 `json:"duplicates"`
	ReorderInserts         uint64 `json:"reorderInserts"`
	ReorderTooFar          uint64 `json:"reorderTooFar"`
	ReorderPeak            int    `json:"reorderPeak"`
	ReorderCount           int    `json:"reorderCount"`
	ReorderBytes           int    `json:"reorderBytes"`
	ReorderSpan            int    `json:"reorderSpan"`
	PayloadEstimate        int    `json:"payloadEstimate"`
	AcksSent               uint64 `json:"acksSent"`
	SelectiveAcks          uint64 `json:"selectiveAcks"`
	DuplicateAcks          uint64 `json:"duplicateAcks"`
	WindowUpdatesImmediate uint64 `json:"windowUpdatesImmediate"`
	WindowUpdatesScheduled uint64 `json:"windowUpdatesScheduled"`
	CurWindow              int    `json:"curWindow"`
	MaxWindow              int    `json:"maxWindow"`
	LastRcvWindow          int    `json:"lastRcvWindow"`
	ReadBuffered           int    `json:"readBuffered"`
}

// StorageTrace times piece-data writes and piece completion. A chunk write
// stalls its connection's read loop; MarkComplete runs between a piece
// passing its hash check and readers being woken.
type StorageTrace struct {
	ChunkWrites     int64         `json:"chunkWrites"`
	ChunkWriteMs    float64       `json:"chunkWriteMs"`
	SlowWrites      []SlowWrite   `json:"slowWrites"`
	MarkCompletions []PieceTiming `json:"markCompletions"`
}

// SlowWrite is a chunk write that took at least 10 ms.
type SlowWrite struct {
	AtMs       int64   `json:"atMs"`
	Piece      int     `json:"piece"`
	Begin      int64   `json:"begin"`
	DurationMs float64 `json:"durationMs"`
	Error      string  `json:"error,omitempty"`
}

// PieceTiming is one verified piece's MarkComplete.
type PieceTiming struct {
	AtMs       int64   `json:"atMs"`
	Piece      int     `json:"piece"`
	DurationMs float64 `json:"durationMs"`
}

// LockHold is a hold of the BitTorrent client's lock of at least 50 ms (GET
// /debug/locks). While held, peer connections cannot process messages.
type LockHold struct {
	At       time.Time `json:"at"`
	HeldMs   float64   `json:"heldMs"`
	LockedAt string    `json:"lockedAt"`
}

// PeerConn describes one live peer connection, for diagnosing why a swarm
// does or doesn't deliver (e.g. connected peers that never send metadata).
type PeerConn struct {
	Address string `json:"address"`
	// Network is the transport, e.g. "tcp4", "tcp6", "utp4", "utp6".
	Network string `json:"network"`
	// Outgoing is true when we dialled the peer, false when it connected to us.
	Outgoing bool `json:"outgoing"`
	// Source is how the peer was found (anacrolix peer source code, e.g. "Hg"
	// DHT, "Tr" tracker, "X" PEX, "I" incoming).
	Source string `json:"source"`
	Client string `json:"client"`
	// Extended is whether the peer supports the extension protocol, needed
	// to fetch metadata from it.
	Extended       bool    `json:"extended"`
	MetadataChunks int64   `json:"metadataChunks"`
	Downloaded     int64   `json:"downloaded"`
	DownloadSpeed  float64 `json:"downloadSpeed"`
	// Pieces the peer has (0 until it tells us).
	Pieces int `json:"pieces"`
}
