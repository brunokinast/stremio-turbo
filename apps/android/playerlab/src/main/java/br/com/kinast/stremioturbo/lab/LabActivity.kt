package br.com.kinast.stremioturbo.lab

import android.app.Activity
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager
import android.os.PowerManager
import android.graphics.Color
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import android.view.Gravity
import android.view.SurfaceHolder
import android.view.SurfaceView
import android.view.View
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.view.WindowManager
import android.webkit.WebView
import android.widget.FrameLayout
import br.com.kinast.stremioturbo.engine.Engine
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.URL

/**
 * One lab run, configured by intent extras:
 *  - mode: "play" (default) or "engine" (start the engine in-process and check it answers)
 *  - backend: mpv-embed | mpv-next | mpv-next-sw | mpv-gl | mpv-sw | media3
 *  - url: the stream; start: seconds to seek to first; seconds: how long to play
 * Every result is a JSON line on logcat, tag PlayerLab.
 */
class LabActivity : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private val t0 = SystemClock.elapsedRealtime()
    private var backend: Backend? = null
    private lateinit var ui: WebView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Unattended runs: wake the screen and play over the lock screen (no unlock needed).
        setShowWhenLocked(true)
        setTurnScreenOn(true)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        val surface = SurfaceView(this)
        ui = WebView(this).apply {
            setBackgroundColor(Color.TRANSPARENT)
            loadUrl("file:///android_asset/overlay.html")
        }
        setContentView(FrameLayout(this).apply {
            setBackgroundColor(Color.BLACK)
            addView(surface)
            addView(ui)
        })
        window.insetsController?.apply {
            hide(WindowInsets.Type.systemBars())
            systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        }

        when (intent.getStringExtra("mode") ?: "play") {
            "engine" -> engineCheck()
            else -> play(surface)
        }
    }

    private fun play(surface: SurfaceView) {
        val name = intent.getStringExtra("backend") ?: "mpv-next"
        val url = intent.getStringExtra("url") ?: return emit("error", "message" to "no url")
        val start = intent.getDoubleExtra("start", 0.0)
        val seconds = intent.getIntExtra("seconds", 120)
        val aid = intent.getIntExtra("aid", 0) // 0 = the player's default track
        // pause: hold the first frame at start, without the overlay (frame-exact screenshots for colour checks).
        val pause = intent.getBooleanExtra("pause", false)
        val loop = intent.getBooleanExtra("loop", false) // mpv only: repeat the clip (battery runs)
        if (pause) ui.visibility = View.GONE
        emit("run", "backend" to name, "start" to start, "seconds" to seconds, "aid" to aid, "pause" to pause)
        fun create(n: String): Backend = (if (n == "media3") Media3Backend(this, aid, ::emit) else MpvBackend(this, n, aid, loop, ::emit))
            .also { if (pause) it.pause() }
        var size = 0 to 0
        backend = create(name)
        surface.holder.addCallback(object : SurfaceHolder.Callback {
            override fun surfaceCreated(holder: SurfaceHolder) {
                backend?.attach(surface)
                if (backend?.started == false) backend?.load(url, start)
            }
            override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) {
                size = width to height
                backend?.resize(width, height)
            }
            override fun surfaceDestroyed(holder: SurfaceHolder) { backend?.detach() }
        })
        // The fallback the app would use: when the hardware path can't show this file correctly (no
        // hardware decoder for it, or Dolby Vision 5 without a DV decoder), replay it from the same
        // position with gpu-next and software decoding (libplacebo applies the Dolby Vision RPU).
        if (name == "mpv-embed") main.postDelayed({
            val b = backend ?: return@postDelayed
            val reason = b.unplayable() ?: return@postDelayed
            val pos = (b.stats()["pos"] as? Double) ?: start
            emit("fallback", "from" to name, "to" to "mpv-next-sw", "reason" to reason, "pos" to pos)
            b.detach(); b.release()
            backend = create("mpv-next-sw").also {
                it.attach(surface)
                if (size.first > 0) it.resize(size.first, size.second)
                it.load(url, pos)
            }
        }, 4000)
        // mediacodec_embed draws the frame over the whole surface: size the SurfaceView to the video's
        // aspect ratio (centered), as the app must. Harmless for the other paths, which letterbox anyway.
        val fit = object : Runnable {
            var applied = 0 to 0
            override fun run() {
                val st = backend?.stats()
                val w = (st?.get("w") as? Number)?.toInt() ?: 0
                val h = (st?.get("h") as? Number)?.toInt() ?: 0
                val parent = surface.parent as View
                if (w > 0 && h > 0 && parent.width > 0 && (w to h) != applied) {
                    applied = w to h
                    val scale = minOf(parent.width / w.toFloat(), parent.height / h.toFloat())
                    surface.layoutParams = FrameLayout.LayoutParams((w * scale).toInt(), (h * scale).toInt(), Gravity.CENTER)
                    emit("fit", "w" to w, "h" to h, "view-w" to (w * scale).toInt(), "view-h" to (h * scale).toInt())
                }
                main.postDelayed(this, 500)
            }
        }
        main.postDelayed(fit, 500)
        val sample = object : Runnable {
            override fun run() {
                val b = backend ?: return
                val stats = b.stats() + power()
                emit("stats", *stats.toList().toTypedArray())
                ui.evaluateJavascript("document.getElementById('info').textContent=${JSONObject.quote(name + " " + stats)}", null)
                main.postDelayed(this, 5000)
            }
        }
        main.postDelayed(sample, 5000)
        main.postDelayed({ backend?.let { emit("done", *(it.stats() + power()).toList().toTypedArray()) }; finish() }, seconds * 1000L)
    }

    /** Starts the engine in this process and waits for /settings to answer. */
    private fun engineCheck() {
        emit("engine-start", "version" to (Engine.version() ?: "dlopen failed"))
        Engine.start(this)
        Thread {
            var ok = false
            var body = ""
            val until = SystemClock.elapsedRealtime() + 20_000
            while (!ok && SystemClock.elapsedRealtime() < until) {
                try {
                    val c = URL(Engine.URL + "settings").openConnection() as HttpURLConnection
                    c.connectTimeout = 1000
                    ok = c.responseCode == 200
                    body = c.inputStream.bufferedReader().use { it.readText() }.take(200)
                } catch (e: Exception) {
                    Thread.sleep(250)
                }
            }
            emit("engine-ready", "ok" to ok, "settings" to body)
            // DNS and the swarm: give the DHT bootstrap time, then report the log's warnings.
            Thread.sleep(15_000)
            val log = File(filesDir, "engine/rivulet.log")
            val lines = if (log.exists()) log.readLines() else emptyList()
            emit("engine-log", "lines" to lines.size,
                "dns-errors" to lines.count { it.contains("lookup", true) && it.contains("error", true) },
                "tail" to lines.takeLast(8).joinToString("\n"))
            Engine.stop()
            main.post { finish() }
        }.start()
    }

    /** Battery and heat: current draw (µA, negative = discharging), charge left (µAh), °C, thermal headroom. */
    private fun power(): Map<String, Any?> {
        val bm = getSystemService(BatteryManager::class.java)
        val pm = getSystemService(PowerManager::class.java)
        val sticky: Intent? = registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        return mapOf(
            "current-ua" to bm.getLongProperty(BatteryManager.BATTERY_PROPERTY_CURRENT_NOW),
            "charge-uah" to bm.getLongProperty(BatteryManager.BATTERY_PROPERTY_CHARGE_COUNTER),
            "battery-c" to (sticky?.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, 0) ?: 0) / 10.0,
            "plugged" to ((sticky?.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) ?: 0) != 0),
            "thermal-status" to pm.currentThermalStatus,
            "thermal-headroom-10s" to pm.getThermalHeadroom(10),
        )
    }

    fun emit(event: String, vararg fields: Pair<String, Any?>) {
        val o = JSONObject().put("ev", event).put("t", (SystemClock.elapsedRealtime() - t0) / 1000.0)
        fields.forEach { (k, v) -> o.put(k, v ?: JSONObject.NULL) }
        Log.i("PlayerLab", o.toString())
    }

    override fun onDestroy() {
        main.removeCallbacksAndMessages(null)
        backend?.release()
        super.onDestroy()
    }
}

interface Backend {
    val started: Boolean
    fun attach(surface: SurfaceView)
    fun resize(width: Int, height: Int) {}
    fun detach()
    fun load(url: String, start: Double)
    fun stats(): Map<String, Any?>
    fun release()
    /** Why this file can't be shown on this path (null = it plays). */
    fun unplayable(): String? = null
    /** Hold the first frame (call before load). */
    fun pause()
}

typealias Emit = (String, Array<out Pair<String, Any?>>) -> Unit
