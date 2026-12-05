package tsgen

import (
	"os"
	"path/filepath"
	"testing"
)

// The UI's copy of the types is the generated one: this fails when the Go
// types changed without `mise run gen` (UPDATE_GENERATED=1 rewrites it).
func TestGeneratedTypesUpToDate(t *testing.T) {
	got, err := Generate(filepath.Join("..", "types"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join("..", "..", "..", "ui", "src", "engine", "generated.ts")
	if os.Getenv("UPDATE_GENERATED") != "" {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("%v (run mise run gen)", err)
	}
	if string(want) != got {
		t.Fatalf("%s is out of date: run mise run gen", out)
	}
}
