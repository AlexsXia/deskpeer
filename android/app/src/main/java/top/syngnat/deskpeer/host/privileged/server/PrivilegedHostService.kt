package top.syngnat.deskpeer.host.privileged.server

import android.content.Context
import android.os.ParcelFileDescriptor
import android.os.Process
import android.view.Surface
import androidx.annotation.Keep
import top.syngnat.deskpeer.host.privileged.IPrivilegedHostService
import kotlin.system.exitProcess

/**
 * Shizuku `UserService` running as UID 2000 (`shell`) or UID 0 (`root`).
 * Accepts a zero-copy Parcelable `Surface` directly from the DeskPeer app over
 * Binder and mirrors the display through `DisplayCompat`, with full privileged
 * input, physical screen-off, clipboard, audio, and shell support.
 */
@Keep
class PrivilegedHostService : IPrivilegedHostService.Stub {
    private val displayCompat: DisplayCompat
    private val clipboard: PrivilegedClipboard
    private val inputInjector: PrivilegedInputInjector
    private val audioCapturer: PrivilegedAudioCapturer
    @Volatile private var shellRunner: PrivilegedShellRunner? = null

    @Keep
    constructor() : super() {
        displayCompat = DisplayCompat(null)
        clipboard = PrivilegedClipboard()
        inputInjector = PrivilegedInputInjector(clipboard, displayCompat)
        audioCapturer = PrivilegedAudioCapturer()
    }

    @Keep
    constructor(context: Context) : super() {
        displayCompat = DisplayCompat(context)
        clipboard = PrivilegedClipboard()
        inputInjector = PrivilegedInputInjector(clipboard, displayCompat)
        audioCapturer = PrivilegedAudioCapturer()
    }

    override fun ping(): String = "pong:${Process.myUid()}"

    override fun getUid(): Int = Process.myUid()

    override fun getCapabilitiesJson(): String =
        """["mobile_nav","privileged_input","screen_off","multi_touch","audio","clipboard","files","shell"]"""

    override fun getDisplayInfo(): IntArray {
        val info = displayCompat.queryDisplayInfo()
        return intArrayOf(info.width, info.height, info.dpi, info.rotation, info.refreshHz)
    }

    override fun startDisplay(surface: Surface?, width: Int, height: Int, dpi: Int): Boolean {
        if (surface == null) return false
        return displayCompat.start(surface, width, height, dpi)
    }

    override fun resizeDisplay(width: Int, height: Int, dpi: Int): Boolean =
        displayCompat.resize(width, height, dpi)

    override fun stopDisplay() {
        displayCompat.stop()
    }

    override fun injectTouch(
        action: Int,
        pointerCount: Int,
        ids: IntArray?,
        xs: FloatArray?,
        ys: FloatArray?,
        pressures: FloatArray?,
    ): Boolean {
        if (ids == null || xs == null || ys == null || pressures == null) return false
        return inputInjector.injectTouchRaw(action, pointerCount, ids, xs, ys, pressures)
    }

    override fun injectKey(action: Int, keyCode: Int, metaState: Int): Boolean =
        inputInjector.injectKey(action, keyCode, metaState)

    override fun injectText(text: String?): Boolean {
        if (text.isNullOrEmpty()) return true
        return inputInjector.injectText(text)
    }

    override fun performSystemAction(action: String?): Boolean {
        if (action.isNullOrBlank()) return false
        return inputInjector.performSystemAction(action)
    }

    override fun setDisplayPowerMode(screenOff: Boolean): Boolean =
        displayCompat.setDisplayPowerMode(screenOff)

    override fun isScreenOff(): Boolean = displayCompat.isScreenOff()

    override fun getClipboard(): String? = clipboard.getText()

    override fun setClipboard(text: String?): Boolean =
        clipboard.setText(text.orEmpty())

    override fun openAudioStream(): ParcelFileDescriptor? = audioCapturer.openStreamPipe()

    override fun stopAudioStream() {
        audioCapturer.stop()
    }

    override fun openShellStream(cols: Int, rows: Int): ParcelFileDescriptor? {
        shellRunner?.close()
        val runner = PrivilegedShellRunner()
        shellRunner = runner
        return runner.openBidirectionalSocket(cols, rows)
    }

    override fun resizeShell(cols: Int, rows: Int) {
        shellRunner?.resizeActive(cols, rows)
    }

    override fun destroy() {
        runCatching { shellRunner?.close() }
        shellRunner = null
        runCatching { audioCapturer.stop() }
        runCatching { inputInjector.close() }
        runCatching { displayCompat.release() }
        exitProcess(0)
    }
}
