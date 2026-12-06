import CryptoKit
import DeskPeerCore
import Foundation
import WebRTC

final class FileTransferCoordinator: @unchecked Sendable {
    private struct IncomingFileState {
        let manifest: FileTransferManifest
        let transferId: String
        let targetDir: URL
        let fileName: String
        let tempURL: URL
        let fileHandle: FileHandle
        var received: Int64
        var hasher: SHA256
    }

    private struct PendingUploadBatch {
        let transferId: String
        let items: [LocalTransferItem]
        let remoteDestDir: String
        let remoteSeparator: String
        let totalBytes: Int64
    }

    private weak var engine: WebRTCSessionEngine?
    private let lock = NSLock()
    private var closed = false
    private var incomingFiles: [String: IncomingFileState] = [:]
    private var approvedDownloadDirs: [String: URL] = [:]
    private var downloadCompletedBytes: [String: Int64] = [:]
    private var canceledTransferIds: Set<String> = []
    private var pendingUploads: [PendingUploadBatch] = []
    private var activeUploadTask: Task<Void, Never>?
    private var activeUploadTransferId: String?
    private var lastProgressEmitUptime: TimeInterval = 0

    init(engine: WebRTCSessionEngine) {
        self.engine = engine
    }

    func close() {
        let (task, activeIncoming) = lock.withLock { () -> (Task<Void, Never>?, [IncomingFileState]) in
            closed = true
            let t = activeUploadTask
            activeUploadTask = nil
            activeUploadTransferId = nil
            pendingUploads.removeAll()
            let files = Array(incomingFiles.values)
            incomingFiles.removeAll()
            approvedDownloadDirs.removeAll()
            downloadCompletedBytes.removeAll()
            canceledTransferIds.removeAll()
            return (t, files)
        }
        task?.cancel()
        for inc in activeIncoming {
            try? inc.fileHandle.close()
            try? FileManager.default.removeItem(at: inc.tempURL)
        }
    }

    func registerApprovedDownload(transferId: String, localDir: URL) {
        lock.withLock {
            guard !closed else { return }
            approvedDownloadDirs[transferId] = localDir
            downloadCompletedBytes[transferId] = 0
            canceledTransferIds.remove(transferId)
        }
    }

    func approvedDownloadDir(for transferId: String) -> URL? {
        lock.withLock {
            approvedDownloadDirs[transferId]
        }
    }

    func removeApprovedDownload(transferId: String) {
        lock.withLock {
            approvedDownloadDirs.removeValue(forKey: transferId)
            downloadCompletedBytes.removeValue(forKey: transferId)
        }
    }

    func enqueueUpload(
        transferId: String,
        items: [LocalTransferItem],
        remoteDestDir: String,
        remoteSeparator: String,
        totalBytes: Int64
    ) {
        let shouldStart: Bool = lock.withLock {
            guard !closed else { return false }
            pendingUploads.append(PendingUploadBatch(
                transferId: transferId,
                items: items,
                remoteDestDir: remoteDestDir,
                remoteSeparator: remoteSeparator,
                totalBytes: totalBytes
            ))
            if activeUploadTask == nil {
                return true
            }
            return false
        }
        if shouldStart {
            pumpNextUpload()
        }
    }

    func cancelTransfer(transferId: String) -> Bool {
        let (wasUpload, taskToCancel, incomingToClean) = lock.withLock { () -> (Bool, Task<Void, Never>?, [IncomingFileState]) in
            canceledTransferIds.insert(transferId)
            if activeUploadTransferId == transferId {
                let t = activeUploadTask
                return (true, t, [])
            }
            if let idx = pendingUploads.firstIndex(where: { $0.transferId == transferId }) {
                pendingUploads.remove(at: idx)
                return (true, nil, [])
            }
            approvedDownloadDirs.removeValue(forKey: transferId)
            downloadCompletedBytes.removeValue(forKey: transferId)
            var matched: [IncomingFileState] = []
            for (fid, inc) in incomingFiles where inc.transferId == transferId {
                matched.append(inc)
                incomingFiles.removeValue(forKey: fid)
            }
            return (false, nil, matched)
        }
        taskToCancel?.cancel()
        for inc in incomingToClean {
            try? inc.fileHandle.close()
            try? FileManager.default.removeItem(at: inc.tempURL)
        }
        return wasUpload
    }

    // MARK: - Upload Runner

    private func pumpNextUpload() {
        let batch: PendingUploadBatch? = lock.withLock {
            guard !closed, activeUploadTask == nil, !pendingUploads.isEmpty else { return nil }
            let next = pendingUploads.removeFirst()
            activeUploadTransferId = next.transferId
            return next
        }
        guard let batch else { return }
        let task = Task.detached(priority: .userInitiated) { [weak self] in
            guard let self else { return }
            await self.runUploadBatch(batch)
            self.lock.withLock {
                if self.activeUploadTransferId == batch.transferId {
                    self.activeUploadTask = nil
                    self.activeUploadTransferId = nil
                }
            }
            self.pumpNextUpload()
        }
        lock.withLock {
            if closed {
                task.cancel()
            } else {
                activeUploadTask = task
            }
        }
    }

    private func runUploadBatch(_ batch: PendingUploadBatch) async {
        guard let engine else { return }
        let tid = batch.transferId
        engine.updateState {
            $0.fileManagerState.queue.markRunning(transferId: tid)
        }

        let fileItems = batch.items.filter { !$0.isDir }
        let emptyDirs = batch.items.filter { $0.isDir }

        for dirItem in emptyDirs {
            if Task.isCancelled || engine.isClosed() {
                engine.updateState { $0.fileManagerState.queue.markCanceled(transferId: tid) }
                return
            }
            createRemoteNestedDir(
                baseDir: batch.remoteDestDir,
                relPath: dirItem.relPath,
                separator: batch.remoteSeparator,
                engine: engine
            )
        }

        var completedBytesBeforeCurrent: Int64 = 0
        for item in fileItems {
            if Task.isCancelled || engine.isClosed() {
                engine.updateState { $0.fileManagerState.queue.markCanceled(transferId: tid) }
                return
            }
            do {
                try await streamSingleFile(
                    item: item,
                    transferId: tid,
                    remoteDestDir: batch.remoteDestDir,
                    completedBytesBeforeCurrent: completedBytesBeforeCurrent,
                    batchTotalBytes: batch.totalBytes,
                    engine: engine
                )
                completedBytesBeforeCurrent += item.size
                let snapshotCompleted = completedBytesBeforeCurrent
                engine.updateState {
                    $0.fileManagerState.queue.markFileCompleted(
                        transferId: tid,
                        completedBytesTotal: snapshotCompleted
                    )
                }
            } catch is CancellationError {
                engine.updateState { $0.fileManagerState.queue.markCanceled(transferId: tid) }
                return
            } catch {
                let errText = error.localizedDescription.isEmpty
                    ? FileManagerErrorText.localized(code: nil, fallback: nil)
                    : error.localizedDescription
                engine.updateState {
                    $0.fileManagerState.queue.markFailed(transferId: tid, error: errText)
                    $0.fileManagerState.bannerError = errText
                }
                return
            }
        }

        engine.updateState {
            $0.fileManagerState.queue.markCompleted(transferId: tid)
        }
        engine.refreshRemoteDirIfMatches(batch.remoteDestDir)
    }

    private func createRemoteNestedDir(
        baseDir: String,
        relPath: String,
        separator: String,
        engine: WebRTCSessionEngine
    ) {
        guard let safeRel = FileTransferSafety.safeRelPath(relPath) else { return }
        let sep = separator == "\\" ? "\\" : "/"
        var parent = baseDir
        for seg in safeRel.split(separator: "/").map(String.init) {
            _ = engine.sendFSMessage(FSMessage(
                type: FSMessageType.mkdir,
                requestId: Wire.newId(),
                path: parent,
                name: seg
            ))
            if parent.hasSuffix(sep) {
                parent += seg
            } else {
                parent += sep + seg
            }
        }
    }

    private func streamSingleFile(
        item: LocalTransferItem,
        transferId: String,
        remoteDestDir: String,
        completedBytesBeforeCurrent: Int64,
        batchTotalBytes: Int64,
        engine: WebRTCSessionEngine
    ) async throws {
        let fileURL = URL(fileURLWithPath: item.localPath)
        let attrs = try FileManager.default.attributesOfItem(atPath: fileURL.path)
        let size = (attrs[.size] as? NSNumber)?.int64Value ?? item.size
        guard size >= 0 && size <= FileTransferWire.maxFileSize else {
            throw LocalSandboxFSError.fileTooLarge(item.relPath)
        }
        let modDate = (attrs[.modificationDate] as? Date) ?? Date()
        let modFormatter = ISO8601DateFormatter()
        modFormatter.formatOptions = [.withInternetDateTime]

        let shaHex = try computeSHA256(url: fileURL, expectedSize: size)
        try Task.checkCancellation()

        let fileId = Wire.newId()
        let fileName = fileURL.lastPathComponent
        let manifest = FileTransferManifest(
            id: fileId,
            name: fileName,
            size: size,
            sha256: shaHex,
            modified: modFormatter.string(from: modDate),
            destDir: remoteDestDir,
            relPath: item.relPath,
            transferId: transferId
        )

        let manifestFrame = try FileTransferWire.encodeManifest(manifest)
        guard engine.sendFilesBinaryFrame(manifestFrame) else {
            throw LocalSandboxFSError.ioFailed(FileManagerErrorText.channelNotOpen)
        }

        engine.updateState {
            $0.fileManagerState.queue.updateProgress(
                transferId: transferId,
                transferredBytes: completedBytesBeforeCurrent,
                totalBytes: batchTotalBytes,
                currentFileName: fileName
            )
        }

        let handle = try FileHandle(forReadingFrom: fileURL)
        defer { try? handle.close() }

        var offset: Int64 = 0
        do {
            while offset < size {
                if Task.isCancelled || engine.isClosed() {
                    throw CancellationError()
                }
                let remaining = Int(min(Int64(FileTransferWire.chunkSize), size - offset))
                let chunkData = try readChunk(from: handle, count: remaining)
                if chunkData.isEmpty { break }

                while engine.filesChannelBufferedAmount() > FileTransferWire.maxBufferedBytes {
                    if Task.isCancelled || engine.isClosed() {
                        throw CancellationError()
                    }
                    try await Task.sleep(nanoseconds: 10_000_000)
                }

                let chunkFrame = try FileTransferWire.encodeChunk(id: fileId, offset: offset, payload: chunkData)
                guard engine.sendFilesBinaryFrame(chunkFrame) else {
                    throw LocalSandboxFSError.ioFailed(FileManagerErrorText.channelNotOpen)
                }
                offset += Int64(chunkData.count)
                let curTotalSent = completedBytesBeforeCurrent + offset
                if shouldEmitProgress(force: offset >= size) {
                    engine.updateState {
                        $0.fileManagerState.queue.updateProgress(
                            transferId: transferId,
                            transferredBytes: curTotalSent,
                            totalBytes: batchTotalBytes,
                            currentFileName: fileName
                        )
                    }
                }
            }
            guard offset == size else {
                throw LocalSandboxFSError.ioFailed(FileManagerErrorText.fileIncomplete)
            }
            let completeFrame = try FileTransferWire.encodeComplete(FileTransferComplete(id: fileId))
            guard engine.sendFilesBinaryFrame(completeFrame) else {
                throw LocalSandboxFSError.ioFailed(FileManagerErrorText.channelNotOpen)
            }
        } catch {
            if let cancelFrame = try? FileTransferWire.encodeCancel(FileTransferCancel(id: fileId, reason: error.localizedDescription)) {
                _ = engine.sendFilesBinaryFrame(cancelFrame)
            }
            throw error
        }
    }

    private func computeSHA256(url: URL, expectedSize: Int64) throws -> String {
        let handle = try FileHandle(forReadingFrom: url)
        defer { try? handle.close() }
        var hasher = SHA256()
        var hashed: Int64 = 0
        while hashed < expectedSize {
            try Task.checkCancellation()
            let count = Int(min(Int64(FileTransferWire.chunkSize), expectedSize - hashed))
            let chunk = try readChunk(from: handle, count: count)
            if chunk.isEmpty { break }
            hasher.update(data: chunk)
            hashed += Int64(chunk.count)
        }
        guard hashed == expectedSize else {
            throw LocalSandboxFSError.ioFailed(FileManagerErrorText.fileIncomplete)
        }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
    }

    private func readChunk(from handle: FileHandle, count: Int) throws -> Data {
        if let data = try handle.read(upToCount: count) {
            return data
        }
        return Data()
    }

    // MARK: - Incoming File Receiver

    func handleIncomingFrame(_ data: Data) {
        guard let frame = try? FileTransferWire.decodeFrame(data) else { return }
        switch frame {
        case .manifest(let manifest):
            handleIncomingManifest(manifest)
        case .chunk(let id, let offset, let payload):
            handleIncomingChunk(id: id, offset: offset, payload: payload)
        case .complete(let complete):
            handleIncomingComplete(complete)
        case .cancel(let cancel):
            handleIncomingCancel(cancel)
        }
    }

    private func handleIncomingManifest(_ manifest: FileTransferManifest) {
        guard let engine else { return }
        // Reject clipboard auto-uploads fail-closed on iOS.
        if manifest.purpose == FileTransferWire.purposeClipboard {
            return
        }
        let tid = manifest.transferId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !tid.isEmpty && lock.withLock({ canceledTransferIds.contains(tid) }) {
            return
        }

        func failDownload(_ msg: String) {
            if !tid.isEmpty {
                removeApprovedDownload(transferId: tid)
                engine.updateState {
                    $0.fileManagerState.queue.markFailed(transferId: tid, error: msg)
                    $0.fileManagerState.bannerError = msg
                }
            } else {
                engine.updateState { $0.fileManagerState.bannerError = msg }
            }
        }

        guard FileTransferSafety.isValidFileId(manifest.id),
              manifest.size >= 0 && manifest.size <= FileTransferWire.maxFileSize,
              FileTransferSafety.isValidSHA256Hex(manifest.sha256),
              let safeBaseName = FileTransferSafety.safeName(manifest.name) else {
            failDownload(FileManagerErrorText.invalidFileName)
            return
        }

        // Security invariant: NEVER trust remote manifest.destDir!
        // Always save strictly inside controller-approved iOS sandbox folder.
        let approvedBase: URL = {
            if !tid.isEmpty, let mapped = approvedDownloadDir(for: tid) {
                return mapped
            }
            return LocalSandboxFS.downloadsURL
        }()
        guard FileTransferSafety.isPathInsideContainer(approvedBase, container: LocalSandboxFS.documentsURL) else {
            failDownload(FileManagerErrorText.invalidRelPath)
            return
        }

        var targetDir = approvedBase
        var finalFileName = safeBaseName
        let rawRel = manifest.relPath?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !rawRel.isEmpty {
            guard let cleanRel = FileTransferSafety.safeRelPath(rawRel) else {
                failDownload(FileManagerErrorText.invalidRelPath)
                return
            }
            let parts = cleanRel.split(separator: "/").map(String.init)
            if let last = parts.last {
                finalFileName = last
            }
            if parts.count > 1 {
                for seg in parts.dropLast() {
                    targetDir = targetDir.appendingPathComponent(seg, isDirectory: true)
                }
            }
        }

        guard FileTransferSafety.isPathInsideContainer(targetDir, container: approvedBase),
              FileTransferSafety.isPathInsideContainer(targetDir, container: LocalSandboxFS.documentsURL) else {
            failDownload(FileManagerErrorText.invalidRelPath)
            return
        }

        let fm = FileManager.default
        do {
            try fm.createDirectory(at: targetDir, withIntermediateDirectories: true)
            let tempURL = targetDir.appendingPathComponent(".deskpeer-\(manifest.id).part")
            _ = fm.createFile(atPath: tempURL.path, contents: nil)
            let handle = try FileHandle(forWritingTo: tempURL)
            let state = IncomingFileState(
                manifest: manifest,
                transferId: tid,
                targetDir: targetDir,
                fileName: finalFileName,
                tempURL: tempURL,
                fileHandle: handle,
                received: 0,
                hasher: SHA256()
            )
            let inserted: Bool = lock.withLock {
                guard !closed, incomingFiles[manifest.id] == nil, incomingFiles.count < 16 else { return false }
                incomingFiles[manifest.id] = state
                return true
            }
            if !inserted {
                try? handle.close()
                try? fm.removeItem(at: tempURL)
                return
            }
            let effectiveTid = tid.isEmpty ? manifest.id : tid
            let displayFileName = finalFileName
            engine.updateState {
                if tid.isEmpty && !$0.fileManagerState.queue.jobs.contains(where: { $0.id == effectiveTid }) {
                    $0.fileManagerState.queue.enqueue(FileTransferJob(
                        id: effectiveTid,
                        direction: .download,
                        title: displayFileName,
                        fileCount: 1,
                        totalBytes: manifest.size,
                        currentFileName: displayFileName,
                        destSummary: LocalSandboxFS.displayLabel(for: approvedBase.path),
                        status: .running
                    ))
                } else {
                    $0.fileManagerState.queue.markRunning(transferId: effectiveTid, currentFileName: displayFileName)
                }
            }
        } catch {
            failDownload(error.localizedDescription)
        }
    }

    private func handleIncomingChunk(id: String, offset: Int64, payload: Data) {
        guard let engine else { return }
        enum ChunkOutcome {
            case ok(transferId: String, fileName: String, totalBytesSoFar: Int64, forceEmit: Bool)
            case failed(transferId: String, message: String)
            case ignore
        }

        let outcome: ChunkOutcome = lock.withLock {
            guard !closed, var state = incomingFiles[id] else { return .ignore }
            if offset != state.received || payload.isEmpty || state.received + Int64(payload.count) > state.manifest.size {
                incomingFiles.removeValue(forKey: id)
                try? state.fileHandle.close()
                try? FileManager.default.removeItem(at: state.tempURL)
                return .failed(transferId: state.transferId.isEmpty ? id : state.transferId, message: FileManagerErrorText.fileIncomplete)
            }
            do {
                try state.fileHandle.write(contentsOf: payload)
            } catch {
                incomingFiles.removeValue(forKey: id)
                try? state.fileHandle.close()
                try? FileManager.default.removeItem(at: state.tempURL)
                return .failed(transferId: state.transferId.isEmpty ? id : state.transferId, message: error.localizedDescription)
            }
            state.hasher.update(data: payload)
            state.received += Int64(payload.count)
            incomingFiles[id] = state
            let tid = state.transferId.isEmpty ? id : state.transferId
            let baseBytes = downloadCompletedBytes[tid] ?? 0
            return .ok(
                transferId: tid,
                fileName: state.fileName,
                totalBytesSoFar: baseBytes + state.received,
                forceEmit: state.received >= state.manifest.size
            )
        }

        switch outcome {
        case .ignore:
            break
        case .failed(let tid, let msg):
            engine.updateState {
                $0.fileManagerState.queue.markFailed(transferId: tid, error: msg)
                $0.fileManagerState.bannerError = msg
            }
        case .ok(let tid, let fileName, let totalSoFar, let force):
            if shouldEmitProgress(force: force) {
                engine.updateState {
                    $0.fileManagerState.queue.updateProgress(
                        transferId: tid,
                        transferredBytes: totalSoFar,
                        currentFileName: fileName
                    )
                }
            }
        }
    }

    private func handleIncomingComplete(_ complete: FileTransferComplete) {
        guard let engine else { return }
        let removed: IncomingFileState? = lock.withLock {
            incomingFiles.removeValue(forKey: complete.id)
        }
        guard let state = removed else { return }
        let tid = state.transferId.isEmpty ? complete.id : state.transferId

        do {
            try state.fileHandle.close()
            guard state.received == state.manifest.size else {
                try? FileManager.default.removeItem(at: state.tempURL)
                throw LocalSandboxFSError.ioFailed(FileManagerErrorText.fileIncomplete)
            }
            let sum = state.hasher.finalize().map { String(format: "%02x", $0) }.joined()
            guard sum.lowercased() == state.manifest.sha256.lowercased() else {
                try? FileManager.default.removeItem(at: state.tempURL)
                throw LocalSandboxFSError.ioFailed(FileManagerErrorText.checksumMismatch)
            }
            let destURL = FileTransferSafety.uniqueDestinationURL(in: state.targetDir, fileName: state.fileName)
            try FileManager.default.moveItem(at: state.tempURL, to: destURL)
            let newCompletedTotal: Int64 = lock.withLock {
                let updated = (downloadCompletedBytes[tid] ?? 0) + state.received
                downloadCompletedBytes[tid] = updated
                return updated
            }
            engine.updateState {
                $0.fileManagerState.queue.markFileCompleted(transferId: tid, completedBytesTotal: newCompletedTotal)
                let finished = $0.fileManagerState.queue.jobs.first(where: { $0.id == tid })?.status == .completed
                if finished {
                    self.removeApprovedDownload(transferId: tid)
                }
            }
            engine.refreshLocalDir()
        } catch {
            try? FileManager.default.removeItem(at: state.tempURL)
            let msg = error.localizedDescription
            removeApprovedDownload(transferId: tid)
            engine.updateState {
                $0.fileManagerState.queue.markFailed(transferId: tid, error: msg)
                $0.fileManagerState.bannerError = msg
            }
        }
    }

    private func handleIncomingCancel(_ cancel: FileTransferCancel) {
        guard let engine else { return }
        let removed: IncomingFileState? = lock.withLock {
            incomingFiles.removeValue(forKey: cancel.id)
        }
        guard let state = removed else { return }
        try? state.fileHandle.close()
        try? FileManager.default.removeItem(at: state.tempURL)
        let tid = state.transferId.isEmpty ? cancel.id : state.transferId
        removeApprovedDownload(transferId: tid)
        engine.updateState {
            $0.fileManagerState.queue.markCanceled(transferId: tid)
        }
    }

    private func shouldEmitProgress(force: Bool) -> Bool {
        let now = ProcessInfo.processInfo.systemUptime
        return lock.withLock {
            if force || (now - lastProgressEmitUptime) >= 0.08 {
                lastProgressEmitUptime = now
                return true
            }
            return false
        }
    }
}

// MARK: - WebRTCSessionEngine File Manager & FS DataChannel Extension

extension WebRTCSessionEngine {
    public func prepareFileManager() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            if self.state.fileManagerState.local.roots.isEmpty {
                self.loadLocalDir(LocalSandboxFS.downloadsURL.path)
            }
            let needsHello = self.withStateLock {
                !self.closed && self.fsChannel?.readyState == .open && !self.fsHelloRequested
            }
            if needsHello {
                self.onFSChannelOpen()
            }
        }
    }

    // MARK: Local Pane Actions

    public func loadLocalDir(_ path: String) {
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self, !self.isClosed() else { return }
            let roots = LocalSandboxFS.roots()
            do {
                let res = try LocalSandboxFS.listDir(path: path)
                self.updateState {
                    var pane = $0.fileManagerState.local
                    pane.roots = roots
                    pane.currentPath = res.resolved
                    pane.parentPath = res.parent
                    pane.separator = "/"
                    pane.entries = res.entries
                    pane.isLoading = false
                    pane.error = nil
                    let validPaths = Set(res.entries.map(\.path))
                    pane.selectedPaths = pane.selectedPaths.intersection(validPaths)
                    $0.fileManagerState.local = pane
                }
            } catch {
                self.updateState {
                    var pane = $0.fileManagerState.local
                    pane.roots = roots
                    pane.isLoading = false
                    pane.error = error.localizedDescription
                    $0.fileManagerState.local = pane
                }
            }
        }
    }

    public func refreshLocalDir() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let current = self.state.fileManagerState.local.currentPath
            let target = self.state.fileManagerState.local.roots.isEmpty
                ? LocalSandboxFS.downloadsURL.path
                : current
            self.loadLocalDir(target)
        }
    }

    public func goUpLocalDir() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let parent = self.state.fileManagerState.local.parentPath
            self.loadLocalDir(parent)
        }
    }

    public func toggleLocalSelection(_ path: String) {
        updateState {
            if $0.fileManagerState.local.selectedPaths.contains(path) {
                $0.fileManagerState.local.selectedPaths.remove(path)
            } else {
                $0.fileManagerState.local.selectedPaths.insert(path)
            }
        }
    }

    public func toggleLocalSelectAll() {
        updateState {
            let visible = Set($0.fileManagerState.local.filteredEntries.map(\.path))
            if !visible.isEmpty && visible.isSubset(of: $0.fileManagerState.local.selectedPaths) {
                $0.fileManagerState.local.selectedPaths.subtract(visible)
            } else {
                $0.fileManagerState.local.selectedPaths.formUnion(visible)
            }
        }
    }

    public func setLocalFilter(_ query: String) {
        updateState {
            $0.fileManagerState.local.filterQuery = query
        }
    }

    public func createLocalDir(name: String) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let parent = self.state.fileManagerState.local.currentPath
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                guard let self, !self.isClosed() else { return }
                do {
                    _ = try LocalSandboxFS.makeDir(parentPath: parent, name: name)
                    let target = parent.isEmpty ? LocalSandboxFS.downloadsURL.path : parent
                    self.loadLocalDir(target)
                } catch {
                    self.updateState { $0.fileManagerState.bannerError = error.localizedDescription }
                }
            }
        }
    }

    public func renameLocal(path: String, newName: String) {
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self, !self.isClosed() else { return }
            do {
                _ = try LocalSandboxFS.rename(path: path, newName: newName)
                self.updateState { $0.fileManagerState.local.selectedPaths.remove(path) }
                self.refreshLocalDir()
            } catch {
                self.updateState { $0.fileManagerState.bannerError = error.localizedDescription }
            }
        }
    }

    public func deleteLocal(paths: [String]) {
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self, !self.isClosed() else { return }
            do {
                try LocalSandboxFS.delete(paths: paths)
                let removed = Set(paths)
                self.updateState { $0.fileManagerState.local.selectedPaths.subtract(removed) }
                self.refreshLocalDir()
            } catch {
                self.updateState { $0.fileManagerState.bannerError = error.localizedDescription }
            }
        }
    }

    public func importLocalFiles(urls: [URL], autoUpload: Bool = false) {
        guard !urls.isEmpty else { return }
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let curLocal = self.state.fileManagerState.local.currentPath
            let targetLocalDir = curLocal.isEmpty ? LocalSandboxFS.downloadsURL.path : curLocal
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                guard let self, !self.isClosed() else { return }
                do {
                    let importedPaths = try LocalSandboxFS.importExternalURLs(urls, into: targetLocalDir)
                    self.loadLocalDir(targetLocalDir)
                    if autoUpload {
                        self.uploadLocalPaths(importedPaths)
                    } else {
                        let notice = String(format: FileManagerErrorText.importedNoticeFormat, importedPaths.count)
                        self.updateState {
                            $0.fileManagerState.local.selectedPaths = Set(importedPaths)
                            $0.fileManagerState.bannerNotice = notice
                            $0.fileManagerState.bannerError = nil
                        }
                    }
                } catch {
                    self.updateState {
                        $0.fileManagerState.bannerError = error.localizedDescription.isEmpty
                            ? FileManagerErrorText.localImportFailed
                            : error.localizedDescription
                    }
                }
            }
        }
    }

    // MARK: Remote Pane Actions

    public func requestRemoteRoots() {
        let sent = sendFSMessage(FSMessage(type: FSMessageType.roots, requestId: Wire.newId()))
        if !sent {
            updateState { $0.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen }
        }
    }

    public func listRemoteDir(_ path: String) {
        let reqId = Wire.newId()
        withStateLock {
            fsPendingListRequestId = reqId
        }
        updateState {
            $0.fileManagerState.remote.isLoading = true
            $0.fileManagerState.remote.error = nil
            $0.fileManagerState.bannerError = nil
        }
        let sent = sendFSMessage(FSMessage(type: FSMessageType.list, requestId: reqId, path: path))
        if !sent {
            updateState {
                $0.fileManagerState.remote.isLoading = false
                $0.fileManagerState.remote.error = FileManagerErrorText.channelNotOpen
            }
        }
    }

    public func refreshRemoteDir() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let path = self.state.fileManagerState.remote.currentPath
            self.listRemoteDir(path)
        }
    }

    func refreshRemoteDirIfMatches(_ path: String) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let cur = self.state.fileManagerState.remote.currentPath
            if cur == path || (cur.isEmpty && path == self.state.fileManagerState.remoteDownloadDir) {
                self.listRemoteDir(cur)
            }
        }
    }

    public func goUpRemoteDir() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let parent = self.state.fileManagerState.remote.parentPath
            self.listRemoteDir(parent)
        }
    }

    public func toggleRemoteSelection(_ path: String) {
        updateState {
            if $0.fileManagerState.remote.selectedPaths.contains(path) {
                $0.fileManagerState.remote.selectedPaths.remove(path)
            } else {
                $0.fileManagerState.remote.selectedPaths.insert(path)
            }
        }
    }

    public func toggleRemoteSelectAll() {
        updateState {
            let visible = Set($0.fileManagerState.remote.filteredEntries.map(\.path))
            if !visible.isEmpty && visible.isSubset(of: $0.fileManagerState.remote.selectedPaths) {
                $0.fileManagerState.remote.selectedPaths.subtract(visible)
            } else {
                $0.fileManagerState.remote.selectedPaths.formUnion(visible)
            }
        }
    }

    public func setRemoteFilter(_ query: String) {
        updateState {
            $0.fileManagerState.remote.filterQuery = query
        }
    }

    public func createRemoteDir(name: String) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let parent = self.state.fileManagerState.remote.currentPath.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !parent.isEmpty else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.selectRemoteDirectoryFirst
                self.state = next
                return
            }
            guard let safeName = FileTransferSafety.safeName(name) else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.invalidFileName
                self.state = next
                return
            }
            if !self.sendFSMessage(FSMessage(type: FSMessageType.mkdir, requestId: Wire.newId(), path: parent, name: safeName)) {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen
                self.state = next
            }
        }
    }

    public func renameRemote(path: String, newName: String) {
        guard let safeName = FileTransferSafety.safeName(newName) else {
            updateState { $0.fileManagerState.bannerError = FileManagerErrorText.invalidFileName }
            return
        }
        if !sendFSMessage(FSMessage(type: FSMessageType.rename, requestId: Wire.newId(), path: path, name: safeName)) {
            updateState { $0.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen }
        }
    }

    public func deleteRemote(paths: [String]) {
        guard !paths.isEmpty else { return }
        if !sendFSMessage(FSMessage(type: FSMessageType.delete, requestId: Wire.newId(), paths: paths)) {
            updateState { $0.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen }
        }
    }

    // MARK: Upload / Download / Queue Actions

    public func uploadSelectedLocal() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let paths = Array(self.state.fileManagerState.local.selectedPaths)
            guard !paths.isEmpty else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.selectFilesFirst
                self.state = next
                return
            }
            self.uploadLocalPaths(paths)
        }
    }

    public func uploadLocalPaths(_ paths: [String]) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let filesOpen = self.withStateLock { !self.closed && self.filesChannel?.readyState == .open }
            guard filesOpen else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen
                self.state = next
                return
            }
            let currentRemote = self.state.fileManagerState.remote.currentPath.trimmingCharacters(in: .whitespacesAndNewlines)
            let targetRemoteDir = currentRemote.isEmpty ? self.state.fileManagerState.remoteDownloadDir : currentRemote
            guard !targetRemoteDir.isEmpty else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.selectRemoteDirectoryFirst
                self.state = next
                return
            }
            let remoteSep = self.state.fileManagerState.remote.separator
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                guard let self, !self.isClosed() else { return }
                do {
                    let collected = try LocalSandboxFS.collectTransferItems(paths: paths)
                    let fileCount = collected.items.filter { !$0.isDir }.count
                    let tid = Wire.newId()
                    let firstName = URL(fileURLWithPath: paths[0]).lastPathComponent
                    let title = paths.count == 1
                        ? firstName
                        : String(format: FileManagerErrorText.batchItemTitleFormat, firstName, paths.count)
                    let destLabel = FSPathHelper.lastPathComponent(targetRemoteDir, separator: remoteSep)
                    let job = FileTransferJob(
                        id: tid,
                        direction: .upload,
                        title: title,
                        fileCount: max(fileCount, 1),
                        totalBytes: collected.totalBytes,
                        destSummary: destLabel.isEmpty ? targetRemoteDir : destLabel,
                        status: .queued
                    )
                    let notice = String(format: FileManagerErrorText.queuedUploadNoticeFormat, max(fileCount, collected.items.count))
                    self.updateState {
                        $0.fileManagerState.queue.enqueue(job)
                        $0.fileManagerState.local.selectedPaths.removeAll()
                        $0.fileManagerState.bannerNotice = notice
                        $0.fileManagerState.bannerError = nil
                    }
                    self.fileTransferCoordinator?.enqueueUpload(
                        transferId: tid,
                        items: collected.items,
                        remoteDestDir: targetRemoteDir,
                        remoteSeparator: remoteSep,
                        totalBytes: collected.totalBytes
                    )
                } catch {
                    self.updateState { $0.fileManagerState.bannerError = error.localizedDescription }
                }
            }
        }
    }

    public func downloadSelectedRemote() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let paths = Array(self.state.fileManagerState.remote.selectedPaths)
            guard !paths.isEmpty else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.selectFilesFirst
                self.state = next
                return
            }
            let channelsOpen = self.withStateLock {
                !self.closed && self.fsChannel?.readyState == .open && self.filesChannel?.readyState == .open
            }
            guard channelsOpen else {
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen
                self.state = next
                return
            }
            let approvedDir = LocalSandboxFS.approvedLocalDir(for: self.state.fileManagerState.local.currentPath)
            let tid = Wire.newId()
            let sep = self.state.fileManagerState.remote.separator
            let firstName = FSPathHelper.lastPathComponent(paths[0], separator: sep)
            let title = paths.count == 1
                ? firstName
                : String(format: FileManagerErrorText.batchItemTitleFormat, firstName, paths.count)
            let job = FileTransferJob(
                id: tid,
                direction: .download,
                title: title,
                fileCount: 0,
                destSummary: LocalSandboxFS.displayLabel(for: approvedDir.path),
                status: .queued
            )
            self.fileTransferCoordinator?.registerApprovedDownload(transferId: tid, localDir: approvedDir)
            let sent = self.sendFSMessage(FSMessage(
                type: FSMessageType.download,
                requestId: Wire.newId(),
                paths: paths,
                transferId: tid
            ))
            if sent {
                let notice = String(format: FileManagerErrorText.queuedDownloadNoticeFormat, paths.count)
                var next = self.state
                next.fileManagerState.queue.enqueue(job)
                next.fileManagerState.remote.selectedPaths.removeAll()
                next.fileManagerState.bannerNotice = notice
                next.fileManagerState.bannerError = nil
                self.state = next
            } else {
                self.fileTransferCoordinator?.removeApprovedDownload(transferId: tid)
                var next = self.state
                next.fileManagerState.bannerError = FileManagerErrorText.channelNotOpen
                self.state = next
            }
        }
    }

    public func cancelFileTransfer(id transferId: String) {
        let wasUpload = fileTransferCoordinator?.cancelTransfer(transferId: transferId) ?? false
        if !wasUpload {
            _ = sendFSMessage(FSMessage(
                type: FSMessageType.cancelTransfer,
                requestId: Wire.newId(),
                transferId: transferId
            ))
        }
        updateState {
            $0.fileManagerState.queue.markCanceled(transferId: transferId)
        }
    }

    public func clearCompletedTransfers() {
        updateState {
            $0.fileManagerState.queue.clearCompleted()
        }
    }

    public func setTransferQueueExpanded(_ expanded: Bool) {
        updateState {
            $0.fileManagerState.queue.expanded = expanded
        }
    }

    public func dismissFileManagerBanner() {
        updateState {
            $0.fileManagerState.bannerError = nil
            $0.fileManagerState.bannerNotice = nil
        }
    }

    // MARK: Internal Channel Hooks

    func enableFilesModeOnMain() {
        withStateLock {
            filesModeFlag = true
        }
        videoWatchdog?.cancel()
        videoWatchdog = nil
        var next = state
        next.filesMode = true
        next.sessionKind = .files
        state = next
        prepareFileManager()
    }

    func onFSChannelOpen() {
        let shouldSendHello = withStateLock { () -> Bool in
            guard !closed, let ch = fsChannel, ch.readyState == .open else { return false }
            if fsHelloRequested { return false }
            fsHelloRequested = true
            return true
        }
        updateState {
            $0.fileManagerState.fsReady = true
            $0.fileManagerState.remote.error = nil
            if $0.fileManagerState.local.roots.isEmpty {
                self.loadLocalDir(LocalSandboxFS.downloadsURL.path)
            }
        }
        guard shouldSendHello else { return }
        if !sendFSMessage(FSMessage(type: FSMessageType.hello, requestId: Wire.newId())) {
            withStateLock { fsHelloRequested = false }
        }
    }

    func onFSChannelStateChanged(isOpen: Bool, readyState: RTCDataChannelState) {
        if isOpen {
            onFSChannelOpen()
        } else if readyState == .closed || readyState == .closing {
            withStateLock {
                fsHelloRequested = false
                fsPendingListRequestId = nil
                fsListAssembler.reset()
                if filesModeFlag && backgroundPolicy.isBackgrounded {
                    _ = backgroundPolicy.onTransportEvent(.disconnected)
                }
            }
            updateState {
                $0.fileManagerState.fsReady = false
                $0.fileManagerState.remote.isLoading = false
            }
        }
    }

    func onFilesChannelStateChanged(isOpen: Bool, readyState: RTCDataChannelState) {
        if !isOpen && (readyState == .closed || readyState == .closing) {
            withStateLock {
                if filesModeFlag && backgroundPolicy.isBackgrounded {
                    _ = backgroundPolicy.onTransportEvent(.disconnected)
                }
            }
        }
        updateState {
            $0.fileManagerState.filesChannelReady = isOpen
        }
    }

    @discardableResult
    func sendFSMessage(_ msg: FSMessage) -> Bool {
        let ch = withStateLock { closed ? nil : fsChannel }
        guard let ch, ch.readyState == .open,
              let data = try? Wire.encoder.encode(msg) else {
            return false
        }
        return ch.sendData(RTCDataBuffer(data: data, isBinary: false))
    }

    @discardableResult
    func sendFilesBinaryFrame(_ data: Data) -> Bool {
        let ch = withStateLock { closed ? nil : filesChannel }
        guard let ch, ch.readyState == .open else { return false }
        return ch.sendData(RTCDataBuffer(data: data, isBinary: true))
    }

    func filesChannelBufferedAmount() -> UInt64 {
        let ch = withStateLock { closed ? nil : filesChannel }
        return ch?.bufferedAmount ?? 0
    }

    func handleFilesBuffer(_ data: Data) {
        fileTransferCoordinator?.handleIncomingFrame(data)
    }

    func handleControlFileProgressOnMain(_ msg: ControlMessage) {
        if msg.fileDone == true {
            refreshRemoteDir()
        }
    }

    func handleFSBuffer(_ data: Data) {
        guard let msg = try? Wire.decoder.decode(FSMessage.self, from: data) else { return }
        let msgType = msg.type.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()

        switch msgType {
        case FSMessageType.hello, FSMessageType.roots:
            if !msg.isOK {
                let err = FileManagerErrorText.localized(code: msg.errorCode, fallback: msg.error)
                updateState {
                    $0.fileManagerState.remote.error = err
                    $0.fileManagerState.remote.isLoading = false
                    $0.fileManagerState.bannerError = err
                }
                return
            }
            let platform = msg.platform ?? ""
            let devName = msg.deviceName ?? ""
            let sep = (msg.separator?.isEmpty == false) ? msg.separator! : (platform.lowercased() == "windows" ? "\\" : "/")
            let home = msg.homeDir ?? ""
            let dl = msg.downloadDir ?? ""
            let roots = msg.roots ?? []
            DispatchQueue.main.async {
                guard !self.isClosed() else { return }
                let hadInitialPath = !self.state.fileManagerState.remote.currentPath.isEmpty || !self.state.fileManagerState.remote.entries.isEmpty
                var next = self.state
                next.fileManagerState.fsReady = true
                if !platform.isEmpty { next.fileManagerState.remotePlatform = platform }
                if !devName.isEmpty { next.fileManagerState.remoteDeviceName = devName }
                next.fileManagerState.remoteHomeDir = home
                next.fileManagerState.remoteDownloadDir = dl
                next.fileManagerState.remote.separator = sep
                next.fileManagerState.remote.roots = roots
                next.fileManagerState.remote.error = nil
                self.state = next
                if !hadInitialPath {
                    let initialPath = !home.isEmpty ? home : dl
                    self.listRemoteDir(initialPath)
                }
            }

        case FSMessageType.list:
            let reqId = msg.requestId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !msg.isOK {
                let stale = withStateLock { () -> Bool in
                    if !reqId.isEmpty, let pending = fsPendingListRequestId, pending != reqId {
                        return true
                    }
                    fsPendingListRequestId = nil
                    return false
                }
                guard !stale else { return }
                let err = FileManagerErrorText.localized(code: msg.errorCode, fallback: msg.error)
                updateState {
                    $0.fileManagerState.remote.isLoading = false
                    $0.fileManagerState.remote.error = err
                    $0.fileManagerState.bannerError = err
                }
                return
            }
            let assembled: [FSEntry]? = withStateLock {
                guard !closed else { return nil }
                return fsListAssembler.add(msg)
            }
            guard let entries = assembled else { return }
            let accepted = withStateLock { () -> Bool in
                if !reqId.isEmpty, let pending = fsPendingListRequestId, pending != reqId {
                    return false
                }
                fsPendingListRequestId = nil
                return true
            }
            guard accepted else { return }
            let resolvedPath = msg.path ?? ""
            let parentPath = msg.parent ?? ""
            updateState {
                var pane = $0.fileManagerState.remote
                pane.currentPath = resolvedPath
                pane.parentPath = parentPath
                pane.entries = entries
                pane.isLoading = false
                pane.error = nil
                let validPaths = Set(entries.map(\.path))
                pane.selectedPaths = pane.selectedPaths.intersection(validPaths)
                $0.fileManagerState.remote = pane
            }

        case FSMessageType.mkdir, FSMessageType.rename, FSMessageType.delete:
            if !msg.isOK {
                let err = FileManagerErrorText.localized(code: msg.errorCode, fallback: msg.error)
                updateState { $0.fileManagerState.bannerError = err }
                return
            }
            if msgType == FSMessageType.delete, let deleted = msg.paths {
                let deletedSet = Set(deleted)
                updateState { $0.fileManagerState.remote.selectedPaths.subtract(deletedSet) }
            } else if msgType == FSMessageType.rename, let oldPath = msg.path {
                updateState { $0.fileManagerState.remote.selectedPaths.remove(oldPath) }
            }
            refreshRemoteDir()

        case FSMessageType.downloadAck:
            let tid = (msg.transferId?.isEmpty == false ? msg.transferId! : (msg.requestId ?? ""))
            guard !tid.isEmpty else { return }
            if !msg.isOK {
                fileTransferCoordinator?.removeApprovedDownload(transferId: tid)
                let err = FileManagerErrorText.localized(code: msg.errorCode, fallback: msg.error)
                updateState {
                    $0.fileManagerState.queue.markDownloadAck(
                        transferId: tid,
                        fileCount: 0,
                        totalBytes: 0,
                        ok: false,
                        error: err
                    )
                    $0.fileManagerState.bannerError = err
                }
                return
            }
            let fileCount = msg.fileCount ?? 0
            let totalBytes = msg.totalBytes ?? 0
            let emptyDirs = msg.emptyDirs ?? []
            if !emptyDirs.isEmpty, let approvedBase = fileTransferCoordinator?.approvedDownloadDir(for: tid) {
                let fm = FileManager.default
                for rel in emptyDirs {
                    guard let safeRel = FileTransferSafety.safeRelPath(rel) else { continue }
                    var dirURL = approvedBase
                    for seg in safeRel.split(separator: "/").map(String.init) {
                        dirURL = dirURL.appendingPathComponent(seg, isDirectory: true)
                    }
                    if FileTransferSafety.isPathInsideContainer(dirURL, container: approvedBase),
                       FileTransferSafety.isPathInsideContainer(dirURL, container: LocalSandboxFS.documentsURL) {
                        try? fm.createDirectory(at: dirURL, withIntermediateDirectories: true)
                    }
                }
            }
            updateState {
                $0.fileManagerState.queue.markDownloadAck(
                    transferId: tid,
                    fileCount: fileCount,
                    totalBytes: totalBytes,
                    ok: true,
                    error: nil
                )
                let finished = $0.fileManagerState.queue.jobs.first(where: { $0.id == tid })?.status == .completed
                if finished {
                    self.fileTransferCoordinator?.removeApprovedDownload(transferId: tid)
                    self.refreshLocalDir()
                }
            }

        default:
            break
        }
    }
}
