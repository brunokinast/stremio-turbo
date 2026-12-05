package br.com.kinast.stremioturbo.engine

import android.content.Context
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

    /** Starts the engine once per process, serving the UI unpacked at [webuiDir] if any. */
    @Synchronized
    fun start(context: Context, webuiDir: File? = null) {
        if (thread?.isAlive == true) return
        val defaults = context.assets.open("engine-defaults.json").bufferedReader().use { JSONObject(it.readText()) }
        val data = File(context.filesDir, "engine").apply { mkdirs() }
        val env = environment(defaults, listOfNotNull("dataDir" to data.path, webuiDir?.let { "webuiDir" to it.path }).toMap())
        val log = env.getString("RIVULET_LOG_FILE")
        native
        thread = Thread({
            val code = nativeStart(log, env.toString())
            Log.i("Engine", "stopped: $code")
        }, "engine").apply { isDaemon = true; start() }
    }

    fun stop() {
        native
        nativeStop()
    }
}
