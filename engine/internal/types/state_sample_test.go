package types

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestStateSample: apps/contract/state-sample.json, the /state document the
// native apps' tests read (Android's DownloadNotices), decodes strictly into
// the engine's types, so a renamed field fails here and not on a phone
// (trip-13: the apps still read "episodes" after it became "videos").
func TestStateSample(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "apps", "contract", "state-sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s StateSnapshot
	if err := dec.Decode(&s); err != nil {
		t.Fatalf("state-sample.json doesn't match the engine's types: %v", err)
	}
	if len(s.State.Downloads) == 0 || len(s.State.Videos) == 0 {
		t.Fatal("the sample needs downloads and videos")
	}
}
