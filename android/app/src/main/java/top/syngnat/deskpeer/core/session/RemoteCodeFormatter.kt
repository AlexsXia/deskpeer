package top.syngnat.deskpeer.core.session

object RemoteCodeFormatter {
    fun normalize(raw: String): String = raw.filter { it in '0'..'9' }.take(9)

    fun format(raw: String): String = normalize(raw).chunked(3).joinToString("-")

    fun originalToTransformed(raw: String, originalOffset: Int): Int {
        val digits = normalize(raw)
        val formattedLength = format(digits).length
        val bounded = originalOffset.coerceIn(0, digits.length)
        return (bounded + bounded / 3).coerceIn(0, formattedLength)
    }

    fun transformedToOriginal(raw: String, transformedOffset: Int): Int {
        val formatted = format(raw)
        return formatted.take(transformedOffset.coerceIn(0, formatted.length)).count { it in '0'..'9' }
    }
}
