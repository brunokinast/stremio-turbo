package br.com.kinast.stremioturbo

import android.annotation.SuppressLint
import android.net.Uri
import android.util.Log
import android.webkit.WebView
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebMessageCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import org.json.JSONArray
import org.json.JSONObject

/**
 * The bridge the UI expects at globalThis.chrome.webview (apps/contract/bridge.md), over
 * androidx.webkit's WebMessageListener: a document-start script defines chrome.webview on the
 * allowed origins only, and messages go both ways as JSON strings. Runs on the main thread.
 */
class Bridge(private val webView: WebView, origins: Set<String>, private val host: Host) {
    interface Host {
        /** The add-on subtitle to draw on a second screen (null: none). */
        fun screenSubtitles(url: String?)
        val version: String
        val streamingServerUrl: String
        fun appReady()
        fun setFullscreen(fullscreen: Boolean)
        fun quit()
        fun openCastPicker()
        /** "Back to this phone": the video leaves the second screen, which stays connected. */
        fun releaseExternalDisplay()
        fun findNearbyScreens()
        fun observe(name: String)
        fun set(name: String, value: Any?)
        fun command(args: List<String>)
    }

    private var reply: JavaScriptReplyProxy? = null

    init {
        check(WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER) &&
            WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) { "this WebView is too old for the bridge" }
        WebViewCompat.addWebMessageListener(webView, OBJECT, origins) { _, message, _, isMainFrame, proxy ->
            if (!isMainFrame) return@addWebMessageListener
            reply = proxy
            message.data?.let(::receive)
        }
        @SuppressLint("RequiresFeature")
        WebViewCompat.addDocumentStartJavaScript(webView, SHIM, origins)
    }

    /** Sends a signal to the UI (SIGNAL envelope). Safe from any thread. */
    fun signal(name: String, arg: Any? = null) {
        val args = JSONArray().put(name)
        if (arg != null) args.put(arg)
        post(JSONObject().put("id", 1).put("object", "transport").put("type", 1).put("args", args).toString())
    }

    private fun post(message: String) {
        webView.post {
            val proxy = reply
            if (proxy == null) Log.w("Bridge", "no page to send to yet")
            else runCatching { proxy.postMessage(message) }.onFailure { Log.w("Bridge", "send failed", it) }
        }
    }

    private fun receive(raw: String) {
        val msg = runCatching { JSONObject(raw) }.getOrNull() ?: run { Log.w("Bridge", "not JSON: $raw"); return }
        when (msg.optInt("type")) {
            INIT -> post(handshake(host.version, host.streamingServerUrl))
            INVOKE -> invoke(msg.optJSONArray("args") ?: return)
        }
    }

    private fun invoke(args: JSONArray) {
        val method = args.optString(0)
        val arg = if (args.length() > 1) args.get(1) else null
        when (method) {
            "app-ready" -> host.appReady()
            "mpv-observe-prop" -> (arg as? String)?.let(host::observe)
            "mpv-set-prop" -> (arg as? JSONArray)?.takeIf { it.length() == 2 }?.let { host.set(it.getString(0), it.get(1)) }
            "mpv-command" -> (arg as? JSONArray)?.let { a -> host.command((0 until a.length()).map { a.get(it).toString() }) }
            "win-set-visibility" -> (arg as? JSONObject)?.let { host.setFullscreen(it.optBoolean("fullscreen")) }
            "quit" -> host.quit()
            "open-cast-picker" -> host.openCastPicker()
            "release-external-display" -> host.releaseExternalDisplay()
            "screen-subtitles" -> host.screenSubtitles((arg as? JSONObject)?.optString("url")?.takeIf { it.startsWith("http") })
            "find-nearby-screens" -> host.findNearbyScreens()
            else -> Log.i("Bridge", "ignored: $method") // optional methods without a capability (discord-*, …)
        }
    }

    companion object {
        const val OBJECT = "stremioTurboBridge"
        private const val INIT = 3
        private const val INVOKE = 6
        /** apps/contract/bridge.schema.json's version this app answers (the conformance page checks it). */
        const val BRIDGE_VERSION = "1"

        /**
         * The INIT answer (ipc.rs get_handshake); capabilities this app lacks are absent.
         */
        fun handshake(version: String, streamingServerUrl: String): String {
            fun prop(name: String, value: String) = JSONArray().put("").put(name).put("").put(value)
            val properties = JSONArray().put(JSONArray())
                .put(prop("shellVersion", version))
                .put(prop("bridgeVersion", BRIDGE_VERSION))
                .put(prop("streamingServerUrl", streamingServerUrl))
                .put(prop("fullscreenPlayer", "true"))
                .put(prop("softwareDolbyVision5", "true")) // OutputPolicy: mpv has no hardware path for it
                .put(prop("externalDisplay", "true")) // ExternalDisplay: HDMI or mirroring takes the video
                .put(prop("nearbyScreens", "true")) // find-nearby-screens: Wi-Fi Direct (NearbyScreens)
                .put(prop("mirrorScreen", "true")) // open-cast-picker: the system's Smart View / cast settings
                .put(prop("backgroundDownloads", "true")) // KeepAlive: DownloadJob (14+) or the service, on Wi-Fi
            val transport = JSONObject().put("properties", properties).put("signals", JSONArray())
                .put("methods", JSONArray().put(JSONArray().put("onEvent").put("")))
            return JSONObject().put("id", 0).put("object", "transport").put("type", 3)
                .put("data", JSONObject().put("transport", transport)).toString()
        }

        /** An origin ("scheme://host:port") for the listener's allow-list. */
        fun origin(url: String): String = Uri.parse(url).let { u ->
            "${u.scheme}://${u.host}" + if (u.port != -1) ":${u.port}" else ""
        }

        private val SHIM = """
            (() => {
              const port = window.$OBJECT;
              if (!port || (window.chrome && window.chrome.webview)) return;
              const listeners = new Set();
              port.onmessage = (event) => {
                const message = new MessageEvent('message', { data: event.data });
                listeners.forEach((listener) => {
                  try { listener(message); } catch (e) { console.error('bridge listener', e); }
                });
              };
              window.chrome = window.chrome || {};
              window.chrome.webview = {
                postMessage: (m) => port.postMessage(typeof m === 'string' ? m : JSON.stringify(m)),
                addEventListener: (type, listener) => { if (type === 'message') listeners.add(listener); },
                removeEventListener: (type, listener) => { if (type === 'message') listeners.delete(listener); },
              };
              // As the Windows app: stremio-video sends a file to the server's transcoder (HLS,
              // H.264 1080p) whenever the WebView's own <video> can't play it, unless window.qt
              // exists. mpv plays every format, so the original goes to mpv.
              window.qt = { webChannelTransport: { send: window.chrome.webview.postMessage } };
              listeners.add((event) => { const t = window.qt.webChannelTransport; if (t.onmessage) t.onmessage(event); });
            })();
        """.trimIndent()
    }
}
