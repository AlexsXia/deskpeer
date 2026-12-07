package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.webrtc.RendererCommon
import top.syngnat.deskpeer.ui.components.NativeZoomGlMath
import top.syngnat.deskpeer.ui.components.ZoomPanGlDrawer

class MobileMediaCrFixTest {
    @Test
    fun outgoingVideoSettingsCodecPreservesAutoPreferenceOverActiveRtpCodec() {
        assertEquals(
            VideoCodec.AUTO,
            resolveOutgoingVideoSettingsCodec(
                codecOverride = null,
                preferredCodec = VideoCodec.AUTO,
            ),
        )
        assertEquals(
            VideoCodec.VP9,
            resolveOutgoingVideoSettingsCodec(
                codecOverride = null,
                preferredCodec = VideoCodec.VP9,
            ),
        )
        assertEquals(
            VideoCodec.AV1,
            resolveOutgoingVideoSettingsCodec(
                codecOverride = VideoCodec.AV1,
                preferredCodec = VideoCodec.AUTO,
            ),
        )
    }

    @Test
    fun autoVideoStatusTrustsHostSelectedVp9WithoutForcingAv1OrWarning() {
        val decision = resolveAutoVideoStatusDecision(
            reported = VideoCodec.VP9,
            negotiated = listOf(VideoCodec.AV1, VideoCodec.VP9, VideoCodec.VP8),
        )
        assertNotNull(decision)
        assertEquals(VideoCodec.VP9, decision!!.activateCodec)
        assertTrue(decision.preserveAutoPreference)
        assertFalse(decision.emitFallbackWarning)
        assertNull(decision.sendCodecOverride)
        assertNull(resolveAutoVideoStatusDecision(VideoCodec.AUTO, listOf(VideoCodec.AV1, VideoCodec.VP9)))
    }

    @Test
    fun zeroPlayoutDelayFieldTrialEnabled() {
        assertEquals("WebRTC-ZeroPlayoutDelay/Enabled/", WEBRTC_ZERO_PLAYOUT_DELAY_FIELD_TRIAL)
    }

    @Test
    fun displayRefreshRatePolicyPicksBestMatchingModeKeepingResolution() {
        val modes = listOf(
            DisplayModeSpec(modeId = 1, physicalWidth = 1080, physicalHeight = 2400, refreshRate = 60f),
            DisplayModeSpec(modeId = 2, physicalWidth = 1080, physicalHeight = 2400, refreshRate = 90f),
            DisplayModeSpec(modeId = 3, physicalWidth = 1080, physicalHeight = 2400, refreshRate = 120f),
            DisplayModeSpec(modeId = 4, physicalWidth = 720, physicalHeight = 1600, refreshRate = 144f),
        )
        val current = modes[0]

        assertEquals(1, DisplayRefreshRatePolicy.selectBestMode(modes, current, 60)?.modeId)
        assertEquals(2, DisplayRefreshRatePolicy.selectBestMode(modes, current, 90)?.modeId)
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(modes, current, 120)?.modeId)

        // 90fps on a 60/120Hz panel selects 120Hz.
        val panel60and120 = listOf(modes[0], modes[2])
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(panel60and120, current, 90)?.modeId)

        // 120fps on a 60/90Hz panel selects highest available (90Hz).
        val panel60and90 = listOf(modes[0], modes[1])
        assertEquals(2, DisplayRefreshRatePolicy.selectBestMode(panel60and90, current, 120)?.modeId)
    }

    @Test
    fun pointerMoveDeduplicatorSkipsStationarySameRemotePixelMoves() {
        val dedup = PointerMoveDeduplicator()
        assertTrue(dedup.shouldSend(0.5, 0.5, 1920, 1080))
        // Sub-pixel jitter that rounds to the exact same remote pixel (960, 540) is dropped.
        assertFalse(dedup.shouldSend(0.5001, 0.5001, 1920, 1080))
        // Moving by >= 1 remote pixel passes through.
        assertTrue(dedup.shouldSend(0.501, 0.5, 1920, 1080))
        // Resolution change invalidates previous pixel match.
        assertTrue(dedup.shouldSend(0.501, 0.5, 2560, 1440))
        // Explicit reset allows resending the same coordinate.
        dedup.reset()
        assertTrue(dedup.shouldSend(0.501, 0.5, 2560, 1440))
    }

    @Test
    fun nativeZoomGlMathComputesIdentityAt1xAndFullResolutionUvCropAt2x() {
        val unzoomed = NativeZoomGlMath.computeViewportCrop(
            surfaceWidth = 1080,
            surfaceHeight = 2000,
            frameWidth = 1920,
            frameHeight = 1080,
            zoomScale = 1.0f,
            panXPx = 0f,
            panYPx = 0f,
        )
        assertNotNull(unzoomed)
        assertTrue(unzoomed!!.isIdentityUv)
        assertEquals(0, unzoomed.viewportX)
        assertEquals(1080, unzoomed.viewportWidth)
        assertEquals(608, unzoomed.viewportHeight)
        assertEquals(696, unzoomed.viewportY)

        val zoomed = NativeZoomGlMath.computeViewportCrop(
            surfaceWidth = 1080,
            surfaceHeight = 2000,
            frameWidth = 1920,
            frameHeight = 1080,
            zoomScale = 2.0f,
            panXPx = 0f,
            panYPx = 0f,
        )
        assertNotNull(zoomed)
        assertFalse(zoomed!!.isIdentityUv)
        assertEquals(0, zoomed.viewportX)
        assertEquals(1080, zoomed.viewportWidth)
        assertEquals(1215, zoomed.viewportHeight)
        assertEquals(0.25f, zoomed.u0, 0.001f)
        assertEquals(0.75f, zoomed.u1, 0.001f)
        assertEquals(0.0f, zoomed.vBottom, 0.001f)
        assertEquals(1.0f, zoomed.vTop, 0.001f)
    }

    @Test
    fun zoomPanGlDrawerAppliesUvCropToDelegateMatrixWhenZoomed() {
        var capturedMatrix: FloatArray? = null
        var capturedVpW = 0
        var capturedVpH = 0
        val fakeDelegate = object : RendererCommon.GlDrawer {
            override fun drawOes(
                oesTextureId: Int,
                texMatrix: FloatArray,
                frameWidth: Int,
                frameHeight: Int,
                viewportX: Int,
                viewportY: Int,
                viewportWidth: Int,
                viewportHeight: Int,
            ) {
                capturedMatrix = texMatrix.copyOf()
                capturedVpW = viewportWidth
                capturedVpH = viewportHeight
            }

            override fun drawRgb(
                textureId: Int,
                texMatrix: FloatArray,
                frameWidth: Int,
                frameHeight: Int,
                viewportX: Int,
                viewportY: Int,
                viewportWidth: Int,
                viewportHeight: Int,
            ) = Unit

            override fun drawYuv(
                yuvTextures: IntArray,
                texMatrix: FloatArray,
                frameWidth: Int,
                frameHeight: Int,
                viewportX: Int,
                viewportY: Int,
                viewportWidth: Int,
                viewportHeight: Int,
            ) = Unit

            override fun release() = Unit
        }

        val identity = floatArrayOf(
            1f, 0f, 0f, 0f,
            0f, 1f, 0f, 0f,
            0f, 0f, 1f, 0f,
            0f, 0f, 0f, 1f,
        )
        val drawer = ZoomPanGlDrawer(delegate = fakeDelegate, useAspectFitViewport = true)
        drawer.setViewportTransform(zoom = 1.0f, panX = 0f, panY = 0f)
        drawer.drawOes(1, identity, 1920, 1080, 0, 0, 1080, 2000)
        assertEquals(1f, capturedMatrix!![0], 0.0001f)
        assertEquals(0f, capturedMatrix!![12], 0.0001f)
        assertEquals(1080, capturedVpW)
        assertEquals(608, capturedVpH)

        drawer.setViewportTransform(zoom = 2.0f, panX = 0f, panY = 0f)
        drawer.drawOes(1, identity, 1920, 1080, 0, 0, 1080, 2000)
        assertEquals(0.5f, capturedMatrix!![0], 0.001f)
        assertEquals(0.25f, capturedMatrix!![12], 0.001f)
        assertEquals(1080, capturedVpW)
        assertEquals(1215, capturedVpH)
    }

    @Test
    fun splitDeckSlowTwoFingerSwipeAccumulatesAndInvertsHorizontalScroll() {
        var accumX = 0f
        var accumY = 0f
        val stepPx = 24f // 8dp at 3x density
        var emittedY = 0
        var emittedX = 0
        // Simulate 6 slow 120Hz frames of 5px each downward (total 30px >= 24px -> 1 wheel step)
        repeat(6) {
            accumY += 5f
            val res = TouchGestureMath.naturalWheelSteps(accumX, accumY, stepPx, deltaPerStep = 60)
            accumX = res.remainderX
            accumY = res.remainderY
            emittedY += res.deltaY
            emittedX += res.deltaX
        }
        assertEquals(60, emittedY)
        assertEquals(0, emittedX)

        // Swiping left (negative X) should emit positive horizontal wheel delta (scroll right)
        accumX = -30f
        accumY = 0f
        val hStep = TouchGestureMath.naturalWheelSteps(accumX, accumY, stepPx, deltaPerStep = 60)
        assertEquals(60, hStep.deltaX)
    }
}
