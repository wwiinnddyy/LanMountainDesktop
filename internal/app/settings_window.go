package app

import (
	"fmt"
	"math"
	"path/filepath"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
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
)

// OpenSettingsWindow opens the standalone TinadecUI settings window, or focuses it
// if it is already open. Closing the settings window never quits the desktop app.
func (a *App) OpenSettingsWindow() {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                "阑山桌面 · 设置",
		Width:                1020,
		Height:               720,
		MinWidth:             860,
		MinHeight:            580,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TitleBarHeight:       int(topBarHeight),
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16},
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

		// Spacious two-pane Island layout: crisp 216px labeled sidebar + focused main panel.
		ui.Row().
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(10),
				s.Gap(10),
				s.Background(rootBG),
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
									ui.Text(appTitle).Style(s.Of(
										s.FontSize(t.Type.Compact),
										s.FontWeight(s.Semibold),
										s.TextColor(t.TextPrimary),
										s.SingleLine(true),
									))
									ui.Text("偏好设置").Style(s.Of(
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
							{SettingsSectionGrid, "桌面与网格", "密度 · 间距 · 圆角", tinadecui.IconGrid},
							{SettingsSectionWindow, "壁纸与窗口", "模式 · 壁纸 · 背景", tinadecui.IconImage},
							{SettingsSectionBars, "状态栏与 Dock", "顶栏内容 · Dock 大小", iconMonitor},
							{SettingsSectionAppearance, "外观与质感", "主题 · 材质 · 图标", tinadecui.IconPalette},
							{SettingsSectionSlot, "桌面插槽", "位置 · 跨度 · 叠层", tinadecui.IconLayers},
						}

						ui.DynamicOn(a.settingsSecSig.Get, func(active string) {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
								for _, it := range items {
									opt := it
									isActive := active == opt.id
									bg := s.Transparent
									fg := t.TextSecondary
									subFG := t.TextMuted
									iconFG := t.TextMuted
									if isActive {
										bg = t.Selected
										fg = t.TextPrimary
										subFG = t.TextSecondary
										iconFG = t.Accent
									}
									row := ui.Row().
										Role(ui.RoleTab).
										Label(opt.label).
										Style(s.Of(
											s.Width(s.Fill),
											s.Padding(9, 12),
											s.Gap(10),
											s.Align(s.Center),
											s.Radius(tinadecui.RadiusControlMD+2),
											s.Background(bg),
											s.Cursor(s.CursorPointer),
											s.Hover(s.Background(t.Raised)),
											ui.Animate(&slotMicroTransition),
										)).
										OnClick(func() {
											a.State.SettingsSection = opt.id
											a.settingsSecSig.Set(opt.id)
											a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
										})
									row.Children(func() {
										ui.Icon(opt.icon).Style(s.Of(s.Size(16), s.TextColor(iconFG), s.NoShrink(true)))
										ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
											ui.Text(opt.label).Style(s.Of(
												s.FontSize(t.Type.Compact),
												s.FontWeight(s.Semibold),
												s.TextColor(fg),
												s.SingleLine(true),
											))
											ui.Text(opt.sub).Style(s.Of(
												s.FontSize(10.5),
												s.TextColor(subFG),
												s.SingleLine(true),
											))
										})
									})
								}
							})
						})
					})

					// Bottom theme toggle + subtle version tag.
					ui.DynamicOn(a.themeKeySig.Get, func(string) {
						icon := tinadecui.IconMoon
						lbl := "深色模式"
						if a.State.DarkMode {
							icon = tinadecui.IconSun
							lbl = "浅色模式"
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
								s.Hover(s.Background(t.Raised)),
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

				mainIsland := ui.Box().
					Style(s.Of(
						s.Grow(1),
						s.Height(s.Fill),
						s.MinWidth(0),
						s.Radius(tinadecui.RadiusIsland+2),
						s.Background(sidebarBG),
						s.BorderWidth(1),
						s.BorderColor(t.BorderCard),
						s.Overflow(s.Clip),
					))
				tinadecui.ApplySurfaceMaterial(mainIsland, t, tinadecui.SurfaceFloating)
				mainIsland.Children(func() {
					ui.DynamicOn(a.settingsSecSig.Get, func(sec string) {
						a.renderSettingsMain(c, sec)
					})
				})
			})
	})
}

func (a *App) renderSettingsMain(c *ui.Context, sec string) {
	t := tinadecui.CurrentTokens(c)
	title, subtitle, secIcon := "桌面与网格", "控制 1:1 正方形网格密度、间距、圆角与辅助显示", tinadecui.IconGrid
	switch sec {
	case SettingsSectionWindow:
		title, subtitle, secIcon = "壁纸与窗口", "管理全屏桌面模式、窗口置顶、自定义壁纸与透视背景", tinadecui.IconImage
	case SettingsSectionBars:
		title, subtitle, secIcon = "状态栏与 Dock", "分别自定义顶部状态栏显示内容与底部 Dock 栏尺寸", iconMonitor
	case SettingsSectionAppearance:
		title, subtitle, secIcon = "外观与质感", "全局主题色板、卡片材质、叠放效果、图标与字号", tinadecui.IconPalette
	case SettingsSectionSlot:
		title, subtitle, secIcon = "桌面插槽", "查看并微调当前选中插槽的网格坐标（组件自身参数请打开组件设置）", tinadecui.IconLayers
	}

	ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
		)).
		Children(func() {
			tb := c.TitleBar().Get()
			hdr := tinadecui.HeaderBar(c, tinadecui.HeaderBarProps{
				Leading: func() {
					ui.Box().
						Style(s.Of(
							s.Size(34),
							s.Radius(tinadecui.RadiusControlMD),
							s.Background(t.Raised),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.NoShrink(true),
						)).
						Children(func() {
							ui.Icon(secIcon).Style(s.Of(
								s.Size(17),
								s.TextColor(t.TextPrimary),
							))
						})
				},
				Title:    title,
				Subtitle: subtitle,
				Trailing: func() {
					if sec == SettingsSectionGrid {
						tinadecui.ButtonWith(c, "恢复默认", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonSecondary,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconRefresh,
							OnClick: func() {
								a.State.ResetGrid()
								a.syncAll()
							},
						})
						tinadecui.ButtonWith(c, "清空插槽", tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonGhost,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconTrash,
							OnClick: func() {
								a.State.ClearSlots()
								a.syncAll()
							},
						})
					}
				},
			})
			hdr.DragWindow()
			if tb.Right > 0 {
				hdr.Style(s.Padding(tinadecui.Space(2), tb.Right+12, tinadecui.Space(2), tinadecui.Space(4)))
			}

			ui.ScrollView().
				TrackScroll(a.settingsScrollState(sec)).
				Style(s.Of(
					s.Grow(1),
					s.Width(s.Fill),
					s.Padding(tinadecui.Space(2), tinadecui.Space(5), tinadecui.Space(6)),
				)).
				Children(func() {
					ui.Column().
						Style(s.Of(
							s.Width(s.Fill),
							s.MaxWidth(720),
							s.Gap(tinadecui.Space(4)),
						)).
						Children(func() {
							switch sec {
							case SettingsSectionWindow:
								a.renderWindowWallpaperPage(c)
							case SettingsSectionBars:
								a.renderBarsSettingsPage(c)
							case SettingsSectionSlot:
								a.renderSlotSettingsPage(c)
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

		tinadecui.OverviewReceipt(c, []tinadecui.ReceiptItem{
			{Label: "网格密度", Value: fmt.Sprintf("%d 格", cfg.Density), Detail: fmt.Sprintf("自动适配 %d×%d", lay.Cols, lay.Rows), Tone: tinadecui.ToneNeutral, Icon: tinadecui.IconGrid},
			{Label: "1:1 单格", Value: fmt.Sprintf("%.0f × %.0f", lay.CellSize, lay.CellSize), Detail: "DIP 正方形", Tone: tinadecui.ToneInfo, Icon: iconSq},
			{Label: "占用", Value: fmt.Sprintf("%d / %d", lay.OccupiedCells(a.State.Slots), lay.TotalCells()), Detail: fmt.Sprintf("%d 个插槽", len(a.State.Slots)), Tone: tinadecui.ToneSuccess, Icon: tinadecui.IconLayers},
		})
	})

	renderIconSection(c, tinadecui.IconSparkles, "密度预设", "一键切换 1:1 大方格密度，已有插槽自动平滑重排", nil, func() {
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

	renderIconSection(c, tinadecui.IconSliders, "网格参数", "拖动滑块实时调整，仅设置短边格数以保证单元格 1:1 等比", nil, func() {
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

	renderIconSection(c, iconRnd, "插槽圆角", "映射 TinadecUI 圆角 Token", nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			cfg := a.State.Grid.Normalized()
			idx := 1
			switch cfg.Radius {
			case grid.RadiusTight:
				idx = 0
			case grid.RadiusRelaxed:
				idx = 2
			}
			tinadecui.SegmentedTabsControlled(c, idx, []string{"紧致", "标准", "圆润"}, func(next int) {
				presets := []grid.RadiusPreset{grid.RadiusTight, grid.RadiusStandard, grid.RadiusRelaxed}
				a.State.UpdateGrid(func(g *grid.Config) { g.Radius = presets[next] })
				a.syncAll()
			})
		})
	})

	renderIconSection(c, tinadecui.IconEye, "辅助显示与编辑", "控制桌面网格辅助线、坐标和编辑态", nil, func() {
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

										if spec, ok := WidgetSpecByKind(cur.ActiveItem().Kind); ok && len(spec.Variants) > 0 {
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
											a.openStackOverlayAnimated(nil, sl.ID)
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

func (a *App) renderBarsSettingsPage(c *ui.Context) {
	renderIconSection(c, iconClock, "顶部状态栏", "自定义网格对齐顶部状态栏中显示的项目（全部关闭则自动隐藏胶囊）", nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			sb := a.State.StatusBar
			renderToggleRowWithDesc(c, iconClock, "显示时间", "顶部状态栏显示当前小时与分钟", sb.ShowClock, func() {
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

	renderIconSection(c, themeIcon, "主题模式", "Monochrome Zinc 纯黑白单色设计体系", nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			modeIdx := 0
			if a.State.DarkMode {
				modeIdx = 1
			}
			tinadecui.SegmentedTabsControlled(c, modeIdx, []string{"浅色", "深色"}, func(idx int) {
				wantDark := idx == 1
				if wantDark != a.State.DarkMode {
					a.State.ToggleDarkMode()
					a.applyWindowAppearance()
					a.syncAll()
				}
			})
		})
	})

	renderIconSection(c, tinadecui.IconSparkles, "界面材质", "作用于组件卡片、Dock 栏与设置窗口（桌面模式下可透视壁纸）", nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			matIdx := int(a.State.SurfaceMaterial)
			tinadecui.SegmentedTabsControlled(c, matIdx, []string{"无效果", "毛玻璃", "液态玻璃"}, func(idx int) {
				m := tinadecui.SurfaceMaterial(idx)
				if m != a.State.SurfaceMaterial {
					a.State.SetSurfaceMaterial(m)
					a.syncAll()
				}
			})
		})
	})

	renderIconSection(c, tinadecui.IconLayers, "叠放质感", "按需选择拟真微倾与 2.5D 扇形展开，或保持平直整洁", nil, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			renderToggleRowWithDesc(c, tinadecui.IconSparkles, "拟真叠放质感", "开启桌面卡片微倾歪曲与扇形展开弧度", a.State.StackTiltEnabled, func() {
				a.State.ToggleStackTilt()
				a.syncAll()
			})
		})
	})

	renderIconSection(c, tinadecui.IconSparkles, "应用图标风格", "保留全部三套透明矢量标志，点击即可实时切换", nil, func() {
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

	renderIconSection(c, tinadecui.IconFileText, "字号缩放", "拖动滑块等比缩放 TinadecUI 全套排版，松手后立即生效", func() {
		tinadecui.ButtonWith(c, "重置", tinadecui.ButtonOptions{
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
		sliderEl := a.renderSliderRow(c, tinadecui.IconFileText, "正文字号", fontSig,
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
			s.Background(t.Panel),
			s.BorderWidth(1),
			s.BorderColor(t.BorderCard),
			ui.Animate(&tinadecui.MotionColors),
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
