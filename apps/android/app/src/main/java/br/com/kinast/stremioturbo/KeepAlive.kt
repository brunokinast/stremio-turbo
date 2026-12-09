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
 * once the screen locked), so this follows the engine's state `keepAlive` ("cast": a TV fetches
 * from it, "downloads": kept files are being fetched). The engine decides; this only follows:
 * - a cast runs a mediaPlayback foreground service;
 * - downloads run a user-initiated job on Android 14+ ([DownloadJob]), before that a dataSync
 *   foreground service; either only on an unmetered network (Wi-Fi), as the owner chose;
 * - each poll updates the download notifications ([DownloadNotifications]).
 */
object KeepAlive {
    private const val POLL_MS = 3000L
    private val wake = Object()
    @Volatile private var watching = false
    @Volatile private var reasons: List<String> = emptyList()
    private var service: Pair<Boolean, Boolean>? = null // (cast, downloads) the service was started for

    /** Called on the poll thread when the engine first reports work (the app asks for the notification permission). */
    @Volatile var onWork: (() -> Unit)? = null

    /** Follows the engine's state from now on (once per process; call once the engine answers). */
    fun watch(context: Context) {
        val app = context.applicationContext
        synchronized(this) {
            if (watching) return
            watching = true
        }
        Thread({
            while (true) {
                runCatching { fetch() }.getOrNull()?.let { apply(app, it) }
                synchronized(wake) { wake.wait(POLL_MS) }
            }
        }, "keep-alive").apply { isDaemon = true; start() }
    }

    /** Polls now (after a notification's button or a job's start or stop). */
    fun refresh() = synchronized(wake) { wake.notifyAll() }

    fun reasons(): List<String> = reasons

    /** Parses keepAlive from a GET /state snapshot ({bootId, rev, state}; null or missing: none). */
    fun parse(snapshot: JSONObject): List<String> {
        val list = snapshot.optJSONObject("state")?.optJSONArray("keepAlive") ?: return emptyList()
        return (0 until list.length()).map { list.getString(it) }
    }

    private fun fetch(): JSONObject =
        (URL(Engine.URL + "state").openConnection() as HttpURLConnection).run {
            connectTimeout = 1000; readTimeout = 3000
            try { JSONObject(inputStream.bufferedReader().use { it.readText() }) } finally { disconnect() }
        }

    private fun apply(context: Context, snapshot: JSONObject) {
        val now = parse(snapshot)
        if (now.isNotEmpty() && reasons.isEmpty()) onWork?.invoke()
        reasons = now
        runCatching { DownloadNotifications.update(context, snapshot) }.onFailure { Log.w("KeepAlive", "notifications", it) }
        val downloads = "downloads" in now
        if (Build.VERSION.SDK_INT >= 34) {
            if (downloads) DownloadJob.ensure(context, DownloadNotices.remaining(DownloadNotices.files(snapshot)))
            else DownloadJob.finish(context)
        }
        val cast = "cast" in now
        val serviceDownloads = downloads && Build.VERSION.SDK_INT < 34 && !DownloadNotifications.metered(context)
        val want = if (cast || serviceDownloads) cast to serviceDownloads else null
        if (want == service) return
        service = want
        val intent = Intent(context, KeepAliveService::class.java)
        if (want == null) {
            context.stopService(intent)
            return
        }
        // Allowed while the app is in front, which is where a cast or a download starts; from the
        // background Android refuses, and the next change retries.
        runCatching { context.startForegroundService(intent) }
            .onFailure { service = null; Log.w("KeepAlive", "can't start the foreground service", it) }
    }
}

class KeepAliveService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val reasons = KeepAlive.reasons()
        val casting = "cast" in reasons
        var types = 0
        if (casting) types = types or ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
        if (!casting || ("downloads" in reasons && Build.VERSION.SDK_INT < 34)) types = types or ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
        if (casting) {
            val manager = getSystemService(NotificationManager::class.java)
            manager.createNotificationChannel(NotificationChannel(CHANNEL, getString(R.string.keep_alive_channel), NotificationManager.IMPORTANCE_LOW))
            val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
            val notification = Notification.Builder(this, CHANNEL)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(getColor(R.color.accent))
                .setContentTitle(getString(R.string.app_name))
                .setContentText(getString(R.string.keep_alive_cast))
                .setContentIntent(open)
                .setOngoing(true)
                .apply { if (Build.VERSION.SDK_INT >= 31) setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE) }
                .build()
            startForeground(CAST_NOTIFICATION, notification, types)
        } else {
            startForeground(DownloadNotifications.SUMMARY, DownloadNotifications.current ?: DownloadNotifications.starting(this), types)
        }
        return START_NOT_STICKY
    }

    private companion object {
        const val CHANNEL = "engine"
        const val CAST_NOTIFICATION = 2
    }
}
