package br.com.kinast.stremioturbo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import org.json.JSONObject

/**
 * The download notifications, from the engine's state at each KeepAlive poll: one per kept file
 * being fetched, with its progress, Pause and Cancel. With one file the notification is the file's;
 * with several, each file has its own, grouped under a summary. The summary (id [SUMMARY]) is the
 * one the download job or service holds. Android 14+ lets the user swipe any app's ongoing
 * notification away (only call, media and device-management ones are exempt), so a swiped one is
 * posted again at once (its delete intent) while the download runs. A file that completes gets a
 * short "Downloaded" notice instead.
 */
object DownloadNotifications {
    const val SUMMARY = 1
    private const val CHANNEL = "downloads"
    private const val DONE_CHANNEL = "downloaded"
    private const val GROUP = "downloads"
    private var shown = emptySet<String>() // files with a notification (summary or their own)
    private var failedShown = emptySet<String>() // failed downloads already said (by job)

    /** The latest summary, for a job or service that starts between polls. */
    @Volatile var current: Notification? = null
        private set

    fun update(context: Context, snapshot: JSONObject) = synchronized(this) {
        val files = DownloadNotices.files(snapshot)
        val manager = context.getSystemService(NotificationManager::class.java)
        channels(context, manager)
        val keys = files.map { it.key }.toSet()
        val complete = DownloadNotices.complete(snapshot)
        for (key in shown - keys) {
            manager.cancel(fileId(key))
            if (key in complete) manager.notify(fileId(key), done(context, key, snapshot))
        }
        if (files.isEmpty()) {
            manager.cancel(SUMMARY)
            current = null
        } else {
            val waiting = android.os.Build.VERSION.SDK_INT >= 34 && DownloadJob.waitingForNetwork && metered(context)
            val summary = if (files.size == 1) file(context, files[0], waiting, single = true) else summary(context, files, waiting)
            if (files.size > 1) files.forEach { manager.notify(fileId(it.key), file(context, it, waiting, single = false)) }
            else manager.cancel(fileId(files[0].key))
            manager.notify(SUMMARY, summary)
            current = summary
        }
        shown = keys
        // A failed download is said once (the app shows it until dismissed), also across process
        // restarts: the jobs already said are kept in the app's preferences.
        val prefs = context.getSharedPreferences("download_notices", Context.MODE_PRIVATE)
        if (failedShown.isEmpty()) failedShown = prefs.getStringSet("failed", emptySet()).orEmpty()
        val failed = DownloadNotices.failed(snapshot)
        failed.filter { it.job !in failedShown }.forEach { manager.notify(fileId("failed:${it.job}"), failedNotice(context, it)) }
        val jobs = failed.map { it.job }.toSet()
        if (jobs != failedShown) prefs.edit().putStringSet("failed", jobs).apply()
        failedShown = jobs
    }

    private fun failedNotice(context: Context, f: DownloadNotices.Failed): Notification {
        val reason = when (f.reason) {
            "no_source" -> R.string.download_reason_no_source
            "no_space" -> R.string.download_reason_no_space
            "no_metadata" -> R.string.download_reason_no_metadata
            "interrupted" -> R.string.download_reason_interrupted
            else -> R.string.download_reason_failed
        }
        return Notification.Builder(context, DONE_CHANNEL)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(context.getColor(R.color.accent))
            .setContentTitle(context.getString(R.string.download_failed, f.title))
            .setContentText(context.getString(reason))
            .setContentIntent(open(context))
            .setAutoCancel(true)
            .build()
    }

    /** Before the first poll answers (a job started in a fresh process). */
    fun starting(context: Context): Notification {
        channels(context, context.getSystemService(NotificationManager::class.java))
        return base(context).setContentTitle(context.getString(R.string.downloads_starting)).build()
    }

    private fun file(context: Context, f: DownloadNotices.File, waiting: Boolean, single: Boolean): Notification {
        if (f.phase == "choosing") {
            val builder = base(context)
                .setContentTitle(f.title)
                .setContentText(context.getString(R.string.download_choosing))
                .setProgress(0, 0, true)
            if (f.job != null) {
                val stop = Intent(context, DownloadActions::class.java).setAction(DownloadActions.STOP).putExtra(DownloadActions.JOB, f.job)
                builder.addAction(Notification.Action.Builder(null, context.getString(R.string.download_stop),
                    PendingIntent.getBroadcast(context, ("stop" + f.job).hashCode(), stop, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)).build())
            }
            if (!single) builder.setGroup(GROUP).setSortKey(f.key)
            return builder.build()
        }
        val builder = base(context)
            .setContentTitle(f.title)
            .setContentText(detail(context, f, waiting))
            .setProgress(100, f.percent, f.size == 0L)
            .addAction(Notification.Action.Builder(null, context.getString(R.string.download_pause), action(context, DownloadActions.PAUSE, f)).build())
            .addAction(Notification.Action.Builder(null, context.getString(R.string.download_cancel), action(context, DownloadActions.CANCEL, f)).build())
        if (!single) builder.setGroup(GROUP).setSortKey(f.key) // the same order after a re-post
        return builder.build()
    }

    private fun summary(context: Context, files: List<DownloadNotices.File>, waiting: Boolean): Notification {
        val size = files.sumOf { it.size }
        val done = files.sumOf { it.done }
        val rate = files.sumOf { it.rate }
        val percent = if (size > 0) (done * 100 / size).toInt() else 0
        val text = if (waiting) context.getString(R.string.download_waiting_wifi, percent)
        else context.getString(R.string.download_summary_detail, percent, rate / 1e6)
        val style = Notification.InboxStyle()
        files.forEach { style.addLine("${it.title} · ${it.percent}%") }
        return base(context)
            .setContentTitle(context.getString(R.string.download_summary, files.size))
            .setContentText(text)
            .setStyle(style)
            .setProgress(100, percent, false)
            .setGroup(GROUP)
            .setGroupSummary(true)
            .build()
    }

    private fun detail(context: Context, f: DownloadNotices.File, waiting: Boolean): String = when {
        f.phase == "queued" || f.size == 0L -> context.getString(R.string.download_queued)
        waiting -> context.getString(R.string.download_waiting_wifi, f.percent)
        f.rate < 1 || f.phase == "waiting" || f.phase == "stalled" -> context.getString(R.string.download_peers, f.percent)
        else -> {
            val left = f.minutesLeft
            val time = when {
                left == null -> ""
                left < 60 -> context.getString(R.string.download_minutes_left, left)
                else -> context.getString(R.string.download_hours_left, left / 60, left % 60)
            }
            context.getString(R.string.download_detail, f.percent, f.rate / 1e6, time)
        }
    }

    private fun done(context: Context, key: String, snapshot: JSONObject): Notification {
        val d = snapshot.optJSONObject("state")?.optJSONObject("downloads")?.optJSONObject(key)
        return Notification.Builder(context, DONE_CHANNEL)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(context.getColor(R.color.accent))
            .setContentTitle(context.getString(R.string.download_done))
            .setContentText(d?.let { DownloadNotices.title(it) }.orEmpty())
            .setContentIntent(open(context))
            .setAutoCancel(true)
            .build()
    }

    private fun base(context: Context): Notification.Builder = Notification.Builder(context, CHANNEL)
        .setSmallIcon(R.drawable.ic_notification)
        .setColor(context.getColor(R.color.accent))
        .setContentIntent(open(context))
        .setDeleteIntent(PendingIntent.getBroadcast(context, 0,
            Intent(context, DownloadActions::class.java).setAction(DownloadActions.REPOST), PendingIntent.FLAG_IMMUTABLE))
        .setOngoing(true)
        .setOnlyAlertOnce(true)
        .apply { if (android.os.Build.VERSION.SDK_INT >= 31) setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE) }

    private fun action(context: Context, action: String, f: DownloadNotices.File): PendingIntent {
        val intent = Intent(context, DownloadActions::class.java).setAction(action)
            .putExtra(DownloadActions.INFO_HASH, f.infoHash).putExtra(DownloadActions.FILE_IDX, f.fileIdx)
        return PendingIntent.getBroadcast(context, (action + f.key).hashCode(), intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun open(context: Context): PendingIntent =
        PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)

    private fun fileId(key: String) = 1000 + (key.hashCode() and 0xfffffff)

    private fun channels(context: Context, manager: NotificationManager) {
        manager.createNotificationChannel(NotificationChannel(CHANNEL, context.getString(R.string.downloads_channel), NotificationManager.IMPORTANCE_LOW))
        manager.createNotificationChannel(NotificationChannel(DONE_CHANNEL, context.getString(R.string.downloaded_channel), NotificationManager.IMPORTANCE_DEFAULT))
    }

    /** Mobile data or another metered network: downloads in the background wait for Wi-Fi. */
    fun metered(context: Context): Boolean {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        val caps = cm.getNetworkCapabilities(cm.activeNetwork) ?: return true
        return !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
    }
}
