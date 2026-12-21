package app

import (
	"fmt"
	"math"
	"time"
	_ "time/tzdata"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

type worldCity struct {
	Name        string
	Zone        string
	FallbackSec int
}

var defaultWorldCities = []worldCity{
	{Name: "北京", Zone: "Asia/Shanghai", FallbackSec: 8 * 3600},
	{Name: "东京", Zone: "Asia/Tokyo", FallbackSec: 9 * 3600},
	{Name: "伦敦", Zone: "Europe/London", FallbackSec: 0},
	{Name: "纽约", Zone: "America/New_York", FallbackSec: -5 * 3600},
}

var allWorldCities = []worldCity{
	{Name: "北京", Zone: "Asia/Shanghai", FallbackSec: 8 * 3600},
	{Name: "上海", Zone: "Asia/Shanghai", FallbackSec: 8 * 3600},
	{Name: "东京", Zone: "Asia/Tokyo", FallbackSec: 9 * 3600},
	{Name: "首尔", Zone: "Asia/Seoul", FallbackSec: 9 * 3600},
	{Name: "新加坡", Zone: "Asia/Singapore", FallbackSec: 8 * 3600},
	{Name: "悉尼", Zone: "Australia/Sydney", FallbackSec: 11 * 3600},
	{Name: "伦敦", Zone: "Europe/London", FallbackSec: 0},
	{Name: "巴黎", Zone: "Europe/Paris", FallbackSec: 1 * 3600},
	{Name: "纽约", Zone: "America/New_York", FallbackSec: -5 * 3600},
	{Name: "洛杉矶", Zone: "America/Los_Angeles", FallbackSec: -8 * 3600},
}

func worldCitiesForItem(it grid.StackItem) []worldCity {
	raw := it.ConfigString("cities", "")
	if raw == "" {
		return defaultWorldCities
	}
	names := strings.Split(raw, ",")
	out := make([]worldCity, 0, len(names))
	for _, nm := range names {
		nm = strings.TrimSpace(nm)
		for _, c := range allWorldCities {
			if c.Name == nm {
				out = append(out, c)
				break
			}
		}
	}
	if len(out) == 0 {
		return defaultWorldCities
	}
	return out
}

func formatClockHHMM(t time.Time, hour24 bool) string {
	if hour24 {
		return t.Format("15:04")
	}
	return t.Format("03:04")
}

var worldLocCache = map[string]*time.Location{}

func loadWorldLocation(c worldCity) *time.Location {
	if loc, ok := worldLocCache[c.Zone]; ok {
		return loc
	}
	loc, err := time.LoadLocation(c.Zone)
	if err != nil {
		loc = time.FixedZone(c.Name, c.FallbackSec)
	}
	worldLocCache[c.Zone] = loc
	return loc
}

func worldCityTimeInfo(localNow time.Time, city worldCity) (cityTime time.Time, dayWord string, offsetLabel string, isDay bool) {
	loc := loadWorldLocation(city)
	cityTime = localNow.In(loc)

	_, localOff := localNow.Zone()
	_, cityOff := cityTime.Zone()
	diffMin := (cityOff - localOff) / 60
	diffHours := float64(diffMin) / 60.0

	ly, lm, ld := localNow.Date()
	cy, cm, cd := cityTime.Date()
	localDay := time.Date(ly, lm, ld, 0, 0, 0, 0, time.UTC)
	cityDay := time.Date(cy, cm, cd, 0, 0, 0, 0, time.UTC)
	switch {
	case cityDay.After(localDay):
		dayWord = "明天"
	case cityDay.Before(localDay):
		dayWord = "昨天"
	default:
		dayWord = "今天"
	}

	switch {
	case diffMin == 0:
		offsetLabel = "本地"
	case diffMin%60 == 0:
		offsetLabel = fmt.Sprintf("%+d时", int(diffHours))
	default:
		offsetLabel = fmt.Sprintf("%+.1f时", diffHours)
	}

	h := cityTime.Hour()
	isDay = h >= 6 && h < 18
	return cityTime, dayWord, offsetLabel, isDay
}

// clockScale computes a strict uniform scale factor so every widget preserves
// identical internal proportions at any grid density (never hiding content).
func clockScale(cardW, cardH, refW, refH float32) float32 {
	if cardW <= 0 || cardH <= 0 {
		return 1
	}
	return clampf32(min(cardW/refW, cardH/refH), 0.18, 3.6)
}

func effectiveClockBox(colSpan, rowSpan int, cardW, cardH float32) (w, h float32) {
	if cardW > 20 && cardH > 20 {
		return cardW, cardH
	}
	if colSpan <= 0 {
		colSpan = 2
	}
	if rowSpan <= 0 {
		rowSpan = 1
	}
	// Fallback dimensions for overlay previews that don't supply pixel size.
	switch {
	case colSpan >= 4 && rowSpan == 2:
		return 560, 272
	case colSpan >= 2 && rowSpan == 1:
		return 280, 132
	case colSpan == 1 && rowSpan == 1:
		return 132, 132
	default:
		return 276, 276
	}
}

func isWideRatio(colSpan, rowSpan int, w, h float32) bool {
	if w > 0 && h > 0 {
		return w/h >= 1.45
	}
	return colSpan > rowSpan
}

// renderClockWidget renders the proportionally scaled Digital Clock widget (2×1, 2×2, 4×2)
// honoring each widget instance's own StackItem.Config.
func (a *App) renderClockWidget(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	now := a.clockNow()
	hour24 := item.ConfigBool("hour24", true)
	showSeconds := item.ConfigBool("showSeconds", true)
	showDate := item.ConfigBool("showDate", true)
	showProgress := item.ConfigBool("showProgress", true)
	m := ComputeWidgetMetrics(colSpan, rowSpan, cardW, cardH)
	hhmm := formatClockHHMM(now, hour24)
	sec := now.Format("05")
	dateShort := fmt.Sprintf("%02d/%02d %s", int(now.Month()), now.Day(), weekdayCN(now.Weekday()))
	dateLong := fmt.Sprintf("%d月%d日 · %s", int(now.Month()), now.Day(), weekdayCN(now.Weekday()))
	period := periodCN(now.Hour())
	dayFrac := float32(now.Hour()*3600+now.Minute()*60+now.Second()) / 86400.0
	if dayFrac < 0.02 {
		dayFrac = 0.02
	}
	if dayFrac > 1 {
		dayFrac = 1
	}

	compact := colSpan == 1 && rowSpan == 1
	if compact {
		sc := m.ScaleMini()
		ui.Column().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(3*sc),
			)).
			Children(func() {
				ui.Text(hhmm).Style(s.Of(
					s.FontSize(31*sc),
					s.FontWeight(s.Bold),
					s.TextColor(t.TextPrimary),
					s.SingleLine(true),
				))
				ui.Text(dateShort).Style(s.Of(
					s.FontSize(12*sc),
					s.TextColor(t.TextMuted),
					s.SingleLine(true),
				))
			})
		return
	}

	if m.Wide {
		// Unified 2:1 optical scale — single outer safe margin, zero inner double-padding.
		sc := m.ScaleWide()
		trackW := 102 * sc
		trackH := max(float32(3), 4.5*sc)
		ui.Row().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(8*sc),
			)).
			Children(func() {
				ui.Row().
					Style(s.Of(s.Align(s.End), s.Gap(5*sc), s.NoShrink(true))).
					Children(func() {
						ui.Text(hhmm).Style(s.Of(
							s.FontSize(46*sc),
							s.FontWeight(s.Bold),
							s.TextColor(t.TextPrimary),
							s.SingleLine(true),
							s.NoShrink(true),
						))
						if showSeconds {
							ui.Box().
								Style(s.Of(
									s.Padding(2*sc, 6*sc),
									s.Radius(999),
									s.Background(t.Raised),
									s.BorderWidth(max(float32(0.75), 1*sc*0.7)),
									s.BorderColor(t.BorderCard),
									s.Margin(0, 0, 7*sc, 0),
									s.NoShrink(true),
								)).
								Children(func() {
									ui.Text(sec).Style(s.Of(
										s.FontSize(13*sc),
										s.FontWeight(s.Semibold),
										s.TextColor(t.TextSecondary),
										s.SingleLine(true),
									))
								})
						}
					})

				ui.Column().
					Style(s.Of(s.Align(s.End), s.Justify(s.Center), s.Gap(4*sc), s.MinWidth(0))).
					Children(func() {
						ui.Row().
							Style(s.Of(s.Align(s.Center), s.Gap(4.5*sc))).
							Children(func() {
								ui.Icon(iconClock).Style(s.Of(s.Size(14*sc), s.TextColor(t.TextMuted)))
								ui.Text(period).Style(s.Of(
									s.FontSize(14*sc),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
								))
							})
						if showDate {
							ui.Text(dateLong).Style(s.Of(
								s.FontSize(12.5*sc),
								s.TextColor(t.TextSecondary),
								s.SingleLine(true),
							))
						}
						if showProgress {
							ui.Box().
								Style(s.Of(
									s.Width(trackW),
									s.Height(trackH),
									s.Radius(trackH/2),
									s.Background(t.Raised),
									s.Overflow(s.Clip),
								)).
								Children(func() {
									ui.Box().
										Style(s.Of(
											s.Width(trackW*dayFrac),
											s.Height(trackH),
											s.Radius(trackH/2),
											s.Background(t.TextPrimary.Alpha(0.78)),
										))
								})
						}
					})
			})
		return
	}

	// Square 1:1 layout (2×2, 3×3, 4×4...) using unified optical scale.
	sc := m.ScaleSquare()
	trackW := 162 * sc
	trackH := max(float32(3), 4.5*sc)
	ui.Column().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(9*sc),
		)).
		Children(func() {
			ui.Row().
				Style(s.Of(s.Align(s.Center), s.Gap(6*sc))).
				Children(func() {
					ui.Icon(iconClock).Style(s.Of(s.Size(15.5*sc), s.TextColor(t.TextMuted)))
					ui.Text(period).Style(s.Of(
						s.FontSize(15.5*sc),
						s.FontWeight(s.Medium),
						s.TextColor(t.TextSecondary),
						s.SingleLine(true),
					))
				})
			ui.Row().
				Style(s.Of(s.Align(s.End), s.Gap(7*sc))).
				Children(func() {
					ui.Text(hhmm).Style(s.Of(
						s.FontSize(64*sc),
						s.FontWeight(s.Bold),
						s.TextColor(t.TextPrimary),
						s.SingleLine(true),
					))
					if showSeconds {
						ui.Box().
							Style(s.Of(
								s.Padding(2.5*sc, 7.5*sc),
								s.Radius(999),
								s.Background(t.Raised),
								s.BorderWidth(max(float32(0.75), 1*sc*0.7)),
								s.BorderColor(t.BorderCard),
								s.Margin(0, 0, 11*sc, 0),
							)).
							Children(func() {
								ui.Text(sec).Style(s.Of(
									s.FontSize(15*sc),
									s.FontWeight(s.Semibold),
									s.TextColor(t.TextSecondary),
									s.SingleLine(true),
								))
							})
					}
				})
			if showDate {
				ui.Text(dateLong).Style(s.Of(
					s.FontSize(14.5*sc),
					s.TextColor(t.TextMuted),
					s.SingleLine(true),
				))
			}
			if showProgress {
				ui.Box().
					Style(s.Of(
						s.Width(trackW),
						s.Height(trackH),
						s.Radius(trackH/2),
						s.Background(t.Raised),
						s.Overflow(s.Clip),
						s.Margin(4*sc, 0, 0, 0),
					)).
					Children(func() {
						ui.Box().
							Style(s.Of(
								s.Width(trackW*dayFrac),
								s.Height(trackH),
								s.Radius(trackH/2),
								s.Background(t.TextPrimary.Alpha(0.78)),
							))
					})
			}
		})
}

// renderAnalogDial paints a crisp Swiss/iOS-inspired GPU vector analog clock face.
// darkFace lets World Clock automatically render night cities dark and day cities bright.
func (a *App) renderAnalogDial(t tinadecui.Tokens, now time.Time, size float32, darkFace, showNumerals, showSeconds bool, dateChip string) {
	if size < 24 {
		size = 24
	}
	faceBG := s.RGBA(255, 255, 255, 0.94)
	bezel := s.RGBA(0, 0, 0, 0.14)
	tickMinor := s.RGBA(0, 0, 0, 0.22)
	tickMajor := s.RGBA(0, 0, 0, 0.78)
	handInk := s.RGBA(20, 20, 24, 1)
	numInk := s.RGBA(24, 24, 28, 0.86)
	chipBG := s.RGBA(0, 0, 0, 0.06)
	if darkFace {
		faceBG = s.RGBA(24, 24, 28, 0.95)
		bezel = s.RGBA(255, 255, 255, 0.16)
		tickMinor = s.RGBA(255, 255, 255, 0.22)
		tickMajor = s.RGBA(255, 255, 255, 0.88)
		handInk = s.RGBA(246, 246, 248, 1)
		numInk = s.RGBA(246, 246, 248, 0.88)
		chipBG = s.RGBA(255, 255, 255, 0.10)
	}
	secAccent := s.RGB(249, 115, 22) // warm Swiss-style orange second hand

	box := ui.Box().
		IgnoreInput(true).
		Style(s.Of(
			s.Size(size),
			s.Shrink(0),
		))

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		rad := min(r.W, r.H) * 0.48
		if rad < 6 {
			return
		}

		// Face disc + outer bezel ring.
		p.FillPath((&ui.Path{}).Circle(cx, cy, rad), faceBG)
		p.StrokePath((&ui.Path{}).Circle(cx, cy, rad), max(float32(1), rad*0.026), bezel)

		// Tick marks: always render 12 bold hour markers + 48 fine minute ticks, scaled uniformly.
		for i := 0; i < 60; i++ {
			major := i%5 == 0
			ang := float64(i)*6.0*math.Pi/180.0 - math.Pi/2
			cosA, sinA := float32(math.Cos(ang)), float32(math.Sin(ang))
			outer := rad * 0.90
			inner := rad * 0.84
			sw := max(float32(0.5), rad*0.015)
			col := tickMinor
			if major {
				inner = rad * 0.80
				if i%15 == 0 {
					if !showNumerals {
						inner = rad * 0.74
					}
					sw = max(float32(1.0), rad*0.040)
				} else {
					sw = max(float32(0.8), rad*0.028)
				}
				col = tickMajor
			}
			path := (&ui.Path{}).
				MoveTo(cx+cosA*inner, cy+sinA*inner).
				LineTo(cx+cosA*outer, cy+sinA*outer).
				Cap(ui.RoundCap)
			p.StrokePath(path, sw, col)
		}

		// Compute smooth hand angles.
		sec := float64(now.Second())
		minVal := float64(now.Minute()) + sec/60.0
		hourVal := float64(now.Hour()%12) + minVal/60.0

		drawHand := func(deg, frontLen, tailLen, width float64, col s.Color) {
			ang := deg*math.Pi/180.0 - math.Pi/2
			cosA, sinA := float32(math.Cos(ang)), float32(math.Sin(ang))
			f := float32(frontLen)
			b := float32(tailLen)
			path := (&ui.Path{}).
				MoveTo(cx-cosA*b, cy-sinA*b).
				LineTo(cx+cosA*f, cy+sinA*f).
				Cap(ui.RoundCap)
			p.StrokePath(path, max(float32(1), float32(width)), col)
		}

		// Hour & minute hands.
		drawHand(hourVal*30.0, float64(rad)*0.48, float64(rad)*0.08, float64(rad)*0.072, handInk)
		drawHand(minVal*6.0, float64(rad)*0.69, float64(rad)*0.10, float64(rad)*0.046, handInk)

		// Accent second hand with crisp counterweight & center cap.
		if showSeconds {
			drawHand(sec*6.0, float64(rad)*0.77, float64(rad)*0.18, float64(rad)*0.024, secAccent)
		}
		capR := max(float32(1.4), rad*0.056)
		p.FillPath((&ui.Path{}).Circle(cx, cy, capR), handInk)
		p.FillPath((&ui.Path{}).Circle(cx, cy, capR*0.52), secAccent)
	})

	// Repaint GPU dial live on every second tick.
	ui.Effect(func() {
		_ = a.clockSig.Get()
		box.Repaint()
	})

	if showNumerals || dateChip != "" {
		box.Children(func() {
			if showNumerals {
				fs := max(float32(5), size*0.088)
				pad := size * 0.195
				place := func(lbl string, attrs ...s.Attr) {
					base := []s.Attr{s.Position(s.Absolute)}
					base = append(base, attrs...)
					ui.Box().IgnoreInput(true).Style(s.Of(base...)).Children(func() {
						ui.Text(lbl).Style(s.Of(
							s.FontSize(fs),
							s.FontWeight(s.Semibold),
							s.TextColor(numInk),
							s.SingleLine(true),
						))
					})
				}
				place("12", s.Top(pad), s.Left(0), s.Right(0), s.Align(s.Center))
				place("6", s.Bottom(pad), s.Left(0), s.Right(0), s.Align(s.Center))
				place("9", s.Left(pad), s.Top(0), s.Bottom(0), s.Justify(s.Center))
				place("3", s.Right(pad), s.Top(0), s.Bottom(0), s.Justify(s.Center))
			}
			if dateChip != "" {
				ui.Box().
					IgnoreInput(true).
					Style(s.Of(
						s.Position(s.Absolute),
						s.Left(0),
						s.Right(0),
						s.Bottom(size*0.29),
						s.Align(s.Center),
					)).
					Children(func() {
						ui.Box().
							Style(s.Of(
								s.Padding(size*0.014, size*0.044),
								s.Radius(999),
								s.Background(chipBG),
							)).
							Children(func() {
								ui.Text(dateChip).Style(s.Of(
									s.FontSize(max(float32(5), size*0.062)),
									s.FontWeight(s.Semibold),
									s.TextColor(numInk),
									s.SingleLine(true),
								))
							})
					})
			}
		})
	}
}

// renderAnalogClockWidget renders the proportionally scaled Analog Dial Clock (2×1, 2×2, 4×2)
// honoring each widget instance's own StackItem.Config.
func (a *App) renderAnalogClockWidget(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	now := a.clockNow()
	showNumerals := item.ConfigBool("showNumerals", true)
	showSeconds := item.ConfigBool("showSeconds", true)
	showDate := item.ConfigBool("showDate", true)
	dialTheme := item.ConfigString("dialTheme", "auto")
	darkFace := t.Dark
	switch dialTheme {
	case "dark":
		darkFace = true
	case "light":
		darkFace = false
	}
	m := ComputeWidgetMetrics(colSpan, rowSpan, cardW, cardH)
	_, weekNum := now.ISOWeek()
	_, offSec := now.Zone()
	tzStr := fmt.Sprintf("UTC%+d", offSec/3600)
	dateChip := ""
	if showDate {
		dateChip = fmt.Sprintf("%s %d", weekdayCN(now.Weekday()), now.Day())
	}
	dateLong := fmt.Sprintf("%d月%d日 · %s", int(now.Month()), now.Day(), weekdayCN(now.Weekday()))
	hhmm := now.Format("15:04")
	sec := now.Format("05")
	period := periodCN(now.Hour())

	if m.Wide {
		// Unified 2:1 optical scale — balanced breathing margin, zero double-padding.
		sc := m.ScaleWide()
		dialSize := min(m.WideDialSize(), 112*sc)
		ui.Row().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(10*sc),
			)).
			Children(func() {
				a.renderAnalogDial(t, now, dialSize, darkFace, showNumerals, showSeconds, "")

				ui.Column().
					Style(s.Of(
						s.Grow(1),
						s.Align(s.End),
						s.Justify(s.Center),
						s.Gap(3*sc),
						s.MinWidth(0),
					)).
					Children(func() {
						ui.Text(period).Style(s.Of(
							s.FontSize(13*sc),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextMuted),
							s.SingleLine(true),
						))
						ui.Row().
							Style(s.Of(s.Align(s.End), s.Gap(4*sc), s.NoShrink(true))).
							Children(func() {
								ui.Text(hhmm).Style(s.Of(
									s.FontSize(39*sc),
									s.FontWeight(s.Bold),
									s.TextColor(t.TextPrimary),
									s.SingleLine(true),
									s.NoShrink(true),
								))
								if showSeconds {
									ui.Text(sec).Style(s.Of(
										s.FontSize(14*sc),
										s.FontWeight(s.Semibold),
										s.TextColor(s.RGB(249, 115, 22)),
										s.Margin(0, 0, 5.5*sc, 0),
										s.SingleLine(true),
									))
								}
							})
						if showDate {
							ui.Text(dateLong).Style(s.Of(
								s.FontSize(12.5*sc),
								s.TextColor(t.TextSecondary),
								s.SingleLine(true),
							))
						}
						ui.Row().
							Style(s.Of(s.Gap(6*sc), s.Margin(2*sc, 0, 0, 0), s.Align(s.Center))).
							Children(func() {
								ui.Box().
									Style(s.Of(
										s.Padding(2*sc, 6.5*sc),
										s.Radius(999),
										s.Background(t.Raised),
										s.BorderWidth(1),
										s.BorderColor(t.BorderCard),
									)).
									Children(func() {
										ui.Text(fmt.Sprintf("第 %d 周 · %s", weekNum, tzStr)).Style(s.Of(
											s.FontSize(10.5*sc),
											s.FontWeight(s.Medium),
											s.TextColor(t.TextSecondary),
											s.SingleLine(true),
										))
									})
							})
					})
			})
		return
	}

	// Square 1:1 hero analog dial (2×2, 3×3, 4×4...) at ~80.5% of outer card side.
	dialSize := m.SquareDialSize()
	ui.Box().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
		)).
		Children(func() {
			a.renderAnalogDial(t, now, dialSize, darkFace, showNumerals, showSeconds, dateChip)
		})
}

func dayNightDotColor(isDay bool) s.Color {
	if isDay {
		return s.RGB(245, 158, 11) // warm sun amber
	}
	return s.RGB(99, 102, 241) // calm night indigo
}

// renderWorldClockWidget renders the proportionally scaled World Clock widget (2×1, 2×2, 4×2)
// honoring each widget instance's own StackItem.Config (cities, hour24, showOffset).
func (a *App) renderWorldClockWidget(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	now := a.clockNow()
	hour24 := item.ConfigBool("hour24", true)
	showOffset := item.ConfigBool("showOffset", true)
	citiesAll := worldCitiesForItem(item)
	if len(citiesAll) > 4 {
		citiesAll = citiesAll[:4]
	}
	m := ComputeWidgetMetrics(colSpan, rowSpan, cardW, cardH)
	h := m.InnerH

	if m.Wide {
		// Consistent 4-city analog-dial strip across all 2:1 scales (zero double-padding).
		sc := m.ScaleWideDetail()
		dialSize := min(100*sc, h*0.48)
		ui.Row().
			IgnoreInput(true).
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(6*sc),
			)).
			Children(func() {
				for i, city := range citiesAll {
					if i > 0 {
						ui.Box().Style(s.Of(
							s.Width(max(float32(0.75), 1)),
							s.Height(h*0.70),
							s.Shrink(0),
							s.Background(t.BorderDefault.Alpha(0.45)),
						))
					}
					ct, dayWord, offLbl, isDay := worldCityTimeInfo(now, city)
					ui.Column().
						Style(s.Of(
							s.Grow(1),
							s.MinWidth(0),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(6.5*sc),
						)).
						Children(func() {
							a.renderAnalogDial(t, ct, dialSize, !isDay, false, true, "")
							ui.Column().
								Style(s.Of(s.Align(s.Center), s.Gap(2*sc))).
								Children(func() {
									ui.Row().
										Style(s.Of(s.Align(s.Center), s.Gap(5*sc))).
										Children(func() {
											ui.Box().Style(s.Of(
												s.Size(6.5*sc),
												s.Radius(999),
												s.Background(dayNightDotColor(isDay)),
											))
											ui.Text(city.Name).Style(s.Of(
												s.FontSize(15.5*sc),
												s.FontWeight(s.Semibold),
												s.TextColor(t.TextPrimary),
												s.SingleLine(true),
											))
										})
									ui.Text(formatClockHHMM(ct, hour24)).Style(s.Of(
										s.FontSize(24*sc),
										s.FontWeight(s.Bold),
										s.TextColor(t.TextPrimary),
										s.SingleLine(true),
									))
									if showOffset {
										ui.Text(fmt.Sprintf("%s · %s", dayWord, offLbl)).Style(s.Of(
											s.FontSize(11.5*sc),
											s.TextColor(t.TextMuted),
											s.SingleLine(true),
										))
									}
								})
						})
				}
			})
		return
	}

	// Square 1:1 layout (2×2, 3×3, 4×4...): clean 4-city instrument table.
	sc := m.ScaleSquare()
	ui.Column().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Justify(s.SpaceBetween),
		)).
		Children(func() {
			for i, city := range citiesAll {
				if i > 0 {
					ui.Box().Style(s.Of(
						s.Width(s.Fill),
						s.Height(max(float32(0.75), 1)),
						s.Shrink(0),
						s.Background(t.BorderDefault.Alpha(0.42)),
					))
				}
				ct, dayWord, offLbl, isDay := worldCityTimeInfo(now, city)
				ui.Row().
					Style(s.Of(
						s.Width(s.Fill),
						s.Grow(1),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(8*sc),
					)).
					Children(func() {
						ui.Column().
							Style(s.Of(s.Gap(1*sc), s.MinWidth(0))).
							Children(func() {
								ui.Row().
									Style(s.Of(s.Align(s.Center), s.Gap(6*sc))).
									Children(func() {
										ui.Box().Style(s.Of(
											s.Size(7*sc),
											s.Radius(999),
											s.Background(dayNightDotColor(isDay)),
										))
										ui.Text(city.Name).Style(s.Of(
											s.FontSize(16*sc),
											s.FontWeight(s.Semibold),
											s.TextColor(t.TextPrimary),
											s.SingleLine(true),
										))
									})
								if showOffset {
									ui.Text(fmt.Sprintf("%s · %s", dayWord, offLbl)).Style(s.Of(
										s.FontSize(11.5*sc),
										s.TextColor(t.TextMuted),
										s.SingleLine(true),
									))
								}
							})
						ui.Text(formatClockHHMM(ct, hour24)).Style(s.Of(
							s.FontSize(24*sc),
							s.FontWeight(s.Bold),
							s.TextColor(t.TextPrimary),
							s.SingleLine(true),
						))
					})
			}
		})
}
