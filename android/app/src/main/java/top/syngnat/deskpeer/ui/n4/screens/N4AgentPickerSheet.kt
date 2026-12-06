package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AddComment
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.History
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.AgentDescriptor
import top.syngnat.deskpeer.core.model.AgentHistoryItem
import top.syngnat.deskpeer.core.session.AgentSessionState
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SegmentedRow
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import java.text.DateFormat
import java.util.Date

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun N4AgentPickerSheet(
    state: AgentSessionState,
    initialTab: Int = 0,
    onSelectAgent: (String) -> Unit,
    onListDirs: (String) -> Unit,
    onSelectWorkspace: (String) -> Unit,
    onOpenConversation: (AgentHistoryItem) -> Unit,
    onNewConversation: () -> Unit,
    onRefreshHistory: () -> Unit,
    onDismiss: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    var activeTab by rememberSaveable { mutableIntStateOf(initialTab.coerceIn(0, 2)) }

    LaunchedEffect(activeTab) {
        when (activeTab) {
            1 -> {
                val targetDir = state.browsingDir.ifBlank {
                    state.selectedCwd.ifBlank { state.allowedRoots.firstOrNull().orEmpty() }
                }
                if (targetDir.isNotBlank()) onListDirs(targetDir)
            }
            2 -> onRefreshHistory()
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = n4.heroStart,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS2),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
        ) {
            Text(
                text = stringResource(R.string.agent_picker_title),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextLg,
                fontWeight = FontWeight.Bold,
            )
            N4SegmentedRow(
                items = listOf(
                    stringResource(R.string.agent_picker_tab_agents),
                    stringResource(R.string.agent_picker_tab_workspace),
                    stringResource(R.string.agent_picker_tab_history),
                ),
                selectedIndex = activeTab,
                onSelect = { activeTab = it },
            )

            when (activeTab) {
                0 -> N4AgentListTab(
                    agents = state.agents,
                    selectedId = state.selectedAgentId,
                    onSelect = { id ->
                        onSelectAgent(id)
                        onDismiss()
                    },
                )
                1 -> N4WorkspaceBrowserTab(
                    state = state,
                    onListDirs = onListDirs,
                    onUseFolder = { dir ->
                        onSelectWorkspace(dir)
                        onDismiss()
                    },
                )
                else -> N4HistoryListTab(
                    history = state.history,
                    onNewChat = {
                        onNewConversation()
                        onDismiss()
                    },
                    onOpen = { item ->
                        onOpenConversation(item)
                        onDismiss()
                    },
                )
            }
            Spacer(Modifier.height(N4TokensGen.SpaceS4))
        }
    }
}

@Composable
private fun N4AgentListTab(
    agents: List<AgentDescriptor>,
    selectedId: String,
    onSelect: (String) -> Unit,
) {
    val n4 = LocalN4Palette.current
    if (agents.isEmpty()) {
        Text(
            text = stringResource(R.string.agent_no_agents_body),
            color = n4.textSecondary,
            fontSize = N4TokensGen.TextSm,
            modifier = Modifier.padding(vertical = N4TokensGen.SpaceS4),
        )
        return
    }
    LazyColumn(
        modifier = Modifier.fillMaxWidth().heightIn(max = 360.dp),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        items(agents, key = { it.id }) { agent ->
            val selected = agent.id == selectedId
            val shape = RoundedCornerShape(N4TokensGen.RadiusMd)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(shape)
                    .background(if (selected) n4.grooveStart else n4.raisedStart, shape)
                    .border(1.dp, if (selected) n4.focusRing else n4.divider, shape)
                    .clickable(enabled = agent.available) { onSelect(agent.id) }
                    .padding(N4TokensGen.SpaceS3),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
            ) {
                Icon(
                    imageVector = Icons.Outlined.Terminal,
                    contentDescription = null,
                    tint = if (selected) n4.focusRing else n4.textSecondary,
                    modifier = Modifier.size(20.dp),
                )
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            text = agent.name.ifBlank { agent.id },
                            color = if (agent.available) n4.textPrimary else n4.textMuted,
                            fontSize = N4TokensGen.TextBase,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (agent.version.isNotBlank()) {
                            Text(
                                text = agent.version,
                                color = n4.textMuted,
                                fontSize = N4TokensGen.TextXs,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        N4StatusPill(
                            text = stringResource(if (agent.available) R.string.agent_badge_available else R.string.agent_badge_unavailable),
                            fg = if (agent.available) n4.success else n4.textMuted,
                            bg = if (agent.available) n4.successSoft else n4.grooveStart,
                        )
                        if (agent.supportsStream) {
                            N4StatusPill(stringResource(R.string.agent_badge_stream), n4.textSecondary, n4.grooveStart)
                        }
                        if (agent.supportsPty) {
                            N4StatusPill(stringResource(R.string.agent_badge_pty), n4.textSecondary, n4.grooveStart)
                        }
                    }
                }
                if (selected) {
                    Icon(Icons.Outlined.Check, contentDescription = null, tint = n4.focusRing, modifier = Modifier.size(20.dp))
                }
            }
        }
    }
}

@Composable
private fun N4HistoryListTab(
    history: List<AgentHistoryItem>,
    onNewChat: () -> Unit,
    onOpen: (AgentHistoryItem) -> Unit,
) {
    val n4 = LocalN4Palette.current
    Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
        N4SecondaryButton(
            text = stringResource(R.string.agent_new_chat),
            icon = Icons.Outlined.AddComment,
            onClick = onNewChat,
        )
        if (history.isEmpty()) {
            Box(
                modifier = Modifier.fillMaxWidth().padding(vertical = N4TokensGen.SpaceS4),
                contentAlignment = Alignment.Center,
            ) {
                Text(stringResource(R.string.agent_history_empty), color = n4.textMuted, fontSize = N4TokensGen.TextSm)
            }
            return
        }
        LazyColumn(
            modifier = Modifier.fillMaxWidth().heightIn(max = 300.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            items(history, key = { "${it.agentId}:${it.conversationId}" }) { item ->
                val rowShape = RoundedCornerShape(N4TokensGen.RadiusMd)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(rowShape)
                        .background(n4.raisedStart, rowShape)
                        .border(1.dp, n4.divider, rowShape)
                        .clickable { onOpen(item) }
                        .padding(N4TokensGen.SpaceS3),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
                ) {
                    Icon(Icons.Outlined.History, contentDescription = null, tint = n4.textMuted, modifier = Modifier.size(18.dp))
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = item.title.ifBlank { stringResource(R.string.agent_history_untitled) },
                            color = n4.textPrimary,
                            fontSize = N4TokensGen.TextSm,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        val timeText = if (item.updatedAt > 0L) {
                            DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT).format(Date(item.updatedAt * 1000L))
                        } else {
                            ""
                        }
                        val meta = buildString {
                            append(item.agentId)
                            if (item.cwd.isNotBlank()) append(" · ${shortPathLabel(item.cwd)}")
                            if (timeText.isNotBlank()) append(" · $timeText")
                        }
                        Text(
                            text = meta,
                            color = n4.textMuted,
                            fontSize = N4TokensGen.TextXs,
                            fontFamily = FontFamily.Monospace,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
    }
}
