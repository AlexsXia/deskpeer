package top.syngnat.deskpeer.core.security

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.core.content.edit
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import top.syngnat.deskpeer.core.model.User
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

@Serializable
data class IdentityMaterial(
    val ed25519Private: String,
    val ed25519Public: String,
    val x25519Private: String,
    val x25519Public: String,
    val createdAt: Long,
)

data class StoredSession(
    val refreshToken: String,
    val user: User,
    val controllerDeviceId: String?,
)

class SecureStore(context: Context) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences("deskpeer_secure_v1", Context.MODE_PRIVATE)
    private val plainPrefs = appContext.getSharedPreferences("deskpeer_preferences_v1", Context.MODE_PRIVATE)
    private val json = Json { ignoreUnknownKeys = true }

    val serverUrl: String
        get() = plainPrefs.getString(KEY_SERVER_URL, null)?.takeIf { it.isNotBlank() }
            ?: top.syngnat.deskpeer.BuildConfig.DEFAULT_SERVER_URL

    val lastEmail: String
        get() = plainPrefs.getString(KEY_LAST_EMAIL, "").orEmpty()

    fun setServerUrl(value: String) {
        plainPrefs.edit { putString(KEY_SERVER_URL, value.trim().trimEnd('/')) }
    }

    fun setLastEmail(value: String) {
        plainPrefs.edit { putString(KEY_LAST_EMAIL, value.trim()) }
    }

    fun loadSession(): StoredSession? {
        val refresh = get(KEY_REFRESH_TOKEN) ?: return null
        val userJson = get(KEY_USER) ?: return null
        val user = runCatching { json.decodeFromString<User>(userJson) }.getOrNull() ?: return null
        return StoredSession(refresh, user, get(KEY_CONTROLLER_ID))
    }

    fun saveSession(refreshToken: String, user: User, controllerDeviceId: String? = null) {
        val encRefresh = encrypt(refreshToken)
        val encUser = encrypt(json.encodeToString(user))
        val encController = controllerDeviceId?.let(::encrypt)
        prefs.edit {
            putString(KEY_REFRESH_TOKEN, encRefresh)
            putString(KEY_USER, encUser)
            if (encController != null) {
                putString(KEY_CONTROLLER_ID, encController)
            } else {
                remove(KEY_CONTROLLER_ID)
            }
        }
    }

    fun setControllerDeviceId(deviceId: String) {
        put(KEY_CONTROLLER_ID, deviceId)
    }

    fun clearAuth() {
        prefs.edit {
            remove(KEY_REFRESH_TOKEN)
            remove(KEY_USER)
            remove(KEY_CONTROLLER_ID)
        }
    }

    fun loadIdentity(): IdentityMaterial? {
        val value = get(KEY_IDENTITY) ?: return null
        return runCatching { json.decodeFromString<IdentityMaterial>(value) }.getOrNull()
    }

    fun saveIdentity(identity: IdentityMaterial) {
        put(KEY_IDENTITY, json.encodeToString(identity))
    }

    private fun put(key: String, value: String) {
        val encrypted = encrypt(value)
        prefs.edit { putString(key, encrypted) }
    }

    private fun get(key: String): String? {
        val value = prefs.getString(key, null) ?: return null
        return runCatching { decrypt(value) }.getOrNull()
    }

    private fun remove(key: String) {
        prefs.edit { remove(key) }
    }

    @Synchronized
    private fun secretKey(): SecretKey {
        val store = KeyStore.getInstance(ANDROID_KEY_STORE).apply { load(null) }
        (store.getEntry(KEY_ALIAS, null) as? KeyStore.SecretKeyEntry)?.let { return it.secretKey }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEY_STORE)
        generator.init(
            KeyGenParameterSpec.Builder(
                KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return generator.generateKey()
    }

    private fun encrypt(value: String): String {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, secretKey())
        val plain = value.toByteArray(Charsets.UTF_8)
        val encrypted = cipher.doFinal(plain)
        val combined = cipher.iv + encrypted
        return Base64.encodeToString(combined, Base64.NO_WRAP)
    }

    private fun decrypt(value: String): String {
        val combined = Base64.decode(value, Base64.NO_WRAP)
        require(combined.size > IV_SIZE) { "invalid encrypted value" }
        val iv = combined.copyOfRange(0, IV_SIZE)
        val encrypted = combined.copyOfRange(IV_SIZE, combined.size)
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, secretKey(), GCMParameterSpec(128, iv))
        return String(cipher.doFinal(encrypted), Charsets.UTF_8)
    }

    companion object {
        private const val ANDROID_KEY_STORE = "AndroidKeyStore"
        private const val KEY_ALIAS = "deskpeer_android_session_v1"
        private const val TRANSFORMATION = "AES/GCM/NoPadding"
        private const val IV_SIZE = 12
        private const val KEY_REFRESH_TOKEN = "refresh_token"
        private const val KEY_USER = "user"
        private const val KEY_CONTROLLER_ID = "controller_device_id"
        private const val KEY_IDENTITY = "identity"
        private const val KEY_SERVER_URL = "server_url"
        private const val KEY_LAST_EMAIL = "last_email"
    }
}
