package grid

import "testing"

func TestProjectSlotsNonDestructiveResponsiveReflow(t *testing.T) {
	slots := []Slot{
		{ID: "a", Label: "A", Col: 0, Row: 0, ColSpan: 2, RowSpan: 1, Items: []StackItem{{ID: "i1", Kind: StackItemKindClock}}},
		{ID: "b", Label: "B", Col: 6, Row: 0, ColSpan: 4, RowSpan: 2, Items: []StackItem{{ID: "i2", Kind: StackItemKindWeatherForecast}}},
		{ID: "c", Label: "C", Col: 10, Row: 2, ColSpan: 2, RowSpan: 2, Items: []StackItem{{ID: "i3", Kind: StackItemKindAnalogClock}}},
	}

	// Wide layout fits all slots exactly as saved -> reflowed=false.
	wide := Layout{Cols: 12, Rows: 6}
	projWide, reflowWide := wide.ProjectSlots(slots)
	if reflowWide {
		t.Fatal("expected wide 12×6 layout not to reflow")
	}
	if projWide[1].Col != 6 || projWide[1].ColSpan != 4 {
		t.Fatalf("expected wide slot B unchanged, got %+v", projWide[1])
	}

	// Narrow portrait layout 4×7 forces overflow slots to pack inside bounds WITHOUT mutating input.
	portrait := Layout{Cols: 4, Rows: 7}
	projPort, reflowPort := portrait.ProjectSlots(slots)
	if !reflowPort {
		t.Fatal("expected portrait 4×7 layout to reflow overflowing slots")
	}
	for _, sl := range projPort {
		if sl.Col < 0 || sl.Row < 0 || sl.Col+sl.ColSpan > portrait.Cols || sl.Row+sl.RowSpan > portrait.Rows {
			t.Fatalf("projected slot %q out of bounds in 4×7: %+v", sl.ID, sl)
		}
	}
	// Original saved coordinates MUST remain untouched so widening restores them.
	if slots[1].Col != 6 || slots[1].Row != 0 || slots[2].Col != 10 {
		t.Fatalf("expected original slots unmutated, got %+v", slots)
	}

	// Expanding to a very narrow 3×8 layout shrinks proportional 4×2 weather_forecast to 2×1 (still 2:1!).
	slim := Layout{Cols: 3, Rows: 8}
	projSlim, reflowSlim := slim.ProjectSlots(slots)
	if !reflowSlim {
		t.Fatal("expected slim 3×8 layout to reflow")
	}
	b := projSlim[1]
	if b.Col+b.ColSpan > slim.Cols || b.Row+b.RowSpan > slim.Rows {
		t.Fatalf("slim slot B out of bounds: %+v", b)
	}
	if !HasSameAspect(b.ColSpan, b.RowSpan, 4, 2) {
		t.Fatalf("expected proportional weather_forecast to keep 2:1 ratio, got %dx%d", b.ColSpan, b.RowSpan)
	}
}
