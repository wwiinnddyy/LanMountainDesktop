package app

import (
	"os"
	"testing"

	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestTaskbarVisibilityAndCloseToMinimizeRules(t *testing.T) {
	// Even when user hides the taskbar icon, a minimized window MUST appear in the taskbar.
	if shouldSkipTaskbar(true, false) != true {
		t.Fatal("expected non-minimized window hidden from taskbar when HideTaskbarIcon=true")
	}
	if shouldSkipTaskbar(true, true) != false {
		t.Fatal("expected minimized window ALWAYS visible in taskbar even when HideTaskbarIcon=true")
	}
	if shouldSkipTaskbar(false, false) != false || shouldSkipTaskbar(false, true) != false {
		t.Fatal("expected window visible in taskbar when HideTaskbarIcon=false")
	}

	// Desktop Mode taskbar visibility rules:
	// - While Board Mode is open, Desktop Mode MUST stay hidden from taskbar.
	if !shouldSkipDesktopTaskbar(false, true, false) || !shouldSkipDesktopTaskbar(false, true, true) || !shouldSkipDesktopTaskbar(true, true, true) {
		t.Fatal("expected Desktop Mode hidden from taskbar whenever Board Mode is open")
	}
	// - In Desktop-only mode (no Board), minimizing MUST show taskbar icon even if HideTaskbarIcon=true.
	if shouldSkipDesktopTaskbar(true, false, true) || shouldSkipDesktopTaskbar(false, false, true) {
		t.Fatal("expected Desktop-only minimized window visible in taskbar so user can restore/quit")
	}
	if !shouldSkipDesktopTaskbar(true, false, false) || shouldSkipDesktopTaskbar(false, false, false) {
		t.Fatal("expected active Desktop-only window to respect HideTaskbarIcon preference")
	}

	// Close button minimizes only when CloseToMinimize is enabled and app is not quitting.
	if !resolveCloseAction(true, false, false) {
		t.Fatal("expected close button to minimize when CloseToMinimize=true and not quitting")
	}
	if resolveCloseAction(false, false, false) {
		t.Fatal("expected close button to close when CloseToMinimize=false")
	}
	if resolveCloseAction(true, true, false) || resolveCloseAction(true, false, true) {
		t.Fatal("expected real quit to bypass close-to-minimize interception")
	}
}

func TestStartupTrayPersistenceMenuAndSettingsUI(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	dir := t.TempDir()
	a := New()
	if err := a.State.EnablePersistenceAt(dir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("EnablePersistenceAt failed: %v", err)
	}
	a.State.AutoStart = true
	a.setAutoStartMode("desktop")
	a.setHideTaskbarIcon(true)
	a.setCloseToMinimize(true)

	// Reload and confirm all 4 fields persist cleanly.
	reloaded := New()
	if err := reloaded.State.EnablePersistenceAt(dir); err != nil {
		t.Fatalf("reload EnablePersistenceAt failed: %v", err)
	}
	if !reloaded.State.AutoStart || reloaded.State.AutoStartMode != "desktop" || !reloaded.State.HideTaskbarIcon || !reloaded.State.CloseToMinimize {
		t.Fatalf("expected startup/tray/taskbar settings persisted, got auto=%v mode=%q hide=%v closeMin=%v",
			reloaded.State.AutoStart, reloaded.State.AutoStartMode, reloaded.State.HideTaskbarIcon, reloaded.State.CloseToMinimize)
	}

	// Verify tray menu includes all expected common controls and accurate check states.
	items := reloaded.buildTrayMenuItems()
	byID := map[string]bool{}
	checked := map[string]bool{}
	for _, it := range items {
		if it.ID != "" {
			byID[it.ID] = true
			checked[it.ID] = it.Checked
		}
		for _, sub := range it.Submenu {
			if sub.ID != "" {
				byID[sub.ID] = true
				checked[sub.ID] = sub.Checked
			}
		}
	}
	for _, id := range []string{
		"toggle-board", "toggle-desktop", "edit-mode", "board-layer",
		"show-taskbar", "close-to-min", "autostart", "autostart-enable",
		"autostart-board", "autostart-desktop", "open-widgets", "open-settings", "quit",
	} {
		if !byID[id] {
			t.Fatalf("tray menu missing item %q", id)
		}
	}
	if checked["show-taskbar"] {
		t.Fatal("expected show-taskbar unchecked when HideTaskbarIcon=true")
	}
	if !checked["close-to-min"] || !checked["autostart-enable"] || !checked["autostart-desktop"] {
		t.Fatalf("unexpected tray check states: %+v", checked)
	}

	// Verify Settings -> Window page renders all new controls cleanly.
	reloaded.State.SettingsSection = SettingsSectionWindow
	reloaded.syncAll()
	tt := ui.NewTester(reloaded.SettingsView, 980, 740)
	tt.Frame()
	for _, want := range []string{"启动、托盘与任务栏", "开机自动启动", "开机启动目标", "在任务栏显示图标", "关闭按钮行为", "最小化"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in Window settings page, texts=%v", want, tt.Texts())
		}
	}
}
