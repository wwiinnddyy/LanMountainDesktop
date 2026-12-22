package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestFirstLaunchUsesDistinctTemplatesForDesktopAndBoard(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)
	dir := t.TempDir()
	a := New()
	if err := a.State.EnablePersistenceAt(dir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("EnablePersistenceAt failed: %v", err)
	}

	if len(a.State.Slots) < 5 {
		t.Fatalf("expected Desktop Mode first launch populated with balanced template, got %d slots", len(a.State.Slots))
	}
	if len(a.State.BoardSlots) < 2 || len(a.State.BoardSlots) >= len(a.State.Slots) {
		t.Fatalf("expected Board Mode first launch populated with distinct minimal template (fewer than desktop), got desktop=%d board=%d",
			len(a.State.Slots), len(a.State.BoardSlots))
	}
	// Ensure zero dummy placeholder cards remain in either mode.
	for _, sl := range append(append([]grid.Slot(nil), a.State.Slots...), a.State.BoardSlots...) {
		if !sl.ActiveItem().IsRealWidget() {
			t.Fatalf("unexpected placeholder widget in first-launch template: %+v", sl)
		}
	}

	// Reloading preserves persisted layouts independently.
	reloaded := New()
	if err := reloaded.State.EnablePersistenceAt(dir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("reload EnablePersistenceAt failed: %v", err)
	}
	if len(reloaded.State.Slots) != len(a.State.Slots) || len(reloaded.State.BoardSlots) != len(a.State.BoardSlots) {
		t.Fatalf("expected persisted templates reloaded identically: want %d/%d got %d/%d",
			len(a.State.Slots), len(a.State.BoardSlots), len(reloaded.State.Slots), len(reloaded.State.BoardSlots))
	}

	// Applying a template to Board Mode MUST NOT affect Desktop Mode.
	origDesk := len(reloaded.State.Slots)
	if !reloaded.State.ApplyLayoutTemplate(grid.TemplateWeather, false, 1180, 680) {
		t.Fatal("ApplyLayoutTemplate(weather, board) failed")
	}
	if len(reloaded.State.Slots) != origDesk {
		t.Fatalf("applying board template mutated desktop slots: %d -> %d", origDesk, len(reloaded.State.Slots))
	}
	if len(reloaded.State.BoardSlots) != 5 {
		t.Fatalf("expected weather template on board to place 5 widgets, got %d", len(reloaded.State.BoardSlots))
	}

	// Applying blank clears only target mode.
	if !reloaded.State.ApplyLayoutTemplate(grid.TemplateBlank, false, 1180, 680) {
		t.Fatal("ApplyLayoutTemplate(blank, board) failed")
	}
	if len(reloaded.State.BoardSlots) != 0 || len(reloaded.State.Slots) != origDesk {
		t.Fatalf("expected blank board only, got desktop=%d board=%d", len(reloaded.State.Slots), len(reloaded.State.BoardSlots))
	}

	// Settings UI renders all 4 template cards and inline confirmation bar.
	reloaded.State.SettingsSection = SettingsSectionGrid
	reloaded.tplTargetMode = "desktop"
	reloaded.tplPendingID = grid.TemplateWeather
	reloaded.syncAll()
	tt := ui.NewTester(reloaded.SettingsView, 980, 760)
	tt.Frame()
	for _, want := range []string{"开箱布局模板", "日常全能", "极简专注", "气象看板", "空白画布", "确认应用"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in Grid settings template card, texts=%v", want, tt.Texts())
		}
	}

	if os.Getenv("LAN_RENDER_TPL_PREVIEW") == "1" {
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch\tpl_preview`
		_ = os.MkdirAll(outDir, 0o755)
		save := func(name string, tester *ui.Tester) {
			f, err := os.Create(filepath.Join(outDir, name))
			if err != nil {
				t.Fatalf("create %s: %v", name, err)
			}
			defer f.Close()
			if err := png.Encode(f, tester.Image()); err != nil {
				t.Fatalf("encode %s: %v", name, err)
			}
		}
		save("settings_templates.png", tt)

		// Render fresh first-launch Desktop Mode and Board Mode.
		fresh := New()
		_ = fresh.State.EnablePersistenceAt(t.TempDir())
		fresh.State.EditMode = false
		fresh.State.Grid.ShowGrid = false
		fresh.State.ToastMessage = ""
		fresh.syncAll()
		dt := ui.NewTester(fresh.DesktopView, 1320, 794)
		dt.Frame()
		dt.Frame()
		save("first_launch_desktop.png", dt)

		bd := ui.NewTester(fresh.BoardView, 1320, 840)
		bd.Frame()
		bd.Frame()
		save("first_launch_board.png", bd)
	}
}
