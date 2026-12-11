package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.components.StatusPill as DesignStatusPill
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4Background(
    modifier: Modifier = Modifier,
    applyBottomInsets: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    val n4 = LocalN4Palette.current
    val base = Modifier
        .fillMaxSize()
        .windowInsetsPadding(WindowInsets.statusBars.only(WindowInsetsSides.Top))
    val colMod = if (applyBottomInsets) {
        base.windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
    } else {
        base
    }
    Box(modifier.fillMaxSize().background(n4.canvasBg)) {
        Column(modifier = colMod, content = content)
    }
}

@Composable
fun N4StatusPill(
    text: String,
    fg: Color,
    bg: Color,
    modifier: Modifier = Modifier,
    dotColor: Color? = null,
) {
    val n4 = LocalN4Palette.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignStatusPill(
        text = text,
        theme = theme,
        modifier = modifier,
        dot = dotColor != null,
        backgroundColor = bg,
        borderColor = fg.copy(alpha = 0.22f),
        foregroundColor = fg,
        dotColor = dotColor,
        horizontalPadding = N4TokensGen.SpaceS3,
        dotSpacing = 6.dp,
        dotSize = 7.dp,
        labelWeight = FontWeight.SemiBold,
    )
}
