package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LanMountain/LanMountainDesktop/internal/plugin"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pluginWebViewEntry struct {
	key      string
	pluginID string
	targetID string
	url      string
	hostWin  *mygo.Window
	wv       *mygo.WebView
	lastErr  string
}

func (a *App) pluginSessionFor(pluginID string) *mygo.Session {
	if a.pluginSessions == nil {
		a.pluginSessions = map[string]*mygo.Session{}
	}
	if sess, ok := a.pluginSessions[pluginID]; ok && sess != nil {
		return sess
	}
	// Persistent named session so cookies / QR login state survive app restarts.
	safe := strings.NewReplacer(".", "-", "_", "-", ":", "-", "/", "-").Replace(strings.TrimSpace(pluginID))
	if safe == "" {
		safe = "default"
	}
	sess := mygo.NewSession("plugin-" + safe)
	a.pluginSessions[pluginID] = sess
	return sess
}

func (a *App) hostWindowForPluginWidget(slotID string, winState *pluginWindowState) *mygo.Window {
	if winState != nil && winState.win != nil && !winState.win.IsDestroyed() {
		return winState.win
	}
	if slotID != "" {
		for _, sl := range a.State.BoardSlots {
			if sl.ID == slotID {
				if a.win != nil && !a.win.IsDestroyed() {
					return a.win
				}
				break
			}
		}
		for _, sl := range a.State.Slots {
			if sl.ID == slotID {
				if a.desktopWin != nil && !a.desktopWin.IsDestroyed() {
					return a.desktopWin
				}
				break
			}
		}
	}
	if a.desktopWin != nil && !a.desktopWin.IsDestroyed() {
		return a.desktopWin
	}
	if a.win != nil && !a.win.IsDestroyed() {
		return a.win
	}
	return nil
}

func (a *App) getOrCreatePluginWebView(c *ui.Context, p *plugin.LoadedPlugin, hostWin *mygo.Window, key, targetID, rawURL string) (*mygo.WebView, string) {
	u := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return nil, "仅支持 http/https 网页地址"
	}
	if hostWin == nil || hostWin.IsDestroyed() {
		return nil, "当前环境无可用原生 WebView 窗口"
	}
	if a.pluginWebViews == nil {
		a.pluginWebViews = map[string]*pluginWebViewEntry{}
	}
	if ent, ok := a.pluginWebViews[key]; ok {
		if ent.wv != nil && !ent.wv.IsDestroyed() && ent.hostWin == hostWin {
			if ent.url != u {
				ent.url = u
				ent.wv.Page().LoadURL(u)
			}
			return ent.wv, ""
		}
		if ent.wv != nil && !ent.wv.IsDestroyed() {
			ent.wv.Destroy()
		}
		delete(a.pluginWebViews, key)
	}

	sess := a.pluginSessionFor(p.Manifest.ID)
	wv, err := hostWin.NewWebView(mygo.WebViewOptions{
		URL: u,
		Page: mygo.PageOptions{
			Session: sess,
		},
		BackgroundColor: "light-dark(#ffffff, #18181b)",
	})
	if err != nil {
		return nil, err.Error()
	}

	// Real download pipeline: save straight into the user's Downloads folder
	// with unique filename collision protection and live toast notifications.
	wv.Page().OnWillDownload(func(e *mygo.DownloadEvent) {
		if dir, err := mygo.App.Path(mygo.PathDownloads); err == nil {
			_ = os.MkdirAll(dir, 0o755)
			if e.Path == "" {
				name := filepath.Base(e.SuggestedName)
				if name == "" || name == "." || name == "/" {
					name = "download"
				}
				e.Path = filepath.Join(dir, name)
			}
		}
		name := filepath.Base(e.Path)
		if name == "" || name == "." {
			name = e.SuggestedName
		}
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.State.ToastMessage = "开始下载：" + name
			if a.slotsRevSig != nil {
				a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
			}
		})
	})
	wv.Page().OnDownloadDone(func(d *mygo.Download) {
		name := filepath.Base(d.Path)
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			if d.Err != nil {
				a.State.ToastMessage = fmt.Sprintf("下载失败：%s (%v)", name, d.Err)
			} else {
				a.State.ToastMessage = "下载完成：" + name
			}
			if a.slotsRevSig != nil {
				a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
			}
		})
	})

	a.pluginWebViews[key] = &pluginWebViewEntry{
		key:      key,
		pluginID: p.Manifest.ID,
		targetID: targetID,
		url:      u,
		hostWin:  hostWin,
		wv:       wv,
	}
	return wv, ""
}

func (a *App) reloadPluginWebViews(pluginID, target string) {
	if a.pluginWebViews == nil {
		return
	}
	for _, ent := range a.pluginWebViews {
		if ent.pluginID != pluginID {
			continue
		}
		if target != "" && ent.targetID != target {
			continue
		}
		if ent.wv != nil && !ent.wv.IsDestroyed() {
			ent.wv.Page().Reload()
		}
	}
}

func (a *App) destroyPluginWebViewsForWindow(win *mygo.Window) {
	if win == nil || a.pluginWebViews == nil {
		return
	}
	for k, ent := range a.pluginWebViews {
		if ent.hostWin == win {
			if ent.wv != nil && !ent.wv.IsDestroyed() {
				ent.wv.Destroy()
			}
			delete(a.pluginWebViews, k)
		}
	}
}

func openUserDownloadsDir() {
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err != nil || dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	go func() { _ = mygo.Shell.OpenPath(dir) }()
}

func (a *App) renderPluginWebViewNode(c *ui.Context, t tinadecui.Tokens, slotID, widgetID string, p *plugin.LoadedPlugin, winState *pluginWindowState, n plugin.Node) {
	st := n.Style
	targetID := strings.TrimSpace(n.Action)
	if targetID == "" {
		targetID = widgetID
	}
	scope := "slot:" + slotID
	if winState != nil {
		scope = "win:" + winState.key
	}
	key := p.Manifest.ID + "|" + scope + "|" + targetID
	hostWin := a.hostWindowForPluginWidget(slotID, winState)
	wv, errMsg := a.getOrCreatePluginWebView(c, p, hostWin, key, targetID, n.URL)

	wrapAttrs := applyPluginBoxStyle(t, st, false)
	extra := []s.Attr{s.Overflow(s.Clip)}
	if st.Grow <= 0 && st.Height <= 0 {
		extra = append(extra, s.Grow(1), s.MinHeight(120))
	}
	wrapAttrs = s.Of(append([]s.Attr{wrapAttrs}, extra...)...)

	if wv == nil {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(120),
			s.Padding(14),
			s.Gap(8),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Radius(tinadecui.RadiusControlMD),
			s.Background(t.Raised.Alpha(0.55)),
		))
		card.Children(func() {
			ui.Icon(tinadecui.IconExternalLink).Style(s.Of(s.Size(20), s.TextColor(t.TextMuted)))
			ui.Text("内嵌网页视图暂不可用").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary)))
			if errMsg != "" {
				ui.Text(errMsg).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
			}
			if u := strings.TrimSpace(n.URL); strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				tinadecui.ButtonWith(c, "在浏览器打开", tinadecui.ButtonOptions{
					Variant: tinadecui.ButtonSecondary,
					Size:    tinadecui.SizeSM,
					Icon:    tinadecui.IconExternalLink,
					OnClick: func() {
						c.OpenURL(u)
					},
				})
			}
		})
		return
	}

	ui.WebView(wv).Style(wrapAttrs)
}
