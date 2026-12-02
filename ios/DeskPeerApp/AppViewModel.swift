import DeskPeerCore
import Foundation
import SwiftUI
import UIKit

private enum LastSessionTarget {
    case device(target: Device, pin: String?, permissions: Permissions?)
    case guest(code: String, permissions: Permissions)
}

@MainActor
final class AppViewModel: ObservableObject {
    @Published var isInitialized = false
    @Published var user: User?
    @Published var serverURL: String
    @Published var signalRTTMs: Int?
    @Published var devices: [Device] = []
    @Published var isBusy = false
    @Published var errorMessage: String?
    @Published var toastMessage: String?
    @Published var recentCodes: [String]
    @Published var colorMode: String
    @Published var preferredCodec: String
    @Published var defaultTurn: Bool
    @Published var activeSessionEngine: WebRTCSessionEngine?
    @Published var activeSessionState: SessionUiState?

    let store: SecureStoreProtocol
    let api: ApiClient
    let identity: GeneratedIdentity

    private var refreshTask: Task<Void, Never>?
    private var sessionObserverTask: Task<Void, Never>?
    private var lastSessionTarget: LastSessionTarget?
    private var lastAccountPrefs = AccountPreferences()

    init(store: SecureStoreProtocol = KeychainSecureStore()) {
        self.store = store
        self.api = ApiClient(secureStore: store)
        self.identity = store.loadOrCreateIdentity()
        self.serverURL = store.serverUrl(defaultURL: ApiClient.defaultServerURL)
        self.recentCodes = store.loadRecentCodes()
        self.colorMode = store.colorMode(defaultMode: "dark")
        self.preferredCodec = store.preferredCodec(defaultCodec: "auto")
        self.defaultTurn = store.defaultTurn()
    }

    var palette: DeskPeerPalette {
        colorMode.lowercased() == "light" ? .paperLight : .obsidianDark
    }

    var lastEmail: String {
        store.lastEmail()
    }

    func bootstrap() async {
        guard !isInitialized else { return }
        defer { isInitialized = true }
        do {
            if let restored = try await api.restoreAccount() {
                self.user = restored
                try? await ensureControllerRegistered()
                await refreshDevicesAndPreferences()
                startAutoRefresh()
            }
        } catch {
            self.user = nil
        }
        await pingServer()
    }

    func pingServer() async {
        signalRTTMs = try? await api.pingHealth()
    }

    func updateServerURL(_ raw: String) async {
        errorMessage = nil
        do {
            try await api.configure(baseUrl: raw)
            serverURL = await api.currentBaseUrl()
            await pingServer()
            showToast("信令地址已更新")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func signIn(email: String, password: String, isRegister: Bool) async {
        guard !isBusy else { return }
        isBusy = true
        errorMessage = nil
        defer { isBusy = false }
        do {
            let signedUser: User
            if isRegister {
                signedUser = try await api.register(email: email, password: password)
            } else {
                signedUser = try await api.login(email: email, password: password)
            }
            self.user = signedUser
            try await ensureControllerRegistered()
            await refreshDevicesAndPreferences()
            startAutoRefresh()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func signOut() async {
        stopAutoRefresh()
        disconnectSession()
        await api.logout()
        user = nil
        devices = []
        lastAccountPrefs = AccountPreferences()
        showToast("已退出账号")
    }

    func refreshDevicesAndPreferences() async {
        guard user != nil else { return }
        do {
            let list = try await api.listDevices()
            devices = list.filter { $0.role.lowercased() != "controller" }
            if let prefs = try? await api.getPreferences().preferences {
                applyAccountPreferences(prefs)
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func toggleFavorite(_ device: Device) async {
        do {
            let updated = try await api.updateDevice(id: device.id, patch: DevicePatch(favorite: !device.favorite))
            if let idx = devices.firstIndex(where: { $0.id == updated.id }) {
                devices[idx] = updated
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func setColorMode(_ mode: String) async {
        colorMode = mode
        store.setColorMode(mode)
        await syncPreferences()
    }

    func setPreferredCodec(_ codec: String) async {
        preferredCodec = codec
        store.setPreferredCodec(codec)
        await syncPreferences()
    }

    func setDefaultTurn(_ enabled: Bool) async {
        defaultTurn = enabled
        store.setDefaultTurn(enabled)
        await syncPreferences()
    }

    func approveQr(codeOrUri: String) async {
        isBusy = true
        errorMessage = nil
        defer { isBusy = false }
        do {
            _ = try await api.approveQrAuth(qrIdOrUri: codeOrUri)
            showToast("已授权桌面端登录")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func connectToDevice(_ target: Device, pin: String?, forceTurn: Bool? = nil, permissions: Permissions? = nil) async {
        errorMessage = nil
        do {
            try await ensureControllerRegistered()
            let cleanPin = pin?.isEmpty == false ? pin : nil
            lastSessionTarget = .device(target: target, pin: cleanPin, permissions: permissions)
            let engine = WebRTCSessionEngine(
                api: api,
                identity: identity,
                target: target,
                controllerName: UIDevice.current.name,
                pin: cleanPin,
                guest: false,
                forceTurn: forceTurn ?? defaultTurn,
                preferredCodec: VideoCodec.fromWire(preferredCodec) ?? .auto,
                requestedPermissions: permissions
            )
            attachSession(engine, isGuest: false)
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func connectGuestCode(_ rawCode: String, forceTurn: Bool, permissions: Permissions) async {
        let normalized = RemoteCodeFormatter.normalize(rawCode)
        guard normalized.count == 9 else {
            errorMessage = "请输入 9 位远控码"
            return
        }
        isBusy = true
        errorMessage = nil
        defer { isBusy = false }
        do {
            let join = try await api.joinGuest(code: normalized)
            store.pushRecentCode(normalized)
            recentCodes = store.loadRecentCodes()
            lastSessionTarget = .guest(code: normalized, permissions: permissions)
            let engine = WebRTCSessionEngine(
                api: api,
                identity: identity,
                target: join.target,
                controllerName: UIDevice.current.name,
                pin: nil,
                guest: true,
                forceTurn: forceTurn,
                preferredCodec: VideoCodec.fromWire(preferredCodec) ?? .auto,
                requestedPermissions: permissions
            )
            attachSession(engine, isGuest: true)
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func retrySessionWithTurn() async {
        guard let target = lastSessionTarget else { return }
        switch target {
        case .device(let device, let pin, let permissions):
            await connectToDevice(device, pin: pin, forceTurn: true, permissions: permissions)
        case .guest(let code, let permissions):
            await connectGuestCode(code, forceTurn: true, permissions: permissions)
        }
    }

    func disconnectSession(clearGuest: Bool = true) {
        sessionObserverTask?.cancel()
        sessionObserverTask = nil
        activeSessionEngine?.close()
        activeSessionEngine = nil
        activeSessionState = nil
        if clearGuest {
            Task { await api.clearGuest() }
        }
    }

    func showToast(_ message: String) {
        toastMessage = message
        Task {
            try? await Task.sleep(nanoseconds: 2_400_000_000)
            if toastMessage == message {
                toastMessage = nil
            }
        }
    }

    private func attachSession(_ engine: WebRTCSessionEngine, isGuest: Bool) {
        disconnectSession(clearGuest: !isGuest)
        activeSessionEngine = engine
        activeSessionState = engine.state
        sessionObserverTask = Task {
            for await state in engine.stateStream() {
                self.activeSessionState = state
            }
        }
        engine.start()
    }

    private func ensureControllerRegistered() async throws {
        if let existingId = await api.currentControllerId(), !existingId.isEmpty {
            return
        }
        let pub = try SecureMessageCrypto.publicBundle(for: identity)
        let device = try await api.createControllerDevice(
            name: UIDevice.current.name,
            platform: "ios",
            publicKey: pub
        )
        await api.saveControllerId(device.id)
    }

    private func syncPreferences() async {
        guard user != nil else { return }
        var req = lastAccountPrefs
        req.colorMode = colorMode
        req.defaultCodec = preferredCodec
        req.defaultTurn = defaultTurn
        req.updatedAt = ""
        if let res = try? await api.updatePreferences(req) {
            lastAccountPrefs = res.preferences
        }
    }

    private func applyAccountPreferences(_ prefs: AccountPreferences) {
        lastAccountPrefs = prefs
        if !prefs.colorMode.isEmpty {
            colorMode = prefs.colorMode
            store.setColorMode(prefs.colorMode)
        }
        if !prefs.defaultCodec.isEmpty {
            preferredCodec = prefs.defaultCodec
            store.setPreferredCodec(prefs.defaultCodec)
        }
        defaultTurn = prefs.defaultTurn
        store.setDefaultTurn(prefs.defaultTurn)
    }

    private func startAutoRefresh() {
        stopAutoRefresh()
        refreshTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 12_000_000_000)
                if activeSessionEngine == nil, user != nil {
                    if let list = try? await api.listDevices() {
                        devices = list.filter { $0.role.lowercased() != "controller" }
                    }
                    await pingServer()
                }
            }
        }
    }

    private func stopAutoRefresh() {
        refreshTask?.cancel()
        refreshTask = nil
    }
}
