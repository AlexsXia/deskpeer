package session

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderFilePane(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, fsSupported bool, act uibridge.SessionActions, reduceMotion bool) {
	isRemote := pane.Side == "remote"
	side := pane.Side
	canMutate := !isRemote || fsSupported

	card := ui.Column(c).Grow(1).MinWidth(0).HeightPercent(100).Radius(styles.RadiusLG).Padding(12).Gap(8).Clip()
	styles.ApplySurface(card, tok, styles.SurfaceRaised, false, false).Children(func() {
		renderFilePaneHeader(c, tok, pane, isRemote, canMutate, act, reduceMotion)
		renderFilePaneRoots(c, tok, pane, act, reduceMotion)
		renderFilePaneNavBar(c, tok, pane, side, act, reduceMotion)
		renderFilePaneTable(c, tok, pane, side, act, reduceMotion)
	})
}

func renderFilePaneHeader(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, isRemote, canMutate bool, act uibridge.SessionActions, reduceMotion bool) {
	side := pane.Side
	canDirOp := canMutate && pane.CurrentPath != ""
	canRename := canMutate && pane.SelectedCount == 1
	canDelete := canMutate && pane.SelectedCount > 0
	canTransfer := pane.ActionEnabled && pane.SelectedCount > 0

	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
		ui.Text(c, pane.Title).FontSize(styles.TextMD).FontWeight(700).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
		if pane.Badge != "" {
			tone := styles.ToneNeutral
			if isRemote {
				tone = styles.ToneSuccess
			}
			kit.StatusPill(c, tok, pane.Badge, tone, false)
		}
		ui.Box(c).Grow(1)

		if isRemote {
			kit.PrimaryButton(c, tok, act.Translate("Download"), kit.ButtonOpts{
				Icon:         icons.ArrowLeft,
				Height:       30,
				Disabled:     !canTransfer,
				ReduceMotion: reduceMotion,
			}, act.Files.DownloadSelected)
		}
		kit.KeycapButton(c, tok, act.Translate("New"), kit.ButtonOpts{
			Height:       30,
			Disabled:     !canDirOp,
			ReduceMotion: reduceMotion,
		}, func() { act.Files.OpenMkdir(side) })
		kit.KeycapButton(c, tok, act.Translate("Rename"), kit.ButtonOpts{
			Height:       30,
			Disabled:     !canRename,
			ReduceMotion: reduceMotion,
		}, func() { act.Files.OpenRename(side) })
		kit.DangerButton(c, tok, act.Translate("Delete"), false, kit.ButtonOpts{
			Height:       30,
			Disabled:     !canDelete,
			ReduceMotion: reduceMotion,
		}, func() { act.Files.OpenDelete(side) })
		if !isRemote {
			kit.PrimaryButton(c, tok, act.Translate("Upload"), kit.ButtonOpts{
				TrailingIcon: icons.ArrowRight,
				Height:       30,
				Disabled:     !canTransfer,
				ReduceMotion: reduceMotion,
			}, act.Files.UploadSelected)
		}
	})
}

func renderFilePaneRoots(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, act uibridge.SessionActions, reduceMotion bool) {
	if len(pane.Roots) == 0 {
		return
	}
	side := pane.Side
	ui.ScrollHorizontal(c).WidthPercent(100).Height(30).Shrink(0).Scrollbars(false).Children(func() {
		ui.Row(c).HeightPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			for _, r := range pane.Roots {
				target := r.Path
				active := r.Active
				btn := ui.ButtonBase(c).
					Key("root:"+side+":"+r.ID).
					Label(r.Label).
					Height(26).
					Padding(0, 10).
					Radius(styles.RadiusPill).
					Center().
					Shrink(0)
				motion.ApplySurfaceTransition(btn, reduceMotion)
				surf := styles.SurfaceKeycap
				fg := tok.ColorTextSecondary
				if active {
					surf = styles.SurfacePrimary
					fg = tok.ColorTextOnPrimary
				}
				styles.ApplySurface(btn, tok, surf, btn.Hovered() && !active, btn.Focused()).Children(func() {
					ui.Text(c, r.Label).FontSize(styles.TextXS).FontWeight(500).TextColor(fg).SingleLine()
				})
				if btn.Clicked() {
					act.Files.SelectRoot(side, target)
				}
			}
		})
	})
}

func renderFilePaneNavBar(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, side string, act uibridge.SessionActions, reduceMotion bool) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
		kit.KeycapButton(c, tok, act.Translate("Up"), kit.ButtonOpts{
			Icon:         icons.ArrowUp,
			Height:       30,
			Disabled:     !pane.CanGoUp,
			ReduceMotion: reduceMotion,
		}, func() { act.Files.GoUp(side) })

		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			accentBG := styles.ResolveTone(tok, styles.ToneAccent).BG
			kit.GrooveRow(c, tok, 0, 8, 2, styles.RadiusSM, func() {
				ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Height(30).Scrollbars(false).Children(func() {
					ui.Row(c).HeightPercent(100).AlignItems(ui.Center).Gap(2).Children(func() {
						for i, crumb := range pane.Breadcrumbs {
							if i > 0 {
								ui.Text(c, "/").FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Shrink(0)
							}
							crumbPath := crumb.Path
							isLast := i == len(pane.Breadcrumbs)-1
							cb := ui.ButtonBase(c).Label(crumb.Label).Height(22).Padding(0, 5).Radius(styles.RadiusXS).Center().Shrink(0)
							fg := tok.ColorTextSecondary
							if isLast {
								fg = tok.ColorTextPrimary
							}
							if cb.Hovered() {
								cb.Background(accentBG)
							}
							cb.Children(func() {
								ui.Text(c, crumb.Label).FontSize(styles.TextXS).FontWeight(500).TextColor(fg).SingleLine()
							})
							if cb.Clicked() {
								act.Files.Navigate(side, crumbPath)
							}
						}
					})
				})
				kit.IconKeycap(c, tok, icons.Refresh, act.Translate("Refresh"), 24, true, false, reduceMotion, func() {
					act.Files.Refresh(side)
				})
			})
		})

		kit.SearchPill(c, tok, pane.Filter, act.Translate("Filter…"), 126, func(q string) {
			act.Files.SetFilter(side, q)
		})
	})
}

func renderFilePaneTable(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, side string, act uibridge.SessionActions, reduceMotion bool) {
	well := ui.Column(c).WidthPercent(100).Grow(1).MinHeight(0).Radius(styles.RadiusMD).Clip()
	styles.ApplySurface(well, tok, styles.SurfaceGroove, false, false).Children(func() {
		// Table Header Row
		ui.Row(c).WidthPercent(100).Height(32).Padding(0, 10).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			renderFileCheckbox(c, tok, act.Translate("Select all"), pane.AllSelected, reduceMotion, func() {
				act.Files.ToggleSelectAll(side)
			})
			ui.Text(c, act.Translate("Name")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted).Grow(1).MinWidth(0).SingleLine()
			ui.Row(c).Width(78).Justify(ui.End).Shrink(0).Children(func() {
				ui.Text(c, act.Translate("Size")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted).SingleLine()
			})
			ui.Row(c).Width(94).Justify(ui.End).Shrink(0).Children(func() {
				ui.Text(c, act.Translate("Modified")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted).SingleLine()
			})
		})
		kit.Divider(c, tok)

		// Body
		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(4).Gap(2).Children(func() {
				if pane.ErrorText != "" {
					ui.Box(c).WidthPercent(100).Padding(8).Children(func() {
						kit.Banner(c, tok, icons.Alert, act.Translate("Failed to load folder"), pane.ErrorText, styles.ToneDanger, func() {
							kit.KeycapButton(c, tok, act.Translate("Retry"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
								act.Files.Refresh(side)
							})
						})
					})
					return
				}
				if pane.Loading && len(pane.Entries) == 0 {
					ui.Column(c).WidthPercent(100).Padding(24).Center().Children(func() {
						ui.Text(c, act.Translate("Loading directory…")).FontSize(styles.TextSM).TextColor(tok.ColorTextMuted)
					})
					return
				}
				if len(pane.Entries) == 0 {
					ui.Column(c).WidthPercent(100).Padding(24).Center().Children(func() {
						ui.Text(c, pane.EmptyHint).FontSize(styles.TextSM).TextColor(tok.ColorTextMuted)
					})
					return
				}
				for _, entry := range pane.Entries {
					renderFilePaneRow(c, tok, side, entry, act, reduceMotion)
				}
			})
		})
	})
}

func renderFilePaneRow(c *ui.Context, tok styles.Tokens, side string, entry uibridge.FilePaneEntry, act uibridge.SessionActions, reduceMotion bool) {
	path := entry.Path
	isDir := entry.IsDir
	accentBG := styles.ResolveTone(tok, styles.ToneAccent).BG
	row := ui.Row(c).
		Key("fentry:"+side+":"+path).
		WidthPercent(100).
		Height(32).
		Padding(0, 6).
		Gap(6).
		Radius(styles.RadiusXS).
		AlignItems(ui.Center).
		Shrink(0)
	if entry.Selected {
		row.Background(accentBG)
	}
	row.Children(func() {
		renderFileCheckbox(c, tok, entry.Name, entry.Selected, reduceMotion, func() {
			act.Files.ToggleSelect(side, path)
		})
		mainBtn := ui.ButtonBase(c).
			Label(entry.Name).
			Grow(1).
			MinWidth(0).
			HeightPercent(100).
			Padding(0, 4).
			Gap(8).
			Radius(styles.RadiusXS).
			AlignItems(ui.Center)
		if mainBtn.Hovered() && !entry.Selected {
			mainBtn.Background(accentBG)
		}
		mainBtn.Children(func() {
			ic := icons.File
			icCol := tok.ColorTextSecondary
			if isDir {
				ic = icons.Folder
				icCol = styles.ResolveTone(tok, styles.ToneWarning).FG
			}
			ui.Icon(c, icons.SVG(ic)).Size(15, 15).TextColor(icCol).Shrink(0)
			ui.Text(c, entry.Name).FontSize(styles.TextSM).TextColor(tok.ColorTextPrimary).Grow(1).MinWidth(0).SingleLine().TruncateMiddle()
			ui.Row(c).Width(78).Justify(ui.End).Shrink(0).Children(func() {
				ui.Text(c, entry.SizeLabel).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine()
			})
			ui.Row(c).Width(94).Justify(ui.End).Shrink(0).Children(func() {
				ui.Text(c, entry.ModTimeText).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine()
			})
		})
		if mainBtn.Clicked() {
			act.Files.ClickRow(side, path, isDir)
		}
		if isDir {
			kit.IconKeycap(c, tok, icons.ChevronRight, act.Translate("Open folder"), 22, true, false, reduceMotion, func() {
				act.Files.OpenDir(side, path)
			})
		}
	})
}

func renderFileCheckbox(c *ui.Context, tok styles.Tokens, label string, checked, reduceMotion bool, onToggle func()) {
	box := ui.ButtonBase(c).
		Label(label).
		Width(16).
		Height(16).
		Radius(styles.RadiusXS).
		Center().
		Shrink(0)
	motion.ApplySurfaceTransition(box, reduceMotion)
	if checked {
		styles.ApplySurface(box, tok, styles.SurfacePrimary, false, box.Focused())
	} else {
		box.Border(1, tok.ColorDivider)
		if box.Hovered() {
			box.Background(styles.ResolveTone(tok, styles.ToneAccent).BG)
		}
	}
	box.Children(func() {
		if checked {
			ui.Icon(c, icons.SVG(icons.Check)).Size(11, 11).TextColor(tok.ColorTextOnPrimary)
		}
	})
	if box.Clicked() && onToggle != nil {
		onToggle()
	}
}
