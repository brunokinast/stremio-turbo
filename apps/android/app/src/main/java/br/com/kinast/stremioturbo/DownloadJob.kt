package br.com.kinast.stremioturbo

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.util.Log
import androidx.annotation.RequiresApi

/**
 * Keeps kept downloads going with the app out of sight (Android 14+): a user-initiated data
 * transfer job, Android's way for a download the user asked for. Unlike a dataSync foreground
 * service it has no 6-hour daily limit (Android 15+), it runs through Doze, and Android restarts it,
 * in a new process if needed, after the network or the process went away. It asks for an unmetered
 * network: on mobile data it stops and the frozen app stops downloading, until Wi-Fi returns.
 *
 * The engine decides what is downloading; KeepAlive schedules this job while the state says
 * `keepAlive: downloads` and finishes it when that ends.
 */
@RequiresApi(34)
class DownloadJob : JobService() {
    override fun onStartJob(params: JobParameters): Boolean {
        running = this to params
        waitingForNetwork = false
        setNotification(params, DownloadNotifications.SUMMARY, DownloadNotifications.current ?: DownloadNotifications.starting(this),
            JOB_END_NOTIFICATION_POLICY_DETACH)
        Thread({
            if (EngineHost.start(this) != EngineHost.Result.READY) Log.w("DownloadJob", "the engine didn't start")
            KeepAlive.refresh()
        }, "download-job").start()
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        running = null
        waitingForNetwork = params.stopReason == JobParameters.STOP_REASON_CONSTRAINT_CONNECTIVITY
        Log.i("DownloadJob", "stopped: ${params.stopReason}")
        KeepAlive.refresh() // the notification says it waits for Wi-Fi
        return params.stopReason != JobParameters.STOP_REASON_USER // stopped in Task Manager: until the app asks again
    }

    companion object {
        private const val ID = 1
        @Volatile private var running: Pair<DownloadJob, JobParameters>? = null

        /** Android stopped the job for the network (mobile data): the downloads wait for Wi-Fi. */
        @Volatile var waitingForNetwork = false
            private set

        /** Schedules the job unless it is already scheduled or running. Android refuses while the app is out of sight. */
        fun ensure(context: Context, remaining: Long) {
            val scheduler = context.getSystemService(JobScheduler::class.java)
            if (scheduler.getPendingJob(ID) != null) return
            val network = NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
                .build()
            val job = JobInfo.Builder(ID, ComponentName(context, DownloadJob::class.java))
                .setUserInitiated(true)
                .setRequiredNetwork(network)
                .setEstimatedNetworkBytes(remaining.coerceAtLeast(1), JobInfo.NETWORK_BYTES_UNKNOWN.toLong())
                .build()
            runCatching { scheduler.schedule(job) }.onFailure { Log.w("DownloadJob", "can't schedule", it) }
        }

        /** Nothing left to download: ends the job (and drops it if it waits for a network). */
        fun finish(context: Context) {
            running?.let { (job, params) -> running = null; job.jobFinished(params, false) }
            val scheduler = context.getSystemService(JobScheduler::class.java)
            if (scheduler.getPendingJob(ID) != null) scheduler.cancel(ID)
        }
    }
}
