package app

import (
	"fmt"
	"runtime"

	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shouldSkipTaskbar determines whether a mode window should hide its taskbar icon.
// Even when the user enables "Hide taskbar icon", a minimized window ALWAYS
// re-surfaces in the taskbar so it is never lost.
func shouldSkipTaskbar(hidePref, isMinimized bool) bool {
	return hidePref && !isMinimized
}

// shouldSkipDesktopTaskbar controls whether Desktop Mode hides its taskbar icon.
//   - While Board Mode is open, Desktop Mode stays hidden from the taskbar because
//     users can always re-enter Desktop Mode from Board Mode (or the tray).
//   - In Desktop-only mode (no Board Mode), minimizing ALWAYS keeps the taskbar
//     icon visible so users can easily restore or completely quit the app.
func shouldSkipDesktopTaskbar(hidePref, boardOpen, desktopMinimized bool) bool {
	if boardOpen {
		return true
	}
	if desktopMinimized {
		return false
	}
	return hidePref
}

// resolveCloseAction reports whether closing a mode window should minimize it
// instead of destroying it.
func resolveCloseAction(closeToMin, quitting, forceClose bool) (minimize bool) {
	return closeToMin && !quitting && !forceClose
}

func (a *App) applyTaskbarVisibility() {
	hidePref := a.State.HideTaskbarIcon
	boardOpen := a.BoardOpen()
	anyTaskbarVisible := false
	if boardOpen {
		min := a.win.IsMinimized()
		skip := shouldSkipTaskbar(hidePref, min)
		a.win.SetSkipTaskbar(skip)
		if !skip {
			anyTaskbarVisible = true
		}
	}
	if a.DesktopOpen() {
		min := a.desktopWin.IsMinimized()
		skip := shouldSkipDesktopTaskbar(hidePref, boardOpen, min)
		a.desktopWin.SetSkipTaskbar(skip)
		if !skip {
			anyTaskbarVisible = true
		}
	}
	if runtime.GOOS == "darwin" {
		if hidePref && !anyTaskbarVisible {
			mygo.App.Dock.Hide()
		} else {
			mygo.App.Dock.Show()
		}
	}
}

// minimizeModeWindow keeps Desktop Mode off the taskbar while Board Mode is open
// (since Board can re-enter Desktop), and otherwise guarantees the taskbar icon
// appears so users never lose access to the app.
func (a *App) minimizeModeWindow(w *mygo.Window) {
	if w == nil || w.IsDestroyed() {
		return
	}
	if w == a.win {
		a.cancelBoardBoundsSaveTimer()
		a.captureBoardBoundsNow()
	}
	if w == a.desktopWin && a.BoardOpen() {
		w.SetSkipTaskbar(true)
	} else {
		w.SetSkipTaskbar(false)
		if runtime.GOOS == "darwin" {
			mygo.App.Dock.Show()
		}
	}
	w.Minimize()
	a.rebuildTrayMenu()
}

func (a *App) restoreAndFocusWindow(w *mygo.Window) {
	if w == nil || w.IsDestroyed() {
		return
	}
	w.Show()
	if w.IsMinimized() {
		w.Restore()
	}
	if w == a.win {
		a.ensureBoardWindowOnScreen(w)
	}
	if w == a.desktopWin {
		w.SetFullScreen(true)
		applyDesktopFullscreenCover(w, true)
	}
	w.Focus()
	a.applyTaskbarVisibility()
	a.rebuildTrayMenu()
}

func (a *App) setAutoStart(enabled bool) error {
	if err := mygo.App.SetOpenAtLogin(enabled); err != nil {
		a.State.ToastMessage = fmt.Sprintf("设置开机自启失败：%v", err)
		a.syncAll()
		return err
	}
	a.State.AutoStart = enabled
	a.State.SaveLayout()
	a.syncAll()
	return nil
}

func (a *App) setAutoStartMode(mode string) {
	if mode != "desktop" {
		mode = "board"
	}
	a.State.AutoStartMode = mode
	a.State.SaveLayout()
	a.syncAll()
}

func (a *App) setHideTaskbarIcon(hide bool) {
	a.State.HideTaskbarIcon = hide
	a.State.SaveLayout()
	a.applyTaskbarVisibility()
	a.syncAll()
}

func (a *App) setCloseToMinimize(on bool) {
	a.State.CloseToMinimize = on
	a.State.SaveLayout()
	a.syncAll()
}

// InitTray creates the persistent system tray icon with quick-access controls.
func (a *App) InitTray() {
	if a.tray != nil {
		a.rebuildTrayMenu()
		return
	}
	t, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "com.lanmountain.desktop.tray",
		Icon:    resources.IconPNG,
		ToolTip: i18n.T("app.title"),
	})
	if err != nil {
		return
	}
	a.tray = t
	t.OnClick(func() {
		switch {
		case a.DesktopOpen():
			a.restoreAndFocusWindow(a.desktopWin)
		case a.BoardOpen():
			a.restoreAndFocusWindow(a.win)
		default:
			a.OpenBoardMode()
		}
	})
	a.rebuildTrayMenu()
}

// DestroyTray releases the system tray icon cleanly on application quit.
func (a *App) DestroyTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}

// QuitApp bypasses close-to-minimize interception, saves state, and exits cleanly.
func (a *App) QuitApp() {
	a.quitting = true
	if a.BoardOpen() {
		a.captureBoardBoundsNow()
	}
	a.State.SaveLayout()
	a.DestroyTray()
	mygo.App.Quit()
}

func (a *App) buildTrayMenuItems() []*mygo.MenuItem {
	boardVisible := a.BoardOpen() && !a.win.IsMinimized()
	deskVisible := a.DesktopOpen() && !a.desktopWin.IsMinimized()

	boardLbl := i18n.T("tray.showBoard")
	if boardVisible {
		boardLbl = i18n.T("tray.hideBoard")
	}
	deskLbl := i18n.T("tray.showDesktop")
	if deskVisible {
		deskLbl = i18n.T("tray.hideDesktop")
	}

	return []*mygo.MenuItem{
		{
			ID:    "toggle-board",
			Label: boardLbl,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if boardVisible {
					a.minimizeModeWindow(a.win)
				} else if a.BoardOpen() {
					a.restoreAndFocusWindow(a.win)
				} else {
					a.OpenBoardMode()
				}
			},
		},
		{
			ID:    "toggle-desktop",
			Label: deskLbl,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if deskVisible {
					a.minimizeModeWindow(a.desktopWin)
				} else if a.DesktopOpen() {
					a.restoreAndFocusWindow(a.desktopWin)
				} else {
					a.OpenDesktopMode()
				}
			},
		},
		mygo.Separator(),
		{
			ID:      "edit-mode",
			Label:   i18n.T("tray.editMode"),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.State.EditMode,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.State.ToggleEditMode()
				a.applyBoardInteractivity()
				a.syncAll()
			},
		},
		{
			ID:    "board-layer",
			Label: i18n.T("tray.boardLayer"),
			Type:  mygo.MenuItemSubmenu,
			Submenu: []*mygo.MenuItem{
				{
					ID:      "layer-normal",
					Label:   i18n.T("layer.normal"),
					Type:    mygo.MenuItemRadio,
					Checked: a.State.BoardLayer == BoardLayerNormal,
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.State.SetBoardLayer(BoardLayerNormal)
						a.applyWindowAppearance()
						a.syncAll()
					},
				},
				{
					ID:      "layer-bottom",
					Label:   i18n.T("layer.bottom"),
					Type:    mygo.MenuItemRadio,
					Checked: a.State.BoardLayer == BoardLayerBottom,
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.State.SetBoardLayer(BoardLayerBottom)
						a.applyWindowAppearance()
						a.syncAll()
					},
				},
				{
					ID:      "layer-top",
					Label:   i18n.T("layer.top"),
					Type:    mygo.MenuItemRadio,
					Checked: a.State.BoardLayer == BoardLayerTop,
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.State.SetBoardLayer(BoardLayerTop)
						a.applyWindowAppearance()
						a.syncAll()
					},
				},
			},
		},
		{
			ID:      "show-taskbar",
			Label:   i18n.T("tray.showTaskbar"),
			Type:    mygo.MenuItemCheckbox,
			Checked: !a.State.HideTaskbarIcon,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.setHideTaskbarIcon(!a.State.HideTaskbarIcon)
			},
		},
		{
			ID:      "close-to-min",
			Label:   i18n.T("tray.closeToMin"),
			Type:    mygo.MenuItemCheckbox,
			Checked: a.State.CloseToMinimize,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.setCloseToMinimize(!a.State.CloseToMinimize)
			},
		},
		{
			ID:    "autostart",
			Label: i18n.T("tray.autostart"),
			Type:  mygo.MenuItemSubmenu,
			Submenu: []*mygo.MenuItem{
				{
					ID:      "autostart-enable",
					Label:   i18n.T("tray.autostart.on"),
					Type:    mygo.MenuItemCheckbox,
					Checked: a.State.AutoStart,
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						_ = a.setAutoStart(!a.State.AutoStart)
					},
				},
				mygo.Separator(),
				{
					ID:      "autostart-board",
					Label:   i18n.T("sys.autostart.board"),
					Type:    mygo.MenuItemRadio,
					Checked: a.State.AutoStartMode != "desktop",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.setAutoStartMode("board")
					},
				},
				{
					ID:      "autostart-desktop",
					Label:   i18n.T("sys.autostart.both"),
					Type:    mygo.MenuItemRadio,
					Checked: a.State.AutoStartMode == "desktop",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.setAutoStartMode("desktop")
					},
				},
			},
		},
		mygo.Separator(),
		{
			ID:    "open-widgets",
			Label: i18n.T("tray.widgets"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.OpenWidgetLibraryWindow()
			},
		},
		{
			ID:    "open-settings",
			Label: i18n.T("tray.settings"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.OpenSettingsWindow()
			},
		},
		{
			ID:    "open-oobe",
			Label: i18n.T("oobe.reopen"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.OpenOOBEWindow()
			},
		},
		mygo.Separator(),
		{
			ID:    "quit",
			Label: i18n.T("tray.quit"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.QuitApp()
			},
		},
	}
}

func (a *App) rebuildTrayMenu() {
	if a.tray == nil {
		return
	}
	a.tray.SetToolTip(i18n.T("app.title"))
	a.tray.SetMenu(mygo.NewMenu(a.buildTrayMenuItems()))
}

func (a *App) renderStartupTraySettingsCard(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)
	renderIconSection(c, tinadecui.IconSettings, i18n.T("sys.card.title"), i18n.T("sys.card.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			renderToggleRowWithDesc(c, tinadecui.IconSparkles, i18n.T("sys.autostart.title"), i18n.T("sys.autostart.desc"), a.State.AutoStart, func() {
				_ = a.setAutoStart(!a.State.AutoStart)
			})
			if a.State.AutoStart {
				ui.Row().
					Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 0, 2, 0), s.Gap(10))).
					Children(func() {
						ui.Text(i18n.T("sys.autostart.target")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
						modeIdx := 0
						if a.State.AutoStartMode == "desktop" {
							modeIdx = 1
						}
						tinadecui.SegmentedTabsControlled(c, modeIdx, []string{i18n.T("sys.autostart.board"), i18n.T("sys.autostart.both")}, func(idx int) {
							if idx == 1 {
								a.setAutoStartMode("desktop")
							} else {
								a.setAutoStartMode("board")
							}
						})
					})
			}

			renderToggleRowWithDesc(c, iconMonitor, i18n.T("sys.taskbar.title"), i18n.T("sys.taskbar.desc"), !a.State.HideTaskbarIcon, func() {
				a.setHideTaskbarIcon(!a.State.HideTaskbarIcon)
			})

			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 0, 2, 0), s.Gap(10))).
				Children(func() {
					ui.Text(i18n.T("sys.close.title")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
					closeIdx := 0
					if a.State.CloseToMinimize {
						closeIdx = 1
					}
					tinadecui.SegmentedTabsControlled(c, closeIdx, []string{i18n.T("sys.close.close"), i18n.T("sys.close.min")}, func(idx int) {
						a.setCloseToMinimize(idx == 1)
					})
				})
		})
	})
}
