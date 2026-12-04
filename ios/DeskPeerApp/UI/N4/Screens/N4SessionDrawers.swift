import DeskPeerCore
import SwiftUI

enum N4SessionDrawer: Equatable {
    case none
    case monitors
    case quality
    case gestures

    var title: String {
        switch self {
        case .none: return ""
        case .monitors: return "选择显示器"
        case .quality: return "画质与实时诊断"
        case .gestures: return "控制模式与手势指南"
        }
    }
}

struct N4SessionDrawerHost: View {
    @Binding var activeDrawer: N4SessionDrawer
    let landscape: Bool
    let chrome: SessionChromeSnapshot
    let telemetry: SessionTelemetryStore
    @Binding var pointerMode: PointerControlMode
    @Binding var showMouseButtons: Bool
    @Binding var portraitSplitDeck: Bool
    @Binding var sensitivity: Double
    @Binding var hapticEnabled: Bool
    let onSelectMonitor: (Int) -> Void
    let onFps: (Int) -> Void
    let onResolution: (ResolutionPreset) -> Void
    let onCodec: (VideoCodec) -> Void
    let onRetryWithTurn: () -> Void
    let onSensitivityChange: (Double) -> Void
    let onHapticsChange: (Bool) -> Void

    var body: some View {
        N4StageAdaptiveDrawer(
            visible: activeDrawer != .none,
            landscape: landscape,
            title: activeDrawer.title,
            onDismiss: { activeDrawer = .none }
        ) {
            switch activeDrawer {
            case .monitors:
                N4MonitorDrawerContent(
                    monitors: chrome.monitors,
                    selectedMonitor: chrome.selectedMonitor,
                    onSelect: onSelectMonitor
                )
            case .quality:
                N4QualityDrawerContent(
                    telemetry: telemetry,
                    chrome: chrome,
                    onFps: onFps,
                    onResolution: onResolution,
                    onCodec: onCodec,
                    onRetryWithTurn: onRetryWithTurn
                )
            case .gestures:
                N4GesturesDrawerContent(
                    pointerMode: $pointerMode,
                    showMouseButtons: $showMouseButtons,
                    portraitSplitDeck: $portraitSplitDeck,
                    sensitivity: $sensitivity,
                    hapticEnabled: $hapticEnabled,
                    onSensitivityChange: onSensitivityChange,
                    onHapticsChange: onHapticsChange
                )
            case .none:
                EmptyView()
            }
        }
    }
}

struct N4MonitorDrawerContent: View {
    @Environment(\.n4Palette) private var n4
    let monitors: [MonitorInfo]
    let selectedMonitor: Int?
    let onSelect: (Int) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS3) {
            if monitors.count > 1 {
                let previewShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
                HStack(spacing: N4TokensGen.spaceS2) {
                    ForEach(Array(monitors.enumerated()), id: \.element.id) { idx, mon in
                        let active = mon.id == selectedMonitor
                        let tileShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                        Button { onSelect(mon.id) } label: {
                            VStack(spacing: 3) {
                                Text("\(idx + 1)")
                                    .font(.system(size: N4TokensGen.textMd, weight: .bold))
                                    .foregroundStyle(active ? n4.stageAccent : n4.stageText)
                                Text("\(mon.width)×\(mon.height)")
                                    .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                                    .foregroundStyle(n4.stageMuted)
                            }
                            .frame(maxWidth: .infinity, minHeight: 62)
                            .background(active ? n4.stageAccent.opacity(0.2) : n4.stageRaised, in: tileShape)
                            .overlay(tileShape.stroke(active ? n4.stageAccent : n4.stageBorder, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(N4TokensGen.spaceS3)
                .background(n4.stageBg, in: previewShape)
                .overlay(previewShape.stroke(n4.stageBorder, lineWidth: 1))
            }

            ForEach(Array(monitors.enumerated()), id: \.element.id) { idx, mon in
                let active = mon.id == selectedMonitor
                let rowShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
                Button { onSelect(mon.id) } label: {
                    HStack(spacing: N4TokensGen.spaceS3) {
                        Image(systemName: "display")
                            .foregroundStyle(active ? n4.stageAccent : n4.stageMuted)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(mon.name.isEmpty ? "显示器 \(idx + 1)" : mon.name)
                                .font(.system(size: N4TokensGen.textBase, weight: .semibold))
                                .foregroundStyle(n4.stageText)
                                .lineLimit(1)
                            let hz = (mon.refreshRate ?? 0) > 0 ? " · \(mon.refreshRate ?? 0)Hz" : ""
                            let prim = (mon.primary ?? false) ? " · 主屏" : ""
                            Text("\(mon.width)×\(mon.height)\(hz)\(prim)")
                                .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                                .foregroundStyle(n4.stageMuted)
                        }
                        Spacer()
                        if active {
                            Image(systemName: "checkmark")
                                .font(.system(size: 14, weight: .bold))
                                .foregroundStyle(n4.stageAccent)
                        }
                    }
                    .padding(N4TokensGen.spaceS3)
                    .background(active ? n4.stageAccent.opacity(0.14) : n4.stageRaised, in: rowShape)
                    .overlay(rowShape.stroke(active ? n4.stageAccent : n4.stageBorder, lineWidth: 1))
                }
                .buttonStyle(.plain)
            }
        }
    }
}

/// Leaf-subscribes to SessionTelemetryStore so live stats updates never rebuild N4SessionView (L-021).
struct N4QualityDrawerContent: View {
    @Environment(\.n4Palette) private var n4
    @ObservedObject var telemetry: SessionTelemetryStore
    let chrome: SessionChromeSnapshot
    let onFps: (Int) -> Void
    let onResolution: (ResolutionPreset) -> Void
    let onCodec: (VideoCodec) -> Void
    let onRetryWithTurn: () -> Void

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

struct N4GesturesDrawerContent: View {
    @Environment(\.n4Palette) private var n4
    @Binding var pointerMode: PointerControlMode
    @Binding var showMouseButtons: Bool
    @Binding var portraitSplitDeck: Bool
    @Binding var sensitivity: Double
    @Binding var hapticEnabled: Bool
    let onSensitivityChange: (Double) -> Void
    let onHapticsChange: (Bool) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS3) {
            Text("指针控制模式")
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(n4.stageMuted)
            HStack(spacing: N4TokensGen.spaceS2) {
                N4StageChip(label: "虚拟鼠标指针", selected: pointerMode.isVirtualMouse) { pointerMode = .virtualMouse }
                N4StageChip(label: "屏幕直接触控", selected: !pointerMode.isVirtualMouse) { pointerMode = .directTouch }
            }

            stageToggleRow("显示悬浮虚拟鼠标按键", isOn: $showMouseButtons)
            stageToggleRow("竖屏单手分屏触控舱", isOn: $portraitSplitDeck)
            stageToggleRow("触感振动反馈", isOn: $hapticEnabled)
                .onChange(of: hapticEnabled) { onHapticsChange($0) }

            HStack {
                Text("指针灵敏度")
                    .font(.system(size: N4TokensGen.textSm, weight: .medium))
                    .foregroundStyle(n4.stageText)
                Spacer()
                Text(String(format: "%.1fx", sensitivity))
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                    .foregroundStyle(n4.stageAccent)
            }
            N4Slider(value: $sensitivity, range: 0.5...2.5, midValue: 1.0, onStage: true)
                .onChange(of: sensitivity) { onSensitivityChange($0) }

            Rectangle().fill(n4.stageBorder).frame(height: 1)
            guideCard("点击与右键", "单指轻点左键；长按或双指轻点触发右键菜单。")
            guideCard("滚动与缩放", "双指滑动滚轮；双指捏合最高 4x 缩放，或使用右下角步进器。")
            guideCard("三指手势", "三指下滑显隐控制舱；三指上滑快速唤起系统输入法。")
        }
    }

    private func stageToggleRow(_ title: String, isOn: Binding<Bool>) -> some View {
        HStack(spacing: N4TokensGen.spaceS3) {
            Text(title)
                .font(.system(size: N4TokensGen.textSm, weight: .medium))
                .foregroundStyle(n4.stageText)
            Spacer()
            N4ToggleSwitch(isOn: isOn, onStage: true)
        }
        .padding(.vertical, 2)
    }

    private func guideCard(_ title: String, _ desc: String) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        return VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.system(size: N4TokensGen.textSm, weight: .semibold))
                .foregroundStyle(n4.stageText)
            Text(desc)
                .font(.system(size: N4TokensGen.textXs))
                .foregroundStyle(n4.stageMuted)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(N4TokensGen.spaceS3)
        .background(n4.stageRaised, in: shape)
        .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
    }
}
