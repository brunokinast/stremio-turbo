package br.com.kinast.stremioturbo

import br.com.kinast.stremioturbo.ExternalDisplay.Candidate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ExternalDisplayTest {
    @Test fun noSecondScreenMeansThePhone() {
        assertNull(ExternalDisplay.choose(emptyList()))
        assertNull(ExternalDisplay.choose(listOf(Candidate(0, true))))
    }

    @Test fun theFirstValidSecondScreen() {
        assertEquals(3, ExternalDisplay.choose(listOf(Candidate(0, true), Candidate(2, false), Candidate(3, true), Candidate(4, true))))
    }
}
