package session

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

const (
	androidActionNavBack          = "nav_back"
	androidActionNavHome          = "nav_home"
	androidActionNavRecents       = "nav_recents"
	androidActionNavNotifications = "nav_notifications"
	androidActionNavQuickSettings = "nav_quick_settings"
	androidActionVolumeUp         = "volume_up"
	androidActionVolumeDown       = "volume_down"
	androidActionScreenLock       = "screen_lock"
	androidActionPowerToggle      = "power_toggle"
	androidActionRotateScreen     = "rotate_screen"
)

func renderAndroidNavRail(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	if !st.Android.Active || st.Agent.Active || st.Terminal.Active || st.Files.Open {
		return
	}
	disabled := !st.Android.ControlsAllowed
	rail := ui.Column(c).Width(68).HeightPercent(100).Shrink(0).Radius(styles.RadiusLG).Padding(8, 6).Gap(6)
	styles.ApplySurface(rail, tok, styles.SurfaceRaised, false, false).Children(func() {
		ui.Scroll(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
				renderAndroidRailKey(c, tok, icons.ArrowLeft, act.Translate("Back"), act.Translate("Back"), false, disabled, reduceMotion, func() {
					act.Android.SendAction(androidActionNavBack)
				})
				renderAndroidRailKey(c, tok, icons.Smartphone, act.Translate("Home"), act.Translate("Home"), false, disabled, reduceMotion, func() {
					act.Android.SendAction(androidActionNavHome)
				})
				renderAndroidRailKey(c, tok, icons.AllWindows, act.Translate("Recents"), act.Translate("Recents"), false, disabled, reduceMotion, func() {
					act.Android.SendAction(androidActionNavRecents)
				})
				renderAndroidRailKey(c, tok, icons.ChevronDown, act.Translate("Notifs"), act.Translate("Notifications"), false, disabled, reduceMotion, func() {
					act.Android.SendAction(androidActionNavNotifications)
				})
				kit.Divider(c, tok)
				renderAndroidRailKey(c, tok, icons.Volume, act.Translate("Vol+"), act.Translate("Volume Up"), false, disabled, reduceMotion, func() {
					act.Android.SendAction(androidActionVolumeUp)
				})
				renderAndroidRailKey(c, tok, icons.VolumeOff, act.Translate("Vol-"), act.Translate("Volume Down"), false, disabled, reduceMotion, func() {
					act.Android.SendAction(androidActionVolumeDown)
				})
				lockIcon := icons.Lock
				lockLabel := act.Translate("Lock")
				lockTip := act.Translate("Lock Screen")
				lockAction := androidActionScreenLock
				if st.Android.PowerToggleAvail {
					lockIcon = icons.Power
					lockLabel = act.Translate("Power")
					lockTip = act.Translate("Power")
					lockAction = androidActionPowerToggle
				}
				renderAndroidRailKey(c, tok, lockIcon, lockLabel, lockTip, false, disabled, reduceMotion, func() {
					act.Android.SendAction(lockAction)
				})
				if st.Android.RotateAvail {
					renderAndroidRailKey(c, tok, icons.Refresh, act.Translate("Rotate"), act.Translate("Rotate Screen"), false, disabled, reduceMotion, func() {
						act.Android.SendAction(androidActionRotateScreen)
					})
				}
				if st.Android.ScreenOffSupported {
					ic := icons.Eye
					if st.Android.ScreenOffActive {
						ic = icons.EyeOff
					}
					renderAndroidRailKey(c, tok, ic, act.Translate("Screen Off"), act.Translate("Screen Off"), st.Android.ScreenOffActive, disabled, reduceMotion, func() {
						act.Android.ToggleScreenOff(!st.Android.ScreenOffActive)
					})
				}
			})
		})
	})
}

func renderAndroidRailKey(
	c *ui.Context,
	tok styles.Tokens,
	icon icons.Name,
	label, tooltip string,
	active, disabled, reduceMotion bool,
	onClick func(),
) {
	btn := ui.ButtonBase(c).
		Label(tooltip).
		Tooltip(tooltip).
		WidthPercent(100).
		Height(44).
		Radius(styles.RadiusMD).
		Padding(4, 2).
		Center().
		Disabled(disabled)
	motion.ApplyPressScale(btn, !disabled && btn.Pressed(), reduceMotion)
	motion.ApplySurfaceTransition(btn, reduceMotion)

	surf := styles.SurfaceKeycap
	fg := tok.ColorTextPrimary
	if active {
		surf = styles.SurfacePrimary
		fg = tok.ColorTextOnPrimary
	}
	if disabled {
		fg = tok.ColorTextMuted
	}
	styles.ApplySurface(btn, tok, surf, !disabled && btn.Hovered(), !disabled && btn.Pressed()).Children(func() {
		ui.Column(c).Center().Gap(2).Children(func() {
			ui.Icon(c, icons.SVG(icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
			ui.Text(c, label).FontSize(styles.TextXS).FontWeight(600).TextColor(fg).SingleLine()
		})
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
}

func renderAndroidActionsPopover(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	disabled := !st.Android.ControlsAllowed
	ui.Text(c, act.Translate("Android actions")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
	kit.KeycapButton(c, tok, act.Translate("Back"), kit.ButtonOpts{Icon: icons.ArrowLeft, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
		act.Android.SendAction(androidActionNavBack)
		act.ClosePopovers()
	})
	kit.KeycapButton(c, tok, act.Translate("Home"), kit.ButtonOpts{Icon: icons.Smartphone, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
		act.Android.SendAction(androidActionNavHome)
		act.ClosePopovers()
	})
	kit.KeycapButton(c, tok, act.Translate("Recents"), kit.ButtonOpts{Icon: icons.AllWindows, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
		act.Android.SendAction(androidActionNavRecents)
		act.ClosePopovers()
	})
	kit.KeycapButton(c, tok, act.Translate("Notifications"), kit.ButtonOpts{Icon: icons.ChevronDown, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
		act.Android.SendAction(androidActionNavNotifications)
		act.ClosePopovers()
	})
	kit.KeycapButton(c, tok, act.Translate("Quick Settings"), kit.ButtonOpts{Icon: icons.Sliders, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
		act.Android.SendAction(androidActionNavQuickSettings)
		act.ClosePopovers()
	})
	lockLabel := act.Translate("Lock Screen")
	lockIcon := icons.Lock
	lockAction := androidActionScreenLock
	if st.Android.PowerToggleAvail {
		lockLabel = act.Translate("Power")
		lockIcon = icons.Power
		lockAction = androidActionPowerToggle
	}
	kit.KeycapButton(c, tok, lockLabel, kit.ButtonOpts{Icon: lockIcon, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
		act.Android.SendAction(lockAction)
		act.ClosePopovers()
	})
	if st.Android.RotateAvail {
		kit.KeycapButton(c, tok, act.Translate("Rotate Screen"), kit.ButtonOpts{Icon: icons.Refresh, FullWidth: true, Height: 34, Disabled: disabled, ReduceMotion: reduceMotion}, func() {
			act.Android.SendAction(androidActionRotateScreen)
			act.ClosePopovers()
		})
	}
	kit.Divider(c, tok)
	kit.ToggleRow(c, tok, act.Translate("Right-click → Back"), act.Translate("Map mouse right-click to Android Back."), st.Android.RightClickBack, disabled, reduceMotion, act.Android.ToggleRightClickBack)
	if st.Android.ScreenOffSupported {
		kit.ToggleRow(c, tok, act.Translate("Screen Off"), act.Translate("Keep remote streaming active with the phone screen turned off."), st.Android.ScreenOffActive, disabled, reduceMotion, act.Android.ToggleScreenOff)
	}
	kit.ToggleRow(c, tok, act.Translate("Clipboard sync"), "", st.ClipboardSync, false, reduceMotion, act.ToggleClipboardSync)
}
