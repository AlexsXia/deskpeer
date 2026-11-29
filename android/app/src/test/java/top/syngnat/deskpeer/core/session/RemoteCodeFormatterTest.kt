package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Test

class RemoteCodeFormatterTest {
    @Test fun normalizesSpacesDashesAndLetters() {
        assertEquals("123456789", RemoteCodeFormatter.normalize("12a3 456-7890"))
    }

    @Test fun formatsInThreeGroups() {
        assertEquals("123-456-789", RemoteCodeFormatter.format("123456789"))
        assertEquals("123-45", RemoteCodeFormatter.format("12345"))
    }

    @Test fun keepsCaretAfterCompletedGroups() {
        val raw = "123456789"
        assertEquals(1, RemoteCodeFormatter.originalToTransformed(raw, 1))
        assertEquals(4, RemoteCodeFormatter.originalToTransformed(raw, 3))
        assertEquals(8, RemoteCodeFormatter.originalToTransformed(raw, 6))
        assertEquals(11, RemoteCodeFormatter.originalToTransformed(raw, 9))
    }

    @Test fun mapsDisplayCaretBackToDigits() {
        val raw = "123456789"
        assertEquals(3, RemoteCodeFormatter.transformedToOriginal(raw, 4))
        assertEquals(6, RemoteCodeFormatter.transformedToOriginal(raw, 7))
        assertEquals(9, RemoteCodeFormatter.transformedToOriginal(raw, 11))
    }
}
