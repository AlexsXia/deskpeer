package top.syngnat.deskpeer.core.update

import kotlinx.coroutines.CancellationException
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.io.FileOutputStream
import java.io.IOException

@Serializable
internal data class DownloadPartMeta(
    val url: String,
    val sha256: String,
    val totalSize: Long = 0L,
    val etag: String? = null,
    val lastModified: String? = null,
)

internal data class ContentRange(
    val start: Long,
    val end: Long,
    val total: Long,
)

internal object ResumableFileDownloader {
    private val json = Json { ignoreUnknownKeys = true }
    private val rangeRegex = Regex("""^bytes\s+(\d+)-(\d+)/(\d+|\*)$""", RegexOption.IGNORE_CASE)
    private val unsatisfiedRegex = Regex("""^bytes\s+\*/(\d+)$""", RegexOption.IGNORE_CASE)

    fun metaFileFor(partFile: File): File = File(partFile.parentFile, "${partFile.name}.meta")

    fun parseContentRange(header: String?): ContentRange? {
        val raw = header?.trim() ?: return null
        unsatisfiedRegex.matchEntire(raw)?.let { match ->
            val total = match.groupValues[1].toLongOrNull() ?: return null
            if (total < 0L) return null
            return ContentRange(start = -1L, end = -1L, total = total)
        }
        val match = rangeRegex.matchEntire(raw) ?: return null
        val start = match.groupValues[1].toLongOrNull() ?: return null
        val end = match.groupValues[2].toLongOrNull() ?: return null
        val totalRaw = match.groupValues[3]
        val total = if (totalRaw == "*") -1L else (totalRaw.toLongOrNull() ?: return null)
        if (start < 0L || end < start) return null
        return ContentRange(start = start, end = end, total = total)
    }

    fun readResumableProgress(
        partFile: File,
        metaFile: File,
        url: String,
        sha256: String,
        expectedSize: Long,
    ): Float? {
        val meta = readMeta(metaFile) ?: return null
        if (!matchesExpected(meta, url, sha256)) return null
        if (!partFile.exists() || !partFile.isFile) return null
        val length = partFile.length()
        if (length <= 0L) return null
        val total = when {
            expectedSize > 0L -> expectedSize
            meta.totalSize > 0L -> meta.totalSize
            else -> return null
        }
        if (length > total) return null
        return (length.toFloat() / total.toFloat()).coerceIn(0f, 0.99f)
    }

    fun clearPartFiles(partFile: File, metaFile: File) {
        partFile.delete()
        metaFile.delete()
        File(metaFile.parentFile, "${metaFile.name}.tmp").delete()
    }

    fun download(
        client: OkHttpClient,
        url: String,
        sha256: String,
        expectedSize: Long,
        userAgent: String,
        partFile: File,
        metaFile: File,
        maxAutoRetries: Int = 3,
        retryBackoffMs: List<Long> = listOf(500L, 1500L, 3000L),
        isCancelled: () -> Boolean = { false },
        onCallStarted: (Call?) -> Unit = {},
        onProgress: (received: Long, total: Long) -> Unit = { _, _ -> },
    ) {
        partFile.parentFile?.mkdirs()

        var meta = inspectExistingMeta(partFile, metaFile, url, sha256, expectedSize)
        var existingBytes = if (meta != null && partFile.exists()) partFile.length() else 0L
        val knownTotal = expectedSize.takeIf { it > 0L } ?: (meta?.totalSize?.takeIf { it > 0L } ?: 0L)
        if (existingBytes > 0L && knownTotal > 0L && existingBytes == knownTotal) {
            onProgress(existingBytes, knownTotal)
            return
        }

        val retriesAllowed = maxAutoRetries.coerceAtLeast(0)
        var attempt = 0
        var resetFallbacks = 0
        var lastError: IOException? = null

        while (true) {
            if (isCancelled()) throw CancellationException("Download cancelled")

            val reqBuilder = Request.Builder()
                .url(url)
                .header("User-Agent", userAgent)
            if (existingBytes > 0L) {
                reqBuilder.header("Range", "bytes=$existingBytes-")
                val ifRange = meta?.etag?.takeIf { it.isNotBlank() }
                    ?: meta?.lastModified?.takeIf { it.isNotBlank() }
                if (ifRange != null) {
                    reqBuilder.header("If-Range", ifRange)
                }
            }

            val call = client.newCall(reqBuilder.build())
            onCallStarted(call)
            try {
                var retryImmediately = false
                var complete = false

                call.execute().use { response ->
                    when (response.code) {
                        206 -> {
                            val parsedRange = parseContentRange(response.header("Content-Range"))
                            if (existingBytes <= 0L || parsedRange == null || parsedRange.start != existingBytes) {
                                clearPartFiles(partFile, metaFile)
                                existingBytes = 0L
                                meta = null
                                if (resetFallbacks < 1) {
                                    resetFallbacks++
                                    retryImmediately = true
                                    return@use
                                }
                                throw IOException("Invalid 206 Content-Range header: ${response.header("Content-Range")}")
                            }

                            val body = response.body ?: throw IOException("Empty 206 response body")
                            val contentLen = body.contentLength().takeIf { it > 0L }
                            val total = when {
                                parsedRange.total > 0L -> parsedRange.total
                                contentLen != null -> existingBytes + contentLen
                                expectedSize > 0L -> expectedSize
                                else -> meta?.totalSize ?: 0L
                            }

                            val updatedMeta = mergeMeta(url, sha256, total, response.header("ETag"), response.header("Last-Modified"), meta)
                            writeMeta(metaFile, updatedMeta)
                            meta = updatedMeta

                            if (total > 0L) {
                                onProgress(existingBytes, total)
                            }
                            streamIntoPartFile(
                                input = body.byteStream(),
                                partFile = partFile,
                                append = true,
                                initialBytes = existingBytes,
                                expectedTotal = total,
                                isCancelled = isCancelled,
                                onProgress = onProgress,
                            )
                            complete = true
                        }

                        200 -> {
                            val body = response.body ?: throw IOException("Empty 200 response body")
                            clearPartFiles(partFile, metaFile)
                            existingBytes = 0L
                            val contentLen = body.contentLength().takeIf { it > 0L }
                            val total = contentLen ?: expectedSize.takeIf { it > 0L } ?: 0L
                            val updatedMeta = mergeMeta(url, sha256, total, response.header("ETag"), response.header("Last-Modified"), null)
                            writeMeta(metaFile, updatedMeta)
                            meta = updatedMeta

                            streamIntoPartFile(
                                input = body.byteStream(),
                                partFile = partFile,
                                append = false,
                                initialBytes = 0L,
                                expectedTotal = total,
                                isCancelled = isCancelled,
                                onProgress = onProgress,
                            )
                            complete = true
                        }

                        416 -> {
                            val parsedRange = parseContentRange(response.header("Content-Range"))
                            if (parsedRange != null && parsedRange.start == -1L && parsedRange.total > 0L && existingBytes == parsedRange.total) {
                                val updatedMeta = mergeMeta(url, sha256, parsedRange.total, response.header("ETag"), response.header("Last-Modified"), meta)
                                writeMeta(metaFile, updatedMeta)
                                onProgress(parsedRange.total, parsedRange.total)
                                complete = true
                            } else {
                                clearPartFiles(partFile, metaFile)
                                existingBytes = 0L
                                meta = null
                                if (resetFallbacks < 1) {
                                    resetFallbacks++
                                    retryImmediately = true
                                    return@use
                                }
                                throw IOException("APK range not satisfiable: HTTP 416")
                            }
                        }

                        404, 410 -> {
                            clearPartFiles(partFile, metaFile)
                            throw NonRetryableDownloadException("APK request failed: ${response.code}")
                        }

                        429, in 500..599 -> {
                            throw IOException("APK request failed: ${response.code}")
                        }

                        else -> {
                            throw NonRetryableDownloadException("APK request failed: ${response.code}")
                        }
                    }
                }

                if (complete) return
                if (retryImmediately) continue
            } catch (e: CancellationException) {
                throw e
            } catch (e: NonRetryableDownloadException) {
                throw IOException(e.message, e)
            } catch (e: IOException) {
                if (isCancelled() || call.isCanceled()) {
                    throw CancellationException("Download cancelled")
                }
                lastError = e
                // Refresh existingBytes from what was safely flushed to disk so retry resumes smoothly.
                meta = inspectExistingMeta(partFile, metaFile, url, sha256, expectedSize)
                existingBytes = if (meta != null && partFile.exists()) partFile.length() else 0L

                if (attempt >= retriesAllowed) {
                    throw lastError
                }
                val delayMs = retryBackoffMs.getOrElse(attempt) { retryBackoffMs.lastOrNull() ?: 1500L }
                attempt++
                sleepCancelable(delayMs, isCancelled)
            } finally {
                onCallStarted(null)
            }
        }
    }

    private fun streamIntoPartFile(
        input: java.io.InputStream,
        partFile: File,
        append: Boolean,
        initialBytes: Long,
        expectedTotal: Long,
        isCancelled: () -> Boolean,
        onProgress: (received: Long, total: Long) -> Unit,
    ) {
        var received = initialBytes
        FileOutputStream(partFile, append).use { output ->
            input.use { stream ->
                val buffer = ByteArray(64 * 1024)
                while (true) {
                    if (isCancelled()) {
                        throw CancellationException("Download cancelled")
                    }
                    val read = stream.read(buffer)
                    if (read < 0) break
                    if (read > 0) {
                        output.write(buffer, 0, read)
                        received += read
                        if (expectedTotal > 0L) {
                            onProgress(received, expectedTotal)
                        }
                    }
                }
            }
            output.fd.sync()
        }
        if (expectedTotal > 0L && received < expectedTotal) {
            throw IOException("Unexpected EOF at $received of $expectedTotal bytes")
        }
    }

    private fun inspectExistingMeta(
        partFile: File,
        metaFile: File,
        url: String,
        sha256: String,
        expectedSize: Long,
    ): DownloadPartMeta? {
        val meta = readMeta(metaFile)
        if (meta == null || !matchesExpected(meta, url, sha256)) {
            clearPartFiles(partFile, metaFile)
            return null
        }
        if (!partFile.exists() || !partFile.isFile || partFile.length() <= 0L) {
            clearPartFiles(partFile, metaFile)
            return null
        }
        val limit = expectedSize.takeIf { it > 0L } ?: meta.totalSize
        if (limit > 0L && partFile.length() > limit) {
            clearPartFiles(partFile, metaFile)
            return null
        }
        return meta
    }

    private fun matchesExpected(meta: DownloadPartMeta, url: String, sha256: String): Boolean =
        meta.url == url && meta.sha256.equals(sha256, ignoreCase = true)

    private fun mergeMeta(
        url: String,
        sha256: String,
        totalSize: Long,
        etag: String?,
        lastModified: String?,
        prev: DownloadPartMeta?,
    ): DownloadPartMeta = DownloadPartMeta(
        url = url,
        sha256 = sha256,
        totalSize = totalSize.takeIf { it > 0L } ?: (prev?.totalSize ?: 0L),
        etag = etag?.trim()?.takeIf { it.isNotEmpty() } ?: prev?.etag,
        lastModified = lastModified?.trim()?.takeIf { it.isNotEmpty() } ?: prev?.lastModified,
    )

    private fun readMeta(metaFile: File): DownloadPartMeta? {
        if (!metaFile.exists() || !metaFile.isFile) return null
        return runCatching {
            json.decodeFromString<DownloadPartMeta>(metaFile.readText())
        }.getOrNull()
    }

    private fun writeMeta(metaFile: File, meta: DownloadPartMeta) {
        val tmp = File(metaFile.parentFile, "${metaFile.name}.tmp")
        tmp.writeText(json.encodeToString(meta))
        if (!tmp.renameTo(metaFile)) {
            tmp.copyTo(metaFile, overwrite = true)
            tmp.delete()
        }
    }

    private fun sleepCancelable(delayMs: Long, isCancelled: () -> Boolean) {
        var remaining = delayMs.coerceAtLeast(0L)
        while (remaining > 0L) {
            if (isCancelled()) throw CancellationException("Download cancelled")
            val chunk = remaining.coerceAtMost(50L)
            try {
                Thread.sleep(chunk)
            } catch (_: InterruptedException) {
                throw CancellationException("Download cancelled")
            }
            remaining -= chunk
        }
    }

    private class NonRetryableDownloadException(message: String) : IOException(message)
}
