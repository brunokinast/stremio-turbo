package engine

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestDeleteDoesntCountItself: deleting the last kept video beside a test's
// sliver of another deletes the folder; the video being deleted doesn't make
// the folder worth keeping (review M3).
func TestDeleteDoesntCountItself(t *testing.T) {
	old := testResidueBytes
	testResidueBytes = 6 << 20
	t.Cleanup(func() { testResidueBytes = old })
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{}); err != nil {
		t.Fatal(err)
	}
	m.sampleOne(downloadKey{e.infoHash, e1}, time.Now())
	dir := filepath.Join(m.cfg.CacheRoot, e.infoHash, "pack")
	_ = os.MkdirAll(dir, 0o700)
	if err := os.WriteFile(filepath.Join(dir, "Show.S01E01.mkv.part"), make([]byte, 8<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Other.mkv.part"), make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.RemoveDownload(e.infoHash, e1); err != nil {
		t.Fatal(err)
	}
	m.dl.mu.Lock()
	_, marked := m.dl.entries[downloadKey{e.infoHash, leftoverIdx}]
	m.dl.mu.Unlock()
	if marked {
		t.Fatal("the folder was kept under a marker for 2 MiB of residue")
	}
	if _, err := os.Stat(filepath.Join(m.cfg.CacheRoot, e.infoHash)); !os.IsNotExist(err) {
		t.Fatalf("the folder stayed: %v", err)
	}
}

// TestLapseSparesAPromotedTest: a test kept by the user between the lapse
// list and its delete stays (review M1).
func TestLapseSparesAPromotedTest(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{Kind: types.DownloadTemporary, Origin: "picker"}); err != nil {
		t.Fatal(err)
	}
	k := downloadKey{e.infoHash, e1}
	m.dl.mu.Lock()
	m.dl.entries[k].leaseUntil = time.Now().Add(-time.Second)
	m.dl.mu.Unlock()
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{Kind: types.DownloadKept, Origin: "manual"}); err != nil {
		t.Fatal(err)
	}
	if m.deleteDownload(k, stillLapsed) {
		t.Fatal("the lapse deleted a kept file")
	}
	if _, ok := recordOf(t, m, e.infoHash, e1); !ok {
		t.Fatal("the kept record is gone")
	}
}

// TestReleaseDownload: a release deletes what only its origins wanted.
func TestReleaseDownload(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	mi := e.t.Metainfo()
	var raw bytes.Buffer
	if err := mi.Write(&raw); err != nil {
		t.Fatal(err)
	}
	// With the metadata: a file's delete unloads the torrent, and the next add loads it again.
	opts := types.AddOptions{MetaInfo: raw.Bytes()}
	add := func(kind types.DownloadKind, origin string) {
		t.Helper()
		if _, err := m.AddDownload(e.infoHash, e1, opts, types.DownloadRequest{Kind: kind, Origin: origin}); err != nil {
			t.Fatal(err)
		}
	}
	exists := func() bool { _, ok := recordOf(t, m, e.infoHash, e1); return ok }
	// Another kept file keeps the torrent (and its metadata) between cases.
	if _, err := m.AddDownload(e.infoHash, fileIndex(t, e, "Show.S01E02.mkv"), types.AddOptions{}, types.DownloadRequest{}); err != nil {
		t.Fatal(err)
	}

	add(types.DownloadTemporary, "picker")
	if !m.ReleaseDownload(e.infoHash, e1, []string{"picker"}, true) || exists() {
		t.Fatal("a test wasn't dropped")
	}

	add(types.DownloadTemporary, "picker")
	add(types.DownloadKept, "manual") // the user kept the tested file
	if m.ReleaseDownload(e.infoHash, e1, []string{"picker"}, true) || !exists() {
		t.Fatal("dropping the test deleted the user's download")
	}
	if d, _ := recordOf(t, m, e.infoHash, e1); len(d.Origins) != 1 || d.Origins[0] != "manual" {
		t.Fatalf("origins %v, want [manual]", d.Origins)
	}
	e2 := fileIndex(t, e, "Show.S01E02.mkv")
	if m.ReleaseDownload(e.infoHash, e2, []string{"next"}, false) {
		t.Fatal("a release deleted a record its origins never held")
	}
	if !m.ReleaseDownload(e.infoHash, e1, []string{"manual"}, false) || exists() {
		t.Fatal("a download wanted by its own origin alone wasn't deleted")
	}
}

// TestCompleteIsACache: a finished file that lost its data (removed, cut
// short) is fetched again, not shown done forever (review M5).
func TestCompleteIsACache(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1 := fileIndex(t, e, "Show.S01E01.mkv")
	if _, err := m.AddDownload(e.infoHash, e1, types.AddOptions{}, types.DownloadRequest{}); err != nil {
		t.Fatal(err)
	}
	k := downloadKey{e.infoHash, e1}
	m.dl.mu.Lock()
	m.dl.entries[k].Complete = true
	m.dl.mu.Unlock()
	m.sampleOne(k, time.Now())
	if d, _ := recordOf(t, m, e.infoHash, e1); d.State == types.DownloadComplete {
		t.Fatalf("a file with no data still reads complete: %+v", d)
	}
	e = completeOnDisk(t, m, e, e1)
	m.sampleOne(k, time.Now())
	if d, _ := recordOf(t, m, e.infoHash, e1); d.State != types.DownloadComplete {
		t.Fatalf("a file all on disk reads %q", d.State)
	}
}

// TestDeletePlayingIsRefused: the file being played isn't deleted (its next
// read would keep it again, review L3); another file of the torrent is.
func TestDeletePlayingIsRefused(t *testing.T) {
	m, e := newTestEngine(t, 0, newSeasonPackTorrent(t, 256<<10))
	e1, e2 := fileIndex(t, e, "Show.S01E01.mkv"), fileIndex(t, e, "Show.S01E02.mkv")
	for _, idx := range []int{e1, e2} {
		if _, err := m.AddDownload(e.infoHash, idx, types.AddOptions{}, types.DownloadRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	r, _, err := e.NewReader(e1)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := m.RemoveDownload(e.infoHash, e1); !errors.Is(err, ErrDownloadBusy) {
		t.Fatalf("deleting the playing file: %v", err)
	}
	if err := m.RemoveDownload(e.infoHash, e2); err != nil {
		t.Fatalf("deleting another file of it: %v", err)
	}
}
