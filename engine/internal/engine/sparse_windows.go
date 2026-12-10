// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

//go:build windows

package engine

import (
	"os"

	"golang.org/x/sys/windows"
)

// setSparse marks f sparse, so the bytes it skips take no disk (as the
// torrent storage does for its files: deps/torrent/storage/sys_windows.go).
func setSparse(f *os.File) {
	var returned uint32
	_ = windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &returned, nil)
}
