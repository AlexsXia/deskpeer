package top.syngnat.deskpeer.core.update

import kotlinx.serialization.Serializable
import okhttp3.Credentials
import okhttp3.Dns
import okhttp3.OkHttpClient
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.Socket
import java.net.SocketAddress
import java.net.URI
import javax.net.SocketFactory

/**
 * Per-device proxy configuration used exclusively for update checks and APK downloads.
 * Signaling WebSockets and WebRTC/TURN media sessions are never routed through this proxy.
 */
@Serializable
data class UpdateProxyConfig(
    val mode: String = MODE_SYSTEM,
    val scheme: String = SCHEME_HTTP,
    val address: String = "",
    val username: String = "",
    val password: String = "",
) {
    fun normalized(): UpdateProxyConfig {
        val rawMode = mode.trim().lowercase()
        val normMode = when (rawMode) {
            MODE_DIRECT, MODE_MANUAL, MODE_SYSTEM -> rawMode
            else -> MODE_SYSTEM
        }
        var normScheme = normalizeScheme(scheme)
        var normAddr = address.trim()
        var normUser = username.trim()
        var normPass = password

        if (normAddr.contains("://")) {
            runCatching { URI(normAddr) }.getOrNull()?.let { uri ->
                val uriScheme = normalizeScheme(uri.scheme.orEmpty())
                if (uriScheme.isNotEmpty()) normScheme = uriScheme
                val host = uri.host
                val port = uri.port
                if (!host.isNullOrBlank() && port in 1..65535) {
                    normAddr = if (host.contains(":") && !host.startsWith("[")) "[$host]:$port" else "$host:$port"
                } else if (!uri.rawAuthority.isNullOrBlank()) {
                    normAddr = uri.rawAuthority.substringAfterLast('@')
                }
                val userInfo = uri.userInfo
                if (!userInfo.isNullOrEmpty()) {
                    val colon = userInfo.indexOf(':')
                    if (colon >= 0) {
                        if (normUser.isEmpty()) normUser = userInfo.substring(0, colon)
                        if (normPass.isEmpty()) normPass = userInfo.substring(colon + 1)
                    } else if (normUser.isEmpty()) {
                        normUser = userInfo
                    }
                }
            }
        }
        normAddr = normAddr.trimEnd('/')
        if (normScheme.isEmpty()) normScheme = SCHEME_HTTP

        return UpdateProxyConfig(
            mode = normMode,
            scheme = normScheme,
            address = normAddr,
            username = normUser,
            password = normPass,
        )
    }

    fun parseHostPort(): Pair<String, Int>? {
        val norm = normalized()
        val raw = norm.address
        if (raw.isEmpty() || raw.any { it.isWhitespace() || it == '/' || it == '\\' || it == '@' }) {
            return null
        }
        val host: String
        val portStr: String
        if (raw.startsWith("[")) {
            val close = raw.indexOf(']')
            if (close <= 1 || close + 2 >= raw.length || raw[close + 1] != ':') return null
            host = raw.substring(1, close).trim()
            portStr = raw.substring(close + 2).trim()
        } else {
            val colon = raw.lastIndexOf(':')
            if (colon <= 0 || colon + 1 >= raw.length) return null
            host = raw.substring(0, colon).trim()
            portStr = raw.substring(colon + 1).trim()
            if (host.contains(':')) return null
        }
        if (host.isEmpty()) return null
        val port = portStr.toIntOrNull() ?: return null
        if (port !in 1..65535) return null
        return host to port
    }

    fun validate(): String? {
        val norm = normalized()
        if (norm.mode != MODE_MANUAL) return null
        if (norm.address.isEmpty()) return "Proxy address is required (e.g. 127.0.0.1:7890)"
        if (parseHostPort() == null) return "Proxy address must be host:port (port 1-65535)"
        if (norm.scheme != SCHEME_HTTP && norm.scheme != SCHEME_SOCKS5) {
            return "Unsupported proxy protocol: ${norm.scheme}"
        }
        return null
    }

    fun displaySummary(): String {
        val norm = normalized()
        if (norm.mode != MODE_MANUAL || norm.address.isEmpty()) return norm.mode
        return "${norm.scheme}://${norm.address}"
    }

    fun applyTo(builder: OkHttpClient.Builder): OkHttpClient.Builder {
        val norm = normalized()
        when (norm.mode) {
            MODE_DIRECT -> {
                builder.proxy(Proxy.NO_PROXY)
            }
            MODE_MANUAL -> {
                val (host, port) = norm.parseHostPort()
                    ?: throw IllegalArgumentException(norm.validate() ?: "Invalid proxy address")
                if (norm.scheme == SCHEME_SOCKS5) {
                    // Use dedicated RFC 1928/1929 Socket subclass + deferred remote-DNS so SOCKS5 auth
                    // never touches JVM-wide java.net.Authenticator, keeps a real OS FileDescriptor for
                    // Conscrypt TLS, and resolves hostnames on the proxy (socks5h semantics).
                    builder.proxy(Proxy.NO_PROXY)
                    builder.dns(Socks5RemoteDns)
                    builder.socketFactory(Socks5SocketFactory(host, port, norm.username, norm.password))
                } else {
                    builder.proxy(Proxy(Proxy.Type.HTTP, InetSocketAddress.createUnresolved(host, port)))
                    if (norm.username.isNotEmpty() || norm.password.isNotEmpty()) {
                        val basic = Credentials.basic(norm.username, norm.password)
                        builder.proxyAuthenticator { _, response ->
                            if (response.request.header("Proxy-Authorization") != null) {
                                null
                            } else {
                                response.request.newBuilder()
                                    .header("Proxy-Authorization", basic)
                                    .build()
                            }
                        }
                    }
                }
            }
            else -> {
                // System proxy: leave OkHttp default ProxySelector active.
            }
        }
        return builder
    }

    fun redactMessage(raw: String): String {
        var msg = raw
        if (password.isNotEmpty()) {
            msg = msg.replace(password, "***")
        }
        return msg
    }

    companion object {
        const val MODE_SYSTEM = "system"
        const val MODE_DIRECT = "direct"
        const val MODE_MANUAL = "manual"

        const val SCHEME_HTTP = "http"
        const val SCHEME_SOCKS5 = "socks5"

        fun normalizeScheme(raw: String): String = when (raw.trim().lowercase()) {
            "http", "https" -> SCHEME_HTTP
            "socks5", "socks5h", "socks" -> SCHEME_SOCKS5
            else -> ""
        }
    }
}

/**
 * Lightweight RFC 1928 / RFC 1929 SOCKS5 SocketFactory.
 * Extends [Socket] directly so Conscrypt SSLSocketFactory wraps the genuine underlying FileDescriptor.
 */
internal class Socks5SocketFactory(
    private val proxyHost: String,
    private val proxyPort: Int,
    private val username: String = "",
    private val password: String = "",
) : SocketFactory() {
    override fun createSocket(): Socket = Socks5TunnelSocket(proxyHost, proxyPort, username, password)

    override fun createSocket(host: String, port: Int): Socket = createSocket().apply {
        connect(InetSocketAddress.createUnresolved(host, port))
    }

    override fun createSocket(host: String, port: Int, localHost: InetAddress, localPort: Int): Socket =
        createSocket(host, port)

    override fun createSocket(host: InetAddress, port: Int): Socket = createSocket().apply {
        connect(InetSocketAddress(host, port))
    }

    override fun createSocket(address: InetAddress, port: Int, localAddress: InetAddress, localPort: Int): Socket =
        createSocket(address, port)
}

private class Socks5TunnelSocket(
    private val proxyHost: String,
    private val proxyPort: Int,
    private val username: String,
    private val password: String,
) : Socket() {
    override fun connect(endpoint: SocketAddress) {
        connect(endpoint, 0)
    }

    override fun connect(endpoint: SocketAddress, timeout: Int) {
        val target = endpoint as? InetSocketAddress
            ?: throw IOException("Unsupported socket address for SOCKS5: $endpoint")
        val proxyAddr = InetSocketAddress(proxyHost, proxyPort)
        super.connect(proxyAddr, timeout)
        val prevTimeout = soTimeout
        if (timeout > 0) {
            soTimeout = timeout
        }
        try {
            performHandshake(super.getOutputStream(), super.getInputStream(), target)
        } catch (err: Throwable) {
            runCatching { close() }
            if (err is IOException) throw err
            throw IOException("SOCKS5 handshake failed: ${err.message}", err)
        } finally {
            runCatching { soTimeout = prevTimeout }
        }
    }

    private fun performHandshake(out: OutputStream, inp: InputStream, target: InetSocketAddress) {
        val hasAuth = username.isNotEmpty() || password.isNotEmpty()
        if (hasAuth) {
            out.write(byteArrayOf(0x05, 0x02, 0x00, 0x02))
        } else {
            out.write(byteArrayOf(0x05, 0x01, 0x00))
        }
        out.flush()

        val methodResp = readExact(inp, 2)
        if (methodResp[0].toInt() != 0x05) {
            throw IOException("Invalid SOCKS5 server version: ${methodResp[0].toInt() and 0xFF}")
        }
        when (methodResp[1].toInt() and 0xFF) {
            0x00 -> Unit
            0x02 -> {
                if (!hasAuth) throw IOException("SOCKS5 proxy requires username/password authentication")
                val userBytes = username.toByteArray(Charsets.UTF_8)
                val passBytes = password.toByteArray(Charsets.UTF_8)
                if (userBytes.size > 255 || passBytes.size > 255) {
                    throw IOException("SOCKS5 credentials exceed 255 bytes")
                }
                val authReq = ByteArray(3 + userBytes.size + passBytes.size)
                authReq[0] = 0x01
                authReq[1] = userBytes.size.toByte()
                System.arraycopy(userBytes, 0, authReq, 2, userBytes.size)
                authReq[2 + userBytes.size] = passBytes.size.toByte()
                System.arraycopy(passBytes, 0, authReq, 3 + userBytes.size, passBytes.size)
                out.write(authReq)
                out.flush()
                val authResp = readExact(inp, 2)
                if (authResp[1].toInt() != 0x00) {
                    throw IOException("SOCKS5 proxy authentication failed")
                }
            }
            else -> throw IOException("SOCKS5 proxy rejected authentication methods")
        }

        val hostStr = target.hostString
        val rawAddr = if (!target.isUnresolved && isIpLiteral(hostStr)) target.address?.address else null
        val port = target.port
        val req: ByteArray = if (rawAddr != null && rawAddr.size == 4) {
            byteArrayOf(
                0x05, 0x01, 0x00, 0x01,
                rawAddr[0], rawAddr[1], rawAddr[2], rawAddr[3],
                ((port shr 8) and 0xFF).toByte(), (port and 0xFF).toByte(),
            )
        } else if (rawAddr != null && rawAddr.size == 16) {
            ByteArray(22).also { buf ->
                buf[0] = 0x05
                buf[1] = 0x01
                buf[2] = 0x00
                buf[3] = 0x04
                System.arraycopy(rawAddr, 0, buf, 4, 16)
                buf[20] = ((port shr 8) and 0xFF).toByte()
                buf[21] = (port and 0xFF).toByte()
            }
        } else {
            val hostBytes = hostStr.toByteArray(Charsets.UTF_8)
            if (hostBytes.size > 255) throw IOException("Target hostname too long for SOCKS5")
            ByteArray(7 + hostBytes.size).also { buf ->
                buf[0] = 0x05
                buf[1] = 0x01
                buf[2] = 0x00
                buf[3] = 0x03
                buf[4] = hostBytes.size.toByte()
                System.arraycopy(hostBytes, 0, buf, 5, hostBytes.size)
                buf[5 + hostBytes.size] = ((port shr 8) and 0xFF).toByte()
                buf[6 + hostBytes.size] = (port and 0xFF).toByte()
            }
        }
        out.write(req)
        out.flush()

        val hdr = readExact(inp, 4)
        if (hdr[0].toInt() != 0x05) throw IOException("Invalid SOCKS5 reply version")
        val rep = hdr[1].toInt() and 0xFF
        if (rep != 0x00) throw IOException("SOCKS5 connect failed (code=$rep)")
        val skipLen = when (hdr[3].toInt() and 0xFF) {
            0x01 -> 4 + 2
            0x04 -> 16 + 2
            0x03 -> (readExact(inp, 1)[0].toInt() and 0xFF) + 2
            else -> throw IOException("Unsupported SOCKS5 reply address type")
        }
        readExact(inp, skipLen)
    }

    private fun readExact(inp: InputStream, count: Int): ByteArray {
        val buf = ByteArray(count)
        var off = 0
        while (off < count) {
            val n = inp.read(buf, off, count - off)
            if (n <= 0) throw IOException("Unexpected EOF from SOCKS5 proxy")
            off += n
        }
        return buf
    }
}

private object Socks5RemoteDns : Dns {
    override fun lookup(hostname: String): List<InetAddress> {
        if (isIpLiteral(hostname)) {
            return Dns.SYSTEM.lookup(hostname)
        }
        // Synthetic placeholder address carrying the original domain name for SOCKS5 ATYP=0x03.
        return listOf(InetAddress.getByAddress(hostname, byteArrayOf(198.toByte(), 18, 0, 1)))
    }
}

private fun isIpLiteral(host: String): Boolean {
    val clean = host.trim().removePrefix("[").removeSuffix("]")
    if (clean.isEmpty()) return false
    if (clean.contains(':')) return true
    val parts = clean.split('.')
    if (parts.size != 4) return false
    return parts.all { part ->
        val v = part.toIntOrNull()
        v != null && v in 0..255
    }
}
