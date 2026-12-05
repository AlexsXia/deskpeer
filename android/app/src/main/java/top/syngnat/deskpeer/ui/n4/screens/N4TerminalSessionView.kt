package top.syngnat.deskpeer.ui.n4.screens

import android.view.WindowManager
import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Send
import androidx.compose.material.icons.outlined.DeleteSweep
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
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
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.syngnat.deskpeer.AppViewModel
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.core.session.SessionUiState
import top.syngnat.deskpeer.core.session.TerminalKeys
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4TerminalSessionView(
    viewModel: AppViewModel,
    engine: SessionEngine,
    onExit: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val state by engine.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val activity = remember(context) { context.findN4Activity() }
    val density = LocalDensity.current
    val outputScroll = rememberScrollState()
    var command by rememberSaveable { mutableStateOf("") }
    var targetCols by remember { mutableIntStateOf(80) }
    var targetRows by remember { mutableIntStateOf(28) }

    BackHandler { onExit() }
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
    LaunchedEffect(targetCols, targetRows) { viewModel.resizeTerminal(targetCols, targetRows) }

    val outputText = remember(state.terminalLines) { state.terminalLines.joinToString("\n") }
    LaunchedEffect(outputText) { outputScroll.scrollTo(outputScroll.maxValue) }

    fun submitCommand() {
        if (command.isEmpty()) viewModel.sendTerminalBytes(TerminalKeys.ENTER)
        else { viewModel.sendTerminalText("$command\r"); command = "" }
    }

    Column(modifier = Modifier.fillMaxSize().background(n4.stageBg).imePadding()) {
        N4TerminalTopBar(state, engine.isForceTurn, viewModel::restartTerminal, viewModel::clearTerminal, onExit)
        HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)

        state.terminalError?.let { errText ->
            Box(Modifier.fillMaxWidth().background(n4.stageDanger.copy(alpha = 0.16f)).padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2)) {
                Text(errText, color = n4.stageDanger, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.Medium)
            }
        }
        if (state.terminalExited) {
            Row(
                modifier = Modifier.fillMaxWidth().background(n4.stageSurface).padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(stringResource(R.string.terminal_exited_code, state.terminalExitCode ?: 0), color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
                N4TerminalKeyChip(stringResource(R.string.terminal_restart), accent = true, onClick = viewModel::restartTerminal)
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
            if (!state.terminalReady && outputText.isBlank()) {
                Text(stringResource(R.string.terminal_starting_shell), color = n4.stageMuted, fontFamily = FontFamily.Monospace, fontSize = N4TokensGen.TextSm)
            } else {
                SelectionContainer {
                    Text(outputText, color = n4.stageText, fontFamily = FontFamily.Monospace, fontSize = N4TokensGen.TextSm, lineHeight = 18.sp, modifier = Modifier.fillMaxWidth())
                }
            }
        }

        HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
        Row(
            modifier = Modifier.fillMaxWidth().background(n4.stageSurface).horizontalScroll(rememberScrollState()).padding(horizontal = N4TokensGen.SpaceS3, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TerminalKeys.quickKeys.forEach { (label, bytes) ->
                N4TerminalKeyChip(label) { viewModel.sendTerminalBytes(bytes) }
            }
            N4TerminalKeyChip(stringResource(R.string.terminal_key_clear), onClick = viewModel::clearTerminal)
        }
        N4TerminalInputBar(command, { command = it }, ::submitCommand)
    }
}

@Composable
private fun N4TerminalTopBar(
    state: SessionUiState,
    isForceTurn: Boolean,
    onRestart: () -> Unit,
    onClear: () -> Unit,
    onExit: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .background(n4.stageSurface)
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = state.targetName,
                    color = n4.stageText,
                    fontSize = N4TokensGen.TextBase,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                N4StatusPill(stringResource(R.string.terminal_mode_badge), n4.stageAccent, n4.stageAccent.copy(alpha = 0.16f))
                val route = buildString {
                    append(state.pathLabel.ifBlank { if (isForceTurn) "TURN" else "P2P" })
                    state.rttMs?.let { append(" · ${it}ms") }
                }
                N4StatusPill(route, n4.stageMuted, n4.stageRaised)
            }
            Text(
                text = state.terminalTitle.ifBlank { state.terminalShell.ifBlank { stringResource(R.string.terminal_connecting) } },
                color = n4.stageMuted,
                fontSize = N4TokensGen.TextXs,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (state.terminalExited) {
            N4TerminalIconButton(Icons.Outlined.Refresh, stringResource(R.string.terminal_restart), n4.stageAccent, onRestart)
        }
        N4TerminalIconButton(Icons.Outlined.DeleteSweep, stringResource(R.string.terminal_clear), n4.stageMuted, onClear)
        N4TerminalIconButton(Icons.Outlined.PowerSettingsNew, stringResource(R.string.accessibility_disconnect), n4.stageDanger, onExit)
    }
}

@Composable
private fun N4TerminalInputBar(
    command: String,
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
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom))
            .padding(start = N4TokensGen.SpaceS3, end = N4TokensGen.SpaceS3, top = N4TokensGen.SpaceS1, bottom = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Box(
            modifier = Modifier
                .weight(1f)
                .defaultMinSize(minHeight = 42.dp)
                .clip(inputShape)
                .background(n4.stageRaised, inputShape)
                .border(1.dp, n4.stageBorder, inputShape)
                .padding(horizontal = N4TokensGen.SpaceS3, vertical = 10.dp),
            contentAlignment = Alignment.CenterStart,
        ) {
            if (command.isEmpty()) {
                Text(stringResource(R.string.terminal_input_placeholder), color = n4.stageMuted, fontFamily = FontFamily.Monospace, fontSize = N4TokensGen.TextSm)
            }
            BasicTextField(
                value = command,
                onValueChange = onCommandChange,
                singleLine = true,
                textStyle = TextStyle(color = n4.stageText, fontFamily = FontFamily.Monospace, fontSize = N4TokensGen.TextSm),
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
                .background(n4.stageAccent.copy(alpha = 0.16f), inputShape)
                .border(1.dp, n4.stageAccent, inputShape)
                .clickable(role = Role.Button, onClick = onSubmit)
                .semantics { contentDescription = sendDesc },
            contentAlignment = Alignment.Center,
        ) {
            Icon(Icons.AutoMirrored.Outlined.Send, contentDescription = null, tint = n4.stageAccent, modifier = Modifier.size(18.dp))
        }
    }
}

@Composable
private fun N4TerminalIconButton(icon: ImageVector, contentDescription: String, tint: Color, onClick: () -> Unit) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    Box(
        modifier = Modifier
            .size(36.dp)
            .clip(shape)
            .background(n4.stageRaised, shape)
            .border(1.dp, n4.stageBorder, shape)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(18.dp))
    }
}

@Composable
private fun N4TerminalKeyChip(label: String, accent: Boolean = false, onClick: () -> Unit) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    Box(
        modifier = Modifier
            .defaultMinSize(minHeight = 36.dp)
            .clip(shape)
            .background(if (accent) n4.stageAccent.copy(alpha = 0.18f) else n4.stageRaised, shape)
            .border(1.dp, if (accent) n4.stageAccent else n4.stageBorder, shape)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = if (accent) n4.stageAccent else n4.stageText,
            fontFamily = FontFamily.Monospace,
            fontSize = N4TokensGen.TextXs,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}
