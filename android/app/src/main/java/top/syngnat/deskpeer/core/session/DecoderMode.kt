package top.syngnat.deskpeer.core.session

enum class DecoderMode(val prefValue: String) {
    AUTO("auto"),
    HARDWARE("hardware"),
    SOFTWARE("software");

    companion object {
        val uiChoices: List<DecoderMode> = listOf(HARDWARE, SOFTWARE)

        fun fromPref(value: String?, legacyForceSoftware: Boolean = false): DecoderMode {
            val normalized = value?.trim()?.lowercase()
            return when (normalized) {
                SOFTWARE.prefValue -> SOFTWARE
                HARDWARE.prefValue, AUTO.prefValue -> HARDWARE
                null, "" -> if (legacyForceSoftware) SOFTWARE else HARDWARE
                else -> HARDWARE
            }
        }
    }
}
