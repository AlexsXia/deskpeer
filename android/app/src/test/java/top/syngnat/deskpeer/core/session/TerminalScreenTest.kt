package top.syngnat.deskpeer.core.session

import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.ControlMessage
import top.syngnat.deskpeer.core.model.Permissions
import top.syngnat.deskpeer.core.model.SessionAcceptPayload
import top.syngnat.deskpeer.core.model.TerminalMessage
import top.syngnat.deskpeer.core.model.Wire

class TerminalScreenTest {
    @Test fun stripsAnsiSgrAndCharsetSequences() {
        val screen = TerminalScreen(initialCols = 80, initialRows = 24)
        screen.write("\u001b[32mhello\u001b[0m \u001b[1;31mworld\u001b(B\u001b[0m\r\nnext".toByteArray(Charsets.UTF_8))
        val snap = screen.snapshot()
        assertEquals(listOf("hello world", "next"), snap.lines)
        assertEquals(1, snap.cursorRow)
        assertEquals(4, snap.cursorCol)
    }

    @Test fun handlesCarriageReturnOverwriteBackspaceAndTabs() {
        val screen = TerminalScreen(initialCols = 80, initialRows = 10)
        screen.write("downloading 10%\rdownloading 100%\r\nabx\bc\r\na\tb".toByteArray(Charsets.UTF_8))
        val snap = screen.snapshot()
        assertEquals(listOf("downloading 100%", "abc", "a       b"), snap.lines)
    }

    @Test fun handlesCsiClearCursorMovesAndEraseLine() {
        val screen = TerminalScreen(initialCols = 40, initialRows = 6)
        screen.write("old line 1\r\nold line 2".toByteArray(Charsets.UTF_8))
        // Clear screen and move home: CSI 2J + CSI H
        screen.write("\u001b[2J\u001b[Hfresh\r\nabcdef\u001b[3D\u001b[K!".toByteArray(Charsets.UTF_8))
        val snap = screen.snapshot()
        assertEquals(listOf("fresh", "abc!"), snap.lines)

        // Move cursor explicitly with H and G, and scroll up with S
        screen.write("\u001b[1;1HTOP\u001b[1S".toByteArray(Charsets.UTF_8))
        val afterScroll = screen.snapshot()
        assertTrue(afterScroll.lines.first().startsWith("TOP"))
    }

    @Test fun parsesOscTitlesWithBelAndStTerminators() {
        val screen = TerminalScreen(initialCols = 80, initialRows = 24)
        screen.write("\u001b]0;root@ubuntu: /var/log\u0007prompt$ ".toByteArray(Charsets.UTF_8))
        assertEquals("root@ubuntu: /var/log", screen.snapshot().title)
        assertEquals(listOf("prompt$"), screen.snapshot().lines)

        screen.write("\u001b]2;htop - server\u001b\\".toByteArray(Charsets.UTF_8))
        assertEquals("htop - server", screen.snapshot().title)
    }

    @Test fun decodesSplitUtf8MultiByteChunksCleanly() {
        val screen = TerminalScreen(initialCols = 80, initialRows = 10)
        val raw = "你好世界 🚀 ok".toByteArray(Charsets.UTF_8)
        // Feed 1 byte at a time to stress chunk boundaries across 3-byte CJK and 4-byte emoji.
        for (b in raw) {
            screen.write(byteArrayOf(b))
        }
        val snap = screen.snapshot()
        assertEquals(listOf("你好世界 🚀 ok"), snap.lines)
    }

    @Test fun resizeClearAndScrollbackCapWork() {
        val screen = TerminalScreen(initialCols = 20, initialRows = 5, maxScrollback = 3)
        for (i in 1..10) {
            screen.write("line-$i\r\n".toByteArray(Charsets.UTF_8))
        }
        val snap = screen.snapshot()
        // 3 scrollback lines + 5 visible rows (last cursor row is blank after final \n)
        assertTrue("expected scrollback bounded, got ${snap.lines.size}", snap.lines.size <= 8)
        assertTrue(snap.lines.any { it == "line-10" })

        screen.resize(120, 40)
        val resized = screen.snapshot()
        assertEquals(120, resized.cols)
        assertEquals(40, resized.rows)

        screen.clear()
        val cleared = screen.snapshot()
        assertEquals(listOf(""), cleared.lines)
        assertEquals(0, cleared.cursorRow)
        assertEquals(0, cleared.cursorCol)
    }

    @Test fun terminalMessageBase64ClampAndJsonRoundTrip() {
        assertEquals(100 to 30, TerminalMessage.clampSize(0, 0))
        assertEquals(20 to 5, TerminalMessage.clampSize(5, 1))
        assertEquals(300 to 120, TerminalMessage.clampSize(999, 500))
        assertEquals(80 to 28, TerminalMessage.clampSize(80, 28))

        val payload = "\u001b[36m中文测试\u001b[0m\r\n".toByteArray(Charsets.UTF_8)
        val encoded = TerminalMessage.encodeData(payload)
        assertArrayEquals(payload, TerminalMessage.decodeData(encoded))
        assertArrayEquals(ByteArray(0), TerminalMessage.decodeData(""))
        assertArrayEquals(ByteArray(0), TerminalMessage.decodeData(null))

        val oversized = ByteArray(Wire.TERMINAL_MAX_CHUNK + 1) { 0x41 }
        val oversizedEncoded = TerminalMessage.encodeData(oversized)
        assertThrows(IllegalArgumentException::class.java) {
            TerminalMessage.decodeData(oversizedEncoded)
        }

        val openMsg = TerminalMessage(type = Wire.TERMINAL_MSG_OPEN, cols = 80, rows = 28)
        val openJson = Wire.json.encodeToString(TerminalMessage.serializer(), openMsg)
        assertTrue(openJson.contains("\"type\":\"open\""))
        assertTrue(openJson.contains("\"cols\":80"))
        assertTrue(openJson.contains("\"rows\":28"))
        assertFalse(openJson.contains("null"))
        val decodedOpen = Wire.json.decodeFromString<TerminalMessage>(openJson)
        assertEquals(openMsg, decodedOpen)

        val readyJson = """{"type":"ready","shell":"/bin/bash","cols":80,"rows":28}"""
        val decodedReady = Wire.json.decodeFromString<TerminalMessage>(readyJson)
        assertEquals(Wire.TERMINAL_MSG_READY, decodedReady.type)
        assertEquals("/bin/bash", decodedReady.shell)
    }

    @Test fun sessionAcceptHeadlessAndPermissionsTerminalDecodeOmittedAndPresent() {
        val graphicalAccept = Wire.json.decodeFromString<SessionAcceptPayload>(
            """{"accepted":true,"video_codecs":["vp9","vp8"]}""",
        )
        assertTrue(graphicalAccept.accepted)
        assertFalse(graphicalAccept.headless)

        val headlessAccept = Wire.json.decodeFromString<SessionAcceptPayload>(
            """{"accepted":true,"headless":true}""",
        )
        assertTrue(headlessAccept.accepted)
        assertTrue(headlessAccept.headless)

        val legacyPerms = Wire.json.decodeFromString<Permissions>(
            """{"screen":true,"mouse":true,"keyboard":true}""",
        )
        assertFalse(legacyPerms.terminal)

        val headlessPerms = Wire.json.decodeFromString<Permissions>(
            """{"screen":false,"files":true,"terminal":true}""",
        )
        assertFalse(headlessPerms.screen)
        assertTrue(headlessPerms.files)
        assertTrue(headlessPerms.terminal)

        val modeMsg = Wire.json.decodeFromString<ControlMessage>(
            """{"type":"terminal.mode","enabled":true,"message":"/bin/bash"}""",
        )
        assertEquals(Wire.CONTROL_TERMINAL_MODE, modeMsg.type)
        assertEquals(true, modeMsg.enabled)
        assertEquals("/bin/bash", modeMsg.message)
    }

    @Test fun alternateScreenPreservesMainBufferCursorAndScrollback() {
        val screen = TerminalScreen(initialCols = 40, initialRows = 5)
        screen.write("main-1\r\nmain-2\r\nmain-3\r\nmain-4\r\nmain-5\r\nmain-6".toByteArray(Charsets.UTF_8))
        val beforeAlt = screen.snapshot()
        assertFalse(beforeAlt.altScreen)
        assertEquals(listOf("main-1", "main-2", "main-3", "main-4", "main-5", "main-6"), beforeAlt.lines)

        // Enter alt screen (?1049h): fresh screen without main scrollback pollution.
        screen.write("\u001b[?1049h\u001b[1;1HTUI HEADER\r\nTUI BODY\r\n\r\n\r\n\r\nSCROLL ALT".toByteArray(Charsets.UTF_8))
        val inAlt = screen.snapshot()
        assertTrue(inAlt.altScreen)
        assertFalse("alt screen must not prepend main scrollback", inAlt.lines.any { it.startsWith("main-") })
        assertTrue(inAlt.lines.any { it == "SCROLL ALT" })

        // Resize while inside alt screen and then exit (?1049l).
        screen.resize(50, 5)
        screen.write("\u001b[?1049l".toByteArray(Charsets.UTF_8))
        val afterAlt = screen.snapshot()
        assertFalse(afterAlt.altScreen)
        assertEquals(listOf("main-1", "main-2", "main-3", "main-4", "main-5", "main-6"), afterAlt.lines)
        assertEquals(beforeAlt.cursorRow, afterAlt.cursorRow)
        assertEquals(beforeAlt.cursorCol, afterAlt.cursorCol)
    }

    @Test fun altScreen47AndScrollRegionWithInsertDeleteLinesWork() {
        val screen = TerminalScreen(initialCols = 30, initialRows = 5)
        screen.write("HEADER\r\nL1\r\nL2\r\nL3\r\nFOOTER".toByteArray(Charsets.UTF_8))
        // Set DECSTBM scroll region to rows 2..4 (1-based), move to row 4, newline scrolls only 2..4.
        screen.write("\u001b[2;4r\u001b[4;1H\nL4".toByteArray(Charsets.UTF_8))
        val afterRegionScroll = screen.snapshot()
        assertEquals(listOf("HEADER", "L2", "L3", "L4", "FOOTER"), afterRegionScroll.lines)

        // Insert line at row 2 (CSI 1L) shifts L2, L3 down inside region, FOOTER stays fixed!
        screen.write("\u001b[2;1H\u001b[1LINS".toByteArray(Charsets.UTF_8))
        assertEquals(listOf("HEADER", "INS", "L2", "L3", "FOOTER"), screen.snapshot().lines)

        // Delete line at row 2 (CSI 1M) removes INS, shifts L2, L3 up, keeps FOOTER fixed!
        screen.write("\u001b[2;1H\u001b[1M".toByteArray(Charsets.UTF_8))
        assertEquals(listOf("HEADER", "L2", "L3", "", "FOOTER"), screen.snapshot().lines)

        // Reverse index at top of region (ESC M) scrolls region down.
        screen.write("\u001b[2;1H\u001bMTOP".toByteArray(Charsets.UTF_8))
        assertEquals(listOf("HEADER", "TOP", "L2", "L3", "FOOTER"), screen.snapshot().lines)

        // Character editing CSI @ (ICH), CSI P (DCH), CSI X (ECH), CSI d (VPA).
        screen.write("\u001b[2d\u001b[1Gabcde\u001b[2G\u001b[1@Z".toByteArray(Charsets.UTF_8))
        assertEquals("aZbcde", screen.snapshot().lines[1])
        screen.write("\u001b[2G\u001b[2P".toByteArray(Charsets.UTF_8))
        assertEquals("acde", screen.snapshot().lines[1])
        screen.write("\u001b[2G\u001b[2X".toByteArray(Charsets.UTF_8))
        assertEquals("a  e", screen.snapshot().lines[1])

        // Legacy ?47h / ?47l alt screen toggle preserves main buffer.
        screen.write("\u001b[?47h\u001b[2J\u001b[HALT47".toByteArray(Charsets.UTF_8))
        assertTrue(screen.snapshot().altScreen)
        assertEquals(listOf("ALT47"), screen.snapshot().lines)
        screen.write("\u001b[?47l".toByteArray(Charsets.UTF_8))
        assertFalse(screen.snapshot().altScreen)
        assertEquals("HEADER", screen.snapshot().lines[0])
        assertEquals("FOOTER", screen.snapshot().lines[4])

        // DCS / APC control strings are absorbed cleanly without leaking text.
        val clean = TerminalScreen(initialCols = 30, initialRows = 5)
        clean.write("hi\u001bP+q544e\u001b\\\u001b_Gi=1;ok\u001b\\!".toByteArray(Charsets.UTF_8))
        assertEquals(listOf("hi!"), clean.snapshot().lines)
    }

    @Test fun resetExitsAltScreenAndClearsParserStateAndErase3RespectsAltScreen() {
        val screen = TerminalScreen(initialCols = 30, initialRows = 4)
        screen.write("s1\r\ns2\r\ns3\r\ns4\r\ns5".toByteArray(Charsets.UTF_8))
        assertEquals(listOf("s1", "s2", "s3", "s4", "s5"), screen.snapshot().lines)

        // CSI 3J inside alt-screen must NOT wipe main screen scrollback.
        screen.write("\u001b[?1049h\u001b]0;TUI Title\u0007ALT\u001b[3J".toByteArray(Charsets.UTF_8))
        assertTrue(screen.snapshot().altScreen)
        screen.write("\u001b[?1049l".toByteArray(Charsets.UTF_8))
        assertFalse(screen.snapshot().altScreen)
        assertEquals(listOf("s1", "s2", "s3", "s4", "s5"), screen.snapshot().lines)

        // Enter alt-screen, leave incomplete CSI + incomplete UTF-8 lead byte, then reset().
        screen.write("\u001b[?1049h\u001b]0;Old Title\u0007\u001b[38;5".toByteArray(Charsets.UTF_8))
        screen.write(byteArrayOf(0xE4.toByte()))
        assertTrue(screen.snapshot().altScreen)

        screen.reset()
        val afterReset = screen.snapshot()
        assertFalse(afterReset.altScreen)
        assertEquals("", afterReset.title)
        assertEquals(listOf(""), afterReset.lines)

        // Writing normal output + scrollback works cleanly after reset().
        screen.write("a1\r\na2\r\na3\r\na4\r\na5".toByteArray(Charsets.UTF_8))
        assertEquals(listOf("a1", "a2", "a3", "a4", "a5"), screen.snapshot().lines)
    }
}
