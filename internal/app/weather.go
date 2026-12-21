package app

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PresetCity describes a selectable city for Weather and World Clock widgets.
type PresetCity struct {
	Name    string
	Admin1  string
	Country string
	Lat     float64
	Lon     float64
}

var presetWeatherCities = []PresetCity{
	{Name: "北京", Lat: 39.9042, Lon: 116.4074},
	{Name: "上海", Lat: 31.2304, Lon: 121.4737},
	{Name: "广州", Lat: 23.1291, Lon: 113.2644},
	{Name: "深圳", Lat: 22.5431, Lon: 114.0579},
	{Name: "杭州", Lat: 30.2741, Lon: 120.1551},
	{Name: "成都", Lat: 30.5728, Lon: 104.0668},
	{Name: "东京", Lat: 35.6762, Lon: 139.6503},
	{Name: "伦敦", Lat: 51.5074, Lon: -0.1278},
	{Name: "纽约", Lat: 40.7128, Lon: -74.0060},
}

// WeatherHourlyPoint holds a single upcoming hour's temperature and WMO code.
type WeatherHourlyPoint struct {
	Label string
	TempC float64
	Code  int
}

// WeatherDailyPoint holds a single day's forecast range and WMO code.
type WeatherDailyPoint struct {
	Label string
	MinC  float64
	MaxC  float64
	Code  int
}

// WeatherSnapshot holds normalized weather data cached per city.
type WeatherSnapshot struct {
	City      string
	TempC     float64
	FeelsC    float64
	Humidity  int
	WindKMH   float64
	Code      int
	IsDay     bool
	MinC      float64
	MaxC      float64
	Hourly    []WeatherHourlyPoint
	Daily     []WeatherDailyPoint
	FetchedAt time.Time
	Live      bool
}

var (
	weatherMu       sync.RWMutex
	weatherCache    = map[string]WeatherSnapshot{}
	weatherInFlight = map[string]bool{}
	weatherHTTP     = &http.Client{Timeout: 8 * time.Second}
)

var (
	iconSun      = tinadecui.ParseIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>`)
	iconMoon     = tinadecui.ParseIcon(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	iconCloud    = tinadecui.ParseIcon(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	iconPartly   = tinadecui.ParseIcon(`<path d="M12 2v2M4.93 4.93l1.41 1.41M20 12h2M19.07 4.93l-1.41 1.41M15.947 12.65a4 4 0 0 0-5.925-4.128"/><path d="M13 22H7a5 5 0 1 1 4.9-6H13a3 3 0 0 1 0 6Z"/>`)
	iconRain     = tinadecui.ParseIcon(`<path d="M4 14.899A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 2.5 8.242"/><path d="M16 14v6M8 14v6M12 16v6"/>`)
	iconSnow     = tinadecui.ParseIcon(`<path d="M4 14.899A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 2.5 8.242"/><path d="M8 15h.01M8 19h.01M12 17h.01M12 21h.01M16 15h.01M16 19h.01"/>`)
	iconThunder  = tinadecui.ParseIcon(`<path d="M6 16.326A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 .5 8.973"/><path d="m13 12-3 5h4l-3 5"/>`)
	iconFog      = tinadecui.ParseIcon(`<path d="M4 14.899A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 2.5 8.242"/><path d="M16 17H7M17 21H9"/>`)
	iconWind     = tinadecui.ParseIcon(`<path d="M17.7 7.7a2.5 2.5 0 1 1 1.8 4.3H2"/><path d="M9.6 4.6A2 2 0 1 1 11 8H2"/><path d="M12.6 19.4A2 2 0 1 0 14 16H2"/>`)
	iconDroplets = tinadecui.ParseIcon(`<path d="M7 16.3c2.2 0 4-1.83 4-4.05 0-1.16-.57-2.26-1.71-3.19S7.29 6.75 7 5.3c-.29 1.45-1.14 2.84-2.29 3.76S3 11.1 3 12.25c0 2.22 1.8 4.05 4 4.05z"/><path d="M12.56 6.6A10.97 10.97 0 0 0 14 3.02c.5 2.5 2 4.9 4 6.5s3 3.5 3 5.5a6.98 6.98 0 0 1-11.91 4.97"/>`)
	iconRefresh  = tinadecui.ParseIcon(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	iconSearch   = tinadecui.ParseIcon(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
)

func wmoInfo(code int, isDay bool) (label string, icon *ui.SVG, tint s.Color) {
	switch {
	case code == 0:
		if isDay {
			return "晴", iconSun, s.RGB(245, 158, 11)
		}
		return "晴夜", iconMoon, s.RGB(129, 140, 248)
	case code == 1 || code == 2:
		if isDay {
			return "多云", iconPartly, s.RGB(251, 191, 36)
		}
		return "少云", iconCloud, s.RGB(148, 163, 184)
	case code == 3:
		return "阴", iconCloud, s.RGB(148, 163, 184)
	case code == 45 || code == 48:
		return "雾", iconFog, s.RGB(148, 163, 184)
	case code >= 51 && code <= 67 || code >= 80 && code <= 82:
		return "有雨", iconRain, s.RGB(56, 189, 248)
	case code >= 71 && code <= 77 || code == 85 || code == 86:
		return "降雪", iconSnow, s.RGB(186, 230, 253)
	case code >= 95:
		return "雷阵雨", iconThunder, s.RGB(250, 204, 21)
	default:
		return "多云", iconPartly, s.RGB(148, 163, 184)
	}
}

func weatherCoordsForItem(it grid.StackItem) (city string, lat, lon float64) {
	city = it.ConfigString("city", "北京")
	latStr := it.ConfigString("lat", "")
	lonStr := it.ConfigString("lon", "")
	if latStr != "" && lonStr != "" {
		la, e1 := strconv.ParseFloat(latStr, 64)
		lo, e2 := strconv.ParseFloat(lonStr, 64)
		if e1 == nil && e2 == nil {
			return city, la, lo
		}
	}
	for _, pc := range presetWeatherCities {
		if pc.Name == city {
			return pc.Name, pc.Lat, pc.Lon
		}
	}
	return "北京", 39.9042, 116.4074
}

func weatherCacheKey(lat, lon float64) string {
	return fmt.Sprintf("%.2f,%.2f", lat, lon)
}

func fallbackWeatherSnapshot(city string, now time.Time) WeatherSnapshot {
	// Smooth realistic default curve per city so frame 0 looks crisp even offline.
	base := float64(18)
	code := 0
	hum := 46
	wind := 9.2
	switch city {
	case "上海":
		base, code, hum = 19, 2, 62
	case "广州", "深圳":
		base, code, hum = 25, 2, 68
	case "杭州":
		base, code, hum = 18, 1, 58
	case "成都":
		base, code, hum = 16, 3, 72
	case "东京":
		base, code, hum = 14, 1, 52
	case "伦敦":
		base, code, hum, wind = 10, 61, 79, 16.4
	case "纽约":
		base, code, hum, wind = 8, 2, 54, 13.8
	case "北京":
		base, code, hum = 6, 0, 38
	}
	isDay := now.Hour() >= 6 && now.Hour() < 18
	hourly := make([]WeatherHourlyPoint, 0, 5)
	for i := 0; i < 5; i++ {
		hr := now.Add(time.Duration(i) * time.Hour)
		lbl := "现在"
		if i > 0 {
			lbl = hr.Format("15时")
		}
		delta := math.Sin(float64(hr.Hour()-9)/12.0*math.Pi) * 4.0
		hourly = append(hourly, WeatherHourlyPoint{
			Label: lbl,
			TempC: base + delta,
			Code:  code,
		})
	}
	daily := []WeatherDailyPoint{
		{Label: "今天", MinC: base - 4, MaxC: base + 5, Code: code},
		{Label: "明天", MinC: base - 3, MaxC: base + 4, Code: 2},
		{Label: "后天", MinC: base - 5, MaxC: base + 3, Code: 0},
	}
	return WeatherSnapshot{
		City:     city,
		TempC:    base,
		FeelsC:   base - 1,
		Humidity: hum,
		WindKMH:  wind,
		Code:     code,
		IsDay:    isDay,
		MinC:     base - 4,
		MaxC:     base + 5,
		Hourly:   hourly,
		Daily:    daily,
		Live:     false,
	}
}

func (a *App) peekWeatherSnapshot(city string, lat, lon float64, now time.Time) WeatherSnapshot {
	key := weatherCacheKey(lat, lon)
	weatherMu.RLock()
	snap, ok := weatherCache[key]
	weatherMu.RUnlock()
	if ok {
		snap.City = city
		return snap
	}
	return fallbackWeatherSnapshot(city, now)
}

func (a *App) getWeatherSnapshot(city string, lat, lon float64, now time.Time) WeatherSnapshot {
	key := weatherCacheKey(lat, lon)
	weatherMu.RLock()
	snap, ok := weatherCache[key]
	weatherMu.RUnlock()
	if ok {
		snap.City = city
		if time.Since(snap.FetchedAt) > 15*time.Minute {
			a.triggerWeatherFetch(city, lat, lon, false)
		}
		return snap
	}
	a.triggerWeatherFetch(city, lat, lon, false)
	return fallbackWeatherSnapshot(city, now)
}

func (a *App) triggerWeatherFetch(city string, lat, lon float64, force bool) {
	key := weatherCacheKey(lat, lon)
	weatherMu.Lock()
	if weatherInFlight[key] {
		weatherMu.Unlock()
		return
	}
	if !force {
		if snap, ok := weatherCache[key]; ok && time.Since(snap.FetchedAt) < 15*time.Minute {
			weatherMu.Unlock()
			return
		}
	}
	weatherInFlight[key] = true
	weatherMu.Unlock()

	go func() {
		defer func() {
			weatherMu.Lock()
			delete(weatherInFlight, key)
			weatherMu.Unlock()
		}()
		snap, err := fetchOpenMeteo(city, lat, lon)
		if err != nil {
			return
		}
		weatherMu.Lock()
		weatherCache[key] = snap
		weatherMu.Unlock()
		if a.win != nil && !a.win.IsDestroyed() {
			mygoDispatch(a)
		}
	}()
}

// mygoDispatch marshals background weather updates strictly onto the mygo main UI thread.
func mygoDispatch(a *App) {
	if a == nil || a.weatherRevSig == nil {
		return
	}
	mygo.RunOnMain(func() {
		defer func() { _ = recover() }()
		if a.weatherRevSig != nil {
			a.weatherRevSig.Set(a.weatherRevSig.Peek() + 1)
		}
	})
}

func fetchOpenMeteo(city string, lat, lon float64) (WeatherSnapshot, error) {
	u := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m,is_day&hourly=temperature_2m,weather_code&daily=weather_code,temperature_2m_max,temperature_2m_min&timezone=auto&forecast_days=4",
		lat, lon,
	)
	resp, err := weatherHTTP.Get(u)
	if err != nil {
		return WeatherSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return WeatherSnapshot{}, fmt.Errorf("open-meteo status %d", resp.StatusCode)
	}
	var payload struct {
		Current struct {
			Temp     float64 `json:"temperature_2m"`
			Feels    float64 `json:"apparent_temperature"`
			Humidity int     `json:"relative_humidity_2m"`
			Wind     float64 `json:"wind_speed_10m"`
			Code     int     `json:"weather_code"`
			IsDay    int     `json:"is_day"`
			Time     string  `json:"time"`
		} `json:"current"`
		Hourly struct {
			Time []string  `json:"time"`
			Temp []float64 `json:"temperature_2m"`
			Code []int     `json:"weather_code"`
		} `json:"hourly"`
		Daily struct {
			Time []string  `json:"time"`
			Code []int     `json:"weather_code"`
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return WeatherSnapshot{}, err
	}
	nowHour := ""
	if len(payload.Current.Time) >= 13 {
		nowHour = payload.Current.Time[:13]
	}
	startIdx := 0
	for i, ts := range payload.Hourly.Time {
		if nowHour != "" && len(ts) >= 13 && ts[:13] >= nowHour {
			startIdx = i
			break
		}
	}
	hourly := make([]WeatherHourlyPoint, 0, 5)
	for i := 0; i < 5 && startIdx+i < len(payload.Hourly.Temp); i++ {
		idx := startIdx + i
		lbl := "现在"
		if i > 0 && idx < len(payload.Hourly.Time) && len(payload.Hourly.Time[idx]) >= 13 {
			lbl = payload.Hourly.Time[idx][11:13] + "时"
		}
		code := payload.Current.Code
		if idx < len(payload.Hourly.Code) {
			code = payload.Hourly.Code[idx]
		}
		hourly = append(hourly, WeatherHourlyPoint{Label: lbl, TempC: payload.Hourly.Temp[idx], Code: code})
	}
	dayNames := []string{"今天", "明天", "后天"}
	daily := make([]WeatherDailyPoint, 0, 3)
	for i := 0; i < 3 && i < len(payload.Daily.Max) && i < len(payload.Daily.Min); i++ {
		lbl := dayNames[i]
		code := 0
		if i < len(payload.Daily.Code) {
			code = payload.Daily.Code[i]
		}
		daily = append(daily, WeatherDailyPoint{Label: lbl, MinC: payload.Daily.Min[i], MaxC: payload.Daily.Max[i], Code: code})
	}
	minC, maxC := payload.Current.Temp-4, payload.Current.Temp+4
	if len(daily) > 0 {
		minC, maxC = daily[0].MinC, daily[0].MaxC
	}
	return WeatherSnapshot{
		City:      city,
		TempC:     payload.Current.Temp,
		FeelsC:    payload.Current.Feels,
		Humidity:  payload.Current.Humidity,
		WindKMH:   payload.Current.Wind,
		Code:      payload.Current.Code,
		IsDay:     payload.Current.IsDay != 0,
		MinC:      minC,
		MaxC:      maxC,
		Hourly:    hourly,
		Daily:     daily,
		FetchedAt: time.Now(),
		Live:      true,
	}, nil
}

// searchWeatherCities resolves a city query via Open-Meteo Geocoding.
func searchWeatherCities(query string) ([]PresetCity, error) {
	if query == "" {
		return nil, nil
	}
	u := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(query) + "&count=5&language=zh"
	resp, err := weatherHTTP.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("geocoding status %d", resp.StatusCode)
	}
	var payload struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	out := make([]PresetCity, 0, len(payload.Results))
	for _, r := range payload.Results {
		out = append(out, PresetCity{
			Name:    r.Name,
			Admin1:  r.Admin1,
			Country: r.Country,
			Lat:     r.Latitude,
			Lon:     r.Longitude,
		})
	}
	return out, nil
}

func formatTemp(c float64, unit string) string {
	if unit == "F" {
		return fmt.Sprintf("%.0f°", math.Round(c*9/5+32))
	}
	return fmt.Sprintf("%.0f°", math.Round(c))
}

func (a *App) globalWeatherCoords() (city string, lat, lon float64) {
	wc := a.State.Weather
	city = wc.City
	if city == "" {
		city = "北京"
	}
	if wc.Lat != 0 || wc.Lon != 0 {
		return city, wc.Lat, wc.Lon
	}
	for _, pc := range presetWeatherCities {
		if pc.Name == city {
			return pc.Name, pc.Lat, pc.Lon
		}
	}
	return "北京", 39.9042, 116.4074
}

// renderWeatherWidget dispatches to the dedicated single-ratio weather widget
// renderer using the unified global weather settings from State.Weather.
func (a *App) renderWeatherWidget(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	if a.weatherRevSig != nil {
		_ = a.weatherRevSig.Get()
	}
	now := a.clockNow()
	city, lat, lon := a.globalWeatherCoords()
	wc := a.State.Weather
	unit := wc.Unit
	if unit != "F" {
		unit = "C"
	}
	showDetails := wc.ShowDetails
	showFeels := wc.ShowFeelsLike
	showHourly := wc.ShowHourly
	snap := a.getWeatherSnapshot(city, lat, lon, now)
	condLabel, condIcon, condTint := wmoInfo(snap.Code, snap.IsDay)
	w, h := effectiveClockBox(colSpan, rowSpan, cardW, cardH)

	switch item.Kind {
	case grid.StackItemKindWeatherSquare:
		a.renderWeatherSquareFace(t, snap, condLabel, condIcon, condTint, unit, showDetails, showHourly, w, h)
	case grid.StackItemKindWeatherHourly:
		a.renderWeatherHourlyFace(t, snap, condLabel, condIcon, condTint, unit, w, h)
	case grid.StackItemKindWeatherForecast:
		a.renderWeatherForecastFace(t, snap, condLabel, condIcon, condTint, unit, showDetails, showFeels, w, h)
	default:
		// Legacy saved square slots (e.g. an old 4×4 "weather" card) render cleanly as square.
		if !isWideRatio(colSpan, rowSpan, w, h) {
			a.renderWeatherSquareFace(t, snap, condLabel, condIcon, condTint, unit, showDetails, showHourly, w, h)
			return
		}
		a.renderWeatherCompactFace(t, snap, condLabel, condIcon, condTint, unit, w, h)
	}
}

// renderWeatherCompactFace renders 「实时天气」 (locked 2:1, single outer margin).
func (a *App) renderWeatherCompactFace(t tinadecui.Tokens, snap WeatherSnapshot, condLabel string, condIcon *ui.SVG, condTint s.Color, unit string, w, h float32) {
	m := ComputeWidgetMetrics(2, 1, w, h)
	sc := m.ScaleWide()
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
				Style(s.Of(s.Align(s.Center), s.Gap(8*sc), s.NoShrink(true))).
				Children(func() {
					ui.Icon(condIcon).Style(s.Of(s.Size(44*sc), s.TextColor(condTint)))
					ui.Text(formatTemp(snap.TempC, unit)).Style(s.Of(
						s.FontSize(50*sc),
						s.FontWeight(s.Bold),
						s.TextColor(t.TextPrimary),
						s.SingleLine(true),
						s.NoShrink(true),
					))
				})

			ui.Column().
				Style(s.Of(s.Align(s.End), s.Justify(s.Center), s.Gap(3*sc), s.MinWidth(0))).
				Children(func() {
					ui.Text(snap.City).Style(s.Of(
						s.FontSize(17.5*sc),
						s.FontWeight(s.Semibold),
						s.TextColor(t.TextPrimary),
						s.SingleLine(true),
					))
					ui.Text(condLabel).Style(s.Of(
						s.FontSize(13.5*sc),
						s.TextColor(t.TextSecondary),
						s.SingleLine(true),
					))
					ui.Text(fmt.Sprintf("%s / %s", formatTemp(snap.MaxC, unit), formatTemp(snap.MinC, unit))).Style(s.Of(
						s.FontSize(12.5*sc),
						s.TextColor(t.TextMuted),
						s.SingleLine(true),
					))
				})
		})
}

// renderWeatherSquareFace renders 「今日天气」 (locked 1:1, single outer margin).
func (a *App) renderWeatherSquareFace(t tinadecui.Tokens, snap WeatherSnapshot, condLabel string, condIcon *ui.SVG, condTint s.Color, unit string, showDetails, showHourly bool, w, h float32) {
	m := ComputeWidgetMetrics(2, 2, w, h)
	sc := m.ScaleSquare()
	ui.Column().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Justify(s.SpaceBetween),
		)).
		Children(func() {
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween))).
				Children(func() {
					ui.Text(snap.City).Style(s.Of(
						s.FontSize(20*sc),
						s.FontWeight(s.Semibold),
						s.TextColor(t.TextPrimary),
						s.SingleLine(true),
					))
					ui.Icon(condIcon).Style(s.Of(s.Size(32*sc), s.TextColor(condTint)))
				})

			ui.Column().
				Style(s.Of(s.Gap(2*sc))).
				Children(func() {
					ui.Text(formatTemp(snap.TempC, unit)).Style(s.Of(
						s.FontSize(60*sc),
						s.FontWeight(s.Bold),
						s.TextColor(t.TextPrimary),
						s.SingleLine(true),
					))
					ui.Row().Style(s.Of(s.Gap(8*sc), s.Align(s.Center))).Children(func() {
						ui.Text(condLabel).Style(s.Of(
							s.FontSize(15*sc),
							s.FontWeight(s.Medium),
							s.TextColor(t.TextSecondary),
							s.SingleLine(true),
						))
						ui.Text(fmt.Sprintf("%s / %s", formatTemp(snap.MaxC, unit), formatTemp(snap.MinC, unit))).Style(s.Of(
							s.FontSize(13.5*sc),
							s.TextColor(t.TextMuted),
							s.SingleLine(true),
						))
					})
				})

			if showHourly && len(snap.Hourly) > 0 {
				ui.Row().
					Style(s.Of(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center))).
					Children(func() {
						limit := min(4, len(snap.Hourly))
						for i := 0; i < limit; i++ {
							hp := snap.Hourly[i]
							_, hIcon, hTint := wmoInfo(hp.Code, snap.IsDay)
							ui.Column().Style(s.Of(s.Align(s.Center), s.Gap(2.5*sc))).Children(func() {
								ui.Text(hp.Label).Style(s.Of(s.FontSize(11*sc), s.TextColor(t.TextMuted), s.SingleLine(true)))
								ui.Icon(hIcon).Style(s.Of(s.Size(18*sc), s.TextColor(hTint)))
								ui.Text(formatTemp(hp.TempC, unit)).Style(s.Of(s.FontSize(12.5*sc), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
							})
						}
					})
			}
			if showDetails {
				ui.Row().Style(s.Of(s.Gap(11*sc), s.Align(s.Center))).Children(func() {
					ui.Row().Style(s.Of(s.Gap(3.5*sc), s.Align(s.Center))).Children(func() {
						ui.Icon(iconDroplets).Style(s.Of(s.Size(12.5*sc), s.TextColor(s.RGB(56, 189, 248))))
						ui.Text(fmt.Sprintf("%d%%", snap.Humidity)).Style(s.Of(s.FontSize(11.5*sc), s.TextColor(t.TextSecondary)))
					})
					ui.Row().Style(s.Of(s.Gap(3.5*sc), s.Align(s.Center))).Children(func() {
						ui.Icon(iconWind).Style(s.Of(s.Size(12.5*sc), s.TextColor(t.TextMuted)))
						ui.Text(fmt.Sprintf("%.0f km/h", snap.WindKMH)).Style(s.Of(s.FontSize(11.5*sc), s.TextColor(t.TextSecondary)))
					})
				})
			}
		})
}

// renderWeatherHourlyFace renders 「逐小时预报」 (locked 2:1, single outer margin).
func (a *App) renderWeatherHourlyFace(t tinadecui.Tokens, snap WeatherSnapshot, condLabel string, condIcon *ui.SVG, condTint s.Color, unit string, w, h float32) {
	m := ComputeWidgetMetrics(4, 2, w, h)
	sc := m.ScaleWideDetail()
	ui.Column().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Justify(s.Start),
			s.Gap(10*sc),
		)).
		Children(func() {
			// Top summary strip.
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween))).
				Children(func() {
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10*sc))).Children(func() {
						ui.Icon(condIcon).Style(s.Of(s.Size(39*sc), s.TextColor(condTint)))
						ui.Text(formatTemp(snap.TempC, unit)).Style(s.Of(
							s.FontSize(43*sc),
							s.FontWeight(s.Bold),
							s.TextColor(t.TextPrimary),
							s.SingleLine(true),
						))
						ui.Column().Style(s.Of(s.Gap(1*sc))).Children(func() {
							ui.Text(snap.City).Style(s.Of(s.FontSize(18.5*sc), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
							ui.Text(fmt.Sprintf("%s · %s / %s", condLabel, formatTemp(snap.MaxC, unit), formatTemp(snap.MinC, unit))).Style(s.Of(s.FontSize(13*sc), s.TextColor(t.TextMuted), s.SingleLine(true)))
						})
					})
					ui.Text("未来温度趋势").Style(s.Of(s.FontSize(13*sc), s.TextColor(t.TextMuted), s.SingleLine(true)))
				})

			// Subtle divider.
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(max(float32(0.75), 1)), s.Background(t.BorderDefault.Alpha(0.35))))

			// Hourly columns with balanced relative temperature bars.
			if len(snap.Hourly) > 0 {
				minT, maxT := snap.Hourly[0].TempC, snap.Hourly[0].TempC
				for _, hp := range snap.Hourly {
					if hp.TempC < minT {
						minT = hp.TempC
					}
					if hp.TempC > maxT {
						maxT = hp.TempC
					}
				}
				span := maxT - minT
				if span < 1 {
					span = 1
				}
				ui.Row().
					Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(8*sc))).
					Children(func() {
						for _, hp := range snap.Hourly {
							_, hIcon, hTint := wmoInfo(hp.Code, snap.IsDay)
							frac := float32((hp.TempC - minT) / span)
							barH := (26 + 58*frac) * sc
							ui.Column().
								Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.End), s.Gap(5*sc))).
								Children(func() {
									ui.Text(formatTemp(hp.TempC, unit)).Style(s.Of(s.FontSize(15*sc), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
									ui.Box().Style(s.Of(
										s.Width(20*sc),
										s.Height(barH),
										s.Radius(999),
										s.Background(hTint.Alpha(0.78)),
									))
									ui.Icon(hIcon).Style(s.Of(s.Size(21*sc), s.TextColor(hTint)))
									ui.Text(hp.Label).Style(s.Of(s.FontSize(12*sc), s.TextColor(t.TextMuted), s.SingleLine(true)))
								})
						}
					})
			}
		})
}

// renderWeatherForecastFace renders 「多日预报」 (locked 2:1, single outer margin).
func (a *App) renderWeatherForecastFace(t tinadecui.Tokens, snap WeatherSnapshot, condLabel string, condIcon *ui.SVG, condTint s.Color, unit string, showDetails, showFeels bool, w, h float32) {
	m := ComputeWidgetMetrics(4, 2, w, h)
	sc := m.ScaleWideDetail()
	ui.Row().
		IgnoreInput(true).
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(16*sc),
		)).
		Children(func() {
			// Left current summary column.
			ui.Column().
				Style(s.Of(s.Width(196*sc), s.Shrink(0), s.Height(s.Fill), s.Padding(4*sc, 0), s.Justify(s.SpaceBetween))).
				Children(func() {
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8*sc))).Children(func() {
						ui.Text(snap.City).Style(s.Of(s.FontSize(21.5*sc), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
						ui.Text(condLabel).Style(s.Of(s.FontSize(14*sc), s.TextColor(t.TextSecondary), s.SingleLine(true)))
					})
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(12*sc))).Children(func() {
						ui.Icon(condIcon).Style(s.Of(s.Size(52*sc), s.TextColor(condTint)))
						ui.Column().Style(s.Of(s.Gap(2*sc))).Children(func() {
							ui.Text(formatTemp(snap.TempC, unit)).Style(s.Of(s.FontSize(55*sc), s.FontWeight(s.Bold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
							ui.Text(fmt.Sprintf("%s / %s", formatTemp(snap.MaxC, unit), formatTemp(snap.MinC, unit))).Style(s.Of(s.FontSize(13.5*sc), s.TextColor(t.TextMuted), s.SingleLine(true)))
						})
					})
					if showDetails || showFeels {
						ui.Row().Style(s.Of(s.Gap(9*sc), s.Align(s.Center))).Children(func() {
							if showFeels {
								ui.Text("体感 "+formatTemp(snap.FeelsC, unit)).Style(s.Of(s.FontSize(12*sc), s.TextColor(t.TextSecondary), s.SingleLine(true)))
							}
							if showDetails {
								ui.Row().Style(s.Of(s.Gap(3*sc), s.Align(s.Center))).Children(func() {
									ui.Icon(iconDroplets).Style(s.Of(s.Size(12.5*sc), s.TextColor(s.RGB(56, 189, 248))))
									ui.Text(fmt.Sprintf("%d%%", snap.Humidity)).Style(s.Of(s.FontSize(12*sc), s.TextColor(t.TextSecondary)))
								})
								ui.Row().Style(s.Of(s.Gap(3*sc), s.Align(s.Center))).Children(func() {
									ui.Icon(iconWind).Style(s.Of(s.Size(12.5*sc), s.TextColor(t.TextMuted)))
									ui.Text(fmt.Sprintf("%.0f km/h", snap.WindKMH)).Style(s.Of(s.FontSize(12*sc), s.TextColor(t.TextSecondary), s.SingleLine(true)))
								})
							}
						})
					}
				})

			ui.Box().Style(s.Of(s.Width(max(float32(0.75), 1)), s.Height(h*0.76), s.Shrink(0), s.Background(t.BorderDefault.Alpha(0.45))))

			// Right 3-day forecast bars.
			if len(snap.Daily) > 0 {
				minAll, maxAll := snap.Daily[0].MinC, snap.Daily[0].MaxC
				for _, dp := range snap.Daily {
					if dp.MinC < minAll {
						minAll = dp.MinC
					}
					if dp.MaxC > maxAll {
						maxAll = dp.MaxC
					}
				}
				span := maxAll - minAll
				if span < 1 {
					span = 1
				}
				ui.Column().
					Style(s.Of(s.Grow(1), s.Justify(s.Center), s.Gap(17*sc))).
					Children(func() {
						for _, dp := range snap.Daily {
							_, dIcon, dTint := wmoInfo(dp.Code, true)
							trackW := 112 * sc
							startF := float32((dp.MinC - minAll) / span)
							widthF := float32((dp.MaxC - dp.MinC) / span)
							if widthF < 0.16 {
								widthF = 0.16
							}
							if startF+widthF > 1 {
								startF = 1 - widthF
							}
							ui.Row().
								Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(7*sc))).
								Children(func() {
									ui.Text(dp.Label).Style(s.Of(s.Width(37*sc), s.FontSize(15*sc), s.FontWeight(s.Semibold), s.TextColor(t.TextSecondary), s.SingleLine(true)))
									ui.Icon(dIcon).Style(s.Of(s.Size(23.5*sc), s.TextColor(dTint), s.NoShrink(true)))
									ui.Text(formatTemp(dp.MinC, unit)).Style(s.Of(s.Width(32*sc), s.FontSize(14*sc), s.TextColor(t.TextMuted), s.SingleLine(true)))
									ui.Box().
										Style(s.Of(s.Width(trackW), s.Height(7.5*sc), s.Radius(999), s.Background(t.Raised), s.NoShrink(true))).
										Children(func() {
											ui.Box().Style(s.Of(
												s.Position(s.Absolute),
												s.Left(trackW*startF),
												s.Top(0),
												s.Width(trackW*widthF),
												s.Height(7.5*sc),
												s.Radius(999),
												s.Background(s.RGB(251, 146, 60)),
											))
										})
									ui.Text(formatTemp(dp.MaxC, unit)).Style(s.Of(s.Width(32*sc), s.FontSize(14*sc), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.SingleLine(true)))
								})
						}
					})
			}
		})
}
