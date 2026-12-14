// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package api

import "testing"

// The AU7700's ProductCap, as recorded (2026-12-13).
func TestP2PMACFromProductCap(t *testing.T) {
	desc := `<sec:ProductCap>Resolution:1920X1080,ImageZoom,ImageRotate,Y2021,ENC,WebURIPlayable,SeekTRSupport,NavigateInPause,ScreenMirroringP2PMAC=b2:99:d7:34:48:de,UHD_SCREEN,SerialNumber=0CBC3HAR800285D,vdProductType=TV</sec:ProductCap>`
	m := p2pMAC.FindStringSubmatch(desc)
	if m == nil || m[1] != "b2:99:d7:34:48:de" {
		t.Fatalf("got %v", m)
	}
}
