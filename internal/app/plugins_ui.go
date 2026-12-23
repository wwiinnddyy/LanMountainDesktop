package app

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/internal/plugin"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// InitPlugins creates the plugin Manager pointing at the user plugins directory,
// scans once on startup (restart-to-apply model), and registers every enabled
// plugin widget with a ready Runtime into a.Widgets.
func (a *App) InitPlugins() {
	if a.Plugins != nil {
		return
	}
	dir, err := plugin.DefaultPluginsDir()
	if err != nil {
		a.pluginActionErr = fmt.Sprintf("无法定位插件目录：%v", err)
		return
	}
	mgr := plugin.NewManager(dir, a.State.DisabledPlugins)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	mgr.RegisterRuntime(plugin.RuntimeWasm, plugin.NewWasmRuntime)
	mgr.SetHostHooks(a.pluginHostHooks())
	mgr.SetDisabledPersistence(func(ids []string) {
		a.State.DisabledPlugins = ids
		a.State.SaveLayout()
	})
	a.Plugins = mgr
	if err := mgr.Scan(); err != nil {
		a.pluginActionErr = fmt.Sprintf("扫描插件目录失败：%v", err)
		return
	}
	a.registerPluginWidgets()
}

// registerPluginWidgets binds all loaded plugin widgets whose Runtime is active
// into the App's WidgetRegistry using the unified declarative DSL renderer.
func (a *App) registerPluginWidgets() {
	if a.Plugins == nil {
		return
	}
	for _, lp := range a.Plugins.Plugins() {
		if !lp.Enabled || lp.Runtime == nil {
			continue
		}
		p := lp
		for _, wdef := range p.Manifest.Widgets {
			wd := wdef
			kind := plugin.WidgetKind(p.Manifest.ID, wd.ID)
			variants := make([]WidgetVariant, 0, len(wd.Variants))
			for _, v := range wd.Variants {
				variants = append(variants, WidgetVariant{
					ColSpan:     v.ColSpan,
					RowSpan:     v.RowSpan,
					Label:       v.Label,
					Description: v.Description,
				})
			}
			a.RegisterWidget(&WidgetProvider{
				Spec: WidgetSpec{
					ID:           kind,
					Kind:         kind,
					Name:         wd.Name,
					Category:     normalizePluginCategory(wd.Category),
					Summary:      wd.Summary,
					Icon:           resolvePluginIcon(wd.Icon),
					Proportional:   wd.Proportional,
					RefreshSeconds: wd.RefreshSeconds,
					Variants:       variants,
				},
				IsReal: true,
				Render: func(app *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
					app.renderPluginWidget(c, t, p, wd, item, colSpan, rowSpan, cardW, cardH)
				},
				RenderSettings: func(app *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
					app.renderPluginSettingsSchema(c, t, slotID, item, wd.SettingsSchema)
				},
			})
		}
	}
}

func normalizePluginCategory(cat string) string {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case WidgetCatTime, "clock", "clocks", "calendar", "date":
		return WidgetCatTime
	case WidgetCatWeather, "climate":
		return WidgetCatWeather
	case WidgetCatProductivity, "schedule", "todo", "plan", "note", "notes", "work", "focus":
		return WidgetCatProductivity
	case WidgetCatStudy, "education", "edu", "learning", "school", "campus", "dictionary", "word", "homework":
		return WidgetCatStudy
	case WidgetCatInfo, "news", "feed", "rss", "reading", "read", "hot":
		return WidgetCatInfo
	case WidgetCatMedia, "music", "audio", "radio", "video", "entertainment", "player":
		return WidgetCatMedia
	case WidgetCatTools, "tool", "utility", "utilities", "file", "files", "comm", "social", "system", "":
		return WidgetCatTools
	default:
		return WidgetCatTools
	}
}

func uniquePluginCategoryIDs(categories []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range categories {
		id := normalizePluginCategory(raw)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func pluginManifestCategories(widgets []plugin.WidgetDef) []string {
	raw := make([]string, 0, len(widgets))
	for _, wd := range widgets {
		raw = append(raw, wd.Category)
	}
	return uniquePluginCategoryIDs(raw)
}

func marketEntryCategories(widgets []plugin.MarketWidget) []string {
	raw := make([]string, 0, len(widgets))
	for _, wd := range widgets {
		raw = append(raw, wd.Category)
	}
	return uniquePluginCategoryIDs(raw)
}

func marketEntryMatchesCategory(widgets []plugin.MarketWidget, cat string) bool {
	if cat == "" || cat == WidgetCatAll {
		return true
	}
	for _, wd := range widgets {
		if normalizePluginCategory(wd.Category) == cat {
			return true
		}
	}
	return false
}

func (a *App) findSlotIDByItemID(itemID string) string {
	for _, sl := range a.State.Slots {
		for _, it := range sl.EffectiveItems() {
			if it.ID == itemID {
				return sl.ID
			}
		}
	}
	for _, sl := range a.State.BoardSlots {
		for _, it := range sl.EffectiveItems() {
			if it.ID == itemID {
				return sl.ID
			}
		}
	}
	return ""
}

func cloneItemConfig(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func (a *App) renderPluginWidget(c *ui.Context, t tinadecui.Tokens, p *plugin.LoadedPlugin, wd plugin.WidgetDef, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	if p == nil || p.Runtime == nil {
		a.renderMissingWidgetCard(t, item)
		return
	}
	slotID := a.findSlotIDByItemID(item.ID)
	rctx := plugin.RenderContext{
		PluginID: p.Manifest.ID,
		WidgetID: wd.ID,
		SlotID:   slotID,
		ItemID:   item.ID,
		Width:    cardW,
		Height:   cardH,
		ColSpan:  colSpan,
		RowSpan:  rowSpan,
		Dark:     t.Dark,
		NowUnix:  time.Now().Unix(),
		Config:   cloneItemConfig(item.Config),
	}
	rootNode, err := p.Runtime.Render(rctx)
	if err != nil {
		ui.Column().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(12),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(6),
			)).
			Children(func() {
				ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(18), s.TextColor(t.Warning)))
				ui.Text(wd.Name).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
				ui.Text("插件渲染出错").Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted), s.SingleLine(true)))
			})
		return
	}
	root := ui.Column().Style(s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Overflow(s.Clip),
	))
	root.Children(func() {
		a.renderPluginNodeWithWin(c, t, slotID, wd.ID, &item, p, nil, rootNode)
	})
}

func (a *App) dispatchPluginAction(c *ui.Context, slotID, widgetID string, item grid.StackItem, p *plugin.LoadedPlugin, action, payload string) {
	if p == nil || p.Runtime == nil || action == "" {
		return
	}
	res, err := p.Runtime.HandleAction(plugin.ActionEvent{
		WidgetID: widgetID,
		SlotID:   slotID,
		ItemID:   item.ID,
		Action:   action,
		Payload:  payload,
		Config:   cloneItemConfig(item.Config),
	})
	if err != nil {
		if c != nil {
			c.Toast(fmt.Sprintf("插件操作失败：%v", err))
		}
		return
	}
	if len(res.ConfigPatch) > 0 && slotID != "" {
		a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
			if it.Config == nil {
				it.Config = map[string]string{}
			}
			for k, v := range res.ConfigPatch {
				if v == "" {
					delete(it.Config, k)
				} else {
					it.Config[k] = v
				}
			}
		})
	} else if res.RefreshWidgets {
		a.refreshAllSlotsForPlugin(p.Manifest.ID)
	} else if slotID != "" {
		// Still refresh this single card in case the plugin mutated internal state or host.storage.
		a.bumpSlotConfig(slotID)
	}
	if res.OpenWindow != nil {
		a.openPluginWindow(p, *res.OpenWindow)
	}
	if res.CloseWindow != "" {
		a.closePluginWindow(p.Manifest.ID, res.CloseWindow)
	}
	if res.Toast != "" && c != nil {
		c.Toast(res.Toast)
	}
}

func (a *App) renderPluginNodeWithWin(c *ui.Context, t tinadecui.Tokens, slotID, widgetID string, itemPtr *grid.StackItem, p *plugin.LoadedPlugin, winState *pluginWindowState, n plugin.Node) {
	var item grid.StackItem
	if itemPtr != nil {
		item = *itemPtr
	}
	dispatch := func(act, pay string) {
		if winState != nil {
			a.dispatchPluginWindowAction(c, p, winState, act, pay)
			return
		}
		a.dispatchPluginAction(c, slotID, widgetID, item, p, act, pay)
	}
	st := n.Style
	switch strings.ToLower(strings.TrimSpace(n.Type)) {
	case "row":
		el := ui.Row().Style(applyPluginBoxStyle(t, st, true))
		el.Children(func() {
			for _, ch := range n.Children {
				a.renderPluginNodeWithWin(c, t, slotID, widgetID, itemPtr, p, winState, ch)
			}
		})
	case "column":
		el := ui.Column().Style(applyPluginBoxStyle(t, st, false))
		el.Children(func() {
			for _, ch := range n.Children {
				a.renderPluginNodeWithWin(c, t, slotID, widgetID, itemPtr, p, winState, ch)
			}
		})
	case "box":
		el := ui.Box().Style(applyPluginBoxStyle(t, st, false))
		el.Children(func() {
			for _, ch := range n.Children {
				a.renderPluginNodeWithWin(c, t, slotID, widgetID, itemPtr, p, winState, ch)
			}
		})
	case "spacer":
		grow := st.Grow
		if grow <= 0 && st.Width <= 0 && st.Height <= 0 {
			grow = 1
		}
		attrs := []s.Attr{s.Grow(grow)}
		if st.Width > 0 {
			attrs = append(attrs, s.Width(st.Width))
		}
		if st.Height > 0 {
			attrs = append(attrs, s.Height(st.Height))
		}
		ui.Box().IgnoreInput(true).Style(s.Of(attrs...))
	case "divider":
		fg := resolvePluginColor(t, st.Color, t.BorderDefault.Alpha(0.7))
		h := st.Height
		if h <= 0 {
			h = 1
		}
		ui.Box().IgnoreInput(true).Style(s.Of(
			s.Width(s.Fill),
			s.Height(h),
			s.Background(fg),
			s.Shrink(0),
		))
	case "text":
		fg := resolvePluginColor(t, st.Color, t.TextPrimary)
		fs := st.FontSize
		if fs <= 0 {
			fs = t.Type.Compact
		}
		attrs := []s.Attr{
			s.FontSize(fs),
			s.FontWeight(resolvePluginWeight(st.FontWeight)),
			s.TextColor(fg),
			s.MinWidth(0),
		}
		if st.SingleLine {
			attrs = append(attrs, s.SingleLine(true), s.Shrink(1))
		}
		if st.Dimmed {
			attrs = append(attrs, s.Opacity(0.6))
		} else if st.Opacity > 0 {
			attrs = append(attrs, s.Opacity(st.Opacity))
		}
		ui.Text(n.Text).IgnoreInput(true).Style(s.Of(attrs...))
	case "icon":
		sz := st.Width
		if sz <= 0 {
			sz = st.Height
		}
		if sz <= 0 {
			sz = 18
		}
		fg := resolvePluginColor(t, st.Color, t.TextPrimary)
		ui.Icon(resolvePluginIcon(n.Icon)).IgnoreInput(true).Style(s.Of(
			s.Size(sz),
			s.TextColor(fg),
			s.NoShrink(true),
		))
	case "progress":
		v := max(0, min(1, n.Value))
		h := st.Height
		if h <= 0 {
			h = 6
		}
		trackBG := resolvePluginColor(t, st.Background, t.Raised)
		fillBG := resolvePluginColor(t, st.Color, t.Accent)
		radius := st.Radius
		if radius <= 0 {
			radius = h / 2
		}
		track := ui.Box().IgnoreInput(true).Style(s.Of(
			s.Width(s.Fill),
			s.Height(h),
			s.Radius(radius),
			s.Background(trackBG),
			s.Overflow(s.Clip),
		))
		track.Children(func() {
			ui.Box().IgnoreInput(true).Style(s.Of(
				s.Width(s.Percent(float32(v*100))),
				s.Height(s.Fill),
				s.Radius(radius),
				s.Background(fillBG),
			))
		})
	case "button":
		act, pay := n.Action, n.Payload
		lbl := n.Text
		ic := optionalPluginIcon(n.Icon)
		bg := resolvePluginColor(t, st.Background, t.Raised)
		fg := resolvePluginColor(t, st.Color, t.TextPrimary)
		fs := st.FontSize
		if fs <= 0 {
			fs = 11
		}
		padY := float32(4)
		padX := float32(8)
		if lbl == "" && ic != nil {
			padX = 5
		}
		if st.PaddingY > 0 {
			padY = st.PaddingY
		}
		if st.PaddingX > 0 {
			padX = st.PaddingX
		}
		rad := tinadecui.RadiusControl
		if st.Radius > 0 {
			rad = st.Radius
		}
		btn := ui.Row().
			Role(ui.RoleButton).
			Label(lbl).
			Style(s.Of(
				s.Padding(padY, padX),
				s.Gap(4),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Radius(rad),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault.Alpha(0.55)),
				s.Cursor(s.CursorPointer),
				s.NoShrink(true),
				s.Hover(s.Of(s.Background(t.Selected))),
				ui.Animate(&slotMicroTransition),
			)).
			OnClick(func() {
				dispatch(act, pay)
			})
		btn.Children(func() {
			if ic != nil {
				icSize := float32(12)
				if lbl == "" {
					icSize = 13
				}
				ui.Icon(ic).Style(s.Of(s.Size(icSize), s.TextColor(fg), s.NoShrink(true)))
			}
			if lbl != "" {
				ui.Text(lbl).Style(s.Of(
					s.FontSize(fs),
					s.FontWeight(s.Medium),
					s.TextColor(fg),
					s.SingleLine(true),
				))
			}
		})
	case "checkbox":
		act, pay := n.Action, n.Payload
		checked := n.Checked
		row := ui.Row().
			Role(ui.RoleCheckBox).
			Label(n.Text).
			Style(s.Of(
				s.Gap(8),
				s.Align(s.Center),
				s.Padding(3, 0),
				s.Cursor(s.CursorPointer),
			)).
			OnClick(func() {
				nextPay := pay
				if nextPay == "" {
					nextPay = strconv.FormatBool(!checked)
				}
				dispatch(act, nextPay)
			})
		row.Children(func() {
			boxBG := s.Transparent
			boxBorder := t.BorderDefault
			if checked {
				boxBG = t.Accent
				boxBorder = t.Accent
			}
			ui.Box().
				Style(s.Of(
					s.Size(16),
					s.Radius(4),
					s.Background(boxBG),
					s.BorderWidth(1.5),
					s.BorderColor(boxBorder),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				)).
				Children(func() {
					if checked {
						ck := s.RGB(255, 255, 255)
						if t.Dark {
							ck = s.RGB(18, 18, 22)
						}
						ui.Icon(tinadecui.IconCheck).Style(s.Of(s.Size(11), s.TextColor(ck)))
					}
				})
			fg := t.TextPrimary
			if st.Dimmed || checked {
				fg = t.TextMuted
			}
			ui.Text(n.Text).Style(s.Of(
				s.FontSize(t.Type.Compact),
				s.TextColor(fg),
			))
		})
	case "input":
		fieldKey := strings.TrimSpace(n.Action)
		if fieldKey == "" {
			fieldKey = "input"
		}
		var sig *ui.Signal[string]
		if winState != nil {
			sig = winState.inputSig(fieldKey, n.Text)
		} else {
			sig = ui.NewSignal(n.Text)
		}
		h := st.Height
		if h <= 0 {
			h = 34
		}
		rad := st.Radius
		if rad <= 0 {
			rad = tinadecui.RadiusControlMD
		}
		bg := resolvePluginColor(t, st.Background, t.Raised.Alpha(0.78))
		bd := resolvePluginColor(t, st.BorderColor, t.BorderDefault)
		fg := resolvePluginColor(t, st.Color, t.TextPrimary)
		fs := st.FontSize
		if fs <= 0 {
			fs = t.Type.Compact
		}
		inp := ui.TextInput(sig).Placeholder(n.Placeholder)
		if n.Action != "" {
			act := n.Action
			inp.OnSubmit(func() {
				dispatch(act+"_submit", sig.Peek())
			})
		}
		inp.Style(s.Of(
			s.Width(s.Fill),
			s.Height(h),
			s.Padding(0, 10),
			s.Radius(rad),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(bd),
			s.FontSize(fs),
			s.TextColor(fg),
		))
	case "webview":
		a.renderPluginWebViewNode(c, t, slotID, widgetID, p, winState, n)
	case "canvas":
		cmds := n.Draw
		attrs := applyPluginBoxStyle(t, st, false)
		canvas := ui.Box().IgnoreInput(true).Style(attrs)
		canvas.Draw(func(painter *ui.Painter, r ui.Rect) {
			renderPluginDrawCmds(painter, r, t, cmds)
		})
	}
}

func applyPluginBoxStyle(t tinadecui.Tokens, st plugin.NodeStyle, isRow bool) s.Attr {
	attrs := make([]s.Attr, 0, 16)
	if st.Width > 0 {
		attrs = append(attrs, s.Width(st.Width))
	} else if !isRow {
		attrs = append(attrs, s.Width(s.Fill))
	} else if st.Justify == "between" || st.Justify == "space-between" {
		attrs = append(attrs, s.Width(s.Fill))
	}
	if isRow {
		attrs = append(attrs, s.MinWidth(0))
	}
	if st.Height > 0 {
		attrs = append(attrs, s.Height(st.Height))
	}
	if st.Grow > 0 {
		attrs = append(attrs, s.Grow(st.Grow))
	}
	if st.Padding > 0 {
		attrs = append(attrs, s.Padding(st.Padding))
	} else if st.PaddingX > 0 || st.PaddingY > 0 {
		attrs = append(attrs, s.Padding(st.PaddingY, st.PaddingX))
	}
	if st.Gap > 0 {
		attrs = append(attrs, s.Gap(st.Gap))
	}
	if st.Radius > 0 {
		attrs = append(attrs, s.Radius(st.Radius))
	}
	if st.Background != "" {
		attrs = append(attrs, s.Background(resolvePluginColor(t, st.Background, s.Transparent)))
	}
	if st.BorderWidth > 0 {
		attrs = append(attrs,
			s.BorderWidth(st.BorderWidth),
			s.BorderColor(resolvePluginColor(t, st.BorderColor, t.BorderCard)),
		)
	}
	if st.Align != "" {
		attrs = append(attrs, s.Align(resolvePluginAlign(st.Align)))
	}
	if st.Justify != "" {
		attrs = append(attrs, s.Justify(resolvePluginJustify(st.Justify)))
	}
	if st.Dimmed {
		attrs = append(attrs, s.Opacity(0.58))
	} else if st.Opacity > 0 {
		attrs = append(attrs, s.Opacity(st.Opacity))
	}
	return s.Of(attrs...)
}

func renderPluginDrawCmds(p *ui.Painter, bounds ui.Rect, t tinadecui.Tokens, cmds []plugin.DrawCmd) {
	for _, cmd := range cmds {
		col := resolvePluginColor(t, cmd.Color, t.Accent)
		sw := cmd.StrokeWidth
		if sw <= 0 {
			sw = 1.5
		}
		switch cmd.Op {
		case "fillRect":
			p.Fill(ui.Rect{X: bounds.X + cmd.X, Y: bounds.Y + cmd.Y, W: cmd.W, H: cmd.H}, col, cmd.Radius)
		case "rect":
			p.Border(ui.Rect{X: bounds.X + cmd.X, Y: bounds.Y + cmd.Y, W: cmd.W, H: cmd.H}, col, sw, cmd.Radius)
		case "dashedRect":
			p.StrokeDashed(ui.Rect{X: bounds.X + cmd.X, Y: bounds.Y + cmd.Y, W: cmd.W, H: cmd.H}, col, cmd.Radius, sw)
		case "fillCircle":
			if cmd.R > 0 {
				var path ui.Path
				path.Circle(bounds.X+cmd.X, bounds.Y+cmd.Y, cmd.R)
				p.FillPath(&path, col)
			}
		case "circle":
			if cmd.R > 0 {
				var path ui.Path
				path.Circle(bounds.X+cmd.X, bounds.Y+cmd.Y, cmd.R)
				p.StrokePath(&path, sw, col)
			}
		case "line":
			p.Line(bounds.X+cmd.X, bounds.Y+cmd.Y, bounds.X+cmd.X2, bounds.Y+cmd.Y2, sw, col)
		}
	}
}

func resolvePluginColor(t tinadecui.Tokens, tok string, fallback s.Color) s.Color {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "":
		return fallback
	case "primary":
		return t.TextPrimary
	case "secondary":
		return t.TextSecondary
	case "muted":
		return t.TextMuted
	case "accent":
		return t.Accent
	case "panel":
		return t.Panel
	case "raised":
		return t.Raised
	case "border":
		return t.BorderDefault
	case "danger":
		return t.Danger
	case "warning":
		return t.Warning
	case "success":
		return t.Success
	case "transparent":
		return s.Transparent
	}
	if parsed, err := s.ParseHex(strings.TrimSpace(tok)); err == nil {
		return parsed
	}
	return fallback
}

func resolvePluginWeight(w string) s.Weight {
	switch strings.ToLower(strings.TrimSpace(w)) {
	case "bold":
		return s.Bold
	case "semibold":
		return s.Semibold
	case "medium":
		return s.Medium
	default:
		return s.Regular
	}
}

func resolvePluginAlign(a string) s.Alignment {
	switch strings.ToLower(strings.TrimSpace(a)) {
	case "center":
		return s.Center
	case "end":
		return s.End
	case "stretch":
		return s.Stretch
	default:
		return s.Start
	}
}

func resolvePluginJustify(j string) s.Alignment {
	switch strings.ToLower(strings.TrimSpace(j)) {
	case "center":
		return s.Center
	case "end":
		return s.End
	case "between", "space-between":
		return s.SpaceBetween
	default:
		return s.Start
	}
}

var (
	iconPluginVideo       = tinadecui.ParseIcon(`<rect width="14" height="10" x="2" y="7" rx="2"/><polygon points="22 7 16 12 22 17 22 7"/>`)
	iconPluginPlay        = tinadecui.ParseIcon(`<polygon points="6 4 20 12 6 20 6 4"/>`)
	iconPluginGlobe       = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>`)
	iconPluginZap         = tinadecui.ParseIcon(`<polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>`)
	iconPluginSwap        = tinadecui.ParseIcon(`<path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/>`)
	iconPluginHash        = tinadecui.ParseIcon(`<line x1="4" x2="20" y1="9" y2="9"/><line x1="4" x2="20" y1="15" y2="15"/><line x1="10" x2="8" y1="3" y2="21"/><line x1="16" x2="14" y1="3" y2="21"/>`)
	iconPluginTrending    = tinadecui.ParseIcon(`<polyline points="22 7 13.5 15.5 8.5 10.5 2 17"/><polyline points="16 7 22 7 22 13"/>`)
	iconPluginRadio       = tinadecui.ParseIcon(`<path d="M4.9 19.1C1 15.2 1 8.8 4.9 4.9"/><path d="M7.8 16.2c-2.3-2.3-2.3-6.1 0-8.5"/><circle cx="12" cy="12" r="2"/><path d="M16.2 7.8c2.3 2.3 2.3 6.1 0 8.5"/><path d="M19.1 4.9C23 8.8 23 15.1 19.1 19"/>`)
	iconPluginSend        = tinadecui.ParseIcon(`<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>`)
	iconPluginSave        = tinadecui.ParseIcon(`<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>`)
	iconPluginEraser      = tinadecui.ParseIcon(`<path d="m7 21-4.3-4.3c-1-1-1-2.5 0-3.4l9.6-9.6c1-1 2.5-1 3.4 0l5.6 5.6c1 1 1 2.5 0 3.4L13 21"/><path d="M22 21H7"/><path d="m5 11 9 9"/>`)
	iconPluginHighlighter = tinadecui.ParseIcon(`<path d="m9 11-6 6v3h9l3-3"/><path d="m22 12-4.6 4.6a2 2 0 0 1-2.8 0l-5.2-5.2a2 2 0 0 1 0-2.8L14 4"/>`)
	iconPluginLogin       = tinadecui.ParseIcon(`<path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4"/><polyline points="10 17 15 12 10 7"/><line x1="15" x2="3" y1="12" y2="12"/>`)
	iconPluginLogout      = tinadecui.ParseIcon(`<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" x2="9" y1="12" y2="12"/>`)
	iconPluginHome        = tinadecui.ParseIcon(`<path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><polyline points="9 22 9 12 15 12 15 22"/>`)
	iconPluginGraduation  = tinadecui.ParseIcon(`<path d="M22 10v6M2 10l10-5 10 5-10 5z"/><path d="M6 12v5c3 3 9 3 12 0v-5"/>`)
	iconPluginKey         = tinadecui.ParseIcon(`<circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6"/><path d="m15.5 7.5 3 3L22 7l-3-3"/>`)
	iconPluginRotateCw    = tinadecui.ParseIcon(`<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>`)
)

func renderIconPill(c *ui.Context, icon *ui.SVG, label string, active bool, onClick func()) {
	t := tinadecui.CurrentTokens(c)
	bg := t.Raised
	fg := t.TextSecondary
	borderCol := t.BorderDefault.Alpha(0.55)
	if active {
		bg = t.Accent
		fg = t.AccentText
		borderCol = t.Accent
	}
	pill := ui.Row().
		Role(ui.RoleButton).
		Label(label).
		Style(s.Of(
			s.Padding(4, 10),
			s.Gap(5),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Radius(999),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(borderCol),
			s.Cursor(s.CursorPointer),
			s.NoShrink(true),
			s.Hover(s.Of(s.Background(t.Selected))),
			ui.Animate(&slotMicroTransition),
		)).
		OnClick(onClick)
	if active {
		pill.Style(s.Hover(s.Of(s.Background(t.Accent))))
	}
	pill.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Of(s.Size(12.5), s.TextColor(fg), s.NoShrink(true)))
		}
		ui.Text(label).Style(s.Of(
			s.FontSize(t.Type.Meta),
			s.FontWeight(s.Medium),
			s.TextColor(fg),
			s.SingleLine(true),
		))
	})
}

func optionalPluginIcon(name string) *ui.SVG {
	if strings.TrimSpace(name) == "" {
		return nil
	}
	return resolvePluginIcon(name)
}

func resolvePluginIcon(name string) *ui.SVG {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "clock", "time":
		return tinadecui.IconClock
	case "sun":
		return tinadecui.IconSun
	case "moon":
		return tinadecui.IconMoon
	case "cloud", "weather":
		return tinadecui.IconCloud
	case "sparkles":
		return tinadecui.IconSparkles
	case "layers", "stack":
		return tinadecui.IconLayers
	case "check", "done":
		return tinadecui.IconCheck
	case "checksquare", "check_square", "checkcircle", "todo", "task":
		return tinadecui.IconCheckSquare
	case "settings", "gear":
		return tinadecui.IconSettings
	case "sliders":
		return tinadecui.IconSliders
	case "code":
		return tinadecui.IconCode
	case "activity", "pulse", "wave":
		return tinadecui.IconActivity
	case "terminal":
		return tinadecui.IconTerminal
	case "refresh", "sync":
		return tinadecui.IconRefresh
	case "undo":
		return tinadecui.IconUndo
	case "rotate", "reset":
		return iconPluginRotateCw
	case "folder":
		return tinadecui.IconFolder
	case "file", "doc", "article":
		return tinadecui.IconFileText
	case "search":
		return tinadecui.IconSearch
	case "plus", "add":
		return tinadecui.IconPlus
	case "minus":
		return tinadecui.IconMinus
	case "close", "x", "cancel":
		return tinadecui.IconClose
	case "trash", "delete", "clear":
		return tinadecui.IconTrash
	case "edit", "pen", "pencil":
		return tinadecui.IconEdit
	case "highlighter":
		return iconPluginHighlighter
	case "eraser":
		return iconPluginEraser
	case "download":
		return tinadecui.IconDownload
	case "upload":
		return tinadecui.IconUpload
	case "external", "open":
		return tinadecui.IconExternalLink
	case "expand", "fullscreen", "window", "maximize":
		return tinadecui.IconFocusLayer
	case "link":
		return tinadecui.IconLink
	case "eye", "detail", "view":
		return tinadecui.IconEye
	case "copy":
		return tinadecui.IconCopy
	case "flame", "fire", "hot":
		return tinadecui.IconFlame
	case "trending", "trend":
		return iconPluginTrending
	case "message", "chat", "comment", "discuss":
		return tinadecui.IconMessage
	case "heart", "like":
		return tinadecui.IconHeart
	case "bookmark", "save":
		return tinadecui.IconBookmark
	case "tag":
		return tinadecui.IconTag
	case "grid", "hub", "more":
		return tinadecui.IconGrid
	case "list":
		return tinadecui.IconList
	case "filter":
		return tinadecui.IconFilter
	case "compass":
		return tinadecui.IconCompass
	case "image":
		return tinadecui.IconImage
	case "info":
		return tinadecui.IconInfo
	case "alert", "warning":
		return tinadecui.IconAlert
	case "user", "author":
		return tinadecui.IconUser
	case "chevronright", "next", "arrow":
		return tinadecui.IconChevronRight
	case "chevronleft", "back", "prev":
		return tinadecui.IconChevronLeft
	case "arrowleft":
		return tinadecui.IconArrowLeft
	case "video":
		return iconPluginVideo
	case "play":
		return iconPluginPlay
	case "globe", "web":
		return iconPluginGlobe
	case "zap", "bolt", "focus":
		return iconPluginZap
	case "swap", "switch", "cycle":
		return iconPluginSwap
	case "hash":
		return iconPluginHash
	case "radio":
		return iconPluginRadio
	case "send":
		return iconPluginSend
	case "floppy":
		return iconPluginSave
	case "login", "signin":
		return iconPluginLogin
	case "logout", "signout":
		return iconPluginLogout
	case "home":
		return iconPluginHome
	case "graduation", "homework", "class":
		return iconPluginGraduation
	case "key", "token":
		return iconPluginKey
	case "book", "study":
		return iconStudy
	case "music", "media":
		return iconMedia
	case "news", "newspaper":
		return iconNews
	case "calendar", "schedule", "productivity":
		return iconProductivity
	default:
		return tinadecui.IconPackage
	}
}

func (a *App) pluginTextSig(key, initial string) *ui.Signal[string] {
	if a.pluginTextSigs == nil {
		a.pluginTextSigs = map[string]*ui.Signal[string]{}
	}
	sig, ok := a.pluginTextSigs[key]
	if !ok {
		sig = ui.NewSignal(initial)
		a.pluginTextSigs[key] = sig
	}
	return sig
}

// renderPluginSettingsSchema auto-generates native TinadecUI settings controls
// in the standalone Widget Settings window from a plugin's manifest settingsSchema.
func (a *App) renderPluginSettingsSchema(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem, schema []plugin.SettingField) {
	if len(schema) == 0 {
		renderIconSection(c, tinadecui.IconSettings, "插件参数", "此插件组件未声明可配置参数", nil, func() {
			ui.Text("无需额外配置，已可直接在桌面使用。").Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
		})
		return
	}

	renderIconSection(c, tinadecui.IconSliders, "组件参数", "修改后仅实时刷新当前卡片，并自动保存", nil, func() {
		for _, field := range schema {
			f := field
			val := f.Default
			if item.Config != nil {
				if v, ok := item.Config[f.Key]; ok {
					val = v
				}
			}
			switch f.Type {
			case "bool":
				checked := strings.EqualFold(val, "true") || val == "1"
				a.widgetConfigToggleRow(c, t, f.Label, f.Desc, checked, func(next bool) {
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
						if it.Config == nil {
							it.Config = map[string]string{}
						}
						it.Config[f.Key] = strconv.FormatBool(next)
					})
				})
			case "text":
				sigKey := slotID + "|" + item.ID + "|" + f.Key
				sig := a.pluginTextSig(sigKey, val)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0))).Children(func() {
					ui.Text(f.Label).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
					if f.Desc != "" {
						ui.Text(f.Desc).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
					}
					ui.TextInput(sig).
						Placeholder(f.Default).
						OnChange(func() {
							next := sig.Peek()
							a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
								if it.Config == nil {
									it.Config = map[string]string{}
								}
								it.Config[f.Key] = next
							})
						}).
						Style(s.Of(s.Width(s.Fill)))
				})
			case "number":
				minV, maxV, stepV := f.Min, f.Max, f.Step
				if maxV <= minV {
					minV, maxV = 0, 100
				}
				if stepV <= 0 {
					stepV = 1
				}
				curV, err := strconv.ParseFloat(val, 64)
				if err != nil {
					curV = minV
				}
				curV = max(minV, min(maxV, curV))
				sig := a.sliderSig("plugin:"+slotID+":"+f.Key, curV)
				setSliderIfDiff(sig, curV)
				a.renderSliderRow(c, tinadecui.IconSliders, f.Label, sig, minV, maxV, stepV,
					func(v float64) string {
						if stepV == math.Trunc(stepV) {
							return fmt.Sprintf("%.0f", math.Round(v))
						}
						return fmt.Sprintf("%.1f", v)
					},
					func(v float64) {
						formatted := fmt.Sprintf("%.0f", math.Round(v))
						if stepV != math.Trunc(stepV) {
							formatted = fmt.Sprintf("%.2f", v)
						}
						a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
							if it.Config == nil {
								it.Config = map[string]string{}
							}
							it.Config[f.Key] = formatted
						})
					},
				)
			case "select":
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(4, 0))).Children(func() {
					ui.Text(f.Label).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
					if f.Desc != "" {
						ui.Text(f.Desc).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
					}
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(8))).Children(func() {
						for _, opt := range f.Options {
							o := opt
							tinadecui.TagPill(c, o.Label, val == o.Value, func() {
								a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
									if it.Config == nil {
										it.Config = map[string]string{}
									}
									it.Config[f.Key] = o.Value
								})
							})
						}
					})
				})
			case "color":
				swatches := []string{"#3b82f6", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#64748b"}
				if len(f.Options) > 0 {
					swatches = make([]string, 0, len(f.Options))
					for _, opt := range f.Options {
						swatches = append(swatches, opt.Value)
					}
				}
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 0))).Children(func() {
					ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
						ui.Text(f.Label).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
						if f.Desc != "" {
							ui.Text(f.Desc).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
						}
					})
					ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
						for _, hx := range swatches {
							hexVal := hx
							col := resolvePluginColor(t, hexVal, t.Accent)
							active := strings.EqualFold(val, hexVal)
							bW := float32(1)
							bC := t.BorderDefault.Alpha(0.5)
							if active {
								bW = 2.5
								bC = t.TextPrimary
							}
							ui.Box().
								Role(ui.RoleButton).
								Label(hexVal).
								Style(s.Of(
									s.Size(22),
									s.Radius(11),
									s.Background(col),
									s.BorderWidth(bW),
									s.BorderColor(bC),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Of(s.Scale(1.12))),
									ui.Animate(&slotMicroTransition),
								)).
								OnClick(func() {
									a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
										if it.Config == nil {
											it.Config = map[string]string{}
										}
										it.Config[f.Key] = hexVal
									})
								})
						}
					})
				})
			}
		}
	})
}

func (a *App) pickPluginPackage(c *ui.Context) {
	if a.Plugins == nil {
		return
	}
	go func() {
		parent := a.settingsWin
		if parent == nil || parent.IsDestroyed() {
			parent = a.win
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: parent,
			Title:  "选择插件包 (.lmdpkg / .zip)",
			Filters: []mygo.FileFilter{
				{Name: "阑山插件包 (*.lmdpkg, *.zip)", Extensions: []string{"lmdpkg", "zip"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		manifest, installErr := a.Plugins.InstallFromZip(chosen)
		c.Post(func() {
			if installErr != nil {
				a.pluginActionErr = fmt.Sprintf("导入失败：%v", installErr)
				a.pluginActionInfo = ""
			} else {
				a.pluginActionErr = ""
				a.pluginActionInfo = fmt.Sprintf("已安装「%s」v%s，重启应用后生效", manifest.Name, manifest.Version)
			}
			a.bumpSettings()
		})
	}()
}

func (a *App) ensurePluginMarketQuerySig() *ui.Signal[string] {
	if a.pluginMarketQuerySig == nil {
		a.pluginMarketQuerySig = ui.NewSignal("")
	}
	return a.pluginMarketQuerySig
}

func (a *App) refreshPluginMarket() {
	if a.pluginMarketLoading {
		return
	}
	a.pluginMarketLoading = true
	a.pluginMarketErr = ""
	a.bumpSettings()

	go func() {
		idx, err := plugin.FetchMarketIndex(context.Background(), plugin.DefaultMarketIndexURL)
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.pluginMarketLoading = false
			if err != nil {
				a.pluginMarketErr = fmt.Sprintf("读取插件市场失败：%v", err)
			} else {
				a.pluginMarketIndex = idx
				a.pluginMarketErr = ""
			}
			a.bumpSettings()
		})
	}()
}

func (a *App) installFromMarket(entry plugin.MarketEntry) {
	if a.Plugins == nil || a.pluginInstallingID != "" {
		return
	}
	a.pluginInstallingID = entry.ID
	a.pluginActionErr = ""
	a.pluginActionInfo = ""
	a.bumpSettings()

	go func() {
		m, err := plugin.DownloadAndInstallMarketPlugin(context.Background(), a.Plugins, entry)
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.pluginInstallingID = ""
			if err != nil {
				a.pluginActionErr = fmt.Sprintf("安装「%s」失败：%v", entry.Name, err)
				a.pluginActionInfo = ""
			} else {
				a.pluginActionErr = ""
				a.pluginActionInfo = fmt.Sprintf("已从市场安装「%s」v%s（已通过 SHA-256 校验），重启后生效", m.Name, m.Version)
			}
			a.bumpSettings()
		})
	}()
}

func formatMarketSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// renderPluginsSettingsPage renders the dedicated 插件 management tab inside Settings.
func (a *App) renderPluginsSettingsPage(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	ui.DynamicOn(a.settingsRevSig.Get, func(int) {
		var list []*plugin.LoadedPlugin
		dir := ""
		pending := false
		if a.Plugins != nil {
			list = a.Plugins.Plugins()
			dir = a.Plugins.Dir()
			pending = a.Plugins.PendingRestart()
		}

		// Top segmented switcher: 已安装 vs 插件市场.
		tabIdx := 0
		if a.pluginSubTab == "market" {
			tabIdx = 1
		}
		ui.Row().
			Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12))).
			Children(func() {
				tinadecui.SegmentedTabsControlled(c, tabIdx, []string{i18n.T("plugins.tab.installed"), i18n.T("plugins.tab.market")}, func(next int) {
					if next == 1 {
						a.pluginSubTab = "market"
						if a.pluginMarketIndex == nil && !a.pluginMarketLoading {
							a.refreshPluginMarket()
						}
					} else {
						a.pluginSubTab = "installed"
					}
					a.bumpSettings()
				})
				if a.pluginSubTab == "market" {
					lbl := i18n.T("plugins.market.refresh")
					if a.pluginMarketLoading {
						lbl = i18n.T("common.refresh") + "…"
					}
					tinadecui.ButtonWith(c, lbl, tinadecui.ButtonOptions{
						Variant:  tinadecui.ButtonSecondary,
						Size:     tinadecui.SizeSM,
						Icon:     tinadecui.IconRefresh,
						Disabled: a.pluginMarketLoading,
						OnClick: func() {
							a.refreshPluginMarket()
						},
					})
				}
			})

		// Top pending-restart callout only when an install/toggle/uninstall occurred.
		if pending {
			banner := ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(12, 14),
					s.Gap(10),
					s.Align(s.Center),
					s.Radius(tinadecui.RadiusCard),
					s.Background(t.Warning.Alpha(0.12)),
					s.BorderWidth(1),
					s.BorderColor(t.Warning.Alpha(0.35)),
				))
			banner.Children(func() {
				ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(16), s.TextColor(t.Warning), s.NoShrink(true)))
				ui.Text(i18n.T("plugins.restart.banner")).Style(s.Of(
					s.FontSize(t.Type.Compact),
					s.FontWeight(s.Medium),
					s.TextColor(t.TextPrimary),
					s.Grow(1),
				))
			})
		}

		if a.pluginActionErr != "" {
			errBanner := ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(10, 14),
					s.Gap(8),
					s.Align(s.Center),
					s.Radius(tinadecui.RadiusCard),
					s.Background(t.Danger.Alpha(0.10)),
					s.BorderWidth(1),
					s.BorderColor(t.Danger.Alpha(0.30)),
				))
			errBanner.Children(func() {
				ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(15), s.TextColor(t.Danger), s.NoShrink(true)))
				ui.Text(a.pluginActionErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextPrimary), s.Grow(1)))
			})
		} else if a.pluginActionInfo != "" {
			okBanner := ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(10, 14),
					s.Gap(8),
					s.Align(s.Center),
					s.Radius(tinadecui.RadiusCard),
					s.Background(t.Success.Alpha(0.10)),
					s.BorderWidth(1),
					s.BorderColor(t.Success.Alpha(0.30)),
				))
			okBanner.Children(func() {
				ui.Icon(tinadecui.IconCheck).Style(s.Of(s.Size(15), s.TextColor(t.Success), s.NoShrink(true)))
				ui.Text(a.pluginActionInfo).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextPrimary), s.Grow(1)))
			})
		}

		if a.pluginSubTab == "market" {
			a.renderPluginMarketSubView(c, t, list)
			return
		}

		// Unified import & directory management card.
		renderIconSection(c, tinadecui.IconPackage, i18n.T("plugins.pkg.title"),
			i18n.T("plugins.pkg.sub"),
			func() {
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.NoShrink(true))).Children(func() {
					tinadecui.ButtonWith(c, i18n.T("plugins.import"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonPrimary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconUpload,
						OnClick: func() {
							a.pickPluginPackage(c)
						},
					})
					tinadecui.ButtonWith(c, i18n.T("plugins.openDir"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonSecondary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconFolder,
						OnClick: func() {
							if a.Plugins != nil {
								_ = a.Plugins.EnsureDir()
								go func(p string) {
									_ = mygo.Shell.OpenPath(p)
								}(a.Plugins.Dir())
							}
						},
					})
				})
			},
			func() {
				ui.Row().
					Style(s.Of(
						s.Width(s.Fill),
						s.Wrap(true),
						s.Gap(8),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
					)).
					Children(func() {
						ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
							jsTone := tinadecui.ToneNeutral
							jsLbl := i18n.T("plugins.js.missing")
							if a.Plugins != nil && a.Plugins.HasRuntime(plugin.RuntimeJS) {
								jsTone = tinadecui.ToneSuccess
								jsLbl = i18n.T("plugins.js.ready")
							}
							wasmTone := tinadecui.ToneNeutral
							wasmLbl := i18n.T("plugins.wasm.missing")
							if a.Plugins != nil && a.Plugins.HasRuntime(plugin.RuntimeWasm) {
								wasmTone = tinadecui.ToneSuccess
								wasmLbl = i18n.T("plugins.wasm.ready")
							}
							tinadecui.Badge(c, jsLbl, jsTone)
							tinadecui.Badge(c, wasmLbl, wasmTone)
						})
						if dir != "" {
							ui.Text(dir).Style(s.Of(
								s.FontSize(11),
								s.TextColor(t.TextMuted),
								s.SingleLine(true),
							))
						}
					})
			},
		)

		if len(list) == 0 {
			tinadecui.EmptyState(c, tinadecui.EmptyStateProps{
				Icon:        tinadecui.IconPackage,
				Title:       i18n.T("plugins.empty.title"),
				Description: i18n.T("plugins.empty.desc"),
				ActionLabel: i18n.T("plugins.import"),
				OnAction: func() {
					a.pickPluginPackage(c)
				},
			})
			return
		}

		for _, lp := range list {
			p := lp
			rtBadge := strings.ToUpper(p.Manifest.Runtime)
			if rtBadge == "" {
				rtBadge = "INVALID"
			}
			rtTone := tinadecui.ToneInfo
			if p.Manifest.Runtime == plugin.RuntimeWasm {
				rtTone = tinadecui.ToneSuccess
			} else if p.Manifest.Runtime == "" {
				rtTone = tinadecui.ToneDanger
			}

			card := ui.Column().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(tinadecui.Space(4)),
					s.Gap(tinadecui.Space(2)+2),
					s.Radius(tinadecui.RadiusCard),
					s.Background(t.Panel.Alpha(0.92)),
					s.BorderWidth(1),
					s.BorderColor(t.BorderCard),
				))
			tinadecui.ApplySurfaceMaterial(card, t, tinadecui.SurfaceCard)
			card.Children(func() {
				ui.Row().
					Style(s.Of(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(12),
					)).
					Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.Wrap(true))).Children(func() {
								ui.Text(p.Manifest.Name).Style(s.Of(
									s.FontSize(t.Type.Compact+0.5),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
								))
								if p.Manifest.Version != "" {
									ui.Text("v"+p.Manifest.Version).Style(s.Of(
										s.FontSize(t.Type.Meta),
										s.TextColor(t.TextMuted),
									))
								}
								tinadecui.Badge(c, rtBadge, rtTone)
								for _, cid := range pluginManifestCategories(p.Manifest.Widgets) {
									tinadecui.Badge(c, widgetCategoryLabel(cid), tinadecui.ToneNeutral)
								}
							})
							desc := p.Manifest.Description
							if desc == "" && p.Manifest.Author != "" {
								desc = "作者：" + p.Manifest.Author
							} else if desc != "" && p.Manifest.Author != "" {
								desc = p.Manifest.Author + " · " + desc
							}
							if desc != "" {
								ui.Text(desc).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextSecondary)))
							}
						})

						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10), s.NoShrink(true))).Children(func() {
							if p.Manifest.Runtime != "" {
								id := p.Manifest.ID
								enabled := p.Enabled
								renderSwitchPill(t, p.Manifest.Name, enabled, func() {
									if a.Plugins != nil {
										a.Plugins.SetEnabled(id, !enabled)
										a.bumpSettings()
									}
								})
							}
							id := p.Manifest.ID
							name := p.Manifest.Name
							tinadecui.ButtonWith(c, i18n.T("plugins.uninstall"), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonGhost,
								Size:    tinadecui.SizeSM,
								Icon:    tinadecui.IconTrash,
								OnClick: func() {
									if a.Plugins == nil {
										return
									}
									if err := a.Plugins.Uninstall(id); err != nil {
										a.pluginActionErr = fmt.Sprintf("卸载「%s」失败：%v", name, err)
										a.pluginActionInfo = ""
									} else {
										a.pluginActionErr = ""
										a.pluginActionInfo = fmt.Sprintf("已卸载「%s」，重启应用后完成清理", name)
									}
									a.bumpSettings()
								},
							})
						})
					})

				if len(p.Manifest.Widgets) > 0 || len(p.Manifest.Permissions) > 0 {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(6))).Children(func() {
						for _, wd := range p.Manifest.Widgets {
							tinadecui.Badge(c, "组件 · "+wd.Name, tinadecui.ToneNeutral)
						}
						for _, perm := range p.Manifest.Permissions {
							tinadecui.Badge(c, "权限 · "+perm, tinadecui.ToneNeutral)
						}
					})
				}

				if p.LoadErr != "" {
					toneColor := t.Danger
					if strings.Contains(p.LoadErr, "下一阶段") {
						toneColor = t.Accent
					}
					ui.Row().
						Style(s.Of(
							s.Width(s.Fill),
							s.Padding(8, 10),
							s.Gap(6),
							s.Align(s.Center),
							s.Radius(tinadecui.RadiusControlMD),
							s.Background(toneColor.Alpha(0.09)),
						)).
						Children(func() {
							ui.Icon(tinadecui.IconInfo).Style(s.Of(s.Size(13), s.TextColor(toneColor), s.NoShrink(true)))
							ui.Text(p.LoadErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextSecondary)))
						})
				}
			})
		}
	})
}

func (a *App) renderPluginMarketSubView(c *ui.Context, t tinadecui.Tokens, installed []*plugin.LoadedPlugin) {
	installedVer := map[string]string{}
	for _, lp := range installed {
		if lp.Manifest.ID != "" {
			installedVer[lp.Manifest.ID] = lp.Manifest.Version
		}
	}

	qSig := a.ensurePluginMarketQuerySig()
	filter := a.pluginMarketFilter
	if filter == "" {
		filter = "all"
	}
	catFilter := a.pluginMarketCategory
	if catFilter == "" {
		catFilter = WidgetCatAll
	}

	// Search, runtime filter & category filter bar card.
	renderIconSection(c, tinadecui.IconStore, i18n.T("plugins.market.title"), i18n.T("plugins.market.sub"), nil, func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.TextInput(qSig).
					Placeholder(i18n.T("plugins.market.ph")).
					Style(s.Of(s.Width(s.Fill)))
			})
			ui.Row().Style(s.Of(s.Gap(6), s.NoShrink(true))).Children(func() {
				for _, opt := range []struct {
					id, label string
					icon      *ui.SVG
				}{
					{"all", i18n.T("common.all"), tinadecui.IconGrid},
					{plugin.RuntimeJS, "JS", tinadecui.IconCode},
					{plugin.RuntimeWasm, "Wasm", iconPluginZap},
				} {
					o := opt
					renderIconPill(c, o.icon, o.label, filter == o.id, func() {
						a.pluginMarketFilter = o.id
						a.bumpSettings()
					})
				}
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center))).Children(func() {
			renderIconPill(c, tinadecui.IconGrid, i18n.T("cat.all"), catFilter == WidgetCatAll, func() {
				a.pluginMarketCategory = WidgetCatAll
				a.bumpSettings()
			})
			for _, meta := range widgetCategories() {
				m := meta
				if m.ID == WidgetCatWeather {
					continue
				}
				renderIconPill(c, m.Icon, i18n.T(m.LabelKey), catFilter == m.ID, func() {
					a.pluginMarketCategory = m.ID
					a.bumpSettings()
				})
			}
		})
	})

	if a.pluginMarketErr != "" {
		ui.Row().
			Style(s.Of(
				s.Width(s.Fill),
				s.Padding(10, 14),
				s.Gap(8),
				s.Align(s.Center),
				s.Radius(tinadecui.RadiusCard),
				s.Background(t.Danger.Alpha(0.10)),
				s.BorderWidth(1),
				s.BorderColor(t.Danger.Alpha(0.30)),
			)).
			Children(func() {
				ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(15), s.TextColor(t.Danger), s.NoShrink(true)))
				ui.Text(a.pluginMarketErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextPrimary), s.Grow(1)))
			})
	}

	if a.pluginMarketLoading && a.pluginMarketIndex == nil {
		tinadecui.EmptyState(c, tinadecui.EmptyStateProps{
			Icon:        tinadecui.IconStore,
			Title:       "正在读取官方插件市场…",
			Description: "正在同步 LanAirApp (mygo 分支) 的最新 JS / Wasm 插件索引。",
		})
		return
	}

	if a.pluginMarketIndex == nil || len(a.pluginMarketIndex.Plugins) == 0 {
		tinadecui.EmptyState(c, tinadecui.EmptyStateProps{
			Icon:        tinadecui.IconStore,
			Title:       "暂无市场插件数据",
			Description: "请点击右上角「刷新市场」获取最新官方 JS / Wasm 插件清单。",
			ActionLabel: "刷新市场",
			OnAction: func() {
				a.refreshPluginMarket()
			},
		})
		return
	}

	ui.DynamicOn(qSig.Get, func(query string) {
		q := strings.ToLower(strings.TrimSpace(query))
		matched := 0
		for _, item := range a.pluginMarketIndex.Plugins {
			entry := item
			if filter != "all" && strings.ToLower(entry.Runtime) != filter {
				continue
			}
			if !marketEntryMatchesCategory(entry.Widgets, catFilter) {
				continue
			}
			if q != "" {
				hay := strings.ToLower(entry.Name + " " + entry.Description + " " + entry.Author + " " + entry.ID + " " + strings.Join(entry.Tags, " "))
				if !strings.Contains(hay, q) {
					continue
				}
			}
			matched++
			rtTone := tinadecui.ToneInfo
			if entry.Runtime == plugin.RuntimeWasm {
				rtTone = tinadecui.ToneSuccess
			}
			instVer, hasInstalled := installedVer[entry.ID]
			isInstalling := a.pluginInstallingID == entry.ID

			card := ui.Column().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(tinadecui.Space(4)),
					s.Gap(tinadecui.Space(2)+2),
					s.Radius(tinadecui.RadiusCard),
					s.Background(t.Panel.Alpha(0.92)),
					s.BorderWidth(1),
					s.BorderColor(t.BorderCard),
				))
			tinadecui.ApplySurfaceMaterial(card, t, tinadecui.SurfaceCard)
			card.Children(func() {
				ui.Row().
					Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12))).
					Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.Wrap(true))).Children(func() {
								ui.Text(entry.Name).Style(s.Of(
									s.FontSize(t.Type.Compact+0.5),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
								))
								ui.Text("v"+entry.Version).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
								tinadecui.Badge(c, strings.ToUpper(entry.Runtime), rtTone)
								for _, cid := range marketEntryCategories(entry.Widgets) {
									tinadecui.Badge(c, widgetCategoryLabel(cid), tinadecui.ToneNeutral)
								}
								ui.Text(formatMarketSize(entry.SizeBytes)).Style(s.Of(s.FontSize(11), s.TextColor(t.TextMuted)))
							})
							desc := entry.Description
							if entry.Author != "" && desc != "" {
								desc = entry.Author + " · " + desc
							} else if entry.Author != "" {
								desc = "作者：" + entry.Author
							}
							if desc != "" {
								ui.Text(desc).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextSecondary)))
							}
						})

						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.NoShrink(true))).Children(func() {
							if isInstalling {
								tinadecui.ButtonWith(c, i18n.T("plugins.installing"), tinadecui.ButtonOptions{
									Variant:  tinadecui.ButtonSecondary,
									Size:     tinadecui.SizeSM,
									Disabled: true,
								})
							} else if hasInstalled && instVer == entry.Version {
								tinadecui.Badge(c, i18n.T("plugins.installed"), tinadecui.ToneSuccess)
							} else {
								lbl := i18n.T("plugins.install")
								if hasInstalled {
									lbl = "v" + entry.Version
								}
								tinadecui.ButtonWith(c, lbl, tinadecui.ButtonOptions{
									Variant: tinadecui.ButtonPrimary,
									Size:    tinadecui.SizeSM,
									Icon:    tinadecui.IconDownload,
									OnClick: func() {
										a.installFromMarket(entry)
									},
								})
							}
						})
					})

				if len(entry.Widgets) > 0 || len(entry.Permissions) > 0 {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(6))).Children(func() {
						for _, wd := range entry.Widgets {
							tinadecui.Badge(c, "组件 · "+wd.Name, tinadecui.ToneNeutral)
						}
						for _, perm := range entry.Permissions {
							tinadecui.Badge(c, "权限 · "+perm, tinadecui.ToneNeutral)
						}
					})
				}
			})
		}
		if matched == 0 {
			tinadecui.EmptyState(c, tinadecui.EmptyStateProps{
				Icon:        tinadecui.IconSearch,
				Title:       "没有匹配的插件",
				Description: "尝试清空搜索关键词，或切换到「全部」运行时。",
			})
		}
	})
}
