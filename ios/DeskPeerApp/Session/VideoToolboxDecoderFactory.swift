import CoreMedia
import CoreVideo
import DeskPeerCore
import Foundation
import VideoToolbox
import WebRTC

private let vtCodecTypeAV1: CMVideoCodecType = 0x61763031 // 'av01'
private let vtCodecTypeVP9: CMVideoCodecType = 0x76703039 // 'vp09'
private let webRTCCodecOK = 0
private let webRTCCodecOKRequestKeyframe = 4 // WEBRTC_VIDEO_CODEC_OK_REQUEST_KEYFRAME
private let webRTCCodecError = -1
private let vtInvalidSessionErr: OSStatus = -12903
private let vtVideoDecoderBadDataErr: OSStatus = -12909
private let vtVideoDecoderMalfunctionErr: OSStatus = -12911
private let maxConsecutiveVTSessionResets = 3

/// Hardware-first `RTCVideoDecoderFactory` that uses Apple VideoToolbox for
/// VP9 and AV1 (iOS 17+) when the device chipset reports hardware decode
/// support, and falls back seamlessly to WebRTC's software decoders otherwise.
final class DeskPeerVideoDecoderFactory: NSObject, RTCVideoDecoderFactory {
    private let baseFactory = RTCDefaultVideoDecoderFactory()

    func supportedCodecs() -> [RTCVideoCodecInfo] {
        baseFactory.supportedCodecs()
    }

    func createDecoder(_ info: RTCVideoCodecInfo) -> RTCVideoDecoder? {
        let fallback = baseFactory.createDecoder(info)
        let upper = info.name.uppercased()

        if upper == "AV1" {
            if #available(iOS 17.0, *), VTIsHardwareDecodeSupported(vtCodecTypeAV1) {
                let primary = VideoToolboxStreamDecoder(kind: .av1)
                return fallback.map { DeskPeerFallbackVideoDecoder(primary: primary, fallback: $0) } ?? primary
            }
            return fallback
        }

        if upper == "VP9" {
            let profile = info.parameters["profile-id"]
            let isProfileZero = (profile == nil || profile == "0")
            if isProfileZero && VTIsHardwareDecodeSupported(vtCodecTypeVP9) {
                let primary = VideoToolboxStreamDecoder(kind: .vp9)
                return fallback.map { DeskPeerFallbackVideoDecoder(primary: primary, fallback: $0) } ?? primary
            }
            return fallback
        }

        return fallback
    }
}

private enum VideoToolboxCodecKind {
    case av1
    case vp9

    var cmCodecType: CMVideoCodecType {
        switch self {
        case .av1: return vtCodecTypeAV1
        case .vp9: return vtCodecTypeVP9
        }
    }

    var implementationName: String {
        switch self {
        case .av1: return "VideoToolbox-AV1"
        case .vp9: return "VideoToolbox-VP9"
        }
    }
}

private final class VideoToolboxStreamDecoder: NSObject, RTCVideoDecoder {
    private let kind: VideoToolboxCodecKind
    private let lock = NSLock()
    private var callback: RTCVideoDecoderCallback?
    private var formatDescription: CMVideoFormatDescription?
    private var session: VTDecompressionSession?
    private var configuredWidth: Int = 0
    private var configuredHeight: Int = 0
    private var configuredBox: Data?
    private var failed = false
    private var consecutiveResetFailures = 0

    init(kind: VideoToolboxCodecKind) {
        self.kind = kind
        super.init()
    }

    deinit {
        lock.lock()
        tearDownSessionLocked()
        lock.unlock()
    }

    func setCallback(_ callback: @escaping RTCVideoDecoderCallback) {
        lock.lock()
        self.callback = callback
        lock.unlock()
    }

    func startDecode(withNumberOfCores numberOfCores: Int32) -> Int {
        lock.lock()
        failed = false
        consecutiveResetFailures = 0
        lock.unlock()
        return webRTCCodecOK
    }

    func release() -> Int {
        lock.lock()
        tearDownSessionLocked()
        callback = nil
        failed = false
        consecutiveResetFailures = 0
        lock.unlock()
        return webRTCCodecOK
    }

    func implementationName() -> String {
        kind.implementationName
    }

    func decode(
        _ encodedImage: RTCEncodedImage,
        missingFrames: Bool,
        codecSpecificInfo info: RTCCodecSpecificInfo?,
        renderTimeMs: Int64
    ) -> Int {
        let payload = encodedImage.buffer
        guard !payload.isEmpty else { return webRTCCodecError }

        lock.lock()
        if failed {
            lock.unlock()
            return webRTCCodecError
        }

        if encodedImage.frameType == .videoFrameKey || session == nil {
            if let header = parseConfigHeader(payload) {
                let needsReconfigure = session == nil ||
                    configuredWidth != header.width ||
                    configuredHeight != header.height ||
                    configuredBox != header.configBox
                if needsReconfigure {
                    guard configureSessionLocked(
                        width: header.width,
                        height: header.height,
                        atomName: header.configAtomName,
                        configBox: header.configBox
                    ) else {
                        failed = true
                        lock.unlock()
                        return webRTCCodecError
                    }
                }
            }
        }

        guard let activeSession = session, let activeFormat = formatDescription else {
            // Do not permanently fall back on initial delta frames before the first IDR arrives.
            lock.unlock()
            return webRTCCodecOKRequestKeyframe
        }
        let activeCallback = callback
        lock.unlock()

        var blockBuffer: CMBlockBuffer?
        let createStatus = CMBlockBufferCreateWithMemoryBlock(
            allocator: kCFAllocatorDefault,
            memoryBlock: nil,
            blockLength: payload.count,
            blockAllocator: kCFAllocatorDefault,
            customBlockSource: nil,
            offsetToData: 0,
            dataLength: payload.count,
            flags: 0,
            blockBufferOut: &blockBuffer
        )
        guard createStatus == noErr, let blockBuffer else {
            return webRTCCodecError
        }

        let copyStatus: OSStatus = payload.withUnsafeBytes { rawBuf in
            guard let baseAddress = rawBuf.baseAddress else { return OSStatus(-1) }
            return CMBlockBufferReplaceDataBytes(
                with: baseAddress,
                blockBuffer: blockBuffer,
                offsetIntoDestination: 0,
                dataLength: payload.count
            )
        }
        guard copyStatus == noErr else {
            return webRTCCodecError
        }

        var sampleBuffer: CMSampleBuffer?
        var sampleSize = payload.count
        var timing = CMSampleTimingInfo(
            duration: .invalid,
            presentationTimeStamp: CMTime(value: Int64(encodedImage.timeStamp), timescale: 90_000),
            decodeTimeStamp: .invalid
        )
        let sampleStatus = CMSampleBufferCreateReady(
            allocator: kCFAllocatorDefault,
            dataBuffer: blockBuffer,
            formatDescription: activeFormat,
            sampleCount: 1,
            sampleTimingEntryCount: 1,
            sampleTimingArray: &timing,
            sampleSizeEntryCount: 1,
            sampleSizeArray: &sampleSize,
            sampleBufferOut: &sampleBuffer
        )
        guard sampleStatus == noErr, let sampleBuffer else {
            return webRTCCodecError
        }

        let frameTimestampNs: Int64 = if encodedImage.captureTimeMs > 0 {
            encodedImage.captureTimeMs * 1_000_000
        } else {
            (Int64(encodedImage.timeStamp) * 100_000) / 9
        }

        var decodeStatus: OSStatus = noErr
        var outputFlags = VTDecodeInfoFlags()
        let callStatus = VTDecompressionSessionDecodeFrame(
            activeSession,
            sampleBuffer: sampleBuffer,
            flags: [],
            infoFlagsOut: &outputFlags
        ) { status, _, imageBuffer, _, _ in
            decodeStatus = status
            guard status == noErr, let imageBuffer else { return }
            let rtcBuffer = RTCCVPixelBuffer(pixelBuffer: imageBuffer)
            let frame = RTCVideoFrame(
                buffer: rtcBuffer,
                rotation: encodedImage.rotation,
                timeStampNs: frameTimestampNs
            )
            frame.timeStamp = Int32(bitPattern: encodedImage.timeStamp)
            activeCallback?(frame)
        }

        if callStatus != noErr || decodeStatus != noErr {
            let errStatus = (callStatus != noErr) ? callStatus : decodeStatus
            lock.lock()
            defer { lock.unlock() }
            if errStatus == vtInvalidSessionErr || errStatus == vtVideoDecoderMalfunctionErr {
                consecutiveResetFailures += 1
                tearDownSessionLocked()
                if consecutiveResetFailures < maxConsecutiveVTSessionResets {
                    return webRTCCodecOKRequestKeyframe
                }
                failed = true
                return webRTCCodecError
            }
            if errStatus == vtVideoDecoderBadDataErr && encodedImage.frameType != .videoFrameKey {
                return webRTCCodecOKRequestKeyframe
            }
            failed = true
            return webRTCCodecError
        }

        lock.lock()
        consecutiveResetFailures = 0
        lock.unlock()
        return webRTCCodecOK
    }

    private func parseConfigHeader(_ data: Data) -> ParsedVideoFrameHeader? {
        switch kind {
        case .av1:
            return VideoCodecConfigParser.parseAV1SequenceHeader(data)
        case .vp9:
            return VideoCodecConfigParser.parseVP9Keyframe(data)
        }
    }

    private func configureSessionLocked(width: Int, height: Int, atomName: String, configBox: Data) -> Bool {
        tearDownSessionLocked()

        let atoms: [String: Data] = [atomName: configBox]
        let extensions: [CFString: Any] = [
            kCMFormatDescriptionExtension_SampleDescriptionExtensionAtoms: atoms as NSDictionary
        ]
        var fmt: CMVideoFormatDescription?
        let fmtStatus = CMVideoFormatDescriptionCreate(
            allocator: kCFAllocatorDefault,
            codecType: kind.cmCodecType,
            width: Int32(width),
            height: Int32(height),
            extensions: extensions as CFDictionary,
            formatDescriptionOut: &fmt
        )
        guard fmtStatus == noErr, let fmt else {
            return false
        }

        let destinationAttrs: [CFString: Any] = [
            kCVPixelBufferPixelFormatTypeKey: NSNumber(value: kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange),
            kCVPixelBufferMetalCompatibilityKey: kCFBooleanTrue as Any
        ]
        var newSession: VTDecompressionSession?
        let sessStatus = VTDecompressionSessionCreate(
            allocator: kCFAllocatorDefault,
            formatDescription: fmt,
            decoderSpecification: nil,
            imageBufferAttributes: destinationAttrs as CFDictionary,
            outputCallback: nil,
            decompressionSessionOut: &newSession
        )
        guard sessStatus == noErr, let newSession else {
            return false
        }

        VTSessionSetProperty(newSession, key: kVTDecompressionPropertyKey_RealTime, value: kCFBooleanTrue)
        formatDescription = fmt
        session = newSession
        configuredWidth = width
        configuredHeight = height
        configuredBox = configBox
        return true
    }

    private func tearDownSessionLocked() {
        if let activeSession = session {
            VTDecompressionSessionWaitForAsynchronousFrames(activeSession)
            VTDecompressionSessionInvalidate(activeSession)
            session = nil
        }
        formatDescription = nil
        configuredWidth = 0
        configuredHeight = 0
        configuredBox = nil
    }
}

private final class DeskPeerFallbackVideoDecoder: NSObject, RTCVideoDecoder {
    private let primary: RTCVideoDecoder
    private let fallback: RTCVideoDecoder
    private let lock = NSLock()
    private var usingFallback = false
    private var savedCallback: RTCVideoDecoderCallback?
    private var savedCores: Int32 = 4

    init(primary: RTCVideoDecoder, fallback: RTCVideoDecoder) {
        self.primary = primary
        self.fallback = fallback
        super.init()
    }

    func setCallback(_ callback: @escaping RTCVideoDecoderCallback) {
        lock.lock()
        savedCallback = callback
        let isFallback = usingFallback
        lock.unlock()
        if isFallback {
            fallback.setCallback(callback)
        } else {
            primary.setCallback(callback)
        }
    }

    func startDecode(withNumberOfCores numberOfCores: Int32) -> Int {
        lock.lock()
        savedCores = numberOfCores
        let isFallback = usingFallback
        lock.unlock()
        if isFallback {
            return fallback.startDecode(withNumberOfCores: numberOfCores)
        }
        let rc = primary.startDecode(withNumberOfCores: numberOfCores)
        if rc < 0 {
            return switchToFallback()
        }
        return rc
    }

    func release() -> Int {
        lock.lock()
        let isFallback = usingFallback
        lock.unlock()
        return isFallback ? fallback.release() : primary.release()
    }

    func implementationName() -> String {
        lock.lock()
        let isFallback = usingFallback
        lock.unlock()
        return isFallback ? fallback.implementationName() : primary.implementationName()
    }

    func decode(
        _ encodedImage: RTCEncodedImage,
        missingFrames: Bool,
        codecSpecificInfo info: RTCCodecSpecificInfo?,
        renderTimeMs: Int64
    ) -> Int {
        lock.lock()
        let isFallback = usingFallback
        lock.unlock()
        if isFallback {
            return fallback.decode(
                encodedImage,
                missingFrames: missingFrames,
                codecSpecificInfo: info,
                renderTimeMs: renderTimeMs
            )
        }
        let rc = primary.decode(
            encodedImage,
            missingFrames: missingFrames,
            codecSpecificInfo: info,
            renderTimeMs: renderTimeMs
        )
        if rc < 0 {
            let fallbackStartRc = switchToFallback()
            if fallbackStartRc < 0 {
                return fallbackStartRc
            }
            if encodedImage.frameType == .videoFrameKey {
                return fallback.decode(
                    encodedImage,
                    missingFrames: missingFrames,
                    codecSpecificInfo: info,
                    renderTimeMs: renderTimeMs
                )
            }
            return webRTCCodecOKRequestKeyframe
        }
        return rc
    }

    @discardableResult
    private func switchToFallback() -> Int {
        lock.lock()
        if usingFallback {
            lock.unlock()
            return webRTCCodecOK
        }
        usingFallback = true
        let cb = savedCallback
        let cores = savedCores
        lock.unlock()
        _ = primary.release()
        if let cb {
            fallback.setCallback(cb)
        }
        return fallback.startDecode(withNumberOfCores: cores)
    }
}
