import DeskPeerCore
import SwiftUI

struct N4TurnNodeSelector: View {
    @Environment(\.n4Palette) private var n4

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

    private var normPreferred: String { TurnNodeSelector.normalizeHost(preferredHost) }
    private var normActive: String { TurnNodeSelector.normalizeHost(activeHost) }

    var body: some View {
        let boxShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        let headingFg = inSession ? n4.stageMuted : n4.textSecondary
        let mutedFg = inSession ? n4.stageMuted : n4.textMuted
        let accentFg = inSession ? n4.stageAccent : n4.focusRing
        let boxBg = inSession ? n4.stageBg : n4.grooveStart
        let borderFg = inSession ? n4.stageBorder : n4.divider

        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            HStack(spacing: N4TokensGen.spaceS2) {
                Text(L10n.t("TURN 中继节点"))
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    .foregroundStyle(headingFg)
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                if probeBusy {
                    Text(L10n.t("测速中…"))
                        .font(.system(size: N4TokensGen.textXs, weight: .medium))
                        .foregroundStyle(mutedFg)
                }
                Button(action: onRefresh) {
                    HStack(spacing: N4TokensGen.spaceS1) {
                        Image(systemName: "arrow.clockwise").font(.system(size: N4TokensGen.textXs, weight: .semibold))
                        Text(L10n.t("测速刷新")).font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    }
                    .foregroundStyle(probeBusy ? mutedFg : accentFg)
                    .padding(.horizontal, N4TokensGen.spaceS2)
                    .frame(minHeight: 30)
                    .background(inSession ? n4.stageRaised : n4.raisedStart, in: Capsule())
                    .overlay(Capsule().stroke(borderFg, lineWidth: 1))
                }
                .buttonStyle(.plain)
                .disabled(probeBusy)
            }

            VStack(spacing: N4TokensGen.spaceS2) {
                nodeRow(L10n.t("自动选择（最低延迟）"), sub: nil, selected: normPreferred.isEmpty, active: false, custom: false, probe: nil) {
                    onSelect("")
                }
                ForEach(nodes, id: \.host) { node in
                    let selected = !normPreferred.isEmpty && normPreferred == node.host
                    let active = inSession && isTurnActive && !normActive.isEmpty && normActive == node.host
                    let sub = (!inSession && node.displayName != node.host) ? node.host : nil
                    nodeRow(node.displayName, sub: sub, selected: selected, active: active, custom: node.custom, probe: probes[node.host]) {
                        onSelect(node.host)
                    }
                }
            }

            Text(helperText)
                .font(.system(size: N4TokensGen.textXs))
                .foregroundStyle(mutedFg)
        }
        .padding(N4TokensGen.spaceS3)
        .background(boxBg, in: boxShape)
        .overlay(boxShape.stroke(borderFg, lineWidth: 1))
    }

    private var helperText: String {
        if inSession { return L10n.t("选择节点后将立即通过该 TURN 节点重连当前会话。") }
        if nodes.isEmpty {
            return isSignedIn ? L10n.t("点击测速刷新获取可用 TURN 中继节点。") : L10n.t("登录后将自动发现可用 TURN 中继节点。")
        }
        return L10n.t("自动按延迟选择最快可用 TURN 服务器，也可手动指定中继节点。")
    }

    private func nodeRow(
        _ title: String,
        sub: String?,
        selected: Bool,
        active: Bool,
        custom: Bool,
        probe: TurnNodeProbeResult?,
        action: @escaping () -> Void
    ) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        let titleFg = inSession ? (selected ? n4.stageAccent : n4.stageText) : n4.textPrimary
        let subFg = inSession ? n4.stageMuted : n4.textMuted
        let rowBg = inSession
            ? (selected ? n4.stageAccent.opacity(0.16) : n4.stageRaised)
            : (selected ? n4.thumbStart : n4.raisedStart)
        let strokeFg = selected ? (inSession ? n4.stageAccent : n4.focusRing) : (inSession ? n4.stageBorder : n4.divider)

        return Button(action: action) {
            HStack(spacing: N4TokensGen.spaceS2) {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: N4TokensGen.spaceS1) {
                        Text(title).font(.system(size: N4TokensGen.textSm, weight: .semibold)).foregroundStyle(titleFg).lineLimit(1)
                        if custom {
                            badge(
                                L10n.t("自建"),
                                fg: inSession ? n4.stageAccent : n4.focusRing,
                                bg: inSession ? n4.stageAccent.opacity(0.18) : n4.grooveStart
                            )
                            .layoutPriority(1)
                        }
                    }
                    if let sub, !sub.isEmpty {
                        Text(sub).font(.system(size: N4TokensGen.textXs, design: .monospaced)).foregroundStyle(subFg).lineLimit(1)
                    }
                }
                Spacer(minLength: N4TokensGen.spaceS2)
                if active {
                    badge(L10n.t("当前"), fg: inSession ? n4.stageAccent : n4.focusRing, bg: inSession ? n4.stageAccent.opacity(0.18) : n4.grooveStart)
                }
                if let probe {
                    if probe.reachable, let rttMs = probe.rttMs {
                        badge("\(rttMs) ms", fg: inSession ? n4.stageAccent : n4.success, bg: inSession ? n4.stageAccent.opacity(0.18) : n4.successSoft)
                    } else {
                        badge(L10n.t("不可用"), fg: inSession ? n4.stageDanger : n4.danger, bg: inSession ? n4.stageDanger.opacity(0.18) : n4.dangerSoft)
                    }
                }
                if selected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: N4TokensGen.textBase))
                        .foregroundStyle(inSession ? n4.stageAccent : n4.success)
                }
            }
            .frame(minHeight: 44)
            .padding(.horizontal, N4TokensGen.spaceS3)
            .padding(.vertical, N4TokensGen.spaceS1)
            .background(rowBg, in: shape)
            .overlay(shape.stroke(strokeFg, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }

    private func badge(_ text: String, fg: Color, bg: Color) -> some View {
        Text(text)
            .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
            .foregroundStyle(fg)
            .lineLimit(1)
            .padding(.horizontal, N4TokensGen.spaceS2)
            .padding(.vertical, 3)
            .background(bg, in: Capsule())
    }
}
