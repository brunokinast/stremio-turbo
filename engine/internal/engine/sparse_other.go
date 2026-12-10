// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

//go:build !windows

package engine

import "os"

// setSparse: unix filesystems leave holes by themselves.
func setSparse(*os.File) {}
