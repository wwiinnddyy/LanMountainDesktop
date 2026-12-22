package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func TestWhiteboardWidgetPersistenceAndRender(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	// 1. Verify registry registration under productivity, free-resize.
	spec, ok := WidgetSpecByKind(grid.StackItemKindWhiteboard)
	if !ok || spec.Category != WidgetCatProductivity || spec.Proportional {
		t.Fatalf("unexpected whiteboard spec: ok=%v %+v", ok, spec)
	}

	// 2. Verify stroke drawing, undo/redo, clear, and binary MYINKGO persistence across reload.
	dir := t.TempDir()
	a := New()
	a.State.layoutPath = filepath.Join(dir, "layout.json")
	item := grid.StackItem{ID: "wb-test-1", Label: "自由白板", Kind: grid.StackItemKindWhiteboard}
	entry := a.ensureWhiteboard(item, false)
	ed := entry.editor

	// Draw a smooth diagonal curve in element-local DIPs.
	pts := []ink.PointerInput{
		{Kind: ink.Press, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 40, Y: 70}, Pressure: 0.5, PressureKnown: true, Time: 10}},
		{Kind: ink.Move, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 110, Y: 48}, Pressure: 0.75, PressureKnown: true, Time: 28}},
		{Kind: ink.Move, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 190, Y: 95}, Pressure: 0.65, PressureKnown: true, Time: 48}},
		{Kind: ink.Move, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 270, Y: 60}, Pressure: 0.55, PressureKnown: true, Time: 68}},
		{Kind: ink.Release, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 330, Y: 82}, Pressure: 0.4, PressureKnown: true, Time: 86}},
	}
	for _, ev := range pts {
		if err := ed.Pointer(ev); err != nil {
			t.Fatalf("editor.Pointer(%v) failed: %v", ev.Kind, err)
		}
	}
	// Draw a blue accent stroke.
	a.applyWhiteboardColor(entry, wbSwatches(false)[1])
	for _, ev := range []ink.PointerInput{
		{Kind: ink.Press, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 60, Y: 130}, Pressure: 0.6, PressureKnown: true, Time: 120}},
		{Kind: ink.Move, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 180, Y: 155}, Pressure: 0.8, PressureKnown: true, Time: 145}},
		{Kind: ink.Release, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: 290, Y: 122}, Pressure: 0.45, PressureKnown: true, Time: 170}},
	} {
		if err := ed.Pointer(ev); err != nil {
			t.Fatalf("editor.Pointer blue failed: %v", err)
		}
	}
	countStrokes := func(snap ink.Snapshot) int {
		n := 0
		for range snap.Strokes() {
			n++
		}
		return n
	}
	if n := countStrokes(ed.Snapshot()); n != 2 {
		t.Fatalf("expected 2 strokes committed, got %d", n)
	}

	// Undo/redo sanity check.
	if _, err := ed.Undo(); err != nil || countStrokes(ed.Snapshot()) != 1 {
		t.Fatalf("undo failed: err=%v strokes=%d", err, countStrokes(ed.Snapshot()))
	}
	if _, err := ed.Redo(); err != nil || countStrokes(ed.Snapshot()) != 2 {
		t.Fatalf("redo failed: err=%v strokes=%d", err, countStrokes(ed.Snapshot()))
	}

	// Save & reload into a fresh App instance.
	a.saveWhiteboardNow(entry)
	reloaded := New()
	reloaded.State.layoutPath = filepath.Join(dir, "layout.json")
	reloadedEntry := reloaded.ensureWhiteboard(item, false)
	if n := countStrokes(reloadedEntry.editor.Snapshot()); n != 2 {
		t.Fatalf("expected 2 strokes restored from .myinkgo file, got %d", n)
	}

	// 3. Render on DesktopView (Light & Dark) + standalone settings preview.
	a.State.Slots = []grid.Slot{
		{ID: "wb-slot", Label: "自由白板", Col: 0, Row: 0, ColSpan: 4, RowSpan: 3, Items: []grid.StackItem{item}},
		{ID: "clk-slot", Label: "数字时钟", Col: 4, Row: 0, ColSpan: 4, RowSpan: 2, Items: []grid.StackItem{{ID: "clk-i", Kind: grid.StackItemKindClock, Label: "数字时钟"}}},
	}
	a.State.EditMode = false
	a.State.Grid.ShowGrid = false
	a.State.ToastMessage = ""
	a.syncAll()

	dt := ui.NewTester(a.DesktopView, 1280, 720)
	dt.Frame()
	dt.Frame()
	if !dt.HasText("自由白板") {
		t.Fatalf("expected 自由白板 on DesktopView, texts=%v", dt.Texts())
	}

	// Render widget settings panel for whiteboard.
	a.widgetSettingsSlotID = "wb-slot"
	ws := ui.NewTester(a.WidgetSettingsView, 680, 620)
	ws.Frame()
	if !ws.HasText("底纹纸张") {
		t.Fatalf("expected 底纹纸张 in whiteboard settings, texts=%v", ws.Texts())
	}

	if os.Getenv("LAN_RENDER_WB_PREVIEW") == "1" {
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch\wb_preview`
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
		save("wb_desktop_light.png", dt)
		save("wb_settings.png", ws)
	}
}
