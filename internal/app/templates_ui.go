package app

import (
	"fmt"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) templateTargetIsDesktop() bool {
	switch a.tplTargetMode {
	case "desktop":
		return true
	case "board":
		return false
	default:
		return a.DesktopOpen()
	}
}

func (a *App) templateCanvasSize(isDesktop bool) (float32, float32) {
	if isDesktop {
		if a.desktopCanvasW > 100 && a.desktopCanvasH > 100 {
			return a.desktopCanvasW, a.desktopCanvasH
		}
		return defaultCanvasW, defaultCanvasH
	}
	if a.canvasW > 100 && a.canvasH > 100 {
		return a.canvasW, a.canvasH
	}
	if b := a.State.BoardBounds; b != nil && b.Width > 0 && b.Height > 0 {
		bw := float32(max(minBoardWidth, b.Width))
		bh := max(float32(220), float32(max(minBoardHeight, b.Height))-defaultDockHeight)
		return bw, bh
	}
	return float32(defaultBoardWidth), float32(defaultBoardHeight) - defaultDockHeight
}

// renderTemplatesSettingsCard renders the responsive starter template gallery
// inside Settings -> Grid, showing live proportional wireframes computed for
// the chosen mode's real 1:1 grid dimensions.
func (a *App) renderTemplatesSettingsCard(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)
	renderIconSection(c, tinadecui.IconGrid, i18n.T("tpl.section.title"), i18n.T("tpl.section.sub"), func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			idx := 0
			if !a.templateTargetIsDesktop() {
				idx = 1
			}
			tinadecui.SegmentedTabsControlled(c, idx, []string{i18n.T("tpl.target.desktop"), i18n.T("tpl.target.board")}, func(next int) {
				if next == 0 {
					a.tplTargetMode = "desktop"
				} else {
					a.tplTargetMode = "board"
				}
				a.tplPendingID = ""
				a.bumpSettings()
			})
		})
	}, func() {
		ui.DynamicOn(a.settingsRevSig.Get, func(int) {
			isDesktop := a.templateTargetIsDesktop()
			cw, ch := a.templateCanvasSize(isDesktop)
			lay := a.State.Grid.ComputeLayout(cw, ch)
			tpls := grid.BuiltInTemplates()

			// 2x2 grid of responsive template cards.
			for row := 0; row < len(tpls); row += 2 {
				ui.Row().
					Style(s.Of(s.Width(s.Fill), s.Gap(tinadecui.Space(3)), s.Align(s.Stretch))).
					Children(func() {
						for col := 0; col < 2; col++ {
							idx := row + col
							if idx >= len(tpls) {
								ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0)))
								continue
							}
							a.renderTemplateOptionCard(c, t, tpls[idx], lay, isDesktop, cw, ch)
						}
					})
			}

			// Inline confirmation bar so applying a template never surprises the user.
			if a.tplPendingID != "" {
				if pendingTpl, ok := grid.LookupTemplate(a.tplPendingID); ok {
					targetLbl := i18n.T("tpl.target.board")
					if isDesktop {
						targetLbl = i18n.T("tpl.target.desktop")
					}
					bar := ui.Row().
						Style(s.Of(
							s.Width(s.Fill),
							s.Padding(10, 12),
							s.Gap(10),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Wrap(true),
							s.Radius(tinadecui.RadiusControlMD),
							s.Background(t.Warning.Alpha(0.11)),
							s.BorderWidth(1),
							s.BorderColor(t.Warning.Alpha(0.32)),
						))
					bar.Children(func() {
						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0))).Children(func() {
							ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(15), s.TextColor(t.Warning), s.NoShrink(true)))
							ui.Text(fmt.Sprintf(i18n.T("tpl.confirm.msg"), i18n.T(pendingTpl.NameKey), targetLbl)).Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.TextColor(t.TextPrimary),
								s.Grow(1),
							))
						})
						ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
							tinadecui.ButtonWith(c, i18n.T("common.cancel"), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonGhost,
								Size:    tinadecui.SizeSM,
								OnClick: func() {
									a.tplPendingID = ""
									a.bumpSettings()
								},
							})
							tinadecui.ButtonWith(c, i18n.T("tpl.confirm.ok"), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonPrimary,
								Size:    tinadecui.SizeSM,
								OnClick: func() {
									pid := pendingTpl.ID
									a.tplPendingID = ""
									a.State.ApplyLayoutTemplate(pid, isDesktop, cw, ch)
									a.syncAll()
								},
							})
						})
					})
				}
			}
		})
	})
}

func (a *App) renderTemplateOptionCard(c *ui.Context, t tinadecui.Tokens, tpl grid.LayoutTemplate, lay grid.Layout, isDesktop bool, cw, ch float32) {
	isPending := a.tplPendingID == tpl.ID
	borderCol := t.BorderDefault.Alpha(0.65)
	bgCol := t.Raised.Alpha(0.45)
	if t.Dark {
		bgCol = s.RGBA(255, 255, 255, 0.035)
	}
	if isPending {
		borderCol = t.Accent
		bgCol = t.Accent.Alpha(0.06)
	}

	ui.Column().
		Style(s.Of(
			s.Grow(1),
			s.MinWidth(0),
			s.Padding(12),
			s.Gap(8),
			s.Radius(tinadecui.RadiusControlMD+2),
			s.Background(bgCol),
			s.BorderWidth(1),
			s.BorderColor(borderCol),
		)).
		Children(func() {
			// Live proportional mini-grid preview computed directly from the user's real grid dimensions.
			slots, pages := grid.BuildTemplateSlots(tpl, lay, "prev-", isDesktop)
			renderTemplateWireframe(t, lay, slots, pages)

			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6))).
				Children(func() {
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Wrap(true))).Children(func() {
						ui.Text(i18n.T(tpl.NameKey)).Style(s.Of(
							s.FontSize(t.Type.Compact),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextPrimary),
							s.SingleLine(true),
						))
						if tpl.Recommended == "desktop" {
							tinadecui.Badge(c, i18n.T("tpl.badge.desktopDefault"), tinadecui.ToneNeutral)
						} else if tpl.Recommended == "board" {
							tinadecui.Badge(c, i18n.T("tpl.badge.boardDefault"), tinadecui.ToneNeutral)
						}
					})
					tinadecui.ButtonWith(c, i18n.T("tpl.apply"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonSecondary,
						Size:    tinadecui.SizeSM,
						OnClick: func() {
							a.tplPendingID = tpl.ID
							a.bumpSettings()
						},
					})
				})

			ui.Text(i18n.T(tpl.DescKey)).Style(s.Of(
				s.FontSize(t.Type.Meta),
				s.TextColor(t.TextMuted),
			))
		})
}

func renderTemplateWireframe(t tinadecui.Tokens, lay grid.Layout, slots []grid.Slot, pages int) {
	const stageH float32 = 64
	cols := max(1, lay.Cols)
	rows := max(1, lay.Rows)
	bg := t.Panel.Alpha(0.9)
	if t.Dark {
		bg = s.RGBA(0, 0, 0, 0.25)
	}
	stage := ui.Box().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(stageH),
			s.Radius(8),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(t.BorderDefault.Alpha(0.45)),
			s.Overflow(s.Clip),
		))
	stage.Children(func() {
		if len(slots) == 0 {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Icon(tinadecui.IconPlus).Style(s.Of(s.Size(14), s.TextColor(t.TextMuted.Alpha(0.5))))
			})
			return
		}
		for _, sl := range slots {
			if sl.Page != 0 {
				continue
			}
			leftPct := float32(sl.Col) * 100 / float32(cols)
			topPct := float32(sl.Row) * 100 / float32(rows)
			wPct := float32(sl.ColSpan) * 100 / float32(cols)
			hPct := float32(sl.RowSpan) * 100 / float32(rows)
			blockColor := t.TextSecondary.Alpha(0.22)
			switch sl.ActiveItem().Kind {
			case grid.StackItemKindClock, grid.StackItemKindAnalogClock, grid.StackItemKindWorldClock:
				blockColor = t.TextPrimary.Alpha(0.28)
			case grid.StackItemKindWeather, grid.StackItemKindWeatherSquare, grid.StackItemKindWeatherHourly, grid.StackItemKindWeatherForecast:
				blockColor = s.RGB(59, 130, 246).Alpha(0.32)
			case grid.StackItemKindMarkdownNote:
				blockColor = s.RGB(245, 158, 11).Alpha(0.32)
			}
			ui.Box().Style(s.Of(
				s.Position(s.Absolute),
				s.Left(s.Percent(leftPct)),
				s.Top(s.Percent(topPct)),
				s.Width(s.Percent(wPct)),
				s.Height(s.Percent(hPct)),
				s.Padding(2),
			)).Children(func() {
				ui.Box().Style(s.Of(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Radius(3.5),
					s.Background(blockColor),
					s.BorderWidth(1),
					s.BorderColor(blockColor.Alpha(0.5)),
				))
			})
		}
		if pages > 1 {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute),
				s.Right(4),
				s.Bottom(3),
				s.Padding(1, 4),
				s.Radius(4),
				s.Background(t.TextPrimary.Alpha(0.75)),
			)).Children(func() {
				ui.Text(fmt.Sprintf("%dP", pages)).Style(s.Of(
					s.FontSize(8.5),
					s.FontWeight(s.Semibold),
					s.TextColor(t.Panel),
				))
			})
		}
	})
}
