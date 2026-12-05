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
            val modes = DecoderMode.entries.filter { mode ->
                mode != DecoderMode.HARDWARE || uiState.hardwareDecodeCodecs.isNotEmpty()
            }
            modes.forEach { mode ->
                FilterChip(
                    selected = uiState.decoderMode == mode,
                    onClick = { onSelect(mode) },
                    label = { Text(decoderModeLabelN4(mode)) },
                )
            }
        }
    }
}

@Composable
private fun decoderModeLabelN4(mode: DecoderMode): String = stringResource(
    when (mode) {
        DecoderMode.AUTO -> R.string.settings_decoder_auto
        DecoderMode.HARDWARE -> R.string.settings_decoder_hardware
        DecoderMode.SOFTWARE -> R.string.settings_decoder_software
    },
)
