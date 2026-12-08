// SPDX-FileCopyrightText: 2026 The rivulet-engine Authors
//
// SPDX-License-Identifier: MIT

package media

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// Hardware video decoding for transcodes, where the ffmpeg build has
// Android's MediaCodec decoders (the app's own build: scripts/
// ffmpeg-android.sh). Software decoding of 4K HEVC 10-bit was the bottleneck
// of every casting transcode on a phone: on a Galaxy S25 the 1080p tone-mapped
// H.264 chain ran at 0.87x real time decoding in software and 1.85x with
// hevc_mediacodec (docs/roadmap/casting-plans/s25-tests.md). Desktop builds
// don't list *_mediacodec, so nothing changes there.

// hwDecodable are the source codecs decoded in hardware when possible: the
// ones measured.
var hwDecodable = []string{"hevc", "h264"}

var (
	hwDecMu     sync.Mutex
	hwDecLists  = map[string]string{} // ffmpeg binary → its -decoders output
	hwDecFailed = map[string]int{}    // source codec → its decoder's failures here
	// decodersOutput runs `ffmpeg -hide_banner -decoders` (a var for tests).
	decodersOutput = func(ffmpeg string) string {
		ctx, cancel := context.WithTimeout(context.Background(), ffmpegDetectTimeout)
		defer cancel()
		out, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-decoders").Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
)

// HWDecodeArgs are the input options that decode codec (ffprobe's
// codec_name of the source's video) with ffmpeg's MediaCodec decoder, to go
// before -i; nil when the build has none for it or it failed before in this
// process. -ndk_codec 1 uses the NDK's MediaCodec: ffmpeg runs as a plain
// process, with no Java VM.
func HWDecodeArgs(ffmpeg, codec string) []string {
	if !slices.Contains(hwDecodable, codec) {
		return nil
	}
	name := codec + "_mediacodec"
	hwDecMu.Lock()
	defer hwDecMu.Unlock()
	if hwDecFailed[codec] >= hwDecodeMaxFailures {
		return nil
	}
	list, ok := hwDecLists[ffmpeg]
	if !ok {
		list = decodersOutput(ffmpeg)
		hwDecLists[ffmpeg] = list
	}
	if !strings.Contains(list, " "+name+" ") {
		return nil
	}
	return []string{"-c:v", name, "-ndk_codec", "1"}
}

// hwDecodeMaxFailures is how many failed transcodes turn hardware decoding
// of a codec off for the rest of the process. More than one: a decoder
// crashed once on the S25 (SIGABRT) and never again in the same conditions,
// and each failure costs only the attempt, since the caller retries the
// transcode in software.
const hwDecodeMaxFailures = 3

// HWDecodeFailed records that a transcode with HWDecodeArgs for codec
// failed; the caller retries it in software. After hwDecodeMaxFailures,
// HWDecodeArgs returns nil for codec.
func HWDecodeFailed(codec, reason string) {
	hwDecMu.Lock()
	hwDecFailed[codec]++
	n := hwDecFailed[codec]
	hwDecMu.Unlock()
	log := logging.For("media")
	if n == hwDecodeMaxFailures {
		log.Warn("hardware video decoding failed again, decoding in software from now on", "codec", codec, "failures", n, "reason", strings.TrimSpace(reason))
	} else if n < hwDecodeMaxFailures {
		log.Warn("hardware video decoding failed, this transcode decodes in software", "codec", codec, "failures", n, "reason", strings.TrimSpace(reason))
	}
}
