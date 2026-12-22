package app

import (
	"fmt"
	"math"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	minBoardWidth      = 360
	minBoardHeight     = 280
	defaultBoardWidth  = 1320
	defaultBoardHeight = 840
)

// BoardSizePreset describes a quick target size for the frameless Board Mode window.
type BoardSizePreset struct {
	ID     string
	Label  string
	Width  int
	Height int
	Icon   *ui.SVG
}

var (
	iconGripDots = tinadecui.ParseIcon(
		`<circle cx="9" cy="6" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="6" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="9" cy="12" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="12" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="9" cy="18" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="18" r="1.4" fill="currentColor" stroke="none"/>`,
	)
	iconFrameResize = tinadecui.ParseIcon(
		`<polyline points="15 3 21 3 21 9"/>` +
			`<polyline points="9 21 3 21 3 15"/>` +
			`<line x1="21" y1="3" x2="14" y2="10"/>` +
			`<line x1="3" y1="21" x2="10" y2="14"/>`,
	)
	iconBoardPortrait = tinadecui.ParseIcon(`<rect x="6" y="3" width="12" height="18" rx="2"/>`)
	iconBoardSquare   = tinadecui.ParseIcon(`<rect x="4" y="4" width="16" height="16" rx="2"/>`)
	iconBoardStandard = tinadecui.ParseIcon(`<rect x="3" y="5" width="18" height="14" rx="2"/>`)
	iconBoardWide     = tinadecui.ParseIcon(`<rect x="2" y="7" width="20" height="10" rx="2"/>`)

	boardCornerGripCache = map[int]*ui.SVG{}
)

func boardSizePresets() []BoardSizePreset {
	return []BoardSizePreset{
		{ID: "portrait", Label: "竖板", Width: 420, Height: 700, Icon: iconBoardPortrait},
		{ID: "square", Label: "方板", Width: 640, Height: 600, Icon: iconBoardSquare},
		{ID: "standard", Label: "标准", Width: 1180, Height: 740, Icon: iconBoardStandard},
		{ID: "wide", Label: "横幅", Width: 1360, Height: 440, Icon: iconBoardWide},
	}
}

func boardCornerGripSVG(edge int) *ui.SVG {
	if svg, ok := boardCornerGripCache[edge]; ok {
		return svg
	}
	var path string
	switch edge {
	case boardResizeTopLeft:
		path = `M4 18 L4 9 A5 5 0 0 1 9 4 L18 4`
	case boardResizeTopRight:
		path = `M14 4 L23 4 A5 5 0 0 1 28 9 L28 18`
	case boardResizeBottomLeft:
		path = `M4 14 L4 23 A5 5 0 0 0 9 28 L18 28`
	default: // boardResizeBottomRight
		path = `M28 14 L28 23 A5 5 0 0 1 23 28 L14 28`
	}
	svg := ui.MustParseSVG([]byte(fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" fill="none"><path d="%s" stroke="currentColor" stroke-width="3.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`,
		path,
	)))
	boardCornerGripCache[edge] = svg
	return svg
}

// ToggleBoardAdjustMode toggles the visual Board frame move/resize mode.
func (a *App) ToggleBoardAdjustMode() {
	a.SetBoardAdjustMode(!a.State.BoardAdjustMode)
}

// SetBoardAdjustMode enables or disables the Board frame adjust overlay.
// Board window moving and resizing are strictly gated behind Edit Mode.
func (a *App) SetBoardAdjustMode(on bool) {
	if on && !a.State.EditMode {
		return
	}
	if a.State.BoardAdjustMode == on {
		return
	}
	a.State.BoardAdjustMode = on
	if on {
		a.hideSelectedPopover()
		if a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
			a.State.WidgetDrawerOpen = false
			a.State.WidgetDrawerClosing = false
			if a.widgetDrawerExpandedSig != nil {
				a.widgetDrawerExpandedSig.Set(false)
			}
			if a.widgetDrawerSig != nil {
				a.widgetDrawerSig.Set(a.widgetDrawerSig.Peek() + 1)
			}
		}
		if a.State.StackOverlaySlotID != "" {
			a.State.StackOverlaySlotID = ""
			a.State.StackOverlayClosing = false
			a.stackOverlaySig.Set("")
			a.stackExpandedSig.Set(false)
		}
	}
	if a.boardAdjustSig != nil {
		a.boardAdjustSig.Set(on)
	}
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
}

func (a *App) cancelBoardResizeAnim() {
	if a.boardPresetStop != nil {
		close(a.boardPresetStop)
		a.boardPresetStop = nil
	}
}

func (a *App) markBoardResizing() {
	if a.boardResizingSig != nil && !a.boardResizingSig.Peek() {
		a.boardResizingSig.Set(true)
	}
	if a.boardResizeTimer != nil {
		a.boardResizeTimer.Stop()
	}
	a.boardResizeTimer = time.AfterFunc(140*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if a.boardResizingSig != nil && a.boardResizingSig.Peek() {
				a.boardResizingSig.Set(false)
			}
		})
	})
}

func (a *App) captureBoardBoundsNow() {
	if !a.BoardOpen() {
		return
	}
	// Never overwrite saved floating bounds with OS minimized/maximized/fullscreen
	// or hidden window geometry (Windows reports -32000/-18286 when minimized!).
	if a.win.IsMinimized() || a.win.IsMaximized() || a.win.IsFullScreen() || !a.win.IsVisible() {
		return
	}
	b := a.win.Bounds()
	cand := grid.WindowBounds{
		X:      b.X,
		Y:      b.Y,
		Width:  b.Width,
		Height: b.Height,
		HasPos: true,
	}
	if !isSaneBoardBounds(cand) {
		return
	}
	if !isRectVisibleOnDisplays(b, mygo.Screen.Displays()) {
		return
	}
	a.State.BoardBounds = &cand
}

func (a *App) scheduleSaveBoardBounds() {
	if !a.BoardOpen() || a.win.IsMinimized() || a.win.IsMaximized() || a.win.IsFullScreen() || !a.win.IsVisible() {
		a.cancelBoardBoundsSaveTimer()
		return
	}
	a.captureBoardBoundsNow()
	a.cancelBoardBoundsSaveTimer()
	a.boardBoundsSaveTimer = time.AfterFunc(320*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if !a.BoardOpen() || a.win.IsMinimized() || a.win.IsMaximized() || a.win.IsFullScreen() || !a.win.IsVisible() {
				return
			}
			a.captureBoardBoundsNow()
			a.State.SaveLayout()
		})
	})
}

// EnterBoardAdjustFromSettings enters Edit Mode (if needed), unlocks Board resizing,
// opens the Board Mode window if closed, and shows the perimeter adjust handles.
func (a *App) EnterBoardAdjustFromSettings() {
	if !a.State.EditMode {
		a.State.ToggleEditMode()
	}
	if !a.BoardOpen() {
		a.OpenBoardMode()
	}
	a.SetBoardAdjustMode(true)
	a.applyBoardInteractivity()
	a.syncAll()
	if a.BoardOpen() {
		a.win.Focus()
	}
}

// AnimateBoardBoundsTo smoothly morphs the Board Mode window toward targetW×targetH
// while keeping its center anchored and letting the inner grid reflow in sync.
// Only runs while Edit Mode is active so Browse Mode locks board geometry.
func (a *App) AnimateBoardBoundsTo(targetW, targetH int) {
	if !a.State.EditMode {
		return
	}
	if targetW < minBoardWidth {
		targetW = minBoardWidth
	}
	if targetH < minBoardHeight {
		targetH = minBoardHeight
	}
	if !a.BoardOpen() {
		a.State.BoardBounds = &grid.WindowBounds{Width: targetW, Height: targetH}
		a.State.SaveLayout()
		return
	}
	a.cancelBoardResizeAnim()

	start := a.win.Bounds()
	cx := float64(start.X) + float64(start.Width)/2.0
	cy := float64(start.Y) + float64(start.Height)/2.0
	endX := cx - float64(targetW)/2.0
	endY := cy - float64(targetH)/2.0
	if endY < 16 {
		endY = 16
	}
	if endX < 8 {
		endX = 8
	}

	if a.boardResizingSig != nil {
		a.boardResizingSig.Set(true)
	}

	stop := make(chan struct{})
	a.boardPresetStop = stop

	const totalDur = 300 * time.Millisecond
	t0 := time.Now()
	go func() {
		ticker := time.NewTicker(16 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				p := float64(now.Sub(t0)) / float64(totalDur)
				if p >= 1 {
					p = 1
				}
				// Smooth quintic ease-out matching the spring settle feel.
				inv := 1 - p
				e := 1 - inv*inv*inv*inv*inv
				cw := int(math.Round(float64(start.Width) + (float64(targetW)-float64(start.Width))*e))
				ch := int(math.Round(float64(start.Height) + (float64(targetH)-float64(start.Height))*e))
				nx := int(math.Round(float64(start.X) + (endX-float64(start.X))*e))
				ny := int(math.Round(float64(start.Y) + (endY-float64(start.Y))*e))
				done := p >= 1
				mygo.RunOnMain(func() {
					select {
					case <-stop:
						return
					default:
					}
					if !a.BoardOpen() {
						return
					}
					a.win.SetBounds(mygo.Rectangle{X: nx, Y: ny, Width: cw, Height: ch})
					if done {
						a.boardPresetStop = nil
						a.markBoardResizing()
						a.scheduleSaveBoardBounds()
						a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
					}
				})
				if done {
					return
				}
			}
		}
	}()
}

// attachBoardWindowResize cancels any running preset animation and initiates native
// OS resizing from the given edge or corner handle (with smooth touch support).
func (a *App) attachBoardWindowResize(el ui.Element, edge int) {
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && a.State.EditMode && a.BoardOpen() {
			a.cancelBoardResizeAnim()
			a.markBoardResizing()
			startNativeWindowResize(a.win.NativeHandle(), edge)
		}
	})
}

// attachBoardWindowDrag starts native OS window dragging from the board overlay or HUD.
func (a *App) attachBoardWindowDrag(el ui.Element) {
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && a.State.EditMode && a.BoardOpen() {
			a.cancelBoardResizeAnim()
			if a.boardMovingSig != nil {
				a.boardMovingSig.Set(true)
			}
			if startNativeWindowDrag(a.win.NativeHandle()) {
				if a.boardMovingSig != nil {
					a.boardMovingSig.Set(false)
				}
				a.scheduleSaveBoardBounds()
			}
		} else if (ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel) && a.boardMovingSig != nil && a.boardMovingSig.Peek() {
			a.boardMovingSig.Set(false)
		}
	})
}

// renderBoardResizeCornerHint shows a subtle, discoverable resize corner affordance
// in the bottom-right corner of the Board window while Widget Edit Mode is active.
func (a *App) renderBoardResizeCornerHint(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)
	ui.Show(func() bool {
		_ = a.slotsRevSig.Get()
		adj := a.boardAdjustSig != nil && a.boardAdjustSig.Get()
		return a.State.EditMode && !adj && !a.State.WidgetDrawerOpen
	}, func() {
		grip := ui.Box().
			Tooltip("拖动调整看板窗口大小").
			Style(s.Of(
				s.Position(s.Absolute),
				s.Right(2),
				s.Bottom(2),
				s.Size(32),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorResizeNWSE),
				s.Opacity(0.55),
				s.ZIndex(35),
				s.Hover(s.Of(s.Opacity(1), s.Scale(1.12))),
				s.Enter(s.Of(s.Opacity(0), s.Scale(0.8))),
				s.Exit(s.Of(s.Opacity(0), s.Scale(0.8))),
				ui.Animate(&slotMicroTransition),
			))
		a.attachBoardWindowResize(grip, boardResizeBottomRight)
		grip.Children(func() {
			ui.Icon(boardCornerGripSVG(boardResizeBottomRight)).
				IgnoreInput(true).
				Style(s.Of(s.Size(26), s.TextColor(t.TextSecondary)))
		})
	})
}

// renderBoardAdjustOverlay renders the interactive frameless Board Mode perimeter
// frame, 4 rounded L-shaped corner grips, 4 edge pill handles, and floating HUD
// card with live dimensions and smooth animated size presets.
func (a *App) renderBoardAdjustOverlay(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		_ = a.slotsRevSig.Get()
		return a.State.EditMode && a.boardAdjustSig != nil && a.boardAdjustSig.Get()
	}, func() {
		scrimBG := s.RGBA(255, 255, 255, 0.08)
		if t.Dark {
			scrimBG = s.RGBA(0, 0, 0, 0.24)
		}
		hudBG := t.Panel.Alpha(0.92)
		if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
			hudBG = t.Panel.Alpha(0.80)
		}

		overlay := ui.Box().
			Style(s.Of(
				s.Position(s.Absolute),
				s.Left(0),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Background(scrimBG),
				s.BorderWidth(2),
				s.BorderColor(t.Accent.Alpha(0.72)),
				s.Radius(12),
				s.ZIndex(180),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorMove),
				s.Enter(s.Of(s.Opacity(0), s.Scale(0.985))),
				s.Exit(s.Of(s.Opacity(0), s.Scale(0.985))),
				ui.Animate(&slotSettleTransition),
			))
		a.attachBoardWindowDrag(overlay)

		overlay.Children(func() {
			// Edge pill handles (top / bottom / left / right) with generous touch targets.
			edgeHandle := func(edge int, cur s.CursorShape, posAttrs []s.Attr, pillW, pillH float32, tip string) {
				attrs := append([]s.Attr{
					s.Position(s.Absolute),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(cur),
					s.ZIndex(185),
					s.Hover(s.Of(s.Scale(1.12))),
					ui.Animate(&slotMicroTransition),
				}, posAttrs...)
				h := ui.Box().Tooltip(tip).Style(s.Of(attrs...))
				a.attachBoardWindowResize(h, edge)
				h.Children(func() {
					ui.Box().
						IgnoreInput(true).
						Style(s.Of(
							s.Width(pillW),
							s.Height(pillH),
							s.Radius(999),
							s.Background(t.Accent.Alpha(0.90)),
							s.BorderWidth(1),
							s.BorderColor(s.RGBA(255, 255, 255, 0.55)),
							s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: t.Accent.Alpha(0.35)}),
						))
				})
			}

			edgeHandle(boardResizeTop, s.CursorResizeNS,
				[]s.Attr{s.Top(0), s.Left(0), s.Right(0), s.Height(24)}, 64, 5, "拖动调整上边缘")
			edgeHandle(boardResizeBottom, s.CursorResizeNS,
				[]s.Attr{s.Bottom(0), s.Left(0), s.Right(0), s.Height(24)}, 64, 5, "拖动调整下边缘")
			edgeHandle(boardResizeLeft, s.CursorResizeEW,
				[]s.Attr{s.Left(0), s.Top(0), s.Bottom(0), s.Width(24)}, 5, 64, "拖动调整左边缘")
			edgeHandle(boardResizeRight, s.CursorResizeEW,
				[]s.Attr{s.Right(0), s.Top(0), s.Bottom(0), s.Width(24)}, 5, 64, "拖动调整右边缘")

			// 4 bold rounded 90° L-shaped corner grips.
			cornerHandle := func(edge int, cur s.CursorShape, posAttrs []s.Attr, tip string) {
				attrs := append([]s.Attr{
					s.Position(s.Absolute),
					s.Size(38),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(cur),
					s.ZIndex(190),
					s.Hover(s.Of(s.Scale(1.14))),
					ui.Animate(&slotMicroTransition),
				}, posAttrs...)
				g := ui.Box().Tooltip(tip).Style(s.Of(attrs...))
				a.attachBoardWindowResize(g, edge)
				g.Children(func() {
					ui.Icon(boardCornerGripSVG(edge)).
						IgnoreInput(true).
						Style(s.Of(s.Size(32), s.TextColor(t.Accent)))
				})
			}

			cornerHandle(boardResizeTopLeft, s.CursorResizeNWSE, []s.Attr{s.Left(0), s.Top(0)}, "拖动调整左上角")
			cornerHandle(boardResizeTopRight, s.CursorResizeNESW, []s.Attr{s.Right(0), s.Top(0)}, "拖动调整右上角")
			cornerHandle(boardResizeBottomLeft, s.CursorResizeNESW, []s.Attr{s.Left(0), s.Bottom(0)}, "拖动调整左下角")
			cornerHandle(boardResizeBottomRight, s.CursorResizeNWSE, []s.Attr{s.Right(0), s.Bottom(0)}, "拖动调整右下角")

			// Floating frosted HUD card in the center.
			hud := ui.Column().
				Style(s.Dynamic(func() s.Attr {
					sz := c.Size().Get()
					maxW := min(float32(416), max(float32(280), sz.Width-56))
					return s.Of(
						s.Width(maxW),
						s.Padding(tinadecui.Space(4)),
						s.Gap(tinadecui.Space(3)),
						s.Radius(20),
						s.Background(hudBG),
						s.BorderWidth(1),
						s.BorderColor(t.BorderCard),
						s.Shadow(s.BoxShadow{Y: 16, Blur: 42, Spread: -6, Color: s.RGBA(0, 0, 0, 0.34)}),
						s.ZIndex(195),
						s.Cursor(s.CursorMove),
						s.Enter(s.Of(s.Opacity(0), s.Scale(0.92), s.Y(8))),
						s.Exit(s.Of(s.Opacity(0), s.Scale(0.94), s.Y(6))),
						ui.Animate(&slotSettleTransition),
					)
				}))
			tinadecui.ApplySurfaceMaterial(hud, t, tinadecui.SurfaceFloating)
			a.attachBoardWindowDrag(hud)

			hud.Children(func() {
				// Header row: drag cue + live window size + Done button.
				ui.Row().
					Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(tinadecui.Space(2)))).
					Children(func() {
						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)), s.Grow(1), s.MinWidth(0))).Children(func() {
							ui.Box().
								Style(s.Of(
									s.Size(32),
									s.Radius(10),
									s.Background(t.Accent.Alpha(0.14)),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.NoShrink(true),
								)).
								Children(func() {
									ui.Icon(iconFrameResize).Style(s.Of(s.Size(16), s.TextColor(t.Accent)))
								})
							ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
								ui.Text("调整看板大小与位置").Style(s.Of(
									s.FontSize(t.Type.Compact),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
								))
								ui.Text(func() string {
									sz := c.Size().Get()
									lay, _, _ := a.layoutFromContext(c)
									return fmt.Sprintf("%.0f × %.0f · %d×%d 网格 · 拖动边框或卡片", sz.Width, sz.Height, lay.Cols, lay.Rows)
								}).Style(s.Of(
									s.FontSize(t.Type.Meta),
									s.TextColor(t.TextMuted),
									s.SingleLine(true),
								))
							})
						})

						tinadecui.ButtonWith(c, "完成", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonPrimary,
							Size:    tinadecui.SizeSM,
							OnClick: func() {
								a.SetBoardAdjustMode(false)
							},
						})
					})

				// Quiet status badge when widgets were temporarily reflowed to fit a small window.
				ui.Show(func() bool {
					_ = c.Size().Get()
					_ = a.slotsRevSig.Get()
					return a.State.ResponsiveReflowed()
				}, func() {
					ui.Row().
						Style(s.Of(
							s.Width(s.Fill),
							s.Padding(6, 10),
							s.Gap(6),
							s.Align(s.Center),
							s.Radius(10),
							s.Background(t.Warning.Alpha(0.12)),
							s.BorderWidth(1),
							s.BorderColor(t.Warning.Alpha(0.32)),
						)).
						Children(func() {
							ui.Icon(tinadecui.IconSparkles).Style(s.Of(s.Size(13), s.TextColor(t.Warning), s.NoShrink(true)))
							ui.Text("当前空间较紧凑，已临时重排组件；拉大窗口会自动还原").Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.TextColor(t.TextSecondary),
							))
						})
				})

				// Quick animated size presets (wraps smoothly on narrow boards).
				ui.DynamicOn(func() string {
					sz := c.Size().Get()
					return fmt.Sprintf("%d|%d", int(math.Round(float64(sz.Width/24))), int(math.Round(float64(sz.Height/24))))
				}, func(string) {
					sz := c.Size().Peek()
					presets := boardSizePresets()
					ui.Row().
						Style(s.Of(
							s.Width(s.Fill),
							s.Gap(tinadecui.Space(2)),
							s.Justify(s.SpaceBetween),
							s.Wrap(true),
						)).
						Children(func() {
							for _, pr := range presets {
								p := pr
								active := math.Abs(float64(sz.Width)-float64(p.Width)) < 28 &&
									math.Abs(float64(sz.Height)-float64(p.Height)) < 28
								bg := t.Raised.Alpha(0.75)
								bd := t.BorderCard
								ink := t.TextPrimary
								if active {
									bg = t.Accent.Alpha(0.16)
									bd = t.Accent.Alpha(0.65)
									ink = t.Accent
								}
								btn := ui.Column().
									Role(ui.RoleButton).
									Label(fmt.Sprintf("%s %d×%d", p.Label, p.Width, p.Height)).
									Style(s.Of(
										s.Grow(1),
										s.MinWidth(74),
										s.Padding(8, 6),
										s.Gap(3),
										s.Align(s.Center),
										s.Radius(12),
										s.Background(bg),
										s.BorderWidth(1),
										s.BorderColor(bd),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Of(s.Scale(1.03), s.Background(t.Accent.Alpha(0.12)))),
										ui.Animate(&slotMicroTransition),
									)).
									OnClick(func() {
										a.AnimateBoardBoundsTo(p.Width, p.Height)
									})
								btn.Children(func() {
									ui.Icon(p.Icon).Style(s.Of(s.Size(16), s.TextColor(ink)))
									ui.Text(p.Label).Style(s.Of(
										s.FontSize(t.Type.Meta),
										s.FontWeight(s.Semibold),
										s.TextColor(ink),
										s.SingleLine(true),
									))
									ui.Text(fmt.Sprintf("%d×%d", p.Width, p.Height)).Style(s.Of(
										s.FontSize(10),
										s.TextColor(t.TextMuted),
										s.SingleLine(true),
									))
								})
							}
						})
				})
			})
		})
	})
}
