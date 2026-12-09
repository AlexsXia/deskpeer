package host

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// RenderOnboardingModal draws the first-run / on-demand 3-step Quick-Start Guide in N4 Ceramic style.
func RenderOnboardingModal(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	if !st.OnboardingOpen {
		return
	}
	kit.ModalOverlay(c, tok, act.Translate("Welcome to DeskPeer"), true, act.DismissOnboarding, func() {
		ui.Box(c).Width(640).MaxWidthPercent(94).Children(func() {
			kit.HeroCard(c, tok, 20, 22, 14, func() {
				renderOnboardingHeader(c, tok, act, reduceMotion)
				kit.Divider(c, tok)
				renderOnboardingStep1(c, tok, st, act, reduceMotion)
				renderOnboardingStep2(c, tok, st, act, reduceMotion)
				renderOnboardingStep3(c, tok, act, reduceMotion)
				kit.Divider(c, tok)
				renderOnboardingFooter(c, tok, act, reduceMotion)
			})
		})
	})
}

func renderOnboardingHeader(c *ui.Context, tok styles.Tokens, act uibridge.Actions, reduceMotion bool) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(12).Children(func() {
		mark := ui.Column(c).Width(36).Height(36).Radius(styles.RadiusMD).Center().Shrink(0)
		styles.ApplySurface(mark, tok, styles.SurfacePrimary, false, false).Children(func() {
			ui.Image(c, icons.BrandGinkgoSVG(tok.Dark)).Size(24, 24).Fit(ui.Contain)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, act.Translate("Welcome to DeskPeer")).FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary)
			ui.Text(c, act.Translate("Two simple ways to start remote control in 30 seconds.")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary)
		})
		kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, act.DismissOnboarding)
	})
}

func renderOnboardingStepBadge(c *ui.Context, tok styles.Tokens, num string, primary bool) {
	badge := ui.Column(c).Width(24).Height(24).Radius(styles.RadiusPill).Center().Shrink(0)
	surf := styles.SurfaceKeycap
	fg := tok.ColorTextPrimary
	if primary {
		surf = styles.SurfacePrimary
		fg = tok.ColorTextOnPrimary
	}
	styles.ApplySurface(badge, tok, surf, false, false).Children(func() {
		ui.Text(c, num).FontSize(styles.TextXS).FontWeight(700).TextColor(fg)
	})
}

func renderOnboardingStep1(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	sh := st.LocalShare
	fixedCode := strings.TrimSpace(sh.FixedDeviceCode)
	if fixedCode == "" {
		fixedCode = "--- --- ---"
	}
	readyTone := styles.ToneNeutral
	readyLbl := act.Translate("Preparing")
	if sh.TempCodeActive || strings.TrimSpace(sh.FixedDeviceCode) != "" {
		readyTone = styles.ToneSuccess
		readyLbl = act.Translate("Host online")
	}

	kit.Groove(c, tok, 12, 14, 10, styles.RadiusMD, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			renderOnboardingStepBadge(c, tok, "1", true)
			ui.Text(c, act.Translate("This PC is ready to be controlled")).FontSize(styles.TextBase).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
			kit.StatusPill(c, tok, readyLbl, readyTone, true)
		})
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, act.Translate("This PC device code")).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).Shrink(0)
			ui.Text(c, fixedCode).FontSize(styles.TextLG).FontWeight(700).LetterSpacing(1.5).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine()
			copyLbl := act.Translate("Copy")
			if sh.FixedCopied {
				copyLbl = act.Translate("Copied")
			}
			kit.KeycapButton(c, tok, copyLbl, kit.ButtonOpts{
				Icon:         icons.Copy,
				Height:       28,
				Disabled:     strings.TrimSpace(sh.FixedDeviceCode) == "",
				ReduceMotion: reduceMotion,
			}, act.CopyFixedCode)
			if st.Auth.ShowMacPermsBtn {
				kit.KeycapButton(c, tok, act.Translate("macOS permissions"), kit.ButtonOpts{
					Icon:         icons.Shield,
					Height:       28,
					ReduceMotion: reduceMotion,
				}, func() {
					act.DismissOnboarding()
					act.OpenMacPermissions()
				})
			}
		})
	})
}

func renderOnboardingStep2(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	kit.Groove(c, tok, 12, 14, 8, styles.RadiusMD, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			renderOnboardingStepBadge(c, tok, "2", true)
			ui.Text(c, act.Translate("Control your own computers")).FontSize(styles.TextBase).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
			kit.StatusPill(c, tok, act.Translate("Recommended"), styles.ToneAccent, false)
		})
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, act.Translate("Install DeskPeer and sign in with the same account on your other computer. It appears here automatically — double-click or click Connect.")).
				FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45).Grow(1).MinWidth(0)
			btnLbl := act.Translate("Go to My devices")
			if !st.SignedIn {
				btnLbl = act.Translate("Sign in / Create account")
			}
			kit.KeycapButton(c, tok, btnLbl, kit.ButtonOpts{
				Icon:         icons.Monitor,
				Height:       30,
				ReduceMotion: reduceMotion,
			}, func() {
				act.DismissOnboarding()
				act.SelectTab(uibridge.TabPrimary)
			})
		})
	})
}

func renderOnboardingStep3(c *ui.Context, tok styles.Tokens, act uibridge.Actions, reduceMotion bool) {
	kit.Groove(c, tok, 12, 14, 8, styles.RadiusMD, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			renderOnboardingStepBadge(c, tok, "3", false)
			ui.Text(c, act.Translate("Connect to someone else without signing in")).FontSize(styles.TextBase).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
			kit.StatusPill(c, tok, act.Translate("No login needed"), styles.ToneNeutral, false)
		})
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, act.Translate("Open Remote code to enter a partner's 9-digit code, or share your temporary code for one-time remote assistance.")).
				FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45).Grow(1).MinWidth(0)
			kit.KeycapButton(c, tok, act.Translate("Open Remote code"), kit.ButtonOpts{
				Icon:         icons.Link,
				Height:       30,
				ReduceMotion: reduceMotion,
			}, func() {
				act.DismissOnboarding()
				act.SelectTab(uibridge.TabRemoteCode)
			})
		})
	})
}

func renderOnboardingFooter(c *ui.Context, tok styles.Tokens, act uibridge.Actions, reduceMotion bool) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Icon(c, icons.SVG(icons.Help)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextMuted).Shrink(0)
		ui.Text(c, act.Translate("Click the ? button in the top bar anytime to reopen this guide.")).
			FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Grow(1).MinWidth(0)
		kit.PrimaryButton(c, tok, act.Translate("Start using DeskPeer"), kit.ButtonOpts{
			TrailingIcon: icons.ArrowRight,
			Height:       34,
			ReduceMotion: reduceMotion,
		}, act.DismissOnboarding)
	})
}
