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
        public let ipaUrl: String?

        public init(
            version: String,
            ipaName: String,
            sha256: String?,
            size: Int64,
            ipaUrl: String? = nil
        ) {
            self.version = version
            self.ipaName = ipaName
            self.sha256 = sha256
            self.size = size
            self.ipaUrl = ipaUrl
        }

        public func matches(_ release: AppReleaseInfo) -> Bool {
            version == release.version &&
                ipaName == release.ipaName &&
                sha256 == release.sha256 &&
                (ipaUrl == nil || ipaUrl == release.ipaUrl.absoluteString)
        }
    }

    private let sessionIdentifier: String
    private let customUpdatesDirectory: URL?
    private let lock = NSLock()
    private var eventHandler: (@Sendable (Event) -> Void)?
    private var backgroundCompletionHandler: (() -> Void)?
    private var activeTask: URLSessionDownloadTask?
    private var activeTaskUsedResumeData = false
    private var activeTaskReceivedBytes = false
    private var explicitCancelRequested = false
    private var lastProgressBucket = -1
    private lazy var session: URLSession = {
        let config = URLSessionConfiguration.background(withIdentifier: sessionIdentifier)
        config.sessionSendsLaunchEvents = true
        config.isDiscretionary = false
        config.allowsCellularAccess = true
        config.timeoutIntervalForResource = 600
        return URLSession(configuration: config, delegate: self, delegateQueue: nil)
    }()

    public init(
        sessionIdentifier: String = BackgroundIpaDownloader.defaultSessionIdentifier,
        updatesDirectoryURL: URL? = nil
    ) {
        self.sessionIdentifier = sessionIdentifier
        self.customUpdatesDirectory = updatesDirectoryURL
        super.init()
    }

    public func setEventHandler(_ handler: @escaping @Sendable (Event) -> Void) {
        lock.lock()
        eventHandler = handler
        lock.unlock()
    }

    public func hasResumeData(for release: AppReleaseInfo) -> Bool {
        guard let meta = loadPendingMeta(),
              meta.matches(release),
              let data = loadResumeData(),
              !data.isEmpty else {
            return false
        }
        return true
    }

    public func saveResumeDataForTesting(_ data: Data, release: AppReleaseInfo) throws {
        _ = try updatesDirectory()
        let meta = PendingDownloadMeta(
            version: release.version,
            ipaName: release.ipaName,
            sha256: release.sha256,
            size: release.size,
            ipaUrl: release.ipaUrl.absoluteString
        )
        try savePendingMeta(meta)
        try saveResumeData(data)
    }

    public func startDownload(release: AppReleaseInfo) {
        let meta = PendingDownloadMeta(
            version: release.version,
            ipaName: release.ipaName,
            sha256: release.sha256,
            size: release.size,
            ipaUrl: release.ipaUrl.absoluteString
        )

        lock.lock()
        let oldTask = activeTask
        activeTask = nil
        activeTaskUsedResumeData = false
        activeTaskReceivedBytes = false
        explicitCancelRequested = false
        lastProgressBucket = -1
        lock.unlock()
        oldTask?.cancel()

        let resumeDataToUse: Data?
        do {
            let dir = try updatesDirectory()
            let targetURL = dir.appendingPathComponent(release.ipaName)
            if FileManager.default.fileExists(atPath: targetURL.path) {
                if let expected = release.sha256,
                   (try? Self.verifyFileSha256(at: targetURL, expected: expected)) == true {
                    clearPendingMeta()
                    clearResumeData()
                    emit(.completed(fileURL: targetURL, version: release.version))
                    return
                }
                try? FileManager.default.removeItem(at: targetURL)
            }
            pruneStaleIpas(in: dir, keeping: release.ipaName)

            let existingMeta = loadPendingMeta()
            let savedResumeData = loadResumeData()
            if let existingMeta,
               existingMeta.matches(release),
               let savedResumeData,
               !savedResumeData.isEmpty {
                resumeDataToUse = savedResumeData
            } else {
                clearResumeData()
                resumeDataToUse = nil
            }
            try savePendingMeta(meta)
        } catch {
            emit(.failed("准备下载目录失败：\(error.localizedDescription)"))
            return
        }

        let task: URLSessionDownloadTask
        let usedResume: Bool
        if let resumeDataToUse {
            task = session.downloadTask(withResumeData: resumeDataToUse)
            usedResume = true
        } else {
            var request = URLRequest(url: release.ipaUrl)
            request.timeoutInterval = 120
            request.setValue("DeskPeer-iOS/\(release.version)", forHTTPHeaderField: "User-Agent")
            task = session.downloadTask(with: request)
            usedResume = false
        }

        lock.lock()
        activeTask = task
        activeTaskUsedResumeData = usedResume
        activeTaskReceivedBytes = false
        explicitCancelRequested = false
        lock.unlock()
        task.resume()
    }

    public func cancelDownload() {
        lock.lock()
        let task = activeTask
        activeTask = nil
        activeTaskUsedResumeData = false
        activeTaskReceivedBytes = false
        explicitCancelRequested = task != nil
        lastProgressBucket = -1
        lock.unlock()
        task?.cancel()
        clearPendingMeta()
        clearResumeData()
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
        let dir: URL
        if let customUpdatesDirectory {
            dir = customUpdatesDirectory
        } else {
            let base = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first
                ?? FileManager.default.temporaryDirectory
            dir = base.appendingPathComponent("deskpeer-updates", isDirectory: true)
        }
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private func pruneStaleIpas(in dir: URL, keeping ipaName: String) {
        guard let entries = try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) else {
            return
        }
        for url in entries where url.pathExtension == "ipa" && url.lastPathComponent != ipaName {
            try? FileManager.default.removeItem(at: url)
        }
    }

    private func pendingMetaURL() throws -> URL {
        try updatesDirectory().appendingPathComponent("pending-download.json")
    }

    private func resumeDataURL() throws -> URL {
        try updatesDirectory().appendingPathComponent("resume-data.bin")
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

    private func saveResumeData(_ data: Data) throws {
        try data.write(to: resumeDataURL(), options: .atomic)
    }

    private func loadResumeData() -> Data? {
        guard let url = try? resumeDataURL(),
              let data = try? Data(contentsOf: url),
              !data.isEmpty else {
            return nil
        }
        return data
    }

    private func clearResumeData() {
        if let url = try? resumeDataURL() {
            try? FileManager.default.removeItem(at: url)
        }
    }

    private func reportProgress(task: URLSessionTask, written: Int64, expectedTotal: Int64, markReceived: Bool) {
        let expected = expectedTotal > 0 ? expectedTotal : (loadPendingMeta()?.size ?? 0)
        lock.lock()
        let currentActive = activeTask
        let isCurrent = currentActive == nil || currentActive === task
        if isCurrent && markReceived {
            activeTaskReceivedBytes = true
        }
        guard isCurrent, expected > 0 else {
            lock.unlock()
            return
        }
        let progress = min(1.0, max(0.0, Double(written) / Double(expected)))
        let bucket = Int(progress * 100.0)
        let changed = bucket != lastProgressBucket
        if changed {
            lastProgressBucket = bucket
        }
        lock.unlock()

        if changed {
            emit(.progress(progress))
        }
    }

    // MARK: - URLSessionDownloadDelegate

    public func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didResumeAtOffset fileOffset: Int64,
        expectedTotalBytes: Int64
    ) {
        reportProgress(task: downloadTask, written: fileOffset, expectedTotal: expectedTotalBytes, markReceived: false)
    }

    public func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didWriteData bytesWritten: Int64,
        totalBytesWritten: Int64,
        totalBytesExpectedToWrite: Int64
    ) {
        reportProgress(
            task: downloadTask,
            written: totalBytesWritten,
            expectedTotal: totalBytesExpectedToWrite,
            markReceived: bytesWritten > 0
        )
    }

    public func urlSession(
        _ session: URLSession,
        downloadTask: URLSessionDownloadTask,
        didFinishDownloadingTo location: URL
    ) {
        lock.lock()
        let currentActive = activeTask
        let isCurrent = currentActive == nil || currentActive === downloadTask
        lock.unlock()
        guard isCurrent else { return }

        if let http = downloadTask.response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            clearPendingMeta()
            clearResumeData()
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
                    clearResumeData()
                    emit(.failed(AppUpdateError.checksumMismatch.localizedDescription))
                    return
                }
            }

            clearPendingMeta()
            clearResumeData()
            lock.lock()
            if activeTask === downloadTask {
                activeTask = nil
                activeTaskUsedResumeData = false
                activeTaskReceivedBytes = false
                explicitCancelRequested = false
            }
            lock.unlock()
            emit(.completed(fileURL: targetURL, version: version))
        } catch {
            clearPendingMeta()
            clearResumeData()
            emit(.failed("保存或校验安装包失败：\(error.localizedDescription)"))
        }
    }

    public func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didCompleteWithError error: Error?
    ) {
        lock.lock()
        let currentActive = activeTask
        let isCurrent = currentActive == nil || currentActive === task
        let wasExplicitCancel = isCurrent ? explicitCancelRequested : false
        let usedResumeData = isCurrent ? activeTaskUsedResumeData : false
        let receivedBytes = isCurrent ? activeTaskReceivedBytes : false
        if currentActive === task {
            activeTask = nil
            activeTaskUsedResumeData = false
            activeTaskReceivedBytes = false
            explicitCancelRequested = false
        }
        lock.unlock()

        guard isCurrent, let error else { return }
        let nsError = error as NSError
        let resumeData = nsError.userInfo[NSURLSessionDownloadTaskResumeData] as? Data

        if nsError.domain == NSURLErrorDomain && nsError.code == NSURLErrorCancelled {
            if wasExplicitCancel {
                clearPendingMeta()
                clearResumeData()
                emit(.cancelled)
            } else if let resumeData, !resumeData.isEmpty {
                try? saveResumeData(resumeData)
                emit(.failed("下载已中断，点击可断点续传。"))
            } else {
                emit(.cancelled)
            }
            return
        }

        if let resumeData, !resumeData.isEmpty {
            // Preserve pending-download.json and persist resume data for next retry.
            try? saveResumeData(resumeData)
        } else if usedResumeData && !receivedBytes {
            // Saved resumeData failed before transferring any bytes and produced no new resume data.
            clearResumeData()
        }
        emit(.failed("下载安装包失败：\(error.localizedDescription)"))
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
