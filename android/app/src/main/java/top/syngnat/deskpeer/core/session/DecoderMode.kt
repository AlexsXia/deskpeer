package top.syngnat.deskpeer.core.session

enum class DecoderMode(val prefValue: String) {
    AUTO("auto"),
    HARDWARE("hardware"),
    SOFTWARE("software");

    companion object {
        fun fromPref(value: String?, legacyForceSoftware: Boolean = false): DecoderMode {
            return when (value?.trim()?.lowercase()) {
                HARDWARE.prefValue -> HARDWARE
                SOFTWARE.prefValue -> SOFTWARE
                AUTO.prefValue -> AUTO
                else -> if (legacyForceSoftware) SOFTWARE else AUTO
            }
        }
    }
}
