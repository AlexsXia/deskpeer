package uibridge

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/terminal"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// TerminalSelection describes a character-grid text selection on a terminal canvas.
// StartCol and EndCol are rune indices on StartRow and EndRow respectively.
type TerminalSelection struct {
	Active   bool
	StartRow int
	StartCol int
	EndRow   int
	EndCol   int
}

// Normalized returns ordered endpoints (r0, c0) < (r1, c1) and ok=true when non-empty.
func (s TerminalSelection) Normalized() (r0, c0, r1, c1 int, ok bool) {
	if !s.Active {
		return 0, 0, 0, 0, false
	}
	r0, c0, r1, c1 = s.StartRow, s.StartCol, s.EndRow, s.EndCol
	if r0 > r1 || (r0 == r1 && c0 > c1) {
		r0, c0, r1, c1 = r1, c1, r0, c0
	}
	if r0 == r1 && c0 == c1 {
		return 0, 0, 0, 0, false
	}
	return r0, c0, r1, c1, true
}

// TerminalCellFromPoint maps a scroll-local pointer coordinate (x, y) to a
// terminal (row, runeCol) pair accounting for scroll offset and double-width CJK runes.
func TerminalCellFromPoint(
	x, y float32,
	scroll *ui.ScrollState,
	padX, padY, fontSize, lineHeight float32,
	lines []string,
) (row, runeCol int) {
	if len(lines) == 0 {
		return 0, 0
	}
	if fontSize <= 0 {
		fontSize = 12.5
	}
	if lineHeight <= 0 {
		lineHeight = 1.4
	}
	scrollY := float32(0)
	scrollX := float32(0)
	if scroll != nil {
		if scroll.Y > 0 {
			if scroll.MaxY > 0 && scroll.Y > scroll.MaxY {
				scrollY = scroll.MaxY
			} else {
				scrollY = scroll.Y
			}
		}
		if scroll.X > 0 {
			if scroll.MaxX > 0 && scroll.X > scroll.MaxX {
				scrollX = scroll.MaxX
			} else {
				scrollX = scroll.X
			}
		}
	}
	lineH := fontSize * lineHeight
	charW := fontSize * 0.61
	cy := y + scrollY - padY
	cx := x + scrollX - padX
	if cy < 0 {
		row = 0
	} else {
		row = int(cy / lineH)
		if row >= len(lines) {
			row = len(lines) - 1
		}
	}
	if cx <= 0 {
		return row, 0
	}
	runes := []rune(lines[row])
	var accW float32
	for i, r := range runes {
		w := terminal.RuneDisplayWidth(r)
		if w <= 0 {
			w = 1
		}
		rw := float32(w) * charW
		if cx < accW+rw*0.5 {
			return row, i
		}
		accW += rw
	}
	return row, len(runes)
}

// TerminalWordBounds returns [startCol, endCol) rune bounds for double-click word selection.
func TerminalWordBounds(line string, runeCol int) (startCol, endCol int) {
	runes := []rune(line)
	if len(runes) == 0 {
		return 0, 0
	}
	if runeCol < 0 {
		runeCol = 0
	}
	if runeCol >= len(runes) {
		runeCol = len(runes) - 1
	}
	cls := terminalRuneClass(runes[runeCol])
	startCol = runeCol
	for startCol > 0 && terminalRuneClass(runes[startCol-1]) == cls {
		startCol--
	}
	endCol = runeCol + 1
	for endCol < len(runes) && terminalRuneClass(runes[endCol]) == cls {
		endCol++
	}
	return startCol, endCol
}

func terminalRuneClass(r rune) uint8 {
	if unicode.IsSpace(r) {
		return 0
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return 1
	}
	switch r {
	case '_', '-', '.', '/', '\\', ':', '@', '~', '+':
		return 1
	default:
		return 2
	}
}

// TerminalSelectedText extracts the plain UTF-8 text covered by sel from lines.
func TerminalSelectedText(lines []string, sel TerminalSelection) string {
	r0, c0, r1, c1, ok := sel.Normalized()
	if !ok || len(lines) == 0 {
		return ""
	}
	if r0 < 0 {
		r0 = 0
	}
	if r1 >= len(lines) {
		r1 = len(lines) - 1
	}
	if r0 > r1 {
		return ""
	}
	clampCol := func(runes []rune, col int) int {
		if col < 0 {
			return 0
		}
		if col > len(runes) {
			return len(runes)
		}
		return col
	}
	if r0 == r1 {
		runes := []rune(lines[r0])
		a := clampCol(runes, c0)
		b := clampCol(runes, c1)
		if a >= b {
			return ""
		}
		return string(runes[a:b])
	}
	var b strings.Builder
	first := []rune(lines[r0])
	b.WriteString(string(first[clampCol(first, c0):]))
	for r := r0 + 1; r < r1; r++ {
		b.WriteByte('\n')
		b.WriteString(lines[r])
	}
	b.WriteByte('\n')
	last := []rune(lines[r1])
	b.WriteString(string(last[:clampCol(last, c1)]))
	return b.String()
}

type richSpanStyle struct {
	fg        ui.Color
	bg        ui.Color
	weight    int
	italic    bool
	underline bool
	strike    bool
}

// BuildTerminalRichSpans converts VT styled lines (or plain lines fallback) into
// coalesced MyGo ui.Span slices with ANSI SGR colors, text selection highlight,
// and block/beam cursor overlay.
func BuildTerminalRichSpans(
	styledLines []terminal.StyledLine,
	plainLines []string,
	curRow, curCol int,
	showCursor bool,
	sel TerminalSelection,
	dark bool,
	defaultFG, defaultBG ui.Color,
) []ui.Span {
	rowCount := len(styledLines)
	if rowCount == 0 {
		rowCount = len(plainLines)
	}
	if rowCount == 0 {
		if showCursor {
			return []ui.Span{{Text: "█", Color: defaultFG}}
		}
		return nil
	}

	r0, c0, r1, c1, hasSel := sel.Normalized()
	selBG := styles.TerminalSelectionBG(dark)
	defaultKey := richSpanStyle{fg: defaultFG}

	var spans []ui.Span
	var curBuf strings.Builder
	var curKey richSpanStyle
	hasCur := false

	flush := func() {
		if curBuf.Len() == 0 {
			return
		}
		spans = append(spans, ui.Span{
			Text:          curBuf.String(),
			Color:         curKey.fg,
			Background:    curKey.bg,
			Weight:        curKey.weight,
			Italic:        curKey.italic,
			Underline:     curKey.underline,
			Strikethrough: curKey.strike,
		})
		curBuf.Reset()
	}

	emitRune := func(ch rune, key richSpanStyle) {
		if !hasCur {
			curKey = key
			hasCur = true
		} else if key != curKey {
			flush()
			curKey = key
		}
		curBuf.WriteRune(ch)
	}

	for r := 0; r < rowCount; r++ {
		runes, cellStyles := flattenTerminalRow(styledLines, plainLines, r)
		cursorRow := showCursor && r == curRow && curCol >= 0
		cursorInserted := false
		dispCol := 0

		for idx, ch := range runes {
			if cursorRow && !cursorInserted && dispCol >= curCol {
				cursorInserted = true
				if ch == ' ' {
					ch = '█'
				} else {
					emitRune('▎', resolveRichSpanStyle(cellStyles[idx], false, dark, defaultFG, defaultBG, selBG))
				}
			}
			selected := isTerminalRuneSelected(r, idx, r0, c0, r1, c1, hasSel)
			emitRune(ch, resolveRichSpanStyle(cellStyles[idx], selected, dark, defaultFG, defaultBG, selBG))
			w := terminal.RuneDisplayWidth(ch)
			if w <= 0 {
				w = 1
			}
			dispCol += w
		}

		if cursorRow && !cursorInserted {
			for dispCol < curCol {
				emitRune(' ', defaultKey)
				dispCol++
			}
			emitRune('█', defaultKey)
		}

		if r < rowCount-1 {
			emitRune('\n', defaultKey)
		}
	}
	flush()
	return spans
}

func flattenTerminalRow(styledLines []terminal.StyledLine, plainLines []string, row int) ([]rune, []terminal.CellStyle) {
	if row < len(styledLines) && len(styledLines[row]) > 0 {
		var runes []rune
		var cellStyles []terminal.CellStyle
		for _, sp := range styledLines[row] {
			for _, ch := range sp.Text {
				runes = append(runes, ch)
				cellStyles = append(cellStyles, sp.Style)
			}
		}
		return runes, cellStyles
	}
	if row < len(plainLines) && plainLines[row] != "" {
		runes := []rune(plainLines[row])
		return runes, make([]terminal.CellStyle, len(runes))
	}
	return nil, nil
}

func isTerminalRuneSelected(r, col, r0, c0, r1, c1 int, hasSel bool) bool {
	if !hasSel || r < r0 || r > r1 {
		return false
	}
	if r0 == r1 {
		return col >= c0 && col < c1
	}
	if r == r0 {
		return col >= c0
	}
	if r == r1 {
		return col < c1
	}
	return true
}

func resolveRichSpanStyle(
	st terminal.CellStyle,
	selected bool,
	dark bool,
	defaultFG, defaultBG, selBG ui.Color,
) richSpanStyle {
	fg := styles.ResolveTerminalColor(uint8(st.FG.Kind), st.FG.Index, st.FG.R, st.FG.G, st.FG.B, dark, defaultFG)
	bg := styles.ResolveTerminalColor(uint8(st.BG.Kind), st.BG.Index, st.BG.R, st.BG.G, st.BG.B, dark, ui.Color{})
	if st.Attr&terminal.AttrInverse != 0 {
		invFG := bg
		if st.BG.Kind == terminal.ColorDefault {
			invFG = defaultBG
		}
		invBG := fg
		fg, bg = invFG, invBG
	}
	if st.Attr&terminal.AttrDim != 0 {
		fg = styles.TerminalDimColor(fg)
	}
	if selected {
		bg = selBG
	}
	weight := 0
	if st.Attr&terminal.AttrBold != 0 {
		weight = 700
	}
	return richSpanStyle{
		fg:        fg,
		bg:        bg,
		weight:    weight,
		italic:    st.Attr&terminal.AttrItalic != 0,
		underline: st.Attr&terminal.AttrUnderline != 0,
		strike:    st.Attr&terminal.AttrStrikethrough != 0,
	}
}
