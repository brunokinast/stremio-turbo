package br.com.kinast.stremioturbo

import org.json.JSONObject

/**
 * What the download notifications show, read from the engine's state (`GET /state`): one entry per
 * episode choosing its source and per kept file still being fetched (`downloading` or `queued`),
 * and the downloads that failed. Paused and complete files have none.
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
        val phase: String, // the engine's phase: fetching, waiting, stalled, queued...; "choosing": no file yet
        val job: String? = null, // a download choosing its source: the job Cancel stops
    ) {
        /** Whole percent, 0 while the size is unknown. */
        val percent: Int get() = if (size > 0) (done * 100 / size).toInt().coerceIn(0, 100) else 0

        /** Minutes left at the current rate, rounded up; null when it isn't moving. */
        val minutesLeft: Long? get() = if (rate >= 1 && size > done) Math.ceil((size - done) / rate / 60).toLong() else null
    }

    /**
     * The files to show, in the order of their keys (stable between polls): the episodes choosing
     * their source (the engine's `episodes`; no file yet), then the kept files being fetched.
     */
    fun files(snapshot: JSONObject): List<File> {
        val state = snapshot.optJSONObject("state") ?: return emptyList()
        val choosing = state.optJSONObject("episodes")?.let { episodes ->
            episodes.keys().asSequence().sorted().mapNotNull { key ->
                val e = episodes.getJSONObject(key)
                if (e.optString("state") != "choosing") return@mapNotNull null
                File("choose:$key", "", -1, episodeTitle(e), 0, 0, 0.0, "choosing", e.optString("job").ifEmpty { null })
            }.toList()
        }.orEmpty()
        val downloads = state.optJSONObject("downloads") ?: return choosing
        return choosing + downloads.keys().asSequence().sorted().mapNotNull { key ->
            val d = downloads.getJSONObject(key)
            val st = d.optString("state")
            if (d.optString("kind") != "kept" || (st != "downloading" && st != "queued")) return@mapNotNull null
            File(key, d.optString("infoHash"), d.optInt("fileIdx"), title(d), d.optLong("size"),
                d.optLong("bytesCompleted"), d.optDouble("rate", 0.0), d.optString("phase"))
        }.toList()
    }

    /** A download that failed: its title, the engine's reason (no_source, no_space...) and its job. */
    data class Failed(val job: String, val title: String, val reason: String)

    /** The episodes whose download failed (until dismissed), by job. */
    fun failed(snapshot: JSONObject): List<Failed> {
        val episodes = snapshot.optJSONObject("state")?.optJSONObject("episodes") ?: return emptyList()
        return episodes.keys().asSequence().sorted().mapNotNull { key ->
            val e = episodes.getJSONObject(key)
            val job = e.optString("job")
            if (e.optString("state") != "failed" || job.isEmpty() || e.optString("reason") == "cancelled") return@mapNotNull null
            Failed(job, episodeTitle(e), e.optString("reason"))
        }.toList()
    }

    /** An episode's name for people: "Show S01E02", else its id. */
    fun episodeTitle(e: JSONObject): String {
        val name = e.optString("name")
        val episode = e.optInt("episode")
        if (name.isEmpty()) return e.optString("videoId")
        return if (episode == 0) name else "%s S%02dE%02d".format(name, e.optInt("season"), episode)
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
