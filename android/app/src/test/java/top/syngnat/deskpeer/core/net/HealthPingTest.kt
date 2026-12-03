package top.syngnat.deskpeer.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class HealthPingTest {
    @Test
    fun parseCloudflareRayPopExtractsThreeUppercaseLetters() {
        assertEquals("AMS", ApiClient.parseCloudflareRayPop("a64218703bd29afc-AMS"))
        assertEquals("HKG", ApiClient.parseCloudflareRayPop(" a640c9507c4c66a2-hkg "))
        assertEquals("SIN", ApiClient.parseCloudflareRayPop("8f123456-SIN"))
        assertNull(ApiClient.parseCloudflareRayPop(null))
        assertNull(ApiClient.parseCloudflareRayPop(""))
        assertNull(ApiClient.parseCloudflareRayPop("nohyphen"))
        assertNull(ApiClient.parseCloudflareRayPop("abc-123"))
        assertNull(ApiClient.parseCloudflareRayPop("abc-ABCD"))
        assertNull(ApiClient.parseCloudflareRayPop("abc-HK"))
    }

    @Test
    fun selectWarmPingResultDiscardsColdSampleAndPicksMinWarmRtt() {
        val cold = HealthPingResult(rttMs = 980, edgePop = "AMS")
        val warm = listOf(
            HealthPingResult(rttMs = 310, edgePop = "AMS"),
            HealthPingResult(rttMs = 240, edgePop = "HKG"),
        )
        val selected = ApiClient.selectWarmPingResult(cold, warm)
        assertEquals(240L, selected.rttMs)
        assertEquals("HKG", selected.edgePop)

        val fallback = ApiClient.selectWarmPingResult(cold, emptyList())
        assertEquals(cold, fallback)
    }

    @Test
    fun formatRttBadgeAppendsPopOnlyWhenPresent() {
        assertEquals("240 ms", ApiClient.formatRttBadge(240, null))
        assertEquals("240 ms", ApiClient.formatRttBadge(240, " "))
        assertEquals("240 ms · HKG", ApiClient.formatRttBadge(240, "HKG"))
    }
}
