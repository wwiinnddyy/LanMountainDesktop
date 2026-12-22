package app

import (
	"fmt"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const oobeStepCount = 5

var oobeStepTransition = ui.Transition{
	Animation: ui.Animation{
		Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.08},
		Oklab:  true,
	},
	Opacity: true,
	Pose:    true,
	Size:    true,
	Colors:  true,
}

func (a *App) ensureOOBESignals() {
	a.ensureSignals()
	if a.oobeStepSig == nil {
		a.oobeStepSig = ui.NewSignal(0)
	}
	if a.oobeRevSig == nil {
		a.oobeRevSig = ui.NewSignal(0)
	}
	if a.oobeDesktopTpl == "" {
		a.oobeDesktopTpl = grid.TemplateBalanced
	}
	if a.oobeBoardTpl == "" {
		a.oobeBoardTpl = grid.TemplateMinimal
	}
	if a.oobeStartMode == "" {
		a.oobeStartMode = "board"
	}
}

func (a *App) bumpOOBE() {
	a.ensureOOBESignals()
	a.oobeRevSig.Set(a.oobeRevSig.Peek() + 1)
}

// OpenOOBEWindow opens the split-screen first-launch setup guide (or focuses it
// if already open).
func (a *App) OpenOOBEWindow() {
	a.ensureOOBESignals()
	if a.oobeWin != nil && !a.oobeWin.IsDestroyed() {
		a.oobeWin.Show()
		a.oobeWin.Focus()
		return
	}
	a.oobeStepSig.Set(0)
	if a.oobeArt != nil {
		a.oobeArt.initialized = false
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                i18n.T("oobe.window.title"),
		Width:                980,
		Height:               640,
		MinWidth:             860,
		MinHeight:            560,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TitleBarHeight:       int(topBarHeight),
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16},
		Vibrancy:             mygo.VibrancyMica,
		BackgroundColor:      "light-dark(#ffffff, #09090b)",
		Content:              ui.View(a.OOBEView),
	})
	a.oobeWin = w
	a.applyWindowAppearance()
	w.OnClosed(func() {
		if a.oobeWin == w {
			a.oobeWin = nil
		}
	})
}

// applyOOBEChoices commits the user's selected templates and marks OOBE complete
// without creating OS windows (safe for headless tests and reuse).
func (a *App) applyOOBEChoices(skip bool) {
	a.ensureOOBESignals()
	if !skip {
		deskCW, deskCH := a.templateCanvasSize(true)
		a.State.ApplyLayoutTemplate(a.oobeDesktopTpl, true, deskCW, deskCH)
		boardCW, boardCH := a.templateCanvasSize(false)
		a.State.ApplyLayoutTemplate(a.oobeBoardTpl, false, boardCW, boardCH)
	}
	a.State.OOBECompleted = true
	a.State.SaveLayout()
	a.syncAll()
}

func (a *App) completeOOBE(skip bool) {
	a.applyOOBEChoices(skip)

	win := a.oobeWin
	a.oobeWin = nil
	if win != nil && !win.IsDestroyed() {
		win.Close()
	}
	if a.oobeStartMode == "desktop" {
		a.OpenBoardMode()
		a.OpenDesktopMode()
	} else {
		a.OpenBoardMode()
	}
}

// OOBEView renders the two-column setup guide:
// - Left: live morphing hand-drawn GPU vector illustration stage.
// - Right: calm step-by-step configuration wizard.
func (a *App) OOBEView() {
	a.ensureOOBESignals()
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

		stageBG := tok.Raised.Alpha(0.75)
		if tok.Dark {
			stageBG = s.RGB(19, 19, 22)
		}

		ui.Row().
			Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).
			Children(func() {
				// Left column: hand-drawn morphing illustration stage + poetic caption.
				left := ui.Box().
					Style(s.Of(
						s.Width(420),
						s.Height(s.Fill),
						s.NoShrink(true),
						s.Background(stageBG),
						s.BorderWidth(0, 1, 0, 0),
						s.BorderColor(tok.BorderDefault.Alpha(0.45)),
						s.Overflow(s.Clip),
					))
				left.DragWindow()
				left.Children(func() {
					ui.DynamicOn(func() int {
						return a.oobeStepSig.Get()*1000 + a.oobeRevSig.Get()
					}, func(int) {
						step := a.oobeStepSig.Peek()
						a.renderOOBEArtStage(c, tok, step)
					})
					// Floating bottom caption synced with current step.
					ui.Column().
						IgnoreInput(true).
						Style(s.Of(
							s.Position(s.Absolute),
							s.Left(24),
							s.Right(24),
							s.Bottom(26),
							s.Align(s.Center),
							s.Gap(6),
						)).
						Children(func() {
							ui.DynamicOn(a.oobeStepSig.Get, func(step int) {
								capKey := "oobe.art.welcome"
								switch step {
								case 1:
									capKey = "oobe.art.appearance"
								case 2:
									capKey = "oobe.art.desktop"
								case 3:
									capKey = "oobe.art.board"
								case 4:
									capKey = "oobe.art.ready"
								}
								ui.Text(i18n.T(capKey)).Style(s.Of(
									s.FontSize(tok.Type.Meta),
									s.FontWeight(s.Medium),
									s.TextColor(tok.TextSecondary),
									s.Enter(s.Of(s.Opacity(0), s.Y(6))),
									ui.Animate(&oobeStepTransition),
								))
							})
						})
				})

				// Right column: step progress bar + wizard body + pinned navigation footer.
				ui.Column().
					Style(s.Of(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(s.Fill),
					)).
					Children(func() {
						tb := c.TitleBar().Get()
						topPadR := float32(28)
						if tb.Right > 0 {
							topPadR = tb.Right + 16
						}
						header := ui.Row().
							Style(s.Of(
								s.Width(s.Fill),
								s.Height(56),
								s.Padding(12, topPadR, 8, 32),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.NoShrink(true),
							))
						header.DragWindow()
						header.Children(func() {
							ui.DynamicOn(a.oobeStepSig.Get, func(step int) {
								ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6))).Children(func() {
									for i := 0; i < oobeStepCount; i++ {
										dotW := float32(6)
										dotCol := tok.TextMuted.Alpha(0.28)
										if i == step {
											dotW = 22
											dotCol = tok.TextPrimary
										} else if i < step {
											dotCol = tok.TextPrimary.Alpha(0.55)
										}
										ui.Box().Style(s.Of(
											s.Width(dotW),
											s.Height(6),
											s.Radius(3),
											s.Background(dotCol),
											ui.Animate(&oobeStepTransition),
										))
									}
									ui.Text(fmt.Sprintf("%d / %d", step+1, oobeStepCount)).Style(s.Of(
										s.FontSize(11),
										s.TextColor(tok.TextMuted),
										s.Margin(0, 0, 0, 8),
									))
								})
							})
							tinadecui.ButtonWith(c, i18n.T("oobe.skip"), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonGhost,
								Size:    tinadecui.SizeSM,
								OnClick: func() {
									a.completeOOBE(true)
								},
							})
						})

						// Step body (scrollable if viewport is short).
						ui.ScrollView().
							Style(s.Of(
								s.Grow(1),
								s.Width(s.Fill),
								s.MinHeight(0),
								s.Padding(14, 34, 18, 34),
							)).
							Children(func() {
								ui.DynamicOn(func() int {
									return a.oobeStepSig.Get()*1000 + a.oobeRevSig.Get()
								}, func(int) {
									step := a.oobeStepSig.Peek()
									body := ui.Column().
										Key(fmt.Sprintf("oobe-step-%d", step)).
										Style(s.Of(
											s.Width(s.Fill),
											s.Gap(18),
											s.Enter(s.Of(s.Opacity(0), s.X(18))),
											ui.Animate(&oobeStepTransition),
										))
									body.Children(func() {
										switch step {
										case 0:
											a.renderOOBEStepWelcome(c, tok)
										case 1:
											a.renderOOBEStepAppearance(c, tok)
										case 2:
											a.renderOOBEStepTemplate(c, tok, true)
										case 3:
											a.renderOOBEStepTemplate(c, tok, false)
										default:
											a.renderOOBEStepReady(c, tok)
										}
									})
								})
							})

						// Pinned navigation footer.
						ui.Row().
							Style(s.Of(
								s.Width(s.Fill),
								s.Padding(14, 34, 22, 34),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.BorderWidth(1, 0, 0, 0),
								s.BorderColor(tok.BorderDefault.Alpha(0.35)),
								s.NoShrink(true),
							)).
							Children(func() {
								ui.DynamicOn(a.oobeStepSig.Get, func(step int) {
									if step > 0 {
										tinadecui.ButtonWith(c, i18n.T("oobe.back"), tinadecui.ButtonOptions{
											Variant: tinadecui.ButtonGhost,
											Size:    tinadecui.SizeMD,
											OnClick: func() {
												a.oobeStepSig.Set(max(0, step-1))
											},
										})
									} else {
										ui.Box().Style(s.Of(s.Width(10)))
									}
									if step < oobeStepCount-1 {
										tinadecui.ButtonWith(c, i18n.T("oobe.next"), tinadecui.ButtonOptions{
											Variant: tinadecui.ButtonPrimary,
											Size:    tinadecui.SizeMD,
											OnClick: func() {
												a.oobeStepSig.Set(min(oobeStepCount-1, step+1))
											},
										})
									} else {
										tinadecui.ButtonWith(c, i18n.T("oobe.finish"), tinadecui.ButtonOptions{
											Variant: tinadecui.ButtonPrimary,
											Size:    tinadecui.SizeMD,
											Icon:    tinadecui.IconCheck,
											OnClick: func() {
												a.completeOOBE(false)
											},
										})
									}
								})
							})
					})
			})
	})
}

func (a *App) renderOOBEStepHeader(t tinadecui.Tokens, title, sub string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
		ui.Text(title).Style(s.Of(
			s.FontSize(t.Type.Section+7),
			s.FontWeight(s.Bold),
			s.TextColor(t.TextPrimary),
		))
		ui.Text(sub).Style(s.Of(
			s.FontSize(t.Type.Compact),
			s.TextColor(t.TextMuted),
			s.LineHeight(1.5),
		))
	})
}

func (a *App) renderOOBEStepWelcome(c *ui.Context, t tinadecui.Tokens) {
	ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(12))).Children(func() {
		ui.Image(resources.BrandSVGStyle(a.State.LogoStyle)).Style(s.Of(s.Size(42)))
		ui.Text(i18n.T("app.title")).Style(s.Of(
			s.FontSize(t.Type.Section),
			s.FontWeight(s.Semibold),
			s.TextColor(t.TextSecondary),
		))
	})
	a.renderOOBEStepHeader(t, i18n.T("oobe.s0.title"), i18n.T("oobe.s0.sub"))

	features := []struct {
		icon  *ui.SVG
		title string
		desc  string
	}{
		{tinadecui.IconLayers, i18n.T("oobe.s0.f1.title"), i18n.T("oobe.s0.f1.desc")},
		{tinadecui.IconGrid, i18n.T("oobe.s0.f2.title"), i18n.T("oobe.s0.f2.desc")},
		{tinadecui.IconPackage, i18n.T("oobe.s0.f3.title"), i18n.T("oobe.s0.f3.desc")},
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		for _, f := range features {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(12))).Children(func() {
				ui.Box().Style(s.Of(
					s.Size(34),
					s.Radius(10),
					s.Background(t.Raised),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				)).Children(func() {
					ui.Icon(f.icon).Style(s.Of(s.Size(16), s.TextColor(t.TextPrimary)))
				})
				ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
					ui.Text(f.title).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary)))
					ui.Text(f.desc).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
				})
			})
		}
	})

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Margin(6, 0, 0, 0))).Children(func() {
		ui.Text(i18n.T("oobe.s0.langLabel")).Style(s.Of(s.FontSize(t.Type.Meta), s.FontWeight(s.Medium), s.TextColor(t.TextSecondary)))
		langs := []struct{ id, label string }{
			{i18n.LangZhHans, "简体中文"},
			{i18n.LangZhHant, "繁體中文"},
			{i18n.LangEn, "English"},
			{i18n.LangJa, "日本語"},
		}
		cur := i18n.Active()
		ui.Row().Style(s.Of(s.Gap(8), s.Wrap(true))).Children(func() {
			for _, lg := range langs {
				opt := lg
				tinadecui.TagPill(c, opt.label, cur == opt.id, func() {
					a.State.Language = opt.id
					a.applyLanguage(opt.id)
					a.State.SaveLayout()
					a.syncAll()
					a.bumpOOBE()
				})
			}
		})
	})
}

func (a *App) renderOOBEStepAppearance(c *ui.Context, t tinadecui.Tokens) {
	a.renderOOBEStepHeader(t, i18n.T("oobe.s1.title"), i18n.T("oobe.s1.sub"))

	// Theme toggle
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Text(i18n.T("appearance.theme.title")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary)))
		themeIdx := 0
		if a.State.DarkMode {
			themeIdx = 1
		}
		tinadecui.SegmentedTabsControlled(c, themeIdx, []string{i18n.T("appearance.theme.light"), i18n.T("appearance.theme.dark")}, func(next int) {
			if (next == 1) != a.State.DarkMode {
				a.State.ToggleDarkMode()
				a.applyWindowAppearance()
				a.syncAll()
				a.bumpOOBE()
			}
		})
	})

	// Material selector
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Text(i18n.T("appearance.material.title")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary)))
		matIdx := 0
		switch a.State.SurfaceMaterial {
		case tinadecui.SurfaceMaterialFrosted:
			matIdx = 1
		case tinadecui.SurfaceMaterialLiquidGlass:
			matIdx = 2
		}
		tinadecui.SegmentedTabsControlled(c, matIdx, []string{
			i18n.T("appearance.material.none"),
			i18n.T("appearance.material.frost"),
			i18n.T("appearance.material.glass"),
		}, func(next int) {
			mats := []tinadecui.SurfaceMaterial{
				tinadecui.SurfaceMaterialNone,
				tinadecui.SurfaceMaterialFrosted,
				tinadecui.SurfaceMaterialLiquidGlass,
			}
			a.State.SetSurfaceMaterial(mats[next])
			a.syncAll()
			a.bumpOOBE()
		})
	})

	// Logo selector
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Text(i18n.T("appearance.logo.title")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary)))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			for _, st := range []resources.LogoStyle{resources.LogoLayered, resources.LogoFold, resources.LogoMistBlue} {
				styleOpt := st
				selected := a.State.LogoStyle == styleOpt
				borderCol := t.BorderDefault.Alpha(0.55)
				bg := t.Raised.Alpha(0.45)
				if selected {
					borderCol = t.Accent
					bg = t.Accent.Alpha(0.08)
				}
				card := ui.Column().
					Style(s.Of(
						s.Grow(1),
						s.Padding(12, 8),
						s.Gap(6),
						s.Align(s.Center),
						s.Radius(12),
						s.Background(bg),
						s.BorderWidth(1.5),
						s.BorderColor(borderCol),
						s.Cursor(s.CursorPointer),
					)).
					OnClick(func() {
						a.State.SetLogoStyle(styleOpt)
						a.syncAll()
						a.bumpOOBE()
					})
				card.Children(func() {
					logoLabel := string(styleOpt)
					switch styleOpt {
					case resources.LogoLayered:
						logoLabel = "叠层"
					case resources.LogoFold:
						logoLabel = "折影"
					case resources.LogoMistBlue:
						logoLabel = "雾蓝"
					}
					ui.Image(resources.BrandSVGStyle(styleOpt)).Style(s.Of(s.Size(34)))
					ui.Text(logoLabel).Style(s.Of(s.FontSize(11), s.TextColor(t.TextSecondary)))
				})
			}
		})
	})
}

func (a *App) renderOOBEStepTemplate(c *ui.Context, t tinadecui.Tokens, isDesktop bool) {
	if isDesktop {
		a.renderOOBEStepHeader(t, i18n.T("oobe.s2.title"), i18n.T("oobe.s2.sub"))
	} else {
		a.renderOOBEStepHeader(t, i18n.T("oobe.s3.title"), i18n.T("oobe.s3.sub"))
	}

	cw, ch := a.templateCanvasSize(isDesktop)
	lay := a.State.Grid.ComputeLayout(cw, ch)
	tpls := grid.BuiltInTemplates()
	selected := a.oobeBoardTpl
	if isDesktop {
		selected = a.oobeDesktopTpl
	}

	for row := 0; row < len(tpls); row += 2 {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch))).Children(func() {
			for col := 0; col < 2; col++ {
				idx := row + col
				if idx >= len(tpls) {
					ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0)))
					continue
				}
				tpl := tpls[idx]
				active := tpl.ID == selected
				borderCol := t.BorderDefault.Alpha(0.55)
				bg := t.Raised.Alpha(0.45)
				if active {
					borderCol = t.Accent
					bg = t.Accent.Alpha(0.08)
				}
				card := ui.Column().
					Style(s.Of(
						s.Grow(1),
						s.MinWidth(0),
						s.Padding(10),
						s.Gap(6),
						s.Radius(12),
						s.Background(bg),
						s.BorderWidth(1.5),
						s.BorderColor(borderCol),
						s.Cursor(s.CursorPointer),
					)).
					OnClick(func() {
						if isDesktop {
							a.oobeDesktopTpl = tpl.ID
						} else {
							a.oobeBoardTpl = tpl.ID
						}
						a.bumpOOBE()
					})
				card.Children(func() {
					slots, pages := grid.BuildTemplateSlots(tpl, lay, "oobe-", isDesktop)
					renderTemplateWireframe(t, lay, slots, pages)
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6))).Children(func() {
						ui.Text(i18n.T(tpl.NameKey)).Style(s.Of(
							s.FontSize(t.Type.Compact),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextPrimary),
						))
						if active {
							ui.Icon(tinadecui.IconCheck).Style(s.Of(s.Size(14), s.TextColor(t.Accent)))
						}
					})
					ui.Text(i18n.T(tpl.DescKey)).Style(s.Of(
						s.FontSize(11),
						s.TextColor(t.TextMuted),
					))
				})
			}
		})
	}

	if !isDesktop {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10))).Children(func() {
			ui.Text(i18n.T("oobe.s3.launch.title")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
			modeIdx := 0
			if a.oobeStartMode == "desktop" {
				modeIdx = 1
			}
			tinadecui.SegmentedTabsControlled(c, modeIdx, []string{i18n.T("tpl.target.board"), i18n.T("tpl.target.desktop")}, func(next int) {
				if next == 1 {
					a.oobeStartMode = "desktop"
				} else {
					a.oobeStartMode = "board"
				}
				a.bumpOOBE()
			})
		})
	}
}

func (a *App) renderOOBEStepReady(c *ui.Context, t tinadecui.Tokens) {
	a.renderOOBEStepHeader(t, i18n.T("oobe.s4.title"), i18n.T("oobe.s4.sub"))

	// Preset city pills
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Wrap(true))).Children(func() {
		for _, ct := range presetWeatherCities {
			city := ct
			tinadecui.TagPill(c, city.Name, a.State.Weather.City == city.Name, func() {
				a.State.Weather.City = city.Name
				a.State.Weather.Lat = city.Lat
				a.State.Weather.Lon = city.Lon
				a.State.SaveLayout()
				a.syncAll()
				a.bumpOOBE()
			})
		}
	})

	// Temperature unit
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
		ui.Text(i18n.T("oobe.s4.unit")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
		unitIdx := 0
		if a.State.Weather.Unit == "F" {
			unitIdx = 1
		}
		tinadecui.SegmentedTabsControlled(c, unitIdx, []string{i18n.T("weather.unit.c"), i18n.T("weather.unit.f")}, func(next int) {
			if next == 1 {
				a.State.Weather.Unit = "F"
			} else {
				a.State.Weather.Unit = "C"
			}
			a.State.SaveLayout()
			a.syncAll()
			a.bumpOOBE()
		})
	})

	// Summary receipt card
	deskName := string(a.oobeDesktopTpl)
	if tpl, ok := grid.LookupTemplate(a.oobeDesktopTpl); ok {
		deskName = i18n.T(tpl.NameKey)
	}
	boardName := string(a.oobeBoardTpl)
	if tpl, ok := grid.LookupTemplate(a.oobeBoardTpl); ok {
		boardName = i18n.T(tpl.NameKey)
	}
	themeLbl := i18n.T("appearance.theme.light")
	if a.State.DarkMode {
		themeLbl = i18n.T("appearance.theme.dark")
	}

	ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(10),
			s.Radius(14),
			s.Background(t.Raised.Alpha(0.55)),
			s.BorderWidth(1),
			s.BorderColor(t.BorderDefault.Alpha(0.45)),
		)).
		Children(func() {
			ui.Text(i18n.T("oobe.s4.summary")).Style(s.Of(
				s.FontSize(t.Type.Meta),
				s.FontWeight(s.Semibold),
				s.TextColor(t.TextSecondary),
			))
			rows := [][2]string{
				{i18n.T("appearance.theme.title"), themeLbl},
				{i18n.T("tpl.target.desktop"), deskName},
				{i18n.T("tpl.target.board"), boardName},
				{i18n.T("nav.weather"), fmt.Sprintf("%s · °%s", a.State.Weather.City, a.State.Weather.Unit)},
			}
			for _, rw := range rows {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center))).Children(func() {
					ui.Text(rw[0]).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
					ui.Text(rw[1]).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
				})
			}
		})
}
