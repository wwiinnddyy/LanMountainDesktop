package app

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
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

func TestVoiceHubAndClassworksEndToEnd(t *testing.T) {
	var savedBoard string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/songs/public" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[{"playDate":"2026-12-22","sequence":1,"song":{"title":"晴天","artist":"周杰伦","requester":"小李","voteCount":42}}]`))
		case r.URL.Path == "/apps/auth/token" && r.Method == http.MethodPost:
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["namespace"] != "class-1" || req["password"] != "secret" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"token":"tok-demo-123"}`))
		case strings.HasPrefix(r.URL.Path, "/kv/classworks-data-") && r.Method == http.MethodGet:
			if r.Header.Get("x-app-token") != "tok-demo-123" {
				http.Error(w, "missing token", http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"value":"{\"attendance\":{\"present\":42},\"homework\":{\"数学\":{\"content\":\"练习册 P12\"}}}"}`))
		case strings.HasPrefix(r.URL.Path, "/kv/classworks-data-") && r.Method == http.MethodPost:
			if r.Header.Get("x-app-token") != "tok-demo-123" {
				http.Error(w, "missing token", http.StatusForbidden)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			b, _ := json.Marshal(body)
			savedBoard = string(b)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	plugRoot := t.TempDir()
	mgr := plugin.NewManager(plugRoot, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	for _, dir := range []string{"voicehub", "classworks"} {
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

	// 1. VoiceHub: fetch public schedule + render widget + song detail window.
	pVH := byID["com.voicehub.landesktop"]
	rVH, err := pVH.Runtime.HandleAction(plugin.ActionEvent{
		WidgetID: "voicehub_playlist",
		Action:   "refresh",
		Config:   map[string]string{"apiUrl": srv.URL + "/api/songs/public"},
	})
	if err != nil || !rVH.RefreshWidgets || !strings.Contains(rVH.Toast, "1") {
		t.Fatalf("voicehub refresh failed: res=%+v err=%v", rVH, err)
	}
	vhNode, err := pVH.Runtime.Render(plugin.RenderContext{
		PluginID: pVH.Manifest.ID, WidgetID: "voicehub_playlist", Width: 320, Height: 420,
	})
	if err != nil || !strings.Contains(nodeTextDump(vhNode), "晴天") || !strings.Contains(nodeTextDump(vhNode), "小李") {
		t.Fatalf("unexpected voicehub widget render: err=%v text=%q", err, nodeTextDump(vhNode))
	}
	openSong, err := pVH.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "voicehub_playlist", Action: "open_song", Payload: "0"})
	if err != nil || openSong.OpenWindow == nil || openSong.OpenWindow.Config["title"] != "晴天" {
		t.Fatalf("unexpected open_song result: %+v err=%v", openSong, err)
	}

	// 2. Classworks: login via POST, verify password is NOT saved to storage, fetch string-wrapped KV, save edit via POST.
	pCW := byID["com.lanmountain.classworks"]
	cwWin := pCW.Runtime.(plugin.WindowRuntime)
	loginRes, err := cwWin.HandleWindowAction(plugin.WindowActionEvent{
		WindowID: "cw_auth",
		Action:   "login",
		Inputs: map[string]string{
			"namespace": "class-1",
			"password":  "secret",
			"appId":     "demo-app",
			"baseUrl":   srv.URL,
		},
	})
	if err != nil || !loginRes.RefreshWidgets || loginRes.CloseWindow != "cw_auth" || !strings.Contains(loginRes.Toast, "1") {
		t.Fatalf("classworks login failed: res=%+v err=%v", loginRes, err)
	}

	// Verify plaintext password is never persisted in plugin .storage.json.
	storeRaw, err := os.ReadFile(filepath.Join(pCW.Dir, ".storage.json"))
	if err != nil {
		t.Fatalf("expected classworks .storage.json created: %v", err)
	}
	if strings.Contains(string(storeRaw), `"secret"`) {
		t.Fatal("security bug: plaintext password must NOT be persisted in .storage.json")
	}

	cwNode, err := pCW.Runtime.Render(plugin.RenderContext{
		PluginID: pCW.Manifest.ID, WidgetID: "homework_board", Width: 320, Height: 420,
	})
	if err != nil || !strings.Contains(nodeTextDump(cwNode), "数学") || !strings.Contains(nodeTextDump(cwNode), "练习册 P12") {
		t.Fatalf("unexpected classworks board render: err=%v text=%q", err, nodeTextDump(cwNode))
	}

	saveRes, err := cwWin.HandleWindowAction(plugin.WindowActionEvent{
		WindowID: "cw_edit",
		Action:   "save_hw",
		Inputs:   map[string]string{"subject": "英语", "content": "背诵 Unit 3"},
	})
	if err != nil || !strings.Contains(saveRes.Toast, "云端") || !strings.Contains(savedBoard, "Unit 3") || !strings.Contains(savedBoard, "attendance") {
		t.Fatalf("classworks save_hw failed or dropped attendance: res=%+v saved=%q err=%v", saveRes, savedBoard, err)
	}

	// Verify one-stop WebView login window opens targeting zerocat.dev/oauth.
	openAuth, err := pCW.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "homework_board", Action: "open_auth"})
	if err != nil || openAuth.OpenWindow == nil || openAuth.OpenWindow.ID != "cw_auth" {
		t.Fatalf("expected cw_auth window request, got: %+v err=%v", openAuth, err)
	}
	authNode, err := cwWin.RenderWindow(plugin.WindowContext{
		PluginID: pCW.Manifest.ID,
		WindowID: "cw_auth",
		Width:    680,
		Height:   540,
		Config:   openAuth.OpenWindow.Config,
	})
	if err != nil || !hasWebViewURL(authNode, "https://zerocat.dev/oauth") {
		t.Fatalf("expected embedded WebView for https://zerocat.dev/oauth in cw_auth, err=%v", err)
	}
}

func TestFileHelperWebViewPluginEndToEnd(t *testing.T) {
	plugRoot := t.TempDir()
	var reloadedTarget string
	var openedDownloads bool

	mgr := plugin.NewManager(plugRoot, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	mgr.SetHostHooks(plugin.HostHooks{
		ReloadWebView: func(_, target string) { reloadedTarget = target },
		OpenDownloads: func() { openedDownloads = true },
	})
	if _, err := mgr.InstallFromDir(filepath.Join("..", "..", "examples", "plugins", "filehelper")); err != nil {
		t.Fatalf("InstallFromDir(filehelper) failed: %v", err)
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	defer mgr.CloseAll()

	p := mgr.Plugins()[0]
	if p.Runtime == nil {
		t.Fatalf("filehelper failed to load: %s", p.LoadErr)
	}

	// Widget returns unmodified WeChat FileHelper webview node.
	node, err := p.Runtime.Render(plugin.RenderContext{
		PluginID: p.Manifest.ID, WidgetID: "filehelper_web", Width: 420, Height: 420,
	})
	if err != nil {
		t.Fatalf("render filehelper_web failed: %v", err)
	}
	if !hasWebViewURL(node, "https://filehelper.weixin.qq.com/") {
		t.Fatalf("expected webview node targeting https://filehelper.weixin.qq.com/, got: %+v", node)
	}

	// Actions trigger reloadWebView, openDownloads, and openWindow (900x680 popout).
	if _, err := p.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "filehelper_web", Action: "reload_web", Payload: "filehelper_web"}); err != nil {
		t.Fatalf("reload_web failed: %v", err)
	}
	if reloadedTarget != "filehelper_web" {
		t.Fatalf("expected reloadedTarget=filehelper_web, got %q", reloadedTarget)
	}
	if _, err := p.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "filehelper_web", Action: "open_downloads"}); err != nil {
		t.Fatalf("open_downloads failed: %v", err)
	}
	if !openedDownloads {
		t.Fatal("expected openDownloads hook invoked")
	}
	openRes, err := p.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "filehelper_web", Action: "open_large"})
	if err != nil || openRes.OpenWindow == nil || openRes.OpenWindow.ID != "filehelper_large" || openRes.OpenWindow.Width != 900 {
		t.Fatalf("expected 900x680 openWindow request, got: %+v err=%v", openRes, err)
	}

	// Standalone window also embeds the exact same unmodified URL.
	winNode, err := p.Runtime.(plugin.WindowRuntime).RenderWindow(plugin.WindowContext{
		PluginID: p.Manifest.ID, WindowID: "filehelper_large", Width: 900, Height: 680,
	})
	if err != nil || !hasWebViewURL(winNode, "https://filehelper.weixin.qq.com/") {
		t.Fatalf("expected webview node inside standalone window, err=%v", err)
	}

	// Headless UI render degrades gracefully with browser open button when no OS window exists.
	a := New()
	a.Plugins = mgr
	a.registerPluginWidgets()
	a.State.Slots = nil
	a.State.Grid.Density = 6
	a.State.SetCanvasSize(1280, 680)
	if _, ok := a.State.AddWidgetSlotIn(true, plugin.WidgetKind(p.Manifest.ID, "filehelper_web"), "文件传输助手", 4, 4); !ok {
		t.Fatal("failed to place filehelper_web")
	}
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, 1280, 760)
	tt.Frame()
	if !tt.HasText("文件传输助手") || !tt.HasText("放大窗口") || !tt.HasText("下载目录") {
		t.Fatalf("expected filehelper toolbar controls on DesktopView, texts=%v", tt.Texts())
	}
}

func hasWebViewURL(n plugin.Node, want string) bool {
	if strings.EqualFold(n.Type, "webview") && n.URL == want {
		return true
	}
	for _, ch := range n.Children {
		if hasWebViewURL(ch, want) {
			return true
		}
	}
	return false
}

func TestWidgetCategoriesDistributionAndViews(t *testing.T) {
	// Verify natural category aliases normalize cleanly instead of collapsing to tools.
	cases := map[string]string{
		"clocks":     WidgetCatTime,
		"clock":      WidgetCatTime,
		"weather":    WidgetCatWeather,
		"schedule":   WidgetCatProductivity,
		"todo":       WidgetCatProductivity,
		"notes":      WidgetCatProductivity,
		"education":  WidgetCatStudy,
		"dictionary": WidgetCatStudy,
		"news":       WidgetCatInfo,
		"hot":        WidgetCatInfo,
		"music":      WidgetCatMedia,
		"radio":      WidgetCatMedia,
		"tools":      WidgetCatTools,
		"utility":    WidgetCatTools,
	}
	for raw, want := range cases {
		if got := normalizePluginCategory(raw); got != want {
			t.Fatalf("normalizePluginCategory(%q) = %q, want %q", raw, got, want)
		}
	}

	// Load every bundled example plugin manifest and verify widgets span all 7 categories.
	dirs := []string{"aod", "classworks", "filehelper", "hello-js", "hot", "pulse-wasm", "schedule", "voicehub", "word"}
	a := New()
	a.Widgets = NewWidgetRegistry()
	registerBuiltInWidgets(a.Widgets)

	plugRoot := t.TempDir()
	mgr := plugin.NewManager(plugRoot, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	mgr.RegisterRuntime(plugin.RuntimeWasm, plugin.NewWasmRuntime)
	for _, d := range dirs {
		src := filepath.Join("..", "..", "examples", "plugins", d)
		if _, err := mgr.InstallFromDir(src); err != nil {
			t.Fatalf("InstallFromDir(%s) failed: %v", d, err)
		}
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	defer mgr.CloseAll()
	a.Plugins = mgr
	a.registerPluginWidgets()

	counts := map[string]int{}
	for _, spec := range a.Widgets.List() {
		counts[spec.Category]++
	}
	wantCats := []string{
		WidgetCatTime,
		WidgetCatWeather,
		WidgetCatProductivity,
		WidgetCatStudy,
		WidgetCatInfo,
		WidgetCatMedia,
		WidgetCatTools,
	}
	for _, cid := range wantCats {
		if counts[cid] == 0 {
			t.Fatalf("expected non-empty category %q, got counts=%v", cid, counts)
		}
	}
	if counts[WidgetCatTools] >= 4 {
		t.Fatalf("too many widgets piled into tools category: counts=%v", counts)
	}

	// Render standalone Widget Library and confirm all category tabs appear.
	libTT := ui.NewTester(a.WidgetLibraryView, 760, 620)
	libTT.Frame()
	for _, want := range []string{"全部", "时间", "天气", "效率", "学习", "资讯", "影音", "工具"} {
		if !libTT.HasText(want) {
			t.Fatalf("expected category %q in WidgetLibraryView, texts=%v", want, libTT.Texts())
		}
	}

	// Render Desktop Mode with Widget Drawer open and confirm category pills appear.
	a.State.EditMode = true
	a.State.WidgetDrawerOpen = true
	a.State.WidgetDrawerClosing = false
	a.widgetDrawerExpandedSig.Set(true)
	a.syncAll()
	drTT := ui.NewTester(a.DesktopView, 1280, 760)
	drTT.Frame()
	for _, want := range []string{"时间", "天气", "效率", "学习", "资讯", "影音", "工具"} {
		if !drTT.HasText(want) {
			t.Fatalf("expected category %q in WidgetDrawer, texts=%v", want, drTT.Texts())
		}
	}

	if os.Getenv("LAN_RENDER_CAT_PREVIEW") == "1" {
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch`
		_ = os.MkdirAll(outDir, 0o755)
		savePNG := func(name string, tt *ui.Tester) {
			f, err := os.Create(filepath.Join(outDir, name))
			if err != nil {
				t.Fatalf("create %s: %v", name, err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatalf("encode %s: %v", name, err)
			}
		}
		savePNG("widget_library_cats.png", libTT)
		savePNG("widget_drawer_cats.png", drTT)
	}
}

func TestHotPluginMultiSourceAndZhihuSchema(t *testing.T) {
	plugRoot := t.TempDir()
	mgr := plugin.NewManager(plugRoot, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	if _, err := mgr.InstallFromDir(filepath.Join("..", "..", "examples", "plugins", "hot")); err != nil {
		t.Fatalf("InstallFromDir(hot) failed: %v", err)
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	defer mgr.CloseAll()

	pHot := mgr.Plugins()[0]
	if pHot.Runtime == nil {
		t.Fatalf("hot plugin failed to load: %s", pHot.LoadErr)
	}
	if pHot.Manifest.Name != "全网热榜" || pHot.Manifest.Version != "2.1.0" {
		t.Fatalf("unexpected hot manifest metadata: %+v", pHot.Manifest)
	}
	if len(pHot.Manifest.Widgets) != 3 {
		t.Fatalf("expected 3 widgets (hot_board, hot_ticker, zhihu_hot), got %d", len(pHot.Manifest.Widgets))
	}

	// Render hot_board, hot_ticker, zhihu_hot, and hot_hub window.
	boardNode, err := pHot.Runtime.Render(plugin.RenderContext{
		PluginID: pHot.Manifest.ID, WidgetID: "hot_board", Width: 420, Height: 420,
	})
	if err != nil {
		t.Fatalf("hot_board render failed: %v", err)
	}
	boardTxt := nodeTextDump(boardNode)
	for _, want := range []string{"知乎", "微博", "B站", "抖音", "百度", "聚合中心"} {
		if !strings.Contains(boardTxt, want) {
			t.Fatalf("expected %q in hot_board, got %q", want, boardTxt)
		}
	}

	tickerNode, err := pHot.Runtime.Render(plugin.RenderContext{
		PluginID: pHot.Manifest.ID, WidgetID: "hot_ticker", Width: 420, Height: 200,
	})
	if err != nil || !strings.Contains(nodeTextDump(tickerNode), "微博热搜") {
		t.Fatalf("unexpected hot_ticker render: err=%v text=%q", err, nodeTextDump(tickerNode))
	}

	wr := pHot.Runtime.(plugin.WindowRuntime)
	hubNode, err := wr.RenderWindow(plugin.WindowContext{
		PluginID: pHot.Manifest.ID, WindowID: "hot_hub", Width: 780, Height: 580, Config: map[string]string{"source": "juejin"},
	})
	if err != nil {
		t.Fatalf("hot_hub render failed: %v", err)
	}
	hubTxt := nodeTextDump(hubNode)
	for _, want := range []string{"知乎热榜", "微博热搜", "B站热搜", "B站热门", "抖音热榜", "百度热搜", "今日头条", "贴吧热议", "澎湃新闻", "腾讯热点", "掘金热榜", "少数派", "V2EX 热门"} {
		if !strings.Contains(hubTxt, want) {
			t.Fatalf("expected source %q in hot_hub window, got %q", want, hubTxt)
		}
	}

	// Verify open_hub request carries active source.
	openHub, err := pHot.Runtime.HandleAction(plugin.ActionEvent{
		WidgetID: "hot_board", Action: "open_hub", Payload: "v2ex",
	})
	if err != nil || openHub.OpenWindow == nil || openHub.OpenWindow.ID != "hot_hub" || openHub.OpenWindow.Config["source"] != "v2ex" {
		t.Fatalf("unexpected open_hub result: %+v err=%v", openHub, err)
	}

	// Verify live Zhihu hot-list-web schema (title_area.text / excerpt_area.text / metrics_area.text / link.url).
	// Run inside goja via NewJSRuntime? We can inspect the live fetch helper with an optional live env test below!
	if os.Getenv("LAN_TEST_HOT_LIVE") == "1" {
		sources := []string{"zhihu", "weibo", "bilibili", "bilibili_popular", "douyin", "baidu", "toutiao", "tieba", "thepaper", "tencent", "juejin", "sspai", "v2ex"}
		for _, sid := range sources {
			res, err := pHot.Runtime.HandleAction(plugin.ActionEvent{WidgetID: "hot_board", Action: "refresh", Payload: sid})
			if err != nil {
				t.Fatalf("live refresh(%s) error: %v", sid, err)
			}
			if !res.RefreshWidgets || !strings.Contains(res.Toast, "已更新") {
				t.Fatalf("live refresh(%s) failed: %+v", sid, res)
			}
			t.Logf("[LIVE OK] %s -> %s", sid, res.Toast)
		}
		// Render live cached hot_board and hot_hub PNGs if requested.
		a := New()
		a.Plugins = mgr
		a.registerPluginWidgets()
		a.State.Slots = nil
		a.State.Grid.Density = 6
		a.State.SetCanvasSize(1280, 680)
		_, _ = a.State.AddWidgetSlotIn(true, plugin.WidgetKind("com.lanmountain.hot", "hot_board"), "全网热榜", 4, 4)
		_, _ = a.State.AddWidgetSlotIn(true, plugin.WidgetKind("com.lanmountain.hot", "hot_ticker"), "热点速览", 4, 2)
		a.syncAll()
		tt := ui.NewTester(a.DesktopView, 1280, 760)
		tt.Frame()
		outDir := `C:\Users\lincu\.gemini\antigravity\brain\298ed353-0987-43fe-83b1-27822d058eb0\scratch`
		_ = os.MkdirAll(outDir, 0o755)
		f, _ := os.Create(filepath.Join(outDir, "hot_v2_live.png"))
		defer f.Close()
		_ = png.Encode(f, tt.Image())
	}
}
