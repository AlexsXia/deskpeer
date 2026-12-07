package top.syngnat.deskpeer

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.model.Wire

class HostDeviceFilteringTest {
    @Test fun hidesSelfControllerAndSelfTargetWhileKeepingOtherAndroidHosts() {
        val devices = listOf(
            Device(id = "self-ctrl", name = "My Phone Ctrl", platform = "android", role = "controller", online = true),
            Device(id = "self-host", name = "My Phone Host", platform = "android", role = "target", online = true, hostMode = Wire.HOST_MODE_PRIVILEGED),
            Device(id = "peer-android", name = "Pixel 9", platform = "android", role = "target", online = true, hostMode = Wire.HOST_MODE_PRIVILEGED, capabilities = listOf(Wire.CAPABILITY_SHELL)),
            Device(id = "peer-win", name = "Workstation", platform = "windows", role = "target", online = true),
            Device(id = "peer-ios", name = "iPad", platform = "ios", role = "target", online = true),
        )
        val visible = filterRemoteVisibleDevices(devices, selfControllerId = "self-ctrl", selfTargetId = "self-host")
        assertEquals(listOf("peer-android", "peer-win", "peer-ios"), visible.map { it.id })
    }

    @Test fun androidHostSessionKindsHideAgentAndGateShellOnPrivilegedOrCapability() {
        val rootless = Device(
            id = "a1",
            name = "Phone Rootless",
            platform = "android",
            role = "target",
            hostMode = Wire.HOST_MODE_ROOTLESS,
            capabilities = listOf(Wire.CAPABILITY_MOBILE_NAV, Wire.CAPABILITY_FILES),
        )
        assertEquals(listOf(SessionKind.DESKTOP, SessionKind.FILES), rootless.supportedSessionKinds())
        assertTrue(rootless.isRootlessHost)
        assertFalse(rootless.isPrivilegedHost)

        val privileged = Device(
            id = "a2",
            name = "Phone Privileged",
            platform = "android",
            role = "target",
            hostMode = Wire.HOST_MODE_PRIVILEGED,
            capabilities = listOf(Wire.CAPABILITY_MOBILE_NAV, Wire.CAPABILITY_SHELL, Wire.CAPABILITY_FILES),
        )
        assertEquals(listOf(SessionKind.DESKTOP, SessionKind.FILES, SessionKind.SHELL), privileged.supportedSessionKinds())
        assertTrue(privileged.isPrivilegedHost)

        val desktop = Device(id = "w1", name = "Windows PC", platform = "windows", role = "target")
        assertEquals(
            listOf(SessionKind.DESKTOP, SessionKind.FILES, SessionKind.AGENT, SessionKind.SHELL),
            desktop.supportedSessionKinds(),
        )
    }
}
