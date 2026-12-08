// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package media

import (
	"strings"
	"testing"
)

// fakeDecoders swaps the -decoders probe for list and resets the caches.
func fakeDecoders(t *testing.T, list string) *int {
	t.Helper()
	calls := 0
	orig := decodersOutput
	reset := func() {
		hwDecMu.Lock()
		hwDecLists = map[string]string{}
		hwDecFailed = map[string]int{}
		hwDecMu.Unlock()
	}
	reset()
	decodersOutput = func(string) string { calls++; return list }
	t.Cleanup(func() { decodersOutput = orig; reset() })
	return &calls
}

func TestHWDecodeArgs(t *testing.T) {
	calls := fakeDecoders(t, " V..... h264_mediacodec      H.264 Android MediaCodec decoder (codec h264)\n V..... hevc_mediacodec      H.265 Android MediaCodec decoder (codec hevc)\n")
	if a := strings.Join(HWDecodeArgs("ffmpeg", "hevc"), " "); a != "-c:v hevc_mediacodec -ndk_codec 1" {
		t.Fatal(a)
	}
	if a := HWDecodeArgs("ffmpeg", "av1"); a != nil {
		t.Fatal("not a measured codec:", a)
	}
	if a := HWDecodeArgs("ffmpeg", ""); a != nil {
		t.Fatal("no video:", a)
	}
	HWDecodeFailed("hevc", "test")
	if HWDecodeArgs("ffmpeg", "hevc") == nil {
		t.Fatal("one failure keeps it on")
	}
	HWDecodeFailed("hevc", "test")
	HWDecodeFailed("hevc", "test")
	if a := HWDecodeArgs("ffmpeg", "hevc"); a != nil {
		t.Fatal("after a failure:", a)
	}
	if HWDecodeArgs("ffmpeg", "h264") == nil {
		t.Fatal("a failure is per codec")
	}
	if *calls != 1 {
		t.Fatal("the decoders list is cached per binary:", *calls)
	}
}

func TestHWDecodeArgsDesktop(t *testing.T) {
	fakeDecoders(t, " V....D hevc                 HEVC (High Efficiency Video Coding)\n V..... hevc_cuvid           Nvidia CUVID HEVC decoder (codec hevc)\n")
	if a := HWDecodeArgs("ffmpeg", "hevc"); a != nil {
		t.Fatal("no MediaCodec decoder on a desktop build:", a)
	}
}

// The decoder options go right before -i (after the input seek), and only
// where video is decoded.
func TestBuildSegmentArgsHWDecode(t *testing.T) {
	m := &hlsManager{cfg: DefaultHLSConfig().normalize(1)}
	dec := []string{"-c:v", "hevc_mediacodec", "-ndk_codec", "1"}
	for _, kind := range []segKind{segMuxed, segVideoOnly, segAudioOnly} {
		j := testSegmentJob(m, 7, kind)
		j.hwDecode = dec
		got := strings.Join(m.buildSegmentArgs(j, hwEncoder{codec: "h264_mediacodec", isHW: true}, 10, "out.ts"), " ")
		has := strings.Contains(got, "-ss 18.000 -c:v hevc_mediacodec -ndk_codec 1 -protocol_whitelist http,tcp -i ")
		if has == (kind == segAudioOnly) {
			t.Errorf("kind %v: %s", kind, got)
		}
		j.hwDecode = nil
		if got := strings.Join(m.buildSegmentArgs(j, hwEncoder{codec: "libx264"}, 10, "out.ts"), " "); strings.Contains(got, "mediacodec") {
			t.Errorf("software: %s", got)
		}
	}
}
