package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Logout
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.AccountPreferences
import top.syngnat.deskpeer.core.model.CustomIceRequest
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.core.session.DecoderMode
import top.syngnat.deskpeer.core.update.UpdateUiState
import top.syngnat.deskpeer.ui.components.QrScannerDialog
import top.syngnat.deskpeer.ui.components.UpdateDialog
import top.syngnat.deskpeer.ui.n4.kit.N4Background
import top.syngnat.deskpeer.ui.n4.kit.N4HeroCard
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4RaisedCard
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SectionLabel
import top.syngnat.deskpeer.ui.n4.kit.N4SegmentedRow
import top.syngnat.deskpeer.ui.n4.kit.N4Slider
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.kit.N4TextField
import top.syngnat.deskpeer.ui.n4.kit.N4ToggleRow
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * M01-4 & M07-2: N4 Ceramic Light / Dark Settings screen.
 * Includes themePreset (N4 / 12T / Classic) + colorMode sync, defaultPointerMode,
 * trackpad sensitivity, TURN, decoder mode, biometric lock,
 * Desktop QR login approval, server RTT/URL, and in-app APK updater.
 */
@Composable
fun N4SettingsScreen(
    uiState: AppUiState,
    updateState: UpdateUiState,
    onSaveServer: (String) -> Unit,
    onSetForceTurn: (Boolean) -> Unit,
    onSetDecoderMode: (DecoderMode) -> Unit,
    onSetDefaultPointerMode: (String) -> Unit,
    onSelectTurnNode: (String) -> Unit = {},
    onRefreshTurnNodes: () -> Unit = {},
    onSaveCustomIce: (CustomIceRequest) -> Unit = {},
    onResetCustomIce: () -> Unit = {},
    onUpdatePreferences: (AccountPreferences) -> Unit,
    onUpdateTouchSettings: (Float, Boolean, Boolean) -> Unit,
    onApproveQrLogin: (String, (Boolean) -> Unit) -> Unit,
    onPingServer: () -> Unit,
    onSignIn: () -> Unit,
    onSignOut: () -> Unit,
    onCheckUpdate: () -> Unit,
    onDownloadUpdate: () -> Unit,
    onDownloadAndInstallUpdate: () -> Unit,
    onCancelUpdateDownload: () -> Unit,
    onOpenUpdateDialog: () -> Unit,
    onDismissUpdateDialog: () -> Unit,
    onInstallUpdate: () -> Unit,
    onOpenUpdateInstallSettings: () -> Unit,
    applyBottomInsets: Boolean = false,
) {
    val n4 = LocalN4Palette.current
    val prefs = uiState.accountPreferences
    var server by rememberSaveable(uiState.serverUrl) { mutableStateOf(ApiClient.editableServerUrl(uiState.serverUrl)) }
    var qrInput by rememberSaveable { mutableStateOf("") }
    var showQrScanner by rememberSaveable { mutableStateOf(false) }

    if (showQrScanner) {
        QrScannerDialog(
            onScanned = { scanned ->
                showQrScanner = false
                qrInput = scanned
                onApproveQrLogin(scanned) { ok -> if (ok) qrInput = "" }
            },
            onDismiss = { showQrScanner = false },
        )
    }
    val availableUpdate = updateState.available
    if (updateState.showDialog && availableUpdate != null) {
        UpdateDialog(
            state = updateState,
            available = availableUpdate,
            onDismiss = onDismissUpdateDialog,
            onDownloadAndInstall = onDownloadAndInstallUpdate,
            onCancelDownload = onCancelUpdateDownload,
            onInstall = onInstallUpdate,
            onOpenInstallSettings = onOpenUpdateInstallSettings,
        )
    }

    N4Background(applyBottomInsets = applyBottomInsets) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .imePadding()
                .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS3),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
        ) {
            Text(
                text = stringResource(R.string.settings_title),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextLg,
                fontWeight = FontWeight.Bold,
            )

            // 1. Account Card
            N4HeroCard(padding = N4TokensGen.SpaceS4) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = uiState.user?.email ?: stringResource(R.string.settings_not_signed_in),
                            color = n4.textPrimary,
                            fontSize = N4TokensGen.TextBase,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = stringResource(R.string.settings_version, updateState.currentVersion),
                            color = n4.textMuted,
                            fontSize = N4TokensGen.TextXs,
                        )
                    }
                    N4StatusPill(
                        text = stringResource(if (uiState.loggedIn) R.string.settings_signed_in else R.string.settings_role_guest),
                        fg = if (uiState.loggedIn) n4.success else n4.textMuted,
                        bg = if (uiState.loggedIn) n4.successSoft else n4.grooveStart,
                    )
                }
                if (!uiState.loggedIn) {
                    Spacer(Modifier.height(N4TokensGen.SpaceS3))
                    N4PrimaryButton(text = stringResource(R.string.settings_sign_in_cta), onClick = onSignIn)
                }
            }

            // 2. Theme & Color Mode Sync Card
            N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                N4SectionLabel(stringResource(R.string.settings_theme_sync_title))
                val presetKeys = listOf("n4", "12t", "classic")
                N4SegmentedRow(
                    items = listOf(
                        stringResource(R.string.settings_preset_n4),
                        stringResource(R.string.settings_preset_12t),
                        stringResource(R.string.settings_preset_classic),
                    ),
                    selectedIndex = presetKeys.indexOf(prefs.themePreset.lowercase()).coerceAtLeast(0),
                    onSelect = { idx -> onUpdatePreferences(prefs.copy(themePreset = presetKeys[idx])) },
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                val modeKeys = listOf("light", "dark", "system")
                N4SegmentedRow(
                    items = listOf(
                        stringResource(R.string.settings_color_light),
                        stringResource(R.string.settings_color_dark),
                        stringResource(R.string.settings_color_system),
                    ),
                    selectedIndex = modeKeys.indexOf(prefs.colorMode.lowercase()).coerceAtLeast(0),
                    onSelect = { idx -> onUpdatePreferences(prefs.copy(colorMode = modeKeys[idx])) },
                )
            }

            N4LanguageSection(
                language = prefs.language,
                onSelect = { tag -> onUpdatePreferences(prefs.copy(language = tag)) },
            )

            // 3. Pointer, Video Codec & Connection Card
            N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                N4SectionLabel(stringResource(R.string.settings_touch_title))
                Text(
                    text = stringResource(R.string.settings_default_pointer_mode),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.SemiBold,
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS1))
                N4SegmentedRow(
                    items = listOf(
                        stringResource(R.string.control_mode_virtual_mouse),
                        stringResource(R.string.control_mode_direct),
                    ),
                    selectedIndex = if (uiState.defaultPointerMode == "virtual_mouse") 0 else 1,
                    onSelect = { idx -> onSetDefaultPointerMode(if (idx == 0) "virtual_mouse" else "direct_touch") },
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS3))

                var sliderValue by remember(uiState.trackpadSensitivity) { mutableFloatStateOf(uiState.trackpadSensitivity) }
                Text(
                    text = stringResource(R.string.settings_trackpad_sensitivity, sliderValue),
                    color = n4.textPrimary,
                    fontSize = N4TokensGen.TextSm,
                    fontWeight = FontWeight.Medium,
                )
                N4Slider(
                    value = sliderValue,
                    onValueChange = { sliderValue = it },
                    onValueChangeFinished = {
                        onUpdateTouchSettings(sliderValue, uiState.hapticFeedback, uiState.biometricLock)
                    },
                    valueRange = 0.5f..2.5f,
                    midValue = 1.0f,
                )
                BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                    val midX = 12.dp + (maxWidth - 24.dp) * 0.25f - 14.dp
                    Text("0.5x", color = n4.textMuted, fontSize = N4TokensGen.TextXs, modifier = Modifier.align(Alignment.CenterStart))
                    Text("1.0x", color = n4.textSecondary, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold, modifier = Modifier.offset(x = midX))
                    Text("2.5x", color = n4.textMuted, fontSize = N4TokensGen.TextXs, modifier = Modifier.align(Alignment.CenterEnd))
                }
                Spacer(Modifier.height(N4TokensGen.SpaceS3))

                N4ToggleRow(
                    title = stringResource(R.string.settings_use_turn),
                    subtitle = stringResource(R.string.settings_use_turn_hint),
                    checked = uiState.forceTurn,
                    onCheckedChange = onSetForceTurn,
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                N4TurnNodeSelector(
                    preferredTurnNode = uiState.preferredTurnNode,
                    turnNodes = uiState.turnNodes,
                    turnProbes = uiState.turnProbes,
                    turnProbeBusy = uiState.turnProbeBusy,
                    activeTurnHost = uiState.activeTurnHost,
                    onStage = false,
                    isForceTurn = uiState.forceTurn,
                    loggedIn = uiState.loggedIn,
                    onSelectTurnNode = onSelectTurnNode,
                    onRefreshTurnNodes = onRefreshTurnNodes,
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                N4DecoderModeSection(uiState = uiState, onSelect = onSetDecoderMode)
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                N4ToggleRow(
                    title = stringResource(R.string.settings_haptic_feedback),
                    subtitle = stringResource(R.string.settings_haptic_feedback_hint),
                    checked = uiState.hapticFeedback,
                    onCheckedChange = { onUpdateTouchSettings(uiState.trackpadSensitivity, it, uiState.biometricLock) },
                )
                N4ToggleRow(
                    title = stringResource(R.string.settings_biometric_lock),
                    subtitle = stringResource(R.string.settings_biometric_lock_hint),
                    checked = uiState.biometricLock,
                    onCheckedChange = { onUpdateTouchSettings(uiState.trackpadSensitivity, uiState.hapticFeedback, it) },
                )
            }

            // 3b. Account-Scoped Custom STUN/TURN Relay
            if (uiState.loggedIn) {
                N4CustomIceSection(
                    customIce = uiState.customIce,
                    saving = uiState.customIceSaving,
                    error = uiState.customIceError,
                    notice = uiState.customIceNotice,
                    onSave = onSaveCustomIce,
                    onReset = onResetCustomIce,
                )
            }

            // 4. Desktop QR Sign-in Approver
            if (uiState.loggedIn) {
                N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                    N4SectionLabel(stringResource(R.string.settings_qr_approve_title))
                    N4PrimaryButton(
                        text = stringResource(R.string.settings_qr_scan_cta),
                        enabled = !uiState.busy,
                        icon = Icons.Outlined.QrCodeScanner,
                        onClick = { showQrScanner = true },
                    )
                    Spacer(Modifier.height(N4TokensGen.SpaceS2))
                    N4TextField(
                        value = qrInput,
                        onValueChange = { qrInput = it },
                        label = stringResource(R.string.settings_qr_approve_hint),
                        enabled = !uiState.busy,
                    )
                    Spacer(Modifier.height(N4TokensGen.SpaceS2))
                    N4SecondaryButton(
                        text = stringResource(R.string.settings_qr_approve_cta),
                        enabled = !uiState.busy && qrInput.isNotBlank(),
                        onClick = { onApproveQrLogin(qrInput) { ok -> if (ok) qrInput = "" } },
                    )
                }
            }

            // 5. Server & Updates Card
            N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                N4SectionLabel(stringResource(R.string.settings_server))
                N4TextField(
                    value = server,
                    onValueChange = { server = it },
                    label = stringResource(R.string.label_server_url),
                    placeholder = stringResource(R.string.default_server_label),
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS2))
                Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                    N4SecondaryButton(
                        text = stringResource(R.string.settings_ping_test),
                        modifier = Modifier.weight(1f),
                        onClick = onPingServer,
                    )
                    N4PrimaryButton(
                        text = stringResource(R.string.action_save),
                        modifier = Modifier.weight(1.2f),
                        onClick = { onSaveServer(server) },
                    )
                }
                Spacer(Modifier.height(N4TokensGen.SpaceS3))
                if (updateState.downloading) {
                    LinearProgressIndicator(
                        progress = { updateState.downloadProgress ?: 0f },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(N4TokensGen.SpaceS2))
                }
                N4SecondaryButton(
                    text = if (updateState.available != null) {
                        stringResource(R.string.update_view_details)
                    } else {
                        stringResource(R.string.update_check)
                    },
                    icon = Icons.Outlined.Download,
                    onClick = {
                        if (updateState.available != null) onOpenUpdateDialog() else onCheckUpdate()
                    },
                )
            }

            if (uiState.loggedIn) {
                N4SecondaryButton(
                    text = stringResource(R.string.action_sign_out),
                    icon = Icons.AutoMirrored.Outlined.Logout,
                    danger = true,
                    onClick = onSignOut,
                )
            }
        }
    }
}

