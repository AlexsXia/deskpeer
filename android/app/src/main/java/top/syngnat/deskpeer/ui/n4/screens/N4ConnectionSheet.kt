package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.session.RemoteCodeFormatter
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SegmentedRow
import top.syngnat.deskpeer.ui.n4.kit.N4TextField
import top.syngnat.deskpeer.ui.n4.kit.N4ToggleRow
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun N4ConnectionPrepSheet(
    device: Device,
    forceTurn: Boolean,
    defaultPointerMode: String,
    onSetForceTurn: (Boolean) -> Unit,
    onSetDefaultPointerMode: (String) -> Unit,
    onDismiss: () -> Unit,
    onConnect: (pin: String?, sessionKind: String) -> Unit,
) {
    val n4 = LocalN4Palette.current
    var pin by rememberSaveable(device.id) { mutableStateOf("") }
    var pinError by remember { mutableStateOf(false) }
    var sessionKind by rememberSaveable(device.id) { mutableStateOf(SessionKind.DESKTOP) }
    val isDesktop = sessionKind == SessionKind.DESKTOP
    val isAgentCli = sessionKind == SessionKind.AGENT
    val isRemoteShell = sessionKind == SessionKind.SHELL
    val selectedKindIndex = when (sessionKind) {
        SessionKind.AGENT -> 1
        SessionKind.SHELL -> 2
        else -> 0
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = n4.heroStart,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = N4TokensGen.SpaceS5, vertical = N4TokensGen.SpaceS3),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
        ) {
            Text(
                text = stringResource(R.string.connection_sheet_title, device.name),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextLg,
                fontWeight = FontWeight.Bold,
            )
            if (device.deviceCode.isNotBlank()) {
                Text(
                    text = stringResource(R.string.device_code_label, RemoteCodeFormatter.format(device.deviceCode)),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextSm,
                    fontFamily = FontFamily.Monospace,
                )
            }

            Text(
                text = stringResource(R.string.session_kind_label),
                color = n4.textSecondary,
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
            )
            N4SegmentedRow(
                items = listOf(
                    stringResource(R.string.session_kind_desktop),
                    stringResource(R.string.session_kind_agent),
                    stringResource(R.string.session_kind_shell),
                ),
                selectedIndex = selectedKindIndex,
                onSelect = { idx ->
                    sessionKind = when (idx) {
                        1 -> SessionKind.AGENT
                        2 -> SessionKind.SHELL
                        else -> SessionKind.DESKTOP
                    }
                },
            )

            AnimatedVisibility(
                visible = !isDesktop,
                enter = fadeIn() + expandVertically(),
                exit = fadeOut() + shrinkVertically(),
            ) {
                val hintShape = RoundedCornerShape(N4TokensGen.RadiusMd)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(hintShape)
                        .background(n4.grooveStart, hintShape)
                        .border(1.dp, n4.divider, hintShape)
                        .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Terminal,
                        contentDescription = null,
                        tint = n4.focusRing,
                        modifier = Modifier.size(18.dp),
                    )
                    Text(
                        text = stringResource(
                            if (isRemoteShell) R.string.session_kind_shell_hint else R.string.session_kind_agent_hint,
                        ),
                        color = n4.textSecondary,
                        fontSize = N4TokensGen.TextXs,
                    )
                }
            }

            N4TextField(
                value = pin,
                onValueChange = { next ->
                    pin = next.filter(Char::isDigit).take(6)
                    pinError = false
                },
                label = stringResource(R.string.label_unattended_pin),
                placeholder = stringResource(R.string.helper_unattended_pin),
                isError = pinError,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
            )
            if (pinError) {
                Text(stringResource(R.string.error_pin_length), color = n4.danger, fontSize = N4TokensGen.TextXs)
            }

            AnimatedVisibility(
                visible = isDesktop,
                enter = fadeIn() + expandVertically(),
                exit = fadeOut() + shrinkVertically(),
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                    Text(
                        text = stringResource(R.string.settings_default_pointer_mode),
                        color = n4.textSecondary,
                        fontSize = N4TokensGen.TextXs,
                        fontWeight = FontWeight.SemiBold,
                    )
                    N4SegmentedRow(
                        items = listOf(
                            stringResource(R.string.control_mode_virtual_mouse),
                            stringResource(R.string.control_mode_direct),
                        ),
                        selectedIndex = if (defaultPointerMode == "virtual_mouse") 0 else 1,
                        onSelect = { idx -> onSetDefaultPointerMode(if (idx == 0) "virtual_mouse" else "direct_touch") },
                    )
                }
            }

            N4ToggleRow(
                title = stringResource(R.string.settings_use_turn),
                subtitle = stringResource(R.string.settings_use_turn_hint),
                checked = forceTurn,
                onCheckedChange = onSetForceTurn,
            )

            val buttonRes = when {
                isAgentCli && pin.isNotEmpty() -> R.string.connect_agent_cli_unattended
                isAgentCli -> R.string.connect_agent_cli
                isRemoteShell && pin.isNotEmpty() -> R.string.connect_remote_shell_unattended
                isRemoteShell -> R.string.connect_remote_shell
                pin.isNotEmpty() -> R.string.connect_unattended
                else -> R.string.connect_direct
            }
            N4PrimaryButton(
                text = stringResource(buttonRes),
                enabled = device.online,
                icon = if (!isDesktop) Icons.Outlined.Terminal else Icons.AutoMirrored.Outlined.ArrowForward,
                onClick = {
                    if (pin.isNotEmpty() && pin.length != 6) {
                        pinError = true
                    } else {
                        onConnect(pin.ifEmpty { null }, sessionKind)
                    }
                },
            )
            Spacer(Modifier.height(N4TokensGen.SpaceS4))
        }
    }
}
