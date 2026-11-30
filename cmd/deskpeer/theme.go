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

// palette defines semantic warm-paper color tokens for DeskPeer's native desktop UI.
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

	NavPillBG         ui.Color
	NavPillBorder     ui.Color
	FlatNavActiveBG   ui.Color
	FlatNavHoverBG    ui.Color
	FlatTrackBG       ui.Color
	FlatThumbBG       ui.Color
	FlatButtonBG      ui.Color
	FlatButtonHoverBG ui.Color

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

	BrandTop     ui.Color
	BrandBottom  ui.Color
	BrandBorder  ui.Color
	BrandGlow    ui.Color
	BrandSurface ui.Color
	BrandIcon    ui.Color
	BrandText    ui.Color

	Success       ui.Color
	SuccessSoft   ui.Color
	SuccessBorder ui.Color
	Warning       ui.Color
	WarningSoft   ui.Color
	WarningHover  ui.Color
	WarningBorder ui.Color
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
	monitorSVG      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3.5" width="18" height="12.5" rx="2"/><path d="M8.5 20.5h7"/><path d="M12 16v4.5"/></svg>`))
	laptopSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4.5" width="16" height="11.5" rx="2"/><path d="M2.5 19.5h19"/></svg>`))
	shieldSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l7.5 3v5.5c0 4.6-3.2 7.9-7.5 9.5-4.3-1.6-7.5-4.9-7.5-9.5V6L12 3z"/><path d="M9.5 12.2l1.8 1.8 3.5-3.6"/></svg>`))
	keySVG          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="7.8" cy="14.8" r="3.8"/><path d="M10.6 12L19.5 4"/><path d="M16 7l2.5 2.5"/><path d="M18.5 4.8l2.2 2.2"/></svg>`))
	linkSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13.5a4.2 4.2 0 0 0 6 0l2.8-2.8a4.2 4.2 0 0 0-6-6l-1.5 1.5"/><path d="M14 10.5a4.2 4.2 0 0 0-6 0l-2.8 2.8a4.2 4.2 0 0 0 6 6l1.5-1.5"/></svg>`))
	alertSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 8.2v4.3"/><circle cx="12" cy="15.8" r="0.8" fill="currentColor" stroke="none"/></svg>`))
	infoSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 15.8v-4.3"/><circle cx="12" cy="8.2" r="0.8" fill="currentColor" stroke="none"/></svg>`))
	chevronRightSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 6.5L15 12l-5.5 5.5"/></svg>`))
	settingsSVG     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="2.6"/><path d="M9.99 6.77L10.16 4.01h3.68l0.17 2.76A5.6 5.6 0 0 1 15.52 7.65L18.00 6.41l1.84 3.19-2.31 1.52A5.6 5.6 0 0 1 17.53 12.88L19.84 14.40l-1.84 3.19-2.48-1.24A5.6 5.6 0 0 1 14.01 17.23L13.84 19.99h-3.68l-0.17-2.76A5.6 5.6 0 0 1 8.48 16.35L6.00 17.59l-1.84-3.19 2.31-1.52A5.6 5.6 0 0 1 6.47 11.12L4.16 9.60l1.84-3.19 2.48 1.24A5.6 5.6 0 0 1 9.99 6.77Z"/></svg>`))
	refreshSVG      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 0 0-14.4-4.6L4 8.5"/><path d="M4 4.5v4h4"/><path d="M4 13a8 8 0 0 0 14.4 4.6L20 15.5"/><path d="M20 19.5v-4h-4"/></svg>`))
	logOutSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 20.5H5.5a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2h4"/><path d="M16 16.5l4.5-4.5L16 7.5"/><path d="M20.5 12H9.5"/></svg>`))
	mailSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="5" width="17" height="14" rx="2"/><path d="M3.5 7.5L12 13l8.5-5.5"/></svg>`))
	lockSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="4.5" y="11" width="15" height="9.5" rx="2"/><path d="M8 11V7.5a4 4 0 0 1 8 0V11"/></svg>`))
	eyeSVG          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 12s3.5-6 9.5-6 9.5 6 9.5 6-3.5 6-9.5 6-9.5-6-9.5-6z"/><circle cx="12" cy="12" r="3"/></svg>`))
	eyeOffSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 17.5A10.4 10.4 0 0 1 12 18c-6 0-9.5-6-9.5-6a17.5 17.5 0 0 1 5-5.5"/><path d="M10 5.7A10.2 10.2 0 0 1 12 6c6 0 9.5 6 9.5 6a17.6 17.6 0 0 1-2.4 3.4"/><path d="M14.1 14.1a3 3 0 0 1-4.2-4.2"/><path d="M3.5 3.5l17 17"/></svg>`))
	arrowRightSVG   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 12h15"/><path d="M13 6l6.5 6-6.5 6"/></svg>`))
	playSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M6.5 4.8l12.5 7.2-12.5 7.2V4.8z"/></svg>`))
	searchSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="10.8" cy="10.8" r="6.8"/><path d="M19.8 19.8l-3.9-3.9"/></svg>`))
	sortSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M8 4v16"/><path d="m4.5 7.5 3.5-3.5 3.5 3.5"/><path d="M16 20V4"/><path d="m12.5 16.5 3.5 3.5 3.5-3.5"/></svg>`))
	serverSVG       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="4" width="17" height="6.5" rx="1.5"/><rect x="3.5" y="13.5" width="17" height="6.5" rx="1.5"/><circle cx="7.5" cy="7.25" r="0.8" fill="currentColor"/><circle cx="7.5" cy="16.75" r="0.8" fill="currentColor"/></svg>`))
	plusSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>`))
	closeSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 6.5l-11 11"/><path d="M6.5 6.5l11 11"/></svg>`))
	copySVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11.5" height="11.5" rx="2"/><path d="M5 15H4.5a2 2 0 0 1-2-2V4.5a2 2 0 0 1 2-2H13a2 2 0 0 1 2 2V5"/></svg>`))
	checkSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19.5 7"/></svg>`))
	clockSVG        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/></svg>`))
	moreSVG         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.5"/><circle cx="12" cy="12" r="1.5"/><circle cx="19" cy="12" r="1.5"/></svg>`))
)

func lightPalette(highContrast, mica bool) palette {
	p := palette{
		Dark:               false,
		Mica:               mica,
		OpaqueBG:           ui.Hex("#F3F0E9"),
		WindowBG:           ui.Hex("#F3F0E9"),
		SidebarBG:          ui.Hex("#F8F4ED"),
		TopBarBG:           ui.Hex("#FBF8F2"),
		CardBG:             ui.Hex("#FFFDF9"),
		InputBG:            ui.Hex("#FFFDF9"),
		TrackBG:            ui.Hex("#E9E3D8"),
		Surface:            ui.Hex("#FFFDF9"),
		SurfaceSubtle:      ui.Hex("#F4EFE7"),
		SurfaceHover:       ui.Hex("#EEE7DC"),
		SurfacePressed:     ui.Hex("#E3DACD"),
		NavPillBG:          ui.Hex("#FFFDF9"),
		NavPillBorder:      ui.Hex("#D7CDBE"),
		FlatNavActiveBG:    ui.Hex("#F0EAE0"),
		FlatNavHoverBG:     ui.Hex("#EBE4D9"),
		FlatTrackBG:        ui.Hex("#EDE6DA"),
		FlatThumbBG:        ui.Hex("#FFFDF9"),
		FlatButtonBG:       ui.Hex("#F4EEE5"),
		FlatButtonHoverBG:  ui.Hex("#EEE7DC"),
		OverlayBG:          ui.RGBA(0, 0, 0, 0.38),
		OverlayBorder:      ui.RGBA(255, 253, 249, 0.18),
		OverlayText:        ui.Hex("#F8F5ED"),
		Border:             ui.Hex("#E0D8CA"),
		BorderStrong:       ui.Hex("#C8BEAE"),
		ControlBorder:      ui.Hex("#6F665A"),
		Text:               ui.Hex("#25221E"),
		TextMuted:          ui.Hex("#625A4F"),
		Accent:             ui.Hex("#356D59"),
		AccentTop:          ui.Hex("#3C7562"),
		AccentBottom:       ui.Hex("#2F5F4D"),
		AccentBorder:       ui.Hex("#295746"),
		AccentGlow:         ui.RGBA(53, 109, 89, 0.16),
		AccentText:         ui.Hex("#FFFDF9"),
		AccentHover:        ui.Hex("#2E604F"),
		AccentPressed:      ui.Hex("#275142"),
		AccentOnSurface:    ui.Hex("#2F604E"),
		AccentSoft:         ui.Hex("#E1EBE4"),
		AccentSoftBorder:   ui.Hex("#C1D4C8"),
		BrandTop:           ui.Hex("#356D59"),
		BrandBottom:        ui.Hex("#2F5F4D"),
		BrandBorder:        ui.Hex("#295746"),
		BrandGlow:          ui.RGBA(53, 109, 89, 0.10),
		BrandSurface:       ui.Hex("#F8F4ED"),
		BrandIcon:          ui.Hex("#356D59"),
		BrandText:          ui.Hex("#FFFDF9"),
		Success:            ui.Hex("#2F6B55"),
		SuccessSoft:        ui.Hex("#E2EEE7"),
		SuccessBorder:      ui.Hex("#C4DBCF"),
		Warning:            ui.Hex("#7E5B18"),
		WarningSoft:        ui.Hex("#F3E9D4"),
		WarningHover:       ui.Hex("#EADDC2"),
		WarningBorder:      ui.Hex("#D6C08F"),
		Danger:             ui.Hex("#A64A3D"),
		DangerSoft:         ui.Hex("#F4E4DF"),
		DangerBorder:       ui.Hex("#E1BFB6"),
		NeutralBadgeBG:     ui.Hex("#F0EAE0"),
		NeutralBadgeBorder: ui.Hex("#DCD2C3"),
		CardShadow:         ui.RGBA(72, 52, 28, 0.06),
		ButtonShadow:       ui.RGBA(72, 52, 28, 0.05),
		InsetBevel:         ui.RGBA(255, 255, 255, 0.38),
		StageBG:            ui.Hex("#111513"),
	}
	if mica {
		p.WindowBG = ui.Transparent
		p.TopBarBG = ui.Transparent
		p.CardBG = ui.RGBA(255, 253, 249, 0.88)
		p.SurfaceSubtle = ui.RGBA(255, 253, 249, 0.62)
		p.InputBG = ui.RGBA(255, 253, 249, 0.94)
		p.Border = ui.RGBA(80, 62, 40, 0.12)
		p.NavPillBG = ui.RGBA(255, 253, 249, 0.82)
		p.NavPillBorder = ui.RGBA(80, 62, 40, 0.14)
		p.FlatNavActiveBG = ui.RGBA(80, 62, 40, 0.075)
		p.FlatNavHoverBG = ui.RGBA(80, 62, 40, 0.05)
		p.FlatTrackBG = ui.RGBA(80, 62, 40, 0.055)
		p.FlatThumbBG = ui.Hex("#FFFDF9")
		p.FlatButtonBG = ui.RGBA(80, 62, 40, 0.06)
		p.FlatButtonHoverBG = ui.RGBA(80, 62, 40, 0.10)
		p.WarningSoft = ui.RGBA(126, 91, 24, 0.14)
		p.WarningHover = ui.RGBA(126, 91, 24, 0.22)
	}
	if highContrast {
		p.Border = ui.Hex("#756C60")
		p.BorderStrong = ui.Hex("#5E564B")
		p.ControlBorder = ui.Hex("#4D463D")
		p.TextMuted = ui.Hex("#4D463D")
		p.Accent = ui.Hex("#2B5A47")
		p.AccentTop = ui.Hex("#2F604E")
		p.AccentBottom = ui.Hex("#254F3F")
		p.AccentBorder = ui.Hex("#1F4436")
		p.AccentOnSurface = ui.Hex("#2B5A47")
	}
	return p
}

func darkPalette(highContrast, mica bool) palette {
	p := palette{
		Dark:               true,
		Mica:               mica,
		OpaqueBG:           ui.Hex("#1E1C19"),
		WindowBG:           ui.Hex("#1E1C19"),
		SidebarBG:          ui.Hex("#23211E"),
		TopBarBG:           ui.Hex("#211F1C"),
		CardBG:             ui.Hex("#292622"),
		InputBG:            ui.Hex("#25221F"),
		TrackBG:            ui.Hex("#26231F"),
		Surface:            ui.Hex("#2A2723"),
		SurfaceSubtle:      ui.Hex("#24221F"),
		SurfaceHover:       ui.Hex("#35312C"),
		SurfacePressed:     ui.Hex("#3E3932"),
		NavPillBG:          ui.Hex("#2C2925"),
		NavPillBorder:      ui.Hex("#443F38"),
		FlatNavActiveBG:    ui.Hex("#302C27"),
		FlatNavHoverBG:     ui.Hex("#292622"),
		FlatTrackBG:        ui.Hex("#26231F"),
		FlatThumbBG:        ui.Hex("#37332D"),
		FlatButtonBG:       ui.Hex("#302D28"),
		FlatButtonHoverBG:  ui.Hex("#3A352F"),
		OverlayBG:          ui.RGBA(0, 0, 0, 0.46),
		OverlayBorder:      ui.RGBA(255, 253, 249, 0.18),
		OverlayText:        ui.Hex("#F8F5ED"),
		Border:             ui.Hex("#3A3630"),
		BorderStrong:       ui.Hex("#4F4941"),
		ControlBorder:      ui.Hex("#938A7D"),
		Text:               ui.Hex("#F2EEE7"),
		TextMuted:          ui.Hex("#B8B0A5"),
		Accent:             ui.Hex("#A8C8B8"),
		AccentTop:          ui.Hex("#B4D2C3"),
		AccentBottom:       ui.Hex("#95BCA9"),
		AccentBorder:       ui.Hex("#C2DACC"),
		AccentGlow:         ui.RGBA(168, 200, 184, 0.20),
		AccentText:         ui.Hex("#16221D"),
		AccentHover:        ui.Hex("#B8D6C7"),
		AccentPressed:      ui.Hex("#8FB6A3"),
		AccentOnSurface:    ui.Hex("#B4D5C4"),
		AccentSoft:         ui.Hex("#27362F"),
		AccentSoftBorder:   ui.Hex("#3E574B"),
		BrandTop:           ui.Hex("#3E6D59"),
		BrandBottom:        ui.Hex("#345C4B"),
		BrandBorder:        ui.Hex("#6F9A86"),
		BrandGlow:          ui.RGBA(62, 109, 89, 0.18),
		BrandSurface:       ui.Hex("#23302A"),
		BrandIcon:          ui.Hex("#B4D5C4"),
		BrandText:          ui.Hex("#FFFDF9"),
		Success:            ui.Hex("#8FD0B2"),
		SuccessSoft:        ui.Hex("#20372D"),
		SuccessBorder:      ui.Hex("#365846"),
		Warning:            ui.Hex("#E5BE79"),
		WarningSoft:        ui.Hex("#382D1B"),
		WarningHover:       ui.Hex("#463823"),
		WarningBorder:      ui.Hex("#72552A"),
		Danger:             ui.Hex("#F0A79D"),
		DangerSoft:         ui.Hex("#392422"),
		DangerBorder:       ui.Hex("#6C3C37"),
		NeutralBadgeBG:     ui.Hex("#302D28"),
		NeutralBadgeBorder: ui.Hex("#46413A"),
		CardShadow:         ui.RGBA(0, 0, 0, 0.25),
		ButtonShadow:       ui.RGBA(0, 0, 0, 0.20),
		InsetBevel:         ui.RGBA(255, 253, 249, 0.08),
		StageBG:            ui.Hex("#0D1110"),
	}
	if mica {
		p.WindowBG = ui.Transparent
		p.TopBarBG = ui.Transparent
		p.CardBG = ui.RGBA(255, 253, 249, 0.07)
		p.SurfaceSubtle = ui.RGBA(255, 253, 249, 0.045)
		p.InputBG = ui.RGBA(255, 253, 249, 0.06)
		p.Border = ui.RGBA(255, 253, 249, 0.11)
		p.NavPillBG = ui.RGBA(255, 253, 249, 0.09)
		p.NavPillBorder = ui.RGBA(255, 253, 249, 0.13)
		p.FlatNavActiveBG = ui.RGBA(255, 253, 249, 0.12)
		p.FlatNavHoverBG = ui.RGBA(255, 253, 249, 0.075)
		p.FlatTrackBG = ui.RGBA(255, 253, 249, 0.06)
		p.FlatThumbBG = ui.RGBA(255, 253, 249, 0.15)
		p.FlatButtonBG = ui.RGBA(255, 253, 249, 0.09)
		p.FlatButtonHoverBG = ui.RGBA(255, 253, 249, 0.14)
		p.WarningSoft = ui.RGBA(229, 190, 121, 0.16)
		p.WarningHover = ui.RGBA(229, 190, 121, 0.24)
	}
	if highContrast {
		p.Border = ui.Hex("#8B8377")
		p.BorderStrong = ui.Hex("#C9C1B5")
		p.ControlBorder = ui.Hex("#C9C1B5")
		p.TextMuted = ui.Hex("#D7D0C5")
		p.Accent = ui.Hex("#B8D8C8")
		p.AccentTop = ui.Hex("#C4E0D2")
		p.AccentBottom = ui.Hex("#A9CEBC")
		p.AccentBorder = ui.Hex("#D8EADF")
		p.AccentHover = ui.Hex("#C9E1D4")
		p.AccentPressed = ui.Hex("#9CC4B1")
		p.AccentText = ui.Hex("#101A16")
		p.AccentOnSurface = ui.Hex("#C1DDCF")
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
	// Apply system accessibility preferences while keeping DeskPeer's paper-and-moss palette.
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
