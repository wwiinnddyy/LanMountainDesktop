package app

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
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
	iconClock = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>`)
	iconGlobe = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>`)
	iconDial  = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="10"/><line x1="12" y1="2" x2="12" y2="5"/><line x1="12" y1="19" x2="12" y2="22"/><line x1="2" y1="12" x2="5" y2="12"/><line x1="19" y1="12" x2="22" y2="12"/><polyline points="12 7 12 12 15.5 14"/>`)
)

// Widget categories shown inside the Widget Library & 2D bottom drawer.
const (
	WidgetCatAll     = "all"
	WidgetCatTime    = "time"
	WidgetCatWeather = "weather"
	WidgetCatTools   = "tools"
)

// WidgetVariant describes a supported grid span option for a desktop widget.
type WidgetVariant struct {
	ColSpan     int
	RowSpan     int
	Label       string
	Description string
}

// WidgetSpec defines a registered desktop widget shown in the Widget Library.
type WidgetSpec struct {
	ID           string
	Kind         string
	Name         string
	Category     string
	Summary      string
	Icon         *ui.SVG
	Proportional bool
	Variants     []WidgetVariant
}

// WidgetSpecByKind returns the registered WidgetSpec matching kind, if any.
func WidgetSpecByKind(kind string) (WidgetSpec, bool) {
	for _, spec := range BuiltInWidgets() {
		if spec.Kind == kind {
			return spec, true
		}
	}
	return WidgetSpec{}, false
}

// BuiltInWidgets returns the catalog of widgets available in the Widget Library.
// Each widget owns ONE fixed aspect ratio so proportional scaling ALWAYS scales
// the exact same content uniformly without abrupt layout or ratio jumps.
func BuiltInWidgets() []WidgetSpec {
	return []WidgetSpec{
		{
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
		{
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
		{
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
		{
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
		{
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
		{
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
		{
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
		{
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
	}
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

// renderWidgetFace renders a live desktop widget honoring its individual StackItem.Config.
func (a *App) renderWidgetFace(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	switch {
	case item.Kind == grid.StackItemKindClock:
		a.renderClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	case item.Kind == grid.StackItemKindAnalogClock:
		a.renderAnalogClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	case item.Kind == grid.StackItemKindWorldClock:
		a.renderWorldClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	case item.IsAnyWeather():
		a.renderWeatherWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	}
	a.renderWidgetPreviewFace(c, t, item.Kind, colSpan, rowSpan, cardW, cardH)
}

func (a *App) renderWidgetPreviewFace(c *ui.Context, t tinadecui.Tokens, kind string, colSpan, rowSpan int, cardW, cardH float32) {
	item := grid.StackItem{Kind: kind}
	switch {
	case kind == grid.StackItemKindClock:
		a.renderClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	case kind == grid.StackItemKindAnalogClock:
		a.renderAnalogClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	case kind == grid.StackItemKindWorldClock:
		a.renderWorldClockWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
		return
	case item.IsAnyWeather():
		a.renderWeatherWidget(c, t, item, colSpan, rowSpan, cardW, cardH)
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
