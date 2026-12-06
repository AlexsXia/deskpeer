import DeskPeerCore
import SwiftUI

struct N4AgentWorkspaceSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.n4Palette) private var n4
    @ObservedObject var agentStore: SessionAgentStore

    private var st: AgentSessionState { agentStore.state }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: N4TokensGen.spaceS4) {
                    agentsSection
                    workspaceSection
                    historySection
                }
                .padding(N4TokensGen.spaceS4)
            }
            .background(n4.canvasBg.ignoresSafeArea())
            .navigationTitle(L10n.t("选择 Agent 与目录"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button(L10n.t("关闭")) { dismiss() }
                }
            }
        }
    }

    private var agentsSection: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            N4SectionLabel(text: L10n.t("可用 Agent"))
            ForEach(st.agents) { agent in
                let selected = (agent.id == st.selectedAgentId)
                let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
                Button {
                    agentStore.selectAgent(agent.id)
                    agentStore.requestHistory()
                } label: {
                    HStack(spacing: N4TokensGen.spaceS2) {
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Text(agent.name.isEmpty ? agent.id : agent.name)
                                    .font(.system(size: N4TokensGen.textBase, weight: .semibold))
                                    .foregroundStyle(n4.textPrimary)
                                if !agent.version.isEmpty {
                                    Text(agent.version)
                                        .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                                        .foregroundStyle(n4.textMuted)
                                }
                            }
                            let capText: String = {
                                if agent.supportsStream && agent.supportsPty { return L10n.t("对话 + 终端") }
                                if agent.supportsPty { return L10n.t("仅终端") }
                                return L10n.t("仅对话")
                            }()
                            Text(agent.available ? capText : L10n.t("不可用"))
                                .font(.system(size: N4TokensGen.textXs))
                                .foregroundStyle(agent.available ? n4.textSecondary : n4.danger)
                        }
                        Spacer()
                        if selected {
                            Image(systemName: "checkmark.circle.fill")
                                .foregroundStyle(n4.success)
                        }
                    }
                    .padding(N4TokensGen.spaceS3)
                    .background(n4.raisedGradient, in: shape)
                    .overlay(shape.stroke(selected ? n4.focusRing : n4.divider, lineWidth: 1))
                }
                .buttonStyle(.plain)
                .disabled(!agent.available)
                .opacity(agent.available ? 1.0 : 0.55)
            }
        }
    }

    private var workspaceSection: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            N4SectionLabel(text: L10n.t("允许的工作目录"))
            if st.allowedRoots.isEmpty {
                Text(L10n.t("被控端尚未配置允许的工作目录。"))
                    .font(.system(size: N4TokensGen.textSm))
                    .foregroundStyle(n4.textMuted)
            } else {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(st.allowedRoots, id: \.self) { root in
                            let active = AgentPathHelper.isPath(st.browsingDir, withinRoot: root)
                            Button {
                                agentStore.listDirs(cwd: root)
                            } label: {
                                let label = AgentPathHelper.lastComponent(of: root)
                                Text(label.isEmpty ? root : label)
                                    .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                                    .foregroundStyle(active ? n4.textOnPrimary : n4.textPrimary)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 6)
                                    .background(active ? n4.primaryStart : n4.keycapStart, in: Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                let activeBrowse = st.browsingDir.isEmpty ? (st.selectedCwd.isEmpty ? (st.allowedRoots.first ?? "") : st.selectedCwd) : st.browsingDir
                if !activeBrowse.isEmpty {
                    HStack(spacing: N4TokensGen.spaceS2) {
                        Text(activeBrowse)
                            .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                            .foregroundStyle(n4.textSecondary)
                            .lineLimit(2)
                        Spacer()
                        if let parent = parentInsideRoots(of: activeBrowse) {
                            Button(L10n.t("上一级")) {
                                agentStore.listDirs(cwd: parent)
                            }
                            .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                        }
                        Button(L10n.t("选择此目录")) {
                            agentStore.selectWorkspace(activeBrowse)
                            dismiss()
                        }
                        .font(.system(size: N4TokensGen.textXs, weight: .bold))
                        .foregroundStyle(n4.success)
                    }
                    .padding(N4TokensGen.spaceS2)
                    .background(n4.grooveGradient, in: RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous))
                }

                ForEach(st.currentDirEntries) { entry in
                    let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                    HStack(spacing: N4TokensGen.spaceS2) {
                        Image(systemName: "folder.fill")
                            .font(.system(size: 13))
                            .foregroundStyle(n4.warning)
                        Text(entry.name)
                            .font(.system(size: N4TokensGen.textSm, design: .monospaced))
                            .foregroundStyle(n4.textPrimary)
                            .lineLimit(1)
                        Spacer()
                        if entry.hasChildren {
                            Button {
                                agentStore.listDirs(cwd: entry.path)
                            } label: {
                                Image(systemName: "chevron.right")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(n4.textMuted)
                                    .frame(width: 28, height: 28)
                            }
                            .buttonStyle(.plain)
                        }
                        Button(L10n.t("选择此目录")) {
                            agentStore.selectWorkspace(entry.path)
                            dismiss()
                        }
                        .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                        .foregroundStyle(n4.focusRing)
                    }
                    .padding(.horizontal, N4TokensGen.spaceS3)
                    .padding(.vertical, N4TokensGen.spaceS2)
                    .background(n4.raisedGradient, in: shape)
                    .overlay(shape.stroke(st.selectedCwd == entry.path ? n4.focusRing : n4.divider, lineWidth: 1))
                }
            }
        }
    }

    private var historySection: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            HStack {
                N4SectionLabel(text: L10n.t("最近会话"))
                Spacer()
                Button(L10n.t("新对话")) {
                    agentStore.newConversation()
                    dismiss()
                }
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                Button(L10n.t("刷新历史")) {
                    agentStore.requestHistory()
                }
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
            }
            if st.recentSessions.isEmpty {
                Text(L10n.t("暂无历史会话"))
                    .font(.system(size: N4TokensGen.textSm))
                    .foregroundStyle(n4.textMuted)
            } else {
                ForEach(st.recentSessions) { item in
                    let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                    Button {
                        agentStore.openHistory(item)
                        dismiss()
                    } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(item.title.isEmpty ? item.conversationId : item.title)
                                .font(.system(size: N4TokensGen.textSm, weight: .semibold))
                                .foregroundStyle(n4.textPrimary)
                                .lineLimit(1)
                            Text("\(item.agentId) · \(item.cwd)")
                                .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                                .foregroundStyle(n4.textMuted)
                                .lineLimit(1)
                        }
                        .padding(N4TokensGen.spaceS3)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(n4.raisedGradient, in: shape)
                        .overlay(shape.stroke(st.conversationId == item.conversationId ? n4.focusRing : n4.divider, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private func parentInsideRoots(of path: String) -> String? {
        AgentPathHelper.parentPath(of: path, withinRoots: st.allowedRoots)
    }
}
