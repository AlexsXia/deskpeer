package top.syngnat.deskpeer.ui.design.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.ThemeStyle
import top.syngnat.deskpeer.ui.design.ToneRole

@Composable
fun StatusPill(
    text: String,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    tone: ToneRole = ToneRole.Neutral,
    dot: Boolean = true,
) {
    val palette = theme.tone(tone)
    val shape = RoundedCornerShape(theme.radii.pill)
    Row(
        modifier = modifier
            .clip(shape)
            .background(palette.bg)
            .border(1.dp, palette.border, shape)
            .padding(horizontal = theme.spacing.sm, vertical = 5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(theme.spacing.xs),
    ) {
        if (dot) {
            Box(
                modifier = Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(palette.dot),
            )
        }
        Text(
            text = text,
            color = palette.fg,
            fontSize = theme.text.caption.size,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
