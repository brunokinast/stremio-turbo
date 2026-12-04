package br.com.kinast.stremioturbo

import android.content.Context
import android.content.res.AssetManager
import java.io.File
import java.io.IOException

/**
 * The UI bundle (ui/build, packed as assets/web by the app's build) on disk, where the engine
 * serves it from (RIVULET_WEBUI_DIR), as the Windows installer's web/ folder. Re-extracted only
 * when its stamp (a hash of every UI file) changed.
 */
object WebAssets {
    /**
     * The folder holding the UI, or null when this APK was built without one. Synchronized: an
     * activity relaunched while the first copy runs (measured on the S25 after an install) calls
     * this again, and two copies sharing web.tmp left the UI without main.js.
     */
    @Synchronized
    fun extract(context: Context): File? {
        val assets = context.assets
        val stamp = try {
            assets.open("web.stamp").bufferedReader().use { it.readText() }
        } catch (_: IOException) {
            return null
        }
        val dir = File(context.filesDir, "web")
        if (File(context.filesDir, "web.stamp").let { it.exists() && it.readText() == stamp } && dir.isDirectory) return dir
        // Copy beside it, then swap: an interrupted copy never looks complete.
        val tmp = File(context.filesDir, "web.tmp").apply { deleteRecursively() }
        copy(assets, "web", tmp)
        dir.deleteRecursively()
        check(tmp.renameTo(dir)) { "could not move the UI into place" }
        File(context.filesDir, "web.stamp").writeText(stamp)
        return dir
    }

    private fun copy(assets: AssetManager, path: String, to: File) {
        val children = assets.list(path).orEmpty()
        if (children.isEmpty()) {
            to.parentFile?.mkdirs()
            assets.open(path).use { input -> to.outputStream().use { input.copyTo(it) } }
            return
        }
        to.mkdirs()
        children.forEach { copy(assets, "$path/$it", File(to, it)) }
    }
}
