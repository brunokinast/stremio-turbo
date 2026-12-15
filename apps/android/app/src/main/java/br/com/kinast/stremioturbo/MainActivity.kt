package br.com.kinast.stremioturbo

import android.app.Activity
import android.app.ActivityManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ActivityInfo
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.media.AudioAttributes
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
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
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import br.com.kinast.stremioturbo.engine.Engine
import org.json.JSONObject

/**
 * The app: the engine (in this process), the UI in a transparent WebView over the video, mpv
 * behind it, and the bridge between them (apps/contract/bridge.md). Like the Windows app, it holds
 * no product logic: it hosts the UI, plays video and does the phone's chores.
 *
 * With the `webui-url` extra it loads that page instead and starts no engine (the conformance
 * runner, scripts/contract.mjs android), like the Windows app's --development.
 */
class MainActivity : Activity(), Bridge.Host, Player.Events, ExternalDisplay.Listener {
    private val main = Handler(Looper.getMainLooper())
    private lateinit var root: FrameLayout
    private lateinit var video: SurfaceView
    private lateinit var subtitles: SubtitleView
    private lateinit var web: WebView
    private lateinit var splash: View
    private var splashText: TextView? = null
    private var splashBar: View? = null
    private var splashAnim: android.animation.Animator? = null
    private lateinit var bridge: Bridge
    private lateinit var player: Player
    private var devUrl: String? = null
    private val uiOrigins = mutableSetOf<String>()
    private val debuggable get() = applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0
    private var ready = false
    private val queued = mutableListOf<Pair<String, Any>>() // open-media / open-torrent before app-ready
    private var videoSize = 0 to 0
    private var keepAspect = true
    private var panscan = 0.0
    private var software = false // the output path (Player.output): mpv lays the picture out itself
    private var margins = VideoLayout.Margins()
    private var fullscreen = false
    private lateinit var externalDisplay: ExternalDisplay
    private val nearbyScreens by lazy {
        NearbyScreens(this) { screens, searching, denied ->
            val list = org.json.JSONArray()
            screens.forEach { list.put(JSONObject().put("name", it.name).put("address", it.address)) }
            send("nearby-screens", JSONObject().put("screens", list).put("searching", searching).put("denied", denied))
        }
    }
    private var screen: ExternalDisplay.Screen? = null // the TV the video plays on, if any
    private var subtitleText = ""
    private val subtitleStyles = linkedMapOf<String, Any>() // replayed on a TV's new subtitle view

    override val version: String get() = packageManager.getPackageInfo(packageName, 0).versionName ?: "0.0.0"
    override val streamingServerUrl: String get() = if (devUrl == null) Engine.URL else ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Development only: a debug build, a UI on this device (adb reverse). Any app or web page
        // can start the activity with extras; a page given the bridge would control the app.
        devUrl = intent.getStringExtra("webui-url")?.takeIf { debuggable && DevUrl.isLocal(it) }
        registerBack()
        edgeToEdge()
        if (debuggable) WebView.setWebContentsDebuggingEnabled(true)

        video = SurfaceView(this)
        subtitles = SubtitleView(this)
        web = WebView(this).apply {
            setBackgroundColor(Color.TRANSPARENT)
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            webViewClient = object : WebViewClient() {
                override fun onPageStarted(view: WebView, url: String, favicon: android.graphics.Bitmap?) {
                    // A reload: the new page says app-ready again; until then, opens wait.
                    ready = false
                }
                override fun onPageFinished(view: WebView, url: String) {
                    splash.animate().alpha(0f).setDuration(200).withEndAction { splash.visibility = View.GONE; splashAnim?.cancel() }
                }
                // The UI's own pages stay here; anything else opens outside (add-on pages,
                // links): never a foreign page in the app's window.
                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    if (!request.isForMainFrame) return false
                    val url = request.url
                    if (Bridge.origin(url.toString()) in uiOrigins) return false
                    when (url.scheme) {
                        "magnet", "stremio" -> send("open-media", url.toString())
                        else -> runCatching { startActivity(Intent(Intent.ACTION_VIEW, url).addCategory(Intent.CATEGORY_BROWSABLE)) }
                            .onFailure { Log.w("MainActivity", "nothing opens $url", it) }
                    }
                    return true
                }
                // The page's renderer died (memory, a crash): a new page, not the whole process,
                // whose engine keeps downloads and a cast going.
                override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                    Log.w("MainActivity", "the UI's renderer went away (crashed: ${detail.didCrash()}): reopening")
                    root.removeView(view)
                    view.destroy()
                    main.post { recreate() }
                    return true
                }
            }
        }
        splash = splashView()
        root = FrameLayout(this).apply {
            setBackgroundColor(Color.BLACK)
            addView(video, FrameLayout.LayoutParams(-1, -1, Gravity.CENTER))
            addView(subtitles, FrameLayout.LayoutParams(-1, -1, Gravity.CENTER))
            addView(web, FrameLayout.LayoutParams(-1, -1))
            addView(splash, FrameLayout.LayoutParams(-1, -1))
            addOnLayoutChangeListener { _, l, t, r, b, ol, ot, or, ob -> if (r - l != or - ol || b - t != ob - ot) fit() }
        }
        setContentView(root)
        recentsColor()
        followNetwork()

        player = Player(this, this)
        if (debuggable && intent.getBooleanExtra("mpv-diag", false)) player.startDiagnostics(intent.getStringExtra("mpv-opts"))
        // The phone's view draws only while no TV has the video.
        video.holder.addCallback(object : SurfaceHolder.Callback {
            override fun surfaceCreated(holder: SurfaceHolder) {
                diagSurfaceFps(holder)
                if (screen == null) player.attach(holder.surface)
            }
            override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) { if (screen == null) player.resize(width, height) }
            override fun surfaceDestroyed(holder: SurfaceHolder) = player.detach(holder.surface)
        })

        uiOrigins += Bridge.origin(Engine.URL)
        devUrl?.let { uiOrigins += Bridge.origin(it) }
        bridge = Bridge(web, uiOrigins, this)
        handleIntent(intent)
        externalDisplay = ExternalDisplay(this, this) // a TV connected takes the video once one is loaded
        externalDisplay.start()

        val dev = devUrl
        if (dev != null) web.loadUrl(dev) else startEngine()
        KeepAlive.onWork = { main.post { askNotifications() } }
    }

    /**
     * The download and cast notifications need the permission (Android 13+). Asked once, the first
     * time the engine has work while the app is in front; declining still downloads and casts.
     */
    private fun askNotifications() {
        if (Build.VERSION.SDK_INT < 33 || isFinishing || !hasWindowFocus()) return
        if (checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) == android.content.pm.PackageManager.PERMISSION_GRANTED) return
        val prefs = getSharedPreferences("app", MODE_PRIVATE)
        if (prefs.getBoolean("askedNotifications", false)) return
        prefs.edit().putBoolean("askedNotifications", true).apply()
        requestPermissions(arrayOf(android.Manifest.permission.POST_NOTIFICATIONS), NOTIFICATIONS_REQUEST)
    }

    /**
     * Draws behind the system bars and into the camera cutout, as Android 15+ does by itself, so
     * the UI's safe-area insets mean the same on every version (the UI keeps its content clear).
     */
    @Suppress("DEPRECATION")
    private fun edgeToEdge() {
        window.attributes = window.attributes.apply {
            layoutInDisplayCutoutMode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R)
                WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
            else WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
        }
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.VANILLA_ICE_CREAM) {
            window.statusBarColor = Color.TRANSPARENT
            window.navigationBarColor = Color.TRANSPARENT
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) window.setDecorFitsSystemWindows(false)
            else window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_LAYOUT_STABLE or
                View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
        }
    }

    /** Extracts the UI, starts the engine and loads the UI once the engine answers. */
    private fun startEngine() = Thread({
        when (EngineHost.start(this)) {
            EngineHost.Result.READY -> {
                val server = java.net.URLEncoder.encode(Engine.URL.trimEnd('/'), "UTF-8")
                main.post {
                    // The engine's key goes with every request of the UI's page (HttpOnly: its
                    // scripts never see it); the engine proved it's ours before this.
                    android.webkit.CookieManager.getInstance().apply {
                        setCookie(Engine.URL, "turbo_key=${Engine.key}; Path=/; HttpOnly; SameSite=Strict")
                        flush()
                    }
                    web.loadUrl("${Engine.URL}web/#/?streamingServerUrl=$server")
                }
            }
            EngineHost.Result.NO_UI -> main.post { showError(getString(R.string.no_ui)) }
            EngineHost.Result.FAILED -> main.post { showError(getString(R.string.engine_failed)) }
        }
    }, "startup").start()

    /**
     * Continues Android's launch screen (themes.xml: the mark on the UI's navy) until the UI has
     * loaded: the same mark in the same place, the name and a bar below while the engine starts.
     */
    private fun splashView(): View {
        val dp = resources.displayMetrics.density
        // A thin track with a segment sliding across (the platform bar ignores its height).
        fun pill(color: Int) = android.graphics.drawable.GradientDrawable().apply { setColor(color); cornerRadius = 2 * dp }
        val segment = View(this).apply { background = pill(getColor(R.color.accent)) }
        val bar = FrameLayout(this).apply {
            background = pill(0x33FFFFFF)
            clipToOutline = true
            addView(segment, FrameLayout.LayoutParams((40 * dp).toInt(), -1))
        }
        splashAnim = android.animation.ObjectAnimator.ofFloat(segment, View.TRANSLATION_X, -40 * dp, 120 * dp).apply {
            duration = 1100
            repeatCount = android.animation.ValueAnimator.INFINITE
            interpolator = android.view.animation.AccelerateDecelerateInterpolator()
            start()
        }
        splashText = TextView(this).apply {
            text = getString(R.string.app_name)
            setTextColor(Color.WHITE)
            textSize = 22f
            typeface = android.graphics.Typeface.create("sans-serif-medium", android.graphics.Typeface.NORMAL)
            gravity = Gravity.CENTER
            setPadding((24 * dp).toInt(), 0, (24 * dp).toInt(), 0)
        }
        splashBar = bar
        val below = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            addView(splashText)
            addView(bar, LinearLayout.LayoutParams((120 * dp).toInt(), (4 * dp).toInt()).apply { topMargin = (16 * dp).toInt() })
        }
        return FrameLayout(this).apply {
            setBackgroundColor(getColor(R.color.background))
            // 288dp: the size Android draws the launch screen's icon at, so the mark doesn't move.
            addView(android.widget.ImageView(context).apply { setImageResource(R.drawable.ic_splash) },
                FrameLayout.LayoutParams((288 * dp).toInt(), (288 * dp).toInt(), Gravity.CENTER))
            addView(below, FrameLayout.LayoutParams(-1, -2, Gravity.CENTER).apply { topMargin = (100 * dp).toInt() })
        }
    }

    /**
     * Debug builds' frame-pacing experiment (research/findings/54): `--es surface-fps 23.976`
     * tells the display the video surface's frame rate, as ExoPlayer does
     * (Surface.setFrameRate, fixed source), so its mode follows the content.
     */
    private fun diagSurfaceFps(holder: SurfaceHolder) {
        if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE == 0 || Build.VERSION.SDK_INT < 30) return
        val fps = intent.getStringExtra("surface-fps")?.toFloatOrNull() ?: return
        holder.surface.setFrameRate(fps, android.view.Surface.FRAME_RATE_COMPATIBILITY_FIXED_SOURCE)
        Log.i("PlayerDiag", "surface frame rate $fps")
    }

    /** The recents card in the UI's navy rather than the theme's default. */
    @Suppress("DEPRECATION")
    private fun recentsColor() {
        val color = getColor(R.color.background)
        setTaskDescription(if (Build.VERSION.SDK_INT >= 33) ActivityManager.TaskDescription.Builder().setPrimaryColor(color).build()
            else ActivityManager.TaskDescription(null, null, color))
    }

    private fun showError(message: String) {
        splashAnim?.cancel()
        splashBar?.visibility = View.GONE
        splashText?.apply { text = message; textSize = 16f }
    }

    // -- Bridge.Host --

    override fun appReady() {
        ready = true
        queued.removeAll { it.first == "external-display" } // the current one follows
        queued.forEach { (name, arg) -> bridge.signal(name, arg) }
        queued.clear()
        // external-display is state: a UI that (re)starts learns where the video is.
        screen?.let { bridge.signal("external-display", screenSignal(it)) }
        sendVisibility()
    }

    /** The window's state, as the bridge says it (win-visibility-changed): on app-ready and each change. */
    private fun sendVisibility() {
        if (::bridge.isInitialized && ready) bridge.signal("win-visibility-changed", JSONObject().put("visible", visible).put("visibility", if (visible) 1 else 0).put("isFullscreen", fullscreen))
    }

    private fun screenSignal(screen: ExternalDisplay.Screen) =
        JSONObject().put("name", screen.name).put("width", screen.width).put("height", screen.height).put("hdr", screen.hdr)

    override fun setFullscreen(fullscreen: Boolean) {
        this.fullscreen = fullscreen
        window.insetsController?.apply {
            if (fullscreen) {
                hide(WindowInsets.Type.systemBars())
                systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            } else show(WindowInsets.Type.systemBars())
        }
        orient()
        sendVisibility()
    }

    /** The picture turns the phone only while the phone shows it; with a TV it's the remote. */
    private fun orient() {
        requestedOrientation = VideoLayout.orientation(fullscreen && screen == null, videoSize.first, videoSize.second)
    }

    override fun quit() = finishAndRemoveTask()

    /**
     * The system's mirroring picker (Smart View on Samsung): apps can't connect to a Miracast
     * receiver themselves (only the system holds CONFIGURE_WIFI_DISPLAY). Once it connects,
     * ExternalDisplay moves the video there. Falls back to the wireless settings.
     */
    override fun findNearbyScreens() = nearbyScreens.find()

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        nearbyScreens.onPermission(requestCode, grantResults.isNotEmpty() && grantResults.all { it == android.content.pm.PackageManager.PERMISSION_GRANTED })
    }

    override fun releaseExternalDisplay() = externalDisplay.release()

    override fun openCastPicker() {
        externalDisplay.claim() // picking a TV again takes back one released with "Back to this phone"
        // Samsung's Smart View picker lists Miracast TVs; One UI's ACTION_CAST_SETTINGS opens a
        // "Google Cast" page that finds none of them (S25, 2026-12-09).
        val pickers = listOf(
            Intent().setClassName("com.samsung.android.smartmirroring", "com.samsung.android.smartmirroring.CastingDialog"),
            Intent(android.provider.Settings.ACTION_CAST_SETTINGS),
            Intent(android.provider.Settings.ACTION_WIRELESS_SETTINGS),
        )
        for (intent in pickers) {
            try {
                startActivity(intent)
                return
            } catch (e: android.content.ActivityNotFoundException) {
                Log.w("MainActivity", "no screen for $intent")
            } catch (e: SecurityException) {
                Log.w("MainActivity", "not allowed: $intent", e)
            }
        }
    }
    override fun observe(name: String) { player.observeForUi(name) }
    override fun set(name: String, value: Any?) { player.setFromUi(name, value) }
    override fun command(args: List<String>) { player.commandFromUi(args) }
    override fun screenSubtitles(url: String?) { player.screenSubtitles(url) }

    // -- Player.Events (from the player thread) --

    override fun signal(name: String, arg: Any?) = bridge.signal(name, arg)
    override fun subtitle(ass: String) { main.post { subtitleText = ass; subtitleViews().forEach { it.setText(ass) } } }
    override fun subtitleStyle(name: String, value: Any) { main.post { subtitleStyles[name] = value; subtitleViews().forEach { it.setStyle(name, value) } } }
    override fun videoSize(width: Int, height: Int) { main.post { videoSize = width to height; fit(); orient() } }
    override fun fill(keepAspect: Boolean, panscan: Double) { main.post { this.keepAspect = keepAspect; this.panscan = panscan; fit() } }
    override fun margins(margins: VideoLayout.Margins) { main.post { this.margins = margins; fit() } }

    override fun output(software: Boolean) {
        main.post {
            this.software = software
            subtitleViews().forEach { it.visibility = if (software) View.GONE else View.VISIBLE }
            if (screen != null) subtitles.visibility = View.GONE // the TV has them
            fit()
        }
    }

    private fun subtitleViews() = listOfNotNull(subtitles, screen?.subtitles)

    // -- ExternalDisplay.Listener: the video moves to a TV and back --

    override fun shown(screen: ExternalDisplay.Screen) {
        this.screen = screen
        screen.subtitles.visibility = if (software) View.GONE else View.VISIBLE
        // The phone is the remote now: its own subtitle layer would repeat the TV's.
        subtitles.visibility = View.GONE
        subtitleStyles.forEach { (name, value) -> screen.subtitles.setStyle(name, value) }
        screen.subtitles.setText(subtitleText)
        screen.video.holder.addCallback(object : SurfaceHolder.Callback {
            override fun surfaceCreated(holder: SurfaceHolder) = player.attach(holder.surface)
            override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) = player.resize(width, height)
            override fun surfaceDestroyed(holder: SurfaceHolder) = player.detach(holder.surface)
        })
        screen.root.addOnLayoutChangeListener { _, l, t, r, b, ol, ot, or, ob -> if (r - l != or - ol || b - t != ob - ot) fit() }
        showVideoView() // its surface goes, and with it the phone's picture
        fit()
        orient()
        send("external-display", screenSignal(screen))
        onScreen(screen.name)
    }

    // The phone stays the remote while a TV plays: the app keeps running with the phone locked
    // (keep-alive "screen"), and the casting notification has the player's buttons.
    private fun onScreen(name: String?) {
        CastNotification.screen = name?.let { CastNotification.Screen(it, getString(R.string.app_name), paused = false, position = 0.0) }
        CastNotification.local = if (name == null) null else { command ->
            when (command) {
                "pause" -> player.pause()
                "play" -> player.resume()
                "stop" -> main.post { externalDisplay.release() }
            }
        }
        KeepAlive.refresh()
    }

    override fun gone(screen: ExternalDisplay.Screen) {
        if (this.screen !== screen) return
        this.screen = null
        subtitles.visibility = if (software) View.GONE else View.VISIBLE
        showVideoView() // its new surface takes the picture back
        fit()
        orient()
        // The TV went away with the phone in a pocket: don't carry on out loud on the phone.
        if (!visible) player.pause()
        send("external-display", JSONObject().put("name", JSONObject.NULL))
        onScreen(null)
    }

    /** The UI shows the notice (its toast, its text). */
    override fun softwareDecoding(reason: String, detail: String?) {
        bridge.signal("player-software-decoding", JSONObject().put("reason", reason).apply { if (detail != null) put("detail", detail) })
    }

    override fun loaded(loaded: Boolean) { main.post { externalDisplay.want(loaded) } }

    // The UI turned the phone's picture off (a TV plays the video): the view goes with it.
    private var pictureOff = false
    override fun picture(shown: Boolean) {
        main.post {
            pictureOff = !shown
            showVideoView()
        }
    }

    /** The phone's video view shows unless a second screen has the video or the picture is off. */
    private fun showVideoView() {
        video.visibility = if (screen != null || pictureOff) View.GONE else View.VISIBLE
    }

    override fun playing(playing: Boolean) {
        main.post {
            if (playing) {
                window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                takeAudioFocus()
            } else {
                window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            }
            CastNotification.screen?.let {
                CastNotification.screen = it.copy(paused = !playing)
                CastNotification.update(this, KeepAlive.snapshot())
            }
        }
    }

    /** Sizes and places the video (and the subtitle layer over it): see [VideoLayout]. */
    /**
     * Lays the video out: on the embed path the view takes the picture's box (cropping to fill
     * overflows the screen) and the subtitle layer its on-screen part; on the software path mpv
     * scales, crops and draws subtitles itself, inside the margins' area.
     */
    private fun fit() {
        val (w, h) = videoSize
        val tv = screen
        // On a TV the whole screen is the picture's: no cutout, no system bars, no UI margins.
        val parent = tv?.root ?: root
        val margins = if (tv != null) VideoLayout.Margins() else margins
        val box = VideoLayout.box(w, h, parent.width, parent.height, keepAspect, panscan, margins) ?: return
        place(tv?.video ?: video, if (software) VideoLayout.area(parent.width, parent.height, margins) else box)
        place(tv?.subtitles ?: subtitles, VideoLayout.visible(box, parent.width, parent.height))
    }

    private fun place(view: View, box: VideoLayout.Box) {
        val lp = view.layoutParams as FrameLayout.LayoutParams
        if (lp.width != box.width || lp.height != box.height || lp.leftMargin != box.left || lp.topMargin != box.top) {
            view.layoutParams = FrameLayout.LayoutParams(box.width, box.height, Gravity.TOP or Gravity.START).apply {
                leftMargin = box.left
                topMargin = box.top
            }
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

    private var visible = false

    override fun onStart() {
        super.onStart()
        visible = true
        registerReceiver(noisy, IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY))
        sendVisibility()
    }

    override fun onStop() {
        visible = false
        sendVisibility()
        unregisterReceiver(noisy)
        // No background playback (that needs a media session; later), except on a TV: the phone is
        // only its remote then.
        if (screen == null) player.pause()
        super.onStop()
    }

    // -- Network: the WebView's navigator.onLine follows the system (the UI shows it offline) --

    private val connectivity by lazy { getSystemService(ConnectivityManager::class.java) }
    private val network = object : ConnectivityManager.NetworkCallback() {
        override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) = online(hasInternet(caps))
        override fun onLost(network: Network) = online(false)
    }

    private fun hasInternet(caps: NetworkCapabilities?) = caps != null &&
        caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
        caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)

    private fun online(on: Boolean) {
        main.post { web.setNetworkAvailable(on) }
    }

    /** Android's WebView keeps navigator.onLine true unless told; this tells it. */
    private fun followNetwork() {
        web.setNetworkAvailable(hasInternet(connectivity.getNetworkCapabilities(connectivity.activeNetwork)))
        connectivity.registerDefaultNetworkCallback(network)
    }

    override fun onDestroy() {
        KeepAlive.onWork = null
        connectivity.unregisterNetworkCallback(network)
        audio.abandonAudioFocusRequest(focus)
        externalDisplay.stop()
        nearbyScreens.stop()
        player.release()
        web.destroy()
        super.onDestroy()
    }

    // -- Back, and links opened with the app --

    /**
     * Back: walks the UI's routes (history entries), then backgrounds. The UI owns fullscreen
     * (fullscreenPlayer): leaving the player leaves it, so one press leaves the player.
     */
    private fun back() {
        when {
            web.canGoBack() -> web.goBack()
            fullscreen -> setFullscreen(false)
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
        // A torrent another app shares; never a file path (an explicit intent could name the
        // app's own private files).
        if (uri.scheme != "content") return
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
        const val NOTIFICATIONS_REQUEST = 7
    }
}
