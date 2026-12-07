package top.syngnat.deskpeer.ui.n4.screens

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.host.core.HostUiState
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4RaisedCard
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * Privileged activation modal sheet supporting Shizuku 1-tap auth, Root `su` 1-tap launch,
 * and `BuildConfig.APPLICATION_ID`-aware copyable `adb shell` daemon activation + OEM ROM guide.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun N4HostPrivilegedSheet(
    uiState: HostUiState,
    onRequestShizuku: () -> Unit,
    onLaunchRoot: () -> Unit,
    onConnectAdb: () -> Unit,
    onRotateAdbToken: () -> Unit,
    onShowNotice: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val context = LocalContext.current
    val env = uiState.env
    val copiedNotice = stringResource(R.string.host_priv_adb_copied)
    val feedbackText = privilegedFeedbackString(uiState.privilegedActionResult)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = n4.heroStart,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = N4TokensGen.SpaceS5, vertical = N4TokensGen.SpaceS2),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
        ) {
            Text(
                text = stringResource(R.string.host_priv_sheet_title),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextLg,
                fontWeight = FontWeight.Bold,
            )
            Text(
                text = stringResource(R.string.host_priv_sheet_subtitle),
                color = n4.textSecondary,
                fontSize = N4TokensGen.TextSm,
            )
            if (feedbackText != null) {
                N4StatusPill(
                    text = feedbackText,
                    fg = if (env.isPrivilegedReady) n4.success else n4.warning,
                    bg = if (env.isPrivilegedReady) n4.successSoft else n4.warningSoft,
                )
            }

            // 1. Shizuku
            N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.host_priv_shizuku_title),
                        color = n4.textPrimary,
                        fontSize = N4TokensGen.TextBase,
                        fontWeight = FontWeight.SemiBold,
                    )
                    N4StatusPill(
                        text = stringResource(if (env.shizukuGranted) R.string.host_perm_ready else R.string.host_perm_missing),
                        fg = if (env.shizukuGranted) n4.success else n4.textMuted,
                        bg = if (env.shizukuGranted) n4.successSoft else n4.grooveStart,
                    )
                }
                Spacer(Modifier.height(6.dp))
                Text(
                    text = stringResource(
                        when {
                            env.shizukuGranted -> R.string.host_priv_shizuku_ready
                            env.shizukuAvailable -> R.string.host_priv_shizuku_avail
                            else -> R.string.host_priv_shizuku_missing
                        },
                    ),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                )
                if (!env.shizukuGranted) {
                    Spacer(Modifier.height(N4TokensGen.SpaceS3))
                    N4PrimaryButton(
                        text = stringResource(R.string.host_priv_shizuku_action),
                        enabled = env.shizukuAvailable,
                        onClick = onRequestShizuku,
                    )
                }
            }

            // 2. Root su
            N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.host_priv_root_title),
                        color = n4.textPrimary,
                        fontSize = N4TokensGen.TextBase,
                        fontWeight = FontWeight.SemiBold,
                    )
                    N4StatusPill(
                        text = stringResource(if (env.rootSuConnected) R.string.host_perm_ready else R.string.host_perm_missing),
                        fg = if (env.rootSuConnected) n4.success else n4.textMuted,
                        bg = if (env.rootSuConnected) n4.successSoft else n4.grooveStart,
                    )
                }
                Spacer(Modifier.height(6.dp))
                Text(
                    text = stringResource(
                        when {
                            env.rootSuConnected -> R.string.host_priv_root_ready
                            env.rootSuAvailable -> R.string.host_priv_root_avail
                            else -> R.string.host_priv_root_missing
                        },
                    ),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                )
                if (env.rootSuAvailable && !env.rootSuConnected) {
                    Spacer(Modifier.height(N4TokensGen.SpaceS3))
                    N4SecondaryButton(
                        text = stringResource(R.string.host_priv_root_action),
                        enabled = !uiState.privilegedActionBusy,
                        onClick = onLaunchRoot,
                    )
                }
            }

            // 3. ADB Shell command
            N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.host_priv_adb_title),
                        color = n4.textPrimary,
                        fontSize = N4TokensGen.TextBase,
                        fontWeight = FontWeight.SemiBold,
                    )
                    N4StatusPill(
                        text = stringResource(if (env.adbDaemonConnected) R.string.host_perm_ready else R.string.host_perm_missing),
                        fg = if (env.adbDaemonConnected) n4.success else n4.textMuted,
                        bg = if (env.adbDaemonConnected) n4.successSoft else n4.grooveStart,
                    )
                }
                Spacer(Modifier.height(6.dp))
                Text(
                    text = stringResource(if (env.adbDaemonConnected) R.string.host_priv_adb_ready else R.string.host_priv_adb_body),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                val codeShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                Text(
                    text = env.adbCommand,
                    color = n4.textPrimary,
                    fontSize = N4TokensGen.TextXs,
                    fontFamily = FontFamily.Monospace,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(codeShape)
                        .background(n4.grooveStart, codeShape)
                        .border(1.dp, n4.divider, codeShape)
                        .padding(N4TokensGen.SpaceS3),
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS3))
                Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                    N4SecondaryButton(
                        text = stringResource(R.string.host_priv_adb_copy),
                        icon = Icons.Outlined.ContentCopy,
                        modifier = Modifier.weight(1f),
                        onClick = {
                            val cm = context.getSystemService(ClipboardManager::class.java)
                            cm?.setPrimaryClip(ClipData.newPlainText("DeskPeerAdb", env.adbCommand))
                            onShowNotice(copiedNotice)
                        },
                    )
                    N4SecondaryButton(
                        text = stringResource(R.string.host_priv_adb_rotate),
                        icon = Icons.Outlined.Refresh,
                        modifier = Modifier.weight(1f),
                        onClick = onRotateAdbToken,
                    )
                }
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                N4PrimaryButton(
                    text = stringResource(R.string.host_priv_adb_connect),
                    icon = Icons.Outlined.Terminal,
                    loading = uiState.privilegedActionBusy,
                    onClick = onConnectAdb,
                )
            }

            // 4. OEM Security Settings tip
            val tipShape = RoundedCornerShape(N4TokensGen.RadiusMd)
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(tipShape)
                    .background(n4.warningSoft, tipShape)
                    .border(1.dp, n4.warning.copy(alpha = 0.35f), tipShape)
                    .padding(N4TokensGen.SpaceS3),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(
                    text = stringResource(R.string.host_priv_oem_guide_title),
                    color = n4.warning,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = stringResource(R.string.host_priv_oem_guide_body),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                )
            }
            Spacer(Modifier.height(N4TokensGen.SpaceS4))
        }
    }
}

@Composable
internal fun privilegedFeedbackString(code: String?): String? = when (code) {
    "shizuku_granted" -> stringResource(R.string.host_priv_feedback_shizuku_ok)
    "shizuku_denied" -> stringResource(R.string.host_priv_feedback_shizuku_denied)
    "shizuku_unavailable" -> stringResource(R.string.host_priv_feedback_shizuku_missing)
    "root_connected" -> stringResource(R.string.host_priv_feedback_root_ok)
    "root_failed" -> stringResource(R.string.host_priv_feedback_root_fail)
    "adb_connected" -> stringResource(R.string.host_priv_feedback_adb_ok)
    "adb_failed" -> stringResource(R.string.host_priv_feedback_adb_fail)
    else -> null
}
