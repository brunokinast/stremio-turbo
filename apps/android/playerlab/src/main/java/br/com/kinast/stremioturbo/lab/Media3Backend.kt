package br.com.kinast.stremioturbo.lab

import android.os.SystemClock
import android.view.SurfaceView
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.TrackSelectionOverride
import androidx.media3.common.Tracks
import androidx.media3.exoplayer.DecoderReuseEvaluation
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.analytics.AnalyticsListener

/** Media3 ExoPlayer: Android's own decoders and display path (native HDR). */
@UnstableApi
class Media3Backend(activity: LabActivity, private val aid: Int, private val emit: (String, Array<out Pair<String, Any?>>) -> Unit) : Backend {
    // Android's decoders first; FFmpeg (Jellyfin's build) for audio the phone can't decode (DTS, TrueHD).
    private val player = ExoPlayer.Builder(activity,
        DefaultRenderersFactory(activity).setExtensionRendererMode(DefaultRenderersFactory.EXTENSION_RENDERER_MODE_ON)).build()
    private var audioDecoder: String? = null
    private var audioFormat: Format? = null
    private var aidApplied = false
    private val loadAt = SystemClock.elapsedRealtime()
    private var dropped = 0L
    private var decoder: String? = null
    private var format: Format? = null
    override var started = false

    init {
        player.volume = 0f // muted for tests
        player.addAnalyticsListener(object : AnalyticsListener {
            override fun onRenderedFirstFrame(eventTime: AnalyticsListener.EventTime, output: Any, renderTimeMs: Long) {
                emit("first-frame", arrayOf<Pair<String, Any?>>("ms" to SystemClock.elapsedRealtime() - loadAt) + describe().toList().toTypedArray())
            }
            override fun onDroppedVideoFrames(eventTime: AnalyticsListener.EventTime, droppedFrames: Int, elapsedMs: Long) {
                dropped += droppedFrames
            }
            override fun onVideoDecoderInitialized(eventTime: AnalyticsListener.EventTime, decoderName: String, initializedTimestampMs: Long, initializationDurationMs: Long) {
                decoder = decoderName
            }
            override fun onVideoInputFormatChanged(eventTime: AnalyticsListener.EventTime, format: Format, decoderReuseEvaluation: DecoderReuseEvaluation?) {
                this@Media3Backend.format = format
            }
            override fun onAudioDecoderInitialized(eventTime: AnalyticsListener.EventTime, decoderName: String, initializedTimestampMs: Long, initializationDurationMs: Long) {
                audioDecoder = decoderName
            }
            override fun onAudioInputFormatChanged(eventTime: AnalyticsListener.EventTime, format: Format, decoderReuseEvaluation: DecoderReuseEvaluation?) {
                audioFormat = format
            }
            override fun onTracksChanged(eventTime: AnalyticsListener.EventTime, tracks: Tracks) {
                // aid N = the Nth audio track, as mpv numbers them.
                if (aid <= 0 || aidApplied) return
                val audio = tracks.groups.filter { it.type == C.TRACK_TYPE_AUDIO }
                val group = audio.getOrNull(aid - 1) ?: return
                aidApplied = true
                player.trackSelectionParameters = player.trackSelectionParameters.buildUpon()
                    .setOverrideForType(TrackSelectionOverride(group.mediaTrackGroup, 0)).build()
            }
            override fun onPlayerError(eventTime: AnalyticsListener.EventTime, error: PlaybackException) {
                emit("error", arrayOf<Pair<String, Any?>>("message" to "${error.errorCodeName}: ${error.cause ?: error.message}"))
            }
        })
    }

    private var paused = false
    override fun pause() { paused = true }
    override fun attach(surface: SurfaceView) = player.setVideoSurfaceView(surface)
    override fun detach() {}

    override fun load(url: String, start: Double) {
        started = true
        player.setMediaItem(MediaItem.fromUri(url), (start * 1000).toLong())
        player.prepare()
        if (!paused) player.play()
    }

    private fun describe(): Map<String, Any?> {
        val f = format
        val color = f?.colorInfo
        return mapOf(
            "decoder" to decoder,
            "w" to f?.width,
            "h" to f?.height,
            "codecs" to f?.codecs,
            "mime" to f?.sampleMimeType,
            "in-gamma" to when (color?.colorTransfer) {
                C.COLOR_TRANSFER_ST2084 -> "pq"; C.COLOR_TRANSFER_HLG -> "hlg"; C.COLOR_TRANSFER_SDR -> "sdr"
                null -> null; else -> "transfer-${color.colorTransfer}"
            },
            "in-primaries" to when (color?.colorSpace) {
                C.COLOR_SPACE_BT2020 -> "bt.2020"; C.COLOR_SPACE_BT709 -> "bt.709"; null -> null; else -> "space-${color.colorSpace}"
            },
            "hdr-static-info" to (color?.hdrStaticInfo != null),
            "audio-decoder" to audioDecoder,
            "audio-codec" to audioFormat?.sampleMimeType,
            "audio-channels" to audioFormat?.channelCount,
        )
    }

    override fun stats(): Map<String, Any?> {
        val counters = player.videoDecoderCounters
        return mapOf(
            "pos" to player.currentPosition / 1000.0,
            "dropped" to dropped,
            "rendered" to counters?.renderedOutputBufferCount,
            "skipped" to counters?.skippedOutputBufferCount,
            "buffering" to (player.playbackState == ExoPlayer.STATE_BUFFERING),
        ) + describe()
    }

    override fun release() = player.release()
}
