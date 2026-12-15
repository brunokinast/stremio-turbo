package br.com.kinast.stremioturbo.engine

import android.content.Context
import android.system.Os
import android.util.Log
import org.json.JSONObject
import java.io.File

/**
 * The shared engine, in this process: [start] runs it on its own thread with the environment
 * apps/contract/engine-defaults.json gives every app, its placeholders filled with this app's
 * folders. [URL] is the contract's address and port (EngineContractTest).
 */
object Engine {
    const val URL = "http://127.0.0.1:11470/"
    private var thread: Thread? = null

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
        val defaults = context.assets.open("engine-defaults.json").bufferedReader().use { JSONObject(it.readText()) }
        val data = File(context.filesDir, "engine").apply { mkdirs() }
        val env = environment(defaults, listOfNotNull("dataDir" to data.path, webuiDir?.let { "webuiDir" to it.path },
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
