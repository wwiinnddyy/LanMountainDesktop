package plugin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJSRuntimeEndToEndAndStorage(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	mgr := NewManager(pluginsDir, nil)
	mgr.RegisterRuntime(RuntimeJS, NewJSRuntime)

	src := filepath.Join("..", "..", "examples", "plugins", "hello-js")
	if _, err := mgr.InstallFromDir(src); err != nil {
		t.Fatalf("InstallFromDir(hello-js) failed: %v", err)
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	list := mgr.Plugins()
	if len(list) != 1 || list[0].LoadErr != "" || list[0].Runtime == nil {
		t.Fatalf("expected clean loaded JS plugin, got %+v", list)
	}
	defer mgr.CloseAll()

	rt := list[0].Runtime
	node, err := rt.Render(RenderContext{
		PluginID: list[0].Manifest.ID,
		WidgetID: "focus_counter",
		Width:    240,
		Height:   240,
		Config:   map[string]string{"goal": "4"},
	})
	if err != nil {
		t.Fatalf("JS Render failed: %v", err)
	}
	if node.Type != "column" || len(node.Children) < 3 {
		t.Fatalf("unexpected JS node tree: %+v", node)
	}

	// Trigger inc twice and verify host.storage persistence across restart.
	res, err := rt.HandleAction(ActionEvent{Action: "inc"})
	if err != nil || !strings.Contains(res.Toast, "1") {
		t.Fatalf("unexpected first inc result: %+v err=%v", res, err)
	}
	if _, err := rt.HandleAction(ActionEvent{Action: "inc"}); err != nil {
		t.Fatalf("second inc failed: %v", err)
	}
	mgr.CloseAll()

	mgr2 := NewManager(pluginsDir, nil)
	mgr2.RegisterRuntime(RuntimeJS, NewJSRuntime)
	if err := mgr2.Scan(); err != nil {
		t.Fatalf("rescan failed: %v", err)
	}
	defer mgr2.CloseAll()
	node2, err := mgr2.Plugins()[0].Runtime.Render(RenderContext{Config: map[string]string{"goal": "4"}})
	if err != nil {
		t.Fatalf("JS Render after restart failed: %v", err)
	}
	if !nodeContainsText(node2, "2 / 4") {
		t.Fatalf("expected persisted count '2 / 4' after restart, got %+v", node2)
	}
}

func TestJSRuntimeTimeoutAndPermissionGate(t *testing.T) {
	// 1. Infinite loop must abort cleanly without hanging.
	loopDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(loopDir, "loop.js"), []byte(`function render() { while (true) {} }`), 0o644)
	loopPlug := &LoadedPlugin{
		Manifest: Manifest{ID: "loop.test", Name: "Loop", Version: "1", Runtime: RuntimeJS, Entry: "loop.js"},
		Dir:      loopDir,
		Enabled:  true,
	}
	rt, err := NewJSRuntime(loopPlug)
	if err != nil {
		t.Fatalf("unexpected load error: %v", err)
	}
	defer rt.Close()
	start := time.Now()
	_, err = rt.Render(RenderContext{})
	if err == nil {
		t.Fatal("expected timeout error from infinite loop JS plugin")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("JS timeout took too long: %v", time.Since(start))
	}

	// 2. Open-by-default policy: plugins can persist in their own directory even
	// without listing "storage" in manifest.json permissions.
	noPermDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(noPermDir, "main.js"), []byte(`
		function render() {
			var ok = host.storage.set("greeting", "hello");
			var val = host.storage.get("greeting");
			return { type: "text", text: ok + "|" + String(val) };
		}
		function onAction(ev) {
			if (ev.action === "win") {
				var opened = host.openWindow({ id: "popup", title: "Demo Window", width: 400, height: 300 });
				var closed = host.closeWindow("popup");
				var link = host.openURL("https://example.com");
				return { toast: opened + "|" + closed + "|" + link };
			}
			return {};
		}
	`), 0o644)
	var openedWinID, closedWinID, openedURL string
	npPlug := &LoadedPlugin{
		Manifest: Manifest{ID: "open.test", Name: "Open", Version: "1", Runtime: RuntimeJS, Entry: "main.js"},
		Dir:      noPermDir,
		Enabled:  true,
		Hooks: HostHooks{
			OpenWindow:  func(_ string, req WindowRequest) { openedWinID = req.ID },
			CloseWindow: func(_, id string) { closedWinID = id },
			OpenURL:     func(u string) { openedURL = u },
		},
	}
	rt2, err := NewJSRuntime(npPlug)
	if err != nil {
		t.Fatalf("NewJSRuntime(open) failed: %v", err)
	}
	defer rt2.Close()
	n, err := rt2.Render(RenderContext{})
	if err != nil || n.Text != "true|hello" {
		t.Fatalf("expected open-by-default storage (true|hello), got text=%q err=%v", n.Text, err)
	}
	if _, err := os.Stat(filepath.Join(noPermDir, storageFileName)); err != nil {
		t.Fatalf("expected plugin-scoped storage file created: %v", err)
	}
	ar, err := rt2.HandleAction(ActionEvent{Action: "win"})
	if err != nil || ar.Toast != "true|true|true" || openedWinID != "popup" || closedWinID != "popup" || openedURL != "https://example.com" {
		t.Fatalf("unexpected host hook results: res=%+v open=%q close=%q url=%q err=%v", ar, openedWinID, closedWinID, openedURL, err)
	}
}

func TestWasmRuntimeEndToEnd(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	mgr := NewManager(pluginsDir, nil)
	mgr.RegisterRuntime(RuntimeWasm, NewWasmRuntime)

	src := filepath.Join("..", "..", "examples", "plugins", "pulse-wasm")
	if _, err := mgr.InstallFromDir(src); err != nil {
		t.Fatalf("InstallFromDir(pulse-wasm) failed: %v", err)
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	list := mgr.Plugins()
	if len(list) != 1 || list[0].LoadErr != "" || list[0].Runtime == nil {
		t.Fatalf("expected clean loaded Wasm plugin, got %+v", list)
	}
	defer mgr.CloseAll()

	rt := list[0].Runtime
	node, err := rt.Render(RenderContext{
		PluginID: list[0].Manifest.ID,
		WidgetID: "pulse_meter",
		Width:    260,
		Height:   220,
		NowUnix:  1700000000,
		Config:   map[string]string{"title": "实测波形", "bars": "10"},
	})
	if err != nil {
		t.Fatalf("Wasm Render failed: %v", err)
	}
	if !nodeContainsText(node, "实测波形") {
		t.Fatalf("expected Wasm node to include configured title, got %+v", node)
	}
	if gotBars := countCanvasDrawCmds(node); gotBars != 10 {
		t.Fatalf("expected 10 canvas draw cmds from Wasm plugin, got %d", gotBars)
	}

	res, err := rt.HandleAction(ActionEvent{
		Action: "step",
		Config: map[string]string{"phase": "0"},
	})
	if err != nil {
		t.Fatalf("Wasm HandleAction failed: %v", err)
	}
	if res.ConfigPatch["phase"] != "1" {
		t.Fatalf("expected phase patched to '1', got %+v", res)
	}
	node2, err := rt.Render(RenderContext{Width: 260, Height: 220, Config: res.ConfigPatch})
	if err != nil {
		t.Fatalf("Wasm re-render failed: %v", err)
	}
	if !nodeContainsText(node2, "#1") {
		t.Fatalf("expected updated phase text '#1', got %+v", node2)
	}
}

func nodeContainsText(n Node, sub string) bool {
	if strings.Contains(n.Text, sub) {
		return true
	}
	for _, ch := range n.Children {
		if nodeContainsText(ch, sub) {
			return true
		}
	}
	return false
}

func countCanvasDrawCmds(n Node) int {
	total := len(n.Draw)
	for _, ch := range n.Children {
		total += countCanvasDrawCmds(ch)
	}
	return total
}

func TestJSRuntimeSlowHTTPDoesNotTriggerCPUTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(350 * time.Millisecond)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "main.js"), []byte(`
		module.exports = {
			render: function() { return { type: "text", text: "ok" }; },
			onAction: function(ev) {
				var resp = host.httpGet(ev.payload);
				return { toast: resp.status + ":" + resp.body };
			}
		};
	`), 0o644)
	plug := &LoadedPlugin{
		Manifest: Manifest{ID: "slow.http", Name: "SlowHTTP", Version: "1", Runtime: RuntimeJS, Entry: "main.js"},
		Dir:      dir,
		Enabled:  true,
	}
	rt, err := NewJSRuntime(plug)
	if err != nil {
		t.Fatalf("NewJSRuntime failed: %v", err)
	}
	defer rt.Close()
	res, err := rt.HandleAction(ActionEvent{Action: "fetch", Payload: srv.URL})
	if err != nil {
		t.Fatalf("expected slow HTTP (>250ms) to succeed without CPU timeout, got: %v", err)
	}
	if res.Toast != `200:{"ok":true}` {
		t.Fatalf("unexpected toast: %q", res.Toast)
	}
}
