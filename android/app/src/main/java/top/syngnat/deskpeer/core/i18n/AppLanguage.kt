package top.syngnat.deskpeer.core.i18n

import android.app.Application
import android.content.Context
import android.content.res.Configuration
import android.content.res.Resources
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.util.Locale

/**
 * UI language preference shared with desktop and account sync.
 * Wire values match the account `language` field: `system`, `zh-Hans`, `en`.
 */
object AppLanguage {
    const val SYSTEM = "system"
    const val ZH_HANS = "zh-Hans"
    const val EN = "en"

    /** Normalizes any raw preference value; unknown values mean "follow system". */
    fun normalize(raw: String?): String = when (raw?.trim()?.lowercase(Locale.ROOT)) {
        "zh-hans", "zh", "zh-cn" -> ZH_HANS
        "en", "en-us" -> EN
        else -> SYSTEM
    }

    /** Explicit locale for [tag], or null when the UI should follow the system locale. */
    fun explicitLocale(tag: String?): Locale? = when (normalize(tag)) {
        ZH_HANS -> Locale.SIMPLIFIED_CHINESE
        EN -> Locale.ENGLISH
        else -> null
    }

    /** Extracts the normalized `language` field from the persisted account preferences JSON. */
    fun parseAccountLanguage(rawAccountPrefsJson: String?): String {
        if (rawAccountPrefsJson.isNullOrBlank()) return SYSTEM
        val value = runCatching {
            Json.parseToJsonElement(rawAccountPrefsJson).jsonObject["language"]?.jsonPrimitive?.contentOrNull
        }.getOrNull()
        return normalize(value)
    }

    /** Locale that [tag] resolves to right now (the device locale for `system`). */
    fun resolvedLocale(tag: String?): Locale =
        explicitLocale(tag) ?: Resources.getSystem().configuration.locales[0]

    /** Wraps [base] so resources resolve in the saved UI language. */
    fun wrapSaved(base: Context, savedTag: String): Context {
        val config = Configuration(base.resources.configuration)
        config.setLocale(resolvedLocale(savedTag))
        return base.createConfigurationContext(config)
    }

    /** Applies [tag] process-wide so Application-scoped `getString` calls follow the new language. */
    @Suppress("DEPRECATION")
    fun applyToProcess(app: Application, tag: String?) {
        val locale = resolvedLocale(tag)
        Locale.setDefault(locale)
        val resources = app.resources
        val config = Configuration(resources.configuration)
        config.setLocale(locale)
        resources.updateConfiguration(config, resources.displayMetrics)
    }
}
