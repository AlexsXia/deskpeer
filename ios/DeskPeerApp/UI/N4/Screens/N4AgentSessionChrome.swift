import DeskPeerCore
import PhotosUI
import SwiftUI

struct N4AgentTopBar: View {
    @Environment(\.n4Palette) private var n4
    @ObservedObject var telemetry: SessionTelemetryStore
    let targetName: String
    let agentState: AgentSessionState
    let activeAgentTitle: String
    let activeWorkspaceShort: String
    let hasWorkspace: Bool
    let onOpenPicker: () -> Void
    let onSwitchMode: (AgentInteractionMode) -> Void
    let onNewConversation: () -> Void
    let onOpenTaskBoard: () -> Void
    let onOpenDiff: () -> Void
    let onOpenReview: () -> Void
    let onOpenHandoff: () -> Void
    let onEscalate: (SessionKind) -> Void
    let onDisconnect: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            HStack(spacing: 6) {
                Circle()
                    .fill(agentState.isRunning ? n4.stageWarning : (agentState.catalogLoaded ? n4.stageAccent : n4.stageMuted))
                    .frame(width: 8, height: 8)
                Text(targetName)
                    .font(.system(size: N4TokensGen.textBase, weight: .bold))
                    .foregroundStyle(n4.stageText)
                    .lineLimit(1)
                let rtt = telemetry.rttMs.map { " \($0)ms" } ?? ""
                Text("\(telemetry.pathLabel)\(rtt)")
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                    .foregroundStyle(n4.stageText)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(n4.stageRaised, in: Capsule())
                Spacer(minLength: 4)
                cockpitQuickMenu
                Button(action: onDisconnect) {
                    let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                    HStack(spacing: 4) {
                        Image(systemName: "power").font(.system(size: 12, weight: .semibold))
                        Text(L10n.t("断开")).font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    }
                    .foregroundStyle(n4.stageDanger)
                    .padding(.horizontal, N4TokensGen.spaceS2)
                    .frame(minHeight: 32)
                    .background(n4.stageDanger.opacity(0.18), in: shape)
                    .overlay(shape.stroke(n4.stageDanger.opacity(0.4), lineWidth: 1))
                }
                .buttonStyle(.plain)
            }

            HStack(spacing: N4TokensGen.spaceS2) {
                Button(action: onOpenPicker) {
                    let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                    HStack(spacing: 5) {
                        Image(systemName: "cpu")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(n4.stageAccent)
                        Text(activeAgentTitle)
                            .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                            .foregroundStyle(n4.stageText)
                            .lineLimit(1)
                        Text("·").foregroundStyle(n4.stageMuted)
                        Text(activeWorkspaceShort)
                            .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                            .foregroundStyle(n4.stageMuted)
                            .lineLimit(1)
                        Image(systemName: "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(n4.stageMuted)
                    }
                    .padding(.horizontal, N4TokensGen.spaceS2)
                    .frame(minHeight: 32)
                    .background(n4.stageRaised, in: shape)
                    .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
                }
                .buttonStyle(.plain)
                Spacer(minLength: 4)
                if agentState.interactionMode == .chat && hasWorkspace {
                    Button(action: onOpenTaskBoard) {
                        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                        ZStack(alignment: .topTrailing) {
                            Image(systemName: "rectangle.stack")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(n4.stageText)
                                .frame(width: 32, height: 32)
                                .background(n4.stageRaised, in: shape)
                                .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
                            if !agentState.tasks.isEmpty {
                                Text("\(agentState.tasks.count)")
                                    .font(.system(size: 9, weight: .bold))
                                    .foregroundStyle(n4.stageAccentText)
                                    .padding(.horizontal, 4)
                                    .background(n4.stageAccent, in: Capsule())
                                    .offset(x: 3, y: -3)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(L10n.t("后台任务看板"))

                    Button(action: onOpenDiff) {
                        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                        Image(systemName: "doc.text.magnifyingglass")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(n4.stageText)
                            .frame(width: 32, height: 32)
                            .background(n4.stageRaised, in: shape)
                            .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(L10n.t("代码变更差异"))
                }
                modeSwitcher
                if agentState.interactionMode == .chat && (!agentState.messages.isEmpty || !agentState.conversationId.isEmpty) {
                    Button(action: onNewConversation) {
                        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                        Image(systemName: "square.and.pencil")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(n4.stageText)
                            .frame(width: 32, height: 32)
                            .background(n4.stageRaised, in: shape)
                            .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(L10n.t("新对话"))
                }
            }
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageSurface)
        .overlay(alignment: .bottom) { Rectangle().fill(n4.stageBorder).frame(height: 1) }
    }

    private var modeSwitcher: some View {
        let grooveShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return HStack(spacing: 2) {
            modeSegmentButton(title: L10n.t("对话"), active: agentState.interactionMode == .chat, enabled: agentState.canUseChat) {
                onSwitchMode(.chat)
            }
            modeSegmentButton(title: L10n.t("终端"), active: agentState.interactionMode == .pty, enabled: agentState.canUsePty && hasWorkspace) {
                onSwitchMode(.pty)
            }
        }
        .padding(2)
        .background(n4.stageBg, in: grooveShape)
        .overlay(grooveShape.stroke(n4.stageBorder, lineWidth: 1))
    }

    private var cockpitQuickMenu: some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return Menu {
            Section(L10n.t("无缝切换模式")) {
                Button {
                    onEscalate(.desktop)
                } label: {
                    Label(L10n.t("切换到远程桌面"), systemImage: "desktopcomputer")
                }
                Button {
                    onEscalate(.files)
                } label: {
                    Label(L10n.t("打开工作区文件"), systemImage: "folder")
                }
                Button {
                    onEscalate(.shell)
                } label: {
                    Label(L10n.t("打开同目录终端"), systemImage: "terminal")
                }
            }
            if agentState.interactionMode == .chat && hasWorkspace {
                Section(L10n.t("多 Agent 协作")) {
                    Button(action: onOpenReview) {
                        Label(L10n.t("交叉代码审查"), systemImage: "eye.circle")
                    }
                    Button(action: onOpenHandoff) {
                        Label(L10n.t("交接给其他 Agent"), systemImage: "arrow.triangle.branch")
                    }
                }
            }
        } label: {
            Image(systemName: "ellipsis.circle")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(n4.stageText)
                .frame(width: 32, height: 32)
                .background(n4.stageRaised, in: shape)
                .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
        }
    }

    private func modeSegmentButton(title: String, active: Bool, enabled: Bool, action: @escaping () -> Void) -> some View {
        let pillShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm - 2, style: .continuous)
        return Button(action: action) {
            Text(title)
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(active ? n4.stageAccentText : (enabled ? n4.stageMuted : n4.stageMuted.opacity(0.4)))
                .padding(.horizontal, 10)
                .frame(minHeight: 28)
                .background(active ? n4.stageAccent : Color.clear, in: pillShape)
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
    }
}

struct N4AgentChatComposer: View {
    @Environment(\.n4Palette) private var n4
    @Binding var promptText: String
    @Binding var photoItems: [PhotosPickerItem]
    let modes: [String]
    let selectedMode: String
    let approvalPolicy: String
    let pendingAttachments: [AgentAttachmentItem]
    let searchFilesResults: [AgentFileMatch]
    let isSearchingFiles: Bool
    let isCapturingSnapshot: Bool
    let isDictating: Bool
    let hasAgent: Bool
    let hasWorkspace: Bool
    let isRunning: Bool
    let canSendPrompt: Bool
    let hasReadyAttachments: Bool
    let onSelectMode: (String) -> Void
    let onSelectApprovalPolicy: (String) -> Void
    let onOpenFileImporter: () -> Void
    let onRemoveAttachment: (String) -> Void
    let onSelectSlashCommand: (AgentSlashCommand) -> Void
    let onSelectAtFile: (AgentFileMatch) -> Void
    let onPeekHost: () -> Void
    let onToggleDictation: () -> Void
    let onSend: () -> Void
    let onCancel: () -> Void
    @FocusState private var composerFocused: Bool

    var body: some View {
        let fieldShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        let ready = hasAgent && hasWorkspace
        let canSend = (!promptText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || hasReadyAttachments) && canSendPrompt && !isRunning
        let placeholder = !hasAgent
            ? L10n.t("请先选择可用的远程 Agent")
            : (!hasWorkspace ? L10n.t("请先配置或选择允许的工作目录") : L10n.t("输入任务或问题，发送给远程 Agent…"))

        VStack(spacing: N4TokensGen.spaceS2) {
            N4AgentSlashAtMenus(
                promptText: promptText,
                fileMatches: searchFilesResults,
                isSearchingFiles: isSearchingFiles,
                onSelectSlash: onSelectSlashCommand,
                onSelectFileMatch: onSelectAtFile
            )

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    N4AgentApprovalPolicyMenu(selectedPolicy: approvalPolicy, onSelect: onSelectApprovalPolicy)
                    ForEach(modes, id: \.self) { m in
                        let selected = (m == selectedMode)
                        Button { onSelectMode(m) } label: {
                            Text(AgentModeLabel.localized(for: m))
                                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                                .foregroundStyle(selected ? n4.stageAccentText : n4.stageMuted)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background(selected ? n4.stageAccent : n4.stageRaised, in: Capsule())
                                .overlay(Capsule().stroke(selected ? n4.stageAccent : n4.stageBorder, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                    }
                    if hasWorkspace && !isRunning {
                        Button(action: onPeekHost) {
                            HStack(spacing: 4) {
                                if isCapturingSnapshot {
                                    ProgressView().tint(n4.stageAccent).controlSize(.mini)
                                } else {
                                    Image(systemName: "camera.viewfinder").font(.system(size: 11, weight: .semibold))
                                }
                                Text(L10n.t("看一眼桌面"))
                                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                            }
                            .foregroundStyle(n4.stageText)
                            .padding(.horizontal, 9)
                            .padding(.vertical, 5)
                            .background(n4.stageRaised, in: Capsule())
                            .overlay(Capsule().stroke(n4.stageBorder, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                        .disabled(isCapturingSnapshot)
                    }
                }
            }

            N4AgentPendingAttachmentStrip(
                attachments: pendingAttachments,
                onRemove: onRemoveAttachment
            )

            HStack(alignment: .bottom, spacing: N4TokensGen.spaceS2) {
                N4AgentAttachButtons(
                    photoItems: $photoItems,
                    enabled: hasWorkspace && !isRunning,
                    onOpenFileImporter: onOpenFileImporter
                )
                TextField(placeholder, text: $promptText, axis: .vertical)
                    .font(.system(size: N4TokensGen.textBase))
                    .foregroundStyle(n4.stageText)
                    .lineLimit(1...5)
                    .focused($composerFocused)
                    .disabled(!ready && !isRunning)
                    .padding(.horizontal, N4TokensGen.spaceS3)
                    .padding(.vertical, 10)
                    .background(n4.stageBg, in: fieldShape)
                    .overlay(fieldShape.stroke(composerFocused ? n4.stageAccent : n4.stageBorder, lineWidth: 1))

                Button(action: onToggleDictation) {
                    Image(systemName: isDictating ? "mic.fill" : "mic")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(isDictating ? n4.stageDanger : (ready ? n4.stageText : n4.stageMuted))
                        .frame(width: 36, height: 42)
                        .background(n4.stageBg, in: fieldShape)
                        .overlay(fieldShape.stroke(isDictating ? n4.stageDanger : n4.stageBorder, lineWidth: 1))
                }
                .buttonStyle(.plain)
                .disabled(!ready || isRunning)
                .accessibilityLabel(L10n.t("语音输入"))

                if isRunning {
                    Button(action: onCancel) {
                        HStack(spacing: 4) {
                            Image(systemName: "stop.fill").font(.system(size: 12, weight: .bold))
                            Text(L10n.t("停止")).font(.system(size: N4TokensGen.textSm, weight: .bold))
                        }
                        .foregroundStyle(n4.stageText)
                        .padding(.horizontal, N4TokensGen.spaceS3)
                        .frame(minHeight: 42)
                        .background(n4.stageDanger, in: fieldShape)
                    }
                    .buttonStyle(.plain)
                } else {
                    Button {
                        composerFocused = false
                        onSend()
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.up").font(.system(size: 13, weight: .bold))
                            Text(L10n.t("发送")).font(.system(size: N4TokensGen.textSm, weight: .bold))
                        }
                        .foregroundStyle(n4.stageAccentText)
                        .padding(.horizontal, N4TokensGen.spaceS3)
                        .frame(minHeight: 42)
                        .background(n4.stageAccent, in: fieldShape)
                        .opacity(canSend ? 1.0 : 0.45)
                    }
                    .buttonStyle(.plain)
                    .disabled(!canSend)
                }
            }
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageSurface)
        .overlay(alignment: .top) { Rectangle().fill(n4.stageBorder).frame(height: 1) }
    }
}
