package top.syngnat.deskpeer.host.privileged.client

import android.content.ComponentName
import android.content.Context
import android.content.ServiceConnection
import android.content.pm.PackageManager
import android.os.IBinder
import android.os.ParcelFileDescriptor
import android.view.Surface
import org.webrtc.CapturerObserver
import org.webrtc.SurfaceTextureHelper
import org.webrtc.VideoCapturer
import rikka.shizuku.Shizuku
import top.syngnat.deskpeer.BuildConfig
import top.syngnat.deskpeer.host.core.HostDisplayInfo
import top.syngnat.deskpeer.host.core.HostShellSession
import top.syngnat.deskpeer.host.privileged.IPrivilegedHostService
import top.syngnat.deskpeer.host.privileged.server.PrivilegedHostService
import java.io.DataInputStream
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Shizuku client bridge: checks binder/permission status, binds the privileged
 * `PrivilegedHostService` UserService, and exposes a zero-copy
 * `SurfaceTextureHelper`-backed `VideoCapturer` that passes a Parcelable
 * `Surface` straight over Binder to UID 2000/0 `DisplayCompat`.
 */
class ShizukuBridge(private val context: Context) {
    private val appContext = context.applicationContext
    private val lock = Any()
    @Volatile private var service: IPrivilegedHostService? = null
    @Volatile private var boundArgs: Shizuku.UserServiceArgs? = null
    @Volatile private var bindLatch: CountDownLatch? = null
    @Volatile private var audioReaderThread: Thread? = null
    private val audioActive = AtomicBoolean(false)

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, binder: IBinder?) {
            synchronized(lock) {
                service = if (binder != null && binder.pingBinder()) {
                    IPrivilegedHostService.Stub.asInterface(binder)
                } else {
                    null
                }
                bindLatch?.countDown()
            }
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            synchronized(lock) {
                service = null
            }
        }
    }

    fun isBinderAvailable(): Boolean = runCatching {
        Shizuku.pingBinder() && !Shizuku.isPreV11()
    }.getOrDefault(false)

    fun hasPermission(): Boolean = runCatching {
        isBinderAvailable() && Shizuku.checkSelfPermission() == PackageManager.PERMISSION_GRANTED
    }.getOrDefault(false)

    fun requestPermission(requestCode: Int = DEFAULT_PERMISSION_REQUEST_CODE): Boolean = runCatching {
        if (!isBinderAvailable()) return false
        Shizuku.requestPermission(requestCode)
        true
    }.getOrDefault(false)

    fun isReady(): Boolean = hasPermission()

    fun isBound(): Boolean = service?.let { runCatching { it.asBinder().pingBinder() }.getOrDefault(false) } == true

    fun ensureBound(timeoutMs: Long = 3_000L): IPrivilegedHostService? {
        if (!hasPermission()) return null
        service?.let { existing ->
            if (runCatching { existing.asBinder().pingBinder() }.getOrDefault(false)) {
                return existing
            }
        }
        val latch: CountDownLatch
        val args: Shizuku.UserServiceArgs
        synchronized(lock) {
            service?.let { existing ->
                if (runCatching { existing.asBinder().pingBinder() }.getOrDefault(false)) {
                    return existing
                }
            }
            latch = CountDownLatch(1)
            bindLatch = latch
            args = Shizuku.UserServiceArgs(ComponentName(appContext, PrivilegedHostService::class.java))
                .daemon(false)
                .processNameSuffix("priv_host")
                .debuggable(BuildConfig.DEBUG)
                .version(BuildConfig.VERSION_CODE)
            boundArgs = args
        }
        val ok = runCatching {
            Shizuku.bindUserService(args, connection)
            true
        }.getOrDefault(false)
        if (!ok) return null
        runCatching { latch.await(timeoutMs, TimeUnit.MILLISECONDS) }
        return service
    }

    fun queryDisplayInfo(): HostDisplayInfo? {
        val svc = ensureBound() ?: return null
        val arr = runCatching { svc.getDisplayInfo() }.getOrNull() ?: return null
        if (arr.size < 5) return null
        return HostDisplayInfo(
            width = arr[0],
            height = arr[1],
            dpi = arr[2],
            rotation = arr[3],
            refreshHz = arr[4],
        )
    }

    fun createSurfaceVideoCapturer(dpi: Int): VideoCapturer? {
        val svc = ensureBound() ?: return null
        return ShizukuSurfaceVideoCapturer(svc, dpi)
    }

    fun injectTouch(action: Int, count: Int, ids: IntArray, xs: FloatArray, ys: FloatArray, pressures: FloatArray): Boolean {
        val svc = ensureBound() ?: return false
        return runCatching { svc.injectTouch(action, count, ids, xs, ys, pressures) }.getOrDefault(false)
    }

    fun injectKey(action: Int, keyCode: Int, metaState: Int): Boolean {
        val svc = ensureBound() ?: return false
        return runCatching { svc.injectKey(action, keyCode, metaState) }.getOrDefault(false)
    }

    fun injectText(text: String): Boolean {
        val svc = ensureBound() ?: return false
        return runCatching { svc.injectText(text) }.getOrDefault(false)
    }

    fun performSystemAction(action: String): Boolean {
        val svc = ensureBound() ?: return false
        return runCatching { svc.performSystemAction(action) }.getOrDefault(false)
    }

    fun setScreenOff(enabled: Boolean): Boolean {
        val svc = ensureBound() ?: return false
        return runCatching { svc.setDisplayPowerMode(enabled) }.getOrDefault(false)
    }

    fun isScreenOff(): Boolean {
        val svc = service ?: return false
        return runCatching { svc.isScreenOff() }.getOrDefault(false)
    }

    fun readClipboard(): String? {
        val svc = ensureBound() ?: return null
        return runCatching { svc.getClipboard() }.getOrNull()
    }

    fun writeClipboard(text: String): Boolean {
        val svc = ensureBound() ?: return false
        return runCatching { svc.setClipboard(text) }.getOrDefault(false)
    }

    fun startAudio(onPacket: (ByteArray) -> Unit): Boolean {
        stopAudio()
        val svc = ensureBound() ?: return false
        val pfd = runCatching { svc.openAudioStream() }.getOrNull() ?: return false
        audioActive.set(true)
        val thread = Thread({
            DataInputStream(ParcelFileDescriptor.AutoCloseInputStream(pfd)).use { dis ->
                while (audioActive.get()) {
                    val len = try {
                        dis.readInt()
                    } catch (_: Throwable) {
                        break
                    }
                    if (len <= 0 || len > MAX_AUDIO_PACKET_BYTES) break
                    val pkt = ByteArray(len)
                    try {
                        dis.readFully(pkt)
                    } catch (_: Throwable) {
                        break
                    }
                    onPacket(pkt)
                }
            }
        }, "deskpeer-shizuku-audio").apply { isDaemon = true }
        audioReaderThread = thread
        thread.start()
        return true
    }

    fun stopAudio() {
        audioActive.set(false)
        runCatching { service?.stopAudioStream() }
        audioReaderThread?.interrupt()
        audioReaderThread = null
    }

    fun openShell(
        cols: Int,
        rows: Int,
        onOutput: (ByteArray) -> Unit,
        onExit: (Int) -> Unit,
    ): HostShellSession? {
        val svc = ensureBound() ?: return null
        val pfd = runCatching { svc.openShellStream(cols, rows) }.getOrNull() ?: return null
        val closed = AtomicBoolean(false)
        val out = ParcelFileDescriptor.AutoCloseOutputStream(pfd.dup())
        val input = ParcelFileDescriptor.AutoCloseInputStream(pfd)

        val reader = Thread({
            val buf = ByteArray(4096)
            try {
                while (!closed.get()) {
                    val n = input.read(buf)
                    if (n < 0) break
                    if (n > 0) onOutput(buf.copyOf(n))
                }
            } catch (_: Throwable) {
                // Socket closed.
            } finally {
                runCatching { input.close() }
                onExit(0)
            }
        }, "deskpeer-shizuku-shell").apply { isDaemon = true }
        reader.start()

        return object : HostShellSession {
            override fun writeInput(data: ByteArray) {
                if (closed.get() || data.isEmpty()) return
                runCatching {
                    out.write(data)
                    out.flush()
                }
            }

            override fun resize(cols: Int, rows: Int) {
                runCatching { svc.resizeShell(cols, rows) }
            }

            override fun close() {
                if (!closed.compareAndSet(false, true)) return
                runCatching { out.close() }
                runCatching { input.close() }
                reader.interrupt()
            }
        }
    }

    fun close() {
        stopAudio()
        val args: Shizuku.UserServiceArgs?
        synchronized(lock) {
            args = boundArgs
            boundArgs = null
            service = null
        }
        if (args != null) {
            runCatching { Shizuku.unbindUserService(args, connection, true) }
        }
    }

    companion object {
        const val DEFAULT_PERMISSION_REQUEST_CODE = 4201
        private const val MAX_AUDIO_PACKET_BYTES = 256 * 1024
    }
}

private class ShizukuSurfaceVideoCapturer(
    private val service: IPrivilegedHostService,
    private val displayDpi: Int,
) : VideoCapturer {
    @Volatile private var helper: SurfaceTextureHelper? = null
    @Volatile private var observer: CapturerObserver? = null
    @Volatile private var surface: Surface? = null
    private val disposed = AtomicBoolean(false)

    override fun initialize(
        surfaceTextureHelper: SurfaceTextureHelper,
        applicationContext: Context,
        capturerObserver: CapturerObserver,
    ) {
        helper = surfaceTextureHelper
        observer = capturerObserver
    }

    override fun startCapture(width: Int, height: Int, framerate: Int) {
        val h = helper ?: return
        val obs = observer ?: return
        val safeW = (width.coerceAtLeast(2)) and 1.inv()
        val safeH = (height.coerceAtLeast(2)) and 1.inv()
        val latch = CountDownLatch(1)
        var started = false
        h.handler.post {
            try {
                h.setTextureSize(safeW, safeH)
                val s = Surface(h.surfaceTexture)
                surface = s
                h.startListening { frame -> obs.onFrameCaptured(frame) }
                started = runCatching { service.startDisplay(s, safeW, safeH, displayDpi) }.getOrDefault(false)
            } finally {
                latch.countDown()
            }
        }
        runCatching { latch.await(2, TimeUnit.SECONDS) }
        obs.onCapturerStarted(started)
    }

    override fun changeCaptureFormat(width: Int, height: Int, framerate: Int) {
        val h = helper ?: return
        val safeW = (width.coerceAtLeast(2)) and 1.inv()
        val safeH = (height.coerceAtLeast(2)) and 1.inv()
        h.handler.post {
            h.setTextureSize(safeW, safeH)
            runCatching { service.resizeDisplay(safeW, safeH, displayDpi) }
        }
    }

    override fun stopCapture() {
        val h = helper
        runCatching { service.stopDisplay() }
        if (h != null) {
            val latch = CountDownLatch(1)
            h.handler.post {
                try {
                    h.stopListening()
                    runCatching { surface?.release() }
                    surface = null
                } finally {
                    latch.countDown()
                }
            }
            runCatching { latch.await(1, TimeUnit.SECONDS) }
        }
        observer?.onCapturerStopped()
    }

    override fun dispose() {
        if (disposed.compareAndSet(false, true)) {
            stopCapture()
        }
    }

    override fun isScreencast(): Boolean = true
}
