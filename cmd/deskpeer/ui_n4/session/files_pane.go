package session

import (
	"fmt"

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
	dropHighlight := false
	if isRemote {
		if dropped := card.DroppedFiles(); len(dropped) > 0 {
			act.Files.DropLocalFilesToRemote(dropped)
		}
		if payload, ok := ui.Drop[uibridge.FilePaneDragPayload](card); ok && payload.Side == "local" {
			act.Files.DragUploadFromLocal(payload.Path)
		}
		if card.FileDragOver() {
			dropHighlight = true
		} else if payload, ok := ui.DragOver[uibridge.FilePaneDragPayload](card); ok && payload.Side == "local" {
			dropHighlight = true
		}
	} else {
		if payload, ok := ui.Drop[uibridge.FilePaneDragPayload](card); ok && payload.Side == "remote" {
			act.Files.DragDownloadFromRemote(payload.Path)
		}
		if payload, ok := ui.DragOver[uibridge.FilePaneDragPayload](card); ok && payload.Side == "remote" {
			dropHighlight = true
		}
	}
	styles.ApplySurface(card, tok, styles.SurfaceRaised, false, dropHighlight).Children(func() {
		renderFilePaneHeader(c, tok, pane, isRemote, canMutate, act, reduceMotion)
		renderFilePaneRoots(c, tok, pane, act, reduceMotion)
		renderFilePaneNavBar(c, tok, pane, side, act, reduceMotion)
		renderFilePaneTable(c, tok, pane, side, act, reduceMotion)
		renderFilePaneFooter(c, tok, pane, isRemote, act)
	})
}

func renderFilePaneHeader(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, isRemote, canMutate bool, act uibridge.SessionActions, reduceMotion bool) {
	side := pane.Side
	canDirOp := canMutate && pane.CurrentPath != ""
	canRename := canMutate && pane.SelectedCount == 1
	canDelete := canMutate && pane.SelectedCount > 0
	canTransfer := pane.ActionEnabled && pane.SelectedCount > 0

	wellTone := styles.ResolveTone(tok, styles.ToneAccent)
	wellIcon := icons.Laptop
	if isRemote {
		wellTone = styles.ResolveTone(tok, styles.ToneSuccess)
		wellIcon = icons.Monitor
	}

	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
		if isRemote {
			ui.Column(c).Width(32).Height(32).Radius(styles.RadiusPill).Background(wellTone.BG).Border(1, wellTone.Border).Center().Shrink(0).Children(func() {
				ui.Icon(c, icons.SVG(wellIcon)).Size(16, 16).TextColor(wellTone.FG)
			})
		} else {
			well := ui.Column(c).Width(32).Height(32).Radius(styles.RadiusPill).Center().Shrink(0)
			styles.ApplySurface(well, tok, styles.SurfaceKeycap, false, false).Children(func() {
				ui.Icon(c, icons.SVG(wellIcon)).Size(16, 16).TextColor(tok.ColorTextPrimary)
			})
		}
		ui.Column(c).Gap(2).MinWidth(0).Grow(1).Children(func() {
			ui.Text(c, pane.Title).FontSize(styles.TextMD).FontWeight(700).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
			if pane.Badge != "" {
				tone := styles.ToneNeutral
				if isRemote {
					tone = styles.ToneSuccess
				}
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					kit.StatusPill(c, tok, pane.Badge, tone, false)
				})
			}
		})

		if isRemote {
			dlLbl := act.Translate("Download")
			if pane.SelectedCount > 0 {
				dlLbl = fmt.Sprintf(act.Translate("Download (%d)"), pane.SelectedCount)
			}
			kit.PrimaryButton(c, tok, dlLbl, kit.ButtonOpts{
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
		kit.IconKeycap(c, tok, icons.Trash, act.Translate("Delete"), 30, false, false, reduceMotion, func() {
			if canDelete {
				act.Files.OpenDelete(side)
			}
		})
		if !isRemote {
			upLbl := act.Translate("Upload")
			if pane.SelectedCount > 0 {
				upLbl = fmt.Sprintf(act.Translate("Upload (%d)"), pane.SelectedCount)
			}
			kit.PrimaryButton(c, tok, upLbl, kit.ButtonOpts{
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
	accentTone := styles.ResolveTone(tok, styles.ToneAccent)
	ui.ScrollHorizontal(c).WidthPercent(100).Height(28).Shrink(0).Scrollbars(false).Children(func() {
		ui.Row(c).HeightPercent(100).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, r := range pane.Roots {
				target := r.Path
				active := r.Active
				btn := ui.ButtonBase(c).
					Key("root:"+side+":"+r.ID).
					Label(r.Label).
					Height(26).
					Padding(0, 10).
					Radius(styles.RadiusSM).
					Center().
					Shrink(0)
				motion.ApplySurfaceTransition(btn, reduceMotion)
				fg := tok.ColorTextMuted
				weight := 500
				if active {
					btn.Background(accentTone.BG).Border(1, accentTone.Border)
					fg = accentTone.FG
					weight = 600
				} else if btn.Hovered() {
					btn.Background(tok.ColorCanvasBG)
					fg = tok.ColorTextPrimary
				}
				btn.Children(func() {
					ui.Text(c, r.Label).FontSize(styles.TextXS).FontWeight(weight).TextColor(fg).SingleLine()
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
		kit.IconKeycap(c, tok, icons.ArrowUp, act.Translate("Up"), 30, false, false, reduceMotion, func() {
			if pane.CanGoUp {
				act.Files.GoUp(side)
			}
		})

		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			accentBG := styles.ResolveTone(tok, styles.ToneAccent).BG
			kit.GrooveRow(c, tok, 0, 8, 2, styles.RadiusSM, func() {
				ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Height(30).Scrollbars(false).Children(func() {
					ui.Row(c).HeightPercent(100).AlignItems(ui.Center).Gap(2).Children(func() {
						for i, crumb := range pane.Breadcrumbs {
							if i > 0 {
								ui.Icon(c, icons.SVG(icons.ChevronRight)).Size(11, 11).TextColor(tok.ColorTextMuted).Shrink(0)
							}
							crumbPath := crumb.Path
							isLast := i == len(pane.Breadcrumbs)-1
							cb := ui.ButtonBase(c).Label(crumb.Label).Height(22).Padding(0, 5).Radius(styles.RadiusXS).Center().Shrink(0)
							fg := tok.ColorTextSecondary
							weight := 500
							if isLast {
								fg = tok.ColorTextPrimary
								weight = 600
							}
							if cb.Hovered() {
								cb.Background(accentBG)
							}
							cb.Children(func() {
								ui.Text(c, crumb.Label).FontSize(styles.TextXS).FontWeight(weight).TextColor(fg).SingleLine()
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

		kit.SearchPill(c, tok, pane.Filter, act.Translate("Filter…"), 132, func(q string) {
			act.Files.SetFilter(side, q)
		})
	})
}

func renderFilePaneTable(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, side string, act uibridge.SessionActions, reduceMotion bool) {
	well := ui.Column(c).WidthPercent(100).Grow(1).MinHeight(0).Radius(styles.RadiusMD).Clip()
	styles.ApplySurface(well, tok, styles.SurfaceGroove, false, false).Children(func() {
		ui.Row(c).WidthPercent(100).Height(32).Padding(0, 12, 0, 11).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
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

		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(3, 0).Gap(1).Children(func() {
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
	accentTone := styles.ResolveTone(tok, styles.ToneAccent)
	barCol := ui.Transparent
	row := ui.Row(c).
		Key("fentry:"+side+":"+path).
		WidthPercent(100).
		Height(35).
		Padding(0, 12, 0, 0).
		Gap(0).
		AlignItems(ui.Center).
		Shrink(0)
	if path != "" {
		row.Drag(uibridge.FilePaneDragPayload{Side: side, Path: path})
	}
	if entry.Selected {
		row.Background(accentTone.BG)
		barCol = accentTone.FG
	} else if row.Hovered() {
		row.Background(tok.ColorCanvasBG)
	}
	row.Children(func() {
		ui.Box(c).Width(3).HeightPercent(100).Background(barCol).Shrink(0)
		ui.Box(c).Width(8).Shrink(0)
		renderFileCheckbox(c, tok, entry.Name, entry.Selected, reduceMotion, func() {
			act.Files.ToggleSelect(side, path)
		})
		ui.Box(c).Width(8).Shrink(0)
		mainBtn := ui.ButtonBase(c).
			Label(entry.Name).
			Grow(1).
			MinWidth(0).
			HeightPercent(100).
			Gap(8).
			AlignItems(ui.Center)
		mainBtn.Children(func() {
			ic, icCol := n4FileIconAndColor(tok, entry.Name, isDir)
			ui.Icon(c, icons.SVG(ic)).Size(16, 16).TextColor(icCol).Shrink(0)
			weight := 400
			if entry.Selected || isDir {
				weight = 500
			}
			ui.Text(c, entry.Name).FontSize(styles.TextSM).FontWeight(weight).TextColor(tok.ColorTextPrimary).Grow(1).MinWidth(0).SingleLine().TruncateMiddle()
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
	})
}

func renderFilePaneFooter(c *ui.Context, tok styles.Tokens, pane uibridge.FilePaneState, isRemote bool, act uibridge.SessionActions) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Padding(2, 4, 0, 4).Shrink(0).Children(func() {
		var summary string
		switch {
		case pane.SelectedCount > 0 && pane.SelectedSizeLabel != "":
			summary = fmt.Sprintf(act.Translate("Selected %d (%s) · %d items"), pane.SelectedCount, pane.SelectedSizeLabel, pane.TotalCount)
		case pane.SelectedCount > 0:
			summary = fmt.Sprintf(act.Translate("Selected %d · %d items"), pane.SelectedCount, pane.TotalCount)
		default:
			summary = fmt.Sprintf(act.Translate("%d items"), pane.TotalCount)
		}
		ui.Text(c, summary).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().Grow(1).MinWidth(0)
		hint := act.Translate("Double-click to open")
		if isRemote {
			hint = act.Translate("End-to-end encrypted (E2EE)")
		}
		ui.Text(c, hint).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().Shrink(0)
	})
}

func n4FileIconAndColor(tok styles.Tokens, name string, isDir bool) (icons.Name, ui.Color) {
	ic, cat := icons.ClassifyFile(name, isDir)
	switch cat {
	case icons.FileCatFolder:
		return ic, styles.ResolveTone(tok, styles.ToneWarning).FG
	case icons.FileCatArchive, icons.FileCatImage:
		return ic, styles.ResolveTone(tok, styles.ToneSuccess).FG
	case icons.FileCatDoc, icons.FileCatMedia:
		return ic, styles.ResolveTone(tok, styles.ToneAccent).FG
	case icons.FileCatCode:
		return ic, tok.ColorTextPrimary
	default:
		return ic, tok.ColorTextSecondary
	}
}

func renderFileCheckbox(c *ui.Context, tok styles.Tokens, label string, checked bool, reduceMotion bool, onToggle func()) {
	box := ui.ButtonBase(c).Label(label).Width(16).Height(16).Radius(styles.RadiusXS).Center().Shrink(0)
	motion.ApplySurfaceTransition(box, reduceMotion)
	surf := styles.SurfaceKeycap
	if checked {
		surf = styles.SurfacePrimary
	}
	styles.ApplySurface(box, tok, surf, box.Hovered() && !checked, box.Focused()).Children(func() {
		if checked {
			ui.Icon(c, icons.SVG(icons.Check)).Size(11, 11).TextColor(tok.ColorTextOnPrimary)
		}
	})
	if !checked {
		box.Border(1, tok.ColorDivider)
	}
	if box.Clicked() && onToggle != nil {
		onToggle()
	}
}
