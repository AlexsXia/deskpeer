package top.syngnat.deskpeer.core.update

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class UpdateAssetsTest {
    private val assets = listOf(
        "SHA256SUMS",
        "deskpeer-android-0.0.12-universal.apk",
        "deskpeer-android-0.0.12-arm64-v8a.apk",
    )

    @Test
    fun arm64PrefersTheSmallerAbiApk() {
        assertEquals(
            "deskpeer-android-0.0.12-arm64-v8a.apk",
            selectAndroidApkName(assets, "arm64-v8a"),
        )
    }

    @Test
    fun otherAbisUseTheUniversalApk() {
        assertEquals(
            "deskpeer-android-0.0.12-universal.apk",
            selectAndroidApkName(assets, "armeabi-v7a"),
        )
        assertEquals(
            "deskpeer-android-0.0.12-universal.apk",
            selectAndroidApkName(assets, "x86_64"),
        )
    }

    @Test
    fun arm64FallsBackWhenTheAbiApkIsMissing() {
        assertEquals(
            "deskpeer-android-0.0.12-universal.apk",
            selectAndroidApkName(assets.filterNot { it.contains("-arm64-v8a.") }, "arm64-v8a"),
        )
    }

    @Test
    fun noCompatibleApkReturnsNull() {
        assertNull(selectAndroidApkName(listOf("SHA256SUMS"), "arm64-v8a"))
    }

    @Test
    fun compareUpdateVersionsOrdersSemverProperly() {
        assertEquals(0, compareUpdateVersions("0.0.43", "v0.0.43"))
        assertEquals(-1, compareUpdateVersions("0.0.9", "0.0.43"))
        assertEquals(1, compareUpdateVersions("0.1.0", "0.0.99"))
        assertEquals(0, compareUpdateVersions("1.2.0-dev", "1.2.0"))
    }

    @Test
    fun formatReleaseNotesCleansMarkdownAndBlankLines() {
        val raw = """
            ## What's Changed
            - **Android**: Added [update dialog](https://example.com)
            * `iOS`: Fixed crash


            ### Notes
            Plain line
        """.trimIndent()
        val expected = """
            What's Changed
            • Android: Added update dialog
            • iOS: Fixed crash

            Notes
            Plain line
        """.trimIndent()
        assertEquals(expected, formatReleaseNotes(raw))
        assertEquals("", formatReleaseNotes("   \r\n  "))
    }
}
