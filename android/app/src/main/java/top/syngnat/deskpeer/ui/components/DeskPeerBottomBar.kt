package top.syngnat.deskpeer.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBars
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
import androidx.compose.material.icons.outlined.ScreenShare
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.MobileTab
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

@Composable
fun DeskPeerBottomBar(
    selected: MobileTab,
    loggedIn: Boolean,
    onSelect: (MobileTab) -> Unit,
    modifier: Modifier = Modifier,
    applyBottomInsets: Boolean = true,
    hostOnline: Boolean = false,
) {
    val p = LocalDeskPeerPalette.current
    val baseModifier = modifier.fillMaxWidth().background(p.surface)
    val barModifier = if (applyBottomInsets) {
        baseModifier.windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
    } else {
        baseModifier
    }
    Column(barModifier) {
        HorizontalDivider(color = p.border, thickness = 1.dp)
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            BottomNavItem(
                text = stringResource(if (loggedIn) R.string.bottom_devices else R.string.bottom_sign_in),
                icon = if (loggedIn) Icons.Outlined.Devices else Icons.Outlined.Person,
                selected = selected == MobileTab.PRIMARY,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(MobileTab.PRIMARY) },
            )
            BottomNavItem(
                text = stringResource(R.string.bottom_code),
                icon = Icons.Outlined.QrCodeScanner,
                selected = selected == MobileTab.GUEST,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(MobileTab.GUEST) },
            )
            BottomNavItem(
                text = stringResource(R.string.bottom_host),
                icon = Icons.Outlined.ScreenShare,
                selected = selected == MobileTab.HOST,
                showActiveDot = hostOnline,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(MobileTab.HOST) },
            )
            BottomNavItem(
                text = stringResource(R.string.bottom_settings),
                icon = Icons.Outlined.Settings,
                selected = selected == MobileTab.SETTINGS,
                modifier = Modifier.weight(1f),
                onClick = { onSelect(MobileTab.SETTINGS) },
            )
        }
    }
}

@Composable
private fun BottomNavItem(
    text: String,
    icon: ImageVector,
    selected: Boolean,
    showActiveDot: Boolean = false,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    Column(
        modifier = modifier
            .defaultMinSize(minHeight = 48.dp)
            .clip(RoundedCornerShape(12.dp))
            .selectable(selected = selected, role = Role.Tab, onClick = onClick)
            .padding(horizontal = 6.dp, vertical = 5.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Box(
            Modifier
                .size(width = 20.dp, height = 3.dp)
                .clip(CircleShape)
                .background(if (selected) p.accent else Color.Transparent),
        )
        Box {
            Icon(
                icon,
                contentDescription = null,
                tint = if (selected) p.accent else p.textMuted,
                modifier = Modifier.size(20.dp),
            )
            if (showActiveDot) {
                Box(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .size(7.dp)
                        .clip(CircleShape)
                        .background(p.success),
                )
            }
        }
        Text(
            text = text,
            color = if (selected) p.accent else p.textMuted,
            style = MaterialTheme.typography.labelMedium,
            textAlign = TextAlign.Center,
            maxLines = 1,
            softWrap = false,
        )
    }
}
