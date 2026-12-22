package grid

import (
	"fmt"
	"sort"
)

// TemplateID identifies a built-in responsive layout template.
type TemplateID string

const (
	TemplateBalanced TemplateID = "balanced" // 日常全能 (Desktop Mode default)
	TemplateMinimal  TemplateID = "minimal"  // 极简专注 (Board Mode default)
	TemplateWeather  TemplateID = "weather"  // 气象看板
	TemplateBlank    TemplateID = "blank"    // 空白画布
)

// TemplateAnchor hints where a widget prefers to sit inside a solved grid.
type TemplateAnchor string

const (
	AnchorTopLeft     TemplateAnchor = "top_left"
	AnchorTopRight    TemplateAnchor = "top_right"
	AnchorBottomLeft  TemplateAnchor = "bottom_left"
	AnchorBottomRight TemplateAnchor = "bottom_right"
	AnchorAny         TemplateAnchor = "any"
)

// TemplateItem declares one built-in widget inside a responsive layout template.
// Built-in templates reference only built-in widget kinds so they are always
// ready to use out of the box without requiring external plugins.
type TemplateItem struct {
	Kind           string
	Label          string
	ColSpan        int
	RowSpan        int
	CompactColSpan int
	CompactRowSpan int
	AllowClamp     bool // true only for free-resize widgets (e.g. markdown_note)
	Priority       int  // lower values are placed first
	Anchor         TemplateAnchor
	Config         map[string]string
}

// LayoutTemplate defines a responsive starter layout that adapts dynamically
// to any computed 1:1 square grid size (Cols × Rows).
type LayoutTemplate struct {
	ID          TemplateID
	NameKey     string
	DescKey     string
	Recommended string // "desktop", "board", or ""
	Items       []TemplateItem
}

// BuiltInTemplates returns the curated built-in responsive layout templates.
func BuiltInTemplates() []LayoutTemplate {
	return []LayoutTemplate{
		{
			ID:          TemplateBalanced,
			NameKey:     "tpl.balanced.name",
			DescKey:     "tpl.balanced.desc",
			Recommended: "desktop",
			Items: []TemplateItem{
				{
					Kind: StackItemKindClock, Label: "数字时钟",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 1, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindAnalogClock, Label: "转盘大时钟",
					ColSpan: 2, RowSpan: 2,
					Priority: 2, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindMarkdownNote, Label: "Markdown 便签",
					ColSpan: 2, RowSpan: 4, CompactColSpan: 2, CompactRowSpan: 2, AllowClamp: true,
					Priority: 3, Anchor: AnchorTopRight,
				},
				{
					Kind: StackItemKindWeatherSquare, Label: "今日天气",
					ColSpan: 2, RowSpan: 2,
					Priority: 4, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWeatherHourly, Label: "逐小时预报",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 5, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWorldClock, Label: "世界时钟",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 6, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWeatherForecast, Label: "多日预报",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 7, Anchor: AnchorBottomRight,
				},
			},
		},
		{
			ID:          TemplateMinimal,
			NameKey:     "tpl.minimal.name",
			DescKey:     "tpl.minimal.desc",
			Recommended: "board",
			Items: []TemplateItem{
				{
					Kind: StackItemKindClock, Label: "数字时钟",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 1, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWeatherSquare, Label: "今日天气",
					ColSpan: 2, RowSpan: 2,
					Priority: 2, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindMarkdownNote, Label: "Markdown 便签",
					ColSpan: 3, RowSpan: 4, CompactColSpan: 2, CompactRowSpan: 2, AllowClamp: true,
					Priority: 3, Anchor: AnchorTopRight,
				},
			},
		},
		{
			ID:      TemplateWeather,
			NameKey: "tpl.weather.name",
			DescKey: "tpl.weather.desc",
			Items: []TemplateItem{
				{
					Kind: StackItemKindClock, Label: "数字时钟",
					ColSpan: 2, RowSpan: 1,
					Priority: 1, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWeather, Label: "实时天气",
					ColSpan: 2, RowSpan: 1,
					Priority: 2, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWeatherSquare, Label: "今日天气",
					ColSpan: 2, RowSpan: 2,
					Priority: 3, Anchor: AnchorTopLeft,
				},
				{
					Kind: StackItemKindWeatherHourly, Label: "逐小时预报",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 4, Anchor: AnchorTopRight,
				},
				{
					Kind: StackItemKindWeatherForecast, Label: "多日预报",
					ColSpan: 4, RowSpan: 2, CompactColSpan: 2, CompactRowSpan: 1,
					Priority: 5, Anchor: AnchorBottomRight,
				},
			},
		},
		{
			ID:      TemplateBlank,
			NameKey: "tpl.blank.name",
			DescKey: "tpl.blank.desc",
			Items:   nil,
		},
	}
}

// LookupTemplate returns the built-in LayoutTemplate matching id.
func LookupTemplate(id TemplateID) (LayoutTemplate, bool) {
	for _, tpl := range BuiltInTemplates() {
		if tpl.ID == id {
			return tpl, true
		}
	}
	return LayoutTemplate{}, false
}

// BuildTemplateSlots resolves tpl dynamically onto the computed 1:1 square
// grid layout. Proportional widgets keep their exact aspect ratios (falling back
// to CompactColSpan×CompactRowSpan or skipping if the grid is too small).
// When allowMultiPage is true (Desktop Mode), overflow items roll over onto
// subsequent pages instead of being dropped or squashed.
func BuildTemplateSlots(tpl LayoutTemplate, lay Layout, idPrefix string, allowMultiPage bool) ([]Slot, int) {
	if tpl.ID == TemplateBlank || len(tpl.Items) == 0 || lay.Cols < 1 || lay.Rows < 1 {
		return []Slot{}, 1
	}

	items := append([]TemplateItem(nil), tpl.Items...)
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Priority < items[j].Priority
	})

	var slots []Slot
	maxPage := 0
	seq := 0

	for _, it := range items {
		cs, rs, ok := fitTemplateSpan(it, lay.Cols, lay.Rows)
		if !ok {
			continue
		}

		placed := false
		maxTryPage := 0
		if allowMultiPage {
			maxTryPage = maxPage + 1
		}
		for p := 0; p <= maxTryPage; p++ {
			col, row, found := findAnchoredSpot(lay, slots, p, cs, rs, it.Anchor)
			if !found {
				continue
			}
			seq++
			if p > maxPage {
				maxPage = p
			}
			var cfg map[string]string
			if len(it.Config) > 0 {
				cfg = make(map[string]string, len(it.Config))
				for k, v := range it.Config {
					cfg[k] = v
				}
			}
			slotID := fmt.Sprintf("%sslot-%d", idPrefix, seq)
			itemID := fmt.Sprintf("%s-item-1", slotID)
			slots = append(slots, Slot{
				ID:      slotID,
				Label:   it.Label,
				Page:    p,
				Col:     col,
				Row:     row,
				ColSpan: cs,
				RowSpan: rs,
				Items: []StackItem{
					{
						ID:     itemID,
						Label:  it.Label,
						Kind:   it.Kind,
						Config: cfg,
					},
				},
			})
			placed = true
			break
		}
		_ = placed
	}

	if slots == nil {
		slots = []Slot{}
	}
	return slots, maxPage + 1
}

func fitTemplateSpan(it TemplateItem, cols, rows int) (cs, rs int, ok bool) {
	cs, rs = max(1, it.ColSpan), max(1, it.RowSpan)
	if cs <= cols && rs <= rows {
		return cs, rs, true
	}
	if it.CompactColSpan > 0 && it.CompactRowSpan > 0 && it.CompactColSpan <= cols && it.CompactRowSpan <= rows {
		return it.CompactColSpan, it.CompactRowSpan, true
	}
	if it.AllowClamp {
		cs = min(cs, cols)
		rs = min(rs, rows)
		if cs >= 1 && rs >= 1 {
			return cs, rs, true
		}
	}
	return 0, 0, false
}

func findAnchoredSpot(lay Layout, slots []Slot, page, cs, rs int, anchor TemplateAnchor) (col, row int, ok bool) {
	var pageSlots []Slot
	for _, sl := range slots {
		if sl.Page == page {
			pageSlots = append(pageSlots, sl)
		}
	}
	maxCol := lay.Cols - cs
	maxRow := lay.Rows - rs
	if maxCol < 0 || maxRow < 0 {
		return 0, 0, false
	}

	targetCol, targetRow := 0, 0
	switch anchor {
	case AnchorTopRight:
		targetCol, targetRow = maxCol, 0
	case AnchorBottomLeft:
		targetCol, targetRow = 0, maxRow
	case AnchorBottomRight:
		targetCol, targetRow = maxCol, maxRow
	default:
		targetCol, targetRow = 0, 0
	}

	bestScore := int(1 << 30)
	bestCol, bestRow := 0, 0
	found := false

	for r := 0; r <= maxRow; r++ {
		for c := 0; c <= maxCol; c++ {
			cand := Slot{ID: "__tpl_cand__", Col: c, Row: r, ColSpan: cs, RowSpan: rs}
			if !lay.CanPlace(cand, pageSlots, "") {
				continue
			}
			// Prefer exact alignment with the anchor corner using weighted Manhattan distance
			// (horizontal edge alignment slightly stronger for side noticeboards & corner docks).
			dc := c - targetCol
			if dc < 0 {
				dc = -dc
			}
			dr := r - targetRow
			if dr < 0 {
				dr = -dr
			}
			score := dr*10 + dc*10
			switch anchor {
			case AnchorTopRight:
				// Strong preference for hugging the right edge, then top.
				score = dc*16 + dr*10
			case AnchorBottomRight:
				score = dc*14 + dr*12
			case AnchorBottomLeft:
				score = dr*14 + dc*10
			case AnchorTopLeft, AnchorAny:
				// Strongly prefer filling each horizontal row left-to-right before wrapping down.
				score = dr*40 + dc*10
			}
			if !found || score < bestScore {
				bestScore = score
				bestCol = c
				bestRow = r
				found = true
			}
		}
	}
	return bestCol, bestRow, found
}
