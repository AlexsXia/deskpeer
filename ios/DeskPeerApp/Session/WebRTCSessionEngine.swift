import DeskPeerCore
import Foundation
import UIKit
import WebRTC

public enum SessionPhase: Equatable, Sendable {
    case connecting
    case waitingApproval
    case negotiating
    case connected
    case ended
    case error
}

public struct SessionUiState: Equatable, Sendable {
    public var targetName: String
    public var phase: SessionPhase = .connecting
    public var statusDetail: String = "正在连接信令…"
    public var error: String?
    public var warning: String?
    public var canRetryWithTurn: Bool = false
    public var permissions: Permissions
    public var monitors: [MonitorInfo] = []
    public var selectedMonitor: Int?
    public var selectedCodecPreference: VideoCodec = .auto
    public var videoCodec: VideoCodec = .auto
    public var negotiatedVideoCodecs: [VideoCodec] = []
    public var fps: Int?
    public var frameWidth: Int?
    public var frameHeight: Int?
    public var videoFrameSeen: Bool = false
    public var rttMs: Int?
    public var pathLabel: String = "P2P Direct"
}

public final class WebRTCSessionEngine: NSObject, @unchecked Sendable {
    private static let factoryInitialized: Bool = {
        RTCInitializeSSL()
        return true
    }()

    public private(set) var state: SessionUiState {
        didSet { stateContinuation?.yield(state) }
    }

    private let api: ApiClient
    private let identity: GeneratedIdentity
    private let target: Device
    private let controllerName: String
    private let pin: String?
    private let guest: Bool
    private let forceTurn: Bool
    private let preferredCodec: VideoCodec
    private let requestedPermissions: Permissions

    private let sessionId = Wire.newId()
    private let stateLock = NSLock()
    private var signalSocket: SignalSocket?
    private var peerFactory: RTCPeerConnectionFactory?
    private var peerConnection: RTCPeerConnection?
    private var controlChannel: RTCDataChannel?
    private var inputChannel: RTCDataChannel?
    private var pointerChannel: RTCDataChannel?

    private var localVideoCodecs: [VideoCodec] = []
    private var videoTransceivers: [(transceiver: RTCRtpTransceiver, codec: VideoCodec)] = []
    private var remoteVideoTracks: [VideoCodec: RTCVideoTrack] = [:]
    private var attachedVideoTrack: RTCVideoTrack?
    private weak var videoRenderer: RTCMTLVideoView?

    private var activeVideoCodec: VideoCodec = .auto
    private var activeVideoGeneration: UInt64 = 0
    private var autoCodecRequested: Bool
    private var autoCodecPromoted: Bool = false
    private var lastReportedVideoCodec: VideoCodec?
    private var pendingCodecSwitch: VideoCodec?
    private var pendingCodecSwitchPrevious: VideoCodec?
    private var pendingCodecSwitchAt: TimeInterval = 0
    private var fallbackRequestedGeneration: UInt64?
    private var videoWatchdog: DispatchWorkItem?

    private var stateContinuation: AsyncStream<SessionUiState>.Continuation?
    private var runTask: Task<Void, Never>?
    private var pendingIceCandidates: [RTCIceCandidate] = []
    private var remoteDescriptionSet = false
    private var inputSeq: Int64 = 0
    private var closed = false

    public init(
        api: ApiClient,
        identity: GeneratedIdentity,
        target: Device,
        controllerName: String,
        pin: String?,
        guest: Bool,
        forceTurn: Bool,
        preferredCodec: VideoCodec,
        requestedPermissions: Permissions? = nil
    ) {
        _ = Self.factoryInitialized
        let defaultPerms = requestedPermissions ?? Permissions(screen: true, mouse: true, keyboard: true, clipboard: true)
        self.api = api
        self.identity = identity
        self.target = target
        self.controllerName = controllerName
        self.pin = pin
        self.guest = guest
        self.forceTurn = forceTurn
        self.preferredCodec = preferredCodec
        self.autoCodecRequested = (preferredCodec == .auto)
        self.requestedPermissions = defaultPerms
        self.state = SessionUiState(
            targetName: target.name,
            permissions: defaultPerms,
            selectedCodecPreference: preferredCodec,
            videoCodec: preferredCodec,
            pathLabel: forceTurn ? "ONIE TURN" : "P2P Direct"
        )
        super.init()
    }

    public func stateStream() -> AsyncStream<SessionUiState> {
        AsyncStream { cont in
            self.stateContinuation = cont
            cont.yield(self.state)
        }
    }

    public func attachRenderer(_ renderer: RTCMTLVideoView) {
        DispatchQueue.main.async {
            if self.videoRenderer === renderer { return }
            if let old = self.videoRenderer {
                self.attachedVideoTrack?.remove(old)
            }
            self.videoRenderer = renderer
            self.syncRendererSinkOnMain()
        }
    }

    public func notifyVideoFrameRendered(size: CGSize) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            self.videoWatchdog?.cancel()
            self.videoWatchdog = nil
            var next = self.state
            next.videoFrameSeen = true
            next.phase = .connected
            if size.width > 0 && size.height > 0 {
                if next.frameWidth == nil { next.frameWidth = Int(size.width) }
                if next.frameHeight == nil { next.frameHeight = Int(size.height) }
            }
            self.state = next
        }
    }

    public func start() {
        runTask = Task {
            await connectAndNegotiate()
        }
    }

    public func close() {
        stateLock.lock()
        if closed {
            stateLock.unlock()
            return
        }
        closed = true
        let socket = signalSocket
        signalSocket = nil
        let pc = peerConnection
        peerConnection = nil
        pendingIceCandidates.removeAll()
        stateLock.unlock()

        runTask?.cancel()
        if let socket {
            Task {
                if let myId = try? await api.signalDeviceId() {
                    let endEnv = try? Envelope.make(
                        type: Wire.typeSessionEnd,
                        sessionId: sessionId,
                        deviceId: myId,
                        targetDeviceId: target.id,
                        payloadObject: SessionEndPayload(reason: "controller_closed")
                    )
                    if let endEnv {
                        try? await socket.send(endEnv)
                    }
                }
                socket.close()
            }
        }
        pc?.close()
        DispatchQueue.main.async {
            self.videoWatchdog?.cancel()
            self.videoWatchdog = nil
            if let renderer = self.videoRenderer {
                self.attachedVideoTrack?.remove(renderer)
            }
            self.attachedVideoTrack = nil
            self.remoteVideoTracks.removeAll()
        }
        stateContinuation?.finish()
    }

    public func sendControl(_ message: ControlMessage) {
        guard let channel = controlChannel, channel.readyState == .open,
              let data = try? Wire.encoder.encode(message) else {
            return
        }
        channel.sendData(RTCDataBuffer(data: data, isBinary: false))
    }

    public func sendInput(_ event: InputEvent) {
        guard let channel = inputChannel, channel.readyState == .open else { return }
        sendInputEvent(event, on: channel)
    }

    public func sendPointer(_ event: InputEvent) {
        if let ch = pointerChannel, ch.readyState == .open {
            sendInputEvent(event, on: ch)
            return
        }
        if let ch = inputChannel, ch.readyState == .open {
            sendInputEvent(event, on: ch)
        }
    }

    private func sendInputEvent(_ event: InputEvent, on channel: RTCDataChannel) {
        inputSeq += 1
        var copy = event
        copy.seq = inputSeq
        guard let data = try? Wire.encoder.encode(copy) else { return }
        channel.sendData(RTCDataBuffer(data: data, isBinary: false))
    }

    public func switchMonitor(_ monitorId: Int) {
        sendControl(ControlMessage(type: "monitor.select", monitorId: monitorId))
        updateState { $0.selectedMonitor = monitorId }
    }

    public func selectCodec(_ codec: VideoCodec) {
        DispatchQueue.main.async {
            let negotiated = self.state.negotiatedVideoCodecs
            if codec != .auto && !negotiated.contains(codec) {
                return
            }
            self.autoCodecRequested = (codec == .auto)
            if codec == .auto {
                self.autoCodecPromoted = false
                self.lastReportedVideoCodec = nil
            }
            let target = codec == .auto ? VideoCodecNegotiation.automaticCodec(negotiated: negotiated) : codec
            guard let target else {
                self.fail("没有可用的 RTP 视频编码（AV1/VP9/VP8）。")
                return
            }
            self.pendingCodecSwitch = target
            self.pendingCodecSwitchPrevious = self.activeVideoCodec
            self.pendingCodecSwitchAt = ProcessInfo.processInfo.systemUptime
            self.updateState {
                $0.selectedCodecPreference = codec
                $0.warning = nil
            }
            self.activateVideoCodecOnMain(target, forceNewGeneration: true)
            self.sendVideoSettings(codecOverride: codec)
        }
    }

    private func sendVideoSettings(codecOverride: VideoCodec? = nil) {
        let currentFps = state.fps ?? 60
        let width = state.frameWidth ?? 0
        let height = state.frameHeight ?? 0
        let selected = codecOverride ?? state.selectedCodecPreference
        sendControl(
            ControlMessage(
                type: "video.settings",
                video: VideoSettings(fps: currentFps, width: width, height: height, codec: selected.wireValue)
            )
        )
    }

    private func withStateLock<T>(_ body: () -> T) -> T {
        stateLock.lock()
        defer { stateLock.unlock() }
        return body()
    }

    private func isClosed() -> Bool {
        withStateLock { closed }
    }

    private func connectAndNegotiate() async {
        do {
            updateState {
                $0.phase = .connecting
                $0.statusDetail = "获取 ICE 凭证与信令连接…"
            }
            let ice = try await api.ice()
            let token = try await api.signalToken()
            let wsUrl = try await api.signalUrl()
            let myDeviceId = try await api.signalDeviceId()

            setupPeerConnectionFactoryAndConnection(ice: ice)

            let socket = try await SignalSocket.connect(url: wsUrl, token: token)
            let alreadyClosed = withStateLock {
                if closed { return true }
                self.signalSocket = socket
                return false
            }
            if alreadyClosed {
                socket.close()
                return
            }

            let helloEnv = try Envelope.make(
                type: Wire.typeClientHello,
                deviceId: myDeviceId,
                payloadObject: ClientHelloPayload(
                    platform: "ios",
                    deviceName: controllerName,
                    capabilities: ["screen", "input", "clipboard"]
                )
            )
            try await socket.send(helloEnv)

            let mode: String
            var encryptedPin: String?
            if guest {
                mode = Wire.modeAttended
            } else if let pin, !pin.isEmpty {
                mode = Wire.modeUnattended
                guard let pub = target.publicKey, !pub.isEmpty else {
                    throw ApiException(status: 400, code: "missing_target_key", message: "目标设备缺少 X25519 公钥，无法使用无人值守 PIN")
                }
                let ctx = SecureMessageCrypto.sessionContext(sessionId: sessionId, controllerId: myDeviceId, targetId: target.id)
                encryptedPin = try SecureMessageCrypto.encrypt(publicBundle: pub, plaintext: Data(pin.utf8), context: ctx)
            } else {
                mode = Wire.modeTrusted
            }

            let reqCodecs = localVideoCodecs.map { $0.wireValue }
            let reqEnv = try Envelope.make(
                type: Wire.typeSessionRequest,
                sessionId: sessionId,
                deviceId: myDeviceId,
                targetDeviceId: target.id,
                payloadObject: SessionRequestPayload(
                    mode: mode,
                    unattended: encryptedPin,
                    capabilities: ["screen", "input", "clipboard"],
                    videoCodecs: reqCodecs,
                    videoCodec: preferredCodec == .auto ? nil : preferredCodec.wireValue,
                    transport: forceTurn ? "turn" : "p2p",
                    requestedPermissions: requestedPermissions
                )
            )
            try await socket.send(reqEnv)
            updateState {
                $0.phase = .waitingApproval
                $0.statusDetail = mode == Wire.modeAttended ? "等待对端确认接入…" : "正在验证会话请求…"
            }

            for await event in socket.events {
                if Task.isCancelled || isClosed() { break }
                switch event {
                case .message(let env):
                    try await handleEnvelope(env, myDeviceId: myDeviceId)
                case .closed(_, let reason):
                    if state.phase != .ended {
                        fail(reason.isEmpty ? "信令连接已关闭" : reason)
                    }
                    return
                case .failed(let msg):
                    fail(msg)
                    return
                }
            }
        } catch {
            if !isClosed() {
                fail(error.localizedDescription)
            }
        }
    }

    private func setupPeerConnectionFactoryAndConnection(ice: IceCredentials) {
        let encoderFactory = RTCDefaultVideoEncoderFactory()
        let decoderFactory = RTCDefaultVideoDecoderFactory()
        let supported = Set(decoderFactory.supportedCodecs().compactMap { VideoCodec.fromRtpName($0.name) })
        let ordered = [VideoCodec.av1, .vp9, .vp8].filter { supported.contains($0) }
        self.localVideoCodecs = ordered.isEmpty ? [.av1, .vp9, .vp8] : ordered

        let factory = RTCPeerConnectionFactory(encoderFactory: encoderFactory, decoderFactory: decoderFactory)
        self.peerFactory = factory

        let urls = VideoCodecNegotiation.selectIceUrls(urls: ice.urls, forceTurn: forceTurn)
        let config = RTCConfiguration()
        config.sdpSemantics = .unifiedPlan
        config.iceTransportPolicy = forceTurn ? .relay : .all
        if !urls.isEmpty {
            let server = forceTurn
                ? RTCIceServer(urlStrings: urls, username: ice.username, credential: ice.credential)
                : RTCIceServer(urlStrings: urls)
            config.iceServers = [server]
        }

        let constraints = RTCMediaConstraints(mandatoryConstraints: nil, optionalConstraints: nil)
        guard let pc = factory.peerConnection(with: config, constraints: constraints, delegate: self) else {
            fail("初始化 WebRTC PeerConnection 失败")
            return
        }
        self.peerConnection = pc

        let dcControlCfg = RTCDataChannelConfiguration()
        dcControlCfg.isOrdered = true
        let ctrl = pc.dataChannel(forLabel: Wire.channelControl, configuration: dcControlCfg)
        ctrl?.delegate = self
        self.controlChannel = ctrl

        let dcInputCfg = RTCDataChannelConfiguration()
        dcInputCfg.isOrdered = true
        let inp = pc.dataChannel(forLabel: Wire.channelInput, configuration: dcInputCfg)
        inp?.delegate = self
        self.inputChannel = inp

        let dcPointerCfg = RTCDataChannelConfiguration()
        dcPointerCfg.isOrdered = false
        dcPointerCfg.maxRetransmits = 0
        let ptr = pc.dataChannel(forLabel: Wire.channelPointer, configuration: dcPointerCfg)
        ptr?.delegate = self
        self.pointerChannel = ptr
    }

    private func handleEnvelope(_ env: Envelope, myDeviceId: String) async throws {
        guard env.sessionId == nil || env.sessionId == sessionId else { return }
        switch env.type {
        case Wire.typeSessionAccept:
            let payload = try env.decodePayload(SessionAcceptPayload.self)
            guard payload?.accepted == true else {
                fail(payload?.reason ?? "对端拒绝了连接")
                return
            }
            let agentCodecs = (payload?.videoCodecs ?? []).compactMap { VideoCodec.fromWire($0) }
            try await beginOfferAfterAccept(agentCodecs: agentCodecs, myDeviceId: myDeviceId)

        case Wire.typeSessionReject:
            let payload = try? env.decodePayload(SessionAcceptPayload.self)
            fail(payload?.reason ?? "对端拒绝连接")

        case Wire.typeSignalAnswer:
            guard let payload = try env.decodePayload(SignalPayload.self) else { return }
            if let pub = target.publicKey,
               SecureMessageCrypto.hasEd25519PublicKey(publicBundle: pub),
               !SecureMessageCrypto.verifySdpFingerprint(
                    publicBundle: pub,
                    sessionId: sessionId,
                    fromDeviceId: target.id,
                    toDeviceId: myDeviceId,
                    role: "answer",
                    sdp: payload.sdp,
                    signature: payload.fingerprintSignature ?? ""
               ) {
                fail("DTLS SDP 指纹 Ed25519 验签失败")
                return
            }
            let sdp = RTCSessionDescription(type: .answer, sdp: payload.sdp)
            peerConnection?.setRemoteDescription(sdp) { [weak self] err in
                guard let self else { return }
                if let err {
                    self.fail(err.localizedDescription)
                    return
                }
                self.stateLock.lock()
                self.remoteDescriptionSet = true
                let buffered = self.pendingIceCandidates
                self.pendingIceCandidates.removeAll()
                let pc = self.peerConnection
                self.stateLock.unlock()
                for cand in buffered {
                    pc?.add(cand) { _ in }
                }
            }

        case Wire.typeSignalIce:
            guard let payload = try env.decodePayload(IcePayload.self),
                  VideoCodecNegotiation.isIceCandidateAllowed(payload.candidate, forceTurn: forceTurn) else {
                return
            }
            let candidate = RTCIceCandidate(
                sdp: payload.candidate,
                sdpMLineIndex: payload.sdpMLineIndex,
                sdpMid: payload.sdpMid
            )
            let (canAddNow, pc) = withStateLock {
                let canAdd = remoteDescriptionSet
                if !canAdd && !closed {
                    pendingIceCandidates.append(candidate)
                }
                return (canAdd, peerConnection)
            }
            if canAddNow {
                pc?.add(candidate) { _ in }
            }

        case Wire.typeSessionEnd:
            let payload = try? env.decodePayload(SessionEndPayload.self)
            updateState {
                $0.phase = .ended
                $0.statusDetail = payload?.reason ?? "会话已结束"
            }

        case Wire.typeError:
            let payload = try? env.decodePayload(ErrorPayload.self)
            fail(payload?.message ?? "信令服务返回错误")

        default:
            break
        }
    }

    private func beginOfferAfterAccept(agentCodecs: [VideoCodec], myDeviceId: String) async throws {
        guard let pc = peerConnection, let socket = signalSocket else { return }
        let remotePool = agentCodecs.isEmpty ? [.vp9, .vp8] : agentCodecs
        let negotiated = VideoCodecNegotiation.negotiationOrder(local: localVideoCodecs, remote: remotePool)
        guard !negotiated.isEmpty else {
            fail("没有可用的 RTP 视频编码（AV1/VP9/VP8）。")
            return
        }

        var transceivers: [(RTCRtpTransceiver, VideoCodec)] = []
        var addedCodecs: [VideoCodec] = []
        let recvInit = RTCRtpTransceiverInit()
        recvInit.direction = .recvOnly
        for codec in negotiated {
            if let t = pc.addTransceiver(of: .video, init: recvInit) {
                transceivers.append((t, codec))
                addedCodecs.append(codec)
            }
        }
        guard !addedCodecs.isEmpty else {
            fail("初始化视频接收通道失败")
            return
        }
        self.videoTransceivers = transceivers

        let initialCodec: VideoCodec?
        if autoCodecRequested {
            initialCodec = VideoCodecNegotiation.automaticCodec(negotiated: addedCodecs)
        } else if addedCodecs.contains(preferredCodec) {
            initialCodec = preferredCodec
        } else {
            initialCodec = VideoCodecNegotiation.automaticCodec(negotiated: addedCodecs)
        }

        let resolvedInitial = initialCodec ?? .auto
        DispatchQueue.main.async {
            self.activeVideoCodec = resolvedInitial
            var next = self.state
            next.phase = .negotiating
            next.statusDetail = "正在建立 WebRTC P2P 加密通道…"
            next.negotiatedVideoCodecs = addedCodecs
            next.videoCodec = resolvedInitial
            self.state = next
        }

        let constraints = RTCMediaConstraints(mandatoryConstraints: nil, optionalConstraints: nil)
        let rawOffer: RTCSessionDescription = try await withCheckedThrowingContinuation { cont in
            pc.offer(for: constraints) { desc, err in
                if let err { cont.resume(throwing: err) }
                else if let desc { cont.resume(returning: desc) }
                else { cont.resume(throwing: ApiException(status: 0, code: "offer_failed", message: "Offer is nil")) }
            }
        }
        let pinnedSdpString = VideoCodecNegotiation.pinVideoOfferSdp(sdp: rawOffer.sdp, codecs: addedCodecs)
        let sdp = RTCSessionDescription(type: .offer, sdp: pinnedSdpString)
        try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
            pc.setLocalDescription(sdp) { err in
                if let err { cont.resume(throwing: err) }
                else { cont.resume() }
            }
        }
        let sig = try SecureMessageCrypto.signSdpFingerprint(
            identity: identity,
            sessionId: sessionId,
            fromDeviceId: myDeviceId,
            toDeviceId: target.id,
            role: "offer",
            sdp: sdp.sdp
        )
        let offerEnv = try Envelope.make(
            type: Wire.typeSignalOffer,
            sessionId: sessionId,
            deviceId: myDeviceId,
            targetDeviceId: target.id,
            payloadObject: SignalPayload(type: "offer", sdp: sdp.sdp, fingerprintSignature: sig)
        )
        try await socket.send(offerEnv)
    }

    private func activateVideoCodecOnMain(_ codec: VideoCodec, forceNewGeneration: Bool = false) {
        guard !isClosed() else { return }
        let shouldRearm = codec != activeVideoCodec ||
            forceNewGeneration ||
            (codec.isRtp && attachedVideoTrack == nil && videoWatchdog == nil)
        guard shouldRearm else { return }

        videoWatchdog?.cancel()
        videoWatchdog = nil
        activeVideoCodec = codec
        activeVideoGeneration += 1
        fallbackRequestedGeneration = nil

        var next = state
        next.videoCodec = codec
        next.videoFrameSeen = false
        state = next

        syncRendererSinkOnMain()
        scheduleVideoWatchdogOnMain(codec: codec, generation: activeVideoGeneration)
    }

    private func syncRendererSinkOnMain() {
        let targetTrack = activeVideoCodec.isRtp ? remoteVideoTracks[activeVideoCodec] : nil
        if attachedVideoTrack !== targetTrack {
            if let renderer = videoRenderer {
                attachedVideoTrack?.remove(renderer)
            }
            attachedVideoTrack = targetTrack
        }
        if let renderer = videoRenderer, let track = attachedVideoTrack {
            track.remove(renderer)
            track.add(renderer)
        }
    }

    private func scheduleVideoWatchdogOnMain(codec: VideoCodec, generation: UInt64) {
        guard codec.isRtp else { return }
        let delaySec: TimeInterval = (codec == .av1) ? 10.0 : 8.0
        let work = DispatchWorkItem { [weak self] in
            guard let self, !self.isClosed(),
                  self.activeVideoCodec == codec,
                  self.activeVideoGeneration == generation,
                  self.fallbackRequestedGeneration != generation,
                  !self.state.videoFrameSeen else {
                return
            }
            self.videoWatchdog = nil
            guard let target = VideoCodecNegotiation.nextFallback(active: codec, negotiated: self.state.negotiatedVideoCodecs) else {
                self.fail("\(codec.hudLabel) 未收到视频帧，已停止拉流。")
                return
            }
            self.fallbackRequestedGeneration = generation
            self.autoCodecRequested = false
            self.pendingCodecSwitch = target
            self.pendingCodecSwitchPrevious = codec
            self.pendingCodecSwitchAt = ProcessInfo.processInfo.systemUptime
            self.sendControl(
                ControlMessage(
                    type: "video.fallback",
                    codec: target.wireValue,
                    message: "iOS \(codec.wireValue) produced no frame"
                )
            )
            self.updateState {
                $0.selectedCodecPreference = target
                $0.warning = "\(codec.hudLabel) 未出帧，已自动切换为 \(target.hudLabel)"
            }
            self.activateVideoCodecOnMain(target, forceNewGeneration: true)
        }
        videoWatchdog = work
        DispatchQueue.main.asyncAfter(deadline: .now() + delaySec, execute: work)
    }

    private func handleVideoStatusOnMain(_ msg: ControlMessage) {
        let statusCodecs = (msg.codecs ?? [])
            .compactMap { VideoCodec.fromWire($0) }
            .filter { localVideoCodecs.contains($0) }
        var uniqueStatusCodecs: [VideoCodec] = []
        for c in statusCodecs where !uniqueStatusCodecs.contains(c) {
            uniqueStatusCodecs.append(c)
        }
        let reported = VideoCodec.fromWire(msg.codec)?.takeIfNonAuto
            ?? VideoCodec.fromTransport(msg.transport)?.takeIfNonAuto
            ?? VideoCodec.fromWire(msg.video?.codec)?.takeIfNonAuto

        var next = state
        if !uniqueStatusCodecs.isEmpty {
            next.negotiatedVideoCodecs = uniqueStatusCodecs
        }
        if let v = msg.video {
            if v.fps > 0 { next.fps = v.fps }
            if v.width > 0 { next.frameWidth = v.width }
            if v.height > 0 { next.frameHeight = v.height }
        }
        state = next

        guard let reported else { return }

        if autoCodecRequested {
            guard let autoCodec = VideoCodecNegotiation.automaticCodec(negotiated: state.negotiatedVideoCodecs) else {
                fail("没有可用的 RTP 视频编码（AV1/VP9/VP8）。")
                return
            }
            let previousReported = lastReportedVideoCodec
            lastReportedVideoCodec = reported
            let ignoringStaleStatus = pendingCodecSwitch == autoCodec &&
                reported == pendingCodecSwitchPrevious &&
                (ProcessInfo.processInfo.systemUptime - pendingCodecSwitchAt) <= 1.5
            if reported == autoCodec {
                autoCodecPromoted = true
                pendingCodecSwitch = nil
                pendingCodecSwitchPrevious = nil
                activateVideoCodecOnMain(autoCodec, forceNewGeneration: autoCodec != activeVideoCodec || attachedVideoTrack == nil)
            } else if ignoringStaleStatus {
                return
            } else if !autoCodecPromoted && previousReported == nil {
                autoCodecPromoted = true
                pendingCodecSwitch = autoCodec
                pendingCodecSwitchPrevious = reported
                pendingCodecSwitchAt = ProcessInfo.processInfo.systemUptime
                activateVideoCodecOnMain(autoCodec, forceNewGeneration: autoCodec != activeVideoCodec || attachedVideoTrack == nil)
                sendVideoSettings(codecOverride: autoCodec)
            } else {
                autoCodecRequested = false
                pendingCodecSwitch = nil
                pendingCodecSwitchPrevious = nil
                applyReportedVideoCodecOnMain(reported)
            }
        } else {
            lastReportedVideoCodec = reported
            if let pending = pendingCodecSwitch {
                if reported == pending {
                    pendingCodecSwitch = nil
                    pendingCodecSwitchPrevious = nil
                } else if reported == pendingCodecSwitchPrevious &&
                    (ProcessInfo.processInfo.systemUptime - pendingCodecSwitchAt) <= 1.5 {
                    return
                } else {
                    pendingCodecSwitch = nil
                    pendingCodecSwitchPrevious = nil
                }
            }
            applyReportedVideoCodecOnMain(reported)
        }
    }

    private func applyReportedVideoCodecOnMain(_ reported: VideoCodec) {
        let previous = activeVideoCodec
        let changed = reported != previous
        activateVideoCodecOnMain(reported, forceNewGeneration: changed || (reported.isRtp && attachedVideoTrack == nil))
        guard changed else { return }
        var next = state
        next.selectedCodecPreference = reported
        if previous.isRtp {
            next.warning = "\(previous.hudLabel) 不可用，已回退到 \(reported.hudLabel)"
        }
        state = next
    }

    private func codecForReceiver(_ receiver: RTCRtpReceiver) -> VideoCodec? {
        if let pair = videoTransceivers.first(where: { $0.transceiver.receiver.receiverId == receiver.receiverId }) {
            return pair.codec
        }
        return state.negotiatedVideoCodecs.first { remoteVideoTracks[$0] == nil }
    }

    private func fail(_ message: String) {
        updateState {
            $0.phase = .error
            $0.error = message
            $0.statusDetail = message
            $0.canRetryWithTurn = !self.forceTurn
        }
    }

    private func updateState(_ transform: @escaping @Sendable (inout SessionUiState) -> Void) {
        DispatchQueue.main.async {
            var next = self.state
            transform(&next)
            self.state = next
        }
    }
}

private extension VideoCodec {
    var takeIfNonAuto: VideoCodec? {
        self == .auto ? nil : self
    }
}

extension WebRTCSessionEngine: RTCPeerConnectionDelegate {
    public func peerConnection(_ peerConnection: RTCPeerConnection, didChange stateChanged: RTCSignalingState) {}
    public func peerConnection(_ peerConnection: RTCPeerConnection, didAdd stream: RTCMediaStream) {}
    public func peerConnection(_ peerConnection: RTCPeerConnection, didRemove stream: RTCMediaStream) {}
    public func peerConnectionShouldNegotiate(_ peerConnection: RTCPeerConnection) {}
    public func peerConnection(_ peerConnection: RTCPeerConnection, didRemove candidates: [RTCIceCandidate]) {}

    public func peerConnection(_ peerConnection: RTCPeerConnection, didOpen dataChannel: RTCDataChannel) {
        dataChannel.delegate = self
    }

    public func peerConnection(_ peerConnection: RTCPeerConnection, didChange newState: RTCIceConnectionState) {
        if newState == .connected || newState == .completed {
            updateState {
                $0.phase = .connected
                $0.statusDetail = self.forceTurn ? "ONIE TURN 中继已连接" : "WebRTC P2P 已直连"
            }
        } else if newState == .failed {
            fail(forceTurn ? "TURN 中继建连失败" : "P2P 直连失败，可尝试手动启用 ONIE TURN")
        }
    }

    public func peerConnection(_ peerConnection: RTCPeerConnection, didChange newState: RTCIceGatheringState) {}

    public func peerConnection(_ peerConnection: RTCPeerConnection, didGenerate candidate: RTCIceCandidate) {
        guard VideoCodecNegotiation.isIceCandidateAllowed(candidate.sdp, forceTurn: forceTurn) else { return }
        stateLock.lock()
        let socket = signalSocket
        stateLock.unlock()
        guard let socket else { return }
        Task {
            guard let myId = try? await api.signalDeviceId(),
                  let env = try? Envelope.make(
                    type: Wire.typeSignalIce,
                    sessionId: sessionId,
                    deviceId: myId,
                    targetDeviceId: target.id,
                    payloadObject: IcePayload(candidate: candidate.sdp, sdpMid: candidate.sdpMid, sdpMLineIndex: candidate.sdpMLineIndex)
                  ) else { return }
            try? await socket.send(env)
        }
    }

    public func peerConnection(_ peerConnection: RTCPeerConnection, didAdd rtpReceiver: RTCRtpReceiver, streams mediaStreams: [RTCMediaStream]) {
        guard let track = rtpReceiver.track as? RTCVideoTrack else { return }
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            guard let codec = self.codecForReceiver(rtpReceiver) else { return }
            self.remoteVideoTracks[codec] = track
            if self.activeVideoCodec == .auto {
                self.activeVideoCodec = VideoCodecNegotiation.automaticCodec(negotiated: self.state.negotiatedVideoCodecs) ?? codec
            }
            if codec == self.activeVideoCodec {
                self.syncRendererSinkOnMain()
            }
            var next = self.state
            next.phase = .connected
            self.state = next
        }
    }
}

extension WebRTCSessionEngine: RTCDataChannelDelegate {
    public func dataChannelDidChangeState(_ dataChannel: RTCDataChannel) {
        if dataChannel.label == Wire.channelControl && dataChannel.readyState == .open {
            DispatchQueue.main.async {
                self.sendVideoSettings(codecOverride: self.state.selectedCodecPreference)
            }
        }
    }

    public func dataChannel(_ dataChannel: RTCDataChannel, didReceiveMessageWith buffer: RTCDataBuffer) {
        guard dataChannel.label == Wire.channelControl,
              !buffer.isBinary,
              let msg = try? Wire.decoder.decode(ControlMessage.self, from: buffer.data) else {
            return
        }
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            if let monitors = msg.monitors {
                var next = self.state
                next.monitors = monitors
                if next.selectedMonitor == nil {
                    next.selectedMonitor = monitors.first(where: { $0.primary == true })?.id ?? monitors.first?.id
                }
                self.state = next
            }
            if let perms = msg.permissions {
                var next = self.state
                next.permissions = perms
                self.state = next
            }
            switch msg.type {
            case "video.status":
                self.handleVideoStatusOnMain(msg)
            case "error":
                if let text = msg.message, !text.isEmpty {
                    var next = self.state
                    next.warning = text
                    self.state = next
                }
            default:
                if let v = msg.video {
                    var next = self.state
                    if v.fps > 0 { next.fps = v.fps }
                    if v.width > 0 { next.frameWidth = v.width }
                    if v.height > 0 { next.frameHeight = v.height }
                    if let c = VideoCodec.fromWire(v.codec)?.takeIfNonAuto {
                        next.videoCodec = c
                    }
                    self.state = next
                }
            }
        }
    }
}
