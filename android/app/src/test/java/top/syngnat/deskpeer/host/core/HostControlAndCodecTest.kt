package top.syngnat.deskpeer.host.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.Permissions

class HostControlAndCodecTest {
    @Test fun controlPermissionsGateSystemActionsAndScreenOffStrictly() {
        val viewOnly = Permissions(screen = true, mouse = false, keyboard = false)
        val filesOnly = Permissions.filesOnly()
        val shellOnly = Permissions.shellOnly()
        val interactive = Permissions(screen = true, mouse = true, keyboard = true)
        val keyboardOnly = Permissions(screen = true, mouse = false, keyboard = true)

        assertFalse(HostControlPermissions.canPerformSystemAction(isDesktopSession = true, permissions = viewOnly))
        assertFalse(HostControlPermissions.canToggleScreenOff(isDesktopSession = true, permissions = viewOnly))
        assertFalse(HostControlPermissions.canPerformSystemAction(isDesktopSession = false, permissions = filesOnly))
        assertFalse(HostControlPermissions.canToggleScreenOff(isDesktopSession = false, permissions = filesOnly))
        assertFalse(HostControlPermissions.canPerformSystemAction(isDesktopSession = false, permissions = shellOnly))
        assertFalse(HostControlPermissions.canToggleScreenOff(isDesktopSession = false, permissions = shellOnly))
        assertFalse(HostControlPermissions.canToggleScreenOff(isDesktopSession = true, permissions = Permissions(screen = false, mouse = true, keyboard = true)))

        assertTrue(HostControlPermissions.canPerformSystemAction(isDesktopSession = true, permissions = interactive))
        assertTrue(HostControlPermissions.canToggleScreenOff(isDesktopSession = true, permissions = interactive))
        assertTrue(HostControlPermissions.canPerformSystemAction(isDesktopSession = true, permissions = keyboardOnly))
        assertTrue(HostControlPermissions.canToggleScreenOff(isDesktopSession = true, permissions = keyboardOnly))
    }

    @Test fun codecIntersectionAndAnswerSdpResolutionDropUnsupportedAndInactiveCodecs() {
        val factoryCodecs = listOf("vp9", "vp8")
        assertNull(HostVideoEncoderFilter.intersectOfferedCodec("av1", factoryCodecs))
        assertNull(HostVideoEncoderFilter.intersectOfferedCodec("h264", factoryCodecs))
        assertEquals("vp9", HostVideoEncoderFilter.intersectOfferedCodec("VP9", factoryCodecs))
        assertEquals("vp8", HostVideoEncoderFilter.intersectOfferedCodec("vp8", factoryCodecs))

        val answerSdp = """
            v=0
            m=video 9 UDP/TLS/RTP/SAVPF 96
            a=rtpmap:96 AV1/90000
            a=inactive
            m=video 9 UDP/TLS/RTP/SAVPF 98
            a=rtpmap:98 VP9/90000
            a=sendonly
            m=video 0 UDP/TLS/RTP/SAVPF 100
            a=rtpmap:100 VP8/90000
            a=sendonly
        """.trimIndent()
        val resolved = HostVideoEncoderFilter.resolveAnsweredCodecs(answerSdp, listOf("av1", "vp9", "vp8"))
        assertEquals(listOf("vp9"), resolved)
    }
}
