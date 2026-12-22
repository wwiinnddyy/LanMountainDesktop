package grid

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WeatherConfig holds global weather settings shared uniformly by every weather widget.
type WeatherConfig struct {
	City          string  `json:"city"`
	Lat           float64 `json:"lat"`
	Lon           float64 `json:"lon"`
	Unit          string  `json:"unit,omitempty"` // "C" or "F"
	ShowFeelsLike bool    `json:"showFeelsLike"`
	ShowDetails   bool    `json:"showDetails"`
	ShowHourly    bool    `json:"showHourly"`
}

// DefaultWeatherConfig returns the starter global weather configuration.
func DefaultWeatherConfig() WeatherConfig {
	return WeatherConfig{
		City:          "北京",
		Lat:           39.9042,
		Lon:           116.4074,
		Unit:          "C",
		ShowFeelsLike: true,
		ShowDetails:   true,
		ShowHourly:    true,
	}
}

// StatusBarConfig controls the height, visibility, and displayed items inside
// the grid-aligned top notification / status bar region.
type StatusBarConfig struct {
	Height        float32 `json:"height,omitempty"`      // 0..80 DIP (0 collapses when HeightSet is true)
	HeightSet     bool    `json:"heightSet,omitempty"`   // differentiates intentional 0 DIP from unset legacy JSON
	HideContent   bool    `json:"hideContent,omitempty"` // true keeps reserved area completely blank
	ShowClock     bool    `json:"showClock"`
	ShowSeconds   bool    `json:"showSeconds"`
	ShowDate      bool    `json:"showDate"`
	ShowGridInfo  bool    `json:"showGridInfo"`
	ShowMode      bool    `json:"showMode"`
	ShowSlotCount bool    `json:"showSlotCount"`
}

// DefaultStatusBarConfig returns the starter notification/status bar selection.
func DefaultStatusBarConfig() StatusBarConfig {
	return StatusBarConfig{
		Height:       46,
		HeightSet:    true,
		HideContent:  false,
		ShowClock:    true,
		ShowSeconds:  false,
		ShowDate:     true,
		ShowGridInfo: true,
		ShowMode:     true,
	}
}

// WindowBounds stores the persisted position and size of the Board Mode window.
type WindowBounds struct {
	X      int  `json:"x"`
	Y      int  `json:"y"`
	Width  int  `json:"width"`
	Height int  `json:"height"`
	HasPos bool `json:"hasPos,omitempty"`
}

// ModeLayout is an independent persisted layout document for a single desktop
// system (either desktop.json for Desktop Mode or board.json for Board Mode).
// Slots intentionally omits `omitempty` so an empty layout is persisted as
// `"slots": []` and never mistaken for an unset/missing configuration.
type ModeLayout struct {
	PageCount int    `json:"pageCount,omitempty"`
	Slots     []Slot `json:"slots"`
}

// Snapshot is the persisted desktop app config document (layout.json).
type Snapshot struct {
	Config           Config           `json:"config"`
	Slots            []Slot           `json:"slots"`      // Legacy Desktop Mode slots (migrated to desktop.json)
	BoardSlots       []Slot           `json:"boardSlots"` // Legacy Board Mode slots (migrated to board.json; no omitempty!)
	LogoStyle        string           `json:"logoStyle,omitempty"`
	Vibrancy         string           `json:"vibrancy,omitempty"`
	DarkMode         bool             `json:"darkMode,omitempty"`
	SurfaceMaterial  string           `json:"surfaceMaterial,omitempty"`
	DisableStackTilt bool             `json:"disableStackTilt,omitempty"`
	WindowMode       string           `json:"windowMode,omitempty"`
	BoardLayer       string           `json:"boardLayer,omitempty"`
	BoardBounds      *WindowBounds    `json:"boardBounds,omitempty"`
	DesktopPageCount int              `json:"desktopPageCount,omitempty"`
	BlockWinGestures bool             `json:"blockWinGestures,omitempty"`
	AlwaysOnTop      bool             `json:"alwaysOnTop,omitempty"`
	WallpaperPath    string           `json:"wallpaperPath,omitempty"`
	WallpaperBlur    float32          `json:"wallpaperBlur,omitempty"`
	WallpaperDim     float32          `json:"wallpaperDim,omitempty"`
	DockSize         float32          `json:"dockSize,omitempty"`
	StatusBar        *StatusBarConfig `json:"statusBar,omitempty"`
	Weather          *WeatherConfig   `json:"weather,omitempty"`
	DisabledPlugins    []string         `json:"disabledPlugins,omitempty"`
	ReceivePrereleases bool             `json:"receivePrereleases,omitempty"`
	Language           string           `json:"language,omitempty"` // "auto", "zh-Hans", "zh-Hant", "en", "ja"
	OOBECompleted      bool             `json:"oobeCompleted,omitempty"`
	AutoStart          bool             `json:"autoStart,omitempty"`
	AutoStartMode      string           `json:"autoStartMode,omitempty"` // "board" or "desktop"
	HideTaskbarIcon    bool             `json:"hideTaskbarIcon,omitempty"`
	CloseToMinimize    bool             `json:"closeToMinimize,omitempty"`
}

// DefaultLayoutPath returns the OS-appropriate config file path for 阑山桌面.
func DefaultLayoutPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LanMountainDesktop", "layout.json"), nil
}

// DefaultDesktopLayoutPath returns the independent Desktop Mode layout file path (desktop.json).
func DefaultDesktopLayoutPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LanMountainDesktop", "desktop.json"), nil
}

// DefaultBoardLayoutPath returns the independent Board Mode layout file path (board.json).
func DefaultBoardLayoutPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LanMountainDesktop", "board.json"), nil
}

// LoadModeLayout reads a standalone desktop.json or board.json layout file.
func LoadModeLayout(path string) (ModeLayout, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ModeLayout{}, err
	}
	var doc ModeLayout
	if err := json.Unmarshal(data, &doc); err != nil {
		return ModeLayout{}, err
	}
	if doc.Slots == nil {
		doc.Slots = []Slot{}
	}
	return doc, nil
}

// SaveModeLayout writes a standalone desktop.json or board.json layout file,
// always serializing an empty slice as `"slots": []`.
func SaveModeLayout(path string, doc ModeLayout) error {
	if doc.Slots == nil {
		doc.Slots = []Slot{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadFrom reads and normalizes a layout snapshot from path.
func LoadFrom(path string) (Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return Snapshot{}, err
	}
	snap.Config = snap.Config.Normalized()
	return snap, nil
}

// SaveTo writes snap as formatted JSON to path, creating parent directories if needed.
func SaveTo(path string, snap Snapshot) error {
	snap.Config = snap.Config.Normalized()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
