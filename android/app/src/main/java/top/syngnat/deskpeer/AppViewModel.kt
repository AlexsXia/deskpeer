package top.syngnat.deskpeer

import android.app.Application
import android.content.Context
import android.os.Build
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.updateAndGet
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.decodeFromJsonElement
import top.syngnat.deskpeer.core.model.AccountPreferences
import top.syngnat.deskpeer.core.model.ClientHelloPayload
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.DevicePatch
import top.syngnat.deskpeer.core.model.PresencePayload
import top.syngnat.deskpeer.core.model.User
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.model.payloadOf
import top.syngnat.deskpeer.core.model.protocolEnvelope
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.core.net.ApiException
import top.syngnat.deskpeer.core.net.SignalEvent
import top.syngnat.deskpeer.core.net.SignalSocket
import top.syngnat.deskpeer.core.session.SessionChromeState
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.core.session.SessionPhase
import top.syngnat.deskpeer.core.session.SessionUiState
import top.syngnat.deskpeer.core.session.toChromeState
import top.syngnat.deskpeer.core.update.UpdateUiState
import top.syngnat.deskpeer.service.SessionForegroundService
import top.syngnat.deskpeer.service.SessionServiceBus
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException

data class AppUiState(
    val booting: Boolean = true,
    val loggedIn: Boolean = false,
    val guestMode: Boolean = false,
    val user: User? = null,
    val devices: List<Device> = emptyList(),
    val busy: Boolean = false,
    val error: String? = null,
    val notice: String? = null,
    val serverUrl: String = "",
    val forceTurn: Boolean = false,
    val forceSoftwareDecode: Boolean = false,
    val accountPreferences: AccountPreferences = AccountPreferences(),
    val signalRttMs: Long? = null,
    val recentGuestCodes: List<String> = emptyList(),
    val trackpadSensitivity: Float = 1.0f,
    val hapticFeedback: Boolean = true,
    val biometricLock: Boolean = false,
)

class AppViewModel(application: Application) : AndroidViewModel(application) {
    private val app = application as DeskPeerApp
    private val container = app.container
    private val secureStore = container.secureStore
    private val api = container.api
    private val identity = container.identity
    private val preferences = app.getSharedPreferences("deskpeer_preferences_v1", Context.MODE_PRIVATE)

    private val initialAccountPrefs = secureStore.loadAccountPreferences()

    private val _accountPreferences = MutableStateFlow(initialAccountPrefs)
    val accountPreferences: StateFlow<AccountPreferences> = _accountPreferences

    private val _uiState = MutableStateFlow(
        AppUiState(
            serverUrl = api.currentBaseUrl(),
            forceTurn = preferences.getBoolean("force_turn", initialAccountPrefs.defaultTurn),
            forceSoftwareDecode = preferences.getBoolean("force_software_decode", false),
            accountPreferences = initialAccountPrefs,
            recentGuestCodes = secureStore.loadRecentGuestCodes(),
            trackpadSensitivity = secureStore.trackpadSensitivity,
            hapticFeedback = secureStore.hapticFeedback,
            biometricLock = secureStore.biometricLock,
        ),
    )
    val uiState: StateFlow<AppUiState> = _uiState

    private val _booting = MutableStateFlow(true)
    val booting: StateFlow<Boolean> = _booting

    private val _errorMessage = MutableStateFlow<String?>(null)
    val errorMessage: StateFlow<String?> = _errorMessage

    private val _noticeMessage = MutableStateFlow<String?>(null)
    val noticeMessage: StateFlow<String?> = _noticeMessage

    private val _sessionState = MutableStateFlow<SessionUiState?>(null)
    val sessionState: StateFlow<SessionUiState?> = _sessionState

    private val _hasSession = MutableStateFlow(false)
    val hasSession: StateFlow<Boolean> = _hasSession

    private val _pendingSessionWarning = MutableStateFlow<String?>(null)
    val pendingSessionWarning: StateFlow<String?> = _pendingSessionWarning

    private val _sessionChromeState = MutableStateFlow<SessionChromeState?>(null)
    val sessionChromeState: StateFlow<SessionChromeState?> = _sessionChromeState

    val updateState: StateFlow<UpdateUiState> = container.update.state

    fun isLoggedInSnapshot(): Boolean = _uiState.value.loggedIn

    private inline fun updateUi(transform: (AppUiState) -> AppUiState) {
        val updated = _uiState.updateAndGet(transform)
        _booting.value = updated.booting
        _errorMessage.value = updated.error
        _noticeMessage.value = updated.notice
    }

    private fun publishSessionState(state: SessionUiState?) {
        _sessionState.value = state
        _hasSession.value = state != null
        _pendingSessionWarning.value = state?.warning?.takeIf { state.phase != SessionPhase.CONNECTED }
        _sessionChromeState.value = state?.toChromeState()
    }

    private var sessionEngine: SessionEngine? = null
    private var sessionJob: Job? = null
    private var deviceRefreshJob: Job? = null
    private var accountSyncJob: Job? = null
    private var lastSessionTarget: Device? = null
    private var lastSessionPin: String? = null
    private var lastSessionGuest: Boolean = false

    init {
        viewModelScope.launch {
            SessionServiceBus.disconnectRequests.collect {
                sessionEngine?.close()
                SessionForegroundService.stop(app)
            }
        }
        pingSignaling()
        restoreSession()
    }

    fun restoreSession() {
        viewModelScope.launch {
            updateUi { it.copy(booting = true, error = null) }
            try {
                withTimeout(15_000) {
                    withContext(Dispatchers.IO) {
                        api.restoreRefreshToken()
                    }
                    val user = api.restoreAccount()
                    if (user == null) {
                        updateUi {
                            it.copy(
                                booting = false,
                                loggedIn = false,
                                user = null,
                                devices = emptyList(),
                                serverUrl = api.currentBaseUrl(),
                            )
                        }
                        return@withTimeout
                    }
                    completeAccountLogin(user)
                }
            } catch (_: TimeoutCancellationException) {
                updateUi {
                    it.copy(
                        booting = false,
                        loggedIn = false,
                        user = null,
                        devices = emptyList(),
                        error = app.getString(R.string.error_timeout),
                        serverUrl = api.currentBaseUrl(),
                    )
                }
            } catch (error: Throwable) {
                updateUi {
                    it.copy(
                        booting = false,
                        loggedIn = false,
                        user = null,
                        devices = emptyList(),
                        error = humanError(error),
                        serverUrl = api.currentBaseUrl(),
                    )
                }
            }
        }
    }

    fun login(email: String, password: String, onSuccess: () -> Unit) {
        if (_uiState.value.busy) return
        viewModelScope.launch {
            updateUi { it.copy(busy = true, error = null, notice = null) }
            try {
                val user = api.login(email, password)
                completeAccountLogin(user)
                onSuccess()
            } catch (error: Throwable) {
                updateUi { it.copy(error = humanError(error)) }
            } finally {
                updateUi { it.copy(busy = false) }
            }
        }
    }

    fun register(email: String, password: String, onSuccess: () -> Unit) {
        if (_uiState.value.busy) return
        viewModelScope.launch {
            updateUi { it.copy(busy = true, error = null, notice = null) }
            try {
                val user = api.register(email, password)
                completeAccountLogin(user)
                onSuccess()
            } catch (error: Throwable) {
                updateUi { it.copy(error = humanError(error)) }
            } finally {
                updateUi { it.copy(busy = false) }
            }
        }
    }

    fun checkForUpdates() {
        viewModelScope.launch { container.update.check() }
    }

    fun downloadUpdate() {
        viewModelScope.launch { container.update.download() }
    }

    fun installUpdate() {
        container.update.install()
    }

    fun openUpdateInstallSettings() {
        container.update.openInstallSettings()
    }
    fun refreshDevices() {
        val state = _uiState.value
        if (!state.loggedIn || state.busy) return
        viewModelScope.launch {
            updateUi { it.copy(busy = true, error = null) }
            try {
                updateUi { it.copy(devices = loadTargetDevices()) }
            } catch (error: Throwable) {
                updateUi { it.copy(error = humanError(error)) }
            } finally {
                updateUi { it.copy(busy = false) }
            }
        }
    }

    fun joinGuest(rawCode: String, onSuccess: () -> Unit) {
        if (_uiState.value.busy) return
        val code = ApiClient.normalizeRemoteCode(rawCode)
        if (code.length != 9) {
            updateUi { it.copy(error = app.getString(R.string.error_remote_code_length)) }
            return
        }
        viewModelScope.launch {
            updateUi { it.copy(busy = true, error = null, notice = null) }
            try {
                api.joinGuest(code)
                val updatedCodes = secureStore.addRecentGuestCode(code)
                updateUi {
                    it.copy(
                        guestMode = true,
                        serverUrl = api.currentBaseUrl(),
                        recentGuestCodes = updatedCodes,
                    )
                }
                onSuccess()
            } catch (error: Throwable) {
                updateUi { it.copy(error = humanError(error)) }
            } finally {
                updateUi { it.copy(busy = false) }
            }
        }
    }

    fun connectDevice(device: Device, pin: String?, onStarted: () -> Unit) {
        viewModelScope.launch {
            updateUi { it.copy(busy = true, error = null) }
            try {
                ensureControllerDevice()
                launchEngine(device, pin, guest = false)
                onStarted()
            } catch (error: Throwable) {
                updateUi { it.copy(error = humanError(error)) }
            } finally {
                updateUi { it.copy(busy = false) }
            }
        }
    }

    fun connectGuest(onStarted: () -> Unit) {
        val target = api.guestTarget()
        if (target == null) {
            updateUi { it.copy(error = app.getString(R.string.error_guest_session_missing)) }
            return
        }
        launchEngine(target, pin = null, guest = true)
        onStarted()
    }

    fun sessionController(): SessionEngine? = sessionEngine

    fun setForceTurn(enabled: Boolean) {
        preferences.edit().putBoolean("force_turn", enabled).apply()
        updateUi { it.copy(forceTurn = enabled) }
    }

    fun setForceSoftwareDecode(enabled: Boolean) {
        preferences.edit().putBoolean("force_software_decode", enabled).apply()
        updateUi { it.copy(forceSoftwareDecode = enabled) }
    }

    fun disconnectSession() {
        sessionEngine?.close()
        SessionForegroundService.stop(app)
    }

    fun leaveSession(onDone: () -> Unit) {
        sessionEngine?.close()
        sessionEngine = null
        lastSessionTarget = null
        lastSessionPin = null
        lastSessionGuest = false
        sessionJob?.cancel()
        sessionJob = null
        SessionForegroundService.stop(app)
        publishSessionState(null)
        if (_uiState.value.guestMode) {
            api.clearGuest()
            updateUi {
                it.copy(guestMode = false)
            }
        }
        if (_uiState.value.loggedIn) {
            startAccountSyncLoop()
        }
        onDone()
    }

    fun logout(onDone: () -> Unit) {
        accountSyncJob?.cancel()
        accountSyncJob = null
        deviceRefreshJob?.cancel()
        deviceRefreshJob = null
        sessionJob?.cancel()
        sessionJob = null
        viewModelScope.launch {
            updateUi { it.copy(busy = true) }
            runCatching { api.logout() }
            sessionEngine?.close()
            sessionEngine = null
            lastSessionTarget = null
            lastSessionPin = null
            lastSessionGuest = false
            publishSessionState(null)
            SessionForegroundService.stop(app)
            updateUi {
                it.copy(
                    loggedIn = false,
                    guestMode = false,
                    user = null,
                    devices = emptyList(),
                    busy = false,
                    error = null,
                    notice = null,
                )
            }
            onDone()
        }
    }

    fun saveServerUrl(raw: String, onDone: () -> Unit) {
        if (_uiState.value.busy) return
        val normalized = try {
            ApiClient.validateAndNormalizeBaseUrl(raw)
        } catch (_: Throwable) {
            updateUi { it.copy(error = app.getString(R.string.error_https_required)) }
            return
        }
        deviceRefreshJob?.cancel()
        deviceRefreshJob = null
        sessionEngine?.close()
        sessionEngine = null
        lastSessionTarget = null
        lastSessionPin = null
        lastSessionGuest = false
        publishSessionState(null)
        sessionJob?.cancel()
        sessionJob = null
        SessionForegroundService.stop(app)
        updateUi { it.copy(busy = true, error = null, notice = null) }
        viewModelScope.launch {
            runCatching { api.logout() }
            withContext(Dispatchers.IO) {
                api.configure(normalized)
            }
            updateUi {
                it.copy(
                    serverUrl = normalized,
                    loggedIn = false,
                    guestMode = false,
                    user = null,
                    devices = emptyList(),
                    error = null,
                    notice = app.getString(R.string.server_saved_relogin),
                    busy = false,
                )
            }
            onDone()
        }
    }

    fun consumeError() {
        updateUi { it.copy(error = null) }
    }

    fun consumeNotice() {
        updateUi { it.copy(notice = null) }
    }

    fun consumeSessionWarning() {
        sessionEngine?.clearWarning()
        publishSessionState(_sessionState.value?.copy(warning = null))
    }

    fun clearControllerCacheAndRetry() {
        viewModelScope.launch {
            updateUi { it.copy(busy = true) }
            try {
                ensureControllerDevice(forceCreate = true)
                updateUi { it.copy(devices = loadTargetDevices()) }
            } catch (error: Throwable) {
                updateUi { it.copy(error = humanError(error)) }
            } finally {
                updateUi { it.copy(busy = false) }
            }
        }
    }

    fun pingSignaling() {
        viewModelScope.launch {
            val rtt = runCatching { api.pingHealth() }.getOrNull()
            updateUi { it.copy(signalRttMs = rtt) }
        }
    }

    fun updateAccountPreferences(prefs: AccountPreferences) {
        val normalized = prefs.copy(
            themePreset = prefs.themePreset.trim().lowercase().ifBlank { "12t" },
            colorMode = prefs.colorMode.trim().lowercase().ifBlank { "dark" },
            defaultCodec = prefs.defaultCodec.trim().lowercase().ifBlank { "auto" },
            bitrateCapMbps = prefs.bitrateCapMbps.coerceIn(4, 50),
        )
        applyAccountPreferences(normalized)
        if (!_uiState.value.loggedIn) return
        viewModelScope.launch {
            runCatching { api.updatePreferences(normalized) }
                .onSuccess { res ->
                    applyAccountPreferences(res.preferences)
                    updateUi { it.copy(notice = app.getString(R.string.notice_preferences_synced)) }
                }
                .onFailure { err ->
                    updateUi { it.copy(error = humanError(err)) }
                }
        }
    }

    fun toggleFavoriteDevice(device: Device) {
        if (!_uiState.value.loggedIn) return
        viewModelScope.launch {
            runCatching { api.updateDevice(device.id, DevicePatch(favorite = !device.favorite)) }
                .onSuccess { updated ->
                    updateUi { st ->
                        st.copy(devices = st.devices.map { if (it.id == updated.id) updated else it })
                    }
                }
                .onFailure { err ->
                    updateUi { it.copy(error = humanError(err)) }
                }
        }
    }

    fun approveQrLogin(qrIdOrUri: String, onDone: (Boolean) -> Unit = {}) {
        if (!_uiState.value.loggedIn || qrIdOrUri.isBlank()) {
            onDone(false)
            return
        }
        viewModelScope.launch {
            updateUi { it.copy(busy = true, error = null) }
            try {
                api.approveQrAuth(qrIdOrUri)
                updateUi { it.copy(busy = false, notice = app.getString(R.string.notice_qr_approved)) }
                onDone(true)
            } catch (error: Throwable) {
                updateUi { it.copy(busy = false, error = humanError(error)) }
                onDone(false)
            }
        }
    }

    fun updateTouchSettings(sensitivity: Float, haptic: Boolean, biometric: Boolean) {
        secureStore.setTrackpadSensitivity(sensitivity)
        secureStore.setHapticFeedback(haptic)
        secureStore.setBiometricLock(biometric)
        updateUi {
            it.copy(
                trackpadSensitivity = secureStore.trackpadSensitivity,
                hapticFeedback = haptic,
                biometricLock = biometric,
            )
        }
    }

    private fun applyAccountPreferences(prefs: AccountPreferences) {
        secureStore.saveAccountPreferences(prefs)
        _accountPreferences.value = prefs
        updateUi { it.copy(accountPreferences = prefs) }
    }

    private suspend fun completeAccountLogin(user: User) {
        ensureControllerDevice()
        val devices = loadTargetDevices()
        val syncedPrefs = runCatching { api.getPreferences().preferences }.getOrNull()
        if (syncedPrefs != null) {
            applyAccountPreferences(syncedPrefs)
        }
        updateUi {
            it.copy(
                booting = false,
                loggedIn = true,
                guestMode = false,
                user = user,
                devices = devices,
                busy = false,
                error = null,
                serverUrl = api.currentBaseUrl(),
            )
        }
        pingSignaling()
        startDeviceRefreshLoop()
        startAccountSyncLoop()
    }

    private fun startAccountSyncLoop() {
        accountSyncJob?.cancel()
        accountSyncJob = viewModelScope.launch(Dispatchers.IO) {
            var backoffMs = 2_000L
            while (isActive) {
                val state = _uiState.value
                if (!state.loggedIn || state.guestMode || sessionEngine != null) {
                    delay(1_500)
                    continue
                }
                val deviceId = api.currentControllerId()
                if (deviceId.isNullOrBlank()) {
                    delay(2_000)
                    continue
                }
                var socket: SignalSocket? = null
                try {
                    val token = api.signalToken()
                    socket = SignalSocket.connect(api.signalUrl(), token, api.websocketClient())
                    val hello = protocolEnvelope(
                        type = Wire.TYPE_CLIENT_HELLO,
                        deviceId = deviceId,
                        payload = payloadOf(
                            ClientHelloPayload(
                                platform = "android",
                                deviceName = controllerName(),
                                capabilities = listOf("preferences-sync", "presence"),
                            ),
                        ),
                    )
                    if (!socket.send(hello)) {
                        socket.close()
                        delay(backoffMs)
                        continue
                    }
                    backoffMs = 2_000L
                    for (ev in socket.events) {
                        when (ev) {
                            is SignalEvent.Message -> handleAccountSyncMessage(ev.envelope)
                            is SignalEvent.Closed, is SignalEvent.Failed -> break
                        }
                    }
                } catch (_: Throwable) {
                } finally {
                    runCatching { socket?.close() }
                }
                delay(backoffMs)
                backoffMs = minOf(backoffMs * 2L, 30_000L)
            }
        }
    }

    private fun handleAccountSyncMessage(envelope: top.syngnat.deskpeer.core.model.Envelope) {
        when (envelope.type) {
            Wire.TYPE_PREFERENCES_UPDATE -> {
                val elem = envelope.payload ?: return
                val updated = runCatching {
                    Wire.json.decodeFromJsonElement<AccountPreferences>(elem)
                }.getOrNull() ?: return
                applyAccountPreferences(updated)
            }
            Wire.TYPE_PRESENCE_UPDATE -> {
                val elem = envelope.payload ?: return
                val presence = runCatching {
                    Wire.json.decodeFromJsonElement<PresencePayload>(elem)
                }.getOrNull() ?: return
                if (presence.deviceId.isNotBlank()) {
                    updateUi { st ->
                        st.copy(
                            devices = st.devices.map { d ->
                                if (d.id == presence.deviceId) d.copy(online = presence.online) else d
                            },
                        )
                    }
                }
            }
        }
    }

    private fun startDeviceRefreshLoop() {
        deviceRefreshJob?.cancel()
        deviceRefreshJob = viewModelScope.launch {
            while (isActive) {
                delay(10_000)
                val state = _uiState.value
                if (!state.loggedIn || state.guestMode || state.busy || sessionEngine != null) continue
                runCatching { loadTargetDevices() }.onSuccess { devices ->
                    updateUi { it.copy(devices = devices) }
                }
            }
        }
    }

    private suspend fun ensureControllerDevice(forceCreate: Boolean = false) = withContext(Dispatchers.IO) {
        if (!forceCreate) {
            val existing = api.currentControllerId()
            if (existing != null) {
                try {
                    val device = api.getDevice(existing)
                    if (device.publicKey == identity.publicBundle()) {
                        return@withContext
                    }
                } catch (error: ApiException) {
                    if (error.status != 404 && error.status != 403) throw error
                }
            }
        }
        val controller = api.createControllerDevice(
            name = controllerName(),
            platform = "android",
            publicKey = identity.publicBundle(),
        )
        api.saveControllerId(controller.id)
    }

    private suspend fun loadTargetDevices(): List<Device> {
        return api.listDevices().filter { it.role != "controller" }
    }

    fun retrySessionWithTurn() {
        val target = lastSessionTarget ?: return
        launchEngine(target, lastSessionPin, lastSessionGuest, forceTurnOverride = true)
    }

    private fun launchEngine(
        target: Device,
        pin: String?,
        guest: Boolean,
        forceTurnOverride: Boolean? = null,
    ) {
        accountSyncJob?.cancel()
        accountSyncJob = null
        sessionEngine?.close()
        lastSessionTarget = target
        lastSessionPin = pin
        lastSessionGuest = guest
        SessionForegroundService.start(app, target.name)
        val engine = SessionEngine(
            context = app,
            api = api,
            identityManager = identity,
            target = target,
            controllerName = controllerName(),
            pin = pin?.takeIf { it.isNotBlank() },
            guest = guest,
            forceTurn = forceTurnOverride ?: _uiState.value.forceTurn,
            forceSoftwareDecode = _uiState.value.forceSoftwareDecode,
        )
        sessionEngine = engine
        sessionJob?.cancel()
        publishSessionState(engine.state.value)
        sessionJob = viewModelScope.launch {
            engine.state.collect { state ->
                publishSessionState(state)
                if (state.phase == SessionPhase.ENDED || state.phase == SessionPhase.ERROR) {
                    SessionForegroundService.stop(app)
                }
            }
        }
        engine.startAsync()
    }

    private fun controllerName(): String {
        val manufacturer = Build.MANUFACTURER?.takeIf { it.isNotBlank() }?.replaceFirstChar {
            if (it.isLowerCase()) it.titlecase() else it.toString()
        }
        val model = Build.MODEL?.takeIf { it.isNotBlank() } ?: "Android"
        val device = if (manufacturer != null && !model.startsWith(manufacturer, ignoreCase = true)) {
            "$manufacturer $model"
        } else {
            model
        }
        return "$device (controller)"
    }

    private fun humanError(error: Throwable): String {
        if (error is ApiException) {
            return when (error.code) {
                "invalid_credentials" -> app.getString(R.string.error_invalid_credentials)
                "disposable_email" -> app.getString(R.string.error_disposable_email)
                "email_taken" -> app.getString(R.string.error_email_taken)
                "weak_password" -> app.getString(R.string.error_weak_password)
                "invalid_guest_code" -> app.getString(R.string.error_invalid_guest_code)
                "unauthorized", "invalid_refresh_token" -> app.getString(R.string.error_session_expired)
                "registration_disabled" -> app.getString(R.string.error_registration_disabled)
                "rate_limited" -> app.getString(R.string.error_rate_limited)
                else -> app.getString(R.string.error_generic)
            }
        }
        return when (error) {
            is UnknownHostException -> app.getString(R.string.error_network)
            is ConnectException -> app.getString(R.string.error_network)
            is SocketTimeoutException -> app.getString(R.string.error_timeout)
            else -> app.getString(R.string.error_generic)
        }
    }

    override fun onCleared() {
        accountSyncJob?.cancel()
        deviceRefreshJob?.cancel()
        sessionEngine?.close()
        SessionForegroundService.stop(app)
        super.onCleared()
    }
}
