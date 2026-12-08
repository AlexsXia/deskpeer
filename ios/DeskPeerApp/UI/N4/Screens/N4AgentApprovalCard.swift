import DeskPeerCore
import SwiftUI

struct N4AgentApprovalCard: View {
    @Environment(\.n4Palette) private var n4
    let approval: AgentApprovalRequest
    let onDecision: (String) -> Void

    private var riskColor: Color {
        switch approval.risk.lowercased() {
        case AgentCockpitPolicy.riskHigh:
            return n4.stageDanger
        case AgentCockpitPolicy.riskLow:
            return n4.stageSuccess
        default:
            return n4.stageWarning
        }
    }

    private var riskLabel: String {
        switch approval.risk.lowercased() {
        case AgentCockpitPolicy.riskHigh:
            return L10n.t("高风险")
        case AgentCockpitPolicy.riskLow:
            return L10n.t("低风险")
        default:
            return L10n.t("中风险")
        }
    }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Image(systemName: "shield.lefthalf.filled")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(riskColor)
                Text(approval.title.isEmpty ? approval.action : approval.title)
                    .font(.system(size: N4TokensGen.textXs, weight: .bold))
                    .foregroundStyle(n4.stageText)
                Spacer()
                Text(riskLabel)
                    .font(.system(size: 10, weight: .bold))
                    .foregroundStyle(riskColor)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(riskColor.opacity(0.16), in: Capsule())
            }

            if !approval.detail.isEmpty {
                Text(approval.detail)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(n4.stageMuted)
                    .lineLimit(4)
            }
            if !approval.reason.isEmpty {
                Text(approval.reason)
                    .font(.system(size: N4TokensGen.textXs))
                    .foregroundStyle(n4.stageMuted)
            }

            if approval.decision.isEmpty {
                HStack(spacing: 6) {
                    decisionButton(
                        title: L10n.t("仅本次允许"),
                        fg: n4.stageAccentText,
                        bg: n4.stageAccent
                    ) {
                        onDecision(AgentCockpitPolicy.approvalAllowOnce)
                    }
                    decisionButton(
                        title: L10n.t("本会话放行"),
                        fg: n4.stageText,
                        bg: n4.stageRaised
                    ) {
                        onDecision(AgentCockpitPolicy.approvalAllowSession)
                    }
                    decisionButton(
                        title: L10n.t("拒绝"),
                        fg: n4.stageDanger,
                        bg: n4.stageDanger.opacity(0.16)
                    ) {
                        onDecision(AgentCockpitPolicy.approvalDeny)
                    }
                }
            } else {
                Text(resolvedDecisionText(approval.decision))
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    .foregroundStyle(approval.decision == AgentCockpitPolicy.approvalDeny ? n4.stageDanger : n4.stageAccent)
            }
        }
        .padding(N4TokensGen.spaceS2)
        .background(n4.stageRaised, in: shape)
        .overlay(shape.stroke(riskColor.opacity(0.45), lineWidth: 1))
    }

    private func decisionButton(title: String, fg: Color, bg: Color, action: @escaping () -> Void) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return Button(action: action) {
            Text(title)
                .font(.system(size: 11, weight: .bold))
                .foregroundStyle(fg)
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(bg, in: shape)
        }
        .buttonStyle(.plain)
    }

    private func resolvedDecisionText(_ decision: String) -> String {
        switch decision {
        case AgentCockpitPolicy.approvalAllowOnce:
            return L10n.t("已允许（仅本次）")
        case AgentCockpitPolicy.approvalAllowSession:
            return L10n.t("已允许（本会话）")
        case AgentCockpitPolicy.approvalDeny:
            return L10n.t("已拒绝")
        default:
            return decision
        }
    }
}

struct N4AgentApprovalPolicyMenu: View {
    @Environment(\.n4Palette) private var n4
    let selectedPolicy: String
    let onSelect: (String) -> Void

    private let policies = [
        AgentCockpitPolicy.approvalPolicyBalanced,
        AgentCockpitPolicy.approvalPolicySafeAuto,
        AgentCockpitPolicy.approvalPolicyStrict,
    ]

    var body: some View {
        Menu {
            ForEach(policies, id: \.self) { pol in
                Button {
                    onSelect(pol)
                } label: {
                    if pol == selectedPolicy {
                        Label(AgentCockpitPolicy.localizedApprovalPolicyLabel(pol), systemImage: "checkmark")
                    } else {
                        Text(AgentCockpitPolicy.localizedApprovalPolicyLabel(pol))
                    }
                }
            }
        } label: {
            HStack(spacing: 4) {
                Image(systemName: "shield.checkered")
                    .font(.system(size: 11, weight: .semibold))
                Text(AgentCockpitPolicy.localizedApprovalPolicyLabel(selectedPolicy))
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
            }
            .foregroundStyle(n4.stageText)
            .padding(.horizontal, 9)
            .padding(.vertical, 5)
            .background(n4.stageRaised, in: Capsule())
            .overlay(Capsule().stroke(n4.stageBorder, lineWidth: 1))
        }
    }
}
