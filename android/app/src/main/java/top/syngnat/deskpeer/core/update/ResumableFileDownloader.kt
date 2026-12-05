package top.syngnat.deskpeer.core.update

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import java.io.BufferedOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.InputStream
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

@Serializable
internal data class ByteRange(
    val s: Long,
    val e: Long,
)

@Serializable
internal data class DownloadPartMeta(
    val url: String,
    val sha256: String,
    val totalSize: Long = 0L,
    val etag: String? = null,
    val lastModified: String? = null,
    val segmented: Boolean = false,
    val completedRanges: List<ByteRange> = emptyList(),
)

internal data class ContentRange(
    val start: Long,
    val end: Long,
    val total: Long,
)

internal object ResumableFileDownloader {
    const val DEFAULT_MAX_BYTES: Long = 1L shl 30 // 1 GiB hard cap
    const val DEFAULT_CONCURRENCY: Int = 4
    const val DEFAULT_PARALLEL_THRESHOLD_BYTES: Long = 2L * 1024L * 1024L // 2 MiB
    const val DEFAULT_CHUNK_SIZE_BYTES: Long = 2L * 1024L * 1024L // 2 MiB
    private const val MIN_CHUNK_SIZE_BYTES: Long = 32L * 1024L
    private const val IO_BUFFER_BYTES: Int = 256 * 1024
    private const val RETRY_PROGRESS_RESET_BYTES: Long = 64L * 1024L
    private const val MAX_TOTAL_RECOVERIES: Int = 24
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

    internal fun normalizeRanges(ranges: List<ByteRange>, totalSize: Long): List<ByteRange> {
        if (ranges.isEmpty() || totalSize <= 0L) return emptyList()
        val sorted = ranges.mapNotNull { r ->
            if (r.s < 0L || r.e < r.s || r.s >= totalSize) null
            else ByteRange(r.s, minOf(r.e, totalSize - 1L))
        }.sortedWith(compareBy<ByteRange> { it.s }.thenBy { it.e })
        if (sorted.isEmpty()) return emptyList()
        val merged = ArrayList<ByteRange>(sorted.size)
        var cur = sorted[0]
        for (i in 1 until sorted.size) {
            val next = sorted[i]
            if (next.s <= cur.e + 1L) {
                cur = ByteRange(cur.s, maxOf(cur.e, next.e))
            } else {
                merged.add(cur)
                cur = next
            }
        }
        merged.add(cur)
        return merged
    }

    internal fun completedBytes(normalized: List<ByteRange>): Long =
        normalized.sumOf { it.e - it.s + 1L }

    internal fun missingRanges(normalized: List<ByteRange>, totalSize: Long): List<ByteRange> {
        if (totalSize <= 0L) return emptyList()
        val out = ArrayList<ByteRange>()
        var cursor = 0L
        for (r in normalized) {
            if (r.s > cursor) {
                out.add(ByteRange(cursor, r.s - 1L))
            }
            if (r.e + 1L > cursor) {
                cursor = r.e + 1L
            }
        }
        if (cursor < totalSize) {
            out.add(ByteRange(cursor, totalSize - 1L))
        }
        return out
    }

    private fun planChunks(missing: List<ByteRange>, chunkSize: Long): List<ByteRange> {
        val step = chunkSize.coerceAtLeast(MIN_CHUNK_SIZE_BYTES)
        val out = ArrayList<ByteRange>()
        for (gap in missing) {
            var pos = gap.s
            while (pos <= gap.e) {
                val end = minOf(gap.e, pos + step - 1L)
                out.add(ByteRange(pos, end))
                pos = end + 1L
            }
        }
        return out
    }

    private fun supportsByteRanges(response: Response): Boolean {
        if (response.code == 206) return true
        return response.header("Accept-Ranges")?.contains("bytes", ignoreCase = true) == true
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
        val total = when {
            expectedSize > 0L -> expectedSize
            meta.totalSize > 0L -> meta.totalSize
            else -> return null
        }
        if (total > DEFAULT_MAX_BYTES) return null
        val completed = if (meta.segmented) {
            if (partFile.length() != total) return null
            completedBytes(normalizeRanges(meta.completedRanges, total))
        } else {
            val length = partFile.length()
            if (length <= 0L || length > total) return null
            length
        }
        if (completed <= 0L) return null
        return (completed.toFloat() / total.toFloat()).coerceIn(0f, 0.99f)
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
        maxAutoRetries: Int = 5,
        retryBackoffMs: List<Long> = listOf(300L, 800L, 1500L, 3000L, 5000L),
        maxBytes: Long = DEFAULT_MAX_BYTES,
        concurrency: Int = DEFAULT_CONCURRENCY,
        parallelThresholdBytes: Long = DEFAULT_PARALLEL_THRESHOLD_BYTES,
        chunkSizeBytes: Long = DEFAULT_CHUNK_SIZE_BYTES,
        isCancelled: () -> Boolean = { false },
        onCallStarted: (Call?) -> Unit = {},
        onCallFinished: (Call) -> Unit = {},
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
        val knownTotal = expectedSize.takeIf { it > 0L } ?: (meta?.totalSize?.takeIf { it > 0L } ?: 0L)
        val effectiveConcurrency = concurrency.coerceIn(1, 8)
        val effectiveChunkSize = chunkSizeBytes.coerceAtLeast(MIN_CHUNK_SIZE_BYTES)
        val retriesAllowed = maxAutoRetries.coerceAtLeast(0)
        val totalRecoveryCap = if (retriesAllowed > 0) maxOf(retriesAllowed, MAX_TOTAL_RECOVERIES) else 0

        if (meta != null && meta.segmented && knownTotal > 0L) {
            val normalized = normalizeRanges(meta.completedRanges, knownTotal)
            val doneBytes = completedBytes(normalized)
            if (doneBytes == knownTotal) {
                onProgress(knownTotal, knownTotal)
                return
            }
            val resumed = tryResumeSegmented(
                client = client,
                url = url,
                sha256 = sha256,
                userAgent = userAgent,
                partFile = partFile,
                metaFile = metaFile,
                meta = meta.copy(totalSize = knownTotal, completedRanges = normalized),
                hardCap = hardCap,
                concurrency = effectiveConcurrency,
                chunkSize = effectiveChunkSize,
                retriesAllowed = retriesAllowed,
                totalRecoveryCap = totalRecoveryCap,
                retryBackoffMs = retryBackoffMs,
                cancelled = cancelled,
                job = job,
                onCallStarted = onCallStarted,
                onCallFinished = onCallFinished,
                onProgress = onProgress,
            )
            if (resumed) return
            // Asset changed (200/mismatch); fall through to fresh probe after cache reset.
            meta = null
        }

        var existingBytes = if (meta != null && !meta.segmented && partFile.exists()) partFile.length() else 0L
        if (existingBytes > 0L && knownTotal > 0L && existingBytes == knownTotal) {
            onProgress(existingBytes, knownTotal)
            return
        }

        var consecutiveFailures = 0
        var totalRecoveries = 0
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
                val ifRange = ifRangeValidator(meta)
                if (ifRange != null) {
                    reqBuilder.header("If-Range", ifRange)
                }
            }

            val call = client.newCall(reqBuilder.build())
            val cancelHandle = job?.invokeOnCompletion { call.cancel() }
            onCallStarted(call)
            val bytesBeforeCall = existingBytes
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
                            if (effectiveConcurrency > 1 &&
                                total >= parallelThresholdBytes &&
                                total - existingBytes > effectiveChunkSize
                            ) {
                                runParallelDownload(
                                    client = client,
                                    rawUrl = url,
                                    resolvedUrl = response.request.url.toString(),
                                    userAgent = userAgent,
                                    partFile = partFile,
                                    metaFile = metaFile,
                                    meta = updatedMeta,
                                    totalSize = total,
                                    initialCompleted = listOf(ByteRange(0L, existingBytes - 1L)),
                                    initialResponse = response,
                                    initialStart = existingBytes,
                                    initialEnd = parsedRange.end,
                                    truncateFresh = false,
                                    concurrency = effectiveConcurrency,
                                    chunkSize = effectiveChunkSize,
                                    retriesAllowed = retriesAllowed,
                                    totalRecoveryCap = totalRecoveryCap,
                                    retryBackoffMs = retryBackoffMs,
                                    cancelled = cancelled,
                                    onCallStarted = onCallStarted,
                                    onCallFinished = onCallFinished,
                                    onProgress = onProgress,
                                )
                                complete = true
                                return@use
                            }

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

                            if (effectiveConcurrency > 1 &&
                                total >= parallelThresholdBytes &&
                                supportsByteRanges(response)
                            ) {
                                runParallelDownload(
                                    client = client,
                                    rawUrl = url,
                                    resolvedUrl = response.request.url.toString(),
                                    userAgent = userAgent,
                                    partFile = partFile,
                                    metaFile = metaFile,
                                    meta = updatedMeta,
                                    totalSize = total,
                                    initialCompleted = emptyList(),
                                    initialResponse = response,
                                    initialStart = 0L,
                                    initialEnd = total - 1L,
                                    truncateFresh = true,
                                    concurrency = effectiveConcurrency,
                                    chunkSize = effectiveChunkSize,
                                    retriesAllowed = retriesAllowed,
                                    totalRecoveryCap = totalRecoveryCap,
                                    retryBackoffMs = retryBackoffMs,
                                    cancelled = cancelled,
                                    onCallStarted = onCallStarted,
                                    onCallFinished = onCallFinished,
                                    onProgress = onProgress,
                                )
                                complete = true
                                return@use
                            }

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

                        408, 429, in 500..599 -> {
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
                meta = inspectExistingMeta(partFile, metaFile, url, sha256, expectedSize, hardCap)
                if (meta != null && meta.segmented) {
                    // Segmented parallel failure already exhausted its internal retry budget; surface directly.
                    throw lastError
                }
                existingBytes = if (meta != null && partFile.exists()) partFile.length() else 0L
                if (existingBytes - bytesBeforeCall >= RETRY_PROGRESS_RESET_BYTES) {
                    consecutiveFailures = 0
                }
                if (consecutiveFailures >= retriesAllowed || totalRecoveries >= totalRecoveryCap) {
                    throw lastError
                }
                val delayMs = retryBackoffMs.getOrElse(consecutiveFailures) { retryBackoffMs.lastOrNull() ?: 1500L }
                consecutiveFailures++
                totalRecoveries++
                delayCancelable(delayMs, cancelled)
            } finally {
                cancelHandle?.dispose()
                onCallFinished(call)
                onCallStarted(null)
            }
        }
    }

    private suspend fun tryResumeSegmented(
        client: OkHttpClient,
        url: String,
        sha256: String,
        userAgent: String,
        partFile: File,
        metaFile: File,
        meta: DownloadPartMeta,
        hardCap: Long,
        concurrency: Int,
        chunkSize: Long,
        retriesAllowed: Int,
        totalRecoveryCap: Int,
        retryBackoffMs: List<Long>,
        cancelled: () -> Boolean,
        job: Job?,
        onCallStarted: (Call?) -> Unit,
        onCallFinished: (Call) -> Unit,
        onProgress: (received: Long, total: Long) -> Unit,
    ): Boolean {
        val missing = missingRanges(meta.completedRanges, meta.totalSize)
        if (missing.isEmpty()) {
            onProgress(meta.totalSize, meta.totalSize)
            return true
        }
        val first = planChunks(missing, chunkSize).first()
        var consecutive = 0
        while (true) {
            if (cancelled()) throw CancellationException("Download cancelled")
            val reqBuilder = Request.Builder()
                .url(url)
                .header("User-Agent", userAgent)
                .header("Accept-Encoding", "identity")
                .header("Range", "bytes=${first.s}-${first.e}")
            ifRangeValidator(meta)?.let { reqBuilder.header("If-Range", it) }

            val call = client.newCall(reqBuilder.build())
            val cancelHandle = job?.invokeOnCompletion { call.cancel() }
            onCallStarted(call)
            try {
                call.execute().use { response ->
                    when (response.code) {
                        206 -> {
                            val parsed = parseContentRange(response.header("Content-Range"))
                            val respETag = response.header("ETag")
                            if (parsed == null ||
                                parsed.start != first.s ||
                                parsed.end < parsed.start ||
                                parsed.end > first.e ||
                                (parsed.total > 0L && parsed.total != meta.totalSize) ||
                                strongETagsConflict(meta.etag, respETag)
                            ) {
                                clearPartFiles(partFile, metaFile)
                                return false
                            }
                            val updatedMeta = mergeMeta(url, sha256, meta.totalSize, respETag, response.header("Last-Modified"), meta)
                            runParallelDownload(
                                client = client,
                                rawUrl = url,
                                resolvedUrl = response.request.url.toString(),
                                userAgent = userAgent,
                                partFile = partFile,
                                metaFile = metaFile,
                                meta = updatedMeta,
                                totalSize = meta.totalSize,
                                initialCompleted = meta.completedRanges,
                                initialResponse = response,
                                initialStart = parsed.start,
                                initialEnd = parsed.end,
                                truncateFresh = false,
                                concurrency = concurrency,
                                chunkSize = chunkSize,
                                retriesAllowed = retriesAllowed,
                                totalRecoveryCap = totalRecoveryCap,
                                retryBackoffMs = retryBackoffMs,
                                cancelled = cancelled,
                                onCallStarted = onCallStarted,
                                onCallFinished = onCallFinished,
                                onProgress = onProgress,
                            )
                            return true
                        }
                        200, 416 -> {
                            clearPartFiles(partFile, metaFile)
                            return false
                        }
                        404, 410 -> {
                            clearPartFiles(partFile, metaFile)
                            throw IOException("APK request failed: ${response.code}")
                        }
                        408, 429, in 500..599 -> {
                            if (consecutive >= retriesAllowed) {
                                throw IOException("APK request failed: ${response.code}")
                            }
                        }
                        else -> throw IOException("APK request failed: ${response.code}")
                    }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: IOException) {
                if (cancelled() || call.isCanceled()) throw CancellationException("Download cancelled")
                if (consecutive >= retriesAllowed) throw e
            } finally {
                cancelHandle?.dispose()
                onCallFinished(call)
            }
            val delayMs = retryBackoffMs.getOrElse(consecutive) { retryBackoffMs.lastOrNull() ?: 1500L }
            consecutive++
            delayCancelable(delayMs, cancelled)
        }
    }

    private suspend fun runParallelDownload(
        client: OkHttpClient,
        rawUrl: String,
        resolvedUrl: String,
        userAgent: String,
        partFile: File,
        metaFile: File,
        meta: DownloadPartMeta,
        totalSize: Long,
        initialCompleted: List<ByteRange>,
        initialResponse: Response,
        initialStart: Long,
        initialEnd: Long,
        truncateFresh: Boolean,
        concurrency: Int,
        chunkSize: Long,
        retriesAllowed: Int,
        totalRecoveryCap: Int,
        retryBackoffMs: List<Long>,
        cancelled: () -> Boolean,
        onCallStarted: (Call?) -> Unit,
        onCallFinished: (Call) -> Unit,
        onProgress: (received: Long, total: Long) -> Unit,
    ) = coroutineScope {
        val stateLock = Any()
        var completed = normalizeRanges(initialCompleted, totalSize)
        val initialBytes = completedBytes(completed)

        // Persist segmented=true BEFORE pre-allocating .part to totalSize so an
        // interrupted download can never be misidentified as a complete file.
        val segmentedMeta = meta.copy(
            totalSize = totalSize,
            segmented = true,
            completedRanges = completed,
        )
        writeMeta(metaFile, segmentedMeta)

        val missing = missingRanges(completed, totalSize)
        val planned = planChunks(missing, chunkSize)
        if (planned.isEmpty()) {
            onProgress(totalSize, totalSize)
            return@coroutineScope
        }

        val queue = ArrayDeque<ByteRange>()
        val firstChunk: ByteRange
        if (planned[0].s == initialStart) {
            if (initialEnd < planned[0].e) {
                firstChunk = ByteRange(initialStart, initialEnd)
                queue.addLast(ByteRange(initialEnd + 1L, planned[0].e))
            } else {
                firstChunk = planned[0]
            }
            for (i in 1 until planned.size) {
                queue.addLast(planned[i])
            }
        } else {
            firstChunk = ByteRange(initialStart, initialEnd)
            planned.forEach { queue.addLast(it) }
        }

        val currentResolvedUrl = AtomicReference(resolvedUrl)
        val totalRecoveries = AtomicInteger(0)
        val receivedTotal = AtomicLong(initialBytes)
        val fallbackSingle = AtomicBoolean(false)
        val initial200Active = AtomicBoolean(initialResponse.code == 200)
        val purged = AtomicBoolean(false)
        val abortFlag = AtomicBoolean(false)
        val firstError = AtomicReference<Throwable?>(null)
        val job = currentCoroutineContext()[Job]

        val isStopped: () -> Boolean = { cancelled() || abortFlag.get() || !isActive }

        fun recordRange(start: Long, end: Long) {
            val bytesNow: Long
            synchronized(stateLock) {
                completed = normalizeRanges(completed + ByteRange(start, end), totalSize)
                bytesNow = completedBytes(completed)
            }
            receivedTotal.set(bytesNow)
            onProgress(bytesNow, totalSize)
        }

        fun persistMeta() {
            if (purged.get()) return
            val snapshot = synchronized(stateLock) { completed.toList() }
            runCatching {
                writeMeta(metaFile, segmentedMeta.copy(completedRanges = snapshot))
            }
        }

        fun writeAll(channel: FileChannel, data: ByteArray, length: Int, filePos: Long) {
            val buf = ByteBuffer.wrap(data, 0, length)
            var pos = filePos
            while (buf.hasRemaining()) {
                val written = channel.write(buf, pos)
                if (written <= 0) throw IOException("Short write to part file at $pos")
                pos += written
            }
        }

        suspend fun runRangeWorker(channel: FileChannel) {
            val buf = ByteArray(IO_BUFFER_BYTES)
            while (!isStopped()) {
                val chunk = synchronized(stateLock) {
                    if (fallbackSingle.get() || queue.isEmpty()) null else queue.removeFirst()
                } ?: return

                var curStart = chunk.s
                val curEnd = chunk.e
                var consecutive = 0
                var refreshed = false

                while (curStart <= curEnd && !isStopped()) {
                    val targetUrl = currentResolvedUrl.get()
                    val reqBuilder = Request.Builder()
                        .url(targetUrl)
                        .header("User-Agent", userAgent)
                        .header("Accept-Encoding", "identity")
                        .header("Range", "bytes=$curStart-$curEnd")
                    ifRangeValidator(segmentedMeta)?.let { reqBuilder.header("If-Range", it) }

                    val call = client.newCall(reqBuilder.build())
                    val cancelHandle = job?.invokeOnCompletion { call.cancel() }
                    onCallStarted(call)
                    var spanWritten = 0L
                    var shouldRetry = false
                    var retryError: IOException? = null
                    try {
                        call.execute().use { resp ->
                            if ((resp.code == 401 || resp.code == 403 || resp.code == 404 || resp.code == 410) &&
                                targetUrl != rawUrl && !refreshed
                            ) {
                                refreshed = true
                                currentResolvedUrl.set(rawUrl)
                                return@use
                            }
                            when (resp.code) {
                                206 -> {
                                    val parsed = parseContentRange(resp.header("Content-Range"))
                                    val respETag = resp.header("ETag")
                                    if (parsed == null ||
                                        parsed.start != curStart ||
                                        parsed.end < parsed.start ||
                                        parsed.end > curEnd ||
                                        (parsed.total > 0L && parsed.total != totalSize) ||
                                        strongETagsConflict(segmentedMeta.etag, respETag)
                                    ) {
                                        purged.set(true)
                                        clearPartFiles(partFile, metaFile)
                                        throw NonRetryableDownloadException("Invalid 206 Content-Range: ${resp.header("Content-Range")}", clearCache = true)
                                    }
                                    if (targetUrl == rawUrl) {
                                        currentResolvedUrl.set(resp.request.url.toString())
                                    }
                                    val body = resp.body ?: throw IOException("Empty 206 response body")
                                    var pos = parsed.start
                                    body.byteStream().use { stream ->
                                        while (pos <= parsed.end) {
                                            if (isStopped()) throw CancellationException("Download cancelled")
                                            val maxRead = minOf(buf.size.toLong(), parsed.end - pos + 1L).toInt()
                                            val n = stream.read(buf, 0, maxRead)
                                            if (n < 0) break
                                            if (n > 0) {
                                                writeAll(channel, buf, n, pos)
                                                recordRange(pos, pos + n - 1L)
                                                pos += n
                                                spanWritten += n
                                            }
                                        }
                                    }
                                    if (pos <= parsed.end) {
                                        curStart = pos
                                        persistMeta()
                                        throw IOException("Unexpected EOF in chunk at $pos/${parsed.end}")
                                    }
                                    curStart = parsed.end + 1L
                                    consecutive = 0
                                    refreshed = false
                                    persistMeta()
                                }
                                200 -> {
                                    val respETag = resp.header("ETag")
                                    val contentLen = resp.body?.contentLength() ?: -1L
                                    if (strongETagsConflict(segmentedMeta.etag, respETag) ||
                                        (contentLen > 0L && contentLen != totalSize)
                                    ) {
                                        purged.set(true)
                                        clearPartFiles(partFile, metaFile)
                                        throw NonRetryableDownloadException("Upstream asset changed mid-download (HTTP 200)", clearCache = true)
                                    }
                                    if (initial200Active.get()) {
                                        fallbackSingle.set(true)
                                        synchronized(stateLock) { queue.clear() }
                                        return
                                    }
                                    throw NonRetryableDownloadException("Server rejected parallel range request (HTTP 200)")
                                }
                                404, 410 -> {
                                    purged.set(true)
                                    clearPartFiles(partFile, metaFile)
                                    throw NonRetryableDownloadException("APK request failed: ${resp.code}", clearCache = true)
                                }
                                408, 429, in 500..599 -> {
                                    throw IOException("APK request failed: ${resp.code}")
                                }
                                else -> throw NonRetryableDownloadException("APK request failed: ${resp.code}")
                            }
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: NonRetryableDownloadException) {
                        abortFlag.set(true)
                        firstError.compareAndSet(null, e)
                        throw e
                    } catch (e: IOException) {
                        if (cancelled() || call.isCanceled()) throw CancellationException("Download cancelled")
                        if (targetUrl != rawUrl && !refreshed) {
                            refreshed = true
                            currentResolvedUrl.set(rawUrl)
                            continue
                        }
                        if (spanWritten >= RETRY_PROGRESS_RESET_BYTES) {
                            consecutive = 0
                        }
                        if (consecutive >= retriesAllowed || totalRecoveries.get() >= totalRecoveryCap) {
                            abortFlag.set(true)
                            firstError.compareAndSet(null, e)
                            throw e
                        }
                        retryError = e
                        shouldRetry = true
                    } finally {
                        cancelHandle?.dispose()
                        onCallFinished(call)
                    }

                    if (shouldRetry) {
                        val delayMs = retryBackoffMs.getOrElse(consecutive) { retryBackoffMs.lastOrNull() ?: 1500L }
                        consecutive++
                        totalRecoveries.incrementAndGet()
                        delayCancelable(delayMs, isStopped)
                        if (isStopped() && retryError != null) throw retryError
                    }
                }
            }
        }

        if (initialBytes > 0L) {
            onProgress(initialBytes, totalSize)
        }

        RandomAccessFile(partFile, "rw").use { raf ->
            if (truncateFresh || raf.length() != totalSize) {
                raf.setLength(totalSize)
            }
            val channel = raf.channel
            val workerJobs = ArrayList<kotlinx.coroutines.Deferred<Unit>>()

            // Worker 0 consumes the already-open initialResponse (zero wasted handshake/bytes).
            workerJobs.add(
                async(Dispatchers.IO) {
                    val buf = ByteArray(IO_BUFFER_BYTES)
                    var cur = firstChunk
                    var pos = initialStart
                    var spanWritten = 0L
                    try {
                        val body = initialResponse.body ?: throw IOException("Empty initial response body")
                        body.byteStream().use { stream ->
                            while (!isStopped()) {
                                if (initial200Active.get() && fallbackSingle.get()) {
                                    cur = ByteRange(cur.s, initialEnd)
                                }
                                val remaining = cur.e - pos + 1L
                                if (remaining <= 0L) {
                                    persistMeta()
                                    val next = synchronized(stateLock) {
                                        if (pos <= initialEnd && queue.isNotEmpty() && queue.first().s == pos) {
                                            queue.removeFirst()
                                        } else {
                                            null
                                        }
                                    }
                                    if (next != null) {
                                        cur = next
                                        spanWritten = 0L
                                        continue
                                    }
                                    break
                                }
                                val maxRead = minOf(buf.size.toLong(), remaining).toInt()
                                val n = stream.read(buf, 0, maxRead)
                                if (n < 0) break
                                if (n > 0) {
                                    writeAll(channel, buf, n, pos)
                                    recordRange(pos, pos + n - 1L)
                                    pos += n
                                    spanWritten += n
                                }
                            }
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: IOException) {
                        if (cancelled()) throw CancellationException("Download cancelled")
                        if (pos <= cur.e) {
                            persistMeta()
                            if (retriesAllowed <= 0 || totalRecoveries.get() >= totalRecoveryCap) {
                                abortFlag.set(true)
                                firstError.compareAndSet(null, e)
                                throw e
                            }
                            totalRecoveries.incrementAndGet()
                            synchronized(stateLock) { queue.addFirst(ByteRange(pos, cur.e)) }
                            val backoffIdx = if (spanWritten >= RETRY_PROGRESS_RESET_BYTES) 0 else 1
                            val delayMs = retryBackoffMs.getOrElse(backoffIdx) { retryBackoffMs.lastOrNull() ?: 800L }
                            delayCancelable(delayMs, isStopped)
                        }
                    } finally {
                        initial200Active.set(false)
                        runCatching { initialResponse.close() }
                    }

                    if (!isStopped() && pos <= cur.e) {
                        // Initial stream ended early (clean EOF before cur.e) -> requeue remaining tail.
                        persistMeta()
                        if (retriesAllowed <= 0 || totalRecoveries.get() >= totalRecoveryCap) {
                            val eofErr = IOException("Unexpected EOF in initial chunk at $pos/${cur.e}")
                            abortFlag.set(true)
                            firstError.compareAndSet(null, eofErr)
                            throw eofErr
                        }
                        totalRecoveries.incrementAndGet()
                        synchronized(stateLock) { queue.addFirst(ByteRange(pos, cur.e)) }
                    }
                    runRangeWorker(channel)
                },
            )

            val extra = minOf(concurrency - 1, synchronized(stateLock) { queue.size })
            repeat(extra) {
                workerJobs.add(
                    async(Dispatchers.IO) {
                        runRangeWorker(channel)
                    },
                )
            }

            try {
                workerJobs.awaitAll()
            } catch (t: Throwable) {
                abortFlag.set(true)
                runCatching { initialResponse.close() }
                workerJobs.forEach { it.cancel() }
                withContext(NonCancellable) {
                    workerJobs.forEach { runCatching { it.join() } }
                }
                runCatching { channel.force(false) }
                persistMeta()
                throw firstError.get() ?: t
            }

            channel.force(false)
            persistMeta()
        }

        val finalDone = synchronized(stateLock) { completedBytes(completed) }
        if (finalDone != totalSize) {
            throw IOException("Parallel download incomplete: $finalDone of $totalSize bytes")
        }
        onProgress(totalSize, totalSize)
    }

    private fun streamIntoPartFile(
        input: InputStream,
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
        FileOutputStream(partFile, append).use { fos ->
            BufferedOutputStream(fos, IO_BUFFER_BYTES).use { output ->
                input.use { stream ->
                    val buffer = ByteArray(IO_BUFFER_BYTES)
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
                output.flush()
                fos.fd.sync()
            }
        }
        if (rangeEnd >= 0L && expectedTotal > 0L && received == rangeEnd + 1L && received < expectedTotal) {
            return received
        }
        if (expectedTotal > 0L && received < expectedTotal) {
            throw IOException("Unexpected EOF at $received of $expectedTotal bytes")
        }
        return received
    }

    private fun ifRangeValidator(meta: DownloadPartMeta?): String? =
        meta?.etag?.trim()?.takeIf { isStrongETag(it) }
            ?: meta?.lastModified?.trim()?.takeIf { it.isNotEmpty() }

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
        if (meta.segmented) {
            if (limit <= 0L || limit > maxBytes || partFile.length() != limit) {
                clearPartFiles(partFile, metaFile)
                return null
            }
            val normalized = normalizeRanges(meta.completedRanges, limit)
            if (completedBytes(normalized) <= 0L) {
                clearPartFiles(partFile, metaFile)
                return null
            }
            return meta.copy(totalSize = limit, completedRanges = normalized)
        }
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
        segmented = prev?.segmented ?: false,
        completedRanges = prev?.completedRanges ?: emptyList(),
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
