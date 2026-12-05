package top.syngnat.deskpeer.ui.screens

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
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
import androidx.compose.foundation.layout.Spacer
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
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
import androidx.compose.material3.MaterialTheme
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
import top.syngnat.deskpeer.core.session.TerminalKeys
import top.syngnat.deskpeer.ui.theme.DeskPeer12TDarkPalette
import top.syngnat.deskpeer.ui.theme.StageBlack

@Composable
fun TerminalSessionView(
    viewModel: AppViewModel,
    engine: SessionEngine,
    onExit: () -> Unit,
) {
    val p = DeskPeer12TDarkPalette
    val state by engine.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val activity = remember(context) { context.findTerminalActivity() }
    val density = LocalDensity.current
    val outputScroll = rememberScrollState()
    var command by rememberSaveable { mutableStateOf("") }
    var targetCols by remember { mutableIntStateOf(80) }
    var targetRows by remember { mutableIntStateOf(28) }

    BackHandler { onExit() }

    DisposableEffect(activity) {
        if (activity == null) return@DisposableEffect onDispose { }
        activity.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        onDispose {
            activity.window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
    }

    DisposableEffect(lifecycleOwner, engine) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_PAUSE -> engine.onHostPause()
                Lifecycle.Event.ON_RESUME -> engine.onHostResume()
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    LaunchedEffect(targetCols, targetRows) {
        viewModel.resizeTerminal(targetCols, targetRows)
    }

    val outputText = remember(state.terminalLines) { state.terminalLines.joinToString("\n") }
    LaunchedEffect(outputText) {
        outputScroll.scrollTo(outputScroll.maxValue)
    }

    fun submitCommand() {
        if (command.isEmpty()) {
            viewModel.sendTerminalBytes(TerminalKeys.ENTER)
        } else {
            viewModel.sendTerminalText("$command\r")
            command = ""
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(StageBlack)
            .imePadding(),
    ) {
        // Top status bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(p.stageSurface)
                .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
                .padding(horizontal = 12.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = state.targetName,
                        color = p.stageText,
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    TerminalBadge(text = stringResource(R.string.terminal_mode_badge), fg = p.stageAccent, bg = p.accentSoft, border = p.accentBorder)
                    val routeLabel = buildString {
                        append(state.pathLabel.ifBlank { if (engine.isForceTurn) "TURN" else "P2P" })
                        state.rttMs?.let { append(" · ${it}ms") }
                    }
                    TerminalBadge(text = routeLabel, fg = p.stageMuted, bg = p.stageRaised, border = p.stageBorder)
                }
                Text(
                    text = state.terminalTitle.ifBlank {
                        state.terminalShell.ifBlank { stringResource(R.string.terminal_connecting) }
                    },
                    color = p.stageMuted,
                    style = MaterialTheme.typography.labelSmall,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (state.terminalExited) {
                TerminalIconButton(
                    icon = Icons.Outlined.Refresh,
                    contentDescription = stringResource(R.string.terminal_restart),
                    tint = p.stageAccent,
                    onClick = viewModel::restartTerminal,
                )
            }
            TerminalIconButton(
                icon = Icons.Outlined.DeleteSweep,
                contentDescription = stringResource(R.string.terminal_clear),
                tint = p.stageMuted,
                onClick = viewModel::clearTerminal,
            )
            TerminalIconButton(
                icon = Icons.Outlined.PowerSettingsNew,
                contentDescription = stringResource(R.string.accessibility_disconnect),
                tint = p.stageDanger,
                onClick = onExit,
            )
        }
        HorizontalDivider(color = p.stageBorder, thickness = 1.dp)

        // Optional error or exit banner
        state.terminalError?.let { errText ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(p.stageDanger.copy(alpha = 0.16f))
                    .padding(horizontal = 14.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(text = errText, color = p.stageDanger, style = MaterialTheme.typography.bodySmall)
            }
        }
        if (state.terminalExited) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(p.stageSurface)
                    .padding(horizontal = 14.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = stringResource(R.string.terminal_exited_code, state.terminalExitCode ?: 0),
                    color = p.stageMuted,
                    style = MaterialTheme.typography.bodySmall,
                )
                TerminalKeyChip(label = stringResource(R.string.terminal_restart), accent = true, onClick = viewModel::restartTerminal)
            }
            HorizontalDivider(color = p.stageBorder, thickness = 1.dp)
        }

        // Scrollable monospace terminal output canvas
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
                .padding(horizontal = 12.dp, vertical = 10.dp),
        ) {
            if (!state.terminalReady && outputText.isBlank()) {
                Text(
                    text = stringResource(R.string.terminal_starting_shell),
                    color = p.stageMuted,
                    fontFamily = FontFamily.Monospace,
                    fontSize = 13.sp,
                )
            } else {
                SelectionContainer {
                    Text(
                        text = outputText,
                        color = p.stageText,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 13.sp,
                        lineHeight = 18.sp,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }

        HorizontalDivider(color = p.stageBorder, thickness = 1.dp)

        // Quick terminal key strip
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(p.stageSurface)
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 10.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TerminalKeys.quickKeys.forEach { (label, bytes) ->
                TerminalKeyChip(label = label) { viewModel.sendTerminalBytes(bytes) }
            }
            TerminalKeyChip(label = stringResource(R.string.terminal_key_clear)) { viewModel.clearTerminal() }
        }

        // Command input bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(p.stageSurface)
                .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom))
                .padding(start = 10.dp, end = 10.dp, top = 4.dp, bottom = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Box(
                modifier = Modifier
                    .weight(1f)
                    .defaultMinSize(minHeight = 42.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(p.stageRaised)
                    .border(1.dp, p.stageBorder, RoundedCornerShape(12.dp))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                contentAlignment = Alignment.CenterStart,
            ) {
                if (command.isEmpty()) {
                    Text(
                        text = stringResource(R.string.terminal_input_placeholder),
                        color = p.stageMuted,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 13.sp,
                    )
                }
                BasicTextField(
                    value = command,
                    onValueChange = { command = it },
                    singleLine = true,
                    textStyle = TextStyle(
                        color = p.stageText,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 13.sp,
                    ),
                    cursorBrush = SolidColor(p.stageAccent),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                    keyboardActions = KeyboardActions(onSend = { submitCommand() }),
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            val sendDesc = stringResource(R.string.terminal_send)
            Box(
                modifier = Modifier
                    .size(42.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(p.accentSoft)
                    .border(1.dp, p.accentBorder, RoundedCornerShape(12.dp))
                    .clickable(role = Role.Button, onClick = ::submitCommand)
                    .semantics { contentDescription = sendDesc },
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.AutoMirrored.Outlined.Send, contentDescription = null, tint = p.stageAccent, modifier = Modifier.size(18.dp))
            }
        }
    }
}

@Composable
private fun TerminalBadge(text: String, fg: Color, bg: Color, border: Color) {
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(bg)
            .border(1.dp, border, CircleShape)
            .padding(horizontal = 7.dp, vertical = 2.dp),
    ) {
        Text(
            text = text,
            color = fg,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}

@Composable
private fun TerminalIconButton(
    icon: ImageVector,
    contentDescription: String,
    tint: Color,
    onClick: () -> Unit,
) {
    val p = DeskPeer12TDarkPalette
    Box(
        modifier = Modifier
            .size(36.dp)
            .clip(RoundedCornerShape(10.dp))
            .background(p.stageRaised)
            .border(1.dp, p.stageBorder, RoundedCornerShape(10.dp))
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(18.dp))
    }
}

@Composable
private fun TerminalKeyChip(
    label: String,
    accent: Boolean = false,
    onClick: () -> Unit,
) {
    val p = DeskPeer12TDarkPalette
    Box(
        modifier = Modifier
            .defaultMinSize(minHeight = 36.dp)
            .clip(RoundedCornerShape(9.dp))
            .background(if (accent) p.accentSoft else p.stageRaised)
            .border(1.dp, if (accent) p.accentBorder else p.stageBorder, RoundedCornerShape(9.dp))
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = if (accent) p.stageAccent else p.stageText,
            fontFamily = FontFamily.Monospace,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}

private tailrec fun Context.findTerminalActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findTerminalActivity()
    else -> null
}
