package br.com.kinast.stremioturbo

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

class KeepAliveTest {
    @Test
    fun followsTheEnginesKeepAlive() {
        assertEquals(listOf("downloads", "cast"), KeepAlive.parse(JSONObject("""{"bootId":"b","rev":3,"state":{"downloads":{},"keepAlive":["downloads","cast"]}}""")))
        assertEquals(emptyList<String>(), KeepAlive.parse(JSONObject("""{"rev":1,"state":{"keepAlive":null}}""")))
        assertEquals(emptyList<String>(), KeepAlive.parse(JSONObject("""{"keepAlive":["cast"]}""")))
    }
}
