package top.syngnat.deskpeer.core.session

import kotlin.math.min

internal object VideoStatsPolicy {
    fun chooseDecoderOperatingRate(maxSupportedFps: Int?): Int {
        if (maxSupportedFps == null || maxSupportedFps <= 0) {
            return 120
        }
        return min(120, maxSupportedFps).coerceAtLeast(60)
    }

    fun shortDecoderLabel(raw: String?): String? {
        val trimmed = raw?.trim().orEmpty()
        return trimmed.ifEmpty { null }
    }

    fun mergeVideoStatusMetrics(
        current: SessionUiState,
        reportedFps: Int?,
        reportedWidth: Int?,
        reportedHeight: Int?,
    ): SessionUiState {
        // Once live decoded frames are flowing, never let control-channel target FPS/size overwrite measured RTP stats.
        val nextFps = if (current.videoFrameSeen && current.fps != null) {
            current.fps
        } else {
            reportedFps?.takeIf { it > 0 } ?: current.fps
        }
        val nextWidth = if (current.videoFrameSeen && (current.frameWidth ?: 0) > 0) {
            current.frameWidth
        } else {
            reportedWidth?.takeIf { it > 0 } ?: current.frameWidth
        }
        val nextHeight = if (current.videoFrameSeen && (current.frameHeight ?: 0) > 0) {
            current.frameHeight
        } else {
            reportedHeight?.takeIf { it > 0 } ?: current.frameHeight
        }
        return current.copy(
            fps = nextFps,
            frameWidth = nextWidth,
            frameHeight = nextHeight,
        )
    }
}
