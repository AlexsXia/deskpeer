package top.syngnat.deskpeer.ui.screens

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowForward
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Keyboard
import androidx.compose.material.icons.outlined.Password
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.SheetState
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
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.ui.components.BrandLockup
import top.syngnat.deskpeer.ui.components.DeskPeerTextField
import top.syngnat.deskpeer.ui.components.FieldError
import top.syngnat.deskpeer.ui.components.GlassPanel
import top.syngnat.deskpeer.ui.components.NeonBackground
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.theme.Border
import top.syngnat.deskpeer.ui.theme.ElectricCyan
import top.syngnat.deskpeer.ui.theme.IceBlue
import top.syngnat.deskpeer.ui.theme.Surface1
import top.syngnat.deskpeer.ui.theme.Surface2
import top.syngnat.deskpeer.ui.theme.TextMuted
import top.syngnat.deskpeer.ui.theme.TextPrimary
import top.syngnat.deskpeer.ui.theme.TextSecondary
import top.syngnat.deskpeer.ui.theme.Violet
import java.time.Duration

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    uiState: AppUiState,
    onRefresh: () -> Unit,
    onOpenGuest: () -> Unit,
    onOpenSettings: () -> Unit,
    onConnect: (Device, String?) -> Unit,
) {
    var selectedDevice by remember { mutableStateOf<Device?>(null) }
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    NeonBackground {
        Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            BrandLockup(compact = true)
            Spacer(Modifier.weight(1f))
            IconButton(onClick = onRefresh, enabled = !uiState.busy) {
                Icon(Icons.Outlined.Refresh, contentDescription = stringResource(R.string.accessibility_refresh), tint = TextSecondary)
            }
            Box(
                modifier = Modifier.size(38.dp).clip(CircleShape).background(Brush.linearGradient(listOf(IceBlue, Violet))).border(1.dp, Color.White.copy(alpha = 0.2f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Text(uiState.user?.email?.firstOrNull()?.uppercase() ?: "G", color = Color.White, fontWeight = FontWeight.Black, fontSize = 15.sp)
            }
        }
        if (uiState.busy) {
            LinearProgressIndicator(Modifier.fillMaxWidth().height(2.dp), color = ElectricCyan, trackColor = Color.Transparent)
        }
        LazyColumn(
            modifier = Modifier.fillMaxWidth().weight(1f),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(start = 20.dp, end = 20.dp, top = 8.dp, bottom = 18.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item {
                Text(stringResource(R.string.home_greeting), color = TextPrimary, style = MaterialTheme.typography.displayMedium)
                Spacer(Modifier.height(6.dp))
                Text(stringResource(R.string.home_subtitle), color = TextSecondary, style = MaterialTheme.typography.bodyLarge)
                Spacer(Modifier.height(20.dp))
            }
            item {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(24.dp))
                        .background(Brush.linearGradient(listOf(ElectricCyan.copy(alpha = 0.18f), IceBlue.copy(alpha = 0.10f), Violet.copy(alpha = 0.16f))))
                        .border(1.dp, ElectricCyan.copy(alpha = 0.26f), RoundedCornerShape(24.dp))
                        .clickable(onClick = onOpenGuest)
                        .padding(20.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.size(50.dp).clip(RoundedCornerShape(16.dp)).background(ElectricCyan.copy(alpha = 0.14f)), contentAlignment = Alignment.Center) {
                            Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(25.dp))
                        }
                        Spacer(Modifier.size(15.dp))
                        Column(Modifier.weight(1f)) {
                            Text(stringResource(R.string.quick_code_title), color = TextPrimary, style = MaterialTheme.typography.titleLarge)
                            Spacer(Modifier.height(4.dp))
                            Text(stringResource(R.string.quick_code_body), color = TextSecondary, style = MaterialTheme.typography.bodyMedium)
                        }
                        Spacer(Modifier.size(8.dp))
                        Box(Modifier.clip(CircleShape).background(ElectricCyan).padding(horizontal = 14.dp, vertical = 8.dp)) {
                            Text(stringResource(R.string.quick_code_action), color = Color(0xFF06110F), fontWeight = FontWeight.Bold, fontSize = 13.sp)
                        }
                    }
                }
            }
            item {
                Row(Modifier.fillMaxWidth().padding(top = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    SectionLabel(stringResource(R.string.label_computers))
                    Spacer(Modifier.weight(1f))
                    if (uiState.devices.isNotEmpty()) {
                        Text(stringResource(R.string.devices_count, uiState.devices.size), color = TextMuted, style = MaterialTheme.typography.labelMedium)
                    }
                }
            }
            if (uiState.devices.isEmpty()) item { EmptyComputersCard() } else items(uiState.devices, key = { it.id }) { device -> DeviceCard(device) { selectedDevice = device } }
        }
        HomeBottomBar(onOpenGuest = onOpenGuest, onOpenSettings = onOpenSettings)
    }

    selectedDevice?.let { device ->
        ConnectionSheet(device, sheetState, onDismiss = { selectedDevice = null }, onConnect = { selected, pin -> selectedDevice = null; onConnect(selected, pin) })
    }
}

@Composable
private fun EmptyComputersCard() {
    GlassPanel(modifier = Modifier.fillMaxWidth(), padding = 24.dp) {
        Box(Modifier.fillMaxWidth().height(132.dp), contentAlignment = Alignment.Center) {
            Canvas(Modifier.fillMaxSize()) {
                val w = 220.dp.toPx()
                val h = 80.dp.toPx()
                drawRoundRect(
                    brush = Brush.linearGradient(listOf(IceBlue.copy(alpha = 0.28f), Violet.copy(alpha = 0.18f))),
                    topLeft = Offset((size.width - w) / 2f, (size.height - h) / 2f),
                    size = androidx.compose.ui.geometry.Size(w, h),
                    cornerRadius = androidx.compose.ui.geometry.CornerRadius(18.dp.toPx()),
                )
                drawLine(ElectricCyan.copy(alpha = 0.7f), Offset(size.width * 0.42f, size.height * 0.52f), Offset(size.width * 0.58f, size.height * 0.52f), 3.dp.toPx(), StrokeCap.Round)
                drawCircle(ElectricCyan, 4.dp.toPx(), Offset(size.width * 0.5f, size.height * 0.52f))
            }
        }
        Text(stringResource(R.string.devices_empty_title), color = TextPrimary, style = MaterialTheme.typography.headlineMedium)
        Spacer(Modifier.height(8.dp))
        Text(stringResource(R.string.devices_empty_body), color = TextSecondary, style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun DeviceCard(device: Device, onClick: () -> Unit) {
    val online = deviceOnline(device)
    val platform = when (device.platform.lowercase()) {
        "windows" -> stringResource(R.string.device_platform_windows)
        "darwin", "macos" -> stringResource(R.string.device_platform_macos)
        "linux" -> stringResource(R.string.device_platform_linux)
        "android" -> stringResource(R.string.device_platform_android)
        else -> stringResource(R.string.device_platform_unknown)
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(22.dp))
            .background(Surface1.copy(alpha = 0.9f))
            .border(1.dp, Border, RoundedCornerShape(22.dp))
            .clickable(onClick = onClick)
            .padding(16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(48.dp).clip(RoundedCornerShape(15.dp)).background(Brush.linearGradient(listOf(IceBlue.copy(alpha = 0.22f), Violet.copy(alpha = 0.16f)))), contentAlignment = Alignment.Center) {
            Icon(Icons.Outlined.Computer, contentDescription = null, tint = IceBlue, modifier = Modifier.size(24.dp))
        }
        Spacer(Modifier.size(14.dp))
        Column(Modifier.weight(1f)) {
            Text(device.name, color = TextPrimary, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Spacer(Modifier.height(5.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(platform, color = TextMuted, style = MaterialTheme.typography.labelMedium)
                Spacer(Modifier.size(8.dp))
                Box(Modifier.size(3.dp).clip(CircleShape).background(TextMuted.copy(alpha = 0.45f)))
                Spacer(Modifier.size(8.dp))
                Text(stringResource(if (online) R.string.device_online else R.string.device_offline), color = if (online) ElectricCyan else TextMuted, style = MaterialTheme.typography.labelMedium)
            }
        }
        Box(Modifier.size(38.dp).clip(CircleShape).background(ElectricCyan.copy(alpha = 0.10f)), contentAlignment = Alignment.Center) {
            Icon(Icons.Outlined.ArrowForward, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(19.dp))
        }
    }
}

private fun deviceOnline(device: Device): Boolean {
    val seen = device.lastSeenAt?.takeIf { it.isNotBlank() } ?: return false
    return runCatching { Duration.between(java.time.Instant.parse(seen), java.time.Instant.now()).seconds in 0..150 }.getOrDefault(false)
}

@Composable
private fun HomeBottomBar(onOpenGuest: () -> Unit, onOpenSettings: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().background(Surface1.copy(alpha = 0.94f)).border(1.dp, Border.copy(alpha = 0.7f), RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp)).padding(horizontal = 18.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.SpaceAround,
    ) {
        BottomItem(stringResource(R.string.bottom_devices), Icons.Outlined.Devices, true) {}
        BottomItem(stringResource(R.string.bottom_code), Icons.Outlined.QrCodeScanner, false, onOpenGuest)
        BottomItem(stringResource(R.string.bottom_settings), Icons.Outlined.Settings, false, onOpenSettings)
    }
}

@Composable
private fun BottomItem(text: String, icon: ImageVector, selected: Boolean, onClick: () -> Unit) {
    Column(Modifier.clip(RoundedCornerShape(16.dp)).clickable(onClick = onClick).padding(horizontal = 18.dp, vertical = 7.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Icon(icon, contentDescription = text, tint = if (selected) ElectricCyan else TextMuted, modifier = Modifier.size(21.dp))
        Text(text, color = if (selected) ElectricCyan else TextMuted, style = MaterialTheme.typography.labelMedium)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ConnectionSheet(device: Device, sheetState: SheetState, onDismiss: () -> Unit, onConnect: (Device, String?) -> Unit) {
    var pinMode by remember(device.id) { mutableStateOf(false) }
    var pin by remember(device.id) { mutableStateOf("") }
    var pinError by remember(device.id) { mutableStateOf<String?>(null) }
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Surface1, contentColor = TextPrimary, dragHandle = {
        Box(Modifier.padding(top = 10.dp, bottom = 8.dp).size(width = 42.dp, height = 4.dp).clip(CircleShape).background(TextMuted.copy(alpha = 0.45f)))
    }) {
        Column(Modifier.padding(horizontal = 22.dp, vertical = 8.dp)) {
            SectionLabel(stringResource(R.string.connection_sheet_eyebrow), Modifier.padding(bottom = 8.dp))
            Text(stringResource(R.string.connection_sheet_title, device.name), color = TextPrimary, style = MaterialTheme.typography.headlineMedium)
            Spacer(Modifier.height(18.dp))
            ConnectionOption(Icons.Outlined.Computer, stringResource(R.string.attended_option_title), stringResource(R.string.attended_option_body), stringResource(R.string.connect_attended)) { onConnect(device, null) }
            Spacer(Modifier.height(12.dp))
            ConnectionOption(Icons.Outlined.Password, stringResource(R.string.unattended_option_title), stringResource(R.string.unattended_option_body), stringResource(R.string.connect_unattended), selected = pinMode) { pinMode = true }
            if (pinMode) {
                Spacer(Modifier.height(14.dp))
                DeskPeerTextField(pin, { pin = it.filter(Char::isDigit).take(6); pinError = null }, stringResource(R.string.label_unattended_pin), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword), isError = pinError != null)
                FieldError(pinError?.let { stringResource(R.string.error_pin_length) })
                Spacer(Modifier.height(8.dp))
                Text(stringResource(R.string.helper_unattended_pin), color = TextMuted, style = MaterialTheme.typography.bodyMedium)
                Spacer(Modifier.height(16.dp))
                PrimaryActionButton(stringResource(R.string.connect_unattended), onClick = { if (pin.length != 6) pinError = "pin_length" else onConnect(device, pin) })
            }
            Spacer(Modifier.height(28.dp))
        }
    }
}

@Composable
private fun ConnectionOption(icon: ImageVector, title: String, body: String, action: String, selected: Boolean = false, onClick: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(if (selected) ElectricCyan.copy(alpha = 0.10f) else Surface2.copy(alpha = 0.72f)).border(1.dp, if (selected) ElectricCyan.copy(alpha = 0.45f) else Border, RoundedCornerShape(20.dp)).clickable(onClick = onClick).padding(16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(42.dp).clip(RoundedCornerShape(14.dp)).background(ElectricCyan.copy(alpha = 0.10f)), contentAlignment = Alignment.Center) {
            Icon(icon, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(21.dp))
        }
        Spacer(Modifier.size(13.dp))
        Column(Modifier.weight(1f)) {
            Text(title, color = TextPrimary, style = MaterialTheme.typography.titleMedium)
            Spacer(Modifier.height(4.dp))
            Text(body, color = TextSecondary, style = MaterialTheme.typography.bodyMedium)
            Spacer(Modifier.height(8.dp))
            Text(action, color = IceBlue, style = MaterialTheme.typography.labelMedium)
        }
        Icon(Icons.Outlined.ArrowForward, contentDescription = null, tint = TextMuted, modifier = Modifier.size(18.dp))
    }
}
