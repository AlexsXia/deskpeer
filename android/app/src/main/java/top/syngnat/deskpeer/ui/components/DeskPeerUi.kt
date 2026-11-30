package top.syngnat.deskpeer.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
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
import top.syngnat.deskpeer.ui.theme.Clay
import top.syngnat.deskpeer.ui.theme.Ink
import top.syngnat.deskpeer.ui.theme.InkMuted
import top.syngnat.deskpeer.ui.theme.InkSecondary
import top.syngnat.deskpeer.ui.theme.Moss
import top.syngnat.deskpeer.ui.theme.MossInk
import top.syngnat.deskpeer.ui.theme.Paper
import top.syngnat.deskpeer.ui.theme.PaperLine
import top.syngnat.deskpeer.ui.theme.PaperRaised
import top.syngnat.deskpeer.ui.theme.PaperSunken

@Composable
fun PaperBackground(
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    Box(modifier.fillMaxSize().background(Paper)) {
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
        val s = this.size.width
        val corner = CornerRadius(s * 0.25f, s * 0.25f)
        drawRoundRect(
            color = PaperRaised,
            cornerRadius = corner,
        )
        drawRoundRect(
            color = MossInk,
            cornerRadius = corner,
            style = Stroke(width = maxOf(1.dp.toPx(), s * 0.036f)),
        )
        drawRoundRect(
            color = Paper,
            topLeft = Offset(s * 0.21f, s * 0.25f),
            size = Size(s * 0.58f, s * 0.39f),
            cornerRadius = CornerRadius(s * 0.06f, s * 0.06f),
        )
        val monitorPath = Path().apply {
            moveTo(s * 0.53f, s * 0.65f)
            lineTo(s * 0.27f, s * 0.65f)
            quadraticTo(s * 0.20f, s * 0.65f, s * 0.20f, s * 0.58f)
            lineTo(s * 0.20f, s * 0.31f)
            quadraticTo(s * 0.20f, s * 0.24f, s * 0.27f, s * 0.24f)
            lineTo(s * 0.73f, s * 0.24f)
            quadraticTo(s * 0.80f, s * 0.24f, s * 0.80f, s * 0.31f)
            lineTo(s * 0.80f, s * 0.45f)
        }
        drawPath(
            path = monitorPath,
            color = Moss,
            style = Stroke(
                width = s * 0.082f,
                cap = StrokeCap.Round,
                join = StrokeJoin.Round,
            ),
        )
        drawLine(
            color = Moss,
            start = Offset(s * 0.38f, s * 0.76f),
            end = Offset(s * 0.60f, s * 0.76f),
            strokeWidth = s * 0.075f,
            cap = StrokeCap.Round,
        )
        drawCircle(
            color = Clay,
            radius = s * 0.038f,
            center = Offset(s * 0.31f, s * 0.35f),
        )
        val cursorPath = Path().apply {
            moveTo(s * 0.58f, s * 0.48f)
            lineTo(s * 0.80f, s * 0.59f)
            lineTo(s * 0.715f, s * 0.612f)
            lineTo(s * 0.78f, s * 0.69f)
            lineTo(s * 0.745f, s * 0.72f)
            lineTo(s * 0.68f, s * 0.642f)
            lineTo(s * 0.64f, s * 0.705f)
            close()
        }
        drawPath(path = cursorPath, color = Ink)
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
        horizontalArrangement = Arrangement.spacedBy(9.dp),
    ) {
        DeskPeerMark(if (compact) 28.dp else 32.dp)
        Text(
            text = "DeskPeer",
            color = Ink,
            fontWeight = FontWeight.SemiBold,
            fontSize = if (compact) 16.sp else 18.sp,
            letterSpacing = (-0.2).sp,
        )
    }
}

@Composable
fun PaperPanel(
    modifier: Modifier = Modifier,
    padding: Dp = 18.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    val shape = RoundedCornerShape(18.dp)
    Surface(
        modifier = modifier
            .clip(shape)
            .border(1.dp, PaperLine, shape),
        shape = shape,
        color = PaperRaised,
        contentColor = Ink,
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
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(50.dp)
            .clip(shape)
            .background(if (enabled) Moss else PaperSunken)
            .clickable(
                enabled = enabled && !loading,
                role = Role.Button,
                onClick = onClick,
            )
            .semantics { contentDescription = text }
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (loading) {
            CircularProgressIndicator(
                modifier = Modifier.size(19.dp),
                color = PaperRaised,
                strokeWidth = 2.dp,
            )
            Spacer(Modifier.size(9.dp))
        } else if (icon != null) {
            Icon(icon, contentDescription = null, tint = PaperRaised, modifier = Modifier.size(19.dp))
            Spacer(Modifier.size(8.dp))
        }
        Text(
            text = text,
            color = if (enabled) PaperRaised else InkMuted,
            fontWeight = FontWeight.SemiBold,
            fontSize = 14.5.sp,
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
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(48.dp)
            .clip(shape)
            .border(1.dp, PaperLine, shape)
            .background(PaperRaised)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = Moss, modifier = Modifier.size(18.dp))
            Spacer(Modifier.size(8.dp))
        }
        Text(text, color = if (enabled) Ink else InkMuted, fontWeight = FontWeight.Medium, fontSize = 14.sp)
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
        textStyle = LocalTextStyle.current.copy(color = Ink),
        shape = RoundedCornerShape(13.dp),
        colors = OutlinedTextFieldDefaults.colors(
            focusedContainerColor = PaperRaised,
            unfocusedContainerColor = PaperRaised,
            disabledContainerColor = PaperSunken,
            errorContainerColor = PaperRaised,
            focusedBorderColor = Moss,
            unfocusedBorderColor = PaperLine,
            disabledBorderColor = PaperLine,
            errorBorderColor = MaterialTheme.colorScheme.error,
            focusedLabelColor = Moss,
            unfocusedLabelColor = InkSecondary,
            cursorColor = Moss,
            focusedTextColor = Ink,
            unfocusedTextColor = Ink,
            disabledTextColor = InkMuted,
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
            .height(52.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(onClick = onBack, modifier = Modifier.size(40.dp)) {
            Icon(Icons.Outlined.ArrowBack, contentDescription = stringResource(R.string.accessibility_back), tint = Ink)
        }
        Text(
            title,
            color = Ink,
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
            .padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(7.dp),
    ) {
        Box(
            Modifier
                .size(6.dp)
                .clip(CircleShape)
                .background(color),
        )
        Text(text, color = if (color == Moss) MossInk else color, style = MaterialTheme.typography.labelMedium)
    }
}

@Composable
fun SectionLabel(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text,
        modifier = modifier,
        color = InkMuted,
        style = MaterialTheme.typography.labelMedium,
        fontWeight = FontWeight.SemiBold,
    )
}

@Composable
fun BootScreen(message: String) {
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
                color = Ink,
                fontWeight = FontWeight.SemiBold,
                fontSize = 21.sp,
            )
            Spacer(Modifier.height(20.dp))
            CircularProgressIndicator(
                modifier = Modifier.size(24.dp),
                color = Moss,
                strokeWidth = 2.dp,
            )
            Spacer(Modifier.height(16.dp))
            Text(
                message,
                color = InkSecondary,
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
            )
        }
    }
}
