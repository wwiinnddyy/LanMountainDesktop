package app

import (
	"fmt"
	"strings"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenWidgetSettingsWindow opens the standalone per-widget configuration window
// for slotID. Every widget owns its own dedicated settings page & StackItem.Config,
// kept strictly separate from the global desktop Settings window.
func (a *App) OpenWidgetSettingsWindow(slotID string) {
	if slotID == "" {
		slotID = a.State.SelectedSlotID
	}
	if slotID == "" {
		return
	}
	a.widgetSettingsSlotID = slotID
	a.weatherSearchResults = nil
	a.weatherSearchErr = ""
	a.weatherSearching = false
	a.bumpWidgetSettings()

	if a.widgetSettingsWin != nil && !a.widgetSettingsWin.IsDestroyed() {
		a.widgetSettingsWin.Show()
		a.widgetSettingsWin.Focus()
		return
	}

	src := mygo.ThemeLight
	if a.State.DarkMode {
		src = mygo.ThemeDark
	}
	desktop := a.State.WindowMode == WindowModeDesktop
	vib := mygoVibrancyFor(a.State.Vibrancy)

	a.widgetSettingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "组件设置",
		Width:           860,
		Height:          600,
		MinWidth:        720,
		MinHeight:       500,
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		TitleBarHeight:  46,
		Vibrancy:        mygo.VibrancyMica,
		BackgroundColor: "light-dark(#f4f4f5, #09090b)",
		Content:         ui.View(a.WidgetSettingsView),
	})
	a.widgetSettingsWin.SetVibrancy(vib)
	a.widgetSettingsWin.SetWindowButtonsTheme(src)
	a.widgetSettingsWin.SetAlwaysOnTop(!desktop && a.State.AlwaysOnTop || desktop)
	a.widgetSettingsWin.OnClosed(func() {
		a.widgetSettingsWin = nil
	})
}

func (a *App) bumpWidgetSettings() {
	if a.widgetSettingsRevSig != nil {
		a.widgetSettingsRevSig.Set(a.widgetSettingsRevSig.Peek() + 1)
	}
}

func (a *App) updateWidgetItemConfig(slotID string, fn func(*grid.StackItem)) {
	idx := -1
	for i := range a.State.Slots {
		if a.State.Slots[i].ID == slotID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	a.State.Slots[idx].EnsureItems()
	ai := a.State.Slots[idx].ClampedActiveIndex()
	fn(&a.State.Slots[idx].Items[ai])
	a.State.SaveLayout()
	a.bumpWidgetSettings()
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
}

func (a *App) runWeatherCitySearch(query string) {
	q := strings.TrimSpace(query)
	if q == "" || a.weatherSearching {
		return
	}
	a.weatherSearching = true
	a.weatherSearchErr = ""
	a.weatherSearchResults = nil
	a.bumpWidgetSettings()

	go func() {
		res, err := searchWeatherCities(q)
		// Marshal EVERY state mutation and signal update onto the main UI thread
		// so searching can never race or crash mygo's reactive UI engine.
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.weatherSearching = false
			if err != nil {
				a.weatherSearchErr = "搜索失败，请检查网络连接后重试"
				a.weatherSearchResults = nil
			} else if len(res) == 0 {
				a.weatherSearchErr = "未找到匹配城市，请尝试中文或英文全称"
				a.weatherSearchResults = nil
			} else {
				a.weatherSearchErr = ""
				a.weatherSearchResults = res
			}
			a.bumpWidgetSettings()
		})
	}()
}

func (a *App) widgetConfigToggleRow(c *ui.Context, t tinadecui.Tokens, title, desc string, checked bool, onChange func(bool)) {
	ui.Row().
		Style(s.Of(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(tinadecui.Space(3)),
			s.Padding(7, 0),
		)).
		Children(func() {
			ui.Column().Style(s.Of(s.Gap(2), s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.FontSize(t.Type.Compact),
					s.FontWeight(s.Medium),
					s.TextColor(t.TextPrimary),
					s.SingleLine(true),
				))
				if desc != "" {
					ui.Text(desc).Style(s.Of(
						s.FontSize(t.Type.Meta),
						s.TextColor(t.TextMuted),
					))
				}
			})
			renderSwitchPill(t, title, checked, func() {
				onChange(!checked)
			})
		})
}

// WidgetSettingsView renders the spacious two-column standalone per-widget settings window:
// Left pane: live widget preview + size presets + delete action.
// Right pane: strictly scoped per-widget configuration cards.
func (a *App) WidgetSettingsView() {
	a.ensureSignals()
	c := ui.Current()
	a.startClockTicker(c)

	ui.DynamicOn(func() string {
		return fmt.Sprintf("%s|%v", a.themeKeySig.Get(), c.Vibrancy().Get())
	}, func(string) {
		vibrant := c.Vibrancy().Peek() && a.State.Vibrancy != VibrancyOpaque
		tok := a.State.Tokens(vibrant)
		tinadecui.ApplyTheme(c, tok)
		if vibrant {
			c.Root().Style(s.Background(s.Transparent))
		} else {
			c.Root().Style(s.Background(tok.Canvas))
		}
		t := tinadecui.CurrentTokens(c)
		tb := c.TitleBar().Get()

		rootBG := t.Canvas
		if vibrant {
			rootBG = s.Transparent
		}
		panelBG := t.Panel.Alpha(0.92)
		if vibrant {
			panelBG = t.Panel.Alpha(0.68)
		}

		ui.Column().
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(10),
				s.Gap(10),
				s.Background(rootBG),
			)).
			Children(func() {
				// Single crisp draggable header bar.
				header := ui.Row().
					DragWindow().
					Style(s.Of(
						s.Width(s.Fill),
						s.Height(40),
						s.Shrink(0),
						s.Padding(0, tb.Right+10, 0, tb.Left+8),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
					))
				header.Children(func() {
					ui.DynamicOn(func() string {
						_ = a.widgetSettingsRevSig.Get()
						_ = a.slotsRevSig.Get()
						if sl, ok := a.State.SlotByID(a.widgetSettingsSlotID); ok {
							return sl.ActiveItem().Kind + "|" + sl.ActiveItem().Label
						}
						return "none"
					}, func(string) {
						title := "组件设置"
						sub := "独立组件参数，不影响其他组件与全局设置"
						icon := tinadecui.IconSettings
						if sl, ok := a.State.SlotByID(a.widgetSettingsSlotID); ok {
							it := sl.ActiveItem()
							if spec, found := WidgetSpecByKind(it.Kind); found {
								title = spec.Name
								icon = spec.Icon
							} else if it.Label != "" {
								title = it.Label
							}
						}
						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10))).Children(func() {
							ui.Box().
								Style(s.Of(
									s.Size(30),
									s.Radius(tinadecui.RadiusControlMD),
									s.Background(t.Raised),
									s.Align(s.Center),
									s.Justify(s.Center),
								)).
								Children(func() {
									ui.Icon(icon).Style(s.Of(s.Size(15), s.TextColor(t.TextPrimary)))
								})
							ui.Column().Style(s.Of(s.Gap(1))).Children(func() {
								ui.Text(title+" · 设置").Style(s.Of(
									s.FontSize(t.Type.Section),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
								))
								ui.Text(sub).Style(s.Of(
									s.FontSize(11),
									s.TextColor(t.TextMuted),
									s.SingleLine(true),
								))
							})
						})
					})
				})

				// Main spacious split body: Left live stage | Right bespoke settings.
				ui.DynamicOn(func() string {
					_ = a.widgetSettingsRevSig.Get()
					_ = a.slotsRevSig.Get()
					_ = a.weatherRevSig.Get()
					sl, ok := a.State.SlotByID(a.widgetSettingsSlotID)
					if !ok {
						return "missing"
					}
					it := sl.ActiveItem()
					return fmt.Sprintf("%s|%s|%d|%d|%v|%d|%s", sl.ID, it.ID, sl.ColSpan, sl.RowSpan, a.weatherSearching, len(a.weatherSearchResults), a.weatherSearchErr)
				}, func(key string) {
					if key == "missing" {
						ui.Column().
							Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10))).
							Children(func() {
								ui.Icon(tinadecui.IconLayers).Style(s.Of(s.Size(28), s.TextColor(t.TextMuted)))
								ui.Text("该组件已被移除").Style(s.Of(s.FontSize(t.Type.Compact), s.TextColor(t.TextMuted)))
							})
						return
					}
					sl, ok := a.State.SlotByID(a.widgetSettingsSlotID)
					if !ok {
						return
					}
					item := sl.ActiveItem()

					ui.Row().
						Style(s.Of(
							s.Grow(1),
							s.Width(s.Fill),
							s.MinHeight(0),
							s.Gap(12),
						)).
						Children(func() {
							// LEFT STAGE: Live preview + size presets + remove button.
							leftPane := ui.Column().
								Style(s.Of(
									s.Width(356),
									s.Height(s.Fill),
									s.Shrink(0),
									s.Padding(16),
									s.Gap(14),
									s.Radius(tinadecui.RadiusIsland+2),
									s.Background(panelBG),
									s.BorderWidth(1),
									s.BorderColor(t.BorderCard),
									s.Justify(s.SpaceBetween),
								))
							tinadecui.ApplySurfaceMaterial(leftPane, t, tinadecui.SurfaceFloating)
							leftPane.Children(func() {
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14), s.Grow(1))).Children(func() {
									// Live preview stage
									prevW, prevH := float32(284), float32(142)
									if sl.ColSpan == sl.RowSpan {
										prevW, prevH = 206, 206
									} else if sl.ColSpan >= 4 {
										prevW, prevH = 316, 158
									}
									ui.Box().
										Style(s.Of(
											s.Width(s.Fill),
											s.Height(252),
											s.Radius(tinadecui.RadiusIsland),
											s.Background(t.Raised.Alpha(0.55)),
											s.BorderWidth(1),
											s.BorderColor(t.BorderDefault.Alpha(0.45)),
											s.Align(s.Center),
											s.Justify(s.Center),
										)).
										Children(func() {
											card := ui.Box().
												Style(s.Of(
													s.Width(prevW),
													s.Height(prevH),
													s.Radius(a.State.SlotRadius()),
													s.Background(t.Panel),
													s.BorderWidth(1),
													s.BorderColor(t.BorderCard),
													s.Align(s.Center),
													s.Justify(s.Center),
													s.Overflow(s.Clip),
												))
											tinadecui.ApplySurfaceMaterial(card, t, tinadecui.SurfaceCard)
											card.Children(func() {
												a.renderWidgetFace(c, t, item, sl.ColSpan, sl.RowSpan, prevW, prevH)
											})
										})

									// Size selector block integrated directly under the preview.
									a.renderWidgetSizeSettings(c, t, sl)
								})

								// Quiet separated remove button pinned at bottom of left column.
								ui.Row().
									Style(s.Of(
										s.Width(s.Fill),
										s.Padding(10, 12),
										s.Radius(tinadecui.RadiusControlMD+2),
										s.Background(t.Danger.Alpha(0.08)),
										s.BorderWidth(1),
										s.BorderColor(t.Danger.Alpha(0.20)),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
									)).
									Children(func() {
										ui.Text("移除组件").Style(s.Of(s.FontSize(t.Type.Compact), s.TextColor(t.Danger)))
										tinadecui.ButtonWith(c, "删除", tinadecui.ButtonOptions{
											Variant: tinadecui.ButtonDanger,
											Size:    tinadecui.SizeSM,
											Icon:    tinadecui.IconTrash,
											OnClick: func() {
												a.State.RemoveSlot(sl.ID)
												a.syncAll()
												if a.widgetSettingsWin != nil && !a.widgetSettingsWin.IsDestroyed() {
													a.widgetSettingsWin.Close()
												}
											},
										})
									})
							})

							// RIGHT PANE: Dedicated scrollable parameters for this widget only.
							rightPane := ui.Box().
								Style(s.Of(
									s.Grow(1),
									s.Height(s.Fill),
									s.MinWidth(0),
									s.Radius(tinadecui.RadiusIsland+2),
									s.Background(panelBG),
									s.BorderWidth(1),
									s.BorderColor(t.BorderCard),
									s.Overflow(s.Clip),
								))
							tinadecui.ApplySurfaceMaterial(rightPane, t, tinadecui.SurfaceFloating)
							rightPane.Children(func() {
								ui.ScrollView().
									Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).
									Children(func() {
										ui.Column().
											Style(s.Of(s.Width(s.Fill), s.Padding(16, 18, 22, 18), s.Gap(14))).
											Children(func() {
												switch {
												case item.Kind == grid.StackItemKindClock:
													a.renderDigitalClockSettings(c, t, sl.ID, item)
												case item.Kind == grid.StackItemKindAnalogClock:
													a.renderAnalogClockSettings(c, t, sl.ID, item)
												case item.Kind == grid.StackItemKindWorldClock:
													a.renderWorldClockSettings(c, t, sl.ID, item)
												case item.IsAnyWeather():
													a.renderWeatherSettings(c, t, sl.ID, item)
												default:
													a.settingsCard(t, "空白组件", func() {
														ui.Text("该插槽尚未绑定特定功能组件，可在左侧调整尺寸，或从桌面组件库拖入新组件。").
															Style(s.Of(s.FontSize(t.Type.Compact), s.TextColor(t.TextMuted)))
													})
												}
											})
									})
							})
						})
				})
			})
	})
}

func (a *App) settingsCard(t tinadecui.Tokens, title string, body func()) {
	ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(8),
			s.Radius(tinadecui.RadiusIsland),
			s.Background(t.Raised.Alpha(0.42)),
			s.BorderWidth(1),
			s.BorderColor(t.BorderDefault.Alpha(0.45)),
		)).
		Children(func() {
			ui.Text(title).Style(s.Of(
				s.FontSize(t.Type.Compact),
				s.FontWeight(s.Semibold),
				s.TextColor(t.TextPrimary),
				s.SingleLine(true),
			))
			body()
		})
}

func (a *App) renderDigitalClockSettings(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
	a.settingsCard(t, "时间格式", func() {
		a.widgetConfigToggleRow(c, t, "24 小时制", "关闭后使用 12 小时制显示", item.ConfigBool("hour24", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("hour24", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示秒数", "在时间右侧显示实时秒数胶囊", item.ConfigBool("showSeconds", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showSeconds", fmt.Sprintf("%v", v)) })
		})
	})
	a.settingsCard(t, "辅助信息", func() {
		a.widgetConfigToggleRow(c, t, "显示日期与星期", "在宽屏或方形视图展示完整日期", item.ConfigBool("showDate", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showDate", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示昼夜进度条", "展示今日已流逝时间占比", item.ConfigBool("showProgress", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showProgress", fmt.Sprintf("%v", v)) })
		})
	})
}

func (a *App) renderAnalogClockSettings(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
	a.settingsCard(t, "表盘外观", func() {
		curTheme := item.ConfigString("dialTheme", "auto")
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 0))).Children(func() {
			ui.Text("表盘配色").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
			ui.Row().Style(s.Of(s.Gap(6))).Children(func() {
				for _, opt := range []struct{ id, lbl string }{
					{"auto", "跟随主题"},
					{"dark", "深色"},
					{"light", "浅色"},
				} {
					o := opt
					tinadecui.TagPill(c, o.lbl, curTheme == o.id, func() {
						a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("dialTheme", o.id) })
					})
				}
			})
		})
	})
	a.settingsCard(t, "指针与元素", func() {
		a.widgetConfigToggleRow(c, t, "显示刻度数字", "在大尺寸表盘上显示 12 / 3 / 6 / 9", item.ConfigBool("showNumerals", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showNumerals", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示秒针", "橙色瑞士风秒针每秒走动", item.ConfigBool("showSeconds", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showSeconds", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示日期胶囊", "在表盘或右侧显示当前日期", item.ConfigBool("showDate", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showDate", fmt.Sprintf("%v", v)) })
		})
	})
}

func (a *App) renderWorldClockSettings(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
	a.settingsCard(t, "时间格式", func() {
		a.widgetConfigToggleRow(c, t, "24 小时制", "所有城市统一使用 24 小时制", item.ConfigBool("hour24", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("hour24", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示相对时差", "例如「今天 · +1时」「昨天 · -13时」", item.ConfigBool("showOffset", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showOffset", fmt.Sprintf("%v", v)) })
		})
	})

	a.settingsCard(t, "城市列表", func() {
		selected := map[string]bool{}
		curList := worldCitiesForItem(item)
		for _, ct := range curList {
			selected[ct.Name] = true
		}
		ui.Text("最多勾选 4 座城市（2×1 展示前 2 座）").Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Padding(4, 0, 0, 0))).Children(func() {
			for _, city := range allWorldCities {
				ct := city
				isSel := selected[ct.Name]
				tinadecui.TagPill(c, ct.Name, isSel, func() {
					next := make([]string, 0, 4)
					if isSel {
						if len(curList) <= 1 {
							return
						}
						for _, existing := range curList {
							if existing.Name != ct.Name {
								next = append(next, existing.Name)
							}
						}
					} else {
						for _, existing := range curList {
							next = append(next, existing.Name)
						}
						if len(next) >= 4 {
							next = next[1:]
						}
						next = append(next, ct.Name)
					}
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
						it.SetConfig("cities", strings.Join(next, ","))
					})
				})
			}
		})
	})
}

func (a *App) renderWeatherSettings(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
	city, lat, lon := weatherCoordsForItem(item)
	unit := item.ConfigString("unit", "C")
	a.settingsCard(t, "天气城市与实况", func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
			ui.Text("当前城市："+city).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
			tinadecui.ButtonWith(c, "刷新实况", tinadecui.ButtonOptions{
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

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(6))).Children(func() {
			for _, pc := range presetWeatherCities {
				p := pc
				tinadecui.TagPill(c, p.Name, city == p.Name, func() {
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
						it.SetConfig("city", p.Name)
						it.SetConfig("lat", fmt.Sprintf("%.4f", p.Lat))
						it.SetConfig("lon", fmt.Sprintf("%.4f", p.Lon))
					})
					a.triggerWeatherFetch(p.Name, p.Lat, p.Lon, true)
				})
			}
		})

		// Custom city search backed by Open-Meteo Geocoding API (marshaled to UI thread!).
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 0, 0, 0))).Children(func() {
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.TextInput(a.weatherQuerySig).
					Placeholder("输入城市名搜索，如 西安、青岛、Paris").
					OnSubmit(func() {
						a.runWeatherCitySearch(a.weatherQuerySig.Peek())
					}).
					Style(s.Of(s.Width(s.Fill)))
			})
			searchLbl := "搜索"
			if a.weatherSearching {
				searchLbl = "搜索中…"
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
			ui.Text(a.weatherSearchErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.Danger)))
		}
		if len(a.weatherSearchResults) > 0 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0, 0, 0))).Children(func() {
				ui.Text("点击选择匹配城市：").Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(6))).Children(func() {
					for _, r := range a.weatherSearchResults {
						res := r
						tinadecui.TagPill(c, res.Name, false, func() {
							a.weatherSearchResults = nil
							a.weatherSearchErr = ""
							a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
								it.SetConfig("city", res.Name)
								it.SetConfig("lat", fmt.Sprintf("%.4f", res.Lat))
								it.SetConfig("lon", fmt.Sprintf("%.4f", res.Lon))
							})
							a.triggerWeatherFetch(res.Name, res.Lat, res.Lon, true)
						})
					}
				})
			})
		}
	})

	a.settingsCard(t, "显示选项", func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 0))).Children(func() {
			ui.Text("温度单位").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
			ui.Row().Style(s.Of(s.Gap(6))).Children(func() {
				tinadecui.TagPill(c, "摄氏 °C", unit != "F", func() {
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("unit", "C") })
				})
				tinadecui.TagPill(c, "华氏 °F", unit == "F", func() {
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("unit", "F") })
				})
			})
		})
		a.widgetConfigToggleRow(c, t, "显示体感温度", "在 4×2 宽屏天气卡片显示体感", item.ConfigBool("showFeelsLike", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showFeelsLike", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示湿度与风速", "展示空气相对湿度和风速", item.ConfigBool("showDetails", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showDetails", fmt.Sprintf("%v", v)) })
		})
		a.widgetConfigToggleRow(c, t, "显示逐小时趋势", "在 2×2 与 4×2 卡片显示未来温度", item.ConfigBool("showHourly", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) { it.SetConfig("showHourly", fmt.Sprintf("%v", v)) })
		})
	})
}

func (a *App) renderWidgetSizeSettings(c *ui.Context, t tinadecui.Tokens, sl grid.Slot) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
			ui.Text("尺寸预设").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary)))
			if sl.IsProportional() {
				bw, bh, _ := sl.ProportionalBase()
				tinadecui.Badge(c, fmt.Sprintf("锁定 %d:%d", bw, bh), tinadecui.ToneNeutral)
			}
		})
		if sl.IsResizeLocked() {
			ui.Text("当前处于多组件叠放状态，拆开后即可调整尺寸。").Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
			return
		}
		if sl.IsProportional() {
			bw, bh, minK := sl.ProportionalBase()
			lay := a.State.CurrentLayout()
			maxK := min((lay.Cols-sl.Col)/bw, (lay.Rows-sl.Row)/bh)
			if spec, ok := WidgetSpecByKind(sl.ActiveItem().Kind); ok {
				ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true))).Children(func() {
					for _, v := range spec.Variants {
						vr := v
						active := sl.ColSpan == vr.ColSpan && sl.RowSpan == vr.RowSpan
						tinadecui.TagPill(c, vr.Label, active, func() {
							a.State.SelectedSlotID = sl.ID
							a.State.SetSelectedSlotSize(vr.ColSpan, vr.RowSpan)
							a.syncAll()
						})
					}
				})
			}
			if maxK > minK {
				curK := max(minK, sl.ColSpan/bw)
				sig := a.sliderSig("wsScaleK", float64(curK))
				a.renderIntSliderRow(c, tinadecui.IconColumns, "等比例倍率", sig, minK, maxK, "×", func(k int) {
					a.State.SelectedSlotID = sl.ID
					a.State.UpdateSelectedSlot(func(item *grid.Slot) {
						item.ColSpan = bw * k
						item.RowSpan = bh * k
					})
					a.syncAll()
				})
			}
			return
		}
		lay := a.State.CurrentLayout()
		maxC := max(1, lay.Cols-sl.Col)
		maxR := max(1, lay.Rows-sl.Row)
		cSig := a.sliderSig("wsColSpan", float64(sl.ColSpan))
		rSig := a.sliderSig("wsRowSpan", float64(sl.RowSpan))
		a.renderIntSliderRow(c, tinadecui.IconColumns, "宽度（列）", cSig, 1, maxC, "格", func(v int) {
			a.State.SelectedSlotID = sl.ID
			a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.ColSpan = v })
			a.syncAll()
		})
		a.renderIntSliderRow(c, iconSq, "高度（行）", rSig, 1, maxR, "格", func(v int) {
			a.State.SelectedSlotID = sl.ID
			a.State.UpdateSelectedSlot(func(item *grid.Slot) { item.RowSpan = v })
			a.syncAll()
		})
	})
}
