package br.com.kinast.stremioturbo

import java.io.File
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DownloadNoticesTest {
    // The engine's /state as apps/contract/state-sample.json has it (checked against the engine's
    // types by its TestStateSample, so a renamed field fails there).
    private val snapshot = JSONObject(File("../../contract/state-sample.json").readText())

    @Test
    fun showsKeptFilesBeingFetched() {
        val files = DownloadNotices.files(snapshot).filter { !it.key.startsWith("choose:") }
        assertEquals(listOf("aa:0", "bb:1", "ff:2"), files.map { it.key }) // paused, complete and temporary: none
        val ep = files[1]
        assertEquals("Severance S01E02 · Half Loop", ep.title)
        assertEquals(45, ep.percent)
        assertEquals(1L, ep.minutesLeft) // 550 MB at 18 MB/s: 31 s, rounded up
        assertEquals("fetching", ep.phase)
        assertEquals("film.mkv", files[0].title)
        assertEquals(0, files[0].percent)
        assertNull(files[0].minutesLeft)
        assertEquals("Dune: Part Two", files[2].title)
        assertNull(files[2].minutesLeft) // stalled: no estimate
        assertEquals(550000000L + 60, DownloadNotices.remaining(files))
    }

    @Test
    fun listsCompleteFiles() {
        assertEquals(setOf("dd:0"), DownloadNotices.complete(snapshot))
    }

    @Test
    fun noDownloads() {
        assertEquals(emptyList<DownloadNotices.File>(), DownloadNotices.files(JSONObject("""{"rev":1,"state":{"keepAlive":null}}""")))
        assertEquals(emptySet<String>(), DownloadNotices.complete(JSONObject("{}")))
    }

    // A video choosing its source shows before its file exists; a failed download is said
    // (not a cancelled one).
    @Test
    fun choosingAndFailedVideos() {
        val files = DownloadNotices.files(snapshot)
        assertEquals("choose:tt1|tt1:6:4", files[0].key)
        assertEquals("Peaky Blinders S06E04", files[0].title)
        assertEquals("choosing", files[0].phase)
        assertEquals("d1", files[0].job)
        assertEquals(listOf(DownloadNotices.Failed("d2", "Peaky Blinders S06E05", "no_space")), DownloadNotices.failed(snapshot))
    }
}
