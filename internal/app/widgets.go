package app

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const widgetDragMIME = transfer.Format("application/x-lanmountain-widget")

// WidgetDragPayload is carried by MyGo cross-window drag-and-drop when a user
// drags a widget preview card directly out of the standalone Widget Library
// window onto the desktop grid canvas.
type WidgetDragPayload struct {
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	ColSpan int    `json:"colSpan"`
	RowSpan int    `json:"rowSpan"`
}

func (p WidgetDragPayload) transferData() transfer.Data {
	raw, _ := json.Marshal(p)
	return transfer.New(transfer.NewItem(
		transfer.Bytes(widgetDragMIME, raw),
		transfer.Bytes(transfer.Text, []byte(fmt.Sprintf("%s (%d×%d)", p.Label, p.ColSpan, p.RowSpan))),
	))
}

// Supplemental icons built with tinadecui.ParseIcon (24×24 monochrome stroke).
var (
	iconClock        = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>`)
	iconGlobe        = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>`)
	iconDial         = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><line x1="12" y1="2" x2="12" y2="5"/><line x1="12" y1="19" x2="12" y2="22"/><line x1="2" y1="12" x2="5" y2="12"/><line x1="19" y1="12" x2="22" y2="12"/><polyline points="12 7 12 12 15.5 14"/>`)
	iconProductivity = tinadecui.ParseIcon(`<rect x="3" y="3" width="18" height="18" rx="4"/><path d="m8.5 12 2.5 2.5 4.5-5"/>`)
	iconStudy        = tinadecui.ParseIcon(`<path d="M2 4h6a4 4 0 0 1 4 4v12a3 3 0 0 0-3-3H2z"/><path d="M22 4h-6a4 4 0 0 0-4 4v12a3 3 0 0 1 3-3h7z"/>`)
	iconNews         = tinadecui.ParseIcon(`<path d="M4 22h16a2 2 0 0 0 2-2V4a2 2 0 0 0-2-2H8a2 2 0 0 0-2 2v16a2 2 0 0 1-2 2Zm0 0a2 2 0 0 1-2-2v-9c0-1.1.9-2 2-2h2"/><path d="M18 14h-8"/><path d="M15 18h-5"/><path d="M10 6h8v4h-8V6Z"/>`)
	iconMedia        = tinadecui.ParseIcon(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
)

// Widget categories shown inside the Widget Library, 2D bottom drawer, and Plugin Market.
const (
	WidgetCatAll          = "all"
	WidgetCatTime         = "time"
	WidgetCatWeather      = "weather"
	WidgetCatProductivity = "productivity"
	WidgetCatStudy        = "study"
	WidgetCatInfo         = "info"
	WidgetCatMedia        = "media"
	WidgetCatTools        = "tools"
)

// WidgetCategoryMeta describes display ordering, localization keys, and icon
// for each widget category across the Widget Library, Drawer, and Plugin UI.
type WidgetCategoryMeta struct {
	ID          string
	LabelKey    string
	SubtitleKey string
	Icon        *ui.SVG
}

func widgetCategories() []WidgetCategoryMeta {
	return []WidgetCategoryMeta{
		{ID: WidgetCatTime, LabelKey: "cat.time", SubtitleKey: "cat.time.sub", Icon: iconClock},
		{ID: WidgetCatWeather, LabelKey: "cat.weather", SubtitleKey: "cat.weather.sub", Icon: iconPartly},
		{ID: WidgetCatProductivity, LabelKey: "cat.productivity", SubtitleKey: "cat.productivity.sub", Icon: iconProductivity},
		{ID: WidgetCatStudy, LabelKey: "cat.study", SubtitleKey: "cat.study.sub", Icon: iconStudy},
		{ID: WidgetCatInfo, LabelKey: "cat.info", SubtitleKey: "cat.info.sub", Icon: iconNews},
		{ID: WidgetCatMedia, LabelKey: "cat.media", SubtitleKey: "cat.media.sub", Icon: iconMedia},
		{ID: WidgetCatTools, LabelKey: "cat.tools", SubtitleKey: "cat.tools.sub", Icon: tinadecui.IconLayers},
	}
}

func widgetCategoryMeta(cat string) WidgetCategoryMeta {
	norm := normalizePluginCategory(cat)
	for _, m := range widgetCategories() {
		if m.ID == norm {
			return m
		}
	}
	return WidgetCategoryMeta{ID: WidgetCatTools, LabelKey: "cat.tools", SubtitleKey: "cat.tools.sub", Icon: tinadecui.IconLayers}
}

func widgetCategoryLabel(cat string) string {
	return i18n.T(widgetCategoryMeta(cat).LabelKey)
}

// WidgetVariant describes a supported grid span option for a desktop widget.
type WidgetVariant struct {
	ColSpan     int
	RowSpan     int
	Label       string
	Description string
}

// WidgetSpec defines a registered desktop widget shown in the Widget Library.
type WidgetSpec struct {
	ID             string
	Kind           string
	Name           string
	Category       string
	Summary        string
	Icon           *ui.SVG
	Proportional   bool
	RefreshSeconds int
	Variants       []WidgetVariant
}

// widgetRefreshBucket returns a reactive clock-derived key fragment so
// ui.DynamicOn refreshes ONLY widgets that genuinely depend on time or
// periodic data (clocks, weather, and plugins declaring refreshSeconds),
// leaving static/editing widgets untouched.
func (a *App) widgetRefreshBucket(item grid.StackItem) int64 {
	if a == nil || a.clockSig == nil {
		return 0
	}
	switch {
	case item.IsClock():
		if item.ConfigBool("showSeconds", true) {
			return a.clockSig.Get()
		}
		return a.clockSig.Get() / 60
	case item.IsWorldClock():
		return a.clockSig.Get()
	case item.IsAnalogClock():
		// Hands repaint smoothly each second via ui.Effect; date chip refreshes each minute.
		return a.clockSig.Get() / 60
	case item.IsAnyWeather():
		return a.clockSig.Get() / 60
	}
	if spec, ok := a.widgetRegistry().SpecByKind(item.Kind); ok && spec.RefreshSeconds > 0 {
		return a.clockSig.Get() / int64(spec.RefreshSeconds)
	}
	return 0
}

// WidgetSpecByKind returns the registered WidgetSpec matching kind (including legacy aliases).
func WidgetSpecByKind(kind string) (WidgetSpec, bool) {
	return DefaultWidgetRegistry().SpecByKind(kind)
}

// BuiltInWidgets returns the catalog of widgets registered in the default registry.
func BuiltInWidgets() []WidgetSpec {
	return DefaultWidgetRegistry().List()
}

func weekdayCN(d time.Weekday) string {
	switch d {
	case time.Monday:
		return "周一"
	case time.Tuesday:
		return "周二"
	case time.Wednesday:
		return "周三"
	case time.Thursday:
		return "周四"
	case time.Friday:
		return "周五"
	case time.Saturday:
		return "周六"
	default:
		return "周日"
	}
}

func periodCN(hour int) string {
	if hour < 6 {
		return "凌晨"
	}
	if hour < 12 {
		return "上午"
	}
	if hour < 14 {
		return "中午"
	}
	if hour < 18 {
		return "下午"
	}
	return "晚上"
}

// renderWidgetFace renders a live desktop widget by dispatching through the
// active WidgetRegistry (no hardcoded kind switch table).
func (a *App) renderWidgetFace(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	if p, ok := a.widgetRegistry().Lookup(item.Kind); ok && p.Render != nil {
		p.Render(a, c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	}
	if item.Kind != "" && item.Kind != grid.StackItemKindEmpty {
		a.renderMissingWidgetCard(t, item)
		return
	}
	a.renderWidgetPreviewFace(c, t, item.Kind, colSpan, rowSpan, cardW, cardH)
}

func (a *App) renderWidgetPreviewFace(c *ui.Context, t tinadecui.Tokens, kind string, colSpan, rowSpan int, cardW, cardH float32) {
	item := grid.StackItem{Kind: kind}
	if p, ok := a.widgetRegistry().Lookup(kind); ok && p.Render != nil {
		p.Render(a, c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	}
	ui.Column().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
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
					ui.Icon(tinadecui.IconLayers).Style(s.Of(s.Size(16), s.TextColor(t.TextSecondary)))
				})
			ui.Text("空白组件槽").Style(s.Of(
				s.FontSize(t.Type.Meta),
				s.TextColor(t.TextMuted),
				s.SingleLine(true),
			))
		})
}
