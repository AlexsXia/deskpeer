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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.ThemeStyle
import top.syngnat.deskpeer.ui.design.ToneRole

/**
 * Semantic status pill. The optional color/padding overrides exist so legacy
 * pill wrappers can keep their pre-token palettes while sharing layout.
 */
@Composable
fun StatusPill(
    text: String,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    tone: ToneRole = ToneRole.Neutral,
    dot: Boolean = true,
    backgroundColor: Color? = null,
    borderColor: Color? = null,
    foregroundColor: Color? = null,
    dotColor: Color? = null,
    horizontalPadding: Dp? = null,
    dotSpacing: Dp? = null,
    dotSize: Dp = 6.dp,
    labelWeight: FontWeight = FontWeight.SemiBold,
    labelLineHeight: TextUnit = TextUnit.Unspecified,
    labelSoftWrap: Boolean = true,
) {
    val palette = theme.tone(tone)
    val shape = RoundedCornerShape(theme.radii.pill)
    Row(
        modifier = modifier
            .clip(shape)
            .background(backgroundColor ?: palette.bg)
            .border(1.dp, borderColor ?: palette.border, shape)
            .padding(horizontal = horizontalPadding ?: theme.spacing.sm, vertical = 5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(dotSpacing ?: theme.spacing.xs),
    ) {
        if (dot) {
            Box(
                modifier = Modifier
                    .size(dotSize)
                    .clip(CircleShape)
                    .background(dotColor ?: palette.dot),
            )
        }
        Text(
            text = text,
            color = foregroundColor ?: palette.fg,
            fontSize = theme.text.caption.size,
            fontWeight = labelWeight,
            lineHeight = labelLineHeight,
            maxLines = 1,
            softWrap = labelSoftWrap,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
