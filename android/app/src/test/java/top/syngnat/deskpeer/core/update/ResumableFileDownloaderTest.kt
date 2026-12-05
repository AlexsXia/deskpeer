package top.syngnat.deskpeer.core.update

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeout
import okhttp3.OkHttpClient
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.BufferedReader
import java.io.File
import java.io.IOException
import java.io.InputStreamReader
import java.io.OutputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import kotlin.concurrent.thread

private class MiniHttpServer(
    private val handler: (headers: Map<String, String>, out: OutputStream) -> Unit,
) : AutoCloseable {
    private val serverSocket = ServerSocket(0, 16, InetAddress.getByName("127.0.0.1"))
    val port: Int get() = serverSocket.localPort
    val recordedHeaders = CopyOnWriteArrayList<Map<String, String>>()
    @Volatile
    private var running = true

    init {
        thread(isDaemon = true, name = "mini-http-test") {
            while (running) {
                val socket = runCatching { serverSocket.accept() }.getOrNull() ?: break
                thread(isDaemon = true, name = "mini-http-conn") {
                    try {
                        socket.use { s ->
                            val reader = BufferedReader(InputStreamReader(s.getInputStream(), Charsets.US_ASCII))
                            val requestLine = reader.readLine() ?: return@use
                            val headers = mutableMapOf<String, String>()
                            while (true) {
                                val line = reader.readLine() ?: break
                                if (line.isEmpty()) break
                                val idx = line.indexOf(':')
                                if (idx > 0) {
                                    headers[line.substring(0, idx).trim().lowercase()] = line.substring(idx + 1).trim()
                                }
                            }
                            if (requestLine.startsWith("GET ")) {
                                val snapshot = headers.toMap()
                                recordedHeaders.add(snapshot)
                                handler(snapshot, s.getOutputStream())
                            }
                        }
                    } catch (_: Throwable) {
                    }
                }
            }
        }
    }

    override fun close() {
        running = false
        runCatching { serverSocket.close() }
    }
}

private fun OutputStream.writeHttpResponse(
    statusLine: String,
    headers: List<Pair<String, String>>,
    body: ByteArray? = null,
    offset: Int = 0,
    length: Int = body?.size ?: 0,
) {
    val sb = StringBuilder()
    sb.append("HTTP/1.1 ").append(statusLine).append("\r\n")
    sb.append("Connection: close\r\n")
    for ((k, v) in headers) {
        sb.append(k).append(": ").append(v).append("\r\n")
    }
    sb.append("\r\n")
    write(sb.toString().toByteArray(Charsets.US_ASCII))
    if (body != null && length > 0) {
        write(body, offset, length)
    }
    flush()
}

class ResumableFileDownloaderTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    private fun samplePayload(size: Int): ByteArray = ByteArray(size) { i ->
        ((i * 37 + i / 251 + 13) and 0xff).toByte()
    }

    private fun sha256Hex(bytes: ByteArray): String =
        MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

    @Test
    fun resumesFrom90PercentAfterNetworkDrop() = runBlocking {
        val payload = samplePayload(200 * 1024)
        val sha = sha256Hex(payload)
        val dropAt = (payload.size * 9) / 10
        val requests = AtomicInteger(0)
        val secondHeaders = AtomicReference<Map<String, String>?>(null)
        val resumedBytesServed = AtomicLong(0)

        MiniHttpServer { headers, out ->
            val n = requests.incrementAndGet()
            if (n == 1) {
                out.writeHttpResponse(
                    statusLine = "200 OK",
                    headers = listOf(
                        "ETag" to "\"apk-v1\"",
                        "Content-Length" to payload.size.toString(),
                    ),
                    body = payload,
                    offset = 0,
                    length = dropAt,
                )
                return@MiniHttpServer
            }
            secondHeaders.set(headers)
            val remaining = payload.size - dropAt
            resumedBytesServed.set(remaining.toLong())
            out.writeHttpResponse(
                statusLine = "206 Partial Content",
                headers = listOf(
                    "ETag" to "\"apk-v1\"",
                    "Content-Range" to "bytes $dropAt-${payload.size - 1}/${payload.size}",
                    "Content-Length" to remaining.toString(),
                ),
                body = payload,
                offset = dropAt,
                length = remaining,
            )
        }.use { server ->
            val client = OkHttpClient()
            val dir = tempFolder.newFolder("updates")
            val partFile = File(dir, "deskpeer.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"

            try {
                ResumableFileDownloader.download(
                    client = client,
                    url = url,
                    sha256 = sha,
                    expectedSize = payload.size.toLong(),
                    userAgent = "DeskPeer-Test",
                    partFile = partFile,
                    metaFile = metaFile,
                    maxAutoRetries = 0,
                )
                fail("expected IOException on truncated first transfer")
            } catch (_: IOException) {
            }

            assertTrue(partFile.exists())
            assertEquals(dropAt.toLong(), partFile.length())
            val resumedProgress = ResumableFileDownloader.readResumableProgress(
                partFile = partFile,
                metaFile = metaFile,
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
            )
            assertNotNull(resumedProgress)
            assertEquals(0.90f, resumedProgress!!, 0.02f)

            val progressUpdates = mutableListOf<Long>()
            ResumableFileDownloader.download(
                client = client,
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
                onProgress = { received, _ -> progressUpdates.add(received) },
            )

            val hdrs = secondHeaders.get()
            assertNotNull(hdrs)
            assertEquals("bytes=$dropAt-", hdrs!!["range"])
            assertEquals("\"apk-v1\"", hdrs["if-range"])
            assertEquals("identity", hdrs["accept-encoding"])
            assertEquals((payload.size - dropAt).toLong(), resumedBytesServed.get())
            assertTrue(progressUpdates.first() >= dropAt.toLong())
            assertArrayEquals(payload, partFile.readBytes())
        }
    }

    @Test
    fun autoRetriesMidStreamDropWithoutFailing() = runBlocking {
        val payload = samplePayload(128 * 1024)
        val sha = sha256Hex(payload)
        val cut = payload.size / 2
        val requests = AtomicInteger(0)
        val retryRange = AtomicReference<String?>(null)

        MiniHttpServer { headers, out ->
            val n = requests.incrementAndGet()
            if (n == 1) {
                out.writeHttpResponse(
                    statusLine = "200 OK",
                    headers = listOf(
                        "ETag" to "\"v1\"",
                        "Content-Length" to payload.size.toString(),
                    ),
                    body = payload,
                    offset = 0,
                    length = cut,
                )
                return@MiniHttpServer
            }
            retryRange.set(headers["range"])
            val remaining = payload.size - cut
            out.writeHttpResponse(
                statusLine = "206 Partial Content",
                headers = listOf(
                    "ETag" to "\"v1\"",
                    "Content-Range" to "bytes $cut-${payload.size - 1}/${payload.size}",
                    "Content-Length" to remaining.toString(),
                ),
                body = payload,
                offset = cut,
                length = remaining,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "auto.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"

            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 2,
                retryBackoffMs = listOf(10L),
            )

            assertEquals(2, requests.get())
            assertEquals("bytes=$cut-", retryRange.get())
            assertArrayEquals(payload, partFile.readBytes())
        }
    }

    @Test
    fun fallsBackToFullDownloadWhenServerReturns200OrETagChanges() = runBlocking {
        val oldPayload = samplePayload(40 * 1024)
        val newPayload = samplePayload(60 * 1024).also { it[0] = (it[0].toInt() xor 0xff).toByte() }
        val oldSha = sha256Hex(oldPayload)
        val newSha = sha256Hex(newPayload)

        MiniHttpServer { _, out ->
            out.writeHttpResponse(
                statusLine = "200 OK",
                headers = listOf(
                    "ETag" to "\"new\"",
                    "Content-Length" to newPayload.size.toString(),
                ),
                body = newPayload,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "fallback.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"

            partFile.writeBytes(oldPayload.copyOf(20 * 1024))
            metaFile.writeText("""{"url":"$url","sha256":"$oldSha","totalSize":${oldPayload.size},"etag":"\"old\""}""")

            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = oldSha,
                expectedSize = oldPayload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )
            assertArrayEquals(newPayload, partFile.readBytes())

            partFile.writeBytes(oldPayload)
            metaFile.writeText("""{"url":"$url","sha256":"$oldSha","totalSize":${oldPayload.size}}""")
            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = newSha,
                expectedSize = newPayload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )
            assertArrayEquals(newPayload, partFile.readBytes())
        }
    }

    @Test
    fun handles416AlreadyCompleteAndOversizedPart() = runBlocking {
        val payload = samplePayload(32 * 1024)
        val sha = sha256Hex(payload)

        MiniHttpServer { headers, out ->
            if (headers["range"] != null) {
                out.writeHttpResponse(
                    statusLine = "416 Range Not Satisfiable",
                    headers = listOf(
                        "Content-Range" to "bytes */${payload.size}",
                        "Content-Length" to "0",
                    ),
                )
                return@MiniHttpServer
            }
            out.writeHttpResponse(
                statusLine = "200 OK",
                headers = listOf("Content-Length" to payload.size.toString()),
                body = payload,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "range416.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"

            partFile.writeBytes(payload)
            metaFile.writeText("""{"url":"$url","sha256":"$sha","totalSize":0}""")
            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = 0L,
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )
            assertArrayEquals(payload, partFile.readBytes())

            partFile.writeBytes(payload + byteArrayOf(1, 2, 3, 4))
            metaFile.writeText("""{"url":"$url","sha256":"$sha","totalSize":0}""")
            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = 0L,
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )
            assertArrayEquals(payload, partFile.readBytes())
            assertFalse(File(tempFolder.root, "range416.apk.part.meta.tmp").exists())
        }
    }

    @Test
    fun weakETagSkippedInIfRangeAndFallsBackToLastModified() = runBlocking {
        val payload = samplePayload(8 * 1024)
        val sha = sha256Hex(payload)
        val cached = 4 * 1024
        val lastMod = "Wed, 02 Dec 2026 10:00:00 GMT"
        val sawHeaders = AtomicReference<Map<String, String>?>(null)

        MiniHttpServer { headers, out ->
            sawHeaders.set(headers)
            val remaining = payload.size - cached
            out.writeHttpResponse(
                statusLine = "206 Partial Content",
                headers = listOf(
                    "ETag" to "W/\"weak-etag\"",
                    "Last-Modified" to lastMod,
                    "Content-Range" to "bytes $cached-${payload.size - 1}/${payload.size}",
                    "Content-Length" to remaining.toString(),
                ),
                body = payload,
                offset = cached,
                length = remaining,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "weak.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/weak.apk"
            partFile.writeBytes(payload.copyOf(cached))
            metaFile.writeText(
                """{"url":"$url","sha256":"$sha","totalSize":${payload.size},"etag":"W/\"weak-etag\"","lastModified":"$lastMod"}""",
            )

            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )

            val hdrs = sawHeaders.get()
            assertNotNull(hdrs)
            assertEquals(lastMod, hdrs!!["if-range"])
            assertEquals("identity", hdrs["accept-encoding"])
            assertArrayEquals(payload, partFile.readBytes())
        }

        assertFalse(ResumableFileDownloader.isStrongETag("W/\"abc\""))
        assertFalse(ResumableFileDownloader.isStrongETag("w/\"abc\""))
        assertFalse(ResumableFileDownloader.isStrongETag("abc"))
        assertFalse(ResumableFileDownloader.isStrongETag(""))
        assertTrue(ResumableFileDownloader.isStrongETag("\"strong\""))
    }

    @Test
    fun rejects206ETagAndTotalSizeMismatchAndFailsFastAfterFallback() = runBlocking {
        val oldPayload = samplePayload(10 * 1024)
        val newPayload = samplePayload(12 * 1024).also { it[0] = (it[0].toInt() xor 0x3c).toByte() }
        val sha = sha256Hex(newPayload)
        val requests = AtomicInteger(0)

        MiniHttpServer { headers, out ->
            val n = requests.incrementAndGet()
            if (n == 1 && headers["range"] != null) {
                // Strong ETag conflicts with cached strong ETag!
                out.writeHttpResponse(
                    statusLine = "206 Partial Content",
                    headers = listOf(
                        "ETag" to "\"different\"",
                        "Content-Range" to "bytes 5120-${oldPayload.size - 1}/${oldPayload.size}",
                        "Content-Length" to (oldPayload.size - 5120).toString(),
                    ),
                    body = oldPayload,
                    offset = 5120,
                    length = oldPayload.size - 5120,
                )
                return@MiniHttpServer
            }
            out.writeHttpResponse(
                statusLine = "200 OK",
                headers = listOf(
                    "ETag" to "\"different\"",
                    "Content-Length" to newPayload.size.toString(),
                ),
                body = newPayload,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "mismatch206.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"
            partFile.writeBytes(oldPayload.copyOf(5120))
            metaFile.writeText(
                """{"url":"$url","sha256":"$sha","totalSize":${oldPayload.size},"etag":"\"original\""}""",
            )

            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = 0L,
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )

            assertEquals(2, requests.get())
            assertArrayEquals(newPayload, partFile.readBytes())
        }

        // Server that always returns malformed 206 must fail fast after 1 fallback without burning retries.
        val badCalls = AtomicInteger(0)
        MiniHttpServer { _, out ->
            badCalls.incrementAndGet()
            out.writeHttpResponse(
                statusLine = "206 Partial Content",
                headers = listOf(
                    "Content-Range" to "bytes 0-99/100",
                    "Content-Length" to "100",
                ),
                body = ByteArray(100),
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "bad206.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/bad.apk"
            partFile.writeBytes(ByteArray(50))
            metaFile.writeText("""{"url":"$url","sha256":"$sha","totalSize":100}""")

            try {
                ResumableFileDownloader.download(
                    client = OkHttpClient(),
                    url = url,
                    sha256 = sha,
                    expectedSize = 100L,
                    userAgent = "DeskPeer-Test",
                    partFile = partFile,
                    metaFile = metaFile,
                    maxAutoRetries = 5,
                    retryBackoffMs = listOf(10L),
                )
                fail("expected IOException on persistent invalid 206")
            } catch (_: IOException) {
            }
            assertEquals("must fail fast without burning retry budget", 2, badCalls.get())
        }
    }

    @Test
    fun parseContentRangeRejectsMalformedBoundsAndSubRange206AdvancesCleanly() = runBlocking {
        assertNull(ResumableFileDownloader.parseContentRange("bytes 0-10/10"))
        assertNull(ResumableFileDownloader.parseContentRange("bytes 0-11/10"))
        assertNull(ResumableFileDownloader.parseContentRange("bytes 0-0/0"))
        assertNull(ResumableFileDownloader.parseContentRange("bytes 10-5/20"))
        assertNull(ResumableFileDownloader.parseContentRange("bytes 0-${Long.MAX_VALUE}/*"))
        assertEquals(ContentRange(0L, 9L, 10L), ResumableFileDownloader.parseContentRange("bytes 0-9/10"))
        assertEquals(ContentRange(-1L, -1L, 10L), ResumableFileDownloader.parseContentRange("bytes */10"))

        val payload = samplePayload(10 * 1024)
        val sha = sha256Hex(payload)
        val chunkSize = 2048
        val reqs = AtomicInteger(0)

        MiniHttpServer { headers, out ->
            reqs.incrementAndGet()
            val start = headers["range"]!!.removePrefix("bytes=").removeSuffix("-").toInt()
            val end = minOf(start + chunkSize - 1, payload.size - 1)
            val len = end - start + 1
            out.writeHttpResponse(
                statusLine = "206 Partial Content",
                headers = listOf(
                    "ETag" to "\"chunked\"",
                    "Content-Range" to "bytes $start-$end/${payload.size}",
                    "Content-Length" to len.toString(),
                ),
                body = payload,
                offset = start,
                length = len,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "subrange.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/subrange.apk"
            partFile.writeBytes(payload.copyOf(chunkSize))
            metaFile.writeText("""{"url":"$url","sha256":"$sha","totalSize":${payload.size},"etag":"\"chunked\""}""")

            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0, // 4 bounded 206 chunks must succeed with 0 retries allowed
            )
            assertEquals(4, reqs.get())
            assertArrayEquals(payload, partFile.readBytes())
        }
    }

    @Test
    fun rejects416WhenTotalMismatchesExpectedSize() = runBlocking {
        val fullPayload = samplePayload(16 * 1024)
        val halfPayload = fullPayload.copyOf(8 * 1024)
        val sha = sha256Hex(fullPayload)
        val requests = AtomicInteger(0)

        MiniHttpServer { headers, out ->
            requests.incrementAndGet()
            if (headers["range"] != null) {
                // Server reports total == halfPayload.size, which conflicts with expectedSize == fullPayload.size!
                out.writeHttpResponse(
                    statusLine = "416 Range Not Satisfiable",
                    headers = listOf(
                        "Content-Range" to "bytes */${halfPayload.size}",
                        "Content-Length" to "0",
                    ),
                )
                return@MiniHttpServer
            }
            out.writeHttpResponse(
                statusLine = "200 OK",
                headers = listOf("Content-Length" to fullPayload.size.toString()),
                body = fullPayload,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "mismatch416.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"
            partFile.writeBytes(halfPayload)
            metaFile.writeText("""{"url":"$url","sha256":"$sha","totalSize":${fullPayload.size}}""")

            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = url,
                sha256 = sha,
                expectedSize = fullPayload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                maxAutoRetries = 0,
            )

            assertEquals(2, requests.get())
            assertArrayEquals(fullPayload, partFile.readBytes())
        }
    }

    @Test
    fun enforcesMaxBytesCapAndValidatesSafeUpdateFileNames() = runBlocking {
        val payload = samplePayload(4096)
        val sha = sha256Hex(payload)

        MiniHttpServer { _, out ->
            // Omit Content-Length to verify streaming cap enforcement too.
            out.writeHttpResponse(
                statusLine = "200 OK",
                headers = emptyList(),
                body = payload,
            )
        }.use { server ->
            val partFile = File(tempFolder.root, "capped.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/big.apk"

            try {
                ResumableFileDownloader.download(
                    client = OkHttpClient(),
                    url = url,
                    sha256 = sha,
                    expectedSize = 0L,
                    userAgent = "DeskPeer-Test",
                    partFile = partFile,
                    metaFile = metaFile,
                    maxAutoRetries = 0,
                    maxBytes = 2048L,
                )
                fail("expected IOException when stream exceeds maxBytes")
            } catch (_: IOException) {
            }
            assertFalse(partFile.exists())
        }

        val updatesDir = tempFolder.newFolder("safe-updates")
        val unsafeNames = listOf("", " ", ".", "..", "../evil.apk", "sub/evil.apk", "sub\\evil.apk", "a..b.apk", "bad\u0000.apk", " lead.apk")
        for (bad in unsafeNames) {
            assertFalse("expected unsafe: $bad", ResumableFileDownloader.isSafeUpdateFileName(bad))
            assertNull("expected null resolved path: $bad", ResumableFileDownloader.resolveSafeUpdateFile(updatesDir, bad))
        }
        val good = ResumableFileDownloader.resolveSafeUpdateFile(updatesDir, "deskpeer-android-0.0.53-universal.apk")
        assertNotNull(good)
        assertEquals(updatesDir.canonicalFile, good!!.parentFile)
    }

    @Test
    fun cancelAndImmediateRestartCoordinatorIsRaceFree() = runBlocking {
        val payload = samplePayload(32 * 1024)
        val sha = sha256Hex(payload)
        val firstConnected = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val requestIndex = AtomicInteger(0)

        MiniHttpServer { _, out ->
            val idx = requestIndex.incrementAndGet()
            if (idx == 1) {
                // Stream first half then block so coroutine cancellation must abort the active OkHttp call.
                out.writeHttpResponse(
                    statusLine = "200 OK",
                    headers = listOf("Content-Length" to payload.size.toString()),
                    body = payload,
                    offset = 0,
                    length = 4096,
                )
                firstConnected.countDown()
                releaseFirst.await(5, TimeUnit.SECONDS)
                return@MiniHttpServer
            }
            out.writeHttpResponse(
                statusLine = "200 OK",
                headers = listOf("Content-Length" to payload.size.toString()),
                body = payload,
            )
        }.use { server ->
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
            val coordinator = UpdateDownloadCoordinator(scope)
            val dir = tempFolder.newFolder("coord")
            val partFile = File(dir, "app.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            val url = "http://127.0.0.1:${server.port}/app.apk"
            val client = OkHttpClient()

            val firstCleaned = CompletableDeferred<Unit>()
            val secondDone = CompletableDeferred<Boolean>()
            val activeConcurrent = AtomicInteger(0)
            val maxConcurrent = AtomicInteger(0)

            val job1 = coordinator.startDownload { cancelFlag ->
                coordinator.operationMutex.withLock {
                    val c = activeConcurrent.incrementAndGet()
                    maxConcurrent.accumulateAndGet(c, ::maxOf)
                    try {
                        ResumableFileDownloader.download(
                            client = client,
                            url = url,
                            sha256 = sha,
                            expectedSize = payload.size.toLong(),
                            userAgent = "DeskPeer-Test",
                            partFile = partFile,
                            metaFile = metaFile,
                            maxAutoRetries = 0,
                            isCancelled = { cancelFlag.get() },
                            onCallStarted = { coordinator.registerCall(cancelFlag, it) },
                        )
                    } catch (e: CancellationException) {
                        ResumableFileDownloader.clearPartFiles(partFile, metaFile)
                        firstCleaned.complete(Unit)
                        throw e
                    } finally {
                        activeConcurrent.decrementAndGet()
                    }
                }
            }
            assertNotNull(job1)
            assertTrue("first download did not reach server", firstConnected.await(5, TimeUnit.SECONDS))

            // Cancel first download and IMMEDIATELY start second download!
            coordinator.cancelDownload()
            val job2 = coordinator.startDownload { cancelFlag ->
                coordinator.operationMutex.withLock {
                    val c = activeConcurrent.incrementAndGet()
                    maxConcurrent.accumulateAndGet(c, ::maxOf)
                    try {
                        assertFalse("new download must get a fresh false cancelFlag", cancelFlag.get())
                        ResumableFileDownloader.download(
                            client = client,
                            url = url,
                            sha256 = sha,
                            expectedSize = payload.size.toLong(),
                            userAgent = "DeskPeer-Test",
                            partFile = partFile,
                            metaFile = metaFile,
                            maxAutoRetries = 0,
                            isCancelled = { cancelFlag.get() },
                            onCallStarted = { coordinator.registerCall(cancelFlag, it) },
                        )
                        secondDone.complete(true)
                    } catch (t: Throwable) {
                        secondDone.completeExceptionally(t)
                        throw t
                    } finally {
                        activeConcurrent.decrementAndGet()
                    }
                }
            }
            assertNotNull(job2)
            assertSame("activeJob must point to job2", job2, coordinator.activeJob())

            releaseFirst.countDown()
            withTimeout(5_000L) {
                firstCleaned.await()
                assertTrue(secondDone.await())
                job2!!.join()
            }
            assertEquals(1, maxConcurrent.get())
            assertArrayEquals(payload, partFile.readBytes())
            assertNull("activeJob cleared after job2 finishes", coordinator.activeJob())

            // Verify idle cancel runs cleanup under operationMutex.
            val idleCleaned = CompletableDeferred<Unit>()
            coordinator.cancelDownload(
                onIdleCleanup = {
                    ResumableFileDownloader.clearPartFiles(partFile, metaFile)
                    idleCleaned.complete(Unit)
                },
            )
            withTimeout(5_000L) { idleCleaned.await() }
            assertFalse(partFile.exists())
            scope.cancel()
        }
    }

    @Test
    fun parallelDownloadUsesMultipleConnectionsAndBeatsSingleStream() = runBlocking {
        val payload = samplePayload(256 * 1024)
        val sha = sha256Hex(payload)
        val inFlight = AtomicInteger(0)
        val maxInFlight = AtomicInteger(0)

        fun writeThrottled(out: OutputStream, offset: Int, length: Int) {
            var pos = offset
            val end = offset + length
            while (pos < end) {
                val n = minOf(16 * 1024, end - pos)
                out.write(payload, pos, n)
                out.flush()
                pos += n
                Thread.sleep(15L)
            }
        }

        MiniHttpServer { headers, out ->
            val cur = inFlight.incrementAndGet()
            maxInFlight.accumulateAndGet(cur, ::maxOf)
            try {
                val range = headers["range"]
                if (range != null && range.startsWith("bytes=")) {
                    val parts = range.removePrefix("bytes=").split("-")
                    val start = parts[0].toInt()
                    val end = if (parts.size > 1 && parts[1].isNotEmpty()) parts[1].toInt() else payload.size - 1
                    val len = end - start + 1
                    out.writeHttpResponse(
                        statusLine = "206 Partial Content",
                        headers = listOf(
                            "Accept-Ranges" to "bytes",
                            "ETag" to "\"par-apk-v1\"",
                            "Content-Range" to "bytes $start-$end/${payload.size}",
                            "Content-Length" to len.toString(),
                        ),
                    )
                    writeThrottled(out, start, len)
                } else {
                    out.writeHttpResponse(
                        statusLine = "200 OK",
                        headers = listOf(
                            "Accept-Ranges" to "bytes",
                            "ETag" to "\"par-apk-v1\"",
                            "Content-Length" to payload.size.toString(),
                        ),
                    )
                    writeThrottled(out, 0, payload.size)
                }
            } finally {
                inFlight.decrementAndGet()
            }
        }.use { server ->
            val url = "http://127.0.0.1:${server.port}/par.apk"
            val client = OkHttpClient()

            val singlePart = File(tempFolder.root, "single.apk.part")
            val t0 = System.nanoTime()
            ResumableFileDownloader.download(
                client = client,
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = singlePart,
                metaFile = ResumableFileDownloader.metaFileFor(singlePart),
                concurrency = 1,
                maxAutoRetries = 0,
            )
            val singleMs = (System.nanoTime() - t0) / 1_000_000L
            assertArrayEquals(payload, singlePart.readBytes())

            maxInFlight.set(0)
            val parPart = File(tempFolder.root, "parallel.apk.part")
            val t1 = System.nanoTime()
            ResumableFileDownloader.download(
                client = client,
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = parPart,
                metaFile = ResumableFileDownloader.metaFileFor(parPart),
                concurrency = 4,
                parallelThresholdBytes = 64L * 1024L,
                chunkSizeBytes = 64L * 1024L,
                maxAutoRetries = 0,
            )
            val parMs = (System.nanoTime() - t1) / 1_000_000L
            assertArrayEquals(payload, parPart.readBytes())
            assertTrue("expected >= 3 concurrent range connections, got ${maxInFlight.get()}", maxInFlight.get() >= 3)
            assertTrue("expected parallel (${parMs}ms) faster than single (${singleMs}ms)", parMs < singleMs)
        }
    }

    @Test
    fun parallelDownloadPersistsSegmentsAndResumesOnlyMissing() = runBlocking {
        val payload = samplePayload(256 * 1024)
        val sha = sha256Hex(payload)
        val failLast = AtomicInteger(1)
        val resumedServed = AtomicLong(0L)
        val firstProgressRecorded = CountDownLatch(1)
        val lastChunkFailed = CountDownLatch(1)

        MiniHttpServer { headers, out ->
            val range = headers["range"]
            if (range == null) {
                out.writeHttpResponse(
                    statusLine = "200 OK",
                    headers = listOf(
                        "Accept-Ranges" to "bytes",
                        "ETag" to "\"seg-v1\"",
                        "Content-Length" to payload.size.toString(),
                    ),
                    body = payload,
                    offset = 0,
                    length = 64 * 1024,
                )
                // Keep the 200 OK socket open (without feeding later chunks) until the
                // failing range chunk has returned 502, so worker 0 can never silently
                // stream all remaining bytes over the initial connection.
                lastChunkFailed.await(5, TimeUnit.SECONDS)
                return@MiniHttpServer
            }
            val parts = range.removePrefix("bytes=").split("-")
            val start = parts[0].toInt()
            val end = if (parts.size > 1 && parts[1].isNotEmpty()) parts[1].toInt() else payload.size - 1
            if (failLast.get() == 1 && start >= 192 * 1024) {
                firstProgressRecorded.await(5, TimeUnit.SECONDS)
                lastChunkFailed.countDown()
                out.writeHttpResponse(
                    statusLine = "502 Bad Gateway",
                    headers = listOf("Content-Length" to "0"),
                )
                return@MiniHttpServer
            }
            val len = end - start + 1
            if (failLast.get() == 0) {
                resumedServed.addAndGet(len.toLong())
            }
            out.writeHttpResponse(
                statusLine = "206 Partial Content",
                headers = listOf(
                    "Accept-Ranges" to "bytes",
                    "ETag" to "\"seg-v1\"",
                    "Content-Range" to "bytes $start-$end/${payload.size}",
                    "Content-Length" to len.toString(),
                ),
                body = payload,
                offset = start,
                length = len,
            )
        }.use { server ->
            val url = "http://127.0.0.1:${server.port}/seg.apk"
            val client = OkHttpClient()
            val partFile = File(tempFolder.root, "seg.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)

            try {
                ResumableFileDownloader.download(
                    client = client,
                    url = url,
                    sha256 = sha,
                    expectedSize = payload.size.toLong(),
                    userAgent = "DeskPeer-Test",
                    partFile = partFile,
                    metaFile = metaFile,
                    concurrency = 4,
                    parallelThresholdBytes = 64L * 1024L,
                    chunkSizeBytes = 64L * 1024L,
                    maxAutoRetries = 0,
                    onProgress = { received, _ ->
                        if (received >= 64L * 1024L) {
                            firstProgressRecorded.countDown()
                        }
                    },
                )
                fail("expected failure when last chunk returns 502 with maxAutoRetries=0")
            } catch (_: IOException) {
            }

            val partialProgress = ResumableFileDownloader.readResumableProgress(
                partFile = partFile,
                metaFile = metaFile,
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
            )
            assertNotNull("expected partial segmented progress recorded", partialProgress)
            assertTrue("expected partial progress in (0, 1), got $partialProgress", partialProgress!! > 0f && partialProgress < 1f)

            failLast.set(0)
            ResumableFileDownloader.download(
                client = client,
                url = url,
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                concurrency = 4,
                parallelThresholdBytes = 64L * 1024L,
                chunkSizeBytes = 64L * 1024L,
                maxAutoRetries = 0,
            )
            assertArrayEquals(payload, partFile.readBytes())
            assertTrue(
                "expected segmented resume to fetch fewer than full bytes (${resumedServed.get()} < ${payload.size})",
                resumedServed.get() < payload.size.toLong(),
            )
        }
    }

    @Test
    fun singleStreamProgressResetsRetryBudgetAcrossManyDrops() = runBlocking {
        val payload = samplePayload(440 * 1024)
        val sha = sha256Hex(payload)
        val dropEvery = 80 * 1024
        val requests = AtomicInteger(0)

        MiniHttpServer { headers, out ->
            requests.incrementAndGet()
            val start = headers["range"]?.removePrefix("bytes=")?.substringBefore("-")?.toIntOrNull() ?: 0
            val end = minOf(start + dropEvery, payload.size)
            val sendLen = end - start
            if (start == 0) {
                out.writeHttpResponse(
                    statusLine = "200 OK",
                    headers = listOf(
                        "ETag" to "\"flaky-apk\"",
                        "Content-Length" to payload.size.toString(),
                    ),
                    body = payload,
                    offset = 0,
                    length = sendLen,
                )
            } else {
                out.writeHttpResponse(
                    statusLine = "206 Partial Content",
                    headers = listOf(
                        "ETag" to "\"flaky-apk\"",
                        "Content-Range" to "bytes $start-${payload.size - 1}/${payload.size}",
                        "Content-Length" to (payload.size - start).toString(),
                    ),
                    body = payload,
                    offset = start,
                    length = sendLen,
                )
            }
        }.use { server ->
            val partFile = File(tempFolder.root, "flaky.apk.part")
            val metaFile = ResumableFileDownloader.metaFileFor(partFile)
            ResumableFileDownloader.download(
                client = OkHttpClient(),
                url = "http://127.0.0.1:${server.port}/flaky.apk",
                sha256 = sha,
                expectedSize = payload.size.toLong(),
                userAgent = "DeskPeer-Test",
                partFile = partFile,
                metaFile = metaFile,
                concurrency = 1,
                maxAutoRetries = 2,
                retryBackoffMs = listOf(5L),
            )
            assertArrayEquals(payload, partFile.readBytes())
            assertTrue("expected >= 6 requests across 5 drops, got ${requests.get()}", requests.get() >= 6)
        }
    }
}
