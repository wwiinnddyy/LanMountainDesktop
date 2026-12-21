package grid

import (
	"math"
	"path/filepath"
	"testing"
)

func TestSquareLayoutLandscapeAndPortrait(t *testing.T) {
	cfg := Config{Density: 5, Gap: 10, PaddingX: 20, PaddingY: 20, Radius: RadiusStandard}

	// Landscape: Density=5 rows, availH = 540 -> cell = (540-40)/5 = 100
	// availW = 900 -> cols = floor((900+10)/(100+10)) = 8
	lay := cfg.ComputeLayout(940, 580)
	if lay.Rows != 5 || lay.Cols != 8 {
		t.Fatalf("expected 8x5 landscape grid, got %dx%d", lay.Cols, lay.Rows)
	}
	if math.Abs(float64(lay.CellSize-100)) > 0.01 {
		t.Fatalf("expected 100 DIP square cell, got %v", lay.CellSize)
	}

	// Every single cell must be strictly 1:1 square.
	r1 := lay.SlotRect(1, 2, 1, 1)
	if math.Abs(float64(r1.W-r1.H)) > 0.001 {
		t.Fatalf("cell must be 1:1 square, got %vx%v", r1.W, r1.H)
	}

	// Portrait: Density=5 cols
	port := cfg.ComputeLayout(580, 940)
	if port.Cols != 5 || port.Rows != 8 {
		t.Fatalf("expected 5x8 portrait grid, got %dx%d", port.Cols, port.Rows)
	}
	if math.Abs(float64(port.CellSize-100)) > 0.01 {
		t.Fatalf("expected 100 DIP square cell in portrait, got %v", port.CellSize)
	}
}

func TestCellAtAndSnapDelta(t *testing.T) {
	cfg := Config{Density: 4, Gap: 10, PaddingX: 20, PaddingY: 20}
	// availH = 430 -> cell = 100, step = 110
	lay := cfg.ComputeLayout(900, 470)
	r := lay.SlotRect(2, 1, 1, 1)
	col, row, ok := lay.CellAt(r.X+r.W/2, r.Y+r.H/2)
	if !ok || col != 2 || row != 1 {
		t.Fatalf("expected cell (2,1), got (%d,%d,ok=%v)", col, row, ok)
	}
	if _, _, ok := lay.CellAt(1, 1); ok {
		t.Fatalf("expected point outside grid bounds to return ok=false")
	}

	dCol, dRow := lay.SnapDelta(220, -108)
	if dCol != 2 || dRow != -1 {
		t.Fatalf("expected snap delta (2,-1), got (%d,%d)", dCol, dRow)
	}
}

func TestOverlapAndFindFirstFit(t *testing.T) {
	lay := DefaultConfig().ComputeLayout(1320, 794)
	slots := []Slot{
		{ID: "a", Col: 0, Row: 0, ColSpan: 4, RowSpan: 2},
		{ID: "b", Col: 4, Row: 0, ColSpan: 4, RowSpan: 2},
	}

	if lay.CanPlace(Slot{ID: "c", Col: 2, Row: 1, ColSpan: 2, RowSpan: 2}, slots, "") {
		t.Fatalf("expected overlap rejection")
	}
	if !lay.CanPlace(Slot{ID: "a", Col: 0, Row: 0, ColSpan: 4, RowSpan: 2}, slots, "a") {
		t.Fatalf("expected slot to be valid when ignoring itself")
	}

	col, row, ok := lay.FindFirstFit(2, 2, slots)
	if !ok || col != 0 || row != 2 {
		t.Fatalf("expected first fit (0,2), got (%d,%d,ok=%v)", col, row, ok)
	}
}

func TestReflowPreviewArrangeAndPersistence(t *testing.T) {
	cfg := Config{Density: 4, Gap: 10, PaddingX: 16, PaddingY: 16, Radius: RadiusRelaxed, ShowGrid: true}
	lay := cfg.ComputeLayout(1000, 560)
	all := []Slot{
		{ID: "a", Label: "A", Col: 0, Row: 0, ColSpan: 2, RowSpan: 2},
		{ID: "b", Label: "B", Col: 2, Row: 0, ColSpan: 2, RowSpan: 2},
	}

	cand := Slot{ID: "a", Label: "A", Col: 2, Row: 0, ColSpan: 2, RowSpan: 2}
	arranged, ok := lay.PreviewArrange(cand, all)
	if !ok || len(arranged) != 2 || Overlaps(arranged[0], arranged[1]) {
		t.Fatalf("unexpected arranged result (ok=%v): %+v", ok, arranged)
	}

	path := filepath.Join(t.TempDir(), "layout.json")
	snap := Snapshot{Config: cfg, Slots: arranged}
	if err := SaveTo(path, snap); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if loaded.Config.Density != 4 || len(loaded.Slots) != 2 {
		t.Fatalf("unexpected loaded snapshot: %+v", loaded)
	}
}

func TestFullscreenEdgeToEdgeSquareFill(t *testing.T) {
	cfg := Config{Density: 4, Gap: 10, PaddingX: 16, PaddingY: 16}
	cases := []struct {
		name string
		w, h float32
	}{
		{"1080p 16:9", 1920, 1036},
		{"125% DPI 16:9", 1536, 820},
		{"150% DPI 16:9", 1280, 676},
		{"16:10", 1280, 756},
		{"Surface 3:2", 1440, 916},
		{"Ultrawide 21:9", 3440, 1396},
		{"Portrait tablet", 800, 1236},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lay := cfg.ComputeLayout(tc.w, tc.h)
			// Every 1×1 cell must remain strictly 1:1 square.
			cell := lay.SlotRect(0, 0, 1, 1)
			if math.Abs(float64(cell.W-cell.H)) > 0.01 {
				t.Fatalf("cell not square: %vx%v", cell.W, cell.H)
			}
			// Left/right margins must equal PaddingX and top/bottom must equal PaddingY
			// (zero wide blank strips on either side).
			if math.Abs(float64(lay.OriginX-cfg.PaddingX)) > 0.5 {
				t.Fatalf("expected OriginX=%v, got %v (gridW=%v, canvasW=%v)", cfg.PaddingX, lay.OriginX, lay.GridW, tc.w)
			}
			if math.Abs(float64((tc.w-lay.OriginX-lay.GridW)-cfg.PaddingX)) > 0.5 {
				t.Fatalf("expected right margin=%v, got %v", cfg.PaddingX, tc.w-lay.OriginX-lay.GridW)
			}
			if math.Abs(float64(lay.OriginY-cfg.PaddingY)) > 0.5 {
				t.Fatalf("expected OriginY=%v, got %v (gridH=%v, canvasH=%v)", cfg.PaddingY, lay.OriginY, lay.GridH, tc.h)
			}
			if math.Abs(float64((tc.h-lay.OriginY-lay.GridH)-cfg.PaddingY)) > 0.5 {
				t.Fatalf("expected bottom margin=%v, got %v", cfg.PaddingY, tc.h-lay.OriginY-lay.GridH)
			}
			if lay.GapX < cfg.Gap-0.01 || lay.GapY < cfg.Gap-0.01 {
				t.Fatalf("gaps shrunk below baseGap %v: gapX=%v gapY=%v", cfg.Gap, lay.GapX, lay.GapY)
			}
		})
	}
}
