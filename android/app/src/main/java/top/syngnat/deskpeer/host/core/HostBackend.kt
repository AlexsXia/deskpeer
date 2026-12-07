package top.syngnat.deskpeer.host.core

import android.view.Surface
import org.webrtc.EglBase
import org.webrtc.VideoCapturer
import org.webrtc.VideoEncoderFactory
import top.syngnat.deskpeer.core.model.InputEvent

enum class HostMode(val wireValue: String) {
    ROOTLESS("rootless"),
    PRIVILEGED("privileged"),
}

enum class HostBackendPreference {
    AUTO,
    PRIVILEGED_ONLY,
    ROOTLESS_ONLY,
}

enum class PrivilegedTransport {
    NONE,
    SHIZUKU,
    ROOT_SU,
    ADB_DAEMON,
}

data class HostVideoConfig(
    val width: Int,
    val height: Int,
    val fps: Int,
    val maxBitrateKbps: Int,
    val codec: String,
    val rotation: Int = 0,
)

data class HostDisplayInfo(
    val width: Int,
    val height: Int,
    val dpi: Int,
    val rotation: Int,
    val refreshHz: Int,
)

data class EncodedVideoFrame(
    val codec: String,
    val data: ByteArray,
    val ptsUs: Long,
    val isKeyFrame: Boolean,
    val width: Int,
    val height: Int,
    val rotation: Int,
) {
    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is EncodedVideoFrame) return false
        return codec == other.codec &&
            data.contentEquals(other.data) &&
            ptsUs == other.ptsUs &&
            isKeyFrame == other.isKeyFrame &&
            width == other.width &&
            height == other.height &&
            rotation == other.rotation
    }

    override fun hashCode(): Int {
        var result = codec.hashCode()
        result = 31 * result + data.contentHashCode()
        result = 31 * result + ptsUs.hashCode()
        result = 31 * result + isKeyFrame.hashCode()
        result = 31 * result + width
        result = 31 * result + height
        result = 31 * result + rotation
        return result
    }
}

interface HostVideoSink {
    fun onDisplayChanged(info: HostDisplayInfo)
    fun onSurfaceRequested(width: Int, height: Int, dpi: Int): Surface?
    fun onEncodedFrame(frame: EncodedVideoFrame)
    fun onFatalError(reason: String)
}

interface HostShellSession {
    fun writeInput(data: ByteArray)
    fun resize(cols: Int, rows: Int)
    fun close()
}

interface AndroidHostBackend {
    val mode: HostMode
    val transport: PrivilegedTransport
    val capabilities: Set<String>

    fun currentDisplayInfo(): HostDisplayInfo
    fun isReady(): Boolean
    fun videoEncoderFactory(eglContext: EglBase.Context?): VideoEncoderFactory?

    suspend fun startVideo(
        config: HostVideoConfig,
        sink: HostVideoSink,
        eglContext: EglBase.Context?,
    ): VideoCapturer?

    suspend fun reconfigureVideo(config: HostVideoConfig)
    suspend fun stopVideo()
    fun requestKeyFrame()

    fun injectMouse(event: InputEvent, screenW: Int, screenH: Int): Result<Unit>
    fun injectTouch(event: InputEvent, screenW: Int, screenH: Int): Result<Unit>
    fun injectKey(event: InputEvent): Result<Unit>
    fun injectText(text: String): Result<Unit>
    fun performSystemAction(action: String): Result<Unit>

    fun setScreenOff(enabled: Boolean): Result<Boolean>
    fun isScreenOff(): Boolean

    fun startAudio(onPacket: (ByteArray) -> Unit): Boolean
    fun stopAudio()

    fun readClipboard(): String?
    fun writeClipboard(text: String): Boolean

    fun openShell(
        cols: Int,
        rows: Int,
        onOutput: (ByteArray) -> Unit,
        onExit: (Int) -> Unit,
    ): HostShellSession?

    fun close()
}
