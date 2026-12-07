package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.ScreenShare
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.host.core.AndroidHostState
import top.syngnat.deskpeer.host.core.HostMode
import top.syngnat.deskpeer.host.core.IncomingHostRequest
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.kit.N4TextField
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * Global compact banner shown at the top of any screen while an incoming remote controller
 * is actively connected to this Android device.
 */
@Composable
fun N4HostActiveBanner(
    hostState: AndroidHostState,
    onDisconnect: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val active = hostState.activeSession ?: return
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val modeLabel = stringResource(
        if (hostState.hostMode == HostMode.PRIVILEGED) R.string.host_mode_privileged else R.string.host_mode_rootless,
    )

    Row(
        modifier = modifier
            .fillMaxWidth()
            .background(n4.primaryStart)
            .windowInsetsPadding(WindowInsets.statusBars.only(WindowInsetsSides.Top))
            .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Icon(Icons.Outlined.ScreenShare, contentDescription = null, tint = n4.textOnPrimary, modifier = Modifier.size(18.dp))
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = stringResource(R.string.host_banner_controlling, active.controllerName),
                color = n4.textOnPrimary,
                fontSize = N4TokensGen.TextSm,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = modeLabel,
                    color = n4.textOnPrimary.copy(alpha = 0.82f),
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.Medium,
                )
                if (hostState.screenOffActive) {
                    Text(
                        text = "· ${stringResource(R.string.host_banner_screen_off)}",
                        color = n4.textOnPrimary,
                        fontSize = N4TokensGen.TextXs,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
        }
        Row(
            modifier = Modifier
                .clip(shape)
                .background(n4.danger, shape)
                .border(1.dp, n4.textOnPrimary.copy(alpha = 0.25f), shape)
                .clickable(onClick = onDisconnect)
                .padding(horizontal = 10.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Icon(Icons.Outlined.PowerSettingsNew, contentDescription = null, tint = n4.textOnPrimary, modifier = Modifier.size(14.dp))
            Text(
                text = stringResource(R.string.host_banner_disconnect),
                color = n4.textOnPrimary,
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
            )
        }
    }
}

@Composable
fun N4HostApprovalDialog(
    request: IncomingHostRequest,
    onAllow: () -> Unit,
    onDeny: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    var remainingSec by remember(request.sessionId) {
        mutableIntStateOf(((request.expiresAtMs - System.currentTimeMillis()) / 1000L).toInt().coerceIn(0, 30))
    }
    LaunchedEffect(request.sessionId) {
        while (remainingSec > 0) {
            delay(500L)
            remainingSec = ((request.expiresAtMs - System.currentTimeMillis()) / 1000L).toInt().coerceIn(0, 30)
        }
    }

    AlertDialog(
        onDismissRequest = onDeny,
        containerColor = n4.heroStart,
        title = {
            Text(
                text = stringResource(R.string.host_approval_title),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextLg,
                fontWeight = FontWeight.Bold,
            )
        },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3)) {
                val osLabel = request.controllerOs.ifBlank { request.sessionKind }
                Text(
                    text = stringResource(R.string.host_approval_subtitle, request.controllerName, osLabel),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextSm,
                )
                if (request.controllerEmail.isNotBlank()) {
                    N4StatusPill(text = request.controllerEmail, fg = n4.textSecondary, bg = n4.grooveStart)
                }
                LinearProgressIndicator(
                    progress = { (remainingSec / 30f).coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth(),
                    color = n4.focusRing,
                    trackColor = n4.grooveStart,
                )
                Text(
                    text = stringResource(R.string.host_approval_countdown, remainingSec),
                    color = n4.textMuted,
                    fontSize = N4TokensGen.TextXs,
                )
            }
        },
        confirmButton = {
            N4PrimaryButton(
                text = stringResource(R.string.host_approval_allow),
                onClick = onAllow,
            )
        },
        dismissButton = {
            N4SecondaryButton(
                text = stringResource(R.string.host_approval_deny),
                danger = true,
                onClick = onDeny,
            )
        },
    )
}

@Composable
fun N4HostPinDialog(
    hasExistingPin: Boolean,
    onSavePin: (String) -> Unit,
    onClearPin: () -> Unit,
    onDismiss: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    var pin by remember { mutableStateOf("") }
    var invalid by remember { mutableStateOf(false) }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = n4.heroStart,
        title = {
            Text(
                text = stringResource(R.string.host_pin_dialog_title),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextLg,
                fontWeight = FontWeight.Bold,
            )
        },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3)) {
                Text(
                    text = stringResource(R.string.host_pin_dialog_body),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextSm,
                )
                N4TextField(
                    value = pin,
                    onValueChange = { next ->
                        pin = next.filter(Char::isDigit).take(6)
                        invalid = false
                    },
                    label = stringResource(R.string.label_unattended_pin),
                    placeholder = "000000",
                    isError = invalid,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
                )
                if (invalid) {
                    Text(
                        text = stringResource(R.string.error_pin_length),
                        color = n4.danger,
                        fontSize = N4TokensGen.TextXs,
                    )
                }
                if (hasExistingPin) {
                    N4SecondaryButton(
                        text = stringResource(R.string.host_pin_dialog_clear),
                        danger = true,
                        onClick = {
                            onClearPin()
                            onDismiss()
                        },
                    )
                }
            }
        },
        confirmButton = {
            N4PrimaryButton(
                text = stringResource(R.string.host_pin_dialog_save),
                onClick = {
                    if (pin.length != 6) {
                        invalid = true
                    } else {
                        onSavePin(pin)
                        onDismiss()
                    }
                },
            )
        },
        dismissButton = {
            N4SecondaryButton(
                text = stringResource(R.string.files_dialog_cancel),
                onClick = onDismiss,
            )
        },
    )
}
