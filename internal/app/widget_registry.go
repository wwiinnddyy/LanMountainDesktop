package app

import (
	"sync"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WidgetProvider defines a single pluggable desktop widget implementation.
// Built-in widgets and future external plugins (e.g. JS/Wasm/sidecar adapters)
// register identically through WidgetRegistry without modifying desktop,
// drawer, settings, or grid code.
type WidgetProvider struct {
	Spec WidgetSpec
	// LegacyKinds maps superseded persisted kind identifiers (such as
	// "markdown_note_wide") to this provider so older layout.json files
	// continue rendering seamlessly.
	LegacyKinds []string
	// IsReal reports whether this provider renders a full product widget card
	// (true) rather than a generic placeholder slot (false).
	IsReal bool
	// Render draws the widget face inside the given pixel bounding box.
	Render func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32)
	// RenderSettings draws the widget's bespoke configuration cards inside the
	// standalone Widget Settings window. Nil falls back to a concise default note.
	RenderSettings func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem)
}

// WidgetRegistry stores all registered built-in and external widget providers
// in deterministic display order with O(1) lookup by primary or legacy kind.
type WidgetRegistry struct {
	mu        sync.RWMutex
	providers []*WidgetProvider
	byKind    map[string]*WidgetProvider
}

// NewWidgetRegistry constructs an empty WidgetRegistry.
func NewWidgetRegistry() *WidgetRegistry {
	return &WidgetRegistry{
		byKind: map[string]*WidgetProvider{},
	}
}

// Register adds or replaces a widget provider keyed by p.Spec.Kind.
func (r *WidgetRegistry) Register(p *WidgetProvider) {
	if r == nil || p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKind == nil {
		r.byKind = map[string]*WidgetProvider{}
	}
	kind := p.Spec.Kind
	if old, exists := r.byKind[kind]; exists && old.Spec.Kind == kind {
		for _, lk := range old.LegacyKinds {
			delete(r.byKind, lk)
		}
		for i := range r.providers {
			if r.providers[i].Spec.Kind == kind {
				r.providers[i] = p
				break
			}
		}
	} else {
		r.providers = append(r.providers, p)
	}
	r.byKind[kind] = p
	for _, lk := range p.LegacyKinds {
		if lk != "" {
			r.byKind[lk] = p
		}
	}
}

// Unregister removes the provider with the given primary kind (and its legacy aliases).
// Existing user slots referencing that kind remain preserved in layout.json and
// degrade safely to a "组件未就绪" placeholder card.
func (r *WidgetRegistry) Unregister(kind string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byKind[kind]
	if !ok || p.Spec.Kind != kind {
		return false
	}
	delete(r.byKind, kind)
	for _, lk := range p.LegacyKinds {
		if cur, found := r.byKind[lk]; found && cur == p {
			delete(r.byKind, lk)
		}
	}
	next := r.providers[:0]
	for _, item := range r.providers {
		if item.Spec.Kind != kind {
			next = append(next, item)
		}
	}
	r.providers = next
	return true
}

// Lookup resolves a provider by primary or legacy kind identifier.
func (r *WidgetRegistry) Lookup(kind string) (*WidgetProvider, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.byKind[kind]
	return p, ok
}

// List returns the ordered catalog of registered WidgetSpecs.
func (r *WidgetRegistry) List() []WidgetSpec {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]WidgetSpec, len(r.providers))
	for i, p := range r.providers {
		out[i] = p.Spec
	}
	return out
}

// SpecByKind returns the registered WidgetSpec matching kind (including legacy aliases).
func (r *WidgetRegistry) SpecByKind(kind string) (WidgetSpec, bool) {
	p, ok := r.Lookup(kind)
	if !ok {
		return WidgetSpec{}, false
	}
	return p.Spec, true
}

// IsRealKind reports whether kind belongs to a registered real widget provider.
func (r *WidgetRegistry) IsRealKind(kind string) bool {
	p, ok := r.Lookup(kind)
	return ok && p.IsReal
}

// IsProportionalKind reports whether kind enforces locked aspect-ratio resizing.
func (r *WidgetRegistry) IsProportionalKind(kind string) bool {
	p, ok := r.Lookup(kind)
	return ok && p.Spec.Proportional
}

var (
	defaultRegistryOnce sync.Once
	defaultRegistryInst *WidgetRegistry
)

func init() {
	grid.RealKindHook = func(kind string) bool {
		return DefaultWidgetRegistry().IsRealKind(kind)
	}
	grid.ProportionalKindHook = func(kind string) bool {
		return DefaultWidgetRegistry().IsProportionalKind(kind)
	}
}

// DefaultWidgetRegistry returns the process-wide default registry pre-populated
// with every built-in 阑山桌面 widget.
func DefaultWidgetRegistry() *WidgetRegistry {
	defaultRegistryOnce.Do(func() {
		reg := NewWidgetRegistry()
		registerBuiltInWidgets(reg)
		defaultRegistryInst = reg
	})
	return defaultRegistryInst
}

// widgetRegistry returns this App instance's active widget registry.
func (a *App) widgetRegistry() *WidgetRegistry {
	if a != nil && a.Widgets != nil {
		return a.Widgets
	}
	return DefaultWidgetRegistry()
}

// RegisterWidget installs or updates a widget provider on this App and refreshes
// the Widget Library, Drawer, and affected views immediately.
func (a *App) RegisterWidget(p *WidgetProvider) {
	if p == nil {
		return
	}
	if a.Widgets == nil {
		a.Widgets = DefaultWidgetRegistry()
	}
	a.Widgets.Register(p)
	if a.widgetDrawerSig != nil {
		a.widgetDrawerSig.Set(a.widgetDrawerSig.Peek() + 1)
	}
	if a.widgetLibRevSig != nil {
		a.widgetLibRevSig.Set(a.widgetLibRevSig.Peek() + 1)
	}
	if a.slotsRevSig != nil {
		a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	}
}

// UnregisterWidget removes a widget provider from this App while safely
// preserving existing user slots as fallback placeholder cards.
func (a *App) UnregisterWidget(kind string) bool {
	if a.Widgets == nil {
		return false
	}
	ok := a.Widgets.Unregister(kind)
	if ok {
		if a.widgetDrawerSig != nil {
			a.widgetDrawerSig.Set(a.widgetDrawerSig.Peek() + 1)
		}
		if a.widgetLibRevSig != nil {
			a.widgetLibRevSig.Set(a.widgetLibRevSig.Peek() + 1)
		}
		if a.slotsRevSig != nil {
			a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
		}
	}
	return ok
}

// renderMissingWidgetCard gracefully degrades slots referencing an uninstalled
// or disabled plugin widget without losing saved layout or config data.
func (a *App) renderMissingWidgetCard(t tinadecui.Tokens, item grid.StackItem) {
	title := item.Label
	if title == "" {
		title = "组件未就绪"
	}
	ui.Column().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(tinadecui.Space(2)),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(6),
		)).
		Children(func() {
			ui.Box().
				Style(s.Of(
					s.Size(34),
					s.Radius(tinadecui.RadiusControlMD),
					s.Background(t.Raised),
					s.BorderWidth(1),
					s.BorderColor(t.BorderDefault.Alpha(0.7)),
					s.Align(s.Center),
					s.Justify(s.Center),
				)).
				Children(func() {
					ui.Icon(tinadecui.IconLayers).Style(s.Of(s.Size(16), s.TextColor(t.TextMuted)))
				})
			ui.Text(title).Style(s.Of(
				s.FontSize(t.Type.Compact),
				s.FontWeight(s.Semibold),
				s.TextColor(t.TextSecondary),
				s.SingleLine(true),
			))
			ui.Text("组件未就绪").Style(s.Of(
				s.FontSize(t.Type.Meta),
				s.TextColor(t.TextMuted),
				s.SingleLine(true),
			))
		})
}

func registerBuiltInWidgets(reg *WidgetRegistry) {
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "clock",
			Kind:         grid.StackItemKindClock,
			Name:         "数字时钟",
			Category:     WidgetCatTime,
			Summary:      "锁定 2:1 宽屏比例，实时数字时钟、秒数、日期与昼夜进度条",
			Icon:         iconClock,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 2, RowSpan: 1, Label: "2×1", Description: "标准 2:1 宽屏数字时钟"},
				{ColSpan: 4, RowSpan: 2, Label: "4×2", Description: "等比放大两倍的 2:1 数字时钟"},
			},
		},
		IsReal: true,
		Render: func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
			a.renderClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		},
		RenderSettings: func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
			a.renderDigitalClockSettings(c, t, slotID, item)
		},
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "clock_analog",
			Kind:         grid.StackItemKindAnalogClock,
			Name:         "转盘大时钟",
			Category:     WidgetCatTime,
			Summary:      "锁定 1:1 正方形比例，矢量表盘、刻度与瑞士风秒针实时走动",
			Icon:         iconDial,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 2, RowSpan: 2, Label: "2×2", Description: "标准方形转盘大时钟"},
				{ColSpan: 3, RowSpan: 3, Label: "3×3", Description: "中号等比放大转盘时钟"},
				{ColSpan: 4, RowSpan: 4, Label: "4×4", Description: "超大等比桌面主表盘"},
			},
		},
		IsReal: true,
		Render: func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
			a.renderAnalogClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		},
		RenderSettings: func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
			a.renderAnalogClockSettings(c, t, slotID, item)
		},
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "clock_world",
			Kind:         grid.StackItemKindWorldClock,
			Name:         "世界时钟",
			Category:     WidgetCatTime,
			Summary:      "锁定 2:1 比例，四城独立模拟表盘与昼夜自动切换",
			Icon:         iconGlobe,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 4, RowSpan: 2, Label: "4×2", Description: "四城独立昼夜模拟表盘横栏"},
				{ColSpan: 2, RowSpan: 1, Label: "2×1", Description: "等比缩小的双城/四城紧凑横栏"},
			},
		},
		IsReal: true,
		Render: func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
			a.renderWorldClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		},
		RenderSettings: func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
			a.renderWorldClockSettings(c, t, slotID, item)
		},
	})
	weatherSettingsFn := func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
		a.renderWeatherSettings(c, t, slotID, item)
	}
	weatherRenderFn := func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
		a.renderWeatherWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
	}
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "weather",
			Kind:         grid.StackItemKindWeather,
			Name:         "实时天气",
			Category:     WidgetCatWeather,
			Summary:      "锁定 2:1 比例，专注当前温度、城市、天气状况与高低温",
			Icon:         iconPartly,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 2, RowSpan: 1, Label: "2×1", Description: "轻量 2:1 实时温度横条"},
				{ColSpan: 4, RowSpan: 2, Label: "4×2", Description: "等比放大两倍的实时天气"},
			},
		},
		IsReal:         true,
		Render:         weatherRenderFn,
		RenderSettings: weatherSettingsFn,
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "weather_square",
			Kind:         grid.StackItemKindWeatherSquare,
			Name:         "今日天气",
			Category:     WidgetCatWeather,
			Summary:      "锁定 1:1 比例，展示实况、未来四小时与湿度风速",
			Icon:         iconSun,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 2, RowSpan: 2, Label: "2×2", Description: "经典方形今日天气详情卡"},
				{ColSpan: 3, RowSpan: 3, Label: "3×3", Description: "等比放大方形今日天气"},
				{ColSpan: 4, RowSpan: 4, Label: "4×4", Description: "超大方形今日天气卡片"},
			},
		},
		IsReal:         true,
		Render:         weatherRenderFn,
		RenderSettings: weatherSettingsFn,
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "weather_hourly",
			Kind:         grid.StackItemKindWeatherHourly,
			Name:         "逐小时预报",
			Category:     WidgetCatWeather,
			Summary:      "锁定 2:1 比例，专注未来数小时温度图标与柱状走势",
			Icon:         iconCloud,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 4, RowSpan: 2, Label: "4×2", Description: "宽幅逐小时温度趋势仪表"},
				{ColSpan: 2, RowSpan: 1, Label: "2×1", Description: "等比缩小的逐小时趋势条"},
			},
		},
		IsReal:         true,
		Render:         weatherRenderFn,
		RenderSettings: weatherSettingsFn,
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "weather_forecast",
			Kind:         grid.StackItemKindWeatherForecast,
			Name:         "多日预报",
			Category:     WidgetCatWeather,
			Summary:      "锁定 2:1 比例，实况气象配合未来三日高低温温程条",
			Icon:         iconWind,
			Proportional: true,
			Variants: []WidgetVariant{
				{ColSpan: 4, RowSpan: 2, Label: "4×2", Description: "宽幅三日预报仪表盘"},
				{ColSpan: 2, RowSpan: 1, Label: "2×1", Description: "等比缩小的三日预报条"},
			},
		},
		IsReal:         true,
		Render:         weatherRenderFn,
		RenderSettings: weatherSettingsFn,
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "markdown_note",
			Kind:         grid.StackItemKindMarkdownNote,
			Name:         "Markdown 便签",
			Category:     WidgetCatProductivity,
			Summary:      "公告板与便签，点击编辑按钮即可原地写字与排版，支持自由调整任意宽高比例",
			Icon:         iconNote,
			Proportional: false,
			Variants: []WidgetVariant{
				{ColSpan: 2, RowSpan: 2, Label: "自由缩放", Description: "默认 2×2 放入桌面，可任意拖动边角自由拉伸"},
			},
		},
		LegacyKinds: []string{grid.StackItemKindMarkdownNoteWide},
		IsReal:      true,
		Render: func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
			a.renderMarkdownNoteWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		},
		RenderSettings: func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
			a.renderMarkdownNoteSettings(c, t, slotID, item)
		},
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "whiteboard",
			Kind:         grid.StackItemKindWhiteboard,
			Name:         "自由白板",
			Category:     WidgetCatProductivity,
			Summary:      "基于 Myinkgo 引擎的压感手绘白板，支持钢笔、荧光笔、橡皮擦、撤销重做与独立大窗口",
			Icon:         iconWhiteboard,
			Proportional: false,
			Variants: []WidgetVariant{
				{ColSpan: 4, RowSpan: 2, Label: "自由缩放", Description: "默认 4×2 放入桌面，可任意拖动边角自由拉伸"},
			},
		},
		IsReal: true,
		Render: func(a *App, c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
			a.renderWhiteboardWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		},
		RenderSettings: func(a *App, c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
			a.renderWhiteboardSettings(c, t, slotID, item)
		},
	})
	reg.Register(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "placeholder",
			Kind:         "",
			Name:         "空白组件位",
			Category:     WidgetCatTools,
			Summary:      "通用桌面占位插槽，支持自由调整比例或与其他同尺寸组件叠放",
			Icon:         tinadecui.IconLayers,
			Proportional: false,
			Variants: []WidgetVariant{
				{ColSpan: 2, RowSpan: 1, Label: "2×1", Description: "轻量横向占位槽"},
				{ColSpan: 2, RowSpan: 2, Label: "2×2", Description: "均衡正方形占位槽"},
				{ColSpan: 4, RowSpan: 2, Label: "4×2", Description: "宽幅横条占位槽"},
			},
		},
		IsReal: false,
	})
}
