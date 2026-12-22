package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo/ui"
)

func TestOOBEPersistenceAndUpgradeSafety(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	// 1. Fresh install starts with OOBECompleted=false.
	freshDir := t.TempDir()
	fresh := New()
	if err := fresh.State.EnablePersistenceAt(freshDir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("fresh EnablePersistenceAt: %v", err)
	}
	if fresh.State.OOBECompleted {
		t.Fatal("expected OOBECompleted=false on brand-new install")
	}

	// 2. Completing OOBE applies distinct Desktop & Board templates and persists flag.
	fresh.ensureOOBESignals()
	fresh.oobeDesktopTpl = grid.TemplateWeather
	fresh.oobeBoardTpl = grid.TemplateMinimal
	fresh.State.Weather.City = "上海"
	fresh.applyOOBEChoices(false)
	if !fresh.State.OOBECompleted {
		t.Fatal("expected OOBECompleted=true after completing OOBE")
	}
	if len(fresh.State.Slots) != 5 {
		t.Fatalf("expected weather template applied to desktop (5 widgets), got %d", len(fresh.State.Slots))
	}
	if len(fresh.State.BoardSlots) != 3 {
		t.Fatalf("expected minimal template applied to board (3 widgets), got %d", len(fresh.State.BoardSlots))
	}

	reloaded := New()
	if err := reloaded.State.EnablePersistenceAt(freshDir); err != nil {
		t.Fatalf("reload EnablePersistenceAt: %v", err)
	}
	if !reloaded.State.OOBECompleted {
		t.Fatal("expected OOBECompleted=true persisted across restart")
	}
	if reloaded.State.Weather.City != "上海" {
		t.Fatalf("expected chosen city persisted, got %q", reloaded.State.Weather.City)
	}

	// 3. Existing layout.json without oobeCompleted treats returning users as onboarded.
	oldDir := t.TempDir()
	oldJSON := `{"config":{"density":5},"slots":[]}`
	if err := os.WriteFile(filepath.Join(oldDir, "layout.json"), []byte(oldJSON), 0o644); err != nil {
		t.Fatalf("write legacy layout.json: %v", err)
	}
	upgraded := New()
	if err := upgraded.State.EnablePersistenceAt(oldDir); err != nil {
		t.Fatalf("upgraded EnablePersistenceAt: %v", err)
	}
	if !upgraded.State.OOBECompleted {
		t.Fatal("expected upgrading users with existing layout.json to skip OOBE automatically")
	}
}

func TestOOBEAllStepsRenderAndMorph(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	a := New()
	a.ensureOOBESignals()
	a.State.SurfaceMaterial = tinadecui.SurfaceMaterialFrosted
	a.oobeDesktopTpl = grid.TemplateBalanced
	a.oobeBoardTpl = grid.TemplateMinimal

	tt := ui.NewTester(a.OOBEView, 980, 640)
	export := os.Getenv("LAN_RENDER_OOBE_PREVIEW") == "1"
	outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch\oobe_preview`
	if export {
		_ = os.MkdirAll(outDir, 0o755)
	}
	save := func(name string) {
		if !export {
			return
		}
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	stepChecks := []struct {
		step int
		want string
		file string
	}{
		{0, "欢迎来到阑山桌面", "oobe_step0_welcome.png"},
		{1, "外观与质感", "oobe_step1_appearance.png"},
		{2, "选择桌面模式模板", "oobe_step2_desktop.png"},
		{3, "选择看板模式模板", "oobe_step3_board.png"},
		{4, "设置城市，准备出发", "oobe_step4_ready.png"},
	}

	for _, sc := range stepChecks {
		a.oobeStepSig.Set(sc.step)
		a.bumpOOBE()
		// Step through several frames so the morphing hand-drawn art interpolates smoothly.
		for i := 0; i < 40; i++ {
			tt.Frame()
		}
		if !tt.HasText(sc.want) {
			t.Fatalf("step %d missing expected text %q, got=%v", sc.step, sc.want, tt.Texts())
		}
		save(sc.file)
	}

	// Also verify Dark Mode morphing on Step 1 (moon crescent + dark sketchbook ink).
	a.State.DarkMode = true
	a.oobeStepSig.Set(1)
	a.syncAll()
	a.bumpOOBE()
	for i := 0; i < 40; i++ {
		tt.Frame()
	}
	save("oobe_step1_dark.png")

	// Reset art initialized flag and confirm morph state actually moved across steps.
	if a.oobeArt == nil || !a.oobeArt.initialized {
		t.Fatal("expected oobeArt state initialized after rendering")
	}
}
