package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Monitor
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.syngnat.deskpeer.AppViewModel
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.MonitorInfo
import top.syngnat.deskpeer.core.session.PointerControlMode
import top.syngnat.deskpeer.core.session.ResolutionPreset
import top.syngnat.deskpeer.core.session.SessionChromeState
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.core.session.SessionQuality
import top.syngnat.deskpeer.core.session.VideoCodec
import top.syngnat.deskpeer.ui.n4.kit.N4StageAdaptiveDrawer
import top.syngnat.deskpeer.ui.n4.kit.N4StageChip
import top.syngnat.deskpeer.ui.n4.kit.N4ToggleSwitch
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

enum class N4SessionDrawer { NONE, MONITORS, QUALITY, GESTURES }

@Composable
fun N4SessionDrawerHost(
    activeDrawer: N4SessionDrawer,
    landscape: Boolean,
    state: SessionChromeState,
    engine: SessionEngine?,
    viewModel: AppViewModel,
    pointerMode: PointerControlMode,
    showMouseButtons: Boolean,
    portraitSplitDeck: Boolean,
    onPointerModeChange: (PointerControlMode) -> Unit,
    onShowMouseButtonsChange: (Boolean) -> Unit,
    onPortraitSplitDeckChange: (Boolean) -> Unit,
    onMonitorSelected: (Int) -> Unit,
    onDismiss: () -> Unit,
) {
    val drawerTitle = when (activeDrawer) {
        N4SessionDrawer.MONITORS -> stringResource(R.string.monitors_title)
        N4SessionDrawer.QUALITY -> stringResource(R.string.quality_title)
        N4SessionDrawer.GESTURES -> stringResource(R.string.gestures_title)
        N4SessionDrawer.NONE -> ""
    }
    N4StageAdaptiveDrawer(
        visible = activeDrawer != N4SessionDrawer.NONE,
        landscape = landscape,
        title = drawerTitle,
        onDismiss = onDismiss,
    ) {
        when (activeDrawer) {
            N4SessionDrawer.MONITORS -> N4MonitorDrawerContent(
                monitors = state.monitors,
                selectedMonitor = state.selectedMonitor,
                onSelect = onMonitorSelected,
            )
            N4SessionDrawer.QUALITY -> if (engine != null) {
                val live by engine.state.collectAsStateWithLifecycle()
                N4QualityDrawerContent(
                    quality = live.quality,
                    availableCodecs = live.negotiatedVideoCodecs,
                    activeCodec = live.videoCodec,
                    fps = live.fps,
                    frameWidth = live.frameWidth,
                    frameHeight = live.frameHeight,
                    decoderImplementation = live.decoderImplementation,
                    framesReceived = live.framesReceived,
                    framesDecoded = live.framesDecoded,
                    framesDropped = live.framesDropped,
                    pathLabel = live.pathLabel,
                    rttMs = live.rttMs,
                    onFps = { engine.setQuality(fps = it) },
                    onResolution = { engine.setQuality(resolution = it) },
                    onCodec = { engine.setQuality(codec = it) },
                    onRetryWithTurn = { onDismiss(); viewModel.retrySessionWithTurn() },
                )
            }
            N4SessionDrawer.GESTURES -> N4GesturesDrawerContent(
                pointerMode = pointerMode,
                showMouseButtons = showMouseButtons,
                portraitSplitDeck = portraitSplitDeck,
                onPointerModeChange = onPointerModeChange,
                onShowMouseButtonsChange = onShowMouseButtonsChange,
                onPortraitSplitDeckChange = onPortraitSplitDeckChange,
            )
            N4SessionDrawer.NONE -> Unit
        }
    }
}

@Composable
fun N4MonitorDrawerContent(
    monitors: List<MonitorInfo>,
    selectedMonitor: Int?,
    onSelect: (Int) -> Unit,
) {
    val n4 = LocalN4Palette.current
    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
    ) {
        if (monitors.size > 1) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(N4TokensGen.RadiusMd))
                    .background(n4.stageBg)
                    .border(1.dp, n4.stageBorder, RoundedCornerShape(N4TokensGen.RadiusMd))
                    .padding(N4TokensGen.SpaceS3),
                horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
            ) {
                monitors.forEachIndexed { idx, mon ->
                    val active = mon.id == selectedMonitor
                    val tileShape = RoundedCornerShape(N4TokensGen.RadiusSm)
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .height(64.dp)
                            .clip(tileShape)
                            .background(if (active) n4.stageAccent.copy(alpha = 0.2f) else n4.stageRaised, tileShape)
                            .border(1.dp, if (active) n4.stageAccent else n4.stageBorder, tileShape)
                            .clickable { onSelect(mon.id) },
                        contentAlignment = Alignment.Center,
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Text(
                                text = "${idx + 1}",
                                color = if (active) n4.stageAccent else n4.stageText,
                                fontSize = N4TokensGen.TextMd,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = "${mon.width}×${mon.height}",
                                color = n4.stageMuted,
                                fontSize = N4TokensGen.TextXs,
                                fontFamily = FontFamily.Monospace,
                            )
                        }
                    }
                }
            }
        }
        monitors.forEachIndexed { idx, mon ->
            val selected = mon.id == selectedMonitor
            val shape = RoundedCornerShape(N4TokensGen.RadiusMd)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(shape)
                    .background(if (selected) n4.stageAccent.copy(alpha = 0.14f) else n4.stageRaised, shape)
                    .border(1.dp, if (selected) n4.stageAccent else n4.stageBorder, shape)
                    .clickable { onSelect(mon.id) }
                    .padding(N4TokensGen.SpaceS3),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.Monitor, contentDescription = null, tint = if (selected) n4.stageAccent else n4.stageMuted, modifier = Modifier.size(20.dp))
                Spacer(Modifier.width(N4TokensGen.SpaceS3))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = mon.name.ifBlank { stringResource(R.string.monitor_display_name, idx + 1) },
                        color = n4.stageText,
                        fontSize = N4TokensGen.TextBase,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    val hz = if (mon.refreshRate > 0) " · ${mon.refreshRate}Hz" else ""
                    val prim = if (mon.primary) " · ${stringResource(R.string.monitor_primary)}" else ""
                    Text(
                        text = "${mon.width}×${mon.height}$hz$prim",
                        color = n4.stageMuted,
                        fontSize = N4TokensGen.TextXs,
                        fontFamily = FontFamily.Monospace,
                    )
                }
                if (selected) {
                    Icon(Icons.Outlined.Check, contentDescription = null, tint = n4.stageAccent, modifier = Modifier.size(18.dp))
                }
            }
        }
    }
}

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
private fun N4StatLine(label: String, value: String) {
    val n4 = LocalN4Palette.current
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(label, color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
        Text(value, color = n4.stageText, fontSize = N4TokensGen.TextXs, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.SemiBold)
    }
}

@Composable
fun N4GesturesDrawerContent(
    pointerMode: PointerControlMode,
    showMouseButtons: Boolean,
    portraitSplitDeck: Boolean,
    onPointerModeChange: (PointerControlMode) -> Unit,
    onShowMouseButtonsChange: (Boolean) -> Unit,
    onPortraitSplitDeckChange: (Boolean) -> Unit,
) {
    val n4 = LocalN4Palette.current
    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS3),
    ) {
        Text(stringResource(R.string.control_mode_title), color = n4.stageMuted, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold)
        Row(horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2)) {
            N4StageChip(stringResource(R.string.control_mode_virtual_mouse), pointerMode.isVirtualMouse, { onPointerModeChange(PointerControlMode.VIRTUAL_MOUSE) }, Modifier.weight(1f))
            N4StageChip(stringResource(R.string.control_mode_direct), !pointerMode.isVirtualMouse, { onPointerModeChange(PointerControlMode.DIRECT_TOUCH) }, Modifier.weight(1f))
        }

        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            Column(modifier = Modifier.weight(1f).padding(end = N4TokensGen.SpaceS2)) {
                Text(stringResource(R.string.show_mouse_buttons_title), color = n4.stageText, fontSize = N4TokensGen.TextSm, fontWeight = FontWeight.Medium)
                Text(stringResource(R.string.show_mouse_buttons_hint), color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
            }
            N4ToggleSwitch(checked = showMouseButtons, onCheckedChange = onShowMouseButtonsChange, onStage = true)
        }

        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            Column(modifier = Modifier.weight(1f).padding(end = N4TokensGen.SpaceS2)) {
                Text(stringResource(R.string.portrait_deck_title), color = n4.stageText, fontSize = N4TokensGen.TextSm, fontWeight = FontWeight.Medium)
                Text(stringResource(R.string.portrait_deck_hint), color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
            }
            N4ToggleSwitch(checked = portraitSplitDeck, onCheckedChange = onPortraitSplitDeckChange, onStage = true)
        }

        HorizontalDivider(color = n4.stageBorder)
        listOf(
            R.string.gestures_click_title to R.string.gestures_click_body,
            R.string.gestures_scroll_title to R.string.gestures_scroll_body,
            R.string.gestures_zoom_title to R.string.gestures_zoom_body,
            R.string.gestures_three_finger_title to R.string.gestures_three_finger_body,
        ).forEach { (titleRes, bodyRes) ->
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(N4TokensGen.RadiusMd))
                    .background(n4.stageRaised)
                    .border(1.dp, n4.stageBorder, RoundedCornerShape(N4TokensGen.RadiusMd))
                    .padding(N4TokensGen.SpaceS3),
                verticalArrangement = Arrangement.spacedBy(3.dp),
            ) {
                Text(stringResource(titleRes), color = n4.stageText, fontSize = N4TokensGen.TextSm, fontWeight = FontWeight.SemiBold)
                Text(stringResource(bodyRes), color = n4.stageMuted, fontSize = N4TokensGen.TextXs)
            }
        }
    }
}
