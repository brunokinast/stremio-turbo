package br.com.kinast.stremioturbo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.util.Log
import br.com.kinast.stremioturbo.engine.Engine
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * Keeps the app's process, and the engine in it, running while the engine has work with the app
 * out of sight. Android freezes a cached app within seconds (measured on the S25: a cast stopped
 * once the screen locked), so this runs a foreground service while the engine's state says
 * `keepAlive` ("cast": a TV fetches from it, "downloads": files are being fetched). The engine
 * decides; this only follows.
 */
object KeepAlive {
    private const val POLL_MS = 3000L
    @Volatile private var reasons: List<String> = emptyList()

    /** Follows the engine's state from now on (call once the engine answers). */
    fun watch(context: Context) {
        val app = context.applicationContext
        Thread({
            while (true) {
                val now = runCatching { fetch() }.getOrNull()
                if (now != null && now != reasons) {
                    reasons = now
                    apply(app, now)
                }
                Thread.sleep(POLL_MS)
            }
        }, "keep-alive").apply { isDaemon = true; start() }
    }

    fun reasons(): List<String> = reasons

    /** Parses keepAlive from a GET /state snapshot ({bootId, rev, state}; null or missing: none). */
    fun parse(snapshot: JSONObject): List<String> {
        val list = snapshot.optJSONObject("state")?.optJSONArray("keepAlive") ?: return emptyList()
        return (0 until list.length()).map { list.getString(it) }
    }

    private fun fetch(): List<String> =
        (URL(Engine.URL + "state").openConnection() as HttpURLConnection).run {
            connectTimeout = 1000; readTimeout = 3000
            try { parse(JSONObject(inputStream.bufferedReader().use { it.readText() })) } finally { disconnect() }
        }

    private fun apply(context: Context, now: List<String>) {
        val intent = Intent(context, KeepAliveService::class.java)
        if (now.isEmpty()) {
            context.stopService(intent)
            return
        }
        // Allowed while the app is in front, which is where a cast or a download starts; from the
        // background Android refuses, and the next change retries.
        runCatching { context.startForegroundService(intent) }
            .onFailure { Log.w("KeepAlive", "can't start the foreground service", it) }
    }
}

class KeepAliveService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val reasons = KeepAlive.reasons()
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel(CHANNEL, getString(R.string.keep_alive_channel), NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val casting = "cast" in reasons
        val notification = Notification.Builder(this, CHANNEL)
            .setSmallIcon(if (casting) android.R.drawable.ic_media_play else android.R.drawable.stat_sys_download)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(getString(if (casting) R.string.keep_alive_cast else R.string.keep_alive_downloads))
            .setContentIntent(open)
            .setOngoing(true)
            .build()
        var types = 0
        if (casting) types = types or ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
        if ("downloads" in reasons || types == 0) types = types or ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
        startForeground(NOTIFICATION, notification, types)
        return START_NOT_STICKY
    }

    private companion object {
        const val CHANNEL = "engine"
        const val NOTIFICATION = 1
    }
}
