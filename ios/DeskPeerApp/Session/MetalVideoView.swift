import DeskPeerCore
import SwiftUI
import UIKit
import WebRTC

struct MetalVideoView: UIViewRepresentable {
    let engine: WebRTCSessionEngine
    let trackpadMode: Bool
    let remoteWidth: Int?
    let remoteHeight: Int?
    let canMouse: Bool
    let sensitivity: Double
    let hapticEnabled: Bool
    let onThreeFingerDown: () -> Void
    let onThreeFingerUp: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            engine: engine,
            trackpadMode: trackpadMode,
            remoteWidth: remoteWidth,
            remoteHeight: remoteHeight,
            canMouse: canMouse,
            sensitivity: sensitivity,
            hapticEnabled: hapticEnabled,
            onThreeFingerDown: onThreeFingerDown,
            onThreeFingerUp: onThreeFingerUp
        )
    }

    func makeUIView(context: Context) -> TouchContainerView {
        let container = TouchContainerView()
        container.backgroundColor = UIColor(red: 0.05, green: 0.04, blue: 0.06, alpha: 1.0)
        container.clipsToBounds = true
        container.isMultipleTouchEnabled = true

        let renderer = RTCMTLVideoView(frame: container.bounds)
        renderer.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        renderer.videoContentMode = .scaleAspectFit
        renderer.delegate = context.coordinator
        renderer.isUserInteractionEnabled = false
        container.addSubview(renderer)

        context.coordinator.rendererView = renderer
        container.coordinator = context.coordinator
        engine.attachRenderer(renderer)

        let tap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        let doubleTap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleDoubleTap(_:)))
        doubleTap.numberOfTapsRequired = 2
        let twoFingerTap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleRightClick(_:)))
        twoFingerTap.numberOfTouchesRequired = 2
        let longPress = UILongPressGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleLongPress(_:)))
        longPress.minimumPressDuration = 0.42
        let pinch = UIPinchGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handlePinch(_:)))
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
        tap.require(toFail: longPress)
        pinch.delegate = context.coordinator
        pan.delegate = context.coordinator

        container.addGestureRecognizer(tap)
        container.addGestureRecognizer(doubleTap)
        container.addGestureRecognizer(twoFingerTap)
        container.addGestureRecognizer(longPress)
        container.addGestureRecognizer(pinch)
        container.addGestureRecognizer(pan)
        container.addGestureRecognizer(swipeDown)
        container.addGestureRecognizer(swipeUp)
        return container
    }

    func updateUIView(_ uiView: TouchContainerView, context: Context) {
        context.coordinator.trackpadMode = trackpadMode
        context.coordinator.canMouse = canMouse
        context.coordinator.sensitivity = min(max(sensitivity, 0.5), 2.5)
        context.coordinator.hapticEnabled = hapticEnabled
        if let rw = remoteWidth, let rh = remoteHeight, rw > 0, rh > 0 {
            context.coordinator.remoteVideoSize = CGSize(width: rw, height: rh)
        }
        context.coordinator.onThreeFingerDown = onThreeFingerDown
        context.coordinator.onThreeFingerUp = onThreeFingerUp
    }

    final class TouchContainerView: UIView {
        var coordinator: Coordinator?

        override func layoutSubviews() {
            super.layoutSubviews()
            coordinator?.reapplyZoomTransform(in: self)
        }
    }

    final class Coordinator: NSObject, RTCVideoViewDelegate, UIGestureRecognizerDelegate {
        private let engine: WebRTCSessionEngine
        weak var rendererView: RTCMTLVideoView?
        var trackpadMode: Bool
        var canMouse: Bool
        var sensitivity: Double
        var hapticEnabled: Bool
        var remoteVideoSize: CGSize
        var onThreeFingerDown: () -> Void
        var onThreeFingerUp: () -> Void

        private var lastCursor: CGPoint = CGPoint(x: 0.5, y: 0.5)
        private var lastPanPoint: CGPoint?
        private var activePanTouchCount: Int = 0
        private var hadMultiTouchInCurrentPan = false
        private var directDragging = false
        private var directPanningZoomed = false
        private var scrollAccumX: Double = 0
        private var scrollAccumY: Double = 0
        private var zoomScale: Double = TouchGestureMath.minZoom
        private var panX: Double = 0
        private var panY: Double = 0
        private var lastPinchCenter: CGPoint?
        private var lastPinchScale: CGFloat = 1.0
        private var pinchZoomActive = false

        init(
            engine: WebRTCSessionEngine,
            trackpadMode: Bool,
            remoteWidth: Int?,
            remoteHeight: Int?,
            canMouse: Bool,
            sensitivity: Double,
            hapticEnabled: Bool,
            onThreeFingerDown: @escaping () -> Void,
            onThreeFingerUp: @escaping () -> Void
        ) {
            self.engine = engine
            self.trackpadMode = trackpadMode
            if let rw = remoteWidth, let rh = remoteHeight, rw > 0, rh > 0 {
                self.remoteVideoSize = CGSize(width: rw, height: rh)
            } else {
                self.remoteVideoSize = CGSize(width: 1920, height: 1080)
            }
            self.canMouse = canMouse
            self.sensitivity = min(max(sensitivity, 0.5), 2.5)
            self.hapticEnabled = hapticEnabled
            self.onThreeFingerDown = onThreeFingerDown
            self.onThreeFingerUp = onThreeFingerUp
        }

        func videoView(_ videoView: RTCVideoRenderer, didChangeVideoSize size: CGSize) {
            if size.width > 0 && size.height > 0 {
                DispatchQueue.main.async {
                    self.remoteVideoSize = size
                }
            }
            engine.notifyVideoFrameRendered(size: size)
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            if (gestureRecognizer is UIPinchGestureRecognizer && otherGestureRecognizer is UIPanGestureRecognizer) ||
                (gestureRecognizer is UIPanGestureRecognizer && otherGestureRecognizer is UIPinchGestureRecognizer) {
                return true
            }
            return false
        }

        func reapplyZoomTransform(in view: UIView) {
            guard let renderer = rendererView else { return }
            let clamped = TouchGestureMath.clampViewportPan(
                zoom: zoomScale,
                panX: panX,
                panY: panY,
                viewWidth: Double(view.bounds.width),
                viewHeight: Double(view.bounds.height)
            )
            panX = clamped.0
            panY = clamped.1
            if zoomScale <= TouchGestureMath.zoomSnapThreshold {
                zoomScale = TouchGestureMath.minZoom
                panX = 0
                panY = 0
                renderer.transform = .identity
            } else {
                renderer.transform = CGAffineTransform(translationX: panX, y: panY)
                    .scaledBy(x: zoomScale, y: zoomScale)
            }
        }

        private func mapPoint(_ pt: CGPoint, in view: UIView, fallback: CGPoint? = nil) -> CGPoint? {
            let vw = Double(max(view.bounds.width, 1))
            let vh = Double(max(view.bounds.height, 1))
            let rw = Int(max(remoteVideoSize.width, 1))
            let rh = Int(max(remoteVideoSize.height, 1))
            if let mapped = RemoteViewport.mapZoomedLocalToRemote(
                localX: Double(pt.x),
                localY: Double(pt.y),
                viewWidth: vw,
                viewHeight: vh,
                remoteWidth: rw,
                remoteHeight: rh,
                zoomScale: zoomScale,
                panX: panX,
                panY: panY
            ) {
                return CGPoint(x: mapped.x, y: mapped.y)
            }
            return fallback
        }

        private func releaseDirectDragIfNeeded() {
            guard directDragging else { return }
            directDragging = false
            engine.sendInput(InputEvent(type: "mouse", action: "up", x: lastCursor.x, y: lastCursor.y, button: "left"))
        }

        @objc func handleTap(_ gr: UITapGestureRecognizer) {
            guard canMouse, let v = gr.view else { return }
            let target: CGPoint
            if trackpadMode {
                target = lastCursor
            } else {
                guard let mapped = mapPoint(gr.location(in: v), in: v) else { return }
                target = mapped
            }
            lastCursor = target
            engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
            engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "left"))
            engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "left"))
        }

        @objc func handleDoubleTap(_ gr: UITapGestureRecognizer) {
            guard canMouse, let v = gr.view else { return }
            let target: CGPoint
            if trackpadMode {
                target = lastCursor
            } else {
                guard let mapped = mapPoint(gr.location(in: v), in: v) else { return }
                target = mapped
            }
            lastCursor = target
            engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
            for _ in 0..<2 {
                engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "left"))
                engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "left"))
            }
        }

        @objc func handleRightClick(_ gr: UITapGestureRecognizer) {
            guard canMouse, let v = gr.view else { return }
            let target: CGPoint
            if trackpadMode {
                target = lastCursor
            } else {
                guard let mapped = mapPoint(gr.location(in: v), in: v) else { return }
                target = mapped
            }
            lastCursor = target
            engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
            engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "right"))
            engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "right"))
        }

        @objc func handleLongPress(_ gr: UILongPressGestureRecognizer) {
            guard canMouse, !trackpadMode, gr.state == .began, let v = gr.view else { return }
            guard let target = mapPoint(gr.location(in: v), in: v) else { return }
            lastCursor = target
            if hapticEnabled {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            }
            engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
            engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "right"))
            engine.sendInput(InputEvent(type: "mouse", action: "up", x: target.x, y: target.y, button: "right"))
        }

        @objc func handlePinch(_ gr: UIPinchGestureRecognizer) {
            guard let v = gr.view else { return }
            let center = gr.location(in: v)
            switch gr.state {
            case .began:
                releaseDirectDragIfNeeded()
                lastPinchCenter = center
                lastPinchScale = 1.0
                pinchZoomActive = false
            case .changed:
                guard gr.numberOfTouches >= 2 else { return }
                if !pinchZoomActive && abs(gr.scale - 1.0) > 0.08 {
                    pinchZoomActive = true
                    scrollAccumX = 0
                    scrollAccumY = 0
                    lastPinchScale = gr.scale
                    lastPinchCenter = center
                    return
                }
                guard pinchZoomActive else { return }
                let prevCenter = lastPinchCenter ?? center
                let factor = Double(gr.scale / max(lastPinchScale, 0.01))
                lastPinchScale = gr.scale
                lastPinchCenter = center
                let next = TouchGestureMath.computeZoomPan(
                    oldZoom: zoomScale,
                    oldPanX: panX,
                    oldPanY: panY,
                    scaleFactor: factor,
                    centroidDeltaX: Double(center.x - prevCenter.x),
                    centroidDeltaY: Double(center.y - prevCenter.y),
                    focalX: Double(prevCenter.x),
                    focalY: Double(prevCenter.y),
                    viewWidth: Double(v.bounds.width),
                    viewHeight: Double(v.bounds.height)
                )
                zoomScale = next.zoomScale
                panX = next.panX
                panY = next.panY
                reapplyZoomTransform(in: v)
            default:
                lastPinchCenter = nil
                lastPinchScale = 1.0
                pinchZoomActive = false
            }
        }

        @objc func handlePan(_ gr: UIPanGestureRecognizer) {
            guard let v = gr.view else { return }
            let touches = gr.numberOfTouches
            let pt = gr.location(in: v)

            if touches >= 2 {
                hadMultiTouchInCurrentPan = true
                releaseDirectDragIfNeeded()
                directPanningZoomed = false
                if activePanTouchCount != touches || gr.state == .began {
                    activePanTouchCount = touches
                    lastPanPoint = pt
                    scrollAccumX = 0
                    scrollAccumY = 0
                    return
                }
                if gr.state == .changed, let prev = lastPanPoint {
                    if pinchZoomActive {
                        lastPanPoint = pt
                        scrollAccumX = 0
                        scrollAccumY = 0
                        return
                    }
                    guard canMouse else { return }
                    scrollAccumX += Double(pt.x - prev.x)
                    scrollAccumY += Double(pt.y - prev.y)
                    lastPanPoint = pt
                    let step = TouchGestureMath.naturalWheelSteps(accumX: scrollAccumX, accumY: scrollAccumY, stepPx: 32, deltaPerStep: 60)
                    scrollAccumX = step.remainderX
                    scrollAccumY = step.remainderY
                    if step.deltaY != 0 || step.deltaX != 0 {
                        let anchor: CGPoint
                        if trackpadMode {
                            anchor = lastCursor
                        } else if let mapped = mapPoint(pt, in: v, fallback: lastCursor) {
                            anchor = mapped
                            lastCursor = mapped
                        } else {
                            anchor = lastCursor
                        }
                        engine.sendInput(InputEvent(type: "mouse", action: "wheel", x: anchor.x, y: anchor.y, delta: step.deltaY, deltaX: step.deltaX))
                    }
                } else if gr.state == .ended || gr.state == .cancelled || gr.state == .failed {
                    lastPanPoint = nil
                    activePanTouchCount = 0
                    hadMultiTouchInCurrentPan = false
                }
                return
            }

            if hadMultiTouchInCurrentPan {
                if gr.state == .ended || gr.state == .cancelled || gr.state == .failed {
                    releaseDirectDragIfNeeded()
                    directPanningZoomed = false
                    lastPanPoint = nil
                    activePanTouchCount = 0
                    hadMultiTouchInCurrentPan = false
                }
                return
            }

            activePanTouchCount = touches

            if gr.state == .began {
                hadMultiTouchInCurrentPan = false
                lastPanPoint = pt
                directPanningZoomed = !trackpadMode && zoomScale > TouchGestureMath.zoomSnapThreshold
                if !trackpadMode && !directPanningZoomed && canMouse {
                    if let target = mapPoint(pt, in: v) {
                        lastCursor = target
                        engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
                        engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "left"))
                        directDragging = true
                    }
                }
            } else if gr.state == .changed {
                if trackpadMode {
                    guard canMouse else { return }
                    if let prev = lastPanPoint {
                        let base = max(min(v.bounds.width, v.bounds.height), 1)
                        let dx = (pt.x - prev.x) / base * sensitivity
                        let dy = (pt.y - prev.y) / base * sensitivity
                        lastCursor = CGPoint(
                            x: min(max(lastCursor.x + dx, 0.0), 1.0),
                            y: min(max(lastCursor.y + dy, 0.0), 1.0)
                        )
                        lastPanPoint = pt
                        engine.sendPointer(InputEvent(type: "mouse", action: "move", x: lastCursor.x, y: lastCursor.y))
                    } else {
                        lastPanPoint = pt
                    }
                } else if directPanningZoomed {
                    if let prev = lastPanPoint {
                        panX += Double(pt.x - prev.x)
                        panY += Double(pt.y - prev.y)
                        lastPanPoint = pt
                        reapplyZoomTransform(in: v)
                    } else {
                        lastPanPoint = pt
                    }
                } else if canMouse, let target = mapPoint(pt, in: v) {
                    lastCursor = target
                    if !directDragging {
                        engine.sendInput(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
                        engine.sendInput(InputEvent(type: "mouse", action: "down", x: target.x, y: target.y, button: "left"))
                        directDragging = true
                    } else {
                        engine.sendPointer(InputEvent(type: "mouse", action: "move", x: target.x, y: target.y))
                    }
                }
            } else if gr.state == .ended || gr.state == .cancelled || gr.state == .failed {
                releaseDirectDragIfNeeded()
                directPanningZoomed = false
                lastPanPoint = nil
                activePanTouchCount = 0
                hadMultiTouchInCurrentPan = false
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
