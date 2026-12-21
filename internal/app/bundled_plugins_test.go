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

func TestRebuiltPluginsEndToEnd(t *testing.T) {
	plugRoot := t.TempDir()
	mgr := plugin.NewManager(plugRoot, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	for _, dir := range []string{"hot", "word", "aod"} {
		src := filepath.Join("..", "..", "examples", "plugins", dir)
		if _, err := mgr.InstallFromDir(src); err != nil {
			t.Fatalf("InstallFromDir(%s) failed: %v", dir, err)
		}
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	defer mgr.CloseAll()

	byID := map[string]*plugin.LoadedPlugin{}
	for _, p := range mgr.Plugins() {
		if p.Runtime == nil {
			t.Fatalf("plugin %s failed to load: %s", p.Manifest.ID, p.LoadErr)
		}
		byID[p.Manifest.ID] = p
	}

	now := time.Date(2026, 12, 22, 10, 30, 0, 0, time.Local).Unix()

	// 1. 知乎热榜: widget + detail window.
	pHot := byID["com.lanmountain.hot"]
	hotNode, err := pHot.Runtime.Render(plugin.RenderContext{
		PluginID: pHot.Manifest.ID, WidgetID: "zhihu_hot", Width: 420, Height: 420, NowUnix: now,
	})
	if err != nil || !strings.Contains(nodeTextDump(hotNode), "知乎热榜") {
		t.Fatalf("unexpected hot widget render: err=%v text=%q", err, nodeTextDump(hotNode))
	}
	hotWinNode, err := pHot.Runtime.(plugin.WindowRuntime).RenderWindow(plugin.WindowContext{
		PluginID: pHot.Manifest.ID,
		WindowID: "hot_detail",
		Title:    "热榜 #1",
		Config:   map[string]string{"title": "测试热榜话题", "heat": "1234 万热度", "excerpt": "话题摘要", "url": "https://www.zhihu.com/hot"},
	})
	if err != nil || !strings.Contains(nodeTextDump(hotWinNode), "测试热榜话题") {
		t.Fatalf("unexpected hot detail window: err=%v text=%q", err, nodeTextDump(hotWinNode))
	}

	// 2. 每日词典: daily_word, word_lookup, next_daily cycling, lookup window.
	pWord := byID["com.lanmountain.word"]
	if _, err := pWord.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "daily_word", Action: "next_daily"}); err != nil {
		t.Fatalf("word next_daily failed: %v", err)
	}
	wordNode, err := pWord.Runtime.Render(plugin.RenderContext{
		PluginID: pWord.Manifest.ID, WidgetID: "word_lookup", Width: 420, Height: 200, NowUnix: now,
	})
	if err != nil || !strings.Contains(nodeTextDump(wordNode), "单词速查") {
		t.Fatalf("unexpected word_lookup render: err=%v text=%q", err, nodeTextDump(wordNode))
	}
	openWord, err := pWord.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "daily_word", Action: "open_lookup"})
	if err != nil || openWord.OpenWindow == nil || openWord.OpenWindow.ID != "word_lookup" {
		t.Fatalf("expected word_lookup window request, got: %+v err=%v", openWord, err)
	}
	wordWinNode, err := pWord.Runtime.(plugin.WindowRuntime).RenderWindow(plugin.WindowContext{
		PluginID: pWord.Manifest.ID, WindowID: "word_lookup", Width: 460, Height: 360,
	})
	if err != nil || !strings.Contains(nodeTextDump(wordWinNode), "查询") {
		t.Fatalf("unexpected word lookup window: err=%v text=%q", err, nodeTextDump(wordWinNode))
	}

	// 3. 极简息屏: ambient_clock + save_motto in standalone window.
	pAOD := byID["com.lanmountain.aod"]
	winRes, err := pAOD.Runtime.(plugin.WindowRuntime).HandleWindowAction(plugin.WindowActionEvent{
		WindowID: "ambient_screen",
		Action:   "save_motto",
		Inputs:   map[string]string{"motto": "静下来，慢慢走"},
	})
	if err != nil || !winRes.RefreshWidgets {
		t.Fatalf("save_motto failed: res=%+v err=%v", winRes, err)
	}
	aodNode, err := pAOD.Runtime.Render(plugin.RenderContext{
		PluginID: pAOD.Manifest.ID, WidgetID: "ambient_clock", Width: 420, Height: 200, NowUnix: now,
	})
	if err != nil || !strings.Contains(nodeTextDump(aodNode), "静下来，慢慢走") {
		t.Fatalf("expected updated motto in ambient_clock: err=%v text=%q", err, nodeTextDump(aodNode))
	}

	// Render all widgets together on DesktopView to verify live UI integration.
	a := New()
	a.Plugins = mgr
	a.registerPluginWidgets()
	a.State.Slots = nil
	a.State.Grid.Density = 6
	a.State.SetCanvasSize(1280, 680)
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind("com.lanmountain.hot", "zhihu_hot"), "知乎热榜", 4, 4); !ok {
		t.Fatal("failed to place zhihu_hot")
	}
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind("com.lanmountain.word", "daily_word"), "每日一词", 2, 2); !ok {
		t.Fatal("failed to place daily_word")
	}
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind("com.lanmountain.word", "word_lookup"), "单词速查", 4, 2); !ok {
		t.Fatal("failed to place word_lookup")
	}
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind("com.lanmountain.aod", "ambient_clock"), "极简时刻", 4, 2); !ok {
		t.Fatal("failed to place ambient_clock")
	}
	a.syncAll()

	tt := ui.NewTester(a.DesktopView, 1280, 760)
	tt.Frame()
	if os.Getenv("LAN_RENDER_PLUGINS_PREVIEW") == "1" {
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch`
		_ = os.MkdirAll(outDir, 0o755)
		f, _ := os.Create(filepath.Join(outDir, "rebuilt_plugins_board.png"))
		defer f.Close()
		_ = png.Encode(f, tt.Image())
	}
	for _, must := range []string{"知乎热榜", "每日一词", "单词速查", "极简时刻", "静下来，慢慢走"} {
		if !tt.HasText(must) {
			t.Fatalf("expected %q rendered on DesktopView", must)
		}
	}
}
