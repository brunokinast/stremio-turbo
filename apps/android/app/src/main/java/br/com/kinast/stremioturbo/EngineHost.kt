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

    /** Blocking: unpacks the UI, starts the engine and waits up to 30 s for it to answer. */
    @Synchronized
    fun start(context: Context): Result {
        if (ready) return Result.READY
        val app = context.applicationContext
        val webDir = runCatching { WebAssets.extract(app) }.onFailure { Log.e("EngineHost", "UI extract failed", it) }.getOrNull()
            ?: return Result.NO_UI
        Engine.start(app, webDir)
        val until = System.currentTimeMillis() + 30_000
        while (System.currentTimeMillis() < until) {
            if (answers()) {
                ready = true
                KeepAlive.watch(app)
                return Result.READY
            }
            Thread.sleep(200)
        }
        return Result.FAILED
    }

    private fun answers(): Boolean = runCatching {
        (URL(Engine.URL + "settings").openConnection() as HttpURLConnection).run {
            connectTimeout = 1000; readTimeout = 2000
            try { responseCode == 200 } finally { disconnect() }
        }
    }.getOrDefault(false)
}
