package top.syngnat.deskpeer.core.i18n

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.util.Locale

class AppLanguageTest {
    @Test
    fun normalizesAccountLanguageValuesLikeDesktop() {
        assertEquals(AppLanguage.ZH_HANS, AppLanguage.normalize("zh-Hans"))
        assertEquals(AppLanguage.ZH_HANS, AppLanguage.normalize(" ZH-CN "))
        assertEquals(AppLanguage.ZH_HANS, AppLanguage.normalize("zh"))
        assertEquals(AppLanguage.EN, AppLanguage.normalize("en"))
        assertEquals(AppLanguage.EN, AppLanguage.normalize("EN-us"))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.normalize("system"))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.normalize(""))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.normalize(null))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.normalize("fr"))
    }

    @Test
    fun explicitLocaleIsNullOnlyWhenFollowingSystem() {
        assertEquals(Locale.SIMPLIFIED_CHINESE, AppLanguage.explicitLocale("zh-Hans"))
        assertEquals(Locale.ENGLISH, AppLanguage.explicitLocale("en"))
        assertNull(AppLanguage.explicitLocale("system"))
        assertNull(AppLanguage.explicitLocale(null))
    }

    @Test
    fun readsLanguageFromPersistedAccountPreferencesJson() {
        assertEquals(AppLanguage.EN, AppLanguage.parseAccountLanguage("""{"theme_preset":"n4","language":"en"}"""))
        assertEquals(AppLanguage.ZH_HANS, AppLanguage.parseAccountLanguage("""{"language":"zh-Hans","color_mode":"dark"}"""))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.parseAccountLanguage("""{"theme_preset":"n4"}"""))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.parseAccountLanguage("not json"))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.parseAccountLanguage(null))
        assertEquals(AppLanguage.SYSTEM, AppLanguage.parseAccountLanguage("  "))
    }
}
