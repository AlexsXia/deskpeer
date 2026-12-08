import AVFoundation
import MetalKit
import UIKit

/// Coordinates synchronous UIApplication lifecycle hooks, background execution
/// grace tasks, non-intrusive AVAudioSession keepalive, and MTKView pausing so
/// WebRTC never submits Metal GPU work after entering the background.
final class SessionBackgroundCoordinator: NSObject, @unchecked Sendable {
    private let onEnterBackground: @Sendable () -> Void
    private let onEnterForeground: @Sendable () -> Void
    private let lock = NSLock()
    private var backgroundTaskId: UIBackgroundTaskIdentifier = .invalid
    private var audioSessionActivated = false
    private var stopped = false

    init(
        onEnterBackground: @escaping @Sendable () -> Void,
        onEnterForeground: @escaping @Sendable () -> Void
    ) {
        self.onEnterBackground = onEnterBackground
        self.onEnterForeground = onEnterForeground
        super.init()
    }

    deinit {
        stop()
    }

    func start() {
        let center = NotificationCenter.default
        center.addObserver(
            self,
            selector: #selector(handleWillResignActive),
            name: UIApplication.willResignActiveNotification,
            object: nil
        )
        center.addObserver(
            self,
            selector: #selector(handleDidEnterBackground),
            name: UIApplication.didEnterBackgroundNotification,
            object: nil
        )
        center.addObserver(
            self,
            selector: #selector(handleDidBecomeActive),
            name: UIApplication.didBecomeActiveNotification,
            object: nil
        )
        activateAudioSession()
    }

    func stop() {
        NotificationCenter.default.removeObserver(self)
        let shouldDeactivate = withLock { () -> Bool in
            if stopped { return false }
            stopped = true
            let wasAudio = audioSessionActivated
            audioSessionActivated = false
            return wasAudio
        }
        endBackgroundGraceTask()
        if shouldDeactivate {
            try? AVAudioSession.sharedInstance().setActive(false, options: [.notifyOthersOnDeactivation])
        }
    }

    func activateAudioSession() {
        let shouldActivate = withLock { () -> Bool in
            if stopped || audioSessionActivated { return false }
            audioSessionActivated = true
            return true
        }
        guard shouldActivate else { return }
        let session = AVAudioSession.sharedInstance()
        do {
            try session.setCategory(.playback, mode: .default, options: [.mixWithOthers])
            try session.setActive(true)
        } catch {
            _ = withLock { audioSessionActivated = false }
        }
    }

    func beginBackgroundGraceTask() {
        let taskBlock = { [weak self] in
            guard let self else { return }
            let alreadyHolding = self.withLock { self.stopped || self.backgroundTaskId != .invalid }
            if alreadyHolding { return }
            var id: UIBackgroundTaskIdentifier = .invalid
            id = UIApplication.shared.beginBackgroundTask(withName: "DeskPeerActiveSession") { [weak self] in
                self?.endBackgroundGraceTask()
            }
            if id != .invalid {
                let replaced = self.withLock { () -> Bool in
                    if self.stopped || self.backgroundTaskId != .invalid {
                        return true
                    }
                    self.backgroundTaskId = id
                    return false
                }
                if replaced {
                    UIApplication.shared.endBackgroundTask(id)
                }
            }
        }
        if Thread.isMainThread {
            taskBlock()
        } else {
            DispatchQueue.main.async(execute: taskBlock)
        }
    }

    func endBackgroundGraceTask() {
        let taskId = withLock { () -> UIBackgroundTaskIdentifier in
            let current = backgroundTaskId
            backgroundTaskId = .invalid
            return current
        }
        guard taskId != .invalid else { return }
        if Thread.isMainThread {
            UIApplication.shared.endBackgroundTask(taskId)
        } else {
            DispatchQueue.main.async {
                UIApplication.shared.endBackgroundTask(taskId)
            }
        }
    }

    static func setMetalViewsPaused(_ paused: Bool, in rootView: UIView?) {
        guard let rootView else { return }
        if let zoomable = rootView as? DeskPeerZoomableVideoRenderer {
            zoomable.setRenderingPaused(paused)
            return
        }
        if let mtkView = rootView as? MTKView {
            mtkView.isPaused = paused
        }
        for subview in rootView.subviews {
            setMetalViewsPaused(paused, in: subview)
        }
    }

    @objc private func handleWillResignActive() {
        guard !withLock({ stopped }) else { return }
        if Thread.isMainThread {
            onEnterBackground()
        } else {
            DispatchQueue.main.sync { onEnterBackground() }
        }
    }

    @objc private func handleDidEnterBackground() {
        guard !withLock({ stopped }) else { return }
        beginBackgroundGraceTask()
        if Thread.isMainThread {
            onEnterBackground()
        } else {
            DispatchQueue.main.sync { onEnterBackground() }
        }
    }

    @objc private func handleDidBecomeActive() {
        guard !withLock({ stopped }) else { return }
        endBackgroundGraceTask()
        if Thread.isMainThread {
            onEnterForeground()
        } else {
            DispatchQueue.main.async { self.onEnterForeground() }
        }
    }

    private func withLock<T>(_ body: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return body()
    }
}
