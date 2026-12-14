package br.com.kinast.stremioturbo

import android.app.Activity
import android.app.Presentation
import android.graphics.Color
import android.hardware.display.DisplayManager
import android.media.MediaRouter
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

    /** [hdr]: the TV gets HDR (an HDMI cable to an HDR TV); Smart View / Miracast sends SDR. */
    class Screen(val name: String, val width: Int, val height: Int, val hdr: Boolean, val root: FrameLayout, val video: SurfaceView, val subtitles: SubtitleView)

    /** What [choose] needs of a display. */
    data class Candidate(val id: Int, val valid: Boolean)

    private val displays = activity.getSystemService(DisplayManager::class.java)
    private val main = Handler(Looper.getMainLooper())
    private var presentation: Presentation? = null
    private var screen: Screen? = null
    // The TV is taken only while a video is loaded: before that, Smart View keeps mirroring the
    // phone (taking it at once turned the TV black as soon as the app opened).
    private var wanted = false
    // "Back to this phone": the video stays on the phone while this TV is connected; a new
    // connection (the picker again, the TV reconnecting) takes it again.
    private var released: Int? = null
    private val unwant = Runnable { wanted = false; update() }
    private val changed = Runnable { update() }

    /**
     * A video is loaded (or not): the TV shows it (or goes back to mirroring the phone). Letting go
     * waits [GRACE_MS]: Next episode unloads and loads, and the TV shouldn't flash the phone's screen.
     */
    fun want(on: Boolean) {
        main.removeCallbacks(unwant)
        if (!on) {
            if (wanted) main.postDelayed(unwant, GRACE_MS)
            return
        }
        if (wanted) return
        wanted = true
        update()
    }

    /**
     * "Play on this phone": the video goes back to the phone, and the mirroring ends (left on, the
     * TV showed the phone's player, trip-8). Selecting the system's default video route makes
     * MediaRouter disconnect the active Wi-Fi display, which needs no permission; if the system
     * keeps it anyway, this TV stays released (no video) until it reconnects.
     */
    fun release() {
        released = presentation?.display?.displayId ?: return
        update()
        try {
            val router = activity.getSystemService(MediaRouter::class.java)
            router.selectRoute(MediaRouter.ROUTE_TYPE_LIVE_VIDEO, router.defaultRoute)
        } catch (e: RuntimeException) {
            Log.w("ExternalDisplay", "couldn't end the mirroring", e)
        }
    }

    /** The user asked for a TV again (the mirroring picker): a released one takes the video again. */
    fun claim() {
        released = null
        update()
    }

    fun start() {
        displays.registerDisplayListener(this, main)
        update()
    }

    fun stop() {
        displays.unregisterDisplayListener(this)
        main.removeCallbacks(unwant)
        main.removeCallbacks(changed)
        close()
    }

    // Mirroring connects in steps (added, then changed a few times): settle before acting.
    private fun later() {
        main.removeCallbacks(changed)
        main.postDelayed(changed, SETTLE_MS)
    }
    override fun onDisplayAdded(displayId: Int) = later()
    override fun onDisplayRemoved(displayId: Int) {
        if (displayId == released) released = null
        later()
    }
    override fun onDisplayChanged(displayId: Int) = later()

    private fun update() {
        val all = displays.getDisplays(DisplayManager.DISPLAY_CATEGORY_PRESENTATION)
        val id = if (wanted) choose(all.filter { it.displayId != released }.map { Candidate(it.displayId, it.isValid) }) else null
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
        val s = Screen(display.name ?: "TV", display.mode.physicalWidth, display.mode.physicalHeight, display.isHdr, root, video, subtitles)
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
        const val GRACE_MS = 4000L
        const val SETTLE_MS = 400L

        /** The first valid presentation display that isn't the phone's own screen. */
        fun choose(candidates: List<Candidate>): Int? =
            candidates.firstOrNull { it.valid && it.id != Display.DEFAULT_DISPLAY }?.id
    }
}
