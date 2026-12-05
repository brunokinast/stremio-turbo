package br.com.kinast.stremioturbo

import br.com.kinast.stremioturbo.PlayerProps.Command
import br.com.kinast.stremioturbo.PlayerProps.Format
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** The player against the bridge's schema (apps/contract/bridge.schema.json), as the Windows app's contract.rs. */
class PlayerPropsTest {
    private val schema = JSONObject(File("../../contract/bridge.schema.json").readText())

    @Test fun acceptsEveryRequiredMpvPropertyWithItsType() {
        val props = schema.getJSONObject("mpv").getJSONObject("properties")
        for (name in props.keys()) {
            val p = props.getJSONObject(name)
            if (!p.optBoolean("required")) continue
            val expected = when (p.getString("type")) {
                "bool" -> Format.FLAG
                "int" -> Format.INT64
                "double" -> Format.DOUBLE
                else -> Format.STRING // string, json
            }
            assertEquals("mpv property $name", expected, PlayerProps.formats[name])
        }
    }

    @Test fun acceptsOnlyTheSchemasMpvProperties() {
        val props = schema.getJSONObject("mpv").getJSONObject("properties")
        for (name in PlayerProps.formats.keys) assertTrue("mpv property $name isn't in the schema", props.has(name))
    }

    @Test fun jsonPropertiesAreTheSchemasJsonOnes() {
        val props = schema.getJSONObject("mpv").getJSONObject("properties")
        val json = props.keys().asSequence().filter { props.getJSONObject(it).getString("type") == "json" }.toSet()
        assertEquals(json, PlayerProps.json)
    }

    @Test fun acceptsTheSchemasCommands() {
        assertEquals(Command.Stop, PlayerProps.parseCommand(listOf("stop")))
        assertEquals(Command.Load("http://x/1", null), PlayerProps.parseCommand(listOf("loadfile", "http://x/1")))
        assertEquals(Command.Load("http://x/1", 4.0), PlayerProps.parseCommand(listOf("loadfile", "http://x/1", "replace", "start=+4")))
        assertEquals(Command.Load("http://x/1", 12.5), PlayerProps.parseCommand(listOf("loadfile", "http://x/1", "replace", "-1", "start=+12.5")))
    }

    @Test fun refusesAnythingElse() {
        listOf(listOf("quit"), listOf("run", "sh"), listOf("loadfile", "u", "replace", "start=+-1"),
            listOf("loadfile", "u", "append", "start=+1"), listOf("loadfile", "u", "replace", "start=+NaN"),
            listOf("sub-remove", "3"), listOf("sub-add", "u", "auto", "t", "l"))
            .forEach { assertNull("$it", PlayerProps.parseCommand(it)) }
    }

    @Test fun valuesBecomeMpvStrings() {
        assertEquals("yes", PlayerProps.mpvValue(true))
        assertEquals("no", PlayerProps.mpvValue(false))
        assertEquals("2", PlayerProps.mpvValue(2))
        assertEquals("1.5", PlayerProps.mpvValue(1.5))
        assertEquals("100", PlayerProps.mpvValue(100.0))
        assertEquals("0.1", PlayerProps.mpvValue(0.1))
        assertEquals("0.0000001", PlayerProps.mpvValue(1e-7))
        assertEquals("#FF00FF00", PlayerProps.mpvValue("#FF00FF00"))
    }

    @Test fun endReasonsAsWindowsNamesThem() =
        assertEquals(listOf("eof", "other", "stop", "quit", "error", "redirect"), (0..5).map(PlayerProps::endReason))

    @Test fun handshakeCarriesTheRequiredInitProperties() {
        val h = JSONObject(Bridge.handshake("1.2.3", "http://127.0.0.1:11470/"))
        assertEquals(3, h.getInt("type"))
        val props = h.getJSONObject("data").getJSONObject("transport").getJSONArray("properties")
        val named = (0 until props.length()).map { props.getJSONArray(it) }.filter { it.length() == 4 }
            .associate { it.getString(1) to it.getString(3) }
        val required = schema.getJSONObject("initProperties").let { p -> p.keys().asSequence().filter { p.getJSONObject(it).optBoolean("required") } }
        required.forEach { assertTrue("INIT has $it", it in named) }
        assertEquals("1.2.3", named["shellVersion"])
        assertTrue(named.keys.all { schema.getJSONObject("initProperties").has(it) })
        assertTrue(JSONArray(props.getJSONArray(0).toString()).length() == 0)
    }
}
