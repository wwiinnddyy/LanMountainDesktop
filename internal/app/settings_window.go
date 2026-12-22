package app

import (
	"fmt"
	"math"
	"path/filepath"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Supplemental Lucide-style icons built with tinadecui.ParseIcon (24×24 monochrome stroke).
var (
	iconGap = tinadecui.ParseIcon(`<rect width="7" height="18" x="2" y="3" rx="1"/><rect width="7" height="18" x="15" y="3" rx="1"/>`)
	iconRow = tinadecui.ParseIcon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 12h18"/>`)
	iconCol = tinadecui.ParseIcon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M12 3v18"/>`)
	iconRnd = tinadecui.ParseIcon(`<path d="M4 12V8a4 4 0 0 1 4-4h4"/><path d="M20 12v4a4 4 0 0 1-4 4h-4"/><rect width="8" height="8" x="8" y="8" rx="2"/>`)
	iconSq      = tinadecui.ParseIcon(`<rect width="16" height="16" x="4" y="4" rx="2"/>`)
	iconPin     = tinadecui.ParseIcon(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`)
	iconMonitor  = tinadecui.ParseIcon(`<rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/>`)
	iconCalendar = tinadecui.ParseIcon(`<rect width="18" height="18" x="3" y="4" rx="2"/><line x1="16" x2="16" y1="2" y2="6"/><line x1="8" x2="8" y1="2" y2="6"/><line x1="3" x2="21" y1="10" y2="10"/>`)

	// Fluid spring transition for Settings tab cross-fades, card reveals, and nav glides.
	settingsPageTransition = ui.Transition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.08},
			Oklab:  true,
		},
		Colors:  true,
		Opacity: true,
		Pose:    true,
		Size:    true,
	}
)

// OpenSettingsWindow opens the standalone TinadecUI settings window, or focuses it
// if it is already open. Closing the settings window never quits the desktop app.
func (a *App) OpenSettingsWindow() {
	a.OpenSettingsSection("")
}

// OpenSettingsSection opens the standalone settings window focused on sec (keeping
// the previous section when sec is empty).
func (a *App) OpenSettingsSection(sec string) {
	if sec != "" {
		a.State.SettingsSection = sec
		if a.settingsSecSig != nil {
			a.settingsSecSig.Set(sec)
		}
		a.bumpSettings()
	}
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                i18n.T("settings.title"),
		Width:                1020,
		Height:               720,
		MinWidth:             860,
		MinHeight:            580,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TitleBarHeight:       40,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 13},
		// Create with a non-empty Vibrancy so Windows enables WS_EX_NOREDIRECTIONBITMAP
		// at HWND creation time, allowing live switching between opaque/acrylic/mica.
		Vibrancy:        mygo.VibrancyMica,
		BackgroundColor: "light-dark(#f4f4f5, #09090b)",
		Content:         ui.View(a.SettingsView),
	})
	a.settingsWin = w
	a.applyWindowAppearance()
	w.OnClosed(func() {
		if a.settingsWin == w {
			a.settingsWin = nil
		}
	})
}

// SettingsView renders the standalone TinadecUI settings window.
func (a *App) SettingsView() {
	a.ensureSignals()
	c := ui.Current()

	ui.DynamicOn(func() string {
		return fmt.Sprintf("%s|%v", a.themeKeySig.Get(), c.Vibrancy().Get())
	}, func(string) {
		vibrant := c.Vibrancy().Peek() && a.State.Vibrancy != VibrancyOpaque
		tok := a.State.Tokens(vibrant)
		tinadecui.ApplyTheme(c, tok)
		if vibrant {
			c.Root().Style(s.Background(s.Transparent))
		} else {
			c.Root().Style(s.Background(tok.Panel))
		}

		t := tinadecui.CurrentTokens(c)
		rootBG := t.Canvas
		if vibrant {
			rootBG = s.Transparent
		}
		sidebarBG := t.Panel.Alpha(0.92)
		if vibrant {
			sidebarBG = t.Panel.Alpha(0.66)
		}

		// Dedicated clean titlebar strip keeps native OS window controls completely
		// unobstructed above the two-pane Island layout (zero overlap on Windows & macOS).
		tb := c.TitleBar().Get()
		topH := max(float32(40), tb.Height)
		ui.Column().
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Background(rootBG),
			)).
			Children(func() {
				// Pure quiet draggable titlebar strip (keeps native OS window controls clear
				// with zero duplicate "偏好设置" title alongside the sidebar brand).
				ui.Row().
					DragWindow().
					Style(s.Of(
						s.Width(s.Fill),
						s.Height(topH),
						s.Shrink(0),
						s.Padding(0, tb.Right+12, 0, tb.Left+16),
					))

				// Spacious two-pane Island layout: crisp 216px labeled sidebar + focused main panel.
				ui.Row().
					Style(s.Of(
						s.Grow(1),
						s.Width(s.Fill),
						s.MinHeight(0),
						s.Padding(0, 10, 10, 10),
						s.Gap(10),
					)).
					Children(func() {
				side := ui.Column().
					Style(s.Of(
						s.Width(216),
						s.Height(s.Fill),
						s.Shrink(0),
						s.Padding(14, 10, 12, 10),
						s.Gap(6),
						s.Radius(tinadecui.RadiusIsland+2),
						s.Background(sidebarBG),
						s.BorderWidth(1),
						s.BorderColor(t.BorderCard),
						s.Justify(s.SpaceBetween),
					))
				tinadecui.ApplySurfaceMaterial(side, t, tinadecui.SurfaceFloating)
				side.Children(func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
						// Single Island brand identity (no duplicate titlebar logo).
						ui.Row().
							DragWindow().
							Style(s.Of(
								s.Width(s.Fill),
								s.Padding(6, 10, 14, 10),
								s.Gap(10),
								s.Align(s.Center),
							)).
							Children(func() {
								if svg := resources.BrandSVGStyle(a.State.LogoStyle); svg != nil {
									ui.Image(svg).Fit(ui.Contain).Style(s.Size(28))
								}
								ui.Column().Style(s.Of(s.Gap(1))).Children(func() {
									ui.Text(i18n.T("app.title")).Style(s.Of(
										s.FontSize(t.Type.Compact),
										s.FontWeight(s.Semibold),
										s.TextColor(t.TextPrimary),
										s.SingleLine(true),
									))
									ui.Text(i18n.T("settings.sub")).Style(s.Of(
										s.FontSize(11),
										s.TextColor(t.TextMuted),
										s.SingleLine(true),
									))
								})
							})

						type navItem struct {
							id    string
							label string
							sub   string
							icon  *ui.SVG
						}
						items := []navItem{
							{SettingsSectionGrid, i18n.T("nav.grid"), i18n.T("nav.grid.sub"), tinadecui.IconGrid},
							{SettingsSectionWindow, i18n.T("nav.window"), i18n.T("nav.window.sub"), tinadecui.IconImage},
							{SettingsSectionBars, i18n.T("nav.bars"), i18n.T("nav.bars.sub"), iconMonitor},
							{SettingsSectionWeather, i18n.T("nav.weather"), i18n.T("nav.weather.sub"), iconPartly},
							{SettingsSectionAppearance, i18n.T("nav.appearance"), i18n.T("nav.appearance.sub"), tinadecui.IconPalette},
							{SettingsSectionPlugins, i18n.T("nav.plugins"), i18n.T("nav.plugins.sub"), tinadecui.IconPackage},
							{SettingsSectionSlot, i18n.T("nav.slot"), i18n.T("nav.slot.sub"), tinadecui.IconLayers},
							{SettingsSectionUpdates, i18n.T("nav.updates"), i18n.T("nav.updates.sub"), tinadecui.IconDownload},
						}

						// Keep nav tabs mounted so the active highlight pill and accent icon
						// smoothly cross-fade & glide instead of snapping on tab switches.
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
							for _, it := range items {
								opt := it
								row := ui.Row().
									Role(ui.RoleTab).
									Label(opt.label).
									Style(s.Dynamic(func() s.Attr {
										isActive := a.settingsSecSig.Get() == opt.id
										bg := s.Transparent
										if isActive {
											bg = t.Selected
										}
										return s.Of(
											s.Width(s.Fill),
											s.Padding(9, 12),
											s.Gap(10),
											s.Align(s.Center),
											s.Radius(tinadecui.RadiusControlMD+2),
											s.Background(bg),
											s.Cursor(s.CursorPointer),
											s.Hover(s.Of(s.Background(t.Raised), s.X(2))),
											ui.Animate(&slotMicroTransition),
										)
									})).
									OnClick(func() {
										a.State.SettingsSection = opt.id
										a.settingsSecSig.Set(opt.id)
										a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
									})
								row.Children(func() {
									ui.Icon(opt.icon).Style(s.Dynamic(func() s.Attr {
										fg := t.TextMuted
										if a.settingsSecSig.Get() == opt.id {
											fg = t.Accent
										}
										return s.Of(s.Size(16), s.TextColor(fg), s.NoShrink(true), ui.Animate(&slotMicroTransition))
									}))
									ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
										ui.Text(opt.label).Style(s.Dynamic(func() s.Attr {
											fg := t.TextSecondary
											if a.settingsSecSig.Get() == opt.id {
												fg = t.TextPrimary
											}
											return s.Of(
												s.FontSize(t.Type.Compact),
												s.FontWeight(s.Semibold),
												s.TextColor(fg),
												s.SingleLine(true),
												ui.Animate(&slotMicroTransition),
											)
										}))
										ui.Text(opt.sub).Style(s.Dynamic(func() s.Attr {
											fg := t.TextMuted
											if a.settingsSecSig.Get() == opt.id {
												fg = t.TextSecondary
											}
											return s.Of(
												s.FontSize(10.5),
												s.TextColor(fg),
												s.SingleLine(true),
												ui.Animate(&slotMicroTransition),
											)
										}))
									})
								})
							}
						})
					})

					// Bottom theme toggle + subtle version tag.
					ui.DynamicOn(a.themeKeySig.Get, func(string) {
						icon := tinadecui.IconMoon
						lbl := i18n.T("theme.toDark")
						if a.State.DarkMode {
							icon = tinadecui.IconSun
							lbl = i18n.T("theme.toLight")
						}
						btn := ui.Row().
							Role(ui.RoleButton).
							Label(lbl).
							Style(s.Of(
								s.Width(s.Fill),
								s.Padding(8, 12),
								s.Gap(8),
								s.Align(s.Center),
								s.Radius(tinadecui.RadiusControlMD),
								s.Background(t.Raised.Alpha(0.65)),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Of(s.Background(t.Raised), s.Scale(1.015))),
								ui.Animate(&slotMicroTransition),
							)).
							OnClick(func() {
								a.State.ToggleDarkMode()
								a.applyWindowAppearance()
								a.syncAll()
							})
						btn.Children(func() {
							ui.Icon(icon).Style(s.Of(s.Size(15), s.TextColor(t.TextSecondary)))
							ui.Text(lbl).Style(s.Of(s.FontSize(t.Type.Meta), s.FontWeight(s.Medium), s.TextColor(t.TextSecondary)))
						})
					})
				})

				// Open borderless content canvas so individual section cards sit at
				// a single crisp elevation layer (eliminating nested "大框包小框" cages).
				mainArea := ui.Box().
					Style(s.Of(
						s.Grow(1),
						s.Height(s.Fill),
						s.MinWidth(0),
						s.Overflow(s.Clip),
					))
				mainArea.Children(func() {
					ui.DynamicOn(a.settingsSecSig.Get, func(sec string) {
						a.renderSettingsMain(c, sec)
					})
				})
					})
			})
	})
}

func (a *App) renderSettingsMain(c *ui.Context, sec string) {
	ui.Column().
		Key("settings-page-"+sec).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Enter(s.Of(s.Opacity(0), s.Y(10))),
			ui.Animate(&settingsPageTransition),
		)).
		Children(func() {
			ui.ScrollView().
				TrackScroll(a.settingsScrollState(sec)).
				Style(s.Of(
					s.Grow(1),
					s.Width(s.Fill),
					s.Padding(0, tinadecui.Space(3), tinadecui.Space(6), tinadecui.Space(1)),
				)).
				Children(func() {
					ui.Column().
						Style(s.Of(
							s.Width(s.Fill),
							s.MaxWidth(760),
							s.Gap(tinadecui.Space(4)),
						)).
						Children(func() {
							switch sec {
							case SettingsSectionWindow:
								a.renderWindowWallpaperPage(c)
							case SettingsSectionBars:
								a.renderBarsSettingsPage(c)
							case SettingsSectionWeather:
								a.renderWeatherSettingsPage(c)
							case SettingsSectionPlugins:
								a.renderPluginsSettingsPage(c)
							case SettingsSectionSlot:
								a.renderSlotSettingsPage(c)
							case SettingsSectionUpdates:
								a.renderUpdatesSettingsPage(c)
							case SettingsSectionAppearance:
								a.renderAppearanceSettingsPage(c)
							default:
								a.renderGridSettingsPage(c)
							}
						})
				})
		})
}

func (a *App) renderGridSettingsPage(c *ui.Context) {
	ui.DynamicOn(a.settingsRevSig.Get, func(int) {
		cfg := a.State.Grid.Normalized()
		lay := a.State.CurrentLayout()

		activeSlots := a.State.Slots
		if !a.DesktopOpen() && a.BoardOpen() {
			activeSlots = a.State.BoardSlots
		}
		tinadecui.OverviewReceipt(c, []tinadecui.ReceiptItem{
			{Label: i18n.T("grid.metric.density"), Value: fmt.Sprintf("%d 格", cfg.Density), Detail: fmt.Sprintf("%d×%d", lay.Cols, lay.Rows), Tone: tinadecui.ToneNeutral, Icon: tinadecui.IconGrid},
			{Label: i18n.T("grid.metric.cell"), Value: fmt.Sprintf("%.0f × %.0f", lay.CellSize, lay.CellSize), Detail: "DIP", Tone: tinadecui.ToneInfo, Icon: iconSq},
			{Label: i18n.T("grid.metric.occ"), Value: fmt.Sprintf("%d / %d", lay.OccupiedCells(activeSlots), lay.TotalCells()), Detail: fmt.Sprintf("%d · %d", len(a.State.Slots), len(a.State.BoardSlots)), Tone: tinadecui.ToneSuccess, Icon: tinadecui.IconLayers},
		})
	})

	renderIconSection(c, tinadecui.IconSparkles, i18n.T("grid.preset.title"), i18n.T("grid.preset.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			cfg := a.State.Grid.Normalized()
			ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Gap(tinadecui.Space(2)),
				)).
				Children(func() {
					for _, p := range grid.BuiltInPresets() {
						preset := p
						active := cfg.Density == preset.Config.Density
						tinadecui.TagPill(c, preset.Label, active, func() {
							a.State.ApplyPreset(preset)
							a.syncAll()
						})
					}
				})
		})
	})

	renderIconSection(c, tinadecui.IconSliders, i18n.T("grid.params.title"), i18n.T("grid.params.sub"), nil, func() {
		cfg := a.State.Grid.Normalized()
		densitySig := a.sliderSig("density", float64(cfg.Density))
		gapSig := a.sliderSig("gap", float64(cfg.Gap))
		padXSig := a.sliderSig("padX", float64(cfg.PaddingX))
		padYSig := a.sliderSig("padY", float64(cfg.PaddingY))

		a.renderSliderRow(c, tinadecui.IconGrid, "网格密度 (短边格数)", densitySig, grid.MinDensity, grid.MaxDensity, 1,
			func(v float64) string { return fmt.Sprintf("%.0f 格", math.Round(v)) },
			func(v float64) {
				next := int(math.Round(v))
				if a.State.Grid.Density != next {
					a.State.UpdateGrid(func(g *grid.Config) { g.Density = next })
					a.syncGridLive()
				}
			},
		)
		a.renderSliderRow(c, iconGap, "单元格间距", gapSig, float64(grid.MinGap), float64(grid.MaxGap), 2,
			func(v float64) string { return fmt.Sprintf("%.0f DIP", math.Round(v)) },
			func(v float64) {
				next := float32(math.Round(v))
				if a.State.Grid.Gap != next {
					a.State.UpdateGrid(func(g *grid.Config) { g.Gap = next })
					a.syncGridLive()
				}
			},
		)
		a.renderSliderRow(c, iconCol, "水平外边距", padXSig, float64(grid.MinPadding), float64(grid.MaxPadding), 4,
			func(v float64) string { return fmt.Sprintf("%.0f DIP", math.Round(v)) },
			func(v float64) {
				next := float32(math.Round(v))
				if a.State.Grid.PaddingX != next {
					a.State.UpdateGrid(func(g *grid.Config) { g.PaddingX = next })
					a.syncGridLive()
				}
			},
		)
		a.renderSliderRow(c, iconRow, "垂直外边距", padYSig, float64(grid.MinPadding), float64(grid.MaxPadding), 4,
			func(v float64) string { return fmt.Sprintf("%.0f DIP", math.Round(v)) },
			func(v float64) {
				next := float32(math.Round(v))
				if a.State.Grid.PaddingY != next {
					a.State.UpdateGrid(func(g *grid.Config) { g.PaddingY = next })
					a.syncGridLive()
				}
			},
		)
	})

	renderIconSection(c, iconRnd, i18n.T("grid.radius.title"), i18n.T("grid.radius.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			cfg := a.State.Grid.Normalized()
			idx := 1
			switch cfg.Radius {
			case grid.RadiusTight:
				idx = 0
			case grid.RadiusRelaxed:
				idx = 2
			}
			tinadecui.SegmentedTabsControlled(c, idx, []string{i18n.T("grid.radius.tight"), i18n.T("grid.radius.std"), i18n.T("grid.radius.relaxed")}, func(next int) {
				presets := []grid.RadiusPreset{grid.RadiusTight, grid.RadiusStandard, grid.RadiusRelaxed}
				a.State.UpdateGrid(func(g *grid.Config) { g.Radius = presets[next] })
				a.syncAll()
			})
		})
	})

	renderIconSection(c, tinadecui.IconEye, i18n.T("grid.aux.title"), i18n.T("grid.aux.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			cfg := a.State.Grid.Normalized()
			renderToggleRowWithDesc(c, tinadecui.IconGrid, "显示网格辅助线", "在桌面背景上显示 1:1 虚线网格参考", cfg.ShowGrid, func() {
				a.State.ToggleShowGrid()
				a.syncAll()
			})
			renderToggleRowWithDesc(c, tinadecui.IconCompass, "显示单元格坐标", "仅在网格辅助线开启时显示行/列标记", cfg.ShowCoords, func() {
				a.State.ToggleShowCoords()
				a.syncAll()
			})
			renderToggleRowWithDesc(c, tinadecui.IconEdit, "布局编辑模式", "开启后可拖动、缩放组件以及调整看板窗口", a.State.EditMode, func() {
				a.State.ToggleEditMode()
				a.applyBoardInteractivity()
				a.syncAll()
			})
		})
	})

	a.renderTemplatesSettingsCard(c)

	renderIconSection(c, tinadecui.IconRefresh, i18n.T("grid.reset.title"), i18n.T("grid.reset.sub"), func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.NoShrink(true))).Children(func() {
			tinadecui.ButtonWith(c, i18n.T("grid.reset.btn"), tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonSecondary,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconRefresh,
				OnClick: func() {
					a.State.ResetGrid()
					a.syncAll()
				},
			})
			tinadecui.ButtonWith(c, i18n.T("grid.clear.btn"), tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonGhost,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconTrash,
				OnClick: func() {
					a.State.ClearSlotsIn(a.DesktopOpen())
					a.syncAll()
				},
			})
		})
	}, nil)
}

func (a *App) renderSlotSettingsPage(c *ui.Context) {
	ui.DynamicOn(a.selectedSig.Get, func(string) {
		sel := a.State.SelectedSlot()
		if sel == nil {
			tinadecui.EmptyState(c, tinadecui.EmptyStateProps{
				Icon:        tinadecui.IconGrid,
				Title:       "未选中插槽",
				Description: "在主桌面点击或轻触任意插槽，即可在此精确调整其坐标与跨度。",
				ActionLabel: "添加 2×2 插槽",
				OnAction: func() {
					a.State.AddSlot(2, 2)
					a.syncAll()
				},
			})
			return
		}

		slotID := sel.ID
		t := tinadecui.CurrentTokens(c)

		ui.Column().
			Style(s.Of(s.Width(s.Fill), s.Gap(tinadecui.Space(4)))).
			Children(func() {
				// Position & span section with stable slider bounds so dragging never resets focus or scroll.
				ui.DynamicOn(func() string {
					_ = a.settingsRevSig.Get()
					s2 := a.State.SelectedSlot()
					if s2 == nil {
						return ""
					}
					lay := a.State.CurrentLayout()
					return fmt.Sprintf("%s|%d|%d|%d|%d|%v",
						s2.ID, lay.Cols, lay.Rows, len(s2.EffectiveItems()), 0, s2.IsResizeLocked())
				}, func(key string) {
					if key == "" {
						return
					}
					s2 := a.State.SelectedSlot()
					if s2 == nil {
						return
					}
					sl := *s2
					renderIconSection(c, tinadecui.IconLayers, sl.Label,
						"组件专属参数已独立到「组件设置」窗口管理",
						func() {
							ui.DynamicOn(a.settingsRevSig.Get, func(int) {
								if cur := a.State.SelectedSlot(); cur != nil {
									tinadecui.ButtonWith(c, "打开组件设置", tinadecui.ButtonOptions{
										Variant: tinadecui.ButtonSecondary,
										Size:    tinadecui.SizeSM,
										Icon:    tinadecui.IconSettings,
										OnClick: func() {
											a.OpenWidgetSettingsWindow(cur.ID)
										},
									})
								}
							})
						},
						func() {
							// Col slider bound depends on ColSpan (not Col itself), so dragging Col stays uninterrupted.
							ui.DynamicOn(func() string {
								_ = a.settingsRevSig.Get()
								cur := a.State.SelectedSlot()
								if cur == nil {
									return ""
								}
								lay := a.State.CurrentLayout()
								return fmt.Sprintf("%s|%d", cur.ID, lay.Cols-cur.ColSpan+1)
							}, func(string) {
								cur := a.State.SelectedSlot()
								if cur == nil {
									return
								}
								lay := a.State.CurrentLayout()
								maxCol := lay.Cols - cur.ColSpan + 1
								if maxCol < 1 {
									maxCol = 1
								}
								sig := a.sliderSig("slotCol", float64(cur.Col+1))
								a.renderIntSliderRow(c, iconCol, "起始列 (Col)", sig, 1, maxCol, "列", func(v int) {
									if cur2 := a.State.SelectedSlot(); cur2 != nil && cur2.Col != v-1 {
										a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.Col = v - 1 })
										a.syncGridLive()
									}
								})
							})
							// Row slider bound depends on RowSpan (not Row itself).
							ui.DynamicOn(func() string {
								_ = a.settingsRevSig.Get()
								cur := a.State.SelectedSlot()
								if cur == nil {
									return ""
								}
								lay := a.State.CurrentLayout()
								return fmt.Sprintf("%s|%d", cur.ID, lay.Rows-cur.RowSpan+1)
							}, func(string) {
								cur := a.State.SelectedSlot()
								if cur == nil {
									return
								}
								lay := a.State.CurrentLayout()
								maxRow := lay.Rows - cur.RowSpan + 1
								if maxRow < 1 {
									maxRow = 1
								}
								sig := a.sliderSig("slotRow", float64(cur.Row+1))
								a.renderIntSliderRow(c, iconRow, "起始行 (Row)", sig, 1, maxRow, "行", func(v int) {
									if cur2 := a.State.SelectedSlot(); cur2 != nil && cur2.Row != v-1 {
										a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.Row = v - 1 })
										a.syncGridLive()
									}
								})
							})
							if sl.IsResizeLocked() {
								ui.Row().
									Style(s.Of(
										s.Width(s.Fill),
										s.Padding(tinadecui.Space(2), tinadecui.Space(3)),
										s.Gap(tinadecui.Space(2)),
										s.Radius(tinadecui.RadiusControlMD),
										s.Background(t.Raised),
										s.Align(s.Center),
									)).
									Children(func() {
										ui.Icon(tinadecui.IconLayers).Style(s.Of(s.Size(14), s.TextColor(t.TextMuted)))
										ui.Text("已叠放多个组件，为防止尺寸冲突已锁定缩放；请在展开视图中上下拖出拆开后再调整大小。").
											Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
									})
							} else if sl.IsProportional() {
								// Proportional-only sizing: preset pills + single ratio-locked scale slider.
								ui.DynamicOn(func() string {
									_ = a.settingsRevSig.Get()
									cur := a.State.SelectedSlot()
									if cur == nil {
										return ""
									}
									lay := a.State.CurrentLayout()
									bw, bh, minK := cur.ProportionalBase()
									maxK := min((lay.Cols-cur.Col)/bw, (lay.Rows-cur.Row)/bh)
									return fmt.Sprintf("%s|%d|%d|%d|%d|%d|%d", cur.ID, cur.ColSpan, cur.RowSpan, bw, bh, minK, maxK)
								}, func(string) {
									cur := a.State.SelectedSlot()
									if cur == nil {
										return
									}
									lay := a.State.CurrentLayout()
									bw, bh, minK := cur.ProportionalBase()
									curK := max(minK, cur.ColSpan/bw)
									maxK := min((lay.Cols-cur.Col)/bw, (lay.Rows-cur.Row)/bh)

									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(tinadecui.Space(2)))).Children(func() {
										ui.Row().
											Style(s.Of(
												s.Width(s.Fill),
												s.Padding(tinadecui.Space(2), tinadecui.Space(3)),
												s.Gap(tinadecui.Space(2)),
												s.Radius(tinadecui.RadiusControlMD),
												s.Background(t.Raised),
												s.Align(s.Center),
												s.Justify(s.SpaceBetween),
											)).
											Children(func() {
												ui.Row().Style(s.Of(s.Gap(tinadecui.Space(2)), s.Align(s.Center))).Children(func() {
													ui.Icon(tinadecui.IconGrid).Style(s.Of(s.Size(14), s.TextColor(t.TextMuted)))
													ui.Text(fmt.Sprintf("已锁定 %d:%d 等比例缩放，禁止单边自由拉伸", bw, bh)).
														Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
												})
												tinadecui.Badge(c, fmt.Sprintf("%d×%d", cur.ColSpan, cur.RowSpan), tinadecui.ToneNeutral)
											})

										if spec, ok := a.widgetRegistry().SpecByKind(cur.ActiveItem().Kind); ok && len(spec.Variants) > 0 {
											ui.Row().
												Style(s.Of(s.Width(s.Fill), s.Gap(tinadecui.Space(2)), s.Align(s.Center), s.Wrap(true))).
												Children(func() {
													ui.Text("预设尺寸").Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
													for _, v := range spec.Variants {
														vr := v
														active := cur.ColSpan == vr.ColSpan && cur.RowSpan == vr.RowSpan
														tinadecui.TagPill(c, vr.Label, active, func() {
															if !active {
																a.State.SetSelectedSlotSize(vr.ColSpan, vr.RowSpan)
																a.syncGridLive()
															}
														})
													}
												})
										}

										if maxK > minK {
											sig := a.sliderSig("slotScaleK", float64(curK))
											a.renderIntSliderRow(c, tinadecui.IconColumns, "等比例倍率", sig, minK, maxK, "×", func(k int) {
												if cur2 := a.State.SelectedSlot(); cur2 != nil {
													nextW, nextH := bw*k, bh*k
													if cur2.ColSpan != nextW || cur2.RowSpan != nextH {
														a.State.UpdateSelectedSlot(func(item *grid.Slot) {
															item.ColSpan = nextW
															item.RowSpan = nextH
														})
														a.syncGridLive()
													}
												}
											})
										}
									})
								})
							} else {
								// ColSpan bound depends on Col (not ColSpan itself).
								ui.DynamicOn(func() string {
									_ = a.settingsRevSig.Get()
									cur := a.State.SelectedSlot()
									if cur == nil {
										return ""
									}
									lay := a.State.CurrentLayout()
									return fmt.Sprintf("%s|%d", cur.ID, lay.Cols-cur.Col)
								}, func(string) {
									cur := a.State.SelectedSlot()
									if cur == nil {
										return
									}
									lay := a.State.CurrentLayout()
									maxSpan := lay.Cols - cur.Col
									if maxSpan < 1 {
										maxSpan = 1
									}
									sig := a.sliderSig("slotColSpan", float64(cur.ColSpan))
									a.renderIntSliderRow(c, tinadecui.IconColumns, "跨列 (ColSpan)", sig, 1, maxSpan, "格", func(v int) {
										if cur2 := a.State.SelectedSlot(); cur2 != nil && cur2.ColSpan != v {
											a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.ColSpan = v })
											a.syncGridLive()
										}
									})
								})
								// RowSpan bound depends on Row (not RowSpan itself).
								ui.DynamicOn(func() string {
									_ = a.settingsRevSig.Get()
									cur := a.State.SelectedSlot()
									if cur == nil {
										return ""
									}
									lay := a.State.CurrentLayout()
									return fmt.Sprintf("%s|%d", cur.ID, lay.Rows-cur.Row)
								}, func(string) {
									cur := a.State.SelectedSlot()
									if cur == nil {
										return
									}
									lay := a.State.CurrentLayout()
									maxSpan := lay.Rows - cur.Row
									if maxSpan < 1 {
										maxSpan = 1
									}
									sig := a.sliderSig("slotRowSpan", float64(cur.RowSpan))
									a.renderIntSliderRow(c, iconSq, "跨行 (RowSpan)", sig, 1, maxSpan, "格", func(v int) {
										if cur2 := a.State.SelectedSlot(); cur2 != nil && cur2.RowSpan != v {
											a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.RowSpan = v })
											a.syncGridLive()
										}
									})
								})
							}
						})
				})

				ui.DynamicOn(a.settingsRevSig.Get, func(int) {
					s2 := a.State.SelectedSlot()
					if s2 == nil || s2.ID != slotID {
						return
					}
					sl := *s2
					items := sl.EffectiveItems()
					activeIdx := sl.ClampedActiveIndex()

					renderIconSection(c, tinadecui.IconLayers, "叠放卡片", "管理当前插槽内的多层组件，或直接拖动桌面插槽到中心叠加", func() {
						tinadecui.ButtonWith(c, "添加叠层", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonPrimary,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconPlus,
							OnClick: func() {
								a.State.AddItemToStack(sl.ID)
								a.syncAll()
							},
						})
					}, func() {
						if sl.StackCount() > 1 {
							a.renderStackAutoRotateCard(c, t, sl)
						}
						for i, item := range items {
							idx := i
							isActive := idx == activeIdx
							rowBG := t.Raised
							if isActive {
								rowBG = t.Selected
							}
							row := ui.Row().
								Style(s.Of(
									s.Width(s.Fill),
									s.Padding(tinadecui.Space(2), tinadecui.Space(3)),
									s.Gap(tinadecui.Space(2)),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Radius(tinadecui.RadiusControlMD),
									s.Background(rowBG),
									s.BorderWidth(1),
									s.BorderColor(func() s.Color {
										if isActive {
											return t.Accent
										}
										return t.BorderCard
									}()),
									s.Cursor(s.CursorPointer),
									ui.Animate(&tinadecui.MotionColors),
								)).
								OnClick(func() {
									a.State.SetStackIndex(sl.ID, idx)
									a.syncAll()
								})
							row.Children(func() {
								ui.Row().
									Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)), s.Grow(1), s.MinWidth(0))).
									Children(func() {
										tinadecui.Badge(c, fmt.Sprintf("%d", idx+1), func() tinadecui.Tone {
											if isActive {
												return tinadecui.ToneInfo
											}
											return tinadecui.ToneNeutral
										}())
										ui.Text(item.Label).Style(s.Of(
											s.FontSize(t.Type.Compact),
											s.FontWeight(s.Semibold),
											s.TextColor(t.TextPrimary),
											s.SingleLine(true),
										))
										if isActive {
											tinadecui.Badge(c, "当前", tinadecui.ToneSuccess)
										}
									})
								ui.Row().
									Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(1)), s.NoShrink(true))).
									Children(func() {
										if len(items) > 1 {
											tinadecui.ButtonWith(c, "拆出", tinadecui.ButtonOptions{
												Variant: tinadecui.ButtonSecondary,
												Size:    tinadecui.SizeSM,
												Icon:    tinadecui.IconExternalLink,
												OnClick: func() {
													a.State.UnstackItem(sl.ID, idx)
													a.syncAll()
												},
											})
										}
										tinadecui.ButtonWith(c, "", tinadecui.ButtonOptions{
											Variant:  tinadecui.ButtonGhost,
											Size:     tinadecui.SizeSM,
											Icon:     tinadecui.IconTrash,
											Tooltip:  "移出该层",
											Disabled: len(items) <= 1,
											OnClick: func() {
												a.State.RemoveStackItem(sl.ID, idx)
												a.syncAll()
											},
										})
									})
							})
						}
						if len(items) > 1 {
							ui.Row().
								Style(s.Of(s.Gap(tinadecui.Space(2)), s.Padding(tinadecui.Space(1), 0, 0, 0))).
								Children(func() {
									tinadecui.ButtonWith(c, "上移当前层", tinadecui.ButtonOptions{
										Variant:  tinadecui.ButtonSecondary,
										Size:     tinadecui.SizeSM,
										Icon:     tinadecui.IconChevronLeft,
										Disabled: activeIdx <= 0,
										OnClick: func() {
											a.State.MoveStackItem(sl.ID, activeIdx, -1)
											a.syncAll()
										},
									})
									tinadecui.ButtonWith(c, "下移当前层", tinadecui.ButtonOptions{
										Variant:  tinadecui.ButtonSecondary,
										Size:     tinadecui.SizeSM,
										Icon:     tinadecui.IconChevronRight,
										Disabled: activeIdx >= len(items)-1,
										OnClick: func() {
											a.State.MoveStackItem(sl.ID, activeIdx, 1)
											a.syncAll()
										},
									})
									tinadecui.ButtonWith(c, "展开叠放视图", tinadecui.ButtonOptions{
										Variant: tinadecui.ButtonOutline,
										Size:    tinadecui.SizeSM,
										Icon:    tinadecui.IconFocusLayer,
										OnClick: func() {
											_, _, ownerDesktop := a.State.slotPtrAndSlice(sl.ID)
											a.openStackOverlayAnimated(nil, sl.ID, ownerDesktop)
										},
									})
								})
						}
					})
				})

				ui.Row().
					Style(s.Of(s.Gap(tinadecui.Space(2)))).
					Children(func() {
						tinadecui.ButtonWith(c, "添加新插槽", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonPrimary,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconPlus,
							OnClick: func() {
								a.State.AddSlot(2, 2)
								a.syncAll()
							},
						})
						tinadecui.ButtonWith(c, "复制当前插槽", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonSecondary,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconCopy,
							OnClick: func() {
								a.State.DuplicateSelectedSlot()
								a.syncAll()
							},
						})
						tinadecui.ButtonWith(c, "删除插槽", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonDanger,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconTrash,
							OnClick: func() {
								a.State.RemoveSelectedSlot()
								a.syncAll()
							},
						})
					})
			})
	})
}

func (a *App) renderWindowWallpaperPage(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	a.renderStartupTraySettingsCard(c)

	renderIconSection(c, iconMonitor, "双模式运行（可并存）", "看板模式是无边框悬浮组件板，桌面模式是全屏壁纸桌面，两者可独立开启或关闭", nil, func() {
		ui.DynamicOn(func() string {
			_ = a.settingsRevSig.Get()
			return fmt.Sprintf("%v|%v|%d", a.BoardOpen(), a.DesktopOpen(), a.State.BoardLayer)
		}, func(string) {
			renderToggleRowWithDesc(c, tinadecui.IconGrid, "看板模式", "无边框悬浮组件板，编辑模式下可拖动与缩放", a.BoardOpen(), func() {
				if a.BoardOpen() {
					a.CloseBoardMode()
				} else {
					a.OpenBoardMode()
				}
			})
			renderToggleRowWithDesc(c, iconMonitor, "桌面模式", "全屏自定义壁纸桌面，可与看板模式并存", a.DesktopOpen(), func() {
				a.ToggleDesktopMode()
			})
			renderToggleRowWithDesc(c, tinadecui.IconShield, "屏蔽 Windows 边缘手势", "全屏桌面模式下禁用系统侧滑（通知中心/任务视图），减少误触", a.State.BlockWinGestures, func() {
				a.State.ToggleBlockWinGestures()
				a.applyWindowAppearance()
				a.syncAll()
			})

			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 0, 2, 0))).
				Children(func() {
					ui.Text("看板窗口层级").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
					tinadecui.SegmentedTabsControlled(c, int(a.State.BoardLayer), []string{"常规", "置底", "置顶"}, func(idx int) {
						next := BoardLayer(idx)
						if next != a.State.BoardLayer {
							a.State.SetBoardLayer(next)
							a.applyWindowAppearance()
							a.syncAll()
						}
					})
				})
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(tinadecui.Space(2)), s.Padding(6, 0, 2, 0), s.Wrap(true))).
				Children(func() {
					ui.Text("看板窗口尺寸与位置").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
					ui.Row().Style(s.Of(s.Gap(tinadecui.Space(1)), s.Align(s.Center), s.Wrap(true))).Children(func() {
						for _, pr := range boardSizePresets() {
							p := pr
							tinadecui.ButtonWith(c, p.Label, tinadecui.ButtonOptions{
								Variant:  tinadecui.ButtonSecondary,
								Size:     tinadecui.SizeSM,
								Icon:     p.Icon,
								Disabled: !a.State.EditMode,
								Tooltip:  fmt.Sprintf("编辑模式下平滑切换看板为 %d×%d", p.Width, p.Height),
								OnClick: func() {
									a.AnimateBoardBoundsTo(p.Width, p.Height)
								},
							})
						}
						adjLabel := "进入编辑并调整"
						if a.State.EditMode {
							adjLabel = "进入调整"
						}
						tinadecui.ButtonWith(c, adjLabel, tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonPrimary,
							Size:    tinadecui.SizeSM,
							Icon:    iconFrameResize,
							Tooltip: "开启编辑模式并在看板窗口上显示四角与四边调整手柄",
							OnClick: func() {
								a.EnterBoardAdjustFromSettings()
							},
						})
					})
				})
			ui.Text("提示：非编辑模式下看板位置与大小已锁定，防止误触；进入编辑模式后，可通过 Dock 左侧抓手、长按 Dock 栏约 0.22 秒拖动位置，或点击「调整」缩放窗口。").
				Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
		})
	})

	renderIconSection(c, tinadecui.IconImage, "桌面壁纸", "支持图片（PNG/JPG/WebP）、动图（GIF/APNG）与原生硬解视频（MP4/MOV）", func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			kind := ClassifyWallpaper(a.State.WallpaperPath)
			tone := tinadecui.ToneNeutral
			if kind != WallpaperNone {
				tone = tinadecui.ToneSuccess
			}
			tinadecui.Badge(c, kind.Label(), tone)
		})
	}, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Gap(tinadecui.Space(2)), s.Align(s.Center))).
				Children(func() {
					tinadecui.ButtonWith(c, "选择壁纸", tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonPrimary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconImage,
						OnClick: func() {
							a.pickWallpaperFile(c)
						},
					})
					tinadecui.ButtonWith(c, "清除壁纸", tinadecui.ButtonOptions{
						Variant:  tinadecui.ButtonSecondary,
						Size:     tinadecui.SizeSM,
						Icon:     tinadecui.IconTrash,
						Disabled: a.State.WallpaperPath == "",
						OnClick: func() {
							a.State.ClearWallpaper()
							a.ensureWallpaperLoaded()
							a.bumpWallpaper()
							a.syncAll()
						},
					})
					ui.Spacer()
					name := "未选择文件"
					if a.State.WallpaperPath != "" {
						name = filepath.Base(a.State.WallpaperPath)
					}
					ui.Text(name).Style(s.Of(
						s.FontSize(t.Type.Meta),
						s.TextColor(t.TextMuted),
						s.SingleLine(true),
					))
				})
			if a.wallpaperErr != "" {
				ui.Text(a.wallpaperErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.Danger)))
			}
		})

		blurSig := a.sliderSig("wpBlur", float64(a.State.WallpaperBlur))
		dimSig := a.sliderSig("wpDim", float64(int(float64(a.State.WallpaperDim)*100+0.5)))

		a.renderSliderRow(c, tinadecui.IconSliders, "壁纸模糊度", blurSig, 0, 40, 2,
			func(v float64) string { return fmt.Sprintf("%.0f DIP", math.Round(v)) },
			func(v float64) {
				next := float32(math.Round(v))
				if a.State.WallpaperBlur != next {
					a.State.SetWallpaperBlur(next)
					a.bumpWallpaper()
				}
			},
		)
		a.renderSliderRow(c, tinadecui.IconSun, "壁纸遮罩暗度", dimSig, 0, 75, 5,
			func(v float64) string { return fmt.Sprintf("%.0f%%", math.Round(v)) },
			func(v float64) {
				next := float32(math.Round(v)) / 100
				if a.State.WallpaperDim != next {
					a.State.SetWallpaperDim(next)
					a.bumpWallpaper()
				}
			},
		)
	})

	vibSub := "仅看板模式生效 · 系统原生 Vibrancy Backdrop"
	if a.State.WindowMode == WindowModeDesktop {
		vibSub = "桌面模式已自动禁用窗口透视，切回看板模式后恢复"
	}
	renderIconSection(c, tinadecui.IconLayers, "窗口背景透视", vibSub, nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			vibIdx := int(a.State.Vibrancy)
			tinadecui.SegmentedTabsControlled(c, vibIdx, []string{"不透明", "亚克力", "云母"}, func(idx int) {
				mode := VibrancyMode(idx)
				if mode != a.State.Vibrancy {
					a.State.SetVibrancy(mode)
					a.applyWindowAppearance()
					a.syncAll()
				}
			})
		})
	})
}

func formatCoordShort(lat, lon float64) string {
	ns := "N"
	if lat < 0 {
		ns = "S"
		lat = -lat
	}
	ew := "E"
	if lon < 0 {
		ew = "W"
		lon = -lon
	}
	return fmt.Sprintf("%.2f°%s, %.2f°%s", lat, ns, lon, ew)
}

func formatTempDelta(deltaC float64, unit string) string {
	d := math.Abs(deltaC)
	if unit == "F" {
		d = d * 9 / 5
	}
	return fmt.Sprintf("%.0f°", math.Round(d))
}

func (a *App) applySelectedWeatherCity(city string, lat, lon float64) {
	a.State.UpdateWeather(func(wc *grid.WeatherConfig) {
		wc.City = city
		wc.Lat = lat
		wc.Lon = lon
	})
	a.triggerWeatherFetch(city, lat, lon, true)
	a.bumpWeather()
	a.bumpSettings()
}

func (a *App) renderWeatherSettingsPage(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	// 1. Live Weather Hero Card (weather-app style overview + metrics + hourly & 3-day forecasts).
	ui.DynamicOn(func() string {
		_ = a.settingsRevSig.Get()
		_ = a.weatherRevSig.Get()
		return fmt.Sprintf("%s|%.4f|%.4f|%s",
			a.State.Weather.City, a.State.Weather.Lat, a.State.Weather.Lon, a.State.Weather.Unit)
	}, func(string) {
		city, lat, lon := a.globalWeatherCoords()
		unit := a.State.Weather.Unit
		if unit != "F" {
			unit = "C"
		}
		snap := a.getWeatherSnapshot(city, lat, lon, a.clockNow())
		condLabel, condIcon, condTint := wmoInfo(snap.Code, snap.IsDay)
		statusText := i18n.T("weather.live")
		statusTone := tinadecui.ToneSuccess
		if !snap.Live {
			statusText = i18n.T("weather.offline")
			statusTone = tinadecui.ToneNeutral
		}
		updatedLabel := i18n.T("weather.waiting")
		if snap.Live && !snap.FetchedAt.IsZero() {
			updatedLabel = snap.FetchedAt.Format("15:04")
		}
		rangeLabel := i18n.T("weather.dayRange")
		if !snap.IsDay {
			rangeLabel = i18n.T("weather.nightRange")
		}

		heroBg := t.Panel.Alpha(0.94)
		hero := ui.Column().
			Style(s.Of(
				s.Width(s.Fill),
				s.Padding(tinadecui.Space(4)+2),
				s.Gap(tinadecui.Space(4)),
				s.Radius(tinadecui.RadiusCard+2),
				s.Background(heroBg),
				s.BorderWidth(1),
				s.BorderColor(condTint.Alpha(0.26)),
				s.Overflow(s.Clip),
				s.Enter(s.Of(s.Opacity(0), s.Y(8))),
				ui.Animate(&settingsPageTransition),
			))
		tinadecui.ApplySurfaceMaterial(hero, t, tinadecui.SurfaceCard)
		// Subtle atmospheric wash in the top-left corner echoing the current sky condition.
		hero.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{
				Angle: 135,
				Oklab: true,
				Stops: []ui.GradientStop{
					{At: 0, Color: condTint.Alpha(0.15)},
					{At: 0.48, Color: condTint.Alpha(0.05)},
					{At: 1, Color: s.Transparent},
				},
			}, tinadecui.RadiusCard+2)
		})
		hero.Children(func() {
			// Header: city name + coords + live status + refresh button.
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12))).
				Children(func() {
					ui.Column().Style(s.Of(s.Gap(3), s.MinWidth(0), s.Grow(1))).Children(func() {
						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.Wrap(true))).Children(func() {
							ui.Text(city).Style(s.Of(
								s.FontSize(20),
								s.FontWeight(s.Bold),
								s.TextColor(t.TextPrimary),
								s.SingleLine(true),
							))
							tinadecui.Badge(c, statusText, statusTone)
						})
						ui.Text(fmt.Sprintf("%s  ·  %s", formatCoordShort(lat, lon), updatedLabel)).Style(s.Of(
							s.FontSize(11),
							s.TextColor(t.TextMuted),
							s.SingleLine(true),
						))
					})
					tinadecui.ButtonWith(c, i18n.T("weather.refresh"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonSecondary,
						Size:    tinadecui.SizeSM,
						Icon:    iconRefresh,
						OnClick: func() {
							a.triggerWeatherFetch(city, lat, lon, true)
							a.State.ToastMessage = "正在刷新 " + city + " 天气实况"
							a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
						},
					})
				})

			// Main reading split: bold temperature + sky condition on left, 2×2 metric tiles on right.
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(16))).
				Children(func() {
					// Left primary temperature readout.
					ui.Row().
						Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(14))).
						Children(func() {
							ui.Box().
								Style(s.Of(
									s.Size(56),
									s.Radius(16),
									s.Background(condTint.Alpha(0.14)),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.NoShrink(true),
								)).
								Children(func() {
									ui.Icon(condIcon).Style(s.Of(s.Size(30), s.TextColor(condTint)))
								})
							ui.Column().Style(s.Of(s.Gap(2), s.MinWidth(0))).Children(func() {
								ui.Row().Style(s.Of(s.Align(s.End), s.Gap(8))).Children(func() {
									ui.Text(formatTemp(snap.TempC, unit)).Style(s.Of(
										s.FontSize(42),
										s.FontWeight(s.Bold),
										s.TextColor(t.TextPrimary),
										s.LineHeight(1.0),
									))
									ui.Text(condLabel).Style(s.Of(
										s.FontSize(15),
										s.FontWeight(s.Semibold),
										s.TextColor(t.TextSecondary),
										s.Padding(0, 0, 5, 0),
									))
								})
								ui.Text(fmt.Sprintf("最高 %s  ·  最低 %s  ·  °%s", formatTemp(snap.MaxC, unit), formatTemp(snap.MinC, unit), unit)).Style(s.Of(
									s.FontSize(12),
									s.TextColor(t.TextMuted),
									s.SingleLine(true),
								))
							})
						})

					// Right 2×2 key telemetry grid.
					tile := func(ic *ui.SVG, icTint s.Color, label, val string) {
						ui.Row().
							Style(s.Of(
								s.Grow(1),
								s.Basis(0),
								s.MinWidth(0),
								s.Padding(9, 11),
								s.Gap(8),
								s.Align(s.Center),
								s.Radius(tinadecui.RadiusControlMD),
								s.Background(t.Raised.Alpha(0.62)),
								s.BorderWidth(1),
								s.BorderColor(t.BorderDefault.Alpha(0.32)),
							)).
							Children(func() {
								ui.Icon(ic).Style(s.Of(s.Size(15), s.TextColor(icTint), s.NoShrink(true)))
								ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
									ui.Text(label).Style(s.Of(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true)))
									ui.Text(val).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
								})
							})
					}
					ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8))).Children(func() {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
							tile(iconSun, s.RGB(251, 146, 60), i18n.T("weather.feels"), formatTemp(snap.FeelsC, unit))
							tile(iconDroplets, s.RGB(56, 189, 248), i18n.T("weather.humidity"), fmt.Sprintf("%d%%", snap.Humidity))
						})
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
							tile(iconWind, s.RGB(148, 163, 184), i18n.T("weather.wind"), fmt.Sprintf("%.1f km/h", snap.WindKMH))
							tile(iconClock, condTint, rangeLabel, formatTempDelta(snap.MaxC-snap.MinC, unit))
						})
					})
				})

			// Forecast strip divider.
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(t.BorderDefault.Alpha(0.35))))

			// Lower forecast split: Hourly timeline (left) | 3-Day temperature range bars (right).
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Align(s.Stretch))).Children(func() {
				// Hourly forecast strip.
				ui.Column().Style(s.Of(s.Grow(1.15), s.Basis(0), s.MinWidth(0), s.Gap(8))).Children(func() {
					ui.Text(i18n.T("weather.hourly")).Style(s.Of(
						s.FontSize(11.5),
						s.FontWeight(s.Semibold),
						s.TextColor(t.TextSecondary),
					))
					hMin, hMax := 1e9, -1e9
					for _, hp := range snap.Hourly {
						if hp.TempC < hMin {
							hMin = hp.TempC
						}
						if hp.TempC > hMax {
							hMax = hp.TempC
						}
					}
					hSpan := max(1.0, hMax-hMin)
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Justify(s.SpaceBetween))).Children(func() {
						for i, hp := range snap.Hourly {
							_, hi, ht := wmoInfo(hp.Code, snap.IsDay)
							frac := float32((hp.TempC - hMin) / hSpan)
							barH := 10 + frac*20
							cellBG := t.Raised.Alpha(0.38)
							if i == 0 {
								cellBG = condTint.Alpha(0.14)
							}
							ui.Column().
								Style(s.Of(
									s.Grow(1),
									s.Basis(0),
									s.MinWidth(0),
									s.Padding(8, 4),
									s.Gap(6),
									s.Align(s.Center),
									s.Radius(tinadecui.RadiusControl),
									s.Background(cellBG),
								)).
								Children(func() {
									ui.Text(hp.Label).Style(s.Of(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true)))
									ui.Icon(hi).Style(s.Of(s.Size(16), s.TextColor(ht)))
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Justify(s.End))).Children(func() {
										ui.Box().Style(s.Of(s.Width(6), s.Height(barH), s.Radius(3), s.Background(ht.Alpha(0.85))))
									})
									ui.Text(formatTemp(hp.TempC, unit)).Style(s.Of(
										s.FontSize(12),
										s.FontWeight(s.Semibold),
										s.TextColor(t.TextPrimary),
										s.SingleLine(true),
									))
								})
						}
					})
				})

				// Vertical hairline divider.
				ui.Box().Style(s.Of(s.Width(1), s.Background(t.BorderDefault.Alpha(0.32)), s.Shrink(0)))

				// 3-Day forecast with aligned range bars.
				ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8))).Children(func() {
					ui.Text(i18n.T("weather.daily")).Style(s.Of(
						s.FontSize(11.5),
						s.FontWeight(s.Semibold),
						s.TextColor(t.TextSecondary),
					))
					gMin, gMax := 1e9, -1e9
					for _, dp := range snap.Daily {
						if dp.MinC < gMin {
							gMin = dp.MinC
						}
						if dp.MaxC > gMax {
							gMax = dp.MaxC
						}
					}
					gSpan := max(1.0, gMax-gMin)
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Grow(1), s.Justify(s.Center))).Children(func() {
						for _, dp := range snap.Daily {
							dLabel, di, dt := wmoInfo(dp.Code, true)
							leftPct := float32(max(0, min(1, (dp.MinC-gMin)/gSpan))) * 100
							widthPct := float32(max(0.14, min(1, (dp.MaxC-dp.MinC)/gSpan))) * 100
							if leftPct+widthPct > 100 {
								leftPct = 100 - widthPct
							}
							ui.Row().
								Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).
								Children(func() {
									ui.Text(dp.Label).Style(s.Of(s.Width(32), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary), s.NoShrink(true)))
									ui.Icon(di).Style(s.Of(s.Size(15), s.TextColor(dt), s.NoShrink(true)))
									ui.Text(dLabel).Style(s.Of(s.Width(28), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true), s.NoShrink(true)))
									ui.Text(formatTemp(dp.MinC, unit)).Style(s.Of(s.Width(26), s.FontSize(11.5), s.TextColor(t.TextMuted), s.NoShrink(true)))
									ui.Box().
										Style(s.Of(
											s.Grow(1),
											s.MinWidth(36),
											s.Height(6),
											s.Radius(3),
											s.Background(t.Raised),
											s.Overflow(s.Clip),
										)).
										Children(func() {
											ui.Box().Style(s.Of(
												s.Position(s.Absolute),
												s.Top(0),
												s.Bottom(0),
												s.Left(s.Percent(leftPct)),
												s.Width(s.Percent(widthPct)),
												s.Radius(3),
												s.Background(dt.Alpha(0.9)),
											))
										})
									ui.Text(formatTemp(dp.MaxC, unit)).Style(s.Of(s.Width(26), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.NoShrink(true)))
								})
						}
					})
				})
			})
		})
	})

	// 2. Scientific City Search & Preset Picker Card.
	renderIconSection(c, iconSearch, i18n.T("weather.card.title"), i18n.T("weather.card.sub"), nil, func() {
		ui.DynamicOn(func() string {
			_ = a.settingsRevSig.Get()
			return fmt.Sprintf("%s|%v|%d|%s",
				a.State.Weather.City, a.weatherSearching, len(a.weatherSearchResults), a.weatherSearchErr)
		}, func(string) {
			city, _, _ := a.globalWeatherCoords()

			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					ui.TextInput(a.weatherQuerySig).
						Placeholder(i18n.T("weather.search.ph")).
						OnSubmit(func() {
							a.runWeatherCitySearch(a.weatherQuerySig.Peek())
						}).
						Style(s.Of(s.Width(s.Fill)))
				})
				searchLbl := i18n.T("common.search")
				if a.weatherSearching {
					searchLbl = i18n.T("common.searching")
				}
				tinadecui.ButtonWith(c, searchLbl, tinadecui.ButtonOptions{
					Variant:  tinadecui.ButtonPrimary,
					Size:     tinadecui.SizeSM,
					Icon:     iconSearch,
					Disabled: a.weatherSearching,
					OnClick: func() {
						a.runWeatherCitySearch(a.weatherQuerySig.Peek())
					},
				})
			})

			if a.weatherSearchErr != "" {
				ui.Row().
					Style(s.Of(
						s.Width(s.Fill),
						s.Padding(8, 10),
						s.Gap(6),
						s.Align(s.Center),
						s.Radius(tinadecui.RadiusControl),
						s.Background(t.Danger.Alpha(0.09)),
					)).
					Children(func() {
						ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(14), s.TextColor(t.Danger), s.NoShrink(true)))
						ui.Text(a.weatherSearchErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextPrimary)))
					})
			}

			if len(a.weatherSearchResults) > 0 {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					ui.Text(i18n.T("weather.search.results")).Style(s.Of(s.FontSize(11), s.TextColor(t.TextMuted)))
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
						for _, r := range a.weatherSearchResults {
							res := r
							metaParts := formatCoordShort(res.Lat, res.Lon)
							if res.Admin1 != "" && res.Country != "" {
								metaParts = fmt.Sprintf("%s · %s  ·  %s", res.Admin1, res.Country, metaParts)
							} else if res.Country != "" {
								metaParts = fmt.Sprintf("%s  ·  %s", res.Country, metaParts)
							}
							row := ui.Row().
								Role(ui.RoleButton).
								Label(res.Name).
								Style(s.Of(
									s.Width(s.Fill),
									s.Padding(8, 12),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(10),
									s.Radius(tinadecui.RadiusControlMD),
									s.Background(t.Raised.Alpha(0.6)),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Of(s.Background(t.Selected))),
									ui.Animate(&slotMicroTransition),
								)).
								OnClick(func() {
									a.weatherSearchResults = nil
									a.weatherSearchErr = ""
									a.applySelectedWeatherCity(res.Name, res.Lat, res.Lon)
								})
							row.Children(func() {
								ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
									ui.Text(res.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
									ui.Text(metaParts).Style(s.Of(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true)))
								})
								tinadecui.Badge(c, i18n.T("weather.search.set"), tinadecui.ToneInfo)
							})
						}
					})
				})
			}

			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Text(i18n.T("weather.presets")).Style(s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(t.TextMuted)))
				// Balanced 3-column grid for neat, scientific alignment.
				for rowStart := 0; rowStart < len(presetWeatherCities); rowStart += 3 {
					end := min(len(presetWeatherCities), rowStart+3)
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						for i := rowStart; i < end; i++ {
							p := presetWeatherCities[i]
							active := city == p.Name
							snapP := a.peekWeatherSnapshot(p.Name, p.Lat, p.Lon, a.clockNow())
							_, pi, pt := wmoInfo(snapP.Code, snapP.IsDay)
							bg := t.Raised.Alpha(0.55)
							borderC := t.BorderDefault.Alpha(0.32)
							if active {
								bg = t.Selected
								borderC = t.Accent.Alpha(0.55)
							}
							tile := ui.Row().
								Role(ui.RoleButton).
								Label(p.Name).
								Style(s.Of(
									s.Grow(1),
									s.Basis(0),
									s.MinWidth(0),
									s.Padding(9, 12),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(6),
									s.Radius(tinadecui.RadiusControlMD),
									s.Background(bg),
									s.BorderWidth(1),
									s.BorderColor(borderC),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Of(s.Background(t.Selected.Alpha(0.85)))),
									ui.Animate(&slotMicroTransition),
								)).
								OnClick(func() {
									a.applySelectedWeatherCity(p.Name, p.Lat, p.Lon)
								})
							tile.Children(func() {
								ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(7), s.MinWidth(0))).Children(func() {
									ui.Icon(pi).Style(s.Of(s.Size(15), s.TextColor(pt), s.NoShrink(true)))
									ui.Text(p.Name).Style(s.Of(
										s.FontSize(12.5),
										s.FontWeight(s.Semibold),
										s.TextColor(t.TextPrimary),
										s.SingleLine(true),
									))
								})
								ui.Text(formatTemp(snapP.TempC, a.State.Weather.Unit)).Style(s.Of(
									s.FontSize(12.5),
									s.FontWeight(s.Medium),
									s.TextColor(t.TextSecondary),
									s.NoShrink(true),
								))
							})
						}
					})
				}
			})
		})
	})

	// 3. Display Units & Visibility Options Card.
	renderIconSection(c, tinadecui.IconSliders, i18n.T("weather.units.title"), i18n.T("weather.units.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			wc := a.State.Weather
			unitIdx := 0
			if wc.Unit == "F" {
				unitIdx = 1
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 0))).Children(func() {
				ui.Column().Style(s.Of(s.Gap(1))).Children(func() {
					ui.Text(i18n.T("weather.units.label")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
					ui.Text(i18n.T("weather.units.desc")).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
				})
				tinadecui.SegmentedTabsControlled(c, unitIdx, []string{i18n.T("weather.unit.c"), i18n.T("weather.unit.f")}, func(next int) {
					u := "C"
					if next == 1 {
						u = "F"
					}
					a.State.UpdateWeather(func(cfg *grid.WeatherConfig) { cfg.Unit = u })
					a.bumpWeather()
					a.bumpSettings()
				})
			})
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Margin(4, 0), s.Background(t.BorderDefault.Alpha(0.35))))
			renderToggleRowWithDesc(c, iconSun, "显示体感温度", "在多日预报等宽屏天气卡片显示体感温度", wc.ShowFeelsLike, func() {
				a.State.UpdateWeather(func(cfg *grid.WeatherConfig) { cfg.ShowFeelsLike = !cfg.ShowFeelsLike })
				a.bumpWeather()
				a.bumpSettings()
			})
			renderToggleRowWithDesc(c, iconDroplets, "显示湿度与风速", "展示空气相对湿度和实时风速", wc.ShowDetails, func() {
				a.State.UpdateWeather(func(cfg *grid.WeatherConfig) { cfg.ShowDetails = !cfg.ShowDetails })
				a.bumpWeather()
				a.bumpSettings()
			})
			renderToggleRowWithDesc(c, iconWind, "显示逐小时趋势", "在方形今日天气卡片显示未来小时温度变化", wc.ShowHourly, func() {
				a.State.UpdateWeather(func(cfg *grid.WeatherConfig) { cfg.ShowHourly = !cfg.ShowHourly })
				a.bumpWeather()
				a.bumpSettings()
			})
		})
	})
}

func (a *App) renderBarsSettingsPage(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)
	renderIconSection(c, iconClock, "顶部通知栏", "自定义通知栏区域高度，可选择不显示任何内容或按项控制", func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			if a.State.StatusBar.HideContent {
				tinadecui.ButtonWith(c, "恢复显示", tinadecui.ButtonOptions{
					Variant: tinadecui.ButtonSecondary,
					Size:    tinadecui.SizeSM,
					OnClick: func() {
						a.State.SetStatusBarHideContent(false)
						a.syncAll()
					},
				})
			} else {
				tinadecui.ButtonWith(c, "全部隐藏", tinadecui.ButtonOptions{
					Variant: tinadecui.ButtonGhost,
					Size:    tinadecui.SizeSM,
					OnClick: func() {
						a.State.SetStatusBarHideContent(true)
						a.syncAll()
					},
				})
			}
		})
	}, func() {
		barHSig := a.sliderSig("statusBarH", float64(a.State.StatusBarHeight()))
		a.renderSliderRow(c, tinadecui.IconSliders, "通知栏高度", barHSig,
			float64(minStatusBarHeight), float64(maxStatusBarHeight), 2,
			func(v float64) string {
				n := int(math.Round(v))
				if n <= 0 {
					return "已收起 (0 DIP)"
				}
				return fmt.Sprintf("%d DIP", n)
			},
			func(v float64) {
				next := float32(math.Round(v))
				if a.State.StatusBarHeight() != next {
					a.State.SetStatusBarHeight(next)
					a.bumpDock()
				}
			},
		)

		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			sb := a.State.StatusBar
			renderToggleRowWithDesc(c, tinadecui.IconSparkles, "显示通知栏内容", "关闭后保留设定高度的空白区域，不显示任何文字或图标", !sb.HideContent, func() {
				a.State.SetStatusBarHideContent(!sb.HideContent)
				a.syncAll()
			})

			if sb.HideContent {
				ui.Text("当前已关闭所有显示内容，上方通知栏仅保留留白高度（把高度滑到 0 DIP 可完全收起）。").
					Style(s.Of(
						s.FontSize(t.Type.Meta),
						s.TextColor(t.TextMuted),
						s.Padding(2, 0, 0, 0),
						s.Enter(s.Of(s.Opacity(0), s.Y(-4))),
						ui.Animate(&slotMicroTransition),
					))
				return
			}

			ui.Column().
				Style(s.Of(
					s.Width(s.Fill),
					s.Gap(tinadecui.Space(2)),
					s.Enter(s.Of(s.Opacity(0), s.Y(-6))),
					s.Exit(s.Of(s.Opacity(0), s.Y(-4))),
					ui.Animate(&slotMicroTransition),
				)).
				Children(func() {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Margin(4, 0), s.Background(t.BorderDefault.Alpha(0.35))))

					renderToggleRowWithDesc(c, iconClock, "显示时间", "顶部通知栏左侧显示当前小时与分钟", sb.ShowClock, func() {
						a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) { cfg.ShowClock = !cfg.ShowClock })
						a.syncAll()
					})
					if sb.ShowClock {
						renderToggleRowWithDesc(c, tinadecui.IconSparkles, "显示秒数", "在时间后实时显示 :SS 秒数", sb.ShowSeconds, func() {
							a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) { cfg.ShowSeconds = !cfg.ShowSeconds })
							a.syncAll()
						})
					}
					renderToggleRowWithDesc(c, iconCalendar, "显示日期与星期", "例如 12/21 周一", sb.ShowDate, func() {
						a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) { cfg.ShowDate = !cfg.ShowDate })
						a.syncAll()
					})
					renderToggleRowWithDesc(c, tinadecui.IconGrid, "显示网格规格", "显示当前窗口容纳的列×行数", sb.ShowGridInfo, func() {
						a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) { cfg.ShowGridInfo = !cfg.ShowGridInfo })
						a.syncAll()
					})
					renderToggleRowWithDesc(c, tinadecui.IconLayers, "显示组件数量", "统计当前桌面放置的组件总数", sb.ShowSlotCount, func() {
						a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) { cfg.ShowSlotCount = !cfg.ShowSlotCount })
						a.syncAll()
					})
					renderToggleRowWithDesc(c, iconMonitor, "显示当前模式", "标识「看板」或「桌面」", sb.ShowMode, func() {
						a.State.UpdateStatusBar(func(cfg *grid.StatusBarConfig) { cfg.ShowMode = !cfg.ShowMode })
						a.syncAll()
					})
				})
		})
	})

	renderIconSection(c, tinadecui.IconSliders, "底部 Dock 栏", "拖动滑块实时调节 Dock 栏高度与控件尺寸，桌面网格高度自动适配", nil, func() {
		dockSig := a.sliderSig("dockSize", float64(a.State.DockHeight()))
		a.renderSliderRow(c, tinadecui.IconSliders, "Dock 栏大小", dockSig,
			float64(minDockHeight), float64(maxDockHeight), 2,
			func(v float64) string { return fmt.Sprintf("%.0f DIP", math.Round(v)) },
			func(v float64) {
				next := float32(math.Round(v))
				if a.State.DockHeight() != next {
					a.State.SetDockSize(next)
					a.bumpDock()
				}
			},
		)
	})
}

func (a *App) renderAppearanceSettingsPage(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)
	themeIcon := tinadecui.IconSun
	if a.State.DarkMode {
		themeIcon = tinadecui.IconMoon
	}

	renderIconSection(c, iconGlobe, i18n.T("lang.title"), i18n.T("lang.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			curPref := i18n.NormalizePreference(a.State.Language)
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(8))).Children(func() {
				for _, opt := range i18n.Options() {
					o := opt
					lbl := o.Label
					if o.Code == i18n.LangAuto {
						lbl = i18n.T("common.auto")
					}
					tinadecui.TagPill(c, lbl, curPref == o.Code, func() {
						a.applyLanguage(o.Code)
						a.State.SaveLayout()
						a.syncAll()
					})
				}
			})
		})
	})

	renderIconSection(c, themeIcon, i18n.T("appearance.theme.title"), i18n.T("appearance.theme.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			modeIdx := 0
			if a.State.DarkMode {
				modeIdx = 1
			}
			tinadecui.SegmentedTabsControlled(c, modeIdx, []string{i18n.T("appearance.theme.light"), i18n.T("appearance.theme.dark")}, func(idx int) {
				wantDark := idx == 1
				if wantDark != a.State.DarkMode {
					a.State.ToggleDarkMode()
					a.applyWindowAppearance()
					a.syncAll()
				}
			})
		})
	})

	renderIconSection(c, tinadecui.IconSparkles, i18n.T("appearance.material.title"), i18n.T("appearance.material.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			matIdx := int(a.State.SurfaceMaterial)
			tinadecui.SegmentedTabsControlled(c, matIdx, []string{i18n.T("appearance.material.none"), i18n.T("appearance.material.frost"), i18n.T("appearance.material.glass")}, func(idx int) {
				m := tinadecui.SurfaceMaterial(idx)
				if m != a.State.SurfaceMaterial {
					a.State.SetSurfaceMaterial(m)
					a.syncAll()
				}
			})
		})
	})

	renderIconSection(c, tinadecui.IconLayers, i18n.T("appearance.stack.title"), i18n.T("appearance.stack.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			renderToggleRowWithDesc(c, tinadecui.IconSparkles, i18n.T("appearance.stack.toggle"), i18n.T("appearance.stack.desc"), a.State.StackTiltEnabled, func() {
				a.State.ToggleStackTilt()
				a.syncAll()
			})
		})
	})

	renderIconSection(c, tinadecui.IconSparkles, i18n.T("appearance.logo.title"), i18n.T("appearance.logo.sub"), nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Gap(tinadecui.Space(2)+2),
				)).
				Children(func() {
					for _, st := range resources.AllLogoStyles() {
						styleOption := st
						active := a.State.LogoStyle == styleOption
						bg := t.Raised
						border := t.BorderCard
						borderW := float32(1)
						if active {
							bg = t.Selected
							border = t.Accent
							borderW = 2
						}
						card := ui.Column().
							Style(s.Of(
								s.Grow(1),
								s.Basis(0),
								s.MinWidth(0),
								s.Padding(tinadecui.Space(3)),
								s.Gap(tinadecui.Space(2)),
								s.Align(s.Center),
								s.Radius(tinadecui.RadiusCard),
								s.Background(bg),
								s.BorderWidth(borderW),
								s.BorderColor(border),
								s.Cursor(s.CursorPointer),
								ui.Animate(&tinadecui.MotionColors),
							)).
							Role(ui.RoleButton).
							Label(styleOption.Label()).
							OnClick(func() {
								if a.State.LogoStyle != styleOption {
									a.State.SetLogoStyle(styleOption)
									a.syncAll()
								}
							})
						card.Children(func() {
							if svg := resources.BrandSVGStyle(styleOption); svg != nil {
								ui.Image(svg).Fit(ui.Contain).Style(s.Size(44))
							}
							ui.Text(styleOption.Label()).Style(s.Of(
								s.FontSize(t.Type.Compact),
								s.FontWeight(s.Semibold),
								s.TextColor(t.TextPrimary),
								s.MaxLines(1),
							))
							ui.Text(styleOption.Description()).Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.TextColor(t.TextMuted),
								s.MaxLines(1),
							))
						})
					}
				})
		})
	})

	renderIconSection(c, tinadecui.IconFileText, i18n.T("appearance.font.title"), i18n.T("appearance.font.sub"), func() {
		tinadecui.ButtonWith(c, i18n.T("common.reset"), tinadecui.ButtonOptions{
			Variant: tinadecui.ButtonGhost,
			Size:    tinadecui.SizeSM,
			Icon:    tinadecui.IconRefresh,
			OnClick: func() {
				a.fontDragging = false
				a.State.ResetBodyFont()
				a.syncAll()
			},
		})
	}, func() {
		fontSig := a.sliderSig("fontSize", float64(tinadecui.ClampBodyFont(a.State.BodyFontSize)))
		sliderEl := a.renderSliderRow(c, tinadecui.IconFileText, i18n.T("appearance.font.label"), fontSig,
			float64(tinadecui.MinBodyFont), float64(tinadecui.MaxBodyFont), float64(tinadecui.FontSliderStep),
			func(v float64) string {
				clamped := tinadecui.ClampBodyFont(float32(v))
				return fmt.Sprintf("%d%% · %.1f px", tinadecui.FontScalePercent(clamped), clamped)
			},
			func(v float64) {
				a.State.BodyFontSize = tinadecui.ClampBodyFont(float32(v))
				if !a.fontDragging {
					a.syncAll()
				}
			},
		)
		sliderEl.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				a.fontDragging = true
			case ui.PointerRelease, ui.PointerCancel:
				if a.fontDragging {
					a.fontDragging = false
					a.syncAll()
				}
			}
		})
	})
}

func renderIconSection(c *ui.Context, icon *ui.SVG, title, subtitle string, trailing func(), body func()) {
	t := tinadecui.CurrentTokens(c)
	card := ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Padding(tinadecui.Space(4)),
			s.Gap(tinadecui.Space(3)),
			s.Radius(tinadecui.RadiusCard),
			s.Background(t.Panel.Alpha(0.92)),
			s.BorderWidth(1),
			s.BorderColor(t.BorderCard),
			s.Enter(s.Of(s.Opacity(0), s.Y(8))),
			ui.Animate(&settingsPageTransition),
		))
	tinadecui.ApplySurfaceMaterial(card, t, tinadecui.SurfaceCard)
	card.Children(func() {
		ui.Row().
			Style(s.Of(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(tinadecui.Space(2)),
			)).
			Children(func() {
				ui.Row().
					Style(s.Of(
						s.Grow(1),
						s.MinWidth(0),
						s.Align(s.Center),
						s.Gap(tinadecui.Space(2)+2),
					)).
					Children(func() {
						if icon != nil {
							ui.Box().
								Style(s.Of(
									s.Size(28),
									s.Radius(tinadecui.RadiusControl),
									s.Background(t.Raised),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.NoShrink(true),
								)).
								Children(func() {
									ui.Icon(icon).Style(s.Of(
										s.Size(14),
										s.TextColor(t.TextPrimary),
									))
								})
						}
						ui.Column().
							Style(s.Of(s.Gap(1), s.MinWidth(0))).
							Children(func() {
								ui.Text(title).Style(s.Of(
									s.FontSize(t.Type.Section),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.MaxLines(1),
								))
								if subtitle != "" {
									ui.Text(subtitle).Style(s.Of(
										s.FontSize(t.Type.Meta),
										s.TextColor(t.TextMuted),
										s.MaxLines(1),
									))
								}
							})
					})
				if trailing != nil {
					trailing()
				}
			})
		if body != nil {
			body()
		}
	})
}

func (a *App) renderSliderRow(
	c *ui.Context,
	icon *ui.SVG,
	label string,
	sig *ui.Signal[float64],
	lo, hi, step float64,
	format func(float64) string,
	onChange func(float64),
) ui.Element {
	t := tinadecui.CurrentTokens(c)
	var sliderEl ui.Element

	ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Gap(tinadecui.Space(1)),
			s.Padding(tinadecui.Space(1), 0),
		)).
		Children(func() {
			ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(tinadecui.Space(2)),
				)).
				Children(func() {
					ui.Row().
						Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)), s.Grow(1), s.MinWidth(0))).
						Children(func() {
							if icon != nil {
								ui.Icon(icon).Style(s.Of(
									s.Size(14),
									s.TextColor(t.TextMuted),
									s.NoShrink(true),
								))
							}
							ui.Text(label).Style(s.Of(
								s.FontSize(t.Type.Compact),
								s.TextColor(t.TextSecondary),
								s.SingleLine(true),
							))
						})
					ui.DynamicOn(sig.Get, func(v float64) {
						tinadecui.Badge(c, format(v), tinadecui.ToneNeutral)
					})
				})

			sliderEl = ui.StepSlider(sig, lo, hi, step).
				Label(label).
				Style(s.Width(s.Fill)).
				OnChange(func() {
					if onChange != nil {
						onChange(sig.Peek())
					}
				})
		})
	return sliderEl
}

func (a *App) renderIntSliderRow(
	c *ui.Context,
	icon *ui.SVG,
	label string,
	sig *ui.Signal[float64],
	lo, hi int,
	unit string,
	onChange func(int),
) ui.Element {
	t := tinadecui.CurrentTokens(c)
	if hi <= lo {
		var box ui.Element
		ui.Row().
			Style(s.Of(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(tinadecui.Space(1), 0),
			)).
			Children(func() {
				ui.Row().
					Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)))).
					Children(func() {
						if icon != nil {
							ui.Icon(icon).Style(s.Of(s.Size(14), s.TextColor(t.TextMuted), s.NoShrink(true)))
						}
						ui.Text(label).Style(s.Of(s.FontSize(t.Type.Compact), s.TextColor(t.TextSecondary)))
					})
				valText := fmt.Sprintf("%d", lo)
				if unit != "" {
					valText = fmt.Sprintf("%d %s", lo, unit)
				}
				tinadecui.Badge(c, valText+"（固定）", tinadecui.ToneNeutral)
			})
		return box
	}
	return a.renderSliderRow(c, icon, label, sig, float64(lo), float64(hi), 1,
		func(v float64) string {
			n := int(math.Round(v))
			if unit == "" {
				return fmt.Sprintf("%d", n)
			}
			return fmt.Sprintf("%d %s", n, unit)
		},
		func(v float64) {
			if onChange != nil {
				onChange(int(math.Round(v)))
			}
		},
	)
}

// renderSwitchPill renders a crisp, flagship animated pill toggle switch shared
// by both the global Settings window and per-widget Settings windows.
func renderSwitchPill(t tinadecui.Tokens, label string, checked bool, onToggle func()) {
	trackBG := t.Raised
	borderC := t.BorderDefault.Alpha(0.72)
	knobX := float32(2)
	knobBG := s.RGB(255, 255, 255)
	if checked {
		trackBG = t.Accent
		borderC = t.Accent.Alpha(0.45)
		knobX = 20
		if t.Dark {
			knobBG = s.RGB(18, 18, 22)
		}
	}
	sw := ui.Box().
		Role(ui.RoleSwitch).
		Label(label).
		Style(s.Of(
			s.Width(42),
			s.Height(24),
			s.Radius(12),
			s.Background(trackBG),
			s.BorderWidth(1),
			s.BorderColor(borderC),
			s.Cursor(s.CursorPointer),
			s.NoShrink(true),
			s.Hover(s.Of(s.Scale(1.05))),
			ui.Animate(&slotMicroTransition),
		)).
		OnClick(func() {
			if onToggle != nil {
				onToggle()
			}
		})
	sw.Children(func() {
		ui.Box().
			IgnoreInput(true).
			Style(s.Of(
				s.Position(s.Absolute),
				s.Left(knobX),
				s.Top(2),
				s.Size(18),
				s.Radius(9),
				s.Background(knobBG),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.24)}),
				ui.Animate(&slotMicroTransition),
			))
	})
}

func renderToggleRow(c *ui.Context, icon *ui.SVG, label string, active bool, onToggle func()) {
	renderToggleRowWithDesc(c, icon, label, "", active, onToggle)
}

func renderToggleRowWithDesc(c *ui.Context, icon *ui.SVG, label, desc string, active bool, onToggle func()) {
	t := tinadecui.CurrentTokens(c)
	ui.Row().
		Style(s.Of(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(tinadecui.Space(3)),
			s.Padding(5, 0),
		)).
		Children(func() {
			ui.Row().
				Style(s.Of(s.Align(s.Center), s.Gap(tinadecui.Space(2)+2), s.Grow(1), s.MinWidth(0))).
				Children(func() {
					if icon != nil {
						iconTint := t.TextMuted
						if active {
							iconTint = t.TextPrimary
						}
						ui.Icon(icon).Style(s.Of(
							s.Size(15),
							s.TextColor(iconTint),
							s.NoShrink(true),
						))
					}
					ui.Column().Style(s.Of(s.Gap(2), s.Grow(1), s.MinWidth(0))).Children(func() {
						ui.Text(label).Style(s.Of(
							s.FontSize(t.Type.Compact),
							s.FontWeight(s.Medium),
							s.TextColor(t.TextPrimary),
						))
						if desc != "" {
							ui.Text(desc).Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.TextColor(t.TextMuted),
							))
						}
					})
				})
			renderSwitchPill(t, label, active, onToggle)
		})
}
