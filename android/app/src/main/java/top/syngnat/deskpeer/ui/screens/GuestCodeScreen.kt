package top.syngnat.deskpeer.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.RemoteCodeFormatter
import top.syngnat.deskpeer.ui.components.DeskPeerTextField
import top.syngnat.deskpeer.ui.components.PaperBackground
import top.syngnat.deskpeer.ui.components.PaperPanel
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.components.StatusPill
import top.syngnat.deskpeer.ui.components.TopBackBar
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

// GuestCodeScreen implements A03 (Controller-only 12T 3x3 segmented dialer + 3x4 keypad + ONIE TURN + Recent Dial History).
@Composable
fun GuestCodeScreen(
    uiState: AppUiState,
    onBack: () -> Unit,
    onSetForceTurn: (Boolean) -> Unit = {},
    onConnect: (String, Int, String) -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val haptic = LocalHapticFeedback.current
    var digits by rememberSaveable { mutableStateOf("") }
    var connectMode by rememberSaveable { mutableIntStateOf(0) } // 0=Manual approval, 1=Unattended
    var unattendedPin by rememberSaveable { mutableStateOf("") }
    var showPin by rememberSaveable { mutableStateOf(false) }
    var permissionMode by rememberSaveable { mutableIntStateOf(0) } // 0=Full, 1=View, 2=Files

    fun pressKey(key: String) {
        if (uiState.hapticFeedback) {
            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        }
        when (key) {
            "CLEAR" -> digits = ""
            "DEL" -> if (digits.isNotEmpty()) digits = digits.dropLast(1)
            else -> if (digits.length < 9) digits += key
        }
    }

    PaperBackground {
        Column(
            Modifier
                .fillMaxWidth()
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .imePadding()
                .padding(horizontal = 20.dp),
        ) {
            Spacer(Modifier.height(6.dp))
            TopBackBar(title = "", onBack = onBack, trailing = {
                StatusPill(text = stringResource(R.string.guest_eyebrow), color = p.accent)
            })
            Text(stringResource(R.string.guest_title), color = p.textPrimary, style = MaterialTheme.typography.displayMedium)
            Spacer(Modifier.height(4.dp))
            Text(stringResource(R.string.guest_subtitle), color = p.textSecondary, style = MaterialTheme.typography.bodyMedium)
            Spacer(Modifier.height(16.dp))

            // 3x3 Segmented 9-digit Optical Display
            PaperPanel(padding = 16.dp, highlighted = true) {
                Row(
                    modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Min),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    ModeChip(stringResource(R.string.guest_mode_manual), connectMode == 0, Modifier.weight(1f).fillMaxHeight()) { connectMode = 0 }
                    ModeChip(stringResource(R.string.guest_mode_unattended), connectMode == 1, Modifier.weight(1f).fillMaxHeight()) { connectMode = 1 }
                }
                Spacer(Modifier.height(6.dp))
                Text(
                    stringResource(if (connectMode == 0) R.string.guest_mode_manual_hint else R.string.guest_mode_unattended_hint),
                    color = p.textMuted,
                    style = MaterialTheme.typography.bodyMedium,
                )
                Spacer(Modifier.height(12.dp))
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
                ) {
                    repeat(3) { group ->
                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(12.dp))
                                .background(p.surface)
                                .border(1.dp, p.border, RoundedCornerShape(12.dp))
                                .padding(horizontal = 6.dp, vertical = 10.dp),
                            horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally),
                        ) {
                            repeat(3) { pos ->
                                val idx = group * 3 + pos
                                val ch = if (idx < digits.length) digits[idx].toString() else "•"
                                val filled = idx < digits.length
                                Box(
                                    Modifier
                                        .weight(1f)
                                        .height(38.dp)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (filled) p.accentSoft else p.surfaceAlt)
                                        .border(1.dp, if (filled) p.accentBorder else p.border, RoundedCornerShape(8.dp)),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = ch,
                                        color = if (filled) p.accent else p.textMuted,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 20.sp,
                                    )
                                }
                            }
                        }
                    }
                }
                Spacer(Modifier.height(10.dp))
                DeskPeerTextField(
                    value = digits,
                    onValueChange = { raw -> digits = RemoteCodeFormatter.normalize(raw) },
                    label = stringResource(R.string.label_remote_code),
                    enabled = !uiState.busy,
                    modifier = Modifier.testTag("remote_code_field"),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                )
                Spacer(Modifier.height(12.dp))

                // Tactile 3x4 Numeric Keypad
                val rows = listOf(
                    listOf("1", "2", "3"),
                    listOf("4", "5", "6"),
                    listOf("7", "8", "9"),
                    listOf("CLEAR", "0", "DEL"),
                )
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    rows.forEach { row ->
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            row.forEach { key ->
                                val label = when (key) {
                                    "CLEAR" -> stringResource(R.string.keypad_clear)
                                    "DEL" -> "⌫"
                                    else -> key
                                }
                                val isAction = key == "CLEAR" || key == "DEL"
                                val backspaceDesc = stringResource(R.string.accessibility_backspace)
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .height(48.dp)
                                        .clip(RoundedCornerShape(12.dp))
                                        .background(if (isAction) p.surface else p.surfaceAlt)
                                        .border(1.dp, p.border, RoundedCornerShape(12.dp))
                                        .clickable(enabled = !uiState.busy) { pressKey(key) }
                                        .semantics {
                                            if (key == "DEL") contentDescription = backspaceDesc
                                        },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = label,
                                        color = if (isAction) p.textSecondary else p.textPrimary,
                                        fontWeight = if (isAction) FontWeight.Medium else FontWeight.SemiBold,
                                        fontSize = if (isAction) 13.5.sp else 19.sp,
                                    )
                                }
                            }
                        }
                    }
                }

                Spacer(Modifier.height(14.dp))
                // Permission Mode & Manual ONIE TURN Toggle
                Row(
                    modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Min),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    ModeChip(stringResource(R.string.perm_mode_full), permissionMode == 0, Modifier.weight(1f).fillMaxHeight()) { permissionMode = 0 }
                    ModeChip(stringResource(R.string.perm_mode_view), permissionMode == 1, Modifier.weight(1f).fillMaxHeight()) { permissionMode = 1 }
                    ModeChip(stringResource(R.string.perm_mode_files), permissionMode == 2, Modifier.weight(1f).fillMaxHeight()) { permissionMode = 2 }
                }
                Spacer(Modifier.height(10.dp))
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(p.surface)
                        .border(1.dp, p.border, RoundedCornerShape(12.dp))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.settings_use_turn), color = p.textPrimary, style = MaterialTheme.typography.labelLarge)
                        Spacer(Modifier.height(2.dp))
                        Text(stringResource(R.string.settings_use_turn_hint), color = p.textMuted, style = MaterialTheme.typography.labelMedium)
                    }
                    Spacer(Modifier.size(14.dp))
                    Switch(checked = uiState.forceTurn, onCheckedChange = onSetForceTurn)
                }

                if (connectMode == 1) {
                    Spacer(Modifier.height(12.dp))
                    Text(
                        stringResource(R.string.guest_pin_hint),
                        color = p.textMuted,
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    Spacer(Modifier.height(6.dp))
                    DeskPeerTextField(
                        value = unattendedPin,
                        onValueChange = { raw -> unattendedPin = raw.filter(Char::isDigit).take(6) },
                        label = stringResource(R.string.guest_pin_label),
                        enabled = !uiState.busy,
                        modifier = Modifier.testTag("guest_pin_field"),
                        keyboardOptions = KeyboardOptions(
                            keyboardType = KeyboardType.NumberPassword,
                            imeAction = ImeAction.Done,
                        ),
                        visualTransformation = if (showPin) VisualTransformation.None else PasswordVisualTransformation(),
                        trailingIcon = {
                            IconButton(onClick = { showPin = !showPin }) {
                                Icon(
                                    if (showPin) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                    contentDescription = stringResource(
                                        if (showPin) R.string.accessibility_hide_pin else R.string.accessibility_show_pin,
                                    ),
                                    tint = p.textMuted,
                                )
                            }
                        },
                    )
                }

                Spacer(Modifier.height(14.dp))
                PrimaryActionButton(
                    modifier = Modifier.testTag("connect_now"),
                    text = stringResource(if (connectMode == 0) R.string.button_connect_manual else R.string.button_connect_unattended),
                    onClick = { onConnect(digits, permissionMode, if (connectMode == 1) unattendedPin else "") },
                    enabled = !uiState.busy && digits.length == 9 && (connectMode == 0 || unattendedPin.length == 6),
                    loading = uiState.busy,
                    icon = Icons.AutoMirrored.Outlined.ArrowForward,
                )
            }

            if (uiState.recentGuestCodes.isNotEmpty()) {
                Spacer(Modifier.height(16.dp))
                SectionLabel(stringResource(R.string.recent_codes_title), Modifier.padding(start = 4.dp, bottom = 8.dp))
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    uiState.recentGuestCodes.forEach { code ->
                        Box(
                            Modifier
                                .clip(CircleShape)
                                .background(p.surface)
                                .border(1.dp, p.border, CircleShape)
                                .clickable { digits = code }
                                .padding(horizontal = 13.dp, vertical = 8.dp),
                        ) {
                            Text(
                                RemoteCodeFormatter.format(code),
                                color = p.accent,
                                fontFamily = FontFamily.Monospace,
                                style = MaterialTheme.typography.labelLarge,
                            )
                        }
                    }
                }
            }

            Spacer(Modifier.height(16.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(p.surface, RoundedCornerShape(14.dp))
                    .border(1.dp, p.border, RoundedCornerShape(14.dp))
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.Lock, contentDescription = null, tint = p.textMuted, modifier = Modifier.size(14.dp))
                Spacer(Modifier.size(7.dp))
                Text(stringResource(R.string.guest_privacy), color = p.textMuted, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center)
            }
            Spacer(Modifier.height(30.dp))
        }
    }
}

@Composable
private fun ModeChip(text: String, selected: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val p = LocalDeskPeerPalette.current
    Box(
        modifier = modifier
            .defaultMinSize(minHeight = 44.dp)
            .clip(CircleShape)
            .background(if (selected) p.accentSoft else p.surface)
            .border(1.dp, if (selected) p.accentBorder else p.border, CircleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 10.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = text,
            color = if (selected) p.accent else p.textSecondary,
            style = MaterialTheme.typography.labelMedium,
            textAlign = TextAlign.Center,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
