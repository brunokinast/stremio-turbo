package cast

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/logging"
)

// MediaInfo is one ffprobe of a torrent file the gateway serves: what the
// format choices (play it as is or through HLS, tone mapping) are made from.
// A torrent file's URL (/<infoHash>/<index>) carries no extension to go by.
type MediaInfo struct {
	JSON         []byte  // ffprobe -show_format -show_streams
	Format       string  // format_name, e.g. "mov,mp4,m4a,3gp,3g2,mj2"
	Video, Audio string  // the first video and audio codec ("" for none)
	Transfer     string  // the video's color_transfer: "smpte2084" (HDR10, PQ), "arib-std-b67" (HLG)
	DolbyVision  int     // the Dolby Vision profile (0: none)
	Size         int64   // bytes (0: unknown)
	Duration     float64 // seconds (0: unknown)
}

// PlaysDirect reports whether a browser or the Default Media Receiver plays
// it as is: MP4 with H.264, VP9 or AV1 video and AAC, MP3 or Opus audio (or
// none). HEVC is left out: desktop browsers and older receivers lack it.
func (m MediaInfo) PlaysDirect() bool {
	return strings.Contains(m.Format, "mp4") &&
		slices.Contains([]string{"h264", "vp9", "av1"}, m.Video) &&
		slices.Contains([]string{"", "aac", "mp3", "opus"}, m.Audio)
}

// SilentOnTVs reports audio TVs' own players play without sound while
// saying they play (Samsung AU7700, 2026-12-13: DTS and TrueHD give "Audio
// data not supported" and transport PLAYING): the original can't go as is.
func (m MediaInfo) SilentOnTVs() bool {
	return slices.Contains([]string{"dts", "truehd", "mlp"}, m.Audio)
}

// NoHDR10Base reports Dolby Vision without an HDR10 base layer (profile 5):
// a TV without Dolby Vision shows it in wrong colours, as is or remuxed.
func (m MediaInfo) NoHDR10Base() bool { return m.DolbyVision == 5 }

// HLG reports HLG video: the AU7700 plays it over DLNA without HDR.
func (m MediaInfo) HLG() bool { return m.Transfer == "arib-std-b67" }

// Mime is the container's MIME type, as DLNA TVs match it ("" if unknown).
func (m MediaInfo) Mime() string {
	switch f := m.Format; {
	case strings.Contains(f, "mp4"):
		return "video/mp4"
	case strings.Contains(f, "matroska"):
		return "video/x-matroska"
	case f == "mpegts":
		return "video/mp2t"
	case f == "avi":
		return "video/x-msvideo"
	}
	return ""
}

func parseMediaInfo(out []byte) MediaInfo {
	var r struct {
		Format struct {
			FormatName string `json:"format_name"`
			Size       string `json:"size"`
			Duration   string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType     string `json:"codec_type"`
			CodecName     string `json:"codec_name"`
			ColorTransfer string `json:"color_transfer"`
			SideData      []struct {
				Type      string `json:"side_data_type"`
				DVProfile int    `json:"dv_profile"`
			} `json:"side_data_list"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	m := MediaInfo{JSON: out}
	if json.Unmarshal(out, &r) != nil {
		return m
	}
	m.Format = r.Format.FormatName
	m.Size, _ = strconv.ParseInt(r.Format.Size, 10, 64)
	m.Duration, _ = strconv.ParseFloat(r.Format.Duration, 64)
	for _, s := range r.Streams {
		switch {
		case s.CodecType == "video" && m.Video == "" && s.Disposition.AttachedPic == 0:
			m.Video, m.Transfer = s.CodecName, s.ColorTransfer
			for _, sd := range s.SideData {
				if strings.Contains(sd.Type, "DOVI") {
					m.DolbyVision = sd.DVProfile
				}
			}
		case s.CodecType == "audio" && m.Audio == "":
			m.Audio = s.CodecName
		}
	}
	return m
}

// Probe returns the MediaInfo of the torrent file at filePath (one ffprobe
// per file, cached); false without ffmpeg, for other paths, or when the
// probe fails.
func (g *Gateway) Probe(ctx context.Context, filePath string) (MediaInfo, bool) {
	g.mu.Lock()
	ffmpeg := g.ffmpeg
	info, ok := g.probes[filePath]
	g.mu.Unlock()
	if ok || ffmpeg == "" || !isFilePath(filePath) {
		return info, ok
	}
	ffprobe := filepath.Join(filepath.Dir(ffmpeg), strings.Replace(filepath.Base(ffmpeg), "ffmpeg", "ffprobe", 1))
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams",
		"http://"+g.selfHost+filePath).Output()
	if err != nil {
		logging.For("cast").Warn("probing a file for the TV failed", "err", err)
		return MediaInfo{}, false
	}
	info = parseMediaInfo(out)
	g.mu.Lock()
	g.probes[filePath] = info
	g.mu.Unlock()
	return info, true
}
