package br.com.kinast.stremioturbo

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ActivityInfo
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Base64
import android.util.Log
import android.view.Gravity
import android.view.SurfaceHolder
import android.view.SurfaceView
import android.view.View
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.view.WindowManager
import android.window.OnBackInvokedDispatcher
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import br.com.kinast.stremioturbo.engine.Engine
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * The app: the engine (in this process), the UI in a transparent WebView over the video, mpv
 * behind it, and the bridge between them (apps/contract/bridge.md). Like the Windows app, it holds
 * no product logic: it hosts the UI, plays video and does the phone's chores.
 *
 * With the `webui-url` extra it loads that page instead and starts no engine (the conformance
 * runner, scripts/contract.mjs android), like the Windows app's --development.
 */
class MainActivity : Activity(), Bridge.Host, Player.Events {
    private val main = Handler(Looper.getMainLooper())
    private lateinit var root: FrameLayout
    private lateinit var video: SurfaceView
    private lateinit var subtitles: SubtitleView
    private lateinit var web: WebView
    private lateinit var splash: View
    private lateinit var bridge: Bridge
    private lateinit var player: Player
    private var devUrl: String? = null
    private var ready = false
    private val queued = mutableListOf<Pair<String, Any>>() // open-media / open-torrent before app-ready
    private var videoSize = 0 to 0
    private var keepAspect = true
    private var panscan = 0.0
    private var fullscreen = false

    override val version: String get() = packageManager.getPackageInfo(packageName, 0).versionName ?: "0.0.0"
    override val streamingServerUrl: String get() = if (devUrl == null) Engine.URL else ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        devUrl = intent.getStringExtra("webui-url")
        registerBack()
        if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0) WebView.setWebContentsDebuggingEnabled(true)

        video = SurfaceView(this)
        subtitles = SubtitleView(this)
        web = WebView(this).apply {
            setBackgroundColor(Color.TRANSPARENT)
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView, url: String) { splash.visibility = View.GONE }
            }
        }
        splash = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setBackgroundColor(Color.BLACK)
            addView(TextView(context).apply {
                text = getString(R.string.app_name)
                setTextColor(Color.WHITE)
                textSize = 22f
                gravity = Gravity.CENTER
            })
            addView(ProgressBar(context).apply { isIndeterminate = true })
        }
        root = FrameLayout(this).apply {
            setBackgroundColor(Color.BLACK)
            addView(video, FrameLayout.LayoutParams(-1, -1, Gravity.CENTER))
            addView(subtitles, FrameLayout.LayoutParams(-1, -1, Gravity.CENTER))
            addView(web, FrameLayout.LayoutParams(-1, -1))
            addView(splash, FrameLayout.LayoutParams(-1, -1))
            addOnLayoutChangeListener { _, l, t, r, b, ol, ot, or, ob -> if (r - l != or - ol || b - t != ob - ot) fit() }
        }
        setContentView(root)

        player = Player(this, this)
        video.holder.addCallback(object : SurfaceHolder.Callback {
            override fun surfaceCreated(holder: SurfaceHolder) = player.attach(holder.surface)
            override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) = player.resize(width, height)
            override fun surfaceDestroyed(holder: SurfaceHolder) = player.detach()
        })

        val origins = mutableSetOf(Bridge.origin(Engine.URL))
        devUrl?.let { origins += Bridge.origin(it) }
        bridge = Bridge(web, origins, this)
        handleIntent(intent)

        val dev = devUrl
        if (dev != null) web.loadUrl(dev) else startEngine()
    }

    /** Extracts the UI, starts the engine and loads the UI once the engine answers. */
    private fun startEngine() = Thread({
        val webDir = runCatching { WebAssets.extract(this) }.onFailure { Log.e("App", "UI extract failed", it) }.getOrNull()
        if (webDir == null) {
            main.post { showError(getString(R.string.no_ui)) }
            return@Thread
        }
        Engine.start(this, mapOf("RIVULET_WEBUI_DIR" to webDir.path))
        val until = System.currentTimeMillis() + 30_000
        while (System.currentTimeMillis() < until) {
            val ok = runCatching {
                (URL(Engine.URL + "settings").openConnection() as HttpURLConnection).run {
                    connectTimeout = 1000; readTimeout = 2000
                    responseCode == 200
                }
            }.getOrDefault(false)
            if (ok) {
                val server = java.net.URLEncoder.encode(Engine.URL.trimEnd('/'), "UTF-8")
                main.post { web.loadUrl("${Engine.URL}web/#/?streamingServerUrl=$server") }
                return@Thread
            }
            Thread.sleep(200)
        }
        main.post { showError(getString(R.string.engine_failed)) }
    }, "startup").start()

    private fun showError(message: String) {
        (splash as LinearLayout).apply {
            removeAllViews()
            addView(TextView(context).apply { text = message; setTextColor(Color.WHITE); gravity = Gravity.CENTER; setPadding(48, 0, 48, 0) })
        }
    }

    // -- Bridge.Host --

    override fun appReady() {
        ready = true
        queued.forEach { (name, arg) -> bridge.signal(name, arg) }
        queued.clear()
    }

    override fun setFullscreen(fullscreen: Boolean) {
        this.fullscreen = fullscreen
        window.insetsController?.apply {
            if (fullscreen) {
                hide(WindowInsets.Type.systemBars())
                systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            } else show(WindowInsets.Type.systemBars())
        }
        requestedOrientation = if (fullscreen) ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE else ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        bridge.signal("win-visibility-changed", JSONObject().put("visible", true).put("visibility", 1).put("isFullscreen", fullscreen))
    }

    override fun quit() = finishAndRemoveTask()
    override fun observe(name: String) { player.observeForUi(name) }
    override fun set(name: String, value: Any?) { player.setFromUi(name, value) }
    override fun command(args: List<String>) { player.commandFromUi(args) }

    // -- Player.Events (from the player thread) --

    override fun signal(name: String, arg: Any?) = bridge.signal(name, arg)
    override fun subtitle(ass: String) { main.post { subtitles.setText(ass) } }
    override fun subtitleStyle(name: String, value: Any) { main.post { subtitles.setStyle(name, value) } }
    override fun videoSize(width: Int, height: Int) { main.post { videoSize = width to height; fit() } }
    override fun fill(keepAspect: Boolean, panscan: Double) { main.post { this.keepAspect = keepAspect; this.panscan = panscan; fit() } }

    override fun output(software: Boolean) { main.post { subtitles.visibility = if (software) View.GONE else View.VISIBLE } }

    override fun softwareDecoding(reason: String) {
        main.post { Toast.makeText(this, getString(R.string.software_decoding, reason), Toast.LENGTH_LONG).show() }
    }

    override fun playing(playing: Boolean) {
        main.post {
            if (playing) {
                window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                takeAudioFocus()
            } else {
                window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            }
        }
    }

    /**
     * Sizes the video (and the subtitle layer over it) to the picture: mediacodec_embed fills its
     * surface, so the view itself keeps the aspect ratio. keepaspect=no stretches; panscan=1 crops
     * to fill (the UI's zoom modes).
     */
    private fun fit() {
        val (w, h) = videoSize
        val pw = root.width
        val ph = root.height
        if (w <= 0 || h <= 0 || pw <= 0 || ph <= 0) return
        val (vw, vh) = if (!keepAspect) pw to ph else {
            val contain = minOf(pw / w.toFloat(), ph / h.toFloat())
            val cover = maxOf(pw / w.toFloat(), ph / h.toFloat())
            val s = contain + (cover - contain) * panscan.toFloat().coerceIn(0f, 1f)
            (w * s).toInt() to (h * s).toInt()
        }
        for (v in listOf(video, subtitles)) {
            val lp = v.layoutParams as FrameLayout.LayoutParams
            if (lp.width != vw || lp.height != vh) v.layoutParams = FrameLayout.LayoutParams(vw, vh, Gravity.CENTER)
        }
    }

    // -- Audio focus: pause on calls and when headphones are unplugged --

    private val audio by lazy { getSystemService(AudioManager::class.java) }
    private val focus by lazy {
        AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MOVIE).build())
            .setOnAudioFocusChangeListener { change ->
                if (change == AudioManager.AUDIOFOCUS_LOSS || change == AudioManager.AUDIOFOCUS_LOSS_TRANSIENT) player.pause()
            }.build()
    }
    private val noisy = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = player.pause()
    }

    private fun takeAudioFocus() = audio.requestAudioFocus(focus)

    override fun onStart() {
        super.onStart()
        registerReceiver(noisy, IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY))
    }

    override fun onStop() {
        unregisterReceiver(noisy)
        player.pause() // no background playback (that needs a media session; later)
        super.onStop()
    }

    override fun onDestroy() {
        audio.abandonAudioFocusRequest(focus)
        player.release()
        web.destroy()
        super.onDestroy()
    }

    // -- Back, and links opened with the app --

    /** Back: leaves fullscreen, then walks the UI's routes (history entries), then backgrounds. */
    private fun back() {
        when {
            fullscreen -> setFullscreen(false) // the UI follows win-visibility-changed
            web.canGoBack() -> web.goBack()
            else -> moveTaskToBack(true)
        }
    }

    // Android 13+ (predictive back, on by default from targetSdk 36) never calls onBackPressed.
    private fun registerBack() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT) { back() }
        }
    }

    @Deprecated("Android 12 and older; see registerBack")
    override fun onBackPressed() = back()

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIntent(intent)
    }

    /** Magnet links go as open-media (the UI's magnet: branch); .torrent files as open-torrent. */
    private fun handleIntent(intent: Intent) {
        val uri = intent.data ?: return
        if (intent.action != Intent.ACTION_VIEW) return
        if (uri.scheme == "magnet") return send("open-media", uri.toString())
        Thread {
            val file = runCatching {
                val bytes = contentResolver.openInputStream(uri)!!.use { input ->
                    java.io.ByteArrayOutputStream().also { out ->
                        val buf = ByteArray(65536)
                        while (out.size() <= MAX_TORRENT) { val n = input.read(buf); if (n < 0) break; out.write(buf, 0, n) }
                    }.toByteArray()
                }
                check(bytes.isNotEmpty() && bytes.size <= MAX_TORRENT) { "size" }
                val name = (uri.lastPathSegment?.substringAfterLast('/') ?: "file").let { if (it.endsWith(".torrent", true)) it else "$it.torrent" }
                JSONObject().put("name", name).put("data", Base64.encodeToString(bytes, Base64.NO_WRAP))
            }.onFailure { Log.w("MainActivity", "could not read $uri", it) }.getOrNull()
            main.post { if (file != null) send("open-torrent", file) else send("open-error", "Failed to open torrent file.") }
        }.start()
    }

    private fun send(name: String, arg: Any) {
        if (ready) bridge.signal(name, arg) else queued += name to arg
    }

    private companion object {
        const val MAX_TORRENT = 16 * 1024 * 1024 // the UI's limit (ShellOpenHandler)
    }
}
