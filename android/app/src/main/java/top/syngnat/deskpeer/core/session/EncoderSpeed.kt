package top.syngnat.deskpeer.core.session

/**
 * Software-encoder speed preset sent in `video.settings.encoder_speed` and
 * reported back by the agent in `video.status.video.encoder_speed_active`.
 *
 * [AUTO] omits the wire field so older agents stay unaffected and newer agents
 * pick by host CPU performance and step down automatically if encoding falls behind.
 */
enum class EncoderSpeed(val wireValue: String?) {
    AUTO(null),
    QUALITY("quality"),
    BALANCED("balanced"),
    FAST("fast"),
    ;

    companion object {
        const val PREF_KEY = "encoder_speed"

        fun fromWire(value: String?): EncoderSpeed = when (value?.trim()?.lowercase()) {
            "quality" -> QUALITY
            "balanced" -> BALANCED
            "fast" -> FAST
            else -> AUTO
        }

        /** Parses an agent-reported active level; returns null when absent/auto/unknown. */
        fun fromWireActive(value: String?): EncoderSpeed? = when (value?.trim()?.lowercase()) {
            "quality" -> QUALITY
            "balanced" -> BALANCED
            "fast" -> FAST
            else -> null
        }
    }
}
