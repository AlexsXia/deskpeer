package top.syngnat.deskpeer.host.privileged.server

import android.content.Context
import android.graphics.Rect
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.os.Binder
import android.os.Build
import android.os.IBinder
import android.os.Parcel
import android.view.Display
import android.view.Surface
import dalvik.system.PathClassLoader
import top.syngnat.deskpeer.host.core.HostDisplayInfo
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

/**
 * Multi-version Android 8–16 (API 26–36) reflection layer for privileged
 * virtual-display mirroring, physical screen-off power control, and live
 * rotation observation without requiring NDK or MediaProjection consent.
 */
class DisplayCompat(private val context: Context? = null) {
    private val lock = Any()
    private var virtualDisplay: VirtualDisplay? = null
    private var surfaceControlToken: IBinder? = null
    private var activeSurface: Surface? = null
    private var currentWidth: Int = 0
    private var currentHeight: Int = 0
    private var currentDpi: Int = 320

    private val screenOffState = AtomicBoolean(false)
    private val shutdownHookRegistered = AtomicBoolean(false)
    private val lastRotation = AtomicInteger(-1)

    private var rotationWatcherBinder: IBinder? = null
    private var rotationWatcherProxy: Any? = null
    private var rotationExecutor: ScheduledExecutorService? = null
    private var rotationPollTask: ScheduledFuture<*>? = null

    fun queryDisplayInfo(): HostDisplayInfo {
        queryDisplayManagerGlobalInfo()?.let { return it }
        val metrics = context?.resources?.displayMetrics
        return HostDisplayInfo(
            width = metrics?.widthPixels?.takeIf { it > 0 } ?: 1080,
            height = metrics?.heightPixels?.takeIf { it > 0 } ?: 2400,
            dpi = metrics?.densityDpi?.takeIf { it > 0 } ?: 420,
            rotation = 0,
            refreshHz = 60,
        )
    }

    fun start(surface: Surface, width: Int, height: Int, dpi: Int): Boolean = synchronized(lock) {
        stopLocked()
        val info = queryDisplayInfo()
        val safeW = evenDim(width.takeIf { it > 0 } ?: info.width)
        val safeH = evenDim(height.takeIf { it > 0 } ?: info.height)
        val safeDpi = dpi.takeIf { it > 0 } ?: info.dpi.takeIf { it > 0 } ?: 320
        activeSurface = surface
        currentWidth = safeW
        currentHeight = safeH
        currentDpi = safeDpi

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            return createVirtualDisplayViaDisplayManager(surface, safeW, safeH, safeDpi) ||
                createSurfaceControlDisplay(surface, info.width, info.height, safeW, safeH)
        }
        return createSurfaceControlDisplay(surface, info.width, info.height, safeW, safeH) ||
            createVirtualDisplayViaDisplayManager(surface, safeW, safeH, safeDpi)
    }

    fun resize(width: Int, height: Int, dpi: Int): Boolean = synchronized(lock) {
        val surface = activeSurface ?: return false
        val safeW = evenDim(width.takeIf { it > 0 } ?: currentWidth)
        val safeH = evenDim(height.takeIf { it > 0 } ?: currentHeight)
        val safeDpi = dpi.takeIf { it > 0 } ?: currentDpi
        currentWidth = safeW
        currentHeight = safeH
        currentDpi = safeDpi

        val vd = virtualDisplay
        if (vd != null) {
            return runCatching {
                vd.resize(safeW, safeH, safeDpi)
                vd.surface = surface
                true
            }.getOrElse { start(surface, safeW, safeH, safeDpi) }
        }
        val token = surfaceControlToken
        if (token != null) {
            val info = queryDisplayInfo()
            if (updateSurfaceControlProjection(token, surface, info.width, info.height, safeW, safeH)) {
                return true
            }
        }
        return start(surface, safeW, safeH, safeDpi)
    }

    fun stop() = synchronized(lock) { stopLocked() }

    private fun stopLocked() {
        runCatching { virtualDisplay?.release() }
        virtualDisplay = null
        val token = surfaceControlToken
        surfaceControlToken = null
        if (token != null) runCatching { destroySurfaceControlDisplay(token) }
        activeSurface = null
    }

    fun setDisplayPowerMode(screenOff: Boolean): Boolean {
        val mode = if (screenOff) POWER_MODE_OFF else POWER_MODE_NORMAL
        if (screenOff) ensureShutdownHook()
        val token = getPhysicalDisplayToken() ?: return false
        val ok = runCatching {
            val scClass = Class.forName("android.view.SurfaceControl")
            scClass.getMethod("setDisplayPowerMode", IBinder::class.java, Int::class.javaPrimitiveType)
                .invoke(null, token, mode)
            true
        }.getOrDefault(false)
        if (ok) screenOffState.set(screenOff)
        return ok
    }

    fun isScreenOff(): Boolean = screenOffState.get()

    fun restoreScreenOn() {
        if (screenOffState.get()) setDisplayPowerMode(false)
    }

    fun startRotationWatcher(onRotationChanged: (HostDisplayInfo) -> Unit) {
        stopRotationWatcher()
        val initial = queryDisplayInfo()
        lastRotation.set(initial.rotation)

        val registered = registerWindowManagerRotationWatcher { rotation ->
            if (lastRotation.getAndSet(rotation) != rotation) {
                onRotationChanged(queryDisplayInfo())
            }
        }
        if (!registered) {
            val exec = Executors.newSingleThreadScheduledExecutor { r ->
                Thread(r, "deskpeer-rot-poll").apply { isDaemon = true }
            }
            rotationExecutor = exec
            rotationPollTask = exec.scheduleAtFixedRate({
                runCatching {
                    val info = queryDisplayInfo()
                    if (lastRotation.getAndSet(info.rotation) != info.rotation) {
                        onRotationChanged(info)
                    }
                }
            }, 500L, 500L, TimeUnit.MILLISECONDS)
        }
    }

    fun stopRotationWatcher() {
        rotationPollTask?.cancel(true)
        rotationPollTask = null
        rotationExecutor?.shutdownNow()
        rotationExecutor = null
        val watcherProxy = rotationWatcherProxy
        rotationWatcherProxy = null
        rotationWatcherBinder = null
        if (watcherProxy != null) {
            runCatching {
                val wm = getWindowManagerService() ?: return
                val watcherClass = Class.forName("android.view.IRotationWatcher")
                wm.javaClass.getMethod("removeRotationWatcher", watcherClass).invoke(wm, watcherProxy)
            }
        }
    }

    fun release() {
        stopRotationWatcher()
        stop()
        restoreScreenOn()
    }

    private fun ensureShutdownHook() {
        if (shutdownHookRegistered.compareAndSet(false, true)) {
            runCatching {
                Runtime.getRuntime().addShutdownHook(Thread({
                    runCatching { restoreScreenOn() }
                }, "deskpeer-restore-display"))
            }
        }
    }

    private fun queryDisplayManagerGlobalInfo(): HostDisplayInfo? = runCatching {
        val dmgClass = Class.forName("android.hardware.display.DisplayManagerGlobal")
        val dmg = dmgClass.getMethod("getInstance").invoke(null) ?: return null
        val info = dmgClass.getMethod("getDisplayInfo", Int::class.javaPrimitiveType)
            .invoke(dmg, Display.DEFAULT_DISPLAY) ?: return null
        val cls = info.javaClass
        val w = cls.getField("logicalWidth").getInt(info)
        val h = cls.getField("logicalHeight").getInt(info)
        val dpi = runCatching { cls.getField("logicalDensityDpi").getInt(info) }.getOrDefault(420)
        val rotIndex = runCatching { cls.getField("rotation").getInt(info) }.getOrDefault(0)
        val refresh = runCatching {
            val mode = cls.getMethod("getMode").invoke(info)
            (mode?.javaClass?.getMethod("getRefreshRate")?.invoke(mode) as? Float)?.toInt() ?: 60
        }.getOrDefault(60)
        HostDisplayInfo(
            width = w.takeIf { it > 0 } ?: 1080,
            height = h.takeIf { it > 0 } ?: 2400,
            dpi = dpi.takeIf { it > 0 } ?: 420,
            rotation = rotationSurfaceToDegrees(rotIndex),
            refreshHz = refresh.coerceIn(30, 240),
        )
    }.getOrNull()

    private fun createVirtualDisplayViaDisplayManager(surface: Surface, width: Int, height: Int, dpi: Int): Boolean {
        val flags = DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR or DisplayManager.VIRTUAL_DISPLAY_FLAG_PUBLIC
        val ctx = context
        if (ctx != null) {
            val created = runCatching {
                val dm = ctx.getSystemService(Context.DISPLAY_SERVICE) as? DisplayManager
                dm?.createVirtualDisplay("deskpeer_priv", width, height, dpi, surface, flags)
            }.getOrNull()
            if (created != null) {
                virtualDisplay = created
                return true
            }
        }
        // API 34+ hidden static DisplayManager.createVirtualDisplay(name, w, h, displayIdToMirror, surface) needs no Context.
        val staticVd = runCatching {
            DisplayManager::class.java.getMethod(
                "createVirtualDisplay", String::class.java,
                Int::class.javaPrimitiveType, Int::class.javaPrimitiveType, Int::class.javaPrimitiveType, Surface::class.java,
            ).invoke(null, "deskpeer_priv", width, height, Display.DEFAULT_DISPLAY, surface) as? VirtualDisplay
        }.getOrNull()
        if (staticVd != null) {
            virtualDisplay = staticVd
            return true
        }
        return runCatching {
            val dmgClass = Class.forName("android.hardware.display.DisplayManagerGlobal")
            val dmg = dmgClass.getMethod("getInstance").invoke(null) ?: return false
            val cfgBuilderClass = Class.forName("android.hardware.display.VirtualDisplayConfig\$Builder")
            val builder = cfgBuilderClass
                .getConstructor(String::class.java, Int::class.javaPrimitiveType, Int::class.javaPrimitiveType, Int::class.javaPrimitiveType)
                .newInstance("deskpeer_priv", width, height, dpi)
            cfgBuilderClass.getMethod("setSurface", Surface::class.java).invoke(builder, surface)
            cfgBuilderClass.getMethod("setFlags", Int::class.javaPrimitiveType).invoke(builder, flags)
            val config = cfgBuilderClass.getMethod("build").invoke(builder)
            val candidates = dmgClass.methods.filter { m ->
                m.name == "createVirtualDisplay" && m.parameterTypes.any { it.name.endsWith("VirtualDisplayConfig") }
            }
            val method = candidates.firstOrNull { m -> m.parameterTypes.none { it == Context::class.java } }
                ?: candidates.firstOrNull()?.takeIf { ctx != null }
                ?: return false
            val args = Array<Any?>(method.parameterTypes.size) { idx ->
                val p = method.parameterTypes[idx]
                when {
                    p == Context::class.java -> ctx
                    p == String::class.java -> SHELL_PACKAGE_NAME
                    p.name.endsWith("VirtualDisplayConfig") -> config
                    else -> null
                }
            }
            val vd = method.invoke(dmg, *args) as? VirtualDisplay ?: return false
            virtualDisplay = vd
            true
        }.getOrDefault(false)
    }

    private fun createSurfaceControlDisplay(surface: Surface, srcW: Int, srcH: Int, dstW: Int, dstH: Int): Boolean = runCatching {
        val scClass = Class.forName("android.view.SurfaceControl")
        val token = scClass.getMethod("createDisplay", String::class.java, Boolean::class.javaPrimitiveType)
            .invoke(null, "deskpeer_priv", false) as? IBinder ?: return false
        if (!updateSurfaceControlProjection(token, surface, srcW, srcH, dstW, dstH)) {
            destroySurfaceControlDisplay(token)
            return false
        }
        surfaceControlToken = token
        true
    }.getOrDefault(false)

    private fun updateSurfaceControlProjection(token: IBinder, surface: Surface, srcW: Int, srcH: Int, dstW: Int, dstH: Int): Boolean = runCatching {
        val scClass = Class.forName("android.view.SurfaceControl")
        scClass.getMethod("openTransaction").invoke(null)
        try {
            scClass.getMethod("setDisplaySurface", IBinder::class.java, Surface::class.java).invoke(null, token, surface)
            scClass.getMethod(
                "setDisplayProjection", IBinder::class.java, Int::class.javaPrimitiveType, Rect::class.java, Rect::class.java,
            ).invoke(null, token, 0, Rect(0, 0, srcW.coerceAtLeast(1), srcH.coerceAtLeast(1)), Rect(0, 0, dstW, dstH))
            scClass.getMethod("setDisplayLayerStack", IBinder::class.java, Int::class.javaPrimitiveType).invoke(null, token, 0)
        } finally {
            scClass.getMethod("closeTransaction").invoke(null)
        }
        true
    }.getOrDefault(false)

    private fun destroySurfaceControlDisplay(token: IBinder) {
        Class.forName("android.view.SurfaceControl").getMethod("destroyDisplay", IBinder::class.java).invoke(null, token)
    }

    private fun getPhysicalDisplayToken(): IBinder? {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            getPhysicalTokenFromDisplayControl()?.let { return it }
        }
        getPhysicalTokenFromClass(runCatching { Class.forName("android.view.SurfaceControl") }.getOrNull())?.let { return it }
        runCatching {
            Class.forName("android.view.SurfaceControl").getMethod("getInternalDisplayToken").invoke(null) as? IBinder
        }.getOrNull()?.let { return it }
        return runCatching {
            Class.forName("android.view.SurfaceControl").getMethod("getBuiltInDisplay", Int::class.javaPrimitiveType)
                .invoke(null, 0) as? IBinder
        }.getOrNull()
    }

    private fun getPhysicalTokenFromDisplayControl(): IBinder? {
        val pathCls = runCatching {
            PathClassLoader(SERVICES_JAR_PATH, ClassLoader.getSystemClassLoader()).loadClass(DISPLAY_CONTROL_CLASS)
        }.getOrNull()
        getPhysicalTokenFromClass(pathCls)?.let { return it }

        val factoryCls = runCatching {
            val factory = Class.forName("com.android.internal.os.ClassLoaderFactory")
            val create = factory.getMethod(
                "createClassLoader", String::class.java, String::class.java, String::class.java,
                ClassLoader::class.java, Int::class.javaPrimitiveType, Boolean::class.javaPrimitiveType, String::class.java,
            )
            (create.invoke(null, SERVICES_JAR_PATH, null, null, ClassLoader.getSystemClassLoader(), 0, true, null) as? ClassLoader)
                ?.loadClass(DISPLAY_CONTROL_CLASS)
        }.getOrNull()
        getPhysicalTokenFromClass(factoryCls)?.let { return it }

        return getPhysicalTokenFromClass(runCatching { Class.forName(DISPLAY_CONTROL_CLASS) }.getOrNull())
    }

    private fun getPhysicalTokenFromClass(cls: Class<*>?): IBinder? = runCatching {
        if (cls == null) return@runCatching null
        val getIds = runCatching { cls.getMethod("getPhysicalDisplayIds") }
            .getOrElse { cls.getDeclaredMethod("getPhysicalDisplayIds").apply { isAccessible = true } }
        val firstId = (getIds.invoke(null) as? LongArray)?.firstOrNull() ?: return@runCatching null
        val getTok = runCatching { cls.getMethod("getPhysicalDisplayToken", Long::class.javaPrimitiveType) }
            .getOrElse { cls.getDeclaredMethod("getPhysicalDisplayToken", Long::class.javaPrimitiveType).apply { isAccessible = true } }
        getTok.invoke(null, firstId) as? IBinder
    }.getOrNull()

    private fun registerWindowManagerRotationWatcher(onRotation: (Int) -> Unit): Boolean = runCatching {
        val wm = getWindowManagerService() ?: return false
        val stubClass = Class.forName("android.view.IRotationWatcher\$Stub")
        val asInterface = stubClass.getMethod("asInterface", IBinder::class.java)
        val rawBinder = object : Binder() {
            override fun onTransact(code: Int, data: Parcel, reply: Parcel?, flags: Int): Boolean {
                if (code == FIRST_CALL_TRANSACTION) {
                    data.enforceInterface("android.view.IRotationWatcher")
                    val rotIndex = data.readInt()
                    onRotation(rotationSurfaceToDegrees(rotIndex))
                    return true
                }
                return super.onTransact(code, data, reply, flags)
            }
        }
        val watcherProxy = asInterface.invoke(null, rawBinder) ?: return false
        val watcherInterface = Class.forName("android.view.IRotationWatcher")
        val watchMethod = runCatching {
            wm.javaClass.getMethod("watchRotation", watcherInterface, Int::class.javaPrimitiveType)
        }.getOrNull()
        if (watchMethod != null) {
            watchMethod.invoke(wm, watcherProxy, Display.DEFAULT_DISPLAY)
        } else {
            wm.javaClass.getMethod("watchRotation", watcherInterface).invoke(wm, watcherProxy)
        }
        rotationWatcherBinder = rawBinder
        rotationWatcherProxy = watcherProxy
        true
    }.getOrDefault(false)

    private fun getWindowManagerService(): Any? = runCatching {
        val sm = Class.forName("android.os.ServiceManager")
        val binder = sm.getMethod("getService", String::class.java).invoke(null, "window") as? IBinder ?: return null
        val stub = Class.forName("android.view.IWindowManager\$Stub")
        stub.getMethod("asInterface", IBinder::class.java).invoke(null, binder)
    }.getOrNull()

    companion object {
        private const val POWER_MODE_OFF = 0
        private const val POWER_MODE_NORMAL = 2
        private const val SERVICES_JAR_PATH = "/system/framework/services.jar"
        private const val DISPLAY_CONTROL_CLASS = "com.android.server.display.DisplayControl"
        private const val SHELL_PACKAGE_NAME = "com.android.shell"

        fun rotationSurfaceToDegrees(surfaceRotation: Int): Int = when (surfaceRotation) {
            Surface.ROTATION_90 -> 90
            Surface.ROTATION_180 -> 180
            Surface.ROTATION_270 -> 270
            else -> 0
        }

        private fun evenDim(v: Int): Int = (v.coerceAtLeast(2)) and 1.inv()
    }
}
