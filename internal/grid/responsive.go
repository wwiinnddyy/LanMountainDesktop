package grid

import "sort"

// ProjectSlots computes a non-destructive responsive display projection of slots
// for the current grid layout l. In-bounds slots stay anchored in their exact saved
// coordinates; slots overflowing past l.Cols or l.Rows smoothly reflow into the
// nearest open space inside l (preserving aspect ratio for proportional widgets).
// It returns reflowed=true whenever any slot had to be repositioned or scaled.
func (l Layout) ProjectSlots(slots []Slot) (projected []Slot, reflowed bool) {
	if len(slots) == 0 || l.Cols <= 0 || l.Rows <= 0 {
		return slots, false
	}

	// Fast path: if every slot already fits inside [0..Cols, 0..Rows], avoid allocation.
	allFit := true
	for _, sl := range slots {
		if sl.Col < 0 || sl.Row < 0 || sl.ColSpan < 1 || sl.RowSpan < 1 ||
			sl.Col+sl.ColSpan > l.Cols || sl.Row+sl.RowSpan > l.Rows {
			allFit = false
			break
		}
	}
	if allFit {
		return slots, false
	}

	occupied := make([][]bool, l.Rows)
	for r := range occupied {
		occupied[r] = make([]bool, l.Cols)
	}
	canPlace := func(col, row, cw, ch int) bool {
		if col < 0 || row < 0 || cw < 1 || ch < 1 || col+cw > l.Cols || row+ch > l.Rows {
			return false
		}
		for r := row; r < row+ch; r++ {
			for c := col; c < col+cw; c++ {
				if occupied[r][c] {
					return false
				}
			}
		}
		return true
	}
	mark := func(col, row, cw, ch int) {
		for r := row; r < row+ch && r < l.Rows; r++ {
			for c := col; c < col+cw && c < l.Cols; c++ {
				occupied[r][c] = true
			}
		}
	}
	firstFree := func(cw, ch int) (int, int, bool) {
		if cw > l.Cols || ch > l.Rows || cw < 1 || ch < 1 {
			return 0, 0, false
		}
		for r := 0; r <= l.Rows-ch; r++ {
			for c := 0; c <= l.Cols-cw; c++ {
				if canPlace(c, r, cw, ch) {
					return c, r, true
				}
			}
		}
		return 0, 0, false
	}

	projected = make([]Slot, len(slots))
	copy(projected, slots)

	// Pass 1: anchor every slot that fits cleanly in its original saved spot.
	var overflowIdx []int
	for i, sl := range projected {
		if canPlace(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan) {
			mark(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
		} else {
			overflowIdx = append(overflowIdx, i)
		}
	}

	// Preserve natural top-to-bottom, left-to-right reading order while packing overflow.
	sort.SliceStable(overflowIdx, func(a, b int) bool {
		sa, sb := projected[overflowIdx[a]], projected[overflowIdx[b]]
		if sa.Row != sb.Row {
			return sa.Row < sb.Row
		}
		if sa.Col != sb.Col {
			return sa.Col < sb.Col
		}
		return sa.ID < sb.ID
	})

	// Pass 2: reflow overflowing slots into the nearest free space without losing ratio.
	for _, idx := range overflowIdx {
		sl := projected[idx]
		reflowed = true

		// First try keeping original span.
		if c, r, ok := firstFree(sl.ColSpan, sl.RowSpan); ok {
			sl.Col, sl.Row = c, r
			mark(c, r, sl.ColSpan, sl.RowSpan)
			projected[idx] = sl
			continue
		}

		// Try reduced display span (proportional steps first for real widgets).
		placed := false
		if sl.IsProportional() {
			baseW, baseH, _ := sl.ProportionalBase()
			maxK := min(l.Cols/baseW, l.Rows/baseH)
			for k := maxK; k >= 1; k-- {
				cw, ch := k*baseW, k*baseH
				if c, r, ok := firstFree(cw, ch); ok {
					sl.Col, sl.Row, sl.ColSpan, sl.RowSpan = c, r, cw, ch
					mark(c, r, cw, ch)
					placed = true
					break
				}
			}
		} else {
			targetW := min(sl.ColSpan, l.Cols)
			targetH := min(sl.RowSpan, l.Rows)
			for ch := targetH; ch >= 1 && !placed; ch-- {
				for cw := targetW; cw >= 1 && !placed; cw-- {
					if c, r, ok := firstFree(cw, ch); ok {
						sl.Col, sl.Row, sl.ColSpan, sl.RowSpan = c, r, cw, ch
						mark(c, r, cw, ch)
						placed = true
					}
				}
			}
		}

		if !placed {
			// Last-resort clamp inside the grid so the widget remains visible instead of clipped.
			cw, ch := min(max(sl.ColSpan, 1), l.Cols), min(max(sl.RowSpan, 1), l.Rows)
			if sl.IsProportional() {
				baseW, baseH, _ := sl.ProportionalBase()
				if k := min(l.Cols/baseW, l.Rows/baseH); k >= 1 {
					cw, ch = k*baseW, k*baseH
				}
			}
			col := min(max(sl.Col, 0), max(0, l.Cols-cw))
			row := min(max(sl.Row, 0), max(0, l.Rows-ch))
			sl.Col, sl.Row, sl.ColSpan, sl.RowSpan = col, row, cw, ch
		}
		projected[idx] = sl
	}

	return projected, reflowed
}
