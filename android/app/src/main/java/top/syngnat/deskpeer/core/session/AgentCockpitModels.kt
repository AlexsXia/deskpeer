package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.AgentArtifact
import top.syngnat.deskpeer.core.model.AgentAttachment
import top.syngnat.deskpeer.core.model.AgentReviewFinding
import top.syngnat.deskpeer.core.model.Wire

data class AgentArtifactDownload(
    val artifact: AgentArtifact,
    val attachment: AgentAttachment? = null,
    val bytes: ByteArray = ByteArray(0),
    val downloading: Boolean = false,
    val error: String? = null,
) {
    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is AgentArtifactDownload) return false
        return artifact == other.artifact &&
            attachment == other.attachment &&
            bytes.contentEquals(other.bytes) &&
            downloading == other.downloading &&
            error == other.error
    }

    override fun hashCode(): Int {
        var result = artifact.hashCode()
        result = 31 * result + (attachment?.hashCode() ?: 0)
        result = 31 * result + bytes.contentHashCode()
        result = 31 * result + downloading.hashCode()
        result = 31 * result + (error?.hashCode() ?: 0)
        return result
    }
}

enum class AgentSlashCommand(
    val command: String,
    val isLocalAction: Boolean,
) {
    DIFF("/diff", true),
    TEST("/test", false),
    UNDO("/undo", true),
    STATUS("/status", true),
    SCREENSHOT("/screenshot", true),
    REVIEW("/review", true),
    HANDOFF("/handoff", true),
    ;

    companion object {
        fun matching(prefix: String): List<AgentSlashCommand> {
            val clean = prefix.trim().lowercase()
            if (!clean.startsWith("/")) return emptyList()
            val token = clean.substringBefore(' ')
            return entries.filter { it.command.startsWith(token) }
        }
    }
}

enum class AgentToolCategory {
    READ,
    EDIT,
    RUN,
    SEARCH,
    OTHER,
}

data class AgentToolGroup(
    val id: String,
    val category: AgentToolCategory,
    val tools: List<AgentToolCard>,
) {
    val isRunning: Boolean
        get() = tools.any { it.status == AgentToolStatus.RUNNING }

    val hasError: Boolean
        get() = tools.any { it.status == AgentToolStatus.ERROR }
}

fun classifyAgentTool(tool: AgentToolCard): AgentToolCategory {
    val name = tool.name.trim().lowercase()
    return when {
        name.contains("read") || name.contains("view") || name.contains("cat") || name.contains("open") ->
            AgentToolCategory.READ
        name.contains("edit") || name.contains("write") || name.contains("patch") || name.contains("replace") ->
            AgentToolCategory.EDIT
        name.contains("grep") || name.contains("glob") || name.contains("search") || name.contains("find") || name.contains("list") ->
            AgentToolCategory.SEARCH
        name.contains("bash") || name.contains("exec") || name.contains("run") || name.contains("shell") || name.contains("test") || name.contains("cmd") ->
            AgentToolCategory.RUN
        else -> AgentToolCategory.OTHER
    }
}

fun groupAgentTools(tools: List<AgentToolCard>): List<AgentToolGroup> {
    if (tools.isEmpty()) return emptyList()
    val groups = mutableListOf<AgentToolGroup>()
    var currentCategory: AgentToolCategory? = null
    val bucket = mutableListOf<AgentToolCard>()

    fun flush() {
        if (bucket.isEmpty()) return
        val cat = currentCategory ?: AgentToolCategory.OTHER
        groups += AgentToolGroup(
            id = "${cat.name}-${bucket.first().id}",
            category = cat,
            tools = bucket.toList(),
        )
        bucket.clear()
    }

    for (tool in tools) {
        val cat = classifyAgentTool(tool)
        if (cat != currentCategory && bucket.isNotEmpty()) {
            flush()
        }
        currentCategory = cat
        bucket += tool
    }
    flush()
    return groups
}

data class AgentFileRef(
    val raw: String,
    val path: String,
    val line: Int = 1,
)

private val FILE_REF_REGEX = Regex(
    """(?:^|[\s(`"'\[])([A-Za-z0-9_.\-/\\]+?\.[A-Za-z0-9]{1,10})(?::(\d{1,6}))?(?=$|[\s)`"',.\]:;])""",
)

fun extractWorkspaceFileRefs(text: String): List<AgentFileRef> {
    if (text.isBlank()) return emptyList()
    val seen = LinkedHashSet<String>()
    val out = mutableListOf<AgentFileRef>()
    for (match in FILE_REF_REGEX.findAll(text)) {
        val path = match.groupValues[1].trim()
        if (path.startsWith("http://") || path.startsWith("https://") || path.startsWith("v0.")) continue
        if (!path.contains('/') && !path.contains('\\') && path.count { it == '.' } != 1) continue
        val line = match.groupValues[2].toIntOrNull()?.coerceAtLeast(1) ?: 1
        val raw = if (match.groupValues[2].isNotEmpty()) "$path:$line" else path
        if (seen.add(raw)) {
            out += AgentFileRef(raw = raw, path = path, line = line)
        }
        if (out.size >= 12) break
    }
    return out
}

fun buildReviewFixPrompt(findings: List<AgentReviewFinding>): String {
    if (findings.isEmpty()) return ""
    return buildString {
        appendLine("Please fix the following code review findings in the current workspace:")
        findings.forEachIndexed { index, f ->
            val loc = buildString {
                if (f.file.isNotBlank()) {
                    append(f.file)
                    if (f.line > 0) append(":${f.line}")
                }
            }
            append("${index + 1}. [${f.severity.ifBlank { Wire.AGENT_REVIEW_SEVERITY_MEDIUM }}] ${f.title}")
            if (loc.isNotBlank()) append(" ($loc)")
            appendLine()
            if (f.detail.isNotBlank()) appendLine("   Detail: ${f.detail}")
            if (f.suggestion.isNotBlank()) appendLine("   Suggestion: ${f.suggestion}")
        }
    }.trim()
}

fun normalizeApprovalPolicy(raw: String?): String = when (raw?.trim()?.lowercase()) {
    Wire.AGENT_APPROVAL_POLICY_SAFE_AUTO -> Wire.AGENT_APPROVAL_POLICY_SAFE_AUTO
    Wire.AGENT_APPROVAL_POLICY_STRICT -> Wire.AGENT_APPROVAL_POLICY_STRICT
    else -> Wire.AGENT_APPROVAL_POLICY_BALANCED
}
