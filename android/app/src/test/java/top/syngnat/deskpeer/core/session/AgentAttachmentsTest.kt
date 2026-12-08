package top.syngnat.deskpeer.core.session

import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.AgentAttachment
import top.syngnat.deskpeer.core.model.AgentCatalog
import top.syngnat.deskpeer.core.model.AgentDescriptor
import top.syngnat.deskpeer.core.model.AgentMessage
import top.syngnat.deskpeer.core.model.AgentStreamEvent
import top.syngnat.deskpeer.core.model.Wire
import java.security.MessageDigest

class AgentAttachmentsTest {

    private fun codexCatalogMsg(): AgentMessage = AgentMessage(
        type = Wire.AGENT_MSG_CATALOG,
        catalog = AgentCatalog(
            defaultAgentId = "codex",
            defaultCwd = "/work/deskpeer",
            allowedRoots = listOf("/work/deskpeer"),
            agents = listOf(
                AgentDescriptor(
                    id = "codex",
                    name = "OpenAI Codex CLI",
                    available = true,
                    supportsStream = true,
                    supportsPty = true,
                    modes = listOf("approve-for-me", "read-only"),
                    defaultMode = "approve-for-me",
                ),
            ),
        ),
    )

    @Test
    fun uploadAckAttachmentOnlySendAndRetryWork() {
        val sent = mutableListOf<AgentMessage>()
        val controller = AgentSessionController(
            isClosed = { false },
            isChannelOpen = { true },
            sendRaw = { bytes ->
                sent.add(Wire.json.decodeFromString(String(bytes, Charsets.UTF_8)))
                true
            },
            postDelayedMain = { _, _ -> },
        )
        controller.handleRawMessage(Wire.json.encodeToString(codexCatalogMsg()))
        sent.clear()

        val payload = "png-image-payload-for-test".toByteArray(Charsets.UTF_8)
        val expectedSha = MessageDigest.getInstance("SHA-256")
            .digest(payload)
            .joinToString("") { "%02x".format(it) }

        val uploadId = controller.uploadAgentAttachment("screen shot.png", "image/png", payload)
        assertNotNull(uploadId)
        assertEquals(3, sent.size)
        assertEquals(Wire.AGENT_MSG_UPLOAD_START, sent[0].type)
        assertEquals("screen shot.png", sent[0].fileName)
        assertEquals(Wire.AGENT_MSG_UPLOAD_CHUNK, sent[1].type)
        assertEquals(Wire.AGENT_MSG_UPLOAD_FINISH, sent[2].type)
        assertEquals(expectedSha, sent[2].sha256)

        // While uploading (before ack), sendAgentPrompt is blocked.
        assertTrue(controller.state.value.hasUploadingAttachments)
        assertFalse(controller.sendAgentPrompt(""))

        // Host acks upload -> attachment becomes ready.
        val ack = AgentMessage(
            type = Wire.AGENT_MSG_UPLOAD_ACK,
            uploadId = uploadId,
            attachment = AgentAttachment(
                id = uploadId!!,
                name = "screen shot.png",
                mimeType = "image/png",
                size = payload.size.toLong(),
                isImage = true,
                relPath = ".deskpeer-attachments/abc_screen_shot.png",
            ),
        )
        controller.handleRawMessage(Wire.json.encodeToString(ack))
        assertFalse(controller.state.value.hasUploadingAttachments)
        assertTrue(controller.state.value.hasReadyAttachments)

        // Attachment-only send succeeds and clears pending attachments.
        sent.clear()
        assertTrue(controller.sendAgentPrompt(""))
        assertEquals(1, sent.size)
        val runMsg = sent.single()
        assertEquals(Wire.AGENT_MSG_RUN, runMsg.type)
        assertEquals(listOf(uploadId), runMsg.attachmentIds)
        assertTrue(controller.state.value.pendingAttachments.isEmpty())
        assertEquals(1, controller.state.value.messages.first().attachments.size)

        // Run-scoped CLI error event sets assistant card error ONLY (does NOT duplicate into top-level error).
        val runId = runMsg.runId!!
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage(
                    type = Wire.AGENT_MSG_EVENT,
                    runId = runId,
                    event = AgentStreamEvent(
                        kind = Wire.AGENT_EVENT_ERROR,
                        text = "agent exited with code 2: unexpected flag",
                    ),
                ),
            ),
        )
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage(
                    type = Wire.AGENT_MSG_EVENT,
                    runId = runId,
                    event = AgentStreamEvent(
                        kind = Wire.AGENT_EVENT_TURN_DONE,
                        exitCode = 2,
                        error = "agent exited with code 2: unexpected flag",
                    ),
                ),
            ),
        )
        val afterErr = controller.state.value
        assertNull("run-scoped CLI error must not duplicate into top banner", afterErr.error)
        val failedAssistant = afterErr.messages.last()
        assertEquals("agent exited with code 2: unexpected flag", failedAssistant.error)

        // Retry re-sends original prompt & attachmentIds.
        sent.clear()
        assertTrue(controller.retryAgentMessage(failedAssistant.id))
        val retryRun = sent.firstOrNull { it.type == Wire.AGENT_MSG_RUN }
        assertNotNull(retryRun)
        assertEquals(listOf(uploadId), retryRun!!.attachmentIds)
    }

    @Test
    fun removePendingAttachmentSendsCancelAndClearsState() {
        val sent = mutableListOf<AgentMessage>()
        val controller = AgentSessionController(
            isClosed = { false },
            isChannelOpen = { true },
            sendRaw = { bytes ->
                sent.add(Wire.json.decodeFromString(String(bytes, Charsets.UTF_8)))
                true
            },
            postDelayedMain = { _, _ -> },
        )
        controller.handleRawMessage(Wire.json.encodeToString(codexCatalogMsg()))
        val uploadId = controller.uploadAgentAttachment("notes.txt", "text/plain", "hello".toByteArray())!!
        sent.clear()

        controller.removeAgentAttachment(uploadId)
        assertTrue(controller.state.value.pendingAttachments.isEmpty())
        assertEquals(1, sent.size)
        assertEquals(Wire.AGENT_MSG_UPLOAD_CANCEL, sent.single().type)
        assertEquals(uploadId, sent.single().uploadId)
    }

    @Test
    fun uploadMessagesAndAttachmentModelRoundTrip() {
        val original = AgentMessage(
            type = Wire.AGENT_MSG_UPLOAD_ACK,
            uploadId = "up-1",
            attachment = AgentAttachment(
                id = "up-1",
                name = "error.png",
                mimeType = "image/png",
                size = 1024L,
                isImage = true,
                relPath = ".deskpeer-attachments/up-1_error.png",
            ),
        )
        val json = Wire.json.encodeToString(original)
        val decoded = Wire.json.decodeFromString<AgentMessage>(json)
        assertEquals(original, decoded)
    }

    @Test
    fun retryTextOnlyDoesNotStealPendingAttachmentsAndRunErrorDoesNotDuplicateBanner() {
        val sent = mutableListOf<AgentMessage>()
        val controller = AgentSessionController(
            isClosed = { false },
            isChannelOpen = { true },
            sendRaw = { bytes ->
                sent.add(Wire.json.decodeFromString(String(bytes, Charsets.UTF_8)))
                true
            },
            postDelayedMain = { _, _ -> },
        )
        controller.handleRawMessage(Wire.json.encodeToString(codexCatalogMsg()))
        sent.clear()

        // Send a plain text prompt (no attachments).
        assertTrue(controller.sendAgentPrompt("hello"))
        val firstRunId = sent.single().runId!!

        // Host returns a run-scoped CLI error event -> goes ONLY to assistant card, NOT top-level state.error.
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage(
                    type = Wire.AGENT_MSG_EVENT,
                    runId = firstRunId,
                    event = AgentStreamEvent(
                        kind = Wire.AGENT_EVENT_ERROR,
                        text = "cli failed",
                    ),
                ),
            ),
        )
        assertNull("run-scoped AgentEventError must not duplicate into top banner", controller.state.value.error)
        val failedId = controller.state.value.messages.last().id
        assertNotNull(controller.state.value.messages.last().error)

        // Stage an unrelated pending attachment in composer, then retry the failed text-only message.
        val unrelatedId = controller.uploadAgentAttachment("draft.txt", "text/plain", "abc".toByteArray())!!
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage(
                    type = Wire.AGENT_MSG_UPLOAD_ACK,
                    uploadId = unrelatedId,
                    attachment = AgentAttachment(id = unrelatedId, name = "draft.txt", size = 3L),
                ),
            ),
        )
        sent.clear()

        assertTrue(controller.retryAgentMessage(failedId))
        val retryRun = sent.single()
        assertEquals("hello", retryRun.prompt)
        assertNull("text-only retry must NOT steal unrelated pending attachments", retryRun.attachmentIds)
        assertEquals(
            "retry must preserve unrelated composer pending attachments",
            listOf(unrelatedId),
            controller.state.value.pendingAttachments.map { it.id },
        )
    }
}
