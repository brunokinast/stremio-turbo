package br.com.kinast.stremioturbo

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DownloadNoticesTest {
    private val snapshot = JSONObject("""{"bootId":"b","rev":7,"state":{"downloads":{
        "bb:1":{"infoHash":"bb","fileIdx":1,"kind":"kept","state":"downloading","phase":"fetching","size":1000000000,"bytesCompleted":450000000,"rate":18000000,
                "meta":{"name":"Severance","season":1,"episode":2,"title":"Half Loop"}},
        "aa:0":{"infoHash":"aa","fileIdx":0,"kind":"kept","state":"queued","phase":"queued","size":0,"bytesCompleted":0,"rate":0,"name":"film.mkv"},
        "cc:0":{"infoHash":"cc","fileIdx":0,"kind":"kept","state":"paused","size":10,"bytesCompleted":5},
        "dd:0":{"infoHash":"dd","fileIdx":0,"kind":"kept","state":"complete","size":10,"bytesCompleted":10},
        "ee:0":{"infoHash":"ee","fileIdx":0,"kind":"temporary","state":"downloading","size":10,"bytesCompleted":1},
        "ff:2":{"infoHash":"ff","fileIdx":2,"kind":"kept","state":"downloading","phase":"stalled","size":100,"bytesCompleted":40,"rate":0,
                "meta":{"name":"Dune: Part Two"}}
    },"keepAlive":["downloads"]}}""")

    @Test
    fun showsKeptFilesBeingFetched() {
        val files = DownloadNotices.files(snapshot)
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
}
