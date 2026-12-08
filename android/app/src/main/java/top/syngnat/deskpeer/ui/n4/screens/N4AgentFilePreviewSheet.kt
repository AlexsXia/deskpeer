package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.AgentFilePreview
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun N4AgentFilePreviewSheet(
    preview: AgentFilePreview?,
    loading: Boolean,
    onCopy: (String) -> Unit,
    onLoadNextLines: (String, Int) -> Unit,
    onDismiss: () -> Unit,
) {
    val n4 = LocalN4Palette.current

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = n4.heroStart,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS2),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = preview?.path?.ifBlank { stringResource(R.string.agent_file_preview_title) }
                            ?: stringResource(R.string.agent_file_preview_title),
                        color = n4.textPrimary,
                        fontSize = N4TokensGen.TextBase,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.Bold,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (preview != null && preview.totalLines > 0) {
                        Text(
                            text = stringResource(
                                R.string.agent_file_preview_lines,
                                preview.startLine.coerceAtLeast(1),
                                preview.endLine.coerceAtLeast(preview.startLine),
                                preview.totalLines,
                            ),
                            color = n4.textMuted,
                            fontSize = N4TokensGen.TextXs,
                            fontFamily = FontFamily.Monospace,
                        )
                    }
                }
                if (preview != null && preview.content.isNotBlank()) {
                    N4AgentCopyButton(onClick = { onCopy(preview.content) })
                }
            }

            when {
                loading && preview == null -> {
                    Box(modifier = Modifier.fillMaxWidth().padding(N4TokensGen.SpaceS5), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(modifier = Modifier.size(24.dp), strokeWidth = 2.dp, color = n4.focusRing)
                    }
                }
                preview == null -> Unit
                preview.binary -> {
                    Text(
                        text = stringResource(R.string.agent_file_preview_binary, formatCompactFileSize(preview.size)),
                        color = n4.textMuted,
                        fontSize = N4TokensGen.TextSm,
                        modifier = Modifier.padding(bottom = N4TokensGen.SpaceS4),
                    )
                }
                else -> {
                    val lines = preview.content.replace("\r\n", "\n").split('\n')
                    val startNo = preview.startLine.coerceAtLeast(1)
                    val boxShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                    SelectionContainer {
                        LazyColumn(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(max = 440.dp)
                                .clip(boxShape)
                                .background(n4.stageBg, boxShape)
                                .border(1.dp, n4.stageBorder, boxShape)
                                .horizontalScroll(rememberScrollState())
                                .padding(vertical = 8.dp),
                        ) {
                            itemsIndexed(lines) { idx, lineText ->
                                val lineNum = startNo + idx
                                Row(
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 1.dp),
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                ) {
                                    Text(
                                        text = lineNum.toString().padStart(4, ' '),
                                        color = n4.stageMuted,
                                        fontSize = N4TokensGen.TextXs,
                                        fontFamily = FontFamily.Monospace,
                                    )
                                    Text(
                                        text = lineText,
                                        color = n4.stageText,
                                        fontSize = N4TokensGen.TextXs,
                                        fontFamily = FontFamily.Monospace,
                                        lineHeight = 17.sp,
                                    )
                                }
                            }
                        }
                    }
                    if (preview.truncated && preview.endLine < preview.totalLines) {
                        val nextStart = preview.endLine + 1
                        val btnShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                        Text(
                            text = stringResource(R.string.agent_file_preview_load_more),
                            color = n4.stageAccent,
                            fontSize = N4TokensGen.TextXs,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(btnShape)
                                .background(n4.stageRaised, btnShape)
                                .border(1.dp, n4.stageBorder, btnShape)
                                .clickable(role = Role.Button) { onLoadNextLines(preview.path, nextStart) }
                                .padding(horizontal = 10.dp, vertical = 6.dp),
                        )
                    }
                }
            }
        }
    }
}
