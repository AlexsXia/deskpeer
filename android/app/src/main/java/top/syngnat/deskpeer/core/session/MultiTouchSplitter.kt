package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.TouchPoint

data class RawPointerSample(
    val pointerId: Long,
    val pressed: Boolean,
    val previousPressed: Boolean,
    val x: Double,
    val y: Double,
    val pressure: Double = 1.0,
)

data class EmittedTouchFrame(
    val action: String, // "down" | "move" | "up" | "cancel"
    val pointers: List<TouchPoint>,
)

/**
 * Pure-Kotlin multi-touch pointer tracker that splits Compose pointer events into
 * explicit `"down"`, `"move"`, and `"up"` frames while assigning stable slot IDs (`0..9`)
 * and pruning lifted secondary fingers so no pointer ever sticks down on the host.
 */
class MultiTouchTracker(private val maxPointers: Int = 10) {
    private val slotIds = LinkedHashMap<Long, Int>()
    private val lastPoints = LinkedHashMap<Long, TouchPoint>()

    fun onInitialDown(sample: RawPointerSample): List<EmittedTouchFrame> {
        val pt = toPoint(sample) ?: return emptyList()
        lastPoints[sample.pointerId] = pt
        return listOf(EmittedTouchFrame("down", listOf(pt)))
    }

    fun onEvent(samples: List<RawPointerSample>): Pair<List<EmittedTouchFrame>, Boolean> {
        val newlyDown = mutableListOf<TouchPoint>()
        val released = mutableListOf<TouchPoint>()
        val active = mutableListOf<TouchPoint>()
        val releasedRawIds = mutableListOf<Long>()

        for (s in samples) {
            val isNewDown = s.pressed && !s.previousPressed
            val isRelease = !s.pressed && s.previousPressed
            when {
                isNewDown -> {
                    val pt = toPoint(s) ?: continue
                    lastPoints[s.pointerId] = pt
                    newlyDown += pt
                    active += pt
                }
                isRelease -> {
                    val existingSlot = slotIds[s.pointerId] ?: continue
                    val pt = TouchPoint(
                        id = existingSlot,
                        x = s.x.coerceIn(0.0, 1.0),
                        y = s.y.coerceIn(0.0, 1.0),
                        pressure = s.pressure.coerceIn(0.0, 1.0),
                    )
                    released += pt
                    releasedRawIds += s.pointerId
                }
                s.pressed -> {
                    val pt = toPoint(s) ?: continue
                    lastPoints[s.pointerId] = pt
                    active += pt
                }
            }
        }

        val frames = mutableListOf<EmittedTouchFrame>()
        if (newlyDown.isNotEmpty()) {
            frames += EmittedTouchFrame("down", newlyDown.take(maxPointers))
        }
        if (released.isNotEmpty()) {
            frames += EmittedTouchFrame("up", released.take(maxPointers))
            releasedRawIds.forEach { rawId ->
                slotIds.remove(rawId)
                lastPoints.remove(rawId)
            }
        }
        val anyPressed = samples.any { it.pressed }
        if (anyPressed && active.isNotEmpty() && newlyDown.isEmpty() && released.isEmpty()) {
            frames += EmittedTouchFrame("move", active.take(maxPointers))
        } else if (anyPressed && active.isNotEmpty() && (newlyDown.isNotEmpty() || released.isNotEmpty())) {
            // Keep remaining active pointers' latest positions fresh after secondary down/up.
            frames += EmittedTouchFrame("move", active.take(maxPointers))
        }
        if (!anyPressed && lastPoints.isNotEmpty()) {
            // Belt-and-suspenders: if any pointer lacked previousPressed=true, flush its "up".
            frames += EmittedTouchFrame("up", lastPoints.values.take(maxPointers))
            slotIds.clear()
            lastPoints.clear()
        }
        return frames to !anyPressed
    }

    fun cancelAll(): EmittedTouchFrame? {
        if (lastPoints.isEmpty()) return null
        val pts = lastPoints.values.take(maxPointers)
        slotIds.clear()
        lastPoints.clear()
        return EmittedTouchFrame("cancel", pts)
    }

    private fun toPoint(sample: RawPointerSample): TouchPoint? {
        val slot = slotIds[sample.pointerId] ?: run {
            if (slotIds.size >= maxPointers) return null
            val free = (0 until maxPointers).firstOrNull { it !in slotIds.values } ?: return null
            slotIds[sample.pointerId] = free
            free
        }
        return TouchPoint(
            id = slot,
            x = sample.x.coerceIn(0.0, 1.0),
            y = sample.y.coerceIn(0.0, 1.0),
            pressure = sample.pressure.coerceIn(0.0, 1.0),
        )
    }
}
