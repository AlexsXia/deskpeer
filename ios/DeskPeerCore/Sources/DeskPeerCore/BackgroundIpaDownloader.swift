import CryptoKit
import Foundation

public final class BackgroundIpaDownloader: NSObject, URLSessionDownloadDelegate, @unchecked Sendable {
    public static let defaultSessionIdentifier = "top.syngnat.deskpeer.ios.update.background"
    public static let shared = BackgroundIpaDownloader()

    public enum Event: Equatable, Sendable {
        case progress(Double)
        case completed(fileURL: URL, version: String)
        case cancelled
        case failed(String)
    }

    public struct PendingDownloadMeta: Codable, Equatable, Sendable {
        public let version: String
        public let ipaName: String
        public let sha256: String?
        public let size: Int64

        public init(version: String, ipaName: String, sha256: String?, size: Int64) {
            self.version = version
            self.ipaName = ipaName
            self.sha256 = sha256
            self.size = size
        }
    }

    private let sessionIdentifier: String
    private let lock = NSLock()
    private var eventHandler: (@Sendable (Event) -> Void)?
    private var backgroundCompletionHandler: (() -> Void)?
    private var activeTask: URLSessionDownloadTask?
    private var lastProgressBucket = -1
    private lazy var session: URLSession = {
        let config = URLSessionConfiguration.background(withIdentifier: sessionIdentifier)
        config.sessionSendsLaunchEvents = true
        config.isDiscretionary = false
        config.allowsCellularAccess = true
        config.timeoutIntervalForResource = 600
        return URLSession(configuration: config, delegate: self, delegateQueue: nil)
    }()

    public init(sessionIdentifier: String = BackgroundIpaDownloader.defaultSessionIdentifier) {
        self.sessionIdentifier = sessionIdentifier
        super.init()
    }

    public func setEventHandler(_ handler: @escaping @Sendable (Event) -> Void) {
        lock.lock()
        eventHandler = handler
        lock.unlock()
    }

    public func startDownload(release: AppReleaseInfo) {
        let meta = PendingDownloadMeta(
            version: release.version,
            ipaName: release.ipaName,
            sha256: release.sha256,
            size: release.size
        )

        lock.lock()
        let oldTask = activeTask
        activeTask = nil
        lastProgressBucket = -1
        lock.unlock()
        oldTask?.cancel()

        do {
            let dir = try updatesDirectory()
            let targetURL = dir.appendingPathComponent(release.ipaName)
            try? FileManager.default.removeItem(at: targetURL)
            try savePendingMeta(meta)
        } catch {
            emit(.failed("准备下载目录失败：\(error.localizedDescription)"))
            return
        }

        var request = URLRequest(url: release.ipaUrl)
        request.timeoutInterval = 120
        request.setValue("DeskPeer-iOS/\(release.version)", forHTTPHeaderField: "User-Agent")

        let task = session.downloadTask(with: request)
        lock.lock()
        activeTask = task
        lock.unlock()
        task.resume()
    }

    public func cancelDownload() {
        lock.lock()
        let task = activeTask
        activeTask = nil
        lastProgressBucket = -1
        lock.unlock()
        task?.cancel()
        clearPendingMeta()
        emit(.cancelled)
    }

    public func handleBackgroundSessionEvents(identifier: String, completionHandler: @escaping () -> Void) -> Bool {
        guard identifier == sessionIdentifier else { return false }
        lock.lock()
        backgroundCompletionHandler = completionHandler
        lock.unlock()
        _ = session
        return true
    }

    public static func verifyFileSha256(at url: URL, expected: String) throws -> Bool {
        let handle = try FileHandle(forReadingFrom: url)
        defer { try? handle.close() }
        var hasher = SHA256()
        while true {
            let chunk = try handle.read(upToCount: 65536) ?? Data()
            if chunk.isEmpty { break }
            hasher.update(data: chunk)
        }
        let actual = hasher.finalize().map { String(format: "%02x", $0) }.joined()
        return actual == expected.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    public static func encodePendingMeta(_ meta: PendingDownloadMeta) throws -> Data {
        try JSONEncoder().encode(meta)
    }

    public static func decodePendingMeta(_ data: Data) throws -> PendingDownloadMeta {
        try JSONDecoder().decode(PendingDownloadMeta.self, from: data)
    }

    private func emit(_ event: Event) {
        lock.lock()
        let handler = eventHandler
        lock.unlock()
        handler?(event)
    }

    private func updatesDirectory() throws -> URL {
        let base = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        let dir = base.appendingPathComponent("deskpeer-updates", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private func pendingMetaURL() throws -> URL {
        try updatesDirectory().appendingPathComponent("pending-download.json")
    }

    private func savePendingMeta(_ meta: PendingDownloadMeta) throws {
        let data = try Self.encodePendingMeta(meta)
        try data.write(to: pendingMetaURL(), options: .atomic)
    }

    private func loadPendingMeta() -> PendingDownloadMeta? {
        guard let url = try? pendingMetaURL(),
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        return try? Self.decodePendingMeta(data)
    }

    private func clearPendingMeta() {
        if let url = try? pendingMetaURL() {
            try? FileManager.default.removeItem(at: url)
        }
    }

    // MARK: - URLSessionDownloadDelegate

    public func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didWriteData bytesWritten: Int64,
        totalBytesWritten: Int64,
        totalBytesExpectedToWrite: Int64
    ) {
        let expected = totalBytesExpectedToWrite > 0
            ? totalBytesExpectedToWrite
            : (loadPendingMeta()?.size ?? 0)
        guard expected > 0 else { return }
        let progress = min(1.0, max(0.0, Double(totalBytesWritten) / Double(expected)))
        let bucket = Int(progress * 100.0)

        lock.lock()
        let changed = bucket != lastProgressBucket
        if changed {
            lastProgressBucket = bucket
        }
        lock.unlock()

        if changed {
            emit(.progress(progress))
        }
    }

    public func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didFinishDownloadingTo location: URL
    ) {
        if let http = downloadTask.response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            clearPendingMeta()
            emit(.failed("下载安装包失败（HTTP \(http.statusCode)）。"))
            return
        }

        let meta = loadPendingMeta()
        let ipaName = meta?.ipaName ?? downloadTask.response?.suggestedFilename ?? "deskpeer-ios-update.ipa"
        let version = meta?.version ?? ""

        do {
            let dir = try updatesDirectory()
            let targetURL = dir.appendingPathComponent(ipaName)
            try? FileManager.default.removeItem(at: targetURL)
            try FileManager.default.moveItem(at: location, to: targetURL)

            if let expectedHash = meta?.sha256 {
                let valid = try Self.verifyFileSha256(at: targetURL, expected: expectedHash)
                if !valid {
                    try? FileManager.default.removeItem(at: targetURL)
                    clearPendingMeta()
                    emit(.failed(AppUpdateError.checksumMismatch.localizedDescription))
                    return
                }
            }

            clearPendingMeta()
            lock.lock()
            if activeTask == downloadTask {
                activeTask = nil
            }
            lock.unlock()
            emit(.completed(fileURL: targetURL, version: version))
        } catch {
            clearPendingMeta()
            emit(.failed("保存或校验安装包失败：\(error.localizedDescription)"))
        }
    }

    public func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didCompleteWithError error: Error?
    ) {
        lock.lock()
        if activeTask == task {
            activeTask = nil
        }
        lock.unlock()

        guard let error else { return }
        let nsError = error as NSError
        clearPendingMeta()
        if nsError.domain == NSURLErrorDomain && nsError.code == NSURLErrorCancelled {
            emit(.cancelled)
        } else {
            emit(.failed("下载安装包失败：\(error.localizedDescription)"))
        }
    }

    public func urlSessionDidFinishEvents(forBackgroundURLSession session: URLSession) {
        lock.lock()
        let completion = backgroundCompletionHandler
        backgroundCompletionHandler = nil
        lock.unlock()
        if let completion {
            DispatchQueue.main.async {
                completion()
            }
        }
    }
}
