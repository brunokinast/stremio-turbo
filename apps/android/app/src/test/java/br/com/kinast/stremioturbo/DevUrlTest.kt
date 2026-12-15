package br.com.kinast.stremioturbo

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DevUrlTest {
    @Test
    fun onlyThisDevice() {
        assertTrue(DevUrl.isLocal("http://127.0.0.1:8080/"))
        assertTrue(DevUrl.isLocal("http://localhost:8080/#/"))
        assertFalse(DevUrl.isLocal("https://evil.example/"))
        assertFalse(DevUrl.isLocal("http://127.0.0.1.evil.example/"))
        assertFalse(DevUrl.isLocal("file:///sdcard/x.html"))
        assertFalse(DevUrl.isLocal("javascript:alert(1)"))
    }
}
