// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestKeepAwakeAndExitWhenDone: the system is kept awake while a download is
// being fetched, and exit-when-done signals once nothing is left to fetch and
// nothing is being read.
func TestKeepAwakeAndExitWhenDone(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	var mu sync.Mutex
	var calls []bool
	m.dl.mu.Lock()
	m.dl.awake = func(on bool) { mu.Lock(); calls = append(calls, on); mu.Unlock() }
	m.dl.awakeOn = false
	m.dl.mu.Unlock()
	last := func() (bool, int) {
		mu.Lock()
		defer mu.Unlock()
		if len(calls) == 0 {
			return false, 0
		}
		return calls[len(calls)-1], len(calls)
	}
	drained := func() bool {
		select {
		case <-m.Drained():
			return true
		default:
			return false
		}
	}

	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{}); err != nil {
		t.Fatal(err)
	}
	m.SetExitWhenDone(true)
	m.tickDownloads()
	if on, n := last(); !on || n != 1 {
		t.Fatalf("awake calls = %v; want [true]", calls)
	}
	if drained() {
		t.Fatal("drained while a download is incomplete")
	}

	e = completeOnDisk(t, m, e, e1)
	r, _, err := e.NewReader(e1)
	if err != nil {
		t.Fatal(err)
	}
	m.tickDownloads()
	if on, _ := last(); on {
		t.Fatalf("still kept awake with no download to fetch: %v", calls)
	}
	if drained() {
		t.Fatal("drained while a torrent is being read")
	}
	_ = r.Close()
	m.tickDownloads()
	select {
	case <-m.Drained():
	case <-time.After(5 * time.Second):
		t.Fatal("not drained once downloads were done and nothing read")
	}
}

// TestExitWhenDoneOff: without exit-when-done, finishing never signals.
func TestExitWhenDoneOff(t *testing.T) {
	m, _ := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	m.tickDownloads()
	select {
	case <-m.Drained():
		t.Fatal("drained with exit-when-done off")
	default:
	}
}

// completeOnDisk makes file idx really downloaded: its data on disk at full
// size and its pieces complete, as the torrent finds them when it loads (the
// sampler reads a "complete" record against the torrent: review M5). It
// returns the reloaded engine.
func completeOnDisk(t *testing.T, m *manager, e *engine, idx int) *engine {
	t.Helper()
	var raw bytes.Buffer
	mi := e.t.Metainfo()
	if err := mi.Write(&raw); err != nil {
		t.Fatal(err)
	}
	info := e.t.Info()
	f := e.t.Files()[idx]
	full := filepath.Join(m.cfg.CacheRoot, e.infoHash, filepath.FromSlash(f.Path()))
	// Under the lock a load needs: the downloads job resumes the record as
	// soon as it's unloaded, and would find the file half written.
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.unloadLocked(e.infoHash, e)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(full + ".part")
		if err := os.WriteFile(full, make([]byte, f.Length()), 0o600); err != nil {
			t.Fatal(err)
		}
		ih := metainfo.NewHashFromHex(e.infoHash)
		for i := f.Offset() / info.PieceLength; i*info.PieceLength < f.Offset()+f.Length(); i++ {
			if err := m.completion.Set(metainfo.PieceKey{InfoHash: ih, Index: int(i)}, g.Some(true)); err != nil {
				t.Fatal(err)
			}
		}
	}()
	eng, err := m.EnsureEngine(e.infoHash, types.AddOptions{MetaInfo: raw.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	ne := eng.(*engine)
	// The downloads job may have loaded it again first, without the
	// metadata (it resumes incomplete records): give it the info.
	if !ne.hasInfo() {
		if err := ne.t.SetInfoBytes(mi.InfoBytes); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-ne.t.GotInfo():
	case <-time.After(10 * time.Second):
		t.Fatal("the reloaded torrent has no metadata")
	}
	return ne
}
