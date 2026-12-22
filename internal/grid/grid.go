// Package grid provides the pure geometry, placement, collision, and
// configuration engine for 阑山桌面's 1:1 square componentized desktop grid.
package grid

import "math"

// Bounds for configurable grid parameters.
const (
	// Density sets the number of 1:1 square cells along the shorter canvas axis.
	// The longer axis automatically derives how many full square cells fit.
	MinDensity     = 3
	MaxDensity     = 12
	DefaultDensity = 5

	MinGap     float32 = 0
	MaxGap     float32 = 32
	DefaultGap float32 = 14

	MinPadding     float32 = 0
	MaxPadding     float32 = 64
	DefaultPadding float32 = 20
)

// RadiusPreset selects the corner rounding preset for desktop grid slots.
type RadiusPreset string

const (
	RadiusTight    RadiusPreset = "tight"
	RadiusStandard RadiusPreset = "standard"
	RadiusRelaxed  RadiusPreset = "relaxed"
)

// Label returns the localized Chinese label for r.
func (r RadiusPreset) Label() string {
	switch r {
	case RadiusTight:
		return "紧致"
	case RadiusRelaxed:
		return "圆润"
	default:
		return "标准"
	}
}

// Config describes all user-configurable desktop grid parameters.
// Only a single Density parameter is exposed so every cell stays strictly 1:1 square.
type Config struct {
	Density    int          `json:"density"`
	Gap        float32      `json:"gap"`
	PaddingX   float32      `json:"paddingX"`
	PaddingY   float32      `json:"paddingY"`
	Radius     RadiusPreset `json:"radius"`
	ShowGrid   bool         `json:"showGrid"`
	ShowCoords bool         `json:"showCoords"`
	SnapToGrid bool         `json:"snapToGrid"`
}

// Preset names a ready-to-apply square grid configuration.
type Preset struct {
	ID     string
	Label  string
	Config Config
}

// BuiltInPresets returns standard 1:1 square desktop grid presets.
func BuiltInPresets() []Preset {
	return []Preset{
		{
			ID:    "large",
			Label: "大号 · 4",
			Config: Config{
				Density: 4, Gap: 16, PaddingX: 24, PaddingY: 24,
				Radius: RadiusRelaxed, ShowGrid: true, ShowCoords: true, SnapToGrid: true,
			},
		},
		{
			ID:    "standard",
			Label: "标准 · 5",
			Config: Config{
				Density: 5, Gap: 14, PaddingX: 20, PaddingY: 20,
				Radius: RadiusStandard, ShowGrid: true, ShowCoords: true, SnapToGrid: true,
			},
		},
		{
			ID:    "balanced",
			Label: "均衡 · 6",
			Config: Config{
				Density: 6, Gap: 12, PaddingX: 20, PaddingY: 20,
				Radius: RadiusStandard, ShowGrid: true, ShowCoords: true, SnapToGrid: true,
			},
		},
		{
			ID:    "compact",
			Label: "紧凑 · 8",
			Config: Config{
				Density: 8, Gap: 10, PaddingX: 16, PaddingY: 16,
				Radius: RadiusTight, ShowGrid: true, ShowCoords: true, SnapToGrid: true,
			},
		},
	}
}

// DefaultConfig returns the initial 1:1 square desktop grid configuration.
func DefaultConfig() Config {
	return Config{
		Density:    DefaultDensity,
		Gap:        DefaultGap,
		PaddingX:   DefaultPadding,
		PaddingY:   DefaultPadding,
		Radius:     RadiusStandard,
		ShowGrid:   true,
		ShowCoords: true,
		SnapToGrid: true,
	}
}

// Normalized returns a copy of c with every field clamped to safe ranges.
func (c Config) Normalized() Config {
	if c.Density == 0 {
		c.Density = DefaultDensity
	}
	if c.Density < MinDensity {
		c.Density = MinDensity
	}
	if c.Density > MaxDensity {
		c.Density = MaxDensity
	}
	if c.Gap < MinGap {
		c.Gap = MinGap
	}
	if c.Gap > MaxGap {
		c.Gap = MaxGap
	}
	if c.PaddingX < MinPadding {
		c.PaddingX = MinPadding
	}
	if c.PaddingX > MaxPadding {
		c.PaddingX = MaxPadding
	}
	if c.PaddingY < MinPadding {
		c.PaddingY = MinPadding
	}
	if c.PaddingY > MaxPadding {
		c.PaddingY = MaxPadding
	}
	switch c.Radius {
	case RadiusTight, RadiusStandard, RadiusRelaxed:
	default:
		c.Radius = RadiusStandard
	}
	return c
}

// Rect is a DIP-space rectangle relative to the desktop canvas origin.
type Rect struct {
	X, Y float32
	W, H float32
}

// StackItemKindEmpty marks a companion empty slot layer created when enlarging a widget.
const StackItemKindEmpty = "empty"

// StackItemKindClock marks the live digital clock widget (2×1, 2×2, 4×2).
const StackItemKindClock = "clock"

// StackItemKindAnalogClock marks the GPU-painted analog dial clock widget (2×1, 2×2, 4×2).
const StackItemKindAnalogClock = "clock_analog"

// StackItemKindWorldClock marks the multi-timezone world clock widget (2×1, 2×2, 4×2).
const StackItemKindWorldClock = "clock_world"

// StackItemKindWeather marks the live compact weather widget (locked 2:1 ratio).
const StackItemKindWeather = "weather"

// StackItemKindWeatherSquare marks the square today-weather card (locked 1:1 ratio).
const StackItemKindWeatherSquare = "weather_square"

// StackItemKindWeatherHourly marks the hourly trend weather widget (locked 2:1 ratio).
const StackItemKindWeatherHourly = "weather_hourly"

// StackItemKindWeatherForecast marks the 3-day forecast weather widget (locked 2:1 ratio).
const StackItemKindWeatherForecast = "weather_forecast"

// StackItemKindMarkdownNote marks the square Markdown sticky note widget (locked 1:1 ratio).
const StackItemKindMarkdownNote = "markdown_note"

// StackItemKindMarkdownNoteWide marks the wide Markdown sticky note widget (locked 2:1 ratio).
const StackItemKindMarkdownNoteWide = "markdown_note_wide"

// StackItemKindWhiteboard marks the free-resize editable ink whiteboard widget (powered by myinkgo).
const StackItemKindWhiteboard = "whiteboard"

// StackItem represents a single card/widget layered inside a desktop Slot stack.
// Config stores per-widget user settings (e.g. city, unit, 24-hour mode, visible options)
// independently from global desktop preferences.
type StackItem struct {
	ID     string            `json:"id"`
	Label  string            `json:"label"`
	Kind   string            `json:"kind,omitempty"`
	Config map[string]string `json:"config,omitempty"`
}

// ConfigString returns the configured value for key, or fallback when unset.
func (it StackItem) ConfigString(key, fallback string) string {
	if it.Config == nil {
		return fallback
	}
	if v, ok := it.Config[key]; ok && v != "" {
		return v
	}
	return fallback
}

// ConfigBool returns the configured boolean value for key, or fallback when unset.
func (it StackItem) ConfigBool(key string, fallback bool) bool {
	if it.Config == nil {
		return fallback
	}
	v, ok := it.Config[key]
	if !ok {
		return fallback
	}
	switch v {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return fallback
	}
}

// SetConfig writes a per-widget configuration key/value pair.
func (it *StackItem) SetConfig(key, value string) {
	if it.Config == nil {
		it.Config = map[string]string{}
	}
	it.Config[key] = value
}

// IsEmpty reports whether item is an empty placeholder companion slot layer.
func (it StackItem) IsEmpty() bool {
	return it.Kind == StackItemKindEmpty
}

// IsClock reports whether item is the live digital clock widget.
func (it StackItem) IsClock() bool {
	return it.Kind == StackItemKindClock
}

// IsAnalogClock reports whether item is the analog dial clock widget.
func (it StackItem) IsAnalogClock() bool {
	return it.Kind == StackItemKindAnalogClock
}

// IsWorldClock reports whether item is the multi-timezone world clock widget.
func (it StackItem) IsWorldClock() bool {
	return it.Kind == StackItemKindWorldClock
}

// IsWeather reports whether item is the compact real-time weather widget.
func (it StackItem) IsWeather() bool {
	return it.Kind == StackItemKindWeather
}

// IsAnyWeather reports whether item is any built-in weather widget style.
func (it StackItem) IsAnyWeather() bool {
	switch it.Kind {
	case StackItemKindWeather, StackItemKindWeatherSquare, StackItemKindWeatherHourly, StackItemKindWeatherForecast:
		return true
	default:
		return false
	}
}

// IsAnyClock reports whether item is any built-in time widget style.
func (it StackItem) IsAnyClock() bool {
	return it.IsClock() || it.IsAnalogClock() || it.IsWorldClock()
}

// IsAnyMarkdownNote reports whether item is any built-in Markdown sticky note style.
func (it StackItem) IsAnyMarkdownNote() bool {
	return it.Kind == StackItemKindMarkdownNote || it.Kind == StackItemKindMarkdownNoteWide
}

// IsWhiteboard reports whether item is the built-in myinkgo whiteboard widget.
func (it StackItem) IsWhiteboard() bool {
	return it.Kind == StackItemKindWhiteboard
}

// Optional hooks populated by the host WidgetRegistry so external/plugin
// widgets participate in real-widget chrome and aspect-ratio locking without
// hardcoding kind lists inside internal/grid.
var (
	RealKindHook         func(kind string) bool
	ProportionalKindHook func(kind string) bool
)

// IsRealWidget reports whether item renders a full product widget face
// (without developer/demo card chrome).
func (it StackItem) IsRealWidget() bool {
	if RealKindHook != nil {
		return RealKindHook(it.Kind)
	}
	return it.IsAnyClock() || it.IsAnyWeather() || it.IsAnyMarkdownNote()
}

// IsProportional reports whether this slot must preserve its aspect ratio when resized.
// Time and weather widgets lock their ratio so free single-axis stretching cannot distort layouts.
// Markdown sticky notes resize freely to any width×height ratio.
func (s Slot) IsProportional() bool {
	it := s.ActiveItem()
	if ProportionalKindHook != nil {
		return ProportionalKindHook(it.Kind)
	}
	return it.IsAnyClock() || it.IsAnyWeather()
}

// ProportionalBase returns the reduced integer aspect ratio (baseW, baseH) and the
// minimum scale multiplier minK allowed for s when resized proportionally.
func (s Slot) ProportionalBase() (baseW, baseH, minK int) {
	w := s.ColSpan
	h := s.RowSpan
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	g := gcdInt(w, h)
	baseW = w / g
	baseH = h / g
	minK = 1
	// Keep 1:1 product widgets at least 2×2 so dials, forecasts and city lists remain crisp.
	if s.ActiveItem().IsRealWidget() && baseW == 1 && baseH == 1 && min(w, h) >= 2 {
		minK = 2
	}
	return baseW, baseH, minK
}

// HasSameAspect reports whether (w1, h1) and (w2, h2) share the exact same reduced ratio.
func HasSameAspect(w1, h1, w2, h2 int) bool {
	if w1 <= 0 || h1 <= 0 || w2 <= 0 || h2 <= 0 {
		return false
	}
	return w1*h2 == w2*h1
}

// ProportionalScaleSpan projects a corner drag delta (dCol, dRow) onto the exact
// integer multiple k*(baseW, baseH) clamped inside [minK, maxK].
func ProportionalScaleSpan(origW, origH, dCol, dRow, maxColSpan, maxRowSpan, minK int) (int, int) {
	if origW < 1 {
		origW = 1
	}
	if origH < 1 {
		origH = 1
	}
	g := gcdInt(origW, origH)
	baseW := origW / g
	baseH := origH / g
	if minK < 1 {
		minK = 1
	}
	maxK := min(maxColSpan/baseW, maxRowSpan/baseH)
	if maxK < minK {
		// Keep current span if the grid cannot even fit minK.
		if g >= 1 && g*baseW <= maxColSpan && g*baseH <= maxRowSpan {
			return g * baseW, g * baseH
		}
		return origW, origH
	}
	targetW := float64(origW + dCol)
	targetH := float64(origH + dRow)
	kF := (targetW*float64(baseW) + targetH*float64(baseH)) / float64(baseW*baseW+baseH*baseH)
	k := int(math.Round(kF))
	if k < minK {
		k = minK
	}
	if k > maxK {
		k = maxK
	}
	return k * baseW, k * baseH
}

func gcdInt(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	if a == 0 {
		return 1
	}
	return a
}

// Slot represents a placed container slot on the desktop grid.
// A Slot may hold a single item or multiple stacked items (iOS/Android widget stack).
type Slot struct {
	ID                string      `json:"id"`
	Label             string      `json:"label"`
	Page              int         `json:"page,omitempty"`
	Col               int         `json:"col"`
	Row               int         `json:"row"`
	ColSpan           int         `json:"colSpan"`
	RowSpan           int         `json:"rowSpan"`
	Items             []StackItem `json:"items,omitempty"`
	ActiveIndex       int         `json:"activeIndex,omitempty"`
	AutoRotate        bool        `json:"autoRotate,omitempty"`
	RotateIntervalSec int         `json:"rotateIntervalSec,omitempty"`
}

// DefaultStackRotateSec is the default auto-rotation interval for stacked widgets (5 minutes).
const DefaultStackRotateSec = 300

// EffectiveRotateInterval returns the validated rotation interval in seconds (default 300s).
func (s Slot) EffectiveRotateInterval() int {
	if s.RotateIntervalSec < 10 {
		return DefaultStackRotateSec
	}
	return s.RotateIntervalSec
}

// EffectiveItems returns s.Items, synthesizing a single default item if legacy/empty.
func (s Slot) EffectiveItems() []StackItem {
	if len(s.Items) > 0 {
		return s.Items
	}
	label := s.Label
	if label == "" {
		label = s.ID
	}
	return []StackItem{{ID: s.ID + "-item-1", Label: label}}
}

// EnsureItems materializes s.Items if empty and clamps ActiveIndex.
func (s *Slot) EnsureItems() {
	if len(s.Items) == 0 {
		label := s.Label
		if label == "" {
			label = s.ID
		}
		s.Items = []StackItem{{ID: s.ID + "-item-1", Label: label}}
	}
	s.ActiveIndex = s.ClampedActiveIndex()
}

// StackCount returns the number of items layered in this slot.
func (s Slot) StackCount() int {
	if len(s.Items) == 0 {
		return 1
	}
	return len(s.Items)
}

// IsStack reports whether this slot currently holds 2 or more stacked items.
func (s Slot) IsStack() bool {
	return s.StackCount() > 1
}

// RealStackCount returns the number of non-empty widget layers inside this slot.
func (s Slot) RealStackCount() int {
	if len(s.Items) == 0 {
		return 1
	}
	n := 0
	for _, it := range s.Items {
		if !it.IsEmpty() {
			n++
		}
	}
	return n
}

// IsResizeLocked reports whether resizing must be blocked because 2+ real widgets
// are stacked together (preventing mismatched per-widget resize constraints).
func (s Slot) IsResizeLocked() bool {
	return s.RealStackCount() > 1
}

// EmptyItemIndex returns the index of the first companion empty slot layer, or -1.
func (s Slot) EmptyItemIndex() int {
	for i, it := range s.Items {
		if it.IsEmpty() {
			return i
		}
	}
	return -1
}

// ClampedActiveIndex returns ActiveIndex clamped to [0, StackCount()-1].
func (s Slot) ClampedActiveIndex() int {
	n := s.StackCount()
	if s.ActiveIndex < 0 {
		return 0
	}
	if s.ActiveIndex >= n {
		return n - 1
	}
	return s.ActiveIndex
}

// ActiveItem returns the currently visible item at the top of the stack.
func (s Slot) ActiveItem() StackItem {
	items := s.EffectiveItems()
	idx := s.ActiveIndex
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	return items[idx]
}

// StepActive advances ActiveIndex by delta. When wrap is true it cycles smoothly.
func (s *Slot) StepActive(delta int, wrap bool) bool {
	s.EnsureItems()
	n := len(s.Items)
	if n <= 1 || delta == 0 {
		return false
	}
	prev := s.ActiveIndex
	next := prev + delta
	if wrap {
		next = ((next % n) + n) % n
	} else {
		if next < 0 {
			next = 0
		}
		if next >= n {
			next = n - 1
		}
	}
	s.ActiveIndex = next
	return next != prev
}

// DefaultSlots returns a clean starter set of proportional slots for the default
// 1:1 square grid, including a ready-to-browse stacked slot (插槽 01 · 3 层).
func DefaultSlots() []Slot {
	return []Slot{
		{
			ID: "slot-1", Label: "插槽 01", Col: 0, Row: 0, ColSpan: 2, RowSpan: 2,
			Items: []StackItem{
				{ID: "slot-1-item-1", Label: "组件 A · 概览"},
				{ID: "slot-1-item-2", Label: "组件 B · 日程"},
				{ID: "slot-1-item-3", Label: "组件 C · 时钟"},
			},
			ActiveIndex: 0,
		},
		{
			ID: "slot-2", Label: "时间", Col: 2, Row: 0, ColSpan: 2, RowSpan: 1,
			Items: []StackItem{
				{ID: "slot-2-item-1", Label: "时间", Kind: StackItemKindClock},
			},
		},
		{ID: "slot-3", Label: "插槽 03", Col: 2, Row: 1, ColSpan: 2, RowSpan: 1},
		{ID: "slot-4", Label: "插槽 04", Col: 4, Row: 0, ColSpan: 4, RowSpan: 2},
	}
}

// Layout is the solved 1:1 square grid geometry for a specific canvas size.
type Layout struct {
	Cols     int
	Rows     int
	CellSize float32
	Gap      float32
	GapX     float32
	GapY     float32
	OriginX  float32
	OriginY  float32
	GridW    float32
	GridH    float32
}

// solveSquareFit chooses between floor and ceil counts along the longer axis
// so every 1×1 cell stays strictly 1:1 square while distributing the small
// remaining slack evenly across gaps to fill the entire canvas edge-to-edge
// (no large empty side strips in fullscreen Desktop Mode).
func solveSquareFit(longAvail, shortAvail float32, shortCount int, baseGap float32) (longCount int, cell, gapLong, gapShort float32) {
	if shortCount < 1 {
		shortCount = 1
	}
	cellShort := (shortAvail - float32(shortCount-1)*baseGap) / float32(shortCount)
	if cellShort < 0 {
		cellShort = 0
	}
	if cellShort <= 0 {
		return 1, 0, baseGap, baseGap
	}

	rawLong := float64((longAvail + baseGap) / (cellShort + baseGap))
	candFloor := int(math.Floor(rawLong))
	candCeil := int(math.Ceil(rawLong))
	if candFloor < 1 {
		candFloor = 1
	}
	if candCeil < 1 {
		candCeil = 1
	}

	eval := func(cnt int) (c, gL, gS, diff float32) {
		cellLong := (longAvail - float32(cnt-1)*baseGap) / float32(cnt)
		if cellLong < 0 {
			cellLong = 0
		}
		c = cellShort
		if cellLong < c {
			c = cellLong
		}
		gL = baseGap
		if cnt > 1 {
			gL = (longAvail - float32(cnt)*c) / float32(cnt-1)
			if gL < baseGap {
				gL = baseGap
			}
		}
		gS = baseGap
		if shortCount > 1 {
			gS = (shortAvail - float32(shortCount)*c) / float32(shortCount-1)
			if gS < baseGap {
				gS = baseGap
			}
		}
		diff = gL - gS
		if diff < 0 {
			diff = -diff
		}
		return c, gL, gS, diff
	}

	cF, gLF, gSF, diffF := eval(candFloor)
	if candCeil == candFloor {
		return candFloor, cF, gLF, gSF
	}
	cC, gLC, gSC, diffC := eval(candCeil)
	if diffC < diffF {
		return candCeil, cC, gLC, gSC
	}
	return candFloor, cF, gLF, gSF
}

// ComputeLayout derives a strictly 1:1 square grid filling canvasW × canvasH
// edge-to-edge (within PaddingX / PaddingY). Density defines the cell count
// along the shorter axis; the longer axis chooses floor or ceil to minimize
// gap asymmetry while spreading leftover slack evenly between columns/rows so
// fullscreen displays never show wide empty margins on either side.
func (c Config) ComputeLayout(canvasW, canvasH float32) Layout {
	n := c.Normalized()
	availW := canvasW - 2*n.PaddingX
	availH := canvasH - 2*n.PaddingY
	if availW < 0 {
		availW = 0
	}
	if availH < 0 {
		availH = 0
	}

	var cols, rows int
	var cell, gapX, gapY float32
	if availH <= availW {
		// Landscape: Density cells vertically, balanced full-bleed square columns horizontally.
		rows = n.Density
		cols, cell, gapX, gapY = solveSquareFit(availW, availH, rows, n.Gap)
	} else {
		// Portrait: Density cells horizontally, balanced full-bleed square rows vertically.
		cols = n.Density
		rows, cell, gapY, gapX = solveSquareFit(availH, availW, cols, n.Gap)
	}

	gridW := float32(cols)*cell + float32(cols-1)*gapX
	gridH := float32(rows)*cell + float32(rows-1)*gapY
	originX := (canvasW - gridW) / 2
	originY := (canvasH - gridH) / 2
	if originX < 0 {
		originX = 0
	}
	if originY < 0 {
		originY = 0
	}

	return Layout{
		Cols:     cols,
		Rows:     rows,
		CellSize: cell,
		Gap:      n.Gap,
		GapX:     gapX,
		GapY:     gapY,
		OriginX:  originX,
		OriginY:  originY,
		GridW:    gridW,
		GridH:    gridH,
	}
}

// TotalCells returns the total number of 1:1 cells in this layout.
func (l Layout) TotalCells() int {
	return l.Cols * l.Rows
}

// Step returns the base center-to-center distance between adjacent cells.
func (l Layout) Step() float32 {
	return l.CellSize + l.Gap
}

// StepX returns the horizontal center-to-center distance between adjacent columns.
func (l Layout) StepX() float32 {
	gx := l.GapX
	if gx == 0 && l.Gap > 0 {
		gx = l.Gap
	}
	return l.CellSize + gx
}

// StepY returns the vertical center-to-center distance between adjacent rows.
func (l Layout) StepY() float32 {
	gy := l.GapY
	if gy == 0 && l.Gap > 0 {
		gy = l.Gap
	}
	return l.CellSize + gy
}

// SlotRect computes the exact DIP rectangle occupied by a slot covering
// [col, col+colSpan) × [row, row+rowSpan).
func (l Layout) SlotRect(col, row, colSpan, rowSpan int) Rect {
	if colSpan < 1 {
		colSpan = 1
	}
	if rowSpan < 1 {
		rowSpan = 1
	}
	stepX := l.StepX()
	stepY := l.StepY()
	gapX := stepX - l.CellSize
	gapY := stepY - l.CellSize
	x := l.OriginX + float32(col)*stepX
	y := l.OriginY + float32(row)*stepY
	w := float32(colSpan)*l.CellSize + float32(colSpan-1)*gapX
	h := float32(rowSpan)*l.CellSize + float32(rowSpan-1)*gapY
	return Rect{X: x, Y: y, W: w, H: h}
}

// CellAt maps a canvas-local DIP point (px, py) to its 0-based grid cell.
func (l Layout) CellAt(px, py float32) (col, row int, ok bool) {
	if l.CellSize <= 0 || l.Cols < 1 || l.Rows < 1 {
		return 0, 0, false
	}
	localX := px - l.OriginX
	localY := py - l.OriginY
	if localX < 0 || localY < 0 || localX > l.GridW || localY > l.GridH {
		return 0, 0, false
	}
	col = int(math.Floor(float64(localX / l.StepX())))
	row = int(math.Floor(float64(localY / l.StepY())))
	if col < 0 {
		col = 0
	}
	if col >= l.Cols {
		col = l.Cols - 1
	}
	if row < 0 {
		row = 0
	}
	if row >= l.Rows {
		row = l.Rows - 1
	}
	return col, row, true
}

// SnapDelta converts a pointer drag delta (dx, dy) in DIPs into discrete cell offsets.
func (l Layout) SnapDelta(dx, dy float32) (dCol, dRow int) {
	stepX := l.StepX()
	stepY := l.StepY()
	if stepX <= 0 || stepY <= 0 {
		return 0, 0
	}
	return int(math.Round(float64(dx / stepX))), int(math.Round(float64(dy / stepY)))
}

// ClampSlot ensures a slot's span and position stay fully inside the layout bounds.
func (l Layout) ClampSlot(s Slot) Slot {
	if l.Cols < 1 || l.Rows < 1 {
		return s
	}
	if s.ColSpan < 1 {
		s.ColSpan = 1
	}
	if s.ColSpan > l.Cols {
		s.ColSpan = l.Cols
	}
	if s.RowSpan < 1 {
		s.RowSpan = 1
	}
	if s.RowSpan > l.Rows {
		s.RowSpan = l.Rows
	}
	if s.Col < 0 {
		s.Col = 0
	}
	if s.Col+s.ColSpan > l.Cols {
		s.Col = l.Cols - s.ColSpan
	}
	if s.Row < 0 {
		s.Row = 0
	}
	if s.Row+s.RowSpan > l.Rows {
		s.Row = l.Rows - s.RowSpan
	}
	return s
}

// Overlaps reports whether slots a and b share at least one grid cell.
func Overlaps(a, b Slot) bool {
	if a.Col+a.ColSpan <= b.Col || b.Col+b.ColSpan <= a.Col {
		return false
	}
	if a.Row+a.RowSpan <= b.Row || b.Row+b.RowSpan <= a.Row {
		return false
	}
	return true
}

// CanPlace reports whether candidate fits entirely inside l without overlapping others.
func (l Layout) CanPlace(candidate Slot, others []Slot, ignoreID string) bool {
	if candidate.ColSpan < 1 || candidate.RowSpan < 1 {
		return false
	}
	if candidate.Col < 0 || candidate.Row < 0 {
		return false
	}
	if candidate.Col+candidate.ColSpan > l.Cols || candidate.Row+candidate.RowSpan > l.Rows {
		return false
	}
	for _, other := range others {
		if ignoreID != "" && other.ID == ignoreID {
			continue
		}
		if Overlaps(candidate, other) {
			return false
		}
	}
	return true
}

// FindFirstFit searches row-by-row for the first empty region of size colSpan × rowSpan.
func (l Layout) FindFirstFit(colSpan, rowSpan int, others []Slot) (col, row int, ok bool) {
	if colSpan < 1 {
		colSpan = 1
	}
	if rowSpan < 1 {
		rowSpan = 1
	}
	if colSpan > l.Cols {
		colSpan = l.Cols
	}
	if rowSpan > l.Rows {
		rowSpan = l.Rows
	}
	for r := 0; r <= l.Rows-rowSpan; r++ {
		for cl := 0; cl <= l.Cols-colSpan; cl++ {
			cand := Slot{Col: cl, Row: r, ColSpan: colSpan, RowSpan: rowSpan}
			if l.CanPlace(cand, others, "") {
				return cl, r, true
			}
		}
	}
	return 0, 0, false
}

// FindNearestFit finds the valid empty cell closest to (target.Col, target.Row).
func (l Layout) FindNearestFit(target Slot, others []Slot) (col, row int, ok bool) {
	t := l.ClampSlot(target)
	bestDist := math.MaxInt
	for r := 0; r <= l.Rows-t.RowSpan; r++ {
		for cl := 0; cl <= l.Cols-t.ColSpan; cl++ {
			cand := Slot{Col: cl, Row: r, ColSpan: t.ColSpan, RowSpan: t.RowSpan}
			if !l.CanPlace(cand, others, "") {
				continue
			}
			dx := cl - t.Col
			dy := r - t.Row
			dist := dx*dx + dy*dy
			if dist < bestDist {
				bestDist = dist
				col, row, ok = cl, r, true
			}
		}
	}
	return col, row, ok
}

// PreviewArrange computes a mobile-home-screen-style live arrangement where
// placing candidate reserves its cells and any colliding neighbors gently slide
// aside to their nearest free cells.
func (l Layout) PreviewArrange(candidate Slot, all []Slot) (arranged []Slot, ok bool) {
	cand := l.ClampSlot(candidate)
	if !l.CanPlace(cand, nil, "") {
		return nil, false
	}

	placed := make([]Slot, 0, len(all)+1)
	placed = append(placed, cand)
	var displaced []Slot
	for _, sl := range all {
		if sl.ID == cand.ID {
			continue
		}
		orig := l.ClampSlot(sl)
		if !Overlaps(orig, cand) && l.CanPlace(orig, placed, "") {
			placed = append(placed, orig)
		} else {
			displaced = append(displaced, orig)
		}
	}

	for _, sl := range displaced {
		col, row, fit := l.FindNearestFit(sl, placed)
		if !fit {
			return nil, false
		}
		sl.Col, sl.Row = col, row
		placed = append(placed, sl)
	}
	return placed, true
}

// Reflow adjusts existing slots to fit inside l without overlapping whenever space permits.
func (l Layout) Reflow(slots []Slot) []Slot {
	if l.Cols < 1 || l.Rows < 1 {
		return slots
	}
	placed := make([]Slot, 0, len(slots))
	for _, raw := range slots {
		s := l.ClampSlot(raw)
		if l.CanPlace(s, placed, "") {
			placed = append(placed, s)
			continue
		}
		if col, row, ok := l.FindFirstFit(s.ColSpan, s.RowSpan, placed); ok {
			s.Col, s.Row = col, row
			placed = append(placed, s)
			continue
		}
		if col, row, ok := l.FindFirstFit(1, 1, placed); ok {
			s.Col, s.Row, s.ColSpan, s.RowSpan = col, row, 1, 1
			placed = append(placed, s)
		}
	}
	return placed
}

// MergeTarget reports whether a pointer/card center (px, py) lies inside the
// deliberate central merge zone (inner 44%) of another stationary slot of the
// EXACT SAME span (ColSpan × RowSpan) to trigger widget stacking.
func (l Layout) MergeTarget(px, py float32, moving Slot, all []Slot) (target Slot, ok bool) {
	t, _, _, ok := l.MergeTargetWithHysteresis(px, py, moving, "", all)
	return t, ok
}

// MergeTargetWithHysteresis uses a tighter entry core (inner 44%, inset 0.28)
// and a slightly wider sticky exit cushion (inner 62%, inset 0.19) for prevTargetID
// so hovering near a stack boundary never flickers between merge and reflow.
// It also returns the target slot center (cx, cy) for subtle magnetic cushioning.
func (l Layout) MergeTargetWithHysteresis(px, py float32, moving Slot, prevTargetID string, all []Slot) (target Slot, cx, cy float32, ok bool) {
	for _, sl := range all {
		if sl.ID == moving.ID {
			continue
		}
		if sl.ColSpan != moving.ColSpan || sl.RowSpan != moving.RowSpan {
			continue
		}
		r := l.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		inset := float32(0.28)
		if sl.ID == prevTargetID {
			inset = 0.19
		}
		insetX := r.W * inset
		insetY := r.H * inset
		if px >= r.X+insetX && px <= r.X+r.W-insetX && py >= r.Y+insetY && py <= r.Y+r.H-insetY {
			return sl, r.X + r.W*0.5, r.Y + r.H*0.5, true
		}
	}
	return Slot{}, 0, 0, false
}

// OccupiedCells returns the count of grid cells covered by slots.
func (l Layout) OccupiedCells(slots []Slot) int {
	if l.Cols < 1 || l.Rows < 1 {
		return 0
	}
	used := make([]bool, l.Cols*l.Rows)
	count := 0
	for _, s := range slots {
		s = l.ClampSlot(s)
		for r := s.Row; r < s.Row+s.RowSpan; r++ {
			for cl := s.Col; cl < s.Col+s.ColSpan; cl++ {
				idx := r*l.Cols + cl
				if !used[idx] {
					used[idx] = true
					count++
				}
			}
		}
	}
	return count
}
