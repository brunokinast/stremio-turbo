// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
)

// TestOutlivesItsOutput: a server whose app is gone keeps running when
// something writes to stderr.
func TestOutlivesItsOutput(t *testing.T) {
	if os.Getenv("OUTLIVE_OUTPUT") == "1" {
		outliveOutput()
		fmt.Fprintln(os.Stderr, "nobody reads this")
		os.Exit(0)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestOutlivesItsOutput$")
	cmd.Env = append(os.Environ(), "OUTLIVE_OUTPUT=1")
	cmd.Stderr = w
	if err := cmd.Run(); err != nil {
		t.Fatalf("a write to a closed stderr ended the server: %v", err)
	}
}
