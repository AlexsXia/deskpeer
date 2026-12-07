package top.syngnat.deskpeer.ui.n4.screens

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Security
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.host.core.AndroidHostCoordinator
import top.syngnat.deskpeer.host.core.AndroidHostStatus
import top.syngnat.deskpeer.host.core.HostBackendPreference
import top.syngnat.deskpeer.host.core.HostUiState
import top.syngnat.deskpeer.ui.n4.kit.N4Background
import top.syngnat.deskpeer.ui.n4.kit.N4HeroCard
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4RaisedCard
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SectionLabel
import top.syngnat.deskpeer.ui.n4.kit.N4SegmentedRow
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.kit.N4ToggleSwitch
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4HostScreen(
    coordinator: AndroidHostCoordinator,
    loggedIn: Boolean,
    onShowNotice: (String) -> Unit,
    applyBottomInsets: Boolean = false,
) {
    val uiState by coordinator.uiState.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current
    var showPrivilegedSheet by rememberSaveable { mutableStateOf(false) }
    var showPinDialog by rememberSaveable { mutableStateOf(false) }

    DisposableEffect(lifecycleOwner) {
        val obs = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) coordinator.refreshEnvironment()
        }
        lifecycleOwner.lifecycle.addObserver(obs)
        onDispose { lifecycleOwner.lifecycle.removeObserver(obs) }
    }

    N4Background(applyBottomInsets = applyBottomInsets) {
        LazyColumn(
            modifier = Modifier.fillMaxWidth().weight(1f),
            contentPadding = PaddingValues(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS3),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS4),
        ) {
            item { N4HostHeader(uiState) }
            item {
                N4HostMasterCard(
                    uiState = uiState,
                    onToggleHosting = { coordinator.toggleHosting(loggedIn) },
                    onOpenPrivilegedSheet = { showPrivilegedSheet = true },
                )
            }
            item {
                N4HostBackendSelectorCard(
                    preference = uiState.settings.backendPreference,
                    onSelect = coordinator::setBackendPreference,
                )
            }
            item {
                N4HostRemoteCodeCard(
                    uiState = uiState,
                    loggedIn = loggedIn,
                    onRefreshCode = coordinator::refreshRemoteCode,
                    onShowNotice = onShowNotice,
                )
            }
            item {
                N4HostPermissionsCard(
                    env = uiState.env,
                    onRequestMediaProjection = coordinator::requestMediaProjectionConsent,
                    onOpenPrivilegedSheet = { showPrivilegedSheet = true },
                )
            }
            item {
                N4HostSecurityPolicyCard(
                    uiState = uiState,
                    onOpenPinDialog = { showPinDialog = true },
                    onUpdateSettings = coordinator::updateSettings,
                )
            }
            item { Spacer(Modifier.height(N4TokensGen.SpaceS4)) }
        }
    }

    if (showPrivilegedSheet) {
        N4HostPrivilegedSheet(
            uiState = uiState,
            onRequestShizuku = coordinator::requestShizukuPermission,
            onLaunchRoot = coordinator::launchRootDaemon,
            onConnectAdb = coordinator::connectAdbDaemon,
            onRotateAdbToken = coordinator::rotateAdbCommand,
            onShowNotice = onShowNotice,
            onDismiss = {
                coordinator.clearPrivilegedFeedback()
                showPrivilegedSheet = false
            },
        )
    }

    if (showPinDialog) {
        N4HostPinDialog(
            hasExistingPin = uiState.settings.hasUnattendedPin,
            onSavePin = { pin -> coordinator.setUnattendedPin(pin) },
            onClearPin = coordinator::clearUnattendedPin,
            onDismiss = { showPinDialog = false },
        )
    }
}

@Composable
private fun N4HostHeader(uiState: HostUiState) {
    val n4 = LocalN4Palette.current
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = stringResource(R.string.host_screen_title),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextXl,
                fontWeight = FontWeight.Bold,
            )
            val transportBadge = hostBackendBadgeText(uiState)
            N4StatusPill(
                text = transportBadge,
                fg = if (uiState.env.isPrivilegedReady) n4.success else n4.textSecondary,
                bg = if (uiState.env.isPrivilegedReady) n4.successSoft else n4.grooveStart,
                dotColor = if (uiState.env.isPrivilegedReady) n4.successIndicator else n4.textMuted,
            )
        }
        Text(
            text = stringResource(R.string.host_screen_subtitle),
            color = n4.textSecondary,
            fontSize = N4TokensGen.TextSm,
        )
    }
}

@Composable
private fun N4HostMasterCard(
    uiState: HostUiState,
    onToggleHosting: () -> Unit,
    onOpenPrivilegedSheet: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val statusRes = when (uiState.host.status) {
        AndroidHostStatus.OFFLINE -> R.string.host_status_offline
        AndroidHostStatus.CONNECTING -> R.string.host_status_connecting
        AndroidHostStatus.ONLINE_STANDBY -> R.string.host_status_standby
        AndroidHostStatus.AWAITING_APPROVAL -> R.string.host_status_awaiting_approval
        AndroidHostStatus.SESSION_ACTIVE -> R.string.host_status_active
        AndroidHostStatus.ERROR -> R.string.host_status_error
    }
    N4HeroCard(padding = N4TokensGen.SpaceS5) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f).padding(end = N4TokensGen.SpaceS3), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = stringResource(R.string.host_master_toggle_title),
                        color = n4.textPrimary,
                        fontSize = N4TokensGen.TextMd,
                        fontWeight = FontWeight.Bold,
                    )
                    N4StatusPill(
                        text = stringResource(statusRes),
                        fg = if (uiState.isOnline) n4.success else n4.textMuted,
                        bg = if (uiState.isOnline) n4.successSoft else n4.grooveStart,
                        dotColor = if (uiState.isOnline) n4.successIndicator else n4.textMuted,
                    )
                }
                Text(
                    text = stringResource(if (uiState.isOnline) R.string.host_master_toggle_online else R.string.host_master_toggle_offline),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                )
            }
            N4ToggleSwitch(checked = uiState.isOnline, onCheckedChange = { onToggleHosting() })
        }
        uiState.host.error?.takeIf { it.isNotBlank() }?.let { err ->
            Spacer(Modifier.height(N4TokensGen.SpaceS2))
            Text(text = err, color = n4.danger, fontSize = N4TokensGen.TextXs)
        }
        if (!uiState.env.isPrivilegedReady) {
            Spacer(Modifier.height(N4TokensGen.SpaceS3))
            N4SecondaryButton(
                text = stringResource(R.string.host_priv_sheet_title),
                icon = Icons.Outlined.Security,
                onClick = onOpenPrivilegedSheet,
            )
        }
    }
}

@Composable
private fun N4HostBackendSelectorCard(
    preference: HostBackendPreference,
    onSelect: (HostBackendPreference) -> Unit,
) {
    Column(modifier = Modifier.fillMaxWidth()) {
        N4SectionLabel(stringResource(R.string.host_pref_section))
        val idx = when (preference) {
            HostBackendPreference.AUTO -> 0
            HostBackendPreference.PRIVILEGED_ONLY -> 1
            HostBackendPreference.ROOTLESS_ONLY -> 2
        }
        N4SegmentedRow(
            items = listOf(
                stringResource(R.string.host_pref_auto),
                stringResource(R.string.host_pref_privileged),
                stringResource(R.string.host_pref_rootless),
            ),
            selectedIndex = idx,
            onSelect = { next ->
                onSelect(
                    when (next) {
                        1 -> HostBackendPreference.PRIVILEGED_ONLY
                        2 -> HostBackendPreference.ROOTLESS_ONLY
                        else -> HostBackendPreference.AUTO
                    },
                )
            },
        )
    }
}

@Composable
private fun N4HostRemoteCodeCard(
    uiState: HostUiState,
    loggedIn: Boolean,
    onRefreshCode: () -> Unit,
    onShowNotice: (String) -> Unit,
) {
    val n4 = LocalN4Palette.current
    val context = LocalContext.current
    val copiedMsg = stringResource(R.string.host_code_copied)
    val rawCode = uiState.host.remoteCode
    val formatted = ApiClient.displayRemoteCode(rawCode)

    Column(modifier = Modifier.fillMaxWidth()) {
        N4SectionLabel(stringResource(R.string.host_code_section))
        N4RaisedCard(padding = N4TokensGen.SpaceS4) {
            Text(
                text = if (formatted.isNotEmpty()) formatted else "--- --- ---",
                color = if (formatted.isNotEmpty()) n4.textPrimary else n4.textMuted,
                fontSize = N4TokensGen.TextXl,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = stringResource(
                    when {
                        !uiState.isOnline -> R.string.host_code_empty
                        loggedIn -> R.string.host_code_account_hint
                        else -> R.string.host_code_share_hint
                    },
                ),
                color = n4.textSecondary,
                fontSize = N4TokensGen.TextXs,
            )
            Spacer(Modifier.height(N4TokensGen.SpaceS3))
            Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                N4PrimaryButton(
                    text = stringResource(R.string.host_code_copy),
                    icon = Icons.Outlined.ContentCopy,
                    enabled = formatted.isNotEmpty(),
                    modifier = Modifier.weight(1f),
                    onClick = {
                        val cm = context.getSystemService(ClipboardManager::class.java)
                        cm?.setPrimaryClip(ClipData.newPlainText("DeskPeerCode", formatted))
                        onShowNotice(copiedMsg)
                    },
                )
                N4SecondaryButton(
                    text = stringResource(R.string.host_code_refresh),
                    icon = Icons.Outlined.Refresh,
                    enabled = uiState.isOnline,
                    modifier = Modifier.weight(1f),
                    onClick = onRefreshCode,
                )
            }
        }
    }
}
