package br.com.kinast.stremioturbo

/** Development runs: the UI from a dev server (the webui-url extra, debug builds only). */
object DevUrl {
    /** A UI on this device: http(s) on localhost or 127.0.0.1 (adb reverse); never another host. */
    fun isLocal(url: String): Boolean = runCatching {
        val u = java.net.URI(url)
        (u.scheme == "http" || u.scheme == "https") && (u.host == "localhost" || u.host == "127.0.0.1")
    }.getOrDefault(false)
}
