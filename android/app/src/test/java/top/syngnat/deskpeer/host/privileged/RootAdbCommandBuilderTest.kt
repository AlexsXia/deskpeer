package top.syngnat.deskpeer.host.privileged

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.BuildConfig
import top.syngnat.deskpeer.host.privileged.client.PrivilegedAuthHandshake
import top.syngnat.deskpeer.host.privileged.client.PrivilegedFrameProtocol
import top.syngnat.deskpeer.host.privileged.client.RootAdbCommandBuilder

class RootAdbCommandBuilderTest {
    @Test
    fun suCommandNeverContainsSecretAndUsesStdinSecret() {
        val secretHex = PrivilegedAuthHandshake.encodeSecretHex(PrivilegedAuthHandshake.generateSecret())
        val cmd = RootAdbCommandBuilder.buildSuCommand(
            apkPath = "/data/app/~~abc/top.syngnat.deskpeer.dev-xyz/base.apk",
            applicationId = BuildConfig.APPLICATION_ID,
            appUid = 10245,
            suBinary = "/system/bin/su",
        )
        assertEquals("/system/bin/su", cmd[0])
        assertEquals("-c", cmd[1])
        val joined = cmd.joinToString(" ")
        assertTrue(joined.contains("--stdin-secret"))
        assertTrue(joined.contains("--app-uid 10245"))
        assertTrue(joined.contains(BuildConfig.APPLICATION_ID))
        assertTrue(joined.contains(PrivilegedFrameProtocol.abstractSocketName(BuildConfig.APPLICATION_ID)))
        assertFalse("su argv must never contain any shared secret", joined.contains(secretHex))
    }

    @Test
    fun adbActivationCommandSubstitutesApplicationIdAndDevSuffix() {
        val tokenHex = "a".repeat(64)
        val prodCmd = RootAdbCommandBuilder.buildAdbActivationCommand("top.syngnat.deskpeer", 10101, tokenHex)
        assertTrue(prodCmd.startsWith("adb shell "))
        assertTrue(prodCmd.contains("pm path top.syngnat.deskpeer"))
        assertTrue(prodCmd.contains("--app-id top.syngnat.deskpeer"))
        assertTrue(prodCmd.contains("--socket deskpeer_priv_top.syngnat.deskpeer"))
        assertTrue(prodCmd.contains("--app-uid 10101"))
        assertTrue(prodCmd.contains("--stdin-secret"))

        val devCmd = RootAdbCommandBuilder.buildAdbActivationCommand("top.syngnat.deskpeer.dev", 10202, tokenHex)
        assertTrue(devCmd.contains("pm path top.syngnat.deskpeer.dev"))
        assertTrue(devCmd.contains("--app-id top.syngnat.deskpeer.dev"))
        assertTrue(devCmd.contains("--socket deskpeer_priv_top.syngnat.deskpeer.dev"))
        assertTrue(devCmd.contains("--app-uid 10202"))
    }
}
