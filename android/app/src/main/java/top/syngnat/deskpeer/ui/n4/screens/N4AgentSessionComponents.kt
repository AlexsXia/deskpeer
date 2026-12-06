package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Psychology
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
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
import top.syngnat.deskpeer.core.session.AgentChatMessage
import top.syngnat.deskpeer.core.session.AgentContentBlock
import top.syngnat.deskpeer.core.session.AgentMessageRole
import top.syngnat.deskpeer.core.session.parseAgentMarkdownBlocks
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
internal fun N4AgentMessageItem(
    message: AgentChatMessage,
    agentLabel: String,
    onCopyText: (String) -> Unit,
) {
    if (message.role == AgentMessageRole.USER) {
        N4AgentUserBubble(message.text)
    } else {
        N4AgentAssistantCard(message = message, agentLabel = agentLabel, onCopyText = onCopyText)
    }
}

@Composable
private fun N4AgentUserBubble(text: String) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(
        topStart = N4TokensGen.RadiusLg,
        topEnd = N4TokensGen.RadiusXs,
        bottomStart = N4TokensGen.RadiusLg,
        bottomEnd = N4TokensGen.RadiusLg,
    )
    Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterEnd) {
        Column(
            modifier = Modifier
                .widthIn(max = 320.dp)
                .clip(shape)
                .background(n4.stageAccent.copy(alpha = 0.16f), shape)
                .border(1.dp, n4.stageAccent.copy(alpha = 0.45f), shape)
                .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                text = stringResource(R.string.agent_role_user),
                color = n4.stageAccent,
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
            )
            SelectionContainer {
                Text(
                    text = text,
                    color = n4.stageText,
                    fontSize = N4TokensGen.TextBase,
                    lineHeight = 20.sp,
                )
            }
        }
    }
}

@Composable
private fun N4AgentAssistantCard(
    message: AgentChatMessage,
    agentLabel: String,
    onCopyText: (String) -> Unit,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusLg)
    val blocks = remember(message.text) { parseAgentMarkdownBlocks(message.text) }
    val resolvedAgentLabel = message.agentName.ifBlank { message.agentId.ifBlank { agentLabel } }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(n4.stageSurface, shape)
            .border(1.dp, n4.stageBorder, shape)
            .padding(N4TokensGen.SpaceS3),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Box(Modifier.size(7.dp).clip(CircleShape).background(if (message.streaming) n4.stageAccent else n4.stageMuted))
                Text(
                    text = resolvedAgentLabel,
                    color = n4.stageText,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (message.model.isNotBlank()) {
                    Text(
                        text = message.model,
                        color = n4.stageMuted,
                        fontSize = N4TokensGen.TextXs,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                }
            }
            if (message.streaming) {
                Row(
                    modifier = Modifier.widthIn(max = 156.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                ) {
                    CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.6.dp, color = n4.stageAccent)
                    Text(
                        text = message.statusText.ifBlank { stringResource(R.string.agent_streaming_label) },
                        color = n4.stageAccent,
                        fontSize = N4TokensGen.TextXs,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            } else if (message.text.isNotBlank()) {
                N4AgentCopyButton(onClick = { onCopyText(message.text) })
            }
        }

        if (message.thinking.isNotBlank()) {
            N4AgentThinkingSection(thinking = message.thinking)
        }

        if (message.tools.isNotEmpty()) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                message.tools.forEach { tool ->
                    N4AgentToolCallCard(tool = tool, onCopyText = onCopyText)
                }
            }
        }

        if (blocks.isNotEmpty()) {
            Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
                blocks.forEach { block ->
                    when (block) {
                        is AgentContentBlock.Prose -> SelectionContainer {
                            Text(
                                text = block.text,
                                color = n4.stageText,
                                fontSize = N4TokensGen.TextBase,
                                lineHeight = 21.sp,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        is AgentContentBlock.Code -> N4AgentCodeBlockView(
                            language = block.language,
                            code = block.code,
                            onCopy = { onCopyText(block.code) },
                        )
                    }
                }
            }
        }

        message.error?.takeIf { it.isNotBlank() }?.let { err ->
            val errShape = RoundedCornerShape(N4TokensGen.RadiusSm)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(errShape)
                    .background(n4.stageDanger.copy(alpha = 0.16f), errShape)
                    .border(1.dp, n4.stageDanger.copy(alpha = 0.45f), errShape)
                    .padding(horizontal = N4TokensGen.SpaceS2, vertical = 6.dp),
            ) {
                Text(text = err, color = n4.stageDanger, fontSize = N4TokensGen.TextXs)
            }
        }

        val hasMeta = !message.streaming && (message.durationMs > 0L || message.inputTokens > 0 || message.outputTokens > 0)
        if (hasMeta) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (message.durationMs > 0L) {
                    val durationText = if (message.durationMs >= 1000L) {
                        stringResource(R.string.agent_meta_duration_s, message.durationMs / 1000.0)
                    } else {
                        stringResource(R.string.agent_meta_duration_ms, message.durationMs)
                    }
                    Text(durationText, color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontFamily = FontFamily.Monospace)
                }
                if (message.inputTokens > 0 || message.outputTokens > 0) {
                    Text(
                        text = stringResource(R.string.agent_meta_tokens, message.inputTokens, message.outputTokens),
                        color = n4.stageMuted,
                        fontSize = N4TokensGen.TextXs,
                        fontFamily = FontFamily.Monospace,
                    )
                }
            }
        }
    }
}

@Composable
private fun N4AgentThinkingSection(thinking: String) {
    val n4 = LocalN4Palette.current
    var expanded by remember { mutableStateOf(false) }
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(n4.stageRaised, shape)
            .border(1.dp, n4.stageBorder, shape)
            .clickable { expanded = !expanded }
            .padding(horizontal = N4TokensGen.SpaceS2, vertical = 6.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Icon(Icons.Outlined.Psychology, contentDescription = null, tint = n4.stageMuted, modifier = Modifier.size(15.dp))
                Text(stringResource(R.string.agent_thinking_label), color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.Medium)
            }
            Icon(
                imageVector = if (expanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                contentDescription = null,
                tint = n4.stageMuted,
                modifier = Modifier.size(16.dp),
            )
        }
        AnimatedVisibility(visible = expanded) {
            SelectionContainer {
                Text(
                    text = thinking.trim(),
                    color = n4.stageMuted,
                    fontSize = N4TokensGen.TextXs,
                    lineHeight = 17.sp,
                    modifier = Modifier.padding(top = 6.dp),
                )
            }
        }
    }
}

@Composable
private fun N4AgentCodeBlockView(
    language: String,
    code: String,
    onCopy: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(n4.stageBg, shape)
            .border(1.dp, n4.stageBorder, shape),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(n4.stageRaised)
                .padding(horizontal = N4TokensGen.SpaceS2, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = language.ifBlank { stringResource(R.string.agent_code_block) },
                color = n4.stageMuted,
                fontSize = N4TokensGen.TextXs,
                fontFamily = FontFamily.Monospace,
            )
            N4AgentCopyButton(onClick = onCopy)
        }
        SelectionContainer {
            Text(
                text = code,
                color = n4.stageText,
                fontSize = N4TokensGen.TextXs,
                fontFamily = FontFamily.Monospace,
                lineHeight = 17.sp,
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState())
                    .padding(N4TokensGen.SpaceS2),
            )
        }
    }
}

@Composable
internal fun N4AgentCopyButton(onClick: () -> Unit) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusXs)
    Row(
        modifier = Modifier
            .clip(shape)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 6.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(Icons.Outlined.ContentCopy, contentDescription = null, tint = n4.stageMuted, modifier = Modifier.size(13.dp))
        Text(stringResource(R.string.agent_copy), color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
    }
}
