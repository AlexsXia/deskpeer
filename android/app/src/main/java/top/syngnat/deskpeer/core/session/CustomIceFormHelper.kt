package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.CustomIceConstants
import top.syngnat.deskpeer.core.model.CustomIceRequest
import top.syngnat.deskpeer.core.model.CustomIceResponse
import top.syngnat.deskpeer.core.model.CustomTurnNodeInput
import top.syngnat.deskpeer.core.model.CustomTurnNodeView
import java.util.Locale
import java.util.UUID
import kotlin.math.roundToInt

private const val CUSTOM_TURN_MIN_KBPS = 1_000
private const val CUSTOM_TURN_MAX_KBPS = 1_000_000

data class CustomTurnNodeDraft(
    val id: String = UUID.randomUUID().toString(),
    val address: String = "",
    val hostHint: String = "",
    val label: String = "",
    val maxMbpsText: String = "",
    val authType: String = CustomIceConstants.AUTH_SECRET,
    val authSecret: String = "",
    val hasSavedSecret: Boolean = false,
    val username: String = "",
    val password: String = "",
    val hasSavedPassword: Boolean = false,
) {
    fun displayName(): String {
        val trimmedLabel = label.trim()
        if (trimmedLabel.isNotEmpty()) return trimmedLabel
        val hint = hostHint.trim()
        if (hint.isNotEmpty()) return hint
        return extractAddressHostHint(address).ifEmpty { address.trim() }
    }

    fun resolvedMaxKbps(): Int? = parseBandwidthMbpsToKbps(maxMbpsText)

    val hasUneditedSavedCredential: Boolean
        get() = (authType == CustomIceConstants.AUTH_SECRET && hasSavedSecret && authSecret.isBlank()) ||
            (authType == CustomIceConstants.AUTH_STATIC && hasSavedPassword && password.isBlank())
}

val CUSTOM_ICE_MODE_KEYS = listOf(
    CustomIceConstants.MODE_OFF,
    CustomIceConstants.MODE_CUSTOM_ONLY,
    CustomIceConstants.MODE_MERGE,
)

val CUSTOM_TURN_AUTH_KEYS = listOf(
    CustomIceConstants.AUTH_SECRET,
    CustomIceConstants.AUTH_STATIC,
)

fun normalizeCustomIceMode(raw: String?): String = when (raw?.trim()?.lowercase()) {
    CustomIceConstants.MODE_CUSTOM_ONLY -> CustomIceConstants.MODE_CUSTOM_ONLY
    CustomIceConstants.MODE_MERGE -> CustomIceConstants.MODE_MERGE
    else -> CustomIceConstants.MODE_OFF
}

fun normalizeCustomAuthType(raw: String?): String = when (raw?.trim()?.lowercase()) {
    CustomIceConstants.AUTH_STATIC -> CustomIceConstants.AUTH_STATIC
    else -> CustomIceConstants.AUTH_SECRET
}

fun customTurnNodeDraftsFrom(response: CustomIceResponse): List<CustomTurnNodeDraft> {
    return response.turnNodes.mapIndexed { idx, view ->
        CustomTurnNodeDraft(
            id = view.host.trim().ifEmpty { "node-$idx" },
            address = editableAddressForTurnNodeView(view),
            hostHint = view.host.trim(),
            label = view.label.trim(),
            maxMbpsText = formatKbpsAsMbpsInput(view.maxKbps),
            authType = normalizeCustomAuthType(view.authType),
            authSecret = "",
            hasSavedSecret = view.hasSecret,
            username = view.username.trim(),
            password = "",
            hasSavedPassword = view.hasPassword,
        )
    }
}

fun editableAddressForTurnNodeView(view: CustomTurnNodeView): String {
    val host = view.host.trim()
    val cleanUrls = view.urls.mapNotNull { it.trim().takeIf(String::isNotEmpty) }
    if (cleanUrls.isEmpty()) return host
    if (host.isNotEmpty() && cleanUrls.size == 2) {
        val hostPart = if (':' in host && !host.startsWith("[")) "[$host]" else host
        val defaultUdp = "turn:$hostPart:3478?transport=udp"
        val defaultTcp = "turn:$hostPart:3478?transport=tcp"
        if (cleanUrls[0].equals(defaultUdp, ignoreCase = true) &&
            cleanUrls[1].equals(defaultTcp, ignoreCase = true)
        ) {
            return host
        }
    }
    return cleanUrls.joinToString(", ")
}

fun parseStunUrlsInput(raw: String): List<String> {
    return splitAddressTokens(raw).distinct()
}

fun splitAddressTokens(raw: String): List<String> {
    return raw.split(',', ';', '\n', '\r')
        .map { it.trim() }
        .filter { it.isNotEmpty() }
}

/**
 * Parses an optional Mbps bandwidth input string into kbps (`mbps * 1000`).
 * Returns `0` when blank or `0`, `null` when non-numeric or outside `1..1000` Mbps.
 */
fun parseBandwidthMbpsToKbps(raw: String): Int? {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return 0
    val mbps = trimmed.toDoubleOrNull() ?: return null
    if (!mbps.isFinite() || mbps < 0.0) return null
    if (mbps == 0.0) return 0
    val kbps = (mbps * 1000.0).roundToInt()
    return if (kbps in CUSTOM_TURN_MIN_KBPS..CUSTOM_TURN_MAX_KBPS) kbps else null
}

fun formatKbpsAsMbpsInput(maxKbps: Int): String {
    if (maxKbps <= 0) return ""
    return if (maxKbps % 1000 == 0) {
        (maxKbps / 1000).toString()
    } else {
        String.format(Locale.US, "%.1f", maxKbps / 1000.0)
    }
}

fun formatBandwidthBadge(maxKbps: Int): String? {
    if (maxKbps <= 0) return null
    return if (maxKbps % 1000 == 0) {
        "${maxKbps / 1000} Mbps"
    } else {
        String.format(Locale.US, "%.1f Mbps", maxKbps / 1000.0)
    }
}

fun extractAddressHostHint(address: String): String {
    val first = splitAddressTokens(address).firstOrNull() ?: return ""
    parseTurnUrl(first)?.let { return it.host }
    val withoutQuery = first.substringBefore('?').trim()
    if (withoutQuery.startsWith("[")) {
        val end = withoutQuery.indexOf(']')
        if (end > 1) return normalizeTurnHost(withoutQuery.substring(1, end))
    }
    val colon = withoutQuery.indexOf(':')
    val lastColon = withoutQuery.lastIndexOf(':')
    val hostOnly = if (colon > 0 && colon == lastColon) {
        withoutQuery.substring(0, colon)
    } else {
        withoutQuery
    }
    return normalizeTurnHost(hostOnly).ifEmpty { withoutQuery }
}

fun buildCustomTurnNodeInput(draft: CustomTurnNodeDraft): CustomTurnNodeInput? {
    val tokens = splitAddressTokens(draft.address)
    if (tokens.isEmpty()) return null
    val kbps = parseBandwidthMbpsToKbps(draft.maxMbpsText) ?: return null
    val authType = normalizeCustomAuthType(draft.authType)
    val singleBareHost = tokens.size == 1 && !isTurnIceUrl(tokens[0])
    return CustomTurnNodeInput(
        host = if (singleBareHost) tokens[0] else "",
        label = draft.label.trim(),
        urls = if (singleBareHost) emptyList() else tokens,
        maxKbps = kbps,
        authType = authType,
        authSecret = if (authType == CustomIceConstants.AUTH_SECRET) draft.authSecret.trim() else "",
        username = if (authType == CustomIceConstants.AUTH_STATIC) draft.username.trim() else "",
        password = if (authType == CustomIceConstants.AUTH_STATIC) draft.password.trim() else "",
    )
}

fun buildCustomIceRequest(
    mode: String,
    stunText: String,
    nodes: List<CustomTurnNodeDraft>,
): CustomIceRequest {
    return CustomIceRequest(
        mode = normalizeCustomIceMode(mode),
        stunUrls = parseStunUrlsInput(stunText),
        turnNodes = nodes.mapNotNull(::buildCustomTurnNodeInput),
    )
}

fun upsertCustomTurnNodeDraft(
    nodes: List<CustomTurnNodeDraft>,
    editingId: String?,
    candidate: CustomTurnNodeDraft,
): List<CustomTurnNodeDraft> {
    if (editingId != null && nodes.any { it.id == editingId }) {
        return nodes.map { if (it.id == editingId) candidate.copy(id = editingId) else it }
    }
    return nodes + candidate
}

data class CustomTurnNodeEditorState(
    val editingId: String? = null,
    val address: String = "",
    val hostHint: String = "",
    val label: String = "",
    val mbpsText: String = "",
    val authType: String = CustomIceConstants.AUTH_SECRET,
    val secret: String = "",
    val hasSavedSecret: Boolean = false,
    val username: String = "",
    val password: String = "",
    val hasSavedPassword: Boolean = false,
    val secretVisible: Boolean = false,
) {
    val isEditing: Boolean get() = editingId != null

    companion object {
        fun fromDraft(node: CustomTurnNodeDraft): CustomTurnNodeEditorState = CustomTurnNodeEditorState(
            editingId = node.id,
            address = node.address,
            hostHint = node.hostHint,
            label = node.label,
            mbpsText = node.maxMbpsText,
            authType = node.authType,
            secret = node.authSecret,
            hasSavedSecret = node.hasSavedSecret,
            username = node.username,
            password = node.password,
            hasSavedPassword = node.hasSavedPassword,
            secretVisible = false,
        )
    }
}

sealed class CommitNodeResult {
    data class Success(val nodes: List<CustomTurnNodeDraft>) : CommitNodeResult()
    data object AddressRequired : CommitNodeResult()
    data object BandwidthInvalid : CommitNodeResult()
}

fun commitCustomTurnNodeEditor(
    nodes: List<CustomTurnNodeDraft>,
    editor: CustomTurnNodeEditorState,
): CommitNodeResult {
    val trimmedAddr = editor.address.trim()
    if (trimmedAddr.isEmpty()) return CommitNodeResult.AddressRequired
    if (parseBandwidthMbpsToKbps(editor.mbpsText) == null) return CommitNodeResult.BandwidthInvalid
    val nextHost = extractAddressHostHint(trimmedAddr)
    val sameHost = editor.hostHint.isNotBlank() && nextHost.equals(editor.hostHint, ignoreCase = true)
    val auth = normalizeCustomAuthType(editor.authType)
    val candidate = CustomTurnNodeDraft(
        address = trimmedAddr,
        hostHint = nextHost,
        label = editor.label.trim(),
        maxMbpsText = editor.mbpsText.trim(),
        authType = auth,
        authSecret = if (auth == CustomIceConstants.AUTH_SECRET) editor.secret.trim() else "",
        hasSavedSecret = auth == CustomIceConstants.AUTH_SECRET && editor.hasSavedSecret && sameHost,
        username = if (auth == CustomIceConstants.AUTH_STATIC) editor.username.trim() else "",
        password = if (auth == CustomIceConstants.AUTH_STATIC) editor.password.trim() else "",
        hasSavedPassword = auth == CustomIceConstants.AUTH_STATIC && editor.hasSavedPassword && sameHost,
    )
    return CommitNodeResult.Success(upsertCustomTurnNodeDraft(nodes, editor.editingId, candidate))
}

sealed class PrepareCustomIceSubmitResult {
    data class Ready(val request: CustomIceRequest, val updatedNodes: List<CustomTurnNodeDraft>) : PrepareCustomIceSubmitResult()
    data object BandwidthInvalid : PrepareCustomIceSubmitResult()
    data object ServerRequired : PrepareCustomIceSubmitResult()
}

fun shouldShowCustomIceFields(mode: String): Boolean =
    normalizeCustomIceMode(mode) != CustomIceConstants.MODE_OFF

fun shouldShowCustomIceActions(
    mode: String,
    savedMode: String,
    draftNodes: List<CustomTurnNodeDraft>,
    stunText: String,
): Boolean = !(
    normalizeCustomIceMode(mode) == CustomIceConstants.MODE_OFF &&
        normalizeCustomIceMode(savedMode) == CustomIceConstants.MODE_OFF &&
        draftNodes.isEmpty() &&
        stunText.isBlank()
    )

fun prepareCustomIceSubmit(
    mode: String,
    stunText: String,
    nodes: List<CustomTurnNodeDraft>,
    editor: CustomTurnNodeEditorState,
): PrepareCustomIceSubmitResult {
    val normalizedMode = normalizeCustomIceMode(mode)
    val nodesToSave = if (normalizedMode != CustomIceConstants.MODE_OFF && editor.address.isNotBlank()) {
        when (val committed = commitCustomTurnNodeEditor(nodes, editor)) {
            is CommitNodeResult.Success -> committed.nodes
            CommitNodeResult.BandwidthInvalid -> return PrepareCustomIceSubmitResult.BandwidthInvalid
            CommitNodeResult.AddressRequired -> nodes
        }
    } else {
        nodes
    }
    val req = buildCustomIceRequest(normalizedMode, stunText, nodesToSave)
    if (req.mode != CustomIceConstants.MODE_OFF && req.turnNodes.isEmpty() && req.stunUrls.isEmpty()) {
        return PrepareCustomIceSubmitResult.ServerRequired
    }
    return PrepareCustomIceSubmitResult.Ready(request = req, updatedNodes = nodesToSave)
}
