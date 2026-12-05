package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.TerminalMessage
import top.syngnat.deskpeer.core.model.Wire

data class TerminalSnapshot(
    val lines: List<String>,
    val cursorRow: Int,
    val cursorCol: Int,
    val cols: Int,
    val rows: Int,
    val title: String,
)

object TerminalKeys {
    val ESC: ByteArray = byteArrayOf(0x1B)
    val TAB: ByteArray = byteArrayOf('\t'.code.toByte())
    val CTRL_C: ByteArray = byteArrayOf(0x03)
    val CTRL_D: ByteArray = byteArrayOf(0x04)
    val ENTER: ByteArray = byteArrayOf('\r'.code.toByte())
    val ARROW_UP: ByteArray = "\u001b[A".toByteArray(Charsets.US_ASCII)
    val ARROW_DOWN: ByteArray = "\u001b[B".toByteArray(Charsets.US_ASCII)
    val ARROW_LEFT: ByteArray = "\u001b[D".toByteArray(Charsets.US_ASCII)
    val ARROW_RIGHT: ByteArray = "\u001b[C".toByteArray(Charsets.US_ASCII)

    val quickKeys: List<Pair<String, ByteArray>> = listOf(
        "Esc" to ESC,
        "Tab" to TAB,
        "Ctrl+C" to CTRL_C,
        "Ctrl+D" to CTRL_D,
        "↑" to ARROW_UP,
        "↓" to ARROW_DOWN,
        "←" to ARROW_LEFT,
        "→" to ARROW_RIGHT,
    )
}

/**
 * Thread-safe lightweight VT100/ANSI terminal grid with scrollback, matching
 * Go `internal/terminal/vt.go`. Strips ANSI styling/escape sequences cleanly
 * while preserving cursor moves, carriage returns, backspaces, screen clears,
 * UTF-8 chunks split across packets, and OSC window titles.
 */
class TerminalScreen(
    initialCols: Int = Wire.TERMINAL_DEFAULT_COLS,
    initialRows: Int = Wire.TERMINAL_DEFAULT_ROWS,
    private val maxScrollback: Int = DEFAULT_MAX_SCROLLBACK,
) {
    private enum class VtState {
        NORMAL,
        ESC,
        ESC_CHARSET,
        CSI,
        OSC,
        OSC_ESC,
    }

    private val lock = Any()
    private var cols: Int
    private var rows: Int
    private var grid: Array<IntArray>
    private val scrollback = ArrayDeque<String>()
    private var curRow = 0
    private var curCol = 0
    private var savedRow = 0
    private var savedCol = 0
    private var title = ""
    private var state = VtState.NORMAL
    private val csiBuf = StringBuilder()
    private val oscBuf = StringBuilder()
    private var utf8Pending = ByteArray(0)

    init {
        val (clampedCols, clampedRows) = TerminalMessage.clampSize(initialCols, initialRows)
        cols = clampedCols
        rows = clampedRows
        grid = Array(rows) { makeBlankRow(cols) }
    }

    fun resize(newCols: Int, newRows: Int) {
        val (clampedCols, clampedRows) = TerminalMessage.clampSize(newCols, newRows)
        synchronized(lock) {
            if (clampedCols == cols && clampedRows == rows) return
            val next = Array(clampedRows) { r ->
                val row = makeBlankRow(clampedCols)
                if (r < grid.size) {
                    val copyLen = minOf(clampedCols, grid[r].size)
                    System.arraycopy(grid[r], 0, row, 0, copyLen)
                }
                row
            }
            cols = clampedCols
            rows = clampedRows
            grid = next
            if (curRow >= rows) curRow = rows - 1
            if (curCol >= cols) curCol = cols - 1
        }
    }

    fun write(bytes: ByteArray) {
        if (bytes.isEmpty()) return
        synchronized(lock) {
            val buf = if (utf8Pending.isNotEmpty()) {
                val merged = ByteArray(utf8Pending.size + bytes.size)
                System.arraycopy(utf8Pending, 0, merged, 0, utf8Pending.size)
                System.arraycopy(bytes, 0, merged, utf8Pending.size, bytes.size)
                utf8Pending = ByteArray(0)
                merged
            } else {
                bytes
            }
            var i = 0
            while (i < buf.size) {
                val b0 = buf[i].toInt() and 0xFF
                if (b0 < 0x80) {
                    feedCodePoint(b0)
                    i += 1
                    continue
                }
                val expectedLen = when {
                    b0 in 0xC2..0xDF -> 2
                    b0 in 0xE0..0xEF -> 3
                    b0 in 0xF0..0xF4 -> 4
                    else -> 0
                }
                if (expectedLen == 0) {
                    feedCodePoint(REPLACEMENT_CHAR)
                    i += 1
                    continue
                }
                val remaining = buf.size - i
                if (remaining < expectedLen) {
                    var prefixValid = true
                    for (j in 1 until remaining) {
                        if ((buf[i + j].toInt() and 0xC0) != 0x80) {
                            prefixValid = false
                            break
                        }
                    }
                    if (prefixValid) {
                        utf8Pending = buf.copyOfRange(i, buf.size)
                        break
                    } else {
                        feedCodePoint(REPLACEMENT_CHAR)
                        i += 1
                        continue
                    }
                }
                val decoded = decodeUtf8Sequence(buf, i, expectedLen)
                if (decoded >= 0) {
                    feedCodePoint(decoded)
                    i += expectedLen
                } else {
                    feedCodePoint(REPLACEMENT_CHAR)
                    i += 1
                }
            }
        }
    }

    fun clear() {
        synchronized(lock) {
            scrollback.clear()
            resetGrid()
        }
    }

    fun snapshot(): TerminalSnapshot {
        synchronized(lock) {
            var lastNonEmpty = curRow
            for (r in rows - 1 downTo lastNonEmpty + 1) {
                if (trimRow(grid[r]).isNotEmpty()) {
                    lastNonEmpty = r
                    break
                }
            }
            val out = ArrayList<String>(scrollback.size + lastNonEmpty + 1)
            out.addAll(scrollback)
            for (r in 0..lastNonEmpty) {
                out.add(trimRow(grid[r]))
            }
            return TerminalSnapshot(
                lines = out,
                cursorRow = scrollback.size + curRow,
                cursorCol = curCol,
                cols = cols,
                rows = rows,
                title = title,
            )
        }
    }

    private fun resetGrid() {
        grid = Array(rows) { makeBlankRow(cols) }
        curRow = 0
        curCol = 0
    }

    private fun feedCodePoint(cp: Int) {
        when (state) {
            VtState.NORMAL -> handleNormal(cp)
            VtState.ESC -> handleEsc(cp)
            VtState.ESC_CHARSET -> state = VtState.NORMAL
            VtState.CSI -> handleCsi(cp)
            VtState.OSC -> when (cp) {
                0x07 -> {
                    commitOsc()
                    state = VtState.NORMAL
                }
                0x1B -> state = VtState.OSC_ESC
                else -> if (oscBuf.length < MAX_OSC_LEN) {
                    oscBuf.appendCodePoint(cp)
                }
            }
            VtState.OSC_ESC -> {
                if (cp == '\\'.code) {
                    commitOsc()
                }
                state = VtState.NORMAL
            }
        }
    }

    private fun handleNormal(cp: Int) {
        when (cp) {
            0x1B -> state = VtState.ESC
            '\r'.code -> curCol = 0
            '\n'.code, 0x0B, 0x0C -> lineFeed()
            '\b'.code -> if (curCol > 0) curCol--
            '\t'.code -> {
                val next = ((curCol / 8) + 1) * 8
                curCol = if (next >= cols) cols - 1 else next
            }
            0x00, 0x07, 0x0E, 0x0F -> Unit
            else -> {
                if (cp < 0x20 || cp == 0x7F) return
                if (curCol >= cols) {
                    curCol = 0
                    lineFeed()
                }
                grid[curRow][curCol] = cp
                curCol++
            }
        }
    }

    private fun handleEsc(cp: Int) {
        when (cp) {
            '['.code -> {
                csiBuf.setLength(0)
                state = VtState.CSI
            }
            ']'.code -> {
                oscBuf.setLength(0)
                state = VtState.OSC
            }
            '7'.code -> {
                savedRow = curRow
                savedCol = curCol
                state = VtState.NORMAL
            }
            '8'.code -> {
                curRow = clampPos(savedRow, rows)
                curCol = clampPos(savedCol, cols)
                state = VtState.NORMAL
            }
            'c'.code -> {
                resetGrid()
                state = VtState.NORMAL
            }
            '('.code, ')'.code, '*'.code, '+'.code -> state = VtState.ESC_CHARSET
            else -> state = VtState.NORMAL
        }
    }

    private fun handleCsi(cp: Int) {
        if (cp in 0x40..0x7E) {
            dispatchCsi(csiBuf.toString(), cp.toChar())
            csiBuf.setLength(0)
            state = VtState.NORMAL
            return
        }
        if (csiBuf.length < MAX_CSI_LEN) {
            csiBuf.appendCodePoint(cp)
        }
    }

    private fun dispatchCsi(rawParams: String, cmd: Char) {
        if (rawParams.startsWith("?") || rawParams.startsWith(">") || rawParams.startsWith("=") || rawParams.startsWith("<")) return
        val params = parseCsiParams(rawParams)
        fun arg(idx: Int, defaultVal: Int): Int {
            val v = params.getOrNull(idx) ?: 0
            return if (v > 0) v else defaultVal
        }
        when (cmd) {
            'A' -> curRow = clampPos(curRow - arg(0, 1), rows)
            'B' -> curRow = clampPos(curRow + arg(0, 1), rows)
            'C' -> curCol = clampPos(curCol + arg(0, 1), cols)
            'D' -> curCol = clampPos(curCol - arg(0, 1), cols)
            'G' -> curCol = clampPos(arg(0, 1) - 1, cols)
            'H', 'f' -> {
                curRow = clampPos(arg(0, 1) - 1, rows)
                curCol = clampPos(arg(1, 1) - 1, cols)
            }
            'J' -> eraseDisplay(params.getOrNull(0) ?: 0)
            'K' -> eraseLine(params.getOrNull(0) ?: 0)
            'S' -> repeat(arg(0, 1)) { scrollUp() }
            's' -> {
                savedRow = curRow
                savedCol = curCol
            }
            'u' -> {
                curRow = clampPos(savedRow, rows)
                curCol = clampPos(savedCol, cols)
            }
            'm' -> Unit
        }
    }

    private fun eraseDisplay(mode: Int) {
        when (mode) {
            0 -> {
                eraseLine(0)
                for (r in curRow + 1 until rows) {
                    grid[r] = makeBlankRow(cols)
                }
            }
            1 -> {
                for (r in 0 until curRow) {
                    grid[r] = makeBlankRow(cols)
                }
                eraseLine(1)
            }
            2, 3 -> {
                for (r in 0 until rows) {
                    grid[r] = makeBlankRow(cols)
                }
                if (mode == 3) {
                    scrollback.clear()
                }
            }
        }
    }

    private fun eraseLine(mode: Int) {
        val row = grid[curRow]
        when (mode) {
            0 -> for (c in curCol until cols) row[c] = SPACE_CP
            1 -> {
                val end = minOf(curCol, cols - 1)
                for (c in 0..end) row[c] = SPACE_CP
            }
            2 -> grid[curRow] = makeBlankRow(cols)
        }
    }

    private fun lineFeed() {
        if (curRow + 1 < rows) {
            curRow++
            return
        }
        scrollUp()
    }

    private fun scrollUp() {
        scrollback.addLast(trimRow(grid[0]))
        while (scrollback.size > maxScrollback) {
            scrollback.removeFirst()
        }
        for (r in 0 until rows - 1) {
            grid[r] = grid[r + 1]
        }
        grid[rows - 1] = makeBlankRow(cols)
    }

    private fun commitOsc() {
        val raw = oscBuf.toString()
        oscBuf.setLength(0)
        val sep = raw.indexOf(';')
        if (sep < 0) return
        val code = raw.substring(0, sep)
        if (code == "0" || code == "2") {
            title = raw.substring(sep + 1).trim()
        }
    }

    companion object {
        private const val DEFAULT_MAX_SCROLLBACK = 2000
        private const val MAX_CSI_LEN = 64
        private const val MAX_OSC_LEN = 512
        private const val SPACE_CP = ' '.code
        private const val REPLACEMENT_CHAR = 0xFFFD

        private fun makeBlankRow(cols: Int): IntArray = IntArray(cols) { SPACE_CP }

        private fun clampPos(v: Int, limit: Int): Int = when {
            v < 0 -> 0
            v >= limit -> limit - 1
            else -> v
        }

        private fun trimRow(row: IntArray): String {
            var end = row.size
            while (end > 0 && row[end - 1] == SPACE_CP) {
                end--
            }
            if (end == 0) return ""
            val sb = StringBuilder(end)
            for (i in 0 until end) {
                sb.appendCodePoint(row[i])
            }
            return sb.toString()
        }

        private fun parseCsiParams(raw: String): IntArray {
            if (raw.isEmpty()) return IntArray(0)
            val parts = raw.split(';')
            return IntArray(parts.size) { idx ->
                val n = parts[idx].toIntOrNull()
                if (n != null && n >= 0) n else 0
            }
        }

        private fun decodeUtf8Sequence(buf: ByteArray, offset: Int, len: Int): Int {
            val b0 = buf[offset].toInt() and 0xFF
            for (j in 1 until len) {
                if ((buf[offset + j].toInt() and 0xC0) != 0x80) return -1
            }
            return when (len) {
                2 -> {
                    val b1 = buf[offset + 1].toInt() and 0x3F
                    val cp = ((b0 and 0x1F) shl 6) or b1
                    if (cp < 0x80) -1 else cp
                }
                3 -> {
                    val b1 = buf[offset + 1].toInt() and 0x3F
                    val b2 = buf[offset + 2].toInt() and 0x3F
                    val cp = ((b0 and 0x0F) shl 12) or (b1 shl 6) or b2
                    if (cp < 0x800 || cp in 0xD800..0xDFFF) -1 else cp
                }
                4 -> {
                    val b1 = buf[offset + 1].toInt() and 0x3F
                    val b2 = buf[offset + 2].toInt() and 0x3F
                    val b3 = buf[offset + 3].toInt() and 0x3F
                    val cp = ((b0 and 0x07) shl 18) or (b1 shl 12) or (b2 shl 6) or b3
                    if (cp < 0x10000 || cp > 0x10FFFF) -1 else cp
                }
                else -> -1
            }
        }
    }
}
