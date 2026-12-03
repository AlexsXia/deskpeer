import CoreMedia
import CoreVideo
import DeskPeerCore
import Foundation
import VideoToolbox
import WebRTC

private let vtCodecTypeAV1: CMVideoCodecType = 0x61763031 // 'av01'
private let vtCodecTypeVP9: CMVideoCodecType = 0x76703039 // 'vp09'

/// Hardware-first `RTCVideoDecoderFactory` that uses Apple VideoToolbox for
/// VP9 and AV1 (iOS 17+) when the device chipset reports hardware decode
/// support, and falls back seamlessly to WebRTC's software decoders otherwise.
final class DeskPeerVideoDecoderFactory: NSObject, RTCVideoDecoderFactory {
    private let baseFactory = RTCDefaultVideoDecoderFactory()

    private static let supplementalRegistered: Void = {
        if #available(iOS 14.0, *) {
            VTRegisterSupplementalVideoDecoderIfAvailable(vtCodecTypeVP9)
        }
        if #available(iOS 17.0, *) {
            VTRegisterSupplementalVideoDecoderIfAvailable(vtCodecTypeAV1)
        }
    }()

    func supportedCodecs() -> [RTCVideoCodecInfo] {
        baseFactory.supportedCodecs()
    }

    func createDecoder(_ info: RTCVideoCodecInfo) -> RTCVideoDecoder? {
        _ = Self.supplementalRegistered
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
    private var callback: RTCVideoDecoderCallback?
    private var formatDescription: CMVideoFormatDescription?
    private var session: VTDecompressionSession?
    private var configuredWidth: Int = 0
    private var configuredHeight: Int = 0
    private var configuredBox: Data?
    private var failed = false

    init(kind: VideoToolboxCodecKind) {
        self.kind = kind
        super.init()
    }

    deinit {
        tearDownSession()
    }

    func setCallback(_ callback: @escaping RTCVideoDecoderCallback) {
        self.callback = callback
    }

    func startDecode(withNumberOfCores numberOfCores: Int32) -> Int {
        failed = false
        return 0
    }

    func releaseDecoder() -> Int {
        tearDownSession()
        callback = nil
        return 0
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
        guard !failed else { return -1 }
        let payload = encodedImage.buffer
        guard !payload.isEmpty else { return -1 }

        if encodedImage.frameType == .videoFrameKey || session == nil {
            if let header = parseConfigHeader(payload) {
                let needsReconfigure = session == nil ||
                    configuredWidth != header.width ||
                    configuredHeight != header.height ||
                    configuredBox != header.configBox
                if needsReconfigure {
                    guard configureSession(
                        width: header.width,
                        height: header.height,
                        atomName: header.configAtomName,
                        configBox: header.configBox
                    ) else {
                        failed = true
                        return -1
                    }
                }
            }
        }

        guard let activeSession = session, let activeFormat = formatDescription else {
            return -1
        }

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
            return -1
        }

        let copyStatus: OSStatus = payload.withUnsafeBytes { rawBuf in
            guard let baseAddress = rawBuf.baseAddress else { return kCMBlockBufferBadBlockParameterErr }
            return CMBlockBufferReplaceDataBytes(
                with: baseAddress,
                blockBuffer: blockBuffer,
                offsetIntoDestination: 0,
                dataLength: payload.count
            )
        }
        guard copyStatus == noErr else {
            return -1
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
            return -1
        }

        var decodeStatus: OSStatus = noErr
        var outputFlags = VTDecodeInfoFlags()
        let callStatus = VTDecompressionSessionDecodeFrame(
            activeSession,
            sampleBuffer: sampleBuffer,
            flags: [],
            infoFlagsOut: &outputFlags
        ) { [weak self] status, _, imageBuffer, _, _ in
            guard let self else { return }
            decodeStatus = status
            guard status == noErr, let imageBuffer else { return }
            let rtcBuffer = RTCCVPixelBuffer(pixelBuffer: imageBuffer)
            let frame = RTCVideoFrame(
                buffer: rtcBuffer,
                rotation: encodedImage.rotation,
                timeStampNs: encodedImage.captureTimeMs * 1_000_000
            )
            frame.timeStamp = encodedImage.timeStamp
            self.callback?(frame)
        }

        if callStatus != noErr || decodeStatus != noErr {
            failed = true
            return -1
        }
        return 0
    }

    private func parseConfigHeader(_ data: Data) -> ParsedVideoFrameHeader? {
        switch kind {
        case .av1:
            return VideoCodecConfigParser.parseAV1SequenceHeader(data)
        case .vp9:
            return VideoCodecConfigParser.parseVP9Keyframe(data)
        }
    }

    private func configureSession(width: Int, height: Int, atomName: String, configBox: Data) -> Bool {
        tearDownSession()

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

    private func tearDownSession() {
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
    private var usingFallback = false
    private var savedCallback: RTCVideoDecoderCallback?
    private var savedCores: Int32 = 4

    init(primary: RTCVideoDecoder, fallback: RTCVideoDecoder) {
        self.primary = primary
        self.fallback = fallback
        super.init()
    }

    func setCallback(_ callback: @escaping RTCVideoDecoderCallback) {
        savedCallback = callback
        if usingFallback {
            fallback.setCallback(callback)
        } else {
            primary.setCallback(callback)
        }
    }

    func startDecode(withNumberOfCores numberOfCores: Int32) -> Int {
        savedCores = numberOfCores
        if usingFallback {
            return fallback.startDecode(withNumberOfCores: numberOfCores)
        }
        let rc = primary.startDecode(withNumberOfCores: numberOfCores)
        if rc != 0 {
            switchToFallback()
            return 0
        }
        return rc
    }

    func releaseDecoder() -> Int {
        let rc = usingFallback ? fallback.releaseDecoder() : primary.releaseDecoder()
        return rc
    }

    func implementationName() -> String {
        usingFallback ? fallback.implementationName() : primary.implementationName()
    }

    func decode(
        _ encodedImage: RTCEncodedImage,
        missingFrames: Bool,
        codecSpecificInfo info: RTCCodecSpecificInfo?,
        renderTimeMs: Int64
    ) -> Int {
        if usingFallback {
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
        if rc != 0 {
            switchToFallback()
            if encodedImage.frameType == .videoFrameKey {
                return fallback.decode(
                    encodedImage,
                    missingFrames: missingFrames,
                    codecSpecificInfo: info,
                    renderTimeMs: renderTimeMs
                )
            }
            return -1
        }
        return rc
    }

    private func switchToFallback() {
        guard !usingFallback else { return }
        usingFallback = true
        _ = primary.releaseDecoder()
        if let cb = savedCallback {
            fallback.setCallback(cb)
        }
        _ = fallback.startDecode(withNumberOfCores: savedCores)
    }
}
