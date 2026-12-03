import DeskPeerCore
import UIKit

final class AppOrientationController {
    static let shared = AppOrientationController()

    private(set) var supportedOrientations: UIInterfaceOrientationMask = .portrait

    private init() {}

    func apply(sessionOrientation: SessionOrientation) {
        let supported: UIInterfaceOrientationMask = sessionOrientation.isLandscape ? .landscape : .portrait
        let preferredGeometry: UIInterfaceOrientationMask = sessionOrientation.isLandscape ? .landscapeRight : .portrait
        apply(supported: supported, preferredGeometry: preferredGeometry)
    }

    func resetToDefault() {
        apply(sessionOrientation: .default)
    }

    private func apply(
        supported: UIInterfaceOrientationMask,
        preferredGeometry: UIInterfaceOrientationMask
    ) {
        let update = {
            self.supportedOrientations = supported
            for scene in UIApplication.shared.connectedScenes {
                guard let windowScene = scene as? UIWindowScene else { continue }
                for window in windowScene.windows {
                    Self.invalidateSupportedOrientations(from: window.rootViewController)
                }
                let preferences = UIWindowScene.GeometryPreferences.iOS(interfaceOrientations: preferredGeometry)
                windowScene.requestGeometryUpdate(preferences) { _ in }
            }
        }
        if Thread.isMainThread {
            update()
        } else {
            DispatchQueue.main.async(execute: update)
        }
    }

    private static func invalidateSupportedOrientations(from controller: UIViewController?) {
        var current = controller
        while let vc = current {
            vc.setNeedsUpdateOfSupportedInterfaceOrientations()
            current = vc.presentedViewController
        }
    }
}

final class DeskPeerAppDelegate: NSObject, UIApplicationDelegate {
    func application(
        _ application: UIApplication,
        supportedInterfaceOrientationsFor window: UIWindow?
    ) -> UIInterfaceOrientationMask {
        AppOrientationController.shared.supportedOrientations
    }

    func application(
        _ application: UIApplication,
        handleEventsForBackgroundURLSession identifier: String,
        completionHandler: @escaping () -> Void
    ) {
        if !BackgroundIpaDownloader.shared.handleBackgroundSessionEvents(
            identifier: identifier,
            completionHandler: completionHandler
        ) {
            completionHandler()
        }
    }
}
