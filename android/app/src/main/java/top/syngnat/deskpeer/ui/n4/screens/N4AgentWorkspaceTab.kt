package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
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
import androidx.compose.material.icons.outlined.AddCircleOutline
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.FolderSpecial
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.AgentDiscoveredWorkspace
import top.syngnat.deskpeer.core.session.AgentSessionState
import top.syngnat.deskpeer.core.session.parentDirWithinRoots
import top.syngnat.deskpeer.core.session.pathsEqual
import top.syngnat.deskpeer.core.session.shortPathLabel
import top.syngnat.deskpeer.ui.n4.kit.N4PrimaryButton
import top.syngnat.deskpeer.ui.n4.kit.N4StatusPill
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
internal fun N4WorkspaceBrowserTab(
    state: AgentSessionState,
    onListDirs: (String) -> Unit,
    onUseFolder: (String) -> Unit,
    onAddRoot: (String) -> Unit,
) {
    val n4 = LocalN4Palette.current
    val visibleDiscovered = state.discoveredWorkspaces.filter { it.allowed || state.canManageRoots }
    val hasRoots = state.allowedRoots.isNotEmpty()
    val currentDir = if (hasRoots) {
        state.browsingDir.ifBlank { state.selectedCwd.ifBlank { state.allowedRoots.first() } }
    } else {
        ""
    }
    val parentDir = if (currentDir.isNotBlank()) parentDirWithinRoots(currentDir, state.allowedRoots) else null

    Column(verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
        LazyColumn(
            modifier = Modifier.fillMaxWidth().heightIn(max = 320.dp),
            verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
        ) {
            if (visibleDiscovered.isNotEmpty()) {
                item(key = "__discovered_heading__") {
                    Text(
                        text = stringResource(R.string.agent_workspace_discovered),
                        color = n4.textMuted,
                        fontSize = N4TokensGen.TextXs,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
                items(visibleDiscovered, key = { "ws:${it.path}" }) { ws ->
                    N4DiscoveredWorkspaceRow(
                        workspace = ws,
                        selected = pathsEqual(ws.path, state.selectedCwd),
                        canManageRoots = state.canManageRoots,
                        authorizing = state.addingRootPath != null && pathsEqual(state.addingRootPath, ws.path),
                        anyAuthorizing = state.addingRootPath != null,
                        onSelect = { onUseFolder(ws.path) },
                        onAuthorize = { onAddRoot(ws.path) },
                    )
                }
            }

            if (!hasRoots) {
                item(key = "__no_roots_notice__") {
                    Text(
                        text = stringResource(R.string.agent_workspace_no_roots),
                        color = n4.textSecondary,
                        fontSize = N4TokensGen.TextSm,
                        modifier = Modifier.padding(vertical = N4TokensGen.SpaceS2),
                    )
                }
            } else {
                item(key = "__roots_header__") {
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
                                val active = pathsEqual(currentDir, root)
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
                                        .clickable(role = Role.Button) { onListDirs(root) }
                                        .padding(horizontal = 10.dp, vertical = 6.dp),
                                )
                            }
                        }

                        val pathShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                        val parentDesc = stringResource(R.string.agent_workspace_parent)
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(pathShape)
                                .background(n4.grooveStart, pathShape)
                                .border(1.dp, n4.divider, pathShape)
                                .padding(
                                    start = if (parentDir != null) 2.dp else N4TokensGen.SpaceS3,
                                    end = N4TokensGen.SpaceS3,
                                    top = 2.dp,
                                    bottom = 2.dp,
                                ),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            if (parentDir != null) {
                                Box(
                                    modifier = Modifier
                                        .size(48.dp)
                                        .clip(pathShape)
                                        .clickable(role = Role.Button) { onListDirs(parentDir) }
                                        .semantics { contentDescription = parentDesc },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.ArrowUpward,
                                        contentDescription = null,
                                        tint = n4.focusRing,
                                        modifier = Modifier.size(20.dp),
                                    )
                                }
                            }
                            Text(
                                text = currentDir,
                                color = n4.textPrimary,
                                fontSize = N4TokensGen.TextXs,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier
                                    .weight(1f)
                                    .padding(vertical = N4TokensGen.SpaceS2),
                            )
                        }
                    }
                }

                when {
                    state.dirsLoading -> {
                        item(key = "__dirs_loading__") {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(vertical = N4TokensGen.SpaceS2),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = n4.focusRing)
                                Text(stringResource(R.string.agent_workspace_loading), color = n4.textMuted, fontSize = N4TokensGen.TextXs)
                            }
                        }
                    }
                    state.dirs.isEmpty() -> {
                        item(key = "__dirs_empty__") {
                            Text(
                                text = stringResource(R.string.agent_workspace_empty_dirs),
                                color = n4.textMuted,
                                fontSize = N4TokensGen.TextSm,
                                modifier = Modifier.padding(vertical = N4TokensGen.SpaceS1),
                            )
                        }
                    }
                    else -> {
                        items(state.dirs, key = { "dir:${it.path}" }) { entry ->
                            val rowShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                            val selectShape = RoundedCornerShape(N4TokensGen.RadiusXs)
                            val isSelected = pathsEqual(entry.path, state.selectedCwd)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(rowShape)
                                    .background(if (isSelected) n4.grooveStart else n4.raisedStart, rowShape)
                                    .border(1.dp, if (isSelected) n4.focusRing else n4.divider, rowShape)
                                    .clickable(role = Role.Button) {
                                        if (entry.hasChildren) onListDirs(entry.path) else onUseFolder(entry.path)
                                    }
                                    .padding(horizontal = N4TokensGen.SpaceS3, vertical = 8.dp),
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
                                    Text(
                                        text = stringResource(R.string.agent_workspace_select),
                                        color = n4.focusRing,
                                        fontSize = N4TokensGen.TextXs,
                                        fontWeight = FontWeight.SemiBold,
                                        modifier = Modifier
                                            .clip(selectShape)
                                            .background(n4.grooveStart, selectShape)
                                            .clickable(role = Role.Button) { onUseFolder(entry.path) }
                                            .padding(horizontal = 8.dp, vertical = 4.dp),
                                    )
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                        contentDescription = null,
                                        tint = n4.textMuted,
                                        modifier = Modifier.size(18.dp),
                                    )
                                } else {
                                    Text(
                                        text = stringResource(R.string.agent_workspace_select),
                                        color = n4.focusRing,
                                        fontSize = N4TokensGen.TextXs,
                                        fontWeight = FontWeight.SemiBold,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        if (currentDir.isNotBlank()) {
            N4PrimaryButton(
                text = stringResource(R.string.agent_workspace_use_this),
                onClick = { onUseFolder(currentDir) },
            )
        }
    }
}

@Composable
private fun N4DiscoveredWorkspaceRow(
    workspace: AgentDiscoveredWorkspace,
    selected: Boolean,
    canManageRoots: Boolean,
    authorizing: Boolean,
    anyAuthorizing: Boolean,
    onSelect: () -> Unit,
    onAuthorize: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val rowShape = RoundedCornerShape(N4TokensGen.RadiusMd)
    val btnShape = RoundedCornerShape(N4TokensGen.RadiusSm)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(rowShape)
            .background(if (selected) n4.grooveStart else n4.raisedStart, rowShape)
            .border(1.dp, if (selected) n4.focusRing else n4.divider, rowShape)
            .clickable(enabled = workspace.allowed, role = Role.Button, onClick = onSelect)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = Icons.Outlined.FolderSpecial,
            contentDescription = null,
            tint = if (workspace.allowed) n4.focusRing else n4.warning,
            modifier = Modifier.size(18.dp),
        )
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = shortPathLabel(workspace.path),
                color = n4.textPrimary,
                fontSize = N4TokensGen.TextSm,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = workspace.path,
                color = n4.textMuted,
                fontSize = N4TokensGen.TextXs,
                fontFamily = FontFamily.Monospace,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (workspace.agentIds.isNotEmpty() || workspace.sessionCount > 0) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (workspace.agentIds.isNotEmpty()) {
                        N4StatusPill(workspace.agentIds.joinToString(", "), n4.textSecondary, n4.grooveStart)
                    }
                    if (workspace.sessionCount > 0) {
                        N4StatusPill(
                            stringResource(R.string.agent_workspace_sessions_count, workspace.sessionCount),
                            n4.textSecondary,
                            n4.grooveStart,
                        )
                    }
                }
            }
        }
        when {
            workspace.allowed && selected -> {
                Icon(Icons.Outlined.Check, contentDescription = null, tint = n4.focusRing, modifier = Modifier.size(18.dp))
            }
            workspace.allowed -> {
                Text(
                    text = stringResource(R.string.agent_workspace_select),
                    color = n4.focusRing,
                    fontSize = N4TokensGen.TextXs,
                    fontWeight = FontWeight.SemiBold,
                )
            }
            canManageRoots -> {
                Row(
                    modifier = Modifier
                        .defaultMinSize(minHeight = 36.dp)
                        .clip(btnShape)
                        .background(n4.primaryStart, btnShape)
                        .clickable(enabled = !anyAuthorizing, role = Role.Button, onClick = onAuthorize)
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    if (authorizing) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.8.dp, color = n4.textOnPrimary)
                    } else {
                        Icon(Icons.Outlined.AddCircleOutline, contentDescription = null, tint = n4.textOnPrimary, modifier = Modifier.size(14.dp))
                    }
                    Text(
                        text = stringResource(
                            if (authorizing) R.string.agent_workspace_authorizing else R.string.agent_workspace_authorize_use,
                        ),
                        color = n4.textOnPrimary,
                        fontSize = N4TokensGen.TextXs,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
        }
    }
}
