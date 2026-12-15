package br.com.kinast.stremioturbo

import android.content.Context
import android.util.Log
import br.com.kinast.stremioturbo.engine.Engine
import java.net.HttpURLConnection
import java.net.URL

/**
 * Starts the engine once per process, for whoever needs it first: the app's screen, a download job
 * Android runs after the process was killed, or a notification's Pause or Cancel. The UI is unpacked
 * first (the engine serves it), so a screen opened later still loads.
 */
object EngineHost {
    /** Outcome of [start]. */
    enum class Result { READY, NO_UI, FAILED }

    @Volatile private var ready = false

    /**
     * Blocking: unpacks the UI, starts the engine and waits up to 30 s of this process's running
     * time for it to answer. Counted in attempts, not by the clock: Android freezes an app opened
     * behind the lock screen, and a clock deadline would pass while frozen and report a failure
     * the moment the app thaws, with the engine already up.
     */
    @Synchronized
    fun start(context: Context): Result {
        // Ready once, but an engine that stopped since (an error) starts again.
        if (ready && Engine.alive) return Result.READY
        ready = false
        val app = context.applicationContext
        val webDir = runCatching { WebAssets.extract(app) }.onFailure { Log.e("EngineHost", "UI extract failed", it) }.getOrNull()
            ?: return Result.NO_UI
        Engine.start(app, webDir)
        repeat(START_ATTEMPTS) {
            // Ours, not whatever answers on the port (another app, the official Stremio's server).
            if (!Engine.alive) return Result.FAILED
            if (answers()) {
                ready = true
                KeepAlive.watch(app)
                return Result.READY
            }
            Thread.sleep(200)
        }
        return Result.FAILED
    }

    // 30 s at one attempt every 200 ms (each answers() fails fast while nothing listens).
    private const val START_ATTEMPTS = 150

    private fun answers(): Boolean = runCatching {
        (URL(Engine.URL + "settings").openConnection() as HttpURLConnection).run {
            connectTimeout = 1000; readTimeout = 2000
            try { responseCode == 200 } finally { disconnect() }
        }
    }.getOrDefault(false)
}
