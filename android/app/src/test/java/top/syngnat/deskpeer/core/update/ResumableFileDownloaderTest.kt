package top.syngnat.deskpeer.core.update

import okhttp3.OkHttpClient
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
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
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread

private class MiniHttpServer(
    private val handler: (headers: Map<String, String>, out: OutputStream) -> Unit,
) : AutoCloseable {
    private val serverSocket = ServerSocket(0, 16, InetAddress.getByName("127.0.0.1"))
    val port: Int get() = serverSocket.localPort
    @Volatile
    private var running = true

    init {
        thread(isDaemon = true, name = "mini-http-test") {
            while (running) {
                val socket = runCatching { serverSocket.accept() }.getOrNull() ?: break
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
                            handler(headers, s.getOutputStream())
                        }
                    }
                } catch (_: Throwable) {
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
    fun resumesFrom90PercentAfterNetworkDrop() {
        val payload = samplePayload(200 * 1024)
        val sha = sha256Hex(payload)
        val dropAt = (payload.size * 9) / 10
        val requests = AtomicInteger(0)
        val secondRange = AtomicInteger(0)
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
            val range = headers["range"]
            val ifRange = headers["if-range"]
            assertEquals("bytes=$dropAt-", range)
            assertEquals("\"apk-v1\"", ifRange)
            secondRange.incrementAndGet()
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

            assertEquals(1, secondRange.get())
            assertEquals((payload.size - dropAt).toLong(), resumedBytesServed.get())
            assertTrue(progressUpdates.first() >= dropAt.toLong())
            assertArrayEquals(payload, partFile.readBytes())
        }
    }

    @Test
    fun autoRetriesMidStreamDropWithoutFailing() {
        val payload = samplePayload(128 * 1024)
        val sha = sha256Hex(payload)
        val cut = payload.size / 2
        val requests = AtomicInteger(0)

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
            assertEquals("bytes=$cut-", headers["range"])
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
            assertArrayEquals(payload, partFile.readBytes())
        }
    }

    @Test
    fun fallsBackToFullDownloadWhenServerReturns200OrETagChanges() {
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
    fun handles416AlreadyCompleteAndOversizedPart() {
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
}
