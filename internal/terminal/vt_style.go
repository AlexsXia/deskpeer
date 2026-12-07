package terminal

import (
	"strconv"
	"strings"
)

// ColorKind distinguishes default, ANSI/256-indexed, and 24-bit RGB terminal colors.
type ColorKind uint8

const (
	ColorDefault ColorKind = iota
	ColorIndexed
	ColorRGB
)

// Color represents a terminal cell foreground or background color.
type Color struct {
	Kind  ColorKind
	Index uint8
	R     uint8
	G     uint8
	B     uint8
}

// StyleAttr is a bitmask of SGR text styling flags on a terminal cell.
type StyleAttr uint8

const (
	AttrBold StyleAttr = 1 << iota
	AttrDim
	AttrItalic
	AttrUnderline
	AttrInverse
	AttrStrikethrough
)

// CellStyle holds the active SGR colors and attributes for one terminal cell.
type CellStyle struct {
	FG   Color
	BG   Color
	Attr StyleAttr
}

// StyledSpan is a contiguous run of text on a single terminal row sharing one CellStyle.
type StyledSpan struct {
	Text  string
	Style CellStyle
}

// StyledLine is one rendered terminal row split into style-uniform spans.
type StyledLine []StyledSpan

// PlainText returns the unstyled text of the line.
func (l StyledLine) PlainText() string {
	if len(l) == 0 {
		return ""
	}
	if len(l) == 1 {
		return l[0].Text
	}
	var b strings.Builder
	for _, sp := range l {
		b.WriteString(sp.Text)
	}
	return b.String()
}

func makeBlankStyleGrid(cols, rows int) [][]CellStyle {
	g := make([][]CellStyle, rows)
	for r := 0; r < rows; r++ {
		g[r] = make([]CellStyle, cols)
	}
	return g
}

func resizeStyleGrid(src [][]CellStyle, cols, rows int) [][]CellStyle {
	next := make([][]CellStyle, rows)
	for r := 0; r < rows; r++ {
		next[r] = make([]CellStyle, cols)
		if r < len(src) {
			copy(next[r], src[r])
		}
	}
	return next
}

func buildStyledRow(row []rune, styles []CellStyle) StyledLine {
	end := len(row)
	for end > 0 && row[end-1] == ' ' {
		var st CellStyle
		if end-1 < len(styles) {
			st = styles[end-1]
		}
		if st.BG.Kind != ColorDefault || st.Attr&AttrInverse != 0 {
			break
		}
		end--
	}
	if end == 0 {
		return nil
	}
	var spans StyledLine
	var cur strings.Builder
	var curStyle CellStyle
	hasCur := false
	flush := func() {
		if cur.Len() > 0 {
			spans = append(spans, StyledSpan{Text: cur.String(), Style: curStyle})
			cur.Reset()
		}
	}
	for i := 0; i < end; i++ {
		if row[i] == wideContinuation {
			continue
		}
		var st CellStyle
		if i < len(styles) {
			st = styles[i]
		}
		if !hasCur {
			curStyle = st
			hasCur = true
		} else if st != curStyle {
			flush()
			curStyle = st
		}
		cur.WriteRune(row[i])
	}
	flush()
	return spans
}

func cloneStyledLine(src StyledLine) StyledLine {
	if len(src) == 0 {
		return nil
	}
	out := make(StyledLine, len(src))
	copy(out, src)
	return out
}

// applySGR parses CSI ... m parameters (supporting both ';' and ':' sub-parameters
// for 16-color, 256-color, and 24-bit TrueColor as used by Starship / Oh My Posh).
func (s *Screen) applySGR(rawParams string) {
	if rawParams == "" {
		s.curStyle = CellStyle{}
		return
	}
	tokens := strings.Split(rawParams, ";")
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if strings.ContainsRune(tok, ':') {
			s.applySGRColonToken(tok)
			continue
		}
		code := 0
		if tok != "" {
			n, err := strconv.Atoi(tok)
			if err != nil || n < 0 {
				continue
			}
			code = n
		}
		switch {
		case code == 0:
			s.curStyle = CellStyle{}
		case code == 1:
			s.curStyle.Attr |= AttrBold
		case code == 2:
			s.curStyle.Attr |= AttrDim
		case code == 3:
			s.curStyle.Attr |= AttrItalic
		case code == 4:
			s.curStyle.Attr |= AttrUnderline
		case code == 7:
			s.curStyle.Attr |= AttrInverse
		case code == 9:
			s.curStyle.Attr |= AttrStrikethrough
		case code == 21 || code == 22:
			s.curStyle.Attr &^= AttrBold | AttrDim
		case code == 23:
			s.curStyle.Attr &^= AttrItalic
		case code == 24:
			s.curStyle.Attr &^= AttrUnderline
		case code == 27:
			s.curStyle.Attr &^= AttrInverse
		case code == 29:
			s.curStyle.Attr &^= AttrStrikethrough
		case code >= 30 && code <= 37:
			s.curStyle.FG = Color{Kind: ColorIndexed, Index: uint8(code - 30)}
		case code == 39:
			s.curStyle.FG = Color{}
		case code >= 40 && code <= 47:
			s.curStyle.BG = Color{Kind: ColorIndexed, Index: uint8(code - 40)}
		case code == 49:
			s.curStyle.BG = Color{}
		case code >= 90 && code <= 97:
			s.curStyle.FG = Color{Kind: ColorIndexed, Index: uint8(8 + code - 90)}
		case code >= 100 && code <= 107:
			s.curStyle.BG = Color{Kind: ColorIndexed, Index: uint8(8 + code - 100)}
		case code == 38 || code == 48:
			if i+1 >= len(tokens) {
				continue
			}
			mode, err := strconv.Atoi(tokens[i+1])
			if err != nil {
				continue
			}
			var col Color
			var ok bool
			switch mode {
			case 5:
				if i+2 < len(tokens) {
					if idx, err := strconv.Atoi(tokens[i+2]); err == nil && idx >= 0 && idx <= 255 {
						col = Color{Kind: ColorIndexed, Index: uint8(idx)}
						ok = true
					}
					i += 2
				}
			case 2:
				if i+4 < len(tokens) {
					r, e1 := strconv.Atoi(tokens[i+2])
					g, e2 := strconv.Atoi(tokens[i+3])
					b, e3 := strconv.Atoi(tokens[i+4])
					if e1 == nil && e2 == nil && e3 == nil {
						col = Color{Kind: ColorRGB, R: clampByte(r), G: clampByte(g), B: clampByte(b)}
						ok = true
					}
					i += 4
				}
			}
			if ok {
				if code == 38 {
					s.curStyle.FG = col
				} else {
					s.curStyle.BG = col
				}
			}
		}
	}
}

func (s *Screen) applySGRColonToken(tok string) {
	parts := strings.Split(tok, ":")
	if len(parts) < 2 {
		return
	}
	code, err := strconv.Atoi(parts[0])
	if err != nil {
		return
	}
	if code == 4 {
		// Styled underline sub-parameter (e.g. 4:0 off, 4:1..5 on).
		sub, sErr := strconv.Atoi(parts[1])
		if sErr == nil && sub == 0 {
			s.curStyle.Attr &^= AttrUnderline
		} else {
			s.curStyle.Attr |= AttrUnderline
		}
		return
	}
	if code != 38 && code != 48 {
		return
	}
	mode, err := strconv.Atoi(parts[1])
	if err != nil {
		return
	}
	var col Color
	var ok bool
	switch mode {
	case 5:
		if len(parts) >= 3 {
			if idx, err := strconv.Atoi(parts[2]); err == nil && idx >= 0 && idx <= 255 {
				col = Color{Kind: ColorIndexed, Index: uint8(idx)}
				ok = true
			}
		}
	case 2:
		// ISO-8613-3 allows both 38:2:R:G:B (5 parts) and 38:2:<colorspace>:R:G:B (6+ parts).
		off := 2
		if len(parts) >= 6 {
			off = 3
		}
		if len(parts) >= off+3 {
			r, e1 := strconv.Atoi(parts[off])
			g, e2 := strconv.Atoi(parts[off+1])
			b, e3 := strconv.Atoi(parts[off+2])
			if e1 == nil && e2 == nil && e3 == nil {
				col = Color{Kind: ColorRGB, R: clampByte(r), G: clampByte(g), B: clampByte(b)}
				ok = true
			}
		}
	}
	if ok {
		if code == 38 {
			s.curStyle.FG = col
		} else {
			s.curStyle.BG = col
		}
	}
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
