package top.syngnat.deskpeer.host.core

import android.content.Context
import android.util.Log
import android.view.Surface
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import org.webrtc.DataChannel
import org.webrtc.DefaultVideoEncoderFactory
import org.webrtc.EglBase
import org.webrtc.IceCandidate
import org.webrtc.MediaConstraints
import org.webrtc.MediaStream
import org.webrtc.MediaStreamTrack
import org.webrtc.PeerConnection
import org.webrtc.PeerConnectionFactory
import org.webrtc.RtpParameters
import org.webrtc.RtpReceiver
import org.webrtc.RtpSender
import org.webrtc.RtpTransceiver
import org.webrtc.SdpObserver
import org.webrtc.SessionDescription
import org.webrtc.SoftwareVideoDecoderFactory
import org.webrtc.SurfaceTextureHelper
import org.webrtc.VideoCapturer
import org.webrtc.VideoSource
import org.webrtc.VideoTrack
import top.syngnat.deskpeer.core.model.ControlMessage
import top.syngnat.deskpeer.core.model.IceCredentials
import top.syngnat.deskpeer.core.model.IcePayload
import top.syngnat.deskpeer.core.model.Permissions
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.model.SignalPayload
import top.syngnat.deskpeer.core.model.VideoSettings
import top.syngnat.deskpeer.core.security.IdentityManager
import top.syngnat.deskpeer.core.session.IceIpv6Policy
import top.syngnat.deskpeer.core.session.WebRtcRuntime
import top.syngnat.deskpeer.core.session.buildIceServerSpecs
import top.syngnat.deskpeer.core.session.isFakeIpIceCandidate
import top.syngnat.deskpeer.core.session.isLoopbackOrUnspecifiedIceCandidate
import top.syngnat.deskpeer.core.session.turnVideoPayloadCapKbps
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

enum class HostSessionState { NEGOTIATING, CONNECTED, ENDED }

/**
 * WebRTC Answerer hosting a single remote-control, file-transfer, or remote-shell session on Android.
 */
class HostSessionEngine(
    context: Context,
    private val backend: AndroidHostBackend,
    private val identityManager: IdentityManager,
    val sessionId: String,
    private val localDeviceId: String,
    val controllerDeviceId: String,
    private val controllerPublicKey: String?,
    deviceName: String,
    sessionKind: String,
    permissions: Permissions,
    private val iceCredentials: IceCredentials,
    private val forceTurn: Boolean,
    private val relayCapKbps: Int,
    defaultScreenOff: Boolean,
    allowRootSystemFs: () -> Boolean = { false },
    private val onSendSignalAnswer: (SignalPayload) -> Unit,
    private val onSendIce: (IcePayload) -> Unit,
    private val onStateChanged: (HostSessionState) -> Unit,
    private val onScreenOffChanged: (Boolean) -> Unit,
    private val onEnded: (String) -> Unit,
) {
    private val appContext = context.applicationContext
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val executor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "deskpeer-host-rtc").apply { isDaemon = true }
    }
    private val lock = Any()
    private val closed = AtomicBoolean(false)
    private val normalizedKind = SessionKind.normalize(sessionKind)
    private val isDesktopSession = normalizedKind == SessionKind.DESKTOP && permissions.screen

    private var eglBase: EglBase? = null
    private var factory: PeerConnectionFactory? = null
    private var peer: PeerConnection? = null
    private var videoSource: VideoSource? = null
    private var surfaceHelper: SurfaceTextureHelper? = null
    private var capturer: VideoCapturer? = null
    private val videoTracks = mutableMapOf<String, VideoTrack>()
    private val videoSenders = mutableMapOf<String, RtpSender>()

    private var remoteDescSet = false
    private var answerSent = false
    private val pendingRemoteIce = mutableListOf<IceCandidate>()
    private val pendingLocalIce = mutableListOf<IcePayload>()

    @Volatile private var currentDisplay: HostDisplayInfo = backend.currentDisplayInfo()
    @Volatile private var factorySupportedCodecs: List<String> = listOf("vp9", "vp8")
    @Volatile private var activeCodecs: List<String> = listOf("vp9", "vp8")
    @Volatile private var activeCodec: String = "vp9"
    @Volatile private var activeVideoConfig: HostVideoConfig = HostVideoEncoderFilter.normalizeVideoTarget(
        display = currentDisplay, reqWidth = 0, reqHeight = 0, reqFps = 30, codec = "vp9", maxBitrateKbps = 0,
    )
    @Volatile private var requestedShortSide: Int = 0
    @Volatile private var requestedBitrateKbps: Int = 0

    private val router = HostDataChannelRouter(
        appContext = appContext,
        scope = scope,
        backend = backend,
        deviceName = deviceName,
        normalizedKind = normalizedKind,
        isDesktopSession = isDesktopSession,
        permissions = permissions,
        defaultScreenOff = defaultScreenOff,
        allowRootSystemFs = allowRootSystemFs,
        currentDisplayProvider = { currentDisplay },
        onVideoSettings = ::applyRemoteVideoSettings,
        onRequestMonitorsAndVideoStatus = ::sendMonitorsAndVideoStatus,
        onScreenOffChanged = onScreenOffChanged,
    )

    fun acceptOffer(offer: SignalPayload) {
        if (closed.get()) return
        val pubKey = controllerPublicKey?.trim().orEmpty()
        if (pubKey.isNotEmpty() && identityManager.hasEd25519PublicKey(pubKey)) {
            val sig = offer.fingerprintSignature?.trim().orEmpty()
            val ok = sig.isNotEmpty() && identityManager.verifySdpFingerprint(
                publicBundle = pubKey,
                sessionId = sessionId,
                fromDeviceId = controllerDeviceId,
                toDeviceId = localDeviceId,
                role = "offer",
                sdp = offer.sdp,
                signature = sig,
            )
            if (!ok) {
                close("offer_signature_invalid")
                return
            }
        }
        postRtc {
            if (closed.get()) return@postRtc
            runCatching { setupPeerAndAnswer(offer.sdp) }
                .onFailure { err ->
                    Log.w(TAG, "acceptOffer failed", err)
                    close(err.message ?: "offer_failed")
                }
        }
    }

    fun addRemoteIce(payload: IcePayload) {
        val raw = payload.candidate.trim()
        if (closed.get() || raw.isEmpty()) return
        if (isFakeIpIceCandidate(raw) || isLoopbackOrUnspecifiedIceCandidate(raw) || IceIpv6Policy.isDisallowedIpv6Candidate(raw)) {
            return
        }
        val cand = IceCandidate(payload.sdpMid, payload.sdpMLineIndex, IceIpv6Policy.prioritizeIceCandidateSdp(raw))
        postRtc {
            val ready = synchronized(lock) {
                if (!remoteDescSet) {
                    pendingRemoteIce += cand
                    false
                } else {
                    true
                }
            }
            if (ready) peer?.addIceCandidate(cand)
        }
    }

    fun setScreenOff(enabled: Boolean): Boolean = router.setScreenOff(enabled)

    fun close(reason: String = "closed") {
        if (!closed.compareAndSet(false, true)) return
        router.stopSubsystems()
        if (backend.isScreenOff()) {
            runCatching { backend.setScreenOff(false) }
            onScreenOffChanged(false)
        }
        cleanupScope.launch(NonCancellable) { runCatching { backend.stopVideo() } }
        executor.execute {
            runCatching { capturer?.stopCapture() }
            runCatching { capturer?.dispose() }
            capturer = null
            runCatching { surfaceHelper?.dispose() }
            surfaceHelper = null
            videoTracks.values.forEach { runCatching { it.dispose() } }
            videoTracks.clear()
            videoSenders.clear()
            runCatching { videoSource?.dispose() }
            videoSource = null
            router.closeChannelsOnRtcThread()
            runCatching { peer?.close() }
            runCatching { peer?.dispose() }
            peer = null
            runCatching { factory?.dispose() }
            factory = null
            runCatching { eglBase?.release() }
            eglBase = null
            executor.shutdown()
        }
        scope.cancel()
        onStateChanged(HostSessionState.ENDED)
        onEnded(reason)
    }

    private fun setupPeerAndAnswer(rawOfferSdp: String) {
        WebRtcRuntime.initialize(appContext)
        val egl = EglBase.create().also { eglBase = it }
        val encoderFactory = backend.videoEncoderFactory(egl.eglBaseContext)
            ?: HostVideoEncoderFilter(DefaultVideoEncoderFactory(egl.eglBaseContext, true, true))
        val supported = HostVideoEncoderFilter.probeSupportedCodecs(encoderFactory)
        factorySupportedCodecs = supported
        activeCodecs = supported

        val pcFactory = PeerConnectionFactory.builder()
            .setOptions(PeerConnectionFactory.Options())
            .setVideoEncoderFactory(encoderFactory)
            .setVideoDecoderFactory(SoftwareVideoDecoderFactory())
            .createPeerConnectionFactory()
        factory = pcFactory

        val iceServers = buildIceServerSpecs(iceCredentials, forceTurn).map { spec ->
            PeerConnection.IceServer.builder(spec.urls).apply {
                if (spec.username.isNotBlank()) setUsername(spec.username).setPassword(spec.credential)
            }.createIceServer()
        }
        val rtcConfig = PeerConnection.RTCConfiguration(iceServers).apply {
            sdpSemantics = PeerConnection.SdpSemantics.UNIFIED_PLAN
            bundlePolicy = PeerConnection.BundlePolicy.MAXBUNDLE
            rtcpMuxPolicy = PeerConnection.RtcpMuxPolicy.REQUIRE
            continualGatheringPolicy = PeerConnection.ContinualGatheringPolicy.GATHER_CONTINUALLY
            disableIPv6OnWifi = false
            maxIPv6Networks = 8
            iceTransportsType = if (forceTurn) PeerConnection.IceTransportsType.RELAY else PeerConnection.IceTransportsType.ALL
        }
        val pc = pcFactory.createPeerConnection(rtcConfig, peerObserver) ?: error("createPeerConnection failed")
        peer = pc

        val filteredOffer = IceIpv6Policy.prioritizeAndFilterSdp(rawOfferSdp, forceRelay = false, p2pOnly = !forceTurn)
        val offerCodecs = HostVideoEncoderFilter.parseOfferVideoCodecs(filteredOffer)
        pc.setRemoteDescription(
            simpleSdpObserver(
                onSetSuccess = { postRtc { onRemoteOfferApplied(pc, pcFactory, offerCodecs) } },
                onSetFailure = { close("set_remote_offer_failed: $it") },
            ),
            SessionDescription(SessionDescription.Type.OFFER, filteredOffer),
        )
    }

    private fun onRemoteOfferApplied(pc: PeerConnection, pcFactory: PeerConnectionFactory, offerCodecs: List<String>) {
        if (closed.get()) return
        val queuedIce = synchronized(lock) {
            remoteDescSet = true
            pendingRemoteIce.toList().also { pendingRemoteIce.clear() }
        }
        queuedIce.forEach { pc.addIceCandidate(it) }
        if (isDesktopSession) attachVideoTracks(pc, pcFactory, offerCodecs)
        pc.createAnswer(
            simpleSdpObserver(
                onCreateSuccess = { desc -> postRtc { applyLocalAnswer(pc, desc) } },
                onCreateFailure = { close("create_answer_failed: $it") },
            ),
            MediaConstraints(),
        )
    }

    private fun attachVideoTracks(pc: PeerConnection, pcFactory: PeerConnectionFactory, offerCodecs: List<String>) {
        val source = pcFactory.createVideoSource(true).also { videoSource = it }
        val videoTransceivers = pc.transceivers.filter { it.mediaType == MediaStreamTrack.MediaType.MEDIA_TYPE_VIDEO }
        val negotiated = mutableListOf<String>()
        videoTransceivers.forEachIndexed { idx, transceiver ->
            val offered = offerCodecs.getOrNull(idx)?.trim()?.lowercase().orEmpty()
            val codec = HostVideoEncoderFilter.intersectOfferedCodec(offered, factorySupportedCodecs)
            if (codec == null) {
                transceiver.direction = RtpTransceiver.RtpTransceiverDirection.INACTIVE
                return@forEachIndexed
            }
            val track = pcFactory.createVideoTrack("deskpeer-video-$codec", source).apply { setEnabled(true) }
            transceiver.direction = RtpTransceiver.RtpTransceiverDirection.SEND_ONLY
            transceiver.sender.setTrack(track, false)
            videoTracks[codec] = track
            videoSenders[codec] = transceiver.sender
            negotiated += codec
        }
        if (negotiated.isNotEmpty()) {
            activeCodecs = negotiated.distinct()
            activeCodec = HostVideoEncoderFilter.selectDefaultCodec(activeCodecs)
            activeVideoConfig = HostVideoEncoderFilter.normalizeVideoTarget(
                display = currentDisplay, reqWidth = 0, reqHeight = 0, reqFps = 30,
                codec = activeCodec, maxBitrateKbps = effectiveMaxBitrateKbps(),
            )
            applyVideoSenderParameters()
            startVideoCapture(source, activeVideoConfig)
        }
    }

    private fun startVideoCapture(source: VideoSource, config: HostVideoConfig) {
        val eglContext = eglBase?.eglBaseContext
        val sink = object : HostVideoSink {
            override fun onDisplayChanged(info: HostDisplayInfo) {
                currentDisplay = info
                val updated = HostVideoEncoderFilter.normalizeVideoTarget(
                    display = info, reqWidth = requestedShortSide, reqHeight = requestedShortSide,
                    reqFps = activeVideoConfig.fps, codec = activeCodec, maxBitrateKbps = effectiveMaxBitrateKbps(),
                )
                activeVideoConfig = updated
                postRtc {
                    runCatching { capturer?.changeCaptureFormat(updated.width, updated.height, updated.fps) }
                    runCatching { videoSource?.adaptOutputFormat(updated.width, updated.height, updated.fps) }
                    sendMonitorsAndVideoStatus()
                }
                scope.launch { runCatching { backend.reconfigureVideo(updated) } }
            }

            override fun onSurfaceRequested(width: Int, height: Int, dpi: Int): Surface? = null
            override fun onEncodedFrame(frame: EncodedVideoFrame) = Unit
            override fun onFatalError(reason: String) {
                router.sendControl(ControlMessage(type = "error", code = "video_failed", message = reason))
                close(reason)
            }
        }
        scope.launch {
            val cap = runCatching { backend.startVideo(config, sink, eglContext) }.getOrNull()
            if (cap == null || closed.get()) {
                if (!closed.get()) close("video_capture_unavailable")
                return@launch
            }
            postRtc {
                if (closed.get()) {
                    runCatching { cap.dispose() }
                    return@postRtc
                }
                val helper = SurfaceTextureHelper.create("DeskPeerHostCap", eglContext).also { surfaceHelper = it }
                capturer = cap
                cap.initialize(helper, appContext, source.capturerObserver)
                cap.startCapture(config.width, config.height, config.fps)
                runCatching { source.adaptOutputFormat(config.width, config.height, config.fps) }
                sendMonitorsAndVideoStatus()
            }
        }
    }

    private fun applyRemoteVideoSettings(vs: VideoSettings) {
        if (!isDesktopSession) return
        val nextCodec = HostVideoEncoderFilter.selectDefaultCodec(activeCodecs, vs.codec)
        activeCodec = nextCodec
        if (vs.width > 0 && vs.height > 0) requestedShortSide = minOf(vs.width, vs.height)
        if (vs.maxBitrateKbps != null && vs.maxBitrateKbps > 0) requestedBitrateKbps = vs.maxBitrateKbps
        val nextCfg = HostVideoEncoderFilter.normalizeVideoTarget(
            display = currentDisplay, reqWidth = vs.width, reqHeight = vs.height, reqFps = vs.fps,
            codec = nextCodec, maxBitrateKbps = effectiveMaxBitrateKbps(),
        )
        activeVideoConfig = nextCfg
        postRtc {
            applyVideoSenderParameters()
            runCatching { capturer?.changeCaptureFormat(nextCfg.width, nextCfg.height, nextCfg.fps) }
            runCatching { videoSource?.adaptOutputFormat(nextCfg.width, nextCfg.height, nextCfg.fps) }
            sendMonitorsAndVideoStatus()
        }
        scope.launch { runCatching { backend.reconfigureVideo(nextCfg) } }
    }

    private fun applyLocalAnswer(pc: PeerConnection, desc: SessionDescription) {
        if (closed.get()) return
        pc.setLocalDescription(
            simpleSdpObserver(
                onSetSuccess = {
                    val outgoingSdp = IceIpv6Policy.prioritizeAndFilterSdp(desc.description, forceRelay = forceTurn, p2pOnly = !forceTurn)
                    val answeredCodecs = HostVideoEncoderFilter.resolveAnsweredCodecs(outgoingSdp, activeCodecs)
                    if (answeredCodecs.isNotEmpty()) {
                        activeCodecs = answeredCodecs
                        if (activeCodec !in answeredCodecs) {
                            activeCodec = HostVideoEncoderFilter.selectDefaultCodec(answeredCodecs)
                            postRtc { applyVideoSenderParameters() }
                        }
                    }
                    val sig = runCatching {
                        identityManager.signTargetSdpFingerprint(sessionId, localDeviceId, controllerDeviceId, "answer", outgoingSdp)
                    }.getOrNull()
                    onSendSignalAnswer(SignalPayload(type = "answer", sdp = outgoingSdp, fingerprintSignature = sig))
                    val queued = synchronized(lock) {
                        answerSent = true
                        pendingLocalIce.toList().also { pendingLocalIce.clear() }
                    }
                    queued.forEach(onSendIce)
                },
                onSetFailure = { close("set_local_answer_failed: $it") },
            ),
            desc,
        )
    }

    private fun sendMonitorsAndVideoStatus() {
        router.sendMonitorsAndVideoStatus(
            display = currentDisplay,
            config = activeVideoConfig,
            activeCodec = activeCodec,
            activeCodecs = activeCodecs,
            forceTurn = forceTurn,
            maxBitrateKbps = effectiveMaxBitrateKbps(),
        )
    }

    private fun effectiveMaxBitrateKbps(): Int {
        val relayVideoCap = if (forceTurn && relayCapKbps > 0) turnVideoPayloadCapKbps(relayCapKbps) else 0
        val req = requestedBitrateKbps
        return when {
            relayVideoCap > 0 && req > 0 -> minOf(req, relayVideoCap)
            relayVideoCap > 0 -> relayVideoCap
            req > 0 -> req
            else -> 6_000
        }
    }

    private fun applyVideoSenderParameters() {
        val capBps = effectiveMaxBitrateKbps() * 1000
        val fps = activeVideoConfig.fps
        videoSenders.forEach { (codec, sender) ->
            runCatching {
                val params = sender.parameters ?: return@runCatching
                params.degradationPreference = RtpParameters.DegradationPreference.MAINTAIN_RESOLUTION
                params.encodings?.forEach { enc ->
                    enc.active = (codec == activeCodec)
                    enc.maxBitrateBps = capBps
                    enc.maxFramerate = fps
                }
                sender.parameters = params
            }
        }
    }

    private val peerObserver = object : PeerConnection.Observer {
        override fun onIceCandidate(candidate: IceCandidate) {
            val raw = candidate.sdp.trim()
            if (raw.isEmpty() || isFakeIpIceCandidate(raw) || isLoopbackOrUnspecifiedIceCandidate(raw) || IceIpv6Policy.isDisallowedIpv6Candidate(raw)) return
            if (forceTurn && !raw.lowercase().contains(" typ relay")) return
            val payload = IcePayload(IceIpv6Policy.prioritizeIceCandidateSdp(raw), candidate.sdpMid, candidate.sdpMLineIndex)
            val sendNow = synchronized(lock) { if (answerSent) true else { pendingLocalIce += payload; false } }
            if (sendNow) onSendIce(payload)
        }

        override fun onConnectionChange(newState: PeerConnection.PeerConnectionState) {
            when (newState) {
                PeerConnection.PeerConnectionState.CONNECTED -> onStateChanged(HostSessionState.CONNECTED)
                PeerConnection.PeerConnectionState.FAILED,
                PeerConnection.PeerConnectionState.CLOSED,
                -> close("peer_${newState.name.lowercase()}")
                else -> Unit
            }
        }

        override fun onDataChannel(channel: DataChannel) = postRtc { router.attach(channel) }
        override fun onSignalingChange(s: PeerConnection.SignalingState) = Unit
        override fun onIceConnectionChange(s: PeerConnection.IceConnectionState) = Unit
        override fun onIceConnectionReceivingChange(b: Boolean) = Unit
        override fun onIceGatheringChange(s: PeerConnection.IceGatheringState) = Unit
        override fun onIceCandidatesRemoved(c: Array<out IceCandidate>) = Unit
        override fun onAddStream(s: MediaStream) = Unit
        override fun onRemoveStream(s: MediaStream) = Unit
        override fun onRenegotiationNeeded() = Unit
        override fun onAddTrack(r: RtpReceiver, s: Array<out MediaStream>) = Unit
    }

    private fun postRtc(block: () -> Unit) {
        if (closed.get() || executor.isShutdown) return
        runCatching { executor.execute(block) }
    }

    private fun simpleSdpObserver(
        onSetSuccess: () -> Unit = {},
        onSetFailure: (String) -> Unit = {},
        onCreateSuccess: (SessionDescription) -> Unit = {},
        onCreateFailure: (String) -> Unit = {},
    ): SdpObserver = object : SdpObserver {
        override fun onCreateSuccess(d: SessionDescription) = onCreateSuccess(d)
        override fun onSetSuccess() = onSetSuccess()
        override fun onCreateFailure(e: String) = onCreateFailure(e)
        override fun onSetFailure(e: String) = onSetFailure(e)
    }

    private companion object {
        const val TAG = "DeskPeerHostSession"
        val cleanupScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    }
}
