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
import androidx.compose.ui.Modifier
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette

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
