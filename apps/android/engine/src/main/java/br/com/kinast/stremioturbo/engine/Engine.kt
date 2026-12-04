package br.com.kinast.stremioturbo.engine

import android.content.Context
import android.util.Log
import org.json.JSONObject
import java.io.File

/**
 * The shared engine, in this process: [start] runs it on its own thread with the environment
 * every app uses (apps/contract/engine-defaults.json) plus this app's private folders.
 */
object Engine {
    const val URL = "http://127.0.0.1:11470/"
    private var thread: Thread? = null

    init {
        System.loadLibrary("engine_jni")
    }

    @JvmStatic private external fun nativeStart(logPath: String, envJson: String): Int
    @JvmStatic private external fun nativeStop(): Int
    @JvmStatic private external fun nativeVersion(): String?

    fun version(): String? = nativeVersion()

    /** The environment: the shared defaults, then this app's paths. */
    fun environment(context: Context): JSONObject {
        val env = JSONObject()
        val defaults = context.assets.open("engine-defaults.json").bufferedReader().use { JSONObject(it.readText()) }
        val list = defaults.getJSONArray("env")
        for (i in 0 until list.length()) {
            val item = list.getJSONObject(i)
            env.put(item.getString("name"), item.getString("value"))
        }
        val data = File(context.filesDir, "engine").apply { mkdirs() }
        env.put("APP_PATH", data.path)
        env.put("RIVULET_LOG_FILE", File(data, "rivulet.log").path)
        return env
    }

    /** Starts the engine once per process; [extra] adds app-specific environment (e.g. RIVULET_WEBUI_DIR). */
    @Synchronized
    fun start(context: Context, extra: Map<String, String> = emptyMap()) {
        if (thread?.isAlive == true) return
        val env = environment(context)
        extra.forEach { (k, v) -> env.put(k, v) }
        val log = env.getString("RIVULET_LOG_FILE")
        thread = Thread({
            val code = nativeStart(log, env.toString())
            Log.i("Engine", "stopped: $code")
        }, "engine").apply { isDaemon = true; start() }
    }

    fun stop() {
        nativeStop()
    }
}
