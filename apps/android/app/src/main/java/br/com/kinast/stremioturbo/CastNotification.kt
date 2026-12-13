package br.com.kinast.stremioturbo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.Build
import android.util.Log
import br.com.kinast.stremioturbo.engine.Engine
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * The notification while a TV plays (docs/roadmap/casting-cleanup/part-2.md): what plays, on which
 * TV and where, with Pause (or Play) and Stop; a tap opens the app. Two kinds of cast feed it:
 * - the engine's (DLNA, Google Cast, the TV's browser): its state's cast session, each keep-alive poll;
 * - the app's own second screen (Smart View, HDMI): the player plays there, the buttons go to it.
 */
object CastNotification {
    const val ID = 2
    private const val CHANNEL = "engine"

    /** What a second screen shows (the app's own player), set by MainActivity; null: none. */
    data class Screen(val name: String, val title: String, val paused: Boolean, val position: Double)

    @Volatile var screen: Screen? = null
    /** The app's player, for a second screen's buttons ("pause", "play", "stop"). */
    @Volatile var local: ((String) -> Unit)? = null

    /** The engine's live session in a GET /state snapshot, or null. */
    fun session(snapshot: JSONObject?): JSONObject? {
        val s = snapshot?.optJSONObject("state")?.optJSONObject("cast")?.optJSONObject("session") ?: return null
        return s.takeIf { it.optString("status") in setOf("connecting", "playing", "paused", "buffering") }
    }

    fun time(seconds: Double): String {
        val s = seconds.toLong().coerceAtLeast(0)
        return if (s >= 3600) "%d:%02d:%02d".format(s / 3600, s / 60 % 60, s % 60) else "%d:%02d".format(s / 60, s % 60)
    }

    fun build(context: Context, snapshot: JSONObject?): Notification {
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel(CHANNEL, context.getString(R.string.keep_alive_channel), NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE)
        val builder = Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(context.getColor(R.color.accent))
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .apply { if (Build.VERSION.SDK_INT >= 31) setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE) }
        val session = session(snapshot)
        val local = screen
        val (title, name, paused, position, device) = when {
            session != null -> Cast(session.optString("title"), session.optString("name"), session.optString("status") == "paused",
                session.optDouble("position", 0.0), session.optString("deviceId"))
            local != null -> Cast(local.title, local.name, local.paused, local.position, null)
            else -> return builder.setContentTitle(context.getString(R.string.app_name)).setContentText(context.getString(R.string.keep_alive_cast)).build()
        }
        val where = context.getString(if (paused) R.string.cast_paused_on else R.string.cast_playing_on, name)
        return builder
            .setContentTitle(title.ifEmpty { context.getString(R.string.app_name) })
            .setContentText(if (position > 0) "$where · ${time(position)}" else where)
            .addAction(Notification.Action.Builder(null, context.getString(if (paused) R.string.cast_play else R.string.cast_pause),
                action(context, if (paused) CastActions.PLAY else CastActions.PAUSE, device)).build())
            .addAction(Notification.Action.Builder(null, context.getString(R.string.cast_stop), action(context, CastActions.STOP, device)).build())
            .build()
    }

    private data class Cast(val title: String, val name: String, val paused: Boolean, val position: Double, val device: String?)

    private fun action(context: Context, what: String, device: String?) = PendingIntent.getBroadcast(
        context, what.hashCode(),
        Intent(context, CastActions::class.java).setAction(what).apply { if (device != null) putExtra(CastActions.DEVICE, device) },
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
    )

    /** Shows the current cast (each keep-alive poll, and when a second screen changes). */
    fun update(context: Context, snapshot: JSONObject?) {
        if (session(snapshot) == null && screen == null) return
        context.getSystemService(NotificationManager::class.java).notify(ID, build(context, snapshot))
    }
}

/** The casting notification's buttons: to the engine's session, or to the app's own player on a second screen. */
class CastActions : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val what = intent.action ?: return
        val command = when (what) { PLAY -> "play"; PAUSE -> "pause"; STOP -> "stop"; else -> return }
        val device = intent.getStringExtra(DEVICE)
        if (device == null) {
            CastNotification.local?.invoke(command)
            return
        }
        val pending = goAsync()
        Thread({
            try {
                val conn = URL(Engine.URL + "casting/" + java.net.URLEncoder.encode(device, "UTF-8").replace("+", "%20") + "/player/" + command)
                    .openConnection() as HttpURLConnection
                try {
                    conn.connectTimeout = 2000; conn.readTimeout = 15_000
                    conn.requestMethod = "POST"
                    conn.doOutput = true
                    conn.setRequestProperty("Content-Type", "application/json")
                    conn.outputStream.use { it.write("{}".toByteArray()) }
                    if (conn.responseCode !in 200..299) Log.w("CastActions", "$command: ${conn.responseCode}")
                } finally {
                    conn.disconnect()
                }
                KeepAlive.refresh()
            } catch (e: Exception) {
                Log.w("CastActions", "$command failed", e)
            } finally {
                pending.finish()
            }
        }, "cast-action").start()
    }

    companion object {
        const val PLAY = "br.com.kinast.stremioturbo.cast.PLAY"
        const val PAUSE = "br.com.kinast.stremioturbo.cast.PAUSE"
        const val STOP = "br.com.kinast.stremioturbo.cast.STOP"
        const val DEVICE = "device"
    }
}
