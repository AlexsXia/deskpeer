package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.MonitorInfo

class MonitorSelectionTest {
    private val display2Primary = listOf(
        MonitorInfo(id = 0, name = "Display 1", width = 1920, height = 1080, primary = false),
        MonitorInfo(id = 1, name = "Display 2", width = 2560, height = 1440, primary = true),
    )

    @Test
    fun defaultsToPrimaryDisplay2WhenNewAgentReportsMonitorId() {
        val result = resolveSelectedMonitor(
            monitors = display2Primary,
            currentSelected = null,
            reportedMonitorId = 1,
        )
        assertEquals(1, result.selectedId)
        assertFalse(result.shouldRequestSelect)
    }

    @Test
    fun defaultsToPrimaryDisplay2AndRequestsSwitchOnLegacyAgent() {
        val result = resolveSelectedMonitor(
            monitors = display2Primary,
            currentSelected = null,
            reportedMonitorId = null,
        )
        assertEquals(1, result.selectedId)
        assertTrue(result.shouldRequestSelect)
    }

    @Test
    fun preservesExplicitSelectionAndFallsBackToPrimaryWhenRemoved() {
        val kept = resolveSelectedMonitor(
            monitors = display2Primary,
            currentSelected = 0,
            reportedMonitorId = 1,
        )
        assertEquals(0, kept.selectedId)
        assertFalse(kept.shouldRequestSelect)

        val fallback = resolveSelectedMonitor(
            monitors = display2Primary,
            currentSelected = 9,
            reportedMonitorId = 1,
        )
        assertEquals(1, fallback.selectedId)
        assertFalse(fallback.shouldRequestSelect)

        val empty = resolveSelectedMonitor(emptyList(), null, null)
        assertNull(empty.selectedId)
        assertFalse(empty.shouldRequestSelect)
    }
}
