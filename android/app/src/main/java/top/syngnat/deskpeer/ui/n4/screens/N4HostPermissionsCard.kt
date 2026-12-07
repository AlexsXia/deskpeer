package top.syngnat.deskpeer.ui.n4.screens

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.security.HostSettings
import top.syngnat.deskpeer.host.core.HostEnvironmentState
import top.syngnat.deskpeer.host.core.HostMode
import top.syngnat.deskpeer.host.core.HostUiState
import top.syngnat.deskpeer.host.core.PrivilegedTransport
import top.syngnat.deskpeer.ui.n4.kit.N4RaisedCard
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SectionLabel
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.kit.N4ToggleRow
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * Interactive Host permissions & environment checklist with high-contrast N4 status pills
 * (L-029) and 1-tap system settings launchers.
 */
@Composable
fun N4HostPermissionsCard(
    env: HostEnvironmentState,
    onRequestMediaProjection: () -> Unit,
    onOpenPrivilegedSheet: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val n4 = LocalN4Palette.current

    Column(modifier = modifier.fillMaxWidth()) {
        N4SectionLabel(stringResource(R.string.host_perms_section))
        N4RaisedCard(padding = N4TokensGen.SpaceS4) {
            val privilegedLabel = when (env.activeTransport) {
                PrivilegedTransport.SHIZUKU -> stringResource(R.string.host_transport_shizuku)
                PrivilegedTransport.ROOT_SU -> stringResource(R.string.host_transport_root)
                PrivilegedTransport.ADB_DAEMON -> stringResource(R.string.host_transport_adb)
                PrivilegedTransport.NONE -> stringResource(R.string.host_perm_activate)
            }
            HostPermChecklistRow(
                title = stringResource(R.string.host_perm_privileged_title),
                subtitle = stringResource(R.string.host_perm_privileged_subtitle),
                ready = env.isPrivilegedReady,
                statusText = privilegedLabel,
                onClick = onOpenPrivilegedSheet,
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = N4TokensGen.SpaceS2))

            HostPermChecklistRow(
                title = stringResource(R.string.host_perm_accessibility_title),
                subtitle = stringResource(R.string.host_perm_accessibility_subtitle),
                ready = env.accessibilityEnabled || env.isPrivilegedReady,
                statusText = when {
                    env.accessibilityEnabled -> stringResource(R.string.host_perm_ready)
                    env.isPrivilegedReady -> stringResource(R.string.host_perm_projection_not_needed)
                    else -> stringResource(R.string.host_perm_configure)
                },
                onClick = { openAccessibilitySettings(context) },
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = N4TokensGen.SpaceS2))

            HostPermChecklistRow(
                title = stringResource(R.string.host_perm_projection_title),
                subtitle = stringResource(R.string.host_perm_projection_subtitle),
                ready = env.mediaProjectionGranted || env.isPrivilegedReady,
                statusText = when {
                    env.isPrivilegedReady -> stringResource(R.string.host_perm_projection_not_needed)
                    env.mediaProjectionGranted -> stringResource(R.string.host_perm_ready)
                    else -> stringResource(R.string.host_perm_grant)
                },
                onClick = { if (!env.isPrivilegedReady) onRequestMediaProjection() },
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = N4TokensGen.SpaceS2))

            val bgReady = env.notificationsGranted && env.batteryOptimizationIgnored
            HostPermChecklistRow(
                title = stringResource(R.string.host_perm_notif_title),
                subtitle = stringResource(R.string.host_perm_notif_subtitle),
                ready = bgReady,
                statusText = stringResource(if (bgReady) R.string.host_perm_ready else R.string.host_perm_missing),
                onClick = {
                    if (!env.notificationsGranted) {
                        openNotificationSettings(context)
                    } else {
                        openBatteryOptimizationSettings(context)
                    }
                },
            )
        }
    }
}

@Composable
private fun HostPermChecklistRow(
    title: String,
    subtitle: String,
    ready: Boolean,
    statusText: String,
    onClick: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = title,
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextBase,
                fontWeight = FontWeight.Medium,
            )
            Text(
                text = subtitle,
                color = n4.textMuted,
                fontSize = N4TokensGen.TextXs,
            )
        }
        N4StatusPill(
            text = statusText,
            fg = if (ready) n4.success else n4.warning,
            bg = if (ready) n4.successSoft else n4.warningSoft,
            dotColor = if (ready) n4.successIndicator else n4.warning,
        )
    }
}

internal fun openAccessibilitySettings(context: Context) {
    runCatching {
        context.startActivity(
            Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
        )
    }
}

internal fun openNotificationSettings(context: Context) {
    runCatching {
        val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
        } else {
            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}"))
        }
        context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
}

internal fun openBatteryOptimizationSettings(context: Context) {
    runCatching {
        context.startActivity(
            Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
        )
    }
}

@Composable
internal fun N4HostSecurityPolicyCard(
    uiState: HostUiState,
    onOpenPinDialog: () -> Unit,
    onUpdateSettings: ((HostSettings) -> HostSettings) -> Unit,
) {
    val n4 = LocalN4Palette.current
    val s = uiState.settings
    Column(modifier = Modifier.fillMaxWidth()) {
        N4SectionLabel(stringResource(R.string.host_policy_section))
        N4RaisedCard(padding = N4TokensGen.SpaceS4) {
            N4ToggleRow(
                title = stringResource(R.string.host_policy_trusted_title),
                subtitle = stringResource(R.string.host_policy_trusted_subtitle),
                checked = s.allowTrustedSameAccount,
                onCheckedChange = { v -> onUpdateSettings { it.copy(allowTrustedSameAccount = v) } },
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = 4.dp))
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = N4TokensGen.SpaceS2),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(modifier = Modifier.weight(1f).padding(end = N4TokensGen.SpaceS3), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(stringResource(R.string.host_policy_pin_title), color = n4.textPrimary, fontSize = N4TokensGen.TextBase, fontWeight = FontWeight.Medium)
                    Text(
                        stringResource(if (s.hasUnattendedPin) R.string.host_policy_pin_configured else R.string.host_policy_pin_unset),
                        color = n4.textMuted,
                        fontSize = N4TokensGen.TextXs,
                    )
                }
                N4SecondaryButton(
                    text = stringResource(if (s.hasUnattendedPin) R.string.host_policy_pin_action_manage else R.string.host_policy_pin_action_set),
                    modifier = Modifier.fillMaxWidth(0.38f),
                    onClick = onOpenPinDialog,
                )
            }
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = 4.dp))
            N4ToggleRow(
                title = stringResource(R.string.host_policy_external_pin_title),
                subtitle = stringResource(R.string.host_policy_external_pin_subtitle),
                checked = s.allowExternalPin,
                onCheckedChange = { v -> onUpdateSettings { it.copy(allowExternalPin = v) } },
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = 4.dp))
            N4ToggleRow(
                title = stringResource(R.string.host_policy_autolock_title),
                subtitle = stringResource(R.string.host_policy_autolock_subtitle),
                checked = s.autoLockOnDisconnect,
                onCheckedChange = { v -> onUpdateSettings { it.copy(autoLockOnDisconnect = v) } },
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = 4.dp))
            N4ToggleRow(
                title = stringResource(R.string.host_policy_screenoff_title),
                subtitle = stringResource(R.string.host_policy_screenoff_subtitle),
                checked = s.defaultScreenOff,
                onCheckedChange = { v -> onUpdateSettings { it.copy(defaultScreenOff = v) } },
            )
            HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = 4.dp))
            N4ToggleRow(
                title = stringResource(R.string.host_policy_rightclick_title),
                subtitle = stringResource(R.string.host_policy_rightclick_subtitle),
                checked = s.rightClickBack,
                onCheckedChange = { v -> onUpdateSettings { it.copy(rightClickBack = v) } },
            )
            if (uiState.env.rootSuConnected) {
                HorizontalDivider(color = n4.divider, thickness = 1.dp, modifier = Modifier.padding(vertical = 4.dp))
                N4ToggleRow(
                    title = stringResource(R.string.host_policy_rootfs_title),
                    subtitle = stringResource(R.string.host_policy_rootfs_subtitle),
                    checked = s.allowRootSystemFs,
                    onCheckedChange = { v -> onUpdateSettings { it.copy(allowRootSystemFs = v) } },
                )
            }
        }
    }
}

@Composable
internal fun hostBackendBadgeText(uiState: HostUiState): String {
    val activeTransport = if (uiState.isOnline) uiState.host.transport else uiState.env.activeTransport
    return when {
        activeTransport == PrivilegedTransport.SHIZUKU -> stringResource(R.string.host_transport_shizuku)
        activeTransport == PrivilegedTransport.ROOT_SU -> stringResource(R.string.host_transport_root)
        activeTransport == PrivilegedTransport.ADB_DAEMON -> stringResource(R.string.host_transport_adb)
        uiState.isOnline && uiState.host.hostMode == HostMode.PRIVILEGED -> stringResource(R.string.host_mode_privileged)
        else -> stringResource(R.string.host_mode_rootless)
    }
}
