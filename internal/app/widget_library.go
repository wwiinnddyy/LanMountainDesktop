package app

import (
	"fmt"

	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// OpenWidgetLibraryWindow opens the standalone phone-OS-style TinadecUI Widget
// Library window, or focuses it if it is already open.
func (a *App) OpenWidgetLibraryWindow() {
	if a.widgetLibWin != nil && !a.widgetLibWin.IsDestroyed() {
		a.widgetLibWin.Show()
		a.widgetLibWin.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                "阑山桌面 · 组件库",
		Width:                720,
		Height:               580,
		MinWidth:             560,
		MinHeight:            440,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TitleBarHeight:       int(topBarHeight),
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16},
		Vibrancy:             mygo.VibrancyMica,
		BackgroundColor:      "light-dark(#ffffff, #09090b)",
		Content:              ui.View(a.WidgetLibraryView),
	})
	a.widgetLibWin = w
	a.applyWindowAppearance()
	w.OnClosed(func() {
		if a.widgetLibWin == w {
			a.widgetLibWin = nil
		}
	})
}

// WidgetLibraryView renders the standalone TinadecUI Widget Library gallery.
func (a *App) WidgetLibraryView() {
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
			c.Root().Style(s.Background(tok.Panel))
		}

		tinadecui.Shell(c, tinadecui.ShellProps{
			Translucent: vibrant,
			Rail: func() {
				items := make([]tinadecui.NavRailItem, 0, len(widgetCategories())+1)
				items = append(items, tinadecui.NavRailItem{ID: WidgetCatAll, Label: i18n.T("cat.all"), Icon: tinadecui.IconGrid})
				for _, m := range widgetCategories() {
					items = append(items, tinadecui.NavRailItem{ID: m.ID, Label: i18n.T(m.LabelKey), Icon: m.Icon})
				}
				tinadecui.NavRail(c, tinadecui.NavRailProps{
					BrandImage:   resources.BrandSVGStyle(a.State.LogoStyle),
					BrandTooltip: appTitle,
					Items:        items,
					ActiveIDFn: a.widgetLibCatSig.Get,
					OnSelect: func(id string) {
						a.widgetLibCatSig.Set(id)
						a.widgetLibRevSig.Set(a.widgetLibRevSig.Peek() + 1)
					},
					Bottom: func() {
						ui.DynamicOn(a.themeKeySig.Get, func(string) {
							icon := tinadecui.IconMoon
							tip := "切换为深色主题"
							if a.State.DarkMode {
								icon = tinadecui.IconSun
								tip = "切换为浅色主题"
							}
							tinadecui.RailActionButton(c, icon, tip, false, func() {
								a.State.ToggleDarkMode()
								a.applyWindowAppearance()
								a.syncAll()
							})
						})
					},
				})
			},
			SidebarCollapsed: true,
			Main: func() {
				ui.DynamicOn(a.widgetLibCatSig.Get, func(string) {
					a.renderWidgetLibraryMain(c)
				})
			},
		})
	})
}

func (a *App) renderWidgetLibraryMain(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)
	cat := a.widgetLibCatSig.Get()
	title, subtitle, secIcon := "组件库 · "+i18n.T("cat.all"), i18n.T("cat.all.sub"), tinadecui.IconGrid
	if cat != "" && cat != WidgetCatAll {
		meta := widgetCategoryMeta(cat)
		title = "组件库 · " + i18n.T(meta.LabelKey)
		subtitle = i18n.T(meta.SubtitleKey)
		secIcon = meta.Icon
	}

	ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Gap(tinadecui.Space(2)),
		)).
		Children(func() {
			tb := c.TitleBar().Get()
			hdr := tinadecui.HeaderBar(c, tinadecui.HeaderBarProps{
				Leading: func() {
					ui.Box().
						Style(s.Of(
							s.Size(32),
							s.Radius(tinadecui.RadiusControlMD),
							s.Background(t.Raised),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.NoShrink(true),
						)).
						Children(func() {
							ui.Icon(secIcon).Style(s.Of(s.Size(16), s.TextColor(t.TextPrimary)))
						})
				},
				Title:    title,
				Subtitle: subtitle,
				Trailing: func() {
					tinadecui.Badge(c, "实时预览", tinadecui.ToneSuccess)
				},
			})
			hdr.DragWindow()
			if tb.Right > 0 {
				hdr.Style(s.Padding(tinadecui.Space(1)+2, tb.Right+8, tinadecui.Space(1)+2, tinadecui.Space(4)))
			}

			ui.ScrollView().
				Style(s.Of(
					s.Grow(1),
					s.Width(s.Fill),
					s.Padding(tinadecui.Space(1), tinadecui.Space(4), tinadecui.Space(6)),
					s.Gap(tinadecui.Space(4)),
				)).
				Children(func() {
					for _, spec := range a.widgetRegistry().List() {
						if cat != WidgetCatAll && spec.Category != cat {
							continue
						}
						a.renderWidgetGalleryCard(c, t, spec)
					}
				})
		})
}

func (a *App) widgetPreviewSize(variant WidgetVariant) (float32, float32) {
	switch {
	case variant.ColSpan == 4 && variant.RowSpan == 2:
		return 416, 208
	case variant.ColSpan == 2 && variant.RowSpan == 1:
		return 316, 158
	case variant.ColSpan == 1 && variant.RowSpan == 1:
		return 148, 148
	default:
		return 204, 204
	}
}

func (a *App) currentVariant(spec WidgetSpec) (int, WidgetVariant) {
	if a.widgetVariantIdx == nil {
		a.widgetVariantIdx = map[string]int{}
	}
	vIdx := a.widgetVariantIdx[spec.ID]
	if vIdx < 0 || vIdx >= len(spec.Variants) {
		vIdx = 0
	}
	return vIdx, spec.Variants[vIdx]
}

func (a *App) renderWidgetGalleryCard(c *ui.Context, t tinadecui.Tokens, spec WidgetSpec) {
	card := ui.Column().
		Key("gallery-" + spec.ID).
		Style(s.Of(
			s.Width(s.Fill),
			s.Padding(tinadecui.Space(4)),
			s.Gap(tinadecui.Space(3)),
			s.Radius(tinadecui.RadiusCard+2),
			s.Background(t.Panel),
			s.BorderWidth(1),
			s.BorderColor(t.BorderCard),
			s.Enter(s.Of(s.Opacity(0), s.Y(10), s.Scale(0.97))),
			ui.Animate(&slotSettleTransition),
		))
	tinadecui.ApplySurfaceMaterial(card, t, tinadecui.SurfaceCard)
	card.Children(func() {
		// Card header: icon + title + summary + quick Add button.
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
						ui.Box().
							Style(s.Of(
								s.Size(30),
								s.Radius(tinadecui.RadiusControl),
								s.Background(t.Raised),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.NoShrink(true),
							)).
							Children(func() {
								ui.Icon(spec.Icon).Style(s.Of(s.Size(15), s.TextColor(t.TextPrimary)))
							})
						ui.Column().
							Style(s.Of(s.Gap(1), s.MinWidth(0))).
							Children(func() {
								ui.Text(spec.Name).Style(s.Of(
									s.FontSize(t.Type.Section),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.MaxLines(1),
								))
								ui.Text(spec.Summary).Style(s.Of(
									s.FontSize(t.Type.Meta),
									s.TextColor(t.TextMuted),
									s.MaxLines(1),
								))
							})
					})
				ui.DynamicOn(a.widgetLibRevSig.Get, func(int) {
					_, variant := a.currentVariant(spec)
					tinadecui.ButtonWith(c, fmt.Sprintf("添加到桌面 (%d×%d)", variant.ColSpan, variant.RowSpan), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonPrimary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconPlus,
						OnClick: func() {
							a.State.AddWidgetSlot(spec.Kind, spec.Name, variant.ColSpan, variant.RowSpan)
							a.syncAll()
						},
					})
				})
			})

		// Phone-OS-style live preview stage. The preview card stays persistently mounted
		// so switching sizes smoothly morphs its aspect ratio via spring animation, AND
		// supports native cross-window drag directly onto any desktop grid cell.
		stageBG := t.Raised.Alpha(0.65)
		if t.Dark {
			stageBG = s.RGBA(255, 255, 255, 0.03)
		}
		ui.Column().
			Style(s.Of(
				s.Width(s.Fill),
				s.MinHeight(212),
				s.Padding(tinadecui.Space(4)),
				s.Radius(tinadecui.RadiusIsland),
				s.Background(stageBG),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault.Alpha(0.4)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(tinadecui.Space(3)),
			)).
			Children(func() {
				shadowAlpha := float32(0.08)
				if t.Dark {
					shadowAlpha = 0.28
				}
				previewCard := ui.Box().
					Key("preview-" + spec.ID).
					Style(s.Dynamic(func() s.Attr {
						_ = a.widgetLibRevSig.Get()
						_, variant := a.currentVariant(spec)
						prevW, prevH := a.widgetPreviewSize(variant)
						return s.Of(
							s.Width(prevW),
							s.Height(prevH),
							s.Padding(tinadecui.Space(3)),
							s.Radius(a.State.SlotRadius()),
							s.Background(t.Panel),
							s.BorderWidth(1),
							s.BorderColor(t.BorderCard),
							s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Spread: -4, Color: s.RGBA(0, 0, 0, shadowAlpha)}),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorGrab),
							ui.Animate(&slotSettleTransition),
						)
					})).
					DragFrom(func() any {
						_, variant := a.currentVariant(spec)
						return WidgetDragPayload{
							Kind:    spec.Kind,
							Label:   spec.Name,
							ColSpan: variant.ColSpan,
							RowSpan: variant.RowSpan,
						}
					}).
					DragDataFrom(func() transfer.Data {
						_, variant := a.currentVariant(spec)
						return WidgetDragPayload{
							Kind:    spec.Kind,
							Label:   spec.Name,
							ColSpan: variant.ColSpan,
							RowSpan: variant.RowSpan,
						}.transferData()
					}).
					DragStartDistance(6).
					DragLook(
						s.Opacity(0.95),
						s.Radius(a.State.SlotRadius()),
						s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Spread: -2, Color: s.RGBA(0, 0, 0, 0.34)}),
					)
				tinadecui.ApplySurfaceMaterial(previewCard, t, tinadecui.SurfaceCard)
				previewCard.Children(func() {
					ui.DynamicOn(a.widgetLibRevSig.Get, func(int) {
						_, variant := a.currentVariant(spec)
						prevW, prevH := a.widgetPreviewSize(variant)
						a.renderWidgetPreviewFace(c, t, spec.Kind, variant.ColSpan, variant.RowSpan, prevW, prevH)
					})
				})

				ui.Row().
					IgnoreInput(true).
					Style(s.Of(s.Gap(5), s.Align(s.Center))).
					Children(func() {
						ui.Icon(tinadecui.IconGrid).Style(s.Of(s.Size(11), s.TextColor(t.TextMuted.Alpha(0.75))))
						ui.Text("拖拽卡片直接放到桌面网格（触摸屏长按后拖出）").Style(s.Of(
							s.FontSize(11),
							s.TextColor(t.TextMuted.Alpha(0.8)),
							s.SingleLine(true),
						))
					})
			})

		// Size variant switcher pills (iOS / HyperOS gallery feel).
		ui.DynamicOn(a.widgetLibRevSig.Get, func(int) {
			vIdx, variant := a.currentVariant(spec)
			ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Wrap(true),
					s.Gap(tinadecui.Space(2)),
				)).
				Children(func() {
					ui.Row().
						Style(s.Of(s.Gap(tinadecui.Space(2)), s.Wrap(true), s.Align(s.Center))).
						Children(func() {
							for i, v := range spec.Variants {
								idx := i
								tinadecui.TagPill(c, v.Label, idx == vIdx, func() {
									a.widgetVariantIdx[spec.ID] = idx
									a.widgetLibRevSig.Set(a.widgetLibRevSig.Peek() + 1)
								})
							}
						})
					ui.Text(variant.Description).Style(s.Of(
						s.FontSize(t.Type.Meta),
						s.TextColor(t.TextMuted),
						s.SingleLine(true),
					))
				})
		})
	})
}
