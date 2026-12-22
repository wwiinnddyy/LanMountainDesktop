package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// Crisp magnetic settle spring for the expanded carousel (zero mushy overshoot).
	carouselCardSpring = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.09},
			Oklab:  true,
		},
		Colors:   true,
		Opacity:  true,
		Pose:     true,
		Shadow:   true,
		Position: true,
		Size:     true,
		Radius:   true,
	}

	// Ultra-tight 1:1 follow while actively dragging/swiping with mouse or finger.
	carouselFollowSpring = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 26 * time.Millisecond, Bounce: 0},
			Oklab:  true,
		},
		Colors:  true,
		Opacity: true,
		Pose:    true,
		Shadow:  true,
	}

	// Tuck-back dismiss spring (slightly faster, zero overshoot for clean docking).
	carouselCloseSpring = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 270 * time.Millisecond, Bounce: 0.04},
			Oklab:  true,
		},
		Colors:   true,
		Opacity:  true,
		Pose:     true,
		Shadow:   true,
		Position: true,
		Size:     true,
		Radius:   true,
	}

	overlayFadeSpring = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.06},
			Oklab:  true,
		},
		Colors:  true,
		Opacity: true,
		Pose:    true,
	}
)

// renderStackOverlay mounts the HyperOS 4-inspired anchor-origin ("一镜到底")
// Stack Expansion overlay scoped strictly to the window (isDesktop) that opened it.
func (a *App) renderStackOverlay(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		return a.stackOverlaySig.Get() != "" && a.State.StackOverlayIsDesktop == isDesktop
	}, func() {
		overlay := ui.Box().
			Style(s.Dynamic(func() s.Attr {
				expanded := a.stackExpandedSig.Get()
				backdrop := s.RGBA(244, 244, 248, 0.0)
				if t.Dark {
					backdrop = s.RGBA(9, 9, 12, 0.0)
				}
				if expanded {
					if t.Dark {
						backdrop = s.RGBA(9, 9, 12, 0.72)
					} else {
						backdrop = s.RGBA(242, 243, 247, 0.70)
					}
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Top(0),
					s.Left(0),
					s.Right(0),
					s.Bottom(0),
					s.ZIndex(500),
					s.Background(backdrop),
					s.Overflow(s.Clip),
					ui.Animate(&overlayFadeSpring),
				)
			}))
		tinadecui.ApplySurfaceMaterial(overlay, t, tinadecui.SurfaceFloating)

		// Keyboard navigation: Escape tucks back to desktop slot, ArrowLeft/Right flips cards.
		overlay.OnKey(func(k ui.KeyEvent) bool {
			slotID := a.State.StackOverlaySlotID
			if slotID == "" {
				return false
			}
			switch k.Key {
			case ui.KeyEscape:
				a.dismissStackOverlay(c)
				return true
			case ui.KeyLeft:
				if a.State.StepStack(slotID, -1, true) {
					a.syncAll()
				}
				return true
			case ui.KeyRight:
				if a.State.StepStack(slotID, 1, true) {
					a.syncAll()
				}
				return true
			}
			return false
		})

		// Mouse wheel anywhere on the overlay cycles smoothly through the fanned stack.
		overlay.OnScroll(func(ev ui.ScrollEvent) bool {
			slotID := a.State.StackOverlaySlotID
			if slotID == "" || !a.allowWheelFlip("overlay-"+slotID) {
				return true
			}
			dx, dy := ev.Distance()
			delta := dy
			if math.Abs(float64(dx)) > math.Abs(float64(dy)) {
				delta = dx
			}
			if math.Abs(float64(delta)) < 2 {
				return true
			}
			step := 1
			if delta < 0 {
				step = -1
			}
			if a.State.StepStack(slotID, step, true) {
				a.syncAll()
			}
			return true
		})

		// Stationary full-window swipe gesture handler: owns OnTouch exclusively
		// (so tilting cards never cause touch feedback loops) and shares an
		// owner-token guarded OnPointer handler with cards so mouse drags work
		// seamlessly on both backdrop and cards without ever double-firing.
		a.attachCarouselSwipe(c, overlay, isDesktop, "", true)

		// Clicking empty backdrop (without dragging) smoothly tucks cards back into their slot.
		overlay.OnClick(func() {
			if a.carouselSuppressClick {
				a.carouselSuppressClick = false
				return
			}
			if a.State.CarouselMoved || a.State.CarouselDragging {
				return
			}
			a.dismissStackOverlay(c)
		})

		overlay.Children(func() {
			// Full-window Hero-Origin card stage: key on slotID + exact ordered item IDs
			// so adding, unstacking, removing, or reordering NEVER leaves a ghost card or stale index.
			ui.DynamicOn(func() string {
				_ = a.slotsRevSig.Get()
				slotID := a.State.StackOverlaySlotID
				if slotID == "" {
					return ""
				}
				sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
				if !ok {
					return slotID
				}
				items := sl.EffectiveItems()
				ids := make([]string, len(items))
				for i, it := range items {
					ids[i] = it.ID
				}
				return slotID + "|" + strings.Join(ids, ",")
			}, func(string) {
				slotID := a.State.StackOverlaySlotID
				sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
				if !ok {
					return
				}
				for _, item := range sl.EffectiveItems() {
					a.renderCarouselCard(c, t, isDesktop, slotID, item)
				}
			})

			// Floating top header capsule (staggers in softly after hero lift).
			ui.Box().
				Style(s.Dynamic(func() s.Attr {
					expanded := a.stackExpandedSig.Get()
					op := float32(0)
					ty := float32(-18)
					if expanded {
						op = 1
						ty = 0
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Top(tinadecui.Space(6)+12),
						s.Left(0),
						s.Right(0),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.ZIndex(70),
						s.Opacity(op),
						s.Y(ty),
						ui.Animate(&overlayFadeSpring),
					)
				})).
				Children(func() {
					a.renderStackOverlayHeader(c, t)
				})

			// Left / right floating navigation chevrons outside the spotlight card.
			// Must NOT set IgnoreInput(true) on the wrapper or clicks fall through to close the overlay!
			ui.Box().
				Style(s.Dynamic(func() s.Attr {
					expanded := a.stackExpandedSig.Get()
					op := float32(0)
					tx := float32(-16)
					if expanded {
						op = 1
						tx = 0
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Top(0),
						s.Bottom(0),
						s.Left(tinadecui.Space(6)),
						s.Width(42),
						s.Justify(s.Center),
						s.Align(s.Center),
						s.ZIndex(80),
						s.Opacity(op),
						s.X(tx),
						ui.Animate(&overlayFadeSpring),
					)
				})).
				Children(func() {
					a.renderCarouselArrow(c, t, tinadecui.IconChevronLeft, "上一层", -1)
				})

			ui.Box().
				Style(s.Dynamic(func() s.Attr {
					expanded := a.stackExpandedSig.Get()
					op := float32(0)
					tx := float32(16)
					if expanded {
						op = 1
						tx = 0
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Top(0),
						s.Bottom(0),
						s.Right(tinadecui.Space(6)),
						s.Width(42),
						s.Justify(s.Center),
						s.Align(s.Center),
						s.ZIndex(80),
						s.Opacity(op),
						s.X(tx),
						ui.Animate(&overlayFadeSpring),
					)
				})).
				Children(func() {
					a.renderCarouselArrow(c, t, tinadecui.IconChevronRight, "下一层", 1)
				})

			// Bottom floating capsule dots + action toolbar.
			ui.Column().
				Style(s.Dynamic(func() s.Attr {
					expanded := a.stackExpandedSig.Get()
					op := float32(0)
					ty := float32(22)
					if expanded {
						op = 1
						ty = 0
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Bottom(tinadecui.Space(6)+12),
						s.Left(0),
						s.Right(0),
						s.Align(s.Center),
						s.Gap(tinadecui.Space(4)),
						s.ZIndex(70),
						s.Opacity(op),
						s.Y(ty),
						ui.Animate(&overlayFadeSpring),
					)
				})).
				Children(func() {
					a.renderStackOverlayDots(c, t)
					ui.Show(func() bool {
						_ = a.slotsRevSig.Get()
						return a.State.EditMode
					}, func() {
						a.renderStackOverlayActions(c, t)
					})
				})
		})
	})
}

func (a *App) renderStackOverlayHeader(c *ui.Context, t tinadecui.Tokens) {
	pill := ui.Row().
		Style(s.Of(
			s.Padding(tinadecui.Space(2), tinadecui.Space(3)+2),
			s.Gap(tinadecui.Space(3)),
			s.Align(s.Center),
			s.Radius(tinadecui.RadiusPill),
			s.Background(t.Panel.Alpha(0.92)),
			s.BorderWidth(1),
			s.BorderColor(t.BorderCard),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.12)}),
		))
	pill.OnClick(func() {}) // keep backdrop click from swallowing header interactions
	pill.Children(func() {
		ui.Icon(tinadecui.IconLayers).Style(s.Of(
			s.Size(16),
			s.TextColor(t.TextPrimary),
		))
		ui.Text(func() string {
			_ = a.slotsRevSig.Get()
			if sl, ok := a.State.SlotByIDIn(a.State.StackOverlayIsDesktop, a.State.StackOverlaySlotID); ok {
				if activeLbl := sl.ActiveItem().Label; activeLbl != "" {
					return activeLbl
				}
				return sl.Label
			}
			return "叠放组件"
		}).Style(s.Of(
			s.FontSize(t.Type.Section),
			s.FontWeight(s.Semibold),
			s.TextColor(t.TextPrimary),
		))
		ui.Box().
			Style(s.Of(
				s.Padding(2, 8),
				s.Radius(tinadecui.RadiusPill),
				s.Background(t.Raised),
			)).
			Children(func() {
				ui.Text(func() string {
					_ = a.slotsRevSig.Get()
					if sl, ok := a.State.SlotByIDIn(a.State.StackOverlayIsDesktop, a.State.StackOverlaySlotID); ok {
						return fmt.Sprintf("%d / %d 层", sl.ClampedActiveIndex()+1, sl.StackCount())
					}
					return ""
				}).Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.FontWeight(s.Medium),
					s.TextColor(t.TextSecondary),
				))
			})
		tinadecui.IconButton(c, tinadecui.IconClose, "关闭叠放视图", func() {
			a.dismissStackOverlay(c)
		})
	})
}

func (a *App) renderCarouselArrow(c *ui.Context, t tinadecui.Tokens, icon *ui.SVG, tip string, delta int) {
	btn := ui.Box().
		Style(s.Of(
			s.Size(42),
			s.Radius(tinadecui.RadiusPill),
			s.Background(t.Panel.Alpha(0.92)),
			s.BorderWidth(1),
			s.BorderColor(t.BorderCard),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.14)}),
			s.Hover(s.Background(t.Hover), s.Scale(1.07)),
			s.Pressed(s.Scale(0.93)),
			ui.Animate(&slotMicroTransition),
		)).
		Role(ui.RoleButton).
		Label(tip).
		Tooltip(tip).
		OnClick(func() {
			if a.State.StepStack(a.State.StackOverlaySlotID, delta, true) {
				a.syncAll()
			}
		})
	btn.Children(func() {
		ui.Icon(icon).Style(s.Of(s.Size(18), s.TextColor(t.TextPrimary)))
	})
}

func (a *App) attachCarouselSwipe(c *ui.Context, el ui.Element, isDesktop bool, tearItemID string, handleTouch bool) {
	var ownsPointer bool
	resetGesture := func() {
		ownsPointer = false
		a.carouselTracker.Clear()
		a.carouselTrackerY.Clear()
		a.State.CarouselDragging = false
		a.State.CarouselDragAxis = 0
		a.State.CarouselMoved = false
		a.State.CarouselDragDX = 0
		a.State.CarouselDragVel = 0
		a.State.CarouselTearItemID = ""
		a.State.CarouselTearDX = 0
		a.State.CarouselTearDY = 0
		a.State.CarouselTearReady = false
	}

	activeTearTarget := func(posX, posY float32) string {
		sl, ok := a.State.SlotByIDIn(isDesktop, a.State.StackOverlaySlotID)
		if !ok || !sl.IsStack() {
			return ""
		}
		if tearItemID != "" {
			return tearItemID
		}
		sz := c.Size().Get()
		winW, winH := sz.Width, sz.Height
		if winW <= 0 {
			winW = defaultCanvasW
		}
		if winH <= 0 {
			winH = defaultCanvasH + a.State.StatusBarHeight()
		}
		cw, ch := expandedCardSize(a.State.StackOverlayOrigin, winW, winH)
		left := (winW - cw) / 2
		top := (winH-ch)/2 - 4
		if posX >= left && posX <= left+cw && posY >= top && posY <= top+ch {
			return sl.ActiveItem().ID
		}
		return ""
	}

	computeCardRect := func(dx, dy float32) grid.Rect {
		sz := c.Size().Get()
		winW, winH := sz.Width, sz.Height
		if winW <= 0 {
			winW = defaultCanvasW
		}
		if winH <= 0 {
			winH = defaultCanvasH + a.State.StatusBarHeight()
		}
		orig := a.State.StackOverlayOrigin
		cw, ch := expandedCardSize(orig, winW, winH)
		return grid.Rect{
			X: (winW-cw)/2 + dx,
			Y: (winH-ch)/2 - 4 + dy,
			W: cw,
			H: ch,
		}
	}

	computeSpreadX := func() float32 {
		sz := c.Size().Get()
		winW, winH := sz.Width, sz.Height
		if winW <= 0 {
			winW = defaultCanvasW
		}
		if winH <= 0 {
			winH = defaultCanvasH + a.State.StatusBarHeight()
		}
		cw, _ := expandedCardSize(a.State.StackOverlayOrigin, winW, winH)
		return clampf32(min(winW*0.34, cw*1.02), 210, 480)
	}

	finishGesture := func(canceled bool) {
		moved := a.State.CarouselMoved
		axis := a.State.CarouselDragAxis
		tearID := a.State.CarouselTearItemID
		tdx, tdy := a.State.CarouselTearDX, a.State.CarouselTearDY
		tearReady := a.State.CarouselTearReady
		rawDX := a.State.CarouselDragDX
		vy := a.carouselTrackerY.Velocity()
		spreadX := computeSpreadX()
		distThresh := clampf32(spreadX*0.28, 68, 120)
		// Predictable 1-card-per-flick; only advance multiple cards when the user
		// literally drags across 1.45+ card widths under their finger.
		decision := a.carouselTracker.Resolve(distThresh, 380, 2400, 1)
		if float32(math.Abs(float64(rawDX))) >= spreadX*1.45 {
			steps := -int(math.Round(float64(rawDX / spreadX)))
			if steps != 0 {
				decision.Steps = steps
			}
		}
		slotID := a.State.StackOverlaySlotID
		resetGesture()

		if !moved || canceled {
			a.carouselSuppressClick = false
			a.bumpCarousel()
			return
		}
		a.carouselSuppressClick = true
		if axis == 2 && tearID != "" {
			// Vertical drag-out flick OR distance threshold detaches the card cleanly with flight animation!
			flickOut := math.Abs(float64(vy)) >= 480 && math.Abs(float64(tdy)) >= 48
			if tearReady || flickOut {
				fromRect := computeCardRect(tdx, tdy)
				a.launchFlyingUnstack(c, isDesktop, slotID, tearID, fromRect)
				return
			}
			a.bumpCarousel()
			return
		}
		a.commitCarouselDecision(decision)
	}

	var touchTearCandidate string
	updateMove := func(dx, dy float32, candidateTear string) {
		// Always feed pure relative displacement (dx, dy) into trackers so moving
		// or tilting cards never cause coordinate feedback jumps.
		a.carouselTracker.Add(dx)
		a.carouselTrackerY.Add(dy)
		absDX := float32(math.Abs(float64(dx)))
		absDY := float32(math.Abs(float64(dy)))
		if absDX > 5 || absDY > 5 {
			a.State.CarouselMoved = true
		}
		// Decide drag axis once movement clears deadzone.
		if a.State.CarouselDragAxis == 0 && (absDX > 7 || absDY > 7) {
			if candidateTear != "" && absDY > absDX*1.12 {
				a.State.CarouselDragAxis = 2
				a.State.CarouselTearItemID = candidateTear
			} else {
				a.State.CarouselDragAxis = 1
			}
		}
		if a.State.CarouselDragAxis == 2 && a.State.CarouselTearItemID != "" {
			a.State.CarouselTearDX = dx * 0.65
			a.State.CarouselTearDY = dy
			a.State.CarouselTearReady = absDY >= 96
			a.bumpCarousel()
			return
		}
		a.State.CarouselDragDX = dx
		a.State.CarouselDragVel = a.carouselTracker.Velocity()
		a.bumpCarousel()
	}

	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Pointer == ui.PointerTouch || a.State.CarouselTouchID != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 || a.State.CarouselDragging {
				return
			}
			ownsPointer = true
			a.carouselSuppressClick = false
			a.carouselTracker.Reset(0)
			a.carouselTrackerY.Reset(0)
			a.State.CarouselDragging = true
			a.State.CarouselDragAxis = 0
			a.State.CarouselMoved = false
			a.State.CarouselStartX = ev.Window.X
			a.State.CarouselStartY = ev.Window.Y
			a.State.CarouselDragDX = 0
			a.State.CarouselDragVel = 0
			a.State.CarouselTearItemID = ""
			a.State.CarouselTearDX = 0
			a.State.CarouselTearDY = 0
			a.State.CarouselTearReady = false
		case ui.PointerMove:
			if !ownsPointer || !a.State.CarouselDragging || a.State.CarouselTouchID != 0 {
				return
			}
			dx := ev.Window.X - a.State.CarouselStartX
			dy := ev.Window.Y - a.State.CarouselStartY
			updateMove(dx, dy, activeTearTarget(a.State.CarouselStartX, a.State.CarouselStartY))
		case ui.PointerRelease, ui.PointerCancel:
			if !ownsPointer || !a.State.CarouselDragging || a.State.CarouselTouchID != 0 {
				return
			}
			dx := ev.Window.X - a.State.CarouselStartX
			dy := ev.Window.Y - a.State.CarouselStartY
			a.carouselTracker.Add(dx)
			a.carouselTrackerY.Add(dy)
			finishGesture(ev.Kind == ui.PointerCancel)
		}
	})

	if !handleTouch {
		return
	}
	el.OnTouch(func(ev ui.Touch) {
		switch ev.Phase {
		case ui.TouchBegan:
			if a.State.CarouselTouchID != 0 {
				return
			}
			a.carouselSuppressClick = false
			touchTearCandidate = activeTearTarget(ev.X, ev.Y)
			a.carouselTracker.Reset(0)
			a.carouselTrackerY.Reset(0)
			a.State.CarouselTouchID = ev.ID
			a.State.CarouselDragging = true
			a.State.CarouselDragAxis = 0
			a.State.CarouselMoved = false
			a.State.CarouselDragDX = 0
			a.State.CarouselDragVel = 0
			a.State.CarouselTearItemID = ""
			a.State.CarouselTearDX = 0
			a.State.CarouselTearDY = 0
			a.State.CarouselTearReady = false
		case ui.TouchMoved:
			if a.State.CarouselTouchID != ev.ID {
				return
			}
			updateMove(ev.X-ev.StartX, ev.Y-ev.StartY, touchTearCandidate)
		case ui.TouchEnded:
			if a.State.CarouselTouchID != ev.ID {
				return
			}
			a.carouselTracker.Add(ev.X - ev.StartX)
			a.carouselTrackerY.Add(ev.Y - ev.StartY)
			a.State.CarouselTouchID = 0
			touchTearCandidate = ""
			finishGesture(false)
		case ui.TouchCanceled:
			if a.State.CarouselTouchID == ev.ID {
				a.State.CarouselTouchID = 0
				touchTearCandidate = ""
				finishGesture(true)
			}
		}
	})
}

func (a *App) commitCarouselDecision(d SwipeDecision) {
	a.State.CarouselImpulse = d.Impulse
	if d.Steps != 0 {
		// Non-wrapping pager semantics inside the expanded card fan feel physical and predictable.
		a.State.StepStack(a.State.StackOverlaySlotID, d.Steps, false)
	}
	a.syncAll()
}

// carouselDisplayDX gives exact 1:1 finger tracking between valid cards,
// applying gentle elastic rubber-band resistance ONLY past the first or last card.
func carouselDisplayDX(rawDX, spreadX float32, active, total int) float32 {
	if total <= 1 {
		return rubberBand(rawDX, spreadX*0.38)
	}
	minDX := -float32(total-1-active) * spreadX
	maxDX := float32(active) * spreadX
	if rawDX < minDX {
		return minDX + rubberBand(rawDX-minDX, spreadX*0.42)
	}
	if rawDX > maxDX {
		return maxDX + rubberBand(rawDX-maxDX, spreadX*0.42)
	}
	return rawDX
}

// expandedCardSize scales orig uniformly so the expanded card keeps the EXACT
// same aspect ratio as the desktop slot (never warping 2×1 or 1×2 into a square).
func expandedCardSize(orig grid.Rect, winW, winH float32) (cardW, cardH float32) {
	ow, oh := orig.W, orig.H
	if ow <= 0 || oh <= 0 {
		s := clampf32(min(winW*0.28, winH*0.43), 220, 340)
		return s, s
	}
	maxW := clampf32(winW*0.42, 220, 540)
	maxH := clampf32(winH*0.46, 180, 360)
	zoom := clampf32(min(maxW/ow, maxH/oh), 0.72, 1.24)
	return ow * zoom, oh * zoom
}

func findStackItemIndex(sl grid.Slot, itemID string) (idx, total int, ok bool) {
	items := sl.EffectiveItems()
	for i, it := range items {
		if it.ID == itemID {
			return i, len(items), true
		}
	}
	return -1, len(items), false
}

func (a *App) renderCarouselCard(c *ui.Context, t tinadecui.Tokens, isDesktop bool, slotID string, item grid.StackItem) {
	baseRadius := a.State.SlotRadius()
	itemID := item.ID
	isReal := item.IsRealWidget()
	cardPad := float32(tinadecui.Space(4))
	if isReal {
		if item.IsAnyMarkdownNote() {
			cardPad = 0
		} else {
			cardPad = float32(tinadecui.Space(3))
		}
	}

	card := ui.Box().
		Key("carousel-" + itemID).
		Style(s.Dynamic(func() s.Attr {
			_ = a.slotsRevSig.Get()
			_ = a.carouselSig.Get()
			expanded := a.stackExpandedSig.Get()
			closing := a.State.StackOverlayClosing

			sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
			if !ok {
				return s.Of(s.Position(s.Absolute), s.Opacity(0))
			}
			idx, _, found := findStackItemIndex(sl, itemID)
			if !found {
				return s.Of(s.Position(s.Absolute), s.Opacity(0))
			}

			active := sl.ClampedActiveIndex()
			diff := idx - active
			sz := c.Size().Get()
			winW, winH := sz.Width, sz.Height
			if winW <= 0 {
				winW = defaultCanvasW
			}
			if winH <= 0 {
				winH = defaultCanvasH + a.State.StatusBarHeight()
			}

			// Always derive source slot geometry from this window's live canvas size so
			// coexisting Board Mode & Desktop Mode never cross-contaminate hero origins.
			cwCanvas, chCanvas := a.canvasSizeFor(c, isDesktop)
			lay := a.State.Grid.ComputeLayout(cwCanvas, chCanvas)
			r := lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
			orig := grid.Rect{X: r.X, Y: a.State.StatusBarHeight() + r.Y, W: r.W, H: r.H}
			if orig.W <= 0 || orig.H <= 0 {
				orig = a.State.StackOverlayOrigin
			}

			anim := &carouselCardSpring
			if closing {
				anim = &carouselCloseSpring
			} else if a.State.CarouselDragging {
				anim = &carouselFollowSpring
			}

			// Collapsed / docking state: every card rests precisely inside the desktop slot
			// (angled if StackTiltEnabled, neatly flat otherwise).
			tiltOn := a.State.StackTiltEnabled
			if !expanded {
				absDiff := diff
				if absDiff < 0 {
					absDiff = -absDiff
				}
				tilt := float32(0)
				shiftX := float32(0)
				liftY := float32(0)
				scale := float32(1)
				op := float32(1)
				z := 30 - absDiff*5
				if absDiff > 0 {
					depth := absDiff
					if depth > 2 {
						depth = 2
						op = 0
					} else {
						op = float32(0.92 - float64(depth-1)*0.22)
					}
					if tiltOn {
						tilt = cardDeskTilt(item.ID, depth)
						shiftX = cardDeskShiftX(item.ID, depth)
						liftY = -float32(7 + (depth-1)*5)
						scale = float32(0.985 - float64(depth-1)*0.025)
					} else {
						liftY = -float32(6 + (depth-1)*5)
						scale = float32(0.96 - float64(depth-1)*0.035)
					}
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(orig.X),
					s.Top(orig.Y),
					s.Width(max(float32(60), orig.W)),
					s.Height(max(float32(60), orig.H)),
					s.Perspective(1050),
					s.X(shiftX),
					s.Y(liftY),
					s.Scale(scale),
					s.Rotate(tilt),
					s.RotateY(0),
					s.Opacity(op),
					s.ZIndex(z),
					s.Radius(baseRadius),
					s.Background(t.Panel),
					s.BorderWidth(1),
					s.BorderColor(t.BorderCard),
					a.restingShadow(t),
					s.Padding(cardPad),
					s.Overflow(s.Clip),
					s.Justify(s.SpaceBetween),
					ui.Animate(anim),
				)
			}

			// Expanded state: curved 2.5D physical card fan (or flat carousel when tilt off)
			// preserving the exact aspect ratio of the desktop slot.
			cardW, cardH := expandedCardSize(orig, winW, winH)
			spreadX := clampf32(min(winW*0.34, cardW*1.02), 210, 480)
			centerLeft := (winW - cardW) / 2
			centerTop := (winH - cardH) / 2 - 4

			dragDX := carouselDisplayDX(a.State.CarouselDragDX, spreadX, active, sl.StackCount())
			dragFrac := dragDX / spreadX
			p := float32(diff) + dragFrac
			absP := float32(math.Abs(float64(p)))

			// Parabolic droop + 2.5D fan rotation + subtle velocity lean (when enabled).
			// When disabled, switches cleanly to an upright flat horizontal carousel.
			tx := p * spreadX
			var ty, rotZ, rotY float32
			if tiltOn {
				velLean := clampf32(a.State.CarouselDragVel*0.0014, -3.5, 3.5)
				ty = absP * absP * 14
				rotZ = clampf32(p*7.4+velLean*clampf32(1.0-absP*0.35, 0.25, 1), -24, 24)
				rotY = clampf32(-p*15.5, -30, 30)
			}
			scale := clampf32(1.0-absP*0.135, 0.68, 1.0)
			opacity := float32(1.0)
			if absP > 0.75 {
				opacity = clampf32(1.0-(absP-0.75)*0.48, 0.0, 1.0)
			}
			if absP > 2.35 {
				opacity = 0
			}

			// Live 2D tear-to-unstack displacement with outward glow bloom (no inward shrink!).
			isTearing := a.State.CarouselDragAxis == 2 && a.State.CarouselTearItemID == itemID
			if isTearing {
				tx += a.State.CarouselTearDX
				ty += a.State.CarouselTearDY
				if a.State.CarouselTearReady {
					scale = 1.04
				} else {
					scale = 1.02
				}
				if tiltOn {
					rotZ = clampf32(a.State.CarouselTearDX*0.04, -8, 8)
				}
				opacity = 1.0
			}

			z := 30 - int(math.Round(float64(absP*10)))
			if isTearing {
				z = 90
			}
			border := t.BorderCard
			borderW := float32(1)
			shadow := a.restingShadow(t)
			bg := t.Panel.Alpha(0.95)
			if isTearing && a.State.CarouselTearReady {
				border = t.Accent
				borderW = 2.5
				shadow = a.mergeGlowShadow(t)
				bg = t.Panel
			} else if absP < 0.35 {
				border = t.Accent
				borderW = 2
				shadow = a.selectedShadow(t)
				bg = t.Panel
			} else if absP < 1.2 {
				shadow = a.restingShadow(t)
			}

			return s.Of(
				s.Position(s.Absolute),
				s.Left(centerLeft),
				s.Top(centerTop),
				s.Width(cardW),
				s.Height(cardH),
				s.Perspective(1050),
				s.X(tx),
				s.Y(ty),
				s.Scale(scale),
				s.Rotate(rotZ),
				s.RotateY(rotY),
				s.Opacity(opacity),
				s.ZIndex(z),
				s.Radius(baseRadius+4),
				s.Background(bg),
				s.BorderWidth(borderW),
				s.BorderColor(border),
				shadow,
				s.Padding(cardPad),
				s.Overflow(s.Clip),
				s.Justify(s.SpaceBetween),
				s.Cursor(s.CursorPointer),
				ui.Animate(anim),
			)
		}))

	// Attach mouse/pen swipe & tear-to-unstack with owner-token guard so dragging
	// directly on cards works smoothly without double-firing with the overlay parent.
	// Touch events stay solely on the stationary un-posed overlay (handleTouch=false).
	a.attachCarouselSwipe(c, card, isDesktop, itemID, false)
	card.OnClick(func() {
		if a.carouselSuppressClick {
			a.carouselSuppressClick = false
			return
		}
		if a.State.CarouselMoved || a.State.StackOverlayClosing {
			return
		}
		sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
		if !ok {
			return
		}
		idx, _, found := findStackItemIndex(sl, itemID)
		if !found || sl.ClampedActiveIndex() == idx {
			return
		}
		if a.State.SetStackIndex(slotID, idx) {
			a.syncAll()
		}
	})

	card.Children(func() {
		// Real product widgets fill the expanded card cleanly with live data, exact pixel
		// sizing, and zero developer ID/dimension overlays squeezing the content.
		if isReal {
			ui.DynamicOn(func() string {
				_ = a.slotsRevSig.Get()
				cfgRev := a.slotConfigSig(slotID).Get()
				weathRev := 0
				if a.weatherRevSig != nil {
					weathRev = a.weatherRevSig.Get()
				}
				sz := c.Size().Get()
				sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
				if !ok {
					return "missing"
				}
				idx, _, found := findStackItemIndex(sl, itemID)
				if !found {
					return "gone"
				}
				curItem := sl.EffectiveItems()[idx]
				tick := a.widgetRefreshBucket(curItem)
				return fmt.Sprintf("%s|%d|%d|%.0f|%.0f|%d|%d|%s|%s|%d",
					curItem.ID, sl.ColSpan, sl.RowSpan, sz.Width, sz.Height, cfgRev, weathRev,
					curItem.ConfigString("city", ""), curItem.ConfigString("content", ""), tick)
			}, func(key string) {
				if key == "missing" || key == "gone" {
					return
				}
				sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
				if !ok {
					return
				}
				idx, _, found := findStackItemIndex(sl, itemID)
				if !found {
					return
				}
				curItem := sl.EffectiveItems()[idx]
				sz := c.Size().Peek()
				winW, winH := sz.Width, sz.Height
				if winW <= 0 {
					winW = defaultCanvasW
				}
				if winH <= 0 {
					winH = defaultCanvasH + a.State.StatusBarHeight()
				}
				cwCanvas, chCanvas := a.canvasSizeFor(c, isDesktop)
				lay := a.State.Grid.ComputeLayout(cwCanvas, chCanvas)
				r := lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
				orig := grid.Rect{X: r.X, Y: a.State.StatusBarHeight() + r.Y, W: r.W, H: r.H}
				cw, ch := expandedCardSize(orig, winW, winH)
				pad := float32(tinadecui.Space(3))
				if curItem.IsAnyMarkdownNote() {
					pad = 0
				} else if cw > 0 && ch > 0 {
					pad = clampf32(min(cw, ch)*0.075, 4, float32(tinadecui.Space(3)))
				}
				innerW := max(float32(16), cw-pad*2)
				innerH := max(float32(16), ch-pad*2)
				ui.Box().
					Style(s.Of(
						s.Width(s.Fill),
						s.Height(s.Fill),
						s.Align(s.Center),
						s.Justify(s.Center),
					)).
					Children(func() {
						a.renderWidgetFace(c, t, curItem, sl.ColSpan, sl.RowSpan, innerW, innerH)
					})
			})
			// Keep the tear-to-unstack pill floating cleanly below the card when pulling out.
			ui.Show(func() bool {
				_ = a.carouselSig.Get()
				return a.State.CarouselDragAxis == 2 && a.State.CarouselTearItemID == itemID && a.State.CarouselTearReady
			}, func() {
				ui.Row().
					IgnoreInput(true).
					Style(s.Of(
						s.Position(s.Absolute),
						s.Left(0),
						s.Right(0),
						s.Bottom(-42),
						s.Justify(s.Center),
						s.ZIndex(95),
						s.Enter(s.Of(s.Opacity(0), s.Y(-6), s.Scale(0.92))),
						s.Exit(s.Of(s.Opacity(0))),
						ui.Animate(&slotMicroTransition),
					)).
					Children(func() {
						ui.Row().
							Style(s.Of(
								s.Padding(5, 14),
								s.Gap(6),
								s.Radius(tinadecui.RadiusPill),
								s.Background(t.Accent),
								s.Align(s.Center),
								s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.24)}),
							)).
							Children(func() {
								ui.Icon(tinadecui.IconExternalLink).Style(s.Of(s.Size(12), s.TextColor(t.AccentText)))
								ui.Text("松开拆出到桌面").Style(s.Of(
									s.FontSize(t.Type.Meta),
									s.FontWeight(s.Semibold),
									s.TextColor(t.AccentText),
								))
							})
					})
			})
			return
		}

		// Placeholder / demo card top bar
		ui.Row().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			)).
			Children(func() {
				ui.Row().
					Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)))).
					Children(func() {
						ui.Box().Style(s.Dynamic(func() s.Attr {
							_ = a.slotsRevSig.Get()
							sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
							col := t.TextMuted.Alpha(0.55)
							if ok {
								if idx, _, found := findStackItemIndex(sl, itemID); found && sl.ClampedActiveIndex() == idx {
									col = t.Accent
								}
							}
							return s.Of(s.Size(8), s.Radius(4), s.Background(col), ui.Animate(&slotMicroTransition))
						}))
						ui.Text(item.Label).Style(s.Of(
							s.FontSize(t.Type.Section),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextPrimary),
						))
					})
				ui.Box().
					Style(s.Of(
						s.Padding(2, 8),
						s.Radius(tinadecui.RadiusPill),
						s.Background(t.Raised),
					)).
					Children(func() {
						ui.Text(func() string {
							_ = a.slotsRevSig.Get()
							if sl, ok := a.State.SlotByIDIn(isDesktop, slotID); ok {
								if idx, total, found := findStackItemIndex(sl, itemID); found {
									return fmt.Sprintf("第 %d / %d 层", idx+1, total)
								}
							}
							return ""
						}).Style(s.Of(
							s.FontSize(t.Type.Meta),
							s.FontWeight(s.Medium),
							s.TextColor(t.TextSecondary),
						))
					})
			})

		// Center interactive stage (live & clickable even while floating in expanded view!).
		ui.Column().
			Style(s.Of(
				s.Grow(1),
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(tinadecui.Space(2)+2),
			)).
			Children(func() {
				iconSVG := tinadecui.IconLayers
				if item.IsEmpty() {
					iconSVG = tinadecui.IconPlus
				}
				ui.Box().
					IgnoreInput(true).
					Style(s.Of(
						s.Size(48),
						s.Radius(tinadecui.RadiusIsland+2),
						s.Background(t.Raised),
						s.Align(s.Center),
						s.Justify(s.Center),
					)).
					Children(func() {
						ui.Icon(iconSVG).Style(s.Of(
							s.Size(22),
							s.TextColor(t.TextPrimary),
						))
					})

				if item.IsEmpty() {
					tinadecui.ButtonWith(c, "在此空位放入组件", tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonSecondary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconPlus,
						OnClick: func() {
							a.State.FillEmptyStackItem(slotID, itemID)
							a.syncAll()
						},
					})
				} else {
					ui.DynamicOn(func() int {
						_ = a.slotsRevSig.Get()
						return a.State.InteractiveCount[itemID]
					}, func(count int) {
						lbl := "悬空交互 · 点按触发"
						if count > 0 {
							lbl = fmt.Sprintf("已交互 %d 次", count)
						}
						tinadecui.ButtonWith(c, lbl, tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonSecondary,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconSparkles,
							OnClick: func() {
								a.State.TriggerCardInteraction(itemID)
								a.syncAll()
							},
						})
					})
				}
			})

		// Floating "松开拆出到桌面" pill shown while tearing this card out of the stack.
		ui.Show(func() bool {
			_ = a.carouselSig.Get()
			return a.State.CarouselDragAxis == 2 && a.State.CarouselTearItemID == itemID && a.State.CarouselTearReady
		}, func() {
			ui.Row().
				IgnoreInput(true).
				Style(s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Right(0),
					s.Bottom(-42),
					s.Justify(s.Center),
					s.ZIndex(95),
					s.Enter(s.Of(s.Opacity(0), s.Y(-6), s.Scale(0.92))),
					s.Exit(s.Of(s.Opacity(0))),
					ui.Animate(&slotMicroTransition),
				)).
				Children(func() {
					ui.Row().
						Style(s.Of(
							s.Padding(5, 14),
							s.Gap(6),
							s.Radius(tinadecui.RadiusPill),
							s.Background(t.Accent),
							s.Align(s.Center),
							s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.24)}),
						)).
						Children(func() {
							ui.Icon(tinadecui.IconExternalLink).Style(s.Of(s.Size(12), s.TextColor(t.AccentText)))
							ui.Text("松开拆出到桌面").Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.FontWeight(s.Semibold),
								s.TextColor(t.AccentText),
							))
						})
				})
		})

		// Bottom metadata stays visible on the card consistently across modes.
		ui.Row().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			)).
			Children(func() {
				ui.Text(item.ID).Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.TextColor(t.TextMuted),
				))
				ui.Text(func() string {
					_ = a.slotsRevSig.Get()
					if sl, ok := a.State.SlotByID(slotID); ok {
						return fmt.Sprintf("%d×%d", sl.ColSpan, sl.RowSpan)
					}
					return ""
				}).Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.TextColor(t.TextMuted),
				))
			})
	})
}

func (a *App) renderStackOverlayDots(c *ui.Context, t tinadecui.Tokens) {
	ui.DynamicOn(func() string {
		_ = a.slotsRevSig.Get()
		sl, ok := a.State.SlotByID(a.State.StackOverlaySlotID)
		if !ok {
			return "0"
		}
		return fmt.Sprintf("%s|%d|%d", sl.ID, sl.StackCount(), sl.ClampedActiveIndex())
	}, func(string) {
		sl, ok := a.State.SlotByID(a.State.StackOverlaySlotID)
		if !ok {
			return
		}
		count := sl.StackCount()
		active := sl.ClampedActiveIndex()
		ui.Row().
			Style(s.Of(s.Gap(6), s.Align(s.Center))).
			Children(func() {
				for i := 0; i < count; i++ {
					idx := i
					w := float32(7)
					col := t.TextMuted.Alpha(0.38)
					if idx == active {
						w = 24
						col = t.Accent
					}
					ui.Box().
						Style(s.Of(
							s.Width(w),
							s.Height(7),
							s.Radius(4),
							s.Background(col),
							s.Cursor(s.CursorPointer),
							ui.Animate(&slotMicroTransition),
						)).
						OnClick(func() {
							if a.State.SetStackIndex(sl.ID, idx) {
								a.syncAll()
							}
						})
				}
			})
	})
}

func (a *App) renderStackOverlayActions(c *ui.Context, t tinadecui.Tokens) {
	bar := ui.Row().
		Style(s.Of(
			s.Padding(tinadecui.Space(1)+2, tinadecui.Space(2)),
			s.Gap(tinadecui.Space(2)),
			s.Align(s.Center),
			s.Radius(tinadecui.RadiusIsland),
			s.Background(t.Panel.Alpha(0.92)),
			s.BorderWidth(1),
			s.BorderColor(t.BorderCard),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 26, Color: s.RGBA(0, 0, 0, 0.14)}),
		))
	bar.OnClick(func() {})
	bar.Children(func() {
		ui.DynamicOn(a.slotsRevSig.Get, func(int) {
			if _, ok := a.State.SlotByID(a.State.StackOverlaySlotID); !ok {
				return
			}
			tinadecui.ButtonWith(c, "添加叠层", tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonPrimary,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconPlus,
				OnClick: func() {
					slotID := a.State.StackOverlaySlotID
					if slotID == "" {
						return
					}
					a.carouselTracker.Clear()
					a.carouselSuppressClick = false
					a.State.AddItemToStack(slotID)
					a.syncAll()
				},
			})
			tinadecui.ButtonWith(c, "移出当前层", tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonGhost,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconTrash,
				OnClick: func() {
					slotID := a.State.StackOverlaySlotID
					cur, ok := a.State.SlotByID(slotID)
					if !ok {
						return
					}
					a.carouselTracker.Clear()
					a.carouselSuppressClick = false
					a.State.RemoveStackItem(slotID, cur.ClampedActiveIndex())
					if next, ok := a.State.SlotByID(slotID); ok && !next.IsStack() {
						a.syncAll()
						a.dismissStackOverlay(c)
						return
					}
					a.syncAll()
				},
			})
		})
	})
}

// renderFlyingCards animates detached cards flying straight from the expanded
// stack overlay onto their newly assigned slot (scoped to owning mode).
func (a *App) renderFlyingCards(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)
	ui.DynamicOn(func() string {
		_ = a.flyingCardsSig.Get()
		if len(a.State.FlyingCards) == 0 {
			return ""
		}
		parts := make([]string, 0, len(a.State.FlyingCards))
		for _, fc := range a.State.FlyingCards {
			if fc.IsDesktop == isDesktop {
				parts = append(parts, fc.ID)
			}
		}
		return strings.Join(parts, ",")
	}, func(key string) {
		if key == "" {
			return
		}
		for _, fc := range a.State.FlyingCards {
			if fc.IsDesktop != isDesktop {
				continue
			}
			flyID := fc.ID
			flyCopy := fc
			ui.Box().
				Key(flyID).
				IgnoreInput(true).
				Style(s.Dynamic(func() s.Attr {
					_ = a.flyingCardsSig.Get()
					var cur FlyingCardState
					found := false
					for _, item := range a.State.FlyingCards {
						if item.ID == flyID {
							cur = item
							found = true
							break
						}
					}
					if !found {
						return s.Of(s.Position(s.Absolute), s.Opacity(0))
					}
					rect := cur.From
					op := float32(1)
					if cur.Landed {
						rect = cur.To
						op = 0.0
					}
					pad := float32(tinadecui.Space(3))
					if cur.Item.IsAnyMarkdownNote() {
						pad = 0
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Left(rect.X),
						s.Top(rect.Y),
						s.Width(max(float32(40), rect.W)),
						s.Height(max(float32(40), rect.H)),
						s.Radius(cur.Radius),
						s.Background(t.Panel),
						s.BorderWidth(2),
						s.BorderColor(t.Accent),
						a.liftedShadow(t, false),
						s.Padding(pad),
						s.Overflow(s.Clip),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Opacity(op),
						s.ZIndex(620),
						ui.Animate(&carouselCardSpring),
					)
				})).
				Children(func() {
					if flyCopy.Item.IsRealWidget() {
						pad := float32(tinadecui.Space(3))
						if flyCopy.Item.IsAnyMarkdownNote() {
							pad = 0
						}
						innerW := max(float32(20), flyCopy.To.W-pad*2)
						innerH := max(float32(20), flyCopy.To.H-pad*2)
						a.renderWidgetFace(c, t, flyCopy.Item, flyCopy.ColSpan, flyCopy.RowSpan, innerW, innerH)
						return
					}
					ui.Text(flyCopy.Label).Style(s.Of(
						s.FontSize(t.Type.Section),
						s.FontWeight(s.Semibold),
						s.TextColor(t.TextPrimary),
					))
				})
		}
	})
}
