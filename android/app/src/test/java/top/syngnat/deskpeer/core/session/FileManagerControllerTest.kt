package top.syngnat.deskpeer.core.session

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import top.syngnat.deskpeer.core.model.DecodedFileFrame
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.FileComplete
import top.syngnat.deskpeer.core.model.FileManifest
import top.syngnat.deskpeer.core.model.FileTransferCodec
import top.syngnat.deskpeer.core.model.FileTransferPaths
import top.syngnat.deskpeer.core.model.FileTransferWire
import top.syngnat.deskpeer.core.model.FsEntry
import top.syngnat.deskpeer.core.model.FsListAssembler
import top.syngnat.deskpeer.core.model.FsMessage
import top.syngnat.deskpeer.core.model.FsRoot
import top.syngnat.deskpeer.core.model.Permissions
import top.syngnat.deskpeer.core.model.SessionAcceptPayload
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.model.Wire
import java.io.ByteArrayInputStream
import java.io.File
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList

class FileManagerControllerTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun filesSessionRequestOmitsVideoAndUsesFilesOnlyPermissions() {
        val target = Device(id = "target-1", name = "Workstation", platform = "windows")
        val payload = buildSessionRequestPayload(
            guest = false,
            pin = null,
            target = target,
            sessionId = "sess-files-1",
            localDeviceId = "ctrl-1",
            capabilities = listOf("keyboard"),
            videoCodecs = listOf("av1", "vp9", "vp8"),
            videoCodec = "auto",
            transport = "p2p",
            sessionKind = SessionKind.FILES,
        )
        assertEquals(SessionKind.FILES, payload.sessionKind)
        assertTrue(Wire.CAPABILITY_FILES in payload.capabilities)
        assertNull(payload.videoCodecs)
        assertNull(payload.videoCodec)
        assertEquals(Permissions.filesOnly(), payload.requestedPermissions)

        // Older host responding with desktop (even headless=true) must be rejected for files session.
        assertTrue(isFilesAcceptCompatible(true, SessionAcceptPayload(accepted = true, headless = true, sessionKind = SessionKind.FILES)))
        assertFalse(isFilesAcceptCompatible(true, SessionAcceptPayload(accepted = true, headless = true, sessionKind = SessionKind.DESKTOP)))
        assertFalse(isFilesAcceptCompatible(true, SessionAcceptPayload(accepted = true, headless = false, sessionKind = null)))
        assertTrue(isFilesAcceptCompatible(false, SessionAcceptPayload(accepted = true, sessionKind = SessionKind.DESKTOP)))
    }

    @Test
    fun chunkedListResponsesReassembleInOrderAndDropStaleRequests() = runBlocking {
        val dlDir = tempFolder.newFolder("downloads")
        val sentFs = CopyOnWriteArrayList<FsMessage>()
        val controller = newController(dlDir = dlDir, sentFs = sentFs)
        try {
            controller.onFsChannelOpen()
            // Simulate agent hello
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_HELLO,
                    ok = true,
                    platform = "windows",
                    deviceName = "WinPC",
                    separator = "\\",
                    homeDir = "C:\\Users\\Alice",
                    downloadDir = "C:\\Users\\Alice\\Downloads",
                    roots = listOf(
                        FsRoot(id = "all_disks", label = "All Disks", path = "", kind = "all"),
                        FsRoot(id = "home", label = "Home", path = "C:\\Users\\Alice", kind = "quick"),
                    ),
                ).encode(),
            )
            val autoListReq = sentFs.last { it.type == FileTransferWire.FS_MSG_LIST }
            assertEquals("C:\\Users\\Alice", autoListReq.path)
            val reqId = autoListReq.requestId!!

            // Deliver 3 chunks out of order (0, 2, 1)
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    requestId = reqId,
                    path = "C:\\Users\\Alice",
                    parent = "C:\\Users",
                    ok = true,
                    chunkIdx = 0,
                    chunkCnt = 3,
                    entries = listOf(FsEntry(name = "Docs", path = "C:\\Users\\Alice\\Docs", isDir = true)),
                ).encode(),
            )
            // Not complete yet -> still loading
            assertTrue(controller.state.value.remotePane.loading)

            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    requestId = reqId,
                    path = "C:\\Users\\Alice",
                    parent = "C:\\Users",
                    ok = true,
                    chunkIdx = 2,
                    chunkCnt = 3,
                    entries = listOf(FsEntry(name = "z.txt", path = "C:\\Users\\Alice\\z.txt", isDir = false, size = 10L)),
                ).encode(),
            )
            assertTrue(controller.state.value.remotePane.loading)

            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    requestId = reqId,
                    path = "C:\\Users\\Alice",
                    parent = "C:\\Users",
                    ok = true,
                    chunkIdx = 1,
                    chunkCnt = 3,
                    entries = listOf(FsEntry(name = "a.txt", path = "C:\\Users\\Alice\\a.txt", isDir = false, size = 5L)),
                ).encode(),
            )
            val remote = controller.state.value.remotePane
            assertFalse(remote.loading)
            assertEquals(listOf("Docs", "a.txt", "z.txt"), remote.entries.map { it.name })
            assertEquals(listOf("All", "C:", "Users", "Alice"), remote.breadcrumbs.map { it.label })

            // Navigate to another folder; stale response with old reqId must be ignored
            controller.navigateRemote("C:\\Users\\Alice\\Docs")
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    requestId = reqId,
                    path = "C:\\Users\\Alice",
                    ok = true,
                    entries = listOf(FsEntry(name = "stale.txt", path = "C:\\Users\\Alice\\stale.txt")),
                ).encode(),
            )
            assertTrue(controller.state.value.remotePane.loading)
        } finally {
            controller.close()
        }
    }

    @Test
    fun breadcrumbsParseWindowsUncAndPosixPaths() {
        val winCrumbs = FileTransferPaths.buildBreadcrumbs("C:\\Users\\Alice\\Downloads", "\\")
        assertEquals(
            listOf("" to "All", "C:\\" to "C:", "C:\\Users" to "Users", "C:\\Users\\Alice" to "Alice", "C:\\Users\\Alice\\Downloads" to "Downloads"),
            winCrumbs.map { it.path to it.label },
        )

        val driveRoot = FileTransferPaths.buildBreadcrumbs("D:\\", "\\")
        assertEquals(listOf("" to "All", "D:\\" to "D:"), driveRoot.map { it.path to it.label })

        val unc = FileTransferPaths.buildBreadcrumbs("\\\\fileserver\\share\\team\\q4", "\\")
        assertEquals(
            listOf("" to "All", "\\\\fileserver\\share" to "\\\\fileserver\\share", "\\\\fileserver\\share\\team" to "team", "\\\\fileserver\\share\\team\\q4" to "q4"),
            unc.map { it.path to it.label },
        )

        val posix = FileTransferPaths.buildBreadcrumbs("/Users/alice/Documents", "/")
        assertEquals(
            listOf("" to "All", "/Users" to "Users", "/Users/alice" to "alice", "/Users/alice/Documents" to "Documents"),
            posix.map { it.path to it.label },
        )

        val posixRoot = FileTransferPaths.buildBreadcrumbs("/", "/")
        assertEquals(listOf("" to "All", "/" to "/"), posixRoot.map { it.path to it.label })

        val empty = FileTransferPaths.buildBreadcrumbs("", "/")
        assertEquals(listOf("" to "All"), empty.map { it.path to it.label })
    }

    @Test
    fun safeRelPathAndReceiverRejectTraversalAndNeverTrustRemoteDestDir() {
        val badPaths = listOf(
            "",
            "/",
            "/etc/passwd",
            "../secret.txt",
            "sub/../../escape.txt",
            "a\\b.txt",
            "C:/Windows/win.ini",
            "sub/",
            "CON",
            "sub/NUL.txt",
            (1..17).joinToString("/") { "d$it" },
        )
        for (bad in badPaths) {
            assertThrows("expected safeRelPath to reject '$bad'", IllegalArgumentException::class.java) {
                FileTransferPaths.safeRelPath(bad)
            }
        }
        assertEquals("project/src/main.kt", FileTransferPaths.safeRelPath("project/src/main.kt"))

        // Receiver must ignore untrusted manifest.destDir and save strictly inside approved dir
        val approvedDir = tempFolder.newFolder("approved")
        val forbiddenDir = tempFolder.newFolder("forbidden")
        val receiver = FileTransferReceiver(baseDir = approvedDir)
        try {
            val content = "hello secure world".toByteArray(Charsets.UTF_8)
            val sha = sha256Hex(content)
            val id = Wire.newId()
            val manifest = FileManifest(
                id = id,
                name = "note.txt",
                size = content.size.toLong(),
                sha256 = sha,
                destDir = forbiddenDir.absolutePath, // attacker-supplied dest_dir
                relPath = "sub/note.txt",
            )
            assertTrue(receiver.handle(FileTransferCodec.encodeManifest(manifest)).isSuccess)
            assertTrue(receiver.handle(FileTransferCodec.encodeChunk(id, 0L, content)).isSuccess)
            val done = receiver.handle(FileTransferCodec.encodeComplete(FileComplete(id))).getOrThrow()!!
            assertEquals("complete", done.type)
            val savedFile = File(done.path)
            assertTrue(savedFile.canonicalPath.startsWith(approvedDir.canonicalPath))
            assertFalse(File(forbiddenDir, "sub/note.txt").exists())
            assertEquals("hello secure world", savedFile.readText())

            // Traversal relPath must be rejected by receiver
            val evilManifest = manifest.copy(id = Wire.newId(), relPath = "../evil.txt")
            assertTrue(receiver.handle(FileTransferCodec.encodeManifest(evilManifest)).isFailure)
        } finally {
            receiver.close()
        }
    }

    @Test
    fun downloadAckMapsApprovedLocalDirCreatesEmptyDirsAndHandlesOutOfOrderFrames() = runBlocking {
        val defaultDl = tempFolder.newFolder("default_dl")
        val customLocalDir = tempFolder.newFolder("chosen_local")
        val sentFs = CopyOnWriteArrayList<FsMessage>()
        val controller = newController(dlDir = defaultDl, sentFs = sentFs)
        try {
            controller.onFsChannelOpen()
            controller.onFilesChannelOpen()
            controller.navigateLocal(customLocalDir.absolutePath)
            waitUntil { controller.state.value.localPane.currentPath == customLocalDir.absolutePath }

            // Populate remote pane and select a folder
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    path = "/remote",
                    ok = true,
                    entries = listOf(FsEntry(name = "proj", path = "/remote/proj", isDir = true)),
                ).encode(),
            )
            controller.toggleRemoteSelect("/remote/proj")
            controller.downloadSelectedRemoteToLocal()

            val dlReq = sentFs.last { it.type == FileTransferWire.FS_MSG_DOWNLOAD }
            val tid = dlReq.transferId!!
            assertEquals(listOf("/remote/proj"), dlReq.paths)

            // Simulate cross-channel race: file #1 arrives BEFORE download_ack!
            val data1 = "file-one-bytes".toByteArray(Charsets.UTF_8)
            val id1 = Wire.newId()
            controller.handleFilesBinaryFrame(
                FileTransferCodec.encodeManifest(
                    FileManifest(
                        id = id1,
                        name = "one.txt",
                        size = data1.size.toLong(),
                        sha256 = sha256Hex(data1),
                        relPath = "proj/one.txt",
                        transferId = tid,
                    ),
                ),
            )
            controller.handleFilesBinaryFrame(FileTransferCodec.encodeChunk(id1, 0L, data1))
            controller.handleFilesBinaryFrame(FileTransferCodec.encodeComplete(FileComplete(id1)))

            // Must NOT prematurely mark COMPLETED before download_ack arrives
            assertEquals(TransferStatus.ACTIVE, controller.state.value.transfers.first { it.id == tid }.status)

            // Now download_ack arrives with 2 files + 1 empty dir
            val data2 = "second-file".toByteArray(Charsets.UTF_8)
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_DOWNLOAD_ACK,
                    requestId = dlReq.requestId,
                    transferId = tid,
                    ok = true,
                    fileCount = 2,
                    totalBytes = (data1.size + data2.size).toLong(),
                    emptyDirs = listOf("proj/empty_sub"),
                ).encode(),
            )
            assertTrue(File(customLocalDir, "proj/empty_sub").isDirectory)
            assertEquals(TransferStatus.ACTIVE, controller.state.value.transfers.first { it.id == tid }.status)

            // Deliver file #2
            val id2 = Wire.newId()
            controller.handleFilesBinaryFrame(
                FileTransferCodec.encodeManifest(
                    FileManifest(
                        id = id2,
                        name = "two.txt",
                        size = data2.size.toLong(),
                        sha256 = sha256Hex(data2),
                        relPath = "proj/two.txt",
                        transferId = tid,
                    ),
                ),
            )
            controller.handleFilesBinaryFrame(FileTransferCodec.encodeChunk(id2, 0L, data2))
            controller.handleFilesBinaryFrame(FileTransferCodec.encodeComplete(FileComplete(id2)))

            val finishedTask = controller.state.value.transfers.first { it.id == tid }
            assertEquals(TransferStatus.COMPLETED, finishedTask.status)
            assertEquals(2, finishedTask.completedFiles)
            assertEquals("file-one-bytes", File(customLocalDir, "proj/one.txt").readText())
            assertEquals("second-file", File(customLocalDir, "proj/two.txt").readText())
            assertFalse(File(defaultDl, "proj/one.txt").exists())
        } finally {
            controller.close()
        }
    }

    @Test
    fun uploadLocalFolderAndExternalSourceSendsValidFramesWithDestDirAndRelPath() = runBlocking {
        val localRoot = tempFolder.newFolder("local_src")
        val subDir = File(localRoot, "pkg/sub").apply { mkdirs() }
        val sampleFile = File(subDir, "hello.txt").apply { writeText("upload-payload-123") }
        val emptyDir = File(localRoot, "pkg/empty").apply { mkdirs() }
        assertTrue(emptyDir.isDirectory)

        val remoteReceiverDir = tempFolder.newFolder("remote_rx")
        val remoteRx = FileTransferReceiver(baseDir = remoteReceiverDir)
        val sentFs = CopyOnWriteArrayList<FsMessage>()
        val receivedManifests = CopyOnWriteArrayList<FileManifest>()
        val controller = FileManagerController(
            localFs = JvmLocalFsProvider(downloadDir = localRoot),
            isClosed = { false },
            isFsOpen = { true },
            isFilesOpen = { true },
            sendFsRaw = { bytes -> sentFs.add(FsMessage.decode(bytes)); true },
            sendFilesBinary = { frame ->
                val decoded = FileTransferCodec.decode(frame)
                if (decoded is DecodedFileFrame.Manifest) {
                    receivedManifests.add(decoded.manifest)
                }
                remoteRx.handle(frame).isSuccess
            },
            filesBufferedAmount = { 0L },
            ioDispatcher = Dispatchers.IO,
        )
        try {
            controller.onFsChannelOpen()
            controller.onFilesChannelOpen()
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    path = "/remote/inbox",
                    ok = true,
                    entries = emptyList(),
                ).encode(),
            )
            controller.navigateLocal(localRoot.absolutePath)
            waitUntil { controller.state.value.localPane.entries.any { it.name == "pkg" } }

            controller.toggleLocalSelect(File(localRoot, "pkg").absolutePath)
            controller.uploadSelectedLocalToRemote()

            waitUntil { controller.state.value.transfers.any { it.status == TransferStatus.COMPLETED } }
            val uploadedManifest = receivedManifests.single()
            assertEquals("/remote/inbox", uploadedManifest.destDir)
            assertEquals("pkg/sub/hello.txt", uploadedManifest.relPath)
            assertTrue(uploadedManifest.transferId!!.isNotBlank())
            assertEquals("upload-payload-123", File(remoteReceiverDir, "pkg/sub/hello.txt").readText())
            assertTrue(sentFs.any { it.type == FileTransferWire.FS_MSG_MKDIR && it.name == "empty" })

            // External SAF source upload
            val extBytes = "from-saf-picker".toByteArray(Charsets.UTF_8)
            controller.uploadExternalFiles(
                listOf(
                    ExternalUploadSource(
                        name = "picked.bin",
                        size = extBytes.size.toLong(),
                        openStream = { ByteArrayInputStream(extBytes) },
                    ),
                ),
            )
            waitUntil { controller.state.value.transfers.count { it.status == TransferStatus.COMPLETED } == 2 }
            assertEquals("from-saf-picker", File(remoteReceiverDir, "picked.bin").readText())

            // Clear completed removes finished tasks
            controller.clearCompletedTransfers()
            assertTrue(controller.state.value.transfers.isEmpty())
            assertEquals(sampleFile.length(), uploadedManifest.size)
        } finally {
            controller.close()
            remoteRx.close()
        }
    }

    @Test
    fun cancelDownloadSendsCancelTransferAndFilterSelectAllWorks() = runBlocking {
        val dlDir = tempFolder.newFolder("dl_cancel")
        File(dlDir, "alpha.txt").writeText("a")
        File(dlDir, "beta.txt").writeText("b")
        File(dlDir, "gamma.md").writeText("g")
        val sentFs = CopyOnWriteArrayList<FsMessage>()
        val controller = newController(dlDir = dlDir, sentFs = sentFs)
        try {
            controller.onFsChannelOpen()
            controller.onFilesChannelOpen()
            waitUntil { controller.state.value.localPane.entries.size == 3 }

            // Filter + Select All only selects matching entries
            controller.setLocalFilter(".txt")
            assertEquals(listOf("alpha.txt", "beta.txt"), controller.state.value.localPane.filteredEntries.map { it.name })
            controller.toggleLocalSelectAll()
            assertEquals(2, controller.state.value.localPane.selectedPaths.size)
            controller.toggleLocalSelectAll()
            assertTrue(controller.state.value.localPane.selectedPaths.isEmpty())

            // Start remote download and cancel it
            controller.handleFsRawMessage(
                FsMessage(
                    type = FileTransferWire.FS_MSG_LIST,
                    path = "/remote",
                    ok = true,
                    entries = listOf(FsEntry(name = "big.iso", path = "/remote/big.iso", size = 1_000_000L)),
                ).encode(),
            )
            controller.toggleRemoteSelect("/remote/big.iso")
            controller.downloadSelectedRemoteToLocal()
            val tid = controller.state.value.transfers.first().id
            controller.cancelTransfer(tid)

            assertEquals(TransferStatus.CANCELED, controller.state.value.transfers.first { it.id == tid }.status)
            assertTrue(sentFs.any { it.type == FileTransferWire.FS_MSG_CANCEL_TRANSFER && it.transferId == tid })
            controller.toggleQueueExpanded()
            assertTrue(controller.state.value.queueExpanded)
            controller.clearCompletedTransfers()
            assertTrue(controller.state.value.transfers.isEmpty())
        } finally {
            controller.close()
        }
    }

    @Test
    fun fsListAssemblerEvictsOldPendingAssembliesAtCapacity() {
        val assembler = FsListAssembler(maxPending = 2)
        assertNull(assembler.add(FsMessage(type = "list", requestId = "r1", chunkIdx = 0, chunkCnt = 2, entries = listOf(FsEntry(name = "1a")))))
        assertNull(assembler.add(FsMessage(type = "list", requestId = "r2", chunkIdx = 0, chunkCnt = 2, entries = listOf(FsEntry(name = "2a")))))
        assertNull(assembler.add(FsMessage(type = "list", requestId = "r3", chunkIdx = 0, chunkCnt = 2, entries = listOf(FsEntry(name = "3a")))))
        val r2 = assembler.add(FsMessage(type = "list", requestId = "r2", chunkIdx = 1, chunkCnt = 2, entries = listOf(FsEntry(name = "2b"))))
        assertEquals(listOf("2a", "2b"), r2?.map { it.name })
    }

    private fun newController(
        dlDir: File,
        sentFs: CopyOnWriteArrayList<FsMessage>,
        sentFiles: CopyOnWriteArrayList<ByteArray> = CopyOnWriteArrayList(),
    ): FileManagerController = FileManagerController(
        localFs = JvmLocalFsProvider(downloadDir = dlDir),
        isClosed = { false },
        isFsOpen = { true },
        isFilesOpen = { true },
        sendFsRaw = { bytes -> sentFs.add(FsMessage.decode(bytes)); true },
        sendFilesBinary = { bytes -> sentFiles.add(bytes); true },
        filesBufferedAmount = { 0L },
        ioDispatcher = Dispatchers.IO,
    )

    private suspend fun waitUntil(timeoutMs: Long = 3_000L, predicate: () -> Boolean) {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            if (predicate()) return
            delay(15L)
        }
        assertTrue("condition timed out after ${timeoutMs}ms", predicate())
    }

    private fun sha256Hex(data: ByteArray): String =
        MessageDigest.getInstance("SHA-256").digest(data).joinToString("") { "%02x".format(it.toInt() and 0xff) }
}
