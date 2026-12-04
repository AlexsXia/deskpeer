import CryptoKit
import Foundation

public struct AppReleaseInfo: Equatable, Sendable {
    public let version: String
    public let tag: String
    public let ipaName: String
    public let ipaUrl: URL
    public let releaseUrl: URL?
    public let size: Int64
    public let sha256: String?
    public let releaseNotes: String

    public init(
        version: String,
        tag: String,
        ipaName: String,
        ipaUrl: URL,
        releaseUrl: URL? = nil,
        size: Int64 = 0,
        sha256: String? = nil,
        releaseNotes: String = ""
    ) {
        self.version = version
        self.tag = tag
        self.ipaName = ipaName
        self.ipaUrl = ipaUrl
        self.releaseUrl = releaseUrl
        self.size = size
        self.sha256 = sha256
        self.releaseNotes = releaseNotes
    }
}

public enum AppUpdateError: Error, LocalizedError, Equatable, Sendable {
    case network(String)
    case noRelease
    case checksumMismatch
    case downloadFailed(String)

    public var errorDescription: String? {
        switch self {
        case .network(let detail):
            return detail.isEmpty ? "检查或下载更新失败，请检查网络。" : detail
        case .noRelease:
            return "未找到可用的 iOS 发布包。"
        case .checksumMismatch:
            return "安装包校验和不一致，已取消打开。"
        case .downloadFailed(let detail):
            return detail.isEmpty ? "下载安装包失败。" : detail
        }
    }
}

public struct AppUpdateChecker: Sendable {
    public static let defaultRepo = "Syngnat/deskpeer"

    private let repo: String
    private let urlSession: URLSession

    public init(repo: String = AppUpdateChecker.defaultRepo, urlSession: URLSession = .shared) {
        self.repo = repo
        self.urlSession = urlSession
    }

    public static func compareVersions(_ left: String, _ right: String) -> Int {
        let a = versionParts(left)
        let b = versionParts(right)
        let count = max(a.count, b.count)
        for idx in 0..<count {
            let av = idx < a.count ? a[idx] : 0
            let bv = idx < b.count ? b[idx] : 0
            if av < bv { return -1 }
            if av > bv { return 1 }
        }
        return 0
    }

    private static func versionParts(_ raw: String) -> [Int] {
        var cleaned = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if cleaned.hasPrefix("v") || cleaned.hasPrefix("V") {
            cleaned.removeFirst()
        }
        if let plus = cleaned.firstIndex(of: "+") {
            cleaned = String(cleaned[..<plus])
        }
        return cleaned
            .split(whereSeparator: { $0 == "." || $0 == "-" })
            .map { Int($0) ?? 0 }
    }

    public static func currentLocaleIdentifier() -> String {
        Locale.preferredLanguages.first ?? Locale.current.identifier
    }

    private static func parseMarkdownHeading(_ trimmedLine: String) -> String? {
        guard trimmedLine.hasPrefix("##") else { return nil }
        let rest = trimmedLine.drop(while: { $0 == "#" })
        guard rest.count < trimmedLine.count, let first = rest.first, first == " " || first == "\t" else {
            return nil
        }
        return String(rest).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func classifyReleaseNotesHeading(_ title: String) -> String {
        switch title.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "中文", "简体中文", "中文说明", "更新说明", "zh", "zh-cn", "zh-hans":
            return "zh"
        case "english", "en", "en-us":
            return "en"
        default:
            return ""
        }
    }

    private static func isDownloadsHeading(_ title: String) -> Bool {
        switch title.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "downloads", "download", "下载", "安装包下载":
            return true
        default:
            return false
        }
    }

    private static func stripDownloadsSection(_ normalized: String) -> String {
        var kept: [String] = []
        var skipping = false
        for raw in normalized.components(separatedBy: "\n") {
            let trimmed = raw.trimmingCharacters(in: .whitespaces)
            if let heading = parseMarkdownHeading(trimmed) {
                if isDownloadsHeading(heading) {
                    skipping = true
                    continue
                }
                skipping = false
            }
            if !skipping {
                kept.append(raw)
            }
        }
        return kept.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public static func selectLocalizedReleaseNotes(_ raw: String, locale: String = AppUpdateChecker.currentLocaleIdentifier()) -> String {
        let normalized = raw
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if normalized.isEmpty {
            return ""
        }

        var zhLines: [String] = []
        var enLines: [String] = []
        var hasZh = false
        var hasEn = false
        var section = ""

        for line in normalized.components(separatedBy: "\n") {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if let heading = parseMarkdownHeading(trimmed) {
                switch classifyReleaseNotesHeading(heading) {
                case "zh":
                    section = "zh"
                    hasZh = true
                case "en":
                    section = "en"
                    hasEn = true
                default:
                    section = ""
                }
                continue
            }
            switch section {
            case "zh":
                zhLines.append(line)
            case "en":
                enLines.append(line)
            default:
                break
            }
        }

        if !hasZh && !hasEn {
            return stripDownloadsSection(normalized)
        }

        let zhBody = zhLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
        let enBody = enLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
        let preferZh = locale.trimmingCharacters(in: .whitespacesAndNewlines).lowercased().hasPrefix("zh")
        if preferZh {
            if !zhBody.isEmpty { return zhBody }
            if !enBody.isEmpty { return enBody }
            return ""
        }
        if !enBody.isEmpty { return enBody }
        if !zhBody.isEmpty { return zhBody }
        return ""
    }

    public static func formatReleaseNotes(_ raw: String, locale: String = AppUpdateChecker.currentLocaleIdentifier()) -> String {
        let localized = selectLocalizedReleaseNotes(raw, locale: locale)
        if localized.isEmpty {
            return ""
        }

        let headingRegex = try? NSRegularExpression(pattern: "^#{1,6}\\s+", options: [])
        let bulletRegex = try? NSRegularExpression(pattern: "^[-*]\\s+", options: [])
        let linkRegex = try? NSRegularExpression(pattern: "\\[([^\\]]+)\\]\\(([^)]+)\\)", options: [])

        let lines = localized.components(separatedBy: "\n").map { rawLine -> String in
            let trimmedRight = rawLine.replacingOccurrences(of: "\\s+$", with: "", options: .regularExpression)
            let trimmedStart = trimmedRight.drop(while: { $0 == " " || $0 == "\t" })
            let hasIndent = trimmedStart.startIndex > trimmedRight.startIndex
            var content = String(trimmedStart)

            if let headingRegex {
                let range = NSRange(content.startIndex..<content.endIndex, in: content)
                content = headingRegex.stringByReplacingMatches(in: content, options: [], range: range, withTemplate: "")
            }
            if let bulletRegex {
                let range = NSRange(content.startIndex..<content.endIndex, in: content)
                content = bulletRegex.stringByReplacingMatches(in: content, options: [], range: range, withTemplate: "• ")
            }
            if let linkRegex {
                let range = NSRange(content.startIndex..<content.endIndex, in: content)
                content = linkRegex.stringByReplacingMatches(in: content, options: [], range: range, withTemplate: "$1")
            }
            content = content
                .replacingOccurrences(of: "**", with: "")
                .replacingOccurrences(of: "__", with: "")
                .replacingOccurrences(of: "`", with: "")

            if hasIndent && !content.trimmingCharacters(in: .whitespaces).isEmpty {
                return "  " + content
            }
            return content
        }

        var collapsed: [String] = []
        var blankRun = 0
        for line in lines {
            if line.trimmingCharacters(in: .whitespaces).isEmpty {
                blankRun += 1
                if blankRun <= 1 {
                    collapsed.append("")
                }
            } else {
                blankRun = 0
                collapsed.append(line)
            }
        }
        return collapsed.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public static func parseSha256Sums(_ text: String, assetName: String) -> String? {
        for rawLine in text.split(whereSeparator: \.isNewline) {
            let trimmed = rawLine.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty { continue }
            let parts = trimmed.split(maxSplits: 1, omittingEmptySubsequences: true, whereSeparator: { $0 == " " || $0 == "\t" })
            guard parts.count == 2 else { continue }
            let hash = parts[0].lowercased()
            let file = parts[1].drop(while: { $0 == "*" })
            if String(file) == assetName && isValidSha256(hash) {
                return hash
            }
        }
        return nil
    }

    public static func selectLatestIosRelease(
        from data: Data,
        currentVersion: String,
        locale: String = AppUpdateChecker.currentLocaleIdentifier()
    ) throws -> AppReleaseInfo? {
        let candidate = try selectLatestReleaseCandidate(from: data, currentVersion: currentVersion, locale: locale)
        return candidate?.info
    }

    private struct ReleaseCandidate {
        let info: AppReleaseInfo
        let checksumSumsUrl: URL?
    }

    private static func selectLatestReleaseCandidate(
        from data: Data,
        currentVersion: String,
        locale: String = AppUpdateChecker.currentLocaleIdentifier()
    ) throws -> ReleaseCandidate? {
        let releases = try JSONDecoder().decode([GitHubRelease].self, from: data)
        let eligible: [(release: GitHubRelease, version: String, ipa: GitHubAsset, ipaUrl: URL)] = releases.compactMap { release in
            guard !(release.draft ?? false),
                  !(release.prerelease ?? false),
                  release.tagName.hasPrefix("v") else {
                return nil
            }
            let assets = release.assets ?? []
            guard let ipa = selectIosIpaAsset(from: assets),
                  let ipaUrl = URL(string: ipa.browserDownloadUrl) else {
                return nil
            }
            let ver = String(release.tagName.dropFirst())
            return (release, ver, ipa, ipaUrl)
        }
        guard let latest = eligible.max(by: { compareVersions($0.version, $1.version) < 0 }) else {
            throw AppUpdateError.noRelease
        }
        if compareVersions(latest.version, currentVersion) <= 0 {
            return nil
        }

        let releaseUrl = latest.release.htmlUrl.flatMap { URL(string: $0) }
        let digest = extractSha256(from: latest.ipa.digest)
        let sumsUrl = (latest.release.assets ?? [])
            .first(where: { $0.name == "SHA256SUMS" })
            .flatMap { URL(string: $0.browserDownloadUrl) }

        let info = AppReleaseInfo(
            version: latest.version,
            tag: latest.release.tagName,
            ipaName: latest.ipa.name,
            ipaUrl: latest.ipaUrl,
            releaseUrl: releaseUrl,
            size: latest.ipa.size ?? 0,
            sha256: digest,
            releaseNotes: formatReleaseNotes(latest.release.body ?? "", locale: locale)
        )
        return ReleaseCandidate(info: info, checksumSumsUrl: sumsUrl)
    }

    private static func selectIosIpaAsset(from assets: [GitHubAsset]) -> GitHubAsset? {
        if let preferred = assets.first(where: { $0.name.hasPrefix("deskpeer-ios-") && $0.name.hasSuffix(".ipa") }) {
            return preferred
        }
        return assets.first(where: { $0.name.hasSuffix(".ipa") })
    }

    private static func extractSha256(from raw: String?) -> String? {
        guard let raw else { return nil }
        let lowered = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let hex = lowered.hasPrefix("sha256:") ? String(lowered.dropFirst(7)) : lowered
        return isValidSha256(hex) ? hex : nil
    }

    private static func isValidSha256(_ hex: String) -> Bool {
        guard hex.count == 64 else { return false }
        return hex.unicodeScalars.allSatisfy {
            ($0.value >= 48 && $0.value <= 57) || ($0.value >= 97 && $0.value <= 102)
        }
    }

    public func checkForUpdate(
        currentVersion: String,
        locale: String = AppUpdateChecker.currentLocaleIdentifier()
    ) async throws -> AppReleaseInfo? {
        guard let url = URL(string: "https://api.github.com/repos/\(repo)/releases?per_page=30") else {
            throw AppUpdateError.network("更新源地址无效。")
        }
        var req = URLRequest(url: url)
        req.timeoutInterval = 20
        req.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        req.setValue("2022-11-28", forHTTPHeaderField: "X-GitHub-Api-Version")
        req.setValue("DeskPeer-iOS/\(currentVersion)", forHTTPHeaderField: "User-Agent")

        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await urlSession.data(for: req)
        } catch {
            throw AppUpdateError.network("无法连接更新服务器：\(error.localizedDescription)")
        }
        if let http = response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            throw AppUpdateError.network("检查更新失败（HTTP \(http.statusCode)）。")
        }

        guard let candidate = try Self.selectLatestReleaseCandidate(from: data, currentVersion: currentVersion, locale: locale) else {
            return nil
        }

        if candidate.info.sha256 == nil, let sumsUrl = candidate.checksumSumsUrl {
            if let resolvedHash = try? await fetchChecksum(url: sumsUrl, assetName: candidate.info.ipaName, currentVersion: currentVersion) {
                return AppReleaseInfo(
                    version: candidate.info.version,
                    tag: candidate.info.tag,
                    ipaName: candidate.info.ipaName,
                    ipaUrl: candidate.info.ipaUrl,
                    releaseUrl: candidate.info.releaseUrl,
                    size: candidate.info.size,
                    sha256: resolvedHash,
                    releaseNotes: candidate.info.releaseNotes
                )
            }
        }
        return candidate.info
    }

    private func fetchChecksum(url: URL, assetName: String, currentVersion: String) async throws -> String? {
        var req = URLRequest(url: url)
        req.timeoutInterval = 15
        req.setValue("DeskPeer-iOS/\(currentVersion)", forHTTPHeaderField: "User-Agent")
        let (data, response) = try await urlSession.data(for: req)
        if let http = response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
            return nil
        }
        guard let text = String(data: data, encoding: .utf8) else { return nil }
        return Self.parseSha256Sums(text, assetName: assetName)
    }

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
              end >= start else {
            return nil
        }
        return (start, end, total)
    }

    public func downloadIpa(
        _ release: AppReleaseInfo,
        updatesDirectory: URL? = nil,
        maxAutoRetries: Int = 3,
        retryBackoffMs: [UInt64] = [500, 1500, 3000],
        onProgress: @escaping @Sendable (Double) -> Void
    ) async throws -> URL {
        let updatesDir = updatesDirectory ?? FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-updates", isDirectory: true)
        try FileManager.default.createDirectory(at: updatesDir, withIntermediateDirectories: true)

        let targetURL = updatesDir.appendingPathComponent(release.ipaName)
        let partURL = updatesDir.appendingPathComponent("\(release.ipaName).part")
        let metaURL = updatesDir.appendingPathComponent("\(release.ipaName).part.meta")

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
                  meta.sha256?.lowercased() == release.sha256?.lowercased(),
                  let attrs = try? FileManager.default.attributesOfItem(atPath: partURL.path),
                  let size = (attrs[.size] as? NSNumber)?.int64Value,
                  size > 0 else {
                clearPartAndMeta()
                return (0, nil)
            }
            let limit = release.size > 0 ? release.size : meta.totalSize
            if limit > 0 && size > limit {
                clearPartAndMeta()
                return (0, nil)
            }
            return (size, meta)
        }

        if FileManager.default.fileExists(atPath: targetURL.path) {
            if let expected = release.sha256,
               (try? BackgroundIpaDownloader.verifyFileSha256(at: targetURL, expected: expected)) == true {
                clearPartAndMeta()
                onProgress(1.0)
                return targetURL
            }
            try? FileManager.default.removeItem(at: targetURL)
        }

        var (existingBytes, meta) = inspectExistingBytes()
        let knownTotal = release.size > 0 ? release.size : (meta?.totalSize ?? 0)
        if existingBytes > 0 && knownTotal > 0 && existingBytes == knownTotal {
            if let expectedHash = release.sha256 {
                let valid = try BackgroundIpaDownloader.verifyFileSha256(at: partURL, expected: expectedHash)
                if !valid {
                    clearPartAndMeta()
                    throw AppUpdateError.checksumMismatch
                }
            }
            try? FileManager.default.removeItem(at: targetURL)
            try FileManager.default.moveItem(at: partURL, to: targetURL)
            clearPartAndMeta()
            onProgress(1.0)
            return targetURL
        }

        let retriesAllowed = max(0, maxAutoRetries)
        var attempt = 0
        var fallbacks = 0

        while true {
            try Task.checkCancellation()
            var req = URLRequest(url: release.ipaUrl)
            req.timeoutInterval = 120
            req.setValue("DeskPeer-iOS/\(release.version)", forHTTPHeaderField: "User-Agent")
            if existingBytes > 0 {
                req.setValue("bytes=\(existingBytes)-", forHTTPHeaderField: "Range")
                if let ifRange = meta?.etag ?? meta?.lastModified, !ifRange.isEmpty {
                    req.setValue(ifRange, forHTTPHeaderField: "If-Range")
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

                switch http.statusCode {
                case 206:
                    guard existingBytes > 0,
                          let parsed = Self.parseContentRange(http.value(forHTTPHeaderField: "Content-Range")),
                          parsed.start == existingBytes else {
                        clearPartAndMeta()
                        existingBytes = 0
                        meta = nil
                        if fallbacks < 1 {
                            fallbacks += 1
                            continue
                        }
                        throw AppUpdateError.downloadFailed("下载安装包失败（HTTP 206 Range 校验失败）。")
                    }
                    append = true
                    initialBytes = existingBytes
                    if parsed.total > 0 {
                        expectedBytes = parsed.total
                    } else if response.expectedContentLength > 0 {
                        expectedBytes = existingBytes + response.expectedContentLength
                    } else if release.size > 0 {
                        expectedBytes = release.size
                    } else {
                        expectedBytes = meta?.totalSize ?? 0
                    }
                    let newMeta = PartMeta(
                        url: release.ipaUrl.absoluteString,
                        sha256: release.sha256,
                        totalSize: expectedBytes,
                        etag: http.value(forHTTPHeaderField: "ETag") ?? meta?.etag,
                        lastModified: http.value(forHTTPHeaderField: "Last-Modified") ?? meta?.lastModified
                    )
                    writePartMeta(newMeta)
                    meta = newMeta

                case 200:
                    clearPartAndMeta()
                    existingBytes = 0
                    append = false
                    initialBytes = 0
                    expectedBytes = response.expectedContentLength > 0 ? response.expectedContentLength : release.size
                    let newMeta = PartMeta(
                        url: release.ipaUrl.absoluteString,
                        sha256: release.sha256,
                        totalSize: expectedBytes,
                        etag: http.value(forHTTPHeaderField: "ETag"),
                        lastModified: http.value(forHTTPHeaderField: "Last-Modified")
                    )
                    writePartMeta(newMeta)
                    meta = newMeta

                case 416:
                    let parsed = Self.parseContentRange(http.value(forHTTPHeaderField: "Content-Range"))
                    if let parsed, parsed.start == -1, parsed.total > 0, existingBytes == parsed.total {
                        if let expectedHash = release.sha256 {
                            let valid = try BackgroundIpaDownloader.verifyFileSha256(at: partURL, expected: expectedHash)
                            if !valid {
                                clearPartAndMeta()
                                throw AppUpdateError.checksumMismatch
                            }
                        }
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

                if !append || !FileManager.default.fileExists(atPath: partURL.path) {
                    FileManager.default.createFile(atPath: partURL.path, contents: nil)
                }
                let handle = try FileHandle(forWritingTo: partURL)
                var received = initialBytes
                var lastBucket = -1
                var handleClosed = false
                defer {
                    if !handleClosed {
                        try? handle.close()
                    }
                }
                if append {
                    try handle.seekToEnd()
                    if expectedBytes > 0 {
                        let initialProgress = min(1.0, max(0.0, Double(received) / Double(expectedBytes)))
                        lastBucket = Int(initialProgress * 100.0)
                        onProgress(initialProgress)
                    }
                }

                var buffer = Data()
                buffer.reserveCapacity(65536)
                do {
                    for try await byte in bytes {
                        try Task.checkCancellation()
                        buffer.append(byte)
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
                    if !(error is CancellationError), !buffer.isEmpty {
                        try? handle.write(contentsOf: buffer)
                        try? handle.synchronize()
                        buffer.removeAll()
                    }
                    throw error
                }
                if !buffer.isEmpty {
                    try handle.write(contentsOf: buffer)
                    received += Int64(buffer.count)
                    buffer.removeAll()
                }
                try handle.synchronize()
                try handle.close()
                handleClosed = true

                if expectedBytes > 0 && received < expectedBytes {
                    throw URLError(.networkConnectionLost)
                }

                if let expectedHash = release.sha256 {
                    let valid = try BackgroundIpaDownloader.verifyFileSha256(at: partURL, expected: expectedHash)
                    if !valid {
                        clearPartAndMeta()
                        throw AppUpdateError.checksumMismatch
                    }
                }

                try? FileManager.default.removeItem(at: targetURL)
                try FileManager.default.moveItem(at: partURL, to: targetURL)
                clearPartAndMeta()
                onProgress(1.0)
                return targetURL
            } catch let err as AppUpdateError {
                throw err
            } catch is CancellationError {
                clearPartAndMeta()
                throw CancellationError()
            } catch {
                (existingBytes, meta) = inspectExistingBytes()
                if attempt >= retriesAllowed {
                    throw AppUpdateError.downloadFailed("下载安装包失败：\(error.localizedDescription)")
                }
                let delayMs = retryBackoffMs[min(attempt, retryBackoffMs.count - 1)]
                attempt += 1
                try await Task.sleep(nanoseconds: delayMs * 1_000_000)
            }
        }
    }

    private struct GitHubRelease: Decodable {
        let tagName: String
        let name: String?
        let body: String?
        let htmlUrl: String?
        let draft: Bool?
        let prerelease: Bool?
        let assets: [GitHubAsset]?

        enum CodingKeys: String, CodingKey {
            case tagName = "tag_name"
            case name
            case body
            case htmlUrl = "html_url"
            case draft
            case prerelease
            case assets
        }
    }

    private struct GitHubAsset: Decodable {
        let name: String
        let browserDownloadUrl: String
        let size: Int64?
        let digest: String?

        enum CodingKeys: String, CodingKey {
            case name
            case browserDownloadUrl = "browser_download_url"
            case size
            case digest
        }
    }
}
