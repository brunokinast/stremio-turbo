package br.com.kinast.stremioturbo

import android.content.Context
import android.os.Handler
import android.os.HandlerThread
import android.util.Log
import android.view.Surface
import br.com.kinast.stremioturbo.OutputPolicy.Output
import br.com.kinast.stremioturbo.PlayerProps.Command
import dev.jdtech.mpv.MPVLib
import org.json.JSONArray
import org.json.JSONObject

/**
 * mpv behind the UI, speaking the bridge's mpv vocabulary as the Windows app does
 * (apps/windows/src/stremio_app/stremio_player/player.rs). What's Android's own: the output path
 * ([OutputPolicy]: mediacodec_embed, or gpu-next with software decoding), chosen per file before
 * the first frame; and embedded subtitles handed to the app's overlay as text.
 *
 * Every mpv call runs on one thread ("player"); mpv's callbacks only post to it.
 */
class Player(context: Context, private val events: Events) {
    interface Events {
        /** A bridge signal for the UI: name and argument. */
        fun signal(name: String, arg: Any?)
        /** The video's display size (after aspect ratio), for sizing the video view. */
        fun videoSize(width: Int, height: Int)
        /** The current subtitle line (mpv's sub-text/ass), empty when none. */
        fun subtitle(ass: String)
        /** A subtitle style property the overlay draws with (sub-scale, sub-pos, colours, bold). */
        fun subtitleStyle(name: String, value: Any)
        /** keepaspect / panscan changed: how the video fills the screen. */
        fun fill(keepAspect: Boolean, panscan: Double)
        /** The area the UI leaves the video (video-margin-ratio-*): the app lays the view out in it. */
        fun margins(margins: VideoLayout.Margins)
        /** Something is playing (a file loaded and not paused). */
        fun playing(playing: Boolean)
        /** A file is loaded (playing or paused): the video wants a screen. */
        fun loaded(loaded: Boolean)
        /** Software decoding chosen: the bridge's player-software-decoding reason code and detail. */
        fun softwareDecoding(reason: String, detail: String?)
        /** The output in use: on the software path mpv draws subtitles itself (full ASS and PGS). */
        fun output(software: Boolean)
        /**
         * The UI turned the picture off (vid=no: a TV plays the video) or back on. The view hides
         * too: mpv decodes nothing then, but the surface kept its last frame behind the UI.
         */
        fun picture(shown: Boolean)
    }

    private val thread = HandlerThread("player").apply { start() }
    private val handler = Handler(thread.looper)
    private val mpv = checkNotNull(MPVLib.create(context.applicationContext)) { "libmpv failed to load" }

    private val observed = mutableSetOf<String>()   // observed in mpv (once per name)
    private val forUi = mutableSetOf<String>()      // asked for by the UI
    private val last = mutableMapOf<String, Any>()  // last value per observed name
    private var surface: Surface? = null
    private var output = Output.EMBED
    private var videoId: Int? = null               // the video track the output was chosen for
    private var videoTrack: OutputPolicy.Track? = null
    private var videoOffByUi = false               // the UI itself set vid=no
    private var deciding = false                    // between loadfile and the output decision
    private var path: String? = null
    private var paused = false
    private var keepAspect = true
    private var panscan = 0.0
    private var margins = VideoLayout.Margins()
    private val ready = VideoReady()

    init {
        handler.post { setUp(context) }
    }

    private fun setUp(context: Context) {
        val defaults = context.assets.open("player-defaults.json").bufferedReader().use { JSONObject(it.readText()) }
        fun apply(group: String) {
            val list = defaults.getJSONArray(group)
            for (i in 0 until list.length()) list.getJSONObject(i).let { option(it.getString("name"), it.getString("value")) }
        }
        apply("init")
        option("vo", "null") // until a surface exists (mpv-android's pattern)
        option("force-window", "no")
        option("ao", "audiotrack")
        option("sub-visibility", "yes")
        apply("enforced")
        mpv.addLogObserver(object : MPVLib.LogObserver {
            override fun logMessage(prefix: String, level: Int, text: String) {
                if (level <= MPVLib.MpvLogLevel.MPV_LOG_LEVEL_WARN) Log.w("mpv", "[$prefix] ${text.trim()}")
                else if (prefix == "vo" || prefix == "cplayer" || prefix.startsWith("vd") || prefix == "mediacodec") Log.d("mpv", "[$prefix] ${text.trim()}")
            }
        })
        mpv.requestLogMessages("warn")
        mpv.init()
        mpv.addObserver(object : MPVLib.EventObserver {
            override fun eventProperty(property: String) { handler.post { changed(property, null) } }
            override fun eventProperty(property: String, value: Long) { handler.post { changed(property, value) } }
            override fun eventProperty(property: String, value: Double) { handler.post { changed(property, value) } }
            override fun eventProperty(property: String, value: Boolean) { handler.post { changed(property, value) } }
            override fun eventProperty(property: String, value: String) { handler.post { changed(property, value) } }
            override fun event(eventId: Int) { handler.post { onEvent(eventId) } }
            override fun endFile(reason: Int, error: Int) { handler.post { ended(reason, error) } }
        })
        // What the app itself follows: the video's size, subtitles and their style, play state.
        listOf("video-params", "path", "pause", "keepaspect", "panscan", "sub-scale", "sub-pos",
            "sub-color", "sub-border-color", "sub-back-color", "sub-bold").forEach { observe(it) }
        mpv.observeProperty("sub-text/ass", PlayerProps.Format.STRING.mpv)
        mpv.observeProperty("secondary-sub-text", PlayerProps.Format.STRING.mpv)
    }

    private fun option(name: String, value: String) {
        val r = mpv.setOptionString(name, value)
        if (r < 0) Log.w("Player", "option $name=$value: $r")
    }

    // -- From the UI (bridge) --

    fun observeForUi(name: String) { handler.post {
        if (PlayerProps.formats[name] == null) { Log.w("Player", "observe refused: $name"); return@post }
        forUi += name
        if (name in observed) last[name]?.let { emit(name, it) } else observe(name)
    } }

    fun setFromUi(name: String, value: Any?) { handler.post {
        if (PlayerProps.formats[name] == null && name != "audio-spdif") { Log.w("Player", "set refused: $name"); return@post }
        if (name in PlayerProps.appOwned) return@post // the app owns the output path
        if (name in PlayerProps.margins) return@post margin(name, (value as? Number)?.toDouble() ?: 0.0)
        val v = PlayerProps.mpvValue(value) ?: return@post
        if (name == "vid") {
            videoOffByUi = v == "no"
            events.picture(!videoOffByUi)
        }
        mpv.setPropertyString(name, v)
    } }

    /**
     * The view is laid out inside the margins (both outputs), so mpv itself never gets them: on
     * gpu-next it would shrink the picture a second time inside an already fitted surface.
     */
    private fun margin(name: String, value: Double) {
        margins = when (name) {
            "video-margin-ratio-left" -> margins.copy(left = value)
            "video-margin-ratio-right" -> margins.copy(right = value)
            "video-margin-ratio-top" -> margins.copy(top = value)
            else -> margins.copy(bottom = value)
        }
        events.margins(margins)
    }

    fun commandFromUi(args: List<String>) { handler.post {
        when (val c = PlayerProps.parseCommand(args) ?: run { Log.w("Player", "command refused: $args"); return@post }) {
            is Command.Load -> load(c.url, c.start)
            Command.Stop -> {
                signalReady(ready.begin(loadsFile = false), false)
                deciding = false
                mpv.command(arrayOf("stop"))
                // mpv reports the cleared path as a null value, which changed() drops: say it here.
                if (path != null) {
                    path = null
                    events.loaded(false)
                    playing()
                }
            }
        }
    } }

    // -- The add-on subtitle on a second screen --
    // stremio-video draws add-on subtitles in HTML, in the WebView, which stays on the phone. While
    // the video is on a TV, the UI hands the subtitle here (bridge screen-subtitles); mpv loads it
    // as its secondary subtitle (not sid: stremio-video follows sid, and would drop the add-on
    // selection), and the TV's subtitle layer draws it when no embedded subtitle is showing.

    private var screenSub: String? = null
    private var screenSubId: Int? = null
    private var subText = ""
    private var screenSubText = ""

    fun screenSubtitles(url: String?) { handler.post {
        if (url == screenSub) return@post
        screenSub = url
        applyScreenSubtitles()
    } }

    private fun applyScreenSubtitles() {
        if (path == null) return
        screenSubId?.let { mpv.command(arrayOf("sub-remove", it.toString())) }
        screenSubId = null
        mpv.setPropertyString("secondary-sid", "no")
        val url = screenSub ?: return
        mpv.command(arrayOf("sub-add", url, "auto", "Add-on"))
        val tracks = runCatching { JSONArray(mpv.getPropertyString("track-list") ?: "[]") }.getOrNull() ?: return
        screenSubId = (0 until tracks.length()).map { tracks.getJSONObject(it) }
            .lastOrNull { it.optString("type") == "sub" && it.optString("external-filename") == url }?.optInt("id")
        screenSubId?.let { mpv.setPropertyString("secondary-sid", it.toString()) }
            ?: Log.w("Player", "screen subtitle not loaded")
    }

    private fun subtitleOut() = events.subtitle(subText.ifEmpty { screenSubText })

    fun pause() { handler.post { if (path != null) mpv.setPropertyBoolean("pause", true) } }
    fun resume() { handler.post { if (path != null) mpv.setPropertyBoolean("pause", false) } }

    // -- The surface --

    /**
     * Draws on [surface]: the phone's video view or a TV's (ExternalDisplay). Moving to another
     * surface lets go of the one in use first, so the two views' callbacks may come in any order.
     */
    fun attach(surface: Surface) { handler.post {
        if (this.surface === surface) return@post
        if (this.surface != null) letGo()
        this.surface = surface
        mpv.attachSurface(surface)
        mpv.setOptionString("force-window", "yes")
        applyOutput()
    } }

    fun resize(width: Int, height: Int) { handler.post {
        mpv.setPropertyString("android-surface-size", "${width}x$height")
    } }

    /** Lets go of [surface] if mpv draws on it (a view whose surface is going away). */
    fun detach(surface: Surface) {
        // Synchronous: the surface must be released before surfaceDestroyed returns.
        val done = java.util.concurrent.CountDownLatch(1)
        handler.post {
            if (this.surface === surface) letGo()
            done.countDown()
        }
        done.await(2, java.util.concurrent.TimeUnit.SECONDS)
    }

    private fun letGo() {
        surface = null
        mpv.setPropertyString("vo", "null")
        mpv.setOptionString("force-window", "no")
        mpv.detachSurface()
    }

    /**
     * Debug builds' frame-timing diagnostics (`am start ... --ez mpv-diag true`): every 2 s, mpv's
     * own counters for how frames reach the screen go to logcat (tag PlayerDiag), and mpv's log at
     * verbose level for its video output and sync. For finding where dropped frames come from
     * (research/findings/54); off otherwise. [options] ("name=value;name=value", the `mpv-opts`
     * extra) sets mpv options for an experiment.
     */
    fun startDiagnostics(options: String?) { handler.post {
        mpv.requestLogMessages("v")
        options?.split(';')?.mapNotNull { it.split('=', limit = 2).takeIf { kv -> kv.size == 2 } }?.forEach { (k, v) ->
            Log.i("PlayerDiag", "option $k=$v: ${runCatching { mpv.setPropertyString(k.trim(), v.trim()) }.exceptionOrNull() ?: "ok"}")
        }
        val props = listOf("time-pos", "frame-drop-count", "decoder-frame-drop-count", "vo-delayed-frame-count",
            "mistimed-frame-count", "video-sync", "display-fps", "estimated-display-fps", "estimated-vf-fps",
            "container-fps", "avsync", "total-avsync-change", "vsync-jitter", "vsync-ratio", "current-vo", "hwdec-current")
        val tick = object : Runnable {
            override fun run() {
                Log.i("PlayerDiag", props.joinToString(" ") { "$it=${runCatching { mpv.getPropertyString(it) }.getOrNull()}" })
                handler.postDelayed(this, 2000)
            }
        }
        handler.post(tick)
    } }

    fun release() { handler.post {
        mpv.destroy()
        thread.quitSafely()
    } }

    // -- Loading and the output decision --

    private fun load(url: String, start: Double?) {
        signalReady(ready.begin(loadsFile = true), false)
        deciding = true
        if (videoOffByUi) events.picture(true)
        videoOffByUi = false
        // vid=no: no video decoder opens until the output is chosen at FILE_LOADED; audio starts.
        val opts = listOfNotNull("vid=no", start?.let { "start=+$it" }).joinToString(",")
        mpv.command(arrayOf("loadfile", url, "replace", "-1", opts))
    }

    private fun decide() {
        val tracks = mpv.getPropertyString("track-list")
        if (BuildConfig.DEBUG) Log.d("Player", "track-list: $tracks")
        val track = OutputPolicy.videoTrack(tracks)
        videoId = track?.id
        videoTrack = track
        val decision = OutputPolicy.decide(track, decoders)
        Log.i("Player", "output ${decision.output} for $track ${decision.reason ?: ""} ${decision.detail ?: ""}")
        output = decision.output
        applyOutput()
        deciding = false
        mpv.setPropertyString("vid", "auto")
        if (decision.output == Output.SOFTWARE) events.softwareDecoding(decision.reason ?: "no-hardware-decoder", decision.detail)
    }

    private val decoders by lazy { OutputPolicy.DeviceDecoders() }

    /**
     * The hardware decoder refused the file (e.g. 10-bit H.264): mpv then deselects the video
     * track itself (vid=no, no current video track), seen at the next VIDEO_RECONFIG, before any
     * frame. Opening the decoder needs no data, so a slow torrent never looks like a failure.
     * Measured on the S25: a refused decoder leaves vid=no with the tracks listed; stop leaves
     * vid=auto with no tracks.
     */
    private fun checkDecoder() {
        if (output != Output.EMBED || deciding || path == null || videoId == null || videoOffByUi) return
        // vid=no that the UI didn't ask for: mpv deselected the track. Stopping or unloading a file
        // also drops the current track, but leaves vid as it was (auto), so it doesn't count.
        if (mpv.getPropertyString("vid") == "no" && mpv.getPropertyString("current-tracks/video/id") == null) {
            fallBack("the hardware decoder refused the video")
        }
    }

    /**
     * Switches to software decoding while playing. mpv drops the video track when the decoder
     * can't start ("Could not initialize video chain"), so it's selected again, hidden from the UI.
     */
    private fun fallBack(why: String) {
        if (output != Output.EMBED || path == null) return
        Log.w("Player", "hardware path failed ($why): software decoding")
        output = Output.SOFTWARE
        deciding = true
        applyOutput()
        // vid stays "auto" after mpv dropped the track, so only an explicit id selects it again.
        mpv.setPropertyString("vid", videoId?.toString() ?: "auto")
        deciding = false
        events.softwareDecoding("decoder-refused", videoTrack?.let { listOfNotNull(it.codec, it.profile).joinToString(" ") })
    }

    private fun applyOutput() {
        when (output) {
            Output.EMBED -> mpv.setPropertyString("hwdec", "mediacodec")
            Output.SOFTWARE -> {
                mpv.setPropertyString("hwdec", "no")
                mpv.setOptionString("gpu-api", "vulkan")
                mpv.setOptionString("gpu-context", "androidvk")
                mpv.setOptionString("target-colorspace-hint", "yes")
            }
        }
        if (surface != null) mpv.setPropertyString("vo", if (output == Output.EMBED) "mediacodec_embed" else "gpu-next")
        events.output(output == Output.SOFTWARE)
    }

    // -- mpv's events --

    private fun observe(name: String) {
        val format = PlayerProps.formats[name] ?: return
        if (observed.add(name)) mpv.observeProperty(name, format.mpv)
    }

    private fun changed(name: String, value: Any?) {
        if (name == "sub-text/ass") { subText = value as? String ?: ""; return subtitleOut() }
        if (name == "secondary-sub-text") { screenSubText = (value as? String ?: "").replace("\n", "\\N"); return subtitleOut() }
        if (value == null) return // unavailable (e.g. sid=no): Windows sends nothing either
        last[name] = value
        when (name) {
            "video-params" -> (value as? String)?.let { videoParams(it) }
            "path" -> {
                val was = path != null
                path = (value as String).ifEmpty { null }
                if ((path != null) != was) events.loaded(path != null)
                playing()
            }
            "pause" -> { paused = value as Boolean; playing() }
            "keepaspect" -> { keepAspect = value as Boolean; events.fill(keepAspect, panscan) }
            "panscan" -> { panscan = value as Double; events.fill(keepAspect, panscan) }
            "sub-scale", "sub-pos", "sub-color", "sub-border-color", "sub-back-color", "sub-bold" -> events.subtitleStyle(name, value)
        }
        // While the output is being chosen, the UI doesn't see the transient vid=no.
        if (deciding && (name == "vid" || name == "track-list")) return
        if (name in forUi) emit(name, if (name == "track-list") withoutScreenSub(value) else value)
    }

    // The add-on subtitle loaded for a second screen isn't one of the video's tracks: the UI's
    // subtitle menu already lists it as the add-on's.
    private fun withoutScreenSub(value: Any): Any {
        val id = screenSubId ?: return value
        val tracks = runCatching { JSONArray(value as String) }.getOrNull() ?: return value
        return JSONArray((0 until tracks.length()).map { tracks.getJSONObject(it) }.filter { !(it.optString("type") == "sub" && it.optInt("id") == id) }).toString()
    }

    private fun emit(name: String, value: Any) {
        val data: Any = if (name in PlayerProps.json && value is String) runCatching {
            if (value.trimStart().startsWith("[")) JSONArray(value) else JSONObject(value)
        }.getOrDefault(value) else value
        events.signal("mpv-prop-change", JSONObject().put("name", name).put("data", data))
    }

    private fun videoParams(json: String) {
        val p = runCatching { JSONObject(json) }.getOrNull() ?: return
        val w = p.optInt("dw", p.optInt("w"))
        val h = p.optInt("dh", p.optInt("h"))
        if (w > 0 && h > 0) events.videoSize(w, h)
    }

    private fun playing() = events.playing(path != null && !paused)

    private fun onEvent(id: Int) {
        when (id) {
            MPVLib.MpvEvent.MPV_EVENT_START_FILE -> ready.startFile()
            MPVLib.MpvEvent.MPV_EVENT_FILE_LOADED -> {
                ready.fileLoaded()
                if (deciding) decide()
                screenSubId = null // went with the last file
                applyScreenSubtitles()
            }
            MPVLib.MpvEvent.MPV_EVENT_VIDEO_RECONFIG -> checkDecoder()
            MPVLib.MpvEvent.MPV_EVENT_PLAYBACK_RESTART -> ready.playbackRestarted()?.let { signalReady(it, true) }
        }
    }

    private fun ended(reason: Int, error: Int) {
        val name = PlayerProps.endReason(reason)
        val arg = JSONObject().put("reason", name)
        if (name == "error") arg.put("error", JSONObject().put("message", "Unknown error ($error)").put("critical", false))
        events.signal("mpv-event-ended", arg)
    }

    private fun signalReady(loadId: Long, isReady: Boolean) =
        events.signal("mpv-event-video-ready", JSONObject().put("loadId", loadId).put("ready", isReady))

    /** mpv-event-video-ready bookkeeping, as player.rs's VideoReadyState. */
    private class VideoReady {
        private var next = 0L
        private var current: Long? = null
        private val pending = ArrayDeque<Long>()
        private var active: Long? = null
        private var loaded: Long? = null
        private var sent: Long? = null

        fun begin(loadsFile: Boolean): Long {
            next++
            current = next; loaded = null; sent = null
            if (loadsFile) pending.addLast(next)
            return next
        }
        fun startFile() { active = pending.removeFirstOrNull(); loaded = null }
        fun fileLoaded() { if (active == current) loaded = active }
        fun playbackRestarted(): Long? {
            val id = current ?: return null
            if (loaded != id || sent == id) return null
            sent = id
            return id
        }
    }
}
