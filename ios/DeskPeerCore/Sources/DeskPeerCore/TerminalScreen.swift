import Foundation

public struct TerminalSnapshot: Equatable, Sendable {
    public let lines: [String]
    public let cursorRow: Int
    public let cursorCol: Int
    public let cols: Int
    public let rows: Int
    public let title: String

    public init(
        lines: [String],
        cursorRow: Int,
        cursorCol: Int,
        cols: Int,
        rows: Int,
        title: String
    ) {
        self.lines = lines
        self.cursorRow = cursorRow
        self.cursorCol = cursorCol
        self.cols = cols
        self.rows = rows
        self.title = title
    }
}

/// Thread-safe lightweight VT100/ANSI screen buffer with scrollback.
/// Mirrors Go `internal/terminal/vt.go`: strips ANSI styling cleanly while
/// preserving cursor movement, carriage returns, backspaces, tabs, screen/line
/// erasures, OSC window titles, and UTF-8 sequences split across chunks.
public final class TerminalScreen: @unchecked Sendable {
    public static let defaultMaxScrollback = 2000

    private enum VTState {
        case normal
        case esc
        case escCharset
        case csi
        case osc
        case oscEsc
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
        var nextGrid = Array(repeating: makeBlankRow(clamped.cols), count: clamped.rows)
        let copyRows = min(clamped.rows, grid.count)
        for r in 0..<copyRows {
            let copyCols = min(clamped.cols, grid[r].count)
            for c in 0..<copyCols {
                nextGrid[r][c] = grid[r][c]
            }
        }
        cols = clamped.cols
        rows = clamped.rows
        grid = nextGrid
        if curRow >= rows { curRow = rows - 1 }
        if curCol >= cols { curCol = cols - 1 }
        if savedRow >= rows { savedRow = rows - 1 }
        if savedCol >= cols { savedCol = cols - 1 }
    }

    public func clear() {
        lock.lock()
        defer { lock.unlock() }
        scrollback.removeAll(keepingCapacity: false)
        utf8Pending.removeAll(keepingCapacity: false)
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
            title: title
        )
    }

    // MARK: - VT State Machine (Locked)

    private func resetGridLocked() {
        grid = Array(repeating: makeBlankRow(cols), count: rows)
        curRow = 0
        curCol = 0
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
            if curCol >= cols {
                curCol = 0
                lineFeedLocked()
            }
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
        case "7":
            savedRow = curRow
            savedCol = curCol
            state = .normal
        case "8":
            curRow = clampPos(savedRow, limit: rows)
            curCol = clampPos(savedCol, limit: cols)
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
        if rawParams.hasPrefix("?") || rawParams.hasPrefix(">") || rawParams.hasPrefix("=") || rawParams.hasPrefix("<") {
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
        case "G":
            curCol = clampPos(arg(0, 1) - 1, limit: cols)
        case "H", "f":
            curRow = clampPos(arg(0, 1) - 1, limit: rows)
            curCol = clampPos(arg(1, 1) - 1, limit: cols)
        case "J":
            let mode = params.isEmpty ? 0 : params[0]
            eraseDisplayLocked(mode)
        case "K":
            let mode = params.isEmpty ? 0 : params[0]
            eraseLineLocked(mode)
        case "S":
            for _ in 0..<arg(0, 1) {
                scrollUpLocked()
            }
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
            if mode == 3 {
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
                for c in curCol..<cols {
                    grid[curRow][c] = UnicodeScalar(0x20)
                }
            }
        case 1:
            let limit = min(curCol, cols - 1)
            if limit >= 0 {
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
        if curRow + 1 < rows {
            curRow += 1
            return
        }
        scrollUpLocked()
    }

    private func scrollUpLocked() {
        let top = trimRow(grid[0])
        if maxScrollback > 0 {
            scrollback.append(top)
            if scrollback.count > maxScrollback {
                scrollback.removeFirst(scrollback.count - maxScrollback)
            }
        }
        if rows > 1 {
            for r in 0..<(rows - 1) {
                grid[r] = grid[r + 1]
            }
        }
        grid[rows - 1] = makeBlankRow(cols)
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
