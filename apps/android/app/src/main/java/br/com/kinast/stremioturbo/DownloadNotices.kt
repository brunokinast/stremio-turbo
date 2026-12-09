package br.com.kinast.stremioturbo

import org.json.JSONObject

/**
 * What the download notifications show, read from the engine's state (`GET /state`): one entry per
 * kept file still being fetched (`downloading` or `queued`). Paused and complete files have none.
 * Plain data, so it is tested on the JVM; [DownloadNotifications] turns it into notifications.
 */
object DownloadNotices {
    data class File(
        val key: String, // the state's key, "<infoHash>:<fileIdx>"
        val infoHash: String,
        val fileIdx: Int,
        val title: String,
        val size: Long,
        val done: Long,
        val rate: Double, // bytes per second over the last 5 s
        val phase: String, // the engine's phase: fetching, waiting, stalled, queued...
    ) {
        /** Whole percent, 0 while the size is unknown. */
        val percent: Int get() = if (size > 0) (done * 100 / size).toInt().coerceIn(0, 100) else 0

        /** Minutes left at the current rate, rounded up; null when it isn't moving. */
        val minutesLeft: Long? get() = if (rate >= 1 && size > done) Math.ceil((size - done) / rate / 60).toLong() else null
    }

    /** The files to show, in the order of their keys (stable between polls). */
    fun files(snapshot: JSONObject): List<File> {
        val downloads = snapshot.optJSONObject("state")?.optJSONObject("downloads") ?: return emptyList()
        return downloads.keys().asSequence().sorted().mapNotNull { key ->
            val d = downloads.getJSONObject(key)
            val state = d.optString("state")
            if (d.optString("kind") != "kept" || (state != "downloading" && state != "queued")) return@mapNotNull null
            File(key, d.optString("infoHash"), d.optInt("fileIdx"), title(d), d.optLong("size"),
                d.optLong("bytesCompleted"), d.optDouble("rate", 0.0), d.optString("phase"))
        }.toList()
    }

    /** The keys of files the state lists as complete (for the "Downloaded" notice). */
    fun complete(snapshot: JSONObject): Set<String> {
        val downloads = snapshot.optJSONObject("state")?.optJSONObject("downloads") ?: return emptySet()
        return downloads.keys().asSequence().filter { downloads.getJSONObject(it).optString("state") == "complete" }.toSet()
    }

    /** The bytes the shown files still need (the job's network estimate). */
    fun remaining(files: List<File>): Long = files.sumOf { (it.size - it.done).coerceAtLeast(0) }

    /**
     * The file's name for people: "Show S01E02 · Title" for an episode, the show or film's name, else
     * the torrent's file name.
     */
    fun title(d: JSONObject): String {
        val meta = d.optJSONObject("meta")
        val name = meta?.optString("name").orEmpty()
        if (name.isEmpty()) return d.optString("name").ifEmpty { d.optString("infoHash").take(8) }
        val season = meta!!.optInt("season")
        val episode = meta.optInt("episode")
        if (episode == 0) return name
        val title = meta.optString("title")
        val code = "%s S%02dE%02d".format(name, season, episode)
        return if (title.isEmpty()) code else "$code · $title"
    }
}
