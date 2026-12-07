package top.syngnat.deskpeer.host.core

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import top.syngnat.deskpeer.core.model.ControlMessage
import top.syngnat.deskpeer.core.model.FileCancel
import top.syngnat.deskpeer.core.model.FileComplete
import top.syngnat.deskpeer.core.model.FileManifest
import top.syngnat.deskpeer.core.model.FileTransferCodec
import top.syngnat.deskpeer.core.model.FileTransferWire
import top.syngnat.deskpeer.core.model.FsEntry
import top.syngnat.deskpeer.core.model.FsMessage
import top.syngnat.deskpeer.core.model.FsRoot
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.session.FileTransferReceiver
import top.syngnat.deskpeer.core.session.LocalFsProvider
import java.io.File
import java.io.FileInputStream
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap

/**
 * Host-side responder for DeskPeer's `fs` (JSON browse/mutate) and `files` (binary transfer)
 * DataChannels, reusing [LocalFsProvider] and [FileTransferReceiver].
 */
@OptIn(ExperimentalCoroutinesApi::class)
internal class HostFsResponder(
    private val deviceName: String,
    private val localFs: LocalFsProvider,
    private val isFilesAllowed: () -> Boolean,
    private val sendFsRaw: (ByteArray) -> Boolean,
    private val sendFilesBinary: (ByteArray) -> Boolean,
    private val filesBufferedAmount: () -> Long,
    private val sendControl: (ControlMessage) -> Boolean,
    private val allowRootSystemFs: () -> Boolean = { false },
    private val blockedDirs: () -> List<File> = { emptyList() },
    ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
) {
    private val scope = CoroutineScope(SupervisorJob() + ioDispatcher)
    private val filesSerialDispatcher = ioDispatcher.limitedParallelism(1)
    private val activeDownloads = ConcurrentHashMap<String, Job>()
    private val receiver = FileTransferReceiver(
        baseDir = localFs.defaultDownloadDir(),
        destResolver = { manifest ->
            val rawDest = manifest.destDir?.trim().orEmpty()
            if (rawDest.isEmpty()) {
                if (isBlockedPath(localFs.defaultDownloadDir().absolutePath)) {
                    throw SecurityException("Destination path is protected")
                }
                null
            } else {
                if (!isPathWithinBoundary(rawDest)) {
                    throw SecurityException("Destination path outside allowed storage roots")
                }
                File(rawDest).takeIf { it.isDirectory && it.canWrite() }
            }
        },
    )

    fun onFsChannelOpen() {
        val roots = effectiveRoots()
        val downloadDir = localFs.defaultDownloadDir().absolutePath
        val homeDir = roots.firstOrNull { it.path.isNotEmpty() }?.path ?: downloadDir
        val hello = FsMessage(
            type = FileTransferWire.FS_MSG_HELLO,
            ok = true,
            platform = "android",
            deviceName = deviceName,
            separator = "/",
            homeDir = homeDir,
            downloadDir = downloadDir,
            roots = roots,
        )
        sendFsRaw(hello.encode())
    }

    fun onFsMessage(raw: ByteArray) {
        if (raw.size > FileTransferWire.MAX_FS_INCOMING_BYTES) return
        val msg = runCatching { FsMessage.decode(raw) }.getOrNull() ?: return
        if (!isFilesAllowed()) {
            sendFsError(msg.type, msg.requestId, "permission_disabled", "File transfer is disabled")
            return
        }
        scope.launch {
            when (msg.type) {
                FileTransferWire.FS_MSG_ROOTS -> handleRoots(msg)
                FileTransferWire.FS_MSG_LIST -> handleList(msg)
                FileTransferWire.FS_MSG_MKDIR -> handleMkdir(msg)
                FileTransferWire.FS_MSG_RENAME -> handleRename(msg)
                FileTransferWire.FS_MSG_DELETE -> handleDelete(msg)
                FileTransferWire.FS_MSG_DOWNLOAD -> handleDownload(msg)
                FileTransferWire.FS_MSG_CANCEL_TRANSFER -> {
                    msg.transferId?.let { id -> activeDownloads.remove(id)?.cancel() }
                }
            }
        }
    }

    fun onFilesFrame(raw: ByteArray) {
        if (!isFilesAllowed()) return
        scope.launch(filesSerialDispatcher) {
            val handled = runCatching { receiver.handle(raw) }.fold(
                onSuccess = { it },
                onFailure = { Result.failure(it) },
            )
            handled.fold(
                onSuccess = { event ->
                    if (event != null && (event.type == "progress" || event.type == "complete")) {
                        sendControl(
                            ControlMessage(
                                type = Wire.CONTROL_FILE_PROGRESS,
                                fileId = event.manifest.id,
                                fileName = event.manifest.name,
                                filePath = event.path.takeIf { it.isNotBlank() },
                                fileDone = event.type == "complete",
                                sent = event.received,
                                total = event.total,
                            ),
                        )
                    }
                },
                onFailure = { err ->
                    sendControl(
                        ControlMessage(
                            type = "error",
                            code = Wire.ERROR_CODE_FILE_TRANSFER,
                            message = err.message ?: "file transfer failed",
                        ),
                    )
                },
            )
        }
    }

    fun close() {
        activeDownloads.values.forEach { it.cancel() }
        activeDownloads.clear()
        receiver.close()
        scope.cancel()
    }

    private fun handleRoots(req: FsMessage) {
        val resp = FsMessage(
            type = FileTransferWire.FS_MSG_ROOTS,
            requestId = req.requestId,
            ok = true,
            roots = effectiveRoots(),
        )
        sendFsRaw(resp.encode())
    }

    private fun handleList(req: FsMessage) {
        val requested = req.path.orEmpty()
        if (requested.isNotBlank() && !isPathWithinBoundary(requested)) {
            sendFsError(FileTransferWire.FS_MSG_LIST, req.requestId, "permission_denied", "Path outside allowed storage roots")
            return
        }
        val res = localFs.listDir(requested)
        if (res.error != null) {
            sendFsError(
                type = FileTransferWire.FS_MSG_LIST,
                requestId = req.requestId,
                errorCode = res.errorCode?.name?.lowercase() ?: "dir_unavailable",
                error = res.error,
            )
            return
        }
        if (res.resolvedPath.isNotBlank() && !isPathWithinBoundary(res.resolvedPath)) {
            sendFsError(FileTransferWire.FS_MSG_LIST, req.requestId, "permission_denied", "Path outside allowed storage roots")
            return
        }
        val filtered = res.entries.filter { entry -> entry.path.isBlank() || !isBlockedPath(entry.path) }
        val chunks = chunkEntries(filtered)
        chunks.forEachIndexed { idx, chunk ->
            val resp = FsMessage(
                type = FileTransferWire.FS_MSG_LIST,
                requestId = req.requestId,
                ok = true,
                path = res.resolvedPath,
                parent = res.parentPath,
                entries = chunk,
                chunkIdx = idx,
                chunkCnt = chunks.size,
            )
            sendFsRaw(resp.encode())
        }
    }

    private fun handleMkdir(req: FsMessage) {
        val parent = req.path.orEmpty()
        val name = req.name.orEmpty()
        if (!isPathWithinBoundary(parent) || (name.isNotBlank() && !isPathWithinBoundary(File(parent, name).path))) {
            sendFsError(FileTransferWire.FS_MSG_MKDIR, req.requestId, "permission_denied", "Path outside allowed storage roots")
            return
        }
        val result = localFs.makeDir(parent, name)
        result.fold(
            onSuccess = { entry ->
                sendFsRaw(
                    FsMessage(
                        type = FileTransferWire.FS_MSG_MKDIR,
                        requestId = req.requestId,
                        ok = true,
                        entry = entry,
                    ).encode(),
                )
            },
            onFailure = { err ->
                sendFsError(FileTransferWire.FS_MSG_MKDIR, req.requestId, "mkdir_failed", err.message ?: "mkdir failed")
            },
        )
    }

    private fun handleRename(req: FsMessage) {
        val src = req.path.orEmpty()
        val newName = req.name?.takeIf { it.isNotBlank() } ?: req.newPath?.substringAfterLast('/').orEmpty()
        val targetPath = File(File(src).parentFile ?: File("/"), newName).path
        if (!isPathWithinBoundary(src) || (newName.isNotBlank() && !isPathWithinBoundary(targetPath))) {
            sendFsError(FileTransferWire.FS_MSG_RENAME, req.requestId, "permission_denied", "Path outside allowed storage roots")
            return
        }
        val result = localFs.renamePath(src, newName)
        result.fold(
            onSuccess = { updatedPath ->
                sendFsRaw(
                    FsMessage(
                        type = FileTransferWire.FS_MSG_RENAME,
                        requestId = req.requestId,
                        ok = true,
                        path = updatedPath,
                    ).encode(),
                )
            },
            onFailure = { err ->
                sendFsError(FileTransferWire.FS_MSG_RENAME, req.requestId, "rename_failed", err.message ?: "rename failed")
            },
        )
    }

    private fun handleDelete(req: FsMessage) {
        val targets = req.paths.orEmpty().ifEmpty { listOfNotNull(req.path) }
        if (targets.any { !isPathWithinBoundary(it) }) {
            sendFsError(FileTransferWire.FS_MSG_DELETE, req.requestId, "permission_denied", "Path outside allowed storage roots")
            return
        }
        val result = localFs.deletePaths(targets)
        result.fold(
            onSuccess = {
                sendFsRaw(
                    FsMessage(
                        type = FileTransferWire.FS_MSG_DELETE,
                        requestId = req.requestId,
                        ok = true,
                    ).encode(),
                )
            },
            onFailure = { err ->
                sendFsError(FileTransferWire.FS_MSG_DELETE, req.requestId, "delete_failed", err.message ?: "delete failed")
            },
        )
    }

    private fun handleDownload(req: FsMessage) {
        val paths = req.paths.orEmpty().ifEmpty { listOfNotNull(req.path) }
        val transferId = req.transferId?.takeIf { it.isNotBlank() } ?: Wire.newId()
        if (paths.any { !isPathWithinBoundary(it) }) {
            sendFsError(FileTransferWire.FS_MSG_DOWNLOAD_ACK, req.requestId, "permission_denied", "Path outside allowed storage roots")
            return
        }
        val collected = localFs.collectUploadItems(paths)
        collected.fold(
            onFailure = { err ->
                sendFsError(FileTransferWire.FS_MSG_DOWNLOAD_ACK, req.requestId, "download_failed", err.message ?: "download failed")
            },
            onSuccess = { (items, totalBytes) ->
                if (items.any { !isPathWithinBoundary(it.localPath) }) {
                    sendFsError(FileTransferWire.FS_MSG_DOWNLOAD_ACK, req.requestId, "permission_denied", "Path outside allowed storage roots")
                    return
                }
                val files = items.filter { !it.isDir }
                val emptyDirs = items.filter { it.isDir }.map { it.relPath }
                sendFsRaw(
                    FsMessage(
                        type = FileTransferWire.FS_MSG_DOWNLOAD_ACK,
                        requestId = req.requestId,
                        transferId = transferId,
                        ok = true,
                        fileCount = files.size,
                        totalBytes = totalBytes,
                        emptyDirs = emptyDirs.takeIf { it.isNotEmpty() },
                    ).encode(),
                )
                val job = scope.launch {
                    streamFiles(transferId, files)
                }
                activeDownloads[transferId] = job
                job.invokeOnCompletion { activeDownloads.remove(transferId, job) }
            },
        )
    }

    private suspend fun streamFiles(transferId: String, files: List<top.syngnat.deskpeer.core.session.LocalTransferItem>) {
        val batchId = Wire.newId()
        files.forEachIndexed { index, item ->
            val fileId = Wire.newId()
            val file = File(item.localPath)
            if (!file.isFile) return@forEachIndexed
            try {
                val sha256 = sha256File(file)
                val manifest = FileManifest(
                    id = fileId,
                    name = file.name,
                    size = file.length(),
                    sha256 = sha256,
                    batchId = batchId,
                    batchIndex = index,
                    batchCount = files.size,
                    relPath = item.relPath,
                    transferId = transferId,
                )
                waitBackpressure()
                if (!sendFilesBinary(FileTransferCodec.encodeManifest(manifest))) return
                val buf = ByteArray(FileTransferWire.CHUNK_SIZE)
                var offset = 0L
                FileInputStream(file).use { input ->
                    while (scope.isActive) {
                        val read = input.read(buf)
                        if (read <= 0) break
                        waitBackpressure()
                        val frame = FileTransferCodec.encodeChunk(fileId, offset, buf, read)
                        if (!sendFilesBinary(frame)) return
                        offset += read
                    }
                }
                waitBackpressure()
                sendFilesBinary(FileTransferCodec.encodeComplete(FileComplete(id = fileId)))
            } catch (cancel: CancellationException) {
                sendFilesBinary(FileTransferCodec.encodeCancel(FileCancel(id = fileId, reason = "cancelled")))
                throw cancel
            } catch (err: Throwable) {
                sendFilesBinary(FileTransferCodec.encodeCancel(FileCancel(id = fileId, reason = err.message ?: "read failed")))
            }
        }
    }

    private suspend fun waitBackpressure() {
        while (scope.isActive && filesBufferedAmount() > FileTransferWire.MAX_BUFFERED_BYTES) {
            delay(15L)
        }
    }

    private fun chunkEntries(entries: List<FsEntry>): List<List<FsEntry>> {
        if (entries.isEmpty()) return listOf(emptyList())
        val chunks = mutableListOf<List<FsEntry>>()
        var current = mutableListOf<FsEntry>()
        var approxBytes = 256
        for (entry in entries) {
            val est = entry.name.length * 2 + entry.path.length * 2 + 128
            if (current.isNotEmpty() && approxBytes + est > FileTransferWire.MAX_FS_FRAME_BYTES) {
                chunks.add(current)
                current = mutableListOf()
                approxBytes = 256
            }
            current.add(entry)
            approxBytes += est
        }
        if (current.isNotEmpty()) chunks.add(current)
        return chunks
    }

    private fun sha256File(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        val buf = ByteArray(64 * 1024)
        FileInputStream(file).use { input ->
            while (true) {
                val read = input.read(buf)
                if (read <= 0) break
                digest.update(buf, 0, read)
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it.toInt() and 0xff) }
    }

    private fun effectiveRoots(): List<FsRoot> {
        val base = localFs.listRoots()
        if (!allowRootSystemFs() || base.any { it.path == "/" }) return base
        return base + FsRoot(id = "system-root", label = "System /", path = "/", kind = "drive")
    }

    private fun isBlockedPath(rawPath: String): Boolean {
        val trimmed = rawPath.trim()
        if (trimmed.isEmpty()) return false
        val file = File(trimmed)
        val candidates = buildList {
            runCatching { file.canonicalPath }.getOrNull()?.let { add(it) }
            runCatching { file.toPath().toAbsolutePath().normalize().toString() }.getOrNull()?.let { add(it) }
        }
        if (candidates.isEmpty()) return true
        val blocked = blockedDirs().flatMap { dir ->
            buildList {
                runCatching { dir.canonicalPath }.getOrNull()?.let { add(it) }
                runCatching { dir.toPath().toAbsolutePath().normalize().toString() }.getOrNull()?.let { add(it) }
            }
        }.distinct()
        return blocked.any { root ->
            val prefix = root.trimEnd(File.separatorChar) + File.separator
            candidates.any { cand -> cand == root || cand.startsWith(prefix) }
        }
    }

    private fun isPathWithinBoundary(rawPath: String): Boolean {
        val trimmed = rawPath.trim()
        if (trimmed.isEmpty()) return false
        if (isBlockedPath(trimmed)) return false
        if (allowRootSystemFs()) return true
        val targetCanon = runCatching { File(trimmed).canonicalPath }.getOrNull() ?: return false
        val roots = buildList {
            localFs.listRoots().forEach { if (it.path.isNotBlank()) add(it.path) }
            add(localFs.defaultDownloadDir().absolutePath)
        }.mapNotNull { runCatching { File(it).canonicalPath }.getOrNull() }.distinct()
        return roots.any { root ->
            targetCanon == root || targetCanon.startsWith(root.trimEnd(File.separatorChar) + File.separator)
        }
    }

    private fun sendFsError(type: String, requestId: String?, errorCode: String, error: String) {
        sendFsRaw(
            FsMessage(
                type = type,
                requestId = requestId,
                ok = false,
                errorCode = errorCode,
                error = error,
            ).encode(),
        )
    }
}
