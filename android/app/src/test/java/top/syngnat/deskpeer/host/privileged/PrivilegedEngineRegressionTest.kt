package top.syngnat.deskpeer.host.privileged

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.webrtc.EncodedImage
import org.webrtc.VideoCodecInfo
import org.webrtc.VideoEncoder
import top.syngnat.deskpeer.host.core.EncodedVideoFrame
import top.syngnat.deskpeer.host.privileged.client.PassthroughVideoEncoderFactory
import top.syngnat.deskpeer.host.privileged.client.PrivilegedHostBackend
import top.syngnat.deskpeer.host.privileged.server.PrivilegedShellRunner
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

class PrivilegedEngineRegressionTest {
    @Test
    fun passthroughFactoryRoutesByCodecAcrossMultiTransceiversAndPreventsPostReleaseCallback() {
        val factory = PassthroughVideoEncoderFactory(
            onBitrateChanged = {},
            onKeyFrameRequested = {},
        )
        val av1Enc = factory.createEncoder(VideoCodecInfo("AV1", emptyMap(), emptyList()))
        val vp9Enc = factory.createEncoder(VideoCodecInfo("VP9", emptyMap(), emptyList()))
        val vp8Enc = factory.createEncoder(VideoCodecInfo("VP8", emptyMap(), emptyList()))
        assertNotNull(av1Enc)
        assertNotNull(vp9Enc)
        assertNotNull(vp8Enc)

        val settings = VideoEncoder.Settings(1, 1080, 1920, 4000, 60, 1, false)
        val av1Count = AtomicInteger(0)
        val vp9Count = AtomicInteger(0)
        val vp8Count = AtomicInteger(0)
        val vp9Released = AtomicBoolean(false)
        val postReleaseInvocation = AtomicBoolean(false)

        av1Enc!!.initEncode(settings, VideoEncoder.Callback { _, _ -> av1Count.incrementAndGet() })
        vp9Enc!!.initEncode(settings, VideoEncoder.Callback { _, _ ->
            if (vp9Released.get()) postReleaseInvocation.set(true)
            vp9Count.incrementAndGet()
        })
        vp8Enc!!.initEncode(settings, VideoEncoder.Callback { _, _ -> vp8Count.incrementAndGet() })

        val vp9Frame = EncodedVideoFrame("vp9", byteArrayOf(1, 2, 3, 4), 1000L, true, 1080, 1920, 0)
        val av1Frame = EncodedVideoFrame("av1", byteArrayOf(5, 6, 7), 2000L, true, 1080, 1920, 0)
        factory.pushEncodedFrame(vp9Frame)
        factory.pushEncodedFrame(av1Frame)

        assertEquals(1, vp9Count.get())
        assertEquals(1, av1Count.get())
        assertEquals(0, vp8Count.get())

        // Stress concurrent pushEncodedFrame() vs release() — callback must NEVER run after release() returns.
        val started = CountDownLatch(1)
        val done = CountDownLatch(1)
        val pusher = Thread {
            started.countDown()
            repeat(500) {
                factory.pushEncodedFrame(vp9Frame)
            }
            done.countDown()
        }
        pusher.start()
        assertTrue(started.await(2, TimeUnit.SECONDS))
        vp9Enc.release()
        vp9Released.set(true)
        assertTrue(done.await(5, TimeUnit.SECONDS))
        assertFalse("callback ran after release()", postReleaseInvocation.get())

        // Stale encoder release must not remove a replacement encoder for the same codec.
        val replacementVp9 = factory.createEncoder(VideoCodecInfo("VP9", emptyMap(), emptyList()))!!
        val replacementCount = AtomicInteger(0)
        replacementVp9.initEncode(settings, VideoEncoder.Callback { img: EncodedImage, _ ->
            assertEquals(1080, img.encodedWidth)
            replacementCount.incrementAndGet()
        })
        vp9Enc.release()
        factory.pushEncodedFrame(vp9Frame)
        assertEquals(1, replacementCount.get())
    }

    @Test
    fun shellRunnerResizeDoesNotWriteSttyToStdinAndCloseClosesSocketStreams() {
        val runner = PrivilegedShellRunner()
        val fakeStdin = ByteArrayOutputStream()
        val outClosed = AtomicBoolean(false)
        val inClosed = AtomicBoolean(false)
        runner.stdin = fakeStdin
        runner.socketOut = object : ByteArrayOutputStream() {
            override fun close() {
                outClosed.set(true)
                super.close()
            }
        }
        runner.socketIn = object : ByteArrayInputStream(ByteArray(0)) {
            override fun close() {
                inClosed.set(true)
                super.close()
            }
        }

        runner.resizeActive(120, 40)
        runner.resizeActive(80, 24)
        assertEquals("resizeActive must never inject stty into live stdin", 0, fakeStdin.size())

        runner.close()
        assertTrue("close() must close retained socketOut", outClosed.get())
        assertTrue("close() must close retained socketIn", inClosed.get())
    }

    @Test
    fun daemonReconfigureSkippedWhenDimensionsCodecFpsBitrateAlreadyMatch() {
        val current = PrivilegedHostBackend.DaemonVideoState(
            codec = "vp9",
            width = 2400,
            height = 1080,
            fps = 30,
            bitrateBps = 4_000_000,
            rotation = 90,
        )
        assertTrue(
            PrivilegedHostBackend.shouldSkipDaemonReconfigure(
                current = current,
                codec = "VP9",
                width = 2400,
                height = 1080,
                fps = 30,
                bitrateBps = 4_000_000,
                rotation = 90,
            ),
        )
        assertFalse(
            PrivilegedHostBackend.shouldSkipDaemonReconfigure(
                current = current,
                codec = "vp9",
                width = 2400,
                height = 1080,
                fps = 30,
                bitrateBps = 4_000_000,
                rotation = 270,
            ),
        )
        assertFalse(
            PrivilegedHostBackend.shouldSkipDaemonReconfigure(
                current = current,
                codec = "vp9",
                width = 1600,
                height = 720,
                fps = 30,
                bitrateBps = 4_000_000,
                rotation = 90,
            ),
        )
        assertFalse(
            PrivilegedHostBackend.shouldSkipDaemonReconfigure(
                current = current,
                codec = "av1",
                width = 2400,
                height = 1080,
                fps = 30,
                bitrateBps = 4_000_000,
                rotation = 90,
            ),
        )
        assertFalse(
            PrivilegedHostBackend.shouldSkipDaemonReconfigure(
                current = null,
                codec = "vp9",
                width = 2400,
                height = 1080,
                fps = 30,
                bitrateBps = 4_000_000,
                rotation = 90,
            ),
        )
    }
}
