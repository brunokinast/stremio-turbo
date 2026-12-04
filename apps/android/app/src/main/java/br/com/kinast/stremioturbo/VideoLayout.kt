package br.com.kinast.stremioturbo

import android.content.pm.ActivityInfo
import kotlin.math.roundToInt

/**
 * Where the video goes on screen, as pure functions. mediacodec_embed fills its surface, so the
 * view itself keeps the picture's shape: contained (keepaspect, panscan 0), cropped to fill
 * (panscan 1) or stretched (keepaspect no), inside the area the UI leaves it with mpv's
 * video-margin-ratio-* (the phone's camera area, phonePlayer/useVideoRect in the UI).
 */
object VideoLayout {
    /** mpv's video-margin-ratio-left/right/top/bottom: shares of the screen kept clear. */
    data class Margins(val left: Double = 0.0, val right: Double = 0.0, val top: Double = 0.0, val bottom: Double = 0.0)

    data class Box(val left: Int, val top: Int, val width: Int, val height: Int)

    fun box(videoW: Int, videoH: Int, parentW: Int, parentH: Int, keepAspect: Boolean, panscan: Double, margins: Margins): Box? {
        if (videoW <= 0 || videoH <= 0 || parentW <= 0 || parentH <= 0) return null
        var left = (parentW * margins.left.coerceIn(0.0, 0.5)).roundToInt()
        var top = (parentH * margins.top.coerceIn(0.0, 0.5)).roundToInt()
        var w = parentW - left - (parentW * margins.right.coerceIn(0.0, 0.5)).roundToInt()
        var h = parentH - top - (parentH * margins.bottom.coerceIn(0.0, 0.5)).roundToInt()
        if (w <= 0 || h <= 0) { left = 0; top = 0; w = parentW; h = parentH }
        if (!keepAspect) return Box(left, top, w, h)
        val contain = minOf(w / videoW.toFloat(), h / videoH.toFloat())
        val cover = maxOf(w / videoW.toFloat(), h / videoH.toFloat())
        val s = contain + (cover - contain) * panscan.toFloat().coerceIn(0f, 1f)
        val vw = (videoW * s).roundToInt()
        val vh = (videoH * s).roundToInt()
        return Box(left + (w - vw) / 2, top + (h - vh) / 2, vw, vh)
    }

    /**
     * The player is fullscreen in landscape (either way round, as YouTube), or in portrait for a
     * picture taller than wide; outside fullscreen the phone's own rotation applies.
     */
    fun orientation(fullscreen: Boolean, videoW: Int, videoH: Int): Int = when {
        !fullscreen -> ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        videoW > 0 && videoH > videoW -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_PORTRAIT
        else -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
    }
}
