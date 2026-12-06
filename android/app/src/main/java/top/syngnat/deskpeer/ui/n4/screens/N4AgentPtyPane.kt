package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.Send
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.AgentSessionState
import top.syngnat.deskpeer.core.session.TerminalKeys
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

private const val PTY_RESIZE_DEBOUNCE_MS = 140L

@Composable
internal fun N4AgentPtyPane(
    agentState: AgentSessionState,
    onBackToChat: () -> Unit,
    onSendText: (String) -> Boolean,
    onSendBytes: (ByteArray) -> Boolean,
    onResize: (Int, Int) -> Unit,
    onClear: () -> Unit,
    onRestart: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val density = LocalDensity.current
    val clipboard = LocalClipboardManager.current
    val outputScroll = rememberScrollState()
    val horizontalOutputScroll = rememberScrollState()
    var command by rememberSaveable { mutableStateOf("") }
    var targetCols by remember { mutableIntStateOf(80) }
    var targetRows by remember { mutableIntStateOf(28) }
    var followOutput by remember { mutableStateOf(true) }

    val inputEnabled = agentState.ptyReady && !agentState.ptyExited
    val canRestart = agentState.hasSelectableAgent && agentState.selectedCwd.isNotBlank()

    LaunchedEffect(targetCols, targetRows) {
        delay(PTY_RESIZE_DEBOUNCE_MS)
        onResize(targetCols, targetRows)
    }

    LaunchedEffect(outputScroll.value, outputScroll.isScrollInProgress) {
        if (outputScroll.isScrollInProgress) {
            followOutput = outputScroll.maxValue == 0 || (outputScroll.maxValue - outputScroll.value) <= 80
        }
    }

    val outputText = remember(agentState.ptyLines) { agentState.ptyLines.joinToString("\n") }
    LaunchedEffect(outputText, outputScroll.maxValue) {
        if (followOutput && !outputScroll.isScrollInProgress) {
            outputScroll.scrollTo(outputScroll.maxValue)
        }
    }

    fun submitLine() {
        if (!inputEnabled) return
        if (command.isEmpty()) {
            onSendBytes(TerminalKeys.ENTER)
        } else if (onSendText("$command\r")) {
            command = ""
            followOutput = true
        }
    }

    Column(modifier = modifier.fillMaxWidth()) {
        if (agentState.supportsStream || agentState.ptyTitle.isNotBlank()) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(n4.stageSurface)
                    .padding(horizontal = N4TokensGen.SpaceS3, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (agentState.supportsStream) {
                    val backShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                    Row(
                        modifier = Modifier
                            .clip(backShape)
                            .background(n4.stageAccent.copy(alpha = 0.16f), backShape)
                            .border(1.dp, n4.stageAccent.copy(alpha = 0.6f), backShape)
                            .clickable(role = Role.Button, onClick = onBackToChat)
                            .padding(horizontal = 10.dp, vertical = 5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        Icon(Icons.AutoMirrored.Outlined.ArrowBack, contentDescription = null, tint = n4.stageAccent, modifier = Modifier.size(14.dp))
                        Text(
                            text = stringResource(R.string.agent_pty_back_to_chat),
                            color = n4.stageAccent,
                            fontSize = N4TokensGen.TextXs,
                            fontWeight = FontWeight.SemiBold,
                        )
                    }
                }
                if (agentState.ptyTitle.isNotBlank()) {
                    Text(
                        text = agentState.ptyTitle,
                        color = n4.stageMuted,
                        fontSize = N4TokensGen.TextXs,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        }

        if (agentState.ptyExited) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(n4.stageSurface)
                    .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = stringResource(R.string.agent_pty_exited_code, agentState.ptyExitCode ?: 0),
                    color = n4.stageMuted,
                    fontSize = N4TokensGen.TextXs,
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                )
                N4AgentPtyKeyChip(
                    label = stringResource(R.string.agent_pty_restart),
                    accent = true,
                    enabled = canRestart,
                    onClick = {
                        followOutput = true
                        onRestart()
                    },
                )
            }
            HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        }

        Box(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .onSizeChanged { size ->
                    if (size.width > 0 && size.height > 0) {
                        val widthDp = with(density) { size.width.toDp().value } - 24f
                        val heightDp = with(density) { size.height.toDp().value } - 20f
                        targetCols = (widthDp / 7.8f).toInt().coerceIn(40, 160)
                        targetRows = (heightDp / 18f).toInt().coerceIn(12, 60)
                    }
                }
                .verticalScroll(outputScroll)
                .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        ) {
            if (!agentState.ptyReady && outputText.isBlank()) {
                val defaultLabel = stringResource(R.string.agent_default_label)
                val label = agentState.selectedAgent?.name?.ifBlank { agentState.selectedAgentId }
                    ?: agentState.selectedAgentId.ifBlank { defaultLabel }
                Text(
                    text = stringResource(R.string.agent_pty_starting, label),
                    color = n4.stageMuted,
                    fontFamily = FontFamily.Monospace,
                    fontSize = N4TokensGen.TextSm,
                )
            } else {
                SelectionContainer {
                    Text(
                        text = outputText,
                        color = n4.stageText,
                        fontFamily = FontFamily.Monospace,
                        fontSize = N4TokensGen.TextSm,
                        lineHeight = 18.sp,
                        softWrap = false,
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(horizontalOutputScroll),
                    )
                }
            }
        }

        HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(n4.stageSurface)
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = N4TokensGen.SpaceS3, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TerminalKeys.quickKeys.forEach { (label, bytes) ->
                N4AgentPtyKeyChip(label = label, enabled = inputEnabled) {
                    onSendBytes(bytes)
                }
            }
            N4AgentPtyKeyChip(label = stringResource(R.string.agent_pty_paste), enabled = inputEnabled) {
                val text = clipboard.getText()?.text
                if (!text.isNullOrEmpty()) onSendText(text)
            }
            N4AgentPtyKeyChip(label = stringResource(R.string.terminal_key_clear), onClick = onClear)
            N4AgentPtyKeyChip(
                label = stringResource(R.string.agent_pty_restart),
                accent = agentState.ptyExited,
                enabled = canRestart,
                onClick = {
                    followOutput = true
                    onRestart()
                },
            )
        }
        N4AgentPtyInputBar(
            command = command,
            enabled = inputEnabled,
            onCommandChange = { command = it },
            onSubmit = ::submitLine,
        )
    }
}

@Composable
private fun N4AgentPtyInputBar(
    command: String,
    enabled: Boolean,
    onCommandChange: (String) -> Unit,
    onSubmit: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val inputShape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val sendDesc = stringResource(R.string.terminal_send)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .background(n4.stageSurface)
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal))
            .windowInsetsPadding(WindowInsets.ime.union(WindowInsets.navigationBars).only(WindowInsetsSides.Bottom))
            .padding(start = N4TokensGen.SpaceS3, end = N4TokensGen.SpaceS3, top = N4TokensGen.SpaceS1, bottom = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Box(
            modifier = Modifier
                .weight(1f)
                .defaultMinSize(minHeight = 42.dp)
                .clip(inputShape)
                .background(if (enabled) n4.stageRaised else n4.stageBg, inputShape)
                .border(1.dp, n4.stageBorder, inputShape)
                .padding(horizontal = N4TokensGen.SpaceS3, vertical = 10.dp),
            contentAlignment = Alignment.CenterStart,
        ) {
            if (command.isEmpty()) {
                Text(
                    text = stringResource(R.string.agent_pty_input_placeholder),
                    color = n4.stageMuted.copy(alpha = if (enabled) 1f else 0.5f),
                    fontFamily = FontFamily.Monospace,
                    fontSize = N4TokensGen.TextSm,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            BasicTextField(
                value = command,
                onValueChange = onCommandChange,
                enabled = enabled,
                singleLine = true,
                textStyle = TextStyle(
                    color = if (enabled) n4.stageText else n4.stageMuted,
                    fontFamily = FontFamily.Monospace,
                    fontSize = N4TokensGen.TextSm,
                ),
                cursorBrush = SolidColor(n4.stageAccent),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                keyboardActions = KeyboardActions(onSend = { onSubmit() }),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        Box(
            modifier = Modifier
                .size(42.dp)
                .clip(inputShape)
                .background(n4.stageAccent.copy(alpha = if (enabled) 0.16f else 0.06f), inputShape)
                .border(1.dp, if (enabled) n4.stageAccent else n4.stageBorder, inputShape)
                .clickable(enabled = enabled, role = Role.Button, onClick = onSubmit)
                .semantics { contentDescription = sendDesc },
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.Send,
                contentDescription = null,
                tint = if (enabled) n4.stageAccent else n4.stageMuted.copy(alpha = 0.45f),
                modifier = Modifier.size(18.dp),
            )
        }
    }
}

@Composable
private fun N4AgentPtyKeyChip(
    label: String,
    accent: Boolean = false,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    val bg = when {
        !enabled -> n4.stageBg
        accent -> n4.stageAccent.copy(alpha = 0.18f)
        else -> n4.stageRaised
    }
    val borderColor = when {
        !enabled -> n4.stageBorder.copy(alpha = 0.6f)
        accent -> n4.stageAccent
        else -> n4.stageBorder
    }
    val textColor = when {
        !enabled -> n4.stageMuted.copy(alpha = 0.45f)
        accent -> n4.stageAccent
        else -> n4.stageText
    }
    Box(
        modifier = Modifier
            .defaultMinSize(minHeight = 36.dp)
            .clip(shape)
            .background(bg, shape)
            .border(1.dp, borderColor, shape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = textColor,
            fontFamily = FontFamily.Monospace,
            fontSize = N4TokensGen.TextXs,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}
