package grid

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// StatusBarConfig controls which items are displayed inside the grid-aligned
// top status bar.
type StatusBarConfig struct {
	ShowClock     bool `json:"showClock"`
	ShowSeconds   bool `json:"showSeconds"`
	ShowDate      bool `json:"showDate"`
	ShowGridInfo  bool `json:"showGridInfo"`
	ShowMode      bool `json:"showMode"`
	ShowSlotCount bool `json:"showSlotCount"`
}

// DefaultStatusBarConfig returns the starter status bar item selection.
func DefaultStatusBarConfig() StatusBarConfig {
	return StatusBarConfig{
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

// Snapshot is the persisted desktop grid layout document.
type Snapshot struct {
	Config           Config           `json:"config"`
	Slots            []Slot           `json:"slots"`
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
}

// DefaultLayoutPath returns the OS-appropriate config file path for 阑山桌面.
func DefaultLayoutPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LanMountainDesktop", "layout.json"), nil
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
