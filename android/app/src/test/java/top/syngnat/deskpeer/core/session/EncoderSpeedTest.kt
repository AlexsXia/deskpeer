package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.ControlMessage
import top.syngnat.deskpeer.core.model.VideoSettings
import top.syngnat.deskpeer.core.model.Wire

class EncoderSpeedTest {
    @Test
    fun wireParsingNormalizesUnknownToAutoAndParsesActiveLevels() {
        assertEquals(EncoderSpeed.AUTO, EncoderSpeed.fromWire(null))
        assertEquals(EncoderSpeed.AUTO, EncoderSpeed.fromWire(""))
        assertEquals(EncoderSpeed.AUTO, EncoderSpeed.fromWire("auto"))
        assertEquals(EncoderSpeed.AUTO, EncoderSpeed.fromWire("unknown"))
        assertEquals(EncoderSpeed.QUALITY, EncoderSpeed.fromWire(" quality "))
        assertEquals(EncoderSpeed.BALANCED, EncoderSpeed.fromWire("BALANCED"))
        assertEquals(EncoderSpeed.FAST, EncoderSpeed.fromWire("fast"))

        assertNull(EncoderSpeed.fromWireActive(null))
        assertNull(EncoderSpeed.fromWireActive(""))
        assertNull(EncoderSpeed.fromWireActive("auto"))
        assertEquals(EncoderSpeed.QUALITY, EncoderSpeed.fromWireActive("quality"))
        assertEquals(EncoderSpeed.BALANCED, EncoderSpeed.fromWireActive("balanced"))
        assertEquals(EncoderSpeed.FAST, EncoderSpeed.fromWireActive("fast"))
    }

    @Test
    fun autoSpeedOmitsWireFieldAndDecodesOldAgentPayloadsWithoutField() {
        val autoMsg = ControlMessage(
            type = "video.settings",
            video = VideoSettings(
                fps = 60,
                width = 1920,
                height = 1080,
                codec = "auto",
                encoderSpeed = EncoderSpeed.AUTO.wireValue,
            ),
        )
        val autoJson = Wire.json.encodeToString(ControlMessage.serializer(), autoMsg)
        assertFalse("auto speed must be omitted on wire: $autoJson", autoJson.contains("encoder_speed"))

        val manualMsg = ControlMessage(
            type = "video.settings",
            video = VideoSettings(
                fps = 60,
                width = 1920,
                height = 1080,
                codec = "av1",
                encoderSpeed = EncoderSpeed.QUALITY.wireValue,
            ),
        )
        val manualJson = Wire.json.encodeToString(ControlMessage.serializer(), manualMsg)
        assertTrue(manualJson.contains("\"encoder_speed\":\"quality\""))

        // Legacy agent video.status without encoder_speed_active decodes cleanly.
        val legacyStatus = Wire.json.decodeFromString(
            ControlMessage.serializer(),
            """{"type":"video.status","codec":"av1","video":{"fps":60,"width":1920,"height":1080,"codec":"av1"}}""",
        )
        assertNull(legacyStatus.video?.encoderSpeedActive)

        // New agent video.status with encoder_speed_active decodes cleanly.
        val newStatus = Wire.json.decodeFromString(
            ControlMessage.serializer(),
            """{"type":"video.status","codec":"av1","video":{"fps":60,"width":1920,"height":1080,"codec":"av1","encoder_speed_active":"quality"}}""",
        )
        assertEquals(EncoderSpeed.QUALITY, EncoderSpeed.fromWireActive(newStatus.video?.encoderSpeedActive))
    }
}
