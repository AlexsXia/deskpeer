package top.syngnat.deskpeer.host.core

import android.Manifest
import android.app.Activity
import android.app.Application
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.PowerManager
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import rikka.shizuku.Shizuku
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.core.security.HostPinHasher
import top.syngnat.deskpeer.core.security.HostSettings
import top.syngnat.deskpeer.core.security.IdentityManager
import top.syngnat.deskpeer.core.security.SecureStore
import top.syngnat.deskpeer.host.privileged.client.PrivilegedHostBackend
import top.syngnat.deskpeer.host.rootless.DeskPeerAccessibilityService
import top.syngnat.deskpeer.host.rootless.RootlessHostBackend

data class HostEnvironmentState(
    val accessibilityEnabled: Boolean = false,
    val mediaProjectionGranted: Boolean = false,
    val notificationsGranted: Boolean = true,
    val batteryOptimizationIgnored: Boolean = false,
    val recordAudioGranted: Boolean = false,
    val shizukuAvailable: Boolean = false,
    val shizukuGranted: Boolean = false,
    val rootSuAvailable: Boolean = false,
    val rootSuConnected: Boolean = false,
    val adbDaemonConnected: Boolean = false,
    val activeTransport: PrivilegedTransport = PrivilegedTransport.NONE,
    val isPrivilegedReady: Boolean = false,
    val adbCommand: String = "",
)

data class HostUiState(
    val host: AndroidHostState = AndroidHostState(),
    val settings: HostSettings = HostSettings(),
    val env: HostEnvironmentState = HostEnvironmentState(),
    val pendingMediaProjectionRequest: Boolean = false,
    val privilegedActionBusy: Boolean = false,
    val privilegedActionResult: String? = null,
) {
    val isOnline: Boolean
        get() = host.status != AndroidHostStatus.OFFLINE && host.status != AndroidHostStatus.ERROR

    val isSessionActive: Boolean
        get() = host.activeSession != null
}

/**
 * Application-scoped coordinator wiring [PrivilegedHostBackend] (Shizuku > Root su > ADB daemon),
 * [RootlessHostBackend] (MediaProjection + Accessibility), [AndroidHostController], and live
 * permission/environment state for both N4 and 12T Host UIs.
 */
class AndroidHostCoordinator(
    private val app: Application,
    private val api: ApiClient,
    private val secureStore: SecureStore,
    private val identityManager: IdentityManager,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val rootlessBackend = RootlessHostBackend(
        context = app,
        rightClickBackProvider = { secureStore.loadHostSettings().rightClickBack },
        onConsentChanged = { refreshEnvironment() },
    )
    private val privilegedBackend = PrivilegedHostBackend(
        context = app,
        rightClickBackProvider = { secureStore.loadHostSettings().rightClickBack },
    )
    private val backendSelector = HostBackendSelector(
        rootlessBackendFactory = { rootlessBackend },
        privilegedBackendFactory = { privilegedBackend },
    )
    private val controller = AndroidHostController(
        context = app,
        api = api,
        secureStore = secureStore,
        identityManager = identityManager,
        backendSelector = backendSelector,
    )

    private val _uiState = MutableStateFlow(
        HostUiState(
            host = controller.state.value,
            settings = secureStore.loadHostSettings(),
            env = probeEnvironment(),
        ),
    )
    val uiState: StateFlow<HostUiState> = _uiState.asStateFlow()

    @Volatile
    private var pendingStartShareMode: Boolean? = null

    private val shizukuBinderReceivedListener = Shizuku.OnBinderReceivedListener { refreshEnvironment() }
    private val shizukuBinderDeadListener = Shizuku.OnBinderDeadListener { refreshEnvironment() }
    private val shizukuPermListener = Shizuku.OnRequestPermissionResultListener { requestCode, grantResult ->
        if (requestCode == SHIZUKU_PERMISSION_REQUEST_CODE) {
            refreshEnvironment()
            val status = if (grantResult == PackageManager.PERMISSION_GRANTED) "shizuku_granted" else "shizuku_denied"
            _uiState.update { it.copy(privilegedActionResult = status) }
        }
    }

    init {
        runCatching {
            Shizuku.addBinderReceivedListenerSticky(shizukuBinderReceivedListener)
            Shizuku.addBinderDeadListener(shizukuBinderDeadListener)
            Shizuku.addRequestPermissionResultListener(shizukuPermListener)
        }
        scope.launch {
            controller.state.collect { nextHost ->
                _uiState.update { it.copy(host = nextHost) }
            }
        }
    }

    fun refreshEnvironment() {
        val nextEnv = probeEnvironment()
        val nextSettings = secureStore.loadHostSettings()
        _uiState.update { it.copy(env = nextEnv, settings = nextSettings) }
    }

    fun toggleHosting(loggedIn: Boolean) {
        if (_uiState.value.isOnline) {
            pendingStartShareMode = null
            controller.stopHosting()
            refreshEnvironment()
            return
        }
        val shareMode = !loggedIn
        val settings = secureStore.loadHostSettings()
        val willUseRootless = when (settings.backendPreference) {
            HostBackendPreference.ROOTLESS_ONLY -> true
            HostBackendPreference.PRIVILEGED_ONLY -> false
            HostBackendPreference.AUTO -> !privilegedBackend.isReady()
        }
        if (willUseRootless && !rootlessBackend.hasMediaProjectionConsent()) {
            pendingStartShareMode = shareMode
            _uiState.update { it.copy(pendingMediaProjectionRequest = true) }
            return
        }
        controller.startHosting(shareMode = shareMode)
        refreshEnvironment()
    }

    fun requestMediaProjectionConsent() {
        _uiState.update { it.copy(pendingMediaProjectionRequest = true) }
    }

    fun consumeMediaProjectionRequest() {
        _uiState.update { it.copy(pendingMediaProjectionRequest = false) }
    }

    fun onMediaProjectionResult(resultCode: Int, data: Intent?) {
        _uiState.update { it.copy(pendingMediaProjectionRequest = false) }
        val granted = resultCode == Activity.RESULT_OK && data != null
        if (granted) {
            rootlessBackend.setMediaProjectionConsent(data)
            refreshEnvironment()
            val pendingShare = pendingStartShareMode
            pendingStartShareMode = null
            if (pendingShare != null && !_uiState.value.isOnline) {
                controller.startHosting(shareMode = pendingShare)
            }
        } else {
            pendingStartShareMode = null
            refreshEnvironment()
        }
    }

    fun setBackendPreference(preference: HostBackendPreference) {
        updateSettings { it.copy(backendPreference = preference) }
    }

    fun setUnattendedPin(pin: String): Boolean {
        if (pin.length != 6 || !pin.all(Char::isDigit)) return false
        val (hash, salt) = HostPinHasher.hashPin(pin)
        updateSettings { it.copy(unattendedPinHash = hash, unattendedPinSalt = salt) }
        return true
    }

    fun clearUnattendedPin() {
        updateSettings { it.copy(unattendedPinHash = "", unattendedPinSalt = "") }
    }

    fun updateSettings(transform: (HostSettings) -> HostSettings) {
        val next = transform(secureStore.loadHostSettings())
        controller.updateSettings(next)
        _uiState.update { it.copy(settings = next) }
    }

    fun refreshRemoteCode() {
        controller.refreshRemoteCode()
    }

    fun approveIncomingSession() {
        controller.approveIncomingSession()
    }

    fun rejectIncomingSession() {
        controller.rejectIncomingSession()
    }

    fun disconnectActiveSession() {
        controller.disconnectActiveSession("host_disconnected")
    }

    fun setScreenOff(enabled: Boolean): Boolean = controller.setScreenOff(enabled)

    fun requestShizukuPermission(): Boolean {
        val requested = privilegedBackend.shizukuBridge.requestPermission(SHIZUKU_PERMISSION_REQUEST_CODE)
        if (!requested) {
            _uiState.update { it.copy(privilegedActionResult = "shizuku_unavailable") }
        }
        return requested
    }

    fun launchRootDaemon() {
        if (_uiState.value.privilegedActionBusy) return
        _uiState.update { it.copy(privilegedActionBusy = true, privilegedActionResult = null) }
        scope.launch {
            val ok = runCatching { privilegedBackend.daemonBridge.launchAndConnectViaSu() }.getOrDefault(false)
            val env = probeEnvironment()
            _uiState.update {
                it.copy(
                    env = env,
                    privilegedActionBusy = false,
                    privilegedActionResult = if (ok) "root_connected" else "root_failed",
                )
            }
        }
    }

    fun connectAdbDaemon() {
        if (_uiState.value.privilegedActionBusy) return
        _uiState.update { it.copy(privilegedActionBusy = true, privilegedActionResult = null) }
        scope.launch {
            val ok = runCatching { privilegedBackend.connectAdbDaemon() }.getOrDefault(false)
            val env = probeEnvironment()
            _uiState.update {
                it.copy(
                    env = env,
                    privilegedActionBusy = false,
                    privilegedActionResult = if (ok) "adb_connected" else "adb_failed",
                )
            }
        }
    }

    fun rotateAdbCommand() {
        val nextCmd = privilegedBackend.daemonBridge.rotateAdbToken()
        _uiState.update { it.copy(env = it.env.copy(adbCommand = nextCmd)) }
    }

    fun clearPrivilegedFeedback() {
        _uiState.update { it.copy(privilegedActionResult = null) }
    }

    fun currentSelfTargetId(): String? = secureStore.loadTargetDeviceId()?.takeIf { it.isNotBlank() }

    fun close() {
        runCatching {
            Shizuku.removeBinderReceivedListener(shizukuBinderReceivedListener)
            Shizuku.removeBinderDeadListener(shizukuBinderDeadListener)
            Shizuku.removeRequestPermissionResultListener(shizukuPermListener)
        }
        controller.close()
        runCatching { rootlessBackend.close() }
        runCatching { privilegedBackend.close() }
        scope.cancel()
    }

    private fun probeEnvironment(): HostEnvironmentState {
        val notificationsGranted = if (Build.VERSION.SDK_INT >= 33) {
            ContextCompat.checkSelfPermission(app, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
        } else {
            true
        }
        val audioGranted = ContextCompat.checkSelfPermission(app, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
        val batteryIgnored = runCatching {
            val pm = app.getSystemService(PowerManager::class.java)
            pm?.isIgnoringBatteryOptimizations(app.packageName) == true
        }.getOrDefault(false)
        val shizukuAvail = privilegedBackend.shizukuBridge.isBinderAvailable()
        val shizukuGranted = privilegedBackend.shizukuBridge.hasPermission()
        val rootAvail = privilegedBackend.daemonBridge.isSuAvailable()
        val daemonConn = privilegedBackend.daemonBridge.isConnected()
        val daemonTransport = privilegedBackend.daemonBridge.transport
        return HostEnvironmentState(
            accessibilityEnabled = DeskPeerAccessibilityService.isRunning(),
            mediaProjectionGranted = rootlessBackend.hasMediaProjectionConsent(),
            notificationsGranted = notificationsGranted,
            batteryOptimizationIgnored = batteryIgnored,
            recordAudioGranted = audioGranted,
            shizukuAvailable = shizukuAvail,
            shizukuGranted = shizukuGranted,
            rootSuAvailable = rootAvail,
            rootSuConnected = daemonConn && daemonTransport == PrivilegedTransport.ROOT_SU,
            adbDaemonConnected = daemonConn && daemonTransport == PrivilegedTransport.ADB_DAEMON,
            activeTransport = privilegedBackend.transport,
            isPrivilegedReady = privilegedBackend.isReady(),
            adbCommand = privilegedBackend.adbActivationCommand(),
        )
    }

    private companion object {
        const val SHIZUKU_PERMISSION_REQUEST_CODE = 4201
    }
}
