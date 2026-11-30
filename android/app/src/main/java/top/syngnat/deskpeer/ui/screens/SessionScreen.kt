package top.syngnat.deskpeer.ui.screens

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.pm.ActivityInfo
import android.graphics.Color as AndroidColor
import android.view.View
import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.Image
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowBack
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Keyboard
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Monitor
import androidx.compose.material.icons.outlined.Mouse
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.TouchApp
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import kotlinx.coroutines.delay
import org.webrtc.RendererCommon
import org.webrtc.SurfaceViewRenderer
import top.syngnat.deskpeer.AppViewModel
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.MonitorInfo
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.core.session.SessionPhase
import top.syngnat.deskpeer.core.session.SessionUiState
import top.syngnat.deskpeer.core.session.VideoCodec
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.RemoteGestureLayer
import top.syngnat.deskpeer.ui.theme.StageBlack
import top.syngnat.deskpeer.ui.theme.StageAccent
import top.syngnat.deskpeer.ui.theme.StageBorder
import top.syngnat.deskpeer.ui.theme.StageDanger
import top.syngnat.deskpeer.ui.theme.StageMuted
import top.syngnat.deskpeer.ui.theme.StageRaised
import top.syngnat.deskpeer.ui.theme.StageSurface
import top.syngnat.deskpeer.ui.theme.StageText

@Composable
fun SessionScreen(
    viewModel: AppViewModel,
    state: SessionUiState,
    jpeg: ImageBitmap?,
    onExit: () -> Unit,
) {
    val context = LocalContext.current
    val engine = viewModel.sessionController()
    val activity = remember(context) { context.findActivity() }
    var controlsVisible by rememberSaveable { mutableStateOf(false) }
    var trackpad by rememberSaveable { mutableStateOf(false) }
    var showKeyboard by rememberSaveable { mutableStateOf(false) }
    var showMonitors by rememberSaveable { mutableStateOf(false) }
    var showQuality by rememberSaveable { mutableStateOf(false) }
    var showGripHint by rememberSaveable { mutableStateOf(true) }

    BackHandler { onExit() }

    DisposableEffect(activity) {
        if (activity == null) return@DisposableEffect onDispose { }
        val originalOrientation = activity.requestedOrientation
        activity.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        activity.window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        val controller = WindowCompat.getInsetsController(activity.window, activity.window.decorView)
        controller.hide(WindowInsetsCompat.Type.systemBars())
        controller.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        onDispose {
            activity.requestedOrientation = originalOrientation
            activity.window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            controller.show(WindowInsetsCompat.Type.systemBars())
        }
    }

    LaunchedEffect(controlsVisible) {
        if (controlsVisible) {
            showGripHint = false
            delay(5_000)
            controlsVisible = false
        }
    }
    LaunchedEffect(Unit) {
        delay(5_500)
        showGripHint = false
    }

    val monitor = state.monitors.firstOrNull { it.id == state.selectedMonitor }
    val remoteWidth = state.frameWidth ?: monitor?.width ?: 1920
    val remoteHeight = state.frameHeight ?: monitor?.height ?: 1080
    val waitingForVideo = (state.videoCodec == VideoCodec.AUTO || state.videoCodec == VideoCodec.JPEG) && jpeg == null
    val waitingText = if (state.videoCodec == VideoCodec.JPEG) {
        stringResource(R.string.session_jpeg_waiting_hint)
    } else {
        stringResource(R.string.session_no_video_hint)
    }

    Box(
        modifier = Modifier.fillMaxSize().background(StageBlack),
    ) {
        if (engine != null && state.phase == SessionPhase.CONNECTED) {
            VideoStage(engine = engine, state = state, jpeg = jpeg)
            RemoteGestureLayer(
                engine = engine,
                trackpad = trackpad,
                remoteWidth = remoteWidth,
                remoteHeight = remoteHeight,
                modifier = Modifier.fillMaxSize(),
            )
        }

        if (controlsVisible) {
            Box(
                Modifier
                    .fillMaxSize()
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                    ) { controlsVisible = false },
            )
        }

        if (state.phase == SessionPhase.CONNECTED) {
            SessionGrip(
                controlsVisible = controlsVisible,
                onClick = {
                    controlsVisible = !controlsVisible
                    showGripHint = false
                },
            )
            if (showGripHint && !controlsVisible) {
                Text(
                    stringResource(R.string.session_controls_hint),
                    color = StageText.copy(alpha = 0.85f),
                    style = MaterialTheme.typography.labelMedium,
                    modifier = Modifier
                        .align(Alignment.TopCenter)
                        .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
                        .padding(top = 38.dp)
                        .clip(CircleShape)
                        .background(StageBlack.copy(alpha = 0.62f))
                        .padding(horizontal = 12.dp, vertical = 7.dp),
                )
            }

            AnimatedVisibility(
                visible = controlsVisible,
                enter = fadeIn() + slideInVertically { -it / 2 },
                exit = fadeOut() + slideOutVertically { -it / 2 },
                modifier = Modifier.align(Alignment.TopCenter),
            ) {
                SessionTopHud(state = state, onDisconnect = onExit)
            }

            AnimatedVisibility(
                visible = controlsVisible,
                enter = fadeIn() + slideInVertically { it / 2 },
                exit = fadeOut() + slideOutVertically { it / 2 },
                modifier = Modifier.align(Alignment.BottomCenter),
            ) {
                SessionToolRail(
                    state = state,
                    trackpad = trackpad,
                    onToggleTrackpad = { trackpad = !trackpad },
                    onLeftClick = { engine?.clickLast("left") },
                    onRightClick = { engine?.clickLast("right") },
                    onScrollUp = { engine?.wheel(120) },
                    onScrollDown = { engine?.wheel(-120) },
                    onKeyboard = { showKeyboard = true },
                    onMonitor = { showMonitors = true },
                    onQuality = { showQuality = true },
                    onDisconnect = onExit,
                )
            }

            if (waitingForVideo) {
                Row(
                    modifier = Modifier
                        .align(Alignment.Center)
                        .clip(CircleShape)
                        .background(StageBlack.copy(alpha = 0.68f))
                        .padding(horizontal = 14.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CircularProgressIndicator(Modifier.size(16.dp), color = StageAccent, strokeWidth = 2.dp)
                    Spacer(Modifier.width(9.dp))
                    Text(waitingText, color = StageMuted, style = MaterialTheme.typography.bodyMedium)
                }
            }
        } else {
            SessionConnectionStage(state = state)
            if (state.phase == SessionPhase.ERROR || state.phase == SessionPhase.ENDED) {
                SessionTerminalOverlay(state = state, onExit = onExit)
            }
        }
    }

    if (showKeyboard && engine != null) {
        KeyboardSheet(engine) { showKeyboard = false }
    }
    if (showMonitors) {
        MonitorSheet(
            monitors = state.monitors,
            selectedMonitor = state.selectedMonitor,
            onSelected = { engine?.selectMonitor(it); showMonitors = false },
            onDismiss = { showMonitors = false },
        )
    }
    if (showQuality && engine != null) {
        QualitySheet(
            quality = state.quality,
            availableCodecs = state.negotiatedVideoCodecs,
            codecEnabled = state.videoCodec != VideoCodec.JPEG,
            onFps = { engine.setQuality(fps = it) },
            onResolution = { engine.setQuality(resolution = it) },
            onCodec = { engine.setQuality(codec = it) },
            onDismiss = { showQuality = false },
        )
    }
}

@Composable
private fun VideoStage(engine: SessionEngine, state: SessionUiState, jpeg: ImageBitmap?) {
    val context = LocalContext.current
    val eglBaseContext = engine.eglBaseContext ?: return
    val renderer = remember(engine) {
        SurfaceViewRenderer(context).apply {
            init(
                eglBaseContext,
                object : RendererCommon.RendererEvents {
                    override fun onFirstFrameRendered() = engine.onRendererFirstFrame()
                    override fun onFrameResolutionChanged(width: Int, height: Int, rotation: Int) = Unit
                },
            )
            setEnableHardwareScaler(true)
            setScalingType(RendererCommon.ScalingType.SCALE_ASPECT_FIT)
            setMirror(false)
            setBackgroundColor(AndroidColor.BLACK)
        }
    }
    DisposableEffect(engine) {
        engine.attachRenderer(renderer)
        onDispose {
            engine.detachRenderer(renderer)
            renderer.release()
        }
    }
    AndroidView(
        factory = { renderer },
        modifier = Modifier.fillMaxSize(),
        update = { view ->
            view.visibility = if (state.videoCodec == VideoCodec.JPEG) View.INVISIBLE else View.VISIBLE
        },
    )
    if (jpeg != null && state.videoCodec == VideoCodec.JPEG) {
        Image(
            bitmap = jpeg,
            contentDescription = stringResource(R.string.accessibility_video),
            modifier = Modifier.fillMaxSize(),
            contentScale = ContentScale.Fit,
        )
    }
}
@Composable
private fun SessionGrip(controlsVisible: Boolean, onClick: () -> Unit) {
    val controlDescription = stringResource(R.string.accessibility_controls)
    Box(
        modifier = Modifier
            .fillMaxSize()
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal)),
        contentAlignment = Alignment.TopCenter,
    ) {
        Box(
            modifier = Modifier
                .size(width = 64.dp, height = 34.dp)
                .clip(RoundedCornerShape(bottomStart = 18.dp, bottomEnd = 18.dp))
                .clickable(onClick = onClick)
                .semantics { contentDescription = controlDescription },
            contentAlignment = Alignment.TopCenter,
        ) {
            Box(
                Modifier
                    .padding(top = 9.dp)
                    .size(width = 44.dp, height = 4.dp)
                    .clip(CircleShape)
                    .background(if (controlsVisible) StageAccent else Color.White.copy(alpha = 0.52f)),
            )
        }
    }
}

@Composable
private fun SessionTopHud(state: SessionUiState, onDisconnect: () -> Unit) {
    val path = state.pathLabel.ifBlank { "—" }
    val codec = state.videoCodec.hudLabel
    val stats = if (state.fps != null && state.frameWidth != null && state.frameHeight != null) {
        stringResource(R.string.session_stat_format, state.fps, state.frameWidth, state.frameHeight)
    } else if (state.fps != null) {
        stringResource(R.string.session_fps_value, state.fps)
    } else {
        stringResource(R.string.session_preparing)
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
            .padding(horizontal = 12.dp, vertical = 8.dp)
            .clip(RoundedCornerShape(18.dp))
            .background(StageSurface.copy(alpha = 0.96f))
            .border(1.dp, StageBorder, RoundedCornerShape(14.dp))
            .padding(horizontal = 13.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(state.targetName, color = StageText, style = MaterialTheme.typography.titleMedium, maxLines = 1)
            Text("$codec · $stats", color = StageMuted, style = MaterialTheme.typography.labelMedium, maxLines = 1)
            state.warning?.takeIf { it.isNotBlank() }?.let { warning ->
                Text(
                    warning,
                    color = StageAccent,
                    style = MaterialTheme.typography.labelMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        Row(
            modifier = Modifier.clip(CircleShape).background(StageRaised).padding(horizontal = 9.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier.size(5.dp).clip(CircleShape).background(
                    if (path == stringResource(R.string.session_turn)) StageDanger else StageAccent,
                ),
            )
            Spacer(Modifier.width(5.dp))
            Text(path, color = StageText, style = MaterialTheme.typography.labelMedium)
        }
        if (state.rttMs != null) {
            Spacer(Modifier.width(8.dp))
            Text(stringResource(R.string.session_path_format, path, state.rttMs), color = StageMuted, style = MaterialTheme.typography.labelMedium)
        }
        if (!state.permissions.mouse || !state.permissions.keyboard) {
            Spacer(Modifier.width(8.dp))
            Row(
                Modifier.clip(CircleShape).background(StageRaised).padding(horizontal = 9.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.Visibility, contentDescription = null, tint = StageMuted, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(5.dp))
                Text(stringResource(R.string.session_view_only), color = StageMuted, style = MaterialTheme.typography.labelMedium)
            }
        }
        Spacer(Modifier.width(10.dp))
        Box(
            modifier = Modifier
                .size(38.dp)
                .clip(CircleShape)
                .background(StageDanger.copy(alpha = 0.13f))
                .clickable(onClick = onDisconnect),
            contentAlignment = Alignment.Center,
        ) {
            Icon(Icons.Outlined.PowerSettingsNew, contentDescription = stringResource(R.string.session_disconnect), tint = StageDanger, modifier = Modifier.size(19.dp))
        }
    }
}

@Composable
private fun SessionToolRail(
    state: SessionUiState,
    trackpad: Boolean,
    onToggleTrackpad: () -> Unit,
    onLeftClick: () -> Unit,
    onRightClick: () -> Unit,
    onScrollUp: () -> Unit,
    onScrollDown: () -> Unit,
    onKeyboard: () -> Unit,
    onMonitor: () -> Unit,
    onQuality: () -> Unit,
    onDisconnect: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom + WindowInsetsSides.Horizontal))
            .padding(horizontal = 12.dp, vertical = 8.dp)
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        HudTool(
            icon = if (trackpad) Icons.Outlined.Mouse else Icons.Outlined.TouchApp,
            label = stringResource(if (trackpad) R.string.session_tool_trackpad else R.string.session_tool_direct),
            selected = true,
            onClick = onToggleTrackpad,
        )
        HudTool(Icons.Outlined.TouchApp, stringResource(R.string.session_tool_left_click), enabled = state.permissions.mouse, onClick = onLeftClick)
        HudTool(Icons.Outlined.Mouse, stringResource(R.string.session_tool_right_click), enabled = state.permissions.mouse, onClick = onRightClick)
        HudTool(Icons.Outlined.KeyboardArrowUp, null, enabled = state.permissions.mouse, onClick = onScrollUp)
        HudTool(Icons.Outlined.KeyboardArrowDown, null, enabled = state.permissions.mouse, onClick = onScrollDown)
        HudTool(Icons.Outlined.Keyboard, stringResource(R.string.session_tool_keyboard), enabled = state.permissions.keyboard, onClick = onKeyboard)
        HudTool(Icons.Outlined.Monitor, stringResource(R.string.session_tool_monitor), enabled = state.monitors.size > 1, onClick = onMonitor)
        HudTool(Icons.Outlined.Tune, stringResource(R.string.session_tool_quality), onClick = onQuality)
        HudTool(Icons.Outlined.Close, stringResource(R.string.session_tool_disconnect), danger = true, onClick = onDisconnect)
    }
}

@Composable
private fun HudTool(
    icon: ImageVector,
    label: String?,
    selected: Boolean = false,
    enabled: Boolean = true,
    danger: Boolean = false,
    onClick: () -> Unit,
) {
    val color = when {
        !enabled -> StageMuted.copy(alpha = 0.44f)
        danger -> StageDanger
        selected -> StageAccent
        else -> StageMuted
    }
    Column(
        modifier = Modifier
            .clip(RoundedCornerShape(15.dp))
            .background(if (selected) StageAccent.copy(alpha = 0.13f) else StageSurface.copy(alpha = 0.94f))
            .border(1.dp, if (selected) StageAccent.copy(alpha = 0.36f) else StageBorder, RoundedCornerShape(14.dp))
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = if (label == null) 12.dp else 14.dp, vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(icon, contentDescription = label ?: stringResource(R.string.session_tool_scroll), tint = color, modifier = Modifier.size(19.dp))
        if (label != null) {
            Spacer(Modifier.height(3.dp))
            Text(label, color = color, style = MaterialTheme.typography.labelMedium, maxLines = 1)
        }
    }
}

@Composable
private fun SessionConnectionStage(state: SessionUiState) {
    Box(Modifier.fillMaxSize().background(StageBlack)) {
        Column(
            modifier = Modifier.fillMaxSize().padding(32.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            CircularProgressIndicator(color = StageAccent, strokeWidth = 2.dp, modifier = Modifier.size(26.dp))
            Spacer(Modifier.height(22.dp))
            Text(
                text = when (state.phase) {
                    SessionPhase.WAITING_APPROVAL -> stringResource(R.string.session_waiting_title)
                    SessionPhase.NEGOTIATING -> stringResource(R.string.session_negotiating_title)
                    else -> stringResource(R.string.session_preparing)
                },
                color = StageText,
                style = MaterialTheme.typography.headlineLarge,
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(10.dp))
            Text(
                text = when (state.phase) {
                    SessionPhase.WAITING_APPROVAL -> stringResource(R.string.session_waiting_body)
                    SessionPhase.NEGOTIATING -> stringResource(R.string.session_negotiating_body)
                    else -> state.statusDetail
                },
                color = StageMuted,
                style = MaterialTheme.typography.bodyLarge,
                textAlign = TextAlign.Center,
                modifier = Modifier.widthIn(max = 520.dp),
            )
            if (state.phase == SessionPhase.NEGOTIATING && state.statusDetail.isNotBlank()) {
                Spacer(Modifier.height(10.dp))
                Text(
                    text = state.statusDetail,
                    color = StageMuted.copy(alpha = 0.85f),
                    style = MaterialTheme.typography.labelMedium,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.widthIn(max = 520.dp),
                )
            }
            Spacer(Modifier.height(26.dp))
        }
    }
}

@Composable
private fun SessionTerminalOverlay(state: SessionUiState, onExit: () -> Unit) {
    Box(
        Modifier.fillMaxSize().background(StageBlack.copy(alpha = 0.78f)),
        contentAlignment = Alignment.Center,
    ) {
        val shape = RoundedCornerShape(18.dp)
        Surface(
            modifier = Modifier.widthIn(max = 520.dp).padding(24.dp).clip(shape).border(1.dp, StageBorder, shape),
            color = StageSurface,
            contentColor = StageText,
            shape = shape,
        ) {
            Column(Modifier.padding(24.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    Modifier.size(50.dp).clip(RoundedCornerShape(16.dp)).background(
                        if (state.phase == SessionPhase.ERROR) StageDanger.copy(alpha = 0.14f) else StageAccent.copy(alpha = 0.12f),
                    ),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        if (state.phase == SessionPhase.ERROR) Icons.Outlined.ErrorOutline else Icons.Outlined.CheckCircle,
                        contentDescription = null,
                        tint = if (state.phase == SessionPhase.ERROR) StageDanger else StageAccent,
                        modifier = Modifier.size(26.dp),
                    )
                }
                Spacer(Modifier.width(14.dp))
                Column {
                    Text(
                        if (state.phase == SessionPhase.ERROR) stringResource(R.string.session_error_title) else stringResource(R.string.session_ended_title),
                        color = StageText,
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    Spacer(Modifier.height(4.dp))
                    Text("DeskPeer", color = StageMuted, style = MaterialTheme.typography.labelMedium)
                }
            }
            Spacer(Modifier.height(18.dp))
            Text(
                state.error ?: state.statusDetail,
                color = StageMuted,
                style = MaterialTheme.typography.bodyLarge,
            )
            Spacer(Modifier.height(22.dp))
            PrimaryActionButton(
                text = stringResource(R.string.session_return),
                onClick = onExit,
                icon = Icons.Outlined.ArrowBack,
            )
            }
        }
    }
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
