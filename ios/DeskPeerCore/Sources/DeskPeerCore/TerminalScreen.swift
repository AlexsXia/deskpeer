import Foundation

public struct TerminalSnapshot: Equatable, Sendable {
    public let lines: [String]
    public let cursorRow: Int
    public let cursorCol: Int
    public let cols: Int
    public let rows: Int
    public let title: String
    public let inAltScreen: Bool

    public init(
        lines: [String],
        cursorRow: Int,
        cursorCol: Int,
        cols: Int,
        rows: Int,
        title: String,
        inAltScreen: Bool = false
    ) {
        self.lines = lines
        self.cursorRow = cursorRow
        self.cursorCol = cursorCol
        self.cols = cols
        self.rows = rows
        self.title = title
        self.inAltScreen = inAltScreen
    }
}

/// Thread-safe lightweight VT100/xterm screen buffer with scrollback, alternate screen,
/// and DECSTBM scroll regions.
/// Mirrors Go `internal/terminal/vt.go`: strips ANSI styling cleanly while
/// preserving cursor movement, carriage returns, backspaces, tabs, screen/line
/// erasures, alt-screen (`?1049h/l`, `?47h/l`, `?1047h/l`), scroll regions (`CSI r`),
/// insert/delete lines & chars (`CSI L/M/@/P/X`), OSC window titles, and UTF-8 sequences
/// split across chunks.
public final class TerminalScreen: @unchecked Sendable {
    public static let defaultMaxScrollback = 2000

    /// Occupies the trailing grid cell of a double-width glyph (CJK ideographs,
    /// fullwidth punctuation, wide emoji). Skipped when rendering a row to text.
    private static let wideContinuation = UnicodeScalar(0)!

    private enum VTState {
        case normal
        case esc
        case escCharset
        case csi
        case osc
        case oscEsc
        case controlString
        case controlStringEsc
    }

    private let lock = NSLock()
    private var cols: Int
    private var rows: Int
    private let maxScrollback: Int
    private var grid: [[UnicodeScalar]] = []
    private var scrollback: [String] = []
    private var curRow: Int = 0
    private var curCol: Int = 0
    private var savedRow: Int = 0
    private var savedCol: Int = 0
    private var scrollTop: Int = 0
    private var scrollBottom: Int = 0
    private var inAltScreen: Bool = false
    private var mainGrid: [[UnicodeScalar]]? = nil
    private var mainCurRow: Int = 0
    private var mainCurCol: Int = 0
    private var mainSavedRow: Int = 0
    private var mainSavedCol: Int = 0
    private var mainScrollTop: Int = 0
    private var mainScrollBottom: Int = 0
    private var title: String = ""
    private var state: VTState = .normal
    private var csiBuf: String = ""
    private var oscBuf: String = ""
    private var utf8Pending: [UInt8] = []

    public init(
        cols: Int = TerminalPolicy.defaultCols,
        rows: Int = TerminalPolicy.defaultRows,
        maxScrollback: Int = TerminalScreen.defaultMaxScrollback
    ) {
        let clamped = TerminalPolicy.clampSize(cols: cols, rows: rows)
        self.cols = clamped.cols
        self.rows = clamped.rows
        self.maxScrollback = max(0, maxScrollback)
        resetGridLocked()
    }

    public func write(_ bytes: Data) {
        guard !bytes.isEmpty else { return }
        lock.lock()
        defer { lock.unlock() }

        var buf: [UInt8]
        if utf8Pending.isEmpty {
            buf = [UInt8](bytes)
        } else {
            buf = utf8Pending
            buf.append(contentsOf: bytes)
            utf8Pending.removeAll(keepingCapacity: true)
        }

        var idx = 0
        let count = buf.count
        while idx < count {
            let b0 = buf[idx]
            if b0 < 0x80 {
                feedScalarLocked(UnicodeScalar(b0))
                idx += 1
                continue
            }

            let expectedLen: Int
            if b0 >= 0xC2 && b0 <= 0xDF {
                expectedLen = 2
            } else if b0 >= 0xE0 && b0 <= 0xEF {
                expectedLen = 3
            } else if b0 >= 0xF0 && b0 <= 0xF4 {
                expectedLen = 4
            } else {
                feedScalarLocked(UnicodeScalar(0xFFFD)!)
                idx += 1
                continue
            }

            let available = count - idx
            if available < expectedLen {
                if isValidUtf8Prefix(buf, start: idx, length: available) {
                    utf8Pending = Array(buf[idx..<count])
                    break
                } else {
                    feedScalarLocked(UnicodeScalar(0xFFFD)!)
                    idx += 1
                    continue
                }
            }

            if let scalar = decodeUtf8Scalar(buf, start: idx, length: expectedLen) {
                feedScalarLocked(scalar)
                idx += expectedLen
            } else {
                feedScalarLocked(UnicodeScalar(0xFFFD)!)
                idx += 1
            }
        }
    }

    public func resize(cols newCols: Int, rows newRows: Int) {
        let clamped = TerminalPolicy.clampSize(cols: newCols, rows: newRows)
        lock.lock()
        defer { lock.unlock() }
        if clamped.cols == cols && clamped.rows == rows {
            return
        }
        grid = resizeGridLocked(grid, toCols: clamped.cols, toRows: clamped.rows)
        if let saved = mainGrid {
            mainGrid = resizeGridLocked(saved, toCols: clamped.cols, toRows: clamped.rows)
        }
        cols = clamped.cols
        rows = clamped.rows
        scrollTop = 0
        scrollBottom = max(0, rows - 1)
        mainScrollTop = 0
        mainScrollBottom = max(0, rows - 1)
        curRow = clampPos(curRow, limit: rows)
        curCol = clampPos(curCol, limit: cols)
        savedRow = clampPos(savedRow, limit: rows)
        savedCol = clampPos(savedCol, limit: cols)
        mainCurRow = clampPos(mainCurRow, limit: rows)
        mainCurCol = clampPos(mainCurCol, limit: cols)
        mainSavedRow = clampPos(mainSavedRow, limit: rows)
        mainSavedCol = clampPos(mainSavedCol, limit: cols)
    }

    /// Clears the visible screen grid (and scrollback only when not in alternate screen),
    /// preserving alternate-screen state, main screen buffer, OSC title, and parser state.
    public func clear() {
        lock.lock()
        defer { lock.unlock() }
        grid = Array(repeating: makeBlankRow(cols), count: rows)
        curRow = 0
        curCol = 0
        savedRow = 0
        savedCol = 0
        scrollTop = 0
        scrollBottom = max(0, rows - 1)
        if !inAltScreen {
            scrollback.removeAll(keepingCapacity: false)
        }
    }

    /// Full terminal reset used when reopening or switching PTY/shell sessions.
    public func reset() {
        lock.lock()
        defer { lock.unlock() }
        scrollback.removeAll(keepingCapacity: false)
        utf8Pending.removeAll(keepingCapacity: false)
        title = ""
        state = .normal
        csiBuf.removeAll(keepingCapacity: false)
        oscBuf.removeAll(keepingCapacity: false)
        resetGridLocked()
    }

    public func snapshot() -> TerminalSnapshot {
        lock.lock()
        defer { lock.unlock() }

        var lastNonEmpty = curRow
        if rows - 1 > lastNonEmpty {
            for r in stride(from: rows - 1, through: lastNonEmpty + 1, by: -1) {
                if !trimRow(grid[r]).isEmpty {
                    lastNonEmpty = r
                    break
                }
            }
        }

        if inAltScreen {
            var out: [String] = []
            out.reserveCapacity(lastNonEmpty + 1)
            for r in 0...lastNonEmpty {
                out.append(trimRow(grid[r]))
            }
            return TerminalSnapshot(
                lines: out,
                cursorRow: curRow,
                cursorCol: curCol,
                cols: cols,
                rows: rows,
                title: title,
                inAltScreen: true
            )
        }

        var out: [String] = []
        out.reserveCapacity(scrollback.count + lastNonEmpty + 1)
        out.append(contentsOf: scrollback)
        for r in 0...lastNonEmpty {
            out.append(trimRow(grid[r]))
        }
        return TerminalSnapshot(
            lines: out,
            cursorRow: scrollback.count + curRow,
            cursorCol: curCol,
            cols: cols,
            rows: rows,
            title: title,
            inAltScreen: false
        )
    }

    // MARK: - VT State Machine (Locked)

    private func resetGridLocked() {
        inAltScreen = false
        mainGrid = nil
        grid = Array(repeating: makeBlankRow(cols), count: rows)
        curRow = 0
        curCol = 0
        savedRow = 0
        savedCol = 0
        scrollTop = 0
        scrollBottom = max(0, rows - 1)
        mainCurRow = 0
        mainCurCol = 0
        mainSavedRow = 0
        mainSavedCol = 0
        mainScrollTop = 0
        mainScrollBottom = max(0, rows - 1)
    }

    private func resizeGridLocked(_ src: [[UnicodeScalar]], toCols newCols: Int, toRows newRows: Int) -> [[UnicodeScalar]] {
        var nextGrid = Array(repeating: makeBlankRow(newCols), count: newRows)
        let copyRows = min(newRows, src.count)
        for r in 0..<copyRows {
            let copyCols = min(newCols, src[r].count)
            for c in 0..<copyCols {
                nextGrid[r][c] = src[r][c]
            }
            if newCols > 0 && src[r].count > newCols && src[r][newCols] == Self.wideContinuation {
                nextGrid[r][newCols - 1] = UnicodeScalar(0x20)
            }
        }
        return nextGrid
    }

    private func makeBlankRow(_ width: Int) -> [UnicodeScalar] {
        Array(repeating: UnicodeScalar(0x20), count: width)
    }

    private func feedScalarLocked(_ scalar: UnicodeScalar) {
        switch state {
        case .normal:
            handleNormalLocked(scalar)
        case .esc:
            handleEscLocked(scalar)
        case .escCharset:
            // Consume single charset designator byte (e.g. 'B' in ESC ( B).
            state = .normal
        case .csi:
            handleCSILocked(scalar)
        case .osc:
            if scalar.value == 0x07 {
                commitOSCLocked()
                state = .normal
            } else if scalar.value == 0x1B {
                state = .oscEsc
            } else if oscBuf.utf8.count < 512 {
                oscBuf.unicodeScalars.append(scalar)
            }
        case .oscEsc:
            if scalar == "\\" {
                commitOSCLocked()
            }
            state = .normal
        case .controlString:
            if scalar.value == 0x1B {
                state = .controlStringEsc
            } else if scalar.value == 0x07 {
                state = .normal
            }
        case .controlStringEsc:
            if scalar == "\\" {
                state = .normal
            } else if scalar.value != 0x1B {
                state = .controlString
            }
        }
    }

    private func handleNormalLocked(_ scalar: UnicodeScalar) {
        switch scalar.value {
        case 0x1B:
            state = .esc
        case 0x0D: // \r
            curCol = 0
        case 0x0A, 0x0B, 0x0C: // \n, \v, \f
            lineFeedLocked()
        case 0x08: // \b
            if curCol >= cols {
                curCol = cols - 1
            }
            if curCol > 0 {
                curCol -= 1
            }
        case 0x09: // \t
            let next = ((curCol / 8) + 1) * 8
            curCol = min(next, cols - 1)
        case 0x00, 0x07, 0x0E, 0x0F:
            // Ignore NUL, BEL, SO/SI
            break
        default:
            if scalar.value < 0x20 || scalar.value == 0x7F {
                return
            }
            let width = Self.scalarDisplayWidth(scalar)
            if width == 0 {
                return
            }
            if width == 2 && cols >= 2 {
                if curCol >= cols - 1 {
                    if curCol == cols - 1 {
                        clearWideBoundary(&grid[curRow], col: curCol)
                        grid[curRow][curCol] = UnicodeScalar(0x20)
                    }
                    curCol = 0
                    lineFeedLocked()
                }
                clearWideBoundary(&grid[curRow], col: curCol)
                clearWideBoundary(&grid[curRow], col: curCol + 1)
                grid[curRow][curCol] = scalar
                grid[curRow][curCol + 1] = Self.wideContinuation
                curCol += 2
                return
            }
            if curCol >= cols {
                curCol = 0
                lineFeedLocked()
            }
            clearWideBoundary(&grid[curRow], col: curCol)
            grid[curRow][curCol] = scalar
            curCol += 1
        }
    }

    private func handleEscLocked(_ scalar: UnicodeScalar) {
        switch scalar {
        case "[":
            csiBuf.removeAll(keepingCapacity: true)
            state = .csi
        case "]":
            oscBuf.removeAll(keepingCapacity: true)
            state = .osc
        case "P", "_", "^", "X":
            state = .controlString
        case "7":
            savedRow = curRow
            savedCol = curCol
            state = .normal
        case "8":
            curRow = clampPos(savedRow, limit: rows)
            curCol = clampPos(savedCol, limit: cols)
            state = .normal
        case "D":
            lineFeedLocked()
            state = .normal
        case "E":
            curCol = 0
            lineFeedLocked()
            state = .normal
        case "M":
            reverseIndexLocked()
            state = .normal
        case "c":
            resetGridLocked()
            state = .normal
        case "(", ")", "*", "+":
            state = .escCharset
        default:
            state = .normal
        }
    }

    private func handleCSILocked(_ scalar: UnicodeScalar) {
        if scalar.value >= 0x40 && scalar.value <= 0x7E {
            let params = csiBuf
            csiBuf.removeAll(keepingCapacity: true)
            state = .normal
            dispatchCSILocked(rawParams: params, cmd: scalar)
            return
        }
        if csiBuf.utf8.count < 64 {
            csiBuf.unicodeScalars.append(scalar)
        }
    }

    private func dispatchCSILocked(rawParams: String, cmd: UnicodeScalar) {
        if rawParams.hasPrefix("?") {
            dispatchPrivateCSILocked(rawParams: String(rawParams.dropFirst()), cmd: cmd)
            return
        }
        if rawParams.hasPrefix(">") || rawParams.hasPrefix("=") || rawParams.hasPrefix("<") {
            return
        }
        // Ignore CSI sequences carrying intermediate bytes (e.g. DECSCUSR "2 q").
        if rawParams.unicodeScalars.contains(where: { $0.value >= 0x20 && $0.value <= 0x2F }) {
            return
        }
        let params = parseCSIParams(rawParams)
        func arg(_ idx: Int, _ def: Int) -> Int {
            if idx < params.count && params[idx] > 0 {
                return params[idx]
            }
            return def
        }

        switch cmd {
        case "A":
            curRow = clampPos(curRow - arg(0, 1), limit: rows)
        case "B":
            curRow = clampPos(curRow + arg(0, 1), limit: rows)
        case "C":
            curCol = clampPos(curCol + arg(0, 1), limit: cols)
        case "D":
            curCol = clampPos(curCol - arg(0, 1), limit: cols)
        case "E":
            curRow = clampPos(curRow + arg(0, 1), limit: rows)
            curCol = 0
        case "F":
            curRow = clampPos(curRow - arg(0, 1), limit: rows)
            curCol = 0
        case "G":
            curCol = clampPos(arg(0, 1) - 1, limit: cols)
        case "d":
            curRow = clampPos(arg(0, 1) - 1, limit: rows)
        case "e":
            curRow = clampPos(curRow + arg(0, 1), limit: rows)
        case "H", "f":
            curRow = clampPos(arg(0, 1) - 1, limit: rows)
            curCol = clampPos(arg(1, 1) - 1, limit: cols)
        case "J":
            let mode = params.isEmpty ? 0 : params[0]
            eraseDisplayLocked(mode)
        case "K":
            let mode = params.isEmpty ? 0 : params[0]
            eraseLineLocked(mode)
        case "L":
            if curRow >= scrollTop && curRow <= scrollBottom {
                scrollDownRegionLocked(top: curRow, bottom: scrollBottom, count: arg(0, 1))
                curCol = 0
            }
        case "M":
            if curRow >= scrollTop && curRow <= scrollBottom {
                scrollUpRegionLocked(top: curRow, bottom: scrollBottom, count: arg(0, 1), recordScrollback: false)
                curCol = 0
            }
        case "@":
            insertCharsLocked(arg(0, 1))
        case "P":
            deleteCharsLocked(arg(0, 1))
        case "X":
            eraseCharsLocked(arg(0, 1))
        case "r":
            let top = (params.count >= 1 && params[0] > 0) ? (params[0] - 1) : 0
            let bottom = (params.count >= 2 && params[1] > 0) ? (params[1] - 1) : (rows - 1)
            let clampedTop = clampPos(top, limit: rows)
            let clampedBottom = clampPos(bottom, limit: rows)
            if clampedTop < clampedBottom {
                scrollTop = clampedTop
                scrollBottom = clampedBottom
            } else {
                scrollTop = 0
                scrollBottom = max(0, rows - 1)
            }
            curRow = 0
            curCol = 0
        case "S":
            scrollUpRegionLocked(top: scrollTop, bottom: scrollBottom, count: arg(0, 1), recordScrollback: true)
        case "T":
            scrollDownRegionLocked(top: scrollTop, bottom: scrollBottom, count: arg(0, 1))
        case "s":
            savedRow = curRow
            savedCol = curCol
        case "u":
            curRow = clampPos(savedRow, limit: rows)
            curCol = clampPos(savedCol, limit: cols)
        case "m":
            // Strip SGR color/style attributes cleanly.
            break
        default:
            break
        }
    }

    private func dispatchPrivateCSILocked(rawParams: String, cmd: UnicodeScalar) {
        guard cmd == "h" || cmd == "l" else { return }
        let enable = (cmd == "h")
        let params = parseCSIParams(rawParams)
        for mode in params {
            switch mode {
            case 1048:
                if enable {
                    savedRow = curRow
                    savedCol = curCol
                } else {
                    curRow = clampPos(savedRow, limit: rows)
                    curCol = clampPos(savedCol, limit: cols)
                }
            case 1049:
                if enable {
                    enterAltScreenLocked(saveCursor: true)
                } else {
                    leaveAltScreenLocked(restoreCursor: true)
                }
            case 47, 1047:
                if enable {
                    enterAltScreenLocked(saveCursor: false)
                } else {
                    leaveAltScreenLocked(restoreCursor: false)
                }
            default:
                break
            }
        }
    }

    private func enterAltScreenLocked(saveCursor: Bool) {
        if saveCursor {
            savedRow = curRow
            savedCol = curCol
        }
        guard !inAltScreen else { return }
        mainGrid = grid
        mainCurRow = curRow
        mainCurCol = curCol
        mainSavedRow = savedRow
        mainSavedCol = savedCol
        mainScrollTop = scrollTop
        mainScrollBottom = scrollBottom
        inAltScreen = true
        grid = Array(repeating: makeBlankRow(cols), count: rows)
        scrollTop = 0
        scrollBottom = max(0, rows - 1)
        if saveCursor {
            curRow = 0
            curCol = 0
        } else {
            curRow = clampPos(curRow, limit: rows)
            curCol = clampPos(curCol, limit: cols)
        }
    }

    private func leaveAltScreenLocked(restoreCursor: Bool) {
        guard inAltScreen else { return }
        inAltScreen = false
        if let saved = mainGrid {
            grid = resizeGridLocked(saved, toCols: cols, toRows: rows)
        } else {
            grid = Array(repeating: makeBlankRow(cols), count: rows)
        }
        mainGrid = nil
        scrollTop = clampPos(mainScrollTop, limit: rows)
        scrollBottom = clampPos(mainScrollBottom, limit: rows)
        if scrollBottom < scrollTop {
            scrollTop = 0
            scrollBottom = max(0, rows - 1)
        }
        savedRow = clampPos(mainSavedRow, limit: rows)
        savedCol = clampPos(mainSavedCol, limit: cols)
        if restoreCursor {
            curRow = clampPos(mainCurRow, limit: rows)
            curCol = clampPos(mainCurCol, limit: cols)
        } else {
            curRow = clampPos(curRow, limit: rows)
            curCol = clampPos(curCol, limit: cols)
        }
    }

    private func insertCharsLocked(_ count: Int) {
        guard count > 0, cols > 0 else { return }
        let col = clampPos(curCol, limit: cols)
        let n = min(count, cols - col)
        guard n > 0 else { return }
        clearWideBoundary(&grid[curRow], col: col)
        if cols - n < cols {
            clearWideBoundary(&grid[curRow], col: cols - n)
        }
        if col + n < cols {
            for c in stride(from: cols - 1, through: col + n, by: -1) {
                grid[curRow][c] = grid[curRow][c - n]
            }
        }
        for c in col..<(col + n) {
            grid[curRow][c] = UnicodeScalar(0x20)
        }
        if Self.scalarDisplayWidth(grid[curRow][cols - 1]) == 2 {
            grid[curRow][cols - 1] = UnicodeScalar(0x20)
        }
    }

    private func deleteCharsLocked(_ count: Int) {
        guard count > 0, cols > 0 else { return }
        let col = clampPos(curCol, limit: cols)
        let n = min(count, cols - col)
        guard n > 0 else { return }
        clearWideBoundary(&grid[curRow], col: col)
        if col + n < cols {
            clearWideBoundary(&grid[curRow], col: col + n)
            for c in col..<(cols - n) {
                grid[curRow][c] = grid[curRow][c + n]
            }
        }
        for c in (cols - n)..<cols {
            grid[curRow][c] = UnicodeScalar(0x20)
        }
    }

    private func eraseCharsLocked(_ count: Int) {
        guard count > 0, cols > 0 else { return }
        let col = clampPos(curCol, limit: cols)
        let n = min(count, cols - col)
        guard n > 0 else { return }
        clearWideBoundary(&grid[curRow], col: col)
        if col + n - 1 < cols {
            clearWideBoundary(&grid[curRow], col: col + n - 1)
        }
        for c in col..<(col + n) {
            grid[curRow][c] = UnicodeScalar(0x20)
        }
    }

    private func eraseDisplayLocked(_ mode: Int) {
        switch mode {
        case 0:
            eraseLineLocked(0)
            if curRow + 1 < rows {
                for r in (curRow + 1)..<rows {
                    grid[r] = makeBlankRow(cols)
                }
            }
        case 1:
            if curRow > 0 {
                for r in 0..<curRow {
                    grid[r] = makeBlankRow(cols)
                }
            }
            eraseLineLocked(1)
        case 2, 3:
            for r in 0..<rows {
                grid[r] = makeBlankRow(cols)
            }
            if mode == 3 && !inAltScreen {
                scrollback.removeAll(keepingCapacity: false)
            }
        default:
            break
        }
    }

    private func eraseLineLocked(_ mode: Int) {
        switch mode {
        case 0:
            if curCol < cols {
                clearWideBoundary(&grid[curRow], col: curCol)
                for c in curCol..<cols {
                    grid[curRow][c] = UnicodeScalar(0x20)
                }
            }
        case 1:
            let limit = min(curCol, cols - 1)
            if limit >= 0 {
                clearWideBoundary(&grid[curRow], col: limit)
                for c in 0...limit {
                    grid[curRow][c] = UnicodeScalar(0x20)
                }
            }
        case 2:
            grid[curRow] = makeBlankRow(cols)
        default:
            break
        }
    }

    private func lineFeedLocked() {
        if curRow == scrollBottom {
            scrollUpRegionLocked(top: scrollTop, bottom: scrollBottom, count: 1, recordScrollback: true)
            return
        }
        if curRow + 1 < rows {
            curRow += 1
        }
    }

    private func reverseIndexLocked() {
        if curRow == scrollTop {
            scrollDownRegionLocked(top: scrollTop, bottom: scrollBottom, count: 1)
            return
        }
        if curRow > 0 {
            curRow -= 1
        }
    }

    private func scrollUpRegionLocked(top: Int, bottom: Int, count: Int, recordScrollback: Bool) {
        let clampedTop = clampPos(top, limit: rows)
        let clampedBottom = clampPos(bottom, limit: rows)
        guard clampedTop <= clampedBottom else { return }
        let span = clampedBottom - clampedTop + 1
        let n = max(1, min(count, span))
        if recordScrollback && !inAltScreen && clampedTop == 0 && clampedBottom == rows - 1 && maxScrollback > 0 {
            for r in 0..<n {
                scrollback.append(trimRow(grid[r]))
            }
            if scrollback.count > maxScrollback {
                scrollback.removeFirst(scrollback.count - maxScrollback)
            }
        }
        if n < span {
            for r in clampedTop...(clampedBottom - n) {
                grid[r] = grid[r + n]
            }
        }
        for r in (clampedBottom - n + 1)...clampedBottom {
            grid[r] = makeBlankRow(cols)
        }
    }

    private func scrollDownRegionLocked(top: Int, bottom: Int, count: Int) {
        let clampedTop = clampPos(top, limit: rows)
        let clampedBottom = clampPos(bottom, limit: rows)
        guard clampedTop <= clampedBottom else { return }
        let span = clampedBottom - clampedTop + 1
        let n = max(1, min(count, span))
        if n < span {
            for r in stride(from: clampedBottom, through: clampedTop + n, by: -1) {
                grid[r] = grid[r - n]
            }
        }
        for r in clampedTop..<(clampedTop + n) {
            grid[r] = makeBlankRow(cols)
        }
    }

    private func commitOSCLocked() {
        let raw = oscBuf
        oscBuf.removeAll(keepingCapacity: true)
        guard let semi = raw.firstIndex(of: ";") else { return }
        let code = raw[..<semi]
        let text = raw[raw.index(after: semi)...]
        if code == "0" || code == "2" {
            title = text.trimmingCharacters(in: .whitespacesAndNewlines)
        }
    }

    // MARK: - Helpers

    private func parseCSIParams(_ raw: String) -> [Int] {
        if raw.isEmpty {
            return []
        }
        return raw.split(separator: ";", omittingEmptySubsequences: false).map { part in
            if part.isEmpty { return 0 }
            if let n = Int(part), n >= 0 { return n }
            return 0
        }
    }

    private func clampPos(_ value: Int, limit: Int) -> Int {
        if value < 0 { return 0 }
        if value >= limit { return max(0, limit - 1) }
        return value
    }

    private func clearWideBoundary(_ row: inout [UnicodeScalar], col: Int) {
        guard col >= 0 && col < row.count else { return }
        if row[col] == Self.wideContinuation {
            row[col] = UnicodeScalar(0x20)
            if col > 0 {
                row[col - 1] = UnicodeScalar(0x20)
            }
            return
        }
        if col + 1 < row.count && row[col + 1] == Self.wideContinuation {
            row[col] = UnicodeScalar(0x20)
            row[col + 1] = UnicodeScalar(0x20)
        }
    }

    /// Returns the monospace terminal cell width (0, 1, or 2) matching Go `internal/terminal/vt.go`.
    public static func scalarDisplayWidth(_ scalar: UnicodeScalar) -> Int {
        let v = scalar.value
        if v < 0x20 || v == 0x7F {
            return 0
        }
        if v < 0x0300 {
            return 1
        }
        let cat = scalar.properties.generalCategory
        if cat == .nonspacingMark || cat == .enclosingMark {
            return 0
        }
        if v == 0x200B || v == 0x200C || v == 0x200D || v == 0xFEFF || (v >= 0xFE00 && v <= 0xFE0F) {
            return 0
        }
        if (v >= 0x1100 && v <= 0x115F) ||
            v == 0x2329 || v == 0x232A ||
            (v >= 0x2E80 && v <= 0x303E) ||
            (v >= 0x3040 && v <= 0x33FF) ||
            (v >= 0x3400 && v <= 0x4DBF) ||
            (v >= 0x4E00 && v <= 0x9FFF) ||
            (v >= 0xA000 && v <= 0xA4CF) ||
            (v >= 0xA960 && v <= 0xA97C) ||
            (v >= 0xAC00 && v <= 0xD7A3) ||
            (v >= 0xF900 && v <= 0xFAFF) ||
            (v >= 0xFE10 && v <= 0xFE19) ||
            (v >= 0xFE30 && v <= 0xFE6F) ||
            (v >= 0xFF01 && v <= 0xFF60) ||
            (v >= 0xFFE0 && v <= 0xFFE6) ||
            (v >= 0x1B000 && v <= 0x1B12F) ||
            (v >= 0x1B150 && v <= 0x1B167) ||
            (v >= 0x20000 && v <= 0x2FFFD) ||
            (v >= 0x30000 && v <= 0x3FFFD) {
            return 2
        }
        if (v >= 0x231A && v <= 0x231B) ||
            (v >= 0x23E9 && v <= 0x23EC) ||
            v == 0x23F0 || v == 0x23F3 ||
            (v >= 0x25FD && v <= 0x25FE) ||
            (v >= 0x2614 && v <= 0x2615) ||
            (v >= 0x2648 && v <= 0x2653) ||
            v == 0x267F || v == 0x2693 || v == 0x26A1 ||
            (v >= 0x26AA && v <= 0x26AB) ||
            (v >= 0x26BD && v <= 0x26BE) ||
            (v >= 0x26C4 && v <= 0x26C5) ||
            v == 0x26CE || v == 0x26D4 || v == 0x26EA ||
            (v >= 0x26F2 && v <= 0x26F3) ||
            v == 0x26F5 || v == 0x26FA || v == 0x26FD ||
            v == 0x2705 || (v >= 0x270A && v <= 0x270B) ||
            v == 0x2728 || v == 0x274C || v == 0x274E ||
            (v >= 0x2753 && v <= 0x2755) || v == 0x2757 ||
            (v >= 0x2795 && v <= 0x2797) || v == 0x27B0 || v == 0x27BF ||
            (v >= 0x2B1B && v <= 0x2B1C) || v == 0x2B50 || v == 0x2B55 ||
            (v >= 0x1F300 && v <= 0x1F64F) ||
            (v >= 0x1F680 && v <= 0x1F6FF) ||
            (v >= 0x1F900 && v <= 0x1F9FF) ||
            (v >= 0x1FA70 && v <= 0x1FAFF) {
            return 2
        }
        return 1
    }

    private func trimRow(_ row: [UnicodeScalar]) -> String {
        var end = row.count
        while end > 0 && row[end - 1].value == 0x20 {
            end -= 1
        }
        if end == 0 {
            return ""
        }
        var view = String.UnicodeScalarView()
        view.reserveCapacity(end)
        for i in 0..<end {
            if row[i] == Self.wideContinuation {
                continue
            }
            view.append(row[i])
        }
        return String(view)
    }

    private func isValidUtf8Prefix(_ buf: [UInt8], start: Int, length: Int) -> Bool {
        guard length >= 1 else { return false }
        let b0 = buf[start]
        if length == 1 {
            return (b0 >= 0xC2 && b0 <= 0xF4)
        }
        let b1 = buf[start + 1]
        if !isValidSecondByte(b0: b0, b1: b1) {
            return false
        }
        if length >= 3 {
            let b2 = buf[start + 2]
            if (b2 & 0xC0) != 0x80 {
                return false
            }
        }
        return true
    }

    private func isValidSecondByte(b0: UInt8, b1: UInt8) -> Bool {
        if b0 == 0xE0 {
            return b1 >= 0xA0 && b1 <= 0xBF
        } else if b0 == 0xED {
            return b1 >= 0x80 && b1 <= 0x9F
        } else if b0 == 0xF0 {
            return b1 >= 0x90 && b1 <= 0xBF
        } else if b0 == 0xF4 {
            return b1 >= 0x80 && b1 <= 0x8F
        }
        return (b1 & 0xC0) == 0x80
    }

    private func decodeUtf8Scalar(_ buf: [UInt8], start: Int, length: Int) -> UnicodeScalar? {
        let b0 = buf[start]
        switch length {
        case 2:
            let b1 = buf[start + 1]
            guard (b1 & 0xC0) == 0x80 else { return nil }
            let cp = (UInt32(b0 & 0x1F) << 6) | UInt32(b1 & 0x3F)
            return UnicodeScalar(cp)
        case 3:
            let b1 = buf[start + 1]
            let b2 = buf[start + 2]
            guard isValidSecondByte(b0: b0, b1: b1), (b2 & 0xC0) == 0x80 else { return nil }
            let cp = (UInt32(b0 & 0x0F) << 12) | (UInt32(b1 & 0x3F) << 6) | UInt32(b2 & 0x3F)
            return UnicodeScalar(cp)
        case 4:
            let b1 = buf[start + 1]
            let b2 = buf[start + 2]
            let b3 = buf[start + 3]
            guard isValidSecondByte(b0: b0, b1: b1),
                  (b2 & 0xC0) == 0x80,
                  (b3 & 0xC0) == 0x80 else { return nil }
            let cp = (UInt32(b0 & 0x07) << 18)
                | (UInt32(b1 & 0x3F) << 12)
                | (UInt32(b2 & 0x3F) << 6)
                | UInt32(b3 & 0x3F)
            return UnicodeScalar(cp)
        default:
            return nil
        }
    }
}
