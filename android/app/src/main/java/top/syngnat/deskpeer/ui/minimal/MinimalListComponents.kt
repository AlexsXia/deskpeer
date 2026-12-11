package top.syngnat.deskpeer.ui.minimal

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Smartphone
import androidx.compose.material.icons.outlined.Star
import androidx.compose.material.icons.outlined.StarOutline
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.session.RemoteCodeFormatter
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.components.BottomBar as DesignBottomBar
import top.syngnat.deskpeer.ui.design.components.BottomBarItem
import top.syngnat.deskpeer.ui.design.components.Field as DesignField
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

@Composable
fun MinimalTextField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isError: Boolean = false,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    trailingIcon: (@Composable () -> Unit)? = null,
    minLines: Int = 1,
    maxLines: Int = 1,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    val focusedSurface = theme.surface(SurfaceRole.Groove).copy(
        border = p.accent,
        borderEnd = p.accent,
        hoverBorder = p.accent,
        hoverBorderEnd = p.accent,
        borderStops = emptyList(),
        hoverBorderStops = emptyList(),
        borderWidth = 1.dp,
        hoverBorderWidth = 1.dp,
    )
    DesignField(
        value = value,
        onChange = onValueChange,
        theme = theme,
        modifier = modifier.fillMaxWidth(),
        placeholder = placeholder,
        hasError = isError,
        disabled = !enabled,
        minHeight = 56.dp,
        singleLine = maxLines == 1,
        minLines = minLines,
        maxLines = maxLines,
        visualTransformation = visualTransformation,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        trailingIcon = trailingIcon,
        textStyle = TextStyleRole(15.sp, FontWeight.Normal),
        placeholderStyle = TextStyleRole(14.sp, FontWeight.Normal),
        contentPaddingHorizontal = 16.dp,
        contentPaddingVertical = 16.dp,
        disabledTextColor = p.textMuted,
        focusedSurface = focusedSurface,
    )
}

@Composable
fun MinimalAvatar(label: String, size: Dp = 56.dp) {
    val p = LocalDeskPeerPalette.current
    Box(
        Modifier
            .size(size)
            .clip(CircleShape)
            .background(p.accentSoft)
            .border(1.dp, p.accentBorder, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = p.accent,
            fontSize = 20.sp,
            fontWeight = FontWeight.Bold,
        )
    }
}

internal fun minimalDeviceIcon(device: Device): ImageVector = when {
    device.isMobilePlatform -> Icons.Outlined.Smartphone
    else -> Icons.Outlined.Computer
}

@Composable
internal fun minimalDeviceMeta(device: Device): String {
    val platform = when (device.platform.trim().lowercase()) {
        "windows" -> stringResource(R.string.device_platform_windows)
        "darwin", "macos" -> stringResource(R.string.device_platform_macos)
        "linux" -> stringResource(R.string.device_platform_linux)
        "android" -> stringResource(R.string.device_platform_android)
        "ios" -> stringResource(R.string.device_platform_ios)
        else -> stringResource(R.string.device_platform_unknown)
    }
    val status = when {
        device.isWoLRelay -> stringResource(R.string.wol_gateway_label)
        device.role.trim().equals("controller", ignoreCase = true) -> stringResource(R.string.minimal_controller)
        device.online -> stringResource(R.string.device_online)
        else -> stringResource(R.string.device_offline)
    }
    val code = RemoteCodeFormatter.format(device.deviceCode)
    return if (code.isBlank()) "$platform · $status" else "$platform · $status · $code"
}

@Composable
fun MinimalDeviceRow(
    device: Device,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
    onToggleFavorite: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .background(p.surface)
            .border(1.dp, p.border, shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(38.dp)
                .clip(RoundedCornerShape(11.dp))
                .background(if (device.online) p.accentSoft else p.surfaceAlt),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                minimalDeviceIcon(device),
                contentDescription = null,
                tint = if (device.online) p.accent else p.textMuted,
                modifier = Modifier.size(20.dp),
            )
        }
        Spacer(Modifier.size(11.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(
                text = device.name,
                color = p.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = minimalDeviceMeta(device),
                color = p.textMuted,
                fontSize = 12.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Box(
            Modifier
                .size(36.dp)
                .clip(CircleShape)
                .clickable(onClick = onToggleFavorite),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = if (device.favorite) Icons.Outlined.Star else Icons.Outlined.StarOutline,
                contentDescription = stringResource(R.string.accessibility_toggle_favorite),
                tint = if (device.favorite) p.warning else p.textMuted,
                modifier = Modifier.size(19.dp),
            )
        }
        Spacer(Modifier.size(2.dp))
        MinimalStatusPill(
            text = if (device.online) stringResource(R.string.device_online) else stringResource(R.string.device_offline),
            dotColor = if (device.online) p.success else p.textMuted,
            background = if (device.online) p.successSoft else p.surfaceAlt,
            foreground = if (device.online) p.success else p.textMuted,
        )
    }
}

@Composable
fun MinimalBottomBar(
    selected: MinimalTab,
    loggedIn: Boolean,
    onSelect: (MinimalTab) -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    val items = listOf(
        BottomBarItem(
            id = MinimalTab.DEVICES.name,
            label = stringResource(R.string.home_greeting),
            icon = Icons.Outlined.Devices,
        ),
        BottomBarItem(
            id = MinimalTab.ASSIST.name,
            label = stringResource(R.string.minimal_tab_assist),
            icon = Icons.Outlined.QrCodeScanner,
        ),
        BottomBarItem(
            id = MinimalTab.ME.name,
            label = stringResource(R.string.minimal_tab_me),
            icon = Icons.Outlined.Person,
        ),
    )
    DesignBottomBar(
        items = items,
        selectedId = selected.name,
        onSelect = { id -> onSelect(MinimalTab.valueOf(id)) },
        theme = theme,
        modifier = Modifier
            .fillMaxWidth()
            .background(p.surface)
            .windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom)),
        showDivider = true,
        containerColor = p.surface,
        dividerColor = p.border,
        selectedColor = p.accent,
        inactiveColor = p.textMuted,
        iconSize = 21.dp,
        labelStyle = TextStyleRole(12.sp, FontWeight.Medium),
        selectedLabelWeight = FontWeight.SemiBold,
        unselectedLabelWeight = FontWeight.Medium,
        itemMinHeight = 52.dp,
        itemPaddingVertical = 6.dp,
        horizontalPadding = 8.dp,
        verticalPadding = 4.dp,
        showThumb = false,
    )
}
