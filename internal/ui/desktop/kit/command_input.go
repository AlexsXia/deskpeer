package kit

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// CommandTextAreaOpts configures an auto-growing multi-line command composer.
type CommandTextAreaOpts struct {
	Label       string
	Placeholder string
	Font        string
	MinLines    int
	MaxLines    int
	MinHeight   float32
	Disabled    bool
	OnChange    func(string)
	OnSubmit    func(string)
}

// CommandTextArea renders an N4 recessed ceramic command input that preserves
// multi-line pastes (growing up to MaxLines), inserts newlines on Shift+Enter
// or Alt+Enter, and submits on Enter (or Ctrl/Cmd+Enter).
func CommandTextArea(c *ui.Context, tok styles.Tokens, value string, opts CommandTextAreaOpts) ui.Element {
	minLines := opts.MinLines
	if minLines <= 0 {
		minLines = 1
	}
	maxLines := opts.MaxLines
	if maxLines < minLines {
		maxLines = 6
	}
	minH := opts.MinHeight
	if minH <= 0 {
		minH = 36
	}
	buf := value
	box := ui.Box(c).
		WidthPercent(100).
		MinHeight(minH).
		Padding(7, 10).
		Radius(styles.RadiusSM)
	focused := box.FocusWithin()
	motion.ApplySurfaceTransition(box, false)
	styles.ApplySurface(box, tok, styles.SurfaceGroove, false, focused).Children(func() {
		ta := ui.TextAreaBase(c, &buf).
			Lines(minLines, maxLines).
			WidthPercent(100).
			FocusRing(false).
			FontSize(styles.TextSM).
			TextColor(tok.ColorTextPrimary).
			PlaceholderColor(tok.ColorTextMuted).
			Disabled(opts.Disabled).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter {
					return false
				}
				if k.Mods != 0 && k.Mods != ui.Ctrl && k.Mods != ui.Super {
					return false
				}
				if opts.Disabled {
					return true
				}
				if opts.OnSubmit != nil {
					opts.OnSubmit(k.Text())
				}
				k.SetText("")
				return true
			})
		if opts.Font != "" {
			ta.Font(opts.Font)
		}
		if opts.Label != "" {
			ta.Label(opts.Label)
		} else if opts.Placeholder != "" {
			ta.Label(opts.Placeholder)
		}
		if opts.Placeholder != "" {
			ta.Placeholder(opts.Placeholder)
		}
		if ta.Changed() && opts.OnChange != nil {
			opts.OnChange(buf)
		}
	})
	return box
}
