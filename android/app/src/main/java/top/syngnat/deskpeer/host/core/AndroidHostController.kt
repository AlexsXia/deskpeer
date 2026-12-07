package top.syngnat.deskpeer.host.core

import android.content.Context
import android.os.Build
import android.util.Log
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.decodeFromString
import top.syngnat.deskpeer.core.model.ClientHelloPayload
import top.syngnat.deskpeer.core.model.Envelope
import top.syngnat.deskpeer.core.model.IcePayload
import top.syngnat.deskpeer.core.model.Permissions
import top.syngnat.deskpeer.core.model.SessionAcceptPayload
import top.syngnat.deskpeer.core.model.SessionEndPayload
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.model.SessionRequestPayload
import top.syngnat.deskpeer.core.model.SignalPayload
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.model.payloadOf
import top.syngnat.deskpeer.core.model.protocolEnvelope
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.core.net.ApiException
import top.syngnat.deskpeer.core.net.SignalEvent
import top.syngnat.deskpeer.core.net.SignalSocket
import top.syngnat.deskpeer.core.security.HostPinHasher
import top.syngnat.deskpeer.core.security.HostSettings
import top.syngnat.deskpeer.core.security.IdentityManager
import top.syngnat.deskpeer.core.security.SecureStore
import top.syngnat.deskpeer.core.session.resolveActiveTurnMaxKbps
import java.util.concurrent.atomic.AtomicBoolean

enum class AndroidHostStatus {
    OFFLINE,
    CONNECTING,
    ONLINE_STANDBY,
    AWAITING_APPROVAL,
    SESSION_ACTIVE,
    ERROR,
}

data class IncomingHostRequest(
    val sessionId: String,
    val controllerDeviceId: String,
    val controllerName: String,
    val controllerEmail: String,
    val controllerOs: String,
    val sessionKind: String,
    val requestedPermissions: Permissions,
    val expiresAtMs: Long,
)

data class ActiveHostSessionInfo(
    val sessionId: String,
    val controllerDeviceId: String,
    val controllerName: String,
    val sessionKind: String,
    val startedAtMs: Long,
)

data class AndroidHostState(
    val status: AndroidHostStatus = AndroidHostStatus.OFFLINE,
    val shareMode: Boolean = false,
    val hostMode: HostMode = HostMode.ROOTLESS,
    val transport: PrivilegedTransport = PrivilegedTransport.NONE,
    val capabilities: Set<String> = emptySet(),
    val targetDeviceId: String = "",
    val deviceName: String = "",
    val remoteCode: String = "",
    val remoteCodeExpiresAt: Long = 0L,
    val pendingApproval: IncomingHostRequest? = null,
    val activeSession: ActiveHostSessionInfo? = null,
    val screenOffActive: Boolean = false,
    val fallbackReason: String? = null,
    val error: String? = null,
)

/**
 * Coordinates Android Host presence, signaling (`/ws` and `/ws/share`), session authorization
 * (`trusted`, `unattended` PIN, `attended` 30s approval), foreground service lifecycle, and
 * [HostSessionEngine] execution.
 */
class AndroidHostController(
    context: Context,
    private val api: ApiClient,
    private val secureStore: SecureStore,
    private val identityManager: IdentityManager,
    private val backendSelector: HostBackendSelector,
) {
    private val appContext = context.applicationContext
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val hostingActive = AtomicBoolean(false)
    private val lock = Any()

    private val _state = MutableStateFlow(AndroidHostState())
    val state: StateFlow<AndroidHostState> = _state.asStateFlow()

    @Volatile private var activeBackend: AndroidHostBackend? = null
    @Volatile private var signalSocket: SignalSocket? = null
    @Volatile private var activeEngine: HostSessionEngine? = null
    @Volatile private var shareToken: String = ""
    @Volatile private var shareModeActive: Boolean = false
    @Volatile private var targetDeviceId: String = ""
    @Volatile private var hostDeviceName: String = ""

    private var signalLoopJob: Job? = null
    private var approvalDeferred: CompletableDeferred<Pair<Boolean, Permissions?>>? = null
    private var pendingIceSessionId: String? = null
    private val pendingIceBuffer = mutableListOf<IcePayload>()

    init {
        scope.launch {
            HostServiceBus.disconnectRequests.collect {
                if (activeEngine != null) {
                    disconnectActiveSession("notification_stop")
                } else if (hostingActive.get()) {
                    stopHosting()
                }
            }
        }
    }

    fun currentSettings(): HostSettings = secureStore.loadHostSettings()

    fun updateSettings(settings: HostSettings) {
        secureStore.saveHostSettings(settings)
    }

    fun startHosting(
        shareMode: Boolean = false,
        deviceName: String = defaultDeviceName(),
    ) {
        if (!hostingActive.compareAndSet(false, true)) return
        val settings = secureStore.loadHostSettings()
        val selection = backendSelector.select(settings.backendPreference)
        val backend = selection.backend
        if (backend == null) {
            hostingActive.set(false)
            _state.update {
                it.copy(
                    status = AndroidHostStatus.ERROR,
                    fallbackReason = selection.fallbackReason,
                    error = selection.fallbackReason ?: "host_backend_unavailable",
                )
            }
            return
        }
        activeBackend = backend
        shareModeActive = shareMode
        hostDeviceName = deviceName.trim().ifEmpty { defaultDeviceName() }
        _state.value = AndroidHostState(
            status = AndroidHostStatus.CONNECTING,
            shareMode = shareMode,
            hostMode = backend.mode,
            transport = backend.transport,
            capabilities = backend.capabilities,
            deviceName = hostDeviceName,
            fallbackReason = selection.fallbackReason,
        )
        HostForegroundService.start(appContext, standby = true)
        signalLoopJob?.cancel()
        signalLoopJob = scope.launch { runSignalingLoop(backend, shareMode, hostDeviceName) }
    }

    fun stopHosting() {
        hostingActive.set(false)
        approvalDeferred?.complete(false to null)
        approvalDeferred = null
        signalLoopJob?.cancel()
        signalLoopJob = null
        teardownActiveSession(reason = "host_stopped", applyAutoLock = false)
        signalSocket?.close()
        signalSocket = null
        val prevBackend = activeBackend
        activeBackend = null
        if (prevBackend != null) {
            scope.launch {
                runCatching { prevBackend.stopAudio() }
                runCatching { prevBackend.stopVideo() }
            }
        }
        shareToken = ""
        HostForegroundService.stop(appContext)
        _state.value = AndroidHostState(status = AndroidHostStatus.OFFLINE)
    }

    fun refreshRemoteCode() {
        if (!hostingActive.get()) return
        scope.launch {
            runCatching {
                val resp = if (shareModeActive) {
                    val tok = shareToken.takeIf { it.isNotBlank() } ?: error("share_token_missing")
                    api.shareCreateCode(tok)
                } else {
                    val devId = targetDeviceId.takeIf { it.isNotBlank() } ?: error("target_device_missing")
                    api.createGuestCodeForTarget(devId)
                }
                _state.update { it.copy(remoteCode = resp.code, remoteCodeExpiresAt = resp.expiresAt, error = null) }
            }.onFailure { err ->
                Log.w(TAG, "refreshRemoteCode failed", err)
                _state.update { it.copy(error = err.message ?: "code_refresh_failed") }
            }
        }
    }

    fun approveIncomingSession(overridePermissions: Permissions? = null) {
        approvalDeferred?.complete(true to overridePermissions)
    }

    fun rejectIncomingSession() {
        approvalDeferred?.complete(false to null)
    }

    fun disconnectActiveSession(reason: String = "host_disconnected") {
        val engine = activeEngine ?: return
        val sid = engine.sessionId
        val ctrlId = engine.controllerDeviceId
        scope.launch {
            sendEnvelope(
                protocolEnvelope(
                    type = Wire.TYPE_SESSION_END,
                    sessionId = sid,
                    deviceId = targetDeviceId,
                    targetDeviceId = ctrlId,
                    payload = payloadOf(SessionEndPayload(reason)),
                ),
            )
        }
        teardownActiveSession(reason = reason, applyAutoLock = true)
    }

    fun setScreenOff(enabled: Boolean): Boolean = activeEngine?.setScreenOff(enabled) ?: false

    fun close() {
        stopHosting()
        scope.cancel()
    }

    private suspend fun runSignalingLoop(backend: AndroidHostBackend, shareMode: Boolean, name: String) {
        var backoffMs = 2_000L
        while (scope.isActive && hostingActive.get()) {
            try {
                val token = ensureRegisteredAndToken(shareMode, name)
                val ws = SignalSocket.connect(api.hostSignalUrl(shareMode), token, api.websocketClient())
                signalSocket = ws
                backoffMs = 2_000L
                val arch = Build.SUPPORTED_ABIS.firstOrNull()?.takeIf { it.isNotBlank() } ?: "arm64-v8a"
                ws.send(
                    protocolEnvelope(
                        type = Wire.TYPE_CLIENT_HELLO,
                        deviceId = targetDeviceId,
                        payload = payloadOf(
                            ClientHelloPayload(
                                platform = "android",
                                deviceName = name,
                                capabilities = backend.capabilities.sorted(),
                                hostMode = backend.mode.wireValue,
                                arch = arch,
                            ),
                        ),
                    ),
                )
                _state.update {
                    it.copy(
                        status = if (activeEngine != null) AndroidHostStatus.SESSION_ACTIVE else AndroidHostStatus.ONLINE_STANDBY,
                        targetDeviceId = targetDeviceId,
                        error = null,
                    )
                }
                for (event in ws.events) {
                    if (!hostingActive.get()) break
                    when (event) {
                        is SignalEvent.Message -> handleEnvelope(event.envelope, backend, shareMode)
                        is SignalEvent.Closed -> break
                        is SignalEvent.Failed -> throw event.error
                    }
                }
            } catch (cancel: CancellationException) {
                throw cancel
            } catch (err: Throwable) {
                Log.w(TAG, "host signaling loop interrupted", err)
                _state.update { it.copy(status = AndroidHostStatus.CONNECTING, error = err.message) }
            } finally {
                signalSocket?.close()
                signalSocket = null
            }
            if (hostingActive.get()) {
                delay(backoffMs)
                backoffMs = (backoffMs * 2).coerceAtMost(20_000L)
            }
        }
    }

    private suspend fun ensureRegisteredAndToken(shareMode: Boolean, name: String): String {
        val pubKey = identityManager.targetPublicBundle()
        if (shareMode) {
            if (shareToken.isBlank() || targetDeviceId.isBlank()) {
                val reg = api.shareRegister(name = name, platform = "android", publicKey = pubKey)
                shareToken = reg.token
                targetDeviceId = reg.deviceId
                secureStore.saveShareDeviceId(reg.deviceId)
                val codeResp = api.shareCreateCode(reg.token)
                _state.update { it.copy(remoteCode = codeResp.code, remoteCodeExpiresAt = codeResp.expiresAt) }
            }
            return shareToken
        }
        val storedId = api.currentTargetId()?.trim().orEmpty()
        val verifiedId = if (storedId.isNotEmpty()) {
            runCatching { api.getDevice(storedId) }
                .getOrNull()
                ?.takeIf { it.role.equals("target", ignoreCase = true) && it.publicKey == pubKey }
                ?.id
        } else {
            null
        }
        if (verifiedId != null) {
            targetDeviceId = verifiedId
        } else {
            val created = api.createTargetDevice(name = name, platform = "android", publicKey = pubKey)
            targetDeviceId = created.id
            api.saveTargetId(created.id)
        }
        return api.accountSignalToken()
    }

    private fun handleEnvelope(env: Envelope, backend: AndroidHostBackend, shareMode: Boolean) {
        when (env.type) {
            Wire.TYPE_PING -> scope.launch { sendEnvelope(protocolEnvelope(Wire.TYPE_PONG, deviceId = targetDeviceId)) }
            Wire.TYPE_SESSION_REQUEST -> scope.launch { handleSessionRequest(env, backend, shareMode) }
            Wire.TYPE_SIGNAL_OFFER -> {
                val offer = decode<SignalPayload>(env) ?: return
                val engine = activeEngine?.takeIf { it.sessionId == env.sessionId } ?: return
                engine.acceptOffer(offer)
                flushBufferedIce(engine)
            }
            Wire.TYPE_SIGNAL_ICE -> {
                val ice = decode<IcePayload>(env) ?: return
                val engine = activeEngine?.takeIf { it.sessionId == env.sessionId }
                if (engine != null) {
                    engine.addRemoteIce(ice)
                } else synchronized(lock) {
                    if (pendingIceSessionId != env.sessionId) {
                        pendingIceSessionId = env.sessionId
                        pendingIceBuffer.clear()
                    }
                    if (pendingIceBuffer.size < 64) pendingIceBuffer += ice
                }
            }
            Wire.TYPE_SESSION_END -> {
                if (activeEngine?.sessionId == env.sessionId) {
                    val end = decode<SessionEndPayload>(env)
                    teardownActiveSession(reason = end?.reason ?: "remote_ended", applyAutoLock = true)
                }
            }
        }
    }

    private suspend fun handleSessionRequest(env: Envelope, backend: AndroidHostBackend, shareMode: Boolean) {
        val sessionId = env.sessionId?.trim().orEmpty()
        val controllerId = env.deviceId?.trim().orEmpty()
        val req = decode<SessionRequestPayload>(env) ?: return
        if (sessionId.isEmpty() || controllerId.isEmpty()) return

        val kind = SessionKind.normalize(req.sessionKind)
        if (kind == SessionKind.AGENT) {
            sendReject(sessionId, controllerId, "agent_cli_unsupported")
            return
        }
        if (kind == SessionKind.SHELL && Wire.CAPABILITY_SHELL !in backend.capabilities) {
            sendReject(sessionId, controllerId, "shell_unsupported")
            return
        }
        val settings = secureStore.loadHostSettings()
        val requestedPerms = effectivePermissions(kind, req.requestedPermissions, backend.capabilities)
        val authorizedPerms: Permissions? = when (req.mode.trim().lowercase()) {
            Wire.MODE_TRUSTED -> {
                if (!shareMode && settings.allowTrustedSameAccount) requestedPerms
                else awaitAttendedApproval(sessionId, controllerId, req, kind, requestedPerms)
            }
            Wire.MODE_UNATTENDED -> {
                val allowed = settings.hasUnattendedPin && (!shareMode || settings.allowExternalPin)
                val encoded = req.unattended?.trim().orEmpty()
                if (!allowed || encoded.isEmpty()) {
                    sendReject(sessionId, controllerId, "unattended_disabled")
                    return
                }
                val ctx = identityManager.sessionContext(sessionId, controllerId, targetDeviceId)
                val decryptedPin = runCatching { identityManager.decryptUnattendedPin(encoded, ctx) }.getOrNull()
                if (decryptedPin == null || !HostPinHasher.verifyPin(decryptedPin, settings.unattendedPinHash, settings.unattendedPinSalt)) {
                    sendReject(sessionId, controllerId, "invalid_pin")
                    return
                }
                requestedPerms
            }
            else -> awaitAttendedApproval(sessionId, controllerId, req, kind, requestedPerms)
        }
        if (authorizedPerms == null) {
            sendReject(sessionId, controllerId, "rejected")
            return
        }
        val isDesktop = kind == SessionKind.DESKTOP && authorizedPerms.screen
        if (isDesktop && backend.mode == HostMode.ROOTLESS && !backend.isReady()) {
            sendReject(sessionId, controllerId, "screen_capture_permission_required")
            return
        }
        startAcceptedSession(sessionId, controllerId, req, kind, authorizedPerms, backend, shareMode, settings)
    }

    private suspend fun awaitAttendedApproval(
        sessionId: String,
        controllerId: String,
        req: SessionRequestPayload,
        kind: String,
        requestedPerms: Permissions,
    ): Permissions? {
        val deferred = CompletableDeferred<Pair<Boolean, Permissions?>>()
        approvalDeferred?.complete(false to null)
        approvalDeferred = deferred
        val expiresAt = System.currentTimeMillis() + APPROVAL_TIMEOUT_MS
        _state.update {
            it.copy(
                status = AndroidHostStatus.AWAITING_APPROVAL,
                pendingApproval = IncomingHostRequest(
                    sessionId = sessionId,
                    controllerDeviceId = controllerId,
                    controllerName = req.controllerName?.ifBlank { controllerId } ?: controllerId,
                    controllerEmail = req.controllerEmail.orEmpty(),
                    controllerOs = req.controllerOs.orEmpty(),
                    sessionKind = kind,
                    requestedPermissions = requestedPerms,
                    expiresAtMs = expiresAt,
                ),
            )
        }
        val decision = withTimeoutOrNull(APPROVAL_TIMEOUT_MS) { deferred.await() }
        if (approvalDeferred === deferred) approvalDeferred = null
        _state.update { current ->
            val stillMine = current.pendingApproval?.sessionId == sessionId
            val nextPending = if (stillMine) null else current.pendingApproval
            val nextStatus = when {
                nextPending != null -> AndroidHostStatus.AWAITING_APPROVAL
                activeEngine != null -> AndroidHostStatus.SESSION_ACTIVE
                else -> AndroidHostStatus.ONLINE_STANDBY
            }
            current.copy(
                pendingApproval = nextPending,
                status = nextStatus,
            )
        }
        val (approved, overridePerms) = decision ?: return null
        return if (approved) overridePerms ?: requestedPerms else null
    }

    private suspend fun startAcceptedSession(
        sessionId: String,
        controllerId: String,
        req: SessionRequestPayload,
        kind: String,
        permissions: Permissions,
        backend: AndroidHostBackend,
        shareMode: Boolean,
        settings: HostSettings,
    ) {
        teardownActiveSession(reason = "replaced_by_new_session", applyAutoLock = false)
        val ice = try {
            if (shareMode) api.shareIce(shareToken) else api.accountIce()
        } catch (err: ApiException) {
            sendReject(sessionId, controllerId, err.code.ifBlank { "ice_unavailable" })
            return
        } catch (err: Throwable) {
            sendReject(sessionId, controllerId, "ice_unavailable")
            return
        }
        val forceTurn = req.transport.equals("turn", ignoreCase = true)
        val relayCapKbps = if (forceTurn) resolveActiveTurnMaxKbps(ice, req.turnHost.orEmpty()) else 0
        val isDesktop = kind == SessionKind.DESKTOP && permissions.screen
        val controllerName = req.controllerName?.takeIf { it.isNotBlank() } ?: controllerId

        val needMediaProjection = isDesktop && backend.mode == HostMode.ROOTLESS
        val promoted = HostForegroundService.startAndAwait(
            context = appContext,
            controllerName = controllerName,
            mediaProjection = needMediaProjection,
            audioCapture = isDesktop && permissions.audioSystem,
            standby = false,
        )
        if (needMediaProjection && !promoted) {
            sendReject(sessionId, controllerId, "foreground_service_promotion_failed")
            return
        }
        val engine = HostSessionEngine(
            context = appContext,
            backend = backend,
            identityManager = identityManager,
            sessionId = sessionId,
            localDeviceId = targetDeviceId,
            controllerDeviceId = controllerId,
            controllerPublicKey = req.controllerPublicKey,
            deviceName = hostDeviceName,
            sessionKind = kind,
            permissions = permissions,
            iceCredentials = ice,
            forceTurn = forceTurn,
            relayCapKbps = relayCapKbps,
            defaultScreenOff = settings.defaultScreenOff,
            allowRootSystemFs = {
                backend.mode == HostMode.PRIVILEGED &&
                    backend.transport == PrivilegedTransport.ROOT_SU &&
                    secureStore.loadHostSettings().allowRootSystemFs
            },
            onSendSignalAnswer = { answer ->
                scope.launch {
                    sendEnvelope(
                        protocolEnvelope(
                            type = Wire.TYPE_SIGNAL_ANSWER,
                            sessionId = sessionId,
                            deviceId = targetDeviceId,
                            targetDeviceId = controllerId,
                            payload = payloadOf(answer),
                        ),
                    )
                }
            },
            onSendIce = { cand ->
                scope.launch {
                    sendEnvelope(
                        protocolEnvelope(
                            type = Wire.TYPE_SIGNAL_ICE,
                            sessionId = sessionId,
                            deviceId = targetDeviceId,
                            targetDeviceId = controllerId,
                            payload = payloadOf(cand),
                        ),
                    )
                }
            },
            onStateChanged = { st ->
                if (st == HostSessionState.CONNECTED) {
                    _state.update { it.copy(status = AndroidHostStatus.SESSION_ACTIVE) }
                }
            },
            onScreenOffChanged = { active ->
                _state.update { it.copy(screenOffActive = active) }
            },
            onEnded = { reason ->
                if (activeEngine?.sessionId == sessionId) {
                    teardownActiveSession(reason = reason, applyAutoLock = true)
                }
            },
        )
        activeEngine = engine
        _state.update {
            it.copy(
                status = AndroidHostStatus.SESSION_ACTIVE,
                activeSession = ActiveHostSessionInfo(
                    sessionId = sessionId,
                    controllerDeviceId = controllerId,
                    controllerName = controllerName,
                    sessionKind = kind,
                    startedAtMs = System.currentTimeMillis(),
                ),
            )
        }
        sendEnvelope(
            protocolEnvelope(
                type = Wire.TYPE_SESSION_ACCEPT,
                sessionId = sessionId,
                deviceId = targetDeviceId,
                targetDeviceId = controllerId,
                payload = payloadOf(
                    SessionAcceptPayload(
                        accepted = true,
                        headless = !isDesktop,
                        sessionKind = kind,
                        videoCodecs = if (isDesktop) listOf("vp9", "vp8") else null,
                        videoCodec = if (isDesktop) "vp9" else null,
                        capabilities = backend.capabilities.sorted(),
                        hostMode = backend.mode.wireValue,
                    ),
                ),
            ),
        )
    }

    private fun teardownActiveSession(reason: String, applyAutoLock: Boolean) {
        val engine = activeEngine
        activeEngine = null
        engine?.close(reason)
        val backend = activeBackend
        if (backend != null && backend.isScreenOff()) {
            runCatching { backend.setScreenOff(false) }
        }
        if (applyAutoLock && engine != null && secureStore.loadHostSettings().autoLockOnDisconnect) {
            scope.launch { runCatching { backend?.performSystemAction(Wire.SYSTEM_ACTION_SCREEN_LOCK) } }
        }
        if (hostingActive.get()) {
            HostForegroundService.start(appContext, standby = true)
            _state.update {
                it.copy(
                    status = AndroidHostStatus.ONLINE_STANDBY,
                    activeSession = null,
                    screenOffActive = false,
                )
            }
        }
    }

    private fun effectivePermissions(kind: String, requested: Permissions?, caps: Set<String>): Permissions {
        val base = when (kind) {
            SessionKind.FILES -> Permissions.filesOnly()
            SessionKind.SHELL -> Permissions.shellOnly()
            else -> requested ?: Permissions(screen = true, mouse = true, keyboard = true, clipboard = true, files = true)
        }
        return base.copy(
            clipboard = base.clipboard && Wire.CAPABILITY_CLIPBOARD in caps,
            clipboardFiles = false,
            files = base.files && Wire.CAPABILITY_FILES in caps,
            audioSystem = base.audioSystem && Wire.CAPABILITY_AUDIO in caps,
            audioMic = false,
            terminal = base.terminal && Wire.CAPABILITY_SHELL in caps,
            agentCli = false,
        )
    }

    private fun flushBufferedIce(engine: HostSessionEngine) {
        val queued = synchronized(lock) {
            if (pendingIceSessionId == engine.sessionId) {
                pendingIceBuffer.toList().also { pendingIceBuffer.clear() }
            } else {
                emptyList()
            }
        }
        queued.forEach(engine::addRemoteIce)
    }

    private suspend fun sendReject(sessionId: String, controllerId: String, reason: String) {
        sendEnvelope(
            protocolEnvelope(
                type = Wire.TYPE_SESSION_REJECT,
                sessionId = sessionId,
                deviceId = targetDeviceId,
                targetDeviceId = controllerId,
                payload = payloadOf(SessionAcceptPayload(accepted = false, reason = reason)),
            ),
        )
    }

    private suspend fun sendEnvelope(envelope: Envelope) {
        runCatching { signalSocket?.send(envelope) }
    }

    private inline fun <reified T> decode(env: Envelope): T? {
        val payload = env.payload ?: return null
        return runCatching { Wire.json.decodeFromString<T>(payload.toString()) }.getOrNull()
    }

    private fun defaultDeviceName(): String =
        listOf(Build.MANUFACTURER, Build.MODEL)
            .mapNotNull { it?.trim()?.takeIf(String::isNotEmpty) }
            .distinct()
            .joinToString(" ")
            .ifBlank { "Android Host" }

    private companion object {
        const val TAG = "DeskPeerHostCtrl"
        const val APPROVAL_TIMEOUT_MS = 30_000L
    }
}
