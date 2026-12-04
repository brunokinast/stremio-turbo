package br.com.kinast.stremioturbo.lab

import android.os.SystemClock
import android.view.SurfaceView
import dev.jdtech.mpv.MPVLib

/** libmpv (io.github.makd:libmpv: mpv, FFmpeg, libplacebo with Vulkan) in one of three setups. */
class MpvBackend(activity: LabActivity, private val variant: String, aid: Int, loop: Boolean, private val emit: (String, Array<out Pair<String, Any?>>) -> Unit) : Backend {
    private val mpv = checkNotNull(MPVLib.create(activity)) { "libmpv failed to load" }
    private val loadAt = SystemClock.elapsedRealtime()
    private var firstFrame = false
    override var started = false

    // The VO this variant uses once a surface exists (mpv-android's pattern: vo=null until then).
    private val vo: String

    init {
        val options = mutableListOf(
            "ao" to "null", // muted for tests, whatever the volume
            "keep-open" to "no",
            "msg-level" to "all=v",
            "sid" to "1", // the first subtitle track, so sub-text can be checked
        )
        if (aid > 0) options += "aid" to aid.toString()
        if (loop) options += "loop-file" to "inf" // long battery runs on a short clip
        when (variant) {
            "mpv-next" -> {
                vo = "gpu-next"
                options += listOf("gpu-api" to "vulkan", "gpu-context" to "androidvk",
                    "target-colorspace-hint" to "yes", "hwdec" to "mediacodec-copy")
            }
            "mpv-gl" -> {
                vo = "gpu"
                options += listOf("gpu-api" to "opengl", "gpu-context" to "android", "hwdec" to "mediacodec-copy")
            }
            "mpv-next-sw" -> {
                // gpu-next with software decoding: FFmpeg keeps the Dolby Vision RPU and only gpu-next
                // (libplacebo) applies it, so this is the one path that reshapes profile 5 correctly.
                vo = "gpu-next"
                options += listOf("gpu-api" to "vulkan", "gpu-context" to "androidvk",
                    "target-colorspace-hint" to "yes", "hwdec" to "no")
            }
            "mpv-sw" -> {
                // Software decoding: FFmpeg keeps the Dolby Vision RPU, so libplacebo can reshape profile 5.
                vo = "gpu"
                options += listOf("gpu-api" to "opengl", "gpu-context" to "android", "hwdec" to "no")
            }
            "mpv-embed" -> {
                vo = "mediacodec_embed"
                options += listOf("hwdec" to "mediacodec")
            }
            else -> error("unknown backend $variant")
        }
        options.forEach { (k, v) ->
            val r = mpv.setOptionString(k, v)
            if (r < 0) emit("mpv-option-failed", arrayOf<Pair<String, Any?>>("name" to k, "value" to v, "code" to r))
        }
        mpv.setOptionString("vo", "null")
        mpv.setOptionString("force-window", "no")
        mpv.addLogObserver(object : MPVLib.LogObserver {
            override fun logMessage(prefix: String, level: Int, text: String) {
                emit("mpv-log", arrayOf("prefix" to prefix, "level" to level, "text" to text.trim()))
            }
        })
        mpv.requestLogMessages("v")
        mpv.init()
        mpv.addObserver(object : MPVLib.EventObserver {
            override fun eventProperty(property: String) {}
            override fun eventProperty(property: String, value: Long) {}
            override fun eventProperty(property: String, value: Double) {}
            override fun eventProperty(property: String, value: Boolean) {}
            override fun eventProperty(property: String, value: String) {
                if (property == "sub-text" && value.isNotBlank()) emit("sub-text", arrayOf<Pair<String, Any?>>("text" to value))
            }
            override fun event(eventId: Int) {
                // MPV_EVENT_PLAYBACK_RESTART (21): the first frame after a load or a seek.
                if (eventId == 21 && !firstFrame) {
                    firstFrame = true
                    emit("first-frame", arrayOf<Pair<String, Any?>>("ms" to SystemClock.elapsedRealtime() - loadAt) + describe().toList().toTypedArray())
                }
            }
            override fun endFile(reason: Int, error: Int) {
                emit("end-file", arrayOf<Pair<String, Any?>>("reason" to reason, "error" to error))
            }
        })
    }

    private inline fun <T> timed(step: String, block: () -> T): T {
        val t = SystemClock.elapsedRealtime()
        return block().also { emit("mpv-call", arrayOf<Pair<String, Any?>>("step" to step, "ms" to SystemClock.elapsedRealtime() - t)) }
    }

    init {
        // Embedded text subtitles as plain text: what the bridge would hand to the UI's HTML subtitles.
        mpv.observeProperty("sub-text", MPVLib.MpvFormat.MPV_FORMAT_STRING)
    }

    override fun unplayable(): String? {
        val hw = mpv.getPropertyString("hwdec-current")
        val w = mpv.getPropertyInt("video-params/w")
        val dv = mpv.getPropertyString("current-tracks/video/dolby-vision-profile")
        return when {
            w == null -> "no video"
            hw == null || hw == "no" -> "no hardware decoder"
            // Profile 5 has no HDR10 base: without a Dolby Vision decoder the picture comes out green.
            dv == "5" && !dolbyVisionDecoder -> "dolby vision 5 without a decoder"
            else -> null
        }
    }

    // A hardware Dolby Vision decoder (some phones and TVs have one; the S25 doesn't).
    private val dolbyVisionDecoder = android.media.MediaCodecList(android.media.MediaCodecList.REGULAR_CODECS)
        .codecInfos.any { !it.isEncoder && it.supportedTypes.any { t -> t.equals("video/dolby-vision", true) } }

    override fun pause() = mpv.setPropertyString("pause", "yes")

    override fun attach(surface: SurfaceView) {
        timed("attachSurface") { mpv.attachSurface(surface.holder.surface) }
        mpv.setOptionString("force-window", "yes")
        timed("vo=$vo") { mpv.setPropertyString("vo", vo) }
    }

    override fun resize(width: Int, height: Int) {
        mpv.setPropertyString("android-surface-size", "${width}x$height")
    }

    override fun detach() {
        mpv.setPropertyString("vo", "null")
        mpv.setOptionString("force-window", "no")
        mpv.detachSurface()
    }

    override fun load(url: String, start: Double) {
        started = true
        timed("loadfile") {
            if (start > 0) mpv.command(arrayOf("loadfile", url, "replace", "-1", "start=$start"))
            else mpv.command(arrayOf("loadfile", url))
        }
    }

    private fun describe(): Map<String, Any?> = mapOf(
        "hwdec" to mpv.getPropertyString("hwdec-current"),
        "vo" to mpv.getPropertyString("current-vo"),
        "w" to mpv.getPropertyInt("video-params/w"),
        "h" to mpv.getPropertyInt("video-params/h"),
        "in-gamma" to mpv.getPropertyString("video-params/gamma"),
        "in-primaries" to mpv.getPropertyString("video-params/primaries"),
        "dv-profile" to mpv.getPropertyString("current-tracks/video/dolby-vision-profile"),
        "audio-codec" to mpv.getPropertyString("audio-codec-name"),
        "audio-channels" to mpv.getPropertyInt("audio-params/channel-count"),
        "audio-format" to mpv.getPropertyString("audio-params/format"),
        "out-gamma" to mpv.getPropertyString("video-target-params/gamma"),
        "out-primaries" to mpv.getPropertyString("video-target-params/primaries"),
        "out-max-luma" to mpv.getPropertyString("video-target-params/max-luma"),
    )

    override fun stats(): Map<String, Any?> = mapOf(
        "pos" to mpv.getPropertyDouble("time-pos"),
        "dropped" to mpv.getPropertyInt("frame-drop-count"),
        "decoder-dropped" to mpv.getPropertyInt("decoder-frame-drop-count"),
        "delayed" to mpv.getPropertyInt("vo-delayed-frame-count"),
        "fps" to mpv.getPropertyDouble("estimated-display-fps"),
        "cache-s" to mpv.getPropertyDouble("demuxer-cache-duration"),
        "buffering" to mpv.getPropertyBoolean("paused-for-cache"),
    ) + describe()

    override fun release() {
        mpv.destroy()
    }
}
