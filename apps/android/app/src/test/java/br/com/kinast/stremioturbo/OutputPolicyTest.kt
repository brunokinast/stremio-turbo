package br.com.kinast.stremioturbo

import br.com.kinast.stremioturbo.OutputPolicy.Output
import br.com.kinast.stremioturbo.OutputPolicy.Track
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** The cases measured in the player lab (research/findings/47-android-player.md). */
class OutputPolicyTest {
    // The S25's hardware decoders: HEVC Main/Main10 and H.264 up to High (no High 10).
    private val s25 = OutputPolicy.Decoders { mime, profile, _, _, _ ->
        when (mime) {
            "video/hevc" -> profile == null || profile == 1 || profile == 2
            "video/avc" -> profile == null || profile in listOf(1, 2, 8)
            else -> false
        }
    }
    private val noHevc = OutputPolicy.Decoders { mime, _, _, _, _ -> mime == "video/avc" } // the emulator

    @Test fun dolbyVision8PlaysOnTheHardwarePath() =
        assertEquals(Output.EMBED, OutputPolicy.decide(Track("hevc", "Main 10", 8, 3840, 2160, 23.976), s25).output)

    @Test fun dolbyVision5NeedsSoftwareDecoding() {
        val d = OutputPolicy.decide(Track("hevc", "Main 10", 5, 3840, 2160, 23.976), s25)
        assertEquals(Output.SOFTWARE, d.output)
        assertEquals("Dolby Vision profile 5", d.reason)
    }

    @Test fun h264High10NeedsSoftwareDecoding() =
        assertEquals(Output.SOFTWARE, OutputPolicy.decide(Track("h264", "High 10", null, 1920, 1080, 24.0), s25).output)

    @Test fun h264HighPlaysOnTheHardwarePath() =
        assertEquals(Output.EMBED, OutputPolicy.decide(Track("h264", "High", null, 1920, 1080, 24.0), s25).output)

    @Test fun hevcWithoutAHardwareDecoderNeedsSoftwareDecoding() =
        assertEquals(Output.SOFTWARE, OutputPolicy.decide(Track("hevc", "Main 10", 8, 3840, 2160, 24.0), noHevc).output)

    @Test fun unknownCodecsNeedSoftwareDecoding() =
        assertEquals(Output.SOFTWARE, OutputPolicy.decide(Track("prores", null, null, 1920, 1080, 24.0), s25).output)

    @Test fun audioOnlyNeedsNoDecision() = assertEquals(Output.EMBED, OutputPolicy.decide(null, s25).output)

    @Test fun readsTheVideoTrackFromMpvsTrackList() {
        val list = """[{"id":1,"type":"video","codec":"hevc","codec-profile":"Main 10","dolby-vision-profile":5,
            "demux-w":3840,"demux-h":2160,"demux-fps":23.976},{"id":1,"type":"audio","codec":"eac3"}]"""
        assertEquals(Track("hevc", "Main 10", 5, 3840, 2160, 23.976, id = 1), OutputPolicy.videoTrack(list))
    }

    @Test fun skipsCoverArt() {
        val list = """[{"id":1,"type":"video","codec":"mjpeg","albumart":true},{"id":1,"type":"audio","codec":"flac"}]"""
        assertNull(OutputPolicy.videoTrack(list))
    }
}
