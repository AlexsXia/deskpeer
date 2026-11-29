package top.syngnat.deskpeer.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowForward
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.OffsetMapping
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.input.TransformedText
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.AppUiState
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.RemoteCodeFormatter
import top.syngnat.deskpeer.ui.components.GlassPanel
import top.syngnat.deskpeer.ui.components.NeonBackground
import top.syngnat.deskpeer.ui.components.PrimaryActionButton
import top.syngnat.deskpeer.ui.components.SectionLabel
import top.syngnat.deskpeer.ui.components.TopBackBar
import top.syngnat.deskpeer.ui.theme.Border
import top.syngnat.deskpeer.ui.theme.ElectricCyan
import top.syngnat.deskpeer.ui.theme.IceBlue
import top.syngnat.deskpeer.ui.theme.Surface1
import top.syngnat.deskpeer.ui.theme.Surface2
import top.syngnat.deskpeer.ui.theme.TextMuted
import top.syngnat.deskpeer.ui.theme.TextPrimary
import top.syngnat.deskpeer.ui.theme.TextSecondary

@Composable
fun GuestCodeScreen(
    uiState: AppUiState,
    onBack: () -> Unit,
    onConnect: (String) -> Unit,
) {
    var codeValue by rememberSaveable(stateSaver = TextFieldValue.Saver) {
        mutableStateOf(TextFieldValue(""))
    }
    val focusRequester = remember { FocusRequester() }
    val focusManager = LocalFocusManager.current

    fun submit() {
        focusManager.clearFocus()
        onConnect(RemoteCodeFormatter.normalize(codeValue.text))
    }

    LaunchedEffect(Unit) {
        focusRequester.requestFocus()
    }

    NeonBackground {
        Column(Modifier.fillMaxWidth().weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 22.dp).imePadding()) {
            Spacer(Modifier.height(8.dp))
            TopBackBar(title = "", onBack = onBack)
            Spacer(Modifier.height(14.dp))
            SectionLabel(stringResource(R.string.guest_eyebrow), Modifier.padding(bottom = 10.dp))
            Text(stringResource(R.string.guest_title), color = TextPrimary, style = MaterialTheme.typography.displayMedium)
            Spacer(Modifier.height(10.dp))
            Text(stringResource(R.string.guest_subtitle), color = TextSecondary, style = MaterialTheme.typography.bodyLarge)
            Spacer(Modifier.height(28.dp))

            GlassPanel(padding = 20.dp) {
                Text(
                    stringResource(R.string.label_remote_code),
                    color = TextSecondary,
                    style = MaterialTheme.typography.labelLarge,
                    modifier = Modifier.padding(start = 4.dp, bottom = 9.dp),
                )
                val interaction = remember { MutableInteractionSource() }
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(78.dp)
                        .background(Surface2.copy(alpha = 0.72f), RoundedCornerShape(18.dp))
                        .border(1.dp, ElectricCyan.copy(alpha = 0.40f), RoundedCornerShape(18.dp))
                        .clickable(interactionSource = interaction, indication = null) { focusRequester.requestFocus() }
                        .padding(horizontal = 16.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    if (codeValue.text.isBlank()) {
                        Text(
                            stringResource(R.string.remote_code_placeholder),
                            color = TextMuted.copy(alpha = 0.6f),
                            fontFamily = FontFamily.Monospace,
                            fontSize = 27.sp,
                            letterSpacing = 2.sp,
                            textAlign = TextAlign.Center,
                        )
                    }
                    BasicTextField(
                        value = codeValue,
                        onValueChange = { value ->
                            val digits = RemoteCodeFormatter.normalize(value.text)
                            val atEnd = value.selection.end >= value.text.length
                            val selection = if (atEnd) TextRange(digits.length) else TextRange(value.selection.end.coerceIn(0, digits.length))
                            codeValue = value.copy(text = digits, selection = selection)
                        },
                        modifier = Modifier.fillMaxWidth().focusRequester(focusRequester).testTag("remote_code_field"),
                        textStyle = TextStyle(
                            color = TextPrimary,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 30.sp,
                            fontWeight = FontWeight.Bold,
                            letterSpacing = 2.5.sp,
                            textAlign = TextAlign.Center,
                        ),
                        singleLine = true,
                        cursorBrush = Brush.verticalGradient(listOf(ElectricCyan, IceBlue)),
                        visualTransformation = RemoteCodeVisualTransformation,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submit() }),
                    )
                }
                Spacer(Modifier.height(10.dp))
                Text(stringResource(R.string.helper_remote_code), color = TextMuted, style = MaterialTheme.typography.bodyMedium)
                Spacer(Modifier.height(22.dp))
                PrimaryActionButton(
                    modifier = Modifier.testTag("connect_now"),
                    text = stringResource(R.string.button_connect_now),
                    onClick = ::submit,
                    enabled = !uiState.busy && RemoteCodeFormatter.normalize(codeValue.text).length == 9,
                    loading = uiState.busy,
                    icon = Icons.Outlined.ArrowForward,
                )
            }

            Spacer(Modifier.height(20.dp))
            Row(
                modifier = Modifier.fillMaxWidth().background(Surface1.copy(alpha = 0.55f), CircleShape).padding(horizontal = 14.dp, vertical = 11.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.Lock, contentDescription = null, tint = TextMuted, modifier = Modifier.size(14.dp))
                Spacer(Modifier.size(7.dp))
                Text(stringResource(R.string.guest_privacy), color = TextMuted, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center)
            }
            Spacer(Modifier.height(36.dp))
        }
    }
}

private object RemoteCodeVisualTransformation : VisualTransformation {
    override fun filter(text: AnnotatedString): TransformedText {
        val raw = RemoteCodeFormatter.normalize(text.text)
        val formatted = RemoteCodeFormatter.format(raw)
        val mapping = object : OffsetMapping {
            override fun originalToTransformed(offset: Int): Int =
                RemoteCodeFormatter.originalToTransformed(raw, offset)

            override fun transformedToOriginal(offset: Int): Int =
                RemoteCodeFormatter.transformedToOriginal(raw, offset)
        }
        return TransformedText(AnnotatedString(formatted), mapping)
    }
}
