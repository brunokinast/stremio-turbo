package br.com.kinast.stremioturbo

import android.app.Activity
import android.app.Presentation
import android.graphics.Color
import android.hardware.display.DisplayManager
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.Display
import android.view.Gravity
import android.view.SurfaceView
import android.view.WindowManager
import android.widget.FrameLayout

/**
 * A second screen: a USB-C→HDMI cable, a TV mirrored through Smart View / Miracast, or the
 * emulator's simulated display (docs/roadmap/casting.md, method 1). While one exists and a video
 * is loaded ([want]), the video
 * plays full screen on it (an [Presentation] with its own video and subtitle views) and the phone
 * stays the remote. mpv keeps decoding everything (HDR, every audio and subtitle format); the
 * system sends the picture to the TV.
 */
class ExternalDisplay(private val activity: Activity, private val listener: Listener) : DisplayManager.DisplayListener {
    interface Listener {
        /** The video views on the TV exist; their surface follows ([Screen.video]'s callbacks). */
        fun shown(screen: Screen)
        /** The TV went away (unplugged, mirroring stopped). */
        fun gone(screen: Screen)
    }

    class Screen(val name: String, val width: Int, val height: Int, val root: FrameLayout, val video: SurfaceView, val subtitles: SubtitleView)

    /** What [choose] needs of a display. */
    data class Candidate(val id: Int, val valid: Boolean)

    private val displays = activity.getSystemService(DisplayManager::class.java)
    private val main = Handler(Looper.getMainLooper())
    private var presentation: Presentation? = null
    private var screen: Screen? = null
    // The TV is taken only while a video is loaded: before that, Smart View keeps mirroring the
    // phone (taking it at once turned the TV black as soon as the app opened).
    private var wanted = false

    /** A video is loaded (or not): the TV shows it (or goes back to mirroring the phone). */
    fun want(on: Boolean) {
        if (wanted == on) return
        wanted = on
        update()
    }

    fun start() {
        displays.registerDisplayListener(this, main)
        update()
    }

    fun stop() {
        displays.unregisterDisplayListener(this)
        close()
    }

    override fun onDisplayAdded(displayId: Int) = update()
    override fun onDisplayRemoved(displayId: Int) = update()
    override fun onDisplayChanged(displayId: Int) = update()

    private fun update() {
        val all = displays.getDisplays(DisplayManager.DISPLAY_CATEGORY_PRESENTATION)
        val id = if (wanted) choose(all.map { Candidate(it.displayId, it.isValid) }) else null
        val current = presentation
        if (current != null && current.isShowing && current.display.displayId == id) return
        close()
        all.firstOrNull { it.displayId == id }?.let(::open)
    }

    private fun open(display: Display) {
        val root = FrameLayout(activity).apply { setBackgroundColor(Color.BLACK) }
        val video = SurfaceView(activity)
        val subtitles = SubtitleView(activity)
        root.addView(video, FrameLayout.LayoutParams(-1, -1, Gravity.CENTER))
        root.addView(subtitles, FrameLayout.LayoutParams(-1, -1, Gravity.CENTER))
        val s = Screen(display.name ?: "TV", display.mode.physicalWidth, display.mode.physicalHeight, root, video, subtitles)
        val p = object : Presentation(activity, display) {
            override fun onCreate(savedInstanceState: Bundle?) {
                super.onCreate(savedInstanceState)
                window?.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                setContentView(root)
            }
        }
        // Dismissed by the system (the display went away) or by close(): either way the TV is gone.
        p.setOnDismissListener {
            if (screen === s) {
                screen = null
                presentation = null
                listener.gone(s)
            }
        }
        try {
            p.show()
        } catch (e: WindowManager.InvalidDisplayException) {
            Log.w("ExternalDisplay", "display ${display.displayId} went away before showing", e)
            return
        }
        presentation = p
        screen = s
        Log.i("ExternalDisplay", "video on ${s.name} (${display.displayId})")
        listener.shown(s)
    }

    private fun close() {
        presentation?.dismiss() // the dismiss listener reports it
    }

    companion object {
        /** The first valid presentation display that isn't the phone's own screen. */
        fun choose(candidates: List<Candidate>): Int? =
            candidates.firstOrNull { it.valid && it.id != Display.DEFAULT_DISPLAY }?.id
    }
}
