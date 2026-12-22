package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	topBarHeight float32 = 46
)

var (
	// iOS/Android home-screen-style spring for settling, neighbor reflow, add/delete,
	// and grid parameter transitions (smooth, lightly buoyant, velocity-preserving).
	slotSettleAnim = ui.Animation{
		Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.16},
		Oklab:  true,
	}
	slotSettleTransition = ui.Transition{
		Animation: slotSettleAnim,
		Colors:    true,
		Opacity:   true,
		Radius:    true,
		Shadow:    true,
		Pose:      true,
		Position:  true,
		Size:      true,
	}

	// Tight low-latency follow while actively dragging or resizing with mouse/finger.
	slotFollowAnim = ui.Animation{
		Spring: ui.SpringOptions{Duration: 55 * time.Millisecond, Bounce: 0},
		Oklab:  true,
	}
	slotFollowTransition = ui.Transition{
		Animation: slotFollowAnim,
		Colors:    true,
		Opacity:   true,
		Radius:    true,
		Shadow:    true,
		Pose:      true,
		Position:  true,
		Size:      true,
	}

	// Responsive landing-zone indicator gliding underneath the lifted widget.
	slotGhostTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.10},
			Oklab:  true,
		},
		Colors:   true,
		Opacity:  true,
		Radius:   true,
		Position: true,
		Size:     true,
	}

	// Smooth micro-spring for selection dot / subtle chrome transitions.
	slotMicroTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.08},
			Oklab:  true,
		},
		Colors:  true,
		Opacity: true,
		Pose:    true,
	}

	// Physical card-deck shuffle spring for reordering peeking back-cards smoothly on flip.
	stackDeckTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.16},
			Oklab:  true,
		},
		Colors:  true,
		Opacity: true,
		Pose:    true,
		Shadow:  true,
	}

	// Snappy directional face glide inside the front card during deck flip.
	stackFaceTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.06},
			Oklab:  true,
		},
		Opacity: true,
		Pose:    true,
	}

	// Cache dynamically generated rounded 90° L-shaped corner grips matching exact card radius & border.
	cornerGripCache = map[string]*ui.SVG{}
)

// cornerGripSVG returns a bold rounded 90° L-shaped grip whose stroke centerline
// sits mathematically flush on the card's outer border curve of radius cardR.
func cornerGripSVG(cardR, borderW, strokeW float32) (*ui.SVG, float32, float32) {
	r := max(float32(1), cardR-borderW*0.5)
	const arm float32 = 12
	pad := strokeW * 0.5
	size := r + arm + strokeW
	// In mygo, Absolute children of a bordered box anchor to the inner border edge
	// (cardW - borderW). Subtracting both borderW*0.5 and strokeW*0.5 places the
	// stroke centerline DEAD ON the border center — 50% inside, 50% outside!
	offset := -borderW*0.5 - pad
	key := fmt.Sprintf("%.2f|%.2f|%.2f", r, borderW, strokeW)
	if svg, ok := cornerGripCache[key]; ok {
		return svg, size, offset
	}
	e := size - pad
	src := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f" fill="none"><path d="M%.2f %.2f L%.2f %.2f A%.2f %.2f 0 0 1 %.2f %.2f L%.2f %.2f" stroke="currentColor" stroke-width="%.2f" stroke-linecap="round" stroke-linejoin="round"/></svg>`,
		size, size,
		e, e-r-arm,
		e, e-r,
		r, r,
		e-r, e,
		e-r-arm, e,
		strokeW,
	)
	svg := ui.MustParseSVG([]byte(src))
	cornerGripCache[key] = svg
	return svg, size, offset
}

func (a *App) computeCanvasSize(winW, winH float32) (float32, float32) {
	cw := winW
	ch := winH - a.State.StatusBarHeight() - a.State.DockReserveHeight()
	if cw < 0 {
		cw = 0
	}
	if ch < 0 {
		ch = 0
	}
	return cw, ch
}

func (a *App) canvasSizeFor(c *ui.Context, isDesktop bool) (float32, float32) {
	sz := c.Size().Peek()
	cw, ch := a.computeCanvasSize(sz.Width, sz.Height)
	if isDesktop && cw > 0 && ch > 0 {
		a.desktopCanvasW, a.desktopCanvasH = cw, ch
	} else if !isDesktop && cw > 0 && ch > 0 {
		a.canvasW, a.canvasH = cw, ch
	}
	a.State.SetCanvasSize(cw, ch)
	return cw, ch
}

func (a *App) layoutFromContext(c *ui.Context) (grid.Layout, float32, float32) {
	sz := c.Size().Get()
	cw, ch := a.computeCanvasSize(sz.Width, sz.Height)
	if a.DesktopOpen() && a.desktopCanvasW > 0 && math.Abs(float64(cw-a.desktopCanvasW)) < 2 && math.Abs(float64(ch-a.desktopCanvasH)) < 2 {
		a.desktopCanvasW, a.desktopCanvasH = cw, ch
	} else if !a.DesktopOpen() {
		a.canvasW, a.canvasH = cw, ch
	}
	a.State.SetCanvasSize(cw, ch)
	return a.State.Grid.ComputeLayout(cw, ch), cw, ch
}

// renderDesktopShell renders the clean, sidebar-free full-bleed canvas for either
// the frameless Board Mode window (isDesktop=false) or the independent fullscreen
// Desktop Mode window (isDesktop=true).
func (a *App) renderDesktopShell(c *ui.Context, vibrant, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)
	canvasBG := t.Canvas
	if vibrant || isDesktop {
		// In Desktop Mode, the opaque wallpaper layer sits directly behind the canvas.
		canvasBG = s.Transparent
	}

	rootBox := ui.Box().
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(canvasBG),
		))
	rootBox.OnKey(func(k ui.KeyEvent) bool {
		if k.Key == ui.KeyF11 {
			a.ToggleDesktopMode()
			return true
		}
		if k.Key == ui.KeyEscape && a.State.BoardAdjustMode {
			a.SetBoardAdjustMode(false)
			return true
		}
		if k.Key == ui.KeyEscape && a.editingNoteItemID != "" {
			a.endInlineNoteEdit()
			return true
		}
		if isDesktop && !a.State.EditMode && a.State.StackOverlaySlotID == "" && a.editingNoteItemID == "" {
			if k.Key == ui.KeyLeft {
				return a.StepDesktopPage(-1)
			}
			if k.Key == ui.KeyRight {
				return a.StepDesktopPage(1)
			}
		}
		if k.Key == ui.KeyEscape && a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
			a.closeWidgetDrawerAnimated(c)
			return true
		}
		return false
	})
	rootBox.Children(func() {
		a.renderWallpaperLayer(c, isDesktop)
		ui.Column().
			Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(1))).
			Children(func() {
				a.renderTopBar(c, isDesktop)
				a.renderGridCanvas(c, isDesktop)
				a.renderDockBar(c, isDesktop)
			})
		if isDesktop {
			a.renderDesktopPageDots(c)
		} else {
			a.renderBoardResizeCornerHint(c)
			a.renderBoardAdjustOverlay(c)
		}
		a.renderWidgetDrawer(c, isDesktop)
		a.renderWidgetPullGhost(c, isDesktop)
		a.renderSelectedSlotPopover(c, isDesktop)
		a.renderStackOverlay(c, isDesktop)
		a.renderFlyingCards(c, isDesktop)
	})
}

// renderTopBar renders the grid-aligned top notification / status bar region.
// Users can freely adjust its height (0..80 DIP; 0 collapses it edge-to-edge)
// and hide all displayed content while optionally keeping clean top breathing room.
func (a *App) renderTopBar(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)
	desktop := isDesktop
	tb := c.TitleBar().Get()

	bar := ui.Box().
		Style(s.Dynamic(func() s.Attr {
			_ = a.dockSig.Get()
			_ = a.slotsRevSig.Get()
			return s.Of(
				s.Width(s.Fill),
				s.Height(a.State.StatusBarHeight()),
				s.Shrink(0),
				s.Overflow(s.Clip),
				ui.Animate(&slotFollowTransition),
			)
		}))
	bar.Children(func() {
		ui.DynamicOn(func() string {
			_ = a.slotsRevSig.Get()
			_ = a.dockSig.Get()
			sz := c.Size().Get()
			cfg := a.State.Grid.Normalized()
			sb := a.State.StatusBar
			return fmt.Sprintf("%d|%.1f|%.1f|%.0f|%.0f|%.0f|%v|%.1f|%.1f|%.0f|%v|%v|%v|%v|%v|%v|%v",
				cfg.Density, sz.Width, sz.Height, cfg.Gap, cfg.PaddingX, cfg.PaddingY, desktop, tb.Left, tb.Right,
				a.State.StatusBarHeight(), sb.HideContent, sb.ShowClock, sb.ShowSeconds, sb.ShowDate, sb.ShowGridInfo, sb.ShowSlotCount, sb.ShowMode)
		}, func(string) {
			barH := a.State.StatusBarHeight()
			sb := a.State.StatusBar
			// Collapsed region or hidden content: leave clean empty reserved space with zero pills.
			if barH < 18 || sb.HideContent {
				return
			}

			lay, cw, _ := a.layoutFromContext(c)
			left := lay.OriginX
			width := lay.GridW
			if !desktop {
				minLeft := tb.Left + 12
				if left < minLeft {
					shift := minLeft - left
					left = minLeft
					width -= shift
				}
				maxRight := cw - tb.Right - 12
				if left+width > maxRight {
					width = maxRight - left
				}
			}
			if width < 0 {
				width = 0
			}

			// Sleek, balanced status bar pill geometry decoupled from oversized top reserves
			// (e.g. stays a poised 30 DIP capsule even when barH is set to 64–80 DIP).
			chipH := clampf32(barH*0.62, 22, 30)
			if barH < 28 {
				chipH = max(float32(18), barH-4)
			}
			compactChip := chipH < 24
			fontSize := float32(12.5)
			subFS := float32(11.5)
			iconSz := float32(13)
			padX := float32(12)
			itemGap := float32(9)
			divH := float32(12)
			if compactChip {
				fontSize = 11
				subFS = 10
				iconSz = 11
				padX = 8
				itemGap = 6
				divH = 10
			}

			chipBG := t.Panel.Alpha(0.90)
			chipBorder := t.BorderCard
			shadowAlpha := float32(0.06)
			divColor := t.TextMuted.Alpha(0.28)
			if t.Dark {
				shadowAlpha = 0.24
				divColor = s.RGBA(255, 255, 255, 0.16)
			}
			if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone || (desktop && a.State.WallpaperPath != "") {
				chipBG = t.Panel.Alpha(0.64)
				if t.Dark {
					chipBorder = s.RGBA(255, 255, 255, 0.11)
				} else {
					chipBorder = t.TextPrimary.Alpha(0.09)
				}
			}
			chipShadow := s.BoxShadow{Y: 2, Blur: 12, Spread: -2, Color: s.RGBA(0, 0, 0, shadowAlpha)}

			makeChip := func() ui.Element {
				el := ui.Row().
					IgnoreInput(true).
					Style(s.Of(
						s.Height(chipH),
						s.Padding(0, padX),
						s.Gap(itemGap),
						s.Align(s.Center),
						s.Radius(chipH/2),
						s.Background(chipBG),
						s.BorderWidth(1),
						s.BorderColor(chipBorder),
						s.Shadow(chipShadow),
						s.NoShrink(true),
					))
				tinadecui.ApplySurfaceMaterial(el, t, tinadecui.SurfaceHeader)
				return el
			}
			hairline := func() {
				ui.Box().Style(s.Of(
					s.Width(1),
					s.Height(divH),
					s.Shrink(0),
					s.Background(divColor),
				))
			}

			ui.Row().
				Style(s.Of(
					s.Position(s.Absolute),
					s.Left(left),
					s.Top(0),
					s.Width(width),
					s.Height(barH),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(8),
				)).
				Children(func() {
					// Left cluster: Clock (with muted :SS) | Date & Weekday — clean hairline divider, zero dots.
					narrowBar := width < 480
					showClock := sb.ShowClock
					showDate := sb.ShowDate && !narrowBar
					if showClock || showDate {
						leftPill := makeChip()
						leftPill.Children(func() {
							if showClock {
								ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(5))).Children(func() {
									if !compactChip {
										ui.Icon(iconClock).Style(s.Of(s.Size(iconSz), s.TextColor(t.TextSecondary)))
									}
									ui.Row().Style(s.Of(s.Align(s.Baseline), s.Gap(1))).Children(func() {
										ui.Text(func() string {
											return a.clockNow().Format("15:04")
										}).Style(s.Of(
											s.FontSize(fontSize),
											s.FontWeight(s.Semibold),
											s.TextColor(t.TextPrimary),
											s.SingleLine(true),
										))
										if sb.ShowSeconds && !narrowBar {
											ui.Text(func() string {
												return ":" + a.clockNow().Format("05")
											}).Style(s.Of(
												s.FontSize(subFS),
												s.FontWeight(s.Medium),
												s.TextColor(t.TextMuted),
												s.SingleLine(true),
											))
										}
									})
								})
							}
							if showClock && showDate {
								hairline()
							}
							if showDate {
								ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(5))).Children(func() {
									ui.Text(func() string {
										now := a.clockNow()
										return fmt.Sprintf("%d月%d日", int(now.Month()), now.Day())
									}).Style(s.Of(
										s.FontSize(fontSize),
										s.FontWeight(s.Medium),
										s.TextColor(t.TextSecondary),
										s.SingleLine(true),
									))
									ui.Text(func() string {
										return weekdayCN(a.clockNow().Weekday())
									}).Style(s.Of(
										s.FontSize(subFS),
										s.FontWeight(s.Medium),
										s.TextColor(t.TextMuted),
										s.SingleLine(true),
									))
								})
							}
						})
					} else {
						ui.Box()
					}

					// Center zone: clean reserved notification slot for future app/system notification capsules.
					ui.Box().IgnoreInput(true).Style(s.Of(s.Grow(1), s.MinWidth(0)))

					// Right cluster: Grid dimensions | Component count | Mode — exact visual parity with left cluster.
					showGrid := sb.ShowGridInfo
					showCount := sb.ShowSlotCount && !narrowBar
					showMode := sb.ShowMode && !narrowBar
					if showGrid || showCount || showMode {
						rightPill := makeChip()
						rightPill.Children(func() {
							added := false
							sep := func() {
								if added {
									hairline()
								}
								added = true
							}
							if showGrid {
								sep()
								ui.Text(fmt.Sprintf("%d×%d", lay.Cols, lay.Rows)).Style(s.Of(
									s.FontSize(fontSize),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
								))
							}
							if showCount {
								sep()
								ui.Text(fmt.Sprintf("%d 个组件", len(a.State.SlotsFor(desktop)))).Style(s.Of(
									s.FontSize(fontSize),
									s.FontWeight(s.Medium),
									s.TextColor(t.TextSecondary),
									s.SingleLine(true),
								))
							}
							if showMode {
								sep()
								modeText := "看板"
								if desktop {
									modeText = "桌面"
								}
								ui.Text(modeText).Style(s.Of(
									s.FontSize(subFS),
									s.FontWeight(s.Medium),
									s.TextColor(t.TextMuted),
									s.SingleLine(true),
								))
							}
						})
					}
				})
		})
	})
}

// renderDockBar renders the centered, resizable floating bottom Dock containing
// the brand identity and all primary desktop actions, with full TinadecUI
// surface material support (frosted / liquid glass over wallpaper & vibrancy).
// Keeping the Dock pill persistently mounted allows DockSize drags and Edit Mode
// toggles to spring-animate smoothly instead of snapping/rebuilding.
func (a *App) renderDockBar(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)
	desktop := isDesktop
	dockBG := t.Panel
	if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
		dockBG = t.Panel.Alpha(0.76)
	} else if desktop && a.State.WallpaperPath != "" {
		dockBG = t.Panel.Alpha(0.84)
	}
	shadowAlpha := float32(0.10)
	if t.Dark {
		shadowAlpha = 0.28
	}

	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			_ = a.dockSig.Get()
			return s.Of(
				s.Width(s.Fill),
				s.Height(a.State.DockReserveHeight()),
				s.Shrink(0),
				s.Padding(2, 16, dockBottomInset, 16),
				s.Align(s.Start),
				s.Justify(s.Center),
				s.ZIndex(10),
				ui.Animate(&slotFollowTransition),
			)
		})).
		Children(func() {
			pill := ui.Row().
				Style(s.Dynamic(func() s.Attr {
					_ = a.dockSig.Get()
					_ = a.dragSig.Get()
					dockH := a.State.DockHeight()
					scale := dockH / defaultDockHeight
					d := a.State.Drag
					draggingMove := d.Active() && d.IsDesktop == desktop && d.Moved && d.Kind == DragMove
					overDel := draggingMove && d.OverDeleteZone
					bg := dockBG
					border := t.BorderCard
					borderW := float32(1)
					sc := float32(1)
					shadow := s.BoxShadow{Y: 8, Blur: 28, Spread: -4, Color: s.RGBA(0, 0, 0, shadowAlpha)}
					if overDel {
						bg = t.Danger.Alpha(0.92)
						border = s.RGBA(255, 255, 255, 0.42)
						borderW = 1.5
						sc = 1.04
						shadow = s.BoxShadow{Y: 10, Blur: 36, Spread: -2, Color: t.Danger.Alpha(0.46)}
					} else if draggingMove {
						border = t.Danger.Alpha(0.48)
						borderW = 1.5
					}
				// Board Mode long-press-to-move feedback on Dock pill.
				if !desktop && a.boardMovingSig != nil && a.boardMovingSig.Get() {
					border = t.Accent
					borderW = 2
					sc = 1.035
					shadow = s.BoxShadow{Y: 12, Blur: 36, Spread: -2, Color: t.Accent.Alpha(0.32)}
				}
				return s.Of(
						s.Height(dockH),
						s.Padding(4*scale, 12*scale, 4*scale, 12*scale),
						s.Gap(8*scale),
						s.Scale(sc),
						s.Align(s.Center),
						s.Radius(18*scale),
						s.Background(bg),
						s.BorderWidth(borderW),
						s.BorderColor(border),
						s.Shadow(shadow),
						ui.Animate(&slotSettleTransition),
					)
				}))
			if !desktop {
				a.attachBoardDockMove(c, pill)
			}
			tinadecui.ApplySurfaceMaterial(pill, t, tinadecui.SurfaceFloating)
			pill.Children(func() {
				// Crisp crimson overlay layer sitting ABOVE SurfaceFloating's dark/light blur
				// so the Dock unmistakably blooms frosted red when hovering a card to delete.
				ui.Box().
					IgnoreInput(true).
					Style(s.Dynamic(func() s.Attr {
						_ = a.dockSig.Get()
						_ = a.dragSig.Get()
						scale := a.State.DockHeight() / defaultDockHeight
						d := a.State.Drag
						op := float32(0)
						if d.Active() && d.IsDesktop == desktop && d.Moved && d.Kind == DragMove && d.OverDeleteZone {
							op = 1
						}
						return s.Of(
							s.Position(s.Absolute),
							s.Left(0),
							s.Top(0),
							s.Right(0),
							s.Bottom(0),
							s.Radius(18*scale),
							s.Background(s.RGBA(220, 38, 38, 0.88)),
							s.Opacity(op),
							s.ZIndex(0),
							ui.Animate(&slotMicroTransition),
						)
					}))

				// Switch smoothly to a bold danger prompt when dragging a widget over the Dock.
				ui.DynamicOn(func() string {
					_ = a.dragSig.Get()
					sz := c.Size().Get()
					compact := sz.Width < 720
					ultra := sz.Width < 520
					d := a.State.Drag
					if d.Active() && d.IsDesktop == desktop && d.Moved && d.Kind == DragMove && d.OverDeleteZone {
						return fmt.Sprintf("del|%s|%d", d.Orig.Label, d.Orig.RealStackCount())
					}
					return fmt.Sprintf("normal|%v|%v", compact, ultra)
				}, func(mode string) {
					if strings.HasPrefix(mode, "del|") {
						d := a.State.Drag
						msg := fmt.Sprintf("松手删除「%s」", d.Orig.Label)
						if n := d.Orig.RealStackCount(); n > 1 {
							msg = fmt.Sprintf("松手删除叠层「%s」（含 %d 个）", d.Orig.Label, n)
						}
						ui.Row().
							IgnoreInput(true).
							Style(s.Of(
								s.MinWidth(240),
								s.NoShrink(true),
								s.Padding(0, 22),
								s.Gap(8),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.ZIndex(1),
								s.Enter(s.Of(s.Opacity(0), s.Scale(0.92))),
								ui.Animate(&slotMicroTransition),
							)).
							Children(func() {
								ui.Icon(tinadecui.IconTrash).Style(s.Of(s.Size(17), s.TextColor(s.RGB(255, 255, 255)), s.NoShrink(true)))
								ui.Text(msg).Style(s.Of(
									s.FontSize(t.Type.Compact),
									s.FontWeight(s.Semibold),
									s.TextColor(s.RGB(255, 255, 255)),
									s.SingleLine(true),
									s.NoShrink(true),
								))
							})
						return
					}

					compact := c.Size().Peek().Width < 720
					ultra := c.Size().Peek().Width < 520
					dockLabel := func(full string) string {
						if compact {
							return ""
						}
						return full
					}

					// Instant 6-dot drag grip on Board Mode (ONLY shown in Edit Mode).
					if !desktop && !ultra {
						ui.Show(func() bool {
							_ = a.slotsRevSig.Get()
							return a.State.EditMode
						}, func() {
							grip := ui.Box().
								DragWindow().
								Tooltip("按住拖动看板窗口位置").
								Style(s.Of(
									s.Size(26),
									s.Radius(8),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Cursor(s.CursorGrab),
									s.Opacity(0.65),
									s.Hover(s.Of(s.Opacity(1), s.Background(t.Raised.Alpha(0.75)))),
									s.Enter(s.Of(s.Opacity(0), s.Scale(0.7), s.Width(0))),
									s.Exit(s.Of(s.Opacity(0), s.Scale(0.7), s.Width(0))),
									ui.Animate(&slotMicroTransition),
								))
							grip.Children(func() {
								ui.Icon(iconGripDots).IgnoreInput(true).Style(s.Of(s.Size(15), s.TextColor(t.TextSecondary)))
							})
						})
					}

					brandRow := ui.Row().
						IgnoreInput(desktop).
						Style(s.Dynamic(func() s.Attr {
							_ = a.slotsRevSig.Get()
							cur := s.CursorDefault
							if !desktop && a.State.EditMode {
								cur = s.CursorGrab
							}
							return s.Of(
								s.Gap(tinadecui.Space(2)),
								s.Align(s.Center),
								s.Padding(0, 4, 0, 2),
								s.Cursor(cur),
							)
						}))
					if !desktop && a.State.EditMode {
						brandRow.Tooltip("长按 Dock 栏可拖动看板窗口")
					}
					brandRow.Children(func() {
						if svg := resources.BrandSVGStyle(a.State.LogoStyle); svg != nil {
							ui.Image(svg).Fit(ui.Contain).Style(s.Dynamic(func() s.Attr {
								_ = a.dockSig.Get()
								scale := a.State.DockHeight() / defaultDockHeight
								return s.Of(s.Size(26*scale), ui.Animate(&slotFollowTransition))
							}))
						}
						if !compact {
							ui.Text(func() string {
								if !desktop && a.boardMovingSig != nil && a.boardMovingSig.Get() {
									return "拖动看板中"
								}
								return appTitle
							}).Style(s.Dynamic(func() s.Attr {
								_ = a.dockSig.Get()
								scale := a.State.DockHeight() / defaultDockHeight
								return s.Of(
									s.FontSize(t.Type.Compact*(0.9+0.1*scale)),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
									ui.Animate(&slotFollowTransition),
								)
							}))
						}
					})

					if !ultra {
						dockDivider(t, a.State.DockHeight()*0.42)
					}

					// Primary desktop actions (Edit-Mode items glide in/out smoothly).
					ui.Row().
						Style(s.Of(s.Gap(tinadecui.Space(1)), s.Align(s.Center))).
						Children(func() {
							ui.Show(func() bool {
								_ = a.slotsRevSig.Get()
								return a.State.EditMode
							}, func() {
								ui.Row().
									Style(s.Of(
										s.Gap(tinadecui.Space(1)),
										s.Align(s.Center),
										s.Enter(s.Of(s.Opacity(0), s.Scale(0.86), s.X(-6))),
										s.Exit(s.Of(s.Opacity(0), s.Scale(0.86), s.X(-6))),
										ui.Animate(&slotMicroTransition),
									)).
									Children(func() {
										ui.DynamicOn(a.widgetDrawerSig.Get, func(int) {
											libVar := tinadecui.ButtonSecondary
											if a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
												libVar = tinadecui.ButtonPrimary
											}
											tinadecui.ButtonWith(c, dockLabel(i18n.T("dock.widgets")), tinadecui.ButtonOptions{
												Variant: libVar,
												Size:    tinadecui.SizeSM,
												Icon:    tinadecui.IconSparkles,
												Tooltip: "展开或收起组件库抽屉（按住预览卡直接拖到桌面）",
												OnClick: func() {
													a.toggleWidgetDrawerAnimated(c)
												},
											})
										})
									})
							})

							ui.DynamicOn(func() bool {
								_ = a.slotsRevSig.Get()
								return a.State.EditMode
							}, func(editing bool) {
								editLabel := dockLabel(i18n.T("dock.edit"))
								editVar := tinadecui.ButtonGhost
								if editing {
									editLabel = dockLabel(i18n.T("dock.done"))
									editVar = tinadecui.ButtonPrimary
								}
								tinadecui.ButtonWith(c, editLabel, tinadecui.ButtonOptions{
									Variant: editVar,
									Size:    tinadecui.SizeSM,
									Icon:    tinadecui.IconGrid,
									Tooltip: "进入或退出组件编辑模式",
									OnClick: func() {
										if a.State.EditMode && a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
											a.closeWidgetDrawerAnimated(c)
										}
										if a.State.BoardAdjustMode {
											a.SetBoardAdjustMode(false)
										}
						a.State.ToggleEditMode()
										if a.State.EditMode && a.editingNoteItemID != "" {
											a.endInlineNoteEdit()
										}
										a.applyBoardInteractivity()
										a.syncAll()
									},
								})
							})

							tinadecui.ButtonWith(c, dockLabel(i18n.T("dock.settings")), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonGhost,
								Size:    tinadecui.SizeSM,
								Icon:    tinadecui.IconSettings,
								Tooltip: "打开设置",
								OnClick: func() {
									a.OpenSettingsWindow()
								},
							})
						})

					if !ultra {
						dockDivider(t, a.State.DockHeight()*0.42)
					}

					// Independent Board Mode & Desktop Mode controls (both modes can coexist!).
					ui.Row().
						Style(s.Of(s.Gap(tinadecui.Space(1)), s.Align(s.Center))).
						Children(func() {
							if !desktop {
								// Dedicated Board window frame adjust toggle (ONLY available in Edit Mode).
								ui.Show(func() bool {
									_ = a.slotsRevSig.Get()
									return a.State.EditMode
								}, func() {
									ui.DynamicOn(func() bool {
										return a.boardAdjustSig != nil && a.boardAdjustSig.Get()
									}, func(adj bool) {
										btnVar := tinadecui.ButtonGhost
										if adj {
											btnVar = tinadecui.ButtonPrimary
										}
										tinadecui.ButtonWith(c, dockLabel(i18n.T("dock.adjust")), tinadecui.ButtonOptions{
											Variant: btnVar,
											Size:    tinadecui.SizeSM,
											Icon:    iconFrameResize,
											Tooltip: "调整看板窗口位置与大小（支持四角/四边缩放与预设尺寸）",
											OnClick: func() {
												a.ToggleBoardAdjustMode()
											},
										})
									})
								})

								// Quick Board Z-order switcher: 常规 -> 置底 -> 置顶.
								if !ultra {
									ui.DynamicOn(func() BoardLayer {
										if a.boardLayerSig != nil {
											return a.boardLayerSig.Get()
										}
										return a.State.BoardLayer
									}, func(layer BoardLayer) {
										btnVar := tinadecui.ButtonGhost
										if layer != BoardLayerNormal {
											btnVar = tinadecui.ButtonSecondary
										}
										tinadecui.ButtonWith(c, dockLabel(layer.Label()), tinadecui.ButtonOptions{
											Variant: btnVar,
											Size:    tinadecui.SizeSM,
											Icon:    iconPin,
											Tooltip: "切换看板窗口层级：常规 / 置底 / 置顶",
											OnClick: func() {
												a.State.CycleBoardLayer()
												a.applyWindowAppearance()
												a.syncAll()
											},
										})
									})
								}

								// Toggle independent fullscreen Desktop Mode window alongside Board Mode.
								ui.DynamicOn(func() bool {
									if a.desktopOpenSig != nil {
										return a.desktopOpenSig.Get()
									}
									return a.DesktopOpen()
								}, func(open bool) {
									lbl := dockLabel(i18n.T("dock.desktop"))
									tip := "开启全屏桌面模式（与看板模式并存）"
									btnVar := tinadecui.ButtonGhost
									if open {
										lbl = dockLabel(i18n.T("dock.closeDesktop"))
										tip = "关闭全屏桌面模式，保留看板模式"
										btnVar = tinadecui.ButtonSecondary
									}
									tinadecui.ButtonWith(c, lbl, tinadecui.ButtonOptions{
										Variant: btnVar,
										Size:    tinadecui.SizeSM,
										Icon:    iconMonitor,
										Tooltip: tip,
										OnClick: func() {
											a.ToggleDesktopMode()
										},
									})
								})

								// Close button for the frameless Board Mode window (no OS caption buttons).
								tinadecui.ButtonWith(c, "", tinadecui.ButtonOptions{
									Variant: tinadecui.ButtonGhost,
									Size:    tinadecui.SizeSM,
									Icon:    tinadecui.IconClose,
									Tooltip: "关闭看板模式",
									OnClick: func() {
										a.CloseBoardMode()
									},
								})
							} else {
								// Desktop Mode: closes ONLY the fullscreen Desktop Mode window.
								tinadecui.ButtonWith(c, dockLabel(i18n.T("dock.closeDesktop")), tinadecui.ButtonOptions{
									Variant: tinadecui.ButtonGhost,
									Size:    tinadecui.SizeSM,
									Icon:    tinadecui.IconClose,
									Tooltip: "关闭全屏桌面模式",
									OnClick: func() {
										a.CloseDesktopMode()
									},
								})
							}
						})
				}) // end ui.DynamicOn dock mode
			})
		})
}

// attachBoardDockMove lets users move the frameless Board Mode window by
// long-pressing (~260ms) anywhere on the bottom Dock bar with mouse or touch.
func (a *App) attachBoardDockMove(c *ui.Context, el ui.Element) {
	cancelTimer := func() {
		if a.boardMoveTimer != nil {
			a.boardMoveTimer()
			a.boardMoveTimer = nil
		}
	}
	stopMoving := func() {
		cancelTimer()
		a.boardMoveTouchID = 0
		if a.boardMovingSig != nil && a.boardMovingSig.Peek() {
			a.boardMovingSig.Set(false)
		}
	}
	beginHold := func(winX, winY float32, touchID uint64) {
		if !a.BoardOpen() || !a.State.EditMode {
			return
		}
		stopMoving()
		a.boardMoveAnchorX = winX
		a.boardMoveAnchorY = winY
		a.boardMoveTouchID = touchID
		a.boardMoveTimer = c.After(220*time.Millisecond, func() {
			a.boardMoveTimer = nil
			if !a.BoardOpen() || !a.State.EditMode {
				return
			}
			a.cancelBoardResizeAnim()
			if a.boardMovingSig != nil {
				a.boardMovingSig.Set(true)
			}
			// Hand straight off to native OS window drag on Windows for zero-jitter 120Hz motion
			// and Aero Snap; falls back to position delta on non-Windows hosts.
			if startNativeWindowDrag(a.win.NativeHandle()) {
				if a.boardMovingSig != nil {
					a.boardMovingSig.Set(false)
				}
				a.scheduleSaveBoardBounds()
			}
		})
	}
	dragMove := func(winX, winY float32) {
		if a.boardMovingSig == nil || !a.boardMovingSig.Peek() {
			// Cancel long-press if user moved away before hold completed.
			dx := winX - a.boardMoveAnchorX
			dy := winY - a.boardMoveAnchorY
			if dx*dx+dy*dy > 144 {
				cancelTimer()
			}
			return
		}
		if !a.BoardOpen() || !a.State.EditMode {
			stopMoving()
			return
		}
		wx, wy := a.win.Position()
		dx := int(math.Round(float64(winX - a.boardMoveAnchorX)))
		dy := int(math.Round(float64(winY - a.boardMoveAnchorY)))
		if dx != 0 || dy != 0 {
			a.win.SetPosition(wx+dx, wy+dy)
		}
	}

	el.OnPointer(func(ev ui.PointerEvent) {
		if a.boardMoveTouchID != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				beginHold(ev.Window.X, ev.Window.Y, 0)
			}
		case ui.PointerMove:
			if a.boardMoveTimer != nil || (a.boardMovingSig != nil && a.boardMovingSig.Peek()) {
				dragMove(ev.Window.X, ev.Window.Y)
			}
		case ui.PointerRelease, ui.PointerCancel:
			stopMoving()
		}
	})
}

// renderSelectedSlotPopover renders a lightweight translucent action pill just
// below (or above when near the bottom) the selected slot after a short dwell
// in Edit Mode, offering quick Settings and red Delete actions.
func (a *App) renderSelectedSlotPopover(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		id := a.selectedPopoverSig.Get()
		_ = a.slotsRevSig.Get()
		_ = a.dragSig.Get()
		_ = a.widgetDrawerSig.Get()
		_ = a.stackOverlaySig.Get()
		if id == "" || !a.State.EditMode || a.State.Drag.Active() || a.State.WidgetDrawerOpen || a.State.StackOverlaySlotID != "" {
			return false
		}
		for _, sl := range a.State.SlotsFor(isDesktop) {
			if sl.ID == id {
				return true
			}
		}
		return false
	}, func() {
		popBG := t.Panel.Alpha(0.95)
		if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
			popBG = t.Panel.Alpha(0.84)
		}
		shadowAlpha := float32(0.18)
		if t.Dark {
			shadowAlpha = 0.44
		}

		pop := ui.Row().
			Style(s.Dynamic(func() s.Attr {
				id := a.selectedPopoverSig.Get()
				_ = a.slotsRevSig.Get()
				_ = a.dockSig.Get()
				lay, cw, ch := a.layoutFromContext(c)
				sl, ok := a.State.SlotByIDIn(isDesktop, id)
				if !ok {
					return s.Of(s.Position(s.Absolute), s.Opacity(0))
				}
				sr := lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
				const popW float32 = 198
				const popH float32 = 40
				left := sr.X + sr.W/2 - popW/2
				if left < 12 {
					left = 12
				}
				if cw > popW+24 && left+popW > cw-12 {
					left = cw - 12 - popW
				}
				barH := a.State.StatusBarHeight()
				top := barH + sr.Y + sr.H + 10
				maxBottom := barH + ch - 8
				if top+popH > maxBottom {
					// Flip cleanly above the slot if near the Dock edge.
					above := barH + sr.Y - popH - 10
					if above >= barH+4 {
						top = above
					} else {
						top = maxBottom - popH
					}
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(left),
					s.Top(top),
					s.MinWidth(popW),
					s.Height(popH),
					s.Padding(0, 6, 0, 12),
					s.Gap(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Radius(tinadecui.RadiusPill),
					s.Background(popBG),
					s.BorderWidth(1),
					s.BorderColor(t.BorderCard),
					s.Shadow(s.BoxShadow{Y: 8, Blur: 26, Spread: -4, Color: s.RGBA(0, 0, 0, shadowAlpha)}),
					s.ZIndex(130),
					s.Enter(s.Of(s.Opacity(0), s.Scale(0.90), s.Y(-6))),
					s.Exit(s.Of(s.Opacity(0), s.Scale(0.92), s.Y(-4))),
					ui.Animate(&slotMicroTransition),
				)
			}))
		tinadecui.ApplySurfaceMaterial(pop, t, tinadecui.SurfaceFloating)
		pop.Children(func() {
			ui.DynamicOn(func() string {
				id := a.selectedPopoverSig.Get()
				_ = a.slotsRevSig.Get()
				if sl, ok := a.State.SlotByID(id); ok {
					if sl.RealStackCount() > 1 {
						return fmt.Sprintf("%s · %d层", sl.Label, sl.RealStackCount())
					}
					return fmt.Sprintf("%s · %d×%d", sl.Label, sl.ColSpan, sl.RowSpan)
				}
				return ""
			}, func(lbl string) {
				ui.Text(lbl).Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.FontWeight(s.Semibold),
					s.TextColor(t.TextSecondary),
					s.SingleLine(true),
				))
			})
			dockDivider(t, 16)
			tinadecui.ButtonWith(c, "", tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonGhost,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconSettings,
				Tooltip: "组件设置（独立窗口）",
				OnClick: func() {
					id := a.selectedPopoverSig.Peek()
					if id == "" {
						id = a.State.SelectedSlotID
					}
					a.OpenWidgetSettingsWindow(id)
				},
			})
			delBtn := ui.Row().
				Style(s.Of(
					s.Height(28),
					s.Padding(0, 10),
					s.Gap(5),
					s.Align(s.Center),
					s.Radius(tinadecui.RadiusPill),
					s.Background(t.Danger.Alpha(0.14)),
					s.BorderWidth(1),
					s.BorderColor(t.Danger.Alpha(0.32)),
					s.Cursor(s.CursorPointer),
				)).
				Tooltip("移除此组件").
				OnClick(func() {
					id := a.selectedPopoverSig.Peek()
					if id == "" {
						id = a.State.SelectedSlotID
					}
					a.hideSelectedPopover()
					if a.State.RemoveSlot(id) {
						a.syncAll()
					}
				})
			delBtn.Children(func() {
				ui.Icon(tinadecui.IconTrash).Style(s.Of(s.Size(13), s.TextColor(t.Danger)))
				ui.Text("删除").Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.FontWeight(s.Semibold),
					s.TextColor(t.Danger),
					s.SingleLine(true),
				))
			})
		})
	})
}

func dockDivider(t tinadecui.Tokens, h float32) {
	ui.Box().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(1),
			s.Height(h),
			s.Shrink(0),
			s.Background(t.BorderDefault.Alpha(0.65)),
		))
}

func (a *App) renderGridCanvas(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	canvas := ui.Box().
		Style(s.Of(
			s.Grow(1),
			s.Width(s.Fill),
			s.MinWidth(0),
			s.MinHeight(0),
			s.Overflow(s.Clip),
		))
	if isDesktop {
		a.attachDesktopPageSwipe(canvas)
	}

	// Paint strictly 1:1 square hairline dashed grid cells directly on GPU for Board Mode.
	// Desktop Mode paints synchronized sliding grid sheets via renderDesktopPageSheets().
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		if isDesktop {
			a.desktopCanvasW, a.desktopCanvasH = r.W, r.H
		} else {
			a.canvasW, a.canvasH = r.W, r.H
		}
		a.State.SetCanvasSize(r.W, r.H)
		if isDesktop || !a.State.Grid.ShowGrid {
			return
		}
		lay := a.State.Grid.ComputeLayout(r.W, r.H)
		radius := a.State.SlotRadius()
		cellFill := t.TextPrimary.Alpha(0.018)
		cellStroke := t.BorderDefault.Alpha(0.50)
		if t.Dark {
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

	// Repaint GPU dashed grid lines whenever grid config, edit mode, theme, or canvas size changes.
	ui.Effect(func() {
		_ = a.slotsRevSig.Get()
		_ = a.themeKeySig.Get()
		_ = c.Size().Get()
		canvas.Repaint()
	})

	// Click empty space to deselect; double-click empty cell in Edit Mode to insert a slot.
	canvas.OnPointer(func(ev ui.PointerEvent) {
		if ev.Pointer == ui.PointerTouch || ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		if a.State.EditMode && ev.Clicks == 2 {
			a.openWidgetDrawerAnimated(c)
			return
		}
		if a.editingNoteItemID != "" {
			a.endInlineNoteEdit()
			return
		}
		if a.State.SelectedSlotID != "" {
			a.selectSlotLive("")
		}
	})

	// Touch tap on empty canvas deselects cleanly.
	canvas.OnTouch(func(ev ui.Touch) {
		if ev.Phase == ui.TouchBegan && a.State.SelectedSlotID != "" {
			a.selectSlotLive("")
		}
	})

	// Accept widgets dragged directly out of the standalone Widget Library window.
	canvas.OnDragOver(func(p WidgetDragPayload, over bool) {
		if !over {
			a.State.ClearWidgetDrop()
			a.bumpDrag()
			a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
		}
	})
	canvas.OnDragMove(func(p WidgetDragPayload, at ui.Point) {
		a.State.UpdateWidgetDropIn(isDesktop, p, at.X, at.Y-a.State.StatusBarHeight())
		a.bumpDrag()
		a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	})
	canvas.OnDrop(func(p WidgetDragPayload, at ui.Point) {
		a.State.CommitWidgetDropIn(isDesktop, p, at.X, at.Y-a.State.StatusBarHeight())
		a.syncAll()
	})

	canvas.Children(func() {
		if isDesktop {
			a.renderDesktopPageSheets(c)
		}
		// Optional subtle coordinate labels in 1:1 cells.
		ui.DynamicOn(func() string {
			_ = a.slotsRevSig.Get()
			sz := c.Size().Get()
			cfg := a.State.Grid.Normalized()
			return fmt.Sprintf("%v|%v|%d|%.0f|%.0f|%.0f|%.1f|%.1f",
				cfg.ShowGrid, cfg.ShowCoords, cfg.Density,
				cfg.Gap, cfg.PaddingX, cfg.PaddingY, sz.Width, sz.Height)
		}, func(string) {
			lay, _, _ := a.layoutFromContext(c)
			cfg := a.State.Grid.Normalized()
			if isDesktop || !cfg.ShowGrid || !cfg.ShowCoords || lay.CellSize < 54 {
				return
			}
			for row := 0; row < lay.Rows; row++ {
				for col := 0; col < lay.Cols; col++ {
					cr := lay.SlotRect(col, row, 1, 1)
					ui.Text(fmt.Sprintf("%d,%d", col+1, row+1)).
						IgnoreInput(true).
						Style(s.Of(
							s.Position(s.Absolute),
							s.Left(cr.X+6),
							s.Top(cr.Y+5),
							s.FontSize(10),
							s.TextColor(t.TextMuted.Alpha(0.50)),
						))
				}
			}
		})

		// Persistent spring-animated landing-zone indicator underneath lifted widgets.
		a.renderLandingIndicator(c, isDesktop)

		// Keyed slot list retained across EVERY move, resize, reflow, selection, page turn, and config change.
		ui.For(func() []string {
			if isDesktop {
				_ = a.slotIDsVerSig.Get()
				return a.slotIDs
			}
			_ = a.boardSlotIDsVerSig.Get()
			return a.boardSlotIDs
		}, func(id string) string { return id }, func(id string) {
			a.renderSlot(c, id, isDesktop)
		})

		// Calm empty state when the active page/board has zero slots.
		ui.Show(func() bool {
			_ = a.slotsRevSig.Get()
			_ = a.pageSig.Get()
			_ = a.pageEdgeSig.Get()
			if isDesktop {
				return len(a.State.PageSlots(a.State.ActivePage())) == 0
			}
			return len(a.State.BoardSlots) == 0
		}, func() {
			emptyTitle := "桌面已就绪"
			emptySub := "进入编辑模式后打开底部「组件库」，将组件拖放到桌面上"
			if isDesktop && a.State.DesktopPageCount > 1 {
				emptyTitle = fmt.Sprintf("第 %d 页（空白）", a.State.ActivePage()+1)
				emptySub = "打开底部「组件库」拖入组件，或将其他页面的组件拖至边缘移入"
			}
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
					s.Gap(tinadecui.Space(2)),
					s.Enter(s.Of(s.Opacity(0), s.Scale(0.96))),
					s.Exit(s.Of(s.Opacity(0))),
					ui.Animate(&slotMicroTransition),
				)).
				Children(func() {
					ui.Box().
						Style(s.Of(
							s.Size(44),
							s.Radius(tinadecui.RadiusControlMD),
							s.Background(t.Raised),
							s.Align(s.Center),
							s.Justify(s.Center),
						)).
						Children(func() {
							ui.Icon(tinadecui.IconGrid).Style(s.Of(
								s.Size(20),
								s.TextColor(t.TextSecondary),
							))
						})
					ui.Text(emptyTitle).Style(s.Of(
						s.FontSize(t.Type.Section),
						s.FontWeight(s.Semibold),
						s.TextColor(t.TextSecondary),
					))
					ui.Text(emptySub).Style(s.Of(
						s.FontSize(t.Type.Compact),
						s.TextColor(t.TextMuted),
					))
				})
		})
	})
}

// renderLandingIndicator draws a silky spring-gliding drop-zone highlight
// underneath the actively dragged widget (scoped strictly to its owning mode).
func (a *App) renderLandingIndicator(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		_ = a.dragSig.Get()
		_ = a.slotsRevSig.Get()
		_ = a.pageEdgeSig.Get()
		d := a.State.Drag
		if d.Active() && d.IsDesktop == isDesktop && isDesktop && a.State.DesktopPagePeekDX != 0 {
			return false
		}
		dpActive := a.State.DropPreview.Active && a.State.DropPreview.IsDesktop == isDesktop
		dragActive := d.Active() && d.IsDesktop == isDesktop && d.Moved && d.MergeTargetID == "" && !d.OverDeleteZone
		return dpActive || dragActive
	}, func() {
		indicator := ui.Box().
			IgnoreInput(true).
			Style(s.Dynamic(func() s.Attr {
				_ = a.dragSig.Get()
				_ = a.slotsRevSig.Get()
				lay, cw, ch := a.layoutFromContext(c)
				radius := a.State.SlotRadius()
				if cw <= 0 || ch <= 0 {
					return s.Of(s.Opacity(0))
				}

				if dp := a.State.DropPreview; dp.Active {
					pr := lay.SlotRect(dp.Col, dp.Row, dp.ColSpan, dp.RowSpan)
					bg := t.Accent.Alpha(0.11)
					border := t.Accent
					if !dp.Valid {
						bg = t.Danger.Alpha(0.12)
						border = t.Danger
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Left(pr.X),
						s.Top(pr.Y),
						s.Width(pr.W),
						s.Height(pr.H),
						s.Opacity(1),
						s.Radius(radius),
						s.Background(bg),
						s.BorderWidth(2),
						s.BorderColor(border),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.ZIndex(80),
						s.Enter(s.Of(s.Opacity(0), s.Scale(0.94))),
						s.Exit(s.Of(s.Opacity(0), s.Scale(0.96))),
						ui.Animate(&slotGhostTransition),
					)
				}

				d := a.State.Drag
				pr := lay.SlotRect(d.Preview.Col, d.Preview.Row, d.Preview.ColSpan, d.Preview.RowSpan)
				bg := t.Accent.Alpha(0.09)
				border := t.Accent.Alpha(0.85)
				if !d.Valid {
					bg = t.Danger.Alpha(0.12)
					border = t.Danger
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(pr.X),
					s.Top(pr.Y),
					s.Width(pr.W),
					s.Height(pr.H),
					s.Opacity(1),
					s.Radius(radius),
					s.Background(bg),
					s.BorderWidth(2),
					s.BorderColor(border),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.ZIndex(0),
					s.Enter(s.Of(s.Opacity(0), s.Scale(0.95))),
					s.Exit(s.Of(s.Opacity(0), s.Scale(0.96))),
					ui.Animate(&slotGhostTransition),
				)
			}))

		indicator.Children(func() {
			ui.Text(func() string {
				_ = a.dragSig.Get()
				if dp := a.State.DropPreview; dp.Active {
					if !dp.Valid {
						return "空间不足"
					}
					return fmt.Sprintf("松开放置 · %s", dp.Label)
				}
				d := a.State.Drag
				if !d.Active() || !d.Moved {
					return ""
				}
				if !d.Valid {
					return "空间不足"
				}
				if d.Kind.IsResize() {
					return fmt.Sprintf("缩放至 %d×%d", d.Preview.ColSpan, d.Preview.RowSpan)
				}
				return "松开放置"
			}).Style(s.Dynamic(func() s.Attr {
				_ = a.dragSig.Get()
				fg := t.Accent
				if a.State.DropPreview.Active && !a.State.DropPreview.Valid || (!a.State.DropPreview.Active && !a.State.Drag.Valid) {
					fg = t.Danger
				}
				return s.Of(
					s.FontSize(t.Type.Meta),
					s.FontWeight(s.Semibold),
					s.TextColor(fg),
				)
			}))
		})
	})
}

func (a *App) restingShadow(t tinadecui.Tokens) s.Attr {
	if t.Dark {
		return s.Shadow(
			s.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: s.RGBA(0, 0, 0, 0.30)},
			s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: s.RGBA(255, 255, 255, 0.05), Inset: true},
		)
	}
	return s.Shadow(
		s.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: s.RGBA(0, 0, 0, 0.05)},
		s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: s.RGBA(0, 0, 0, 0.03)},
	)
}

func (a *App) selectedShadow(t tinadecui.Tokens) s.Attr {
	// Outward-diffusing soft light bloom (no inward squeeze).
	if t.Dark {
		return s.Shadow(
			s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: t.Accent.Alpha(0.32)},
			s.BoxShadow{X: 0, Y: 0, Blur: 22, Spread: 5, Color: t.Accent.Alpha(0.18)},
			s.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: 0, Color: s.RGBA(0, 0, 0, 0.44)},
		)
	}
	return s.Shadow(
		s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: t.Accent.Alpha(0.20)},
		s.BoxShadow{X: 0, Y: 0, Blur: 18, Spread: 4, Color: t.Accent.Alpha(0.14)},
		s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.08)},
	)
}

func (a *App) mergeGlowShadow(t tinadecui.Tokens) s.Attr {
	// Luminous outward-expanding ring when hovering to stack cards.
	if t.Dark {
		return s.Shadow(
			s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: t.Accent.Alpha(0.42)},
			s.BoxShadow{X: 0, Y: 0, Blur: 28, Spread: 8, Color: t.Accent.Alpha(0.22)},
			s.BoxShadow{X: 0, Y: 14, Blur: 36, Spread: 0, Color: s.RGBA(0, 0, 0, 0.50)},
		)
	}
	return s.Shadow(
		s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: t.Accent.Alpha(0.30)},
		s.BoxShadow{X: 0, Y: 0, Blur: 24, Spread: 7, Color: t.Accent.Alpha(0.18)},
		s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: 0, Color: s.RGBA(0, 0, 0, 0.12)},
	)
}

func (a *App) liftedShadow(t tinadecui.Tokens, invalid bool) s.Attr {
	ring := t.Accent.Alpha(0.22)
	if invalid {
		ring = t.Danger.Alpha(0.26)
	}
	if t.Dark {
		return s.Shadow(
			s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: ring},
			s.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: 0, Color: s.RGBA(0, 0, 0, 0.56)},
		)
	}
	return s.Shadow(
		s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: ring},
		s.BoxShadow{X: 0, Y: 16, Blur: 36, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)},
	)
}

// renderSlot creates a persistent, GPU-spring-animated desktop slot card keyed by id.
// Supports both single widgets and multi-card iOS/Android widget stacks.
func (a *App) renderSlot(c *ui.Context, id string, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	// Outer positional shell (no background/border) so tilted physical peeking back-cards
	// always paint cleanly *behind* the crisp upright front card face.
	slotShell := ui.Box().
		Key(id).
		Style(s.Dynamic(func() s.Attr {
			_ = a.slotsRevSig.Get()
			_ = a.dragSig.Get()
			_ = a.selectedSig.Get()
			_ = a.stackSwipeSig.Get()
			_ = a.stackOverlaySig.Get()
			_ = a.stackExpandedSig.Get()
			if isDesktop {
				_ = a.pageSig.Get()
				_ = a.pageCountSig.Get()
				_ = a.pageSwipeSig.Get()
				_ = a.pageEdgeSig.Get()
			}
			lay, cw, _ := a.layoutFromContext(c)

			d := a.State.Drag
			isDragging := d.Active() && d.SlotID == id && d.Moved
			isMergeTarget := d.Active() && d.Moved && d.MergeTargetID == id
			isStackSwiping := a.State.StackSwipeSlotID == id && a.State.StackSwipeDY != 0
			isExpandedSource := a.State.StackOverlaySlotID == id && a.State.StackOverlayIsDesktop == isDesktop && a.stackExpandedSig.Get()
			selected := a.State.EditMode && a.State.SelectedSlotID == id

			var sr grid.Rect
			var tx, ty float32
			opacity := float32(1)
			z := 1
			anim := &widgetDropBounceTransition
			if a.boardResizingSig != nil && a.boardResizingSig.Get() {
				anim = &slotFollowTransition
			}

			if isDragging {
				origRect := lay.SlotRect(d.Orig.Col, d.Orig.Row, d.Orig.ColSpan, d.Orig.RowSpan)
				sr = origRect
				z = 100
				anim = &slotFollowTransition

				switch d.Kind {
				case DragMove:
					tx, ty = d.RawDX+d.MagnetDX, d.RawDY+d.MagnetDY
				case DragResizeCorner:
					maxW := lay.OriginX + lay.GridW - origRect.X
					maxH := lay.OriginY + lay.GridH - origRect.Y
					if d.Orig.IsProportional() && origRect.W > 0 && origRect.H > 0 {
						baseW, baseH, minK := d.Orig.ProportionalBase()
						minRect := lay.SlotRect(d.Orig.Col, d.Orig.Row, baseW*minK, baseH*minK)
						ratio := origRect.H / origRect.W
						// Project drag delta along the exact aspect-ratio diagonal.
						projW := ((origRect.W + d.RawDX) + (origRect.H+d.RawDY)*ratio) / (1 + ratio*ratio)
						capW := min(maxW, maxH/ratio)
						minW := minRect.W
						if minW <= 0 || minW > capW {
							minW = origRect.W
						}
						w := max(minW, min(capW, projW))
						sr.W = w
						sr.H = w * ratio
					} else {
						sr.W = max(lay.CellSize, min(maxW, origRect.W+d.RawDX))
						sr.H = max(lay.CellSize, min(maxH, origRect.H+d.RawDY))
					}
				case DragResizeRight:
					maxW := lay.OriginX + lay.GridW - origRect.X
					sr.W = max(lay.CellSize, min(maxW, origRect.W+d.RawDX))
				case DragResizeBottom:
					maxH := lay.OriginY + lay.GridH - origRect.Y
					sr.H = max(lay.CellSize, min(maxH, origRect.H+d.RawDY))
				}
			} else {
				sl, ok := a.State.DisplaySlotIn(isDesktop, id)
				if !ok {
					return s.Of(s.Position(s.Absolute), s.Opacity(0))
				}
				// Board Mode displays page 0 cleanly; Desktop Mode slides pages horizontally.
				if !isDesktop && sl.Page != 0 {
					return s.Of(s.Position(s.Absolute), s.Opacity(0), s.Left(-2000), s.Top(0), s.Width(0), s.Height(0))
				}
				sr = lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
				if isDesktop {
					pageOff := a.desktopPageOffsetX(sl.Page, cw)
					tx += pageOff
					if a.State.DesktopPageDragging {
						anim = &pageFollowTransition
					} else if sl.Page != a.State.ActivePage() || pageOff != 0 {
						anim = &pageSpringTransition
					}
					if math.Abs(float64(pageOff)) >= float64(cw)*1.05 {
						opacity = 0
					}
				}
				if isExpandedSource {
					opacity = 0.28
					anim = &slotSettleTransition
				} else if isMergeTarget {
					z = 40
				} else if isStackSwiping {
					z = 25
					anim = &slotFollowTransition
				} else if selected {
					z = 10
				}
			}

			return s.Of(
				s.Position(s.Absolute),
				s.Left(sr.X),
				s.Top(sr.Y),
				s.Width(max(float32(0), sr.W)),
				s.Height(max(float32(0), sr.H)),
				s.X(tx),
				s.Y(ty),
				s.Opacity(opacity),
				s.ZIndex(z),
				s.Enter(s.Of(s.Opacity(0), s.Scale(0.86), s.Y(12))),
				s.Exit(s.Of(s.Opacity(0), s.Scale(0.86), s.Y(8))),
				ui.Animate(anim),
			)
		}))

	slotShell.Children(func() {
		// Physical angled back-card layers sit as lower-Z siblings behind the front face card.
		a.renderStackPeekLayers(c, t, id, isDesktop)

		// Front interactive card face.
		slot := ui.Box().
			Style(s.Dynamic(func() s.Attr {
				_ = a.slotsRevSig.Get()
				_ = a.dragSig.Get()
				_ = a.selectedSig.Get()
				_ = a.stackSwipeSig.Get()
				_ = a.stackOverlaySig.Get()
				_ = a.stackExpandedSig.Get()
				radius := a.State.SlotRadius()

				d := a.State.Drag
				isDragging := d.Active() && d.SlotID == id && d.Moved
				isMergeTarget := d.Active() && d.Moved && d.MergeTargetID == id
				isStackSwiping := a.State.StackSwipeSlotID == id && a.State.StackSwipeDY != 0
				isExpandedSource := a.State.StackOverlaySlotID == id && a.State.StackOverlayIsDesktop == isDesktop && a.stackExpandedSig.Get()
				selected := a.State.EditMode && a.State.SelectedSlotID == id
				tiltOn := a.State.StackTiltEnabled

				var ty, rot, rotX, skewX float32
				scale := float32(1)
				opacity := float32(1)
				borderColor := t.BorderCard
				borderW := float32(1)
				shadow := a.restingShadow(t)
				anim := &widgetDropBounceTransition

				if isDragging {
					borderW = 2
					borderColor = t.Accent
					if d.OverDeleteZone {
						borderColor = t.Danger
						scale = 0.86
						opacity = 0.72
					} else if !d.Valid {
						borderColor = t.Danger
					}
					shadow = a.liftedShadow(t, !d.Valid || d.OverDeleteZone)
					anim = &slotFollowTransition

					switch d.Kind {
					case DragMove:
						if tiltOn {
							rot = clampf32(a.State.MoveDragVelX*0.0045, -4.5, 4.5)
							skewX = clampf32(a.State.MoveDragVelX*0.0018, -2.2, 2.2)
						}
						if d.MergeTargetID != "" {
							// Outward glow bloom instead of shrinking inward.
							scale = 1.02
							opacity = 1.0
							shadow = a.mergeGlowShadow(t)
							anim = &slotMicroTransition
						} else {
							scale = 1.035
						}
					default:
						scale = 1.015
					}
				} else if isExpandedSource {
					scale = 1.0
					shadow = a.selectedShadow(t)
					anim = &slotSettleTransition
				} else if isMergeTarget {
					scale = 1.03
					borderW = 2
					borderColor = t.Accent
					shadow = a.mergeGlowShadow(t)
					anim = &slotMicroTransition
				} else if isStackSwiping {
					dy := a.State.StackSwipeDY
					ty = rubberBand(dy, 52)
					if tiltOn {
						rotX = clampf32(-dy*0.14, -11, 11)
						rot = clampf32(a.State.StackSwipeVel*0.0020, -2.8, 2.8)
					}
					// Keep full size with outward light glow while flipping.
					scale = 1.0
					anim = &slotFollowTransition
					shadow = a.selectedShadow(t)
				} else if selected {
					scale = 1.0
					borderW = 2
					borderColor = t.Accent
					shadow = a.selectedShadow(t)
				}

				cursor := s.CursorDefault
				if a.State.EditMode {
					if isDragging && d.Kind == DragMove {
						cursor = s.CursorGrabbing
					} else {
						cursor = s.CursorMove
					}
				} else if sl, ok := a.State.SlotByIDIn(isDesktop, id); ok && sl.IsStack() {
					cursor = s.CursorPointer
				}

				cardBG := t.Panel
				if a.State.WindowMode == WindowModeDesktop && a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
					switch a.State.SurfaceMaterial {
					case tinadecui.SurfaceMaterialFrosted:
						cardBG = t.Panel.Alpha(0.76)
					case tinadecui.SurfaceMaterialLiquidGlass:
						cardBG = t.Panel.Alpha(0.58)
					}
				}

				pad := float32(10)
				if sl, ok := a.State.DisplaySlotIn(isDesktop, id); ok {
					if sl.ActiveItem().IsAnyMarkdownNote() || sl.ActiveItem().IsWhiteboard() {
						pad = 0
					} else {
						lay, _, _ := a.layoutFromContext(c)
						sr := lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
						pad = WidgetCardPad(sr.W, sr.H, false)
					}
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					s.Perspective(950),
					s.Y(ty),
					s.Scale(scale),
					s.Rotate(rot),
					s.RotateX(rotX),
					s.Skew(skewX, 0),
					s.Opacity(opacity),
					s.ZIndex(3),
					s.Radius(radius),
					s.Background(cardBG),
					s.BorderWidth(borderW),
					s.BorderColor(borderColor),
					shadow,
					s.Padding(pad),
					s.Justify(s.SpaceBetween),
					s.Cursor(cursor),
					ui.Animate(anim),
				)
			}))
		tinadecui.ApplySurfaceMaterial(slot, t, tinadecui.SurfaceCard)

		// Mouse wheel scrolling flips cards cleanly inside any stacked slot.
		slot.OnScroll(func(ev ui.ScrollEvent) bool {
			sl, ok := a.State.SlotByIDIn(isDesktop, id)
			if !ok || !sl.IsStack() {
				return false
			}
			if !a.allowWheelFlip("slot-" + id) {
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
			if a.State.StepStack(id, step, true) {
				a.syncAll()
			}
			return true
		})

		a.attachDragHandlers(c, slot, id, DragMove, isDesktop)

		slot.Children(func() {
			// Pure product widget face: zero developer headers, layer badges, pixel readouts,
			// or coordinate labels on desktop cards. Content is ALWAYS visible — scaling only
			// changes its size proportionally to fit even ultra-dense grid cells.
			// Allow interactive widgets (e.g. Markdown note checkboxes) to receive clicks in Browse Mode;
			// non-interactive parts call IgnoreInput(true) so drag/swipe always owns the card.
			ui.Box().
				Style(s.Of(
					s.Grow(1),
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Align(s.Center),
					s.Justify(s.Center),
				)).
				Children(func() {
					// Outer DynamicOn keys STRICTLY on active item ID so the stack-flip
					// Enter/Exit slide animation ONLY runs when flipping layers in a stack —
					// NEVER when typing in a note, toggling settings, resizing, or toggling Edit Mode!
					ui.DynamicOn(func() string {
						_ = a.slotsRevSig.Get()
						sl, ok := a.State.DisplaySlotIn(isDesktop, id)
						if !ok {
							return ""
						}
						it := sl.ActiveItem()
						if it.IsRealWidget() {
							return it.ID + "|real"
						}
						if it.Kind != "" && it.Kind != grid.StackItemKindEmpty {
							return it.ID + "|missing"
						}
						return it.ID + "|placeholder"
					}, func(faceKey string) {
						if faceKey == "" {
							return
						}
						sl, ok := a.State.DisplaySlotIn(isDesktop, id)
						if !ok {
							return
						}
						dir := float32(34)
						if a.State.StackSlideDir < 0 {
							dir = -34
						}
						item := sl.ActiveItem()
						itemID := item.ID
						if !item.IsRealWidget() && item.Kind != "" && item.Kind != grid.StackItemKindEmpty {
							ui.Box().
								Key("face-missing-" + itemID).
								Style(s.Of(
									s.Position(s.Absolute),
									s.Left(0),
									s.Right(0),
									s.Top(0),
									s.Bottom(0),
									s.Align(s.Center),
									s.Justify(s.Center),
								)).
								Children(func() {
									a.renderMissingWidgetCard(t, item)
								})
							return
						}
						if item.IsRealWidget() {
							ui.Box().
								Key("face-" + itemID).
								Style(s.Of(
									s.Position(s.Absolute),
									s.Left(0),
									s.Right(0),
									s.Top(0),
									s.Bottom(0),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Enter(s.Of(s.Opacity(0), s.Y(dir))),
									s.Exit(s.Of(s.Opacity(0), s.Y(-dir))),
									ui.Animate(&stackFaceTransition),
								)).
								Children(func() {
									// Inner DynamicOn refreshes ONLY this slot in place with zero Enter/Exit replay.
									// While typing inline inside a Markdown noticeboard, skip cfgRev updates so the
									// TextArea keeps focus, IME composition, and undo history unbroken!
									ui.DynamicOn(func() string {
										_ = a.slotsRevSig.Get()
										editID := ""
										if a.editingNoteSig != nil {
											editID = a.editingNoteSig.Get()
										}
										lay, _, _ := a.layoutFromContext(c)
										cur, ok := a.State.DisplaySlotIn(isDesktop, id)
										if !ok {
											return ""
										}
										curItem := cur.ActiveItem()
										isInlineEdit := editID != "" && editID == curItem.ID
										cfgRev := 0
										if !isInlineEdit {
											cfgRev = a.slotConfigSig(id).Get()
										}
										sr := lay.SlotRect(cur.Col, cur.Row, cur.ColSpan, cur.RowSpan)
										accent := curItem.ConfigString("accent", "")
										tick := a.widgetRefreshBucket(curItem)
										return fmt.Sprintf("%s|%d|%d|%.0f|%.0f|%v|%v|%d|%s|%d",
											curItem.ID, cur.ColSpan, cur.RowSpan, sr.W, sr.H, a.State.EditMode, isInlineEdit, cfgRev, accent, tick)
									}, func(key string) {
										if key == "" {
											return
										}
										cur, ok := a.State.DisplaySlotIn(isDesktop, id)
										if !ok {
											return
										}
										curItem := cur.ActiveItem()
										lay, _, _ := a.layoutFromContext(c)
										sr := lay.SlotRect(cur.Col, cur.Row, cur.ColSpan, cur.RowSpan)
										pad := WidgetCardPad(sr.W, sr.H, curItem.IsAnyMarkdownNote() || curItem.IsWhiteboard())
										innerW := max(float32(16), sr.W-pad*2)
										innerH := max(float32(16), sr.H-pad*2)
										a.renderWidgetFace(c, t, curItem, cur.ColSpan, cur.RowSpan, innerW, innerH)
									})
								})
							return
						}
						iconSVG := tinadecui.IconLayers
						if item.IsEmpty() {
							iconSVG = tinadecui.IconPlus
						}
						title := item.Label
						if title == "" || item.IsEmpty() {
							title = "空白组件"
						}
						ui.Column().
							Key("face-" + itemID).
							Style(s.Of(
								s.Position(s.Absolute),
								s.Left(0),
								s.Right(0),
								s.Top(0),
								s.Bottom(0),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Gap(6),
								s.Enter(s.Of(s.Opacity(0), s.Y(dir))),
								s.Exit(s.Of(s.Opacity(0), s.Y(-dir))),
								ui.Animate(&stackFaceTransition),
							)).
							Children(func() {
								ui.Box().
									Style(s.Dynamic(func() s.Attr {
										_ = a.selectedSig.Get()
										_ = a.slotsRevSig.Get()
										bg := t.Raised
										borderCol := s.Transparent
										if item.IsEmpty() {
											bg = t.TextPrimary.Alpha(0.03)
											borderCol = t.BorderDefault.Alpha(0.65)
										} else if a.State.EditMode && a.State.SelectedSlotID == id {
											bg = t.Accent.Alpha(0.12)
										}
										return s.Of(
											s.Size(36),
											s.Radius(tinadecui.RadiusControlMD),
											s.Background(bg),
											s.BorderWidth(1),
											s.BorderColor(borderCol),
											s.Align(s.Center),
											s.Justify(s.Center),
											ui.Animate(&slotMicroTransition),
										)
									})).
									Children(func() {
										ui.Icon(iconSVG).Style(s.Dynamic(func() s.Attr {
											_ = a.selectedSig.Get()
											_ = a.slotsRevSig.Get()
											fg := t.TextMuted
											if a.State.EditMode && a.State.SelectedSlotID == id {
												fg = t.Accent
											}
											return s.Of(
												s.Size(17),
												s.TextColor(fg),
												ui.Animate(&slotMicroTransition),
											)
										}))
									})
								ui.Text(title).Style(s.Of(
									s.FontSize(t.Type.Meta),
									s.FontWeight(s.Medium),
									s.TextColor(t.TextMuted),
									s.SingleLine(true),
								))
							})
					})
				})

			// Vertical iOS Smart Stack capsule indicator along the right inner edge.
			a.renderSlotStackDots(c, t, id, isDesktop)

		// Floating "松开叠放" badge sits on top of the DRAGGED card so it is never obscured.
		ui.Show(func() bool {
			_ = a.dragSig.Get()
			d := a.State.Drag
			return d.Active() && d.Moved && d.SlotID == id && d.MergeTargetID != ""
		}, func() {
			ui.Row().
				IgnoreInput(true).
				Style(s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Right(0),
					s.Bottom(-32),
					s.Justify(s.Center),
					s.ZIndex(120),
					s.Enter(s.Of(s.Opacity(0), s.Y(-6), s.Scale(0.92))),
					s.Exit(s.Of(s.Opacity(0), s.Y(-4))),
					ui.Animate(&slotMicroTransition),
				)).
				Children(func() {
					ui.Row().
						Style(s.Of(
							s.Padding(4, 12),
							s.Gap(5),
							s.Radius(tinadecui.RadiusPill),
							s.Background(t.Accent),
							s.Align(s.Center),
							s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.22)}),
						)).
						Children(func() {
							ui.Icon(tinadecui.IconLayers).Style(s.Of(s.Size(12), s.TextColor(t.AccentText)))
							ui.Text("松开叠放").Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.FontWeight(s.Semibold),
								s.TextColor(t.AccentText),
							))
						})
				})
		})

		// Resize handles appear ONLY in Edit Mode on non-locked slots (stacked widgets
		// with 2+ real items strictly prohibit resizing).
		ui.Show(func() bool {
			_ = a.slotsRevSig.Get()
			if !a.State.EditMode {
				return false
			}
			sl, ok := a.State.SlotByIDIn(isDesktop, id)
			return ok && !sl.IsResizeLocked()
		}, func() {
			// Edge handles appear ONLY on free-resize slots; proportional widgets
			// (such as clocks) restrict resizing to the corner grip to preserve aspect ratio.
			ui.Show(func() bool {
				_ = a.slotsRevSig.Get()
				sl, ok := a.State.SlotByIDIn(isDesktop, id)
				return ok && !sl.IsProportional()
			}, func() {
				rightHandle := ui.Box().
					Style(s.Of(
						s.Position(s.Absolute),
						s.Right(0),
						s.Top(16),
						s.Bottom(44),
						s.Width(14),
						s.Cursor(s.CursorResizeEW),
					)).
					Tooltip("拖拽调整宽度")
				a.attachDragHandlers(c, rightHandle, id, DragResizeRight, isDesktop)

				bottomHandle := ui.Box().
					Style(s.Of(
						s.Position(s.Absolute),
						s.Bottom(0),
						s.Left(16),
						s.Right(44),
						s.Height(14),
						s.Cursor(s.CursorResizeNS),
					)).
					Tooltip("拖拽调整高度")
				a.attachDragHandlers(c, bottomHandle, id, DragResizeBottom, isDesktop)
			})

			// Bold rounded 90° L-shaped handle hugging the EXACT card border & corner radius.
			// Uses explicit Absolute Right(0)/Bottom(0) on the SVG so alignment is 0.0px exact.
			cornerHandle := ui.Box().
				Style(s.Dynamic(func() s.Attr {
					_ = a.slotsRevSig.Get()
					_ = a.dragSig.Get()
					_ = a.selectedSig.Get()
					lay, _, _ := a.layoutFromContext(c)
					gripHit := float32(44)
					if sl, ok := a.State.DisplaySlotIn(isDesktop, id); ok {
						sr := lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
						if sr.W > 0 && sr.H > 0 {
							gripHit = clampf32(min(44, min(sr.W*0.36, sr.H*0.36)), 30, 44)
						}
					}
					active := a.State.SelectedSlotID == id ||
						(a.State.Drag.Active() && a.State.Drag.SlotID == id && a.State.Drag.Kind == DragResizeCorner)
					borderW := float32(1)
					strokeW := float32(5.0)
					ink := t.Accent
					op := float32(0)
					if active {
						borderW = 2
						strokeW = 5.8
						op = 1
					}
					_, _, offset := cornerGripSVG(a.State.SlotRadius(), borderW, strokeW)
					return s.Of(
						s.Position(s.Absolute),
						s.Right(offset),
						s.Bottom(offset),
						s.Size(gripHit),
						s.TextColor(ink),
						s.Opacity(op),
						s.ZIndex(40),
						s.Cursor(s.CursorResizeNWSE),
						ui.Animate(&slotMicroTransition),
					)
				})).
				Tooltip("拖拽右下角等比例或自由缩放")
			cornerHandle.Children(func() {
				ui.DynamicOn(func() string {
					_ = a.slotsRevSig.Get()
					_ = a.dragSig.Get()
					_ = a.selectedSig.Get()
					active := a.State.SelectedSlotID == id ||
						(a.State.Drag.Active() && a.State.Drag.SlotID == id && a.State.Drag.Kind == DragResizeCorner)
					borderW := float32(1)
					strokeW := float32(5.0)
					if active {
						borderW = 2
						strokeW = 5.8
					}
					return fmt.Sprintf("%.1f|%.1f|%.1f", a.State.SlotRadius(), borderW, strokeW)
				}, func(string) {
					active := a.State.SelectedSlotID == id ||
						(a.State.Drag.Active() && a.State.Drag.SlotID == id && a.State.Drag.Kind == DragResizeCorner)
					borderW := float32(1)
					strokeW := float32(5.0)
					if active {
						borderW = 2
						strokeW = 5.8
					}
					svg, size, _ := cornerGripSVG(a.State.SlotRadius(), borderW, strokeW)
					ui.Icon(svg).
						IgnoreInput(true).
						Style(s.Of(
							s.Position(s.Absolute),
							s.Right(0),
							s.Bottom(0),
							s.Size(size),
						))
				})
			})
			a.attachDragHandlers(c, cornerHandle, id, DragResizeCorner, isDesktop)
		})
	})
	})
}

// renderStackPeekLayers renders EVERY card in a stacked slot keyed by item.ID
// so flipping physically shuffles the real cards forward & back around the deck
// instead of twitching static background boxes in place.
func (a *App) renderStackPeekLayers(c *ui.Context, t tinadecui.Tokens, id string, isDesktop bool) {
	ui.DynamicOn(func() string {
		_ = a.slotsRevSig.Get()
		sl, ok := a.State.SlotByIDIn(isDesktop, id)
		if !ok || !sl.IsStack() {
			return "single"
		}
		items := sl.EffectiveItems()
		ids := make([]string, len(items))
		for i, it := range items {
			ids[i] = it.ID
		}
		return sl.ID + "|" + strings.Join(ids, ",")
	}, func(key string) {
		if key == "single" {
			return
		}
		sl, ok := a.State.SlotByIDIn(isDesktop, id)
		if !ok || !sl.IsStack() {
			return
		}
		for _, item := range sl.EffectiveItems() {
			itemID := item.ID
			itemLabel := item.Label
			isReal := item.IsRealWidget()
			ui.Box().
				Key("deck-" + itemID).
				IgnoreInput(true).
				Style(s.Dynamic(func() s.Attr {
					_ = a.slotsRevSig.Get()
					_ = a.stackSwipeSig.Get()
					_ = a.stackOverlaySig.Get()
					_ = a.stackExpandedSig.Get()
					cur, ok := a.State.SlotByIDIn(isDesktop, id)
					if !ok || !cur.IsStack() {
						return s.Of(s.Position(s.Absolute), s.Opacity(0))
					}
					items := cur.EffectiveItems()
					n := len(items)
					idx := -1
					for i, it := range items {
						if it.ID == itemID {
							idx = i
							break
						}
					}
					if idx < 0 {
						return s.Of(s.Position(s.Absolute), s.Opacity(0))
					}
					active := cur.ClampedActiveIndex()
					// Cyclic deck depth: 0 = front active card, 1 = next card right behind, 2 = further back, etc.
					depth := (idx - active + n) % n
					tiltOn := a.State.StackTiltEnabled
					expandedHide := a.State.StackOverlaySlotID == id && a.State.StackOverlayIsDesktop == isDesktop && a.stackExpandedSig.Get()

					var tilt, shiftX, liftY, op float32
					scale := float32(1)
					z := 2
					if depth == 0 {
						// Active card glides smoothly to the upright front position (front interactive face paints on top at ZIndex 3).
						tilt = 0
						shiftX = 0
						liftY = 0
						scale = 1.0
						op = 0.0
						z = 2
					} else if depth == 1 {
						op = 0.94
						z = 2
						liftY = -7
						scale = 0.985
						if tiltOn {
							tilt = cardDeskTilt(itemID, 1)
							shiftX = cardDeskShiftX(itemID, 1)
						} else {
							liftY = -6
							scale = 0.96
						}
					} else if depth == 2 {
						op = 0.74
						z = 1
						liftY = -12
						scale = 0.96
						if tiltOn {
							tilt = cardDeskTilt(itemID, 2)
							shiftX = cardDeskShiftX(itemID, 2)
						} else {
							liftY = -11
							scale = 0.92
						}
					} else {
						// Deeper cards rest tucked smoothly behind depth 2 so incoming/outgoing cards glide cleanly.
						op = 0.0
						z = 0
						liftY = -15
						scale = 0.94
						if tiltOn {
							tilt = cardDeskTilt(itemID, 2) * 1.1
							shiftX = cardDeskShiftX(itemID, 2)
						}
					}

					if expandedHide {
						op = 0
					}

					// Live fan-out response while pulling this stack vertically.
					anim := &stackDeckTransition
					if a.State.StackSwipeSlotID == id && a.State.StackSwipeDY != 0 && depth > 0 {
						pull := clampf32(float32(math.Abs(float64(a.State.StackSwipeDY)))/80, 0, 1)
						if tiltOn {
							tilt *= 1.0 + pull*0.55
						}
						liftY -= pull * float32(min(depth, 2)) * 5.0
						anim = &slotFollowTransition
					}

					bg := t.Raised
					if t.Dark {
						bg = t.Panel.Alpha(0.86)
					}
					shadow := s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.09)}
					if t.Dark {
						shadow = s.BoxShadow{X: 0, Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, 0.36)}
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Left(0),
						s.Right(0),
						s.Top(0),
						s.Bottom(0),
						s.ZIndex(z),
						s.X(shiftX),
						s.Y(liftY),
						s.Scale(scale),
						s.Rotate(tilt),
						s.Radius(a.State.SlotRadius()),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(t.BorderDefault.Alpha(0.85)),
						s.Shadow(shadow),
						s.Opacity(op),
						s.Padding(tinadecui.Space(2)+2, tinadecui.Space(3)),
						s.Enter(s.Of(s.Opacity(0), s.Y(6), s.Rotate(0))),
						s.Exit(s.Of(s.Opacity(0), s.Y(6), s.Rotate(0))),
						ui.Animate(anim),
					)
				})).
				Children(func() {
					if isReal {
						return
					}
					// Subtle top label edge for placeholder stacks so each card visibly trades places.
					ui.Text(itemLabel).Style(s.Of(
						s.FontSize(10),
						s.FontWeight(s.Medium),
						s.TextColor(t.TextMuted.Alpha(0.55)),
						s.SingleLine(true),
					))
				})
		}
	})
}

// renderSlotStackDots renders the sleek vertical capsule page indicator inside stacked slots.
func (a *App) renderSlotStackDots(c *ui.Context, t tinadecui.Tokens, id string, isDesktop bool) {
	ui.DynamicOn(func() string {
		_ = a.slotsRevSig.Get()
		sl, ok := a.State.SlotByIDIn(isDesktop, id)
		if !ok || !sl.IsStack() {
			return "single"
		}
		return fmt.Sprintf("%d-%d", sl.StackCount(), sl.ClampedActiveIndex())
	}, func(stateKey string) {
		if stateKey == "single" {
			return
		}
		sl, ok := a.State.SlotByIDIn(isDesktop, id)
		if !ok || !sl.IsStack() {
			return
		}
		count := sl.StackCount()
		active := sl.ClampedActiveIndex()
		ui.Column().
			Style(s.Of(
				s.Position(s.Absolute),
				s.Right(8),
				s.Top(36),
				s.Bottom(36),
				s.Justify(s.Center),
				s.Align(s.Center),
				s.Gap(4),
				s.ZIndex(30),
			)).
			Children(func() {
				for i := 0; i < count; i++ {
					idx := i
					h := float32(5)
					col := t.TextMuted.Alpha(0.38)
					if idx == active {
						h = 14
						col = t.Accent
					}
					ui.Box().
						Style(s.Of(
							s.Width(5),
							s.Height(h),
							s.Radius(3),
							s.Background(col),
							s.Cursor(s.CursorPointer),
							ui.Animate(&slotMicroTransition),
						)).
						OnClick(func() {
							if a.State.SetStackIndex(id, idx) {
								a.syncAll()
							}
						})
				}
			})
	})
}

// attachDragHandlers binds BOTH mouse/pen (OnPointer) and direct touchscreen
// finger gestures (OnTouch). In Browse Mode on stacked slots, tapping launches
// the hero-origin Stack Expansion and vertical swipe uses velocity+acceleration physics.
func (a *App) attachDragHandlers(c *ui.Context, el ui.Element, slotID string, kind DragKind, isDesktop bool) {
	var browseSwipeTouchID uint64
	var browseDownX, browseDownY float32
	var browsePressed bool
	var browseAxis int // 0 undecided, 1 vertical stack swipe, 2 horizontal page swipe

	clearBrowseSwipe := func() {
		if a.State.StackSwipeSlotID == slotID {
			a.State.StackSwipeSlotID = ""
			a.State.StackSwipeDY = 0
			a.State.StackSwipeVel = 0
			a.bumpStackSwipe()
		}
		a.desktopSwipeTracker.Clear()
	}

	el.OnPointer(func(ev ui.PointerEvent) {
		if a.State.Drag.TouchID != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if !a.State.EditMode {
				if a.editingNoteItemID != "" {
					if sl, ok := a.State.SlotByID(slotID); ok && sl.ActiveItem().ID == a.editingNoteItemID {
						return
					}
				}
				browsePressed = true
				browseAxis = 0
				browseDownX, browseDownY = ev.Window.X, ev.Window.Y
				a.desktopSwipeTracker.Reset(ev.Window.Y)
				if isDesktop && kind == DragMove {
					a.desktopPageTracker.Reset(ev.Window.X)
				}
				return
			}
			a.selectSlotLive(slotID)
			a.hideSelectedPopover()
			sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
			if !ok {
				return
			}
			a.moveTracker.Reset(ev.Window.X)
			a.State.MoveDragVelX = 0
			a.State.Drag = DragState{
				Kind:      kind,
				SlotID:    slotID,
				IsDesktop: isDesktop,
				Orig:      sl,
				Preview:   sl,
				Valid:     true,
				StartWinX: ev.Window.X,
				StartWinY: ev.Window.Y,
				CurWinY:   ev.Window.Y,
			}
			a.bumpDrag()
		case ui.PointerMove:
			if !a.State.EditMode && browsePressed {
				dy := ev.Window.Y - browseDownY
				dx := ev.Window.X - browseDownX
				if browseAxis == 0 && isDesktop && kind == DragMove {
					if math.Abs(float64(dx)) > 6 && math.Abs(float64(dx)) > math.Abs(float64(dy)) {
						browseAxis = 2
						a.State.DesktopPageDragging = true
					} else if math.Abs(float64(dy)) > 6 && math.Abs(float64(dy)) >= math.Abs(float64(dx)) {
						browseAxis = 1
					}
				}
				if browseAxis == 2 {
					a.moveDesktopPageSwipe(ev.Window.X, dx)
					return
				}
				a.desktopSwipeTracker.Add(ev.Window.Y)
				if sl, ok := a.State.SlotByID(slotID); ok && sl.IsStack() && kind == DragMove {
					if math.Abs(float64(dy)) > 3 && math.Abs(float64(dy)) >= math.Abs(float64(dx)) {
						a.State.StackSwipeSlotID = slotID
						a.State.StackSwipeDY = dy
						a.State.StackSwipeVel = a.desktopSwipeTracker.Velocity()
						a.bumpStackSwipe()
					}
				}
				return
			}
			if !a.State.Drag.Active() || a.State.Drag.TouchID != 0 || a.State.Drag.SlotID != slotID || a.State.Drag.Kind != kind {
				return
			}
			a.moveTracker.Add(ev.Window.X)
			a.State.MoveDragVelX = a.moveTracker.Velocity()
			dx := ev.Window.X - a.State.Drag.StartWinX
			dy := ev.Window.Y - a.State.Drag.StartWinY
			a.State.Drag.CurWinY = ev.Window.Y
			cw, ch := a.canvasSizeFor(c, isDesktop)
			if a.State.UpdateDrag(dx, dy, cw, ch) {
				a.bumpDrag()
			}
			if isDesktop {
				a.updateDesktopEdgeTurn(ev.Window.X, cw)
			}
		case ui.PointerRelease:
			if !a.State.EditMode && browsePressed {
				browsePressed = false
				axis := browseAxis
				browseAxis = 0
				if axis == 2 {
					clearBrowseSwipe()
					a.finishDesktopPageSwipe()
					return
				}
				a.desktopSwipeTracker.Add(ev.Window.Y)
				dx := ev.Window.X - browseDownX
				dy := ev.Window.Y - browseDownY
				decision := a.desktopSwipeTracker.Resolve(30, 310, 1900, 1)
				clearBrowseSwipe()
				if sl, ok := a.State.SlotByIDIn(isDesktop, slotID); ok && sl.IsStack() && kind == DragMove {
					if decision.Steps != 0 && math.Abs(float64(dy)) >= math.Abs(float64(dx))*0.8 {
						a.State.StepStack(slotID, decision.Steps, true)
						a.syncAll()
					} else if math.Abs(float64(dx)) < 8 && math.Abs(float64(dy)) < 8 {
						a.openStackOverlayAnimated(c, slotID, isDesktop)
					}
				}
				return
			}
			if a.State.Drag.Active() && a.State.Drag.TouchID == 0 && a.State.Drag.SlotID == slotID && a.State.Drag.Kind == kind {
				if isDesktop && a.State.DesktopEdgeTurnDir != 0 && a.State.Drag.Moved && a.State.Drag.Kind == DragMove && !a.State.Drag.OverDeleteZone {
					a.State.MoveDragToPage(a.State.ActivePage() + a.State.DesktopEdgeTurnDir)
				}
				a.clearDesktopEdgeTurn()
				moved := a.State.Drag.Moved
				a.State.MoveDragVelX = 0
				a.moveTracker.Clear()
				changed := a.State.CommitDrag()
				if changed || a.State.ToastMessage != "" {
					a.bumpPages()
					a.syncAll()
				} else {
					a.bumpDrag()
				}
				if !moved && a.State.SelectedSlotID == slotID {
					a.scheduleSelectedPopover(c, slotID)
				}
			}
		case ui.PointerCancel:
			browsePressed = false
			if browseAxis == 2 {
				browseAxis = 0
				a.cancelDesktopPageSwipe()
			}
			browseAxis = 0
			clearBrowseSwipe()
			if a.State.Drag.Active() && a.State.Drag.TouchID == 0 && a.State.Drag.SlotID == slotID && a.State.Drag.Kind == kind {
				if isDesktop && a.State.DesktopEdgeTurnDir != 0 && a.State.Drag.Moved && a.State.Drag.Kind == DragMove && !a.State.Drag.OverDeleteZone {
					a.State.MoveDragToPage(a.State.ActivePage() + a.State.DesktopEdgeTurnDir)
				}
				a.clearDesktopEdgeTurn()
				a.State.MoveDragVelX = 0
				a.moveTracker.Clear()
				a.State.CancelDrag()
				a.bumpDrag()
			}
		}
	})

	el.OnTouch(func(ev ui.Touch) {
		if a.State.Drag.Active() && a.State.Drag.TouchID == 0 {
			return
		}
		switch ev.Phase {
		case ui.TouchBegan:
			if a.State.Drag.TouchID != 0 || browseSwipeTouchID != 0 {
				return
			}
			if !a.State.EditMode {
				browseSwipeTouchID = ev.ID
				browseAxis = 0
				a.desktopSwipeTracker.Reset(0)
				if isDesktop && kind == DragMove {
					a.desktopPageTracker.Reset(0)
				}
				return
			}
			a.selectSlotLive(slotID)
			a.hideSelectedPopover()
			sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
			if !ok {
				return
			}
			b := el.Bounds()
			startWinY := b.Y + ev.StartY
			a.moveTracker.Reset(0)
			a.State.MoveDragVelX = 0
			a.State.Drag = DragState{
				Kind:      kind,
				SlotID:    slotID,
				IsDesktop: isDesktop,
				TouchID:   ev.ID,
				Orig:      sl,
				Preview:   sl,
				Valid:     true,
				StartWinY: startWinY,
				CurWinY:   startWinY,
			}
			a.bumpDrag()
		case ui.TouchMoved:
			if !a.State.EditMode && browseSwipeTouchID == ev.ID {
				dx := ev.X - ev.StartX
				dy := ev.Y - ev.StartY
				if browseAxis == 0 && isDesktop && kind == DragMove {
					if math.Abs(float64(dx)) > 6 && math.Abs(float64(dx)) > math.Abs(float64(dy)) {
						browseAxis = 2
						a.State.DesktopPageDragging = true
					} else if math.Abs(float64(dy)) > 6 && math.Abs(float64(dy)) >= math.Abs(float64(dx)) {
						browseAxis = 1
					}
				}
				if browseAxis == 2 {
					a.moveDesktopPageSwipe(dx, dx)
					return
				}
				a.desktopSwipeTracker.Add(dy)
				if sl, ok := a.State.SlotByID(slotID); ok && sl.IsStack() && kind == DragMove {
					a.State.StackSwipeSlotID = slotID
					a.State.StackSwipeDY = dy
					a.State.StackSwipeVel = a.desktopSwipeTracker.Velocity()
					a.bumpStackSwipe()
				}
				return
			}
			if !a.State.Drag.Active() || a.State.Drag.TouchID != ev.ID || a.State.Drag.SlotID != slotID || a.State.Drag.Kind != kind {
				return
			}
			dx := ev.X - ev.StartX
			dy := ev.Y - ev.StartY
			a.moveTracker.Add(dx)
			a.State.MoveDragVelX = a.moveTracker.Velocity()
			a.State.Drag.CurWinY = a.State.Drag.StartWinY + dy
			cw, ch := a.canvasSizeFor(c, isDesktop)
			if a.State.UpdateDrag(dx, dy, cw, ch) {
				a.bumpDrag()
			}
			if isDesktop {
				b := el.Bounds()
				a.updateDesktopEdgeTurn(b.X+ev.X, cw)
			}
		case ui.TouchEnded:
			if !a.State.EditMode && browseSwipeTouchID == ev.ID {
				browseSwipeTouchID = 0
				axis := browseAxis
				browseAxis = 0
				if axis == 2 {
					clearBrowseSwipe()
					a.finishDesktopPageSwipe()
					return
				}
				dx := ev.X - ev.StartX
				dy := ev.Y - ev.StartY
				a.desktopSwipeTracker.Add(dy)
				decision := a.desktopSwipeTracker.Resolve(28, 300, 1850, 1)
				clearBrowseSwipe()
				if sl, ok := a.State.SlotByIDIn(isDesktop, slotID); ok && sl.IsStack() && kind == DragMove {
					if decision.Steps != 0 && math.Abs(float64(dy)) >= math.Abs(float64(dx))*0.75 {
						a.State.StepStack(slotID, decision.Steps, true)
						a.syncAll()
					} else if math.Abs(float64(dx)) < 8 && math.Abs(float64(dy)) < 8 {
						a.openStackOverlayAnimated(c, slotID, isDesktop)
					}
				}
				return
			}
			if !a.State.Drag.Active() || a.State.Drag.TouchID != ev.ID || a.State.Drag.SlotID != slotID || a.State.Drag.Kind != kind {
				return
			}
			if isDesktop && a.State.DesktopEdgeTurnDir != 0 && a.State.Drag.Moved && a.State.Drag.Kind == DragMove && !a.State.Drag.OverDeleteZone {
				a.State.MoveDragToPage(a.State.ActivePage() + a.State.DesktopEdgeTurnDir)
			}
			a.clearDesktopEdgeTurn()
			moved := a.State.Drag.Moved
			a.State.MoveDragVelX = 0
			a.moveTracker.Clear()
			changed := a.State.CommitDrag()
			if changed || a.State.ToastMessage != "" {
				a.bumpPages()
				a.syncAll()
			} else {
				a.bumpDrag()
			}
			if !moved && a.State.SelectedSlotID == slotID {
				a.scheduleSelectedPopover(c, slotID)
			}
		case ui.TouchCanceled:
			if browseSwipeTouchID == ev.ID {
				browseSwipeTouchID = 0
				if browseAxis == 2 {
					a.cancelDesktopPageSwipe()
				}
				browseAxis = 0
				clearBrowseSwipe()
			}
			if a.State.Drag.Active() && a.State.Drag.TouchID == ev.ID {
				a.clearDesktopEdgeTurn()
				a.State.MoveDragVelX = 0
				a.moveTracker.Clear()
				a.State.CancelDrag()
				a.bumpDrag()
			}
		}
	})
}
