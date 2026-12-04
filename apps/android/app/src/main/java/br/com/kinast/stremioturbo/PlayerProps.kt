package br.com.kinast.stremioturbo

import java.math.BigDecimal

/**
 * What the UI may ask of mpv over the bridge, as the Windows app allows it
 * (apps/windows/src/stremio_app/stremio_player/communication.rs): each property with the mpv
 * format it's observed in, and the commands accepted. Anything else is refused.
 */
object PlayerProps {
    /** mpv's video margins, which the app applies to the view's layout (VideoLayout). */
    val margins = setOf("video-margin-ratio-left", "video-margin-ratio-right", "video-margin-ratio-top", "video-margin-ratio-bottom")

    enum class Format(val mpv: Int) { STRING(1), FLAG(3), INT64(4), DOUBLE(5) }

    val formats: Map<String, Format> = buildMap {
        listOf("pause", "paused-for-cache", "seeking", "eof-reached", "keepaspect", "sub-bold")
            .forEach { put(it, Format.FLAG) }
        listOf("aid", "vid", "sid").forEach { put(it, Format.INT64) }
        listOf("time-pos", "mute", "volume", "duration", "sub-delay", "sub-scale", "cache-buffering-state",
            "demuxer-cache-time", "sub-pos", "speed", "panscan").forEach { put(it, Format.DOUBLE) }
        listOf("ffmpeg-version", "force-media-title", "hwdec", "input-default-bindings", "input-vo-keyboard",
            "metadata", "mpv-version", "osc", "path", "sub-ass-override", "sub-back-color", "sub-border-color",
            "sub-color", "track-list", "vf", "video-params", "vo").forEach { put(it, Format.STRING) }
        // Optional in the schema: sent only with a capability (audio-spdif) or harmless to accept.
        put("sub-ass-force-margins", Format.FLAG)
        margins.forEach { put(it, Format.DOUBLE) } // with fullscreenPlayer: the camera area
    }

    /** Properties whose string value is JSON (mpv's node properties): sent to the UI parsed. */
    val json = setOf("track-list", "video-params", "metadata")

    /** Properties the app owns on Android (the output path): the UI's values are ignored. */
    val appOwned = setOf("vo", "hwdec", "vf", "audio-spdif")

    /** A bridge value as the string mpv parses for any property type ('yes'/'no' for flags). */
    fun mpvValue(value: Any?): String? = when (value) {
        is Boolean -> if (value) "yes" else "no"
        is Int, is Long -> value.toString()
        is Number -> BigDecimal.valueOf(value.toDouble()).stripTrailingZeros().toPlainString()
        is String -> value
        else -> null
    }

    sealed interface Command {
        data class Load(val url: String, val start: Double?) : Command
        data object Stop : Command
        data class SubAdd(val url: String, val title: String, val lang: String) : Command
        data class SubRemove(val id: String) : Command
    }

    /** The commands the Windows app accepts (communication.rs TryFrom<Vec<String>>), or null. */
    fun parseCommand(args: List<String>): Command? = when {
        args == listOf("stop") -> Command.Stop
        args.size == 2 && args[0] == "loadfile" -> Command.Load(args[1], null)
        args.size == 4 && args[0] == "loadfile" && args[2] == "replace" -> start(args[3])?.let { Command.Load(args[1], it) }
        args.size == 5 && args[0] == "loadfile" && args[2] == "replace" && args[3] == "-1" ->
            start(args[4])?.let { Command.Load(args[1], it) }
        args.size == 5 && args[0] == "sub-add" && args[2] == "auto" -> Command.SubAdd(args[1], args[3], args[4])
        args.size == 2 && args[0] == "sub-remove" && (args[1].toULongOrNull() ?: 0u) > 0u -> Command.SubRemove(args[1])
        else -> null
    }

    private fun start(option: String): Double? =
        option.removePrefix("start=+").takeIf { it != option }?.toDoubleOrNull()?.takeIf { it.isFinite() && it >= 0 }

    /** mpv's end-file reasons (MPV_END_FILE_REASON_*) as the bridge names them. */
    fun endReason(reason: Int): String = when (reason) {
        0 -> "eof"
        2 -> "stop"
        3 -> "quit"
        4 -> "error"
        5 -> "redirect"
        else -> "other"
    }
}
