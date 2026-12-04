package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.Device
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
    onConnect: (String?) -> Unit,
) {
    val n4 = LocalN4Palette.current
    var pin by rememberSaveable(device.id) { mutableStateOf("") }
    var pinError by remember { mutableStateOf(false) }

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

            N4ToggleRow(
                title = stringResource(R.string.settings_use_turn),
                subtitle = stringResource(R.string.settings_use_turn_hint),
                checked = forceTurn,
                onCheckedChange = onSetForceTurn,
            )

            N4PrimaryButton(
                text = stringResource(if (pin.isNotEmpty()) R.string.connect_unattended else R.string.connect_direct),
                enabled = device.online,
                icon = Icons.AutoMirrored.Outlined.ArrowForward,
                onClick = {
                    if (pin.isNotEmpty() && pin.length != 6) {
                        pinError = true
                    } else {
                        onConnect(pin.ifEmpty { null })
                    }
                },
            )
            Spacer(Modifier.height(N4TokensGen.SpaceS4))
        }
    }
}
