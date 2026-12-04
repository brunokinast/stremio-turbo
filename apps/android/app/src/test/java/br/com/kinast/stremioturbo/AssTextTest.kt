package br.com.kinast.stremioturbo

import br.com.kinast.stremioturbo.AssText.Run
import org.junit.Assert.assertEquals
import org.junit.Test

class AssTextTest {
    @Test fun plainText() = assertEquals(listOf(Run("Hello")), AssText.parse("Hello"))

    @Test fun italicFromSrt() =
        assertEquals(listOf(Run("ASS line 11", italic = true), Run(" styled")), AssText.parse("{\\i1}ASS line 11{\\i0} styled"))

    @Test fun boldUnderlineAndReset() = assertEquals(
        listOf(Run("a", bold = true, underline = true), Run("b")),
        AssText.parse("{\\b1\\u1}a{\\r}b"))

    @Test fun dropsOtherTags() = assertEquals(listOf(Run("Sign")), AssText.parse("{\\pos(10,20)\\c&H00FF00&\\blur3}Sign"))

    @Test fun lineBreaks() = assertEquals(listOf(Run("one\ntwo three four")), AssText.parse("one\\Ntwo\\nthree\\hfour"))

    @Test fun boldWeightValues() = assertEquals(listOf(Run("w", bold = true)), AssText.parse("{\\b700}w"))
}
