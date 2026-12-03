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

private class LowLatencyHardwareVideoDecoderFactory(
    private val sharedContext: EglBase.Context?,
) : VideoDecoderFactory {
    private val stockFactory = HardwareVideoDecoderFactory(sharedContext)
    private val codecList by lazy { MediaCodecList(MediaCodecList.ALL_CODECS).codecInfos }

    override fun getSupportedCodecs(): Array<VideoCodecInfo> = stockFactory.supportedCodecs

    override fun createDecoder(info: VideoCodecInfo): VideoDecoder? {
        val mimeType = runCatching { VideoCodecMimeType.valueOf(info.name) }.getOrNull()
            ?: return stockFactory.createDecoder(info)
        val codecInfo = findHardwareCodecForType(mimeType) ?: return stockFactory.createDecoder(info)
        val caps = runCatching { codecInfo.getCapabilitiesForType(mimeType.mimeType()) }.getOrNull()
            ?: return stockFactory.createDecoder(info)
        val colorFormat = MediaCodecUtils.selectColorFormat(MediaCodecUtils.DECODER_COLOR_FORMATS, caps)
            ?: return stockFactory.createDecoder(info)
        return AndroidVideoDecoder(
            LowLatencyMediaCodecWrapperFactory(),
            codecInfo.name,
            mimeType,
            colorFormat,
            sharedContext,
        )
    }

    private fun findHardwareCodecForType(type: VideoCodecMimeType): MediaCodecInfo? {
        for (info in codecList) {
            if (info.isEncoder) continue
            if (MediaCodecUtils.isSoftwareOnly(info)) continue
            if (!MediaCodecUtils.codecSupportsType(info, type)) continue
            val caps = runCatching { info.getCapabilitiesForType(type.mimeType()) }.getOrNull() ?: continue
            if (MediaCodecUtils.selectColorFormat(MediaCodecUtils.DECODER_COLOR_FORMATS, caps) != null) {
                return info
            }
        }
        return null
    }
}

private class LowLatencyMediaCodecWrapperFactory : MediaCodecWrapperFactory {
    private val base = MediaCodecWrapperFactoryImpl()

    override fun createByCodecName(name: String): MediaCodecWrapper {
        return LowLatencyMediaCodecWrapper(base.createByCodecName(name), name)
    }
}

private class LowLatencyMediaCodecWrapper(
    private val delegate: MediaCodecWrapper,
    private val codecName: String,
) : MediaCodecWrapper {
    override fun configure(
        format: MediaFormat,
        surface: Surface?,
        crypto: MediaCrypto?,
        flags: Int,
    ) {
        val backupFormat = snapshotBasicVideoFormat(format)
        val tunedFormat = snapshotBasicVideoFormat(format).apply {
            setInteger(MediaFormat.KEY_PRIORITY, 0)
            val caps = runCatching {
                val mime = format.getString(MediaFormat.KEY_MIME)
                if (mime != null) delegate.codecInfo.getCapabilitiesForType(mime) else null
            }.getOrNull()
            val maxFps = caps?.videoCapabilities?.supportedFrameRates?.upper?.toInt()
            setInteger(MediaFormat.KEY_OPERATING_RATE, VideoStatsPolicy.chooseDecoderOperatingRate(maxFps))
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R &&
                caps?.isFeatureSupported(MediaCodecInfo.CodecCapabilities.FEATURE_LowLatency) == true
            ) {
                setInteger(MediaFormat.KEY_LOW_LATENCY, 1)
            }
        }
        try {
            delegate.configure(tunedFormat, surface, crypto, flags)
        } catch (ex: Exception) {
            if (ex !is IllegalArgumentException && ex !is IllegalStateException && ex !is MediaCodec.CodecException) {
                throw ex
            }
            Log.w("DeskPeerDecoder", "low-latency MediaFormat rejected by $codecName; retrying stock format", ex)
            delegate.configure(backupFormat, surface, crypto, flags)
        }
    }

    override fun start() = delegate.start()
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
    val copy = MediaFormat.createVideoFormat(mime, width, height)
    if (src.containsKey(MediaFormat.KEY_COLOR_FORMAT)) {
        copy.setInteger(MediaFormat.KEY_COLOR_FORMAT, src.getInteger(MediaFormat.KEY_COLOR_FORMAT))
    }
    return copy
}
