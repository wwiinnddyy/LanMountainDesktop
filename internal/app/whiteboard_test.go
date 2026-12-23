package app

import (
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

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

// Regression test for crash.log panic:
//
//	panic: runtime error: slice bounds out of range [2:0]
//	github.com/egoist/mygo/ui.pop(...) in (*engine).frame(...)
//
// Root cause: scheduleWhiteboardSave ran saveWhiteboardNow on a time.AfterFunc
// goroutine, calling editor.Snapshot() and editor.MarkSaved() off the UI thread.
// MarkSaved emitted Update{State:true} -> revSig.Set(...) concurrently with
// ui.(*engine).frame, corrupting mygo/ui's unguarded package-level context stack.
func TestWhiteboardAutosaveRunsEditorMutationsOnMainThread(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	var (
		mu     sync.Mutex
		queued []func()
	)
	prevRun := whiteboardRunOnMain
	whiteboardRunOnMain = func(fn func()) {
		mu.Lock()
		queued = append(queued, fn)
		mu.Unlock()
	}
	defer func() { whiteboardRunOnMain = prevRun }()

	drainMain := func() int {
		ran := 0
		for {
			mu.Lock()
			if len(queued) == 0 {
				mu.Unlock()
				return ran
			}
			batch := queued
			queued = nil
			mu.Unlock()
			for _, fn := range batch {
				fn()
				ran++
			}
		}
	}

	dir := t.TempDir()
	a := New()
	a.State.layoutPath = filepath.Join(dir, "layout.json")
	item := grid.StackItem{ID: "wb-autosave-test", Label: "自由白板", Kind: grid.StackItemKindWhiteboard}
	a.State.Slots = []grid.Slot{
		{ID: "wb-slot", Label: "自由白板", Col: 0, Row: 0, ColSpan: 4, RowSpan: 3, Items: []grid.StackItem{item}},
	}
	a.State.EditMode = false
	a.State.Grid.ShowGrid = false
	a.syncAll()

	dt := ui.NewTester(a.DesktopView, 1280, 720)
	dt.Frame()
	dt.Frame()

	entry := a.ensureWhiteboard(item, false)
	observeRev := entry.revSig.Peek()

	// Simulate rapid drawing bursts and verify frames render cleanly without
	// any off-thread editor/signal mutations when the 250ms debounce timer fires.
	for i := 0; i < 3; i++ {
		y := float64(50 + i*35)
		ts := float64(i * 100)
		for _, ev := range []ink.PointerInput{
			{Kind: ink.Press, Device: ink.Mouse, Sample: ink.Sample{Position: ink.Vec{X: 30, Y: y}, Time: ts + 1}},
			{Kind: ink.Move, Device: ink.Mouse, Sample: ink.Sample{Position: ink.Vec{X: 140, Y: y + 18}, Time: ts + 16}},
			{Kind: ink.Move, Device: ink.Mouse, Sample: ink.Sample{Position: ink.Vec{X: 250, Y: y - 10}, Time: ts + 32}},
			{Kind: ink.Release, Device: ink.Mouse, Sample: ink.Sample{Position: ink.Vec{X: 300, Y: y + 6}, Time: ts + 48}},
		} {
			if err := entry.editor.Pointer(ev); err != nil {
				t.Fatalf("Pointer(%v) stroke %d failed: %v", ev.Kind, i, err)
			}
		}
		dt.Frame()
	}
	if !entry.editor.State().Dirty {
		t.Fatalf("expected whiteboard editor to be dirty after drawing")
	}

	// Wait past the 250ms debounce timer while pumping frames; nothing must
	// mutate revSig or call MarkSaved until drainMain runs on the UI thread.
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		dt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	if !entry.editor.State().Dirty {
		t.Fatalf("expected editor to stay dirty until queued main-thread callback executes")
	}

	// Drain initial queued saveWhiteboardFromMain (which starts background disk write).
	if n := drainMain(); n == 0 {
		t.Fatalf("expected debounce timer to queue saveWhiteboardFromMain on main thread")
	}

	// Wait for background write to finish and queue markWhiteboardSavedOnMain.
	waitWrite := time.Now().Add(2 * time.Second)
	for time.Now().Before(waitWrite) {
		dt.Frame()
		if drainMain() > 0 && !entry.editor.State().Dirty {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if entry.editor.State().Dirty {
		t.Fatalf("expected editor to be marked clean after main-thread drain")
	}
	if entry.revSig.Peek() <= observeRev {
		t.Fatalf("expected revSig to advance after drawing and saving")
	}

	// Confirm the saved .myinkgo file exists and decodes cleanly with all 3 strokes.
	reloaded := New()
	reloaded.State.layoutPath = filepath.Join(dir, "layout.json")
	reloadedEntry := reloaded.ensureWhiteboard(item, false)
	strokes := 0
	for range reloadedEntry.editor.Snapshot().Strokes() {
		strokes++
	}
	if strokes != 3 {
		t.Fatalf("expected 3 strokes saved & reloaded, got %d", strokes)
	}
}

func TestWhiteboardSwatchesIncludeBlackWhiteAndSyncHighlighterColor(t *testing.T) {
	for _, dark := range []bool{false, true} {
		var hasBlack, hasWhite bool
		for _, sw := range wbSwatches(dark) {
			if sw.id == "black" && sw.col.R == 24 && sw.col.G == 24 && sw.col.B == 27 {
				hasBlack = true
			}
			if sw.id == "white" && sw.col.R == 244 && sw.col.G == 244 && sw.col.B == 245 {
				hasWhite = true
			}
		}
		if !hasBlack || !hasWhite {
			t.Fatalf("dark=%v: expected both black and white swatches (black=%v white=%v)", dark, hasBlack, hasWhite)
		}
	}

	// Dark mode starts with white pen and amber highlighter; switching tools must
	// expose each tool's actual color rather than showing white while drawing yellow.
	a := New()
	item := grid.StackItem{ID: "wb-colors-dark", Label: "自由白板", Kind: grid.StackItemKindWhiteboard}
	entry := a.ensureWhiteboard(item, true)
	if got := entry.activeColorID(entry.editor.Tool()); got != "white" {
		t.Fatalf("expected dark mode initial pen color white, got %q", got)
	}

	_ = entry.editor.SetTool(ink.HighlighterTool)
	hlBrush := entry.editor.Brush()
	hlID := entry.activeColorID(entry.editor.Tool())
	hlSw := wbSwatchByID(hlID)
	if hlID != "amber" {
		t.Fatalf("expected initial highlighter color amber, got %q", hlID)
	}
	if hlBrush.Color.R != hlSw.col.R || hlBrush.Color.G != hlSw.col.G || hlBrush.Color.B != hlSw.col.B {
		t.Fatalf("highlighter brush RGB %+v does not match active swatch %q (%+v)", hlBrush.Color, hlID, hlSw.col)
	}

	// Changing highlighter color must not overwrite the pen color.
	emerald := wbSwatchByID("emerald")
	a.applyWhiteboardColor(entry, emerald)
	if got := entry.activeColorID(ink.HighlighterTool); got != "emerald" {
		t.Fatalf("expected highlighter color emerald, got %q", got)
	}
	if got := entry.editor.Brush().Color; got.R != emerald.col.R || got.G != emerald.col.G || got.B != emerald.col.B {
		t.Fatalf("expected emerald highlighter RGB, got %+v", got)
	}

	_ = entry.editor.SetTool(ink.PenTool)
	if got := entry.activeColorID(ink.PenTool); got != "white" {
		t.Fatalf("expected pen color to remain white, got %q", got)
	}

	// Selecting black pen in dark mode must actually set black RGB.
	black := wbSwatchByID("black")
	a.applyWhiteboardColor(entry, black)
	if got := entry.activeColorID(ink.PenTool); got != "black" {
		t.Fatalf("expected pen color black, got %q", got)
	}
	if got := entry.editor.Brush().Color; got != black.col {
		t.Fatalf("expected black pen color %+v, got %+v", black.col, got)
	}
}
