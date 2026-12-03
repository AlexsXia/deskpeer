package top.syngnat.deskpeer.core.update

internal fun selectAndroidApkName(assetNames: List<String>, primaryAbi: String): String? {
    if (primaryAbi == "arm64-v8a") {
        assetNames.firstOrNull { it.endsWith("-arm64-v8a.apk") }?.let { return it }
    }
    return assetNames.firstOrNull { it.endsWith("-universal.apk") }
}

internal fun compareUpdateVersions(left: String, right: String): Int {
    val a = versionParts(left)
    val b = versionParts(right)
    for (index in 0 until maxOf(a.size, b.size)) {
        val diff = (a.getOrElse(index) { 0 }).compareTo(b.getOrElse(index) { 0 })
        if (diff != 0) return diff
    }
    return 0
}

private fun versionParts(value: String): List<Int> =
    value.trim().removePrefix("v").substringBefore('+').split('.', '-').map { it.toIntOrNull() ?: 0 }

private val MARKDOWN_LINK_REGEX = Regex("\\[([^\\]]+)]\\(([^)]+)\\)")
private val MARKDOWN_HEADING_REGEX = Regex("^#{1,6}\\s+")
private val MARKDOWN_BULLET_REGEX = Regex("^[-*]\\s+")

internal fun formatReleaseNotes(raw: String): String {
    val normalized = raw.replace("\r\n", "\n").replace('\r', '\n').trim()
    if (normalized.isEmpty()) return ""
    val cleanedLines = normalized.lines().map { line ->
        var text = line.trimEnd()
        val trimmedStart = text.trimStart()
        val indent = text.length - trimmedStart.length
        var content = trimmedStart
            .replace(MARKDOWN_HEADING_REGEX, "")
            .replace(MARKDOWN_BULLET_REGEX, "• ")
        content = content
            .replace(MARKDOWN_LINK_REGEX, "$1")
            .replace("**", "")
            .replace("__", "")
            .replace("`", "")
        if (indent > 0 && content.isNotBlank()) "  $content" else content
    }
    val collapsed = mutableListOf<String>()
    var blankRun = 0
    for (line in cleanedLines) {
        if (line.isBlank()) {
            blankRun++
            if (blankRun <= 1) collapsed += ""
        } else {
            blankRun = 0
            collapsed += line
        }
    }
    return collapsed.joinToString("\n").trim()
}
