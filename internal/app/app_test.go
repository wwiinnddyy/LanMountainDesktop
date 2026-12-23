package app

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/internal/plugin"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestNewStateDefaults(t *testing.T) {
	st := NewState()
	if st.Grid.Density != grid.DefaultDensity {
		t.Fatalf("unexpected default density: %d", st.Grid.Density)
	}
	lay := st.CurrentLayout()
	cell := lay.SlotRect(0, 0, 1, 1)
	if math.Abs(float64(cell.W-cell.H)) > 0.001 {
		t.Fatalf("expected 1:1 square cell, got %vx%v", cell.W, cell.H)
	}
	if len(st.Slots) == 0 {
		t.Fatalf("expected starter placeholder slots")
	}
	if st.EditMode {
		t.Fatalf("expected browse mode (EditMode=false) by default on app launch")
	}
}

func TestSlotAddMoveResizeRemove(t *testing.T) {
	st := NewState()
	st.ClearSlots()
	if len(st.Slots) != 0 {
		t.Fatalf("expected empty slots after ClearSlots")
	}

	s1, ok := st.AddSlot(2, 2)
	if !ok {
		t.Fatalf("expected AddSlot to succeed")
	}
	if st.SelectedSlotID != s1.ID {
		t.Fatalf("expected newly added slot to be selected")
	}

	s2, ok := st.AddSlotAt(2, 0)
	if !ok {
		t.Fatalf("expected AddSlotAt to succeed")
	}
	if grid.Overlaps(s1, s2) {
		t.Fatalf("slots should not overlap: %+v and %+v", s1, s2)
	}

	st.SelectSlot(s2.ID)
	if st.UpdateSelectedSlot(func(sl *grid.Slot) { sl.Col = 0; sl.Row = 0 }) {
		t.Fatalf("expected overlapping update to be rejected")
	}

	if !st.RemoveSelectedSlot() {
		t.Fatalf("expected RemoveSelectedSlot to succeed")
	}
	if len(st.Slots) != 1 {
		t.Fatalf("expected 1 slot left, got %d", len(st.Slots))
	}
}

func TestAppearanceAndPresetReflow(t *testing.T) {
	st := NewState()
	presets := grid.BuiltInPresets()
	st.ApplyPreset(presets[0]) // large density = 4
	if st.Grid.Density != 4 {
		t.Fatalf("expected density 4 preset, got %d", st.Grid.Density)
	}
	for i := 0; i < len(st.Slots); i++ {
		for j := i + 1; j < len(st.Slots); j++ {
			if grid.Overlaps(st.Slots[i], st.Slots[j]) {
				t.Fatalf("slots overlapped after preset reflow: %+v vs %+v", st.Slots[i], st.Slots[j])
			}
		}
	}

	st.ToggleDarkMode()
	st.SetSurfaceMaterial(tinadecui.SurfaceMaterialFrosted)
	tok := st.Tokens(true)
	if !tok.Dark || !tok.Vibrancy || tok.SurfaceMaterial != tinadecui.SurfaceMaterialFrosted {
		t.Fatalf("unexpected tokens: dark=%v vibrancy=%v material=%v", tok.Dark, tok.Vibrancy, tok.SurfaceMaterial)
	}
}

func newDesktopTestApp(t *testing.T) (*App, *ui.Tester, grid.Layout) {
	t.Helper()
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.EditMode = true
	a.State.ClearSlotsIn(false)
	a.State.BoardSlots = []grid.Slot{
		{ID: "board-slot-1", Label: "插槽 01", Col: 0, Row: 0, ColSpan: 2, RowSpan: 2},
	}
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)
	return a, tt, a.State.CurrentLayout()
}

func TestMouseDragMoveSlot(t *testing.T) {
	a, tt, lay := newDesktopTestApp(t)
	sr := lay.SlotRect(0, 0, 2, 2)
	dst := lay.SlotRect(2, 2, 2, 2)

	from := ui.Point{X: sr.X + sr.W/2, Y: topBarHeight + sr.Y + sr.H/2}
	to := ui.Point{X: dst.X + dst.W/2, Y: topBarHeight + dst.Y + dst.H/2}
	tt.Drag(from, to)

	got := a.State.BoardSlots[0]
	if got.Col != 2 || got.Row != 2 {
		t.Fatalf("expected slot moved to (2,2) via mouse drag, got (%d,%d)", got.Col, got.Row)
	}
}

func TestMouseResizeHandles(t *testing.T) {
	a, tt, lay := newDesktopTestApp(t)
	stepX, stepY := lay.StepX(), lay.StepY()

	// Corner resize (+1 col, +1 row) -> 3x3
	sr := lay.SlotRect(0, 0, 2, 2)
	from := ui.Point{X: sr.X + sr.W - 8, Y: topBarHeight + sr.Y + sr.H - 8}
	to := ui.Point{X: from.X + stepX, Y: from.Y + stepY}
	tt.Drag(from, to)

	got := a.State.BoardSlots[0]
	if got.ColSpan != 3 || got.RowSpan != 3 {
		t.Fatalf("expected corner resize to 3x3, got %dx%d", got.ColSpan, got.RowSpan)
	}
	tt.Advance(600 * time.Millisecond)

	// Right edge resize (+1 col) -> 4x3
	sr = lay.SlotRect(got.Col, got.Row, got.ColSpan, got.RowSpan)
	from = ui.Point{X: sr.X + sr.W - 4, Y: topBarHeight + sr.Y + sr.H/2}
	to = ui.Point{X: from.X + stepX, Y: from.Y}
	tt.Drag(from, to)

	got = a.State.BoardSlots[0]
	if got.ColSpan != 4 || got.RowSpan != 3 {
		t.Fatalf("expected right-edge resize to 4x3, got %dx%d", got.ColSpan, got.RowSpan)
	}
	tt.Advance(600 * time.Millisecond)

	// Bottom edge resize (+1 row) -> 4x4
	sr = lay.SlotRect(got.Col, got.Row, got.ColSpan, got.RowSpan)
	from = ui.Point{X: sr.X + sr.W/2, Y: topBarHeight + sr.Y + sr.H - 4}
	to = ui.Point{X: from.X, Y: from.Y + stepY}
	tt.Drag(from, to)

	got = a.State.BoardSlots[0]
	if got.ColSpan != 4 || got.RowSpan != 4 {
		t.Fatalf("expected bottom-edge resize to 4x4, got %dx%d", got.ColSpan, got.RowSpan)
	}
}

func TestTouchDragAndResizeSlot(t *testing.T) {
	a, tt, lay := newDesktopTestApp(t)
	stepX, stepY := lay.StepX(), lay.StepY()

	// Touch drag move (+2 cols, +1 row)
	sr := lay.SlotRect(0, 0, 2, 2)
	start := ui.Point{X: sr.X + sr.W/2, Y: topBarHeight + sr.Y + sr.H/2}
	end := ui.Point{X: start.X + 2*stepX, Y: start.Y + stepY}
	tt.Touch(1, ui.TouchBegan, start)
	tt.Touch(1, ui.TouchMoved, ui.Point{X: start.X + stepX, Y: start.Y + stepY})
	tt.Touch(1, ui.TouchMoved, end)
	tt.Touch(1, ui.TouchEnded, end)

	got := a.State.BoardSlots[0]
	if got.Col != 2 || got.Row != 1 {
		t.Fatalf("expected slot moved to (2,1) via touch drag, got (%d,%d)", got.Col, got.Row)
	}
	tt.Advance(600 * time.Millisecond)

	// Touch resize via 36x36 bottom-right corner handle (+1 col, +1 row) -> 3x3
	sr = lay.SlotRect(got.Col, got.Row, got.ColSpan, got.RowSpan)
	hStart := ui.Point{X: sr.X + sr.W - 14, Y: topBarHeight + sr.Y + sr.H - 14}
	hEnd := ui.Point{X: hStart.X + stepX, Y: hStart.Y + stepY}
	tt.Touch(2, ui.TouchBegan, hStart)
	tt.Touch(2, ui.TouchMoved, hEnd)
	tt.Touch(2, ui.TouchEnded, hEnd)

	got = a.State.BoardSlots[0]
	if got.ColSpan != 3 || got.RowSpan != 3 {
		t.Fatalf("expected slot resized to 3x3 via touch, got %dx%d", got.ColSpan, got.RowSpan)
	}
}

func TestSelectionAndMobileReflow(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.EditMode = true
	a.State.BoardSlots = []grid.Slot{
		{ID: "board-slot-1", Label: "插槽 01", Col: 0, Row: 0, ColSpan: 2, RowSpan: 2},
		{ID: "board-slot-2", Label: "插槽 02", Col: 2, Row: 0, ColSpan: 2, RowSpan: 2},
	}
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)
	lay := a.State.CurrentLayout()

	// Click board-slot-1 selects it cleanly.
	r1 := lay.SlotRect(0, 0, 2, 2)
	tt.ClickAt(ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2})
	if a.State.SelectedSlotID != "board-slot-1" {
		t.Fatalf("expected board-slot-1 selected after click, got %q", a.State.SelectedSlotID)
	}

	// Click empty canvas deselects cleanly.
	empty := lay.SlotRect(lay.Cols-1, lay.Rows-1, 1, 1)
	tt.ClickAt(ui.Point{X: empty.X + empty.W/2, Y: topBarHeight + empty.Y + empty.H/2})
	if a.State.SelectedSlotID != "" {
		t.Fatalf("expected selection cleared after clicking empty space, got %q", a.State.SelectedSlotID)
	}

	// Drag board-slot-1 onto board-slot-2's outer edge (1 col right): triggers mobile neighbor reflow (no merge).
	r2 := lay.SlotRect(2, 0, 2, 2)
	tt.Drag(
		ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2},
		ui.Point{X: r2.X + 8, Y: topBarHeight + r2.Y + 8},
	)
	s1, _ := a.State.SlotByID("board-slot-1")
	s2, _ := a.State.SlotByID("board-slot-2")
	if s1.Col != 1 || s1.Row != 0 {
		t.Fatalf("expected board-slot-1 at (1,0) via edge reflow, got (%d,%d)", s1.Col, s1.Row)
	}
	if grid.Overlaps(s1, s2) {
		t.Fatalf("expected board-slot-2 to reflow cleanly without overlap: s1=%+v s2=%+v", s1, s2)
	}
}

func TestDragCenterMergesStack(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.EditMode = true
	a.State.BoardSlots = []grid.Slot{
		{ID: "board-slot-1", Label: "插槽 01", Col: 0, Row: 0, ColSpan: 2, RowSpan: 2},
		{ID: "board-slot-2", Label: "插槽 02", Col: 2, Row: 0, ColSpan: 2, RowSpan: 2},
	}
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)
	lay := a.State.CurrentLayout()

	// Drag board-slot-1 squarely onto board-slot-2's CENTER merge zone -> merges into 2-layer stack.
	r1 := lay.SlotRect(0, 0, 2, 2)
	r2 := lay.SlotRect(2, 0, 2, 2)
	tt.Drag(
		ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2},
		ui.Point{X: r2.X + r2.W/2, Y: topBarHeight + r2.Y + r2.H/2},
	)
	if len(a.State.BoardSlots) != 1 {
		t.Fatalf("expected 1 merged stack slot, got %d", len(a.State.BoardSlots))
	}
	merged := a.State.BoardSlots[0]
	if merged.ID != "board-slot-2" || merged.StackCount() != 2 {
		t.Fatalf("expected board-slot-2 with 2 stacked items, got %+v", merged)
	}
}

func TestStackLifecycleAndCarouselSwipe(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.OpenStackOverlay("slot-1")
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, winW, winH)

	sl, ok := a.State.SlotByID("slot-1")
	if !ok || sl.StackCount() != 3 || sl.ClampedActiveIndex() != 0 {
		t.Fatalf("expected starter 3-layer stack at index 0, got %+v", sl)
	}

	// Swipe left inside the carousel stage to advance from layer 0 -> layer 1.
	tt.Drag(
		ui.Point{X: winW/2 + 80, Y: winH / 2},
		ui.Point{X: winW/2 - 80, Y: winH / 2},
	)
	sl, _ = a.State.SlotByID("slot-1")
	if sl.ClampedActiveIndex() != 1 {
		t.Fatalf("expected carousel swipe to switch to layer 1, got %d", sl.ClampedActiveIndex())
	}

	// Touch swipe right to go back from layer 1 -> layer 0.
	tt.Touch(5, ui.TouchBegan, ui.Point{X: winW/2 - 60, Y: winH / 2})
	tt.Touch(5, ui.TouchMoved, ui.Point{X: winW/2 + 80, Y: winH / 2})
	tt.Touch(5, ui.TouchEnded, ui.Point{X: winW/2 + 80, Y: winH / 2})
	sl, _ = a.State.SlotByID("slot-1")
	if sl.ClampedActiveIndex() != 0 {
		t.Fatalf("expected touch swipe to switch back to layer 0, got %d", sl.ClampedActiveIndex())
	}

	// Add, reorder, unstack, and remove stack item.
	if _, ok := a.State.AddItemToStack("slot-1"); !ok {
		t.Fatal("AddItemToStack failed")
	}
	if !a.State.MoveStackItem("slot-1", 3, -1) {
		t.Fatal("MoveStackItem failed")
	}
	if _, ok := a.State.UnstackItem("slot-1", 0); !ok {
		t.Fatal("UnstackItem failed")
	}
	sl, _ = a.State.SlotByID("slot-1")
	if sl.StackCount() != 3 {
		t.Fatalf("expected 3 items remaining in stack after add+unstack, got %d", sl.StackCount())
	}
}

func TestSwipeTrackerPhysics(t *testing.T) {
	base := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	// 1. Short fast flick left (< 54px distance, high velocity) -> advances +1.
	var flick SwipeTracker
	flick.ResetAt(200, base)
	flick.AddAt(190, base.Add(18*time.Millisecond))
	flick.AddAt(172, base.Add(36*time.Millisecond))
	d := flick.Resolve(54, 340, 2000, 2)
	if d.Steps != 1 {
		t.Fatalf("expected short fast flick to advance +1, got %+v", d)
	}
	if d.Velocity >= -340 {
		t.Fatalf("expected high negative velocity, got %.1f", d.Velocity)
	}

	// 2. Very fast strong full flick left -> advances +2 when maxSteps >= 2.
	var strong SwipeTracker
	strong.ResetAt(360, base)
	strong.AddAt(320, base.Add(15*time.Millisecond))
	strong.AddAt(260, base.Add(30*time.Millisecond))
	strong.AddAt(190, base.Add(45*time.Millisecond))
	dStrong := strong.Resolve(54, 340, 2000, 2)
	if dStrong.Steps != 2 {
		t.Fatalf("expected strong flick to advance +2, got %+v", dStrong)
	}

	// 3. Slow short drag -> snaps back (0).
	var slow SwipeTracker
	slow.ResetAt(200, base)
	slow.AddAt(192, base.Add(120*time.Millisecond))
	slow.AddAt(184, base.Add(240*time.Millisecond))
	dSlow := slow.Resolve(54, 340, 2000, 2)
	if dSlow.Steps != 0 {
		t.Fatalf("expected slow short drag to snap back (0), got %+v", dSlow)
	}

	// 4. Crisp acceleration surge over short distance -> advances +1.
	var accel SwipeTracker
	accel.ResetAt(200, base)
	accel.AddAt(198, base.Add(20*time.Millisecond))
	accel.AddAt(192, base.Add(40*time.Millisecond))
	accel.AddAt(178, base.Add(60*time.Millisecond))
	dAccel := accel.Resolve(54, 520, 1500, 1)
	if dAccel.Steps != 1 {
		t.Fatalf("expected accelerating wrist flick to advance +1, got %+v", dAccel)
	}

	// 5. Pull left then sharply reverse right -> cancels flip (0).
	var rev SwipeTracker
	rev.ResetAt(200, base)
	rev.AddAt(150, base.Add(40*time.Millisecond))
	rev.AddAt(165, base.Add(60*time.Millisecond))
	dRev := rev.Resolve(54, 340, 2000, 2)
	if dRev.Steps != 0 {
		t.Fatalf("expected reversed drag not to flip, got %+v", dRev)
	}
}

func TestCardDeskTiltDeterministic(t *testing.T) {
	if got := cardDeskTilt("slot-1-item-1", 0); got != 0 {
		t.Fatalf("expected active front card tilt 0, got %.2f", got)
	}
	t1 := cardDeskTilt("slot-1-item-2", 1)
	t2 := cardDeskTilt("slot-1-item-2", 1)
	if t1 == 0 || t1 != t2 {
		t.Fatalf("expected deterministic non-zero tilt for back card, got %.2f vs %.2f", t1, t2)
	}
}

func TestBrowseModeDoesNotSelectSlot(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.EditMode = true
	a.State.SelectedSlotID = "slot-1"
	a.State.ToggleEditMode() // exit edit mode -> browse mode; must clear selection
	if a.State.EditMode || a.State.SelectedSlotID != "" {
		t.Fatalf("expected browse mode with cleared selection, got edit=%v sel=%q", a.State.EditMode, a.State.SelectedSlotID)
	}
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)

	lay := a.State.CurrentLayout()
	r1 := lay.SlotRect(0, 0, 2, 2)
	// Swipe vertically in browse mode -> must flip card WITHOUT selecting slot.
	tt.Drag(
		ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2 + 40},
		ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2 - 60},
	)
	if a.State.SelectedSlotID != "" {
		t.Fatalf("expected no selection in browse mode after mouse swipe, got %q", a.State.SelectedSlotID)
	}
	sl, _ := a.State.SlotByID("board-slot-1")
	if sl.ClampedActiveIndex() != 1 {
		t.Fatalf("expected browse swipe to flip stack to layer 1, got %d", sl.ClampedActiveIndex())
	}

	// Touch swipe in browse mode -> also no selection.
	tt.Touch(9, ui.TouchBegan, ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2 - 40})
	tt.Touch(9, ui.TouchMoved, ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2 + 60})
	tt.Touch(9, ui.TouchEnded, ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2 + 60})
	if a.State.SelectedSlotID != "" {
		t.Fatalf("expected no selection in browse mode after touch swipe, got %q", a.State.SelectedSlotID)
	}
}

func TestStackTiltToggleAndPersistence(t *testing.T) {
	a := New()
	if !a.State.StackTiltEnabled {
		t.Fatal("expected StackTiltEnabled default true")
	}
	path := t.TempDir() + "/layout.json"
	a.State.layoutPath = path
	a.State.ToggleStackTilt()
	if a.State.StackTiltEnabled {
		t.Fatal("expected StackTiltEnabled false after toggle")
	}
	snap, err := grid.LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if !snap.DisableStackTilt {
		t.Fatal("expected DisableStackTilt persisted as true")
	}
}

func TestMismatchedSizeCannotMerge(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.EditMode = true
	a.State.Slots = []grid.Slot{
		{ID: "slot-1", Label: "窄卡", Col: 0, Row: 0, ColSpan: 2, RowSpan: 1},
		{ID: "slot-2", Label: "大卡", Col: 2, Row: 0, ColSpan: 2, RowSpan: 2},
	}
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	a.syncAll()

	// Direct MergeSlots must reject mismatched sizes.
	if a.State.MergeSlots("slot-1", "slot-2") {
		t.Fatal("expected MergeSlots to reject mismatched sizes (2x1 vs 2x2)")
	}

	// Dragging slot-1 (2x1) onto center of slot-2 (2x2) must NOT merge.
	tt := ui.NewTester(a.View, winW, winH)
	lay := a.State.CurrentLayout()
	r1 := lay.SlotRect(0, 0, 2, 1)
	r2 := lay.SlotRect(2, 0, 2, 2)
	tt.Drag(
		ui.Point{X: r1.X + r1.W/2, Y: topBarHeight + r1.Y + r1.H/2},
		ui.Point{X: r2.X + r2.W/2, Y: topBarHeight + r2.Y + r2.H/2},
	)
	if len(a.State.Slots) != 2 {
		t.Fatalf("expected mismatched slots NOT to merge, got %d slots", len(a.State.Slots))
	}
}

func TestUnstackRemovesGhostAndKeepsCarouselSwiping(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.OpenStackOverlay("slot-1")
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, winW, winH)

	// 1. Drag the active card UP straight out of the expanded stack (3 -> 2 layers).
	tt.Drag(
		ui.Point{X: winW / 2, Y: winH / 2},
		ui.Point{X: winW / 2, Y: winH/2 - 140},
	)
	sl, ok := a.State.SlotByID("slot-1")
	if !ok || sl.StackCount() != 2 {
		t.Fatalf("expected slot-1 with 2 layers after drag-to-unstack, got %+v", sl)
	}
	// Newly unstacked slot MUST preserve exact 2x2 size.
	var unstacked grid.Slot
	for _, s := range a.State.Slots {
		if s.ID != "slot-1" && s.Label == "组件 A · 概览" {
			unstacked = s
		}
	}
	if unstacked.ColSpan != 2 || unstacked.RowSpan != 2 {
		t.Fatalf("expected unstacked slot to preserve 2x2 size, got %+v", unstacked)
	}
	// Ghost item slot-1-item-1 must be gone from rendered overlay card IDs.
	for _, txt := range tt.Texts() {
		if txt == "slot-1-item-1" {
			t.Fatalf("removed item slot-1-item-1 still rendered as ghost card in overlay")
		}
	}
	// Flying card animation should have been spawned!
	if len(a.State.FlyingCards) == 0 {
		t.Fatalf("expected flying card animation on unstack")
	}
	// Swiping left on the remaining 2-layer stack must switch cleanly from layer 0 -> layer 1.
	tt.Drag(
		ui.Point{X: winW/2 + 80, Y: winH / 2},
		ui.Point{X: winW/2 - 80, Y: winH / 2},
	)
	sl, _ = a.State.SlotByID("slot-1")
	if sl.ClampedActiveIndex() != 1 {
		t.Fatalf("expected swipe after unstack to switch to layer 1, got %d", sl.ClampedActiveIndex())
	}

	// 2. Drag the active card UP again (2 -> 1 layer) -> triggers smooth close!
	tt.Drag(
		ui.Point{X: winW / 2, Y: winH / 2},
		ui.Point{X: winW / 2, Y: winH/2 - 140},
	)
	tt.Advance(400 * time.Millisecond)
	if a.State.StackOverlaySlotID != "" {
		t.Fatalf("expected overlay to close after unstacking down to 1 layer, got %q", a.State.StackOverlaySlotID)
	}
}

func TestStackedSlotCannotResize(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	a.State.SelectedSlotID = "slot-1" // starter 3-layer real stack

	if a.State.UpdateSelectedSlot(func(sl *grid.Slot) { sl.ColSpan = 3 }) {
		t.Fatal("expected UpdateSelectedSlot to block resizing a stacked slot")
	}

	sl, _ := a.State.SlotByID("slot-1")
	a.State.Drag = DragState{Kind: DragResizeCorner, SlotID: "slot-1", Orig: sl, Preview: sl, Valid: true}
	if a.State.UpdateDrag(180, 180, cw, ch) {
		t.Fatal("expected UpdateDrag to block resizing a stacked slot")
	}
}

func TestResizeGrowStaysSingleWidget(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.Slots = []grid.Slot{
		{ID: "slot-1", Label: "时钟", Col: 0, Row: 0, ColSpan: 2, RowSpan: 1},
	}
	cw, ch := a.computeCanvasSize(winW, winH)
	a.State.SetCanvasSize(cw, ch)
	lay := a.State.CurrentLayout()

	// Enlarge slot-1 from 2×1 -> 2×2 via DragResizeBottom.
	sl := a.State.Slots[0]
	a.State.Drag = DragState{Kind: DragResizeBottom, SlotID: "slot-1", IsDesktop: true, Orig: sl, Preview: sl, Valid: true}
	a.State.UpdateDrag(0, lay.StepY(), cw, ch)
	if !a.State.CommitDrag() {
		t.Fatal("expected resize commit to succeed")
	}
	updated, _ := a.State.SlotByID("slot-1")
	if updated.ColSpan != 2 || updated.RowSpan != 2 {
		t.Fatalf("expected enlarged 2×2 slot, got %+v", updated)
	}
	if updated.EmptyItemIndex() >= 0 || updated.IsStack() || updated.StackCount() != 1 {
		t.Fatalf("expected enlarged single widget NOT to spawn a phantom empty stack layer, got %+v", updated)
	}
}

func TestExpandedFloatingCardInteractive(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New() // starts directly in browse mode (no bottom buttons!)
	a.State.OpenStackOverlay("slot-1")
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, winW, winH)

	if err := tt.Click("悬空交互 · 点按触发"); err != nil {
		t.Fatalf("clicking interactive button inside floating card failed: %v", err)
	}
	if got := a.State.InteractiveCount["slot-1-item-1"]; got != 1 {
		t.Fatalf("expected InteractiveCount[slot-1-item-1]=1, got %d", got)
	}
	if a.State.StackOverlaySlotID != "slot-1" {
		t.Fatalf("expected overlay to stay open after interacting with floating card")
	}
}

func TestCarouselArrowsSwitchWithoutClosing(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.OpenStackOverlay("board-slot-1")
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)
	tt.Advance(400 * time.Millisecond)

	// Clicking next arrow (>) MUST switch layer 0 -> 1 and keep overlay OPEN.
	if err := tt.Click("下一层"); err != nil {
		t.Fatalf("click next arrow failed: %v", err)
	}
	if a.State.StackOverlaySlotID != "board-slot-1" {
		t.Fatalf("expected overlay to stay open after clicking next arrow, got %q", a.State.StackOverlaySlotID)
	}
	if sl, _ := a.State.SlotByID("board-slot-1"); sl.ClampedActiveIndex() != 1 {
		t.Fatalf("expected layer 1 after clicking next arrow, got %d", sl.ClampedActiveIndex())
	}

	// Clicking prev arrow (<) MUST switch layer 1 -> 0 and keep overlay OPEN.
	if err := tt.Click("上一层"); err != nil {
		t.Fatalf("click prev arrow failed: %v", err)
	}
	if a.State.StackOverlaySlotID != "board-slot-1" {
		t.Fatalf("expected overlay to stay open after clicking prev arrow, got %q", a.State.StackOverlaySlotID)
	}
	if sl, _ := a.State.SlotByID("board-slot-1"); sl.ClampedActiveIndex() != 0 {
		t.Fatalf("expected layer 0 after clicking prev arrow, got %d", sl.ClampedActiveIndex())
	}
}

func TestPersistenceSyncsSlotIDsAndTheme(t *testing.T) {
	path := t.TempDir() + "/layout.json"
	custom := grid.Snapshot{
		Config:    grid.DefaultConfig(),
		Slots:     []grid.Slot{{ID: "slot-99", Label: "自定义", Col: 0, Row: 0, ColSpan: 2, RowSpan: 2}},
		LogoStyle: "fold",
		Vibrancy:  "mica",
		DarkMode:  true,
	}
	if err := grid.SaveTo(path, custom); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	a := New()
	snap, err := grid.LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	a.State.Grid = snap.Config.Normalized()
	a.State.Slots = a.State.CurrentLayout().Reflow(snap.Slots)
	a.State.DarkMode = snap.DarkMode
	a.State.Vibrancy = VibrancyMica
	a.syncAll()

	if len(a.slotIDs) != 1 || a.slotIDs[0] != "slot-99" {
		t.Fatalf("expected synced slotIDs=[slot-99] immediately, got %v", a.slotIDs)
	}
	if !a.State.DarkMode || a.State.Vibrancy != VibrancyMica {
		t.Fatalf("expected darkMode=true and vibrancy=mica")
	}
}

func TestCarouselDisplayDXOneToOneAndEdgeResistance(t *testing.T) {
	// 3-card stack at center (active=1, total=3, spreadX=300).
	if got := carouselDisplayDX(-120, 300, 1, 3); got != -120 {
		t.Fatalf("expected exact 1:1 drag inside bounds, got %.2f", got)
	}
	if got := carouselDisplayDX(120, 300, 1, 3); got != 120 {
		t.Fatalf("expected exact 1:1 drag inside bounds, got %.2f", got)
	}
	// Pulling right past card 0 must be resisted (less than rawDX).
	if got := carouselDisplayDX(120, 300, 0, 3); got <= 0 || got >= 120 {
		t.Fatalf("expected elastic edge resistance pulling past first card, got %.2f", got)
	}
	// Pulling left past last card must be resisted.
	if got := carouselDisplayDX(-120, 300, 2, 3); got >= 0 || got <= -120 {
		t.Fatalf("expected elastic edge resistance pulling past last card, got %.2f", got)
	}
}

func TestExpandedCardPreservesSlotAspectRatio(t *testing.T) {
	cases := []struct {
		name string
		w, h float32
	}{
		{"square-2x2", 277, 277},
		{"wide-2x1", 277, 132},
		{"tall-1x2", 132, 277},
		{"wide-4x2", 568, 277},
	}
	for _, tc := range cases {
		cw, ch := expandedCardSize(grid.Rect{W: tc.w, H: tc.h}, 1280, 800)
		want := tc.w / tc.h
		got := cw / ch
		diff := got - want
		if diff < 0 {
			diff = -diff
		}
		if diff > 0.01 {
			t.Fatalf("%s: aspect ratio changed from %.3f to %.3f (%.1f×%.1f)", tc.name, want, got, cw, ch)
		}
	}
}

func TestDualModeVibrancyAndWallpaperPersistence(t *testing.T) {
	path := t.TempDir() + "/layout.json"
	a := New()
	a.State.layoutPath = path
	a.State.SetVibrancy(VibrancyMica)
	a.State.SetAlwaysOnTop(true)
	a.State.SetSurfaceMaterial(tinadecui.SurfaceMaterialFrosted)
	a.State.SetWallpaper(`C:\wallpapers\mountain.mp4`)
	a.State.SetWallpaperBlur(14)
	a.State.SetWallpaperDim(0.25)

	// Windowed mode keeps chosen vibrancy.
	if a.State.EffectiveVibrancy() != VibrancyMica {
		t.Fatalf("expected Windowed Mode EffectiveVibrancy=mica, got %v", a.State.EffectiveVibrancy())
	}

	// Desktop mode MUST force VibrancyOpaque so OS desktop never bleeds through wallpaper,
	// while preserving s.Vibrancy and s.SurfaceMaterial for cards!
	a.State.SetWindowMode(WindowModeDesktop)
	if a.State.EffectiveVibrancy() != VibrancyOpaque {
		t.Fatalf("expected Desktop Mode EffectiveVibrancy=opaque, got %v", a.State.EffectiveVibrancy())
	}
	if a.State.Vibrancy != VibrancyMica {
		t.Fatalf("expected saved windowed Vibrancy to remain mica, got %v", a.State.Vibrancy)
	}
	if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialFrosted {
		t.Fatalf("expected card SurfaceMaterial preserved in Desktop Mode, got %v", a.State.SurfaceMaterial)
	}

	// Verify wallpaper classifier across image/GIF/video.
	if ClassifyWallpaper("a.png") != WallpaperImage ||
		ClassifyWallpaper("b.JPG") != WallpaperImage ||
		ClassifyWallpaper("c.gif") != WallpaperAnimatedImage ||
		ClassifyWallpaper("d.apng") != WallpaperAnimatedImage ||
		ClassifyWallpaper("e.mp4") != WallpaperVideo ||
		ClassifyWallpaper("f.mov") != WallpaperVideo ||
		ClassifyWallpaper("") != WallpaperNone {
		t.Fatalf("unexpected wallpaper classification")
	}

	// Verify persistence round-trip.
	snap, err := grid.LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap.WindowMode != "desktop" || !snap.AlwaysOnTop || snap.WallpaperBlur != 14 ||
		snap.WallpaperDim != 0.25 || snap.SurfaceMaterial != "frosted" || snap.WallpaperPath == "" {
		t.Fatalf("unexpected persisted snapshot: %+v", snap)
	}
}

func TestDesktopModeShowsTempExitButton(t *testing.T) {
	a := New()
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, 1280, 800)
	if !tt.HasText("关闭桌面") {
		t.Fatalf("expected 关闭桌面 button in independent fullscreen Desktop Mode Dock")
	}
}

func TestDockPositionedAtBottomAndTopReserved(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.SetWindowMode(WindowModeWindowed)
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)
	tt.Frame()

	reserve := a.State.DockReserveHeight()
	for _, label := range []string{"阑山桌面", "编辑", "设置", "桌面"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("expected Dock item %q to be rendered", label)
		}
		if r.Y < winH-reserve-4 {
			t.Fatalf("expected %q to live inside bottom Dock (Y>=%.0f), got Y=%.1f", label, winH-reserve, r.Y)
		}
	}
	// Widget Library button only appears in Edit Mode, keeping Browse Mode clean.
	if tt.HasText("组件库") {
		t.Fatalf("expected Widget Library button hidden in Browse Mode")
	}
	a.State.ToggleEditMode()
	a.syncAll()
	tt.Frame()
	if !tt.HasText("组件库") {
		t.Fatalf("expected Widget Library button visible in Edit Mode")
	}

	cw, ch := a.computeCanvasSize(winW, winH)
	if cw != winW || ch != winH-topBarHeight-reserve {
		t.Fatalf("unexpected canvas size %.0fx%.0f, want %.0fx%.0f", cw, ch, winW, winH-topBarHeight-reserve)
	}
}

func TestStatusBarConfigPersistenceAndVisibility(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) {
		cfg.ShowClock = false
		cfg.ShowDate = false
		cfg.ShowGridInfo = false
		cfg.ShowMode = false
		cfg.ShowSlotCount = false
	})

	// Reloading all-false config must stay all-false (not reset to defaults).
	a2 := New()
	a2.State.layoutPath = a.State.layoutPath
	snap, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap.StatusBar == nil || snap.StatusBar.ShowClock || snap.StatusBar.ShowDate || snap.StatusBar.ShowGridInfo || snap.StatusBar.ShowMode || snap.StatusBar.ShowSlotCount {
		t.Fatalf("expected persisted all-off StatusBarConfig, got %+v", snap.StatusBar)
	}

	// Turning slot count on renders it in the top status bar.
	a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) {
		cfg.ShowSlotCount = true
	})
	a.syncAll()
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("个组件") {
		t.Fatalf("expected slot count item in top status bar when ShowSlotCount=true")
	}

	// Verify redesigned top status bar uses clean vertical hairline dividers (zero middle-dot separator)
	// and keeps sleek bounded pill sizing even at max 80 DIP height.
	a.State.SetStatusBarHeight(80)
	a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) {
		cfg.ShowClock = true
		cfg.ShowSeconds = true
		cfg.ShowDate = true
	})
	a.syncAll()
	tt.Frame()
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, " · ") && (strings.Contains(txt, ":") || strings.Contains(txt, "/")) {
			t.Fatalf("expected no middle-dot separator in redesigned status bar clock/date, got %q", txt)
		}
	}
	if !tt.HasText("月") || !tt.HasText("日") {
		t.Fatalf("expected formatted Chinese date in redesigned status bar, texts=%v", tt.Texts())
	}

	// HideContent=true keeps reserved height while hiding every pill and text.
	a.State.SetStatusBarHeight(64)
	a.State.SetStatusBarHideContent(true)
	a.syncAll()
	if _, ch := a.computeCanvasSize(1280, 800); ch != 800-64-a.State.DockReserveHeight() {
		t.Fatalf("expected canvas height using custom 64 DIP bar, got %v", ch)
	}
	tt.Frame()
	if tt.HasText("个组件") {
		t.Fatal("expected all top notification bar content hidden when HideContent=true")
	}

	// Explicit 0 DIP height collapses the notification bar completely and persists.
	a.State.SetStatusBarHeight(0)
	if a.State.StatusBarHeight() != 0 {
		t.Fatalf("expected collapsed 0 DIP height, got %v", a.State.StatusBarHeight())
	}
	if _, ch := a.computeCanvasSize(1280, 800); ch != 800-a.State.DockReserveHeight() {
		t.Fatalf("expected full canvas height at 0 DIP bar, got %v", ch)
	}
	snap2, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap2.StatusBar == nil || !snap2.StatusBar.HeightSet || snap2.StatusBar.Height != 0 || !snap2.StatusBar.HideContent {
		t.Fatalf("expected persisted Height=0 HeightSet=true HideContent=true, got %+v", snap2.StatusBar)
	}

	// Settings page exposes height slider, master switch, and quick hide/restore button.
	a.State.SettingsSection = SettingsSectionBars
	a.syncAll()
	ttSet := ui.NewTester(a.SettingsView, 1020, 720)
	ttSet.Frame()
	if _, ok := ttSet.AccessByRole(ui.RoleSlider, "通知栏高度"); !ok {
		t.Fatal("expected 通知栏高度 slider in Settings")
	}
	if _, ok := ttSet.AccessByRole(ui.RoleSwitch, "显示通知栏内容"); !ok {
		t.Fatal("expected 显示通知栏内容 switch in Settings")
	}
	if !ttSet.HasText("恢复显示") {
		t.Fatal("expected 恢复显示 button when HideContent=true")
	}
	_ = a2
}

func TestDockSizePersistenceAndWidgetLibraryAddClock(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.SetDockSize(68)
	if a.State.DockHeight() != 68 {
		t.Fatalf("expected DockHeight=68, got %v", a.State.DockHeight())
	}
	if _, ch := a.computeCanvasSize(1280, 800); ch != 800-topBarHeight-68-dockBottomInset {
		t.Fatalf("expected canvas height to shrink for larger Dock, got %v", ch)
	}

	// Reload from disk and verify DockSize persists.
	snap, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap.DockSize != 68 {
		t.Fatalf("expected persisted DockSize=68, got %v", snap.DockSize)
	}

	// Verify standalone Widget Library renders live Clock preview and adds a 2×1 Clock slot.
	a.syncAll()
	tt := ui.NewTester(a.WidgetLibraryView, 820, 620)
	tt.Frame()
	if !tt.HasText("数字时钟") || !tt.HasText("转盘大时钟") || !tt.HasText("世界时钟") || !tt.HasText("2×1") || !tt.HasText("4×2") {
		t.Fatalf("expected all 3 Clock widgets and 2×1/4×2 variants in Widget Library")
	}
	before := len(a.State.Slots)
	sl, ok := a.State.AddWidgetSlot(grid.StackItemKindClock, "时间", 2, 1)
	if !ok {
		t.Fatal("expected AddWidgetSlot for 2×1 Clock to succeed")
	}
	if len(a.State.Slots) != before+1 || !sl.ActiveItem().IsClock() || sl.ColSpan != 2 || sl.RowSpan != 1 {
		t.Fatalf("unexpected added clock slot: %+v", sl)
	}
}

func TestWidgetDragDropPreviewAndCommit(t *testing.T) {
	a := New()
	a.State.SetCanvasSize(1280, 680)
	lay := a.State.CurrentLayout()

	// Target an empty lower-row cell directly.
	targetRect := lay.SlotRect(2, 3, 2, 1)
	px := targetRect.X + targetRect.W/2
	py := targetRect.Y + targetRect.H/2
	payload := WidgetDragPayload{
		Kind:    grid.StackItemKindClock,
		Label:   "时间",
		ColSpan: 2,
		RowSpan: 1,
	}

	a.State.UpdateWidgetDrop(payload, px, py)
	if !a.State.DropPreview.Active || !a.State.DropPreview.Valid {
		t.Fatalf("expected active valid DropPreview, got %+v", a.State.DropPreview)
	}
	if a.State.DropPreview.Row != 3 || a.State.DropPreview.ColSpan != 2 || a.State.DropPreview.RowSpan != 1 {
		t.Fatalf("unexpected drop preview target: %+v", a.State.DropPreview)
	}

	before := len(a.State.Slots)
	sl, ok := a.State.CommitWidgetDrop(payload, px, py)
	if !ok {
		t.Fatal("expected CommitWidgetDrop to succeed")
	}
	if a.State.DropPreview.Active {
		t.Fatal("expected DropPreview cleared after commit")
	}
	if len(a.State.Slots) != before+1 || sl.Row != 3 || !sl.ActiveItem().IsClock() {
		t.Fatalf("unexpected dropped widget slot: %+v", sl)
	}
}

func TestWidgetDrawerTouchPullOutChoreography(t *testing.T) {
	const winW, winH float32 = 1280, 800
	a := New()
	a.State.SetCanvasSize(a.computeCanvasSize(winW, winH))
	a.State.EditMode = true
	if !a.State.ToggleWidgetDrawer() {
		t.Fatal("expected ToggleWidgetDrawer to open drawer")
	}
	a.syncAll()

	tt := ui.NewTester(a.View, winW, winH)
	tt.Frame()
	if !tt.HasText("上下滑换分类 · 左右滑换组件") {
		t.Fatal("expected in-desktop 2D Widget Gallery drawer hint to be rendered")
	}
	if !tt.HasText("数字时钟") || !tt.HasText("转盘大时钟") || !tt.HasText("世界时钟") || !tt.HasText("空白组件位") {
		t.Fatal("expected all category sections and widgets in 2D drawer")
	}

	// Simulate grabbing the 2×1 Clock preview card inside the drawer and pulling
	// upward onto an empty desktop cell.
	drawerTopY := winH - a.State.DockReserveHeight() - 8 - 320
	payload := WidgetDragPayload{Kind: grid.StackItemKindClock, Label: "时间", ColSpan: 2, RowSpan: 1}
	beforeSlots := len(a.State.Slots)

	a.State.BeginWidgetPull(payload, 360, drawerTopY+140, 316, 134, true, 7)
	if !a.State.WidgetPull.Active || a.State.WidgetPull.PulledOut {
		t.Fatalf("expected initial press lift without tucking drawer yet: %+v", a.State.WidgetPull)
	}

	// Pull up onto row 3 (lower empty band of the grid).
	lay := a.State.CurrentLayout()
	target := lay.SlotRect(4, 2, 2, 1)
	dropX := target.X + target.W/2
	dropY := topBarHeight + target.Y + target.H/2
	a.State.UpdateWidgetPull(dropX, dropY, 420, drawerTopY)
	if !a.State.WidgetPull.PulledOut || !a.State.DropPreview.Active {
		t.Fatalf("expected drawer to tuck out and DropPreview to activate: pull=%+v drop=%+v", a.State.WidgetPull, a.State.DropPreview)
	}

	peekTopY := drawerTopY + 320 - drawerPeekHeight
	sl, ok := a.State.EndWidgetPull(peekTopY)
	if !ok {
		t.Fatal("expected EndWidgetPull to commit widget onto desktop")
	}
	if len(a.State.Slots) != beforeSlots+1 || !sl.ActiveItem().IsClock() {
		t.Fatalf("expected new clock slot added, got %+v", sl)
	}
	if !a.State.WidgetDrawerOpen {
		t.Fatal("expected drawer to stay open and glide back up after dropping widget")
	}

	// Cancel case: release back inside the peeking drawer strip keeps drawer open without adding.
	beforeCancel := len(a.State.Slots)
	a.State.BeginWidgetPull(payload, 360, drawerTopY+140, 316, 134, true, 8)
	a.State.UpdateWidgetPull(360, peekTopY+16, 0, drawerTopY)
	if _, placed := a.State.EndWidgetPull(peekTopY); placed {
		t.Fatal("expected release inside peeking drawer strip not to place a widget")
	}
	if len(a.State.Slots) != beforeCancel {
		t.Fatal("expected canceled pull not to add any slot")
	}
	if !a.State.WidgetDrawerOpen {
		t.Fatal("expected drawer to remain open when pull is canceled")
	}
}

func TestWidgetDrawerTouchTracksFingerWithZeroOffsetAfterTuck(t *testing.T) {
	const winW, winH float32 = 1280, 760
	a := New()
	a.State.EditMode = true
	a.State.ToggleWidgetDrawer()
	a.syncAll()

	tt := ui.NewTester(a.View, winW, winH)
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	// Locate the Clock preview card center inside the open bottom drawer.
	// Left drawer edge ≈ 16, card 0 starts near x=34..430, preview near y=540..668.
	start := ui.Point{X: 200, Y: 575}
	tt.Touch(42, ui.TouchBegan, start)
	tt.Frame()
	if !a.State.WidgetPull.Active {
		t.Fatalf("expected TouchBegan on Clock preview card to start WidgetPull")
	}
	if math.Abs(float64(a.State.WidgetPull.CurY-start.Y)) > 2 {
		t.Fatalf("initial pull CurY drifted from finger: want %v, got %v", start.Y, a.State.WidgetPull.CurY)
	}

	// Pull upward past threshold so sheetChrome slides down by +(height+40) ~375 DIP!
	mid := ui.Point{X: 260, Y: 420}
	tt.Touch(42, ui.TouchMoved, mid)
	tt.Advance(450 * time.Millisecond) // allow sheetChrome to fully slide down
	tt.Frame()
	if !a.State.WidgetPull.PulledOut {
		t.Fatal("expected PulledOut=true after pulling upward")
	}

	// Send another touch move AFTER sheetChrome is fully tucked down.
	// Because hitBox's ancestors never translate/scale, CurY MUST match finger.Y!
	finalPt := ui.Point{X: 340, Y: 390}
	tt.Touch(42, ui.TouchMoved, finalPt)
	tt.Frame()

	if math.Abs(float64(a.State.WidgetPull.CurX-finalPt.X)) > 2 {
		t.Fatalf("ghost X drifted from finger after drawer tuck: want %v, got %v", finalPt.X, a.State.WidgetPull.CurX)
	}
	if math.Abs(float64(a.State.WidgetPull.CurY-finalPt.Y)) > 2 {
		t.Fatalf("ghost Y drifted from finger after drawer tuck: want %v, got %v", finalPt.Y, a.State.WidgetPull.CurY)
	}

	tt.Touch(42, ui.TouchEnded, finalPt)
	tt.Frame()
}

func TestWidgetDrawerFingerPullToTopRowNoScrollHijack(t *testing.T) {
	const winW, winH float32 = 1320, 820
	a := New()
	a.State.EditMode = true
	a.State.Grid.Density = 4
	a.State.BoardSlots = nil
	a.State.ToggleWidgetDrawer()
	a.syncAll()

	tt := ui.NewTester(a.View, winW, winH)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	// Find the wide 2×1 Digital Clock preview card inside the drawer (inside vertical ScrollView + horizontal ScrollX).
	start := ui.Point{X: 200, Y: 560}
	if a.drawerScroll == nil {
		t.Fatal("expected drawerScroll initialized")
	}
	beforeScrollY := a.drawerScroll.Y()

	// Use real FingerDown/FingerMove/FingerUp so mygo/ui's ScrollView touch pan recognizer competes!
	tt.FingerDown(start)
	// Pull steadily UP all the way to the VERY TOP ROW of the desktop (y = 85)!
	steps := []ui.Point{
		{X: 200, Y: 545},
		{X: 210, Y: 520},
		{X: 230, Y: 450},
		{X: 280, Y: 300},
		{X: 340, Y: 160},
		{X: 400, Y: 90},
	}
	for _, pt := range steps {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(pt)
		tt.Frame()
	}
	if scrollAfter := a.drawerScroll.Y(); scrollAfter != beforeScrollY {
		t.Fatalf("drawer ScrollView hijacked pull gesture! scrollY moved from %v to %v", beforeScrollY, scrollAfter)
	}
	if !a.State.WidgetPull.Active || !a.State.WidgetPull.PulledOut {
		t.Fatalf("expected WidgetPull active & pulled out during top-row drag: %+v", a.State.WidgetPull)
	}
	if a.State.WidgetPull.CurY > 110 {
		t.Fatalf("expected ghost to reach top half near y=90, stuck at y=%v", a.State.WidgetPull.CurY)
	}
	tt.FingerUp(ui.Point{X: 400, Y: 90})
	tt.Frame()
	if len(a.State.BoardSlots) != 1 {
		t.Fatalf("expected 1 dropped widget slot, got %d", len(a.State.BoardSlots))
	}
	if a.State.BoardSlots[0].Row != 0 {
		t.Fatalf("expected widget placed on top row (Row=0), got Row=%d", a.State.BoardSlots[0].Row)
	}
}

func TestWidgetDrawerAnimatedOpenAndClose(t *testing.T) {
	const winW, winH float32 = 1280, 760
	a := New()
	a.State.EditMode = true
	a.syncAll()

	tt := ui.NewTester(a.View, winW, winH)
	tt.Frame()

	// Click the Dock "组件库" button so openWidgetDrawerAnimated runs with a real *ui.Context.
	if _, ok := tt.AccessByRole(ui.RoleButton, "组件库"); !ok {
		t.Fatal("expected Dock 组件库 button in Edit Mode")
	}
	tt.Click("组件库")
	if !a.State.WidgetDrawerOpen || a.State.WidgetDrawerClosing {
		t.Fatalf("expected drawer mounted open on frame 0: open=%v closing=%v", a.State.WidgetDrawerOpen, a.State.WidgetDrawerClosing)
	}
	if a.widgetDrawerExpandedSig.Peek() {
		t.Fatal("expected frame 0 to mount off-screen (expanded=false) for slide-up enter animation")
	}

	// After 24ms+ timer fires, expanded becomes true and drawer slides into place.
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if !a.widgetDrawerExpandedSig.Peek() {
		t.Fatal("expected drawer expanded=true after enter delay")
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	// Trigger animated close via Escape (or close button).
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.State.WidgetDrawerOpen || !a.State.WidgetDrawerClosing {
		t.Fatalf("expected drawer to stay mounted while sliding out: open=%v closing=%v", a.State.WidgetDrawerOpen, a.State.WidgetDrawerClosing)
	}
	if a.widgetDrawerExpandedSig.Peek() {
		t.Fatal("expected expanded=false immediately on close to drive downward slide-out")
	}

	// Midway through close (160ms), drawer should still be mounted animating downward.
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	if !a.State.WidgetDrawerOpen {
		t.Fatal("expected drawer still mounted mid-exit animation")
	}

	// After exit duration (360ms+), drawer unmounts cleanly.
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if a.State.WidgetDrawerOpen || a.State.WidgetDrawerClosing {
		t.Fatalf("expected drawer unmounted after exit animation: open=%v closing=%v", a.State.WidgetDrawerOpen, a.State.WidgetDrawerClosing)
	}
}

func TestClockWidgetsProportionalResizeAndVariants(t *testing.T) {
	// Verify every proportional real widget owns ONE strictly fixed aspect ratio across all variants.
	for _, spec := range BuiltInWidgets() {
		if !spec.Proportional || len(spec.Variants) == 0 {
			continue
		}
		v0 := spec.Variants[0]
		for _, v := range spec.Variants[1:] {
			if v0.ColSpan*v.RowSpan != v.ColSpan*v0.RowSpan {
				t.Fatalf("widget %q mixes aspect ratios: %dx%d vs %dx%d", spec.Kind, v0.ColSpan, v0.RowSpan, v.ColSpan, v.RowSpan)
			}
		}
	}

	// Verify dedicated clock & weather catalogs have their expected single-ratio variants.
	wantVariants := map[string][]string{
		grid.StackItemKindClock:           {"2x1", "4x2"},
		grid.StackItemKindAnalogClock:     {"2x2", "3x3", "4x4"},
		grid.StackItemKindWorldClock:      {"4x2", "2x1"},
		grid.StackItemKindWeather:         {"2x1", "4x2"},
		grid.StackItemKindWeatherSquare:   {"2x2", "3x3", "4x4"},
		grid.StackItemKindWeatherHourly:   {"4x2", "2x1"},
		grid.StackItemKindWeatherForecast: {"4x2", "2x1"},
	}
	for kind, needs := range wantVariants {
		spec, ok := WidgetSpecByKind(kind)
		if !ok {
			t.Fatalf("missing WidgetSpec for kind %q", kind)
		}
		if !spec.Proportional {
			t.Fatalf("expected %q to require proportional scaling", kind)
		}
		seen := map[string]bool{}
		for _, v := range spec.Variants {
			seen[fmt.Sprintf("%dx%d", v.ColSpan, v.RowSpan)] = true
		}
		for _, need := range needs {
			if !seen[need] {
				t.Fatalf("expected %q variant %s, got %+v", kind, need, spec.Variants)
			}
		}
	}

	// Verify proportional drag math.
	if cw, ch := grid.ProportionalScaleSpan(2, 1, 2, 1, 8, 5, 1); cw != 4 || ch != 2 {
		t.Fatalf("expected 2x1 + (2,1) -> 4x2, got %dx%d", cw, ch)
	}
	if cw, ch := grid.ProportionalScaleSpan(2, 1, 1, 0, 8, 5, 1); cw != 2 || ch != 1 {
		t.Fatalf("expected 2x1 + (1,0) -> stay 2x1, got %dx%d", cw, ch)
	}
	if cw, ch := grid.ProportionalScaleSpan(2, 2, -1, -1, 8, 5, 2); cw != 2 || ch != 2 {
		t.Fatalf("expected 2x2 minK=2 clamp to 2x2, got %dx%d", cw, ch)
	}
	if cw, ch := grid.ProportionalScaleSpan(2, 2, 1, 1, 8, 5, 2); cw != 3 || ch != 3 {
		t.Fatalf("expected 2x2 + (1,1) -> 3x3, got %dx%d", cw, ch)
	}

	// Verify State enforces proportional lock on edge handles, corner drag, and UpdateSelectedSlot.
	a := New()
	a.State.Grid.Density = 4
	a.State.SetCanvasSize(1280, 720)
	a.State.Slots = nil
	sl, ok := a.State.AddWidgetSlot(grid.StackItemKindClock, "数字时钟", 2, 1)
	if !ok {
		t.Fatal("failed to add digital clock slot")
	}
	lay := a.State.CurrentLayout()
	stepX, stepY := lay.StepX(), lay.StepY()

	// Free edge resize must be rejected.
	a.State.Drag = DragState{Kind: DragResizeRight, SlotID: sl.ID, IsDesktop: true, Orig: sl, Preview: sl, Valid: true}
	if a.State.UpdateDrag(stepX*2, 0, 1280, 720) || a.State.Drag.Active() {
		t.Fatal("expected DragResizeRight to be rejected for proportional clock widget")
	}

	// Corner resize scales strictly from 2×1 -> 4×2.
	a.State.Drag = DragState{Kind: DragResizeCorner, SlotID: sl.ID, IsDesktop: true, Orig: sl, Preview: sl, Valid: true}
	a.State.UpdateDrag(stepX*2, stepY*1, 1280, 720)
	if a.State.Drag.Preview.ColSpan != 4 || a.State.Drag.Preview.RowSpan != 2 {
		t.Fatalf("expected corner proportional resize preview 4x2, got %dx%d", a.State.Drag.Preview.ColSpan, a.State.Drag.Preview.RowSpan)
	}
	if !a.State.CommitDrag() {
		t.Fatal("expected proportional resize commit to succeed")
	}
	got, _ := a.State.SlotByID(sl.ID)
	if got.ColSpan != 4 || got.RowSpan != 2 {
		t.Fatalf("expected committed 4x2, got %dx%d", got.ColSpan, got.RowSpan)
	}

	// Arbitrary ratio mutation via UpdateSelectedSlot must fail.
	a.State.SelectedSlotID = sl.ID
	if a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.ColSpan = 3; item.RowSpan = 2 }) {
		t.Fatal("expected arbitrary 3x2 mutation to be blocked on proportional clock")
	}

	// Square analog clock scales strictly 2×2 -> 3×3.
	sq, ok := a.State.AddWidgetSlot(grid.StackItemKindAnalogClock, "转盘大时钟", 2, 2)
	if !ok {
		t.Fatal("failed to add square analog clock slot")
	}
	a.State.SelectedSlotID = sq.ID
	if !a.State.SetSelectedSlotSize(3, 3) {
		t.Fatal("expected SetSelectedSlotSize(3,3) to succeed for 1:1 analog clock")
	}
	gotSq, _ := a.State.SlotByID(sq.ID)
	if gotSq.ColSpan != 3 || gotSq.RowSpan != 3 {
		t.Fatalf("expected 3x3 after resize, got %dx%d", gotSq.ColSpan, gotSq.RowSpan)
	}
}

func TestDockDragToDeleteAndPopoverDelete(t *testing.T) {
	const winW, winH float32 = 1280, 760
	a := New()
	a.State.EditMode = true
	cw, ch := a.computeCanvasSize(winW, winH)
	a.canvasW, a.canvasH = cw, ch
	a.State.SetCanvasSize(cw, ch)
	if len(a.State.BoardSlots) == 0 {
		t.Fatal("expected default board slots")
	}
	target := a.State.BoardSlots[0]
	before := len(a.State.BoardSlots)

	// 1. Drag into Dock bar strip -> OverDeleteZone activates; dragging back up clears it.
	a.State.Drag = DragState{Kind: DragMove, SlotID: target.ID, IsDesktop: false, Orig: target, Preview: target, Valid: true, StartWinY: 120}
	a.State.Drag.CurWinY = topBarHeight + ch + 18
	a.State.UpdateDrag(0, ch+18-74, cw, ch)
	if !a.State.Drag.OverDeleteZone {
		t.Fatal("expected OverDeleteZone=true when dragged into Dock bar")
	}
	a.State.Drag.CurWinY = topBarHeight + 120
	a.State.UpdateDrag(0, 20, cw, ch)
	if a.State.Drag.OverDeleteZone {
		t.Fatal("expected OverDeleteZone=false after dragging back onto desktop grid")
	}

	// 2. Drag back into Dock bar and commit -> removes slot immediately from BoardSlots only.
	a.State.Drag.CurWinY = topBarHeight + ch + 20
	a.State.UpdateDrag(0, ch+20-74, cw, ch)
	if !a.State.CommitDrag() {
		t.Fatal("expected CommitDrag in delete zone to remove slot")
	}
	if len(a.State.BoardSlots) != before-1 {
		t.Fatalf("expected board slot count %d after Dock delete, got %d", before-1, len(a.State.BoardSlots))
	}

	// 3. Selected popover delete button removes board slot cleanly.
	rem := a.State.BoardSlots[0]
	a.State.SelectSlot(rem.ID)
	a.selectedPopoverSig.Set(rem.ID)
	a.syncAll()
	tt := ui.NewTester(a.View, winW, winH)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("删除") {
		t.Fatal("expected floating selected-slot popover with 删除 action")
	}
	beforePop := len(a.State.BoardSlots)
	tt.Click("删除")
	tt.Frame()
	if len(a.State.BoardSlots) != beforePop-1 {
		t.Fatalf("expected popover 删除 to remove board slot: want %d, got %d", beforePop-1, len(a.State.BoardSlots))
	}
}

func TestWeatherWidgetAndStandaloneSettings(t *testing.T) {
	// Verify Weather widget registration with 2×1, 2×2, 4×2 proportional variants.
	spec, ok := WidgetSpecByKind(grid.StackItemKindWeather)
	if !ok {
		t.Fatal("missing Weather WidgetSpec")
	}
	if !spec.Proportional || spec.Category != WidgetCatWeather {
		t.Fatalf("unexpected Weather spec: %+v", spec)
	}

	// Verify per-widget StackItem.Config isolation and standalone settings window rendering.
	a := New()
	a.State.SetCanvasSize(1280, 720)
	a.State.Slots = nil
	wSlot, ok := a.State.AddWidgetSlot(grid.StackItemKindWeather, "天气", 4, 2)
	if !ok {
		t.Fatal("failed to add 4×2 weather slot")
	}
	cSlot, ok := a.State.AddWidgetSlot(grid.StackItemKindClock, "数字时钟", 2, 1)
	if !ok {
		t.Fatal("failed to add 2×1 clock slot")
	}
	a.updateWidgetItemConfig(wSlot.ID, func(it *grid.StackItem) {
		it.SetConfig("city", "上海")
		it.SetConfig("unit", "F")
	})
	gotW, _ := a.State.SlotByID(wSlot.ID)
	gotC, _ := a.State.SlotByID(cSlot.ID)
	if gotW.ActiveItem().ConfigString("city", "") != "上海" || gotW.ActiveItem().ConfigString("unit", "") != "F" {
		t.Fatalf("expected weather item config persisted, got %+v", gotW.ActiveItem().Config)
	}
	if gotC.ActiveItem().ConfigString("city", "") != "" {
		t.Fatalf("expected clock item config isolated from weather config, got %+v", gotC.ActiveItem().Config)
	}

	// Verify standalone Weather settings page redirects to global Settings -> 天气 (no duplicate per-widget controls).
	for _, wk := range []string{
		grid.StackItemKindWeather,
		grid.StackItemKindWeatherSquare,
		grid.StackItemKindWeatherHourly,
		grid.StackItemKindWeatherForecast,
	} {
		colW, rowH := 4, 2
		if wk == grid.StackItemKindWeatherSquare {
			colW, rowH = 2, 2
		}
		tmpSlot := grid.Slot{
			ID: "tmp-" + wk, Label: wk, Col: 0, Row: 0, ColSpan: colW, RowSpan: rowH,
			Items: []grid.StackItem{{ID: "i-" + wk, Label: wk, Kind: wk}},
		}
		a.State.Slots = append(a.State.Slots, tmpSlot)
		a.widgetSettingsSlotID = tmpSlot.ID
		ttW := ui.NewTester(a.WidgetSettingsView, 520, 640)
		ttW.Frame()
		if !ttW.HasText("全局统一天气设置") || !ttW.HasText("前往全局天气设置") {
			t.Fatalf("expected global weather redirect card in standalone settings for %q", wk)
		}
		if ttW.HasText("天气城市与实况") || ttW.HasText("摄氏 °C") {
			t.Fatalf("expected duplicate per-widget weather controls removed from standalone settings for %q", wk)
		}
	}

	// Verify global Settings window now includes a dedicated 天气 tab managing city, unit, display switches, and persistence.
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.SettingsSection = SettingsSectionWeather
	a.syncAll()
	ttGS := ui.NewTester(a.SettingsView, 1020, 720)
	ttGS.Frame()
	for _, must := range []string{"天气城市与实况", "单位与显示选项", "摄氏 °C", "华氏 °F", "上海"} {
		if !ttGS.HasText(must) {
			t.Fatalf("expected %q in global Settings 天气 tab", must)
		}
	}
	a.State.UpdateWeather(func(wc *grid.WeatherConfig) {
		wc.City = "杭州"
		wc.Lat = 30.2741
		wc.Lon = 120.1551
		wc.Unit = "F"
		wc.ShowHourly = false
	})
	a.bumpWeather()
	snapW, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snapW.Weather == nil || snapW.Weather.City != "杭州" || snapW.Weather.Unit != "F" || snapW.Weather.ShowHourly {
		t.Fatalf("expected persisted global Weather config, got %+v", snapW.Weather)
	}

	// Verify standalone Clock settings page renders Clock-specific controls (NOT weather controls).
	a.widgetSettingsSlotID = cSlot.ID
	ttC := ui.NewTester(a.WidgetSettingsView, 520, 640)
	ttC.Frame()
	if !ttC.HasText("时间格式") || !ttC.HasText("24 小时制") || !ttC.HasText("辅助信息") {
		t.Fatal("expected Digital Clock options in standalone Widget Settings window")
	}
	if ttC.HasText("天气城市与实况") {
		t.Fatal("expected Weather options NOT to appear inside Digital Clock settings")
	}

	// Verify productized desktop card has zero developer/demo text on real widgets.
	ttD := ui.NewTester(a.View, 1360, 820)
	ttD.Frame()
	for _, devText := range []string{"C1, R1", "拖至同尺寸卡片中心可叠放", "叠放锁定尺寸", "第 1 /"} {
		if ttD.HasText(devText) {
			t.Fatalf("expected developer text %q removed from product desktop", devText)
		}
	}
}

func TestAllWidgetsAlwaysShowContentAtHighDensity(t *testing.T) {
	const winW, winH float32 = 1360, 820
	a := New()
	a.State.Grid.Density = 10
	a.State.Grid.Gap = 16
	a.State.Grid.PaddingX = 16
	a.State.Grid.PaddingY = 16
	a.State.SetCanvasSize(a.computeCanvasSize(winW, winH))
	a.State.BoardSlots = []grid.Slot{
		{ID: "d21", Label: "数字时钟", Col: 0, Row: 0, ColSpan: 2, RowSpan: 1, Items: []grid.StackItem{{ID: "i1", Label: "数字时钟", Kind: grid.StackItemKindClock}}},
		{ID: "a22", Label: "转盘大时钟", Col: 2, Row: 0, ColSpan: 2, RowSpan: 2, Items: []grid.StackItem{{ID: "i2", Label: "转盘大时钟", Kind: grid.StackItemKindAnalogClock}}},
		{ID: "w21", Label: "世界时钟", Col: 4, Row: 0, ColSpan: 2, RowSpan: 1, Items: []grid.StackItem{{ID: "i3", Label: "世界时钟", Kind: grid.StackItemKindWorldClock}}},
		{ID: "t21", Label: "实时天气", Col: 6, Row: 0, ColSpan: 2, RowSpan: 1, Items: []grid.StackItem{{ID: "i4", Label: "实时天气", Kind: grid.StackItemKindWeather}}},
		{ID: "ws22", Label: "今日天气", Col: 8, Row: 0, ColSpan: 2, RowSpan: 2, Items: []grid.StackItem{{ID: "i4b", Label: "今日天气", Kind: grid.StackItemKindWeatherSquare, Config: map[string]string{"city": "上海"}}}},
		{ID: "wf42", Label: "多日预报", Col: 0, Row: 2, ColSpan: 4, RowSpan: 2, Items: []grid.StackItem{{ID: "i5", Label: "多日预报", Kind: grid.StackItemKindWeatherForecast, Config: map[string]string{"city": "杭州"}}}},
		{ID: "wh42", Label: "逐小时预报", Col: 4, Row: 2, ColSpan: 4, RowSpan: 2, Items: []grid.StackItem{{ID: "i5b", Label: "逐小时预报", Kind: grid.StackItemKindWeatherHourly, Config: map[string]string{"city": "深圳"}}}},
		{ID: "wc42", Label: "世界时钟", Col: 8, Row: 2, ColSpan: 4, RowSpan: 2, Items: []grid.StackItem{{ID: "i6", Label: "世界时钟", Kind: grid.StackItemKindWorldClock}}},
	}
	a.syncAll()

	tt := ui.NewTester(a.View, winW, winH)
	tt.Frame()

	for _, mustShow := range []string{"北京", "纽约", "东京", "伦敦", "今天", "明天", "后天", "12"} {
		if !tt.HasText(mustShow) {
			t.Fatalf("expected %q to stay visible at high density=10 (never hidden by size threshold)", mustShow)
		}
	}
}

func TestDualCoexistingBoardAndDesktopModes(t *testing.T) {
	a := New()
	if a.State.BoardLayer != BoardLayerNormal {
		t.Fatalf("expected default BoardLayerNormal, got %v", a.State.BoardLayer)
	}
	if a.State.CycleBoardLayer() != BoardLayerBottom {
		t.Fatal("expected cycle normal -> bottom")
	}
	if a.State.CycleBoardLayer() != BoardLayerTop || !a.State.AlwaysOnTop {
		t.Fatal("expected cycle bottom -> top with AlwaysOnTop=true")
	}
	if a.State.CycleBoardLayer() != BoardLayerNormal || a.State.AlwaysOnTop {
		t.Fatal("expected cycle top -> normal with AlwaysOnTop=false")
	}

	// Persistence round-trip for BoardLayer.
	tmp := filepath.Join(t.TempDir(), "layout.json")
	a.State.layoutPath = tmp
	a.State.SetBoardLayer(BoardLayerBottom)
	snap, err := grid.LoadFrom(tmp)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap.BoardLayer != "bottom" {
		t.Fatalf("expected persisted boardLayer=bottom, got %q", snap.BoardLayer)
	}

	// BoardView shows layer & desktop controls; DesktopView shows 关闭桌面.
	a.syncAll()
	ttB := ui.NewTester(a.BoardView, 1320, 820)
	ttB.Frame()
	if !ttB.HasText("置底") || !ttB.HasText("桌面") {
		t.Fatal("expected Board Mode Dock to show layer label and 桌面 toggle")
	}

	ttD := ui.NewTester(a.DesktopView, 1320, 820)
	ttD.Frame()
	if !ttD.HasText("关闭桌面") {
		t.Fatal("expected Desktop Mode Dock to show 关闭桌面 button")
	}
}

func TestSettingsViewRenders(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.SettingsView, 820, 600)
	_ = tt
}

func TestSettingsScrollPreservedOnChanges(t *testing.T) {
	a := New()
	a.State.SettingsSection = SettingsSectionAppearance
	a.syncAll()
	tt := ui.NewTester(a.SettingsView, 820, 520)

	// Scroll down inside the Appearance settings ScrollView.
	scroll := a.settingsScrollState(SettingsSectionAppearance)
	scroll.ScrollTo(0, 320)
	tt.Frame()
	before := scroll.Y()
	if before < 150 {
		t.Fatalf("expected Appearance ScrollView to scroll down before testing, got Y=%v (maxY=%v)", before, scroll.MaxY())
	}

	// Normal setting change (stack tilt toggle) must keep scroll Y intact.
	a.State.ToggleStackTilt()
	a.syncAll()
	tt.Frame()
	if got := scroll.Y(); got != before {
		t.Fatalf("scroll Y reset after ToggleStackTilt: want %v, got %v", before, got)
	}

	// Theme/vibrancy change rebuilds Shell; TrackScroll must restore scroll Y.
	a.State.ToggleDarkMode()
	a.syncAll()
	tt.Frame()
	tt.Frame()
	if got := scroll.Y(); got != before {
		t.Fatalf("scroll Y reset after ToggleDarkMode: want %v, got %v", before, got)
	}

	// Surface material change rebuilds Shell; TrackScroll must still restore scroll Y.
	a.State.SetSurfaceMaterial(tinadecui.SurfaceMaterialLiquidGlass)
	a.syncAll()
	tt.Frame()
	tt.Frame()
	if got := scroll.Y(); got != before {
		t.Fatalf("scroll Y reset after SetSurfaceMaterial: want %v, got %v", before, got)
	}
}

func TestSettingsSlidersPresentAndInteractive(t *testing.T) {
	a := New()
	a.State.SettingsSection = SettingsSectionGrid
	a.syncAll()
	tt := ui.NewTester(a.SettingsView, 820, 640)

	// Verify slider controls exist with RoleSlider accessibility labels.
	for _, label := range []string{"网格密度 (短边格数)", "单元格间距", "水平外边距", "垂直外边距"} {
		if _, ok := tt.AccessByRole(ui.RoleSlider, label); !ok {
			t.Fatalf("expected grid slider with RoleSlider labeled %q", label)
		}
	}

	// Scroll down slightly, then adjust density slider via click/keyboard & mouse drag.
	scroll := a.settingsScrollState(SettingsSectionGrid)
	scroll.ScrollTo(0, 120)
	tt.Frame()
	beforeY := scroll.Y()

	densityInfo, ok := tt.AccessByRole(ui.RoleSlider, "网格密度 (短边格数)")
	if !ok {
		t.Fatalf("missing density slider")
	}
	dr := densityInfo.Bounds
	tt.ClickAt(ui.Point{X: dr.X + dr.W*0.5, Y: dr.Y + dr.H*0.35})
	tt.Frame()
	afterClickDensity := a.State.Grid.Density
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.State.Grid.Density != afterClickDensity+1 {
		t.Fatalf("expected density %d after KeyRight on slider, got %d", afterClickDensity+1, a.State.Grid.Density)
	}
	if scroll.Y() != beforeY {
		t.Fatalf("grid scroll Y reset after slider KeyRight: want %v, got %v", beforeY, scroll.Y())
	}

	// Drag gap slider knob toward the right end and verify gap increases smoothly.
	gapInfo, ok := tt.AccessByRole(ui.RoleSlider, "单元格间距")
	if !ok {
		t.Fatalf("missing gap slider")
	}
	r := gapInfo.Bounds
	start := ui.Point{X: r.X + r.W*0.3, Y: r.Y + r.H*0.35}
	end := ui.Point{X: r.X + r.W*0.85, Y: r.Y + r.H*0.35}
	tt.Drag(start, end)
	tt.Frame()
	if a.State.Grid.Gap <= grid.DefaultGap {
		t.Fatalf("expected gap slider drag to increase gap beyond %v, got %v", grid.DefaultGap, a.State.Grid.Gap)
	}
	if scroll.Y() != beforeY {
		t.Fatalf("grid scroll Y reset after slider drag: want %v, got %v", beforeY, scroll.Y())
	}

	// Switch to Window/Wallpaper tab and verify wallpaper sliders exist.
	a.State.SettingsSection = SettingsSectionWindow
	a.syncAll()
	tt.Frame()
	for _, label := range []string{"壁纸模糊度", "壁纸遮罩暗度"} {
		if _, ok := tt.AccessByRole(ui.RoleSlider, label); !ok {
			t.Fatalf("expected window/wallpaper slider with RoleSlider labeled %q", label)
		}
	}

	// Switch to Appearance tab and verify font slider exists.
	a.State.SettingsSection = SettingsSectionAppearance
	a.syncAll()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleSlider, "正文字号"); !ok {
		t.Fatalf("expected appearance slider with RoleSlider labeled \"正文字号\"")
	}

	// Switch to Bars tab and verify Dock size slider exists.
	a.State.SettingsSection = SettingsSectionBars
	a.syncAll()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleSlider, "Dock 栏大小"); !ok {
		t.Fatalf("expected bars slider with RoleSlider labeled \"Dock 栏大小\"")
	}
}

func TestSettingsSlidersWindowsTouchScrubAndScroll(t *testing.T) {
	a := New()
	a.State.SettingsSection = SettingsSectionGrid
	a.syncAll()
	tt := ui.NewTester(a.SettingsView, 820, 560)
	tt.Frame()

	scroll := a.settingsScrollState(SettingsSectionGrid)
	densityInfo, ok := tt.AccessByRole(ui.RoleSlider, "网格密度 (短边格数)")
	if !ok {
		t.Fatalf("missing density slider")
	}
	r := densityInfo.Bounds
	beforeY := scroll.Y()

	// 1. Native mygo touch drag (Touch: true pointer stream via ui.Tester Finger*).
	startX := r.X + 20
	midY := r.Y + r.H*0.5
	tt.FingerDown(ui.Point{X: startX, Y: midY})
	tt.FingerMove(ui.Point{X: startX + 80, Y: midY})
	tt.FingerMove(ui.Point{X: r.X + r.W - 20, Y: midY})
	tt.FingerUp(ui.Point{X: r.X + r.W - 20, Y: midY})
	tt.Frame()

	if a.State.Grid.Density != grid.MaxDensity {
		t.Fatalf("expected native touch drag to scrub density to max %d, got %d", grid.MaxDensity, a.State.Grid.Density)
	}
	if scroll.Y() != beforeY {
		t.Fatalf("horizontal slider touch drag should not scroll page: want Y=%v, got Y=%v", beforeY, scroll.Y())
	}

	// 2. Vertical finger swipe starting directly on the gap slider scrolls the page.
	gapInfo, ok := tt.AccessByRole(ui.RoleSlider, "单元格间距")
	if !ok {
		t.Fatalf("missing gap slider")
	}
	gr := gapInfo.Bounds
	gx := gr.X + gr.W*0.5
	gy := gr.Y + gr.H*0.5
	tt.FingerDown(ui.Point{X: gx, Y: gy})
	tt.FingerMove(ui.Point{X: gx, Y: gy - 16})
	tt.FingerMove(ui.Point{X: gx, Y: gy - 80})
	tt.FingerUp(ui.Point{X: gx, Y: gy - 80})
	tt.Frame()

	if scroll.Y() <= beforeY {
		t.Fatalf("expected vertical swipe over slider to scroll page down beyond %v, got %v", beforeY, scroll.Y())
	}

	// 3. Native touch drag on font slider inside Appearance tab while scrolled down.
	a.State.SettingsSection = SettingsSectionAppearance
	a.syncAll()
	tt.Frame()
	appScroll := a.settingsScrollState(SettingsSectionAppearance)
	appScroll.ScrollTo(0, 9999)
	tt.Frame()
	appY := appScroll.Y()

	fontInfo, ok := tt.AccessByRole(ui.RoleSlider, "正文字号")
	if !ok {
		t.Fatalf("missing font slider")
	}
	fr := fontInfo.Bounds
	tt.FingerDown(ui.Point{X: fr.X + fr.W*0.2, Y: fr.Y + fr.H*0.5})
	tt.FingerMove(ui.Point{X: fr.X + fr.W*0.85, Y: fr.Y + fr.H*0.5})
	tt.FingerUp(ui.Point{X: fr.X + fr.W*0.85, Y: fr.Y + fr.H*0.5})
	tt.Frame()
	tt.Frame()

	if a.State.BodyFontSize <= tinadecui.DefaultBodyFont {
		t.Fatalf("expected touch drag on font slider to increase font beyond %v, got %v", tinadecui.DefaultBodyFont, a.State.BodyFontSize)
	}
	if appScroll.Y() < appY-2 {
		t.Fatalf("expected scroll Y preserved after font slider touch commit: want ~%v, got %v", appY, appScroll.Y())
	}
}

func TestBoardAdjustModeAndBoundsPersistence(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.BoardBounds = &grid.WindowBounds{X: 120, Y: 80, Width: 960, Height: 620, HasPos: true}
	a.State.SaveLayout()

	snap, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap.BoardBounds == nil || snap.BoardBounds.X != 120 || snap.BoardBounds.Y != 80 ||
		snap.BoardBounds.Width != 960 || snap.BoardBounds.Height != 620 || !snap.BoardBounds.HasPos {
		t.Fatalf("expected BoardBounds round-trip, got %+v", snap.BoardBounds)
	}

	// Render standard Board Mode in Browse Mode (non-Edit): adjust button MUST be hidden and blocked.
	tt := ui.NewTester(a.BoardView, 1280, 760)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "调整"); ok {
		t.Fatal("expected Dock 调整 button hidden in Browse Mode (non-Edit)")
	}
	a.SetBoardAdjustMode(true)
	if a.State.BoardAdjustMode {
		t.Fatal("expected SetBoardAdjustMode(true) to be blocked outside Edit Mode")
	}

	// Enter Edit Mode: Dock reveals "调整", clicking opens the Board Adjust HUD & presets.
	tt.Click("编辑")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "调整"); !ok {
		t.Fatal("expected Dock 调整 button visible inside Edit Mode")
	}
	tt.Click("调整")
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if !a.State.BoardAdjustMode || !tt.HasText("调整看板大小与位置") || !tt.HasText("竖板") || !tt.HasText("横幅") {
		t.Fatal("expected Board Adjust HUD and animated size presets")
	}

	// Pressing Escape exits Board Adjust Mode cleanly while keeping Edit Mode active.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if a.State.BoardAdjustMode {
		t.Fatal("expected Escape to exit Board Adjust Mode")
	}

	// Exiting Edit Mode hides "调整" again immediately (toast no longer covers the Dock!).
	tt.Click("完成")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.EditMode {
		t.Fatal("expected exiting Edit Mode to set EditMode=false")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "调整"); ok {
		t.Fatal("expected exiting Edit Mode to lock and hide Dock 调整 button")
	}

	// Narrow portrait 420×700 renders cleanly with compact icon-only Dock (no brand title overflow).
	ttNarrow := ui.NewTester(a.BoardView, 420, 700)
	ttNarrow.Advance(300 * time.Millisecond)
	ttNarrow.Frame()
	if ttNarrow.HasText("组件库") || ttNarrow.HasText("编辑") {
		t.Fatal("expected compact Dock at 420px width to hide wide text actions")
	}

	// Verify redundant debug button "添加插槽" is removed even in Edit Mode.
	a.State.EditMode = true
	a.syncAll()
	ttEdit := ui.NewTester(a.BoardView, 1280, 760)
	ttEdit.Frame()
	if ttEdit.HasText("添加插槽") {
		t.Fatal("expected redundant 添加插槽 debug button removed from Dock")
	}

	// Verify Settings window uses real animated RoleSwitch controls instead of 已开启/已关闭 buttons.
	a.State.SettingsSection = SettingsSectionBars
	a.syncAll()
	ttSet := ui.NewTester(a.SettingsView, 1020, 720)
	ttSet.Frame()
	if ttSet.HasText("已开启") || ttSet.HasText("已关闭") {
		t.Fatal("expected Settings window to replace 已开启/已关闭 buttons with real toggle switches")
	}
	if _, ok := ttSet.AccessByRole(ui.RoleSwitch, "显示时间"); !ok {
		t.Fatal("expected RoleSwitch control for 显示时间 in Settings window")
	}
}

func TestDesktopModeMultiPageCreateEdgeTurnAndPersist(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.SetCanvasSize(1280, 720)
	a.State.EditMode = true
	a.syncAll()

	// Board Mode MUST NOT show Desktop Mode multi-page dots / "+ 新页" pill.
	ttBoard := ui.NewTester(a.BoardView, 1280, 760)
	ttBoard.Frame()
	if ttBoard.HasText("新页") {
		t.Fatal("expected Desktop Mode page dots hidden in Board Mode")
	}

	// Desktop Mode Edit Mode shows page dots + "新页" button.
	tt := ui.NewTester(a.DesktopView, 1280, 760)
	tt.Frame()
	if !tt.HasText("新页") {
		t.Fatal("expected 新页 button inside Desktop Mode Edit Mode page indicator")
	}

	// 1. Click "新页" -> creates blank page 2 and slides to it.
	tt.Click("新页")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.DesktopPageCount != 2 || a.State.ActivePage() != 1 {
		t.Fatalf("expected 2 pages on active page 1, got count=%d active=%d", a.State.DesktopPageCount, a.State.ActivePage())
	}
	if !tt.HasText("第 2 页（空白）") {
		t.Fatal("expected empty state copy on blank desktop page 2")
	}

	// 2. Delete empty page 2 cleanly -> back to 1 page.
	delBtn, ok := tt.AccessByRole(ui.RoleButton, "删除空白页")
	if !ok {
		t.Fatal("expected 删除空白页 button on empty page 2")
	}
	tt.ClickAt(ui.Point{X: delBtn.Bounds.X + delBtn.Bounds.W/2, Y: delBtn.Bounds.Y + delBtn.Bounds.H/2})
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.State.DesktopPageCount != 1 || a.State.ActivePage() != 0 {
		t.Fatalf("expected back to 1 page after deleting empty page, got count=%d active=%d", a.State.DesktopPageCount, a.State.ActivePage())
	}

	// 3. Dragging a widget from page 0 past right edge auto-creates page 1 and carries the widget over.
	slot0 := a.State.Slots[0]
	a.State.Drag = DragState{Kind: DragMove, SlotID: slot0.ID, IsDesktop: true, Orig: slot0, Preview: slot0, Valid: true, Moved: true}
	if !a.State.MoveDragToPage(1) {
		t.Fatal("expected MoveDragToPage(1) to auto-create page 2")
	}
	if !a.State.CommitDrag() {
		t.Fatal("expected CommitDrag after moving widget to new page to succeed")
	}
	if a.State.DesktopPageCount != 2 || a.State.ActivePage() != 1 {
		t.Fatalf("expected auto-created page 2 active, got count=%d active=%d", a.State.DesktopPageCount, a.State.ActivePage())
	}
	moved, ok := a.State.SlotByID(slot0.ID)
	if !ok || moved.Page != 1 {
		t.Fatalf("expected moved slot on Page=1, got %+v", moved)
	}

	// 4. Persistence round-trip keeps both DesktopPageCount and Slot.Page intact.
	snap, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if snap.DesktopPageCount != 2 {
		t.Fatalf("expected persisted DesktopPageCount=2, got %d", snap.DesktopPageCount)
	}
	foundPage1 := false
	for _, sl := range snap.Slots {
		if sl.ID == slot0.ID && sl.Page == 1 {
			foundPage1 = true
		}
	}
	if !foundPage1 {
		t.Fatalf("expected persisted slot %q with Page=1", slot0.ID)
	}

	// 5. Clicking page indicator dots switches cleanly between page 1 and page 2 in Browse Mode.
	a.State.ToggleEditMode()
	a.bumpPages()
	a.syncAll()
	tt.Frame()
	dot1, ok := tt.AccessByRole(ui.RoleButton, "第 1 页")
	if !ok {
		t.Fatal("expected 第 1 页 indicator dot button")
	}
	tt.ClickAt(ui.Point{X: dot1.Bounds.X + dot1.Bounds.W/2, Y: dot1.Bounds.Y + dot1.Bounds.H/2})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 0 {
		t.Fatalf("expected clicking 第 1 页 dot to switch back to page 0, got %d", a.State.ActivePage())
	}
	dot2, ok := tt.AccessByRole(ui.RoleButton, "第 2 页")
	if !ok {
		t.Fatal("expected 第 2 页 indicator dot button")
	}
	tt.ClickAt(ui.Point{X: dot2.Bounds.X + dot2.Bounds.W/2, Y: dot2.Bounds.Y + dot2.Bounds.H/2})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 1 {
		t.Fatalf("expected clicking 第 2 页 dot to switch forward to page 1, got %d", a.State.ActivePage())
	}

	// 6. Horizontal swipe LEFT/RIGHT switches pages both on empty canvas, OVER widget cards,
	// with touch fingers, and on empty canvas in Edit Mode.
	tt.Drag(ui.Point{X: 300, Y: 520}, ui.Point{X: 820, Y: 520}) // swipe RIGHT -> page 0
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 0 {
		t.Fatalf("expected swipe RIGHT on empty canvas to go to page 0, got %d", a.State.ActivePage())
	}
	tt.Drag(ui.Point{X: 820, Y: 520}, ui.Point{X: 300, Y: 520}) // swipe LEFT -> page 1
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 1 {
		t.Fatalf("expected swipe LEFT on empty canvas to go to page 1, got %d", a.State.ActivePage())
	}

	// Touch swipe RIGHT on empty canvas -> back to page 0.
	tt.FingerDown(ui.Point{X: 320, Y: 520})
	tt.FingerMove(ui.Point{X: 640, Y: 520})
	tt.FingerUp(ui.Point{X: 640, Y: 520})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 0 {
		t.Fatalf("expected touch swipe RIGHT to go to page 0, got %d", a.State.ActivePage())
	}

	// Horizontal swipe starting directly on top of a widget card on page 0 -> page 1.
	page0Slot := a.State.PageSlots(0)[0]
	lay := a.State.CurrentLayout()
	sr := lay.SlotRect(page0Slot.Col, page0Slot.Row, page0Slot.ColSpan, page0Slot.RowSpan)
	cx, cy := sr.X+sr.W*0.5, topBarHeight+sr.Y+sr.H*0.5
	tt.Drag(ui.Point{X: cx, Y: cy}, ui.Point{X: cx - 260, Y: cy})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 1 {
		t.Fatalf("expected horizontal swipe LEFT over widget card to go to page 1, got %d", a.State.ActivePage())
	}

	// Edit Mode empty-canvas swipe RIGHT -> page 0.
	a.State.ToggleEditMode()
	a.bumpPages()
	a.syncAll()
	tt.Frame()
	tt.Drag(ui.Point{X: 300, Y: 560}, ui.Point{X: 700, Y: 560})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.State.ActivePage() != 0 {
		t.Fatalf("expected Edit Mode empty-canvas swipe RIGHT to go to page 0, got %d", a.State.ActivePage())
	}

	// 7. Continuous edge-drag peek reveals adjacent page (and ghost new page past last page),
	// and canceling after auto-creating a temp page cleans up the stray blank page.
	a.State.SetDesktopPage(1)
	s0 := a.State.PageSlots(1)[0]
	a.State.Drag = DragState{Kind: DragMove, SlotID: s0.ID, IsDesktop: true, Orig: s0, Preview: s0, Valid: true, Moved: true}
	a.updateDesktopEdgeTurn(1250, 1280)
	if a.State.DesktopPagePeekDX >= 0 || !a.State.DesktopEdgeCreate || a.State.DesktopEdgeTurnDir != 1 {
		t.Fatalf("expected right-edge peek creating new page, got peek=%v dir=%d create=%v",
			a.State.DesktopPagePeekDX, a.State.DesktopEdgeTurnDir, a.State.DesktopEdgeCreate)
	}
	a.updateDesktopEdgeTurn(640, 1280)
	if a.State.DesktopPagePeekDX != 0 || a.State.DesktopEdgeTurnDir != 0 {
		t.Fatalf("expected moving back to center to clear edge peek, got peek=%v dir=%d",
			a.State.DesktopPagePeekDX, a.State.DesktopEdgeTurnDir)
	}
	// Simulate auto-created temp page then cancel -> temp blank page must be removed cleanly.
	a.State.MoveDragToPage(2)
	if a.State.DesktopPageCount != 3 {
		t.Fatalf("expected temp page 3 created, got count=%d", a.State.DesktopPageCount)
	}
	a.State.CancelDrag()
	if a.State.DesktopPageCount != 2 {
		t.Fatalf("expected CancelDrag to clean up unused temp page 3, got count=%d", a.State.DesktopPageCount)
	}
}

func TestDesktopCanvasIsolationAndWindowsGestureToggle(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.EditMode = true
	a.State.Grid.Density = 6
	a.State.DesktopPageCount = 2
	a.State.DesktopPage = 0
	a.State.Slots = []grid.Slot{
		{ID: "p0a", Label: "P0", Page: 0, Col: 0, Row: 0, ColSpan: 2, RowSpan: 2, Items: []grid.StackItem{{ID: "i1", Kind: grid.StackItemKindAnalogClock}}},
		{ID: "p1a", Label: "P1", Page: 1, Col: 0, Row: 0, ColSpan: 2, RowSpan: 2, Items: []grid.StackItem{{ID: "i2", Kind: grid.StackItemKindAnalogClock}}},
	}
	a.syncAll()

	// Coexisting small Board Mode (770×467) MUST NOT cause mid-screen Desktop drags (1920×1080) to delete!
	ttBoard := ui.NewTester(a.BoardView, 770, 467)
	ttBoard.Frame()
	ttDesk := ui.NewTester(a.DesktopView, 1920, 1080)
	ttDesk.Frame()

	// Drag P0 widget right and down to Y=620 (well inside 1080p desktop, far below Board's 467px height).
	sr := a.State.CurrentLayout().SlotRect(0, 0, 2, 2)
	sx, sy := sr.X+sr.W*0.5, topBarHeight+sr.Y+sr.H*0.5
	ttDesk.Drag(ui.Point{X: sx, Y: sy}, ui.Point{X: 1000, Y: 620})
	ttDesk.Frame()
	if _, ok := a.State.SlotByID("p0a"); !ok {
		t.Fatal("expected widget NOT to be falsely deleted when small Board Mode coexists with fullscreen Desktop Mode")
	}

	// Moving P1 widget left onto Page 0 where (0,0) is already occupied must succeed via FindFirstFit fallback!
	a.State.DesktopPage = 1
	p1 := a.State.Slots[1]
	a.State.Drag = DragState{Kind: DragMove, SlotID: p1.ID, IsDesktop: true, Orig: p1, Preview: p1, Valid: true, Moved: true}
	if !a.State.MoveDragToPage(0) {
		t.Fatal("expected MoveDragToPage(0) from page 1 -> page 0 to succeed")
	}
	if !a.State.CommitDrag() {
		t.Fatal("expected CommitDrag to persist slot moved from page 1 -> page 0")
	}
	gotP1, ok := a.State.SlotByID("p1a")
	if !ok || gotP1.Page != 0 {
		t.Fatalf("expected p1a landed cleanly on Page=0, got %+v", gotP1)
	}

	// BlockWinGestures toggle persists round-trip and renders a real RoleSwitch in Settings.
	a.State.ToggleBlockWinGestures()
	snap, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if !snap.BlockWinGestures {
		t.Fatal("expected persisted BlockWinGestures=true")
	}
	a.State.SettingsSection = SettingsSectionWindow
	a.syncAll()
	ttSet := ui.NewTester(a.SettingsView, 1020, 720)
	ttSet.Frame()
	if _, ok := ttSet.AccessByRole(ui.RoleSwitch, "屏蔽 Windows 边缘手势"); !ok {
		t.Fatal("expected RoleSwitch for 屏蔽 Windows 边缘手势 inside Settings")
	}
}

func TestMarkdownNoteParserToggleAndEditor(t *testing.T) {
	// 1. Block parser recognizes headings, tasks, bullets, ordered lists, quotes, rules, paragraphs.
	src := "# 标题\n- [ ] 待完成\n- [x] 已完成\n- 普通项\n1. 第一步\n> 引用\n---\n普通正文"
	blocks := parseMarkdownBlocks(src)
	if len(blocks) != 8 {
		t.Fatalf("expected 8 parsed blocks, got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].kind != mdHeading || blocks[0].level != 1 || blocks[1].kind != mdTask || blocks[1].checked || !blocks[2].checked {
		t.Fatalf("unexpected block kinds: %+v", blocks[:3])
	}
	if blocks[3].kind != mdBullet || blocks[4].kind != mdOrdered || blocks[5].kind != mdQuote || blocks[6].kind != mdRule {
		t.Fatalf("unexpected block kinds: %+v", blocks[3:7])
	}

	// 2. Inline parser tokenizes bold, italic, code, strike cleanly.
	spans := parseMarkdownInline("hello **bold** *it* `code` ~~del~~!")
	if len(spans) < 7 {
		t.Fatalf("expected inline spans tokenized, got %+v", spans)
	}

	// 3. Task line toggling flips exact source line cleanly.
	toggled, ok := toggleMarkdownTaskLine(src, 1)
	if !ok || !strings.Contains(toggled, "- [x] 待完成") {
		t.Fatalf("expected line 1 toggled to checked, got ok=%v %q", ok, toggled)
	}

	// 4. Single unified free-resize Markdown note widget (no duplicate wide template, no ratio lock).
	spec, found := WidgetSpecByKind(grid.StackItemKindMarkdownNote)
	if !found || spec.Proportional || spec.Category != WidgetCatProductivity {
		t.Fatalf("expected free-resize Markdown note spec in productivity category, got %+v", spec)
	}
	if len(spec.Variants) != 1 {
		t.Fatalf("expected single starter variant with no ratio templates, got %+v", spec.Variants)
	}
	for _, w := range BuiltInWidgets() {
		if w.Kind == grid.StackItemKindMarkdownNoteWide {
			t.Fatalf("expected legacy duplicate markdown_note_wide removed from catalog: %+v", w)
		}
	}

	// 5. Clicking a task checkbox directly on the desktop card toggles it WITHOUT opening inline editor.
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.EditMode = false
	a.State.Slots = nil
	sl, ok := a.State.AddWidgetSlot(grid.StackItemKindMarkdownNote, "公告板", 2, 2)
	if !ok {
		t.Fatal("failed to add Markdown noticeboard slot")
	}
	if sl.IsProportional() {
		t.Fatal("expected markdown_note slot NOT to be proportionally locked")
	}
	// Verify free resize along right edge, bottom edge, and corner to arbitrary aspect ratios.
	a.State.SetCanvasSize(1280, 720)
	lay := a.State.CurrentLayout()
	a.State.Drag = DragState{Kind: DragResizeRight, SlotID: sl.ID, IsDesktop: true, Orig: sl, Preview: sl, Valid: true}
	if !a.State.UpdateDrag(lay.StepX()*2, 0, 1280, 720) || !a.State.CommitDrag() {
		t.Fatal("expected free horizontal resize on markdown_note to succeed")
	}
	sl, _ = a.State.SlotByID(sl.ID)
	if sl.ColSpan != 4 || sl.RowSpan != 2 {
		t.Fatalf("expected 4x2 after free right resize, got %dx%d", sl.ColSpan, sl.RowSpan)
	}
	a.State.Drag = DragState{Kind: DragResizeBottom, SlotID: sl.ID, IsDesktop: true, Orig: sl, Preview: sl, Valid: true}
	if !a.State.UpdateDrag(0, lay.StepY()*1, 1280, 720) || !a.State.CommitDrag() {
		t.Fatal("expected free vertical resize on markdown_note to succeed")
	}
	sl, _ = a.State.SlotByID(sl.ID)
	if sl.ColSpan != 4 || sl.RowSpan != 3 {
		t.Fatalf("expected 4x3 after free bottom resize, got %dx%d", sl.ColSpan, sl.RowSpan)
	}
	a.updateWidgetItemConfig(sl.ID, func(it *grid.StackItem) {
		it.SetConfig("title", "本周公告")
		it.SetConfig("content", "# 公告\n- [ ] 准备演示文稿\n> 记得保持专注。")
	})
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, 1280, 760)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleCheckBox, "准备演示文稿"); !ok {
		t.Fatal("expected interactive task checkbox on desktop noticeboard in Browse Mode")
	}
	cb, _ := tt.AccessByRole(ui.RoleCheckBox, "准备演示文稿")
	tt.ClickAt(ui.Point{X: cb.Bounds.X + cb.Bounds.W/2, Y: cb.Bounds.Y + cb.Bounds.H/2})
	tt.Frame()
	got, _ := a.State.SlotByID(sl.ID)
	if !strings.Contains(got.ActiveItem().ConfigString("content", ""), "- [x] 准备演示文稿") {
		t.Fatalf("expected clicking checkbox to persist checked task, got %q", got.ActiveItem().ConfigString("content", ""))
	}
	if a.editingNoteItemID != "" {
		t.Fatal("expected checkbox toggle NOT to enter inline editor")
	}

	// 5b. Clicking non-edit areas of the noticeboard card (e.g. body/margin) must NOT enter edit mode!
	layNote := a.State.CurrentLayout()
	nr := layNote.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
	tt.ClickAt(ui.Point{X: nr.X + nr.W*0.5, Y: topBarHeight + nr.Y + nr.H*0.78})
	tt.Frame()
	if a.editingNoteItemID != "" {
		t.Fatalf("expected clicking non-edit area of note NOT to enter edit mode, got %q", a.editingNoteItemID)
	}

	// 6. Clicking the dedicated noticeboard edit pencil enters inline editing with rich formatting toolbar!
	editBtn, ok := tt.AccessByRole(ui.RoleButton, "编辑公告")
	if !ok {
		t.Fatal("expected inline 编辑公告 button on noticeboard card in Browse Mode")
	}
	tt.ClickAt(ui.Point{X: editBtn.Bounds.X + editBtn.Bounds.W*0.5, Y: editBtn.Bounds.Y + editBtn.Bounds.H*0.5})
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if a.editingNoteItemID != got.ActiveItem().ID {
		t.Fatalf("expected clicking noticeboard body to open inline editor, got %q", a.editingNoteItemID)
	}
	for _, must := range []string{"B", "H1", "H2", "完成"} {
		if !tt.HasText(must) {
			t.Fatalf("expected inline formatting toolbar button %q", must)
		}
	}
	// Clicking "B" inserts bold formatting markdown!
	tt.Click("B")
	tt.Frame()
	if !strings.Contains(a.inlineNoteBodySig.Peek(), "**") {
		t.Fatalf("expected B toolbar button to insert bold markdown, got %q", a.inlineNoteBodySig.Peek())
	}
	// Clicking "完成" commits and exits inline editing cleanly.
	tt.Click("完成")
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if a.editingNoteItemID != "" {
		t.Fatal("expected clicking 完成 to exit inline editor")
	}

	// 7. Standalone Widget Settings still exposes Markdown editor, color swatches & free-resize guidance.
	a.widgetSettingsSlotID = sl.ID
	ttWS := ui.NewTester(a.WidgetSettingsView, 860, 600)
	ttWS.Frame()
	for _, must := range []string{"便签标题与内容（Markdown）", "便签主题色", "暖琥珀", "显示标题栏", "自由缩放"} {
		if !ttWS.HasText(must) {
			t.Fatalf("expected %q in standalone Markdown note settings", must)
		}
	}
}

func TestBoardAndDesktopSlotIndependence(t *testing.T) {
	a := New()
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "layout.json")
	a.State.layoutPath = path

	origBoardLen := len(a.State.BoardSlots)
	origDeskLen := len(a.State.Slots)
	if origBoardLen == 0 || origDeskLen == 0 {
		t.Fatal("expected both BoardSlots and Slots seeded with defaults")
	}

	// Ensure globally unique IDs across modes.
	deskIDs := map[string]bool{}
	for _, sl := range a.State.Slots {
		deskIDs[sl.ID] = true
	}
	for _, sl := range a.State.BoardSlots {
		if deskIDs[sl.ID] {
			t.Fatalf("expected unique slot IDs across modes, collided on %q", sl.ID)
		}
	}

	// 1. Add a Markdown note to Board Mode ONLY -> Desktop Mode must stay unchanged.
	bNote, ok := a.State.AddWidgetSlotIn(false, grid.StackItemKindMarkdownNote, "看板便签", 2, 2)
	if !ok {
		t.Fatal("failed to add slot to Board Mode")
	}
	if len(a.State.BoardSlots) != origBoardLen+1 {
		t.Fatalf("expected BoardSlots=%d, got %d", origBoardLen+1, len(a.State.BoardSlots))
	}
	if len(a.State.Slots) != origDeskLen {
		t.Fatalf("adding to Board Mode leaked into Desktop Mode: want %d, got %d", origDeskLen, len(a.State.Slots))
	}

	// 2. Add a Clock to Desktop Mode ONLY -> Board Mode must stay unchanged.
	dClock, ok := a.State.AddWidgetSlotIn(true, grid.StackItemKindClock, "桌面时钟", 2, 1)
	if !ok {
		t.Fatal("failed to add slot to Desktop Mode")
	}
	if len(a.State.Slots) != origDeskLen+1 {
		t.Fatalf("expected Slots=%d, got %d", origDeskLen+1, len(a.State.Slots))
	}
	if len(a.State.BoardSlots) != origBoardLen+1 {
		t.Fatalf("adding to Desktop Mode leaked into Board Mode: want %d, got %d", origBoardLen+1, len(a.State.BoardSlots))
	}

	// 3. Remove from Board Mode -> Desktop Mode keeps all widgets intact.
	if !a.State.RemoveSlot(bNote.ID) {
		t.Fatal("expected RemoveSlot on board note to succeed")
	}
	if len(a.State.BoardSlots) != origBoardLen {
		t.Fatalf("expected BoardSlots=%d after delete, got %d", origBoardLen, len(a.State.BoardSlots))
	}
	if len(a.State.Slots) != origDeskLen+1 {
		t.Fatalf("deleting Board slot affected Desktop Mode: want %d, got %d", origDeskLen+1, len(a.State.Slots))
	}

	// 4. Verify persistence writes independent desktop.json and board.json files.
	dPath := filepath.Join(tmpDir, "desktop.json")
	bPath := filepath.Join(tmpDir, "board.json")
	dDoc, err := grid.LoadModeLayout(dPath)
	if err != nil {
		t.Fatalf("LoadModeLayout(desktop.json) failed: %v", err)
	}
	bDoc, err := grid.LoadModeLayout(bPath)
	if err != nil {
		t.Fatalf("LoadModeLayout(board.json) failed: %v", err)
	}
	if len(dDoc.Slots) != origDeskLen+1 || len(bDoc.Slots) != origBoardLen {
		t.Fatalf("unexpected persisted counts: desktop.json=%d board.json=%d", len(dDoc.Slots), len(bDoc.Slots))
	}
	foundClockInDesk := false
	for _, sl := range dDoc.Slots {
		if sl.ID == dClock.ID {
			foundClockInDesk = true
		}
	}
	for _, sl := range bDoc.Slots {
		if sl.ID == dClock.ID {
			t.Fatalf("desktop widget %q leaked into board.json", dClock.ID)
		}
	}
	if !foundClockInDesk {
		t.Fatalf("expected %q persisted in desktop.json", dClock.ID)
	}

	// 5. Empty Board Mode persists as "slots": [] in board.json and MUST stay empty
	// on reload while Desktop Mode keeps every widget intact!
	a.State.ClearSlotsIn(false)
	reloaded := NewState()
	if err := reloaded.EnablePersistenceAt(tmpDir); err != nil {
		t.Fatalf("EnablePersistenceAt failed: %v", err)
	}
	if len(reloaded.BoardSlots) != 0 {
		t.Fatalf("expected empty Board Mode after reload, got %d slots", len(reloaded.BoardSlots))
	}
	if len(reloaded.Slots) != origDeskLen+1 {
		t.Fatalf("expected Desktop Mode untouched with %d slots, got %d", origDeskLen+1, len(reloaded.Slots))
	}

	// 6. Legacy migration when board.json does NOT exist and layout.json lacks boardSlots
	// MUST NOT copy Desktop Page 0 into Board Mode!
	legacyDir := t.TempDir()
	rawLegacy := `{"config":{"density":6},"slots":[{"id":"slot-1","label":"P0","page":0,"col":0,"row":0,"colSpan":2,"rowSpan":2}],"desktopPageCount":1}`
	if err := os.WriteFile(filepath.Join(legacyDir, "layout.json"), []byte(rawLegacy), 0o644); err != nil {
		t.Fatal(err)
	}
	mig := NewState()
	if err := mig.EnablePersistenceAt(legacyDir); err != nil {
		t.Fatalf("EnablePersistenceAt legacy failed: %v", err)
	}
	if len(mig.Slots) != 1 {
		t.Fatalf("expected Desktop Mode migrated with 1 slot, got %d", len(mig.Slots))
	}
	if len(mig.BoardSlots) != 0 {
		t.Fatalf("expected Board Mode NOT copied from Desktop Page 0, got %d slots", len(mig.BoardSlots))
	}
}

func TestRealWidgetStackExpansionCleanAndIsolated(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.Grid.Density = 10
	a.State.StatusBar.Height = 80
	a.State.StatusBar.HeightSet = true
	a.State.EditMode = false
	a.State.Slots = []grid.Slot{
		{
			ID: "slot-1", Label: "天气", Page: 0, Col: 12, Row: 0, ColSpan: 4, RowSpan: 2,
			Items: []grid.StackItem{
				{ID: "slot-1-item-11", Label: "天气", Kind: grid.StackItemKindWeather, Config: map[string]string{"city": "北京"}},
				{ID: "slot-3-item-13", Label: "数字时钟", Kind: grid.StackItemKindClock},
			},
			ActiveIndex: 0,
		},
	}
	a.State.BoardSlots = []grid.Slot{
		{
			ID: "board-slot-1", Label: "看板天气", Page: 0, Col: 0, Row: 0, ColSpan: 4, RowSpan: 2,
			Items: []grid.StackItem{
				{ID: "board-slot-1-item-1", Label: "看板天气", Kind: grid.StackItemKindWeather, Config: map[string]string{"city": "上海"}},
			},
		},
	}
	a.syncAll()

	// Coexisting tiny Board Mode (360×467) and fullscreen Desktop Mode (1920×1080).
	ttBoard := ui.NewTester(a.BoardView, 360, 467)
	ttBoard.Frame()
	ttDesk := ui.NewTester(a.DesktopView, 1920, 1080)
	ttDesk.Frame()

	// Open the stack overlay strictly in Desktop Mode.
	cw, ch := a.computeCanvasSize(1920, 1080)
	if !a.State.OpenStackOverlayIn(true, "slot-1", cw, ch) {
		t.Fatal("failed to open Desktop stack overlay")
	}
	a.syncAll()
	ttBoard.Frame()
	ttDesk.Frame()

	// 1. Overlay must NOT appear inside the coexisting Board Mode window!
	if ttBoard.HasText("1 / 2 层") || ttBoard.HasText("数字时钟") {
		t.Fatal("expected Desktop Mode stack overlay NOT to bleed into Board Mode window")
	}

	// 2. Hero origin must come from Desktop Mode's 1920×1080 layout, NOT Board Mode's 360×467!
	if a.State.StackOverlayOrigin.X < 600 {
		t.Fatalf("expected Desktop hero origin X from 1920px layout (col 12), got X=%.1f", a.State.StackOverlayOrigin.X)
	}

	// 3. Expanded real widget cards must NEVER render raw internal item IDs or debug dimensions.
	for _, junk := range []string{"slot-1-item-11", "slot-3-item-13", "4×2"} {
		if ttDesk.HasText(junk) {
			t.Fatalf("expected raw debug text %q removed from expanded real widget card", junk)
		}
	}

	// 4. Flipping to layer 2 (数字时钟) must update the header to the active item's label!
	if err := ttDesk.Click("下一层"); err != nil {
		t.Fatalf("click next layer failed: %v", err)
	}
	ttDesk.Frame()
	if !ttDesk.HasText("数字时钟") || !ttDesk.HasText("2 / 2 层") {
		t.Fatalf("expected header updated to 数字时钟 / 2 / 2 层, texts=%v", ttDesk.Texts())
	}

	// 5. Updating global weather city reflects immediately inside expanded card (no stale snapshot).
	a.State.UpdateWeather(func(wc *grid.WeatherConfig) {
		wc.City = "杭州"
		wc.Lat = 30.2741
		wc.Lon = 120.1551
	})
	a.bumpWeather()
	ttDesk.Frame()
	if !ttDesk.HasText("杭州") {
		t.Fatalf("expected live global weather change (杭州) reflected immediately inside expanded card")
	}

	// 6. Unstacking layer 0 (天气) leaves single-item slot-1 with refreshed Label="数字时钟" (not stale "天气").
	if _, ok := a.State.UnstackItem("slot-1", 0); !ok {
		t.Fatal("UnstackItem failed")
	}
	rem, _ := a.State.SlotByIDIn(true, "slot-1")
	if rem.Label != "数字时钟" {
		t.Fatalf("expected remaining slot label refreshed to 数字时钟, got %q", rem.Label)
	}
}

func TestPerSlotRefreshIsolationNoAnimationReplay(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.Slots = []grid.Slot{
		{
			ID: "note-1", Label: "便签", Page: 0, Col: 0, Row: 0, ColSpan: 3, RowSpan: 3,
			Items: []grid.StackItem{{ID: "note-1-item-1", Label: "便签", Kind: grid.StackItemKindMarkdownNote}},
		},
		{
			ID: "clock-1", Label: "数字时钟", Page: 0, Col: 3, Row: 0, ColSpan: 2, RowSpan: 1,
			Items: []grid.StackItem{{ID: "clock-1-item-1", Label: "数字时钟", Kind: grid.StackItemKindClock}},
		},
		{
			ID: "weather-1", Label: "天气", Page: 0, Col: 5, Row: 0, ColSpan: 2, RowSpan: 1,
			Items: []grid.StackItem{{ID: "weather-1-item-1", Label: "天气", Kind: grid.StackItemKindWeather}},
		},
	}
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, 1280, 720)
	tt.Frame()

	beforeGlobal := a.slotsRevSig.Peek()
	beforeNote := a.slotConfigSig("note-1").Peek()
	beforeClock := a.slotConfigSig("clock-1").Peek()
	beforeWeather := a.slotConfigSig("weather-1").Peek()

	// Typing a single character in note-1 must bump ONLY note-1's signal —
	// never global slotsRevSig and never clock-1 / weather-1 signals.
	a.persistInlineBody("note-1", "# 标题\n新内容A")
	tt.Frame()
	if a.slotsRevSig.Peek() != beforeGlobal {
		t.Fatalf("editing note-1 bumped global slotsRevSig: %d -> %d", beforeGlobal, a.slotsRevSig.Peek())
	}
	if a.slotConfigSig("note-1").Peek() != beforeNote+1 {
		t.Fatalf("expected note-1 config signal incremented once, got %d -> %d", beforeNote, a.slotConfigSig("note-1").Peek())
	}
	if a.slotConfigSig("clock-1").Peek() != beforeClock || a.slotConfigSig("weather-1").Peek() != beforeWeather {
		t.Fatalf("editing note-1 leaked into unrelated widget signals: clock=%d weather=%d",
			a.slotConfigSig("clock-1").Peek(), a.slotConfigSig("weather-1").Peek())
	}
	if !tt.HasText("新内容A") {
		t.Fatal("expected updated note text rendered immediately in place")
	}

	// Entering & exiting inline edit mode must also stay strictly scoped to note-1.
	noteItem, _ := a.State.SlotByIDIn(true, "note-1")
	a.beginInlineNoteEdit(noteItem.ActiveItem())
	tt.Frame()
	if a.slotsRevSig.Peek() != beforeGlobal {
		t.Fatalf("beginInlineNoteEdit bumped global slotsRevSig: %d -> %d", beforeGlobal, a.slotsRevSig.Peek())
	}
	a.endInlineNoteEdit()
	tt.Frame()
	if a.slotsRevSig.Peek() != beforeGlobal {
		t.Fatalf("endInlineNoteEdit bumped global slotsRevSig: %d -> %d", beforeGlobal, a.slotsRevSig.Peek())
	}
}

func TestWidgetRegistryDynamicRegisterAndFallback(t *testing.T) {
	a := New()
	const pluginKind = "plugin:demo:hello"
	a.RegisterWidget(&WidgetProvider{
		Spec: WidgetSpec{
			ID:           "demo_hello",
			Kind:         pluginKind,
			Name:         "示例插件卡片",
			Category:     WidgetCatTools,
			Summary:      "动态注册测试插件组件",
			Icon:         tinadecui.IconSparkles,
			Proportional: false,
			Variants:     []WidgetVariant{{ColSpan: 2, RowSpan: 1, Label: "2×1"}},
		},
		IsReal: true,
		Render: func(a *App, c *ui.Context, tok tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
			ui.Text("HELLO_PLUGIN_FACE")
		},
		RenderSettings: func(a *App, c *ui.Context, tok tinadecui.Tokens, slotID string, item grid.StackItem) {
			a.settingsCard(tok, "插件自定义设置", func() {
				ui.Text("PLUGIN_SETTINGS_OK")
			})
		},
	})
	defer a.UnregisterWidget(pluginKind)

	// 1. Legacy alias resolves cleanly to markdown_note provider.
	if spec, ok := a.widgetRegistry().SpecByKind(grid.StackItemKindMarkdownNoteWide); !ok || spec.Kind != grid.StackItemKindMarkdownNote {
		t.Fatalf("expected legacy markdown_note_wide alias to resolve to markdown_note, got ok=%v %+v", ok, spec)
	}

	// 2. Dynamic plugin appears in catalog, participates in grid hooks, renders face & settings.
	a.State.Slots = nil
	sl, ok := a.State.AddWidgetSlotIn(true, pluginKind, "示例插件卡片", 2, 1)
	if !ok {
		t.Fatal("failed to add dynamic plugin slot")
	}
	if !sl.ActiveItem().IsRealWidget() || sl.IsProportional() {
		t.Fatalf("expected plugin hooks: IsReal=true Proportional=false, got real=%v prop=%v", sl.ActiveItem().IsRealWidget(), sl.IsProportional())
	}
	a.syncAll()
	tt := ui.NewTester(a.DesktopView, 1280, 720)
	tt.Frame()
	if !tt.HasText("HELLO_PLUGIN_FACE") {
		t.Fatal("expected dynamically registered plugin widget face rendered on desktop")
	}
	a.widgetSettingsSlotID = sl.ID
	ttWS := ui.NewTester(a.WidgetSettingsView, 860, 600)
	ttWS.Frame()
	if !ttWS.HasText("PLUGIN_SETTINGS_OK") {
		t.Fatal("expected dynamically registered plugin settings rendered in WidgetSettingsView")
	}

	// 3. Unregistering preserves the slot safely and degrades to fallback card ("组件未就绪").
	if !a.UnregisterWidget(pluginKind) {
		t.Fatal("expected UnregisterWidget to succeed")
	}
	tt.Frame()
	if !tt.HasText("组件未就绪") {
		t.Fatal("expected unregistered plugin slot to degrade safely to 组件未就绪 fallback card")
	}
	ttWS.Frame()
	if !ttWS.HasText("组件未就绪") {
		t.Fatal("expected unregistered plugin settings to degrade safely to 组件未就绪 card")
	}
}

type mockPluginRuntime struct {
	lastAction plugin.ActionEvent
	renderCnt  int
}

func (m *mockPluginRuntime) Render(ctx plugin.RenderContext) (plugin.Node, error) {
	m.renderCnt++
	title := ctx.Config["greeting"]
	if title == "" {
		title = "你好插件"
	}
	checked := ctx.Config["done"] == "true"
	return plugin.Node{
		Type:  "column",
		Style: plugin.NodeStyle{Padding: 10, Gap: 6},
		Children: []plugin.Node{
			{Type: "text", Text: title, Style: plugin.NodeStyle{FontSize: 15, FontWeight: "semibold"}},
			{Type: "progress", Value: 0.65, Style: plugin.NodeStyle{Height: 6, Color: "accent"}},
			{Type: "checkbox", Text: "完成打卡", Checked: checked, Action: "toggle_done"},
			{Type: "button", Text: "切换问候", Action: "greet", Payload: "hi"},
			{Type: "canvas", Style: plugin.NodeStyle{Height: 28}, Draw: []plugin.DrawCmd{
				{Op: "fillRect", X: 0, Y: 0, W: 40, H: 12, Radius: 4, Color: "accent"},
				{Op: "circle", X: 60, Y: 14, R: 8, StrokeWidth: 1.5, Color: "#10b981"},
				{Op: "line", X: 80, Y: 4, X2: 120, Y2: 20, StrokeWidth: 2, Color: "muted"},
			}},
		},
	}, nil
}

func (m *mockPluginRuntime) HandleAction(ev plugin.ActionEvent) (plugin.ActionResult, error) {
	m.lastAction = ev
	switch ev.Action {
	case "toggle_done":
		return plugin.ActionResult{ConfigPatch: map[string]string{"done": ev.Payload}}, nil
	case "greet":
		return plugin.ActionResult{ConfigPatch: map[string]string{"greeting": "已更新问候"}, Toast: "问候已更新"}, nil
	}
	return plugin.ActionResult{}, nil
}

func (m *mockPluginRuntime) Close() error { return nil }

func TestSettingsRedesignAndPluginPhase1(t *testing.T) {
	a := New()
	// 1. Settings right pane removes redundant HeaderBar subtitle/title copy
	// while keeping Grid actions cleanly inside the page card.
	a.State.SettingsSection = SettingsSectionGrid
	a.syncAll()
	tt := ui.NewTester(a.SettingsView, 1020, 720)
	tt.Frame()
	if tt.HasText("控制 1:1 正方形网格密度、间距、圆角与辅助显示") {
		t.Fatal("expected redundant HeaderBar subtitle removed from Settings right pane")
	}
	if !tt.HasText("布局重置") || !tt.HasText("恢复默认") || !tt.HasText("清空插槽") {
		t.Fatal("expected Grid reset controls relocated into 布局重置 card")
	}

	// 2. 插件 tab renders cleanly in empty state.
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	a.Plugins = plugin.NewManager(pluginsDir, nil)
	if err := a.Plugins.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	a.State.SettingsSection = SettingsSectionPlugins
	a.settingsSecSig.Set(SettingsSectionPlugins)
	a.syncAll()
	tt.Frame()
	if !tt.HasText("插件包与目录") || !tt.HasText("导入插件包") || !tt.HasText("还没有安装外部插件") {
		t.Fatal("expected 插件 settings page empty state & actions rendered")
	}

	// 3. Install a manifest + attach mock runtime, verify card & schema rendering + pending banner.
	plugDir := filepath.Join(pluginsDir, "com.example.phase1")
	if err := os.MkdirAll(plugDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestJSON := `{
  "id": "com.example.phase1",
  "name": "骨架测试插件",
  "version": "0.1.0",
  "author": "阑山",
  "description": "验证统一 DSL 与 Schema",
  "runtime": "wasm",
  "entry": "widget.wasm",
  "permissions": ["storage"],
  "widgets": [{
    "id": "card",
    "name": "状态小卡",
    "category": "tools",
    "settingsSchema": [
      {"key": "greeting", "label": "问候语", "type": "text", "default": "你好"},
      {"key": "done", "label": "已完成", "type": "bool", "default": "false"},
      {"key": "level", "label": "等级", "type": "number", "min": 1, "max": 5, "step": 1, "default": "2"},
      {"key": "mode", "label": "模式", "type": "select", "default": "a", "options": [{"value": "a", "label": "简洁"}, {"value": "b", "label": "详细"}]},
      {"key": "tint", "label": "主色", "type": "color", "default": "#3b82f6"}
    ]
  }]
}`
	if err := os.WriteFile(filepath.Join(plugDir, "manifest.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugDir, "widget.wasm"), []byte{0x00, 0x61, 0x73, 0x6d}, 0o644); err != nil {
		t.Fatal(err)
	}
	rt := &mockPluginRuntime{}
	a.Plugins.RegisterRuntime(plugin.RuntimeWasm, func(p *plugin.LoadedPlugin) (plugin.Runtime, error) {
		return rt, nil
	})
	if err := a.Plugins.Scan(); err != nil {
		t.Fatalf("Scan with mock runtime failed: %v", err)
	}
	a.registerPluginWidgets()

	// Toggle plugin triggers pending-restart banner in Settings.
	a.Plugins.SetEnabled("com.example.phase1", true)
	a.bumpSettings()
	tt.Frame()
	if !tt.HasText("骨架测试插件") || !tt.HasText("WASM") || !tt.HasText("将在下次启动阑山桌面时加载生效") {
		t.Fatal("expected installed Wasm plugin card and pending-restart banner")
	}

	// Add plugin widget slot to Desktop Mode and test DSL rendering + action ConfigPatch.
	kind := plugin.WidgetKind("com.example.phase1", "card")
	a.State.Slots = nil
	sl, ok := a.State.AddWidgetSlotIn(true, kind, "状态小卡", 2, 2)
	if !ok {
		t.Fatal("failed to add plugin widget slot")
	}
	a.syncAll()
	ttD := ui.NewTester(a.DesktopView, 1280, 720)
	ttD.Frame()
	if !ttD.HasText("你好插件") || !ttD.HasText("切换问候") || !ttD.HasText("完成打卡") {
		t.Fatal("expected plugin DSL nodes rendered on desktop")
	}
	ttD.Click("切换问候")
	ttD.Frame()
	if rt.lastAction.Action != "greet" || !ttD.HasText("已更新问候") {
		t.Fatalf("expected action ConfigPatch applied cleanly, lastAction=%+v", rt.lastAction)
	}

	// Verify auto-generated settingsSchema UI renders in standalone WidgetSettingsView.
	a.widgetSettingsSlotID = sl.ID
	ttWS := ui.NewTester(a.WidgetSettingsView, 860, 600)
	ttWS.Frame()
	for _, must := range []string{"问候语", "已完成", "等级", "模式", "主色", "简洁", "详细"} {
		if !ttWS.HasText(must) {
			t.Fatalf("expected auto-generated schema control %q in WidgetSettingsView", must)
		}
	}
}

func TestDualJSAndWasmPluginsLiveUI(t *testing.T) {
	a := New()
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	mgr := plugin.NewManager(pluginsDir, nil)
	mgr.RegisterRuntime(plugin.RuntimeJS, plugin.NewJSRuntime)
	mgr.RegisterRuntime(plugin.RuntimeWasm, plugin.NewWasmRuntime)
	if _, err := mgr.InstallFromDir(filepath.Join("..", "..", "examples", "plugins", "hello-js")); err != nil {
		t.Fatalf("install hello-js failed: %v", err)
	}
	if _, err := mgr.InstallFromDir(filepath.Join("..", "..", "examples", "plugins", "pulse-wasm")); err != nil {
		t.Fatalf("install pulse-wasm failed: %v", err)
	}
	if err := mgr.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	defer mgr.CloseAll()
	a.Plugins = mgr
	a.registerPluginWidgets()

	// Settings 插件 tab displays both live ready badges and zero load errors.
	a.State.SettingsSection = SettingsSectionPlugins
	a.settingsSecSig.Set(SettingsSectionPlugins)
	a.syncAll()
	ttS := ui.NewTester(a.SettingsView, 1020, 720)
	ttS.Frame()
	for _, must := range []string{"JS · 已就绪", "Wasm · 已就绪", "专注计数器 (JS)", "声波脉冲 (Wasm)"} {
		if !ttS.HasText(must) {
			t.Fatalf("expected %q in Settings 插件 tab", must)
		}
	}

	// Place both real plugin widgets on Desktop Mode and interact with both live.
	a.State.Slots = nil
	jsKind := plugin.WidgetKind("com.lanmountain.example.hello-js", "focus_counter")
	wasmKind := plugin.WidgetKind("com.lanmountain.example.pulse-wasm", "pulse_meter")
	if _, ok := a.State.AddWidgetSlotIn(true, jsKind, "专注计数", 2, 2); !ok {
		t.Fatal("failed to place JS widget")
	}
	if _, ok := a.State.AddWidgetSlotIn(true, wasmKind, "声波脉冲", 2, 2); !ok {
		t.Fatal("failed to place Wasm widget")
	}
	a.syncAll()
	ttD := ui.NewTester(a.DesktopView, 1280, 720)
	ttD.Frame()
	if !ttD.HasText("0 / 6") || !ttD.HasText("#0") {
		t.Fatal("expected initial JS and Wasm plugin widget faces on desktop")
	}
	ttD.Click("记录 1 次")
	ttD.Frame()
	if !ttD.HasText("1 / 6") {
		t.Fatal("expected JS widget +1 action to persist and refresh face to 1 / 6")
	}
	ttD.Click("切换节奏")
	ttD.Frame()
	if !ttD.HasText("#1") {
		t.Fatal("expected Wasm widget action to patch phase and refresh face to #1")
	}
}

func TestWidgetMetricsGoldenBalance(t *testing.T) {
	// Across realistic desktop densities, outer padding stays in the calm single-margin
	// band (~4%..9% of short side), square analog dial stays around ~80.5% of outer card
	// side, and integer span multiples preserve strict monotonic scaling.
	for _, cfg := range []struct {
		name string
		w, h float32
		den  int
	}{
		{"laptop_1360_d10", 1360, 740, 10},
		{"laptop_1360_d6", 1360, 740, 6},
		{"desktop_1920_d10", 1920, 960, 10},
		{"compact_960_d8", 960, 540, 8},
	} {
		g := grid.Config{Density: cfg.den, Gap: 14, PaddingX: 16, PaddingY: 16}.Normalized()
		lay := g.ComputeLayout(cfg.w, cfg.h)

		r21 := lay.SlotRect(0, 0, 2, 1)
		r42 := lay.SlotRect(0, 0, 4, 2)
		r22 := lay.SlotRect(0, 0, 2, 2)
		r44 := lay.SlotRect(0, 0, 4, 4)

		for _, r := range []grid.Rect{r21, r42, r22, r44} {
			pad := WidgetCardPad(r.W, r.H, false)
			short := min(r.W, r.H)
			ratio := pad / short
			if pad < widgetPadMin || pad > widgetPadMax {
				t.Fatalf("%s slot %.0fx%.0f pad=%.2f outside [%.0f, %.0f]", cfg.name, r.W, r.H, pad, widgetPadMin, widgetPadMax)
			}
			if ratio > 0.095 {
				t.Fatalf("%s slot %.0fx%.0f pad ratio=%.3f too large (double padding risk)", cfg.name, r.W, r.H, ratio)
			}
		}

		// Zero padding for full-bleed noticeboard.
		if p := WidgetCardPad(r22.W, r22.H, true); p != 0 {
			t.Fatalf("expected full-bleed pad=0, got %v", p)
		}

		pad21 := WidgetCardPad(r21.W, r21.H, false)
		pad42 := WidgetCardPad(r42.W, r42.H, false)
		m21 := ComputeWidgetMetrics(2, 1, r21.W-pad21*2, r21.H-pad21*2)
		m42 := ComputeWidgetMetrics(4, 2, r42.W-pad42*2, r42.H-pad42*2)
		if m42.ScaleWide() <= m21.ScaleWide() {
			t.Fatalf("%s expected 4x2 wide scale > 2x1 scale: %.3f vs %.3f", cfg.name, m42.ScaleWide(), m21.ScaleWide())
		}

		pad22 := WidgetCardPad(r22.W, r22.H, false)
		m22 := ComputeWidgetMetrics(2, 2, r22.W-pad22*2, r22.H-pad22*2)
		dialFrac := m22.SquareDialSize() / min(r22.W, r22.H)
		if dialFrac < 0.76 || dialFrac > 0.84 {
			t.Fatalf("%s 2x2 square dial fraction %.3f outside calm optical band [0.76, 0.84]", cfg.name, dialFrac)
		}
		if m22.Wide || !m42.Wide {
			t.Fatalf("%s aspect classification wrong: m22.Wide=%v m42.Wide=%v", cfg.name, m22.Wide, m42.Wide)
		}
	}
}

func TestPluginMarketTabUI(t *testing.T) {
	a := New()
	a.State.SettingsSection = SettingsSectionPlugins
	a.pluginSubTab = "market"
	a.pluginMarketIndex = &plugin.MarketIndex{
		SchemaVersion: "1.0.0",
		SourceID:      "official.lanmountain.mygo",
		SourceName:    "阑山桌面官方插件市场 (MyGo)",
		GeneratedAt:   "2026-12-22T03:00:00Z",
		Plugins: []plugin.MarketEntry{
			{
				ID:          "com.lanmountain.example.hello-js",
				Name:        "专注计数器 (JS)",
				Author:      "阑山桌面",
				Description: "JS 沙盒示例",
				Version:     "1.0.0",
				Runtime:     plugin.RuntimeJS,
				SizeBytes:   1699,
				Widgets:     []plugin.MarketWidget{{ID: "focus_counter", Name: "专注计数"}},
			},
			{
				ID:          "com.lanmountain.example.pulse-wasm",
				Name:        "声波脉冲 (Wasm)",
				Author:      "阑山桌面",
				Description: "Wasm 沙盒示例",
				Version:     "1.0.0",
				Runtime:     plugin.RuntimeWasm,
				SizeBytes:   1255979,
				Widgets:     []plugin.MarketWidget{{ID: "pulse_meter", Name: "声波脉冲"}},
			},
		},
	}
	a.syncAll()
	tt := ui.NewTester(a.SettingsView, 1020, 720)
	tt.Frame()
	for _, must := range []string{"官方插件市场", "专注计数器 (JS)", "声波脉冲 (Wasm)", "安装"} {
		if !tt.HasText(must) {
			t.Fatalf("expected %q in 插件市场 tab", must)
		}
	}
	// Filter to Wasm only.
	a.pluginMarketFilter = plugin.RuntimeWasm
	a.bumpSettings()
	tt.Frame()
	if tt.HasText("专注计数器 (JS)") || !tt.HasText("声波脉冲 (Wasm)") {
		t.Fatal("expected Wasm filter to hide JS plugin and keep Wasm plugin")
	}
}

func TestUpdatesSettingsPageUIAndPersistence(t *testing.T) {
	a := New()
	a.State.layoutPath = filepath.Join(t.TempDir(), "layout.json")
	a.State.SettingsSection = SettingsSectionUpdates
	a.syncAll()

	tt := ui.NewTester(a.SettingsView, 1020, 720)
	tt.Frame()
	for _, must := range []string{"关于与更新", "更新通道与关于", "接收预发布版本（RC / Beta）", "查看全部发布版本", "GitHub 仓库"} {
		if !tt.HasText(must) {
			t.Fatalf("expected %q in 关于与更新 tab", must)
		}
	}

	// Toggle prerelease channel & verify persistence.
	a.State.ReceivePrereleases = true
	a.State.SaveLayout()
	snap, err := grid.LoadFrom(a.State.layoutPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if !snap.ReceivePrereleases {
		t.Fatal("expected ReceivePrereleases persisted in layout.json")
	}

	// Available update renders release notes & 下载并安装 button.
	a.updateAvail = &mygo.Update{
		Version: "1.0.0",
		Notes:   "正式版发布：全新光学比例引擎、JS/Wasm 插件市场与自动更新。",
		Date:    time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
	}
	a.bumpSettings()
	tt.Frame()
	for _, must := range []string{"新版本 v1.0.0", "下载并安装", "正式版发布"} {
		if !tt.HasText(must) {
			t.Fatalf("expected %q when update is available", must)
		}
	}

	// Installing shows progress; ready shows 立即重启.
	a.updateInstalling = true
	a.updateProgress = 0.62
	a.updateDownloaded = 12 << 20
	a.updateTotal = 20 << 20
	a.bumpSettings()
	tt.Frame()
	if !tt.HasText("下载更新包") || !tt.HasText("62%") {
		t.Fatal("expected download progress shown while installing")
	}

	a.updateInstalling = false
	a.updateReady = true
	a.updateProgress = 1
	a.bumpSettings()
	tt.Frame()
	if !tt.HasText("立即重启") || !tt.HasText("更新完成") {
		t.Fatal("expected 立即重启 and 更新完成 when update is ready")
	}
}

func TestS3UpdateSourceRoutingAndFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/updates/stable/update-windows-amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.0.0"}`))
		case "/updates/rc/update-windows-amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.0.0-rc.1"}`))
		case "/updates/stable/update-darwin-universal.json":
			_, _ = w.Write([]byte(`{"version":"1.0.0-uni"}`))
		case "/updates/rc/app-1.0.0-rc.1.tar.gz":
			_, _ = w.Write([]byte("from-s3-rc"))
		case "/fallback/only-github.tar.gz":
			_, _ = w.Write([]byte("from-github"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	src := &s3UpdateSource{
		baseURL:    srv.URL + "/updates",
		httpClient: srv.Client(),
		goos:       "windows",
		goarch:     "amd64",
	}

	readAll := func(rc io.ReadCloser, err error) string {
		t.Helper()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	if got := readAll(src.Manifest(context.Background(), false)); got != `{"version":"1.0.0"}` {
		t.Fatalf("stable manifest mismatch: %s", got)
	}
	if got := readAll(src.Manifest(context.Background(), true)); got != `{"version":"1.0.0-rc.1"}` {
		t.Fatalf("rc manifest mismatch: %s", got)
	}

	src.goos, src.goarch = "darwin", "arm64"
	if got := readAll(src.Manifest(context.Background(), false)); got != `{"version":"1.0.0-uni"}` {
		t.Fatalf("darwin universal manifest mismatch: %s", got)
	}

	// Open hits S3 mirror first.
	if got := readAll(src.Open(context.Background(), srv.URL+"/github/releases/download/v1.0.0-rc.1/app-1.0.0-rc.1.tar.gz")); got != "from-s3-rc" {
		t.Fatalf("expected S3 rc mirror hit, got %q", got)
	}
	// Open falls back cleanly to original URL when S3 returns 404.
	if got := readAll(src.Open(context.Background(), srv.URL+"/fallback/only-github.tar.gz")); got != "from-github" {
		t.Fatalf("expected GitHub fallback hit, got %q", got)
	}

	// Verify HTTP 403 on S3 falls back seamlessly to GitHub for BOTH stable AND rc channels!
	var fbSrv *httptest.Server
	fbSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/updates/rc/update-windows-amd64.json", "/updates/stable/update-windows-amd64.json",
			"/updates/rc/app-1.0.0-rc.3.tar.gz", "/updates/stable/app-1.0.0-rc.3.tar.gz":
			http.Error(w, "AccessDenied", http.StatusForbidden)
		case "/gh/releases":
			if r.Header.Get("User-Agent") == "" {
				http.Error(w, "missing User-Agent", http.StatusForbidden)
				return
			}
			_, _ = fmt.Fprintf(w, `[
				{"tag_name":"v1.0.0-rc.4","draft":true,"prerelease":true,"assets":[{"name":"update-windows-amd64.json","browser_download_url":"%s/gh/dl/rc4.json"}]},
				{"tag_name":"v1.0.0-rc.2","draft":false,"prerelease":true,"assets":[{"name":"update-windows-amd64.json","browser_download_url":"%s/gh/dl/rc2.json"}]},
				{"tag_name":"v1.0.0-rc.3","draft":false,"prerelease":true,"assets":[{"name":"update-windows-amd64.json","browser_download_url":"%s/gh/dl/rc3.json"}]},
				{"tag_name":"v0.9.9","draft":false,"prerelease":true,"assets":[]}
			]`, fbSrv.URL, fbSrv.URL, fbSrv.URL)
		case "/gh/dl/rc3.json":
			_, _ = w.Write([]byte(`{"version":"1.0.0-rc.3"}`))
		case "/gh/releases/latest/download/update-windows-amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.0.0-stable-fb"}`))
		case "/gh/releases/download/v1.0.0-rc.3/app-1.0.0-rc.3.tar.gz":
			_, _ = w.Write([]byte("from-github-after-403"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fbSrv.Close()

	fbSrc := &s3UpdateSource{
		baseURL:      fbSrv.URL + "/updates",
		githubFeed:   fbSrv.URL + "/gh/releases",
		githubAPIURL: fbSrv.URL + "/gh/releases",
		httpClient:   fbSrv.Client(),
		goos:         "windows",
		goarch:       "amd64",
	}

	if got := readAll(fbSrc.Manifest(context.Background(), true)); got != `{"version":"1.0.0-rc.3"}` {
		t.Fatalf("expected RC S3 403 -> GitHub v1.0.0-rc.3 fallback, got %s", got)
	}
	if got := readAll(fbSrc.Manifest(context.Background(), false)); got != `{"version":"1.0.0-stable-fb"}` {
		t.Fatalf("expected stable S3 403 -> GitHub latest fallback, got %s", got)
	}
	if got := readAll(fbSrc.Open(context.Background(), fbSrv.URL+"/gh/releases/download/v1.0.0-rc.3/app-1.0.0-rc.3.tar.gz")); got != "from-github-after-403" {
		t.Fatalf("expected archive S3 403 -> GitHub fallback, got %s", got)
	}

	if compareReleaseVersions("v1.0.0", "v1.0.0-rc.3") <= 0 ||
		compareReleaseVersions("v1.0.0-rc.10", "v1.0.0-rc.3") <= 0 ||
		compareReleaseVersions("v1.0.0-rc.3", "v1.0.0-rc.2") <= 0 {
		t.Fatal("semver comparison ordering mismatch")
	}
}

func TestI18nLiveSwitchAndPersistence(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	dir := t.TempDir()
	a := New()
	if err := a.State.EnablePersistenceAt(dir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("EnablePersistenceAt failed: %v", err)
	}
	a.State.SettingsSection = SettingsSectionAppearance
	a.syncAll()

	tt := ui.NewTester(a.SettingsView, 1020, 720)
	tt.Frame()
	if !tt.HasText("界面语言") {
		t.Fatal("expected Chinese language card title initially")
	}

	// Switch to English live via applyLanguage + SaveLayout + syncAll.
	a.applyLanguage(i18n.LangEn)
	a.State.SaveLayout()
	a.syncAll()
	tt.Frame()
	for _, must := range []string{"Language", "Theme", "Surface Material", "Stack Depth", "App Icon Style", "Text Scale", "Desktop & Grid", "Wallpaper & Window", "Status Bar & Dock", "Weather", "Appearance", "Plugins", "About & Updates"} {
		if !tt.HasText(must) {
			t.Fatalf("expected English string %q in Settings Appearance tab", must)
		}
	}

	// Check Updates, Weather, and Plugins tabs in English.
	for _, tc := range []struct {
		sec  string
		want []string
	}{
		{SettingsSectionUpdates, []string{"Update Channel & About", "Check for Updates", "GitHub Repo"}},
		{SettingsSectionWeather, []string{"Weather Location & Live Conditions", "Units & Display", "Celsius °C"}},
		{SettingsSectionPlugins, []string{"Installed", "Marketplace", "Import Package"}},
	} {
		a.State.SettingsSection = tc.sec
		a.syncAll()
		tt.Frame()
		for _, must := range tc.want {
			if !tt.HasText(must) {
				t.Fatalf("section %s: expected English string %q", tc.sec, must)
			}
		}
	}

	// BoardLayer.Label() follows active locale.
	if got := BoardLayerBottom.Label(); got != "Bottom" {
		t.Fatalf("expected English BoardLayerBottom label 'Bottom', got %q", got)
	}

	// Verify Dock labels render English on Board Mode canvas.
	dt := ui.NewTester(a.BoardView, 1020, 720)
	dt.Frame()
	for _, must := range []string{"Edit", "Settings", "Desktop"} {
		if !dt.HasText(must) {
			t.Fatalf("expected English Dock label %q", must)
		}
	}

	// Verify layout.json persistence round-trip.
	reloaded := NewState()
	if err := reloaded.EnablePersistenceAt(dir); err != nil {
		t.Fatalf("reload EnablePersistenceAt failed: %v", err)
	}
	if reloaded.Language != i18n.LangEn {
		t.Fatalf("expected persisted Language %q, got %q", i18n.LangEn, reloaded.Language)
	}

	// Switch to Japanese and Traditional Chinese and verify live updates.
	a.State.SettingsSection = SettingsSectionAppearance
	a.applyLanguage(i18n.LangJa)
	a.syncAll()
	tt.Frame()
	if !tt.HasText("表示言語") || !tt.HasText("情報と更新") {
		t.Fatal("expected Japanese UI strings after switching to ja")
	}

	a.applyLanguage(i18n.LangZhHant)
	a.syncAll()
	tt.Frame()
	if !tt.HasText("介面語言") || !tt.HasText("關於與更新") {
		t.Fatal("expected Traditional Chinese UI strings after switching to zh-Hant")
	}
}

func TestDarwinBoardLayerSpec(t *testing.T) {
	const fullScreenPrimary uint64 = 1 << 7

	// Normal -> Bottom lowers level below NSNormalWindowLevel, sets Stationary, orders back,
	// and preserves existing FullScreenPrimary collectionBehavior.
	spec, beh := computeDarwinBoardLayer(BoardLayerBottom, nsWindowLevelNormal, fullScreenPrimary)
	if spec.level != nsWindowLevelBelowNormal || !spec.orderBack || !spec.setStationary || spec.hidesOnDeactivate {
		t.Fatalf("unexpected bottom transition: %+v", spec)
	}
	if beh != (fullScreenPrimary | nsCollectionBehaviorStationary) {
		t.Fatalf("unexpected bottom behavior: %#x", beh)
	}

	// Bottom -> Top raises to NSFloatingWindowLevel, clears Stationary, orders front regardless.
	spec, beh = computeDarwinBoardLayer(BoardLayerTop, nsWindowLevelBelowNormal, beh)
	if spec.level != nsWindowLevelFloating || !spec.orderFrontRegardless || spec.orderBack || spec.setStationary || spec.hidesOnDeactivate {
		t.Fatalf("unexpected top transition: %+v", spec)
	}
	if beh != fullScreenPrimary {
		t.Fatalf("expected Stationary cleared on top, got %#x", beh)
	}

	// Staying Top does NOT repeatedly steal ordering from Settings when re-applied.
	spec, beh = computeDarwinBoardLayer(BoardLayerTop, nsWindowLevelFloating, beh)
	if spec.orderFrontRegardless {
		t.Fatal("expected no repeated orderFrontRegardless when already at floating level")
	}
	if beh != fullScreenPrimary {
		t.Fatalf("expected behavior unchanged, got %#x", beh)
	}

	// Top -> Normal restores NSNormalWindowLevel cleanly.
	spec, beh = computeDarwinBoardLayer(BoardLayerNormal, nsWindowLevelFloating, beh)
	if spec.level != nsWindowLevelNormal || spec.orderBack || spec.orderFrontRegardless || spec.setStationary {
		t.Fatalf("unexpected normal transition: %+v", spec)
	}
	if beh != fullScreenPrimary {
		t.Fatalf("expected behavior unchanged on normal, got %#x", beh)
	}
}

func TestFeedbackURLBuilderAndTruncation(t *testing.T) {
	diag := "- Version: `v1.0.0-rc.1`\n- OS / Arch: `darwin/arm64`"
	u, body, truncated := buildFeedbackIssueURL(FeedbackBug, "macOS board layer", "Steps to repro", true, diag)
	if truncated {
		t.Fatal("expected short feedback URL not to truncate")
	}
	if !strings.HasPrefix(u, issuesNewURL+"?") {
		t.Fatalf("unexpected issue URL prefix: %s", u)
	}
	if !strings.Contains(u, "labels=bug") || !strings.Contains(u, "macOS+board+layer") || !strings.Contains(u, "darwin") {
		t.Fatalf("expected encoded labels, title, and diagnostics in URL: %s", u)
	}
	if !strings.Contains(body, "### Environment") || !strings.Contains(body, "darwin/arm64") {
		t.Fatalf("expected diagnostics section in body: %s", body)
	}

	// Without diagnostics.
	u2, body2, _ := buildFeedbackIssueURL(FeedbackFeature, "[Feature] Custom clock", "Need 12h mode", false, diag)
	if strings.Contains(body2, "darwin/arm64") || strings.Contains(u2, "darwin") {
		t.Fatal("expected diagnostics omitted when includeDiag=false")
	}
	if !strings.Contains(u2, "labels=enhancement") || strings.Contains(u2, "%5BFeature%5D+%5BFeature%5D") {
		t.Fatalf("expected single [Feature] prefix and enhancement label: %s", u2)
	}

	// Overlong body triggers safe truncation and returns full body for clipboard.
	longDesc := strings.Repeat("详细复现日志 ", 700)
	u3, full3, trunc3 := buildFeedbackIssueURL(FeedbackPlugin, "crash", longDesc, true, diag)
	if !trunc3 {
		t.Fatal("expected overlong feedback URL to set truncated=true")
	}
	if len(u3) > maxIssueURLLength {
		t.Fatalf("expected truncated URL <= %d bytes, got %d", maxIssueURLLength, len(u3))
	}
	if !strings.Contains(full3, strings.TrimSpace(longDesc)) {
		t.Fatal("expected fullBody returned intact for clipboard fallback")
	}
}

func TestFeedbackCenterUIAndActions(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	a := New()
	a.State.SettingsSection = SettingsSectionUpdates
	a.ensureFeedbackSignals()
	a.feedbackTitleSig.Set("看板置底问题")
	a.feedbackBodySig.Set("点击置底后仍盖在浏览器上面")
	a.syncAll()

	tt := ui.NewTester(a.SettingsView, 1020, 1200)
	tt.Frame()
	for _, must := range []string{"反馈中心", "Bug 反馈", "功能建议", "插件问题", "附带环境诊断信息", "复制诊断信息", "前往 GitHub 提交"} {
		if !tt.HasText(must) {
			t.Fatalf("expected %q in Feedback Center card", must)
		}
	}

	// Copy diagnostics button writes safe Markdown diagnostics to clipboard.
	if err := tt.Click("复制诊断信息"); err != nil {
		t.Fatalf("click 复制诊断信息 failed: %v", err)
	}
	tt.Frame()
	if !strings.Contains(tt.Clipboard(), "- Version:") || !strings.Contains(tt.Clipboard(), "- OS / Arch:") {
		t.Fatalf("expected diagnostics copied to clipboard, got: %q", tt.Clipboard())
	}

	// Preview toggle reveals the diagnostic block.
	if err := tt.Click("预览诊断信息"); err != nil {
		t.Fatalf("click 预览诊断信息 failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("收起预览") {
		t.Fatal("expected preview button toggled to 收起预览")
	}

	// Submit button opens prefilled GitHub Issue URL.
	if err := tt.Click("前往 GitHub 提交"); err != nil {
		t.Fatalf("click 前往 GitHub 提交 failed: %v", err)
	}
	tt.Frame()
	urls := tt.OpenedURLs()
	if len(urls) == 0 || !strings.HasPrefix(urls[len(urls)-1], issuesNewURL+"?") {
		t.Fatalf("expected prefilled GitHub Issue URL opened, got: %v", urls)
	}
	if !strings.Contains(urls[len(urls)-1], "labels=bug") {
		t.Fatalf("expected bug label in opened URL: %s", urls[len(urls)-1])
	}

	// Live English switch translates Feedback Center cleanly.
	a.applyLanguage(i18n.LangEn)
	a.syncAll()
	tt.Frame()
	for _, must := range []string{"Feedback Center", "Bug Report", "Feature Request", "Submit on GitHub", "Copy Diagnostics"} {
		if !tt.HasText(must) {
			t.Fatalf("expected English feedback string %q", must)
		}
	}
}

func TestBoardModeReloadPreservesWidgetSpansAndBounds(t *testing.T) {
	dir := t.TempDir()
	a := New()
	if err := a.State.EnablePersistenceAt(dir); err != nil && !os.IsNotExist(err) {
		t.Fatalf("EnablePersistenceAt failed: %v", err)
	}
	a.State.BoardBounds = &grid.WindowBounds{X: 120, Y: 90, Width: 960, Height: 620, HasPos: true}
	a.State.BoardSlots = []grid.Slot{
		{ID: "board-a", Label: "A", Col: 0, Row: 0, ColSpan: 4, RowSpan: 2, Items: []grid.StackItem{{ID: "board-i1", Kind: grid.StackItemKindClock}}},
		{ID: "board-b", Label: "B", Col: 4, Row: 0, ColSpan: 4, RowSpan: 4, Items: []grid.StackItem{{ID: "board-i2", Kind: grid.StackItemKindMarkdownNote}}},
		{ID: "board-c", Label: "C", Col: 0, Row: 2, ColSpan: 2, RowSpan: 2, Items: []grid.StackItem{{ID: "board-i3", Kind: grid.StackItemKindWeather}}},
	}
	a.State.SaveLayout()
	a.State.SaveBoardLayout()

	// Simulate reopening with a smaller temporary Desktop canvas (e.g. 520x320) ->
	// BoardSlots MUST stay untouched at their exact original Col/Row/ColSpan/RowSpan!
	reloaded := NewState()
	reloaded.SetCanvasSize(520, 320)
	if err := reloaded.EnablePersistenceAt(dir); err != nil {
		t.Fatalf("reload EnablePersistenceAt failed: %v", err)
	}
	if len(reloaded.BoardSlots) != 3 {
		t.Fatalf("expected 3 preserved BoardSlots, got %d", len(reloaded.BoardSlots))
	}
	want := [][4]int{{0, 0, 4, 2}, {4, 0, 4, 4}, {0, 2, 2, 2}}
	for i, w := range want {
		sl := reloaded.BoardSlots[i]
		if sl.Col != w[0] || sl.Row != w[1] || sl.ColSpan != w[2] || sl.RowSpan != w[3] {
			t.Fatalf("slot %s distorted on reload: got (%d,%d %dx%d), want (%d,%d %dx%d)",
				sl.ID, sl.Col, sl.Row, sl.ColSpan, sl.RowSpan, w[0], w[1], w[2], w[3])
		}
	}
}

func TestUpdatesFallbackButtonEnabledWhenUpdaterDisabled(t *testing.T) {
	a := New()
	a.State.SettingsSection = SettingsSectionUpdates
	a.syncAll()

	tt := ui.NewTester(a.SettingsView, 1020, 720)
	tt.Frame()
	if !tt.HasText("检查更新") {
		t.Fatal("expected 检查更新 button visible")
	}
	// When !mygo.Updater.Enabled(), clicking 检查更新 should NOT be blocked as disabled;
	// and when an update is found, hero button switches to 下载新版安装包.
	a.updateAvail = &mygo.Update{Version: "9.9.9", Notes: "新版本测试"}
	a.bumpSettings()
	tt.Frame()
	if !tt.HasText("下载并安装") || !tt.HasText("GitHub Releases") {
		t.Fatalf("expected 下载并安装 and GitHub Releases fallback hint when updater disabled, texts=%v", tt.Texts())
	}
}
