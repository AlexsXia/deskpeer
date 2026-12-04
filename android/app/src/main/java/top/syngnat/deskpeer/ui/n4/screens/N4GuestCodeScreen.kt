package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.RemoteCodeFormatter
import top.syngnat.deskpeer.ui.n4.kit.N4Background
import top.syngnat.deskpeer.ui.n4.kit.N4HeroCard
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4RaisedCard
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SectionLabel
import top.syngnat.deskpeer.ui.n4.kit.N4SegmentedRow
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.kit.N4TextField
import top.syngnat.deskpeer.ui.n4.kit.N4ToggleSwitch
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import top.syngnat.deskpeer.ui.n4.styles.n4DropShadow
import top.syngnat.deskpeer.ui.n4.styles.n4GrooveInset
import top.syngnat.deskpeer.ui.n4.styles.n4TopSpecular

/**
 * M01-3: Native OS numeric keyboard input + 3x3 ceramic code slots + 1-tap Paste/Clear +
 * real Permission Preset chips (Full / View / Files) + Manual TURN toggle + recent dials.
 */
@Composable
fun N4GuestCodeScreen(
    uiState: AppUiState,
    onSetForceTurn: (Boolean) -> Unit,
    onClearError: () -> Unit,
    onConnect: (code: String, permissionMode: Int, pin: String, unattendedMode: Boolean) -> Unit,
    applyBottomInsets: Boolean = false,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val clipboard = LocalClipboardManager.current
    val keyboard = LocalSoftwareKeyboardController.current
    var digits by rememberSaveable { mutableStateOf("") }
    var connectMode by rememberSaveable { mutableIntStateOf(0) } // 0=Manual, 1=Unattended
    var unattendedPin by rememberSaveable { mutableStateOf("") }
    var showPin by rememberSaveable { mutableStateOf(false) }
    var permissionMode by rememberSaveable { mutableIntStateOf(0) } // 0=Full, 1=View, 2=Files

    val canSubmit = digits.length == 9 && (connectMode == 0 || unattendedPin.length == 6) && !uiState.busy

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
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = stringResource(R.string.guest_title),
                    color = n4.textPrimary,
                    fontSize = N4TokensGen.TextLg,
                    fontWeight = FontWeight.Bold,
                )
                N4StatusPill(
                    text = stringResource(if (connectMode == 0) R.string.guest_eyebrow else R.string.guest_eyebrow_unattended),
                    fg = n4.textPrimary,
                    bg = n4.keycapStart,
                )
            }
            Text(
                text = stringResource(if (connectMode == 0) R.string.guest_mode_manual_hint else R.string.guest_mode_unattended_hint),
                color = n4.textSecondary,
                fontSize = N4TokensGen.TextSm,
            )

            N4HeroCard(
                padding = N4TokensGen.SpaceS4,
                animateSize = true,
            ) {
                N4SegmentedRow(
                    items = listOf(
                        stringResource(R.string.guest_mode_manual),
                        stringResource(R.string.guest_mode_unattended),
                    ),
                    selectedIndex = connectMode,
                    onSelect = {
                        connectMode = it
                        onClearError()
                    },
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS3))

                // 3x3 ceramic code display slots
                N4CodeSlotRow(digits = digits)
                Spacer(Modifier.height(N4TokensGen.SpaceS3))

                N4TextField(
                    value = digits,
                    onValueChange = { raw ->
                        digits = raw.filter(Char::isDigit).take(9)
                        onClearError()
                    },
                    label = stringResource(if (connectMode == 0) R.string.label_remote_code else R.string.label_permanent_device_code),
                    placeholder = stringResource(R.string.remote_code_placeholder),
                    keyboardOptions = KeyboardOptions(
                        keyboardType = KeyboardType.Number,
                        imeAction = if (connectMode == 0) ImeAction.Done else ImeAction.Next,
                    ),
                    keyboardActions = KeyboardActions(onDone = {
                        if (canSubmit) {
                            keyboard?.hide()
                            onConnect(digits, permissionMode, unattendedPin, connectMode == 1)
                        }
                    }),
                    modifier = Modifier.testTag("guest_code_input"),
                )
                Spacer(Modifier.height(N4TokensGen.SpaceS2))

                // 1-tap Paste / Clear row
                Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                    N4SecondaryButton(
                        text = stringResource(R.string.action_paste),
                        icon = Icons.Outlined.ContentPaste,
                        modifier = Modifier.weight(1f),
                        onClick = {
                            val pasted = clipboard.getText()?.text.orEmpty().filter(Char::isDigit).take(9)
                            if (pasted.isNotEmpty()) {
                                digits = pasted
                                onClearError()
                            }
                        },
                    )
                    N4SecondaryButton(
                        text = stringResource(R.string.keypad_clear),
                        icon = Icons.Outlined.Close,
                        enabled = digits.isNotEmpty() || unattendedPin.isNotEmpty(),
                        modifier = Modifier.weight(1f),
                        onClick = {
                            digits = ""
                            unattendedPin = ""
                            onClearError()
                        },
                    )
                }

                AnimatedVisibility(
                    visible = connectMode == 1,
                    enter = expandVertically(N4Motion.softSpring(reduced)) + fadeIn(N4Motion.feedbackTween(reduced)),
                    exit = shrinkVertically(N4Motion.softSpring(reduced)) + fadeOut(N4Motion.feedbackTween(reduced)),
                ) {
                    Column {
                        Spacer(Modifier.height(N4TokensGen.SpaceS3))
                        N4TextField(
                            value = unattendedPin,
                            onValueChange = { raw ->
                                unattendedPin = raw.filter(Char::isDigit).take(6)
                                onClearError()
                            },
                            label = stringResource(R.string.guest_pin_label),
                            placeholder = stringResource(R.string.helper_unattended_pin),
                            visualTransformation = if (showPin) VisualTransformation.None else PasswordVisualTransformation(),
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword, imeAction = ImeAction.Done),
                            trailingIcon = {
                                IconButton(onClick = { showPin = !showPin }) {
                                    Icon(
                                        if (showPin) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                        contentDescription = null,
                                        tint = n4.textMuted,
                                    )
                                }
                            },
                            modifier = Modifier.testTag("guest_pin_input"),
                        )
                    }
                }

                Spacer(Modifier.height(N4TokensGen.SpaceS3))
                N4SegmentedRow(
                    items = listOf(
                        stringResource(R.string.perm_mode_full),
                        stringResource(R.string.perm_mode_view),
                        stringResource(R.string.perm_mode_files),
                    ),
                    selectedIndex = permissionMode,
                    onSelect = { permissionMode = it },
                )

                Spacer(Modifier.height(N4TokensGen.SpaceS3))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.settings_use_turn),
                        color = n4.textPrimary,
                        fontSize = N4TokensGen.TextBase,
                        fontWeight = FontWeight.Medium,
                    )
                    N4ToggleSwitch(checked = uiState.forceTurn, onCheckedChange = onSetForceTurn)
                }

                Spacer(Modifier.height(N4TokensGen.SpaceS3))
                N4PrimaryButton(
                    text = stringResource(if (connectMode == 0) R.string.button_connect_manual else R.string.button_connect_unattended),
                    enabled = canSubmit,
                    loading = uiState.busy,
                    icon = Icons.AutoMirrored.Outlined.ArrowForward,
                    onClick = {
                        keyboard?.hide()
                        onConnect(digits, permissionMode, unattendedPin, connectMode == 1)
                    },
                )
            }

            if (uiState.recentGuestCodes.isNotEmpty()) {
                N4RaisedCard(padding = N4TokensGen.SpaceS4) {
                    N4SectionLabel(stringResource(R.string.recent_codes_title))
                    Row(
                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
                    ) {
                        val chipShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                        uiState.recentGuestCodes.forEach { recent ->
                            Box(
                                modifier = Modifier
                                    .clip(chipShape)
                                    .background(n4.keycapBrush(), chipShape)
                                    .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferKeycap)), chipShape)
                                    .clickable { digits = recent.filter(Char::isDigit).take(9) }
                                    .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
                            ) {
                                Text(
                                    text = RemoteCodeFormatter.format(recent),
                                    color = n4.textPrimary,
                                    fontSize = N4TokensGen.TextSm,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.SemiBold,
                                )
                            }
                        }
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = N4TokensGen.SpaceS1),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
            ) {
                Icon(Icons.Outlined.Lock, contentDescription = null, tint = n4.textMuted, modifier = Modifier.size(16.dp))
                Text(
                    text = stringResource(if (connectMode == 0) R.string.guest_privacy else R.string.guest_privacy_unattended),
                    color = n4.textMuted,
                    fontSize = N4TokensGen.TextXs,
                )
            }
        }
    }
}

@Composable
private fun N4CodeSlotRow(digits: String) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val radius = N4TokensGen.RadiusMd
    val shape = RoundedCornerShape(radius)
    val activeGroup = (digits.length / 3).coerceIn(0, 2)
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        listOf(0..2, 3..5, 6..8).forEachIndexed { idx, range ->
            val chunk = buildString {
                for (i in range) {
                    append(digits.getOrNull(i) ?: '·')
                }
            }
            val filled = digits.length > range.first
            val isActive = idx == activeGroup && digits.length < 9
            val scale by animateFloatAsState(
                targetValue = if (filled) 1f else 0.985f,
                animationSpec = N4Motion.snappySpring(reduced),
                label = "n4_slot_$idx",
            )
            Box(
                modifier = Modifier
                    .weight(1f)
                    .height(54.dp)
                    .graphicsLayer { scaleX = scale; scaleY = scale }
                    .then(
                        if (filled) {
                            Modifier
                                .n4DropShadow(radius, n4.thumbDrop, N4TokensGen.ShadowThumbElevation2Y, N4TokensGen.ShadowThumbElevation2Blur)
                                .clip(shape)
                                .background(n4.thumbBrush(), shape)
                                .n4TopSpecular(radius, n4.thumbSpecular)
                        } else {
                            Modifier
                                .clip(shape)
                                .background(n4.grooveBrush(), shape)
                                .n4GrooveInset(radius, n4.grooveInsetShadow)
                        },
                    )
                    .border(
                        BorderStroke(
                            if (isActive) n4.focusWidth else n4.rimWidth,
                            n4.chamferBrush(
                                when {
                                    isActive -> n4.chamferFocus
                                    filled -> n4.chamferThumb
                                    else -> n4.chamferGroove
                                },
                            ),
                        ),
                        shape,
                    ),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = chunk,
                    color = if (filled) n4.textPrimary else n4.textMuted,
                    fontSize = N4TokensGen.TextLg,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                )
            }
        }
    }
}
