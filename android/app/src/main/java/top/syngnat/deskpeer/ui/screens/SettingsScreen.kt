package top.syngnat.deskpeer.ui.screens

import android.text.format.Formatter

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
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Logout
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.BuildConfig
import top.syngnat.deskpeer.core.update.UpdateError
import top.syngnat.deskpeer.core.update.UpdateUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.components.DeskPeerMark
import top.syngnat.deskpeer.ui.components.DeskPeerTextField
import top.syngnat.deskpeer.ui.components.PaperBackground
import top.syngnat.deskpeer.ui.components.PaperPanel
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SecondaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.components.StatusPill
import top.syngnat.deskpeer.ui.components.TopBackBar
import top.syngnat.deskpeer.ui.theme.Clay
import top.syngnat.deskpeer.ui.theme.Ink
import top.syngnat.deskpeer.ui.theme.InkMuted
import top.syngnat.deskpeer.ui.theme.InkSecondary
import top.syngnat.deskpeer.ui.theme.Moss
import top.syngnat.deskpeer.ui.theme.MossSoft
import top.syngnat.deskpeer.ui.theme.PaperSunken
import kotlin.math.roundToInt

@Composable
fun SettingsScreen(
    uiState: AppUiState,
    onBack: () -> Unit,
    onSaveServer: (String) -> Unit,
    onSetForceTurn: (Boolean) -> Unit,
    onSetForceSoftwareDecode: (Boolean) -> Unit,
    onSignOut: () -> Unit,
    updateState: UpdateUiState = UpdateUiState(currentVersion = BuildConfig.ANDROID_VERSION_NAME),
    onCheckUpdate: () -> Unit = {},
    onDownloadUpdate: () -> Unit = {},
    onInstallUpdate: () -> Unit = {},
    onOpenUpdateInstallSettings: () -> Unit = {},
) {
    var server by rememberSaveable(uiState.serverUrl) { mutableStateOf(uiState.serverUrl) }

    PaperBackground {
        Column(
            Modifier.fillMaxWidth().weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 22.dp).imePadding(),
        ) {
            Spacer(Modifier.height(8.dp))
            TopBackBar(stringResource(R.string.settings_title), onBack)
            Text(stringResource(R.string.settings_subtitle), color = InkSecondary, style = MaterialTheme.typography.bodyLarge)
            Spacer(Modifier.height(22.dp))

            SectionLabel(stringResource(R.string.settings_account), Modifier.padding(start = 4.dp, bottom = 8.dp))
            PaperPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        Modifier.size(46.dp).clip(RoundedCornerShape(15.dp)).background(MossSoft),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(Icons.Outlined.Person, contentDescription = null, tint = Moss, modifier = Modifier.size(23.dp))
                    }
                    Spacer(Modifier.size(14.dp))
                    Column(Modifier.weight(1f)) {
                        Text(uiState.user?.email ?: stringResource(R.string.settings_not_signed_in), color = Ink, style = MaterialTheme.typography.titleMedium)
                        Spacer(Modifier.height(4.dp))
                        Text(roleLabel(uiState.user?.role), color = InkMuted, style = MaterialTheme.typography.labelMedium)
                    }
                    StatusPill(
                        text = if (uiState.loggedIn) stringResource(R.string.settings_signed_in) else stringResource(R.string.settings_not_signed_in),
                        color = if (uiState.loggedIn) Moss else InkMuted,
                    )
                }
            }

            Spacer(Modifier.height(22.dp))
            SectionLabel(stringResource(R.string.settings_server), Modifier.padding(start = 4.dp, bottom = 8.dp))
            PaperPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Outlined.Dns, contentDescription = null, tint = Moss, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.size(9.dp))
                    Text(stringResource(R.string.settings_server_hint), color = InkMuted, style = MaterialTheme.typography.bodyMedium)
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
            SectionLabel(stringResource(R.string.settings_connection), Modifier.padding(start = 4.dp, bottom = 8.dp))
            PaperPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.settings_use_turn), color = Ink, style = MaterialTheme.typography.titleMedium)
                        Spacer(Modifier.height(4.dp))
                        Text(stringResource(R.string.settings_use_turn_hint), color = InkMuted, style = MaterialTheme.typography.bodyMedium)
                    }
                    Spacer(Modifier.size(14.dp))
                    Switch(checked = uiState.forceTurn, onCheckedChange = onSetForceTurn)
                }
                Spacer(Modifier.height(16.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.settings_software_decode), color = Ink, style = MaterialTheme.typography.titleMedium)
                        Spacer(Modifier.height(4.dp))
                        Text(stringResource(R.string.settings_software_decode_hint), color = InkMuted, style = MaterialTheme.typography.bodyMedium)
                    }
                    Spacer(Modifier.size(14.dp))
                    Switch(checked = uiState.forceSoftwareDecode, onCheckedChange = onSetForceSoftwareDecode)
                }
            }

            Spacer(Modifier.height(22.dp))
            SectionLabel(stringResource(R.string.settings_about), Modifier.padding(start = 4.dp, bottom = 8.dp))
            PaperPanel(padding = 18.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    DeskPeerMark(46.dp)
                    Spacer(Modifier.size(14.dp))
                    Column {
                        Text(
                            stringResource(R.string.settings_version, BuildConfig.ANDROID_VERSION_NAME + if (BuildConfig.IS_DEV) " · dev" else ""),
                            color = Ink,
                            style = MaterialTheme.typography.titleMedium,
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(stringResource(R.string.settings_build), color = InkMuted, style = MaterialTheme.typography.bodyMedium)
                    }
                }
                Spacer(Modifier.height(16.dp))
                Row(
                    Modifier.fillMaxWidth().background(PaperSunken, RoundedCornerShape(14.dp)).padding(13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Shield, contentDescription = null, tint = Moss, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.size(9.dp))
                    Text(stringResource(R.string.security_note), color = InkSecondary, style = MaterialTheme.typography.bodyMedium)
                }
            }

            Spacer(Modifier.height(22.dp))
            UpdateCard(
                state = updateState,
                onCheck = onCheckUpdate,
                onDownload = onDownloadUpdate,
                onInstall = onInstallUpdate,
                onOpenInstallSettings = onOpenUpdateInstallSettings,
            )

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

@Composable
private fun UpdateCard(
    state: UpdateUiState,
    onCheck: () -> Unit,
    onDownload: () -> Unit,
    onInstall: () -> Unit,
    onOpenInstallSettings: () -> Unit,
) {
    PaperPanel(padding = 18.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier.size(46.dp).clip(RoundedCornerShape(15.dp)).background(MossSoft),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Outlined.Download, contentDescription = null, tint = Moss, modifier = Modifier.size(23.dp))
            }
            Spacer(Modifier.size(14.dp))
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.update_title), color = Ink, style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(4.dp))
                Text(stringResource(R.string.update_current_version, state.currentVersion), color = InkMuted, style = MaterialTheme.typography.bodyMedium)
            }
            if (state.checking) {
                CircularProgressIndicator(modifier = Modifier.size(20.dp), color = Moss, strokeWidth = 2.dp)
            }
        }
        Spacer(Modifier.height(14.dp))
        val status = when {
            state.error != null -> updateErrorText(state.error)
            state.installing -> stringResource(R.string.update_installing)
            state.downloading -> stringResource(R.string.update_downloading)
            state.downloaded -> stringResource(R.string.update_downloaded)
            state.available != null -> stringResource(R.string.update_available, state.available.version)
            state.checked -> stringResource(R.string.update_latest)
            else -> stringResource(R.string.update_current_version, state.currentVersion)
        }
        Text(
            status,
            color = if (state.error != null) Clay else InkSecondary,
            style = MaterialTheme.typography.bodyMedium,
        )
        if (state.available != null && !state.downloading && !state.downloaded) {
            Spacer(Modifier.height(5.dp))
            Text(
                Formatter.formatShortFileSize(LocalContext.current, state.available.size),
                color = InkMuted,
                style = MaterialTheme.typography.labelMedium,
            )
        }
        if (state.downloading) {
            Spacer(Modifier.height(10.dp))
            val progress = state.downloadProgress ?: 0f
            val progressLabel = stringResource(R.string.update_progress_accessibility)
            LinearProgressIndicator(
                progress = { progress },
                modifier = Modifier.fillMaxWidth().height(6.dp).semantics { contentDescription = progressLabel },
                color = Moss,
                trackColor = PaperSunken,
            )
            Spacer(Modifier.height(5.dp))
            Text(
                stringResource(R.string.update_progress_format, (progress * 100).roundToInt()),
                color = InkMuted,
                style = MaterialTheme.typography.labelMedium,
            )
        }
        if (state.needsInstallPermission) {
            Spacer(Modifier.height(8.dp))
            Text(stringResource(R.string.update_permission), color = Clay, style = MaterialTheme.typography.bodyMedium)
        }
        Spacer(Modifier.height(14.dp))
        when {
            state.downloaded -> PrimaryActionButton(text = stringResource(R.string.update_install), onClick = onInstall)
            state.available != null && !state.downloading -> PrimaryActionButton(text = stringResource(R.string.update_download), onClick = onDownload)
            !state.checking && !state.downloading -> PrimaryActionButton(text = stringResource(R.string.update_check), onClick = onCheck)
        }
        if (state.needsInstallPermission) {
            Spacer(Modifier.height(8.dp))
            SecondaryActionButton(
                text = stringResource(R.string.update_open_settings),
                onClick = onOpenInstallSettings,
                icon = Icons.Outlined.Settings,
            )
        }
    }
}

@Composable
private fun updateErrorText(error: UpdateError): String = when (error) {
    UpdateError.DEV_BUILD -> stringResource(R.string.update_error_dev)
    UpdateError.NETWORK -> stringResource(R.string.update_error_network)
    UpdateError.NO_RELEASE -> stringResource(R.string.update_error_no_release)
    UpdateError.CHECKSUM -> stringResource(R.string.update_error_checksum)
    UpdateError.SIGNATURE -> stringResource(R.string.update_error_signature)
    UpdateError.INSTALL -> stringResource(R.string.update_error_install)
    UpdateError.UNKNOWN -> stringResource(R.string.update_error_unknown)
}
