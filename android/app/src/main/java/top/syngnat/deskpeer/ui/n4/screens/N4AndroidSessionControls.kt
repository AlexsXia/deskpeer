package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.ScreenLockPortrait
import androidx.compose.material.icons.outlined.ViewCarousel
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.InputMappings
import top.syngnat.deskpeer.core.session.SessionChromeState
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4ShortcutStrip(engine: SessionEngine, state: SessionChromeState) {
    val n4 = LocalN4Palette.current
    val pill = RoundedCornerShape(N4TokensGen.RadiusSm)
    val live by engine.state.collectAsStateWithLifecycle()
    val items = InputMappings.quickStrip(engine.targetPlatform, live.supportedSystemActions, state.screenOffSupported)
    Row(
        modifier = Modifier
            .padding(horizontal = 14.dp, vertical = 2.dp)
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        items.forEach { shortcut ->
            val isScreenOff = shortcut.systemAction == InputMappings.ANDROID_ACTION_SCREEN_OFF
            val active = isScreenOff && state.screenOffActive
            Text(
                text = if (active) stringResource(R.string.android_nav_screen_off_active) else shortcut.label,
                color = if (active) n4.stageBg else n4.stageText,
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier
                    .clip(pill)
                    .background(if (active) n4.stageAccent else n4.stageSurface.copy(alpha = 0.94f), pill)
                    .border(1.dp, if (active) n4.stageAccent else n4.stageBorder, pill)
                    .clickable {
                        val action = shortcut.systemAction
                        if (action != null) engine.triggerSystemAction(action)
                        else engine.sendShortcut(shortcut.modifiers, shortcut.key)
                    }
                    .padding(horizontal = 10.dp, vertical = 6.dp),
            )
        }
    }
}

/**
 * Compact Android-target rail buttons (`Back`, `Home`, `Recents`, and conditional
 * high-contrast Privileged `Screen Off` toggle per L-029).
 */
@Composable
internal fun RowScope.N4AndroidRailButtons(
    state: SessionChromeState,
    onAction: (String) -> Unit,
    onToggleScreenOff: () -> Unit,
) {
    N4AndroidRailTile(
        label = stringResource(R.string.android_nav_back),
        icon = Icons.AutoMirrored.Outlined.ArrowBack,
        active = false,
        onClick = { onAction(InputMappings.SYSTEM_ACTION_NAV_BACK) },
    )
    N4AndroidRailTile(
        label = stringResource(R.string.android_nav_home),
        icon = Icons.Outlined.Home,
        active = false,
        onClick = { onAction(InputMappings.SYSTEM_ACTION_NAV_HOME) },
    )
    N4AndroidRailTile(
        label = stringResource(R.string.android_nav_recents),
        icon = Icons.Outlined.ViewCarousel,
        active = false,
        onClick = { onAction(InputMappings.SYSTEM_ACTION_NAV_RECENTS) },
    )
    if (state.screenOffSupported) {
        N4AndroidRailTile(
            label = stringResource(if (state.screenOffActive) R.string.android_nav_screen_off_active else R.string.android_nav_screen_off),
            icon = Icons.Outlined.ScreenLockPortrait,
            active = state.screenOffActive,
            filledActive = true,
            onClick = onToggleScreenOff,
        )
    }
}

@Composable
private fun N4AndroidRailTile(
    label: String,
    icon: ImageVector,
    active: Boolean,
    filledActive: Boolean = false,
    onClick: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    val bg = when {
        active && filledActive -> n4.stageAccent
        active -> n4.stageAccent.copy(alpha = 0.16f)
        else -> n4.stageRaised
    }
    val fg = when {
        active && filledActive -> n4.stageBg
        active -> n4.stageAccent
        else -> n4.stageText
    }
    Column(
        modifier = Modifier
            .defaultMinSize(minWidth = 54.dp, minHeight = 46.dp)
            .clip(shape)
            .background(bg, shape)
            .border(1.dp, if (active) n4.stageAccent else n4.stageBorder, shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 5.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(18.dp))
        Text(label, color = fg, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold, maxLines = 1)
    }
}
