package app

import (
	"fmt"
	"math"
	"time"

	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	desktopEdgeTurnDelay = 380 * time.Millisecond
)

func desktopEdgeZoneWidth(canvasW float32) float32 {
	if canvasW <= 0 {
		return 88
	}
	return clampf32(canvasW*0.085, 72, 118)
}

var (
	pageSpringTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.11},
			Oklab:  true,
		},
		Pose:    true,
		Opacity: true,
		Size:    true,
		Colors:  true,
	}

	pageFollowTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 42 * time.Millisecond, Bounce: 0},
			Oklab:  true,
		},
		Pose: true,
	}
)

func (a *App) bumpPages() {
	if a.pageSig != nil {
		a.pageSig.Set(a.State.ActivePage())
	}
	if a.pageCountSig != nil {
		a.pageCountSig.Set(max(1, a.State.DesktopPageCount))
	}
	if a.pageSwipeSig != nil {
		a.pageSwipeSig.Set(a.pageSwipeSig.Peek() + 1)
	}
	if a.pageEdgeSig != nil {
		a.pageEdgeSig.Set(a.pageEdgeSig.Peek() + 1)
	}
}

func (a *App) bumpPageSwipe() {
	if a.pageSwipeSig != nil {
		a.pageSwipeSig.Set(a.pageSwipeSig.Peek() + 1)
	}
}

func (a *App) bumpPageEdge() {
	if a.pageEdgeSig != nil {
		a.pageEdgeSig.Set(a.pageEdgeSig.Peek() + 1)
	}
}

// AddDesktopPageAndSync appends a new blank page to Desktop Mode and slides to it.
func (a *App) AddDesktopPageAndSync() int {
	idx := a.State.AddDesktopPage()
	a.bumpPages()
	a.syncAll()
	return idx
}

// SetDesktopPageAndSync switches the active Desktop Mode page with spring animation.
func (a *App) SetDesktopPageAndSync(page int) bool {
	if !a.State.SetDesktopPage(page) {
		return false
	}
	a.State.DesktopPageDragDX = 0
	a.State.DesktopPageDragging = false
	a.bumpPages()
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	return true
}

// StepDesktopPage advances the active Desktop Mode page by delta (-1 prev, +1 next).
func (a *App) StepDesktopPage(delta int) bool {
	if delta == 0 {
		return false
	}
	return a.SetDesktopPageAndSync(a.State.ActivePage() + delta)
}

func (a *App) clearDesktopEdgeTurn() {
	if a.edgePageTurnTimer != nil {
		a.edgePageTurnTimer.Stop()
		a.edgePageTurnTimer = nil
	}
	changed := a.State.DesktopEdgeTurnDir != 0 || a.State.DesktopEdgeCreate || a.State.DesktopPagePeekDX != 0
	if changed {
		a.State.DesktopEdgeTurnDir = 0
		a.State.DesktopEdgeCreate = false
		a.State.DesktopPagePeekDX = 0
		a.bumpPageEdge()
	}
}

// updateDesktopEdgeTurn gives real phone-OS cross-page drag physics:
//   - Stage 1 (immediate): leaning a dragged widget near the left/right edge
//     gently glides the entire page inward (DesktopPagePeekDX) so you immediately
//     see the neighboring page's widgets (or a soft preview of the new blank page).
//   - Stage 2 (380ms hold): smoothly glides a full page over while keeping the
//     lifted widget glued right under your finger so you can drop or keep sliding.
func (a *App) updateDesktopEdgeTurn(winX, canvasW float32) {
	if !a.State.EditMode || !a.State.Drag.Active() || !a.State.Drag.Moved ||
		a.State.Drag.Kind != DragMove || a.State.Drag.OverDeleteZone || canvasW <= 0 {
		a.clearDesktopEdgeTurn()
		return
	}

	zone := desktopEdgeZoneWidth(canvasW)
	dir := 0
	create := false
	active := a.State.ActivePage()
	count := max(1, a.State.DesktopPageCount)

	if winX <= zone && active > 0 {
		dir = -1
	} else if winX >= canvasW-zone {
		dir = 1
		create = active >= count-1
	}

	if dir == 0 {
		a.clearDesktopEdgeTurn()
		return
	}

	// Calculate immediate continuous peek proportional to how far you push into the edge zone.
	var depth float32
	if dir < 0 {
		depth = clampf32((zone-winX)/zone, 0.25, 1)
	} else {
		depth = clampf32((winX-(canvasW-zone))/zone, 0.25, 1)
	}
	peekAmt := min(float32(150), canvasW*0.125) * (0.45 + 0.55*depth)
	nextPeek := -float32(dir) * peekAmt

	sameState := dir == a.State.DesktopEdgeTurnDir && create == a.State.DesktopEdgeCreate
	a.State.DesktopPagePeekDX = nextPeek
	if sameState && a.edgePageTurnTimer != nil {
		a.bumpPageEdge()
		return
	}

	if a.edgePageTurnTimer != nil {
		a.edgePageTurnTimer.Stop()
		a.edgePageTurnTimer = nil
	}
	a.State.DesktopEdgeTurnDir = dir
	a.State.DesktopEdgeCreate = create
	a.bumpPageEdge()

	a.edgePageTurnTimer = time.AfterFunc(desktopEdgeTurnDelay, func() {
		mygo.RunOnMain(func() {
			a.edgePageTurnTimer = nil
			if !a.State.EditMode || !a.State.Drag.Active() || a.State.Drag.Kind != DragMove || a.State.DesktopEdgeTurnDir != dir {
				a.clearDesktopEdgeTurn()
				return
			}
			target := a.State.ActivePage() + dir
			a.State.DesktopPagePeekDX = 0
			if a.State.MoveDragToPage(target) {
				a.bumpPages()
				a.bumpDrag()
				a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
			}
			a.State.DesktopEdgeTurnDir = 0
			a.State.DesktopEdgeCreate = false
			a.bumpPageEdge()
		})
	})
}

// desktopPageOffsetX computes the horizontal screen offset of a slot or grid sheet
// on page p relative to the active Desktop Mode page (with live swipe & edge peek).
func (a *App) desktopPageOffsetX(page int, canvasW float32) float32 {
	active := a.State.ActivePage()
	return float32(page-active)*canvasW + a.State.DesktopPageDragDX + a.State.DesktopPagePeekDX
}

// applyDesktopSwipeRubberBand softens dragging past the first or last page.
func (a *App) applyDesktopSwipeRubberBand(dx float32) float32 {
	active := a.State.ActivePage()
	count := max(1, a.State.DesktopPageCount)
	if (active == 0 && dx > 0) || (active >= count-1 && dx < 0) {
		return dx * 0.26
	}
	return dx
}

// renderDesktopPageDots renders the sleek floating phone-style page indicator pill
// centered right above the bottom Dock bar in Desktop Mode.
func (a *App) renderDesktopPageDots(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		_ = a.pageCountSig.Get()
		_ = a.slotsRevSig.Get()
		if a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
			return false
		}
		if a.State.StackOverlaySlotID != "" {
			return false
		}
		return a.State.DesktopPageCount > 1 || a.State.EditMode
	}, func() {
		pillBG := t.Panel.Alpha(0.86)
		if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
			pillBG = t.Panel.Alpha(0.68)
		}

		ui.Row().
			Style(s.Dynamic(func() s.Attr {
				_ = a.dockSig.Get()
				return s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Right(0),
					s.Bottom(a.State.DockReserveHeight()+8),
					s.Justify(s.Center),
					s.Align(s.Center),
					s.ZIndex(9),
					s.Enter(s.Of(s.Opacity(0), s.Scale(0.92), s.Y(6))),
					s.Exit(s.Of(s.Opacity(0), s.Scale(0.92), s.Y(6))),
					ui.Animate(&slotMicroTransition),
				)
			})).
			Children(func() {
				pill := ui.Row().
					Style(s.Of(
						s.Height(26),
						s.Padding(0, 10),
						s.Gap(6),
						s.Align(s.Center),
						s.Radius(999),
						s.Background(pillBG),
						s.BorderWidth(1),
						s.BorderColor(t.BorderCard),
						s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.22)}),
					))
				tinadecui.ApplySurfaceMaterial(pill, t, tinadecui.SurfaceHeader)

				pill.Children(func() {
					ui.DynamicOn(func() string {
						active := a.pageSig.Get()
						count := a.pageCountSig.Get()
						_ = a.slotsRevSig.Get()
						_ = a.pageEdgeSig.Get()
						curEmpty := len(a.State.PageSlots(active)) == 0
						return fmt.Sprintf("%d|%d|%v|%v|%v", active, count, a.State.EditMode, curEmpty, a.State.DesktopEdgeCreate)
					}, func(string) {
						active := a.State.ActivePage()
						count := max(1, a.State.DesktopPageCount)
						for i := 0; i < count; i++ {
							idx := i
							isAct := idx == active
							dotW := float32(6)
							dotBG := t.TextMuted.Alpha(0.45)
							if isAct {
								dotW = 20
								dotBG = t.Accent
							}
							ui.Box().
								Role(ui.RoleButton).
								Label(fmt.Sprintf("第 %d 页", idx+1)).
								Tooltip(fmt.Sprintf("切换到第 %d 页", idx+1)).
								Style(s.Of(
									s.Width(dotW),
									s.Height(6),
									s.Radius(999),
									s.Background(dotBG),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Of(s.Background(t.TextPrimary.Alpha(0.85)))),
									ui.Animate(&slotMicroTransition),
								)).
								OnClick(func() {
									a.SetDesktopPageAndSync(idx)
								})
						}
						// Preview dot pulsing when peeking right past the last page to create a new one.
						if a.State.DesktopEdgeTurnDir == 1 && a.State.DesktopEdgeCreate {
							ui.Box().
								IgnoreInput(true).
								Style(s.Of(
									s.Width(10),
									s.Height(6),
									s.Radius(999),
									s.Background(t.Accent.Alpha(0.35)),
									s.BorderWidth(1),
									s.BorderColor(t.Accent),
									s.Enter(s.Of(s.Opacity(0), s.Scale(0.4))),
									s.Exit(s.Of(s.Opacity(0), s.Scale(0.4))),
									ui.Animate(&slotMicroTransition),
								))
						}

						if a.State.EditMode {
							ui.Box().Style(s.Of(s.Width(1), s.Height(11), s.Margin(0, 2), s.Background(t.BorderDefault.Alpha(0.55))))

							// Add new blank desktop page (+).
							addBtn := ui.Row().
								Role(ui.RoleButton).
								Label("新建页面").
								Tooltip("新建空白桌面页").
								Style(s.Of(
									s.Height(18),
									s.Padding(0, 6),
									s.Gap(3),
									s.Align(s.Center),
									s.Radius(999),
									s.Background(t.Accent.Alpha(0.14)),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Of(s.Background(t.Accent.Alpha(0.24)), s.Scale(1.04))),
									ui.Animate(&slotMicroTransition),
								)).
								OnClick(func() {
									a.AddDesktopPageAndSync()
								})
							addBtn.Children(func() {
								ui.Icon(tinadecui.IconPlus).Style(s.Of(s.Size(11), s.TextColor(t.Accent)))
								ui.Text("新页").Style(s.Of(
									s.FontSize(10.5),
									s.FontWeight(s.Semibold),
									s.TextColor(t.Accent),
									s.SingleLine(true),
								))
							})

							// Allow removing the current page when it's empty and 2+ pages exist.
							if count > 1 && len(a.State.PageSlots(active)) == 0 {
								delBtn := ui.Box().
									Role(ui.RoleButton).
									Label("删除空白页").
									Tooltip("删除当前空白页面").
									Style(s.Of(
										s.Size(18),
										s.Radius(999),
										s.Align(s.Center),
										s.Justify(s.Center),
										s.Background(t.Danger.Alpha(0.14)),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Of(s.Background(t.Danger.Alpha(0.26)), s.Scale(1.06))),
										ui.Animate(&slotMicroTransition),
									)).
									OnClick(func() {
										if a.State.RemoveEmptyDesktopPage(active) {
											a.bumpPages()
											a.syncAll()
										}
									})
								delBtn.Children(func() {
									ui.Icon(tinadecui.IconTrash).Style(s.Of(s.Size(10.5), s.TextColor(t.Danger)))
								})
							}
						}
					})
				})
			})
	})
}

// renderDesktopPageSheets draws the sliding GPU-composited grid sheets for each
// Desktop Mode page (plus a translucent ghost new-page sheet when peeking right
// past the last page during a widget drag). Every sheet moves with the exact same
// spring curve and X offset as the widget cards sitting on it.
func (a *App) renderDesktopPageSheets(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	ui.DynamicOn(func() string {
		_ = a.pageCountSig.Get()
		_ = a.pageEdgeSig.Get()
		_ = a.slotsRevSig.Get()
		return fmt.Sprintf("%d|%v|%v", max(1, a.State.DesktopPageCount), a.State.Grid.ShowGrid, a.State.DesktopEdgeCreate && a.State.DesktopEdgeTurnDir == 1)
	}, func(string) {
		count := max(1, a.State.DesktopPageCount)
		showGhost := a.State.DesktopEdgeTurnDir == 1 && a.State.DesktopEdgeCreate
		total := count
		if showGhost {
			total = count + 1
		}

		for i := 0; i < total; i++ {
			pageIdx := i
			isGhost := pageIdx >= count

			sheet := ui.Box().
				Key(fmt.Sprintf("desktop-sheet-%d-%v", pageIdx, isGhost)).
				IgnoreInput(true).
				Style(s.Dynamic(func() s.Attr {
					_ = a.pageSig.Get()
					_ = a.pageSwipeSig.Get()
					_ = a.pageEdgeSig.Get()
					_, cw, _ := a.layoutFromContext(c)
					off := a.desktopPageOffsetX(pageIdx, cw)
					anim := &pageSpringTransition
					if a.State.DesktopPageDragging {
						anim = &pageFollowTransition
					}
					op := float32(1)
					if math.Abs(float64(off)) >= float64(cw)*1.05 {
						op = 0
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Left(0),
						s.Top(0),
						s.Width(s.Fill),
						s.Height(s.Fill),
						s.X(off),
						s.Opacity(op),
						s.ZIndex(0),
						s.Enter(s.Of(s.Opacity(0))),
						s.Exit(s.Of(s.Opacity(0))),
						ui.Animate(anim),
					)
				}))

			sheet.Draw(func(p *ui.Painter, r ui.Rect) {
				if !a.State.Grid.ShowGrid && !isGhost {
					return
				}
				lay := a.State.Grid.ComputeLayout(r.W, r.H)
				radius := a.State.SlotRadius()
				if isGhost {
					// Translucent welcoming sheet for the upcoming new blank page.
					frameRect := ui.Rect{
						X: r.X + lay.OriginX - 8,
						Y: r.Y + lay.OriginY - 8,
						W: lay.GridW + 16,
						H: lay.GridH + 16,
					}
					p.Fill(frameRect, t.Accent.Alpha(0.055), radius+8)
					p.StrokeDashed(frameRect, t.Accent.Alpha(0.45), radius+8, 1.5)
				}
				cellFill := t.TextPrimary.Alpha(0.018)
				cellStroke := t.BorderDefault.Alpha(0.48)
				if isGhost {
					cellFill = t.Accent.Alpha(0.04)
					cellStroke = t.Accent.Alpha(0.30)
				} else if t.Dark {
					cellFill = t.TextPrimary.Alpha(0.025)
					cellStroke = t.TextPrimary.Alpha(0.14)
				}
				for row := 0; row < lay.Rows; row++ {
					for col := 0; col < lay.Cols; col++ {
						cr := lay.SlotRect(col, row, 1, 1)
						if cr.W <= 1 || cr.H <= 1 {
							continue
						}
						rect := ui.Rect{X: r.X + cr.X, Y: r.Y + cr.Y, W: cr.W, H: cr.H}
						p.Fill(rect, cellFill, radius)
						p.StrokeDashed(rect, cellStroke, radius, 1)
					}
				}
			})

			if isGhost {
				sheet.Children(func() {
					ui.Column().
						IgnoreInput(true).
						Style(s.Of(
							s.Position(s.Absolute),
							s.Left(0),
							s.Top(0),
							s.Width(s.Fill),
							s.Height(s.Fill),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(6),
						)).
						Children(func() {
							ui.Box().
								Style(s.Of(
									s.Size(44),
									s.Radius(22),
									s.Background(t.Accent.Alpha(0.18)),
									s.BorderWidth(1),
									s.BorderColor(t.Accent.Alpha(0.55)),
									s.Align(s.Center),
									s.Justify(s.Center),
								)).
								Children(func() {
									ui.Icon(tinadecui.IconPlus).Style(s.Of(s.Size(22), s.TextColor(t.Accent)))
								})
							ui.Text(fmt.Sprintf("第 %d 页 · 松手或稍候放入", count+1)).Style(s.Of(
								s.FontSize(t.Type.Compact),
								s.FontWeight(s.Semibold),
								s.TextColor(t.Accent),
								s.SingleLine(true),
							))
						})
				})
			}
		}
	})
}

func (a *App) beginDesktopPageSwipe(posX float32) {
	a.State.DesktopPageDragging = true
	a.State.DesktopPageDragDX = 0
	a.desktopPageTracker.Reset(posX)
}

func (a *App) moveDesktopPageSwipe(posX float32, dx float32) {
	a.State.DesktopPageDragging = true
	a.desktopPageTracker.Add(posX)
	a.State.DesktopPageDragDX = a.applyDesktopSwipeRubberBand(dx)
	a.bumpPageSwipe()
}

func (a *App) finishDesktopPageSwipe() {
	if !a.State.DesktopPageDragging {
		a.desktopPageTracker.Clear()
		return
	}
	cw := a.desktopCanvasW
	if cw <= 0 {
		cw = a.canvasW
	}
	thresh := clampf32(cw*0.12, 80, 180)
	// SwipeTracker.Resolve returns +1 for negative drag (swipe LEFT -> next page)
	// and -1 for positive drag (swipe RIGHT -> previous page).
	decision := a.desktopPageTracker.Resolve(thresh, 240, 1600, 1)
	a.desktopPageTracker.Clear()
	a.State.DesktopPageDragDX = 0
	a.State.DesktopPageDragging = false
	if decision.Steps != 0 {
		step := 1
		if decision.Steps < 0 {
			step = -1
		}
		if a.State.SetDesktopPage(a.State.ActivePage() + step) {
			a.bumpPages()
			a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
			return
		}
	}
	a.bumpPageSwipe()
}

func (a *App) cancelDesktopPageSwipe() {
	a.desktopPageTracker.Clear()
	if a.State.DesktopPageDragging || a.State.DesktopPageDragDX != 0 {
		a.State.DesktopPageDragDX = 0
		a.State.DesktopPageDragging = false
		a.bumpPageSwipe()
	}
}

// attachDesktopPageSwipe enables silky 1:1 horizontal page swiping on empty
// Desktop Mode canvas space (both mouse/pen/Windows touch and direct OnTouch)
// in both Browse Mode and Edit Mode, plus mouse-wheel flipping.
func (a *App) attachDesktopPageSwipe(el ui.Element) {
	var down bool
	var startX, startY float32
	var horizLock bool
	var touchID uint64

	el.OnPointer(func(ev ui.PointerEvent) {
		if touchID != 0 {
			return
		}
		if a.State.Drag.Active() || a.State.StackOverlaySlotID != "" || a.editingNoteItemID != "" {
			if down {
				down = false
				horizLock = false
				a.cancelDesktopPageSwipe()
			}
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			down = true
			horizLock = false
			startX, startY = ev.Window.X, ev.Window.Y
			a.desktopPageTracker.Reset(ev.Window.X)
		case ui.PointerMove:
			if !down {
				return
			}
			dx := ev.Window.X - startX
			dy := ev.Window.Y - startY
			if !horizLock {
				if math.Abs(float64(dx)) > 6 && math.Abs(float64(dx)) >= math.Abs(float64(dy)) {
					horizLock = true
					a.State.DesktopPageDragging = true
				} else if math.Abs(float64(dy)) > 14 {
					down = false
					return
				} else {
					return
				}
			}
			a.moveDesktopPageSwipe(ev.Window.X, dx)
		case ui.PointerRelease:
			if down {
				down = false
				if horizLock {
					horizLock = false
					a.finishDesktopPageSwipe()
				} else {
					a.desktopPageTracker.Clear()
				}
			}
		case ui.PointerCancel:
			down = false
			horizLock = false
			a.cancelDesktopPageSwipe()
		}
	})

	el.OnTouch(func(ev ui.Touch) {
		if down || a.State.Drag.Active() || a.State.StackOverlaySlotID != "" || a.editingNoteItemID != "" {
			return
		}
		switch ev.Phase {
		case ui.TouchBegan:
			if touchID != 0 {
				return
			}
			touchID = ev.ID
			horizLock = false
			a.desktopPageTracker.Reset(0)
		case ui.TouchMoved:
			if touchID != ev.ID {
				return
			}
			dx := ev.X - ev.StartX
			dy := ev.Y - ev.StartY
			if !horizLock {
				if math.Abs(float64(dx)) > 6 && math.Abs(float64(dx)) >= math.Abs(float64(dy)) {
					horizLock = true
					a.State.DesktopPageDragging = true
				} else if math.Abs(float64(dy)) > 14 {
					touchID = 0
					return
				} else {
					return
				}
			}
			a.moveDesktopPageSwipe(dx, dx)
		case ui.TouchEnded:
			if touchID != ev.ID {
				return
			}
			touchID = 0
			if horizLock {
				horizLock = false
				a.finishDesktopPageSwipe()
			} else {
				a.desktopPageTracker.Clear()
			}
		case ui.TouchCanceled:
			if touchID == ev.ID {
				touchID = 0
				horizLock = false
				a.cancelDesktopPageSwipe()
			}
		}
	})

	// Smooth mouse-wheel page turning on empty desktop space.
	el.OnScroll(func(ev ui.ScrollEvent) bool {
		if a.State.DesktopPageCount <= 1 || a.State.Drag.Active() || a.State.StackOverlaySlotID != "" {
			return false
		}
		dx, dy := ev.Distance()
		delta := dx
		if math.Abs(float64(dy)) > math.Abs(float64(dx)) {
			delta = dy
		}
		if math.Abs(float64(delta)) < 2 {
			return false
		}
		if !a.allowWheelFlip("desktop-page") {
			return true
		}
		step := 1
		if delta < 0 {
			step = -1
		}
		return a.StepDesktopPage(step)
	})
}
