import DeskPeerCore
import SwiftUI
import UIKit
import WebRTC

struct MetalVideoView: UIViewRepresentable {
    let engine: WebRTCSessionEngine
    let trackpadMode: Bool
    let onThreeFingerDown: () -> Void
    let onThreeFingerUp: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(engine: engine, trackpadMode: trackpadMode, onThreeFingerDown: onThreeFingerDown, onThreeFingerUp: onThreeFingerUp)
    }

    func makeUIView(context: Context) -> TouchContainerView {
        let container = TouchContainerView()
        container.backgroundColor = UIColor(red: 0.05, green: 0.04, blue: 0.06, alpha: 1.0)
        let renderer = RTCMTLVideoView(frame: container.bounds)
        renderer.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        renderer.videoContentMode = .scaleAspectFit
        renderer.delegate = context.coordinator
        container.addSubview(renderer)
        container.coordinator = context.coordinator
        engine.attachRenderer(renderer)

        let tap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        let doubleTap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleDoubleTap(_:)))
        doubleTap.numberOfTapsRequired = 2
        let twoFingerTap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleRightClick(_:)))
        twoFingerTap.numberOfTouchesRequired = 2
        let pan = UIPanGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handlePan(_:)))
        pan.minimumNumberOfTouches = 1
        pan.maximumNumberOfTouches = 2
        let swipeDown = UISwipeGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleThreeFingerSwipe(_:)))
        swipeDown.numberOfTouchesRequired = 3
        swipeDown.direction = .down
        let swipeUp = UISwipeGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleThreeFingerSwipe(_:)))
        swipeUp.numberOfTouchesRequired = 3
        swipeUp.direction = .up

        tap.require(toFail: doubleTap)
        renderer.isUserInteractionEnabled = false
        container.addGestureRecognizer(tap)
        container.addGestureRecognizer(doubleTap)
        container.addGestureRecognizer(twoFingerTap)
        container.addGestureRecognizer(pan)
        container.addGestureRecognizer(swipeDown)
        container.addGestureRecognizer(swipeUp)
        return container
    }

    func updateUIView(_ uiView: TouchContainerView, context: Context) {
        context.coordinator.trackpadMode = trackpadMode
        context.coordinator.onThreeFingerDown = onThreeFingerDown
        context.coordinator.onThreeFingerUp = onThreeFingerUp
    }

    final class TouchContainerView: UIView {
        var coordinator: Coordinator?
    }

    final class Coordinator: NSObject, RTCVideoViewDelegate {
        private let engine: WebRTCSessionEngine
        var trackpadMode: Bool
        var onThreeFingerDown: () -> Void
        var onThreeFingerUp: () -> Void
        private var lastCursor: CGPoint = CGPoint(x: 0.5, y: 0.5)
        private var lastPanPoint: CGPoint?
        private var scrollAccumX: Double = 0
        private var scrollAccumY: Double = 0

        init(engine: WebRTCSessionEngine, trackpadMode: Bool, onThreeFingerDown: @escaping () -> Void, onThreeFingerUp: @escaping () -> Void) {
            self.engine = engine
            self.trackpadMode = trackpadMode
            self.onThreeFingerDown = onThreeFingerDown
            self.onThreeFingerUp = onThreeFingerUp
        }

        func videoView(_ videoView: RTCVideoRenderer, didChangeVideoSize size: CGSize) {
            engine.notifyVideoFrameRendered(size: size)
        }

        private func normalizedPoint(_ pt: CGPoint, in view: UIView) -> CGPoint {
            let w = max(view.bounds.width, 1)
            let h = max(view.bounds.height, 1)
            return CGPoint(
                x: min(max(pt.x / w, 0.0), 1.0),
                y: min(max(pt.y / h, 0.0), 1.0)
            )
        }

        @objc func handleTap(_ gr: UITapGestureRecognizer) {
            guard let v = gr.view else { return }
            let target = trackpadMode ? lastCursor : normalizedPoint(gr.location(in: v), in: v)
            lastCursor = target
            engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
            engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "left"))
            engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "left"))
        }

        @objc func handleDoubleTap(_ gr: UITapGestureRecognizer) {
            guard let v = gr.view else { return }
            let target = trackpadMode ? lastCursor : normalizedPoint(gr.location(in: v), in: v)
            lastCursor = target
            for _ in 0..<2 {
                engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "left"))
                engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "left"))
            }
        }

        @objc func handleRightClick(_ gr: UITapGestureRecognizer) {
            guard let v = gr.view else { return }
            let target = trackpadMode ? lastCursor : normalizedPoint(gr.location(in: v), in: v)
            lastCursor = target
            engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "right"))
            engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "right"))
        }

        @objc func handlePan(_ gr: UIPanGestureRecognizer) {
            guard let v = gr.view else { return }
            let pt = gr.location(in: v)
            if gr.numberOfTouches >= 2 {
                if gr.state == .began {
                    lastPanPoint = pt
                    scrollAccumX = 0
                    scrollAccumY = 0
                } else if gr.state == .changed, let prev = lastPanPoint {
                    scrollAccumX += Double(pt.x - prev.x)
                    scrollAccumY += Double(pt.y - prev.y)
                    lastPanPoint = pt
                    let step = TouchGestureMath.naturalWheelSteps(accumX: scrollAccumX, accumY: scrollAccumY, stepPx: 32, deltaPerStep: 60)
                    scrollAccumX = step.remainderX
                    scrollAccumY = step.remainderY
                    if step.deltaY != 0 || step.deltaX != 0 {
                        engine.sendInput(InputEvent(type: "mouse", action: "wheel", delta: step.deltaY, deltaX: step.deltaX))
                    }
                } else if gr.state == .ended || gr.state == .cancelled {
                    lastPanPoint = nil
                }
                return
            }

            if gr.state == .began {
                lastPanPoint = pt
                if !trackpadMode {
                    lastCursor = normalizedPoint(pt, in: v)
                    engine.sendPointer(InputEvent(type: "mouse", action: "move", x: lastCursor.x, y: lastCursor.y))
                }
            } else if gr.state == .changed {
                if trackpadMode, let prev = lastPanPoint {
                    let dx = (pt.x - prev.x) / max(v.bounds.width, 1) * 1.4
                    let dy = (pt.y - prev.y) / max(v.bounds.height, 1) * 1.4
                    lastCursor = CGPoint(
                        x: min(max(lastCursor.x + dx, 0.0), 1.0),
                        y: min(max(lastCursor.y + dy, 0.0), 1.0)
                    )
                    lastPanPoint = pt
                } else {
                    lastCursor = normalizedPoint(pt, in: v)
                }
                engine.sendPointer(InputEvent(type: "mouse", action: "move", x: lastCursor.x, y: lastCursor.y))
            } else if gr.state == .ended || gr.state == .cancelled {
                lastPanPoint = nil
            }
        }

        @objc func handleThreeFingerSwipe(_ gr: UISwipeGestureRecognizer) {
            if gr.direction == .down {
                onThreeFingerDown()
            } else if gr.direction == .up {
                onThreeFingerUp()
            }
        }
    }
}
