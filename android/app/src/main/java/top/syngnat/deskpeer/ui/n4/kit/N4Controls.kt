package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.MobileTab
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.components.BottomBar as DesignBottomBar
import top.syngnat.deskpeer.ui.design.components.BottomBarItem
import top.syngnat.deskpeer.ui.design.components.SegmentItem
import top.syngnat.deskpeer.ui.design.components.Segmented as DesignSegmented
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * Signature Desktop-grade N4 SegmentedGroove with carved inner shadow and a physically spring-gliding
 * porcelain thumb (matches Desktop SegmentedGroove + ApplyMatchedThumb).
 */
@Composable
fun N4SegmentedRow(
    items: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (items.isEmpty()) return
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val haptic = LocalHapticFeedback.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }

    DesignSegmented(
        items = items.map { SegmentItem(label = it) },
        selectedIndex = selectedIndex,
        onSelect = { index ->
            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            onSelect(index)
        },
        theme = theme,
        modifier = modifier,
        fullWidth = true,
        height = 44.dp,
        inactiveColor = n4.textMuted,
        thumbAnimationSpec = N4Motion.snappySpring(reduced),
    )
}

/**
 * Floating N4 ceramic 3-Tab bottom dock with multi-layer drop shadow and a physically spring-gliding active porcelain pill.
 */
@Composable
fun N4BottomBar(
    selected: MobileTab,
    loggedIn: Boolean,
    onSelect: (MobileTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val haptic = LocalHapticFeedback.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    val tabs = listOf(
        Triple(MobileTab.PRIMARY, stringResource(if (loggedIn) R.string.bottom_devices else R.string.bottom_sign_in), if (loggedIn) Icons.Outlined.Devices else Icons.Outlined.Person),
        Triple(MobileTab.GUEST, stringResource(R.string.bottom_code), Icons.Outlined.QrCodeScanner),
        Triple(MobileTab.SETTINGS, stringResource(R.string.bottom_settings), Icons.Outlined.Settings),
    )
    val dockStyle = SurfaceStyle(
        fill = n4.heroStart,
        fillEnd = n4.heroEnd,
        border = n4.chamferHero.first(),
        borderStops = n4.chamferHero,
        borderWidth = n4.rimWidth,
        content = n4.textPrimary,
        radius = N4TokensGen.RadiusXl,
        shadows = listOf(ShadowStyle(n4.heroDropNear, offsetY = 4.dp, blur = 14.dp)),
        specular = n4.heroSpecular,
    )
    val thumbStyle = SurfaceStyle(
        fill = n4.thumbStart,
        fillEnd = n4.thumbEnd,
        border = n4.chamferThumb.first(),
        borderStops = n4.chamferThumb,
        borderWidth = n4.rimWidth,
        content = n4.textPrimary,
        radius = N4TokensGen.RadiusLg,
        shadows = listOf(
            ShadowStyle(
                n4.thumbDrop,
                offsetY = N4TokensGen.ShadowThumbElevation2Y,
                blur = N4TokensGen.ShadowThumbElevation2Blur,
            ),
        ),
        specular = n4.thumbSpecular,
    )
    DesignBottomBar(
        items = tabs.map { (tab, label, icon) ->
            BottomBarItem(id = tab.name, label = label, icon = icon)
        },
        selectedId = selected.name,
        onSelect = { id ->
            val tab = MobileTab.valueOf(id)
            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            onSelect(tab)
        },
        theme = theme,
        modifier = modifier
            .fillMaxWidth()
            .background(n4.canvasBg)
            .windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
            .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS2),
        floating = true,
        height = 60.dp,
        containerStyle = dockStyle,
        thumbStyle = thumbStyle,
        selectedColor = n4.textPrimary,
        inactiveColor = n4.textMuted,
        iconSize = 19.dp,
        labelStyle = TextStyleRole(N4TokensGen.TextXs, FontWeight.SemiBold),
        selectedLabelWeight = FontWeight.SemiBold,
        unselectedLabelWeight = FontWeight.SemiBold,
        itemPaddingVertical = 0.dp,
        contentPadding = 5.dp,
        selectionAnimationSpec = N4Motion.snappySpring(reduced),
    )
}
