package styles

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func srgbChannelLuminance(v uint8) float64 {
	c := float64(v) / 255.0
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relativeLuminance(c ui.Color) float64 {
	s := c.SRGB()
	return 0.2126*srgbChannelLuminance(s.R) +
		0.7152*srgbChannelLuminance(s.G) +
		0.0722*srgbChannelLuminance(s.B)
}

func contrastRatio(a, b ui.Color) float64 {
	la := relativeLuminance(a)
	lb := relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestN4PaletteWCAGContrast(t *testing.T) {
	modes := []struct {
		name string
		dark bool
		hc   bool
	}{
		{"light", false, false},
		{"dark", true, false},
		{"light-hc", false, true},
		{"dark-hc", true, true},
	}

	for _, m := range modes {
		tok := Resolve(m.dark, m.hc)
		bgMid := tok.SurfaceRaisedCard.From.Mix(tok.SurfaceRaisedCard.To, 0.5)
		grooveMid := tok.SurfaceGrooveRecessed.From.Mix(tok.SurfaceGrooveRecessed.To, 0.5)
		primaryMid := tok.SurfacePrimaryObsidian.From.Mix(tok.SurfacePrimaryObsidian.To, 0.5)

		checks := []struct {
			label string
			fg    ui.Color
			bg    ui.Color
			min   float64
		}{
			{"textPrimary on canvas", tok.ColorTextPrimary, tok.ColorCanvasBG, 4.5},
			{"textPrimary on raisedCard", tok.ColorTextPrimary, bgMid, 4.5},
			{"textSecondary on raisedCard", tok.ColorTextSecondary, bgMid, 4.5},
			{"textMuted on raisedCard", tok.ColorTextMuted, bgMid, 4.2},
			{"textPrimary on groove", tok.ColorTextPrimary, grooveMid, 4.5},
			{"textOnPrimary on obsidian", tok.ColorTextOnPrimary, primaryMid, 7.0},
			{"stageText on stageSurface", tok.ColorStageText, tok.ColorStageSurface, 7.0},
			{"stageMuted on stageSurface", tok.ColorStageMuted, tok.ColorStageSurface, 4.5},
			{"success on raisedCard", tok.ColorSuccess, bgMid, 4.2},
			{"danger on raisedCard", tok.ColorDanger, bgMid, 3.8},
		}

		for _, ch := range checks {
			got := contrastRatio(ch.fg, ch.bg)
			if got < ch.min {
				t.Errorf("[%s] %s contrast = %.2f, want >= %.2f", m.name, ch.label, got, ch.min)
			}
		}
	}
}

func isWholeFloat(v float32) bool {
	return float32(int(v)) == v
}

func TestN4TokensObeyVisualQualityRules(t *testing.T) {
	sizes := []struct {
		name string
		val  float32
	}{
		{"TextXS", TextXS},
		{"TextSM", TextSM},
		{"TextBase", TextBase},
		{"TextMD", TextMD},
		{"TextLG", TextLG},
		{"TextXL", TextXL},
		{"TextCode", TextCode},
	}
	for _, s := range sizes {
		if !isWholeFloat(s.val) {
			t.Errorf("%s = %v must be an integer pixel size (L-026)", s.name, s.val)
		}
		if s.val < 12 {
			t.Errorf("%s = %v must be >= 12px (L-026)", s.name, s.val)
		}
	}

	if FontSans != "" {
		t.Errorf("FontSans = %q, want empty system fallback matching Theme.Font (L-026)", FontSans)
	}

	for _, dark := range []bool{false, true} {
		tok := Resolve(dark, false)
		chamfers := []ChamferToken{
			tok.ChamferWindowRim, tok.ChamferHeroCard, tok.ChamferRaisedCard,
			tok.ChamferHoverCard, tok.ChamferGrooveCut, tok.ChamferFocusRing,
			tok.ChamferKeycap, tok.ChamferActiveThumb, tok.ChamferDarkMetallic, tok.ChamferStageRim,
		}
		for i, ch := range chamfers {
			if !isWholeFloat(ch.Width) {
				t.Errorf("dark=%v chamfer[%d] width=%v must be integer (L-026)", dark, i, ch.Width)
			}
		}
		if tok.ChamferFocusRing.Width < 2 {
			t.Errorf("dark=%v ChamferFocusRing width=%v, want >= 2px (L-026)", dark, tok.ChamferFocusRing.Width)
		}
		for name, layers := range map[string][]ShadowToken{
			"hero":   tok.ShadowHeroElevation,
			"card":   tok.ShadowCardElevation,
			"groove": tok.ShadowGrooveInset,
			"thumb":  tok.ShadowThumbElevation,
		} {
			for i, sh := range layers {
				if !isWholeFloat(sh.X) || !isWholeFloat(sh.Y) || !isWholeFloat(sh.Blur) || !isWholeFloat(sh.Spread) {
					t.Errorf("dark=%v shadow %s[%d] (%v,%v,%v,%v) must use integer offsets and blur (L-026)",
						dark, name, i, sh.X, sh.Y, sh.Blur, sh.Spread)
				}
			}
		}
		if focusContrast := contrastRatio(tok.ColorFocusRingSolid, tok.SurfaceHeroCard.From); focusContrast < 3.0 {
			t.Errorf("dark=%v ColorFocusRingSolid contrast against HeroCard = %.2f, want >= 3.0 (L-026)", dark, focusContrast)
		}
		if sep := contrastRatio(tok.ColorCanvasBG, tok.SurfaceHeroCard.From); sep < 1.08 {
			t.Errorf("dark=%v CanvasBG vs HeroCard luminance separation = %.2f, want >= 1.08 (L-026)", dark, sep)
		}
	}
}
