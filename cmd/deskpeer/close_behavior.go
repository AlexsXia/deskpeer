package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
)

const closeToTrayPreference = "close_to_tray"

func (a *app) loadClosePreference() {
	a.closeBehavior = 1
	a.closeToTray = false
	if preferences.Get(closeToTrayPreference, &a.closeToTray) && a.closeToTray {
		a.closeBehavior = 0
	}
}

func (a *app) setCloseBehavior(index int) {
	a.closeBehavior = index
	a.closeToTray = index == 0
	if err := preferences.Set(closeToTrayPreference, a.closeToTray); err != nil {
		log.Printf("save close behavior: %v", err)
	}
	if !a.closeToTray {
		a.destroyTray()
	}
}

func (a *app) handleWindowClose(e *mygo.CloseEvent) {
	if a.quitting.Load() {
		a.destroyTray()
		return
	}
	if !a.closeToTray {
		a.beginQuit()
		return
	}
	if a.hostApprovalOpen {
		e.PreventDefault()
		a.showMainWindow()
		if a.win != nil {
			a.win.Focus()
		}
		return
	}
	e.PreventDefault()
	a.hideToTray()
}

func (a *app) hideToTray() {
	if a.hideToTrayFn != nil {
		a.hideToTrayFn()
		return
	}
	if err := a.ensureTray(); err != nil {
		log.Printf("tray: %v", err)
		if a.win != nil {
			a.win.Minimize()
		}
		return
	}
	if a.win != nil {
		a.win.Hide()
	}
}

func (a *app) ensureTray() error {
	if a.tray != nil {
		return nil
	}
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return fmt.Errorf("resources: %w", err)
	}
	icon, err := os.ReadFile(filepath.Join(dir, "icon.png"))
	if err != nil {
		return fmt.Errorf("icon: %w", err)
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "deskpeer-main",
		Icon:    icon,
		ToolTip: "DeskPeer",
	})
	if err != nil {
		return err
	}
	if runtime.GOOS == "linux" {
		tray.SetMenu(a.trayMenu())
	} else {
		tray.OnClick(a.showMainWindow)
		tray.OnRightClick(func() {
			tray.SetMenu(a.trayMenu())
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
	}
	a.tray = tray
	return nil
}

func (a *app) trayMenu() *mygo.Menu {
	var items []*mygo.MenuItem
	if a.hostSessionActive {
		if a.hostSessionOverlayHiddenID == a.hostSession.SessionID && a.hostSession.SessionID != "" {
			items = append(items, &mygo.MenuItem{
				Label: tr("Show bar"),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.update(a.restoreHostSessionOverlay) },
			})
		}
		items = append(items,
			&mygo.MenuItem{
				Label: tr("Disconnect remote session"),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.update(a.disconnectHostSession) },
			},
			mygo.Separator(),
		)
	}
	items = append(items,
		&mygo.MenuItem{Label: tr("Open DeskPeer"), Click: func(*mygo.MenuItem, *mygo.Window) { a.showMainWindow() }},
		mygo.Separator(),
		&mygo.MenuItem{Label: tr("Quit DeskPeer"), Click: func(*mygo.MenuItem, *mygo.Window) { a.quitFromTray() }},
	)
	return mygo.NewMenu(items)
}

func (a *app) showMainWindow() {
	if a.quitting.Load() || a.win == nil {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

func (a *app) beginQuit() {
	a.quitting.Store(true)
	a.destroyTray()
	a.destroyHostSessionOverlay()
	a.quitApplication()
}

func (a *app) quitApplication() {
	if a.quitAppFn != nil {
		a.quitAppFn()
		return
	}
	mygo.App.Quit()
}

func (a *app) quitFromTray() {
	a.beginQuit()
}

func (a *app) destroyTray() {
	if a.tray == nil {
		return
	}
	a.tray.Destroy()
	a.tray = nil
}
