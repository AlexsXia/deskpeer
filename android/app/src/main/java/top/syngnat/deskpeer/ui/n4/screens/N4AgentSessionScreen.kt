package top.syngnat.deskpeer.ui.n4.screens

import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.FolderOff
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.syngnat.deskpeer.AppViewModel
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.AgentInteractionMode
import top.syngnat.deskpeer.core.session.AgentSessionState
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4AgentSessionScreen(
    viewModel: AppViewModel,
    engine: SessionEngine,
    onExit: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val sessionState by engine.state.collectAsStateWithLifecycle()
    val agentState by engine.agentState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val clipboard = LocalClipboardManager.current
    val activity = remember(context) { context.findN4Activity() }
    val copiedLabel = stringResource(R.string.agent_copied)

    var prompt by rememberSaveable { mutableStateOf("") }
    var showPicker by rememberSaveable { mutableStateOf(false) }
    var pickerInitialTab by rememberSaveable { mutableIntStateOf(0) }

    BackHandler {
        if (showPicker) showPicker = false else onExit()
    }

    DisposableEffect(activity) {
        if (activity == null) return@DisposableEffect onDispose { }
        activity.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        onDispose { activity.window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON) }
    }

    DisposableEffect(lifecycleOwner, engine) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_PAUSE) engine.onHostPause()
            if (event == Lifecycle.Event.ON_RESUME) engine.onHostResume()
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    fun copyToClipboard(text: String) {
        if (text.isEmpty()) return
        clipboard.setText(AnnotatedString(text))
        viewModel.showNotice(copiedLabel)
    }

    fun openPickerTab(tab: Int) {
        pickerInitialTab = tab.coerceIn(0, 2)
        showPicker = true
    }

    Column(modifier = Modifier.fillMaxSize().background(n4.stageBg)) {
        N4AgentTopBar(
            sessionState = sessionState,
            agentState = agentState,
            isForceTurn = engine.isForceTurn,
            onOpenPicker = ::openPickerTab,
            onSwitchMode = viewModel::switchAgentMode,
            onNewChat = viewModel::newAgentConversation,
            onExit = onExit,
        )
        HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)

        sessionState.warning?.takeIf { it.isNotBlank() }?.let { warnText ->
            N4AgentBannerRow(
                text = warnText,
                icon = Icons.Outlined.ErrorOutline,
                tint = n4.warning,
                bg = n4.warning.copy(alpha = 0.16f),
                dismissible = true,
                onClick = engine::clearWarning,
            )
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        }

        if (agentState.catalogLoaded && agentState.allowedRoots.isEmpty()) {
            N4AgentBannerRow(
                text = stringResource(R.string.agent_no_roots_banner),
                icon = Icons.Outlined.FolderOff,
                tint = n4.warning,
                bg = n4.warning.copy(alpha = 0.16f),
                dismissible = false,
                onClick = { openPickerTab(1) },
            )
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        } else if (agentState.catalogLoaded && agentState.agents.isNotEmpty() && !agentState.hasSelectableAgent) {
            N4AgentBannerRow(
                text = stringResource(R.string.agent_no_selectable_agent_banner),
                icon = Icons.Outlined.ErrorOutline,
                tint = n4.warning,
                bg = n4.warning.copy(alpha = 0.16f),
                dismissible = false,
                onClick = { openPickerTab(0) },
            )
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        }

        agentState.error?.takeIf { it.isNotBlank() }?.let { errText ->
            N4AgentBannerRow(
                text = errText,
                icon = Icons.Outlined.ErrorOutline,
                tint = n4.stageDanger,
                bg = n4.stageDanger.copy(alpha = 0.16f),
                dismissible = true,
                onClick = viewModel::clearAgentError,
            )
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        }

        when {
            !agentState.catalogLoaded -> {
                Box(modifier = Modifier.fillMaxWidth().weight(1f).padding(N4TokensGen.SpaceS5), contentAlignment = Alignment.Center) {
                    val catalogErr = agentState.catalogError?.takeIf { it.isNotBlank() }
                    if (catalogErr != null && !agentState.catalogLoading) {
                        Column(
                            modifier = Modifier.widthIn(max = 340.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
                        ) {
                            Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = n4.stageDanger, modifier = Modifier.size(34.dp))
                            Text(
                                text = stringResource(R.string.agent_catalog_load_failed),
                                color = n4.stageText,
                                fontSize = N4TokensGen.TextMd,
                                fontWeight = FontWeight.SemiBold,
                                textAlign = TextAlign.Center,
                            )
                            Text(
                                text = catalogErr,
                                color = n4.stageMuted,
                                fontSize = N4TokensGen.TextSm,
                                textAlign = TextAlign.Center,
                            )
                            N4PrimaryButton(
                                text = stringResource(R.string.agent_catalog_retry),
                                icon = Icons.Outlined.Refresh,
                                onClick = { viewModel.refreshAgentCatalog() },
                            )
                        }
                    } else {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3)) {
                            CircularProgressIndicator(color = n4.stageAccent, strokeWidth = 2.5.dp, modifier = Modifier.size(28.dp))
                            Text(stringResource(R.string.agent_loading_catalog), color = n4.stageMuted, fontSize = N4TokensGen.TextSm)
                        }
                    }
                }
            }
            agentState.agents.isEmpty() -> {
                Box(modifier = Modifier.fillMaxWidth().weight(1f).padding(N4TokensGen.SpaceS5), contentAlignment = Alignment.Center) {
                    Column(
                        modifier = Modifier.widthIn(max = 340.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
                    ) {
                        Icon(Icons.Outlined.Terminal, contentDescription = null, tint = n4.stageMuted, modifier = Modifier.size(34.dp))
                        Text(stringResource(R.string.agent_no_agents_title), color = n4.stageText, fontSize = N4TokensGen.TextMd, fontWeight = FontWeight.SemiBold)
                        Text(stringResource(R.string.agent_no_agents_body), color = n4.stageMuted, fontSize = N4TokensGen.TextSm, textAlign = TextAlign.Center)
                        Spacer(Modifier.height(N4TokensGen.SpaceS2))
                        N4SecondaryButton(
                            text = stringResource(R.string.agent_refresh_catalog),
                            icon = Icons.Outlined.Refresh,
                            enabled = !agentState.catalogLoading,
                            onClick = { viewModel.refreshAgentCatalog() },
                        )
                    }
                }
            }
            agentState.interactionMode == AgentInteractionMode.PTY -> {
                N4AgentPtyPane(
                    agentState = agentState,
                    onBackToChat = { viewModel.switchAgentMode(AgentInteractionMode.CHAT) },
                    onOpenWorkspacePicker = { openPickerTab(1) },
                    onSendText = viewModel::sendAgentPtyText,
                    onSendBytes = viewModel::sendAgentPtyBytes,
                    onResize = viewModel::resizeAgentPty,
                    onClear = viewModel::clearAgentPty,
                    onRestart = viewModel::restartAgentPty,
                    modifier = Modifier.weight(1f),
                )
            }
            else -> {
                N4AgentChatBody(
                    agentState = agentState,
                    onCopyText = ::copyToClipboard,
                    modifier = Modifier.weight(1f),
                )
                HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
                val modes = agentState.selectedAgent?.modes.orEmpty()
                val agentDisplayName = agentState.selectedAgent?.name?.ifBlank { agentState.selectedAgentId }
                    ?: agentState.selectedAgentId
                N4AgentComposerBar(
                    prompt = prompt,
                    onPromptChange = { prompt = it },
                    agentName = agentDisplayName,
                    availableModes = modes,
                    selectedMode = agentState.selectedMode,
                    onCycleMode = {
                        if (modes.isNotEmpty()) {
                            val idx = modes.indexOf(agentState.selectedMode)
                            viewModel.selectAgentMode(modes[(idx + 1) % modes.size])
                        }
                    },
                    isRunning = agentState.isRunning,
                    canSend = agentState.canSend,
                    onSend = {
                        val toSend = prompt.trim()
                        if (toSend.isNotEmpty() && viewModel.sendAgentPrompt(toSend)) {
                            prompt = ""
                        }
                    },
                    onStop = viewModel::cancelAgentRun,
                )
            }
        }
    }

    if (showPicker) {
        N4AgentPickerSheet(
            state = agentState,
            initialTab = pickerInitialTab,
            onSelectAgent = viewModel::selectAgent,
            onRefreshCatalog = { viewModel.refreshAgentCatalog() },
            onListDirs = viewModel::listAgentDirs,
            onSelectWorkspace = viewModel::selectAgentWorkspace,
            onAddRoot = { viewModel.addAgentRoot(it) },
            onOpenConversation = viewModel::openAgentConversation,
            onNewConversation = viewModel::newAgentConversation,
            onRefreshHistory = viewModel::refreshAgentHistory,
            onClearError = viewModel::clearAgentError,
            onDismiss = { showPicker = false },
        )
    }
}

@Composable
private fun N4AgentChatBody(
    agentState: AgentSessionState,
    onCopyText: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val listState = rememberLazyListState()
    val defaultLabel = stringResource(R.string.agent_default_label)
    val agentLabel = agentState.selectedAgent?.name?.ifBlank { agentState.selectedAgentId }
        ?: agentState.selectedAgentId.ifBlank { defaultLabel }

    val atBottom by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val total = info.totalItemsCount
            if (total == 0) return@derivedStateOf true
            val lastVisible = info.visibleItemsInfo.lastOrNull() ?: return@derivedStateOf true
            lastVisible.index >= total - 1 ||
                (lastVisible.index == total - 2 && lastVisible.offset + lastVisible.size <= info.viewportEndOffset + 96)
        }
    }
    val lastMsg = agentState.messages.lastOrNull()
    val lastToolOutLen = lastMsg?.tools?.sumOf { it.output.length } ?: 0
    val scrollSignal = "${agentState.messages.size}:${lastMsg?.text?.length ?: 0}:${lastMsg?.tools?.size ?: 0}:$lastToolOutLen:${lastMsg?.thinking?.length ?: 0}:${lastMsg?.streaming}"
    LaunchedEffect(scrollSignal) {
        if (agentState.messages.isNotEmpty() && atBottom && !listState.isScrollInProgress) {
            listState.scrollToItem(agentState.messages.size)
        }
    }

    if (agentState.messages.isEmpty()) {
        Box(modifier = modifier.fillMaxWidth().padding(N4TokensGen.SpaceS5), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                Icon(Icons.Outlined.Terminal, contentDescription = null, tint = n4.stageAccent, modifier = Modifier.size(32.dp))
                Text(
                    text = stringResource(R.string.agent_empty_chat_title, agentLabel),
                    color = n4.stageText,
                    fontSize = N4TokensGen.TextMd,
                    fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center,
                )
                if (agentState.selectedCwd.isNotBlank()) {
                    Text(
                        text = stringResource(R.string.agent_empty_chat_body, agentState.selectedCwd),
                        color = n4.stageMuted,
                        fontSize = N4TokensGen.TextSm,
                        textAlign = TextAlign.Center,
                    )
                }
                if (agentState.conversationId.isNotBlank()) {
                    Spacer(Modifier.height(4.dp))
                    N4StatusPill(
                        text = stringResource(R.string.agent_resuming_conversation, agentState.conversationId.take(12)),
                        fg = n4.stageAccent,
                        bg = n4.stageAccent.copy(alpha = 0.16f),
                    )
                }
            }
        }
        return
    }

    LazyColumn(
        state = listState,
        modifier = modifier.fillMaxWidth(),
        contentPadding = PaddingValues(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS3),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
    ) {
        items(agentState.messages, key = { it.id }) { msg ->
            N4AgentMessageItem(
                message = msg,
                agentLabel = agentLabel,
                onCopyText = onCopyText,
            )
        }
        item(key = "__agent_chat_bottom_anchor__") {
            Spacer(Modifier.height(1.dp))
        }
    }
}
