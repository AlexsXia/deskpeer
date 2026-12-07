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
            guard let selfSha = AppUpdateChecker.normalizedValidSha256(sha256),
                  let relSha = AppUpdateChecker.normalizedValidSha256(release.sha256) else {
                return false
            }
            return version == release.version &&
                ipaName == release.ipaName &&
                selfSha == relSha &&
                (ipaUrl == nil || ipaUrl == release.ipaUrl.absoluteString)
        }
    }

    private let sessionIdentifier: String
    private let customUpdatesDirectory: URL?
    private let customSessionConfiguration: URLSessionConfiguration?
    private let workQueue: DispatchQueue
    private let lock = NSLock()
    private var _session: URLSession?
    private var eventHandler: (@Sendable (Event) -> Void)?
    private var backgroundCompletionHandler: (() -> Void)?
    private var activeTask: URLSessionDownloadTask?
    private var activeTaskID: Int?
    private var activeMeta: PendingDownloadMeta?
    private var activeTaskUsedResumeData = false
    private var activeTaskReceivedBytes = false
    private var lastProgressBucket = -1
    private var startGeneration: UInt64 = 0
    private var cancelledTaskIDs: Set<Int> = []
    private var supersededTaskIDs: Set<Int> = []

    public init(
        sessionIdentifier: String = BackgroundIpaDownloader.defaultSessionIdentifier,
        updatesDirectoryURL: URL? = nil,
        sessionConfiguration: URLSessionConfiguration? = nil
    ) {
        self.sessionIdentifier = sessionIdentifier
        self.customUpdatesDirectory = updatesDirectoryURL
        self.customSessionConfiguration = sessionConfiguration
        self.workQueue = DispatchQueue(label: "top.syngnat.deskpeer.bg-ipa.\(sessionIdentifier)")
        super.init()
    }

    private func getSession() -> URLSession {
        lock.lock()
        defer { lock.unlock() }
        if let existing = _session {
            return existing
        }
        let config: URLSessionConfiguration
        if let customSessionConfiguration {
            config = customSessionConfiguration
        } else {
            let bg = URLSessionConfiguration.background(withIdentifier: sessionIdentifier)
            bg.sessionSendsLaunchEvents = true
            bg.isDiscretionary = false
            bg.allowsCellularAccess = true
            bg.waitsForConnectivity = true
            bg.timeoutIntervalForRequest = 25
            bg.timeoutIntervalForResource = 600
            bg.httpMaximumConnectionsPerHost = 6
            config = bg
        }
        let created = URLSession(configuration: config, delegate: self, delegateQueue: nil)
        _session = created
        return created
    }

    public func invalidate() {
        lock.lock()
        startGeneration &+= 1
        let oldSession = _session
        _session = nil
        activeTask = nil
        activeTaskID = nil
        activeMeta = nil
        activeTaskUsedResumeData = false
        activeTaskReceivedBytes = false
        lastProgressBucket = -1
        cancelledTaskIDs.removeAll()
        supersededTaskIDs.removeAll()
        lock.unlock()
        oldSession?.invalidateAndCancel()
    }

    public func setEventHandler(_ handler: @escaping @Sendable (Event) -> Void) {
        lock.lock()
        eventHandler = handler
        lock.unlock()
    }

    public func hasResumeData(for release: AppReleaseInfo) -> Bool {
        workQueue.sync {
            guard let meta = loadPendingMetaOnQueue(),
                  meta.matches(release),
                  let data = loadResumeDataOnQueue(),
                  !data.isEmpty else {
                return false
            }
            return true
        }
    }

    public func saveResumeDataForTesting(_ data: Data, release: AppReleaseInfo) throws {
        try workQueue.sync {
            _ = try updatesDirectoryOnQueue()
            let meta = PendingDownloadMeta(
                version: release.version,
                ipaName: release.ipaName,
                sha256: release.sha256,
                size: release.size,
                ipaUrl: release.ipaUrl.absoluteString
            )
            try savePendingMetaOnQueue(meta)
            try saveResumeDataOnQueue(data)
        }
    }

    public func startDownload(release: AppReleaseInfo) {
        lock.lock()
        startGeneration &+= 1
        let gen = startGeneration
        let oldTask = activeTask
        if let oldTask {
            supersededTaskIDs.insert(oldTask.taskIdentifier)
        }
        activeTask = nil
        activeTaskID = nil
        activeMeta = nil
        activeTaskUsedResumeData = false
        activeTaskReceivedBytes = false
        lastProgressBucket = -1
        lock.unlock()
        oldTask?.cancel()

        guard let validSha256 = AppUpdateChecker.normalizedValidSha256(release.sha256) else {
            emit(.failed(AppUpdateError.checksumMismatch.localizedDescription))
            return
        }
        guard AppUpdateChecker.isSafeUpdateFileName(release.ipaName) else {
            emit(.failed(CoreL10n.t("安装包文件名无效。")))
            return
        }

        let meta = PendingDownloadMeta(
            version: release.version,
            ipaName: release.ipaName,
            sha256: validSha256,
            size: release.size,
            ipaUrl: release.ipaUrl.absoluteString
        )

        workQueue.async { [weak self] in
            guard let self else { return }
            guard self.isCurrentGeneration(gen) else { return }

            let resumeDataToUse: Data?
            do {
                let dir = try self.updatesDirectoryOnQueue()
                guard let targetURL = AppUpdateChecker.resolveSafeUpdateFileURL(in: dir, fileName: release.ipaName) else {
                    self.emit(.failed(CoreL10n.t("安装包文件名无效。")))
                    return
                }
                if FileManager.default.fileExists(atPath: targetURL.path) {
                    if (try? Self.verifyFileSha256(at: targetURL, expected: validSha256)) == true {
                        guard self.isCurrentGeneration(gen) else { return }
                        self.clearPendingMetaOnQueue()
                        self.clearResumeDataOnQueue()
                        self.emit(.completed(fileURL: targetURL, version: release.version))
                        return
                    }
                    try? FileManager.default.removeItem(at: targetURL)
                }
                self.pruneStaleIpasOnQueue(in: dir, keeping: release.ipaName)

                let existingMeta = self.loadPendingMetaOnQueue()
                let savedResumeData = self.loadResumeDataOnQueue()
                if let existingMeta,
                   existingMeta.matches(release),
                   let savedResumeData,
                   !savedResumeData.isEmpty {
                    resumeDataToUse = savedResumeData
                } else {
                    self.clearResumeDataOnQueue()
                    resumeDataToUse = nil
                }
                guard self.isCurrentGeneration(gen) else { return }
                try self.savePendingMetaOnQueue(meta)
            } catch {
                if self.isCurrentGeneration(gen) {
                    self.emit(.failed(CoreL10n.f("准备下载目录失败：%@", UpdateErrorGuide.formatRawError(error))))
                }
                return
            }

            let session = self.getSession()
            let task: URLSessionDownloadTask
            let usedResume: Bool
            if let resumeDataToUse {
                task = session.downloadTask(withResumeData: resumeDataToUse)
                usedResume = true
            } else {
                task = session.downloadTask(with: Self.makeDownloadRequest(url: release.ipaUrl, version: release.version))
                usedResume = false
            }

            self.lock.lock()
            if self.startGeneration != gen {
                self.cancelledTaskIDs.insert(task.taskIdentifier)
                self.lock.unlock()
                task.cancel()
                return
            }
            self.activeTask = task
            self.activeTaskID = task.taskIdentifier
            self.activeMeta = meta
            self.activeTaskUsedResumeData = usedResume
            self.activeTaskReceivedBytes = false
            self.lastProgressBucket = -1
            self.lock.unlock()
            task.resume()
        }
    }

    public func cancelDownload() {
        lock.lock()
        startGeneration &+= 1
        let gen = startGeneration
        let task = activeTask
        if let task {
            cancelledTaskIDs.insert(task.taskIdentifier)
        }
        activeTask = nil
        activeTaskID = nil
        activeMeta = nil
        activeTaskUsedResumeData = false
        activeTaskReceivedBytes = false
        lastProgressBucket = -1
        lock.unlock()

        task?.cancel()
        workQueue.async { [weak self] in
            guard let self else { return }
            guard self.isCurrentGeneration(gen) else { return }
            self.clearPendingMetaOnQueue()
            self.clearResumeDataOnQueue()
        }
        emit(.cancelled)
    }

    public func handleBackgroundSessionEvents(identifier: String, completionHandler: @escaping () -> Void) -> Bool {
        guard identifier == sessionIdentifier else { return false }
        lock.lock()
        backgroundCompletionHandler = completionHandler
        lock.unlock()
        _ = getSession()
        return true
    }

    public static func verifyFileSha256(at url: URL, expected: String) throws -> Bool {
        guard let normalized = AppUpdateChecker.normalizedValidSha256(expected) else {
            return false
        }
        let handle = try FileHandle(forReadingFrom: url)
        defer { try? handle.close() }
        var hasher = SHA256()
        while true {
            let chunk = try handle.read(upToCount: 65536) ?? Data()
            if chunk.isEmpty { break }
            hasher.update(data: chunk)
        }
        let actual = hasher.finalize().map { String(format: "%02x", $0) }.joined()
        return actual == normalized
    }

    public static func encodePendingMeta(_ meta: PendingDownloadMeta) throws -> Data {
        try JSONEncoder().encode(meta)
    }

    public static func decodePendingMeta(_ data: Data) throws -> PendingDownloadMeta {
        try JSONDecoder().decode(PendingDownloadMeta.self, from: data)
    }

    private static func makeDownloadRequest(url: URL, version: String) -> URLRequest {
        var request = URLRequest(url: url)
        request.timeoutInterval = 120
        request.setValue("DeskPeer-iOS/\(version)", forHTTPHeaderField: "User-Agent")
        request.setValue("identity", forHTTPHeaderField: "Accept-Encoding")
        return request
    }

    private func isCurrentGeneration(_ gen: UInt64) -> Bool {
        lock.lock()
        let current = startGeneration == gen
        lock.unlock()
        return current
    }

    private func emit(_ event: Event) {
        lock.lock()
        let handler = eventHandler
        lock.unlock()
        handler?(event)
    }

    private func updatesDirectoryOnQueue() throws -> URL {
        if let customUpdatesDirectory {
            var dir = customUpdatesDirectory
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            var values = URLResourceValues()
            values.isExcludedFromBackup = true
            try? dir.setResourceValues(values)
            return dir
        }
        return try AppUpdateChecker.defaultUpdatesDirectory()
    }

    private func pruneStaleIpasOnQueue(in dir: URL, keeping ipaName: String) {
        guard let entries = try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) else {
            return
        }
        for url in entries where url.pathExtension == "ipa" && url.lastPathComponent != ipaName {
            try? FileManager.default.removeItem(at: url)
        }
    }

    private func pendingMetaURLOnQueue() throws -> URL {
        try updatesDirectoryOnQueue().appendingPathComponent("pending-download.json")
    }

    private func resumeDataURLOnQueue() throws -> URL {
        try updatesDirectoryOnQueue().appendingPathComponent("resume-data.bin")
    }

    private func savePendingMetaOnQueue(_ meta: PendingDownloadMeta) throws {
        let data = try Self.encodePendingMeta(meta)
        try data.write(to: pendingMetaURLOnQueue(), options: .atomic)
    }

    private func loadPendingMetaOnQueue() -> PendingDownloadMeta? {
        guard let url = try? pendingMetaURLOnQueue(),
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        return try? Self.decodePendingMeta(data)
    }

    private func clearPendingMetaOnQueue() {
        if let url = try? pendingMetaURLOnQueue() {
            try? FileManager.default.removeItem(at: url)
        }
    }

    private func saveResumeDataOnQueue(_ data: Data) throws {
        try data.write(to: resumeDataURLOnQueue(), options: .atomic)
    }

    private func loadResumeDataOnQueue() -> Data? {
        guard let url = try? resumeDataURLOnQueue(),
              let data = try? Data(contentsOf: url),
              !data.isEmpty else {
            return nil
        }
        return data
    }

    private func clearResumeDataOnQueue() {
        if let url = try? resumeDataURLOnQueue() {
            try? FileManager.default.removeItem(at: url)
        }
    }

    private func retryFreshFromExpiredResumeOnQueue(
        oldTaskID: Int,
        generation: UInt64,
        meta: PendingDownloadMeta,
        freshURL: URL
    ) -> Bool {
        clearResumeDataOnQueue()
        let session = getSession()
        let freshTask = session.downloadTask(with: Self.makeDownloadRequest(url: freshURL, version: meta.version))

        lock.lock()
        if startGeneration != generation {
            cancelledTaskIDs.insert(freshTask.taskIdentifier)
            lock.unlock()
            freshTask.cancel()
            return false
        }
        supersededTaskIDs.insert(oldTaskID)
        activeTask = freshTask
        activeTaskID = freshTask.taskIdentifier
        activeMeta = meta
        activeTaskUsedResumeData = false
        activeTaskReceivedBytes = false
        lastProgressBucket = -1
        lock.unlock()

        freshTask.resume()
        return true
    }

    private func reportProgress(task: URLSessionTask, written: Int64, expectedTotal: Int64, markReceived: Bool) {
        if let http = task.response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            return
        }
        let taskID = task.taskIdentifier

        lock.lock()
        if cancelledTaskIDs.contains(taskID) || supersededTaskIDs.contains(taskID) {
            lock.unlock()
            return
        }
        let isCurrent = activeTaskID == nil || activeTaskID == taskID
        if !isCurrent {
            lock.unlock()
            return
        }
        if markReceived {
            activeTaskReceivedBytes = true
        }
        var expected = expectedTotal
        let needColdMeta = expected <= 0 && activeMeta == nil
        if expected <= 0, let cached = activeMeta {
            expected = cached.size
        }
        lock.unlock()

        if needColdMeta {
            let loaded = workQueue.sync { self.loadPendingMetaOnQueue() }
            lock.lock()
            if activeMeta == nil, let loaded {
                activeMeta = loaded
                expected = loaded.size
            }
            lock.unlock()
        }

        guard expected > 0 else { return }

        lock.lock()
        if cancelledTaskIDs.contains(taskID) || supersededTaskIDs.contains(taskID) || (activeTaskID != nil && activeTaskID != taskID) {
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
        let taskID = downloadTask.taskIdentifier
        lock.lock()
        let ignored = cancelledTaskIDs.contains(taskID) || supersededTaskIDs.contains(taskID)
        let isCurrent = !ignored && (activeTaskID == nil || activeTaskID == taskID)
        let usedResume = (activeTaskID == taskID) ? activeTaskUsedResumeData : false
        let receivedBytes = (activeTaskID == taskID) ? activeTaskReceivedBytes : false
        let cachedMeta = isCurrent ? activeMeta : nil
        let gen = startGeneration
        lock.unlock()
        guard isCurrent else { return }

        workQueue.sync {
            let meta = cachedMeta ?? self.loadPendingMetaOnQueue()

            if let http = downloadTask.response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
                try? FileManager.default.removeItem(at: location)
                if (http.statusCode == 403 || http.statusCode == 416),
                   usedResume,
                   !receivedBytes,
                   let meta,
                   let urlStr = meta.ipaUrl,
                   let freshURL = URL(string: urlStr) {
                    if self.retryFreshFromExpiredResumeOnQueue(
                        oldTaskID: taskID,
                        generation: gen,
                        meta: meta,
                        freshURL: freshURL
                    ) {
                        return
                    }
                }
                self.clearPendingMetaOnQueue()
                self.clearResumeDataOnQueue()
                self.clearActiveTaskIfMatching(taskID: taskID)
                self.emit(.failed(CoreL10n.f("下载安装包失败（HTTP %ld）。", http.statusCode)))
                return
            }

            // Fail closed: require valid pending metadata and 64-hex SHA-256 checksum.
            guard let meta,
                  let expectedHash = AppUpdateChecker.normalizedValidSha256(meta.sha256) else {
                try? FileManager.default.removeItem(at: location)
                self.clearPendingMetaOnQueue()
                self.clearResumeDataOnQueue()
                self.clearActiveTaskIfMatching(taskID: taskID)
                self.emit(.failed(AppUpdateError.checksumMismatch.localizedDescription))
                return
            }

            do {
                let dir = try self.updatesDirectoryOnQueue()
                guard let targetURL = AppUpdateChecker.resolveSafeUpdateFileURL(in: dir, fileName: meta.ipaName) else {
                    try? FileManager.default.removeItem(at: location)
                    self.clearPendingMetaOnQueue()
                    self.clearResumeDataOnQueue()
                    self.clearActiveTaskIfMatching(taskID: taskID)
                    self.emit(.failed(CoreL10n.t("安装包文件名无效。")))
                    return
                }
                let stagedURL = dir.appendingPathComponent(".staged-\(UUID().uuidString).ipa")
                try FileManager.default.moveItem(at: location, to: stagedURL)

                let valid = try Self.verifyFileSha256(at: stagedURL, expected: expectedHash)
                if !valid {
                    try? FileManager.default.removeItem(at: stagedURL)
                    self.clearPendingMetaOnQueue()
                    self.clearResumeDataOnQueue()
                    self.clearActiveTaskIfMatching(taskID: taskID)
                    self.emit(.failed(AppUpdateError.checksumMismatch.localizedDescription))
                    return
                }

                guard self.isCurrentGeneration(gen) else {
                    try? FileManager.default.removeItem(at: stagedURL)
                    return
                }

                try? FileManager.default.removeItem(at: targetURL)
                try FileManager.default.moveItem(at: stagedURL, to: targetURL)
                self.clearPendingMetaOnQueue()
                self.clearResumeDataOnQueue()
                self.clearActiveTaskIfMatching(taskID: taskID)
                self.emit(.completed(fileURL: targetURL, version: meta.version))
            } catch {
                try? FileManager.default.removeItem(at: location)
                self.clearPendingMetaOnQueue()
                self.clearResumeDataOnQueue()
                self.clearActiveTaskIfMatching(taskID: taskID)
                self.emit(.failed(CoreL10n.f("保存或校验安装包失败：%@", UpdateErrorGuide.formatRawError(error))))
            }
        }
    }

    public func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didCompleteWithError error: Error?
    ) {
        let taskID = task.taskIdentifier
        lock.lock()
        let wasCancelled = cancelledTaskIDs.remove(taskID) != nil
        let wasSuperseded = supersededTaskIDs.remove(taskID) != nil
        let isCurrent = !wasCancelled && !wasSuperseded && (activeTaskID == nil || activeTaskID == taskID)
        let usedResumeData = isCurrent ? activeTaskUsedResumeData : false
        let receivedBytes = isCurrent ? activeTaskReceivedBytes : false
        let cachedMeta = isCurrent ? activeMeta : nil
        let gen = startGeneration
        if activeTaskID == taskID {
            activeTask = nil
            activeTaskID = nil
            activeTaskUsedResumeData = false
            activeTaskReceivedBytes = false
        }
        lock.unlock()

        if wasCancelled || wasSuperseded {
            return
        }
        guard isCurrent, let error else { return }

        workQueue.sync {
            guard self.isCurrentGeneration(gen) else { return }

            let nsError = error as NSError
            let resumeData = nsError.userInfo[NSURLSessionDownloadTaskResumeData] as? Data

            if nsError.domain == NSURLErrorDomain && nsError.code == NSURLErrorCancelled {
                if let resumeData, !resumeData.isEmpty {
                    try? self.saveResumeDataOnQueue(resumeData)
                    self.emit(.failed(CoreL10n.t("下载已中断，点击可断点续传。")))
                } else {
                    self.emit(.cancelled)
                }
                return
            }

            if let http = task.response as? HTTPURLResponse,
               (http.statusCode == 403 || http.statusCode == 416),
               usedResumeData,
               !receivedBytes,
               let meta = cachedMeta ?? self.loadPendingMetaOnQueue(),
               let urlStr = meta.ipaUrl,
               let freshURL = URL(string: urlStr) {
                if self.retryFreshFromExpiredResumeOnQueue(
                    oldTaskID: taskID,
                    generation: gen,
                    meta: meta,
                    freshURL: freshURL
                ) {
                    return
                }
            }

            if let resumeData, !resumeData.isEmpty {
                try? self.saveResumeDataOnQueue(resumeData)
            } else if usedResumeData && !receivedBytes {
                self.clearResumeDataOnQueue()
            }
            self.emit(.failed(CoreL10n.f("下载安装包失败：%@", UpdateErrorGuide.formatRawError(error))))
        }
    }

    private func clearActiveTaskIfMatching(taskID: Int) {
        lock.lock()
        if activeTaskID == taskID {
            activeTask = nil
            activeTaskID = nil
            activeMeta = nil
            activeTaskUsedResumeData = false
            activeTaskReceivedBytes = false
        }
        lock.unlock()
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
