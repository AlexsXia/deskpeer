package top.syngnat.deskpeer.ui.components

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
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
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowBack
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
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.theme.Border
import top.syngnat.deskpeer.ui.theme.Carbon
import top.syngnat.deskpeer.ui.theme.CarbonSoft
import top.syngnat.deskpeer.ui.theme.ElectricCyan
import top.syngnat.deskpeer.ui.theme.IceBlue
import top.syngnat.deskpeer.ui.theme.Success
import top.syngnat.deskpeer.ui.theme.Surface1
import top.syngnat.deskpeer.ui.theme.Surface2
import top.syngnat.deskpeer.ui.theme.TextMuted
import top.syngnat.deskpeer.ui.theme.TextPrimary
import top.syngnat.deskpeer.ui.theme.TextSecondary
import top.syngnat.deskpeer.ui.theme.Violet

@Composable
fun NeonBackground(
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(
                Brush.verticalGradient(
                    colors = listOf(Carbon, CarbonSoft, Carbon),
                ),
            ),
    ) {
        Canvas(Modifier.fillMaxSize()) {
            val grid = 44.dp.toPx()
            var x = 0f
            while (x < size.width) {
                drawLine(Color.White.copy(alpha = 0.018f), Offset(x, 0f), Offset(x, size.height), 1f)
                x += grid
            }
            var y = 0f
            while (y < size.height) {
                drawLine(Color.White.copy(alpha = 0.014f), Offset(0f, y), Offset(size.width, y), 1f)
                y += grid
            }
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(Violet.copy(alpha = 0.20f), Color.Transparent),
                    center = Offset(size.width * 0.9f, size.height * 0.05f),
                    radius = size.maxDimension * 0.52f,
                ),
                radius = size.maxDimension * 0.52f,
                center = Offset(size.width * 0.9f, size.height * 0.05f),
            )
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(ElectricCyan.copy(alpha = 0.10f), Color.Transparent),
                    center = Offset(size.width * 0.06f, size.height * 0.72f),
                    radius = size.maxDimension * 0.45f,
                ),
                radius = size.maxDimension * 0.45f,
                center = Offset(size.width * 0.06f, size.height * 0.72f),
            )
        }
        Column(
            modifier = Modifier
                .fillMaxSize()
                .windowInsetsPadding(WindowInsets.statusBars.only(WindowInsetsSides.Top))
                .windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom)),
            content = content,
        )
    }
}

@Composable
fun DeskPeerMark(size: Dp = 44.dp, modifier: Modifier = Modifier) {
    Canvas(modifier = modifier.size(size)) {
        val corner = CornerRadius(this.size.width * 0.28f, this.size.width * 0.28f)
        drawRoundRect(
            brush = Brush.linearGradient(listOf(IceBlue, Violet, ElectricCyan)),
            cornerRadius = corner,
        )
        val inset = this.size.width * 0.22f
        val lineWidth = this.size.width * 0.075f
        drawRoundRect(
            color = Color.White.copy(alpha = 0.94f),
            topLeft = Offset(inset, inset * 1.05f),
            size = Size(this.size.width - inset * 2f, this.size.height - inset * 2.2f),
            cornerRadius = CornerRadius(this.size.width * 0.1f),
            style = Stroke(width = lineWidth),
        )
        drawLine(
            color = Color.White.copy(alpha = 0.9f),
            start = Offset(this.size.width * 0.37f, this.size.height * 0.5f),
            end = Offset(this.size.width * 0.63f, this.size.height * 0.5f),
            strokeWidth = lineWidth,
        )
        drawCircle(
            color = Carbon.copy(alpha = 0.9f),
            radius = this.size.width * 0.06f,
            center = center,
        )
    }
}

@Composable
fun BrandLockup(
    modifier: Modifier = Modifier,
    compact: Boolean = false,
) {
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        DeskPeerMark(if (compact) 34.dp else 48.dp)
        Column {
            Text(
                text = "DESKPEER",
                color = TextPrimary,
                fontWeight = FontWeight.Black,
                fontSize = if (compact) 16.sp else 20.sp,
                letterSpacing = 1.5.sp,
            )
            Text(
                text = "REMOTE",
                color = ElectricCyan,
                style = MaterialTheme.typography.labelMedium,
                letterSpacing = 3.sp,
            )
        }
    }
}

@Composable
fun GlassPanel(
    modifier: Modifier = Modifier,
    padding: Dp = 22.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    val shape = RoundedCornerShape(26.dp)
    Surface(
        modifier = modifier
            .clip(shape)
            .border(
                1.dp,
                Brush.linearGradient(
                    listOf(
                        Color.White.copy(alpha = 0.13f),
                        Border.copy(alpha = 0.55f),
                        ElectricCyan.copy(alpha = 0.12f),
                    ),
                ),
                shape,
            ),
        shape = shape,
        color = Surface1.copy(alpha = 0.86f),
        shadowElevation = 16.dp,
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
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val shape = RoundedCornerShape(17.dp)
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(56.dp)
            .scale(if (pressed && enabled) 0.985f else 1f)
            .clip(shape)
            .background(
                if (enabled) {
                    Brush.horizontalGradient(listOf(ElectricCyan, IceBlue, Violet))
                } else {
                    Brush.horizontalGradient(listOf(Surface2, Surface2))
                },
            )
            .clickable(
                enabled = enabled && !loading,
                role = Role.Button,
                interactionSource = interaction,
                indication = null,
                onClick = onClick,
            )
            .semantics { contentDescription = text },
        contentAlignment = Alignment.Center,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(9.dp),
        ) {
            if (loading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(20.dp),
                    color = Carbon,
                    strokeWidth = 2.dp,
                )
            } else if (icon != null) {
                Icon(icon, contentDescription = null, tint = Carbon, modifier = Modifier.size(20.dp))
            }
            Text(
                text = text,
                color = if (enabled) Carbon else TextMuted,
                fontWeight = FontWeight.Bold,
                fontSize = 16.sp,
            )
        }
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
    val shape = RoundedCornerShape(17.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(54.dp)
            .clip(shape)
            .border(1.dp, Border, shape)
            .background(Surface1.copy(alpha = 0.64f))
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = ElectricCyan, modifier = Modifier.size(19.dp))
            Spacer(Modifier.size(8.dp))
        }
        Text(text, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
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
    visualTransformation: VisualTransformation = VisualTransformation.None,
    minLines: Int = 1,
    maxLines: Int = 1,
    trailingIcon: (@Composable () -> Unit)? = null,
) {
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
        visualTransformation = visualTransformation,
        trailingIcon = trailingIcon,
        textStyle = LocalTextStyle.current.copy(color = TextPrimary),
        shape = RoundedCornerShape(16.dp),
        colors = OutlinedTextFieldDefaults.colors(
            focusedContainerColor = Surface1,
            unfocusedContainerColor = Surface1.copy(alpha = 0.72f),
            disabledContainerColor = Surface1.copy(alpha = 0.45f),
            errorContainerColor = Surface1,
            focusedBorderColor = ElectricCyan,
            unfocusedBorderColor = Border,
            disabledBorderColor = Border.copy(alpha = 0.5f),
            errorBorderColor = MaterialTheme.colorScheme.error,
            focusedLabelColor = ElectricCyan,
            unfocusedLabelColor = TextSecondary,
            cursorColor = ElectricCyan,
            focusedTextColor = TextPrimary,
            unfocusedTextColor = TextPrimary,
        ),
    )
}

@Composable
fun FieldError(text: String?) {
    if (text.isNullOrBlank()) return
    Text(
        text = text,
        color = MaterialTheme.colorScheme.error,
        style = MaterialTheme.typography.bodyMedium,
        modifier = Modifier.padding(top = 6.dp, start = 4.dp),
    )
}

@Composable
fun TopBackBar(
    title: String,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    trailing: (@Composable () -> Unit)? = null,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(onClick = onBack) {
            Icon(Icons.Outlined.ArrowBack, contentDescription = stringResource(R.string.accessibility_back), tint = TextPrimary)
        }
        Text(
            title,
            color = TextPrimary,
            style = MaterialTheme.typography.titleLarge,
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
    Row(
        modifier = modifier
            .clip(CircleShape)
            .background(color.copy(alpha = 0.11f))
            .border(1.dp, color.copy(alpha = 0.32f), CircleShape)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(7.dp),
    ) {
        Box(
            Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(color),
        )
        Text(text, color = color, style = MaterialTheme.typography.labelMedium)
    }
}

@Composable
fun SectionLabel(text: String, modifier: Modifier = Modifier) {
    Text(
        text.uppercase(),
        modifier = modifier,
        color = TextMuted,
        style = MaterialTheme.typography.labelMedium,
        letterSpacing = 1.4.sp,
    )
}

@Composable
fun BootScreen(message: String) {
    NeonBackground {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(32.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            val transition = rememberInfiniteTransition(label = "boot")
            val pulse by transition.animateFloat(
                initialValue = 0.92f,
                targetValue = 1.08f,
                animationSpec = infiniteRepeatable(tween(1200), RepeatMode.Reverse),
                label = "pulse",
            )
            DeskPeerMark(76.dp, Modifier.scale(pulse))
            Spacer(Modifier.height(26.dp))
            Text(
                "DESKPEER",
                color = TextPrimary,
                fontWeight = FontWeight.Black,
                letterSpacing = 3.sp,
                fontSize = 22.sp,
            )
            Spacer(Modifier.height(18.dp))
            CircularProgressIndicator(
                modifier = Modifier.size(26.dp),
                color = ElectricCyan,
                strokeWidth = 2.dp,
            )
            Spacer(Modifier.height(16.dp))
            Text(
                message,
                color = TextSecondary,
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
            )
        }
    }
}
