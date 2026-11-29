package top.syngnat.deskpeer.ui.components

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerInputChange
import androidx.compose.ui.input.pointer.pointerInput
import top.syngnat.deskpeer.core.session.NormalizedPoint
import top.syngnat.deskpeer.core.session.RemoteViewport
import top.syngnat.deskpeer.core.session.SessionEngine
import kotlin.math.abs
import kotlin.math.max

@Composable
fun RemoteGestureLayer(
    engine: SessionEngine,
    trackpad: Boolean,
    remoteWidth: Int,
    remoteHeight: Int,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier.pointerInput(trackpad, remoteWidth, remoteHeight) {
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false)
                val start = down.position
                var last = start
                var total = Offset.Zero
                var maxPointers = 1
                var moved = false
                var directButtonDown = false
                var lastMultiY: Float? = null
                var wheelAccumulator = 0f
                var lastUptime = down.uptimeMillis

                fun normalize(position: Offset): NormalizedPoint? = RemoteViewport.mapLocalToRemote(
                    localX = position.x,
                    localY = position.y,
                    viewWidth = size.width.toFloat(),
                    viewHeight = size.height.toFloat(),
                    remoteWidth = remoteWidth,
                    remoteHeight = remoteHeight,
                )

                while (true) {
                    val event = awaitPointerEvent()
                    val active = event.changes.filter { it.pressed }
                    if (active.isEmpty()) break
                    maxPointers = max(maxPointers, active.size)
                    lastUptime = event.changes.maxOfOrNull { it.uptimeMillis } ?: lastUptime

                    if (maxPointers >= 2) {
                        if (directButtonDown) {
                            engine.mouseUp()
                            directButtonDown = false
                        }
                        val averageY = active.map { it.position.y }.average().toFloat()
                        val previousY = lastMultiY
                        if (previousY != null) {
                            wheelAccumulator += averageY - previousY
                            if (abs(wheelAccumulator) >= 18f) {
                                engine.wheel(if (wheelAccumulator > 0f) -120 else 120)
                                wheelAccumulator = 0f
                            }
                        }
                        lastMultiY = averageY
                        event.changes.forEach { it.consume() }
                        continue
                    }

                    lastMultiY = null
                    val change = event.changes.firstOrNull { it.id == down.id } ?: active.first()
                    val delta = change.position - last
                    last = change.position
                    total += delta
                    if (total.getDistance() > viewConfiguration.touchSlop) moved = true

                    if (trackpad) {
                        if (moved) {
                            engine.movePointerRelative(
                                dx = delta.x,
                                dy = delta.y,
                                viewWidth = size.width.toFloat(),
                                viewHeight = size.height.toFloat(),
                            )
                        }
                    } else if (moved) {
                        if (!directButtonDown) {
                            normalize(start)?.let { engine.movePointerAbsolute(it.x, it.y) }
                            engine.mouseDown()
                            directButtonDown = true
                        }
                        normalize(change.position)?.let { engine.movePointerAbsolute(it.x, it.y) }
                    }
                    change.consume()
                }

                if (directButtonDown) engine.mouseUp()

                val duration = lastUptime - down.uptimeMillis
                if (maxPointers == 1 && !moved) {
                    if (trackpad) engine.clickLast() else normalize(start)?.let { engine.clickAt(it.x, it.y) }
                } else if (maxPointers >= 2 && !moved && duration < 450) {
                    if (trackpad) engine.clickLast("right") else normalize(start)?.let { engine.clickAt(it.x, it.y, "right") }
                }
            }
        },
    )
}
