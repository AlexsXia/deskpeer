package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.AgentSessionState
import top.syngnat.deskpeer.core.session.parentDirWithinRoots
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
internal fun N4WorkspaceBrowserTab(
    state: AgentSessionState,
    onListDirs: (String) -> Unit,
    onUseFolder: (String) -> Unit,
) {
    val n4 = LocalN4Palette.current
    if (state.allowedRoots.isEmpty()) {
        Text(
            text = stringResource(R.string.agent_workspace_no_roots),
            color = n4.textSecondary,
            fontSize = N4TokensGen.TextSm,
            modifier = Modifier.padding(vertical = N4TokensGen.SpaceS4),
        )
        return
    }
    val currentDir = state.browsingDir.ifBlank { state.selectedCwd.ifBlank { state.allowedRoots.first() } }
    val parentDir = parentDirWithinRoots(currentDir, state.allowedRoots)

    Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
        Text(
            text = stringResource(R.string.agent_workspace_roots),
            color = n4.textMuted,
            fontSize = N4TokensGen.TextXs,
            fontWeight = FontWeight.SemiBold,
        )
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            state.allowedRoots.forEach { root ->
                val active = currentDir == root
                val chipShape = RoundedCornerShape(N4TokensGen.RadiusPill)
                Text(
                    text = shortPathLabel(root),
                    color = if (active) n4.textOnPrimary else n4.textPrimary,
                    fontSize = N4TokensGen.TextXs,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    modifier = Modifier
                        .clip(chipShape)
                        .background(if (active) n4.primaryStart else n4.grooveStart, chipShape)
                        .border(1.dp, if (active) n4.primaryStart else n4.divider, chipShape)
                        .clickable { onListDirs(root) }
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                )
            }
        }

        val pathShape = RoundedCornerShape(N4TokensGen.RadiusSm)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(pathShape)
                .background(n4.grooveStart, pathShape)
                .border(1.dp, n4.divider, pathShape)
                .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (parentDir != null) {
                Icon(
                    imageVector = Icons.Outlined.ArrowUpward,
                    contentDescription = stringResource(R.string.agent_workspace_parent),
                    tint = n4.focusRing,
                    modifier = Modifier
                        .size(22.dp)
                        .clickable { onListDirs(parentDir) },
                )
            }
            Text(
                text = currentDir,
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextXs,
                fontFamily = FontFamily.Monospace,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }

        if (state.dirsLoading) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = N4TokensGen.SpaceS3),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = n4.focusRing)
                Text(stringResource(R.string.agent_workspace_loading), color = n4.textMuted, fontSize = N4TokensGen.TextXs)
            }
        } else if (state.dirs.isEmpty()) {
            Text(
                text = stringResource(R.string.agent_workspace_empty_dirs),
                color = n4.textMuted,
                fontSize = N4TokensGen.TextSm,
                modifier = Modifier.padding(vertical = N4TokensGen.SpaceS2),
            )
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxWidth().heightIn(max = 220.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                items(state.dirs, key = { it.path }) { entry ->
                    val rowShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(rowShape)
                            .background(n4.raisedStart, rowShape)
                            .border(1.dp, n4.divider, rowShape)
                            .clickable { onListDirs(entry.path) }
                            .padding(horizontal = N4TokensGen.SpaceS3, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(Icons.Outlined.Folder, contentDescription = null, tint = n4.warning, modifier = Modifier.size(18.dp))
                        Text(
                            text = entry.name,
                            color = n4.textPrimary,
                            fontSize = N4TokensGen.TextSm,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        if (entry.hasChildren) {
                            Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, contentDescription = null, tint = n4.textMuted, modifier = Modifier.size(18.dp))
                        }
                    }
                }
            }
        }

        N4PrimaryButton(
            text = stringResource(R.string.agent_workspace_use_this),
            onClick = { onUseFolder(currentDir) },
        )
    }
}

internal fun shortPathLabel(path: String): String {
    val clean = path.trim().trimEnd('/', '\\')
    if (clean.isEmpty()) return ""
    val sep = maxOf(clean.lastIndexOf('/'), clean.lastIndexOf('\\'))
    return if (sep >= 0 && sep + 1 < clean.length) clean.substring(sep + 1) else clean
}
