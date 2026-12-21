package app

// Unified optical sizing constants shared across desktop slots, clock widgets,
// and weather widgets so every card keeps one consistent, calm breathing margin
// (zero double-padding) across all grid densities and aspect ratios.
const (
	// Optical outer card safe margin as a fraction of the slot's short side.
	// Balanced between iOS (~10%, airy) and compact PC cards (~4.5%, cramped).
	widgetPadRatio = float32(0.065)
	widgetPadMin   = float32(4)
	widgetPadMax   = float32(14)

	// Reference inner heights for 1.0x normalized optical design coordinates.
	widgetRefWideW   = float32(292)
	widgetRefWideH   = float32(138)
	widgetRefWide2W  = float32(548)
	widgetRefWide2H  = float32(258)
	widgetRefSquareS = float32(266)
	widgetRefMiniS   = float32(124)

	// Target circular dial diameter fraction of the outer square card's short side.
	widgetSquareDialOuterRatio = float32(0.805)
	widgetWideDialInnerRatio   = float32(0.82)
)

// WidgetCardPad computes the single optical safe padding for a slot card.
// Full-bleed widgets (such as Markdown Noticeboard) opt into 0 padding.
func WidgetCardPad(slotW, slotH float32, fullBleed bool) float32 {
	if fullBleed {
		return 0
	}
	if slotW <= 0 || slotH <= 0 {
		return 10
	}
	return clampf32(min(slotW, slotH)*widgetPadRatio, widgetPadMin, widgetPadMax)
}

// WidgetMetrics holds optically balanced, mathematically derived layout metrics
// computed from a widget's inner drawable bounding box (already inset by WidgetCardPad).
type WidgetMetrics struct {
	InnerW float32
	InnerH float32
	Short  float32
	Aspect float32
	Wide   bool
	// OuterShort approximates the original slot short side (pre-pad) for elements
	// such as circular dials whose visual balance is judged against the outer frame.
	OuterShort float32
}

// ComputeWidgetMetrics derives unified optical geometry for any widget card.
func ComputeWidgetMetrics(colSpan, rowSpan int, cardW, cardH float32) WidgetMetrics {
	w, h := effectiveClockBox(colSpan, rowSpan, cardW, cardH)
	short := min(w, h)
	aspect := float32(1)
	if h > 0 {
		aspect = w / h
	}
	// Invert WidgetCardPad: inner = outer * (1 - 2*r)  =>  outer ≈ inner / (1 - 2*r)
	estOuter := short / (1 - 2*widgetPadRatio)
	maxAllowed := short + 2*widgetPadMax
	if estOuter > maxAllowed {
		estOuter = maxAllowed
	}
	return WidgetMetrics{
		InnerW:     w,
		InnerH:     h,
		Short:      short,
		Aspect:     aspect,
		Wide:       isWideRatio(colSpan, rowSpan, w, h),
		OuterShort: estOuter,
	}
}

// ScaleFit returns a uniform scale factor mapping a logical reference box
// (refW × refH) cleanly inside (m.InnerW × m.InnerH) with strict parity across
// all grid densities and integer span multiples (e.g. 2×1 ↔ 4×2 ↔ 6×3).
func (m WidgetMetrics) ScaleFit(refW, refH float32) float32 {
	return clockScale(m.InnerW, m.InnerH, refW, refH)
}

// ScaleWide returns the normalized 2:1 optical scale (compact reference ~292×138).
func (m WidgetMetrics) ScaleWide() float32 {
	return m.ScaleFit(widgetRefWideW, widgetRefWideH)
}

// ScaleWideDetail returns the normalized 2:1 detailed optical scale (~548×258).
func (m WidgetMetrics) ScaleWideDetail() float32 {
	return m.ScaleFit(widgetRefWide2W, widgetRefWide2H)
}

// ScaleSquare returns the normalized 1:1 optical scale (~266×266).
func (m WidgetMetrics) ScaleSquare() float32 {
	return m.ScaleFit(widgetRefSquareS, widgetRefSquareS)
}

// ScaleMini returns the normalized 1×1 optical scale (~124×124).
func (m WidgetMetrics) ScaleMini() float32 {
	return m.ScaleFit(widgetRefMiniS, widgetRefMiniS)
}

// SquareDialSize returns the optically balanced circular dial diameter for a 1:1 card.
// Judged directly against the outer card frame (~80.5%) so the breathing ring
// stays calm and harmonious at every density.
func (m WidgetMetrics) SquareDialSize() float32 {
	d := m.OuterShort * widgetSquareDialOuterRatio
	maxInner := m.Short * 0.94
	if d > maxInner {
		d = maxInner
	}
	return d
}

// WideDialSize returns the balanced circular dial diameter for a 2:1 card.
func (m WidgetMetrics) WideDialSize() float32 {
	return m.InnerH * widgetWideDialInnerRatio
}

// Gap returns a proportional spacing step derived from the card's short side.
func (m WidgetMetrics) Gap(ratio float32) float32 {
	return max(float32(1.5), m.Short*ratio)
}
