package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class VideoStatsPolicyTest {
    @Test fun doesNotOverwriteLiveFpsWithControlPolicyAfterFirstFrame() {
        val live = SessionUiState(
            videoFrameSeen = true,
            fps = 19,
            frameWidth = 2560,
            frameHeight = 1440,
        )
        val merged = VideoStatsPolicy.mergeVideoStatusMetrics(
            current = live,
            reportedFps = 60,
            reportedWidth = 1920,
            reportedHeight = 1080,
        )
        assertEquals(19, merged.fps)
        assertEquals(2560, merged.frameWidth)
        assertEquals(1440, merged.frameHeight)
    }

    @Test fun allowsZeroFpsStallOrInitialPolicyBeforeFirstFrame() {
        val warming = SessionUiState(
            videoFrameSeen = false,
            fps = null,
            frameWidth = null,
            frameHeight = null,
        )
        val merged = VideoStatsPolicy.mergeVideoStatusMetrics(
            current = warming,
            reportedFps = 60,
            reportedWidth = 2560,
            reportedHeight = 1440,
        )
        assertEquals(60, merged.fps)
        assertEquals(2560, merged.frameWidth)
        assertEquals(1440, merged.frameHeight)

        val stalled = SessionUiState(
            videoFrameSeen = true,
            fps = 0,
            frameWidth = 2560,
            frameHeight = 1440,
        )
        val afterStatus = VideoStatsPolicy.mergeVideoStatusMetrics(
            current = stalled,
            reportedFps = 60,
            reportedWidth = 2560,
            reportedHeight = 1440,
        )
        assertEquals(0, afterStatus.fps)
    }

    @Test fun clampsOperatingRateSensibly() {
        assertEquals(120, VideoStatsPolicy.chooseDecoderOperatingRate(null))
        assertEquals(120, VideoStatsPolicy.chooseDecoderOperatingRate(240))
        assertEquals(90, VideoStatsPolicy.chooseDecoderOperatingRate(90))
        assertEquals(60, VideoStatsPolicy.chooseDecoderOperatingRate(30))
        assertNull(VideoStatsPolicy.shortDecoderLabel("   "))
        assertEquals("c2.qti.av1.decoder", VideoStatsPolicy.shortDecoderLabel("  c2.qti.av1.decoder "))
    }
}
