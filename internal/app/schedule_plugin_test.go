package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/plugin"
	"github.com/egoist/mygo/ui"
)

func TestSchedulePluginPortEndToEnd(t *testing.T) {
	// Stage the real examples/plugins/schedule directory into an isolated plugin root.
	srcDir := filepath.Join("..", "..", "examples", "plugins", "schedule")
	plugRoot := t.TempDir()
	mgr := plugin.NewManager(plugRoot, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	if _, err := mgr.InstallFromDir(srcDir); err != nil {
		t.Fatalf("InstallFromDir failed: %v", err)
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	loaded := mgr.Plugins()
	if len(loaded) != 1 || loaded[0].Runtime == nil {
		t.Fatalf("expected 1 running schedule plugin, got %d", len(loaded))
	}
	p := loaded[0]
	if len(p.Manifest.Widgets) != 3 {
		t.Fatalf("expected 3 widgets exported by schedule plugin, got %d", len(p.Manifest.Widgets))
	}

	// Render all 3 widgets at a deterministic daytime timestamp (10:00 local).
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local).Unix()
	nNext, err := p.Runtime.Render(plugin.RenderContext{
		PluginID: p.Manifest.ID, WidgetID: "next_plan", Width: 240, Height: 240, ColSpan: 2, RowSpan: 2, NowUnix: now,
	})
	if err != nil {
		t.Fatalf("render next_plan failed: %v", err)
	}
	if !strings.Contains(nodeTextDump(nNext), "晨间深度专注") {
		t.Fatalf("expected active in-progress item in next_plan, got: %s", nodeTextDump(nNext))
	}

	nTime, err := p.Runtime.Render(plugin.RenderContext{
		PluginID: p.Manifest.ID, WidgetID: "today_timeline", Width: 480, Height: 240, ColSpan: 4, RowSpan: 2, NowUnix: now,
	})
	if err != nil {
		t.Fatalf("render today_timeline failed: %v", err)
	}
	if !hasCanvasCmds(nTime) {
		t.Fatal("expected Canvas 2D draw commands in today_timeline")
	}

	nBoard, err := p.Runtime.Render(plugin.RenderContext{
		PluginID: p.Manifest.ID, WidgetID: "today_board", Width: 480, Height: 480, ColSpan: 4, RowSpan: 4, NowUnix: now,
	})
	if err != nil {
		t.Fatalf("render today_board failed: %v", err)
	}
	if !strings.Contains(nodeTextDump(nBoard), "设计稿与组件评审") {
		t.Fatalf("expected seeded items in today_board, got: %s", nodeTextDump(nBoard))
	}

	// Complete "p1" via next_plan action -> shared storage updates all 3 widgets!
	res, err := p.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "next_plan", Action: "done", Payload: "p1"})
	if err != nil {
		t.Fatalf("HandleAction(done p1) failed: %v", err)
	}
	if !strings.Contains(res.Toast, "晨间深度专注") {
		t.Fatalf("unexpected toast: %q", res.Toast)
	}
	nNext2, _ := p.Runtime.Render(plugin.RenderContext{
		PluginID: p.Manifest.ID, WidgetID: "next_plan", Width: 240, Height: 240, ColSpan: 2, RowSpan: 2, NowUnix: now,
	})
	if !strings.Contains(nodeTextDump(nNext2), "同步项目进展") {
		t.Fatalf("expected next_plan to advance to p2 after completing p1, got: %s", nodeTextDump(nNext2))
	}

	// Quick add persists a new item.
	if _, err := p.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "today_board", Action: "add_quick"}); err != nil {
		t.Fatalf("HandleAction(add_quick) failed: %v", err)
	}

	// Clear completed removes p1.
	resClr, err := p.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "today_board", Action: "clear_done"})
	if err != nil {
		t.Fatalf("HandleAction(clear_done) failed: %v", err)
	}
	if !strings.Contains(resClr.Toast, "1") {
		t.Fatalf("expected 1 completed item cleared, toast=%q", resClr.Toast)
	}

	// Live UI rendering through App host + plugin renderer (verifies icons, Canvas, checkboxes, buttons).
	defer mgr.CloseAll()
	a := New()
	a.Plugins = mgr
	a.registerPluginWidgets()
	a.State.Slots = nil
	a.State.Grid.Density = 6
	a.State.SetCanvasSize(1280, 680)
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind(p.Manifest.ID, "next_plan"), "下一件事", 2, 2); !ok {
		t.Fatal("failed to place next_plan")
	}
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind(p.Manifest.ID, "today_timeline"), "今日时间线", 4, 2); !ok {
		t.Fatal("failed to place today_timeline")
	}
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind(p.Manifest.ID, "today_board"), "今日作战板", 4, 4); !ok {
		t.Fatal("failed to place today_board")
	}
	a.syncAll()

	tt := ui.NewTester(a.DesktopView, 1280, 760)
	tt.Frame()
	if os.Getenv("LAN_RENDER_SCHEDULE_PREVIEW") == "1" {
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch`
		_ = os.MkdirAll(outDir, 0o755)
		f, _ := os.Create(filepath.Join(outDir, "schedule_plugin_board.png"))
		defer f.Close()
		_ = png.Encode(f, tt.Image())
	}
	if !tt.HasText("下一件事") || !tt.HasText("今日时间线") || !tt.HasText("今日作战板") {
		t.Fatalf("expected all 3 schedule plugin widgets rendered on DesktopView, texts=%v", tt.Texts())
	}

	// Check registry holds plugin kind cleanly.
	if _, ok := a.Widgets.Lookup(plugin.WidgetKind(p.Manifest.ID, "today_board")); !ok {
		t.Fatal("expected today_board registered in WidgetRegistry")
	}

	// Test plugin-defined standalone window ("新建日程") end-to-end!
	actRes, err := p.Runtime.HandleAction(plugin.ActionEvent{
		WidgetID: "today_board",
		Action:   "open_new_plan",
	})
	if err != nil {
		t.Fatalf("open_new_plan failed: %v", err)
	}
	if actRes.OpenWindow == nil || actRes.OpenWindow.ID != "new_plan" || actRes.OpenWindow.Title != "新建日程" {
		t.Fatalf("expected OpenWindow request for new_plan, got: %+v", actRes.OpenWindow)
	}

	// Stage window state directly (headless ui.Tester without OS window loop).
	winSt := a.ensurePluginWindowState(p, *actRes.OpenWindow)
	ttW := ui.NewTester(func() { a.renderPluginWindowView(winSt) }, 440, 420)
	ttW.Frame()
	for _, must := range []string{"新建日程", "日程标题", "专注", "日程", "待办", "优先级", "添加到日程", "取消"} {
		if !ttW.HasText(must) {
			t.Fatalf("expected %q inside plugin-defined window, got texts=%v", must, ttW.Texts())
		}
	}

	if os.Getenv("LAN_RENDER_SCHEDULE_PREVIEW") == "1" {
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch`
		_ = os.MkdirAll(outDir, 0o755)
		f, _ := os.Create(filepath.Join(outDir, "schedule_plugin_window.png"))
		defer f.Close()
		_ = png.Encode(f, ttW.Image())
	}

	// Fill input fields & switch kind -> submit saves straight into shared storage!
	winSt.inputSig("title", "").Set("联调 macOS 置底")
	winSt.inputSig("start", "").Set("15:00")
	winSt.inputSig("end", "").Set("16:00")
	if err := ttW.Click("专注"); err != nil {
		t.Fatalf("click 专注 failed: %v", err)
	}
	if err := ttW.Click("添加到日程"); err != nil {
		t.Fatalf("click 添加到日程 failed: %v", err)
	}
	ttW.Frame()

	// Verify the new item now renders in today_board!
	nBoardAfter, err := p.Runtime.Render(plugin.RenderContext{
		PluginID: p.Manifest.ID, WidgetID: "today_board", Width: 480, Height: 480, ColSpan: 4, RowSpan: 4, NowUnix: now,
	})
	if err != nil {
		t.Fatalf("render today_board after window save failed: %v", err)
	}
	if !strings.Contains(nodeTextDump(nBoardAfter), "联调 macOS 置底") {
		t.Fatalf("expected newly created item in today_board, got: %s", nodeTextDump(nBoardAfter))
	}
}

func nodeTextDump(n plugin.Node) string {
	var b strings.Builder
	var walk func(plugin.Node)
	walk = func(x plugin.Node) {
		if x.Text != "" {
			b.WriteString(x.Text)
			b.WriteByte(' ')
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(n)
	return b.String()
}

func hasCanvasCmds(n plugin.Node) bool {
	if n.Type == "canvas" && len(n.Draw) > 0 {
		return true
	}
	for _, ch := range n.Children {
		if hasCanvasCmds(ch) {
			return true
		}
	}
	return false
}
