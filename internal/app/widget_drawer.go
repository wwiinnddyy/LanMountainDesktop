package app

import (
	"fmt"
	"math"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// Height of the drawer rim kept visible above the Dock reserve line when a
	// widget is pulled out and the drawer slides down to cover the Dock cleanly.
	drawerPeekHeight float32 = 58
)

var (
	// Phone-OS spring for the bottom Widget Gallery drawer rising, covering the
	// Dock during drag, springing back on drop, and sliding away on close.
	drawerSheetTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12},
			Oklab:  true,
		},
		Colors:  true,
		Opacity: true,
		Pose:    true,
		Radius:  true,
		Shadow:  true,
	}

	// Buoyant drop-in spring when a widget lands onto the desktop grid.
	widgetDropBounceAnim = ui.Animation{
		Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.22},
		Oklab:  true,
	}
	widgetDropBounceTransition = ui.Transition{
		Animation: widgetDropBounceAnim,
		Colors:    true,
		Opacity:   true,
		Radius:    true,
		Shadow:    true,
		Pose:      true,
		Position:  true,
		Size:      true,
	}
)

func (a *App) widgetDrawerMetrics(c *ui.Context) (left, width, height, topY, bottomInset float32) {
	lay, cw, ch := a.layoutFromContext(c)
	barH := a.State.StatusBarHeight()
	winH := ch + barH + a.State.DockReserveHeight()
	if winH <= 0 {
		winH = 800
	}
	bottomInset = a.State.DockReserveHeight() + 8
	height = winH * 0.50
	if height < 384 {
		height = 384
	}
	if height > 438 {
		height = 438
	}
	if maxH := winH - bottomInset - barH - 36; maxH > 260 && height > maxH {
		height = maxH
	}
	left = lay.OriginX
	width = lay.GridW
	if width <= 0 && cw > 32 {
		left = 16
		width = cw - 32
	}
	topY = winH - bottomInset - height
	return left, width, height, topY, bottomInset
}

// renderWidgetDrawer renders the in-desktop translucent floating Widget Gallery
// sheet anchored above the Dock (iOS / HarmonyOS / HyperOS style).
//
// IMPORTANT touch geometry invariant:
// mygo/ui inverse-transforms Touch.X / Touch.Y by the listening element's pose
// and all of its ancestors' poses. Therefore sheetFrame and every ancestor of
// the draggable hitBox stay strictly un-translated and un-scaled (ty=0, scale=1),
// while the visual sheet chrome slides smoothly down when a widget is pulled out.
// That guarantees 0.0 px finger-to-ghost drift throughout the entire pull.
func (a *App) renderWidgetDrawer(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		_ = a.widgetDrawerSig.Get()
		_ = a.slotsRevSig.Get()
		return a.State.WidgetDrawerOpen && (a.State.EditMode || a.State.WidgetDrawerClosing)
	}, func() {
		// Subtle desktop backdrop tap catcher (stops above the Dock so the Dock
		// stays bright & clickable while the drawer rests open above it).
		backdrop := ui.Box().
			Style(s.Dynamic(func() s.Attr {
				expanded := a.widgetDrawerExpandedSig.Get()
				_ = a.widgetPullSig.Get()
				_ = a.dockSig.Get()
				_ = c.Size().Get()
				_, _, _, _, bottomInset := a.widgetDrawerMetrics(c)
				op := float32(0.18)
				if !expanded || (a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut) {
					op = 0
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Top(0),
					s.Right(0),
					s.Bottom(bottomInset),
					s.Background(s.RGBA(0, 0, 0, op)),
					s.ZIndex(140),
					s.Enter(s.Of(s.Opacity(0))),
					ui.Animate(&drawerSheetTransition),
				)
			})).
			OnClick(func() {
				if !a.State.WidgetPull.Active && !a.State.WidgetDrawerClosing {
					a.closeWidgetDrawerAnimated(c)
				}
			})
		_ = backdrop

		baseSheetBG := t.Panel.Alpha(0.92)
		coverSheetBG := t.Panel.Alpha(0.98)
		if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
			baseSheetBG = t.Panel.Alpha(0.76)
			coverSheetBG = t.Panel.Alpha(0.94)
		}
		shadowAlpha := float32(0.16)
		if t.Dark {
			shadowAlpha = 0.42
		}

		// Stationary layout frame WITHOUT Overflow(Clip):
		// - Keeps OnTouch coordinates inside hitBox strictly 1:1 with zero unpose drift.
		// - Allows sheetChrome to slide smoothly PAST bottomInset to cover the Dock
		//   cleanly all the way to the window bottom edge during a widget drag!
		// - When resting open (not dragging), sheetFrame stops above the Dock so the
		//   Dock remains completely unobstructed and clickable.
		sheetFrame := ui.Box().
			Style(s.Dynamic(func() s.Attr {
				_ = a.dockSig.Get()
				_ = c.Size().Get()
				left, width, height, _, bottomInset := a.widgetDrawerMetrics(c)
				return s.Of(
					s.Position(s.Absolute),
					s.Left(left),
					s.Bottom(bottomInset),
					s.Width(width),
					s.Height(height),
					s.ZIndex(150),
				)
			}))

		sheetFrame.Children(func() {
			// Animated visual backdrop/panel:
			// - Enters/exits cleanly from below the window bottom edge.
			// - Rests right above the Dock when open.
			// - Slides down over the Dock (extending past bottom:0) when pulling a widget,
			//   so there is never a hollow transparent gap or sharp mid-air cutoff.
			sheetChrome := ui.Box().
				IgnoreInput(true).
				Style(s.Dynamic(func() s.Attr {
					expanded := a.widgetDrawerExpandedSig.Get()
					_ = a.widgetPullSig.Get()
					_ = a.dockSig.Get()
					_ = c.Size().Get()
					_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
					offY := height + bottomInset + 48
					ty := float32(0)
					op := float32(1)
					sc := float32(1)
					bg := baseSheetBG
					shY := float32(12)
					shBlur := float32(40)
					if !expanded {
						ty = offY
						op = 1
						sc = 0.99
					} else if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
						ty = height - drawerPeekHeight
						op = 1
						sc = 1
						bg = coverSheetBG
						shY = -6
						shBlur = 32
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Left(0),
						s.Top(0),
						s.Right(0),
						s.Bottom(0),
						s.Y(ty),
						s.Opacity(op),
						s.Scale(sc),
						s.Radius(22),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(t.BorderCard),
						s.Shadow(s.BoxShadow{Y: shY, Blur: shBlur, Spread: -4, Color: s.RGBA(0, 0, 0, shadowAlpha)}),
						s.ZIndex(0),
						s.Enter(s.Of(s.Y(offY), s.Opacity(1), s.Scale(0.99))),
						ui.Animate(&drawerSheetTransition),
					)
				}))
			tinadecui.ApplySurfaceMaterial(sheetChrome, t, tinadecui.SurfaceFloating)

			// Content layout stays stationary for exact touch coordinates; individual
			// visual chrome elements animate in/out/down with drawerSheetTransition.
			ui.Column().
				Style(s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					s.Padding(12, 18, 16, 18),
					s.Gap(tinadecui.Space(3)),
					s.ZIndex(1),
				)).
				Children(func() {
					// Grab handle + Header enter/exit with the sheet and slide down to sit
					// right on the peeking rim above the covered Dock when pulling out.
					ui.Column().
						Style(s.Dynamic(func() s.Attr {
							expanded := a.widgetDrawerExpandedSig.Get()
							_ = a.widgetPullSig.Get()
							_ = a.dockSig.Get()
							_ = c.Size().Get()
							_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
							offY := height + bottomInset + 48
							ty := float32(0)
							op := float32(1)
							if !expanded {
								ty = offY
								op = 1
							} else if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
								ty = height - drawerPeekHeight
								op = 1
							}
							return s.Of(
								s.Width(s.Fill),
								s.Gap(tinadecui.Space(3)),
								s.Y(ty),
								s.Opacity(op),
								s.Enter(s.Of(s.Y(offY), s.Opacity(1))),
								ui.Animate(&drawerSheetTransition),
							)
						})).
						Children(func() {
							// Subtle center grab handle pill.
							ui.Row().
								IgnoreInput(true).
								Style(s.Of(s.Width(s.Fill), s.Justify(s.Center))).
								Children(func() {
									ui.Box().Style(s.Of(
										s.Width(38),
										s.Height(4),
										s.Radius(2),
										s.Background(t.TextMuted.Alpha(0.35)),
									))
								})

							// Pre-group registered widgets into visible non-empty category sections
							// so top category pills and scroll offsets always stay 1:1 aligned.
							type drawerCatSection struct {
								id    string
								label string
								icon  *ui.SVG
								specs []WidgetSpec
							}
							allSpecs := a.widgetRegistry().List()
							catMetas := widgetCategories()
							var sections []drawerCatSection
							for _, m := range catMetas {
								sec := drawerCatSection{
									id:    m.ID,
									label: i18n.T(m.LabelKey),
									icon:  m.Icon,
								}
								for _, sp := range allSpecs {
									if normalizePluginCategory(sp.Category) == m.ID {
										sec.specs = append(sec.specs, sp)
									}
								}
								if len(sec.specs) > 0 {
									sections = append(sections, sec)
								}
							}

							// Header: title + scrollable category pills + hint + close button.
							ui.Row().
								Style(s.Of(
									s.Width(s.Fill),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(tinadecui.Space(2)),
								)).
								Children(func() {
									ui.Row().
										Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)+2), s.Grow(1), s.MinWidth(0))).
										Children(func() {
											ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
												ui.Icon(tinadecui.IconSparkles).Style(s.Of(s.Size(16), s.TextColor(t.TextPrimary)))
												ui.Text(i18n.T("dock.widgets")).Style(s.Of(
													s.FontSize(t.Type.Section),
													s.FontWeight(s.Semibold),
													s.TextColor(t.TextPrimary),
													s.SingleLine(true),
												))
											})
											ui.DynamicOn(func() string {
												_ = a.widgetDrawerSig.Get()
												return a.State.WidgetDrawerCat
											}, func(cat string) {
												if (cat == "" || cat == WidgetCatAll) && len(sections) > 0 {
													cat = sections[0].id
												}
												ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Overflow(s.ScrollX))).Children(func() {
													for idx, sec := range sections {
														opt := sec
														scrollIdx := idx
														renderIconPill(c, opt.icon, opt.label, cat == opt.id, func() {
															a.State.WidgetDrawerCat = opt.id
															if a.drawerScroll != nil {
																a.drawerScroll.ScrollTo(0, float32(scrollIdx)*306, drawerSheetTransition.Animation)
															}
															a.bumpWidgetDrawer()
														})
													}
												})
											})
										})

									ui.Row().
										Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)), s.NoShrink(true))).
										Children(func() {
											ui.Text(func() string {
												_ = a.widgetPullSig.Get()
												if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
													return "拖回此处取消"
												}
												return "上下滑换分类 · 左右滑换组件"
											}).Style(s.Of(
												s.FontSize(t.Type.Meta),
												s.TextColor(t.TextMuted),
												s.SingleLine(true),
											))
											tinadecui.ButtonWith(c, "", tinadecui.ButtonOptions{
												Variant: tinadecui.ButtonGhost,
												Size:    tinadecui.SizeSM,
												Icon:    tinadecui.IconClose,
												Tooltip: "收起组件库",
												OnClick: func() {
													a.closeWidgetDrawerAnimated(c)
												},
											})
										})
								})
						})

					// 2D bidirectional gallery:
					// - Vertical scroll (ScrollY) switches between widget categories.
					// - Horizontal scroll (ScrollX) inside each category browses its widgets.
					// Both scroll containers remain un-transformed for 0.0 px touch pull tracking.
					type drawerCatSection struct {
						id    string
						label string
						icon  *ui.SVG
						specs []WidgetSpec
					}
					allSpecs := a.widgetRegistry().List()
					var sections []drawerCatSection
					for _, m := range widgetCategories() {
						sec := drawerCatSection{
							id:    m.ID,
							label: i18n.T(m.LabelKey),
							icon:  m.Icon,
						}
						for _, sp := range allSpecs {
							if normalizePluginCategory(sp.Category) == m.ID {
								sec.specs = append(sec.specs, sp)
							}
						}
						if len(sec.specs) > 0 {
							sections = append(sections, sec)
						}
					}

					scrollCol := ui.ScrollView().
						Style(s.Of(
							s.Grow(1),
							s.Width(s.Fill),
							s.MinHeight(0),
						))
					if a.drawerScroll != nil {
						scrollCol.TrackScroll(a.drawerScroll)
					}
					scrollCol.Children(func() {
						ui.Column().
							Style(s.Of(
								s.Width(s.Fill),
								s.Gap(18),
								s.Padding(0, 0, 12, 0),
							)).
							Children(func() {
								for _, sec := range sections {
									if len(sec.specs) == 0 {
										continue
									}
									section := sec
									ui.Column().
										Key("drawer-sec-" + section.id).
										Style(s.Of(
											s.Width(s.Fill),
											s.Shrink(0),
											s.Gap(8),
										)).
										Children(func() {
											// Category header slides with the sheet on open/close and fades out on pull.
											ui.Row().
												IgnoreInput(true).
												Style(s.Dynamic(func() s.Attr {
													expanded := a.widgetDrawerExpandedSig.Get()
													_ = a.widgetPullSig.Get()
													_ = a.dockSig.Get()
													_ = c.Size().Get()
													_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
													offY := height + bottomInset + 48
													ty := float32(0)
													op := float32(1)
													if !expanded {
														ty = offY
														op = 1
													} else if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
														ty = offY
														op = 0
													}
													return s.Of(
														s.Width(s.Fill),
														s.Height(24),
														s.Align(s.Center),
														s.Justify(s.SpaceBetween),
														s.Y(ty),
														s.Opacity(op),
														s.Enter(s.Of(s.Y(offY), s.Opacity(1))),
														ui.Animate(&drawerSheetTransition),
													)
												})).
												Children(func() {
													ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6))).Children(func() {
														ui.Icon(section.icon).Style(s.Of(s.Size(14), s.TextColor(t.TextSecondary)))
														ui.Text(section.label).Style(s.Of(
															s.FontSize(t.Type.Compact),
															s.FontWeight(s.Semibold),
															s.TextColor(t.TextPrimary),
															s.SingleLine(true),
														))
														tinadecui.Badge(c, fmt.Sprintf("%d 款", len(section.specs)), tinadecui.ToneNeutral)
													})
													if len(section.specs) > 1 {
														ui.Text("← 左右滑动浏览 →").Style(s.Of(
															s.FontSize(11),
															s.TextColor(t.TextMuted.Alpha(0.75)),
															s.SingleLine(true),
														))
													}
												})

											// Horizontal scrollable widget row inside this category.
											ui.Row().
												Style(s.Of(
													s.Width(s.Fill),
													s.Height(256),
													s.Shrink(0),
													s.Gap(tinadecui.Space(3)),
													s.Align(s.Stretch),
													s.Overflow(s.ScrollX),
												)).
												Children(func() {
													for _, sp := range section.specs {
														a.renderDrawerWidgetCard(c, t, sp, isDesktop)
													}
												})
										})
								}
							})
					})
				})
		})
	})
}

func (a *App) renderDrawerWidgetCard(c *ui.Context, t tinadecui.Tokens, spec WidgetSpec, isDesktop bool) {
	cardW := float32(396)
	stageBG := t.Raised.Alpha(0.55)
	if t.Dark {
		stageBG = s.RGBA(255, 255, 255, 0.035)
	}

	// Card container stays un-transformed so preview hitBox never gets unpose offset;
	// cardBgChrome, header, and pills slide smoothly down when a widget is pulled out.
	cardRoot := ui.Box().
		Key("drawer-card-" + spec.ID).
		Style(s.Of(
			s.Width(cardW),
			s.Height(s.Fill),
			s.Shrink(0),
		))

	cardRoot.Children(func() {
		// Animated card shell background/border.
		ui.Box().
			IgnoreInput(true).
			Style(s.Dynamic(func() s.Attr {
				expanded := a.widgetDrawerExpandedSig.Get()
				_ = a.widgetPullSig.Get()
				_ = a.dockSig.Get()
				_ = c.Size().Get()
				_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
				offY := height + bottomInset + 48
				ty := float32(0)
				op := float32(1)
				if !expanded {
					ty = offY
					op = 1
				} else if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
					ty = offY
					op = 0
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(0),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					s.Y(ty),
					s.Opacity(op),
					s.Radius(tinadecui.RadiusIsland+2),
					s.Background(stageBG),
					s.BorderWidth(1),
					s.BorderColor(t.BorderDefault.Alpha(0.45)),
					s.ZIndex(0),
					s.Enter(s.Of(s.Y(offY), s.Opacity(1))),
					ui.Animate(&drawerSheetTransition),
				)
			}))

		ui.Column().
			Style(s.Of(
				s.Position(s.Absolute),
				s.Left(0),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Padding(tinadecui.Space(3)),
				s.Gap(tinadecui.Space(2)),
				s.ZIndex(1),
			)).
			Children(func() {
				// Card top row: icon + name + quick 1-click button (slides out on pull).
				ui.Row().
					Style(s.Dynamic(func() s.Attr {
						expanded := a.widgetDrawerExpandedSig.Get()
						_ = a.widgetPullSig.Get()
						_ = a.dockSig.Get()
						_ = c.Size().Get()
						_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
						offY := height + bottomInset + 48
						ty := float32(0)
						op := float32(1)
						if !expanded {
							ty = offY
							op = 1
						} else if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
							ty = offY
							op = 0
						}
						return s.Of(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(tinadecui.Space(2)),
							s.Y(ty),
							s.Opacity(op),
							s.Enter(s.Of(s.Y(offY), s.Opacity(1))),
							ui.Animate(&drawerSheetTransition),
						)
					})).
					Children(func() {
						ui.Row().
							Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)), s.MinWidth(0))).
							Children(func() {
								ui.Icon(spec.Icon).Style(s.Of(s.Size(15), s.TextColor(t.TextPrimary)))
								ui.Text(spec.Name).Style(s.Of(
									s.FontSize(t.Type.Compact),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
								))
							})
						ui.DynamicOn(a.widgetLibRevSig.Get, func(int) {
							_, variant := a.currentVariant(spec)
							tinadecui.ButtonWith(c, fmt.Sprintf("放入 (%d×%d)", variant.ColSpan, variant.RowSpan), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonSecondary,
								Size:    tinadecui.SizeSM,
								Icon:    tinadecui.IconPlus,
								OnClick: func() {
									a.State.AddWidgetSlotIn(isDesktop, spec.Kind, spec.Name, variant.ColSpan, variant.RowSpan)
									a.syncAll()
								},
							})
						})
					})

				// Interactive live preview stage (stationary parent -> exact 1:1 touch coords!).
				ui.Box().
					Style(s.Of(
						s.Grow(1),
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Justify(s.Center),
					)).
					Children(func() {
						a.renderPullablePreview(c, t, spec, isDesktop)
					})

				// Size variant pills (morphs the preview card live; slides out on pull).
				ui.Box().
					Style(s.Dynamic(func() s.Attr {
						expanded := a.widgetDrawerExpandedSig.Get()
						_ = a.widgetPullSig.Get()
						_ = a.dockSig.Get()
						_ = c.Size().Get()
						_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
						offY := height + bottomInset + 48
						ty := float32(0)
						op := float32(1)
						if !expanded {
							ty = offY
							op = 1
						} else if a.State.WidgetPull.Active && a.State.WidgetPull.PulledOut {
							ty = offY
							op = 0
						}
						return s.Of(
							s.Width(s.Fill),
							s.Y(ty),
							s.Opacity(op),
							s.Enter(s.Of(s.Y(offY), s.Opacity(1))),
							ui.Animate(&drawerSheetTransition),
						)
					})).
					Children(func() {
						ui.DynamicOn(a.widgetLibRevSig.Get, func(int) {
							vIdx, _ := a.currentVariant(spec)
							ui.Row().
								Style(s.Of(
									s.Width(s.Fill),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Gap(6),
								)).
								Children(func() {
									if !spec.Proportional && len(spec.Variants) <= 1 {
										ui.Text("自由缩放 · 拖入后可自由拉伸任意边缘").Style(s.Of(
											s.FontSize(t.Type.Meta),
											s.TextColor(t.TextMuted),
											s.SingleLine(true),
										))
										return
									}
									for i, v := range spec.Variants {
										idx := i
										tinadecui.TagPill(c, v.Label, idx == vIdx, func() {
											a.widgetVariantIdx[spec.ID] = idx
											a.widgetLibRevSig.Set(a.widgetLibRevSig.Peek() + 1)
										})
									}
								})
						})
					})
			})
	})
}

func (a *App) drawerPreviewSize(variant WidgetVariant) (float32, float32) {
	switch {
	case variant.ColSpan == 4 && variant.RowSpan == 2:
		return 336, 168
	case variant.ColSpan == 2 && variant.RowSpan == 1:
		return 276, 138
	case variant.ColSpan == 1 && variant.RowSpan == 1:
		return 124, 124
	default:
		return 162, 162
	}
}

func (a *App) renderPullablePreview(c *ui.Context, t tinadecui.Tokens, spec WidgetSpec, isDesktop bool) {
	shadowAlpha := float32(0.10)
	if t.Dark {
		shadowAlpha = 0.30
	}

	var hitBox ui.Element
	hitBox = ui.Box().
		Key("drawer-preview-" + spec.ID).
		// Explicitly claim vertical drags so the enclosing category ScrollView NEVER
		// hijacks an upward pull on wide 2×1 / 4×2 cards (mygo treats wide elements
		// as crosswise-to-panY otherwise). Horizontal swipes still scroll the row!
		DragAxis(s.Vertical).
		Style(s.Dynamic(func() s.Attr {
			_ = a.widgetLibRevSig.Get()
			_, variant := a.currentVariant(spec)
			prevW, prevH := a.drawerPreviewSize(variant)
			return s.Of(
				s.Width(prevW),
				s.Height(prevH),
				s.Cursor(s.CursorGrab),
			)
		}))

	// Unified mouse, pen, and Windows PointerTouch 1:1 pull (exact window DIPs).
	// Skips only if raw OnTouch already claimed this pull (UseTouch == true).
	hitBox.OnPointer(func(ev ui.PointerEvent) {
		if a.State.WidgetPull.Active && a.State.WidgetPull.UseTouch {
			return
		}
		_, variant := a.currentVariant(spec)
		pw, ph := a.drawerPreviewSize(variant)
		_, _, _, drawerTopY, _ := a.widgetDrawerMetrics(c)
		payload := WidgetDragPayload{
			Kind:    spec.Kind,
			Label:   spec.Name,
			ColSpan: variant.ColSpan,
			RowSpan: variant.RowSpan,
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			a.widgetPullTracker.Reset(ev.Window.X)
			a.State.BeginWidgetPullIn(isDesktop, payload, ev.Window.X, ev.Window.Y, pw, ph, false, 0)
			a.bumpWidgetPull()
		case ui.PointerMove:
			if !a.State.WidgetPull.Active || a.State.WidgetPull.UseTouch {
				return
			}
			a.widgetPullTracker.Add(ev.Window.X)
			a.State.UpdateWidgetPull(ev.Window.X, ev.Window.Y, a.widgetPullTracker.Velocity(), drawerTopY)
			a.bumpWidgetPull()
			a.bumpDrag()
			a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
		case ui.PointerRelease:
			if !a.State.WidgetPull.Active || a.State.WidgetPull.UseTouch {
				return
			}
			_, _, drawerH, _, _ := a.widgetDrawerMetrics(c)
			peekTopY := drawerTopY + drawerH - drawerPeekHeight
			_, placed := a.State.EndWidgetPull(peekTopY)
			a.bumpWidgetPull()
			if placed {
				a.bumpWidgetDrawer()
			}
			a.syncAll()
		case ui.PointerCancel:
			if a.State.WidgetPull.Active && !a.State.WidgetPull.UseTouch {
				a.State.CancelWidgetPull()
				a.bumpWidgetPull()
				a.syncAll()
			}
		}
	})

	// Raw multi-touch fallback (e.g. non-pointer touch backends) on the same
	// un-transformed stationary hit box — exact 0.0 px finger tracking!
	hitBox.OnTouch(func(ev ui.Touch) {
		if a.State.WidgetPull.Active && !a.State.WidgetPull.UseTouch {
			return
		}
		_, variant := a.currentVariant(spec)
		pw, ph := a.drawerPreviewSize(variant)
		_, _, _, drawerTopY, _ := a.widgetDrawerMetrics(c)
		payload := WidgetDragPayload{
			Kind:    spec.Kind,
			Label:   spec.Name,
			ColSpan: variant.ColSpan,
			RowSpan: variant.RowSpan,
		}
		switch ev.Phase {
		case ui.TouchBegan:
			b := hitBox.Bounds()
			winX := b.X + ev.X
			winY := b.Y + ev.Y
			a.widgetPullAnchorX = b.X
			a.widgetPullAnchorY = b.Y
			a.widgetPullTracker.Reset(winX)
			a.State.BeginWidgetPullIn(isDesktop, payload, winX, winY, pw, ph, true, ev.ID)
			a.bumpWidgetPull()
		case ui.TouchMoved:
			if !a.State.WidgetPull.Active || !a.State.WidgetPull.UseTouch || a.State.WidgetPull.TouchID != ev.ID {
				return
			}
			winX := a.widgetPullAnchorX + ev.X
			winY := a.widgetPullAnchorY + ev.Y
			a.widgetPullTracker.Add(winX)
			a.State.UpdateWidgetPull(winX, winY, a.widgetPullTracker.Velocity(), drawerTopY)
			a.bumpWidgetPull()
			a.bumpDrag()
			a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
		case ui.TouchEnded:
			if !a.State.WidgetPull.Active || !a.State.WidgetPull.UseTouch || a.State.WidgetPull.TouchID != ev.ID {
				return
			}
			_, _, drawerH, _, _ := a.widgetDrawerMetrics(c)
			peekTopY := drawerTopY + drawerH - drawerPeekHeight
			_, placed := a.State.EndWidgetPull(peekTopY)
			a.bumpWidgetPull()
			if placed {
				a.bumpWidgetDrawer()
			}
			a.syncAll()
		case ui.TouchCanceled:
			if a.State.WidgetPull.Active && a.State.WidgetPull.UseTouch && a.State.WidgetPull.TouchID == ev.ID {
				a.State.CancelWidgetPull()
				a.bumpWidgetPull()
				a.syncAll()
			}
		}
	})

	hitBox.Children(func() {
		previewCard := ui.Box().
			IgnoreInput(true).
			Style(s.Dynamic(func() s.Attr {
				expanded := a.widgetDrawerExpandedSig.Get()
				_ = a.widgetLibRevSig.Get()
				_ = a.widgetPullSig.Get()
				_ = a.dockSig.Get()
				_ = c.Size().Get()
				_, variant := a.currentVariant(spec)
				prevW, prevH := a.drawerPreviewSize(variant)
				_, _, height, _, bottomInset := a.widgetDrawerMetrics(c)
				offY := height + bottomInset + 48
				wp := a.State.WidgetPull
				isThisPull := wp.Active && wp.Payload.Kind == spec.Kind && wp.Payload.Label == spec.Name
				sc := float32(1)
				op := float32(1)
				ty := float32(0)
				border := t.BorderCard
				borderW := float32(1)
				if !expanded {
					op = 1
					ty = offY
					sc = 0.99
				} else if isThisPull {
					if wp.PulledOut {
						sc = 0.90
						op = 0
						ty = offY
					} else {
						sc = 1.05
						border = t.Accent
						borderW = 2
					}
				} else if wp.Active && wp.PulledOut {
					op = 0
					ty = offY
				}
				return s.Of(
					s.Width(prevW),
					s.Height(prevH),
					s.Padding(tinadecui.Space(3)),
					s.Radius(a.State.SlotRadius()),
					s.Background(t.Panel),
					s.BorderWidth(borderW),
					s.BorderColor(border),
					s.Y(ty),
					s.Scale(sc),
					s.Opacity(op),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Spread: -4, Color: s.RGBA(0, 0, 0, shadowAlpha)}),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Enter(s.Of(s.Y(offY), s.Opacity(1), s.Scale(0.99))),
					ui.Animate(&drawerSheetTransition),
				)
			}))
		tinadecui.ApplySurfaceMaterial(previewCard, t, tinadecui.SurfaceCard)
		previewCard.Children(func() {
			ui.DynamicOn(a.widgetLibRevSig.Get, func(int) {
				_, variant := a.currentVariant(spec)
				prevW, prevH := a.drawerPreviewSize(variant)
				a.renderWidgetPreviewFace(c, t, spec.Kind, variant.ColSpan, variant.RowSpan, prevW, prevH)
			})
		})
	})
}

// renderWidgetPullGhost draws the lifted floating widget card centered dead on
// the user's mouse or finger across the ENTIRE window while pulling out of the
// bottom Widget Gallery drawer, morphing smoothly into the exact desktop grid size.
func (a *App) renderWidgetPullGhost(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)

	ui.Show(func() bool {
		_ = a.widgetPullSig.Get()
		return a.State.WidgetPull.Active && a.State.WidgetPull.IsDesktop == isDesktop
	}, func() {
		ghost := ui.Box().
			IgnoreInput(true).
			Style(s.Dynamic(func() s.Attr {
				_ = a.widgetPullSig.Get()
				wp := a.State.WidgetPull
				if !wp.Active {
					return s.Of(s.Opacity(0))
				}
				lay, _, _ := a.layoutFromContext(c)
				w, h := wp.FromW, wp.FromH
				sc := float32(1.06)
				if wp.PulledOut {
					tr := lay.SlotRect(0, 0, wp.Payload.ColSpan, wp.Payload.RowSpan)
					if tr.W > 20 && tr.H > 20 {
						w, h = tr.W, tr.H
					}
					sc = 1.03
				}
				tilt := float32(math.Max(-1, math.Min(1, float64(wp.VelX)/1100.0))) * 7.0
				shadowAlpha := float32(0.24)
				if t.Dark {
					shadowAlpha = 0.50
				}
				bg := t.Panel
				if a.State.SurfaceMaterial != tinadecui.SurfaceMaterialNone {
					bg = t.Panel.Alpha(0.84)
				}
				return s.Of(
					s.Position(s.Absolute),
					s.Left(wp.CurX-w/2),
					s.Top(wp.CurY-h/2),
					s.Width(w),
					s.Height(h),
					s.Scale(sc),
					s.Rotate(tilt),
					s.Padding(tinadecui.Space(3)),
					s.Radius(a.State.SlotRadius()),
					s.Background(bg),
					s.BorderWidth(2),
					s.BorderColor(t.Accent),
					s.Shadow(s.BoxShadow{Y: 18, Blur: 42, Spread: -4, Color: s.RGBA(0, 0, 0, shadowAlpha)}),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.ZIndex(220),
					s.Enter(s.Of(s.Scale(0.95), s.Opacity(0.6))),
					s.Exit(s.Of(s.Scale(0.92), s.Opacity(0))),
					ui.Animate(&slotFollowTransition),
				)
			}))
		tinadecui.ApplySurfaceMaterial(ghost, t, tinadecui.SurfaceFloating)
		ghost.Children(func() {
			ui.DynamicOn(a.widgetPullSig.Get, func(int) {
				wp := a.State.WidgetPull
				if !wp.Active {
					return
				}
				lay := a.State.CurrentLayout()
				w, h := wp.FromW, wp.FromH
				if wp.PulledOut {
					tr := lay.SlotRect(0, 0, wp.Payload.ColSpan, wp.Payload.RowSpan)
					if tr.W > 20 && tr.H > 20 {
						w, h = tr.W, tr.H
					}
				}
				a.renderWidgetPreviewFace(c, t, wp.Payload.Kind, wp.Payload.ColSpan, wp.Payload.RowSpan, w, h)
			})
		})
	})
}
