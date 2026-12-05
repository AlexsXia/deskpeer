package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.MonitorInfo

internal data class MonitorSelectionResult(
    val selectedId: Int?,
    val shouldRequestSelect: Boolean,
)

/**
 * Resolves the active monitor when the agent sends a `monitors` list.
 * Keeps a valid existing selection; otherwise prefers the agent's explicitly
 * reported non-zero active monitor ID, then the primary monitor, then the
 * first monitor. Requests `monitor.select` when targeting a non-first primary
 * monitor on an older agent that omitted `monitor_id`.
 */
internal fun resolveSelectedMonitor(
    monitors: List<MonitorInfo>,
    currentSelected: Int?,
    reportedMonitorId: Int?,
): MonitorSelectionResult {
    if (monitors.isEmpty()) {
        return MonitorSelectionResult(selectedId = null, shouldRequestSelect = false)
    }
    if (currentSelected != null && monitors.any { it.id == currentSelected }) {
        return MonitorSelectionResult(selectedId = currentSelected, shouldRequestSelect = false)
    }
    if (reportedMonitorId != null && reportedMonitorId > 0 && monitors.any { it.id == reportedMonitorId }) {
        return MonitorSelectionResult(selectedId = reportedMonitorId, shouldRequestSelect = false)
    }
    val picked = monitors.firstOrNull { it.primary }?.id ?: monitors.first().id
    val firstId = monitors.first().id
    val shouldRequestSelect = picked != firstId && reportedMonitorId != picked
    return MonitorSelectionResult(selectedId = picked, shouldRequestSelect = shouldRequestSelect)
}
