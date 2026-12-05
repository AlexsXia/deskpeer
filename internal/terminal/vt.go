package terminal

import (
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"syngnat.top/deskpeer/internal/protocol"
)

const defaultMaxScrollback = 2000

type vtState int

const (
	vtNormal vtState = iota
	vtEsc
	vtCharset
	vtCSI
	vtOSC
	vtOSCEsc
)

// Screen is a thread-safe lightweight VT100/ANSI terminal grid with scrollback.
// It strips ANSI styling/escape sequences cleanly while preserving cursor
// movement, carriage returns, backspaces, screen clears, and OSC window titles.
type Screen struct {
	mu            sync.Mutex
	cols          int
	rows          int
	maxScrollback int
	grid          [][]rune
	scrollback    []string
	curRow        int
	curCol        int
	savedRow      int
	savedCol      int
	title         string
	state         vtState
	csiBuf        strings.Builder
	oscBuf        strings.Builder
	utf8Pending   []byte
}

func NewScreen(cols, rows int) *Screen {
	cols, rows = protocol.ClampTerminalSize(cols, rows)
	s := &Screen{
		cols:          cols,
		rows:          rows,
		maxScrollback: defaultMaxScrollback,
	}
	s.resetGrid()
	return s
}

func (s *Screen) resetGrid() {
	s.grid = make([][]rune, s.rows)
	for r := 0; r < s.rows; r++ {
		s.grid[r] = makeBlankRow(s.cols)
	}
	s.curRow = 0
	s.curCol = 0
}

func makeBlankRow(cols int) []rune {
	row := make([]rune, cols)
	for i := range row {
		row[i] = ' '
	}
	return row
}

func (s *Screen) Resize(cols, rows int) {
	cols, rows = protocol.ClampTerminalSize(cols, rows)
	s.mu.Lock()
	defer s.mu.Unlock()
	if cols == s.cols && rows == s.rows {
		return
	}
	next := make([][]rune, rows)
	for r := 0; r < rows; r++ {
		next[r] = makeBlankRow(cols)
		if r < len(s.grid) {
			copy(next[r], s.grid[r])
		}
	}
	s.cols = cols
	s.rows = rows
	s.grid = next
	if s.curRow >= rows {
		s.curRow = rows - 1
	}
	if s.curCol >= cols {
		s.curCol = cols - 1
	}
}

func (s *Screen) Write(raw []byte) {
	if len(raw) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	buf := raw
	if len(s.utf8Pending) > 0 {
		buf = append(s.utf8Pending, raw...)
		s.utf8Pending = nil
	}
	for len(buf) > 0 {
		if buf[0] < utf8.RuneSelf {
			s.feedRune(rune(buf[0]))
			buf = buf[1:]
			continue
		}
		if !utf8.FullRune(buf) && len(buf) < utf8.UTFMax {
			s.utf8Pending = append([]byte(nil), buf...)
			break
		}
		r, size := utf8.DecodeRune(buf)
		s.feedRune(r)
		buf = buf[size:]
	}
}

func (s *Screen) feedRune(r rune) {
	switch s.state {
	case vtNormal:
		s.handleNormal(r)
	case vtEsc:
		s.handleEsc(r)
	case vtCharset:
		// Consume single charset designator byte (e.g. 'B' in ESC ( B).
		s.state = vtNormal
	case vtCSI:
		s.handleCSI(r)
	case vtOSC:
		if r == '\x07' {
			s.commitOSC()
			s.state = vtNormal
		} else if r == '\x1b' {
			s.state = vtOSCEsc
		} else if s.oscBuf.Len() < 512 {
			s.oscBuf.WriteRune(r)
		}
	case vtOSCEsc:
		if r == '\\' {
			s.commitOSC()
		}
		s.state = vtNormal
	}
}

func (s *Screen) handleNormal(r rune) {
	switch r {
	case '\x1b':
		s.state = vtEsc
	case '\r':
		s.curCol = 0
	case '\n', '\v', '\f':
		s.lineFeed()
	case '\b':
		if s.curCol > 0 {
			s.curCol--
		}
	case '\t':
		next := ((s.curCol / 8) + 1) * 8
		if next >= s.cols {
			next = s.cols - 1
		}
		s.curCol = next
	case '\x00', '\x07', '\x0e', '\x0f':
		// ignore NUL, BEL, SO/SI
	default:
		if r < 0x20 || r == 0x7f {
			return
		}
		if s.curCol >= s.cols {
			s.curCol = 0
			s.lineFeed()
		}
		s.grid[s.curRow][s.curCol] = r
		s.curCol++
	}
}

func (s *Screen) handleEsc(r rune) {
	switch r {
	case '[':
		s.csiBuf.Reset()
		s.state = vtCSI
	case ']':
		s.oscBuf.Reset()
		s.state = vtOSC
	case '7':
		s.savedRow, s.savedCol = s.curRow, s.curCol
		s.state = vtNormal
	case '8':
		s.curRow, s.curCol = clampPos(s.savedRow, s.rows), clampPos(s.savedCol, s.cols)
		s.state = vtNormal
	case 'c':
		s.resetGrid()
		s.state = vtNormal
	case '(', ')', '*', '+':
		// Charset designation (G0-G3); consume the following designator byte.
		s.state = vtCharset
	default:
		s.state = vtNormal
	}
}

func (s *Screen) handleCSI(r rune) {
	if r >= 0x40 && r <= 0x7e {
		s.dispatchCSI(s.csiBuf.String(), r)
		s.csiBuf.Reset()
		s.state = vtNormal
		return
	}
	if s.csiBuf.Len() < 64 {
		s.csiBuf.WriteRune(r)
	}
}

func (s *Screen) dispatchCSI(rawParams string, cmd rune) {
	private := strings.HasPrefix(rawParams, "?") || strings.HasPrefix(rawParams, ">") || strings.HasPrefix(rawParams, "=") || strings.HasPrefix(rawParams, "<")
	if private {
		return
	}
	params := parseCSIParams(rawParams)
	arg := func(idx, def int) int {
		if idx < len(params) && params[idx] > 0 {
			return params[idx]
		}
		return def
	}
	switch cmd {
	case 'A':
		s.curRow = clampPos(s.curRow-arg(0, 1), s.rows)
	case 'B':
		s.curRow = clampPos(s.curRow+arg(0, 1), s.rows)
	case 'C':
		s.curCol = clampPos(s.curCol+arg(0, 1), s.cols)
	case 'D':
		s.curCol = clampPos(s.curCol-arg(0, 1), s.cols)
	case 'G':
		s.curCol = clampPos(arg(0, 1)-1, s.cols)
	case 'H', 'f':
		row := arg(0, 1) - 1
		col := arg(1, 1) - 1
		s.curRow = clampPos(row, s.rows)
		s.curCol = clampPos(col, s.cols)
	case 'J':
		mode := 0
		if len(params) > 0 {
			mode = params[0]
		}
		s.eraseDisplay(mode)
	case 'K':
		mode := 0
		if len(params) > 0 {
			mode = params[0]
		}
		s.eraseLine(mode)
	case 'S':
		for i := 0; i < arg(0, 1); i++ {
			s.scrollUp()
		}
	case 's':
		s.savedRow, s.savedCol = s.curRow, s.curCol
	case 'u':
		s.curRow, s.curCol = clampPos(s.savedRow, s.rows), clampPos(s.savedCol, s.cols)
	case 'm':
		// SGR color/style attributes intentionally stripped for clean monochrome rendering.
	}
}

func (s *Screen) eraseDisplay(mode int) {
	switch mode {
	case 0:
		s.eraseLine(0)
		for r := s.curRow + 1; r < s.rows; r++ {
			s.grid[r] = makeBlankRow(s.cols)
		}
	case 1:
		for r := 0; r < s.curRow; r++ {
			s.grid[r] = makeBlankRow(s.cols)
		}
		s.eraseLine(1)
	case 2, 3:
		for r := 0; r < s.rows; r++ {
			s.grid[r] = makeBlankRow(s.cols)
		}
		if mode == 3 {
			s.scrollback = nil
		}
	}
}

func (s *Screen) eraseLine(mode int) {
	row := s.grid[s.curRow]
	switch mode {
	case 0:
		for c := s.curCol; c < s.cols; c++ {
			row[c] = ' '
		}
	case 1:
		for c := 0; c <= s.curCol && c < s.cols; c++ {
			row[c] = ' '
		}
	case 2:
		s.grid[s.curRow] = makeBlankRow(s.cols)
	}
}

func (s *Screen) lineFeed() {
	if s.curRow+1 < s.rows {
		s.curRow++
		return
	}
	s.scrollUp()
}

func (s *Screen) scrollUp() {
	top := trimRow(s.grid[0])
	s.scrollback = append(s.scrollback, top)
	if len(s.scrollback) > s.maxScrollback {
		drop := len(s.scrollback) - s.maxScrollback
		copy(s.scrollback, s.scrollback[drop:])
		clear(s.scrollback[s.maxScrollback:])
		s.scrollback = s.scrollback[:s.maxScrollback]
	}
	copy(s.grid, s.grid[1:])
	s.grid[s.rows-1] = makeBlankRow(s.cols)
}

func (s *Screen) commitOSC() {
	raw := s.oscBuf.String()
	s.oscBuf.Reset()
	code, text, ok := strings.Cut(raw, ";")
	if !ok {
		return
	}
	if code == "0" || code == "2" {
		s.title = strings.TrimSpace(text)
	}
}

func (s *Screen) Snapshot() (lines []string, curRow, curCol, cols, rows int, title string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lastNonEmpty := s.curRow
	for r := s.rows - 1; r > lastNonEmpty; r-- {
		if trimRow(s.grid[r]) != "" {
			lastNonEmpty = r
			break
		}
	}
	out := make([]string, 0, len(s.scrollback)+lastNonEmpty+1)
	out = append(out, s.scrollback...)
	for r := 0; r <= lastNonEmpty; r++ {
		out = append(out, trimRow(s.grid[r]))
	}
	return out, len(s.scrollback) + s.curRow, s.curCol, s.cols, s.rows, s.title
}

func (s *Screen) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scrollback = nil
	s.resetGrid()
}

func parseCSIParams(raw string) []int {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ";")
	out := make([]int, len(parts))
	for i, part := range parts {
		if part == "" {
			continue
		}
		if n, err := strconv.Atoi(part); err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}

func clampPos(v, limit int) int {
	if v < 0 {
		return 0
	}
	if v >= limit {
		return limit - 1
	}
	return v
}

func trimRow(row []rune) string {
	end := len(row)
	for end > 0 && row[end-1] == ' ' {
		end--
	}
	return string(row[:end])
}
