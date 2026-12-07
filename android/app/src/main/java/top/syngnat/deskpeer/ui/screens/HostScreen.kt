package top.syngnat.deskpeer.ui.screens

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.host.core.AndroidHostCoordinator
import top.syngnat.deskpeer.host.core.HostBackendPreference
import top.syngnat.deskpeer.host.core.PrivilegedTransport
import top.syngnat.deskpeer.ui.components.PaperBackground
import top.syngnat.deskpeer.ui.components.PaperPanel
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SecondaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.components.StatusPill
import top.syngnat.deskpeer.ui.n4.screens.N4HostPinDialog
import top.syngnat.deskpeer.ui.n4.screens.N4HostPrivilegedSheet
import top.syngnat.deskpeer.ui.n4.screens.hostBackendBadgeText
import top.syngnat.deskpeer.ui.n4.screens.openAccessibilitySettings
import top.syngnat.deskpeer.ui.n4.screens.openBatteryOptimizationSettings
import top.syngnat.deskpeer.ui.n4.screens.openNotificationSettings
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

/**
 * Classic 12T Host screen sharing the exact [AndroidHostCoordinator] state with N4.
 */
@Composable
fun HostScreen(
    coordinator: AndroidHostCoordinator,
    loggedIn: Boolean,
    onShowNotice: (String) -> Unit,
    applyBottomInsets: Boolean = false,
) {
    val p = LocalDeskPeerPalette.current
    val context = LocalContext.current
    val uiState by coordinator.uiState.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current
    var showPrivilegedSheet by rememberSaveable { mutableStateOf(false) }
    var showPinDialog by rememberSaveable { mutableStateOf(false) }
    val copiedMsg = stringResource(R.string.host_code_copied)

    DisposableEffect(lifecycleOwner) {
        val obs = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) coordinator.refreshEnvironment()
        }
        lifecycleOwner.lifecycle.addObserver(obs)
        onDispose { lifecycleOwner.lifecycle.removeObserver(obs) }
    }

    PaperBackground(applyBottomInsets = applyBottomInsets) {
        LazyColumn(
            modifier = Modifier.fillMaxWidth().weight(1f),
            contentPadding = PaddingValues(horizontal = 20.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.host_screen_title),
                        color = p.textPrimary,
                        style = MaterialTheme.typography.displayMedium,
                    )
                    StatusPill(
                        text = hostBackendBadgeText(uiState),
                        color = if (uiState.env.isPrivilegedReady) p.success else p.textMuted,
                    )
                }
                Spacer(Modifier.height(4.dp))
                Text(
                    text = stringResource(R.string.host_screen_subtitle),
                    color = p.textSecondary,
                    style = MaterialTheme.typography.bodyMedium,
                )
            }

            item {
                PaperPanel(highlighted = uiState.isOnline, padding = 16.dp) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(
                                text = stringResource(R.string.host_master_toggle_title),
                                color = p.textPrimary,
                                style = MaterialTheme.typography.titleMedium,
                            )
                            Spacer(Modifier.height(2.dp))
                            Text(
                                text = stringResource(if (uiState.isOnline) R.string.host_master_toggle_online else R.string.host_master_toggle_offline),
                                color = p.textSecondary,
                                style = MaterialTheme.typography.bodyMedium,
                            )
                        }
                        Switch(checked = uiState.isOnline, onCheckedChange = { coordinator.toggleHosting(loggedIn) })
                    }
                    uiState.host.error?.takeIf { it.isNotBlank() }?.let { err ->
                        Spacer(Modifier.height(8.dp))
                        Text(err, color = p.danger, style = MaterialTheme.typography.labelMedium)
                    }
                    if (!uiState.env.isPrivilegedReady) {
                        Spacer(Modifier.height(10.dp))
                        SecondaryActionButton(
                            text = stringResource(R.string.host_priv_sheet_title),
                            onClick = { showPrivilegedSheet = true },
                        )
                    }
                }
            }

            item {
                SectionLabel(stringResource(R.string.host_pref_section))
                Spacer(Modifier.height(6.dp))
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    val options = listOf(
                        HostBackendPreference.AUTO to R.string.host_pref_auto,
                        HostBackendPreference.PRIVILEGED_ONLY to R.string.host_pref_privileged,
                        HostBackendPreference.ROOTLESS_ONLY to R.string.host_pref_rootless,
                    )
                    options.forEach { (pref, res) ->
                        val selected = uiState.settings.backendPreference == pref
                        Text(
                            text = stringResource(res),
                            color = if (selected) p.accent else p.textSecondary,
                            style = MaterialTheme.typography.labelLarge,
                            textAlign = TextAlign.Center,
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(10.dp))
                                .background(if (selected) p.accentSoft else p.surface)
                                .border(1.dp, if (selected) p.accentBorder else p.border, RoundedCornerShape(10.dp))
                                .clickable { coordinator.setBackendPreference(pref) }
                                .padding(vertical = 10.dp),
                        )
                    }
                }
            }

            item {
                val formatted = ApiClient.displayRemoteCode(uiState.host.remoteCode)
                SectionLabel(stringResource(R.string.host_code_section))
                Spacer(Modifier.height(6.dp))
                PaperPanel(padding = 16.dp) {
                    Text(
                        text = formatted.ifEmpty { "--- --- ---" },
                        color = if (formatted.isNotEmpty()) p.textPrimary else p.textMuted,
                        style = MaterialTheme.typography.headlineMedium,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = stringResource(
                            when {
                                !uiState.isOnline -> R.string.host_code_empty
                                loggedIn -> R.string.host_code_account_hint
                                else -> R.string.host_code_share_hint
                            },
                        ),
                        color = p.textSecondary,
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    Spacer(Modifier.height(10.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        PrimaryActionButton(
                            text = stringResource(R.string.host_code_copy),
                            enabled = formatted.isNotEmpty(),
                            modifier = Modifier.weight(1f),
                            onClick = {
                                val cm = context.getSystemService(ClipboardManager::class.java)
                                cm?.setPrimaryClip(ClipData.newPlainText("DeskPeerCode", formatted))
                                onShowNotice(copiedMsg)
                            },
                        )
                        SecondaryActionButton(
                            text = stringResource(R.string.host_code_refresh),
                            enabled = uiState.isOnline,
                            modifier = Modifier.weight(1f),
                            onClick = coordinator::refreshRemoteCode,
                        )
                    }
                }
            }

            item {
                val env = uiState.env
                SectionLabel(stringResource(R.string.host_perms_section))
                Spacer(Modifier.height(6.dp))
                PaperPanel(padding = 14.dp) {
                    val privStatus = when (env.activeTransport) {
                        PrivilegedTransport.SHIZUKU -> stringResource(R.string.host_transport_shizuku)
                        PrivilegedTransport.ROOT_SU -> stringResource(R.string.host_transport_root)
                        PrivilegedTransport.ADB_DAEMON -> stringResource(R.string.host_transport_adb)
                        PrivilegedTransport.NONE -> stringResource(R.string.host_perm_activate)
                    }
                    Host12TPermRow(
                        title = stringResource(R.string.host_perm_privileged_title),
                        ready = env.isPrivilegedReady,
                        badge = privStatus,
                        onClick = { showPrivilegedSheet = true },
                    )
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 8.dp))
                    Host12TPermRow(
                        title = stringResource(R.string.host_perm_accessibility_title),
                        ready = env.accessibilityEnabled || env.isPrivilegedReady,
                        badge = stringResource(if (env.accessibilityEnabled) R.string.host_perm_ready else R.string.host_perm_configure),
                        onClick = { openAccessibilitySettings(context) },
                    )
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 8.dp))
                    Host12TPermRow(
                        title = stringResource(R.string.host_perm_projection_title),
                        ready = env.mediaProjectionGranted || env.isPrivilegedReady,
                        badge = stringResource(
                            when {
                                env.isPrivilegedReady -> R.string.host_perm_projection_not_needed
                                env.mediaProjectionGranted -> R.string.host_perm_ready
                                else -> R.string.host_perm_grant
                            },
                        ),
                        onClick = { if (!env.isPrivilegedReady) coordinator.requestMediaProjectionConsent() },
                    )
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 8.dp))
                    val bgReady = env.notificationsGranted && env.batteryOptimizationIgnored
                    Host12TPermRow(
                        title = stringResource(R.string.host_perm_notif_title),
                        ready = bgReady,
                        badge = stringResource(if (bgReady) R.string.host_perm_ready else R.string.host_perm_missing),
                        onClick = {
                            if (!env.notificationsGranted) openNotificationSettings(context)
                            else openBatteryOptimizationSettings(context)
                        },
                    )
                }
            }

            item {
                val s = uiState.settings
                SectionLabel(stringResource(R.string.host_policy_section))
                Spacer(Modifier.height(6.dp))
                PaperPanel(padding = 14.dp) {
                    Host12TSwitchRow(stringResource(R.string.host_policy_trusted_title), s.allowTrustedSameAccount) { v ->
                        coordinator.updateSettings { it.copy(allowTrustedSameAccount = v) }
                    }
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 6.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth().clickable { showPinDialog = true }.padding(vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(stringResource(R.string.host_policy_pin_title), color = p.textPrimary, style = MaterialTheme.typography.titleSmall)
                            Text(
                                stringResource(if (s.hasUnattendedPin) R.string.host_policy_pin_configured else R.string.host_policy_pin_unset),
                                color = p.textMuted,
                                style = MaterialTheme.typography.labelMedium,
                            )
                        }
                        StatusPill(
                            text = stringResource(if (s.hasUnattendedPin) R.string.host_policy_pin_action_manage else R.string.host_policy_pin_action_set),
                            color = p.accent,
                        )
                    }
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 6.dp))
                    Host12TSwitchRow(stringResource(R.string.host_policy_external_pin_title), s.allowExternalPin) { v ->
                        coordinator.updateSettings { it.copy(allowExternalPin = v) }
                    }
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 6.dp))
                    Host12TSwitchRow(stringResource(R.string.host_policy_autolock_title), s.autoLockOnDisconnect) { v ->
                        coordinator.updateSettings { it.copy(autoLockOnDisconnect = v) }
                    }
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 6.dp))
                    Host12TSwitchRow(stringResource(R.string.host_policy_screenoff_title), s.defaultScreenOff) { v ->
                        coordinator.updateSettings { it.copy(defaultScreenOff = v) }
                    }
                    HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 6.dp))
                    Host12TSwitchRow(stringResource(R.string.host_policy_rightclick_title), s.rightClickBack) { v ->
                        coordinator.updateSettings { it.copy(rightClickBack = v) }
                    }
                    if (uiState.env.rootSuConnected) {
                        HorizontalDivider(color = p.border, modifier = Modifier.padding(vertical = 6.dp))
                        Host12TSwitchRow(stringResource(R.string.host_policy_rootfs_title), s.allowRootSystemFs) { v ->
                            coordinator.updateSettings { it.copy(allowRootSystemFs = v) }
                        }
                    }
                }
            }
            item { Spacer(Modifier.height(16.dp)) }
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
private fun Host12TPermRow(title: String, ready: Boolean, badge: String, onClick: () -> Unit) {
    val p = LocalDeskPeerPalette.current
    Row(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(title, color = p.textPrimary, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
        StatusPill(text = badge, color = if (ready) p.success else p.warning)
    }
}

@Composable
private fun Host12TSwitchRow(title: String, checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    val p = LocalDeskPeerPalette.current
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(title, color = p.textPrimary, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}
