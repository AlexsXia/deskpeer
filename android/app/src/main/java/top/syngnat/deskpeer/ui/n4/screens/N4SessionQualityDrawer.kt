package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlin.math.roundToInt
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.ResolutionPreset
import top.syngnat.deskpeer.core.session.SessionQuality
import top.syngnat.deskpeer.core.session.VideoCodec
import top.syngnat.deskpeer.ui.n4.kit.N4Slider
import top.syngnat.deskpeer.ui.n4.kit.N4StageChip
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

@Composable
fun N4QualityDrawerContent(
    quality: SessionQuality,
    availableCodecs: List<VideoCodec>,
    activeCodec: VideoCodec,
    fps: Int?,
    frameWidth: Int?,
    frameHeight: Int?,
    decoderImplementation: String?,
    framesReceived: Long?,
    framesDecoded: Long?,
    framesDropped: Long?,
    pathLabel: String,
    rttMs: Int?,
    onFps: (Int) -> Unit,
    onResolution: (ResolutionPreset) -> Unit,
    onCodec: (VideoCodec) -> Unit,
    onBitrateMbps: (Int) -> Unit,
    onRetryWithTurn: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
    ) {
        val cardShape = RoundedCornerShape(N4TokensGen.RadiusMd)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(cardShape)
                .background(n4.stageRaised, cardShape)
                .border(1.dp, n4.stageBorder, cardShape)
                .padding(N4TokensGen.SpaceS3),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Text(stringResource(R.string.quality_stats_title), color = n4.stageAccent, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold)
            val streamText = if (frameWidth != null && frameHeight != null && fps != null) {
                "${frameWidth}×$frameHeight · ${fps} fps"
            } else {
                stringResource(R.string.quality_stats_pending)
            }
            N4StatLine(stringResource(R.string.quality_stats_stream), streamText)
            N4StatLine(stringResource(R.string.quality_stats_decoder), decoderImplementation ?: activeCodec.name)
            if (framesDecoded != null && framesReceived != null) {
                N4StatLine(
                    stringResource(R.string.quality_stats_frames),
                    stringResource(R.string.quality_stats_frames_value, framesDecoded, framesReceived, framesDropped ?: 0L),
                )
            }
            val routeText = buildString {
                append(pathLabel.ifBlank { "WebRTC" })
                if (rttMs != null) append(" · ${rttMs} ms")
            }
            N4StatLine("ICE", routeText)
        }

        Text(stringResource(R.string.quality_fps), color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold)
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            N4StageChip(stringResource(R.string.quality_30), quality.fps == 30, { onFps(30) }, Modifier.weight(1f))
            N4StageChip(stringResource(R.string.quality_60), quality.fps == 60, { onFps(60) }, Modifier.weight(1f))
            N4StageChip(stringResource(R.string.quality_90), quality.fps == 90, { onFps(90) }, Modifier.weight(1f))
            N4StageChip(stringResource(R.string.quality_120), quality.fps == 120, { onFps(120) }, Modifier.weight(1f))
        }

        Text(stringResource(R.string.quality_resolution), color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold)
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            N4StageChip(stringResource(R.string.quality_720), quality.resolution == ResolutionPreset.P720, { onResolution(ResolutionPreset.P720) }, Modifier.weight(1f))
            N4StageChip(stringResource(R.string.quality_1080), quality.resolution == ResolutionPreset.P1080, { onResolution(ResolutionPreset.P1080) }, Modifier.weight(1f))
            N4StageChip(stringResource(R.string.quality_native), quality.resolution == ResolutionPreset.NATIVE, { onResolution(ResolutionPreset.NATIVE) }, Modifier.weight(1f))
        }

        Text(stringResource(R.string.quality_codec), color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold)
        val codecs = (listOf(VideoCodec.AUTO) + availableCodecs).distinct()
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            codecs.forEach { codec ->
                N4StageChip(codec.name, quality.codec == codec, { onCodec(codec) }, Modifier.weight(1f))
            }
        }

        N4BitrateControlBlock(
            bitrateCapMbps = quality.maxBitrateMbps,
            onBitrateMbps = onBitrateMbps,
        )

        HorizontalDivider(color = n4.stageBorder)
        val turnShape = RoundedCornerShape(N4TokensGen.RadiusMd)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(turnShape)
                .background(n4.stageAccent.copy(alpha = 0.16f), turnShape)
                .border(1.dp, n4.stageAccent, turnShape)
                .clickable(onClick = onRetryWithTurn)
                .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS3),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Outlined.Refresh, contentDescription = null, tint = n4.stageAccent, modifier = Modifier.size(17.dp))
            Spacer(Modifier.width(N4TokensGen.SpaceS2))
            Text(stringResource(R.string.session_switch_turn), color = n4.stageAccent, fontSize = N4TokensGen.TextSm, fontWeight = FontWeight.SemiBold)
        }
    }
}

@Composable
private fun N4BitrateControlBlock(
    bitrateCapMbps: Int,
    onBitrateMbps: (Int) -> Unit,
) {
    val n4 = LocalN4Palette.current
    val initialSlider = (if (bitrateCapMbps > 0) bitrateCapMbps else 16).coerceIn(4, 100).toFloat()
    var sliderValue by remember { mutableFloatStateOf(initialSlider) }
    LaunchedEffect(bitrateCapMbps) { sliderValue = initialSlider }
    val displayValue = if (bitrateCapMbps <= 0 && sliderValue.roundToInt() == 16) {
        stringResource(R.string.quality_bitrate_auto_value)
    } else {
        stringResource(R.string.quality_bitrate_mbps, sliderValue.roundToInt())
    }

    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
        Text(stringResource(R.string.quality_bitrate), color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold)
        Text(displayValue, color = n4.stageAccent, fontSize = N4TokensGen.TextXs, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.SemiBold)
    }
    N4Slider(
        value = sliderValue,
        onValueChange = { sliderValue = it },
        onValueChangeFinished = { onBitrateMbps(sliderValue.roundToInt().coerceIn(4, 100)) },
        valueRange = 4f..100f,
        midValue = 16f,
        step = 1f,
        onStage = true,
    )
    Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
        N4StageChip(stringResource(R.string.quality_bitrate_auto), bitrateCapMbps <= 0, { onBitrateMbps(0) }, Modifier.weight(1f))
        listOf(8, 16, 24, 50).forEach { mbps ->
            N4StageChip("${mbps}M", bitrateCapMbps == mbps, { onBitrateMbps(mbps) }, Modifier.weight(1f))
        }
    }
}

@Composable
private fun N4StatLine(label: String, value: String) {
    val n4 = LocalN4Palette.current
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(label, color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
        Text(value, color = n4.stageText, fontSize = N4TokensGen.TextXs, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.SemiBold)
    }
}
