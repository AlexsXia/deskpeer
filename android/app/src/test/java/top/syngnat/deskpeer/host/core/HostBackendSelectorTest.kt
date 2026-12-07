package top.syngnat.deskpeer.host.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Test
import org.webrtc.EglBase
import org.webrtc.VideoCapturer
import org.webrtc.VideoEncoderFactory
import top.syngnat.deskpeer.core.model.InputEvent

class HostBackendSelectorTest {
    private class FakeBackend(
        override val mode: HostMode,
        override val transport: PrivilegedTransport,
        private val ready: Boolean,
    ) : AndroidHostBackend {
        var closed = false
        override val capabilities: Set<String> = emptySet()
        override fun currentDisplayInfo(): HostDisplayInfo = HostDisplayInfo(1080, 2400, 420, 0, 60)
        override fun isReady(): Boolean = ready
        override fun videoEncoderFactory(eglContext: EglBase.Context?): VideoEncoderFactory? = null
        override suspend fun startVideo(config: HostVideoConfig, sink: HostVideoSink, eglContext: EglBase.Context?): VideoCapturer? = null
        override suspend fun reconfigureVideo(config: HostVideoConfig) = Unit
        override suspend fun stopVideo() = Unit
        override fun requestKeyFrame() = Unit
        override fun injectMouse(event: InputEvent, screenW: Int, screenH: Int): Result<Unit> = Result.success(Unit)
        override fun injectTouch(event: InputEvent, screenW: Int, screenH: Int): Result<Unit> = Result.success(Unit)
        override fun injectKey(event: InputEvent): Result<Unit> = Result.success(Unit)
        override fun injectText(text: String): Result<Unit> = Result.success(Unit)
        override fun performSystemAction(action: String): Result<Unit> = Result.success(Unit)
        override fun setScreenOff(enabled: Boolean): Result<Boolean> = Result.failure(UnsupportedOperationException())
        override fun isScreenOff(): Boolean = false
        override fun startAudio(onPacket: (ByteArray) -> Unit): Boolean = false
        override fun stopAudio() = Unit
        override fun readClipboard(): String? = null
        override fun writeClipboard(text: String): Boolean = false
        override fun openShell(cols: Int, rows: Int, onOutput: (ByteArray) -> Unit, onExit: (Int) -> Unit): HostShellSession? = null
        override fun close() { closed = true }
    }

    @Test fun autoPrefersReadyPrivilegedAndFallsBackToRootlessWhenUnready() {
        val rootless = FakeBackend(HostMode.ROOTLESS, PrivilegedTransport.NONE, ready = true)
        val privilegedReady = FakeBackend(HostMode.PRIVILEGED, PrivilegedTransport.SHIZUKU, ready = true)
        val selectorReady = HostBackendSelector(
            rootlessBackendFactory = { rootless },
            privilegedBackendFactory = { privilegedReady },
        )
        val selected = selectorReady.select(HostBackendPreference.AUTO)
        assertSame(privilegedReady, selected.backend)
        assertEquals(HostMode.PRIVILEGED, selected.mode)
        assertEquals(PrivilegedTransport.SHIZUKU, selected.transport)
        assertNull(selected.fallbackReason)

        val privilegedUnready = FakeBackend(HostMode.PRIVILEGED, PrivilegedTransport.ROOT_SU, ready = false)
        val selectorFallback = HostBackendSelector(
            rootlessBackendFactory = { rootless },
            privilegedBackendFactory = { privilegedUnready },
        )
        val fallback = selectorFallback.select(HostBackendPreference.AUTO)
        assertSame(rootless, fallback.backend)
        assertEquals(HostMode.ROOTLESS, fallback.mode)
        assertEquals(PrivilegedTransport.NONE, fallback.transport)
        assertEquals("privileged_not_ready", fallback.fallbackReason)
        assertFalse("selector must never close coordinator-owned singleton backend", privilegedUnready.closed)
    }

    @Test fun privilegedOnlyFailsCleanlyWhenUnavailableAndRootlessOnlyNeverUsesPrivileged() {
        val rootless = FakeBackend(HostMode.ROOTLESS, PrivilegedTransport.NONE, ready = true)
        val privilegedUnready = FakeBackend(HostMode.PRIVILEGED, PrivilegedTransport.ADB_DAEMON, ready = false)
        val selector = HostBackendSelector(
            rootlessBackendFactory = { rootless },
            privilegedBackendFactory = { privilegedUnready },
        )

        val privOnly = selector.select(HostBackendPreference.PRIVILEGED_ONLY)
        assertNull(privOnly.backend)
        assertNull(privOnly.mode)
        assertEquals("privileged_backend_unavailable", privOnly.fallbackReason)
        assertFalse("selector must never close coordinator-owned singleton backend", privilegedUnready.closed)

        val privilegedReady = FakeBackend(HostMode.PRIVILEGED, PrivilegedTransport.SHIZUKU, ready = true)
        val selectorWithReady = HostBackendSelector(
            rootlessBackendFactory = { rootless },
            privilegedBackendFactory = { privilegedReady },
        )
        val rootlessOnly = selectorWithReady.select(HostBackendPreference.ROOTLESS_ONLY)
        assertSame(rootless, rootlessOnly.backend)
        assertEquals(HostMode.ROOTLESS, rootlessOnly.mode)
        assertEquals(PrivilegedTransport.NONE, rootlessOnly.transport)
    }
}
