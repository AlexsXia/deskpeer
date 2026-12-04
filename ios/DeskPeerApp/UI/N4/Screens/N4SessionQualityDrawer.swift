import DeskPeerCore
import SwiftUI

/// Leaf-subscribes to SessionTelemetryStore so live stats updates never rebuild N4SessionView (L-021).
struct N4QualityDrawerContent: View {
    @Environment(\.n4Palette) private var n4
    @ObservedObject var telemetry: SessionTelemetryStore
    let chrome: SessionChromeSnapshot
    let onFps: (Int) -> Void
    let onResolution: (ResolutionPreset) -> Void
    let onCodec: (VideoCodec) -> Void
    let onBitrateMbps: (Int) -> Void
    let onRetryWithTurn: () -> Void

    @State private var bitrateSlider: Double = 16

    var body: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS3) {
            let cardShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
            VStack(alignment: .leading, spacing: 6) {
                Text("VideoToolbox 实时媒体诊断")
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    .foregroundStyle(n4.stageAccent)
                let stream = (chrome.frameWidth != nil && chrome.frameHeight != nil && telemetry.fps != nil)
                    ? "\(chrome.frameWidth!)×\(chrome.frameHeight!) · \(telemetry.fps!) fps"
                    : "协商中…"
                statRow("分辨率与帧率", stream)
                statRow("解码器实现", telemetry.decoderImplementation ?? chrome.videoCodec.rawValue.uppercased())
                if let dec = telemetry.framesDecoded, let rec = telemetry.framesReceived {
                    statRow("解码 / 丢帧", "\(dec) / \(rec)（丢 \(telemetry.framesDropped ?? 0)）")
                }
                let rtt = telemetry.rttMs.map { " · \($0) ms" } ?? ""
                statRow("传输路径", "\(telemetry.pathLabel)\(rtt)")
            }
            .padding(N4TokensGen.spaceS3)
            .background(n4.stageRaised, in: cardShape)
            .overlay(cardShape.stroke(n4.stageBorder, lineWidth: 1))

            Text("目标帧率")
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(n4.stageMuted)
            HStack(spacing: N4TokensGen.spaceS2) {
                ForEach(VideoCodecNegotiation.supportedFpsOptions, id: \.self) { fps in
                    N4StageChip(label: "\(fps) fps", selected: chrome.requestedFps == fps) { onFps(fps) }
                }
            }

            Text("目标分辨率")
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(n4.stageMuted)
            HStack(spacing: N4TokensGen.spaceS2) {
                N4StageChip(label: "720p", selected: chrome.resolutionPreset == .p720) { onResolution(.p720) }
                N4StageChip(label: "1080p", selected: chrome.resolutionPreset == .p1080) { onResolution(.p1080) }
                N4StageChip(label: "原生", selected: chrome.resolutionPreset == .native) { onResolution(.native) }
            }

            Text("视频编码格式")
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(n4.stageMuted)
            let codecs = Array(Set([VideoCodec.auto] + chrome.negotiatedVideoCodecs)).sorted { $0.rawValue < $1.rawValue }
            HStack(spacing: N4TokensGen.spaceS2) {
                ForEach(codecs, id: \.self) { codec in
                    N4StageChip(label: codec.rawValue.uppercased(), selected: chrome.selectedCodecPreference == codec) {
                        onCodec(codec)
                    }
                }
            }

            bitrateSection

            Rectangle().fill(n4.stageBorder).frame(height: 1)
            let turnShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
            Button(action: onRetryWithTurn) {
                HStack(spacing: N4TokensGen.spaceS2) {
                    Image(systemName: "arrow.triangle.2.circlepath")
                    Text("切换 TURN 中继重连")
                        .font(.system(size: N4TokensGen.textSm, weight: .semibold))
                }
                .foregroundStyle(n4.stageAccent)
                .frame(maxWidth: .infinity, minHeight: 44)
                .background(n4.stageAccent.opacity(0.16), in: turnShape)
                .overlay(turnShape.stroke(n4.stageAccent, lineWidth: 1))
            }
            .buttonStyle(.plain)
        }
        .onAppear { syncBitrateSlider(chrome.bitrateCapMbps) }
        .onChange(of: chrome.bitrateCapMbps) { syncBitrateSlider($0) }
    }

    private var bitrateSection: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            let rounded = Int(bitrateSlider.rounded())
            let display = (chrome.bitrateCapMbps <= 0 && rounded == 16) ? "自动（16 Mbps）" : "\(rounded) Mbps"
            HStack {
                Text("码率上限")
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    .foregroundStyle(n4.stageMuted)
                Spacer()
                Text(display)
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                    .foregroundStyle(n4.stageAccent)
            }
            N4Slider(
                value: $bitrateSlider,
                range: 4...100,
                midValue: 16,
                step: 1,
                onStage: true,
                onEditingFinished: {
                    onBitrateMbps(SessionMediaPolicy.normalizeBitrateCapMbps(Int(bitrateSlider.rounded())))
                }
            )
            HStack(spacing: N4TokensGen.spaceS2) {
                N4StageChip(label: "自动", selected: chrome.bitrateCapMbps <= 0) { onBitrateMbps(0) }
                ForEach([8, 16, 24, 50], id: \.self) { mbps in
                    N4StageChip(label: "\(mbps)M", selected: chrome.bitrateCapMbps == mbps) { onBitrateMbps(mbps) }
                }
            }
        }
    }

    private func syncBitrateSlider(_ capMbps: Int) {
        bitrateSlider = Double(capMbps > 0 ? min(max(capMbps, 4), 100) : 16)
    }

    private func statRow(_ label: String, _ value: String) -> some View {
        HStack {
            Text(label)
                .font(.system(size: N4TokensGen.textXs))
                .foregroundStyle(n4.stageMuted)
            Spacer()
            Text(value)
                .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                .foregroundStyle(n4.stageText)
        }
    }
}
