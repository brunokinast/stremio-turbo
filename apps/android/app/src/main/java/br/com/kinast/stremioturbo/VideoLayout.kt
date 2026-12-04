package br.com.kinast.stremioturbo

import android.content.pm.ActivityInfo
import kotlin.math.roundToInt

/**
 * Where the video goes on screen, as pure functions. mediacodec_embed fills its surface, so the
 * view itself keeps the picture's shape: contained (keepaspect, panscan 0), cropped to fill
 * (panscan 1) or stretched (keepaspect no), inside the area the UI leaves it with mpv's
 * video-margin-ratio-* (the phone's camera area, phonePlayer/useVideoRect in the UI). On the
 * software path mpv scales and crops itself, inside the area, and draws its own subtitles there.
 */
object VideoLayout {
    /** mpv's video-margin-ratio-left/right/top/bottom: shares of the screen kept clear. */
    data class Margins(val left: Double = 0.0, val right: Double = 0.0, val top: Double = 0.0, val bottom: Double = 0.0)

    data class Box(val left: Int, val top: Int, val width: Int, val height: Int)

    /** The screen minus the margins: where the picture may go (the whole screen if they leave nothing). */
    fun area(parentW: Int, parentH: Int, margins: Margins): Box {
        val left = (parentW * margins.left.coerceIn(0.0, 0.5)).roundToInt()
        val top = (parentH * margins.top.coerceIn(0.0, 0.5)).roundToInt()
        val w = parentW - left - (parentW * margins.right.coerceIn(0.0, 0.5)).roundToInt()
        val h = parentH - top - (parentH * margins.bottom.coerceIn(0.0, 0.5)).roundToInt()
        return if (w <= 0 || h <= 0) Box(0, 0, parentW, parentH) else Box(left, top, w, h)
    }

    /** The picture's box inside [area]; it overflows the screen when cropped to fill. */
    fun box(videoW: Int, videoH: Int, parentW: Int, parentH: Int, keepAspect: Boolean, panscan: Double, margins: Margins): Box? {
        if (videoW <= 0 || videoH <= 0 || parentW <= 0 || parentH <= 0) return null
        val (left, top, w, h) = area(parentW, parentH, margins)
        if (!keepAspect) return Box(left, top, w, h)
        val contain = minOf(w / videoW.toFloat(), h / videoH.toFloat())
        val cover = maxOf(w / videoW.toFloat(), h / videoH.toFloat())
        val s = contain + (cover - contain) * panscan.toFloat().coerceIn(0f, 1f)
        val vw = (videoW * s).roundToInt()
        val vh = (videoH * s).roundToInt()
        return Box(left + (w - vw) / 2, top + (h - vh) / 2, vw, vh)
    }

    /** The part of [box] on screen: where subtitles go, so a cropped picture doesn't cut them. */
    fun visible(box: Box, parentW: Int, parentH: Int): Box {
        val left = box.left.coerceIn(0, parentW)
        val top = box.top.coerceIn(0, parentH)
        val right = (box.left + box.width).coerceIn(left, parentW)
        val bottom = (box.top + box.height).coerceIn(top, parentH)
        return Box(left, top, right - left, bottom - top)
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
