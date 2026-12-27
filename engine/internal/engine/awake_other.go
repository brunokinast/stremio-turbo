// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

//go:build !windows && (!linux || android)

package engine

// systemKeepAwake is a no-op outside Windows and the Linux desktop (Android keeps
// itself awake: its download job does it).
func systemKeepAwake(bool) {}
