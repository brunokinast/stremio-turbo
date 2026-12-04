package br.com.kinast.stremioturbo

import android.content.pm.ActivityInfo
import br.com.kinast.stremioturbo.VideoLayout.Box
import br.com.kinast.stremioturbo.VideoLayout.Margins
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** The S25 in landscape: 2340×1080, a 103 px camera cutout on one short edge. */
class VideoLayoutTest {
    private val camera = 103.0 / 2340 // the UI's symmetric margin with "use the camera area" off
    private val clear = Margins(left = camera, right = camera)

    @Test fun sixteenNineNeverReachesTheCamera() {
        val full = VideoLayout.box(3840, 2160, 2340, 1080, true, 0.0, Margins())
        assertEquals(Box(210, 0, 1920, 1080), full)
        assertEquals(full, VideoLayout.box(3840, 2160, 2340, 1080, true, 0.0, clear))
    }

    @Test fun scopeFilmStopsBeforeTheCameraWhenAsked() {
        // 2.39:1 (3840×1606): the whole width, or the width between the camera margins.
        assertEquals(Box(0, 50, 2340, 979), VideoLayout.box(3840, 1606, 2340, 1080, true, 0.0, Margins()))
        assertEquals(Box(103, 93, 2134, 893), VideoLayout.box(3840, 1606, 2340, 1080, true, 0.0, clear))
    }

    @Test fun fillCropsAndStretchFills() {
        assertEquals(Box(-121, 0, 2582, 1080), VideoLayout.box(3840, 1606, 2340, 1080, true, 1.0, Margins()))
        assertEquals(Box(0, 0, 2340, 1080), VideoLayout.box(3840, 2160, 2340, 1080, false, 0.0, Margins()))
    }

    @Test fun nothingToLayOutWithoutSizes() {
        assertNull(VideoLayout.box(0, 0, 2340, 1080, true, 0.0, Margins()))
        assertNull(VideoLayout.box(3840, 2160, 0, 0, true, 0.0, Margins()))
    }

    @Test fun landscapeUnlessThePictureIsTall() {
        assertEquals(ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED, VideoLayout.orientation(false, 3840, 2160))
        assertEquals(ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE, VideoLayout.orientation(true, 3840, 2160))
        assertEquals(ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE, VideoLayout.orientation(true, 0, 0))
        assertEquals(ActivityInfo.SCREEN_ORIENTATION_SENSOR_PORTRAIT, VideoLayout.orientation(true, 1080, 1920))
    }

    @Test fun subtitlesStayOnScreenWhenCropped() {
        // 16:9 cropped to fill 2340×1080: the picture overflows top and bottom; subtitles use the screen part.
        val box = VideoLayout.box(3840, 2160, 2340, 1080, true, 1.0, Margins())!!
        assertEquals(Box(0, -118, 2340, 1316), box)
        assertEquals(Box(0, 0, 2340, 1080), VideoLayout.visible(box, 2340, 1080))
        val fit = Box(210, 0, 1920, 1080)
        assertEquals(fit, VideoLayout.visible(fit, 2340, 1080))
    }

    @Test fun areaIsTheScreenMinusTheMargins() {
        assertEquals(Box(103, 0, 2134, 1080), VideoLayout.area(2340, 1080, clear))
        assertEquals(Box(0, 0, 2340, 1080), VideoLayout.area(2340, 1080, Margins(left = 0.6, right = 0.6)))
    }
}
