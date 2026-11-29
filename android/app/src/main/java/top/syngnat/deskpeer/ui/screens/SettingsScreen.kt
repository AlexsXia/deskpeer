package top.syngnat.deskpeer.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Logout
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.BuildConfig
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.components.DeskPeerMark
import top.syngnat.deskpeer.ui.components.DeskPeerTextField
import top.syngnat.deskpeer.ui.components.GlassPanel
import top.syngnat.deskpeer.ui.components.NeonBackground
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SecondaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.components.StatusPill
import top.syngnat.deskpeer.ui.components.TopBackBar
import top.syngnat.deskpeer.ui.theme.ElectricCyan
import top.syngnat.deskpeer.ui.theme.IceBlue
import top.syngnat.deskpeer.ui.theme.Surface2
import top.syngnat.deskpeer.ui.theme.TextMuted
import top.syngnat.deskpeer.ui.theme.TextPrimary
import top.syngnat.deskpeer.ui.theme.TextSecondary

@Composable
fun SettingsScreen(
    uiState: AppUiState,
    onBack: () -> Unit,
    onSaveServer: (String) -> Unit,
    onSignOut: () -> Unit,
) {
    var server by rememberSaveable(uiState.serverUrl) { mutableStateOf(uiState.serverUrl) }

    NeonBackground {
        Column(
            Modifier.fillMaxWidth().weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 22.dp).imePadding(),
        ) {
            Spacer(Modifier.height(8.dp))
            TopBackBar(stringResource(R.string.settings_title), onBack)
            Text(stringResource(R.string.settings_subtitle), color = TextSecondary, style = MaterialTheme.typography.bodyLarge)
            Spacer(Modifier.height(22.dp))

            SectionLabel(stringResource(R.string.settings_account), Modifier.padding(start = 4.dp, bottom = 8.dp))
            GlassPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        Modifier.size(46.dp).clip(RoundedCornerShape(15.dp)).background(ElectricCyan.copy(alpha = 0.12f)),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(Icons.Outlined.Person, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(23.dp))
                    }
                    Spacer(Modifier.size(14.dp))
                    Column(Modifier.weight(1f)) {
                        Text(uiState.user?.email ?: stringResource(R.string.settings_not_signed_in), color = TextPrimary, style = MaterialTheme.typography.titleMedium)
                        Spacer(Modifier.height(4.dp))
                        Text(roleLabel(uiState.user?.role), color = TextMuted, style = MaterialTheme.typography.labelMedium)
                    }
                    StatusPill(
                        text = if (uiState.loggedIn) stringResource(R.string.settings_signed_in) else stringResource(R.string.settings_not_signed_in),
                        color = if (uiState.loggedIn) ElectricCyan else TextMuted,
                    )
                }
            }

            Spacer(Modifier.height(22.dp))
            SectionLabel(stringResource(R.string.settings_server), Modifier.padding(start = 4.dp, bottom = 8.dp))
            GlassPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Outlined.Dns, contentDescription = null, tint = IceBlue, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.size(9.dp))
                    Text(stringResource(R.string.settings_server_hint), color = TextMuted, style = MaterialTheme.typography.bodyMedium)
                }
                Spacer(Modifier.height(14.dp))
                DeskPeerTextField(server, { server = it }, stringResource(R.string.label_server_url), enabled = !uiState.busy)
                Spacer(Modifier.height(14.dp))
                PrimaryActionButton(
                    text = stringResource(R.string.action_save),
                    onClick = { onSaveServer(server) },
                    enabled = !uiState.busy && server.trim().trimEnd('/') != uiState.serverUrl,
                )
            }

            Spacer(Modifier.height(22.dp))
            SectionLabel(stringResource(R.string.settings_about), Modifier.padding(start = 4.dp, bottom = 8.dp))
            GlassPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    DeskPeerMark(46.dp)
                    Spacer(Modifier.size(14.dp))
                    Column {
                        Text(
                            stringResource(R.string.settings_version, BuildConfig.ANDROID_VERSION_NAME + if (BuildConfig.IS_DEV) " · dev" else ""),
                            color = TextPrimary,
                            style = MaterialTheme.typography.titleMedium,
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(stringResource(R.string.settings_build), color = TextMuted, style = MaterialTheme.typography.bodyMedium)
                    }
                }
                Spacer(Modifier.height(16.dp))
                Row(
                    Modifier.fillMaxWidth().background(Surface2.copy(alpha = 0.56f), RoundedCornerShape(16.dp)).padding(13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Shield, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.size(9.dp))
                    Text(stringResource(R.string.security_note), color = TextSecondary, style = MaterialTheme.typography.bodyMedium)
                }
            }

            if (uiState.loggedIn) {
                Spacer(Modifier.height(22.dp))
                SecondaryActionButton(stringResource(R.string.action_sign_out), onSignOut, icon = Icons.Outlined.Logout)
            }
            Spacer(Modifier.height(38.dp))
        }
    }
}

@Composable
private fun roleLabel(role: String?): String = when (role?.lowercase()) {
    "admin" -> stringResource(R.string.settings_role_admin)
    "user" -> stringResource(R.string.settings_role_user)
    "guest" -> stringResource(R.string.settings_role_guest)
    else -> "DeskPeer"
}
