package top.syngnat.deskpeer.ui.n4.screens

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.update.UpdateErrorGuide
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
internal fun N4UpdateErrorPanel(
    guide: UpdateErrorGuide,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val cardShape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val grooveShape = RoundedCornerShape(N4TokensGen.RadiusSm)

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(cardShape)
                .background(n4.dangerSoft, cardShape)
                .border(1.dp, n4.danger.copy(alpha = 0.28f), cardShape)
                .padding(N4TokensGen.SpaceS3),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS1),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
            ) {
                Icon(
                    imageVector = Icons.Outlined.ErrorOutline,
                    contentDescription = null,
                    tint = n4.danger,
                    modifier = Modifier.size(16.dp),
                )
                Text(
                    text = stringResource(guide.titleRes),
                    color = n4.danger,
                    fontSize = N4TokensGen.TextSm,
                    fontWeight = FontWeight.SemiBold,
                )
            }
            Text(
                text = stringResource(guide.summaryRes),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextXs,
            )
        }

        if (guide.stepResIds.isNotEmpty()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(grooveShape)
                    .background(n4.grooveStart, grooveShape)
                    .border(1.dp, n4.divider, grooveShape)
                    .padding(N4TokensGen.SpaceS3),
                verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS1),
            ) {
                Text(
                    text = stringResource(R.string.update_error_steps_title),
                    color = n4.textSecondary,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.SemiBold,
                )
                guide.stepResIds.forEachIndexed { idx, stepRes ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            text = "${idx + 1}.",
                            color = n4.focusRing,
                            fontSize = N4TokensGen.TextXs,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = stringResource(stepRes),
                            color = n4.textPrimary,
                            fontSize = N4TokensGen.TextXs,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
        }

        if (guide.technicalDetail.isNotBlank()) {
            N4UpdateTechnicalDetailGroove(detail = guide.technicalDetail)
        }
    }
}

@Composable
private fun N4UpdateTechnicalDetailGroove(detail: String) {
    val n4 = LocalN4Palette.current
    val context = LocalContext.current
    val grooveShape = RoundedCornerShape(N4TokensGen.RadiusSm)
    var copied by remember(detail) { mutableStateOf(false) }

    LaunchedEffect(copied) {
        if (copied) {
            delay(1800)
            copied = false
        }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(grooveShape)
            .background(n4.grooveStart, grooveShape)
            .border(1.dp, n4.divider, grooveShape)
            .padding(N4TokensGen.SpaceS3),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS1),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = stringResource(R.string.update_error_detail_title),
                color = n4.textMuted,
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
            )
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(N4TokensGen.RadiusXs))
                    .clickable(role = Role.Button) {
                        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                        cm?.setPrimaryClip(ClipData.newPlainText("deskpeer-update-error", detail))
                        copied = true
                    }
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Icon(
                    imageVector = if (copied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                    contentDescription = null,
                    tint = if (copied) n4.success else n4.textMuted,
                    modifier = Modifier.size(13.dp),
                )
                Text(
                    text = stringResource(if (copied) R.string.update_error_copied else R.string.update_error_copy_detail),
                    color = if (copied) n4.success else n4.textMuted,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.Medium,
                )
            }
        }
        Text(
            text = detail,
            color = n4.textMuted,
            fontSize = N4TokensGen.TextXs,
            fontFamily = FontFamily.Monospace,
            maxLines = 4,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
