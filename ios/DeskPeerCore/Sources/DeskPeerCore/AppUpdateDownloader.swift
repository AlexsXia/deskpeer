import Foundation

extension AppUpdateChecker {
    public struct PartMeta: Codable, Equatable, Sendable {
        public let url: String
        public let sha256: String?
        public let totalSize: Int64
        public let etag: String?
        public let lastModified: String?

        public init(url: String, sha256: String?, totalSize: Int64, etag: String? = nil, lastModified: String? = nil) {
            self.url = url
            self.sha256 = sha256
            self.totalSize = totalSize
            self.etag = etag
            self.lastModified = lastModified
        }
    }

    public static func isSafeUpdateFileName(_ name: String) -> Bool {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed == name else { return false }
        guard name != ".", name != ".." else { return false }
        if name.contains("/") || name.contains("\\") || name.contains("..") || name.contains("\0") {
            return false
        }
        return true
    }

    public static func resolveSafeUpdateFileURL(in updatesDir: URL, fileName: String) -> URL? {
        guard isSafeUpdateFileName(fileName) else { return nil }
        let base = updatesDir.standardizedFileURL.resolvingSymlinksInPath()
        let candidate = base.appendingPathComponent(fileName, isDirectory: false).standardizedFileURL
        guard candidate.deletingLastPathComponent() == base,
              candidate.lastPathComponent == fileName else {
            return nil
        }
        return candidate
    }

    public static func defaultUpdatesDirectory() throws -> URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        var dir = base.appendingPathComponent("deskpeer-updates", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? dir.setResourceValues(values)
        return dir
    }

    public static func isStrongETag(_ etag: String?) -> Bool {
        guard let trimmed = etag?.trimmingCharacters(in: .whitespacesAndNewlines),
              trimmed.count >= 2 else {
            return false
        }
        if trimmed.hasPrefix("W/") || trimmed.hasPrefix("w/") {
            return false
        }
        return trimmed.hasPrefix("\"") && trimmed.hasSuffix("\"")
    }

    static func strongETagsConflict(_ cached: String?, _ resp: String?) -> Bool {
        guard isStrongETag(cached), isStrongETag(resp),
              let c = cached?.trimmingCharacters(in: .whitespacesAndNewlines),
              let r = resp?.trimmingCharacters(in: .whitespacesAndNewlines) else {
            return false
        }
        return c != r
    }

    static func trimmedNonEmpty(_ value: String?) -> String? {
        guard let trimmed = value?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    static func isCancellationError(_ error: Error) -> Bool {
        if Task.isCancelled || error is CancellationError {
            return true
        }
        if let urlErr = error as? URLError, urlErr.code == .cancelled {
            return true
        }
        let nsErr = error as NSError
        return nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled
    }

    public static func parseContentRange(_ header: String?) -> (start: Int64, end: Int64, total: Int64)? {
        guard let raw = header?.trimmingCharacters(in: .whitespacesAndNewlines),
              raw.count > 6,
              raw.prefix(6).lowercased() == "bytes " else {
            return nil
        }
        let spec = String(raw.dropFirst(6)).trimmingCharacters(in: .whitespacesAndNewlines)
        let slashParts = spec.split(separator: "/", maxSplits: 1, omittingEmptySubsequences: false)
        guard slashParts.count == 2 else { return nil }
        let rangePart = String(slashParts[0]).trimmingCharacters(in: .whitespacesAndNewlines)
        let totalPart = String(slashParts[1]).trimmingCharacters(in: .whitespacesAndNewlines)

        let total: Int64
        if totalPart == "*" {
            total = -1
        } else if let parsedTotal = Int64(totalPart), parsedTotal >= 0 {
            total = parsedTotal
        } else {
            return nil
        }

        if rangePart == "*" {
            guard total >= 0 else { return nil }
            return (-1, -1, total)
        }
        let dashParts = rangePart.split(separator: "-", maxSplits: 1, omittingEmptySubsequences: false)
        guard dashParts.count == 2,
              let start = Int64(String(dashParts[0]).trimmingCharacters(in: .whitespacesAndNewlines)),
              let end = Int64(String(dashParts[1]).trimmingCharacters(in: .whitespacesAndNewlines)),
              start >= 0,
              end >= start,
              end < Int64.max else {
            return nil
        }
        if total >= 0 && (total == 0 || end >= total) {
            return nil
        }
        return (start, end, total)
    }

    public func downloadIpa(
        _ release: AppReleaseInfo,
        updatesDirectory: URL? = nil,
        maxAutoRetries: Int = 3,
        retryBackoffMs: [UInt64] = [500, 1500, 3000],
        maxBytes: Int64 = AppUpdateChecker.defaultMaxUpdateBytes,
        onProgress: @escaping @Sendable (Double) -> Void
    ) async throws -> URL {
        // Fail closed: never download or accept an IPA without a valid 64-hex SHA-256 checksum.
        guard let expectedSha256 = Self.normalizedValidSha256(release.sha256) else {
            throw AppUpdateError.checksumMismatch
        }
        let hardCap = max(Int64(1), min(maxBytes, Self.defaultMaxUpdateBytes))
        if release.size > hardCap {
            throw AppUpdateError.downloadFailed("安装包体积超过允许上限。")
        }

        var updatesDir: URL
        if let updatesDirectory {
            updatesDir = updatesDirectory
            try FileManager.default.createDirectory(at: updatesDir, withIntermediateDirectories: true)
            var values = URLResourceValues()
            values.isExcludedFromBackup = true
            try? updatesDir.setResourceValues(values)
        } else {
            updatesDir = try Self.defaultUpdatesDirectory()
        }

        guard let targetURL = Self.resolveSafeUpdateFileURL(in: updatesDir, fileName: release.ipaName),
              let partURL = Self.resolveSafeUpdateFileURL(in: updatesDir, fileName: "\(release.ipaName).part"),
              let metaURL = Self.resolveSafeUpdateFileURL(in: updatesDir, fileName: "\(release.ipaName).part.meta") else {
            throw AppUpdateError.downloadFailed("安装包文件名无效。")
        }

        func clearPartAndMeta() {
            try? FileManager.default.removeItem(at: partURL)
            try? FileManager.default.removeItem(at: metaURL)
        }

        func readPartMeta() -> PartMeta? {
            guard let data = try? Data(contentsOf: metaURL) else { return nil }
            return try? JSONDecoder().decode(PartMeta.self, from: data)
        }

        func writePartMeta(_ meta: PartMeta) {
            if let data = try? JSONEncoder().encode(meta) {
                try? data.write(to: metaURL, options: .atomic)
            }
        }

        func inspectExistingBytes() -> (Int64, PartMeta?) {
            guard let meta = readPartMeta(),
                  meta.url == release.ipaUrl.absoluteString,
                  Self.normalizedValidSha256(meta.sha256) == expectedSha256,
                  let attrs = try? FileManager.default.attributesOfItem(atPath: partURL.path),
                  (attrs[.type] as? FileAttributeType) == .typeRegular,
                  let size = (attrs[.size] as? NSNumber)?.int64Value,
                  size > 0,
                  size <= hardCap else {
                clearPartAndMeta()
                return (0, nil)
            }
            let limit = release.size > 0 ? release.size : meta.totalSize
            if limit > hardCap || (limit > 0 && size > limit) {
                clearPartAndMeta()
                return (0, nil)
            }
            return (size, meta)
        }

        if FileManager.default.fileExists(atPath: targetURL.path) {
            if (try? BackgroundIpaDownloader.verifyFileSha256(at: targetURL, expected: expectedSha256)) == true {
                clearPartAndMeta()
                onProgress(1.0)
                return targetURL
            }
            try? FileManager.default.removeItem(at: targetURL)
        }

        var (existingBytes, meta) = inspectExistingBytes()
        let knownTotal = release.size > 0 ? release.size : (meta?.totalSize ?? 0)
        if existingBytes > 0 && knownTotal > 0 && existingBytes == knownTotal {
            let valid = (try? BackgroundIpaDownloader.verifyFileSha256(at: partURL, expected: expectedSha256)) ?? false
            if valid {
                try? FileManager.default.removeItem(at: targetURL)
                try FileManager.default.moveItem(at: partURL, to: targetURL)
                clearPartAndMeta()
                onProgress(1.0)
                return targetURL
            }
            // Auto-recover corrupt 100%-sized local .part by clearing and downloading fresh once.
            clearPartAndMeta()
            existingBytes = 0
            meta = nil
        }

        let retriesAllowed = max(0, maxAutoRetries)
        var attempt = 0
        var fallbacks = 0
        var subRangeChunks = 0

        while true {
            do {
                try Task.checkCancellation()
            } catch {
                clearPartAndMeta()
                throw CancellationError()
            }

            var req = URLRequest(url: release.ipaUrl)
            req.timeoutInterval = 120
            req.setValue("DeskPeer-iOS/\(release.version)", forHTTPHeaderField: "User-Agent")
            req.setValue("identity", forHTTPHeaderField: "Accept-Encoding")
            if existingBytes > 0 {
                req.setValue("bytes=\(existingBytes)-", forHTTPHeaderField: "Range")
                if let etag = Self.trimmedNonEmpty(meta?.etag), Self.isStrongETag(etag) {
                    req.setValue(etag, forHTTPHeaderField: "If-Range")
                } else if let lastMod = Self.trimmedNonEmpty(meta?.lastModified) {
                    req.setValue(lastMod, forHTTPHeaderField: "If-Range")
                }
            }

            do {
                let (bytes, response) = try await urlSession.bytes(for: req)
                guard let http = response as? HTTPURLResponse else {
                    throw AppUpdateError.downloadFailed("下载安装包失败：无效响应。")
                }

                var append = false
                var initialBytes: Int64 = 0
                var expectedBytes: Int64 = 0
                var rangeEnd: Int64 = -1

                switch http.statusCode {
                case 206:
                    let respETag = Self.trimmedNonEmpty(http.value(forHTTPHeaderField: "ETag"))
                    let parsed = Self.parseContentRange(http.value(forHTTPHeaderField: "Content-Range"))
                    var computedExpected: Int64 = 0
                    var overflowed = false
                    if let parsed {
                        if parsed.total > 0 {
                            computedExpected = parsed.total
                        } else if response.expectedContentLength > 0 {
                            let (sum, ovf) = existingBytes.addingReportingOverflow(response.expectedContentLength)
                            overflowed = ovf
                            computedExpected = sum
                        } else if release.size > 0 {
                            computedExpected = release.size
                        } else {
                            computedExpected = meta?.totalSize ?? 0
                        }
                    }

                    let invalid206: Bool = {
                        guard existingBytes > 0, let parsed, parsed.start == existingBytes else { return true }
                        if overflowed || Self.strongETagsConflict(meta?.etag, respETag) { return true }
                        if release.size > 0 && computedExpected > 0 && computedExpected != release.size { return true }
                        if let cachedTotal = meta?.totalSize, cachedTotal > 0, computedExpected > 0, computedExpected != cachedTotal { return true }
                        if computedExpected > 0 && parsed.end >= computedExpected { return true }
                        return false
                    }()

                    if invalid206 {
                        clearPartAndMeta()
                        existingBytes = 0
                        meta = nil
                        if fallbacks < 1 {
                            fallbacks += 1
                            continue
                        }
                        throw AppUpdateError.downloadFailed("下载安装包失败（HTTP 206 Range 校验失败）。")
                    }
                    guard let parsed else {
                        throw AppUpdateError.downloadFailed("下载安装包失败（HTTP 206 Range 校验失败）。")
                    }
                    if computedExpected > hardCap || parsed.end >= hardCap {
                        clearPartAndMeta()
                        throw AppUpdateError.downloadFailed("安装包体积超过允许上限。")
                    }

                    append = true
                    initialBytes = existingBytes
                    expectedBytes = computedExpected
                    rangeEnd = parsed.end
                    let newMeta = PartMeta(
                        url: release.ipaUrl.absoluteString,
                        sha256: expectedSha256,
                        totalSize: expectedBytes,
                        etag: respETag ?? meta?.etag,
                        lastModified: Self.trimmedNonEmpty(http.value(forHTTPHeaderField: "Last-Modified")) ?? meta?.lastModified
                    )
                    writePartMeta(newMeta)
                    meta = newMeta

                case 200:
                    let total = response.expectedContentLength > 0 ? response.expectedContentLength : release.size
                    if total > hardCap {
                        clearPartAndMeta()
                        throw AppUpdateError.downloadFailed("安装包体积超过允许上限。")
                    }
                    clearPartAndMeta()
                    existingBytes = 0
                    append = false
                    initialBytes = 0
                    expectedBytes = total
                    rangeEnd = -1
                    let newMeta = PartMeta(
                        url: release.ipaUrl.absoluteString,
                        sha256: expectedSha256,
                        totalSize: expectedBytes,
                        etag: Self.trimmedNonEmpty(http.value(forHTTPHeaderField: "ETag")),
                        lastModified: Self.trimmedNonEmpty(http.value(forHTTPHeaderField: "Last-Modified"))
                    )
                    writePartMeta(newMeta)
                    meta = newMeta

                case 416:
                    let parsed = Self.parseContentRange(http.value(forHTTPHeaderField: "Content-Range"))
                    if let parsed,
                       parsed.start == -1,
                       parsed.total > 0,
                       existingBytes == parsed.total,
                       (release.size <= 0 || parsed.total == release.size),
                       parsed.total <= hardCap {
                        let valid = (try? BackgroundIpaDownloader.verifyFileSha256(at: partURL, expected: expectedSha256)) ?? false
                        if valid {
                            try? FileManager.default.removeItem(at: targetURL)
                            try FileManager.default.moveItem(at: partURL, to: targetURL)
                            clearPartAndMeta()
                            onProgress(1.0)
                            return targetURL
                        }
                        clearPartAndMeta()
                        existingBytes = 0
                        meta = nil
                        if fallbacks < 1 {
                            fallbacks += 1
                            continue
                        }
                        throw AppUpdateError.checksumMismatch
                    }
                    clearPartAndMeta()
                    existingBytes = 0
                    meta = nil
                    if fallbacks < 1 {
                        fallbacks += 1
                        continue
                    }
                    throw AppUpdateError.downloadFailed("下载安装包失败（HTTP 416）。")

                case 404, 410:
                    clearPartAndMeta()
                    throw AppUpdateError.downloadFailed("下载安装包失败（HTTP \(http.statusCode)）。")

                case 429, 500...599:
                    throw NSError(domain: NSURLErrorDomain, code: NSURLErrorBadServerResponse, userInfo: [
                        NSLocalizedDescriptionKey: "HTTP \(http.statusCode)"
                    ])

                default:
                    throw AppUpdateError.downloadFailed("下载安装包失败（HTTP \(http.statusCode)）。")
                }

                let handle: FileHandle
                if append {
                    guard let attrs = try? FileManager.default.attributesOfItem(atPath: partURL.path),
                          (attrs[.type] as? FileAttributeType) == .typeRegular,
                          let currentSize = (attrs[.size] as? NSNumber)?.int64Value,
                          currentSize >= initialBytes else {
                        clearPartAndMeta()
                        existingBytes = 0
                        meta = nil
                        throw URLError(.cannotOpenFile)
                    }
                    handle = try FileHandle(forWritingTo: partURL)
                    if currentSize > initialBytes {
                        try handle.truncate(atOffset: UInt64(initialBytes))
                    }
                    try handle.seek(toOffset: UInt64(initialBytes))
                } else {
                    FileManager.default.createFile(atPath: partURL.path, contents: nil)
                    handle = try FileHandle(forWritingTo: partURL)
                    try handle.truncate(atOffset: 0)
                    try handle.seek(toOffset: 0)
                }

                var received = initialBytes
                var lastBucket = -1
                var handleClosed = false
                defer {
                    if !handleClosed {
                        try? handle.close()
                    }
                }
                if append && expectedBytes > 0 {
                    let initialProgress = min(1.0, max(0.0, Double(received) / Double(expectedBytes)))
                    lastBucket = Int(initialProgress * 100.0)
                    onProgress(initialProgress)
                }

                var streamLimit = expectedBytes > 0 ? min(expectedBytes, hardCap) : hardCap
                if rangeEnd >= 0 && rangeEnd + 1 < streamLimit {
                    streamLimit = rangeEnd + 1
                }

                var buffer = Data()
                buffer.reserveCapacity(65536)
                do {
                    for try await byte in bytes {
                        try Task.checkCancellation()
                        buffer.append(byte)
                        if received + Int64(buffer.count) > streamLimit {
                            try? handle.close()
                            handleClosed = true
                            clearPartAndMeta()
                            throw AppUpdateError.downloadFailed("下载安装包超过允许的大小上限。")
                        }
                        if buffer.count >= 65536 {
                            try handle.write(contentsOf: buffer)
                            received += Int64(buffer.count)
                            buffer.removeAll(keepingCapacity: true)
                            if expectedBytes > 0 {
                                let progress = min(1.0, max(0.0, Double(received) / Double(expectedBytes)))
                                let bucket = Int(progress * 100.0)
                                if bucket != lastBucket {
                                    lastBucket = bucket
                                    onProgress(progress)
                                }
                            }
                        }
                    }
                } catch {
                    if !Self.isCancellationError(error), !(error is AppUpdateError), !buffer.isEmpty {
                        try? handle.write(contentsOf: buffer)
                        try? handle.synchronize()
                        buffer.removeAll()
                    }
                    throw error
                }
                if !buffer.isEmpty {
                    if received + Int64(buffer.count) > streamLimit {
                        try? handle.close()
                        handleClosed = true
                        clearPartAndMeta()
                        throw AppUpdateError.downloadFailed("下载安装包超过允许的大小上限。")
                    }
                    try handle.write(contentsOf: buffer)
                    received += Int64(buffer.count)
                    buffer.removeAll()
                }
                try handle.synchronize()
                try handle.close()
                handleClosed = true

                if rangeEnd >= 0 && expectedBytes > 0 && received == rangeEnd + 1 && received < expectedBytes {
                    subRangeChunks += 1
                    if subRangeChunks > Self.maxSubRangeChunks {
                        clearPartAndMeta()
                        throw AppUpdateError.downloadFailed("下载安装包失败（206 分段数超限）。")
                    }
                    existingBytes = received
                    continue
                }

                if expectedBytes > 0 && received < expectedBytes {
                    throw URLError(.networkConnectionLost)
                }

                let valid = try BackgroundIpaDownloader.verifyFileSha256(at: partURL, expected: expectedSha256)
                if !valid {
                    clearPartAndMeta()
                    throw AppUpdateError.checksumMismatch
                }

                try? FileManager.default.removeItem(at: targetURL)
                try FileManager.default.moveItem(at: partURL, to: targetURL)
                clearPartAndMeta()
                onProgress(1.0)
                return targetURL
            } catch let err as AppUpdateError {
                throw err
            } catch where Self.isCancellationError(error) {
                clearPartAndMeta()
                throw CancellationError()
            } catch {
                (existingBytes, meta) = inspectExistingBytes()
                if attempt >= retriesAllowed {
                    throw AppUpdateError.downloadFailed("下载安装包失败：\(error.localizedDescription)")
                }
                let delayMs: UInt64 = retryBackoffMs.isEmpty ? 1500 : retryBackoffMs[min(attempt, retryBackoffMs.count - 1)]
                attempt += 1
                do {
                    try await Task.sleep(nanoseconds: delayMs * 1_000_000)
                } catch {
                    clearPartAndMeta()
                    throw CancellationError()
                }
            }
        }
    }
}
