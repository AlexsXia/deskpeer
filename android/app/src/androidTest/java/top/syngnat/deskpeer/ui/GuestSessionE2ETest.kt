package top.syngnat.deskpeer.ui

import android.graphics.Bitmap
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import top.syngnat.deskpeer.MainActivity
import java.io.File
import java.io.FileOutputStream

@RunWith(AndroidJUnit4::class)
class GuestSessionE2ETest {
    @get:Rule
    val compose = createEmptyComposeRule()

    @Test
    fun connectsWithSharedRemoteCode() {
        val code = InstrumentationRegistry.getArguments()
            .getString("guestCode")
            ?.filter(Char::isDigit)
        assumeTrue("Pass -e guestCode=<9 digits> to run this opt-in end-to-end test.", code?.length == 9)

        val scenario = ActivityScenario.launch(MainActivity::class.java)
        try {
            compose.waitUntil(20_000) {
                compose.onAllNodesWithText("Have a remote code?").fetchSemanticsNodes().isNotEmpty()
            }
            compose.onNodeWithContentDescription("Change server address", substring = true).performClick()
            compose.waitUntil(5_000) {
                compose.onAllNodesWithTag("server_url_field").fetchSemanticsNodes().isNotEmpty()
            }
            compose.onNodeWithTag("server_url_field").performTextClearance()
            compose.onNodeWithTag("server_url_field").performTextInput("http://10.0.2.2:8080")
            compose.onNodeWithTag("server_save").performClick()
            compose.waitUntil(10_000) {
                compose.onAllNodesWithText("Server saved. Sign in again.").fetchSemanticsNodes().isNotEmpty() &&
                    compose.onAllNodesWithContentDescription("10.0.2.2", substring = true).fetchSemanticsNodes().isNotEmpty()
            }

            compose.onNodeWithText("Have a remote code?").performClick()
            compose.waitUntil(5_000) {
                compose.onAllNodesWithTag("remote_code_field").fetchSemanticsNodes().isNotEmpty()
            }
            compose.onNodeWithTag("remote_code_field").performTextInput(code!!)
            compose.onNodeWithTag("connect_now").performClick()
            Thread.sleep(2_000)
            save("guest-session-after-click")
            Thread.sleep(4_000)
            save("guest-session-6s")

            compose.waitUntil(35_000) {
                compose.onAllNodesWithContentDescription("Show or hide remote controls").fetchSemanticsNodes().isNotEmpty()
            }
            Thread.sleep(4_000)
            compose.onNodeWithContentDescription("Show or hide remote controls").performClick()
            compose.waitForIdle()
            compose.onNodeWithText("Left").performClick()
            Thread.sleep(1_000)
            compose.waitForIdle()
            Thread.sleep(1_000)
            save("guest-session-e2e")
            Thread.sleep(2_000)
        } finally {
            scenario.close()
        }
    }

    private fun save(name: String) {
        val bitmap = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val dir = File(context.getExternalFilesDir(null), "screens")
        dir.mkdirs()
        FileOutputStream(File(dir, "$name.png")).use { output ->
            bitmap.compress(Bitmap.CompressFormat.PNG, 100, output)
        }
    }
}
