package br.com.kinast.stremioturbo

import android.app.NotificationManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import br.com.kinast.stremioturbo.engine.Engine
import java.net.HttpURLConnection
import java.net.URL

/**
 * A download notification's buttons: Pause stops the download and keeps the file (resumed from the
 * app), Cancel removes the download and its file. Starts the engine first if Android had killed the
 * process. REPOST answers a swiped-away notification by posting it again.
 */
class DownloadActions : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext
        val action = intent.action ?: return
        val ih = intent.getStringExtra(INFO_HASH)
        val idx = intent.getIntExtra(FILE_IDX, -1)
        val pending = goAsync()
        Thread({
            try {
                val job = intent.getStringExtra(JOB)
                if (action == STOP && job != null && EngineHost.start(app) == EngineHost.Result.READY) {
                    call("DELETE", "jobs/$job", null) // a download choosing its source stops
                } else if (EngineHost.start(app) == EngineHost.Result.READY && ih != null && idx >= 0) {
                    val path = "downloads/$ih/$idx"
                    when (action) {
                        PAUSE -> call("PATCH", path, """{"paused":true}""")
                        CANCEL -> call("DELETE", path, null)
                    }
                }
                KeepAlive.refresh()
            } catch (e: Exception) {
                Log.w("DownloadActions", "$action failed", e)
            } finally {
                pending.finish()
            }
        }, "download-action").start()
        if (action != REPOST && action != STOP) app.getSystemService(NotificationManager::class.java).cancel(1000 + ("$ih:$idx".hashCode() and 0xfffffff))
    }

    private fun call(method: String, path: String, body: String?) {
        val conn = URL(Engine.URL + path).openConnection() as HttpURLConnection // Android's takes PATCH
        try {
            conn.connectTimeout = 2000; conn.readTimeout = 10_000
            conn.requestMethod = method
            if (body != null) {
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", "application/json")
                conn.outputStream.use { it.write(body.toByteArray()) }
            }
            val code = conn.responseCode
            if (code !in 200..299) Log.w("DownloadActions", "$method $path: $code")
        } finally {
            conn.disconnect()
        }
    }

    companion object {
        const val PAUSE = "br.com.kinast.stremioturbo.download.PAUSE"
        const val CANCEL = "br.com.kinast.stremioturbo.download.CANCEL"
        const val STOP = "br.com.kinast.stremioturbo.download.STOP"
        const val JOB = "job"
        const val REPOST = "br.com.kinast.stremioturbo.download.REPOST"
        const val INFO_HASH = "infoHash"
        const val FILE_IDX = "fileIdx"
    }
}
