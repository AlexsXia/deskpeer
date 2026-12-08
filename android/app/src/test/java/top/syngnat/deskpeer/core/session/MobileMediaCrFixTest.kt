package top.syngnat.deskpeer.core.session

import androidx.compose.ui.geometry.Offset
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.webrtc.RendererCommon
import top.syngnat.deskpeer.ui.components.FrameCacheBackend
import top.syngnat.deskpeer.ui.components.NativeZoomGlMath
import top.syngnat.deskpeer.ui.components.SessionViewportState
import top.syngnat.deskpeer.ui.components.TransformState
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
        assertEquals(
            "WebRTC-ZeroPlayoutDelay/min_pacing:0ms,max_decode_queue_size:4/",
            WEBRTC_ZERO_PLAYOUT_DELAY_FIELD_TRIAL,
        )
    }

    @Test
    fun eglBaseAlwaysInitializedForVideoSessionsRegardlessOfDecoderMode() {
        assertTrue(shouldInitializeEglBaseForSession(videoFree = false, mode = DecoderMode.HARDWARE))
        assertTrue(shouldInitializeEglBaseForSession(videoFree = false, mode = DecoderMode.AUTO))
        assertTrue(shouldInitializeEglBaseForSession(videoFree = false, mode = DecoderMode.SOFTWARE))
        assertFalse(shouldInitializeEglBaseForSession(videoFree = true, mode = DecoderMode.SOFTWARE))
        assertFalse(shouldInitializeEglBaseForSession(videoFree = true, mode = DecoderMode.AUTO))
    }

    @Test
    fun scaledVideoWidthRoundsDownToEvenWithMinimumTwo() {
        // 1366 * 720 / 768 = 1280.625 -> round = 1281 -> even = 1280
        assertEquals(1280, computeScaledVideoWidth(1366, 768, 720))
        assertEquals(1920, computeScaledVideoWidth(1920, 1080, 1080))
        assertEquals(2560, computeScaledVideoWidth(3840, 2160, 1440))
        assertEquals(3840, computeScaledVideoWidth(3840, 2160, 2160))
        assertTrue(ResolutionPreset.entries.containsAll(listOf(ResolutionPreset.P720, ResolutionPreset.P1080, ResolutionPreset.P1440, ResolutionPreset.P2160, ResolutionPreset.NATIVE)))
        assertEquals(2, computeScaledVideoWidth(1, 1000, 10))
        assertEquals(2, computeScaledVideoWidth(0, 1080, 720))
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

        // 120Hz is an exact integer multiple of 30/60/120fps so 120Hz phones stay at 120Hz.
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(modes, current, 30)?.modeId)
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(modes, current, 60)?.modeId)
        assertEquals(2, DisplayRefreshRatePolicy.selectBestMode(modes, current, 90)?.modeId)
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(modes, current, 120)?.modeId)

        // 90fps on a 60/120Hz panel has no integer multiple; falls back to highest >= target (120Hz).
        val panel60and120 = listOf(modes[0], modes[2])
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(panel60and120, current, 90)?.modeId)
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(panel60and120, current, 60)?.modeId)

        // 60fps on a 60/90Hz panel picks 60Hz (exact integer multiple; 90/60=1.5 causes judder).
        // 120fps on a 60/90Hz panel selects highest available (90Hz).
        val panel60and90 = listOf(modes[0], modes[1])
        assertEquals(1, DisplayRefreshRatePolicy.selectBestMode(panel60and90, current, 60)?.modeId)
        assertEquals(2, DisplayRefreshRatePolicy.selectBestMode(panel60and90, current, 90)?.modeId)
        assertEquals(2, DisplayRefreshRatePolicy.selectBestMode(panel60and90, current, 120)?.modeId)

        // 60fps on a 60/120/144Hz panel picks 120Hz (highest integer multiple, avoiding 144/60 judder).
        val panel60_120_144 = listOf(
            modes[0],
            modes[2],
            DisplayModeSpec(modeId = 5, physicalWidth = 1080, physicalHeight = 2400, refreshRate = 144f),
        )
        assertEquals(3, DisplayRefreshRatePolicy.selectBestMode(panel60_120_144, current, 60)?.modeId)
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

    @Test
    fun zoomPanGlDrawerCachesIntoFboAndRedrawsStaticFrameWithAtomicTransform() {
        var oesDraws = 0
        var rgbDraws = 0
        var lastRgbTexId = 0
        var lastRgbMatrix: FloatArray? = null
        var lastRgbVpW = 0
        var lastRgbVpH = 0
        var liveCallbacks = 0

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
                oesDraws++
                // Full-frame capture into FBO uses native frame dimensions at origin (0, 0).
                assertEquals(0, viewportX)
                assertEquals(0, viewportY)
                assertEquals(frameWidth, viewportWidth)
                assertEquals(frameHeight, viewportHeight)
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
            ) {
                rgbDraws++
                lastRgbTexId = textureId
                lastRgbMatrix = texMatrix.copyOf()
                lastRgbVpW = viewportWidth
                lastRgbVpH = viewportHeight
            }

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

        val fakeCache = object : FrameCacheBackend {
            override var hasCachedFrame: Boolean = false
            override var cachedWidth: Int = 0
            override var cachedHeight: Int = 0
            override var cachedTextureId: Int = 0
            var captureCalls = 0
            var released = false

            override fun captureIntoCache(
                frameWidth: Int,
                frameHeight: Int,
                drawFullFrame: () -> Unit,
            ): Boolean {
                captureCalls++
                drawFullFrame()
                cachedWidth = frameWidth
                cachedHeight = frameHeight
                cachedTextureId = 77
                hasCachedFrame = true
                return true
            }

            override fun release() {
                released = true
                hasCachedFrame = false
            }
        }

        val identity = floatArrayOf(
            1f, 0f, 0f, 0f,
            0f, 1f, 0f, 0f,
            0f, 0f, 1f, 0f,
            0f, 0f, 0f, 1f,
        )
        val drawer = ZoomPanGlDrawer(
            delegate = fakeDelegate,
            useAspectFitViewport = true,
            frameCache = fakeCache,
            onLiveFrameDrawn = { liveCallbacks++ },
        )

        // 1. Live OES frame populates offscreen FBO cache and renders cached texture at 1x.
        drawer.drawOes(10, identity, 1920, 1080, 0, 0, 1080, 2000)
        assertEquals(1, oesDraws)
        assertEquals(1, fakeCache.captureCalls)
        assertEquals(1, rgbDraws)
        assertEquals(1, liveCallbacks)
        assertEquals(77, lastRgbTexId)
        assertEquals(1080, lastRgbVpW)
        assertEquals(608, lastRgbVpH)

        // 2. Static desktop pinch-zoom updates atomic TransformState and redraws from cached FBO.
        drawer.setViewportTransform(zoom = 2.0f, panX = 0f, panY = 0f)
        assertEquals(TransformState(2.0f, 0f, 0f), drawer.currentTransform)
        drawer.drawRgb(
            ZoomPanGlDrawer.CACHED_FRAME_REDRAW_TEXTURE_ID,
            identity,
            1920,
            1080,
            0,
            0,
            1080,
            2000,
        )
        assertEquals(1, oesDraws)
        assertEquals(1, fakeCache.captureCalls)
        assertEquals(1, liveCallbacks)
        assertEquals(2, rgbDraws)
        assertEquals(77, lastRgbTexId)
        assertEquals(0.5f, lastRgbMatrix!![0], 0.001f)
        assertEquals(0.25f, lastRgbMatrix!![12], 0.001f)
        assertEquals(1080, lastRgbVpW)
        assertEquals(1215, lastRgbVpH)

        drawer.release()
        assertTrue(fakeCache.released)
    }

    @Test
    fun sessionViewportStateAutoPansZoomedCursorNearEdge() {
        val viewport = SessionViewportState()
        viewport.updateTransform(2.0f, Offset.Zero)
        // Move cursor to far right edge (nx = 0.95) on a 1080x2000 stage showing 1920x1080.
        val nextPan = viewport.autoPanCursorIntoView(
            nx = 0.95f,
            ny = 0.5f,
            stageWidth = 1080f,
            stageHeight = 2000f,
            remoteWidth = 1920,
            remoteHeight = 1080,
            edgeMarginPx = 96f,
        )
        assertTrue("panX should shift negative to reveal right edge", nextPan.x < 0f)
        assertEquals(nextPan, viewport.panOffset)
    }
}
