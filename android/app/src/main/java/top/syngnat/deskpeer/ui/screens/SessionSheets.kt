package top.syngnat.deskpeer.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Keyboard
import androidx.compose.material.icons.outlined.Monitor
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.MonitorInfo
import top.syngnat.deskpeer.core.session.InputMappings
import top.syngnat.deskpeer.core.session.ResolutionPreset
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.core.session.SessionQuality
import top.syngnat.deskpeer.ui.components.DeskPeerTextField
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.theme.Border
import top.syngnat.deskpeer.ui.theme.ElectricCyan
import top.syngnat.deskpeer.ui.theme.IceBlue
import top.syngnat.deskpeer.ui.theme.Surface1
import top.syngnat.deskpeer.ui.theme.Surface2
import top.syngnat.deskpeer.ui.theme.Surface3
import top.syngnat.deskpeer.ui.theme.TextMuted
import top.syngnat.deskpeer.ui.theme.TextPrimary
import top.syngnat.deskpeer.ui.theme.TextSecondary

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun KeyboardSheet(
    engine: SessionEngine,
    onDismiss: () -> Unit,
) {
    var text by remember { mutableStateOf("") }
    var activeModifiers by remember { mutableStateOf(setOf<String>()) }
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Surface1,
        contentColor = TextPrimary,
        dragHandle = { SheetHandle() },
    ) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
            SheetTitle(Icons.Outlined.Keyboard, stringResource(R.string.keyboard_title))
            Spacer(Modifier.height(16.dp))
            DeskPeerTextField(
                value = text,
                onValueChange = { text = it },
                label = stringResource(R.string.keyboard_label),
                minLines = 3,
                maxLines = 5,
            )
            Spacer(Modifier.height(10.dp))
            PrimaryActionButton(
                text = stringResource(R.string.keyboard_send),
                onClick = {
                    engine.sendText(text)
                    text = ""
                },
                enabled = text.isNotBlank(),
            )
            Spacer(Modifier.height(10.dp))
            Text(stringResource(R.string.keyboard_hint), color = TextMuted, style = MaterialTheme.typography.bodyMedium)
            Spacer(Modifier.height(20.dp))

            SectionLabel(stringResource(R.string.keyboard_modifiers))
            Spacer(Modifier.height(8.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                InputMappings.modifiers.forEach { (label, name) ->
                    val selected = name in activeModifiers
                    SheetChip(label, selected) {
                        activeModifiers = if (selected) activeModifiers - name else activeModifiers + name
                    }
                }
            }

            Spacer(Modifier.height(20.dp))
            SectionLabel(stringResource(R.string.keyboard_shortcuts))
            Spacer(Modifier.height(8.dp))
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                InputMappings.shortcuts.forEach { shortcut ->
                    SheetChip(shortcut.label, false) {
                        engine.sendShortcut(shortcut.modifiers, shortcut.key)
                    }
                }
            }

            Spacer(Modifier.height(20.dp))
            SectionLabel(stringResource(R.string.keyboard_special))
            Spacer(Modifier.height(8.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                InputMappings.specialKeys.forEach { (label, key) ->
                    SheetChip(label, false) {
                        if (activeModifiers.isEmpty()) engine.sendSpecialKey(key)
                        else engine.sendShortcut(activeModifiers.toList(), key)
                    }
                }
            }
            Spacer(Modifier.height(32.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MonitorSheet(
    monitors: List<MonitorInfo>,
    selectedMonitor: Int?,
    onSelected: (Int) -> Unit,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Surface1,
        contentColor = TextPrimary,
        dragHandle = { SheetHandle() },
    ) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
            SheetTitle(Icons.Outlined.Monitor, stringResource(R.string.monitors_title))
            Spacer(Modifier.height(16.dp))
            monitors.forEach { monitor ->
                val selected = monitor.id == selectedMonitor
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 10.dp)
                        .clip(RoundedCornerShape(18.dp))
                        .background(if (selected) ElectricCyan.copy(alpha = 0.10f) else Surface2.copy(alpha = 0.70f))
                        .border(1.dp, if (selected) ElectricCyan.copy(alpha = 0.42f) else Border, RoundedCornerShape(18.dp))
                        .clickable { onSelected(monitor.id) }
                        .padding(15.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(
                        Modifier.size(38.dp).clip(RoundedCornerShape(12.dp)).background(Surface3),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text("${monitor.id + 1}", color = IceBlue, fontWeight = FontWeight.Bold)
                    }
                    Spacer(Modifier.size(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(monitor.name.ifBlank { stringResource(R.string.monitor_display_name, monitor.id + 1) }, color = TextPrimary, style = MaterialTheme.typography.titleMedium)
                        Spacer(Modifier.height(3.dp))
                        Text(
                            "${monitor.width}×${monitor.height}" + if (monitor.refreshRate > 0) " · ${monitor.refreshRate} Hz" else "",
                            color = TextMuted,
                            style = MaterialTheme.typography.labelMedium,
                        )
                        if (monitor.primary) {
                            Spacer(Modifier.height(4.dp))
                            Text(stringResource(R.string.monitor_primary), color = ElectricCyan, style = MaterialTheme.typography.labelMedium)
                        }
                    }
                    if (selected) {
                        Icon(Icons.Outlined.Check, contentDescription = stringResource(R.string.monitor_selected), tint = ElectricCyan)
                    }
                }
            }
            Spacer(Modifier.height(26.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun QualitySheet(
    quality: SessionQuality,
    onFps: (Int) -> Unit,
    onResolution: (ResolutionPreset) -> Unit,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Surface1,
        contentColor = TextPrimary,
        dragHandle = { SheetHandle() },
    ) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
            SheetTitle(Icons.Outlined.Tune, stringResource(R.string.quality_title))
            Spacer(Modifier.height(16.dp))
            SectionLabel(stringResource(R.string.quality_fps))
            Spacer(Modifier.height(8.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                SheetChip(stringResource(R.string.quality_30), quality.fps == 30) { onFps(30) }
                SheetChip(stringResource(R.string.quality_60), quality.fps == 60) { onFps(60) }
            }
            Spacer(Modifier.height(18.dp))
            SectionLabel(stringResource(R.string.quality_resolution))
            Spacer(Modifier.height(8.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                SheetChip(stringResource(R.string.quality_720), quality.resolution == ResolutionPreset.P720) {
                    onResolution(ResolutionPreset.P720)
                }
                SheetChip(stringResource(R.string.quality_1080), quality.resolution == ResolutionPreset.P1080) {
                    onResolution(ResolutionPreset.P1080)
                }
                SheetChip(stringResource(R.string.quality_native), quality.resolution == ResolutionPreset.NATIVE) {
                    onResolution(ResolutionPreset.NATIVE)
                }
            }
            Spacer(Modifier.height(18.dp))
            Text(stringResource(R.string.quality_hint), color = TextMuted, style = MaterialTheme.typography.bodyMedium)
            Spacer(Modifier.height(32.dp))
        }
    }
}

@Composable
fun SheetHandle() {
    Box(
        Modifier.padding(top = 10.dp, bottom = 8.dp).size(width = 42.dp, height = 4.dp).clip(CircleShape).background(TextMuted.copy(alpha = 0.45f)),
    )
}

@Composable
private fun SheetTitle(icon: androidx.compose.ui.graphics.vector.ImageVector, title: String) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(40.dp).clip(RoundedCornerShape(13.dp)).background(ElectricCyan.copy(alpha = 0.10f)), contentAlignment = Alignment.Center) {
            Icon(icon, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(21.dp))
        }
        Spacer(Modifier.size(12.dp))
        Text(title, color = TextPrimary, style = MaterialTheme.typography.headlineMedium)
    }
}

@Composable
private fun SheetChip(text: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(CircleShape)
            .background(if (selected) ElectricCyan.copy(alpha = 0.16f) else Surface2)
            .border(1.dp, if (selected) ElectricCyan.copy(alpha = 0.48f) else Border, CircleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 15.dp, vertical = 9.dp),
    ) {
        Text(text, color = if (selected) ElectricCyan else TextSecondary, style = MaterialTheme.typography.labelLarge)
    }
}
