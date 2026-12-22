package app

import (
	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/egoist/mygo"
)

const (
	// Windows moves minimized HWNDs to (-32000, -32000) physical pixels, which
	// scales down to e.g. (-18286, -18286) at 175% DPI or (-21333, -21333) at 150%.
	// Any coordinate beyond this magnitude is a synthetic OS sentinel, never a real window.
	windowSentinelCoord = 10000
	minVisibleOverlap   = 60
)

// isSaneBoardBounds reports whether b represents a real floating window rectangle
// (rejecting OS minimized sentinel coordinates and collapsed taskbar sizes).
func isSaneBoardBounds(b grid.WindowBounds) bool {
	if b.Width < minBoardWidth || b.Height < minBoardHeight {
		return false
	}
	if b.HasPos && (b.X <= -windowSentinelCoord || b.Y <= -windowSentinelCoord ||
		b.X >= windowSentinelCoord*10 || b.Y >= windowSentinelCoord*10) {
		return false
	}
	return true
}

// isRectVisibleOnDisplays reports whether at least minVisibleOverlap DIPs of r
// intersect at least one connected display's work area.
func isRectVisibleOnDisplays(r mygo.Rectangle, displays []mygo.Display) bool {
	if r.Width < minBoardWidth || r.Height < minBoardHeight {
		return false
	}
	if r.X <= -windowSentinelCoord || r.Y <= -windowSentinelCoord ||
		r.X >= windowSentinelCoord*10 || r.Y >= windowSentinelCoord*10 {
		return false
	}
	if len(displays) == 0 {
		return true
	}
	for _, d := range displays {
		wa := d.WorkArea
		if wa.Width <= 0 || wa.Height <= 0 {
			wa = d.Bounds
		}
		if wa.Width <= 0 || wa.Height <= 0 {
			continue
		}
		ix0 := max(r.X, wa.X)
		iy0 := max(r.Y, wa.Y)
		ix1 := min(r.X+r.Width, wa.X+wa.Width)
		iy1 := min(r.Y+r.Height, wa.Y+wa.Height)
		if ix1-ix0 >= minVisibleOverlap && iy1-iy0 >= minVisibleOverlap {
			return true
		}
	}
	return false
}

// resolveBoardInitialBounds validates persisted Board bounds against connected
// displays and falls back cleanly to default centered dimensions if missing,
// poisoned (e.g. minimized -18286), or off-screen after a monitor change.
func resolveBoardInitialBounds(saved *grid.WindowBounds, displays []mygo.Display) (x, y, w, h int, hasPos, recovered bool) {
	w, h = defaultBoardWidth, defaultBoardHeight
	if saved == nil {
		return 0, 0, w, h, false, false
	}
	if !isSaneBoardBounds(*saved) {
		return 0, 0, w, h, false, true
	}
	w = max(minBoardWidth, saved.Width)
	h = max(minBoardHeight, saved.Height)
	if !saved.HasPos {
		return 0, 0, w, h, false, false
	}
	rect := mygo.Rectangle{X: saved.X, Y: saved.Y, Width: w, Height: h}
	if !isRectVisibleOnDisplays(rect, displays) {
		return 0, 0, w, h, false, true
	}
	return saved.X, saved.Y, w, h, true, false
}

func (a *App) ensureBoardWindowOnScreen(w *mygo.Window) {
	if w == nil || w.IsDestroyed() || w.IsMinimized() || w.IsMaximized() || w.IsFullScreen() {
		return
	}
	b := w.Bounds()
	displays := mygo.Screen.Displays()
	if isRectVisibleOnDisplays(b, displays) {
		return
	}
	nw := max(defaultBoardWidth, minBoardWidth)
	nh := max(defaultBoardHeight, minBoardHeight)
	if b.Width >= minBoardWidth && b.Height >= minBoardHeight {
		nw, nh = b.Width, b.Height
	}
	w.SetBounds(mygo.Rectangle{X: 0, Y: 0, Width: nw, Height: nh})
	w.Center()
	a.captureBoardBoundsNow()
	a.State.SaveLayout()
}

func (a *App) cancelBoardBoundsSaveTimer() {
	if a.boardBoundsSaveTimer != nil {
		a.boardBoundsSaveTimer.Stop()
		a.boardBoundsSaveTimer = nil
	}
}
