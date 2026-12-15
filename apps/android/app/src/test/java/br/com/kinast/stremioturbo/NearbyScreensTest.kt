package br.com.kinast.stremioturbo

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Which Wi-Fi Direct peers the cast sheet lists as screens. */
class NearbyScreensTest {
    @Test
    fun wifiDisplaySinksAreScreens() {
        assertTrue(NearbyScreens.isScreen("10-0050F204-5", 1)) // primary sink, whatever its category
        assertTrue(NearbyScreens.isScreen(null, 3)) // source or primary sink
        assertFalse(NearbyScreens.isScreen("7-0050F204-1", 0)) // a source only (another phone)
    }

    @Test
    fun withoutWifiDisplayInfoTheDisplayCategoryCounts() {
        assertTrue(NearbyScreens.isScreen("7-0050F204-1", null)) // Displays: a TV
        assertFalse(NearbyScreens.isScreen("10-0050F204-5", null)) // a phone
        assertFalse(NearbyScreens.isScreen(null, null))
        assertFalse(NearbyScreens.isScreen("garbage", null))
    }

    @Test
    fun hotspotInterfacesAreKnownByName() {
        assertTrue(NearbyScreens.isHotspotName("swlan0")) // Samsung
        assertTrue(NearbyScreens.isHotspotName("ap0"))
        assertTrue(NearbyScreens.isHotspotName("softap0"))
        assertFalse(NearbyScreens.isHotspotName("wlan0"))
        assertFalse(NearbyScreens.isHotspotName("p2p0"))
        assertFalse(NearbyScreens.isHotspotName("aware_data0"))
        assertFalse(NearbyScreens.isHotspotName("rmnet_data0"))
    }
}
