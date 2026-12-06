// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package media

import (
	"strings"
	"testing"
)

// Android's MediaCodec encoder takes 8-bit frames only: even an 8-bit
// unscaled source gets the format conversion, and a scaled one the scale.
func TestVideoEncodeArgsMediaCodec(t *testing.T) {
	tc, cfg := testSessionConfig()
	for _, c := range []struct {
		scaled bool
		vf     string
	}{{false, "format=yuv420p"}, {true, "format=yuv420p,scale=1280:720"}} {
		a := strings.Join(videoEncodeArgs("h264_mediacodec", false, 1280, 720, c.scaled, tc, cfg, tonemapPlan{}), " ")
		if !strings.HasPrefix(a, "-vf "+c.vf+" -c:v h264_mediacodec -bitrate_mode vbr -g ") || !strings.Contains(a, "-b:v "+tc.videoBitrate) {
			t.Errorf("scaled=%v: %s", c.scaled, a)
		}
	}
}
