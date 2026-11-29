package top.syngnat.deskpeer.core.net


import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import top.syngnat.deskpeer.BuildConfig
import top.syngnat.deskpeer.core.model.AuthResponse
import top.syngnat.deskpeer.core.model.CreateDeviceRequest
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.DeviceListResponse
import top.syngnat.deskpeer.core.model.GuestJoinResponse
import top.syngnat.deskpeer.core.model.IceCredentials
import top.syngnat.deskpeer.core.model.User
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.security.SecureStore
import java.io.IOException
import java.util.concurrent.TimeUnit

class ApiException(
    val status: Int,
    val code: String,
    override val message: String,
) : IOException(message)

data class GuestSession(
    val deviceId: String,
    val token: String,
    val target: Device,
)

class ApiClient(private val secureStore: SecureStore) {
    private val json = Json { ignoreUnknownKeys = true }
    private val mediaType = "application/json; charset=utf-8".toMediaType()
    private val refreshMutex = Mutex()

    private val http = OkHttpClient.Builder()
        .connectTimeout(12, TimeUnit.SECONDS)
        .readTimeout(20, TimeUnit.SECONDS)
        .writeTimeout(20, TimeUnit.SECONDS)
        .callTimeout(30, TimeUnit.SECONDS)
        .retryOnConnectionFailure(true)
        .build()

    @Volatile
    private var baseUrl: String = normalizeBaseUrl(secureStore.serverUrl)

    @Volatile
    private var accessToken: String? = null

    @Volatile
    private var refreshToken: String? = null

    @Volatile
    private var accessExpiresAt: Long = 0L

    @Volatile
    private var guestSession: GuestSession? = null

    fun currentBaseUrl(): String = baseUrl

    fun configure(baseUrl: String) {
        val normalized = normalizeBaseUrl(baseUrl)
        require(normalized.startsWith("https://") || (BuildConfig.IS_DEV && normalized.startsWith("http://"))) {
            "The server URL must use HTTPS"
        }
        this.baseUrl = normalized
        secureStore.setServerUrl(normalized)
    }

    fun restoreRefreshToken() {
        val stored = secureStore.loadSession() ?: return
        refreshToken = stored.refreshToken
    }

    fun hasStoredAccount(): Boolean = refreshToken != null || secureStore.loadSession() != null

    fun hasGuestSession(): Boolean = guestSession != null

    fun guestTarget(): Device? = guestSession?.target

    fun currentUser(): User? = secureStore.loadSession()?.user

    fun currentControllerId(): String? = secureStore.loadSession()?.controllerDeviceId

    fun saveControllerId(deviceId: String) {
        val stored = secureStore.loadSession() ?: return
        secureStore.saveSession(stored.refreshToken, stored.user, deviceId)
    }

    suspend fun login(email: String, password: String): User {
        val response = request<AuthResponse>(
            method = "POST",
            path = "/api/v1/auth/login",
            body = mapOf("email" to email.trim(), "password" to password),
            authenticated = false,
        )
        applyAuth(response)
        secureStore.setLastEmail(response.user.email)
        return response.user
    }

    suspend fun register(email: String, password: String): User {
        val response = request<AuthResponse>(
            method = "POST",
            path = "/api/v1/auth/register",
            body = mapOf("email" to email.trim(), "password" to password),
            authenticated = false,
        )
        applyAuth(response)
        secureStore.setLastEmail(response.user.email)
        return response.user
    }

    suspend fun restoreAccount(): User? {
        if (refreshToken == null) restoreRefreshToken()
        if (refreshToken == null) return null
        return refreshMutex.withLock {
            if (hasFreshAccessToken()) return@withLock secureStore.loadSession()?.user
            refreshLocked()
        }
    }

    suspend fun logout() {
        val token = refreshToken
        if (token != null) {
            runCatching {
                request<Unit>(
                    method = "POST",
                    path = "/api/v1/auth/logout",
                    body = mapOf("refresh_token" to token),
                    authenticated = false,
                )
            }
        }
        clearAccount()
    }

    suspend fun listDevices(): List<Device> {
        return request<DeviceListResponse>(
            method = "GET",
            path = "/api/v1/devices",
            authenticated = true,
        ).devices
    }

    suspend fun getDevice(id: String): Device {
        return request(
            method = "GET",
            path = "/api/v1/devices/$id",
            authenticated = true,
        )
    }

    suspend fun createControllerDevice(name: String, platform: String, publicKey: String): Device {
        return request(
            method = "POST",
            path = "/api/v1/devices",
            body = CreateDeviceRequest(name, platform, publicKey, "controller"),
            authenticated = true,
        )
    }

    suspend fun ice(): IceCredentials {
        return request(
            method = "GET",
            path = if (guestSession != null) "/api/v1/guest/ice" else "/api/v1/ice",
            authenticated = true,
        )
    }

    suspend fun joinGuest(code: String): GuestJoinResponse {
        val response: GuestJoinResponse = request(
            method = "POST",
            path = "/api/v1/guest/join",
            body = mapOf("code" to normalizeRemoteCode(code)),
            authenticated = false,
        )
        guestSession = GuestSession(response.deviceId, response.token, response.target)
        return response
    }

    fun clearGuest() {
        guestSession = null
    }

    suspend fun signalToken(): String {
        guestSession?.let { return it.token }
        ensureAccountAccess()
        return accessToken ?: throw ApiException(401, "unauthorized", "missing access token")
    }

    fun signalUrl(): String {
        val builder = baseUrl.toHttpUrl().newBuilder()
        builder.encodedPath(if (guestSession != null) "/ws/guest" else "/ws")
        builder.query(null)
        builder.fragment(null)
        return builder.build().toString()
    }

    fun signalDeviceId(): String {
        return guestSession?.deviceId
            ?: secureStore.loadSession()?.controllerDeviceId
            ?: throw ApiException(409, "controller_missing", "controller device is not ready")
    }

    suspend fun checkHealth(): Boolean {
        return runCatching {
            request<Map<String, String>>("GET", "/healthz", authenticated = false)
        }.isSuccess
    }

    private fun applyAuth(response: AuthResponse) {
        accessToken = response.accessToken
        refreshToken = response.refreshToken
        accessExpiresAt = System.currentTimeMillis() + response.expiresIn * 1000L
        guestSession = null
        val existing = secureStore.loadSession()
        val existingController = existing
            ?.takeIf { it.user.id == response.user.id }
            ?.controllerDeviceId
        secureStore.saveSession(response.refreshToken, response.user, existingController)
    }

    private suspend fun ensureAccountAccess() {
        if (guestSession != null) return
        if (hasFreshAccessToken()) return
        refreshMutex.withLock {
            if (!hasFreshAccessToken()) refreshLocked()
        }
    }

    private fun hasFreshAccessToken(): Boolean {
        return !accessToken.isNullOrBlank() && accessExpiresAt > System.currentTimeMillis() + 60_000L
    }

    private suspend fun refreshLocked(): User? {
        val token = refreshToken ?: secureStore.loadSession()?.refreshToken
            ?: throw ApiException(401, "invalid_refresh_token", "session expired")
        val response: AuthResponse = try {
            request(
                method = "POST",
                path = "/api/v1/auth/refresh",
                body = mapOf("refresh_token" to token),
                authenticated = false,
                allowRefresh = false,
            )
        } catch (error: ApiException) {
            if (error.status == 401) clearAccount()
            throw error
        }
        accessToken = response.accessToken
        refreshToken = response.refreshToken
        accessExpiresAt = System.currentTimeMillis() + response.expiresIn * 1000L
        val controllerId = secureStore.loadSession()?.controllerDeviceId
        secureStore.saveSession(response.refreshToken, response.user, controllerId)
        return response.user
    }

    private fun clearAccount() {
        accessToken = null
        refreshToken = null
        accessExpiresAt = 0L
        guestSession = null
        secureStore.clearAuth()
    }

    private suspend inline fun <reified T> request(
        method: String,
        path: String,
        body: Any? = null,
        authenticated: Boolean,
        allowRefresh: Boolean = true,
    ): T = withContext(Dispatchers.IO) {
        var refreshed = false
        while (true) {
            if (authenticated) ensureAccountAccess()
            val token = when {
                guestSession != null -> guestSession?.token
                authenticated -> accessToken
                else -> null
            }
            val response = executeRaw(method, path, body, token)
            if (response.code == 401 && authenticated && guestSession == null && allowRefresh && !refreshed) {
                response.close()
                refreshed = true
                refreshMutex.withLock {
                    if (!hasFreshAccessToken()) refreshLocked()
                }
                continue
            }
            val result: T = response.use {
                val text = it.body?.string().orEmpty()
                if (!it.isSuccessful) {
                    throw parseError(it.code, text)
                }
                when {
                    T::class == Unit::class -> {
                        @Suppress("UNCHECKED_CAST")
                        Unit as T
                    }
                    text.isBlank() -> throw ApiException(it.code, "empty_response", "The server returned an empty response")
                    else -> json.decodeFromString<T>(text)
                }
            }
            return@withContext result
        }
        error("unreachable")
    }

    private fun executeRaw(
        method: String,
        path: String,
        body: Any?,
        token: String?,
    ): Response {
        val payload = body?.let(::serializeBody)
        val requestBuilder = Request.Builder()
            .url(baseUrl + path)
            .header("Accept", "application/json")
            .header("User-Agent", "DeskPeer-Android/${BuildConfig.ANDROID_VERSION_NAME}")
        if (token != null) requestBuilder.header("Authorization", "Bearer $token")
        when (method) {
            "GET" -> requestBuilder.get()
            "POST" -> requestBuilder.post((payload ?: "{}").toRequestBody(mediaType))
            "DELETE" -> requestBuilder.delete()
            else -> error("unsupported method $method")
        }
        return http.newCall(requestBuilder.build()).execute()
    }

    private fun serializeBody(body: Any): String = when (body) {
        is CreateDeviceRequest -> json.encodeToString(CreateDeviceRequest.serializer(), body)
        is Map<*, *> -> buildJsonObject {
            body.forEach { (key, value) ->
                if (key is String && value != null) {
                    put(key, JsonPrimitive(value.toString()))
                }
            }
        }.toString()
        else -> error("unsupported request body type ${body::class.java.name}")
    }
    private fun parseError(status: Int, text: String): ApiException {
        return runCatching {
            val element = json.parseToJsonElement(text)
            val obj = element as? kotlinx.serialization.json.JsonObject
            val err = obj?.get("error") as? kotlinx.serialization.json.JsonObject
            val code = (err?.get("code") as? kotlinx.serialization.json.JsonPrimitive)?.content.orEmpty()
            val message = (err?.get("message") as? kotlinx.serialization.json.JsonPrimitive)?.content
            ApiException(status, code, message ?: "Request failed")
        }.getOrElse {
            ApiException(status, "http_$status", text.ifBlank { "Request failed with HTTP $status" })
        }
    }

    companion object {
        fun normalizeRemoteCode(raw: String): String = raw.filter(Char::isDigit).take(9)

        fun displayRemoteCode(raw: String): String {
            val digits = normalizeRemoteCode(raw)
            return digits.chunked(3).joinToString("-")
        }

        private fun normalizeBaseUrl(raw: String): String {
            val value = raw.trim().trimEnd('/')
            require(value.isNotBlank()) { "server URL is required" }
            return value
        }
    }
}
