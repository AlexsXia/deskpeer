package top.syngnat.deskpeer.core.update

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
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
import java.io.RandomAccessFile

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
    const val DEFAULT_MAX_BYTES: Long = 1L shl 30 // 1 GiB hard cap
    private const val MAX_SUB_RANGE_CHUNKS: Int = 4096

    private val json = Json { ignoreUnknownKeys = true }
    private val rangeRegex = Regex("""^bytes\s+(\d+)-(\d+)/(\d+|\*)$""", RegexOption.IGNORE_CASE)
    private val unsatisfiedRegex = Regex("""^bytes\s+\*/(\d+)$""", RegexOption.IGNORE_CASE)

    fun metaFileFor(partFile: File): File = File(partFile.parentFile, "${partFile.name}.meta")

    fun isSafeUpdateFileName(name: String): Boolean {
        if (name.isBlank() || name != name.trim()) return false
        if (name == "." || name == "..") return false
        if (name.contains('/') || name.contains('\\') || name.contains("..") || name.contains('\u0000')) {
            return false
        }
        return true
    }

    fun resolveSafeUpdateFile(updatesDir: File, fileName: String): File? {
        if (!isSafeUpdateFileName(fileName)) return null
        val canonicalBase = runCatching { updatesDir.canonicalFile }.getOrNull() ?: return null
        val candidate = runCatching { File(canonicalBase, fileName).canonicalFile }.getOrNull() ?: return null
        if (candidate.parentFile != canonicalBase) return null
        return candidate
    }

    fun isStrongETag(etag: String?): Boolean {
        val trimmed = etag?.trim() ?: return false
        if (trimmed.length < 2) return false
        if (trimmed.startsWith("W/", ignoreCase = true)) return false
        return trimmed.startsWith("\"") && trimmed.endsWith("\"")
    }

    private fun strongETagsConflict(cached: String?, resp: String?): Boolean =
        isStrongETag(cached) && isStrongETag(resp) && cached!!.trim() != resp!!.trim()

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
        if (start < 0L || end < start || end == Long.MAX_VALUE) return null
        if (total >= 0L && (total == 0L || end >= total)) return null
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
        if (length <= 0L || length > DEFAULT_MAX_BYTES) return null
        val total = when {
            expectedSize > 0L -> expectedSize
            meta.totalSize > 0L -> meta.totalSize
            else -> return null
        }
        if (total > DEFAULT_MAX_BYTES || length > total) return null
        return (length.toFloat() / total.toFloat()).coerceIn(0f, 0.99f)
    }

    fun clearPartFiles(partFile: File, metaFile: File) {
        partFile.delete()
        metaFile.delete()
        val parent = metaFile.parentFile
        if (parent != null && parent.isDirectory) {
            val prefix = "${metaFile.name}."
            parent.listFiles()?.forEach { child ->
                if (child.name == "${metaFile.name}.tmp" || (child.name.startsWith(prefix) && child.name.endsWith(".tmp"))) {
                    child.delete()
                }
            }
        }
    }

    suspend fun download(
        client: OkHttpClient,
        url: String,
        sha256: String,
        expectedSize: Long,
        userAgent: String,
        partFile: File,
        metaFile: File,
        maxAutoRetries: Int = 3,
        retryBackoffMs: List<Long> = listOf(500L, 1500L, 3000L),
        maxBytes: Long = DEFAULT_MAX_BYTES,
        isCancelled: () -> Boolean = { false },
        onCallStarted: (Call?) -> Unit = {},
        onProgress: (received: Long, total: Long) -> Unit = { _, _ -> },
    ) {
        val hardCap = maxBytes.coerceIn(1L, DEFAULT_MAX_BYTES)
        if (expectedSize > hardCap) {
            clearPartFiles(partFile, metaFile)
            throw IOException("APK size exceeds limit: $expectedSize > $hardCap")
        }

        partFile.parentFile?.mkdirs()

        val coroutineCtx = currentCoroutineContext()
        val job = coroutineCtx[Job]
        val cancelled: () -> Boolean = { isCancelled() || !coroutineCtx.isActive }

        var meta = inspectExistingMeta(partFile, metaFile, url, sha256, expectedSize, hardCap)
        var existingBytes = if (meta != null && partFile.exists()) partFile.length() else 0L
        val knownTotal = expectedSize.takeIf { it > 0L } ?: (meta?.totalSize?.takeIf { it > 0L } ?: 0L)
        if (existingBytes > 0L && knownTotal > 0L && existingBytes == knownTotal) {
            onProgress(existingBytes, knownTotal)
            return
        }

        val retriesAllowed = maxAutoRetries.coerceAtLeast(0)
        var attempt = 0
        var resetFallbacks = 0
        var subRangeChunks = 0
        var lastError: IOException? = null

        while (true) {
            if (cancelled()) throw CancellationException("Download cancelled")

            val reqBuilder = Request.Builder()
                .url(url)
                .header("User-Agent", userAgent)
                .header("Accept-Encoding", "identity")
            if (existingBytes > 0L) {
                reqBuilder.header("Range", "bytes=$existingBytes-")
                val ifRange = meta?.etag?.trim()?.takeIf { isStrongETag(it) }
                    ?: meta?.lastModified?.trim()?.takeIf { it.isNotEmpty() }
                if (ifRange != null) {
                    reqBuilder.header("If-Range", ifRange)
                }
            }

            val call = client.newCall(reqBuilder.build())
            val cancelHandle = job?.invokeOnCompletion { call.cancel() }
            onCallStarted(call)
            try {
                var retryImmediately = false
                var complete = false

                call.execute().use { response ->
                    when (response.code) {
                        206 -> {
                            val parsedRange = parseContentRange(response.header("Content-Range"))
                            val respETag = response.header("ETag")
                            val body = response.body
                            val contentLen = body?.contentLength()?.takeIf { it > 0L }
                            val overflowed = contentLen != null && existingBytes > Long.MAX_VALUE - contentLen
                            val total = when {
                                parsedRange != null && parsedRange.total > 0L -> parsedRange.total
                                contentLen != null && !overflowed -> existingBytes + contentLen
                                expectedSize > 0L -> expectedSize
                                else -> meta?.totalSize ?: 0L
                            }
                            val invalidRange = existingBytes <= 0L ||
                                parsedRange == null ||
                                parsedRange.start != existingBytes ||
                                strongETagsConflict(meta?.etag, respETag) ||
                                overflowed ||
                                (expectedSize > 0L && total > 0L && total != expectedSize) ||
                                (meta != null && meta.totalSize > 0L && total > 0L && total != meta.totalSize) ||
                                (total > 0L && parsedRange.end >= total)

                            if (invalidRange) {
                                clearPartFiles(partFile, metaFile)
                                existingBytes = 0L
                                meta = null
                                if (resetFallbacks < 1) {
                                    resetFallbacks++
                                    retryImmediately = true
                                    return@use
                                }
                                throw NonRetryableDownloadException(
                                    "Invalid 206 Content-Range or validator mismatch: ${response.header("Content-Range")}",
                                    clearCache = true,
                                )
                            }
                            if (total > hardCap || parsedRange!!.end >= hardCap) {
                                throw NonRetryableDownloadException("APK size exceeds limit: $total", clearCache = true)
                            }
                            if (body == null) {
                                throw IOException("Empty 206 response body")
                            }

                            val updatedMeta = mergeMeta(url, sha256, total, respETag, response.header("Last-Modified"), meta)
                            writeMeta(metaFile, updatedMeta)
                            meta = updatedMeta

                            if (total > 0L) {
                                onProgress(existingBytes, total)
                            }
                            val finalBytes = streamIntoPartFile(
                                input = body.byteStream(),
                                partFile = partFile,
                                append = true,
                                initialBytes = existingBytes,
                                expectedTotal = total,
                                rangeEnd = parsedRange.end,
                                maxBytes = hardCap,
                                isCancelled = cancelled,
                                onProgress = onProgress,
                            )
                            if (total > 0L && finalBytes == parsedRange.end + 1L && finalBytes < total) {
                                subRangeChunks++
                                if (subRangeChunks > MAX_SUB_RANGE_CHUNKS) {
                                    throw NonRetryableDownloadException("Exceeded maximum 206 sub-range chunks")
                                }
                                existingBytes = finalBytes
                                retryImmediately = true
                            } else {
                                complete = true
                            }
                        }

                        200 -> {
                            val body = response.body ?: throw IOException("Empty 200 response body")
                            val contentLen = body.contentLength().takeIf { it > 0L }
                            val total = contentLen ?: expectedSize.takeIf { it > 0L } ?: 0L
                            if (total > hardCap) {
                                throw NonRetryableDownloadException("APK size exceeds limit: $total", clearCache = true)
                            }
                            clearPartFiles(partFile, metaFile)
                            existingBytes = 0L
                            val updatedMeta = mergeMeta(url, sha256, total, response.header("ETag"), response.header("Last-Modified"), null)
                            writeMeta(metaFile, updatedMeta)
                            meta = updatedMeta

                            streamIntoPartFile(
                                input = body.byteStream(),
                                partFile = partFile,
                                append = false,
                                initialBytes = 0L,
                                expectedTotal = total,
                                rangeEnd = -1L,
                                maxBytes = hardCap,
                                isCancelled = cancelled,
                                onProgress = onProgress,
                            )
                            complete = true
                        }

                        416 -> {
                            val parsedRange = parseContentRange(response.header("Content-Range"))
                            val exactComplete = parsedRange != null &&
                                parsedRange.start == -1L &&
                                parsedRange.total > 0L &&
                                existingBytes == parsedRange.total &&
                                (expectedSize <= 0L || parsedRange.total == expectedSize) &&
                                parsedRange.total <= hardCap
                            if (exactComplete) {
                                val updatedMeta = mergeMeta(url, sha256, parsedRange!!.total, response.header("ETag"), response.header("Last-Modified"), meta)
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
                                throw NonRetryableDownloadException("APK range not satisfiable: HTTP 416", clearCache = true)
                            }
                        }

                        404, 410 -> {
                            throw NonRetryableDownloadException("APK request failed: ${response.code}", clearCache = true)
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
                if (e.clearCache) {
                    clearPartFiles(partFile, metaFile)
                }
                throw IOException(e.message, e)
            } catch (e: IOException) {
                if (cancelled() || call.isCanceled()) {
                    throw CancellationException("Download cancelled")
                }
                lastError = e
                // Refresh existingBytes from what was safely flushed to disk so retry resumes smoothly.
                meta = inspectExistingMeta(partFile, metaFile, url, sha256, expectedSize, hardCap)
                existingBytes = if (meta != null && partFile.exists()) partFile.length() else 0L

                if (attempt >= retriesAllowed) {
                    throw lastError
                }
                val delayMs = retryBackoffMs.getOrElse(attempt) { retryBackoffMs.lastOrNull() ?: 1500L }
                attempt++
                delayCancelable(delayMs, cancelled)
            } finally {
                cancelHandle?.dispose()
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
        rangeEnd: Long,
        maxBytes: Long,
        isCancelled: () -> Boolean,
        onProgress: (received: Long, total: Long) -> Unit,
    ): Long {
        var hardLimit = if (expectedTotal > 0L) minOf(expectedTotal, maxBytes) else maxBytes
        if (rangeEnd >= 0L && rangeEnd + 1L < hardLimit) {
            hardLimit = rangeEnd + 1L
        }
        if (append) {
            if (!partFile.exists() || !partFile.isFile || partFile.length() < initialBytes) {
                throw IOException("Cached part file missing or shrank before append")
            }
            if (partFile.length() > initialBytes) {
                RandomAccessFile(partFile, "rw").use { raf ->
                    raf.setLength(initialBytes)
                }
            }
        }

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
                        if (received > hardLimit - read) {
                            throw NonRetryableDownloadException(
                                "Download exceeded allowed byte limit ($hardLimit)",
                                clearCache = true,
                            )
                        }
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
        if (rangeEnd >= 0L && expectedTotal > 0L && received == rangeEnd + 1L && received < expectedTotal) {
            return received
        }
        if (expectedTotal > 0L && received < expectedTotal) {
            throw IOException("Unexpected EOF at $received of $expectedTotal bytes")
        }
        return received
    }

    private fun inspectExistingMeta(
        partFile: File,
        metaFile: File,
        url: String,
        sha256: String,
        expectedSize: Long,
        maxBytes: Long,
    ): DownloadPartMeta? {
        val meta = readMeta(metaFile)
        if (meta == null || !matchesExpected(meta, url, sha256)) {
            clearPartFiles(partFile, metaFile)
            return null
        }
        if (!partFile.exists() || !partFile.isFile || partFile.length() <= 0L || partFile.length() > maxBytes) {
            clearPartFiles(partFile, metaFile)
            return null
        }
        val limit = expectedSize.takeIf { it > 0L } ?: meta.totalSize
        if (limit > maxBytes || (limit > 0L && partFile.length() > limit)) {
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
        val dir = metaFile.parentFile ?: File(".")
        dir.mkdirs()
        val tmp = File.createTempFile("${metaFile.name}.", ".tmp", dir)
        try {
            tmp.writeText(json.encodeToString(meta))
            if (!tmp.renameTo(metaFile)) {
                tmp.copyTo(metaFile, overwrite = true)
                tmp.delete()
            }
        } catch (t: Throwable) {
            tmp.delete()
            throw t
        }
    }

    private suspend fun delayCancelable(delayMs: Long, isCancelled: () -> Boolean) {
        var remaining = delayMs.coerceAtLeast(0L)
        while (remaining > 0L) {
            if (isCancelled()) throw CancellationException("Download cancelled")
            val chunk = remaining.coerceAtMost(50L)
            delay(chunk)
            remaining -= chunk
        }
        if (isCancelled()) throw CancellationException("Download cancelled")
    }

    private class NonRetryableDownloadException(
        message: String,
        val clearCache: Boolean = false,
    ) : IOException(message)
}
