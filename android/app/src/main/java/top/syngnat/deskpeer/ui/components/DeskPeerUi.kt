package top.syngnat.deskpeer.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.N4MotionTokensGen
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

@Composable
fun PaperBackground(
    modifier: Modifier = Modifier,
    applyBottomInsets: Boolean = true,
    content: @Composable ColumnScope.() -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    Box(modifier.fillMaxSize().background(p.bg)) {
        val baseModifier = Modifier
            .fillMaxSize()
            .windowInsetsPadding(WindowInsets.statusBars.only(WindowInsetsSides.Top))
        val columnModifier = if (applyBottomInsets) {
            baseModifier.windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
        } else {
            baseModifier
        }
        Column(
            modifier = columnModifier,
            content = content,
        )
    }
}

@Composable
fun DeskPeerMark(size: Dp = 44.dp, modifier: Modifier = Modifier) {
    val p = LocalDeskPeerPalette.current
    val shape = RoundedCornerShape(percent = 24)
    val borderWidth = maxOf(1.dp, size * 0.028f)
    val borderColor = if (p.dark) Color(0xFFE8DFCE) else Color(0xFFD5CCB9)
    Box(
        modifier = modifier
            .size(size)
            .clip(shape)
            .background(Color(0xFFFDF9EE), shape)
            .border(borderWidth, borderColor, shape),
        contentAlignment = Alignment.Center,
    ) {
        Image(
            painter = painterResource(R.drawable.ic_launcher_foreground),
            contentDescription = null,
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer(scaleX = 1.32f, scaleY = 1.32f),
        )
    }
}

@Composable
fun BrandLockup(
    modifier: Modifier = Modifier,
    compact: Boolean = false,
) {
    val p = LocalDeskPeerPalette.current
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(9.dp),
    ) {
        DeskPeerMark(if (compact) 28.dp else 32.dp)
        Column {
            Text(
                text = "DeskPeer",
                color = p.textPrimary,
                fontWeight = FontWeight.SemiBold,
                fontSize = if (compact) 16.sp else 18.sp,
                letterSpacing = (-0.2).sp,
            )
            if (!compact) {
                Text(
                    text = "12T OPTICAL",
                    color = p.accent,
                    fontWeight = FontWeight.Bold,
                    fontSize = 9.5.sp,
                    letterSpacing = 1.2.sp,
                )
            }
        }
    }
}

@Composable
fun PaperPanel(
    modifier: Modifier = Modifier,
    padding: Dp = 18.dp,
    highlighted: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val reduced = rememberN4ReducedMotion()
    val shape = RoundedCornerShape(18.dp)
    val borderColor by animateColorAsState(
        targetValue = if (highlighted) p.accentBorder else p.border,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_panel_border",
    )
    val bgColor by animateColorAsState(
        targetValue = if (highlighted) p.surfaceAlt else p.surface,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_panel_bg",
    )
    Surface(
        modifier = modifier
            .clip(shape)
            .border(1.dp, borderColor, shape)
            .animateContentSize(N4Motion.softSpring(reduced)),
        shape = shape,
        color = bgColor,
        contentColor = p.textPrimary,
        shadowElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.padding(padding),
            content = content,
        )
    }
}

@Composable
fun PrimaryActionButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    loading: Boolean = false,
    icon: ImageVector? = null,
) {
    val p = LocalDeskPeerPalette.current
    val reduced = rememberN4ReducedMotion()
    val shape = RoundedCornerShape(14.dp)
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed && enabled && !loading) N4MotionTokensGen.PRESS_SCALE else 1f,
        animationSpec = N4Motion.snappySpring(reduced),
        label = "12t_primary_scale",
    )
    val bg by animateColorAsState(
        targetValue = if (enabled) p.accent else p.surfaceAlt,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_primary_bg",
    )
    val fg by animateColorAsState(
        targetValue = if (enabled) p.accentText else p.textMuted,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_primary_fg",
    )
    Row(
        modifier = modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = 48.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(shape)
            .background(bg)
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                enabled = enabled && !loading,
                role = Role.Button,
                onClick = onClick,
            )
            .semantics { contentDescription = text }
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (loading) {
            CircularProgressIndicator(
                modifier = Modifier.size(19.dp),
                color = fg,
                strokeWidth = 2.dp,
            )
            Spacer(Modifier.size(9.dp))
        } else if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(19.dp))
            Spacer(Modifier.size(8.dp))
        }
        Text(
            text = text,
            color = fg,
            fontWeight = FontWeight.SemiBold,
            fontSize = 14.5.sp,
            textAlign = TextAlign.Center,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
fun SecondaryActionButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    icon: ImageVector? = null,
) {
    val p = LocalDeskPeerPalette.current
    val reduced = rememberN4ReducedMotion()
    val shape = RoundedCornerShape(14.dp)
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed && enabled) N4MotionTokensGen.PRESS_SCALE else 1f,
        animationSpec = N4Motion.snappySpring(reduced),
        label = "12t_secondary_scale",
    )
    val fg by animateColorAsState(
        targetValue = if (enabled) p.textPrimary else p.textMuted,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_secondary_fg",
    )
    Row(
        modifier = modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = 48.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(shape)
            .border(1.dp, p.controlBorder.copy(alpha = 0.65f), shape)
            .background(p.surfaceAlt)
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                enabled = enabled,
                role = Role.Button,
                onClick = onClick,
            )
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = p.accent, modifier = Modifier.size(18.dp))
            Spacer(Modifier.size(8.dp))
        }
        Text(
            text = text,
            color = fg,
            fontWeight = FontWeight.Medium,
            fontSize = 14.sp,
            textAlign = TextAlign.Center,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
fun DeskPeerTextField(
    value: String,
    onValueChange: (String) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isError: Boolean = false,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    minLines: Int = 1,
    maxLines: Int = 1,
    trailingIcon: (@Composable () -> Unit)? = null,
) {
    val p = LocalDeskPeerPalette.current
    OutlinedTextField(
        value = value,
        onValueChange = onValueChange,
        modifier = modifier.fillMaxWidth(),
        enabled = enabled,
        isError = isError,
        label = { Text(label) },
        singleLine = maxLines == 1,
        minLines = minLines,
        maxLines = maxLines,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        visualTransformation = visualTransformation,
        trailingIcon = trailingIcon,
        textStyle = LocalTextStyle.current.copy(color = p.textPrimary),
        shape = RoundedCornerShape(13.dp),
        colors = OutlinedTextFieldDefaults.colors(
            focusedContainerColor = p.surfaceAlt,
            unfocusedContainerColor = p.surfaceAlt,
            disabledContainerColor = p.surface,
            errorContainerColor = p.surfaceAlt,
            focusedBorderColor = p.accent,
            unfocusedBorderColor = p.controlBorder,
            disabledBorderColor = p.border,
            errorBorderColor = p.danger,
            focusedLabelColor = p.accent,
            unfocusedLabelColor = p.textSecondary,
            cursorColor = p.accent,
            focusedTextColor = p.textPrimary,
            unfocusedTextColor = p.textPrimary,
            disabledTextColor = p.textMuted,
        ),
    )
}

@Composable
fun FieldError(text: String?) {
    val p = LocalDeskPeerPalette.current
    val reduced = rememberN4ReducedMotion()
    AnimatedVisibility(
        visible = !text.isNullOrBlank(),
        enter = fadeIn(N4Motion.feedbackTween(reduced)) + expandVertically(N4Motion.softSpring(reduced)),
        exit = fadeOut(N4Motion.feedbackTween(reduced)) + shrinkVertically(N4Motion.feedbackTween(reduced)),
    ) {
        Text(
            text = text.orEmpty(),
            color = p.danger,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.padding(top = 6.dp, start = 4.dp),
        )
    }
}

@Composable
fun TopBackBar(
    title: String,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
    trailing: (@Composable () -> Unit)? = null,
) {
    val p = LocalDeskPeerPalette.current
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(52.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (onBack != null) {
            IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                Icon(Icons.AutoMirrored.Outlined.ArrowBack, contentDescription = stringResource(R.string.accessibility_back), tint = p.textPrimary)
            }
        }
        Text(
            title,
            color = p.textPrimary,
            style = MaterialTheme.typography.titleLarge,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        trailing?.invoke()
    }
}

@Composable
fun StatusPill(
    text: String,
    color: Color,
    modifier: Modifier = Modifier,
) {
    val reduced = rememberN4ReducedMotion()
    val animColor by animateColorAsState(
        targetValue = color,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "12t_status_pill_color",
    )
    Row(
        modifier = modifier
            .clip(CircleShape)
            .background(animColor.copy(alpha = 0.14f))
            .border(1.dp, animColor.copy(alpha = 0.35f), CircleShape)
            .padding(horizontal = 10.dp, vertical = 5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(
            Modifier
                .size(6.dp)
                .clip(CircleShape)
                .background(animColor),
        )
        Text(
            text = text,
            color = animColor,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
fun SectionLabel(text: String, modifier: Modifier = Modifier) {
    val p = LocalDeskPeerPalette.current
    Text(
        text = text,
        modifier = modifier,
        color = p.textMuted,
        style = MaterialTheme.typography.labelMedium,
        fontWeight = FontWeight.SemiBold,
    )
}

@Composable
fun BootScreen(message: String) {
    val p = LocalDeskPeerPalette.current
    PaperBackground {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(32.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            DeskPeerMark(58.dp)
            Spacer(Modifier.height(18.dp))
            Text(
                "DeskPeer",
                color = p.textPrimary,
                fontWeight = FontWeight.SemiBold,
                fontSize = 21.sp,
            )
            Spacer(Modifier.height(20.dp))
            CircularProgressIndicator(
                modifier = Modifier.size(24.dp),
                color = p.accent,
                strokeWidth = 2.dp,
            )
            Spacer(Modifier.height(16.dp))
            Text(
                message,
                color = p.textSecondary,
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
            )
        }
    }
}
