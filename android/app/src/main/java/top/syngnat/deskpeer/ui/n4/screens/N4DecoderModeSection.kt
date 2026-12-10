package top.syngnat.deskpeer.ui.n4.screens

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
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.DecoderMode
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4DecoderModeSection(
    uiState: AppUiState,
    onSelect: (DecoderMode) -> Unit,
    modifier: Modifier = Modifier,
) {
    val hasHardware = uiState.hardwareDecodeCodecs.isNotEmpty()
    val effectiveSelected = if (uiState.decoderMode == DecoderMode.SOFTWARE || !hasHardware) {
        DecoderMode.SOFTWARE
    } else {
        DecoderMode.HARDWARE
    }
    Column(modifier.fillMaxWidth()) {
        Text(
            stringResource(R.string.settings_decoder_mode),
            style = MaterialTheme.typography.titleMedium,
        )
        Spacer(Modifier.height(N4TokensGen.SpaceS1))
        Text(
            stringResource(R.string.settings_decoder_mode_hint),
            style = MaterialTheme.typography.bodyMedium,
        )
        Spacer(Modifier.height(N4TokensGen.SpaceS2))
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            DecoderMode.uiChoices.forEach { mode ->
                val enabled = mode != DecoderMode.HARDWARE || hasHardware
                FilterChip(
                    selected = effectiveSelected == mode,
                    onClick = { if (enabled) onSelect(mode) },
                    enabled = enabled,
                    label = { Text(decoderModeLabelN4(mode)) },
                )
            }
        }
        if (!hasHardware) {
            Spacer(Modifier.height(N4TokensGen.SpaceS1))
            Text(
                stringResource(R.string.settings_decoder_hardware_unavailable),
                style = MaterialTheme.typography.bodySmall,
            )
        }
    }
}

@Composable
private fun decoderModeLabelN4(mode: DecoderMode): String = stringResource(
    when (mode) {
        DecoderMode.SOFTWARE -> R.string.settings_decoder_software
        DecoderMode.HARDWARE, DecoderMode.AUTO -> R.string.settings_decoder_hardware
    },
)
