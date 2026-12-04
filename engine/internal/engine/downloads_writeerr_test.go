package engine

import (
	"errors"
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// A failed data write pauses the torrent's kept files with reason disk and
// shows in Disk(); resuming clears both.
func TestWriteErrorPausesRecord(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{}); err != nil {
		t.Fatal(err)
	}
	m.onWriteError(e.infoHash, e.t, errors.New("there is not enough space on the disk"))
	m.onWriteError(e.infoHash, e.t, errors.New("there is not enough space on the disk")) // later chunks: no change
	d, _ := recordOf(t, m, e.infoHash, e1)
	if d.State != types.DownloadPaused || d.PauseReason != types.PauseDisk {
		t.Fatalf("after the failure: state %q, reason %q", d.State, d.PauseReason)
	}
	if got := m.Disk().WriteError; got == "" {
		t.Fatal("Disk().WriteError empty")
	}
	e.mu.Lock()
	kept := e.isKeptLocked(e1)
	e.mu.Unlock()
	if kept {
		t.Fatal("still kept after the pause")
	}

	resume := false
	d, err := m.UpdateDownload(e.infoHash, e1, types.DownloadPatch{Paused: &resume})
	if err != nil {
		t.Fatal(err)
	}
	if d.State == types.DownloadPaused || d.PauseReason != "" || m.Disk().WriteError != "" {
		t.Fatalf("after resume: state %q, reason %q, write error %q", d.State, d.PauseReason, m.Disk().WriteError)
	}
}
