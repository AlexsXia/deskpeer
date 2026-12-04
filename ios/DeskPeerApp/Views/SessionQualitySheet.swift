import DeskPeerCore
import SwiftUI

struct SessionQualitySheet: View {
    let selectedCodec: VideoCodec
    let activeCodec: VideoCodec
    let negotiatedCodecs: [VideoCodec]
    let requestedFps: Int
    let resolutionPreset: ResolutionPreset
    let bitrateCapMbps: Int
    let pathLabel: String
    let rttMs: Int?
    let width: Int?
    let height: Int?
    let fps: Int?
    let decoderImplementation: String?
    let framesReceived: Int64?
    let framesDecoded: Int64?
    let framesDropped: Int64?
    let canRetryWithTurn: Bool
    let onSelectFps: (Int) -> Void
    let onSelectResolution: (ResolutionPreset) -> Void
    let onSelectCodec: (VideoCodec) -> Void
    let onSelectBitrateMbps: (Int) -> Void
    let onRetryWithTurn: () -> Void

    @State private var bitrateSlider: Double = 16

    @Environment(\.deskPeerPalette) private var p
    @Environment(\.dismiss) private var dismiss

    private let codecs: [(VideoCodec, String)] = [
        (.auto, "自动 (AV1 / VP9 / VP8)"),
        (.av1, "AV1 极省带宽"),
        (.vp9, "VP9 高压缩比"),
        (.vp8, "VP8 兼容性优先")
    ]

    private let fpsOptions: [Int] = VideoCodecNegotiation.supportedFpsOptions
    private let fpsColumns: [GridItem] = [
        GridItem(.adaptive(minimum: 132), spacing: 8)
    ]

    var body: some View {
        NavigationStack {
            ZStack {
                p.stageBlack.ignoresSafeArea()
                ScrollView {
                    VStack(alignment: .leading, spacing: 14) {
                        diagnosticsCard

                        sectionHeading("帧率偏好")
                        LazyVGrid(columns: fpsColumns, spacing: 8) {
                            ForEach(fpsOptions, id: \.self) { option in
                                choiceChip(
                                    title: "\(option) FPS",
                                    selected: requestedFps == option
                                ) {
                                    onSelectFps(option)
                                }
                            }
                        }

                        sectionHeading("分辨率")
                        HStack(spacing: 8) {
                            ForEach(ResolutionPreset.allCases, id: \.rawValue) { preset in
                                choiceChip(
                                    title: preset.label,
                                    selected: resolutionPreset == preset
                                ) {
                                    onSelectResolution(preset)
                                }
                            }
                        }

                        sectionHeading("编码偏好")
                        VStack(spacing: 8) {
                            ForEach(codecs, id: \.0.rawValue) { codec, label in
                                let available = (codec == .auto || negotiatedCodecs.contains(codec))
                                let selected = selectedCodec == codec
                                Button {
                                    onSelectCodec(codec)
                                } label: {
                                    HStack {
                                        Text(label)
                                            .font(.subheadline.weight(selected ? .semibold : .regular))
                                            .foregroundColor(available ? p.stageText : p.stageMuted)
                                        Spacer()
                                        if selected {
                                            Image(systemName: "checkmark.circle.fill")
                                                .foregroundColor(p.stageAccent)
                                        }
                                    }
                                    .frame(minHeight: 44)
                                    .padding(.horizontal, 13)
                                    .padding(.vertical, 6)
                                    .background(
                                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                                            .fill(p.stageSurface)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                                    .stroke(selected ? p.stageAccent : p.stageBorder, lineWidth: 1)
                                            )
                                    )
                                }
                                .buttonStyle(.plain)
                                .disabled(!available)
                                .opacity(available ? 1 : 0.45)
                                .accessibilityAddTraits(selected ? .isSelected : [])
                            }
                        }

                        bitrateSection

                        if canRetryWithTurn && !pathLabel.uppercased().contains("TURN") {
                            Button(action: onRetryWithTurn) {
                                HStack {
                                    Image(systemName: "arrow.triangle.2.circlepath")
                                    Text("切换 TURN 中继重新连接")
                                }
                                .font(.subheadline.weight(.semibold))
                                .foregroundColor(p.stageBlack)
                                .frame(maxWidth: .infinity, minHeight: 44)
                                .background(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .fill(p.stageAccent)
                                )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(16)
                }
            }
            .navigationTitle("画质与编码")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("关闭") { dismiss() }
                        .foregroundColor(p.stageAccent)
                }
            }
        }
        .preferredColorScheme(.dark)
        .presentationDetents([.medium, .large])
        .onAppear { syncBitrateSlider(bitrateCapMbps) }
        .onChange(of: bitrateCapMbps) { syncBitrateSlider($0) }
    }

    private var bitrateSection: some View {
        let rounded = Int(bitrateSlider.rounded())
        let valueLabel = (bitrateCapMbps <= 0 && rounded == 16) ? "自动（16 Mbps）" : "\(rounded) Mbps"
        return VStack(alignment: .leading, spacing: 8) {
            HStack {
                sectionHeading("码率上限")
                Spacer()
                Text(valueLabel)
                    .font(.caption.weight(.semibold).monospacedDigit())
                    .foregroundColor(p.stageAccent)
            }
            Slider(
                value: $bitrateSlider,
                in: 4...100,
                step: 1,
                onEditingChanged: { editing in
                    if !editing {
                        onSelectBitrateMbps(SessionMediaPolicy.normalizeBitrateCapMbps(Int(bitrateSlider.rounded())))
                    }
                }
            )
            .tint(p.stageAccent)
            HStack(spacing: 8) {
                choiceChip(title: "自动", selected: bitrateCapMbps <= 0) {
                    onSelectBitrateMbps(0)
                }
                ForEach([8, 16, 24, 50], id: \.self) { mbps in
                    choiceChip(title: "\(mbps)M", selected: bitrateCapMbps == mbps) {
                        onSelectBitrateMbps(mbps)
                    }
                }
            }
        }
    }

    private func syncBitrateSlider(_ capMbps: Int) {
        bitrateSlider = Double(capMbps > 0 ? min(max(capMbps, 4), 100) : 16)
    }

    private var diagnosticsCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("当前媒体诊断")
                .font(.caption.weight(.semibold))
                .foregroundColor(p.stageMuted)

            diagnosticRow(
                label: "分辨率与实测帧率",
                value: streamSummary
            )
            diagnosticRow(
                label: "当前编码与链路",
                value: "\(activeCodec.hudLabel) · \(pathLabel.isEmpty ? "P2P" : pathLabel)" + (rttMs.map { " (\($0)ms)" } ?? "")
            )
            diagnosticRow(
                label: "当前解码器",
                value: decoderImplementation ?? "协商中"
            )
            if framesDecoded != nil || framesReceived != nil || framesDropped != nil {
                diagnosticRow(
                    label: "已解码 / 丢帧",
                    value: "\(framesDecoded ?? 0) / \(framesReceived ?? (framesDecoded ?? 0))（丢帧 \(framesDropped ?? 0)）"
                )
            }
        }
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(p.stageSurface)
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .stroke(p.stageBorder, lineWidth: 1)
                )
        )
    }

    private var streamSummary: String {
        if let w = width, let h = height, w > 0, h > 0 {
            let fpsText = fps.map { "\($0) FPS" } ?? "-- FPS"
            return "\(w)×\(h) @ \(fpsText)"
        }
        return fps.map { "\($0) FPS" } ?? "协商中"
    }

    private func diagnosticRow(label: String, value: String) -> some View {
        HStack {
            Text(label)
                .font(.subheadline)
                .foregroundColor(p.stageMuted)
            Spacer(minLength: 12)
            Text(value)
                .font(.subheadline.monospacedDigit())
                .foregroundColor(p.stageText)
                .lineLimit(1)
                .truncationMode(.middle)
        }
    }

    private func sectionHeading(_ title: String) -> some View {
        Text(title)
            .font(.caption.weight(.semibold))
            .foregroundColor(p.stageMuted)
            .accessibilityAddTraits(.isHeader)
    }

    private func choiceChip(title: String, selected: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 5) {
                if selected {
                    Image(systemName: "checkmark")
                        .font(.caption.weight(.bold))
                        .foregroundColor(p.stageAccent)
                }
                Text(title)
                    .font(.subheadline.weight(selected ? .semibold : .regular))
                    .foregroundColor(selected ? p.stageAccent : p.stageText)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, minHeight: 44)
            .background(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(selected ? p.stageAccent.opacity(0.14) : p.stageSurface)
                    .overlay(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .stroke(selected ? p.stageAccent : p.stageBorder, lineWidth: selected ? 1.5 : 1)
                    )
            )
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
