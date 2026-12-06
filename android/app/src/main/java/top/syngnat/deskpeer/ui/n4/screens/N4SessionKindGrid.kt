package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.animation.animateColorAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.outlined.DesktopWindows
import androidx.compose.material.icons.outlined.FolderCopy
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * 2x2 session-mode grid (Remote Desktop | File Transfer | Agent CLI | Remote Shell).
 * Uses flat tinted fill + 1dp hairline border per L-029 and fixed SemiBold weight per L-028
 * so labels never truncate on narrow phone screens or shift horizontally on selection.
 */
@Composable
internal fun N4SessionKindGrid(
    selectedKind: String,
    onSelect: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
        ) {
            N4SessionKindTile(
                label = stringResource(R.string.session_kind_desktop),
                icon = Icons.Outlined.DesktopWindows,
                selected = selectedKind == SessionKind.DESKTOP,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(SessionKind.DESKTOP) },
            )
            N4SessionKindTile(
                label = stringResource(R.string.session_kind_files),
                icon = Icons.Outlined.FolderCopy,
                selected = selectedKind == SessionKind.FILES,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(SessionKind.FILES) },
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
        ) {
            N4SessionKindTile(
                label = stringResource(R.string.session_kind_agent),
                icon = Icons.Outlined.SmartToy,
                selected = selectedKind == SessionKind.AGENT,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(SessionKind.AGENT) },
            )
            N4SessionKindTile(
                label = stringResource(R.string.session_kind_shell),
                icon = Icons.Outlined.Terminal,
                selected = selectedKind == SessionKind.SHELL,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(SessionKind.SHELL) },
            )
        }
    }
}

@Composable
private fun N4SessionKindTile(
    label: String,
    icon: ImageVector,
    selected: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val shape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val bg by animateColorAsState(
        targetValue = if (selected) n4.thumbStart else n4.grooveStart,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "n4_kind_bg",
    )
    val border by animateColorAsState(
        targetValue = if (selected) n4.focusRing else n4.divider,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "n4_kind_border",
    )
    val fg by animateColorAsState(
        targetValue = if (selected) n4.textPrimary else n4.textSecondary,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "n4_kind_fg",
    )
    Row(
        modifier = modifier
            .defaultMinSize(minHeight = 42.dp)
            .clip(shape)
            .background(bg, shape)
            .border(if (selected) 2.dp else 1.dp, border, shape)
            .clickable(role = Role.Tab, onClick = onClick)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2, Alignment.CenterHorizontally),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (selected) n4.focusRing else n4.textMuted,
            modifier = Modifier.size(16.dp),
        )
        Text(
            text = label,
            color = fg,
            fontSize = N4TokensGen.TextSm,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
internal fun N4SessionKindHintBanner(
    sessionKind: String,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val hintShape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val hintRes = when (sessionKind) {
        SessionKind.FILES -> R.string.session_kind_files_hint
        SessionKind.SHELL -> R.string.session_kind_shell_hint
        else -> R.string.session_kind_agent_hint
    }
    val icon = when (sessionKind) {
        SessionKind.FILES -> Icons.Outlined.FolderCopy
        else -> Icons.Outlined.Terminal
    }
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(hintShape)
            .background(n4.grooveStart, hintShape)
            .border(1.dp, n4.divider, hintShape)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Icon(imageVector = icon, contentDescription = null, tint = n4.focusRing, modifier = Modifier.size(16.dp))
        Text(
            text = stringResource(hintRes),
            color = n4.textSecondary,
            fontSize = N4TokensGen.TextXs,
        )
    }
}

internal fun sessionKindSubmitIcon(sessionKind: String): ImageVector = when (sessionKind) {
    SessionKind.FILES -> Icons.Outlined.FolderCopy
    SessionKind.AGENT, SessionKind.SHELL -> Icons.Outlined.Terminal
    else -> Icons.AutoMirrored.Outlined.ArrowForward
}
