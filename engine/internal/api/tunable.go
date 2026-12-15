// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import (
	"sync/atomic"
	"time"
)

// tunable is a duration the code reads and tests shorten: atomic, since a
// test sets it while goroutines an earlier test started (a cast's poll, a
// resume seek) still read it.
type tunable struct{ v atomic.Int64 }

func newTunable(d time.Duration) *tunable {
	t := &tunable{}
	t.v.Store(int64(d))
	return t
}

func (t *tunable) get() time.Duration  { return time.Duration(t.v.Load()) }
func (t *tunable) set(d time.Duration) { t.v.Store(int64(d)) }
