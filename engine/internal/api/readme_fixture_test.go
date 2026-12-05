package api

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// TestReadmeFixture builds the state document the README's Downloads capture
// shows (scripts/readme-images.mjs serves it as the engine's /state/stream)
// from the hand-written records in scripts/readme-fixtures/downloads.json,
// decoded strictly into the engine's types, so the fixture can't drift from
// them. UPDATE_GENERATED=1 (`mise run gen`) rewrites state.json.
func TestReadmeFixture(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "scripts", "readme-fixtures")
	raw, err := os.ReadFile(filepath.Join(dir, "downloads.json"))
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		Disk      types.DiskInfo   `json:"disk"`
		Downloads []types.Download `json:"downloads"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		t.Fatalf("downloads.json doesn't match the engine's types: %v", err)
	}
	// The derived fields, as the engine's sampler reads these states.
	phases := map[types.DownloadState]types.DownloadPhase{
		types.DownloadComplete:    types.DownloadPhaseComplete,
		types.DownloadDownloading: types.DownloadPhaseFetching,
		types.DownloadQueued:      types.DownloadPhaseQueued,
		types.DownloadPaused:      types.DownloadPhasePaused,
	}
	state := types.EngineState{Downloads: map[string]types.Download{}, Disk: &in.Disk}
	for _, d := range in.Downloads {
		phase, ok := phases[d.State]
		if !ok {
			t.Fatalf("%s: state %q has no fixture phase", d.Name, d.State)
		}
		d.Phase = phase
		if d.Size > 0 {
			d.Progress = float64(d.BytesCompleted) / float64(d.Size)
		}
		state.Downloads[types.DownloadStateKey(d)] = d
	}
	out, err := json.MarshalIndent(types.StateSnapshot{BootID: "readme", Rev: 1, State: state}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	out = append(out, '\n')
	path := filepath.Join(dir, "state.json")
	if os.Getenv("UPDATE_GENERATED") == "1" {
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if old, _ := os.ReadFile(path); !bytes.Equal(old, out) {
		t.Fatal("scripts/readme-fixtures/state.json is out of date: run mise run gen")
	}
}
