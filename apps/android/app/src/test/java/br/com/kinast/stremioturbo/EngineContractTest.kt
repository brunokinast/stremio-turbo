package br.com.kinast.stremioturbo

import br.com.kinast.stremioturbo.engine.Engine
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test
import java.io.File

/** The engine's start against apps/contract/engine-defaults.json. */
class EngineContractTest {
    private val defaults = JSONObject(File("../../contract/engine-defaults.json").readText())

    @Test fun urlIsTheContractsAddressAndPort() {
        val env = Engine.environment(defaults, emptyMap())
        assertEquals("http://${env.getString("BIND_ADDRESS")}:${env.getString("HTTP_PORT")}/", Engine.URL)
    }

    @Test fun placeholdersAreFilledAndUnknownOnesLeftOut() {
        val env = Engine.environment(defaults, mapOf("dataDir" to "/data/engine", "webuiDir" to "/data/web"))
        assertEquals("/data/engine", env.getString("APP_PATH"))
        assertEquals("/data/engine/rivulet.log", env.getString("RIVULET_LOG_FILE"))
        assertEquals("/data/web", env.getString("RIVULET_WEBUI_DIR"))
        assertFalse(env.has("RIVULET_OWNER_PID"))
        assertFalse(env.has("RIVULET_ALLOWED_ORIGINS"))
        assertEquals("0", env.getString("RIVULET_SPEED_LIMITS"))
        assertFalse(env.has("PATH")) // no ffmpeg in this APK
    }

    @Test fun theKeyGoesToTheEngineOnlyWhenGiven() {
        assertEquals("k", Engine.environment(defaults, mapOf("apiKey" to "k")).getString("RIVULET_API_KEY"))
        assertFalse(Engine.environment(defaults, emptyMap()).has("RIVULET_API_KEY"))
    }

    // The same vector as the engine's TestIdentityProofVector: both sides compute the proof alike.
    @Test fun identityProofMatchesTheEngine() {
        assertEquals("bcccae8d683c616b121b42a0cf38ff631160560bf2005e5d62a40c0e044e51e3",
            Engine.proof("0123456789abcdef0123456789abcdef", "abcdefabcdefabcdef"))
    }

    @Test fun bundledFfmpegIsOnPath() {
        val env = Engine.environment(defaults, mapOf("dataDir" to "/d", "binDir" to "/data/bin", "tmpDir" to "/data/no_backup/tmp"))
        assertEquals("/data/bin:/system/bin", env.getString("PATH"))
        assertEquals("/data/no_backup/tmp", env.getString("TMPDIR"))
    }
}
