package top.syngnat.deskpeer.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.MobileTab
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

@Composable
fun DeskPeerBottomBar(
    selected: MobileTab,
    loggedIn: Boolean,
    onSelect: (MobileTab) -> Unit,
    modifier: Modifier = Modifier,
    applyBottomInsets: Boolean = true,
) {
    val p = LocalDeskPeerPalette.current
    val reduced = rememberN4ReducedMotion()
    val baseModifier = modifier.fillMaxWidth().background(p.surface)
    val barModifier = if (applyBottomInsets) {
        baseModifier.windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
    } else {
        baseModifier
    }
    val selectedIdx = when (selected) {
        MobileTab.PRIMARY -> 0
        MobileTab.GUEST -> 1
        MobileTab.SETTINGS -> 2
    }
    Column(barModifier) {
        HorizontalDivider(color = p.border, thickness = 1.dp)
        BoxWithConstraints(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp),
        ) {
            val spacing = 4.dp
            val slotW = ((maxWidth - spacing * 2) / 3f).coerceAtLeast(0.dp)
            val pillW = 24.dp
            val targetX = (slotW + spacing) * selectedIdx + ((slotW - pillW) / 2f).coerceAtLeast(0.dp)
            val indicatorX by animateDpAsState(
                targetValue = targetX,
                animationSpec = N4Motion.snappySpring(reduced),
                label = "12t_nav_indicator_x",
            )
            Box(
                modifier = Modifier
                    .offset(x = indicatorX, y = 4.dp)
                    .size(width = pillW, height = 3.dp)
                    .clip(CircleShape)
                    .background(p.accent),
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(spacing),
            ) {
                BottomNavItem(
                    text = stringResource(if (loggedIn) R.string.bottom_devices else R.string.bottom_sign_in),
                    icon = if (loggedIn) Icons.Outlined.Devices else Icons.Outlined.Person,
                    selected = selected == MobileTab.PRIMARY,
                    reduced = reduced,
                    modifier = Modifier.weight(1f),
                    onClick = { onSelect(MobileTab.PRIMARY) },
                )
                BottomNavItem(
                    text = stringResource(R.string.bottom_code),
                    icon = Icons.Outlined.QrCodeScanner,
                    selected = selected == MobileTab.GUEST,
                    reduced = reduced,
                    modifier = Modifier.weight(1f),
                    onClick = { onSelect(MobileTab.GUEST) },
                )
                BottomNavItem(
                    text = stringResource(R.string.bottom_settings),
                    icon = Icons.Outlined.Settings,
                    selected = selected == MobileTab.SETTINGS,
                    reduced = reduced,
                    modifier = Modifier.weight(1f),
                    onClick = { onSelect(MobileTab.SETTINGS) },
                )
            }
        }
    }
}

@Composable
private fun BottomNavItem(
    text: String,
    icon: ImageVector,
    selected: Boolean,
    reduced: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val fg by animateColorAsState(
        targetValue = if (selected) p.accent else p.textMuted,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_nav_fg",
    )
    Column(
        modifier = modifier
            .defaultMinSize(minHeight = 48.dp)
            .clip(RoundedCornerShape(12.dp))
            .selectable(selected = selected, role = Role.Tab, onClick = onClick)
            .padding(start = 8.dp, end = 8.dp, top = 11.dp, bottom = 5.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Icon(
            icon,
            contentDescription = null,
            tint = fg,
            modifier = Modifier.size(20.dp),
        )
        Text(
            text = text,
            color = fg,
            style = MaterialTheme.typography.labelMedium,
            textAlign = TextAlign.Center,
            maxLines = 1,
            softWrap = false,
        )
    }
}
