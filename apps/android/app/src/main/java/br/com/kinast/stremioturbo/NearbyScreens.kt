package br.com.kinast.stremioturbo

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.net.wifi.p2p.WifiP2pDevice
import android.net.wifi.p2p.WifiP2pManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.Log
import java.net.Inet4Address
import java.net.NetworkInterface

/**
 * Screens that only take mirroring (Miracast sinks: many TVs, sticks, projectors), found over
 * Wi-Fi Direct (docs/roadmap/casting.md, method 5). Apps can't connect to them (only the system
 * holds CONFIGURE_WIFI_DISPLAY), so they are listed in the cast sheet and a tap opens the system
 * picker. Searches for [SEARCH_MS] and reports each change through [report].
 */
class NearbyScreens(private val activity: Activity, private val report: (List<Screen>, Boolean, Boolean) -> Unit) {
    data class Screen(val name: String, val address: String)

    private val manager = activity.getSystemService(WifiP2pManager::class.java)
    private val main = Handler(Looper.getMainLooper())
    private var channel: WifiP2pManager.Channel? = null
    private var receiver: BroadcastReceiver? = null
    private val stopLater = Runnable { stop() }

    /** Starts a search, asking for the permission first if needed. */
    fun find() {
        val missing = permission()
        if (missing != null && activity.checkSelfPermission(missing) != PackageManager.PERMISSION_GRANTED) {
            activity.requestPermissions(arrayOf(missing), REQUEST)
            return
        }
        search()
    }

    /** From the activity's onRequestPermissionsResult. */
    fun onPermission(requestCode: Int, granted: Boolean) {
        if (requestCode != REQUEST) return
        if (granted) search() else report(emptyList(), false, true)
    }

    @SuppressLint("MissingPermission") // checked in find()
    private fun search() {
        // With the phone's hotspot on, Samsung answers a Wi-Fi Direct search with "Turn off Mobile
        // Hotspot?" every time the sheet opens (trip-13); the TVs on the network are still found.
        if (manager == null || hotspotOn()) {
            report(emptyList(), false, false)
            return
        }
        stop()
        lastScreens = emptyList()
        val ch = manager.initialize(activity, Looper.getMainLooper(), null) ?: run {
            report(emptyList(), false, false)
            return
        }
        channel = ch
        val r = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                manager.requestPeers(ch) { peers ->
                    val screens = peers.deviceList.filter(::isScreen).map { Screen(it.deviceName ?: "Screen", it.deviceAddress) }
                    lastScreens = screens.distinctBy { it.address }
                    report(lastScreens, channel != null, false)
                }
            }
        }
        receiver = r
        val filter = IntentFilter(WifiP2pManager.WIFI_P2P_PEERS_CHANGED_ACTION)
        if (Build.VERSION.SDK_INT >= 33) activity.registerReceiver(r, filter, Context.RECEIVER_NOT_EXPORTED) else activity.registerReceiver(r, filter)
        report(emptyList(), true, false)
        manager.discoverPeers(ch, object : WifiP2pManager.ActionListener {
            override fun onSuccess() = Unit
            override fun onFailure(reason: Int) {
                Log.i("NearbyScreens", "Wi-Fi Direct search failed: $reason")
                stop()
            }
        })
        main.postDelayed(stopLater, SEARCH_MS)
    }

    /** Ends the search (and says so). */
    fun stop() {
        main.removeCallbacks(stopLater)
        val ch = channel ?: return
        receiver?.let { runCatching { activity.unregisterReceiver(it) } }
        receiver = null
        manager?.stopPeerDiscovery(ch, null)
        ch.close()
        channel = null
        report(lastScreens, false, false) // the list stays; only the search ends
    }

    private var lastScreens: List<Screen> = emptyList()

    private fun permission(): String? = if (Build.VERSION.SDK_INT >= 33) Manifest.permission.NEARBY_WIFI_DEVICES else Manifest.permission.ACCESS_FINE_LOCATION

    private fun isScreen(device: WifiP2pDevice): Boolean {
        val wfdType = if (Build.VERSION.SDK_INT >= 30) device.wfdInfo?.takeIf { it.isEnabled }?.deviceType else null
        return isScreen(device.primaryDeviceType, wfdType)
    }

    companion object {
        /** A hotspot interface (Samsung swlan0, AOSP ap0/softap0) is up with an address. */
        fun hotspotOn(): Boolean = runCatching {
            NetworkInterface.getNetworkInterfaces()?.toList().orEmpty().any { nif ->
                isHotspotName(nif.name) && nif.isUp && nif.inetAddresses.toList().any { it is Inet4Address }
            }
        }.getOrDefault(false)

        fun isHotspotName(name: String): Boolean = HOTSPOT.any { name.startsWith(it) }

        private val HOTSPOT = listOf("swlan", "ap", "softap")

        const val SEARCH_MS = 20_000L
        const val REQUEST = 7301

        /**
         * A Wi-Fi Direct peer is a screen if its Wi-Fi Display info says it can be a sink
         * (WifiP2pWfdInfo: 1 primary sink, 2 secondary sink, 3 source or primary sink), or, without
         * that info, if its primary device type is category 7, "Displays" ("7-0050F204-1").
         */
        fun isScreen(primaryDeviceType: String?, wfdDeviceType: Int?): Boolean {
            if (wfdDeviceType != null) return wfdDeviceType in 1..3
            return primaryDeviceType?.substringBefore('-')?.toIntOrNull() == 7
        }
    }
}
