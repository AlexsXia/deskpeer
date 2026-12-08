package org.webrtc

import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaCodecList
import android.media.MediaCrypto
import android.media.MediaFormat
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.view.Surface
import top.syngnat.deskpeer.core.session.VideoStatsPolicy
import java.nio.ByteBuffer

/**
 * Drop-in replacement for [DefaultVideoDecoderFactory] that configures hardware
 * [MediaCodec] video decoders with real-time priority, high operating rate, and
 * API 30+ low-latency decode hints while falling back automatically to safe
 * defaults if a vendor codec rejects those keys.
 */
class LowLatencyDefaultVideoDecoderFactory(
    sharedContext: EglBase.Context?,
) : VideoDecoderFactory {
    private val hardwareFactory: VideoDecoderFactory = LowLatencyHardwareVideoDecoderFactory(sharedContext)
    private val softwareFactory: VideoDecoderFactory = SoftwareVideoDecoderFactory()
    private val platformSoftwareFactory: VideoDecoderFactory = PlatformSoftwareVideoDecoderFactory(sharedContext)

    override fun createDecoder(info: VideoCodecInfo): VideoDecoder? {
        val software = softwareFactory.createDecoder(info) ?: platformSoftwareFactory.createDecoder(info)
        val hardware = hardwareFactory.createDecoder(info)
        if (hardware != null && software != null) {
            return VideoDecoderFallback(software, hardware)
        }
        return hardware ?: software
    }

    override fun getSupportedCodecs(): Array<VideoCodecInfo> {
        val supported = linkedSetOf<VideoCodecInfo>()
        supported.addAll(softwareFactory.supportedCodecs)
        supported.addAll(hardwareFactory.supportedCodecs)
        supported.addAll(platformSoftwareFactory.supportedCodecs)
        return supported.toTypedArray()
    }
}

class LowLatencyHardwareVideoDecoderFactory(
    private val sharedContext: EglBase.Context?,
) : VideoDecoderFactory {
    private val stockFactory = HardwareVideoDecoderFactory(sharedContext)
    private val codecList by lazy { MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos }

    override fun getSupportedCodecs(): Array<VideoCodecInfo> = stockFactory.supportedCodecs.filter { info ->
        val type = runCatching { VideoCodecMimeType.valueOf(info.name) }.getOrNull()
        type != null && findHardwareCodecForType(type) != null
    }.toTypedArray()

    override fun createDecoder(info: VideoCodecInfo): VideoDecoder? = createHardwareDecoder(info)

    internal fun createHardwareDecoder(info: VideoCodecInfo): VideoDecoder? {
        val mimeType = runCatching { VideoCodecMimeType.valueOf(info.name) }.getOrNull() ?: return null
        val codecInfo = findHardwareCodecForType(mimeType) ?: return null
        val caps = runCatching { codecInfo.getCapabilitiesForType(mimeType.mimeType()) }.getOrNull()
            ?: return null
        val colorFormat = MediaCodecUtils.selectColorFormat(MediaCodecUtils.DECODER_COLOR_FORMATS, caps)
            ?: return null
        return AndroidVideoDecoder(
            LowLatencyMediaCodecWrapperFactory(),
            codecInfo.name,
            mimeType,
            colorFormat,
            sharedContext,
        )
    }

    private fun supportsDeskPeerProfile(
        type: VideoCodecMimeType,
        caps: MediaCodecInfo.CodecCapabilities,
    ): Boolean {
        val profiles = caps.profileLevels.map { it.profile }.toSet()
        if (profiles.isEmpty()) return false
        return when (type) {
            VideoCodecMimeType.VP8 -> profiles.contains(MediaCodecInfo.CodecProfileLevel.VP8ProfileMain)
            VideoCodecMimeType.VP9 -> profiles.contains(MediaCodecInfo.CodecProfileLevel.VP9Profile0)
            VideoCodecMimeType.AV1 ->
                Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q &&
                    profiles.contains(MediaCodecInfo.CodecProfileLevel.AV1ProfileMain8)
            else -> true
        }
    }

    private fun findHardwareCodecForType(type: VideoCodecMimeType): MediaCodecInfo? {
        val candidates = mutableListOf<HardwareDecoderCandidate<MediaCodecInfo>>()
        for (info in codecList) {
            if (info.isEncoder) continue
            if (isSecureDecoderName(info.name)) continue
            if (!MediaCodecUtils.isHardwareAccelerated(info)) continue
            if (!MediaCodecUtils.codecSupportsType(info, type)) continue
            val caps = runCatching { info.getCapabilitiesForType(type.mimeType()) }.getOrNull() ?: continue
            val requiresSecure = runCatching {
                caps.isFeatureRequired(MediaCodecInfo.CodecCapabilities.FEATURE_SecurePlayback)
            }.getOrDefault(false)
            if (requiresSecure) continue
            if (MediaCodecUtils.selectColorFormat(MediaCodecUtils.DECODER_COLOR_FORMATS, caps) == null) continue
            if (!supportsDeskPeerProfile(type, caps)) continue
            val lowLatency = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && runCatching {
                caps.isFeatureSupported(MediaCodecInfo.CodecCapabilities.FEATURE_LowLatency)
            }.getOrDefault(false)
            candidates += HardwareDecoderCandidate(
                name = info.name,
                requiresSecurePlayback = false,
                supportsLowLatency = lowLatency,
                payload = info,
            )
        }
        return selectPreferredHardwareDecoder(candidates)?.payload
    }
}

internal data class HardwareDecoderCandidate<T>(
    val name: String,
    val requiresSecurePlayback: Boolean,
    val supportsLowLatency: Boolean,
    val payload: T,
)

internal fun isSecureDecoderName(codecName: String): Boolean {
    val lower = codecName.trim().lowercase()
    return lower.endsWith(".secure") || lower.contains(".secure.")
}

internal fun <T> selectPreferredHardwareDecoder(
    candidates: List<HardwareDecoderCandidate<T>>,
): HardwareDecoderCandidate<T>? {
    val eligible = candidates.filter { !it.requiresSecurePlayback && !isSecureDecoderName(it.name) }
    return eligible.firstOrNull { it.supportsLowLatency } ?: eligible.firstOrNull()
}

class LowLatencyHardwareOnlyVideoDecoderFactory(
    sharedContext: EglBase.Context?,
) : VideoDecoderFactory {
    private val hardware = LowLatencyHardwareVideoDecoderFactory(sharedContext)

    override fun createDecoder(info: VideoCodecInfo): VideoDecoder? = hardware.createHardwareDecoder(info)

    override fun getSupportedCodecs(): Array<VideoCodecInfo> = hardware.supportedCodecs
}

object HardwareVideoDecodeCapabilities {
    fun supportedCodecs(): Set<String> = runCatching {
        LowLatencyHardwareVideoDecoderFactory(null)
            .supportedCodecs
            .map { it.name.uppercase() }
            .toSet()
    }.getOrDefault(emptySet())
}

private class LowLatencyMediaCodecWrapperFactory(
    private val base: MediaCodecWrapperFactory = MediaCodecWrapperFactoryImpl(),
) : MediaCodecWrapperFactory {
    override fun createByCodecName(name: String): MediaCodecWrapper {
        return LowLatencyMediaCodecWrapper(base, base.createByCodecName(name), name)
    }
}

internal data class DecoderConfigureStage(
    val name: String,
    val includeOperatingRate: Boolean,
    val includeLowLatencyAndPriority: Boolean,
)

internal object LowLatencyFormatPolicy {
    fun chooseResolutionSafeOperatingRate(
        resolutionMaxFps: Int?,
        globalMaxFps: Int?,
    ): Int? {
        val cap = resolutionMaxFps?.takeIf { it > 0 } ?: globalMaxFps?.takeIf { it > 0 }
        if (cap == null) {
            return VideoStatsPolicy.chooseDecoderOperatingRate(null)
        }
        // Respect resolution-specific decoder ceiling (e.g., 4K@30fps or 1440p@60fps)
        // so KEY_OPERATING_RATE does not trigger vendor configure/start rejections.
        return minOf(120, cap).coerceAtLeast(30)
    }

    fun vendorLowLatencyKey(codecName: String): String? {
        val lower = codecName.trim().lowercase()
        return when {
            lower.startsWith("c2.qti.") || lower.startsWith("omx.qcom.") -> "vendor.qti-ext-dec-low-latency.enable"
            lower.startsWith("c2.mtk.") || lower.startsWith("omx.mtk.") -> "vendor.low-latency.enable"
            lower.startsWith("c2.exynos.") || lower.startsWith("omx.exynos.") -> "vendor.rtc-ext-dec-low-latency.enable"
            else -> null
        }
    }

    fun buildConfigureStages(includeOperatingRate: Boolean): List<DecoderConfigureStage> {
        val stages = mutableListOf<DecoderConfigureStage>()
        if (includeOperatingRate) {
            stages += DecoderConfigureStage(
                name = "low-latency+priority+operating-rate",
                includeOperatingRate = true,
                includeLowLatencyAndPriority = true,
            )
        }
        stages += DecoderConfigureStage(
            name = "low-latency+priority",
            includeOperatingRate = false,
            includeLowLatencyAndPriority = true,
        )
        stages += DecoderConfigureStage(
            name = "stock",
            includeOperatingRate = false,
            includeLowLatencyAndPriority = false,
        )
        return stages
    }
}

internal class LowLatencyMediaCodecWrapper(
    private val base: MediaCodecWrapperFactory,
    initialDelegate: MediaCodecWrapper,
    private val codecName: String,
    private val sdkInt: Int = Build.VERSION.SDK_INT,
) : MediaCodecWrapper {
    private data class ConfigureContext(
        val baseFormat: MediaFormat,
        val surface: Surface?,
        val crypto: MediaCrypto?,
        val flags: Int,
        val operatingRate: Int?,
        val supportsLowLatencyFeature: Boolean,
        val vendorLowLatencyKey: String?,
        val stages: List<DecoderConfigureStage>,
    )

    private var delegate: MediaCodecWrapper = initialDelegate
    private var configureContext: ConfigureContext? = null
    private var activeStageIndex = 0

    internal val activeStage: DecoderConfigureStage?
        get() = configureContext?.stages?.getOrNull(activeStageIndex)

    private fun isRecoverableCodecFailure(ex: Exception): Boolean {
        return ex is IllegalArgumentException || ex is IllegalStateException || ex is MediaCodec.CodecException
    }

    private fun buildFormatForStage(ctx: ConfigureContext, stage: DecoderConfigureStage): MediaFormat {
        val format = snapshotBasicVideoFormat(ctx.baseFormat)
        if (!stage.includeLowLatencyAndPriority) {
            return format
        }
        format.setInteger(MediaFormat.KEY_PRIORITY, 0)
        if (sdkInt >= Build.VERSION_CODES.R && ctx.supportsLowLatencyFeature) {
            format.setInteger(MediaFormat.KEY_LOW_LATENCY, 1)
        } else if (sdkInt < Build.VERSION_CODES.R && ctx.vendorLowLatencyKey != null) {
            format.setInteger(ctx.vendorLowLatencyKey, 1)
        }
        if (stage.includeOperatingRate && ctx.operatingRate != null) {
            format.setInteger(MediaFormat.KEY_OPERATING_RATE, ctx.operatingRate)
        }
        return format
    }

    private fun recreateAndConfigureStage(ctx: ConfigureContext, stageIndex: Int) {
        runCatching { delegate.release() }
        delegate = base.createByCodecName(codecName)
        activeStageIndex = stageIndex
        val stageFormat = buildFormatForStage(ctx, ctx.stages[stageIndex])
        delegate.configure(stageFormat, ctx.surface, ctx.crypto, ctx.flags)
    }

    override fun configure(
        format: MediaFormat,
        surface: Surface?,
        crypto: MediaCrypto?,
        flags: Int,
    ) {
        val backupFormat = snapshotBasicVideoFormat(format)
        val caps = runCatching {
            val mime = format.getString(MediaFormat.KEY_MIME)
            if (mime != null) delegate.codecInfo.getCapabilitiesForType(mime) else null
        }.getOrNull()
        val width = runCatching {
            if (format.containsKey(MediaFormat.KEY_WIDTH)) format.getInteger(MediaFormat.KEY_WIDTH) else 0
        }.getOrDefault(0)
        val height = runCatching {
            if (format.containsKey(MediaFormat.KEY_HEIGHT)) format.getInteger(MediaFormat.KEY_HEIGHT) else 0
        }.getOrDefault(0)
        val videoCaps = caps?.videoCapabilities
        val resolutionMaxFps = if (videoCaps != null && width > 0 && height > 0) {
            runCatching { videoCaps.getSupportedFrameRatesFor(width, height).upper.toInt() }.getOrNull()
        } else {
            null
        }
        val globalMaxFps = runCatching { videoCaps?.supportedFrameRates?.upper?.toInt() }.getOrNull()
        val operatingRate = LowLatencyFormatPolicy.chooseResolutionSafeOperatingRate(
            resolutionMaxFps = resolutionMaxFps,
            globalMaxFps = globalMaxFps,
        )
        val supportsLowLatency = sdkInt >= Build.VERSION_CODES.R && runCatching {
            caps?.isFeatureSupported(MediaCodecInfo.CodecCapabilities.FEATURE_LowLatency) == true
        }.getOrDefault(false)
        val vendorKey = LowLatencyFormatPolicy.vendorLowLatencyKey(codecName)
        val stages = LowLatencyFormatPolicy.buildConfigureStages(includeOperatingRate = operatingRate != null)
        val ctx = ConfigureContext(
            baseFormat = backupFormat,
            surface = surface,
            crypto = crypto,
            flags = flags,
            operatingRate = operatingRate,
            supportsLowLatencyFeature = supportsLowLatency,
            vendorLowLatencyKey = vendorKey,
            stages = stages,
        )
        configureContext = ctx
        activeStageIndex = 0

        var stageIndex = 0
        while (stageIndex < ctx.stages.size) {
            val stage = ctx.stages[stageIndex]
            try {
                if (stageIndex == 0) {
                    val stageFormat = buildFormatForStage(ctx, stage)
                    delegate.configure(stageFormat, surface, crypto, flags)
                } else {
                    recreateAndConfigureStage(ctx, stageIndex)
                }
                activeStageIndex = stageIndex
                return
            } catch (ex: Exception) {
                val hasNextStage = stageIndex + 1 < ctx.stages.size
                if (!hasNextStage || !isRecoverableCodecFailure(ex)) {
                    throw ex
                }
                val nextStage = ctx.stages[stageIndex + 1]
                Log.w(
                    "DeskPeerDecoder",
                    "MediaFormat stage '${stage.name}' rejected by $codecName; recreating and retrying '${nextStage.name}'",
                    ex,
                )
                stageIndex++
            }
        }
    }

    override fun start() {
        val ctx = configureContext
        while (true) {
            try {
                delegate.start()
                return
            } catch (ex: Exception) {
                val nextStageIndex = activeStageIndex + 1
                if (ctx == null || nextStageIndex >= ctx.stages.size || !isRecoverableCodecFailure(ex)) {
                    throw ex
                }
                val failedStage = ctx.stages[activeStageIndex]
                val nextStage = ctx.stages[nextStageIndex]
                Log.w(
                    "DeskPeerDecoder",
                    "start() rejected after stage '${failedStage.name}' by $codecName; recreating and retrying '${nextStage.name}'",
                    ex,
                )
                // Reconfigure at the next fallback stage; if configure itself rejects a stage, step further.
                var configuredNext = false
                var candidate = nextStageIndex
                while (candidate < ctx.stages.size && !configuredNext) {
                    try {
                        recreateAndConfigureStage(ctx, candidate)
                        configuredNext = true
                    } catch (cfgEx: Exception) {
                        if (candidate + 1 >= ctx.stages.size || !isRecoverableCodecFailure(cfgEx)) {
                            throw cfgEx
                        }
                        candidate++
                    }
                }
            }
        }
    }
    override fun flush() = delegate.flush()
    override fun stop() = delegate.stop()
    override fun release() = delegate.release()
    override fun dequeueInputBuffer(timeoutUs: Long): Int = delegate.dequeueInputBuffer(timeoutUs)
    override fun queueInputBuffer(index: Int, offset: Int, size: Int, presentationTimeUs: Long, flags: Int) =
        delegate.queueInputBuffer(index, offset, size, presentationTimeUs, flags)

    override fun dequeueOutputBuffer(info: MediaCodec.BufferInfo, timeoutUs: Long): Int =
        delegate.dequeueOutputBuffer(info, timeoutUs)

    override fun releaseOutputBuffer(index: Int, render: Boolean) = delegate.releaseOutputBuffer(index, render)
    override fun getInputFormat(): MediaFormat = delegate.inputFormat
    override fun getOutputFormat(): MediaFormat = delegate.outputFormat
    override fun getOutputFormat(index: Int): MediaFormat = delegate.getOutputFormat(index)
    override fun getInputBuffer(index: Int): ByteBuffer = delegate.getInputBuffer(index)
    override fun getOutputBuffer(index: Int): ByteBuffer = delegate.getOutputBuffer(index)
    override fun createInputSurface(): Surface = delegate.createInputSurface()
    override fun setParameters(params: Bundle) = delegate.setParameters(params)
    override fun getCodecInfo(): MediaCodecInfo = delegate.codecInfo
}

private fun snapshotBasicVideoFormat(src: MediaFormat): MediaFormat {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
        return MediaFormat(src)
    }
    val mime = src.getString(MediaFormat.KEY_MIME) ?: "video/raw"
    val width = if (src.containsKey(MediaFormat.KEY_WIDTH)) src.getInteger(MediaFormat.KEY_WIDTH) else 1
    val height = if (src.containsKey(MediaFormat.KEY_HEIGHT)) src.getInteger(MediaFormat.KEY_HEIGHT) else 1
    val copy = MediaFormat.createVideoFormat(mime, width, height) ?: MediaFormat()
    if (src.containsKey(MediaFormat.KEY_COLOR_FORMAT)) {
        copy.setInteger(MediaFormat.KEY_COLOR_FORMAT, src.getInteger(MediaFormat.KEY_COLOR_FORMAT))
    }
    return copy
}
