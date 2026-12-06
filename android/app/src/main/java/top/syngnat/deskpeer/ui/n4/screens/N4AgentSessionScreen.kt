package top.syngnat.deskpeer.ui.n4.screens

import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ErrorOutline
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

    Column(modifier = Modifier.fillMaxSize().background(n4.stageBg)) {
        N4AgentTopBar(
            sessionState = sessionState,
            agentState = agentState,
            isForceTurn = engine.isForceTurn,
            onOpenPicker = { tab ->
                pickerInitialTab = tab
                showPicker = true
            },
            onSwitchMode = viewModel::switchAgentMode,
            onNewChat = viewModel::newAgentConversation,
            onExit = onExit,
        )
        HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)

        sessionState.warning?.takeIf { it.isNotBlank() }?.let { warnText ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(n4.warning.copy(alpha = 0.16f))
                    .clickable(onClick = engine::clearWarning)
                    .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = n4.warning, modifier = Modifier.size(15.dp))
                Text(
                    text = warnText,
                    color = n4.stageText,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.weight(1f),
                )
                Icon(Icons.Outlined.Close, contentDescription = null, tint = n4.stageMuted, modifier = Modifier.size(15.dp))
            }
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        }

        agentState.error?.takeIf { it.isNotBlank() }?.let { errText ->
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(n4.stageDanger.copy(alpha = 0.16f))
                    .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
            ) {
                Text(errText, color = n4.stageDanger, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.Medium)
            }
        }

        when {
            !agentState.catalogLoaded -> {
                Box(modifier = Modifier.fillMaxWidth().weight(1f), contentAlignment = Alignment.Center) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3)) {
                        CircularProgressIndicator(color = n4.stageAccent, strokeWidth = 2.5.dp, modifier = Modifier.size(28.dp))
                        Text(stringResource(R.string.agent_loading_catalog), color = n4.stageMuted, fontSize = N4TokensGen.TextSm)
                    }
                }
            }
            agentState.agents.isEmpty() -> {
                Box(modifier = Modifier.fillMaxWidth().weight(1f).padding(N4TokensGen.SpaceS5), contentAlignment = Alignment.Center) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                        Icon(Icons.Outlined.Terminal, contentDescription = null, tint = n4.stageMuted, modifier = Modifier.size(34.dp))
                        Text(stringResource(R.string.agent_no_agents_title), color = n4.stageText, fontSize = N4TokensGen.TextMd, fontWeight = FontWeight.SemiBold)
                        Text(stringResource(R.string.agent_no_agents_body), color = n4.stageMuted, fontSize = N4TokensGen.TextSm, textAlign = TextAlign.Center)
                    }
                }
            }
            agentState.interactionMode == AgentInteractionMode.PTY -> {
                N4AgentPtyPane(
                    agentState = agentState,
                    onBackToChat = { viewModel.switchAgentMode(AgentInteractionMode.CHAT) },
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
                    canSend = agentState.selectedAgentId.isNotBlank() && agentState.selectedAgent?.available != false,
                    onSend = {
                        val toSend = prompt.trim()
                        if (toSend.isNotEmpty()) {
                            prompt = ""
                            viewModel.sendAgentPrompt(toSend)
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
            onListDirs = viewModel::listAgentDirs,
            onSelectWorkspace = viewModel::selectAgentWorkspace,
            onOpenConversation = viewModel::openAgentConversation,
            onNewConversation = viewModel::newAgentConversation,
            onRefreshHistory = viewModel::refreshAgentHistory,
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
    val agentLabel = agentState.selectedAgent?.name?.ifBlank { agentState.selectedAgentId }
        ?: agentState.selectedAgentId.ifBlank { "Agent" }

    val atBottom by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val lastVisible = info.visibleItemsInfo.lastOrNull()?.index ?: 0
            info.totalItemsCount == 0 || lastVisible >= info.totalItemsCount - 2
        }
    }
    val lastMsg = agentState.messages.lastOrNull()
    val scrollSignal = "${agentState.messages.size}:${lastMsg?.text?.length ?: 0}:${lastMsg?.tools?.size ?: 0}:${lastMsg?.thinking?.length ?: 0}"
    LaunchedEffect(scrollSignal) {
        if (agentState.messages.isNotEmpty() && atBottom) {
            listState.animateScrollToItem(agentState.messages.lastIndex)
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
    }
}
