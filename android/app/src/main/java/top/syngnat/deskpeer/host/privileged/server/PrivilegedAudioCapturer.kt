package top.syngnat.deskpeer.host.privileged.server

import android.annotation.SuppressLint
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.ParcelFileDescriptor
import java.io.DataOutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

/**
 * Encodes raw PCM16 frames using DeskPeer's exact 24-byte big-endian `DPA1`
 * packet header (matching Go `internal/audio/packet.go:12-62`).
 */
object Dpa1PacketEncoder {
    private val MAGIC = byteArrayOf('D'.code.toByte(), 'P'.code.toByte(), 'A'.code.toByte(), '1'.code.toByte())
    const val HEADER_SIZE = 24
    const val VERSION: Byte = 1
    const val FORMAT_PCM16: Byte = 1
    const val SAMPLE_RATE = 48_000
    const val CHANNELS = 2
    const val FRAME_MS = 20
    const val CHUNK_BYTES = SAMPLE_RATE * CHANNELS * 2 * FRAME_MS / 1000 // 3840 bytes

    fun encode(
        pcmData: ByteArray,
        sequence: Int,
        sampleRate: Int = SAMPLE_RATE,
        channels: Int = CHANNELS,
        capturedAtMs: Long = System.currentTimeMillis(),
    ): ByteArray {
        val buf = ByteBuffer.allocate(HEADER_SIZE + pcmData.size).order(ByteOrder.BIG_ENDIAN)
        buf.put(MAGIC)
        buf.put(VERSION)
        buf.put(FORMAT_PCM16)
        buf.put(channels.toByte())
        buf.put(0.toByte())
        buf.putInt(sampleRate)
        buf.putInt(sequence)
        buf.putLong(capturedAtMs)
        buf.put(pcmData)
        return buf.array()
    }
}

/**
 * Privileged system-audio capturer running as UID 2000/0. Probes `REMOTE_SUBMIX`
 * (8) and falls back cleanly if unavailable on the target ROM. Emits 20 ms
 * 48 kHz stereo PCM16 frames wrapped in DeskPeer's 24-byte `DPA1` header.
 */
class PrivilegedAudioCapturer {
    private val stateLock = Any()
    private val running = AtomicBoolean(false)
    private val sequence = AtomicInteger(0)
    private var workerThread: Thread? = null
    private var recorder: AudioRecord? = null
    private var pipeOut: DataOutputStream? = null

    fun start(onPacket: (ByteArray) -> Unit): Boolean = startInternal(pipeStream = null, onPacket = onPacket)

    private fun startInternal(pipeStream: DataOutputStream?, onPacket: (ByteArray) -> Unit): Boolean {
        val rec: AudioRecord
        val thread: Thread
        synchronized(stateLock) {
            if (!running.compareAndSet(false, true)) {
                return pipeStream == null
            }
            val created = createAudioRecord()
            if (created == null) {
                running.set(false)
                return false
            }
            rec = created
            recorder = rec
            pipeOut = pipeStream
            sequence.set(0)
            thread = Thread({
                val pcm = ByteArray(Dpa1PacketEncoder.CHUNK_BYTES)
                try {
                    rec.startRecording()
                    while (running.get()) {
                        var offset = 0
                        while (offset < pcm.size && running.get()) {
                            val read = rec.read(pcm, offset, pcm.size - offset)
                            if (read <= 0) {
                                if (!running.get()) break
                                Thread.sleep(5)
                                break
                            }
                            offset += read
                        }
                        if (offset == pcm.size && running.get()) {
                            val seq = sequence.getAndIncrement()
                            onPacket(Dpa1PacketEncoder.encode(pcm, sequence = seq))
                        }
                    }
                } catch (_: Throwable) {
                    // Stop gracefully on interrupted/stopped AudioRecord or closed pipe.
                } finally {
                    val outToClose: DataOutputStream?
                    val recToRelease: AudioRecord?
                    synchronized(stateLock) {
                        running.set(false)
                        recToRelease = if (recorder === rec) {
                            recorder = null
                            rec
                        } else {
                            null
                        }
                        outToClose = if (pipeStream != null && pipeOut === pipeStream) {
                            pipeOut = null
                            pipeStream
                        } else {
                            null
                        }
                        if (workerThread === Thread.currentThread()) {
                            workerThread = null
                        }
                    }
                    runCatching { outToClose?.close() }
                    if (recToRelease != null) {
                        runCatching { recToRelease.stop() }
                        runCatching { recToRelease.release() }
                    }
                }
            }, "deskpeer-priv-audio").apply { isDaemon = true }
            workerThread = thread
        }
        thread.start()
        return true
    }

    /**
     * Opens a unidirectional length-prefixed pipe (`int32 len` + `DPA1` packet)
     * for Shizuku AIDL `openAudioStream()`.
     */
    fun openStreamPipe(): ParcelFileDescriptor? {
        stop()
        val pair = runCatching { ParcelFileDescriptor.createPipe() }.getOrNull() ?: return null
        val readEnd = pair[0]
        val writeEnd = pair[1]
        val out = DataOutputStream(ParcelFileDescriptor.AutoCloseOutputStream(writeEnd))
        val started = startInternal(pipeStream = out) { packet ->
            try {
                out.writeInt(packet.size)
                out.write(packet)
                out.flush()
            } catch (_: Throwable) {
                running.set(false)
            }
        }
        if (!started) {
            runCatching { out.close() }
            runCatching { readEnd.close() }
            return null
        }
        return readEnd
    }

    fun stop() {
        val threadToJoin: Thread?
        val recToStop: AudioRecord?
        val outToClose: DataOutputStream?
        synchronized(stateLock) {
            running.set(false)
            recToStop = recorder
            threadToJoin = workerThread
            outToClose = pipeOut
            pipeOut = null
        }
        // Closing pipeOut delivers immediate EOF to ShizukuBridge's reader; rec.stop() unblocks read().
        runCatching { outToClose?.close() }
        runCatching { recToStop?.stop() }
        if (threadToJoin != null && threadToJoin !== Thread.currentThread()) {
            threadToJoin.interrupt()
            runCatching { threadToJoin.join(1_500L) }
        }
        val recFallbackRelease: AudioRecord?
        synchronized(stateLock) {
            recFallbackRelease = if (recToStop != null && recorder === recToStop) {
                recorder = null
                recToStop
            } else {
                null
            }
            if (workerThread === threadToJoin) {
                workerThread = null
            }
        }
        if (recFallbackRelease != null) {
            runCatching { recFallbackRelease.stop() }
            runCatching { recFallbackRelease.release() }
        }
    }

    @SuppressLint("MissingPermission")
    private fun createAudioRecord(): AudioRecord? {
        val minBuf = AudioRecord.getMinBufferSize(
            Dpa1PacketEncoder.SAMPLE_RATE,
            AudioFormat.CHANNEL_IN_STEREO,
            AudioFormat.ENCODING_PCM_16BIT,
        )
        if (minBuf <= 0) return null
        val bufBytes = maxOf(minBuf, Dpa1PacketEncoder.CHUNK_BYTES * 4)
        val sources = intArrayOf(
            MediaRecorder.AudioSource.REMOTE_SUBMIX,
            MediaRecorder.AudioSource.VOICE_COMMUNICATION,
        )
        for (source in sources) {
            val rec = runCatching {
                AudioRecord(
                    source,
                    Dpa1PacketEncoder.SAMPLE_RATE,
                    AudioFormat.CHANNEL_IN_STEREO,
                    AudioFormat.ENCODING_PCM_16BIT,
                    bufBytes,
                )
            }.getOrNull()
            if (rec != null && rec.state == AudioRecord.STATE_INITIALIZED) {
                return rec
            }
            runCatching { rec?.release() }
        }
        return null
    }
}
