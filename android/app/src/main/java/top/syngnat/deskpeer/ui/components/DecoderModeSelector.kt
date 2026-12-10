package top.syngnat.deskpeer.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.DecoderMode
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

@Composable
fun DecoderModeSelector(
    uiState: AppUiState,
    onSelect: (DecoderMode) -> Unit,
    modifier: Modifier = Modifier,
) {
    val palette = LocalDeskPeerPalette.current
    val hasHardware = uiState.hardwareDecodeCodecs.isNotEmpty()
    val effectiveSelected = if (uiState.decoderMode == DecoderMode.SOFTWARE || !hasHardware) {
        DecoderMode.SOFTWARE
    } else {
        DecoderMode.HARDWARE
    }
    Column(modifier.fillMaxWidth()) {
        Text(
            stringResource(R.string.settings_decoder_mode),
            color = palette.textPrimary,
            style = MaterialTheme.typography.titleMedium,
        )
        Spacer(Modifier.height(4.dp))
        Text(
            stringResource(R.string.settings_decoder_mode_hint),
            color = palette.textMuted,
            style = MaterialTheme.typography.bodyMedium,
        )
        Spacer(Modifier.height(8.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            DecoderMode.uiChoices.forEach { mode ->
                val enabled = mode != DecoderMode.HARDWARE || hasHardware
                FilterChip(
                    selected = effectiveSelected == mode,
                    onClick = { if (enabled) onSelect(mode) },
                    enabled = enabled,
                    label = { Text(decoderModeLabel(mode)) },
                )
            }
        }
        if (!hasHardware) {
            Spacer(Modifier.height(4.dp))
            Text(
                stringResource(R.string.settings_decoder_hardware_unavailable),
                color = palette.textMuted,
                style = MaterialTheme.typography.bodySmall,
            )
        }
    }
}

@Composable
private fun decoderModeLabel(mode: DecoderMode): String = stringResource(
    when (mode) {
        DecoderMode.SOFTWARE -> R.string.settings_decoder_software
        DecoderMode.HARDWARE, DecoderMode.AUTO -> R.string.settings_decoder_hardware
    },
)
