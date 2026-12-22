package app

import (
	"fmt"
	"strings"

	"github.com/LanMountain/LanMountainDesktop/internal/plugin"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pluginWindowState struct {
	key      string
	pluginID string
	windowID string
	title    string
	width    int
	height   int
	payload  string
	config   map[string]string
	inputs   map[string]*ui.Signal[string]
	revSig   *ui.Signal[int]
	win      *mygo.Window
}

func pluginWindowKey(pluginID, windowID string) string {
	id := strings.TrimSpace(windowID)
	if id == "" {
		id = "main"
	}
	return pluginID + ":" + id
}

func (a *App) pluginHostHooks() plugin.HostHooks {
	return plugin.HostHooks{
		OpenWindow: func(pluginID string, req plugin.WindowRequest) {
			mygo.RunOnMain(func() {
				defer func() { _ = recover() }()
				p := a.findLoadedPlugin(pluginID)
				if p == nil {
					return
				}
				a.openPluginWindow(p, req)
			})
		},
		CloseWindow: func(pluginID, windowID string) {
			mygo.RunOnMain(func() {
				defer func() { _ = recover() }()
				a.closePluginWindow(pluginID, windowID)
			})
		},
		OpenURL: func(rawURL string) {
			go func() { _ = mygo.Shell.OpenExternal(rawURL) }()
		},
		OpenDownloads: func() {
			openUserDownloadsDir()
		},
		ReloadWebView: func(pluginID, target string) {
			mygo.RunOnMain(func() {
				defer func() { _ = recover() }()
				a.reloadPluginWebViews(pluginID, target)
			})
		},
		RefreshWidgets: func(pluginID string) {
			mygo.RunOnMain(func() {
				defer func() { _ = recover() }()
				a.refreshAllSlotsForPlugin(pluginID)
			})
		},
	}
}

func (a *App) findLoadedPlugin(pluginID string) *plugin.LoadedPlugin {
	if a.Plugins == nil {
		return nil
	}
	for _, p := range a.Plugins.Plugins() {
		if p.Manifest.ID == pluginID {
			return p
		}
	}
	return nil
}

func (a *App) ensurePluginWindowState(p *plugin.LoadedPlugin, req plugin.WindowRequest) *pluginWindowState {
	if a.pluginWindows == nil {
		a.pluginWindows = map[string]*pluginWindowState{}
	}
	winID := strings.TrimSpace(req.ID)
	if winID == "" {
		winID = "main"
	}
	key := pluginWindowKey(p.Manifest.ID, winID)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = p.Manifest.Name
	}
	w := req.Width
	if w <= 0 {
		w = 460
	}
	h := req.Height
	if h <= 0 {
		h = 420
	}
	st, ok := a.pluginWindows[key]
	if !ok {
		st = &pluginWindowState{
			key:      key,
			pluginID: p.Manifest.ID,
			windowID: winID,
			inputs:   map[string]*ui.Signal[string]{},
			revSig:   ui.NewSignal(0),
		}
		a.pluginWindows[key] = st
	}
	st.title = title
	st.width = w
	st.height = h
	st.payload = req.Payload
	st.config = cloneItemConfig(req.Config)
	// Reset transient inputs when re-opening a closed window cleanly.
	if st.win == nil || st.win.IsDestroyed() {
		st.inputs = map[string]*ui.Signal[string]{}
	}
	st.revSig.Set(st.revSig.Peek() + 1)
	return st
}

// openPluginWindow creates or focuses a native standalone window rendered by p.
func (a *App) openPluginWindow(p *plugin.LoadedPlugin, req plugin.WindowRequest) {
	if p == nil || p.Runtime == nil {
		return
	}
	st := a.ensurePluginWindowState(p, req)
	if st.win != nil && !st.win.IsDestroyed() {
		st.win.SetTitle(st.title)
		st.win.Show()
		st.win.Focus()
		return
	}

	src := mygo.ThemeLight
	if a.State.DarkMode {
		src = mygo.ThemeDark
	}
	auxTop := a.DesktopOpen() || (a.BoardOpen() && a.State.BoardLayer == BoardLayerTop)
	vib := mygoVibrancyFor(a.State.Vibrancy)

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           st.title,
		Width:           st.width,
		Height:          st.height,
		MinWidth:        min(st.width, 320),
		MinHeight:       min(st.height, 220),
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		TitleBarHeight:  38,
		Vibrancy:        mygo.VibrancyMica,
		BackgroundColor: "light-dark(#f4f4f5, #09090b)",
		Content: ui.View(func() {
			a.renderPluginWindowView(st)
		}),
	})
	st.win = win
	win.SetVibrancy(vib)
	win.SetWindowButtonsTheme(src)
	win.SetAlwaysOnTop(auxTop)
	win.OnClosed(func() {
		a.destroyPluginWebViewsForWindow(win)
		if st.win == win {
			st.win = nil
		}
		delete(a.pluginWindows, st.key)
	})
}

func (a *App) closePluginWindow(pluginID, windowID string) {
	if a.pluginWindows == nil {
		return
	}
	target := strings.TrimSpace(windowID)
	if target == "*" {
		for k, st := range a.pluginWindows {
			if st.pluginID == pluginID {
				if st.win != nil && !st.win.IsDestroyed() {
					st.win.Close()
				}
				delete(a.pluginWindows, k)
			}
		}
		return
	}
	key := pluginWindowKey(pluginID, target)
	st, ok := a.pluginWindows[key]
	if !ok {
		return
	}
	if st.win != nil && !st.win.IsDestroyed() {
		st.win.Close()
	}
	delete(a.pluginWindows, key)
}

func (a *App) closeAllPluginWindows() {
	for k, st := range a.pluginWindows {
		if st.win != nil && !st.win.IsDestroyed() {
			st.win.Close()
		}
		delete(a.pluginWindows, k)
	}
}

func (a *App) refreshAllSlotsForPlugin(pluginID string) {
	prefix := "plugin:" + pluginID + ":"
	seen := map[string]bool{}
	bumpList := func(slots []gridSlotRef) {
		for _, sl := range slots {
			if !seen[sl.id] && strings.HasPrefix(sl.kind, prefix) {
				seen[sl.id] = true
				a.bumpSlotConfig(sl.id)
			}
		}
	}
	var refs []gridSlotRef
	for _, sl := range a.State.Slots {
		for _, it := range sl.Items {
			refs = append(refs, gridSlotRef{id: sl.ID, kind: string(it.Kind)})
		}
	}
	for _, sl := range a.State.BoardSlots {
		for _, it := range sl.Items {
			refs = append(refs, gridSlotRef{id: sl.ID, kind: string(it.Kind)})
		}
	}
	bumpList(refs)
}

type gridSlotRef struct {
	id   string
	kind string
}

func (st *pluginWindowState) inputSig(key, initial string) *ui.Signal[string] {
	if st.inputs == nil {
		st.inputs = map[string]*ui.Signal[string]{}
	}
	if sig, ok := st.inputs[key]; ok {
		return sig
	}
	sig := ui.NewSignal(initial)
	st.inputs[key] = sig
	return sig
}

func (st *pluginWindowState) snapshotInputs() map[string]string {
	if len(st.inputs) == 0 {
		return nil
	}
	out := make(map[string]string, len(st.inputs))
	for k, sig := range st.inputs {
		out[k] = sig.Peek()
	}
	return out
}

func (a *App) renderPluginWindowView(st *pluginWindowState) {
	a.ensureSignals()
	c := ui.Current()
	ui.DynamicOn(func() string {
		return fmt.Sprintf("%s|%v|%d", a.themeKeySig.Get(), c.Vibrancy().Get(), st.revSig.Get())
	}, func(string) {
		vibrant := c.Vibrancy().Peek() && a.State.Vibrancy != VibrancyOpaque
		tok := a.State.Tokens(vibrant)
		tinadecui.ApplyTheme(c, tok)
		t := tinadecui.CurrentTokens(c)
		bg := t.Panel
		if vibrant {
			bg = s.Transparent
			c.Root().Style(s.Background(s.Transparent))
		} else {
			c.Root().Style(s.Background(tok.Panel))
		}

		p := a.findLoadedPlugin(st.pluginID)
		tb := c.TitleBar().Get()
		topH := max(float32(38), tb.Height)

		ui.Column().
			Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg))).
			Children(func() {
				// Clean window header drag bar (leaves OS traffic lights/caption buttons unobstructed).
				ui.Row().
					DragWindow().
					Style(s.Of(
						s.Width(s.Fill),
						s.Height(topH),
						s.Padding(0, 14, 0, max(float32(14), tb.Left+12)),
						s.Align(s.Center),
						s.Gap(8),
						s.NoShrink(true),
					)).
					Children(func() {
						ui.Text(st.title).Style(s.Of(
							s.FontSize(t.Type.Compact),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextPrimary),
							s.MaxLines(1),
						))
						if p != nil {
							tinadecui.Badge(c, p.Manifest.Name, tinadecui.ToneNeutral)
						}
					})

				ui.Column().
					Style(s.Of(
						s.Width(s.Fill),
						s.Grow(1),
						s.Padding(4, 16, 16, 16),
						s.MinHeight(0),
					)).
					Children(func() {
						if p == nil || p.Runtime == nil {
							ui.Text("插件已卸载或未运行").Style(s.Of(s.FontSize(t.Type.Compact), s.TextColor(t.TextMuted)))
							return
						}
						wctx := plugin.WindowContext{
							PluginID: st.pluginID,
							WindowID: st.windowID,
							Title:    st.title,
							Width:    float32(max(300, st.width-32)),
							Height:   float32(max(180, st.height-int(topH)-20)),
							Dark:     t.Dark,
							NowUnix:  a.clockNow().Unix(),
							Payload:  st.payload,
							Config:   cloneItemConfig(st.config),
							Inputs:   st.snapshotInputs(),
						}
						var root plugin.Node
						var err error
						if wr, ok := p.Runtime.(plugin.WindowRuntime); ok {
							root, err = wr.RenderWindow(wctx)
						} else {
							root, err = p.Runtime.Render(plugin.RenderContext{
								PluginID: st.pluginID,
								WidgetID: st.windowID,
								Width:    wctx.Width,
								Height:   wctx.Height,
								Dark:     wctx.Dark,
								NowUnix:  wctx.NowUnix,
								Config:   wctx.Config,
							})
						}
						if err != nil {
							ui.Text(fmt.Sprintf("窗口渲染失败：%v", err)).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.Danger)))
							return
						}
						a.renderPluginNodeWithWin(c, t, "", st.windowID, nil, p, st, root)
					})
			})
	})
}

func (a *App) dispatchPluginWindowAction(c *ui.Context, p *plugin.LoadedPlugin, st *pluginWindowState, action, payload string) {
	if p == nil || p.Runtime == nil || action == "" || st == nil {
		return
	}
	ev := plugin.WindowActionEvent{
		WindowID: st.windowID,
		Action:   action,
		Payload:  payload,
		Config:   cloneItemConfig(st.config),
		Inputs:   st.snapshotInputs(),
	}
	var res plugin.ActionResult
	var err error
	if wr, ok := p.Runtime.(plugin.WindowRuntime); ok {
		res, err = wr.HandleWindowAction(ev)
	} else {
		res, err = p.Runtime.HandleAction(plugin.ActionEvent{
			WidgetID: st.windowID,
			Action:   action,
			Payload:  payload,
			Config:   ev.Config,
		})
	}
	if err != nil {
		if c != nil {
			c.Toast(fmt.Sprintf("插件窗口操作失败：%v", err))
		}
		return
	}
	if len(res.ConfigPatch) > 0 {
		if st.config == nil {
			st.config = map[string]string{}
		}
		for k, v := range res.ConfigPatch {
			if v == "" {
				delete(st.config, k)
			} else {
				st.config[k] = v
			}
		}
	}
	if res.RefreshWidgets {
		a.refreshAllSlotsForPlugin(p.Manifest.ID)
	}
	if res.OpenWindow != nil {
		a.openPluginWindow(p, *res.OpenWindow)
	}
	if res.CloseWindow != "" {
		a.closePluginWindow(p.Manifest.ID, res.CloseWindow)
	} else {
		st.revSig.Set(st.revSig.Peek() + 1)
	}
	if res.Toast != "" && c != nil {
		c.Toast(res.Toast)
	}
}
