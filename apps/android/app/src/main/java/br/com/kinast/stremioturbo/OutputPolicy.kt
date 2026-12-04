package br.com.kinast.stremioturbo

import android.media.MediaCodecInfo.CodecProfileLevel
import android.media.MediaCodecList
import org.json.JSONArray

/**
 * Which way a file's video reaches the screen (research/findings/47-android-player.md):
 *  - EMBED: the phone's hardware decoder straight to the screen (mpv vo=mediacodec_embed). Native
 *    HDR, the least battery. The default whenever a hardware decoder takes the format.
 *  - SOFTWARE: FFmpeg decodes and mpv draws with gpu-next (Vulkan). For codecs or profiles the
 *    hardware lacks, and for Dolby Vision profile 5: mpv opens the plain HEVC decoder, which drops
 *    the RPU, so the picture comes out green (even on phones with a Dolby Vision decoder, which
 *    upstream mpv doesn't use); libplacebo applies the RPU. Costs ~6x the battery, so the app
 *    tells the user.
 */
object OutputPolicy {
    enum class Output { EMBED, SOFTWARE }

    /** [reason] is the bridge's player-software-decoding code; [detail] the codec and profile. */
    data class Decision(val output: Output, val reason: String? = null, val detail: String? = null)

    /** The video track as mpv's track-list describes it. */
    data class Track(val codec: String, val profile: String?, val dvProfile: Int?, val width: Int, val height: Int, val fps: Double?, val id: Int? = null)

    /** What the device's hardware decoders take. */
    fun interface Decoders {
        fun supports(mime: String, profile: Int?, width: Int, height: Int, fps: Double?): Boolean
    }

    fun decide(track: Track?, decoders: Decoders): Decision {
        if (track == null) return Decision(Output.EMBED) // audio only: nothing to decide
        if (track.dvProfile == 5) {
            return Decision(Output.SOFTWARE, "dolby-vision-5")
        }
        val mime = mime(track.codec) ?: return Decision(Output.SOFTWARE, "no-hardware-decoder", track.codec)
        val profile = profile(track.codec, track.profile)
        if (!decoders.supports(mime, profile, track.width, track.height, track.fps)) {
            return Decision(Output.SOFTWARE, "no-hardware-decoder", listOfNotNull(track.codec, track.profile).joinToString(" "))
        }
        return Decision(Output.EMBED)
    }

    fun mime(codec: String): String? = when (codec) {
        "hevc" -> "video/hevc"
        "h264" -> "video/avc"
        "av1" -> "video/av01"
        "vp9" -> "video/x-vnd.on2.vp9"
        "vp8" -> "video/x-vnd.on2.vp8"
        "mpeg2video" -> "video/mpeg2"
        "mpeg4" -> "video/mp4v-es"
        else -> null
    }

    /** The MediaCodec profile for mpv's codec-profile name, when it decides support. */
    fun profile(codec: String, name: String?): Int? = when (codec) {
        "h264" -> when (name) {
            "Baseline", "Constrained Baseline" -> CodecProfileLevel.AVCProfileBaseline
            "Main" -> CodecProfileLevel.AVCProfileMain
            "High" -> CodecProfileLevel.AVCProfileHigh
            "High 10", "High 10 Intra" -> CodecProfileLevel.AVCProfileHigh10
            "High 4:2:2", "High 4:2:2 Intra" -> CodecProfileLevel.AVCProfileHigh422
            "High 4:4:4", "High 4:4:4 Predictive", "High 4:4:4 Intra" -> CodecProfileLevel.AVCProfileHigh444
            else -> null
        }
        "hevc" -> when (name) {
            "Main" -> CodecProfileLevel.HEVCProfileMain
            "Main 10" -> CodecProfileLevel.HEVCProfileMain10
            "Main Still Picture" -> CodecProfileLevel.HEVCProfileMainStill
            "Rext" -> -1 // range extensions (4:2:2, 4:4:4, 12-bit): no phone decodes them in hardware
            else -> null
        }
        "vp9" -> when (name) {
            "Profile 0" -> CodecProfileLevel.VP9Profile0
            "Profile 1" -> CodecProfileLevel.VP9Profile1
            "Profile 2" -> CodecProfileLevel.VP9Profile2
            "Profile 3" -> CodecProfileLevel.VP9Profile3
            else -> null
        }
        else -> null
    }

    /** The first video track (not cover art) in mpv's track-list JSON. */
    fun videoTrack(trackList: String?): Track? {
        val list = runCatching { JSONArray(trackList ?: return null) }.getOrNull() ?: return null
        for (i in 0 until list.length()) {
            val t = list.optJSONObject(i) ?: continue
            if (t.optString("type") != "video" || t.optBoolean("albumart")) continue
            return Track(
                codec = t.optString("codec"),
                profile = t.optString("codec-profile").ifEmpty { null },
                dvProfile = if (t.has("dolby-vision-profile")) t.optInt("dolby-vision-profile") else null,
                width = t.optInt("demux-w"),
                height = t.optInt("demux-h"),
                fps = if (t.has("demux-fps")) t.optDouble("demux-fps") else null,
                id = if (t.has("id")) t.optInt("id") else null,
            )
        }
        return null
    }

    /** The device's hardware decoders, from MediaCodecList. */
    class DeviceDecoders : Decoders {
        private val infos = MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.filter { !it.isEncoder }

        override fun supports(mime: String, profile: Int?, width: Int, height: Int, fps: Double?): Boolean {
            if (profile == -1) return false
            return infos.any { info ->
                if (!info.isHardwareAccelerated || info.supportedTypes.none { it.equals(mime, true) }) return@any false
                val caps = runCatching { info.getCapabilitiesForType(mime) }.getOrNull() ?: return@any false
                if (profile != null && caps.profileLevels.none { it.profile == profile }) return@any false
                val video = caps.videoCapabilities ?: return@any true
                when {
                    width <= 0 || height <= 0 -> true
                    fps != null && fps > 0 -> video.areSizeAndRateSupported(width, height, fps)
                    else -> video.isSizeSupported(width, height)
                }
            }
        }
    }
}
