import AVFoundation
import DeskPeerCore
import SwiftUI
import UIKit

struct QrScannerSheet: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.dismiss) private var dismiss

    let onApprovedPayload: (String) -> Void

    @State private var authStatus = AVCaptureDevice.authorizationStatus(for: .video)
    @State private var torchOn = false
    @State private var showManualInput = false
    @State private var manualInput = ""
    @State private var inlineHint: String?
    @State private var cameraUnavailable = false

    var body: some View {
        NavigationStack {
            ZStack {
                Color.black.ignoresSafeArea()

                if cameraUnavailable {
                    fallbackCard(
                        title: L10n.t("相机预览不可用"),
                        bodyText: L10n.t("当前设备或模拟器无法打开后置摄像头，可直接粘贴桌面端授权链接或 ID。"),
                        showSettingsButton: false
                    )
                } else {
                    switch authStatus {
                    case .authorized:
                        cameraScannerContent
                    case .notDetermined:
                        ProgressView(L10n.t("正在请求相机权限…"))
                            .tint(p.accent)
                            .foregroundStyle(.white)
                            .task {
                                let granted = await AVCaptureDevice.requestAccess(for: .video)
                                authStatus = granted ? .authorized : .denied
                            }
                    default:
                        fallbackCard(
                            title: L10n.t("需要相机权限"),
                            bodyText: L10n.t("请在系统设置中允许 DeskPeer 访问相机以扫描桌面端登录二维码，或直接粘贴授权链接。"),
                            showSettingsButton: true
                        )
                    }
                }
            }
            .navigationTitle(L10n.t("桌面端扫码授权"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbarColorScheme(.dark, for: .navigationBar)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(L10n.t("关闭")) { dismiss() }
                }
                if authStatus == .authorized && !cameraUnavailable {
                    ToolbarItem(placement: .primaryAction) {
                        Button {
                            torchOn.toggle()
                        } label: {
                            Image(systemName: torchOn ? "flashlight.on.fill" : "flashlight.off.fill")
                                .foregroundStyle(torchOn ? p.accent : .white)
                        }
                    }
                }
            }
            .sheet(isPresented: $showManualInput) {
                NavigationStack {
                    VStack(alignment: .leading, spacing: 14) {
                        Text(L10n.t("输入或粘贴桌面端登录页展示的授权二维码链接或 ID（deskpeer://qr-approve?id=...）。"))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        TextField("deskpeer://qr-approve?id=...", text: $manualInput)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .padding(12)
                            .background(Color(.secondarySystemBackground))
                            .clipShape(RoundedRectangle(cornerRadius: 10))
                        Button {
                            let code = manualInput.trimmingCharacters(in: .whitespacesAndNewlines)
                            guard !code.isEmpty else { return }
                            showManualInput = false
                            dismiss()
                            onApprovedPayload(code)
                        } label: {
                            Text(L10n.t("确认授权桌面端登录"))
                                .fontWeight(.bold)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                                .background(p.accent)
                                .foregroundStyle(p.accentText)
                                .clipShape(RoundedRectangle(cornerRadius: 10))
                        }
                        .disabled(manualInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                        Spacer()
                    }
                    .padding(20)
                    .navigationTitle(L10n.t("手动输入授权码"))
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) {
                            Button(L10n.t("取消")) { showManualInput = false }
                        }
                    }
                }
            }
        }
    }

    @ViewBuilder
    private var cameraScannerContent: some View {
        ZStack {
            QrCameraPreviewView(
                torchOn: torchOn,
                onPayload: { raw in
                    if ApiClient.extractQrSessionId(raw) != nil {
                        dismiss()
                        onApprovedPayload(raw)
                    } else {
                        inlineHint = L10n.t("未识别为 DeskPeer 登录授权二维码")
                    }
                },
                onUnavailable: {
                    cameraUnavailable = true
                }
            )
            .ignoresSafeArea()

            // Viewfinder reticle
            VStack(spacing: 18) {
                Spacer()
                RoundedRectangle(cornerRadius: 20)
                    .stroke(p.accent, lineWidth: 3)
                    .frame(width: 240, height: 240)
                    .background(Color.clear)

                if let hint = inlineHint {
                    Text(hint)
                        .font(.caption.bold())
                        .foregroundStyle(p.accent)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 8)
                        .background(Color.black.opacity(0.72))
                        .clipShape(Capsule())
                }

                Text(L10n.t("将桌面端登录页的授权二维码放入框内"))
                    .font(.subheadline)
                    .foregroundStyle(.white)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
                    .background(Color.black.opacity(0.62))
                    .clipShape(Capsule())

                Button {
                    showManualInput = true
                } label: {
                    Label(L10n.t("改用手动输入授权码"), systemImage: "keyboard")
                        .font(.subheadline.weight(.semibold))
                        .padding(.horizontal, 16)
                        .padding(.vertical, 10)
                        .background(Color.white.opacity(0.16))
                        .foregroundStyle(.white)
                        .clipShape(Capsule())
                }
                .padding(.bottom, 28)
            }
            .padding(.horizontal, 20)
        }
    }

    @ViewBuilder
    private func fallbackCard(title: String, bodyText: String, showSettingsButton: Bool) -> some View {
        VStack(spacing: 14) {
            Image(systemName: "camera.viewfinder")
                .font(.system(size: 40))
                .foregroundStyle(p.accent)
            Text(title)
                .font(.headline.bold())
                .foregroundStyle(.white)
            Text(bodyText)
                .font(.subheadline)
                .foregroundStyle(.white.opacity(0.78))
                .multilineTextAlignment(.center)
            if showSettingsButton {
                Button {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                } label: {
                    Text(L10n.t("前往系统设置"))
                        .fontWeight(.bold)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 12)
                        .background(p.accent)
                        .foregroundStyle(p.accentText)
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                }
            }
            Button {
                showManualInput = true
            } label: {
                Text(L10n.t("手动输入授权链接 / ID"))
                    .fontWeight(.semibold)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
                    .background(Color.white.opacity(0.14))
                    .foregroundStyle(.white)
                    .clipShape(RoundedRectangle(cornerRadius: 10))
            }
        }
        .padding(24)
        .background(Color(white: 0.12))
        .clipShape(RoundedRectangle(cornerRadius: 18))
        .padding(24)
    }
}

private struct QrCameraPreviewView: UIViewControllerRepresentable {
    let torchOn: Bool
    let onPayload: (String) -> Void
    let onUnavailable: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(onPayload: onPayload, onUnavailable: onUnavailable)
    }

    func makeUIViewController(context: Context) -> QrScannerViewController {
        let vc = QrScannerViewController()
        vc.coordinator = context.coordinator
        return vc
    }

    func updateUIViewController(_ uiViewController: QrScannerViewController, context: Context) {
        uiViewController.setTorch(torchOn)
    }

    final class Coordinator: NSObject, AVCaptureMetadataOutputObjectsDelegate {
        private let onPayload: (String) -> Void
        private let onUnavailable: () -> Void
        private var didDeliverValidCode = false
        private var lastInvalidRaw: String?
        private var lastInvalidAt: TimeInterval = 0

        init(onPayload: @escaping (String) -> Void, onUnavailable: @escaping () -> Void) {
            self.onPayload = onPayload
            self.onUnavailable = onUnavailable
        }

        func reportUnavailable() {
            DispatchQueue.main.async {
                self.onUnavailable()
            }
        }

        func metadataOutput(
            _ output: AVCaptureMetadataOutput,
            didOutput metadataObjects: [AVMetadataObject],
            from connection: AVCaptureConnection
        ) {
            guard !didDeliverValidCode,
                  let obj = metadataObjects.first as? AVMetadataMachineReadableCodeObject,
                  let raw = obj.stringValue,
                  !raw.isEmpty
            else { return }

            let isValid = ApiClient.extractQrSessionId(raw) != nil
            if isValid {
                didDeliverValidCode = true
            } else {
                let now = ProcessInfo.processInfo.systemUptime
                if raw == lastInvalidRaw && (now - lastInvalidAt) < 1.5 {
                    return
                }
                lastInvalidRaw = raw
                lastInvalidAt = now
            }
            DispatchQueue.main.async {
                self.onPayload(raw)
            }
        }
    }
}

private final class QrScannerViewController: UIViewController {
    var coordinator: QrCameraPreviewView.Coordinator?
    private let session = AVCaptureSession()
    private let sessionQueue = DispatchQueue(label: "top.syngnat.deskpeer.qr-camera")
    private var previewLayer: AVCaptureVideoPreviewLayer?
    private var captureDevice: AVCaptureDevice?
    private var isConfigured = false

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        configureSession()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        previewLayer?.frame = view.bounds
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        sessionQueue.async { [weak self] in
            guard let self, self.isConfigured, !self.session.isRunning else { return }
            self.session.startRunning()
        }
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        setTorch(false)
        sessionQueue.async { [weak self] in
            guard let self, self.session.isRunning else { return }
            self.session.stopRunning()
        }
    }

    func setTorch(_ enabled: Bool) {
        sessionQueue.async { [weak self] in
            guard let device = self?.captureDevice, device.hasTorch else { return }
            do {
                try device.lockForConfiguration()
                device.torchMode = enabled ? .on : .off
                device.unlockForConfiguration()
            } catch {
                // Ignore torch errors on unsupported hardware states.
            }
        }
    }

    private func configureSession() {
        guard let device = AVCaptureDevice.default(for: .video),
              let input = try? AVCaptureDeviceInput(device: device),
              session.canAddInput(input)
        else {
            coordinator?.reportUnavailable()
            return
        }
        captureDevice = device
        session.beginConfiguration()
        session.addInput(input)

        let metadataOutput = AVCaptureMetadataOutput()
        if session.canAddOutput(metadataOutput) {
            session.addOutput(metadataOutput)
            metadataOutput.setMetadataObjectsDelegate(coordinator, queue: sessionQueue)
            if metadataOutput.availableMetadataObjectTypes.contains(.qr) {
                metadataOutput.metadataObjectTypes = [.qr]
            }
        } else {
            session.commitConfiguration()
            coordinator?.reportUnavailable()
            return
        }
        session.commitConfiguration()
        isConfigured = true

        let layer = AVCaptureVideoPreviewLayer(session: session)
        layer.videoGravity = .resizeAspectFill
        layer.frame = view.bounds
        view.layer.addSublayer(layer)
        previewLayer = layer

        sessionQueue.async { [weak self] in
            self?.session.startRunning()
        }
    }
}
