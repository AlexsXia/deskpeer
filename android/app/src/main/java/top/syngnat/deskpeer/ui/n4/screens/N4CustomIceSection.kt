package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.CustomIceConstants
import top.syngnat.deskpeer.core.model.CustomIceRequest
import top.syngnat.deskpeer.core.model.CustomIceResponse
import top.syngnat.deskpeer.core.session.CUSTOM_ICE_MODE_KEYS
import top.syngnat.deskpeer.core.session.CUSTOM_TURN_AUTH_KEYS
import top.syngnat.deskpeer.core.session.CommitNodeResult
import top.syngnat.deskpeer.core.session.CustomTurnNodeDraft
import top.syngnat.deskpeer.core.session.CustomTurnNodeEditorState
import top.syngnat.deskpeer.core.session.PrepareCustomIceSubmitResult
import top.syngnat.deskpeer.core.session.commitCustomTurnNodeEditor
import top.syngnat.deskpeer.core.session.customTurnNodeDraftsFrom
import top.syngnat.deskpeer.core.session.formatBandwidthBadge
import top.syngnat.deskpeer.core.session.normalizeCustomIceMode
import top.syngnat.deskpeer.core.session.prepareCustomIceSubmit
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4RaisedCard
import top.syngnat.deskpeer.ui.n4.kit.N4SecondaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4SectionLabel
import top.syngnat.deskpeer.ui.n4.kit.N4SegmentedRow
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.kit.N4TextField
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4CustomIceSection(
    customIce: CustomIceResponse,
    saving: Boolean,
    error: String?,
    notice: String?,
    onSave: (CustomIceRequest) -> Unit,
    onReset: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    var mode by remember { mutableStateOf(normalizeCustomIceMode(customIce.mode)) }
    var stunText by remember { mutableStateOf(customIce.stunUrls.joinToString(", ")) }
    var draftNodes by remember { mutableStateOf(customTurnNodeDraftsFrom(customIce)) }
    var editor by remember { mutableStateOf(CustomTurnNodeEditorState()) }
    var localErrorRes by remember { mutableStateOf<Int?>(null) }

    LaunchedEffect(customIce) {
        mode = normalizeCustomIceMode(customIce.mode)
        stunText = customIce.stunUrls.joinToString(", ")
        draftNodes = customTurnNodeDraftsFrom(customIce)
        editor = CustomTurnNodeEditorState()
        localErrorRes = null
    }

    val savedMode = normalizeCustomIceMode(customIce.mode)
    val savedModeLabel = when (savedMode) {
        CustomIceConstants.MODE_CUSTOM_ONLY -> stringResource(R.string.custom_ice_mode_custom_only)
        CustomIceConstants.MODE_MERGE -> stringResource(R.string.custom_ice_mode_merge)
        else -> stringResource(R.string.custom_ice_mode_off)
    }

    N4RaisedCard(modifier = modifier, padding = N4TokensGen.SpaceS4) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            N4SectionLabel(stringResource(R.string.custom_ice_title), modifier = Modifier.weight(1f))
            N4StatusPill(
                text = savedModeLabel,
                fg = if (savedMode == CustomIceConstants.MODE_OFF) n4.textMuted else n4.focusRing,
                bg = if (savedMode == CustomIceConstants.MODE_OFF) n4.grooveStart else n4.focusRing.copy(alpha = 0.14f),
            )
        }
        Text(stringResource(R.string.custom_ice_subtitle), color = n4.textMuted, fontSize = N4TokensGen.TextXs)
        Spacer(Modifier.height(N4TokensGen.SpaceS2))

        N4SegmentedRow(
            items = listOf(
                stringResource(R.string.custom_ice_mode_off),
                stringResource(R.string.custom_ice_mode_custom_only),
                stringResource(R.string.custom_ice_mode_merge),
            ),
            selectedIndex = CUSTOM_ICE_MODE_KEYS.indexOf(mode).coerceAtLeast(0),
            onSelect = { idx ->
                if (!saving) {
                    mode = CUSTOM_ICE_MODE_KEYS[idx]
                    localErrorRes = null
                }
            },
        )

        val displayError = localErrorRes?.let { stringResource(it) } ?: error
        if (!displayError.isNullOrBlank()) {
            Spacer(Modifier.height(N4TokensGen.SpaceS2))
            N4CustomIceBanner(displayError, n4.danger, n4.dangerSoft)
        } else if (!notice.isNullOrBlank()) {
            Spacer(Modifier.height(N4TokensGen.SpaceS2))
            N4CustomIceBanner(notice, n4.success, n4.successSoft)
        }

        if (draftNodes.isNotEmpty()) {
            Spacer(Modifier.height(N4TokensGen.SpaceS3))
            Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                draftNodes.forEach { node ->
                    N4CustomTurnNodeRow(
                        node = node,
                        isEditing = editor.editingId == node.id,
                        enabled = !saving,
                        onEdit = {
                            editor = CustomTurnNodeEditorState.fromDraft(node)
                            localErrorRes = null
                        },
                        onRemove = {
                            draftNodes = draftNodes.filterNot { it.id == node.id }
                            if (editor.editingId == node.id) editor = CustomTurnNodeEditorState()
                            localErrorRes = null
                        },
                    )
                }
            }
        }

        Spacer(Modifier.height(N4TokensGen.SpaceS3))
        N4CustomNodeEditor(
            editor = editor,
            saving = saving,
            onChange = { editor = it; localErrorRes = null },
            onCommitNode = {
                when (val res = commitCustomTurnNodeEditor(draftNodes, editor)) {
                    is CommitNodeResult.Success -> {
                        draftNodes = res.nodes
                        editor = CustomTurnNodeEditorState()
                        localErrorRes = null
                    }
                    CommitNodeResult.AddressRequired -> localErrorRes = R.string.custom_ice_error_address_required
                    CommitNodeResult.BandwidthInvalid -> localErrorRes = R.string.custom_ice_error_bandwidth_invalid
                }
            },
            onCancelEdit = { editor = CustomTurnNodeEditorState(); localErrorRes = null },
        )

        Spacer(Modifier.height(N4TokensGen.SpaceS3))
        N4TextField(
            value = stunText,
            onValueChange = { stunText = it; localErrorRes = null },
            label = stringResource(R.string.custom_ice_stun_label),
            placeholder = stringResource(R.string.custom_ice_stun_placeholder),
            enabled = !saving,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
        )
        Spacer(Modifier.height(N4TokensGen.SpaceS1))
        Text(stringResource(R.string.custom_ice_stun_hint), color = n4.textMuted, fontSize = N4TokensGen.TextXs)

        Spacer(Modifier.height(N4TokensGen.SpaceS3))
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            N4SecondaryButton(
                text = stringResource(R.string.custom_ice_reset),
                enabled = !saving,
                danger = true,
                modifier = Modifier.weight(1f),
                onClick = {
                    localErrorRes = null
                    editor = CustomTurnNodeEditorState()
                    onReset()
                },
            )
            N4PrimaryButton(
                text = stringResource(R.string.custom_ice_save_probe),
                enabled = !saving,
                loading = saving,
                modifier = Modifier.weight(1.4f),
                onClick = {
                    when (val prep = prepareCustomIceSubmit(mode, stunText, draftNodes, editor)) {
                        is PrepareCustomIceSubmitResult.Ready -> {
                            draftNodes = prep.updatedNodes
                            editor = CustomTurnNodeEditorState()
                            localErrorRes = null
                            onSave(prep.request)
                        }
                        PrepareCustomIceSubmitResult.BandwidthInvalid -> localErrorRes = R.string.custom_ice_error_bandwidth_invalid
                        PrepareCustomIceSubmitResult.ServerRequired -> localErrorRes = R.string.custom_ice_error_server_required
                    }
                },
            )
        }
    }
}

@Composable
private fun N4CustomIceBanner(text: String, fg: Color, bg: Color) {
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    Text(
        text = text,
        color = fg,
        fontSize = N4TokensGen.TextXs,
        fontWeight = FontWeight.Medium,
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(bg, shape)
            .border(1.dp, fg.copy(alpha = 0.25f), shape)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
    )
}

@Composable
private fun N4CustomTurnNodeRow(
    node: CustomTurnNodeDraft,
    isEditing: Boolean,
    enabled: Boolean,
    onEdit: () -> Unit,
    onRemove: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val authBadge = stringResource(
        if (node.authType == CustomIceConstants.AUTH_STATIC) R.string.custom_ice_auth_static_badge else R.string.custom_ice_auth_secret_badge,
    )
    val bwBadge = node.resolvedMaxKbps()?.let(::formatBandwidthBadge)

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(if (isEditing) n4.focusRing.copy(alpha = 0.10f) else n4.grooveStart, shape)
            .border(1.dp, if (isEditing) n4.focusRing else n4.divider, shape)
            .padding(start = N4TokensGen.SpaceS3, top = N4TokensGen.SpaceS2, bottom = N4TokensGen.SpaceS2, end = N4TokensGen.SpaceS1),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS1)) {
            Text(node.displayName(), color = n4.textPrimary, fontSize = N4TokensGen.TextSm, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(node.address, color = n4.textMuted, fontSize = N4TokensGen.TextXs, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                N4CompactBadge(authBadge, n4.focusRing, n4.focusRing.copy(alpha = 0.12f))
                if (bwBadge != null) N4CompactBadge(bwBadge, n4.warning, n4.warningSoft)
                if (node.hasUneditedSavedCredential) N4CompactBadge(stringResource(R.string.custom_ice_saved_cred_badge), n4.success, n4.successSoft)
            }
        }
        IconButton(onClick = onEdit, enabled = enabled) {
            Icon(Icons.Outlined.Edit, contentDescription = stringResource(R.string.custom_ice_edit_node), tint = n4.textPrimary, modifier = Modifier.size(18.dp))
        }
        IconButton(onClick = onRemove, enabled = enabled) {
            Icon(Icons.Outlined.Delete, contentDescription = stringResource(R.string.custom_ice_remove_node), tint = n4.danger, modifier = Modifier.size(18.dp))
        }
    }
}

@Composable
private fun N4CompactBadge(text: String, fg: Color, bg: Color) {
    val shape = RoundedCornerShape(N4TokensGen.RadiusXs)
    Text(
        text = text,
        color = fg,
        fontSize = N4TokensGen.TextXs,
        fontWeight = FontWeight.SemiBold,
        maxLines = 1,
        modifier = Modifier.clip(shape).background(bg, shape).padding(horizontal = 6.dp, vertical = 2.dp),
    )
}

@Composable
private fun N4CustomNodeEditor(
    editor: CustomTurnNodeEditorState,
    saving: Boolean,
    onChange: (CustomTurnNodeEditorState) -> Unit,
    onCommitNode: () -> Unit,
    onCancelEdit: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val toggleDesc = stringResource(R.string.custom_ice_toggle_secret_visibility)
    val secretVisual = if (editor.secretVisible) VisualTransformation.None else PasswordVisualTransformation()
    val eyeIcon: @Composable () -> Unit = {
        IconButton(onClick = { onChange(editor.copy(secretVisible = !editor.secretVisible)) }) {
            Icon(if (editor.secretVisible) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility, contentDescription = toggleDesc, tint = n4.textMuted)
        }
    }

    Column(
        modifier = Modifier.fillMaxWidth().clip(shape).background(n4.grooveStart, shape).border(1.dp, n4.divider, shape).padding(N4TokensGen.SpaceS3),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Text(
            text = stringResource(if (editor.isEditing) R.string.custom_ice_editor_edit_title else R.string.custom_ice_editor_add_title),
            color = n4.textSecondary,
            fontSize = N4TokensGen.TextXs,
            fontWeight = FontWeight.SemiBold,
        )
        N4TextField(
            value = editor.address,
            onValueChange = { onChange(editor.copy(address = it)) },
            label = stringResource(R.string.custom_ice_address_label),
            placeholder = stringResource(R.string.custom_ice_address_placeholder),
            enabled = !saving,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
        )
        N4TextField(
            value = editor.label,
            onValueChange = { onChange(editor.copy(label = it)) },
            label = stringResource(R.string.custom_ice_label_label),
            placeholder = stringResource(R.string.custom_ice_label_placeholder),
            enabled = !saving,
        )
        N4SegmentedRow(
            items = listOf(stringResource(R.string.custom_ice_auth_secret), stringResource(R.string.custom_ice_auth_static)),
            selectedIndex = CUSTOM_TURN_AUTH_KEYS.indexOf(editor.authType).coerceAtLeast(0),
            onSelect = { idx -> if (!saving) onChange(editor.copy(authType = CUSTOM_TURN_AUTH_KEYS[idx])) },
        )
        if (editor.authType == CustomIceConstants.AUTH_SECRET) {
            N4TextField(
                value = editor.secret,
                onValueChange = { onChange(editor.copy(secret = it)) },
                label = stringResource(R.string.custom_ice_secret_label),
                placeholder = if (editor.hasSavedSecret) stringResource(R.string.custom_ice_secret_saved_hint) else null,
                enabled = !saving,
                visualTransformation = secretVisual,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                trailingIcon = eyeIcon,
            )
        } else {
            N4TextField(editor.username, { onChange(editor.copy(username = it)) }, stringResource(R.string.custom_ice_username_label), enabled = !saving)
            N4TextField(
                value = editor.password,
                onValueChange = { onChange(editor.copy(password = it)) },
                label = stringResource(R.string.custom_ice_password_label),
                placeholder = if (editor.hasSavedPassword) stringResource(R.string.custom_ice_password_saved_hint) else null,
                enabled = !saving,
                visualTransformation = secretVisual,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                trailingIcon = eyeIcon,
            )
        }
        N4TextField(
            value = editor.mbpsText,
            onValueChange = { onChange(editor.copy(mbpsText = it)) },
            label = stringResource(R.string.custom_ice_bandwidth_label),
            placeholder = stringResource(R.string.custom_ice_bandwidth_placeholder),
            enabled = !saving,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            if (editor.isEditing) {
                N4SecondaryButton(stringResource(R.string.custom_ice_cancel_edit), onCancelEdit, Modifier.weight(1f), enabled = !saving)
            }
            N4SecondaryButton(
                text = stringResource(if (editor.isEditing) R.string.custom_ice_update_node else R.string.custom_ice_add_node),
                onClick = onCommitNode,
                modifier = Modifier.weight(1f),
                enabled = !saving && editor.address.isNotBlank(),
                icon = if (editor.isEditing) Icons.Outlined.Check else Icons.Outlined.Add,
            )
        }
    }
}
