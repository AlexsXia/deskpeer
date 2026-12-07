package top.syngnat.deskpeer.host.core

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import top.syngnat.deskpeer.core.model.ControlMessage
import top.syngnat.deskpeer.core.model.FileComplete
import top.syngnat.deskpeer.core.model.FileManifest
import top.syngnat.deskpeer.core.model.FileTransferCodec
import top.syngnat.deskpeer.core.model.FileTransferWire
import top.syngnat.deskpeer.core.model.FsMessage
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.session.JvmLocalFsProvider
import java.io.File
import java.nio.file.Files
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList

class HostFsResponderTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test fun onFilesFrameProcessesMultiChunkUploadStrictlyInFifoOrder() = runBlocking {
        val dlDir = tempFolder.newFolder("host_dl")
        val controlMessages = CopyOnWriteArrayList<ControlMessage>()
        val responder = HostFsResponder(
            deviceName = "Pixel",
            localFs = JvmLocalFsProvider(downloadDir = dlDir),
            isFilesAllowed = { true },
            sendFsRaw = { true },
            sendFilesBinary = { true },
            filesBufferedAmount = { 0L },
            sendControl = { controlMessages.add(it); true },
            ioDispatcher = Dispatchers.IO,
        )
        try {
            val payload = ByteArray(20 * 4096) { i -> ((i * 31) and 0xFF).toByte() }
            val sha256 = MessageDigest.getInstance("SHA-256").digest(payload)
                .joinToString("") { "%02x".format(it.toInt() and 0xFF) }
            val fileId = Wire.newId()
            val manifest = FileManifest(
                id = fileId,
                name = "ordered.bin",
                size = payload.size.toLong(),
                sha256 = sha256,
            )

            // Blast manifest + 20 chunks + complete rapidly onto Dispatchers.IO.
            responder.onFilesFrame(FileTransferCodec.encodeManifest(manifest))
            var offset = 0
            while (offset < payload.size) {
                val end = minOf(payload.size, offset + 4096)
                val chunk = payload.copyOfRange(offset, end)
                responder.onFilesFrame(FileTransferCodec.encodeChunk(fileId, offset.toLong(), chunk, chunk.size))
                offset = end
            }
            responder.onFilesFrame(FileTransferCodec.encodeComplete(FileComplete(id = fileId)))

            val deadline = System.currentTimeMillis() + 5_000L
            while (System.currentTimeMillis() < deadline) {
                if (controlMessages.any { it.type == Wire.CONTROL_FILE_PROGRESS && it.fileDone == true }) break
                delay(20L)
            }
            assertFalse("no transfer errors expected: $controlMessages", controlMessages.any { it.type == "error" })
            assertTrue(controlMessages.any { it.type == Wire.CONTROL_FILE_PROGRESS && it.fileDone == true })
            val written = File(dlDir, "ordered.bin")
            assertTrue(written.isFile)
            assertArrayEquals(payload, written.readBytes())
        } finally {
            responder.close()
        }
    }

    @Test fun allowRootSystemFsFalseBlocksPathsOutsideStorageRootsIncludingTraversal() = runBlocking {
        val allowedDir = tempFolder.newFolder("allowed_root")
        val outsideDir = tempFolder.newFolder("outside_root")
        File(outsideDir, "secret.txt").writeText("top-secret")
        File(allowedDir, "ok.txt").writeText("hello")

        var allowRoot = false
        val fsReplies = CopyOnWriteArrayList<FsMessage>()
        val responder = HostFsResponder(
            deviceName = "Pixel",
            localFs = JvmLocalFsProvider(downloadDir = allowedDir),
            isFilesAllowed = { true },
            sendFsRaw = { fsReplies.add(FsMessage.decode(it)); true },
            sendFilesBinary = { true },
            filesBufferedAmount = { 0L },
            sendControl = { true },
            allowRootSystemFs = { allowRoot },
            ioDispatcher = Dispatchers.IO,
        )
        try {
            // Direct outside path blocked
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_LIST, requestId = "r1", path = outsideDir.absolutePath).encode())
            // Traversal escaping allowedDir blocked
            val traversal = "${allowedDir.absolutePath}/../${outsideDir.name}"
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_LIST, requestId = "r2", path = traversal).encode())
            // Allowed path succeeds
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_LIST, requestId = "r3", path = allowedDir.absolutePath).encode())

            val deadline = System.currentTimeMillis() + 3_000L
            while (System.currentTimeMillis() < deadline && fsReplies.size < 3) delay(15L)
            val r1 = fsReplies.first { it.requestId == "r1" }
            val r2 = fsReplies.first { it.requestId == "r2" }
            val r3 = fsReplies.first { it.requestId == "r3" }
            assertEquals(false, r1.ok)
            assertEquals("permission_denied", r1.errorCode)
            assertEquals(false, r2.ok)
            assertEquals("permission_denied", r2.errorCode)
            assertEquals(true, r3.ok)

            // When allowRootSystemFs is explicitly enabled, outside root is permitted and "/" root is exposed
            allowRoot = true
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_LIST, requestId = "r4", path = outsideDir.absolutePath).encode())
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_ROOTS, requestId = "r5").encode())
            val deadline2 = System.currentTimeMillis() + 3_000L
            while (System.currentTimeMillis() < deadline2 &&
                (fsReplies.none { it.requestId == "r4" } || fsReplies.none { it.requestId == "r5" })
            ) {
                delay(15L)
            }
            val r4 = fsReplies.first { it.requestId == "r4" }
            val r5 = fsReplies.first { it.requestId == "r5" }
            assertEquals(true, r4.ok)
            assertTrue(r4.entries.orEmpty().any { it.name == "secret.txt" })
            assertTrue(r5.roots.orEmpty().any { it.path == "/" })
        } finally {
            responder.close()
        }
    }

    @Test fun uploadDestDirOutsideBoundaryIsRejectedWhenAllowRootSystemFsFalse() = runBlocking {
        val allowedDir = tempFolder.newFolder("allowed_upload")
        val outsideDir = tempFolder.newFolder("outside_upload")
        val controlMessages = CopyOnWriteArrayList<ControlMessage>()
        val responder = HostFsResponder(
            deviceName = "Pixel",
            localFs = JvmLocalFsProvider(downloadDir = allowedDir),
            isFilesAllowed = { true },
            sendFsRaw = { true },
            sendFilesBinary = { true },
            filesBufferedAmount = { 0L },
            sendControl = { controlMessages.add(it); true },
            allowRootSystemFs = { false },
            ioDispatcher = Dispatchers.IO,
        )
        try {
            val payload = "evil".toByteArray()
            val sha256 = MessageDigest.getInstance("SHA-256").digest(payload)
                .joinToString("") { "%02x".format(it.toInt() and 0xFF) }
            val manifest = FileManifest(
                id = Wire.newId(),
                name = "escape.txt",
                size = payload.size.toLong(),
                sha256 = sha256,
                destDir = "${allowedDir.absolutePath}/../${outsideDir.name}",
            )
            responder.onFilesFrame(FileTransferCodec.encodeManifest(manifest))
            val deadline = System.currentTimeMillis() + 3_000L
            while (System.currentTimeMillis() < deadline && controlMessages.none { it.type == "error" }) {
                delay(15L)
            }
            assertTrue("expected file transfer error on outside destDir", controlMessages.any { it.type == "error" })
            assertFalse(File(outsideDir, "escape.txt").exists())
            assertFalse(File(allowedDir, "escape.txt").exists())
        } finally {
            responder.close()
        }
    }

    @Test fun appPrivateDataDirAlwaysBlockedEvenWhenAllowRootSystemFsTrueAndSymlinkEscapesBlocked() = runBlocking {
        val allowedDir = tempFolder.newFolder("allowed_priv_test")
        val privateDataDir = tempFolder.newFolder("data_data_deskpeer")
        val sharedPrefsDir = File(privateDataDir, "shared_prefs").apply { mkdirs() }
        val secretPref = File(sharedPrefsDir, "deskpeer_secure.xml").apply { writeText("<secret/>") }
        val symlinkToPrivate = File(allowedDir, "link_priv")
        val symlinkCreated = runCatching {
            Files.createSymbolicLink(symlinkToPrivate.toPath(), sharedPrefsDir.toPath())
            true
        }.getOrDefault(false)

        val fsReplies = CopyOnWriteArrayList<FsMessage>()
        val controlMessages = CopyOnWriteArrayList<ControlMessage>()
        val responder = HostFsResponder(
            deviceName = "Pixel",
            localFs = JvmLocalFsProvider(downloadDir = allowedDir),
            isFilesAllowed = { true },
            sendFsRaw = { fsReplies.add(FsMessage.decode(it)); true },
            sendFilesBinary = { true },
            filesBufferedAmount = { 0L },
            sendControl = { controlMessages.add(it); true },
            allowRootSystemFs = { true },
            blockedDirs = { listOf(privateDataDir) },
            ioDispatcher = Dispatchers.IO,
        )
        try {
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_LIST, requestId = "p-list", path = sharedPrefsDir.absolutePath).encode())
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_MKDIR, requestId = "p-mkdir", path = sharedPrefsDir.absolutePath, name = "evil").encode())
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_RENAME, requestId = "p-rename", path = secretPref.absolutePath, name = "stolen.xml").encode())
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_DELETE, requestId = "p-del", paths = listOf(secretPref.absolutePath)).encode())
            responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_DOWNLOAD, requestId = "p-dl", paths = listOf(secretPref.absolutePath)).encode())
            val expectedIds = mutableListOf("p-list", "p-mkdir", "p-rename", "p-del", "p-dl")
            if (symlinkCreated) {
                responder.onFsMessage(FsMessage(type = FileTransferWire.FS_MSG_LIST, requestId = "p-sym", path = symlinkToPrivate.absolutePath).encode())
                expectedIds.add("p-sym")
            }

            // Upload with destDir inside app-private dir must also fail even with allowRootSystemFs = true
            val payload = "tamper".toByteArray()
            val sha256 = MessageDigest.getInstance("SHA-256").digest(payload)
                .joinToString("") { "%02x".format(it.toInt() and 0xFF) }
            responder.onFilesFrame(
                FileTransferCodec.encodeManifest(
                    FileManifest(
                        id = Wire.newId(),
                        name = "tamper.xml",
                        size = payload.size.toLong(),
                        sha256 = sha256,
                        destDir = sharedPrefsDir.absolutePath,
                    ),
                ),
            )

            val deadline = System.currentTimeMillis() + 3_000L
            while (System.currentTimeMillis() < deadline &&
                (expectedIds.any { id -> fsReplies.none { it.requestId == id } } || controlMessages.none { it.type == "error" })
            ) {
                delay(15L)
            }
            for (id in expectedIds) {
                val reply = fsReplies.first { it.requestId == id }
                assertEquals("expected $id rejected", false, reply.ok)
                assertEquals("expected $id permission_denied", "permission_denied", reply.errorCode)
            }
            assertTrue("expected upload into app-private dataDir rejected", controlMessages.any { it.type == "error" })
            assertTrue("secret pref must remain untouched", secretPref.isFile)
            assertFalse("tampered file must not exist", File(sharedPrefsDir, "tamper.xml").exists())

            if (symlinkCreated) {
                val topLevelSymlinkFile = File(allowedDir, "link_secret.xml")
                Files.createSymbolicLink(topLevelSymlinkFile.toPath(), secretPref.toPath())
                val collected = JvmLocalFsProvider(downloadDir = allowedDir).collectUploadItems(listOf(topLevelSymlinkFile.absolutePath))
                assertTrue("top-level symlink must not be collected for upload/download", collected.isFailure)
            }
        } finally {
            responder.close()
        }
    }
}
