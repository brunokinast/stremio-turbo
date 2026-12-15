package br.com.kinast.stremioturbo.engine

import android.content.Context
import android.system.Os
import android.util.Log
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * The shared engine, in this process: [start] runs it on its own thread with the environment
 * apps/contract/engine-defaults.json gives every app, its placeholders filled with this app's
 * folders. [URL] is the contract's address and port (EngineContractTest).
 */
object Engine {
    const val URL = "http://127.0.0.1:11470/"
    private var thread: Thread? = null

    /**
     * The app's key (RIVULET_API_KEY): made once, kept in the app's private files, never logged.
     * Every app on the phone can reach 127.0.0.1; the engine answers its API only with this.
     */
    @Volatile var key: String = ""
        private set

    private fun loadKey(context: Context): String {
        val file = File(context.noBackupFilesDir, "api-key")
        file.takeIf { it.exists() }?.readText()?.trim()?.takeIf { it.length >= 32 }?.let { return it }
        val bytes = ByteArray(32).also { SecureRandom().nextBytes(it) }
        val made = bytes.joinToString("") { "%02x".format(it) }
        file.writeText(made)
        return made
    }

    /** A request to the engine's API, with the key. */
    fun connect(path: String): HttpURLConnection =
        (java.net.URL(URL + path).openConnection() as HttpURLConnection).apply { setRequestProperty("X-Turbo-Key", key) }

    /**
     * Whether what answers on the port is this engine: it proves it holds the key (GET /identity:
     * HMAC-SHA256 of a fresh nonce) without the key being sent. Another app on the port can't.
     */
    fun proves(): Boolean = runCatching {
        val nonce = ByteArray(16).also { SecureRandom().nextBytes(it) }.joinToString("") { "%02x".format(it) }
        val conn = java.net.URL(URL + "identity?nonce=$nonce").openConnection() as HttpURLConnection
        conn.connectTimeout = 1000; conn.readTimeout = 2000
        try {
            if (conn.responseCode != 200) return@runCatching false
            val proof = JSONObject(conn.inputStream.bufferedReader().use { it.readText() }).optString("proof")
            proof.isNotEmpty() && proof == proof(key, nonce)
        } finally { conn.disconnect() }
    }.getOrDefault(false)

    /** HMAC-SHA256(key, nonce), hex: the engine's /identity answer. */
    fun proof(key: String, nonce: String): String {
        val mac = Mac.getInstance("HmacSHA256").apply { init(SecretKeySpec(key.toByteArray(), "HmacSHA256")) }
        return mac.doFinal(nonce.toByteArray()).joinToString("") { "%02x".format(it) }
    }

    // Loaded on first use, so the environment can be tested on a JVM.
    private val native by lazy { System.loadLibrary("engine_jni") }

    @JvmStatic private external fun nativeStart(logPath: String, envJson: String): Int
    @JvmStatic private external fun nativeStop(): Int
    @JvmStatic private external fun nativeVersion(): String?

    fun version(): String? { native; return nativeVersion() }

    /**
     * The contract's environment: `env`, then `app` with its placeholders filled from [values]
     * (an entry with a placeholder not given is left out: no {ownerPid} here, the engine lives in
     * this process). No `dev`: a development UI on Android runs against the bundled engine's CORS.
     */
    fun environment(defaults: JSONObject, values: Map<String, String>): JSONObject {
        val env = JSONObject()
        fun add(group: String) {
            val list = defaults.getJSONArray(group)
            for (i in 0 until list.length()) {
                val item = list.getJSONObject(i)
                var value = item.getString("value")
                values.forEach { (k, v) -> value = value.replace("{$k}", v) }
                if ('{' !in value) env.put(item.getString("name"), value)
            }
        }
        add("env")
        add("app")
        return env
    }

    /** Whether the engine runs (its thread ends when it stops: a failed start, an error). */
    val alive: Boolean get() = thread?.isAlive == true

    /** Starts the engine once per process, serving the UI unpacked at [webuiDir] if any. */
    @Synchronized
    fun start(context: Context, webuiDir: File? = null) {
        if (thread?.isAlive == true) return
        key = loadKey(context)
        val defaults = context.assets.open("engine-defaults.json").bufferedReader().use { JSONObject(it.readText()) }
        val data = File(context.filesDir, "engine").apply { mkdirs() }
        val env = environment(defaults, listOfNotNull("apiKey" to key, "dataDir" to data.path, webuiDir?.let { "webuiDir" to it.path },
            "tmpDir" to tmpDir(context).path, binDir(context)?.let { "binDir" to it.path }).toMap())
        val log = env.getString("RIVULET_LOG_FILE")
        native
        thread = Thread({
            val code = nativeStart(log, env.toString())
            Log.i("Engine", "stopped: $code")
        }, "engine").apply { isDaemon = true; start() }
    }

    /**
     * The engine's work files (HLS segments, archive extraction): not cacheDir, which Android
     * empties under a running cast when storage runs low (measured: every minute at 93% full).
     * Emptied here at each start instead, since the engine is not running yet.
     */
    private fun tmpDir(context: Context): File {
        val tmp = File(context.noBackupFilesDir, "tmp")
        tmp.deleteRecursively()
        return tmp.apply { mkdirs() }
    }

    /**
     * ffmpeg and ffprobe for the engine (casting's TV-friendly copies, Google Cast's HLS, probing):
     * the APK ships them as lib<name>.so, the only files Android lets an app run, unpacked in
     * nativeLibraryDir; the engine runs them by name, so they're linked by name into a folder it gets
     * on PATH. Relinked each start (an update moves nativeLibraryDir). Null when the APK has none.
     */
    private fun binDir(context: Context): File? {
        val lib = File(context.applicationInfo.nativeLibraryDir)
        val bin = File(context.filesDir, "bin").apply { mkdirs() }
        var linked = false
        for (name in listOf("ffmpeg", "ffprobe")) {
            val target = File(lib, "lib$name.so")
            val link = File(bin, name)
            link.delete()
            if (target.exists()) {
                runCatching { Os.symlink(target.path, link.path); linked = true }
                    .onFailure { Log.w("Engine", "can't link $name", it) }
            }
        }
        return if (linked) bin else null
    }

    fun stop() {
        native
        nativeStop()
    }
}
