import DeskPeerCore
import SwiftUI

struct TurnNodeSelectorView: View {
    @Environment(\.deskPeerPalette) private var p

    let preferredHost: String
    let nodes: [TurnNodeInfo]
    let probes: [String: TurnNodeProbeResult]
    let probeBusy: Bool
    let activeHost: String
    let isTurnActive: Bool
    let isSignedIn: Bool
    let inSession: Bool
    let onSelect: (String) -> Void
    let onRefresh: () -> Void

    private var normalizedPreferred: String {
        TurnNodeSelector.normalizeHost(preferredHost)
    }

    private var normalizedActive: String {
        TurnNodeSelector.normalizeHost(activeHost)
    }

    var body: some View {
        let primaryText = inSession ? p.stageText : p.textPrimary
        let mutedText = inSession ? p.stageMuted : p.textMuted
        let accentColor = inSession ? p.stageAccent : p.accent
        let rowBg = inSession ? p.stageSurface : p.surfaceAlt
        let borderIdle = inSession ? p.stageBorder : p.border

        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text("TURN 中继节点")
                    .font(inSession ? .caption.weight(.semibold) : .subheadline.weight(.semibold))
                    .foregroundStyle(inSession ? mutedText : primaryText)
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                if probeBusy {
                    Text("测速中…")
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(mutedText)
                }
                Button(action: onRefresh) {
                    HStack(spacing: 4) {
                        Image(systemName: "arrow.clockwise")
                            .font(.caption.weight(.semibold))
                        Text("测速刷新")
                            .font(.caption.weight(.semibold))
                    }
                    .foregroundStyle(probeBusy ? mutedText : accentColor)
                    .padding(.horizontal, 10)
                    .frame(minHeight: 30)
                    .background(rowBg, in: Capsule())
                    .overlay(Capsule().stroke(borderIdle, lineWidth: 1))
                }
                .buttonStyle(.plain)
                .disabled(probeBusy)
            }

            VStack(spacing: 8) {
                nodeRow(
                    title: "自动选择（最低延迟）",
                    subtitle: nil,
                    selected: normalizedPreferred.isEmpty,
                    isActiveTag: false,
                    isCustom: false,
                    probe: nil
                ) {
                    onSelect("")
                }

                ForEach(nodes, id: \.host) { node in
                    let isSelected = !normalizedPreferred.isEmpty && normalizedPreferred == node.host
                    let showActive = inSession && isTurnActive && !normalizedActive.isEmpty && normalizedActive == node.host
                    let subtitle = (!inSession && node.displayName != node.host) ? node.host : nil
                    nodeRow(
                        title: node.displayName,
                        subtitle: subtitle,
                        selected: isSelected,
                        isActiveTag: showActive,
                        isCustom: node.custom,
                        probe: probes[node.host]
                    ) {
                        onSelect(node.host)
                    }
                }
            }

            Text(helperText)
                .font(.caption)
                .foregroundStyle(mutedText)
        }
    }

    private var helperText: String {
        if inSession {
            return "选择节点后将立即通过该 TURN 节点重连当前会话。"
        }
        if nodes.isEmpty {
            return isSignedIn ? "点击测速刷新获取可用 TURN 中继节点。" : "登录后将自动发现可用 TURN 中继节点。"
        }
        return "自动按延迟选择最快可用 TURN 服务器，也可手动指定中继节点。"
    }

    private func nodeRow(
        title: String,
        subtitle: String?,
        selected: Bool,
        isActiveTag: Bool,
        isCustom: Bool,
        probe: TurnNodeProbeResult?,
        action: @escaping () -> Void
    ) -> some View {
        let primaryText = inSession ? p.stageText : p.textPrimary
        let mutedText = inSession ? p.stageMuted : p.textMuted
        let accentColor = inSession ? p.stageAccent : p.accent
        let rowBg = inSession
            ? (selected ? p.stageAccent.opacity(0.14) : p.stageSurface)
            : (selected ? p.accentSoft : p.surfaceAlt)
        let borderColor = selected ? accentColor : (inSession ? p.stageBorder : p.border)
        let shape = RoundedRectangle(cornerRadius: 12, style: .continuous)

        return Button(action: action) {
            HStack(spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(title)
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(selected ? accentColor : primaryText)
                            .lineLimit(1)
                        if isCustom {
                            tagPill(
                                text: "自建",
                                fg: accentColor,
                                bg: inSession ? p.stageAccent.opacity(0.16) : p.accentSoft
                            )
                            .layoutPriority(1)
                        }
                    }
                    if let subtitle, !subtitle.isEmpty {
                        Text(subtitle)
                            .font(.caption2.monospaced())
                            .foregroundStyle(mutedText)
                            .lineLimit(1)
                    }
                }
                Spacer(minLength: 8)
                if isActiveTag {
                    tagPill(text: "当前", fg: accentColor, bg: accentColor.opacity(0.15))
                }
                if let probe {
                    if probe.reachable, let rttMs = probe.rttMs {
                        tagPill(
                            text: "\(rttMs) ms",
                            fg: inSession ? p.stageAccent : p.success,
                            bg: inSession ? p.stageAccent.opacity(0.16) : p.successSoft
                        )
                    } else {
                        tagPill(
                            text: "不可用",
                            fg: inSession ? p.stageDanger : p.danger,
                            bg: inSession ? p.stageDanger.opacity(0.18) : p.dangerSoft
                        )
                    }
                }
                if selected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.subheadline)
                        .foregroundStyle(accentColor)
                }
            }
            .frame(minHeight: 44)
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(shape.fill(rowBg))
            .overlay(shape.stroke(borderColor, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }

    private func tagPill(text: String, fg: Color, bg: Color) -> some View {
        Text(text)
            .font(.caption.weight(.semibold).monospacedDigit())
            .foregroundStyle(fg)
            .lineLimit(1)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(bg, in: Capsule())
    }
}
