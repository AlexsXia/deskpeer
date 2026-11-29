package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

const appearancePreference = "appearance_mode"

const (
	appearanceSystem = 0
	appearanceLight  = 1
	appearanceDark   = 2
)

var (
	appSetThemeSource = func(s mygo.ThemeSource) { mygo.Theme.SetSource(s) }
	appSaveAppearance = func(mode int) error { return preferences.Set(appearancePreference, mode) }
)

// palette defines semantic color, elevation, and gradient tokens for DeskPeer's
// native Windows 11 Mica / WinUI 3 desktop chrome across Light, Dark, and High Contrast modes.
type palette struct {
	Dark bool
	Mica bool

	OpaqueBG       ui.Color
	WindowBG       ui.Color
	SidebarBG      ui.Color
	TopBarBG       ui.Color
	CardBG         ui.Color
	InputBG        ui.Color
	TrackBG        ui.Color
	Surface        ui.Color
	SurfaceSubtle  ui.Color
	SurfaceHover   ui.Color
	SurfacePressed ui.Color

	NavPillBG     ui.Color
	NavPillBorder ui.Color

	OverlayBG     ui.Color
	OverlayBorder ui.Color
	OverlayText   ui.Color

	Border        ui.Color
	BorderStrong  ui.Color
	ControlBorder ui.Color

	Text      ui.Color
	TextMuted ui.Color

	Accent           ui.Color
	AccentTop        ui.Color
	AccentBottom     ui.Color
	AccentBorder     ui.Color
	AccentGlow       ui.Color
	AccentText       ui.Color
	AccentHover      ui.Color
	AccentPressed    ui.Color
	AccentOnSurface  ui.Color
	AccentSoft       ui.Color
	AccentSoftBorder ui.Color

	BrandTop    ui.Color
	BrandBottom ui.Color
	BrandBorder ui.Color
	BrandGlow   ui.Color
	BrandText   ui.Color

	Success       ui.Color
	SuccessSoft   ui.Color
	SuccessBorder ui.Color
	Danger        ui.Color
	DangerSoft    ui.Color
	DangerBorder  ui.Color

	NeutralBadgeBG     ui.Color
	NeutralBadgeBorder ui.Color
	CardShadow         ui.Color
	ButtonShadow       ui.Color
	InsetBevel         ui.Color

	StageBG ui.Color
}

var (
	deskpeerLogoSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 13H4.5A2 2 0 0 1 2.5 11V5A2 2 0 0 1 4.5 3H12.5A2 2 0 0 1 14.5 5V9"/><rect x="9.5" y="11" width="12" height="10" rx="2"/><line x1="8.5" y1="8" x2="15.5" y2="16"/><circle cx="8.5" cy="8" r="1.5" fill="currentColor"/><circle cx="15.5" cy="16" r="1.5" fill="currentColor"/></svg>`))
	monitorSVG      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="3.5" width="19" height="13" rx="2"/><path d="M8.5 20.5h7"/><path d="M12 16.5v4"/></svg>`))
	laptopSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4.5" width="16" height="11" rx="1.8"/><path d="M2 18.5h20"/></svg>`))
	shieldSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l7 3v5.5c0 4.6-3 7.9-7 9.5-4-1.6-7-4.9-7-9.5V6l7-3z"/><path d="M9.5 12.2l1.8 1.8 3.6-3.8"/></svg>`))
	keySVG          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="7.5" cy="14.5" r="4"/><path d="M10.5 11.5L19.5 3.5"/><path d="M16 6.5l2.5 2.5"/><path d="M18.5 4l2.5 2.5"/></svg>`))
	linkSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.07 0l2.83-2.83a5 5 0 0 0-7.07-7.07L11.2 4.7"/><path d="M14 11a5 5 0 0 0-7.07 0L4.1 13.83a5 5 0 0 0 7.07 7.07L12.8 19.3"/></svg>`))
	alertSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 8v4.5"/><path d="M12 16h.01"/></svg>`))
	infoSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 16v-4.5"/><circle cx="12" cy="8.2" r="0.8" fill="currentColor" stroke="none"/></svg>`))
	chevronRightSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 6.5L15 12l-5.5 5.5"/></svg>`))
	settingsSVG     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.08a1.65 1.65 0 0 0 .92-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.08a1.65 1.65 0 0 0 1.51.92H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`))
	refreshSVG      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 0 0-14.6-4.5L4 8"/><path d="M4 4v4h4"/><path d="M4 13a8 8 0 0 0 14.6 4.5L20 16"/><path d="M20 20v-4h-4"/></svg>`))
	logOutSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="M16 17l5-5-5-5"/><path d="M21 12H9"/></svg>`))
	mailSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/></svg>`))
	lockSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>`))
	eyeSVG          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12z"/><circle cx="12" cy="12" r="3"/></svg>`))
	eyeOffSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M17.9 17.9A10.9 10.9 0 0 1 12 18.5C5.5 18.5 2 12 2 12a18.5 18.5 0 0 1 5.1-5.9"/><path d="M9.9 5.3A10.5 10.5 0 0 1 12 5.5c6.5 0 10 6.5 10 6.5a18.4 18.4 0 0 1-2.5 3.6"/><path d="M14.1 14.1a3 3 0 0 1-4.2-4.2"/><path d="M3 3l18 18"/></svg>`))
	arrowRightSVG   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M13 6l6 6-6 6"/></svg>`))
	playSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 5l12 7-12 7V5z"/></svg>`))
	searchSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.8-3.8"/></svg>`))
	serverSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="6.5" rx="1.5"/><rect x="3" y="13.5" width="18" height="6.5" rx="1.5"/><circle cx="7" cy="7.25" r="0.8" fill="currentColor"/><circle cx="7" cy="16.75" r="0.8" fill="currentColor"/></svg>`))
	plusSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>`))
	closeSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6L6 18"/><path d="M6 6l12 12"/></svg>`))
	copySVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>`))
	checkSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M5 13l4 4L19 7"/></svg>`))
)

func lightPalette(highContrast, mica bool) palette {
	p := palette{
		Dark:               false,
		Mica:               mica,
		OpaqueBG:           ui.Hex("#F3F3F3"),
		WindowBG:           ui.Hex("#F3F3F3"),
		SidebarBG:          ui.Hex("#EAEBEF"),
		TopBarBG:           ui.Hex("#F3F3F3"),
		CardBG:             ui.Hex("#FFFFFF"),
		InputBG:            ui.Hex("#FFFFFF"),
		TrackBG:            ui.Hex("#E8E8EC"),
		Surface:            ui.Hex("#FFFFFF"),
		SurfaceSubtle:      ui.Hex("#F7F7F8"),
		SurfaceHover:       ui.Hex("#EBECEE"),
		SurfacePressed:     ui.Hex("#E2E4E8"),
		NavPillBG:          ui.Hex("#FFFFFF"),
		NavPillBorder:      ui.Hex("#D4D4DA"),
		OverlayBG:          ui.RGBA(0, 0, 0, 0.45),
		OverlayBorder:      ui.RGBA(255, 255, 255, 0.20),
		OverlayText:        ui.Hex("#F8FAFC"),
		Border:             ui.Hex("#E4E4E7"),
		BorderStrong:       ui.Hex("#D1D1D6"),
		ControlBorder:      ui.Hex("#787882"), // >= 3.8:1 contrast on #FFFFFF
		Text:               ui.Hex("#1A1A1D"),
		TextMuted:          ui.Hex("#585862"), // >= 6.0:1 on #F3F3F3 and #FFFFFF
		Accent:             ui.Hex("#0067C0"), // >= 5.8:1 with white text
		AccentTop:          ui.Hex("#0E76D0"), // >= 4.7:1 with white text
		AccentBottom:       ui.Hex("#005FB8"), // >= 6.3:1 with white text
		AccentBorder:       ui.Hex("#00549E"),
		AccentGlow:         ui.RGBA(0, 103, 192, 0.18),
		AccentText:         ui.Hex("#FFFFFF"),
		AccentHover:        ui.Hex("#005A9E"),
		AccentPressed:      ui.Hex("#004C87"),
		AccentOnSurface:    ui.Hex("#005FB8"), // >= 5.6:1 on #F3F3F3
		AccentSoft:         ui.Hex("#EBF4FC"),
		AccentSoftBorder:   ui.Hex("#B8D9F8"),
		BrandTop:           ui.Hex("#2563EB"),
		BrandBottom:        ui.Hex("#1D4ED8"),
		BrandBorder:        ui.Hex("#1E40AF"),
		BrandGlow:          ui.RGBA(29, 78, 216, 0.22),
		BrandText:          ui.Hex("#FFFFFF"),
		Success:            ui.Hex("#0F7B0F"),
		SuccessSoft:        ui.Hex("#ECFDF3"),
		SuccessBorder:      ui.Hex("#B7EBC9"),
		Danger:             ui.Hex("#C42B1C"),
		DangerSoft:         ui.Hex("#FEF2F2"),
		DangerBorder:       ui.Hex("#F5C2C2"),
		NeutralBadgeBG:     ui.Hex("#F1F2F4"),
		NeutralBadgeBorder: ui.Hex("#DCDCE2"),
		CardShadow:         ui.RGBA(0, 0, 0, 0.05),
		ButtonShadow:       ui.RGBA(0, 0, 0, 0.06),
		InsetBevel:         ui.RGBA(255, 255, 255, 0.24),
		StageBG:            ui.Hex("#0B0D10"),
	}
	if mica {
		p.WindowBG = ui.Transparent
		p.TopBarBG = ui.Transparent
		p.CardBG = ui.RGBA(255, 255, 255, 0.78)
		p.SurfaceSubtle = ui.RGBA(255, 255, 255, 0.55)
		p.InputBG = ui.RGBA(255, 255, 255, 0.90)
		p.Border = ui.RGBA(0, 0, 0, 0.07)
		p.NavPillBG = ui.RGBA(255, 255, 255, 0.72)
		p.NavPillBorder = ui.RGBA(0, 0, 0, 0.09)
	}
	if highContrast {
		p.Border = ui.Hex("#6B7280")
		p.BorderStrong = ui.Hex("#52525B")
		p.ControlBorder = ui.Hex("#3F3F46")
		p.TextMuted = ui.Hex("#3F3F46")
		p.Accent = ui.Hex("#004A8F")
		p.AccentTop = ui.Hex("#0054A3")
		p.AccentBottom = ui.Hex("#004280")
		p.AccentBorder = ui.Hex("#003366")
		p.AccentOnSurface = ui.Hex("#004A8F")
	}
	return p
}

func darkPalette(highContrast, mica bool) palette {
	p := palette{
		Dark:               true,
		Mica:               mica,
		OpaqueBG:           ui.Hex("#202020"),
		WindowBG:           ui.Hex("#202020"),
		SidebarBG:          ui.Hex("#242427"),
		TopBarBG:           ui.Hex("#202020"),
		CardBG:             ui.Hex("#2B2B2E"),
		InputBG:            ui.Hex("#232326"),
		TrackBG:            ui.Hex("#242428"),
		Surface:            ui.Hex("#303034"),
		SurfaceSubtle:      ui.Hex("#252528"),
		SurfaceHover:       ui.Hex("#3A3A40"),
		SurfacePressed:     ui.Hex("#44444C"),
		NavPillBG:          ui.Hex("#2F2F33"),
		NavPillBorder:      ui.Hex("#45454C"),
		OverlayBG:          ui.RGBA(0, 0, 0, 0.45),
		OverlayBorder:      ui.RGBA(255, 255, 255, 0.20),
		OverlayText:        ui.Hex("#F8FAFC"),
		Border:             ui.Hex("#36363B"),
		BorderStrong:       ui.Hex("#4A4A52"),
		ControlBorder:      ui.Hex("#82828C"), // >= 3.6:1 contrast on #2B2B2E and #232326
		Text:               ui.Hex("#F3F3F5"),
		TextMuted:          ui.Hex("#AEAEB6"), // >= 6.7:1 on #202020, >= 5.6:1 on #2B2B2E
		Accent:             ui.Hex("#60CDFF"), // >= 10.1:1 with #0B1926
		AccentTop:          ui.Hex("#73D4FF"), // >= 10.9:1 with #0B1926
		AccentBottom:       ui.Hex("#4CC2FF"), // >= 9.0:1 with #0B1926
		AccentBorder:       ui.Hex("#7AD6FF"),
		AccentGlow:         ui.RGBA(96, 205, 255, 0.24),
		AccentText:         ui.Hex("#0B1926"),
		AccentHover:        ui.Hex("#7AD6FF"),
		AccentPressed:      ui.Hex("#47B8F0"),
		AccentOnSurface:    ui.Hex("#60CDFF"), // >= 9.3:1 on #202020
		AccentSoft:         ui.Hex("#1A3142"),
		AccentSoftBorder:   ui.Hex("#2A506B"),
		BrandTop:           ui.Hex("#2563EB"),
		BrandBottom:        ui.Hex("#1D4ED8"),
		BrandBorder:        ui.Hex("#3B82F6"),
		BrandGlow:          ui.RGBA(37, 99, 235, 0.28),
		BrandText:          ui.Hex("#FFFFFF"),
		Success:            ui.Hex("#6CCB5F"),
		SuccessSoft:        ui.Hex("#1A2E1B"),
		SuccessBorder:      ui.Hex("#2E5431"),
		Danger:             ui.Hex("#FF99A4"),
		DangerSoft:         ui.Hex("#361C1F"),
		DangerBorder:       ui.Hex("#6E2F36"),
		NeutralBadgeBG:     ui.Hex("#323236"),
		NeutralBadgeBorder: ui.Hex("#46464D"),
		CardShadow:         ui.RGBA(0, 0, 0, 0.28),
		ButtonShadow:       ui.RGBA(0, 0, 0, 0.22),
		InsetBevel:         ui.RGBA(255, 255, 255, 0.22),
		StageBG:            ui.Hex("#090B0E"),
	}
	if mica {
		p.WindowBG = ui.Transparent
		p.TopBarBG = ui.Transparent
		p.CardBG = ui.RGBA(255, 255, 255, 0.06)
		p.SurfaceSubtle = ui.RGBA(255, 255, 255, 0.04)
		p.InputBG = ui.RGBA(255, 255, 255, 0.055)
		p.Border = ui.RGBA(255, 255, 255, 0.10)
		p.NavPillBG = ui.RGBA(255, 255, 255, 0.08)
		p.NavPillBorder = ui.RGBA(255, 255, 255, 0.12)
	}
	if highContrast {
		p.Border = ui.Hex("#8B95A6")
		p.BorderStrong = ui.Hex("#D4D4DC")
		p.ControlBorder = ui.Hex("#D4D4DC")
		p.TextMuted = ui.Hex("#D4D4DC")
		p.Accent = ui.Hex("#8CE0FF")
		p.AccentTop = ui.Hex("#9EE5FF")
		p.AccentBottom = ui.Hex("#70D6FF")
		p.AccentBorder = ui.Hex("#BCEEFF")
		p.AccentHover = ui.Hex("#A8E8FF")
		p.AccentPressed = ui.Hex("#5AC8FA")
		p.AccentText = ui.Hex("#07131E")
		p.AccentOnSurface = ui.Hex("#8CE0FF")
	}
	return p
}

func themeSourceForAppearance(mode int) mygo.ThemeSource {
	switch mode {
	case appearanceLight:
		return mygo.ThemeLight
	case appearanceDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func (a *app) loadAppearancePreference() {
	a.appearance = appearanceSystem
	var saved int
	if preferences.Get(appearancePreference, &saved) && saved >= appearanceSystem && saved <= appearanceDark {
		a.appearance = saved
	}
	appSetThemeSource(themeSourceForAppearance(a.appearance))
}

func (a *app) setAppearance(mode int) {
	if mode < appearanceSystem || mode > appearanceDark {
		mode = appearanceSystem
	}
	a.appearance = mode
	appSetThemeSource(themeSourceForAppearance(a.appearance))
	if err := appSaveAppearance(a.appearance); err != nil {
		log.Printf("save appearance: %v", err)
	}
}

func (a *app) resolvePalette(c *ui.Context, mica bool) palette {
	dark := false
	if base := c.Theme(); base != nil {
		dark = base.Dark
	}
	switch a.appearance {
	case appearanceLight:
		dark = false
	case appearanceDark:
		dark = true
	}
	hc := c.Preferences().HighContrast
	if dark {
		return darkPalette(hc, mica)
	}
	return lightPalette(hc, mica)
}

func (p palette) uiTheme(prefs ui.Preferences) *ui.Theme {
	var t *ui.Theme
	if p.Dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	// Apply system accessibility/typography preferences while blocking OS accent
	// color from overriding DeskPeer's Fluent Blue / Sky Blue primary controls.
	t.FontSize = 13
	prefs.Accent = ui.Color{}
	t = t.WithPreferences(prefs)
	t = t.WithAccent(p.Accent)
	t.Background = p.OpaqueBG
	t.Surface = p.Surface
	t.SurfaceHover = p.SurfaceHover
	t.SurfacePressed = p.SurfacePressed
	t.Border = p.Border
	t.Text = p.Text
	t.TextMuted = p.TextMuted
	t.Accent = p.Accent
	t.AccentHover = p.AccentHover
	t.AccentPressed = p.AccentPressed
	t.AccentText = p.AccentText
	t.InactiveAccent = p.Accent
	t.Danger = p.Danger
	t.Success = p.Success
	t.Focus = p.AccentOnSurface
	t.Radius = 8
	t.Spacing = 4
	return t
}
