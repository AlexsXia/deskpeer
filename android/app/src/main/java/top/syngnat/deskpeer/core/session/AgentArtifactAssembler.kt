package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.AgentArtifact
import top.syngnat.deskpeer.core.model.AgentAttachment
import top.syngnat.deskpeer.core.model.AgentMessage
import top.syngnat.deskpeer.core.model.Wire
import java.io.ByteArrayOutputStream
import java.security.MessageDigest

internal class AgentArtifactAssembler {
    private data class InFlightArtifact(
        val requestId: String,
        val artifact: AgentArtifact,
        val attachment: AgentAttachment?,
        val buffer: ByteArrayOutputStream = ByteArrayOutputStream(),
        var totalBytes: Long = 0L,
    )

    private val inFlight = HashMap<String, InFlightArtifact>()

    fun onMeta(msg: AgentMessage): AgentArtifactDownload? {
        val artifact = msg.artifact ?: return null
        val id = msg.artifactId?.takeIf { it.isNotBlank() } ?: artifact.id.takeIf { it.isNotBlank() } ?: return null
        inFlight[id] = InFlightArtifact(
            requestId = msg.requestId.orEmpty(),
            artifact = artifact,
            attachment = msg.attachment,
        )
        return AgentArtifactDownload(
            artifact = artifact,
            attachment = msg.attachment,
            downloading = true,
        )
    }

    fun onChunk(msg: AgentMessage): AgentArtifactDownload? {
        val id = msg.artifactId?.takeIf { it.isNotBlank() } ?: return null
        val entry = inFlight[id] ?: return null
        val chunk = runCatching { AgentMessage.decodeArtifactData(msg.data) }.getOrElse { err ->
            inFlight.remove(id)
            return AgentArtifactDownload(
                artifact = entry.artifact,
                attachment = entry.attachment,
                downloading = false,
                error = err.message ?: "Invalid artifact chunk",
            )
        }
        if (entry.totalBytes + chunk.size > Wire.AGENT_MAX_ARTIFACT_BYTES) {
            inFlight.remove(id)
            return AgentArtifactDownload(
                artifact = entry.artifact,
                attachment = entry.attachment,
                downloading = false,
                error = "Artifact exceeds 20 MB limit",
            )
        }
        entry.buffer.write(chunk)
        entry.totalBytes += chunk.size
        return null
    }

    fun onDone(msg: AgentMessage): AgentArtifactDownload? {
        val id = msg.artifactId?.takeIf { it.isNotBlank() } ?: return null
        val entry = inFlight.remove(id) ?: return null
        val bytes = entry.buffer.toByteArray()
        val expectedSha = msg.sha256?.trim()?.lowercase()?.takeIf { it.isNotEmpty() }
            ?: entry.artifact.sha256.trim().lowercase()
        if (expectedSha.isNotEmpty()) {
            val actualSha = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { "%02x".format(it) }
            if (actualSha != expectedSha) {
                return AgentArtifactDownload(
                    artifact = entry.artifact,
                    attachment = entry.attachment,
                    downloading = false,
                    error = "Artifact checksum mismatch",
                )
            }
        }
        return AgentArtifactDownload(
            artifact = entry.artifact,
            attachment = entry.attachment,
            bytes = bytes,
            downloading = false,
            error = null,
        )
    }

    fun clear() {
        inFlight.clear()
    }
}
