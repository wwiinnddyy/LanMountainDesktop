package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
)

const (
	defaultCanvasW float32 = 1320
	defaultCanvasH float32 = 794
)

// VibrancyMode selects the OS-level window backdrop material.
type VibrancyMode int

const (
	VibrancyOpaque VibrancyMode = iota
	VibrancyAcrylic
	VibrancyMica
)

// WindowMode selects between floating Windowed Mode (with optional Always-on-Top
// and OS window vibrancy) and fullscreen Desktop Mode (no close button, opaque
// wallpaper layer with blur/dim, while widget cards keep their own materials).
type WindowMode int

const (
	WindowModeWindowed WindowMode = iota
	WindowModeDesktop
)

// String returns the canonical persisted identifier for m.
func (m WindowMode) String() string {
	if m == WindowModeDesktop {
		return "desktop"
	}
	return "windowed"
}

// Label returns the Chinese UI label for m.
func (m WindowMode) Label() string {
	if m == WindowModeDesktop {
		return "桌面模式"
	}
	return "看板模式"
}

// BoardLayer controls Z-ordering for the independent frameless Board Mode window.
type BoardLayer int

const (
	BoardLayerNormal BoardLayer = iota
	BoardLayerBottom
	BoardLayerTop
)

// String returns the canonical persisted identifier for l.
func (l BoardLayer) String() string {
	switch l {
	case BoardLayerBottom:
		return "bottom"
	case BoardLayerTop:
		return "top"
	default:
		return "normal"
	}
}

// Label returns the localized label for l.
func (l BoardLayer) Label() string {
	switch l {
	case BoardLayerBottom:
		return i18n.T("layer.bottom")
	case BoardLayerTop:
		return i18n.T("layer.top")
	default:
		return i18n.T("layer.normal")
	}
}

// ParseBoardLayer converts a persisted string back into a BoardLayer.
func ParseBoardLayer(raw string) BoardLayer {
	switch raw {
	case "bottom":
		return BoardLayerBottom
	case "top":
		return BoardLayerTop
	default:
		return BoardLayerNormal
	}
}

// String returns the canonical identifier for v.
func (v VibrancyMode) String() string {
	switch v {
	case VibrancyAcrylic:
		return "acrylic"
	case VibrancyMica:
		return "mica"
	default:
		return "opaque"
	}
}

// Label returns the Chinese UI label for v.
func (v VibrancyMode) Label() string {
	switch v {
	case VibrancyAcrylic:
		return "亚克力"
	case VibrancyMica:
		return "云母"
	default:
		return "不透明"
	}
}

// DragKind distinguishes moving a slot from resizing it along an edge or corner.
type DragKind int

const (
	DragNone DragKind = iota
	DragMove
	DragResizeCorner
	DragResizeRight
	DragResizeBottom
)

// IsResize reports whether k resizes a slot instead of moving it.
func (k DragKind) IsResize() bool {
	return k == DragResizeCorner || k == DragResizeRight || k == DragResizeBottom
}

// DragState tracks an active mouse, pen, or touch move/resize gesture on a desktop slot.
type DragState struct {
	Kind           DragKind
	SlotID         string
	IsDesktop      bool   // true when dragging inside Desktop Mode (State.Slots); false for Board Mode (State.BoardSlots)
	TouchID        uint64 // non-zero when owned by a touchscreen finger (ui.Touch.ID)
	Orig           grid.Slot
	Preview        grid.Slot
	Arranged       []grid.Slot // live mobile-style neighbor arrangement preview
	MergeTargetID  string      // non-empty when hovering over another slot's center to stack
	OverDeleteZone bool        // true while dragging a slot into the bottom Dock delete zone
	Valid          bool
	Moved          bool
	RawDX          float32 // continuous pointer/finger delta in DIPs for 1:1 follow
	RawDY          float32
	MagnetDX       float32 // gentle magnetic pull cushion toward merge target center
	MagnetDY       float32
	StartWinX      float32
	StartWinY      float32
	CurWinY        float32 // latest window Y for exact Dock delete-zone hit testing
}

// Active reports whether a drag or resize interaction is currently in progress.
func (d DragState) Active() bool {
	return d.Kind != DragNone && d.SlotID != ""
}

// SettingsSection identifies the active page inside the standalone TinadecUI settings window.
const (
	SettingsSectionGrid       = "grid"
	SettingsSectionWindow     = "window"
	SettingsSectionBars       = "bars"
	SettingsSectionWeather    = "weather"
	SettingsSectionAppearance = "appearance"
	SettingsSectionPlugins    = "plugins"
	SettingsSectionUpdates    = "updates"
	SettingsSectionSlot       = "slot"
)

// FlyingCardState animates a detached card flying smoothly from the expanded
// stack overlay straight into its newly assigned desktop grid slot.
type FlyingCardState struct {
	ID        string
	IsDesktop bool
	Label     string
	Kind      string
	ColSpan   int
	RowSpan   int
	Item      grid.StackItem
	From      grid.Rect
	To        grid.Rect
	Radius    float32
	Landed    bool
}

// State holds the desktop grid foundation state, stacks, and appearance preferences.
// BoardSlots (Board Mode) and Slots (Desktop Mode) are strictly independent arrays
// with globally unique IDs ("board-slot-N" vs "slot-N") so moving, resizing, adding,
// or deleting widgets in one mode never mutates the other.
type State struct {
	Grid                grid.Config
	Slots               []grid.Slot // Desktop Mode multi-page widget layout
	BoardSlots          []grid.Slot // Board Mode independent single-board widget layout
	SelectedSlotID      string
	StackOverlaySlotID    string    // non-empty when the frosted Stack Expansion Carousel is open
	StackOverlayIsDesktop bool      // true when opened from Desktop Mode (Slots); false for Board Mode (BoardSlots)
	StackOverlayOrigin    grid.Rect // desktop slot rect in window DIPs for hero-origin expansion
	StackOverlayClosing   bool      // true while cards animate back into the desktop slot
	CarouselDragDX      float32   // live horizontal swipe delta in the Stack Expansion Carousel
	CarouselDragVel     float32   // live horizontal drag velocity (DIP/s) for dynamic card tilt
	CarouselImpulse     float32   // last flick impulse [-1, 1]
	CarouselDragging    bool
	CarouselDragAxis    int // 0 undecided, 1 horizontal swipe, 2 vertical tear-to-unstack
	CarouselTearItemID  string
	CarouselTearDX      float32
	CarouselTearDY      float32
	CarouselTearReady   bool
	CarouselTouchID     uint64
	CarouselStartX      float32
	CarouselStartY      float32
	CarouselMoved       bool
	FlyingCards         []FlyingCardState
	InteractiveCount    map[string]int // per-card interactive state inside expanded floating cards
	StackSwipeSlotID    string         // desktop slot currently undergoing vertical browse swipe
	StackSwipeDY        float32        // live vertical drag offset for rubber-band follow & 2.5D tilt
	StackSwipeVel       float32        // live vertical swipe velocity (DIP/s)
	StackSlideDir       int            // +1 forward, -1 backward for directional card transitions
	MoveDragVelX        float32        // horizontal drag velocity (DIP/s) for physical move tilt
	nextSlotSeq        int
	nextItemSeq        int
	CanvasW            float32
	CanvasH            float32
	EditMode           bool
	SettingsSection    string
	WidgetDrawerOpen    bool
	WidgetDrawerClosing bool
	WidgetDrawerCat     string
	Drag               DragState
	DropPreview        DropPreviewState
	WidgetPull         WidgetPullState
	DarkMode           bool
	LogoStyle          resources.LogoStyle
	StackTiltEnabled   bool // organic desk-card micro-tilt & 2.5D fan expansion
	Vibrancy           VibrancyMode
	WindowMode          WindowMode
	BoardLayer          BoardLayer
	BoardBounds         *grid.WindowBounds
	BoardAdjustMode     bool
	DesktopPageCount       int
	DesktopPage            int
	DesktopPageDragDX      float32
	DesktopPagePeekDX      float32 // subtle spring peek when leaning a dragged widget near left/right edge
	DesktopPageDragging    bool
	DesktopEdgeTurnDir     int  // -1 left edge, +1 right edge, 0 none while dragging widget
	DesktopEdgeCreate      bool // true when peeking past the right edge of the last page
	DesktopTempCreatedPage int  // >= 0 when current drag auto-created this blank page (auto-cleaned if unused)
	BlockWinGestures       bool // disables Windows fullscreen touch edge gestures on desktopWin
	AlwaysOnTop            bool
	WallpaperPath      string
	WallpaperBlur      float32
	WallpaperDim       float32
	DockSize           float32
	StatusBar          grid.StatusBarConfig
	Weather            grid.WeatherConfig
	DisabledPlugins    []string
	ReceivePrereleases bool
	Language           string // "auto", "zh-Hans", "zh-Hant", "en", "ja"
	OOBECompleted      bool
	AutoStart          bool
	AutoStartMode      string // "board" (default) or "desktop"
	HideTaskbarIcon    bool
	CloseToMinimize    bool
	SurfaceMaterial    tinadecui.SurfaceMaterial
	BodyFontSize       float32
	ToastMessage       string
	layoutPath         string
	desktopLayoutPath  string
	boardLayoutPath    string
}

// cloneSlotsWithPrefix deep-copies a slice of slots (including items and config maps)
// and gives each slot and item a globally unique ID prefixed with prefix.
func cloneSlotsWithPrefix(src []grid.Slot, prefix string) []grid.Slot {
	if len(src) == 0 {
		return nil
	}
	out := make([]grid.Slot, len(src))
	for i, sl := range src {
		c := sl
		if prefix != "" && !hasPrefix(c.ID, prefix) {
			c.ID = prefix + c.ID
		}
		if prefix == "board-" {
			c.Page = 0
		}
		if len(sl.Items) > 0 {
			c.Items = make([]grid.StackItem, len(sl.Items))
			for j, it := range sl.Items {
				ic := it
				if prefix != "" && ic.ID != "" && !hasPrefix(ic.ID, prefix) {
					ic.ID = prefix + ic.ID
				}
				if len(it.Config) > 0 {
					ic.Config = make(map[string]string, len(it.Config))
					for k, v := range it.Config {
						ic.Config[k] = v
					}
				}
				c.Items[j] = ic
			}
		}
		out[i] = c
	}
	return out
}

func hasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}

func cleanLegacyEmptyLayers(slots []grid.Slot) {
	for i := range slots {
		if slots[i].EmptyItemIndex() >= 0 && slots[i].RealStackCount() == 1 {
			kept := make([]grid.StackItem, 0, len(slots[i].Items))
			for _, it := range slots[i].Items {
				if !it.IsEmpty() {
					kept = append(kept, it)
				}
			}
			slots[i].Items = kept
			slots[i].ActiveIndex = 0
		}
	}
}

func reflowByPage(lay grid.Layout, slots []grid.Slot, pageCount int) []grid.Slot {
	if pageCount < 1 {
		pageCount = 1
	}
	out := make([]grid.Slot, 0, len(slots))
	for p := 0; p < pageCount; p++ {
		var pageSlice []grid.Slot
		for _, sl := range slots {
			if sl.Page == p {
				pageSlice = append(pageSlice, sl)
			}
		}
		if len(pageSlice) > 0 {
			out = append(out, lay.Reflow(pageSlice)...)
		}
	}
	return out
}

// NewState returns the initial desktop grid state with independent starter layouts
// for Desktop Mode (Slots) and Board Mode (BoardSlots).
func NewState() *State {
	slots := grid.DefaultSlots()
	boardSlots := cloneSlotsWithPrefix(slots, "board-")
	st := &State{
		Grid:                   grid.DefaultConfig(),
		Slots:                  slots,
		BoardSlots:             boardSlots,
		nextSlotSeq:            len(slots) + 1,
		nextItemSeq:            10,
		CanvasW:                defaultCanvasW,
		CanvasH:                defaultCanvasH,
		DesktopPageCount:       1,
		DesktopPage:            0,
		DesktopTempCreatedPage: -1,
		EditMode:               false,
		SettingsSection:        SettingsSectionGrid,
		WidgetDrawerCat:        WidgetCatAll,
		DarkMode:               false,
		LogoStyle:              resources.LogoLayered,
		StackTiltEnabled:       true,
		Vibrancy:               VibrancyOpaque,
		WindowMode:             WindowModeWindowed,
		AlwaysOnTop:            false,
		WallpaperBlur:          0,
		WallpaperDim:           0.12,
		DockSize:               defaultDockHeight,
		StatusBar:              grid.DefaultStatusBarConfig(),
		Weather:                grid.DefaultWeatherConfig(),
		Language:               "auto",
		AutoStartMode:          "board",
		SurfaceMaterial:        tinadecui.SurfaceMaterialNone,
		BodyFontSize:           tinadecui.FontBody,
		InteractiveCount:       map[string]int{},
	}
	st.nextSlotSeq = st.computeNextSeq()
	st.nextItemSeq = st.computeNextItemSeq()
	return st
}

// CurrentLayout computes the active 1:1 square grid layout for the live canvas size.
func (s *State) CurrentLayout() grid.Layout {
	cw, ch := s.CanvasW, s.CanvasH
	if cw <= 0 {
		cw = defaultCanvasW
	}
	if ch <= 0 {
		ch = defaultCanvasH
	}
	return s.Grid.ComputeLayout(cw, ch)
}

// SetCanvasSize records the latest measured desktop canvas size.
func (s *State) SetCanvasSize(cw, ch float32) {
	if cw > 0 && ch > 0 {
		s.CanvasW = cw
		s.CanvasH = ch
	}
}

func (s *State) modeLayoutPaths() (desktopPath, boardPath string) {
	if s.desktopLayoutPath != "" || s.boardLayoutPath != "" {
		return s.desktopLayoutPath, s.boardLayoutPath
	}
	if s.layoutPath == "" {
		return "", ""
	}
	dir := filepath.Dir(s.layoutPath)
	return filepath.Join(dir, "desktop.json"), filepath.Join(dir, "board.json")
}

// EnableDefaultPersistence loads shared app preferences from layout.json and
// loads Desktop Mode (desktop.json) and Board Mode (board.json) as strictly
// independent layout files with zero cross-mode copying.
func (s *State) EnableDefaultPersistence() error {
	path, err := grid.DefaultLayoutPath()
	if err != nil {
		return err
	}
	return s.EnablePersistenceAt(filepath.Dir(path))
}

// EnablePersistenceAt initializes and loads layout.json, desktop.json, and
// board.json rooted at dir.
func (s *State) EnablePersistenceAt(dir string) error {
	s.layoutPath = filepath.Join(dir, "layout.json")
	s.desktopLayoutPath = filepath.Join(dir, "desktop.json")
	s.boardLayoutPath = filepath.Join(dir, "board.json")

	snap, snapErr := grid.LoadFrom(s.layoutPath)
	if snapErr == nil {
		s.Grid = snap.Config.Normalized()
		s.LogoStyle = resources.ParseLogoStyle(snap.LogoStyle)
		switch snap.Vibrancy {
		case "acrylic":
			s.Vibrancy = VibrancyAcrylic
		case "mica":
			s.Vibrancy = VibrancyMica
		default:
			s.Vibrancy = VibrancyOpaque
		}
		s.DarkMode = snap.DarkMode
		if snap.SurfaceMaterial != "" {
			s.SurfaceMaterial = tinadecui.ParseSurfaceMaterial(snap.SurfaceMaterial)
		}
		s.StackTiltEnabled = !snap.DisableStackTilt
		if snap.WindowMode == "desktop" {
			s.WindowMode = WindowModeDesktop
		} else {
			s.WindowMode = WindowModeWindowed
		}
		s.AlwaysOnTop = snap.AlwaysOnTop
		s.BlockWinGestures = snap.BlockWinGestures
		if snap.BoardBounds != nil && snap.BoardBounds.Width > 0 && snap.BoardBounds.Height > 0 {
			b := *snap.BoardBounds
			if b.Width < minBoardWidth {
				b.Width = minBoardWidth
			}
			if b.Height < minBoardHeight {
				b.Height = minBoardHeight
			}
			s.BoardBounds = &b
		}
		if snap.BoardLayer != "" {
			s.BoardLayer = ParseBoardLayer(snap.BoardLayer)
			s.AlwaysOnTop = s.BoardLayer == BoardLayerTop
		} else if s.AlwaysOnTop {
			s.BoardLayer = BoardLayerTop
		} else {
			s.BoardLayer = BoardLayerNormal
		}
		s.WallpaperPath = snap.WallpaperPath
		s.WallpaperBlur = clampf32(snap.WallpaperBlur, 0, 40)
		s.WallpaperDim = clampf32(snap.WallpaperDim, 0, 0.75)
		if snap.DockSize > 0 {
			s.DockSize = clampf32(snap.DockSize, minDockHeight, maxDockHeight)
		} else {
			s.DockSize = defaultDockHeight
		}
		if snap.StatusBar != nil {
			s.StatusBar = *snap.StatusBar
		} else {
			s.StatusBar = grid.DefaultStatusBarConfig()
		}
		if snap.Weather != nil && snap.Weather.City != "" {
			w := *snap.Weather
			if w.Unit != "F" {
				w.Unit = "C"
			}
			s.Weather = w
		} else {
			s.Weather = grid.DefaultWeatherConfig()
		}
		if len(snap.DisabledPlugins) > 0 {
			s.DisabledPlugins = append([]string(nil), snap.DisabledPlugins...)
		} else {
			s.DisabledPlugins = nil
		}
		s.ReceivePrereleases = snap.ReceivePrereleases
		s.Language = i18n.NormalizePreference(snap.Language)
		s.AutoStart = snap.AutoStart
		if snap.AutoStartMode == "desktop" {
			s.AutoStartMode = "desktop"
		} else {
			s.AutoStartMode = "board"
		}
		s.HideTaskbarIcon = snap.HideTaskbarIcon
		s.CloseToMinimize = snap.CloseToMinimize
		// Existing layout.json files belong to returning users — never nag them with OOBE on upgrade.
		s.OOBECompleted = true
	} else if os.IsNotExist(snapErr) {
		s.OOBECompleted = false
	}

	lay := s.CurrentLayout()

	// 1. Desktop Mode loads strictly from desktop.json (one-time migration from legacy layout.json).
	if dDoc, err := grid.LoadModeLayout(s.desktopLayoutPath); err == nil {
		s.applyLoadedDesktopLayout(lay, dDoc.Slots, dDoc.PageCount)
	} else if snapErr == nil && os.IsNotExist(err) {
		s.applyLoadedDesktopLayout(lay, snap.Slots, snap.DesktopPageCount)
		s.SaveDesktopLayout()
	} else if os.IsNotExist(snapErr) && os.IsNotExist(err) {
		// Fresh first launch: populate Desktop Mode with the responsive "日常全能" template
		// using the real usable grid height (excluding status bar + Dock reserve).
		deskH := max(float32(300), defaultCanvasH-s.StatusBarHeight()-s.DockReserveHeight())
		deskLay := s.Grid.ComputeLayout(defaultCanvasW, deskH)
		if tpl, ok := grid.LookupTemplate(grid.TemplateBalanced); ok {
			slots, pc := grid.BuildTemplateSlots(tpl, deskLay, "", true)
			s.Slots = slots
			s.DesktopPageCount = pc
			s.DesktopPage = 0
		}
		s.SaveDesktopLayout()
	}

	// 2. Board Mode loads strictly from board.json — NEVER copies Desktop Mode Page 0!
	if bDoc, err := grid.LoadModeLayout(s.boardLayoutPath); err == nil {
		s.applyLoadedBoardLayout(lay, bDoc.Slots)
	} else if snapErr == nil && os.IsNotExist(err) {
		// One-time migration only when legacy layout.json explicitly persisted boardSlots.
		// Otherwise Board Mode starts cleanly empty ([]grid.Slot{}).
		if snap.BoardSlots != nil {
			s.applyLoadedBoardLayout(lay, snap.BoardSlots)
		} else {
			s.BoardSlots = []grid.Slot{}
		}
		s.SaveBoardLayout()
	} else if os.IsNotExist(snapErr) && os.IsNotExist(err) {
		// Fresh first launch: populate Board Mode with the responsive "极简专注" template
		// using the real usable board grid height (excluding status bar + Dock reserve).
		bw := float32(defaultBoardWidth)
		bh := max(float32(220), float32(defaultBoardHeight)-s.StatusBarHeight()-s.DockReserveHeight())
		if s.BoardBounds != nil && s.BoardBounds.Width > 0 && s.BoardBounds.Height > 0 {
			bw = float32(max(minBoardWidth, s.BoardBounds.Width))
			bh = max(float32(220), float32(max(minBoardHeight, s.BoardBounds.Height))-s.StatusBarHeight()-s.DockReserveHeight())
		}
		boardLay := s.Grid.ComputeLayout(bw, bh)
		if tpl, ok := grid.LookupTemplate(grid.TemplateMinimal); ok {
			slots, _ := grid.BuildTemplateSlots(tpl, boardLay, "board-", false)
			s.BoardSlots = slots
		}
		s.SaveBoardLayout()
	}

	s.nextSlotSeq = s.computeNextSeq()
	s.nextItemSeq = s.computeNextItemSeq()
	if snapErr != nil {
		return snapErr
	}
	return nil
}

func (s *State) applyLoadedDesktopLayout(lay grid.Layout, raw []grid.Slot, pageCount int) {
	maxPage := 0
	cp := make([]grid.Slot, len(raw))
	copy(cp, raw)
	for i := range cp {
		if cp[i].Page < 0 {
			cp[i].Page = 0
		}
		if cp[i].Page > maxPage {
			maxPage = cp[i].Page
		}
	}
	if pageCount > maxPage+1 {
		s.DesktopPageCount = pageCount
	} else {
		s.DesktopPageCount = maxPage + 1
	}
	s.Slots = reflowByPage(lay, cp, s.DesktopPageCount)
	if s.Slots == nil {
		s.Slots = []grid.Slot{}
	}
	if s.DesktopPage >= s.DesktopPageCount {
		s.DesktopPage = s.DesktopPageCount - 1
	}
	cleanLegacyEmptyLayers(s.Slots)
}

func (s *State) applyLoadedBoardLayout(_ grid.Layout, raw []grid.Slot) {
	boardRaw := make([]grid.Slot, len(raw))
	copy(boardRaw, raw)
	for i := range boardRaw {
		boardRaw[i].Page = 0
		if boardRaw[i].Col < 0 {
			boardRaw[i].Col = 0
		}
		if boardRaw[i].Row < 0 {
			boardRaw[i].Row = 0
		}
		if boardRaw[i].ColSpan < 1 {
			boardRaw[i].ColSpan = 1
		}
		if boardRaw[i].RowSpan < 1 {
			boardRaw[i].RowSpan = 1
		}
		if !hasPrefix(boardRaw[i].ID, "board-") {
			boardRaw[i].ID = "board-" + boardRaw[i].ID
		}
		for j := range boardRaw[i].Items {
			if boardRaw[i].Items[j].ID != "" && !hasPrefix(boardRaw[i].Items[j].ID, "board-") {
				boardRaw[i].Items[j].ID = "board-" + boardRaw[i].Items[j].ID
			}
		}
	}
	// Preserve exact persisted spans and coordinates on load; responsive display
	// uses non-destructive Layout.ProjectSlots at render time so exiting and
	// re-entering Board Mode NEVER permanently shrinks widgets to 1x1.
	s.BoardSlots = boardRaw
	if s.BoardSlots == nil {
		s.BoardSlots = []grid.Slot{}
	}
	cleanLegacyEmptyLayers(s.BoardSlots)
}

// SaveDesktopLayout persists only Desktop Mode's independent desktop.json file.
func (s *State) SaveDesktopLayout() {
	dPath, _ := s.modeLayoutPaths()
	if dPath == "" {
		return
	}
	slots := s.Slots
	if slots == nil {
		slots = []grid.Slot{}
	}
	_ = grid.SaveModeLayout(dPath, grid.ModeLayout{
		PageCount: max(1, s.DesktopPageCount),
		Slots:     slots,
	})
}

// SaveBoardLayout persists only Board Mode's independent board.json file.
func (s *State) SaveBoardLayout() {
	_, bPath := s.modeLayoutPaths()
	if bPath == "" {
		return
	}
	slots := s.BoardSlots
	if slots == nil {
		slots = []grid.Slot{}
	}
	_ = grid.SaveModeLayout(bPath, grid.ModeLayout{
		PageCount: 1,
		Slots:     slots,
	})
}

// SaveLayout writes shared app preferences to layout.json and persists Desktop Mode
// (desktop.json) and Board Mode (board.json) independently.
func (s *State) SaveLayout() {
	if s.layoutPath == "" {
		return
	}
	sb := s.StatusBar
	wc := s.Weather
	deskOut := s.Slots
	if deskOut == nil {
		deskOut = []grid.Slot{}
	}
	boardOut := s.BoardSlots
	if boardOut == nil {
		boardOut = []grid.Slot{}
	}
	s.SaveDesktopLayout()
	s.SaveBoardLayout()
	_ = grid.SaveTo(s.layoutPath, grid.Snapshot{
		Config:             s.Grid,
		Slots:              deskOut,
		BoardSlots:         boardOut,
		LogoStyle:          string(s.LogoStyle),
		Vibrancy:           s.Vibrancy.String(),
		DarkMode:           s.DarkMode,
		SurfaceMaterial:    s.SurfaceMaterial.String(),
		DisableStackTilt:   !s.StackTiltEnabled,
		WindowMode:         s.WindowMode.String(),
		BoardLayer:         s.BoardLayer.String(),
		BoardBounds:        s.BoardBounds,
		DesktopPageCount:   max(1, s.DesktopPageCount),
		BlockWinGestures:   s.BlockWinGestures,
		AlwaysOnTop:        s.AlwaysOnTop,
		WallpaperPath:      s.WallpaperPath,
		WallpaperBlur:      s.WallpaperBlur,
		WallpaperDim:       s.WallpaperDim,
		DockSize:           s.DockHeight(),
		StatusBar:          &sb,
		Weather:            &wc,
		DisabledPlugins:    s.DisabledPlugins,
		ReceivePrereleases: s.ReceivePrereleases,
		Language:           s.Language,
		OOBECompleted:      s.OOBECompleted,
		AutoStart:          s.AutoStart,
		AutoStartMode:      s.AutoStartMode,
		HideTaskbarIcon:    s.HideTaskbarIcon,
		CloseToMinimize:    s.CloseToMinimize,
	})
}

func (s *State) computeNextSeq() int {
	maxSeq := max(len(s.Slots), len(s.BoardSlots))
	scan := func(list []grid.Slot) {
		for _, sl := range list {
			id := sl.ID
			if hasPrefix(id, "board-") {
				id = id[len("board-"):]
			}
			var n int
			if _, err := fmt.Sscanf(id, "slot-%d", &n); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	scan(s.Slots)
	scan(s.BoardSlots)
	return maxSeq + 1
}

func (s *State) computeNextItemSeq() int {
	maxSeq := 10
	scan := func(list []grid.Slot) {
		for _, sl := range list {
			for _, item := range sl.EffectiveItems() {
				id := item.ID
				if hasPrefix(id, "board-") {
					id = id[len("board-"):]
				}
				var slotNum, itemNum int
				if _, err := fmt.Sscanf(id, "slot-%d-item-%d", &slotNum, &itemNum); err == nil && itemNum > maxSeq {
					maxSeq = itemNum
				}
			}
		}
	}
	scan(s.Slots)
	scan(s.BoardSlots)
	return maxSeq + 1
}

func (s *State) slotsPtr(isDesktop bool) *[]grid.Slot {
	if isDesktop {
		return &s.Slots
	}
	return &s.BoardSlots
}

// SlotsFor returns the independent slot slice for Desktop Mode (isDesktop=true)
// or Board Mode (isDesktop=false).
func (s *State) SlotsFor(isDesktop bool) []grid.Slot {
	if isDesktop {
		return s.Slots
	}
	return s.BoardSlots
}

// slotPtrAndSlice locates slot id across both Desktop Mode and Board Mode arrays.
func (s *State) slotPtrAndSlice(id string) (*[]grid.Slot, int, bool) {
	if id == "" {
		return nil, -1, false
	}
	for i := range s.Slots {
		if s.Slots[i].ID == id {
			return &s.Slots, i, true
		}
	}
	for i := range s.BoardSlots {
		if s.BoardSlots[i].ID == id {
			return &s.BoardSlots, i, false
		}
	}
	return nil, -1, false
}

func (s *State) nextSlotIDFor(isDesktop bool) string {
	seq := s.nextSlotSeq
	s.nextSlotSeq++
	if isDesktop {
		return fmt.Sprintf("slot-%d", seq)
	}
	return fmt.Sprintf("board-slot-%d", seq)
}

// SlotRadius returns the TinadecUI corner radius DIP matching the active RadiusPreset.
func (s *State) SlotRadius() float32 {
	switch s.Grid.Radius {
	case grid.RadiusTight:
		return tinadecui.RadiusControlMD
	case grid.RadiusRelaxed:
		return tinadecui.RadiusIsland + 4
	default:
		return tinadecui.RadiusCard
	}
}

// SelectedSlot returns a pointer to the currently selected slot across either mode, or nil if none.
func (s *State) SelectedSlot() *grid.Slot {
	list, idx, _ := s.slotPtrAndSlice(s.SelectedSlotID)
	if list == nil || idx < 0 {
		return nil
	}
	return &(*list)[idx]
}

// SelectSlot sets the active slot selection (empty clears selection).
func (s *State) SelectSlot(id string) {
	s.SelectedSlotID = id
}

// ToggleEditMode switches between clean desktop browse mode and layout editing mode.
func (s *State) ToggleEditMode() {
	s.EditMode = !s.EditMode
	if !s.EditMode {
		s.Drag = DragState{}
		s.SelectedSlotID = ""
		s.BoardAdjustMode = false
		if !s.WidgetDrawerClosing {
			s.WidgetDrawerOpen = false
			s.CancelWidgetPull()
		}
		s.ToastMessage = "已进入浏览模式"
	} else {
		s.ToastMessage = "已进入布局编辑模式"
	}
}

// ToggleStackTilt toggles organic physical desk-card tilt & 2.5D fanned expansion.
func (s *State) ToggleStackTilt() {
	s.StackTiltEnabled = !s.StackTiltEnabled
	if s.StackTiltEnabled {
		s.ToastMessage = "已开启拟真叠放质感"
	} else {
		s.ToastMessage = "已切换为平直叠放样式"
	}
	s.SaveLayout()
}

// ToggleShowGrid toggles the desktop grid helper lines overlay.
func (s *State) ToggleShowGrid() {
	s.Grid.ShowGrid = !s.Grid.ShowGrid
	s.SaveLayout()
}

// ToggleShowCoords toggles cell coordinate labels in edit/grid view.
func (s *State) ToggleShowCoords() {
	s.Grid.ShowCoords = !s.Grid.ShowCoords
	s.SaveLayout()
}

// UpdateGrid applies fn to the grid config, normalizes bounds, reflows both modes independently, and persists.
func (s *State) UpdateGrid(fn func(*grid.Config)) {
	fn(&s.Grid)
	s.Grid = s.Grid.Normalized()
	lay := s.CurrentLayout()
	s.Slots = reflowByPage(lay, s.Slots, s.DesktopPageCount)
	s.BoardSlots = lay.Reflow(s.BoardSlots)
	if s.SelectedSlot() == nil {
		s.SelectedSlotID = ""
	}
	s.SaveLayout()
}

// ApplyPreset applies a named built-in grid preset while preserving existing slots via reflow in both modes.
func (s *State) ApplyPreset(p grid.Preset) {
	s.Grid = p.Config.Normalized()
	lay := s.CurrentLayout()
	s.Slots = reflowByPage(lay, s.Slots, s.DesktopPageCount)
	s.BoardSlots = lay.Reflow(s.BoardSlots)
	if s.SelectedSlot() == nil {
		s.SelectedSlotID = ""
	}
	s.ToastMessage = "已应用网格预设：" + p.Label
	s.SaveLayout()
}

// ResetGrid restores default grid parameters and applies the default starter
// templates independently to Desktop Mode (日常全能) and Board Mode (极简专注).
func (s *State) ResetGrid() {
	s.Grid = grid.DefaultConfig()
	deskH := max(float32(300), max(defaultCanvasH, s.CanvasH)-s.StatusBarHeight()-s.DockReserveHeight())
	deskLay := s.Grid.ComputeLayout(max(defaultCanvasW, s.CanvasW), deskH)
	if tpl, ok := grid.LookupTemplate(grid.TemplateBalanced); ok {
		slots, pc := grid.BuildTemplateSlots(tpl, deskLay, "", true)
		s.Slots = slots
		s.DesktopPageCount = pc
	} else {
		s.Slots = deskLay.Reflow(grid.DefaultSlots())
		s.DesktopPageCount = 1
	}
	s.DesktopPage = 0

	bw := float32(defaultBoardWidth)
	bh := max(float32(220), float32(defaultBoardHeight)-s.StatusBarHeight()-s.DockReserveHeight())
	if s.BoardBounds != nil && s.BoardBounds.Width > 0 && s.BoardBounds.Height > 0 {
		bw = float32(max(minBoardWidth, s.BoardBounds.Width))
		bh = max(float32(220), float32(max(minBoardHeight, s.BoardBounds.Height))-s.StatusBarHeight()-s.DockReserveHeight())
	}
	boardLay := s.Grid.ComputeLayout(bw, bh)
	if tpl, ok := grid.LookupTemplate(grid.TemplateMinimal); ok {
		slots, _ := grid.BuildTemplateSlots(tpl, boardLay, "board-", false)
		s.BoardSlots = slots
	} else {
		s.BoardSlots = []grid.Slot{}
	}

	s.nextSlotSeq = s.computeNextSeq()
	s.nextItemSeq = s.computeNextItemSeq()
	s.SelectedSlotID = ""
	s.Drag = DragState{}
	s.ToastMessage = "已恢复默认网格与开箱模板"
	s.SaveLayout()
}

// ApplyLayoutTemplate resolves template id dynamically onto the target mode's
// live 1:1 grid dimensions and replaces ONLY that mode's layout cleanly.
func (s *State) ApplyLayoutTemplate(id grid.TemplateID, isDesktop bool, canvasW, canvasH float32) bool {
	tpl, ok := grid.LookupTemplate(id)
	if !ok {
		return false
	}
	if canvasW <= 0 {
		if isDesktop {
			canvasW = defaultCanvasW
		} else {
			canvasW = float32(defaultBoardWidth)
		}
	}
	if canvasH <= 0 {
		if isDesktop {
			canvasH = defaultCanvasH
		} else {
			canvasH = float32(defaultBoardHeight) - defaultDockHeight
		}
	}
	lay := s.Grid.ComputeLayout(canvasW, canvasH)
	if isDesktop {
		slots, pc := grid.BuildTemplateSlots(tpl, lay, "", true)
		s.Slots = slots
		s.DesktopPageCount = pc
		s.DesktopPage = 0
		s.SaveDesktopLayout()
	} else {
		slots, _ := grid.BuildTemplateSlots(tpl, lay, "board-", false)
		s.BoardSlots = slots
		s.SaveBoardLayout()
	}
	s.nextSlotSeq = s.computeNextSeq()
	s.nextItemSeq = s.computeNextItemSeq()
	s.SelectedSlotID = ""
	s.Drag = DragState{}
	targetLbl := i18n.T("tpl.target.board")
	if isDesktop {
		targetLbl = i18n.T("tpl.target.desktop")
	}
	s.ToastMessage = fmt.Sprintf(i18n.T("tpl.applied"), i18n.T(tpl.NameKey), targetLbl)
	return true
}

// ClearSlots removes every placeholder slot from the Desktop Mode canvas.
func (s *State) ClearSlots() {
	s.ClearSlotsIn(true)
}

// ClearSlotsIn removes every slot from the specified mode only.
func (s *State) ClearSlotsIn(isDesktop bool) {
	*s.slotsPtr(isDesktop) = nil
	if s.SelectedSlot() == nil {
		s.SelectedSlotID = ""
	}
	s.Drag = DragState{}
	if isDesktop {
		s.ToastMessage = "已清空桌面组件"
	} else {
		s.ToastMessage = "已清空看板组件"
	}
	s.SaveLayout()
}

// AddSlot places a new placeholder slot of size (colSpan × rowSpan) at the first available spot.
func (s *State) AddSlot(colSpan, rowSpan int) (grid.Slot, bool) {
	lay := s.CurrentLayout()
	if colSpan < 1 {
		colSpan = 2
	}
	if rowSpan < 1 {
		rowSpan = 2
	}
	col, row, ok := lay.FindFirstFit(colSpan, rowSpan, s.Slots)
	if !ok {
		col, row, ok = lay.FindFirstFit(1, 1, s.Slots)
		if !ok {
			s.ToastMessage = "网格已满，请先增大网格密度或删除插槽"
			return grid.Slot{}, false
		}
		colSpan, rowSpan = 1, 1
	}
	return s.insertSlot(col, row, colSpan, rowSpan), true
}

// AddSlotAt places a 2×2 (or smaller if tight) placeholder slot starting at (col, row).
func (s *State) AddSlotAt(col, row int) (grid.Slot, bool) {
	lay := s.CurrentLayout()
	for _, span := range [][2]int{{2, 2}, {2, 1}, {1, 2}, {1, 1}} {
		cand := grid.Slot{Col: col, Row: row, ColSpan: span[0], RowSpan: span[1]}
		if lay.CanPlace(cand, s.Slots, "") {
			return s.insertSlot(col, row, span[0], span[1]), true
		}
	}
	s.ToastMessage = "该位置无法放置插槽"
	return grid.Slot{}, false
}

func (s *State) insertSlot(col, row, colSpan, rowSpan int) grid.Slot {
	seq := s.nextSlotSeq
	s.nextSlotSeq++
	sl := grid.Slot{
		ID:      fmt.Sprintf("slot-%d", seq),
		Label:   fmt.Sprintf("插槽 %02d", seq),
		Col:     col,
		Row:     row,
		ColSpan: colSpan,
		RowSpan: rowSpan,
	}
	s.Slots = append(s.Slots, sl)
	s.SelectedSlotID = sl.ID
	s.ToastMessage = "已添加 " + sl.Label
	s.SaveLayout()
	return sl
}

// UpdateSelectedSlot applies fn to a copy of the selected slot and commits if collision-free.
func (s *State) UpdateSelectedSlot(fn func(*grid.Slot)) bool {
	list, idx, isDesktop := s.slotPtrAndSlice(s.SelectedSlotID)
	if list == nil || idx < 0 {
		return false
	}
	cur := &(*list)[idx]
	lay := s.CurrentLayout()
	cand := *cur
	fn(&cand)
	cand = lay.ClampSlot(cand)
	if (cand.ColSpan != cur.ColSpan || cand.RowSpan != cur.RowSpan) && cur.IsResizeLocked() {
		s.ToastMessage = "叠放状态下无法调整尺寸，请先拆出为单个组件"
		return false
	}
	if (cand.ColSpan != cur.ColSpan || cand.RowSpan != cur.RowSpan) && cur.IsProportional() {
		if !grid.HasSameAspect(cur.ColSpan, cur.RowSpan, cand.ColSpan, cand.RowSpan) {
			s.ToastMessage = "该组件已锁定等比例缩放，请通过预设尺寸或等比例倍率调整"
			return false
		}
	}
	if !lay.CanPlace(cand, s.PageSlotsIn(isDesktop, cand.Page), cur.ID) {
		s.ToastMessage = "目标位置与其他插槽重叠"
		return false
	}
	*cur = cand
	s.SaveLayout()
	return true
}

// SetSelectedSlotSize switches the selected slot to an explicit preset size
// (e.g. 2×1, 2×2, 4×2) while respecting stack resize-lock and collision checks.
func (s *State) SetSelectedSlotSize(colSpan, rowSpan int) bool {
	list, idx, isDesktop := s.slotPtrAndSlice(s.SelectedSlotID)
	if list == nil || idx < 0 {
		return false
	}
	cur := &(*list)[idx]
	if cur.IsResizeLocked() {
		s.ToastMessage = "叠放状态下无法调整尺寸，请先拆出为单个组件"
		return false
	}
	if colSpan < 1 {
		colSpan = 1
	}
	if rowSpan < 1 {
		rowSpan = 1
	}
	lay := s.CurrentLayout()
	cand := *cur
	cand.ColSpan = colSpan
	cand.RowSpan = rowSpan
	cand = lay.ClampSlot(cand)
	if cand.ColSpan != colSpan || cand.RowSpan != rowSpan {
		s.ToastMessage = fmt.Sprintf("当前网格放不下 %d×%d，请调大网格密度", colSpan, rowSpan)
		return false
	}
	if !lay.CanPlace(cand, s.PageSlotsIn(isDesktop, cand.Page), cur.ID) {
		s.ToastMessage = fmt.Sprintf("目标 %d×%d 与其他组件重叠，请先腾出空位", colSpan, rowSpan)
		return false
	}
	*cur = cand
	s.ToastMessage = fmt.Sprintf("已切换为 %d×%d 尺寸", colSpan, rowSpan)
	s.SaveLayout()
	return true
}

// DuplicateSelectedSlot clones the selected slot into the first available space of the same size.
func (s *State) DuplicateSelectedSlot() bool {
	cur := s.SelectedSlot()
	if cur == nil {
		return false
	}
	_, ok := s.AddSlot(cur.ColSpan, cur.RowSpan)
	return ok
}

// RemoveSlot deletes the slot with the given id from its owning mode and persists the updated layout.
func (s *State) RemoveSlot(slotID string) bool {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return false
	}
	slots := *list
	sl := slots[idx]
	label := sl.Label
	n := sl.RealStackCount()
	if s.StackOverlaySlotID == slotID {
		s.StackOverlaySlotID = ""
		s.StackOverlayClosing = false
	}
	*list = append(slots[:idx], slots[idx+1:]...)
	if s.SelectedSlotID == slotID {
		s.SelectedSlotID = ""
	}
	s.Drag = DragState{}
	if n > 1 {
		s.ToastMessage = fmt.Sprintf("已删除叠层「%s」（含 %d 个组件）", label, n)
	} else {
		s.ToastMessage = "已删除「" + label + "」"
	}
	s.SaveLayout()
	return true
}

// RemoveSelectedSlot deletes the currently selected slot.
func (s *State) RemoveSelectedSlot() bool {
	return s.RemoveSlot(s.SelectedSlotID)
}

// slotIndex returns the slice index of slot id within Desktop Mode Slots, or -1 if absent.
func (s *State) slotIndex(id string) int {
	for i := range s.Slots {
		if s.Slots[i].ID == id {
			return i
		}
	}
	return -1
}

// MergeSlots stacks all items from sourceID onto the top of targetID (within the same mode) and removes sourceID.
func (s *State) MergeSlots(sourceID, targetID string) bool {
	if sourceID == "" || targetID == "" || sourceID == targetID {
		return false
	}
	srcList, srcIdx, srcDesktop := s.slotPtrAndSlice(sourceID)
	dstList, dstIdx, dstDesktop := s.slotPtrAndSlice(targetID)
	if srcList == nil || dstList == nil || srcIdx < 0 || dstIdx < 0 || srcDesktop != dstDesktop {
		return false
	}
	slots := *dstList
	src := slots[srcIdx]
	dst := slots[dstIdx]
	if src.ColSpan != dst.ColSpan || src.RowSpan != dst.RowSpan {
		s.ToastMessage = fmt.Sprintf("仅相同尺寸的组件可以叠放（%d×%d ≠ %d×%d）", src.ColSpan, src.RowSpan, dst.ColSpan, dst.RowSpan)
		return false
	}
	src.EnsureItems()
	dst.EnsureItems()

	// When merging onto a slot containing a companion empty layer, fill that empty slot first.
	if emptyIdx := dst.EmptyItemIndex(); emptyIdx >= 0 && len(src.Items) > 0 {
		dst.Items[emptyIdx] = src.Items[0]
		if len(src.Items) > 1 {
			dst.Items = append(dst.Items, src.Items[1:]...)
		}
		dst.ActiveIndex = emptyIdx
		s.ToastMessage = fmt.Sprintf("已放入 %s 的空位（共 %d 层）", dst.Label, len(dst.Items))
	} else {
		dst.Items = append(dst.Items, src.Items...)
		dst.ActiveIndex = len(dst.Items) - 1
		s.ToastMessage = fmt.Sprintf("已叠放至 %s（共 %d 层）", dst.Label, len(dst.Items))
	}
	slots[dstIdx] = dst

	// Remove source slot safely.
	*dstList = append(slots[:srcIdx], slots[srcIdx+1:]...)
	s.SelectedSlotID = dst.ID
	s.StackSlideDir = 1
	s.SaveLayout()
	return true
}

// AddItemToStack appends a new card into slotID's stack and focuses it.
func (s *State) AddItemToStack(slotID string) (grid.StackItem, bool) {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return grid.StackItem{}, false
	}
	slots := *list
	slots[idx].EnsureItems()
	seq := s.nextItemSeq
	s.nextItemSeq++
	item := grid.StackItem{
		ID:    fmt.Sprintf("%s-item-%d", slotID, seq),
		Label: fmt.Sprintf("叠层卡片 %02d", len(slots[idx].Items)+1),
	}
	slots[idx].Items = append(slots[idx].Items, item)
	slots[idx].ActiveIndex = len(slots[idx].Items) - 1
	s.StackSlideDir = 1
	s.ToastMessage = fmt.Sprintf("已添加到 %s（共 %d 层）", slots[idx].Label, len(slots[idx].Items))
	s.SaveLayout()
	return item, true
}

// RemoveStackItem removes one item from slotID. Removing the last item removes the slot.
func (s *State) RemoveStackItem(slotID string, itemIdx int) bool {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return false
	}
	slots := *list
	sl := &slots[idx]
	sl.EnsureItems()
	if itemIdx < 0 || itemIdx >= len(sl.Items) {
		return false
	}
	removed := sl.Items[itemIdx].Label
	sl.Items = append(sl.Items[:itemIdx], sl.Items[itemIdx+1:]...)
	if len(sl.Items) == 0 {
		if s.StackOverlaySlotID == slotID {
			s.CloseStackOverlay()
		}
		if s.SelectedSlotID == slotID {
			s.SelectedSlotID = ""
		}
		*list = append(slots[:idx], slots[idx+1:]...)
		s.ToastMessage = "已移出 " + removed
		s.SaveLayout()
		return true
	}
	sl.ActiveIndex = sl.ClampedActiveIndex()
	if curLbl := sl.Items[sl.ActiveIndex].Label; curLbl != "" && (len(sl.Items) == 1 || sl.Items[sl.ActiveIndex].IsRealWidget()) {
		sl.Label = curLbl
	}
	if s.StackOverlaySlotID == slotID {
		s.CarouselDragDX = 0
		s.CarouselDragVel = 0
		s.CarouselDragging = false
		s.CarouselMoved = false
		s.CarouselTouchID = 0
	}
	s.ToastMessage = "已移出 " + removed
	s.SaveLayout()
	return true
}

// MoveStackItem swaps itemIdx with its neighbor by delta (-1 up, +1 down).
func (s *State) MoveStackItem(slotID string, itemIdx, delta int) bool {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 || delta == 0 {
		return false
	}
	sl := &(*list)[idx]
	sl.EnsureItems()
	dst := itemIdx + delta
	if itemIdx < 0 || itemIdx >= len(sl.Items) || dst < 0 || dst >= len(sl.Items) {
		return false
	}
	sl.Items[itemIdx], sl.Items[dst] = sl.Items[dst], sl.Items[itemIdx]
	sl.ActiveIndex = dst
	s.SaveLayout()
	return true
}

// UnstackItem pops one card out of a stack onto the nearest open grid cell in the same mode.
func (s *State) UnstackItem(slotID string, itemIdx int) (grid.Slot, bool) {
	list, idx, isDesktop := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return grid.Slot{}, false
	}
	sl := &(*list)[idx]
	sl.EnsureItems()
	if len(sl.Items) <= 1 || itemIdx < 0 || itemIdx >= len(sl.Items) {
		s.ToastMessage = "至少保留 1 层，无法继续拆出"
		return grid.Slot{}, false
	}

	lay := s.CurrentLayout()
	item := sl.Items[itemIdx]
	// Preserve the stack's exact (ColSpan × RowSpan) so unstacked cards never mutate size.
	span := [2]int{sl.ColSpan, sl.RowSpan}
	col, row, ok := lay.FindNearestFit(grid.Slot{Col: sl.Col, Row: sl.Row, ColSpan: span[0], RowSpan: span[1]}, s.PageSlotsIn(isDesktop, sl.Page))
	if !ok {
		s.ToastMessage = fmt.Sprintf("桌面没有足够空间拆出 %d×%d 插槽", span[0], span[1])
		return grid.Slot{}, false
	}

	// Remove from source stack (copy slice cleanly to avoid aliasing).
	nextItems := make([]grid.StackItem, 0, len(sl.Items)-1)
	nextItems = append(nextItems, sl.Items[:itemIdx]...)
	nextItems = append(nextItems, sl.Items[itemIdx+1:]...)
	sl.Items = nextItems
	sl.ActiveIndex = sl.ClampedActiveIndex()
	if len(nextItems) > 0 && nextItems[sl.ActiveIndex].Label != "" {
		sl.Label = nextItems[sl.ActiveIndex].Label
	}

	newSlot := grid.Slot{
		ID:          s.nextSlotIDFor(isDesktop),
		Label:       item.Label,
		Page:        sl.Page,
		Col:         col,
		Row:         row,
		ColSpan:     span[0],
		RowSpan:     span[1],
		Items:       []grid.StackItem{item},
		ActiveIndex: 0,
	}
	*list = append(*list, newSlot)
	if s.EditMode {
		s.SelectedSlotID = newSlot.ID
	}
	if s.StackOverlaySlotID == slotID {
		s.CarouselDragDX = 0
		s.CarouselDragVel = 0
		s.CarouselDragging = false
		s.CarouselMoved = false
		s.CarouselTouchID = 0
		if len(nextItems) <= 1 {
			s.CloseStackOverlay()
		}
	}
	s.ToastMessage = "已拆出 " + item.Label + " 到桌面"
	s.SaveLayout()
	return newSlot, true
}

// StepStack switches the active card inside slotID by delta and records slide direction.
func (s *State) StepStack(slotID string, delta int, wrap bool) bool {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return false
	}
	if !(*list)[idx].StepActive(delta, wrap) {
		return false
	}
	if delta > 0 {
		s.StackSlideDir = 1
	} else {
		s.StackSlideDir = -1
	}
	s.SaveLayout()
	return true
}

// SetStackIndex jumps directly to itemIdx inside slotID's stack.
func (s *State) SetStackIndex(slotID string, itemIdx int) bool {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return false
	}
	sl := &(*list)[idx]
	sl.EnsureItems()
	if itemIdx < 0 || itemIdx >= len(sl.Items) || itemIdx == sl.ActiveIndex {
		return false
	}
	if itemIdx > sl.ActiveIndex {
		s.StackSlideDir = 1
	} else {
		s.StackSlideDir = -1
	}
	sl.ActiveIndex = itemIdx
	s.SaveLayout()
	return true
}

// OpenStackOverlay opens the frosted carousel overlay for slotID in its owning mode,
// using the current stored canvas size.
func (s *State) OpenStackOverlay(slotID string) bool {
	list, idx, isDesktop := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return false
	}
	cw, ch := s.CanvasW, s.CanvasH
	if cw <= 0 {
		cw = defaultCanvasW
	}
	if ch <= 0 {
		ch = defaultCanvasH
	}
	return s.OpenStackOverlayIn(isDesktop, slotID, cw, ch)
}

// OpenStackOverlayIn opens the frosted carousel overlay strictly scoped to isDesktop,
// recording the exact source slot rectangle computed from that window's real canvas size.
func (s *State) OpenStackOverlayIn(isDesktop bool, slotID string, canvasW, canvasH float32) bool {
	sl, ok := s.SlotByIDIn(isDesktop, slotID)
	if !ok {
		return false
	}
	if canvasW <= 0 {
		canvasW = defaultCanvasW
	}
	if canvasH <= 0 {
		canvasH = defaultCanvasH
	}
	lay := s.Grid.ComputeLayout(canvasW, canvasH)
	r := lay.SlotRect(sl.Col, sl.Row, sl.ColSpan, sl.RowSpan)
	s.StackOverlaySlotID = slotID
	s.StackOverlayIsDesktop = isDesktop
	s.StackOverlayOrigin = grid.Rect{X: r.X, Y: s.StatusBarHeight() + r.Y, W: r.W, H: r.H}
	s.StackOverlayClosing = false
	s.CarouselDragDX = 0
	s.CarouselDragVel = 0
	s.CarouselImpulse = 0
	s.CarouselDragging = false
	s.CarouselDragAxis = 0
	s.CarouselTearItemID = ""
	s.CarouselTearDX = 0
	s.CarouselTearDY = 0
	s.CarouselTearReady = false
	s.CarouselTouchID = 0
	s.CarouselMoved = false
	return true
}

// CloseStackOverlay immediately dismisses the frosted carousel overlay.
func (s *State) CloseStackOverlay() {
	s.StackOverlaySlotID = ""
	s.StackOverlayClosing = false
	s.CarouselDragDX = 0
	s.CarouselDragVel = 0
	s.CarouselImpulse = 0
	s.CarouselDragging = false
	s.CarouselDragAxis = 0
	s.CarouselTearItemID = ""
	s.CarouselTearDX = 0
	s.CarouselTearDY = 0
	s.CarouselTearReady = false
	s.CarouselTouchID = 0
	s.CarouselMoved = false
}

// TriggerCardInteraction records an interaction inside an expanded floating card.
func (s *State) TriggerCardInteraction(itemID string) int {
	if s.InteractiveCount == nil {
		s.InteractiveCount = map[string]int{}
	}
	s.InteractiveCount[itemID]++
	return s.InteractiveCount[itemID]
}

// FillEmptyStackItem populates a companion empty slot layer with a real placeholder widget.
func (s *State) FillEmptyStackItem(slotID, itemID string) bool {
	list, idx, _ := s.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return false
	}
	sl := &(*list)[idx]
	sl.EnsureItems()
	for i := range sl.Items {
		if sl.Items[i].ID == itemID && sl.Items[i].IsEmpty() {
			seq := s.nextItemSeq
			s.nextItemSeq++
			sl.Items[i] = grid.StackItem{
				ID:    fmt.Sprintf("%s-item-%d", slotID, seq),
				Label: fmt.Sprintf("新组件 %02d", i+1),
			}
			s.ToastMessage = "已在空位放入新组件"
			s.SaveLayout()
			return true
		}
	}
	return false
}

// SlotByID returns the committed slot with the given id across either mode, if present.
func (s *State) SlotByID(id string) (grid.Slot, bool) {
	list, idx, _ := s.slotPtrAndSlice(id)
	if list == nil || idx < 0 {
		return grid.Slot{}, false
	}
	return (*list)[idx], true
}

// SlotByIDIn returns the committed slot with id strictly inside the given mode.
func (s *State) SlotByIDIn(isDesktop bool, id string) (grid.Slot, bool) {
	for _, sl := range s.SlotsFor(isDesktop) {
		if sl.ID == id {
			return sl, true
		}
	}
	return grid.Slot{}, false
}

// PageSlotsIn returns all slots belonging to page p for the specified mode.
// Board Mode (isDesktop=false) always treats all BoardSlots as a single board.
func (s *State) PageSlotsIn(isDesktop bool, p int) []grid.Slot {
	if !isDesktop {
		out := make([]grid.Slot, len(s.BoardSlots))
		copy(out, s.BoardSlots)
		return out
	}
	return s.PageSlots(p)
}

// ActivePage returns the clamped current Desktop Mode page index (0-based).
func (s *State) ActivePage() int {
	if s.DesktopPageCount < 1 {
		s.DesktopPageCount = 1
	}
	if s.DesktopPage < 0 {
		return 0
	}
	if s.DesktopPage >= s.DesktopPageCount {
		return s.DesktopPageCount - 1
	}
	return s.DesktopPage
}

// PageSlots returns all slots belonging to page p.
func (s *State) PageSlots(p int) []grid.Slot {
	out := make([]grid.Slot, 0, len(s.Slots))
	for _, sl := range s.Slots {
		if sl.Page == p {
			out = append(out, sl)
		}
	}
	return out
}

// SetDesktopPage switches the active Desktop Mode page index.
func (s *State) SetDesktopPage(page int) bool {
	if s.DesktopPageCount < 1 {
		s.DesktopPageCount = 1
	}
	if page < 0 {
		page = 0
	}
	if page >= s.DesktopPageCount {
		page = s.DesktopPageCount - 1
	}
	if page == s.DesktopPage {
		return false
	}
	s.DesktopPage = page
	s.SelectedSlotID = ""
	return true
}

// AddDesktopPage appends a brand-new blank page to Desktop Mode, switches to it,
// persists layout, and returns the new page index.
func (s *State) AddDesktopPage() int {
	if s.DesktopPageCount < 1 {
		s.DesktopPageCount = 1
	}
	s.DesktopPageCount++
	s.DesktopPage = s.DesktopPageCount - 1
	s.SelectedSlotID = ""
	s.ToastMessage = fmt.Sprintf("已新建第 %d 页", s.DesktopPage+1)
	s.SaveLayout()
	return s.DesktopPage
}

// RemoveEmptyDesktopPage removes page p if it has zero slots and more than 1 page exists.
func (s *State) RemoveEmptyDesktopPage(p int) bool {
	if s.DesktopPageCount <= 1 || p < 0 || p >= s.DesktopPageCount {
		return false
	}
	for _, sl := range s.Slots {
		if sl.Page == p {
			return false
		}
	}
	for i := range s.Slots {
		if s.Slots[i].Page > p {
			s.Slots[i].Page--
		}
	}
	s.DesktopPageCount--
	if s.DesktopPage >= s.DesktopPageCount {
		s.DesktopPage = s.DesktopPageCount - 1
	} else if s.DesktopPage > p {
		s.DesktopPage--
	}
	s.ToastMessage = "已删除空白页面"
	s.SaveLayout()
	return true
}

// MoveDragToPage moves an active dragged slot cleanly onto targetPage (creating
// a new trailing page automatically when targetPage == DesktopPageCount).
// The underlying slot slice is NOT mutated until CommitDrag so canceling safely
// reverts the widget back to its original page.
func (s *State) MoveDragToPage(targetPage int) bool {
	if !s.Drag.Active() || s.Drag.Kind != DragMove {
		return false
	}
	if targetPage < 0 {
		return false
	}
	created := false
	if targetPage >= s.DesktopPageCount {
		if targetPage != s.DesktopPageCount {
			return false
		}
		s.DesktopPageCount++
		s.DesktopTempCreatedPage = targetPage
		created = true
	}
	if targetPage == s.DesktopPage && !created {
		return false
	}
	// If the user leaves a previously auto-created empty trailing page without dropping,
	// tidy it away cleanly so no stray blank pages pile up.
	prevTemp := s.DesktopTempCreatedPage
	if prevTemp >= 0 && prevTemp != targetPage && prevTemp == s.DesktopPageCount-1 && len(s.PageSlots(prevTemp)) == 0 {
		s.DesktopPageCount--
		s.DesktopTempCreatedPage = -1
		if targetPage >= s.DesktopPageCount {
			targetPage = s.DesktopPageCount - 1
		}
	}
	prevPage := s.DesktopPage
	prevOrig := s.Drag.Orig
	prevPreview := s.Drag.Preview
	s.DesktopPage = targetPage
	s.Drag.Orig.Page = targetPage
	s.Drag.Preview.Page = targetPage
	s.Drag.MergeTargetID = ""
	s.Drag.MagnetDX = 0
	s.Drag.MagnetDY = 0
	pageSlots := s.PageSlots(targetPage)
	hasSelf := false
	for _, sl := range pageSlots {
		if sl.ID == s.Drag.SlotID {
			hasSelf = true
			break
		}
	}
	if !hasSelf {
		pageSlots = append(pageSlots, s.Drag.Orig)
	}
	lay := s.CurrentLayout()
	cand := lay.ClampSlot(s.Drag.Preview)
	arranged, ok := lay.PreviewArrange(cand, pageSlots)
	if !ok {
		// Fall back to first free space on destination page if the exact spot is packed.
		others := make([]grid.Slot, 0, len(pageSlots))
		for _, sl := range pageSlots {
			if sl.ID != s.Drag.SlotID {
				others = append(others, sl)
			}
		}
		if fc, fr, fit := lay.FindFirstFit(cand.ColSpan, cand.RowSpan, others); fit {
			cand.Col, cand.Row = fc, fr
			arranged, ok = lay.PreviewArrange(cand, pageSlots)
		}
	}
	if !ok {
		// Destination page is truly full — revert cleanly without deleting or stranding the widget.
		s.DesktopPage = prevPage
		s.Drag.Orig = prevOrig
		s.Drag.Preview = prevPreview
		if created {
			s.CleanupTempCreatedPage()
		}
		s.ToastMessage = fmt.Sprintf("第 %d 页空间不足，无法移入", targetPage+1)
		return false
	}
	s.Drag.Preview = cand
	s.Drag.Valid = true
	s.Drag.Arranged = arranged
	if created {
		s.ToastMessage = ""
	}
	return true
}

// DisplaySlot returns the live display position of slot id in its owning mode.
func (s *State) DisplaySlot(id string) (grid.Slot, bool) {
	list, idx, isDesktop := s.slotPtrAndSlice(id)
	if list == nil || idx < 0 {
		return grid.Slot{}, false
	}
	return s.DisplaySlotIn(isDesktop, id)
}

// DisplaySlotIn returns the live display position of slot id in the given mode,
// incorporating mobile-home-screen neighbor reflow only when the active drag/drop
// belongs to that same mode.
func (s *State) DisplaySlotIn(isDesktop bool, id string) (grid.Slot, bool) {
	if s.DropPreview.Active && s.DropPreview.IsDesktop == isDesktop && len(s.DropPreview.Arranged) > 0 {
		for _, sl := range s.DropPreview.Arranged {
			if sl.ID == id {
				return sl, true
			}
		}
	}
	if s.Drag.Active() && s.Drag.IsDesktop == isDesktop && s.Drag.Moved && s.Drag.Valid && len(s.Drag.Arranged) > 0 {
		for _, sl := range s.Drag.Arranged {
			if sl.ID == id {
				return sl, true
			}
		}
	}
	list := s.SlotsFor(isDesktop)
	var sl grid.Slot
	found := false
	for _, item := range list {
		if item.ID == id {
			sl = item
			found = true
			break
		}
	}
	if !found {
		return grid.Slot{}, false
	}
	proj, _ := s.CurrentLayout().ProjectSlots(s.PageSlotsIn(isDesktop, sl.Page))
	for _, p := range proj {
		if p.ID == id {
			return p, true
		}
	}
	return sl, true
}

// ResponsiveReflowed reports whether the current canvas size caused any saved
// slot to be temporarily rearranged or scaled inside the visible grid.
func (s *State) ResponsiveReflowed() bool {
	_, reflowed := s.CurrentLayout().ProjectSlots(s.Slots)
	return reflowed
}

// SlotIDs returns the ordered slice of Desktop Mode slot IDs (used for keyed ui.For retention).
func (s *State) SlotIDs() []string {
	return s.SlotIDsFor(true)
}

// SlotIDsFor returns the ordered slice of slot IDs for Desktop Mode (isDesktop=true)
// or Board Mode (isDesktop=false).
func (s *State) SlotIDsFor(isDesktop bool) []string {
	list := s.SlotsFor(isDesktop)
	ids := make([]string, len(list))
	for i, sl := range list {
		ids[i] = sl.ID
	}
	return ids
}

// UpdateDrag computes the continuous offset, snapped preview slot, and live
// mobile-style neighbor reflow arrangement from a DIP drag delta (dx, dy).
func (s *State) UpdateDrag(dx, dy, canvasW, canvasH float32) bool {
	if !s.Drag.Active() {
		return false
	}
	// Stacked slots (2+ real widgets) cannot be resized.
	if s.Drag.Kind.IsResize() && s.Drag.Orig.IsResizeLocked() {
		s.Drag = DragState{}
		s.ToastMessage = "叠放状态下无法调整尺寸，请先拆出为单个组件"
		return false
	}
	// Proportional widgets disallow single-axis free edge resizing.
	if (s.Drag.Kind == DragResizeRight || s.Drag.Kind == DragResizeBottom) && s.Drag.Orig.IsProportional() {
		s.Drag = DragState{}
		s.ToastMessage = "该组件已锁定等比例缩放，请拖动右下角缩放"
		return false
	}
	s.SetCanvasSize(canvasW, canvasH)
	lay := s.CurrentLayout()
	prevDX, prevDY := s.Drag.RawDX, s.Drag.RawDY
	s.Drag.RawDX = dx
	s.Drag.RawDY = dy

	if !s.Drag.Moved && dx*dx+dy*dy < 9 {
		return false
	}
	s.Drag.Moved = true

	dCol, dRow := lay.SnapDelta(dx, dy)
	cand := s.Drag.Orig
	switch s.Drag.Kind {
	case DragMove:
		cand.Col += dCol
		cand.Row += dRow
		cand = lay.ClampSlot(cand)
	case DragResizeCorner:
		if s.Drag.Orig.IsProportional() {
			_, _, minK := s.Drag.Orig.ProportionalBase()
			cand.ColSpan, cand.RowSpan = grid.ProportionalScaleSpan(
				s.Drag.Orig.ColSpan, s.Drag.Orig.RowSpan,
				dCol, dRow,
				lay.Cols-cand.Col, lay.Rows-cand.Row,
				minK,
			)
		} else {
			cand.ColSpan = max(1, min(lay.Cols-cand.Col, cand.ColSpan+dCol))
			cand.RowSpan = max(1, min(lay.Rows-cand.Row, cand.RowSpan+dRow))
		}
	case DragResizeRight:
		cand.ColSpan = max(1, min(lay.Cols-cand.Col, cand.ColSpan+dCol))
	case DragResizeBottom:
		cand.RowSpan = max(1, min(lay.Rows-cand.Row, cand.RowSpan+dRow))
	}

	needArrange := !sameSlotGeom(cand, s.Drag.Preview) || len(s.Drag.Arranged) == 0
	prevMerge := s.Drag.MergeTargetID
	prevDelete := s.Drag.OverDeleteZone

	// Detect dragging a slot into the bottom Dock bar delete zone (works for
	// any card height via CurWinY when provided, or card center fallback).
	if s.Drag.Kind == DragMove && canvasH > 0 {
		origRect := lay.SlotRect(s.Drag.Orig.Col, s.Drag.Orig.Row, s.Drag.Orig.ColSpan, s.Drag.Orig.RowSpan)
		centerY := origRect.Y + origRect.H/2 + dy
		overDelete := centerY >= canvasH-8
		if s.Drag.CurWinY > 0 {
			fingerCanvasY := s.Drag.CurWinY - s.StatusBarHeight()
			if fingerCanvasY >= canvasH-12 {
				overDelete = true
			}
		}
		s.Drag.OverDeleteZone = overDelete
		if overDelete {
			s.Drag.MergeTargetID = ""
			s.Drag.MagnetDX = 0
			s.Drag.MagnetDY = 0
			s.Drag.Valid = false
			s.Drag.Arranged = nil
			return !prevDelete || dx != prevDX || dy != prevDY
		}
	} else {
		s.Drag.OverDeleteZone = false
	}

	// In Move mode, hovering over the deliberate inner core (with sticky exit hysteresis)
	// of another SAME-SIZE slot on the SAME mode/page triggers cushioned magnetic Stack Merge.
	pageSlots := s.PageSlotsIn(s.Drag.IsDesktop, s.Drag.Orig.Page)
	if s.Drag.Kind == DragMove {
		origRect := lay.SlotRect(s.Drag.Orig.Col, s.Drag.Orig.Row, s.Drag.Orig.ColSpan, s.Drag.Orig.RowSpan)
		centerX := origRect.X + origRect.W/2 + dx
		centerY := origRect.Y + origRect.H/2 + dy
		if target, cx, cy, ok := lay.MergeTargetWithHysteresis(centerX, centerY, s.Drag.Orig, prevMerge, pageSlots); ok {
			s.Drag.MergeTargetID = target.ID
			s.Drag.Preview = target
			s.Drag.Valid = true
			s.Drag.Arranged = nil
			// Subtle 26% magnetic cushioning toward target center (feels soft, never glued).
			s.Drag.MagnetDX = (cx - centerX) * 0.26
			s.Drag.MagnetDY = (cy - centerY) * 0.26
			return true
		}
	}
	s.Drag.MergeTargetID = ""
	s.Drag.MagnetDX = 0
	s.Drag.MagnetDY = 0

	if needArrange || prevMerge != "" || prevDelete {
		arranged, ok := lay.PreviewArrange(cand, pageSlots)
		s.Drag.Preview = cand
		s.Drag.Valid = ok
		s.Drag.Arranged = arranged
		return true
	}
	return dx != prevDX || dy != prevDY
}

// CleanupTempCreatedPage drops an unused auto-created blank trailing page.
func (s *State) CleanupTempCreatedPage() bool {
	p := s.DesktopTempCreatedPage
	s.DesktopTempCreatedPage = -1
	if p >= 0 && p < s.DesktopPageCount && s.DesktopPageCount > 1 && len(s.PageSlots(p)) == 0 {
		for i := range s.Slots {
			if s.Slots[i].Page > p {
				s.Slots[i].Page--
			}
		}
		s.DesktopPageCount--
		if s.DesktopPage >= s.DesktopPageCount {
			s.DesktopPage = s.DesktopPageCount - 1
		}
		return true
	}
	return false
}

// CommitDrag applies the active drag preview (including stack merge or neighbor reflow)
// if moved & valid, then clears DragState.
func (s *State) CommitDrag() bool {
	if !s.Drag.Active() {
		return false
	}
	d := s.Drag
	s.Drag = DragState{}
	s.DesktopPagePeekDX = 0
	if !d.Moved {
		s.CleanupTempCreatedPage()
		return false
	}
	if d.Kind == DragMove && d.OverDeleteZone {
		removed := s.RemoveSlot(d.SlotID)
		s.CleanupTempCreatedPage()
		return removed
	}
	if d.MergeTargetID != "" {
		merged := s.MergeSlots(d.SlotID, d.MergeTargetID)
		s.CleanupTempCreatedPage()
		return merged
	}
	if !d.Valid || len(d.Arranged) == 0 {
		s.CleanupTempCreatedPage()
		s.ToastMessage = "空间不足，无法放置，已弹回原位"
		return false
	}

	byID := make(map[string]grid.Slot, len(d.Arranged))
	for _, sl := range d.Arranged {
		byID[sl.ID] = sl
	}
	target := s.slotsPtr(d.IsDesktop)
	slots := *target
	changed := false
	for i := range slots {
		if next, ok := byID[slots[i].ID]; ok {
			if !sameSlotGeom(slots[i], next) || slots[i].Page != next.Page {
				slots[i] = next
				changed = true
			}
		}
	}
	// If the temp page received this widget, promote it to a real page cleanly!
	s.CleanupTempCreatedPage()
	if changed {
		s.SaveLayout()
	}
	return changed
}

func sameSlotGeom(a, b grid.Slot) bool {
	return a.ID == b.ID && a.Col == b.Col && a.Row == b.Row && a.ColSpan == b.ColSpan && a.RowSpan == b.RowSpan
}

// CancelDrag discards the active drag gesture without modifying any slot.
func (s *State) CancelDrag() {
	s.Drag = DragState{}
	s.DesktopPagePeekDX = 0
	s.CleanupTempCreatedPage()
}

// ToggleDarkMode flips between Light and Dark monochrome themes.
func (s *State) ToggleDarkMode() {
	s.DarkMode = !s.DarkMode
	if s.DarkMode {
		s.ToastMessage = "已切换到深色主题"
	} else {
		s.ToastMessage = "已切换到浅色主题"
	}
	s.SaveLayout()
}

// SetLogoStyle switches the active 阑山桌面 vector brand mark style and persists it.
func (s *State) SetLogoStyle(st resources.LogoStyle) {
	s.LogoStyle = resources.ParseLogoStyle(string(st))
	s.ToastMessage = "图标风格已切换为：" + s.LogoStyle.Label()
	s.SaveLayout()
}

// SetVibrancy updates the OS-level window backdrop mode and persists it.
func (s *State) SetVibrancy(mode VibrancyMode) {
	s.Vibrancy = mode
	s.ToastMessage = "窗口背景已切换为：" + mode.Label()
	s.SaveLayout()
}

// EffectiveVibrancy returns VibrancyOpaque while in fullscreen Desktop Mode so
// system desktop transparency never bleeds through the user's custom wallpaper.
func (s *State) EffectiveVibrancy() VibrancyMode {
	if s.WindowMode == WindowModeDesktop {
		return VibrancyOpaque
	}
	return s.Vibrancy
}

// SetWindowMode switches between Windowed Mode and fullscreen Desktop Mode.
func (s *State) SetWindowMode(mode WindowMode) {
	s.WindowMode = mode
	s.ToastMessage = "已切换到：" + mode.Label()
	s.SaveLayout()
}

// ToggleWindowMode toggles between Windowed Mode and fullscreen Desktop Mode.
func (s *State) ToggleWindowMode() {
	if s.WindowMode == WindowModeDesktop {
		s.SetWindowMode(WindowModeWindowed)
	} else {
		s.SetWindowMode(WindowModeDesktop)
	}
}

// SetAlwaysOnTop updates whether Windowed Mode stays pinned above other windows.
func (s *State) SetAlwaysOnTop(on bool) {
	s.AlwaysOnTop = on
	if on {
		s.ToastMessage = "已开启窗口置顶"
	} else {
		s.ToastMessage = "已取消窗口置顶"
	}
	s.SaveLayout()
}

// SetBoardLayer sets the Z-order layer for the frameless Board Mode window.
func (s *State) SetBoardLayer(layer BoardLayer) {
	s.BoardLayer = layer
	s.AlwaysOnTop = layer == BoardLayerTop
	s.ToastMessage = "看板层级已切换为：" + layer.Label()
	s.SaveLayout()
}

// CycleBoardLayer cycles Board Mode through 常规 -> 置底 -> 置顶 -> 常规.
func (s *State) CycleBoardLayer() BoardLayer {
	next := (s.BoardLayer + 1) % 3
	s.SetBoardLayer(next)
	return next
}

// ToggleBlockWinGestures toggles Windows fullscreen touch edge gesture blocking.
func (s *State) ToggleBlockWinGestures() {
	s.BlockWinGestures = !s.BlockWinGestures
	if s.BlockWinGestures {
		s.ToastMessage = "已屏蔽桌面模式下的 Windows 边缘手势"
	} else {
		s.ToastMessage = "已恢复 Windows 边缘手势"
	}
	s.SaveLayout()
}

// ToggleAlwaysOnTop toggles Windowed Mode Always-on-Top state.
func (s *State) ToggleAlwaysOnTop() {
	if s.BoardLayer == BoardLayerTop {
		s.SetBoardLayer(BoardLayerNormal)
	} else {
		s.SetBoardLayer(BoardLayerTop)
	}
}

// SetWallpaper saves a custom wallpaper file path for fullscreen Desktop Mode.
func (s *State) SetWallpaper(path string) {
	s.WallpaperPath = path
	s.ToastMessage = "已更新桌面壁纸"
	s.SaveLayout()
}

// ClearWallpaper removes the custom wallpaper path for Desktop Mode.
func (s *State) ClearWallpaper() {
	s.WallpaperPath = ""
	s.ToastMessage = "已清除桌面壁纸"
	s.SaveLayout()
}

// SetWallpaperBlur sets the GPU blur radius (0..40 DIP) on the Desktop Mode wallpaper.
func (s *State) SetWallpaperBlur(blur float32) {
	s.WallpaperBlur = clampf32(blur, 0, 40)
	s.SaveLayout()
}

// SetWallpaperDim sets the dark scrim opacity (0..0.75) layered over the wallpaper.
func (s *State) SetWallpaperDim(dim float32) {
	s.WallpaperDim = clampf32(dim, 0, 0.75)
	s.SaveLayout()
}

// Dock height bounds (DIPs).
const (
	minDockHeight     float32 = 44
	defaultDockHeight float32 = 54
	maxDockHeight     float32 = 72
	dockBottomInset   float32 = 14
)

// DockHeight returns the clamped floating Dock height in DIPs.
func (s *State) DockHeight() float32 {
	if s.DockSize <= 0 {
		return defaultDockHeight
	}
	return clampf32(s.DockSize, minDockHeight, maxDockHeight)
}

// DockReserveHeight returns the vertical space reserved at the bottom for the Dock.
func (s *State) DockReserveHeight() float32 {
	return s.DockHeight() + dockBottomInset
}

// SetDockSize updates the floating Dock height (44..72 DIP) and persists it.
func (s *State) SetDockSize(size float32) {
	s.DockSize = clampf32(size, minDockHeight, maxDockHeight)
	s.SaveLayout()
}

// Notification / status bar height bounds (DIPs).
const (
	minStatusBarHeight     float32 = 0
	defaultStatusBarHeight float32 = 46
	maxStatusBarHeight     float32 = 80
)

// StatusBarHeight returns the configured top notification/status bar height in DIPs.
// Unset legacy configs default cleanly to 46 DIP; explicit 0 DIP collapses the bar completely.
func (s *State) StatusBarHeight() float32 {
	if !s.StatusBar.HeightSet && s.StatusBar.Height <= 0 {
		return defaultStatusBarHeight
	}
	return clampf32(s.StatusBar.Height, minStatusBarHeight, maxStatusBarHeight)
}

// SetStatusBarHeight updates the top notification/status bar height (0..80 DIP) and persists it.
func (s *State) SetStatusBarHeight(h float32) {
	s.StatusBar.Height = clampf32(h, minStatusBarHeight, maxStatusBarHeight)
	s.StatusBar.HeightSet = true
	s.SaveLayout()
}

// SetStatusBarHideContent toggles whether all content inside the notification/status bar is hidden
// (leaving only the clean reserved height). Individual item switches remain remembered.
func (s *State) SetStatusBarHideContent(hide bool) {
	s.StatusBar.HideContent = hide
	s.SaveLayout()
}

// UpdateStatusBar mutates the top status bar display configuration and persists it.
func (s *State) UpdateStatusBar(fn func(*grid.StatusBarConfig)) {
	if fn != nil {
		fn(&s.StatusBar)
	}
	s.SaveLayout()
}

// UpdateWeather mutates the global weather configuration shared by all weather widgets and persists it.
func (s *State) UpdateWeather(fn func(*grid.WeatherConfig)) {
	if fn != nil {
		fn(&s.Weather)
	}
	if s.Weather.City == "" {
		def := grid.DefaultWeatherConfig()
		s.Weather.City, s.Weather.Lat, s.Weather.Lon = def.City, def.Lat, def.Lon
	}
	if s.Weather.Unit != "F" {
		s.Weather.Unit = "C"
	}
	s.SaveLayout()
}

// WidgetPullState tracks a live, continuous one-stage drag of a widget card
// pulled straight out of the bottom glass Widget Gallery drawer onto the desktop or board grid.
type WidgetPullState struct {
	Active    bool
	IsDesktop bool
	Payload   WidgetDragPayload
	StartX    float32
	StartY    float32
	CurX      float32
	CurY      float32
	VelX      float32
	FromW     float32
	FromH     float32
	PulledOut bool
	UseTouch  bool
	TouchID   uint64
}

// ToggleWidgetDrawer opens or closes the in-desktop bottom Widget Gallery drawer.
func (s *State) ToggleWidgetDrawer() bool {
	s.WidgetDrawerOpen = !s.WidgetDrawerOpen
	s.WidgetDrawerClosing = false
	if s.WidgetDrawerOpen {
		if s.WidgetDrawerCat == "" {
			s.WidgetDrawerCat = WidgetCatAll
		}
		s.CloseStackOverlay()
		s.Drag = DragState{}
	} else {
		s.CancelWidgetPull()
	}
	return s.WidgetDrawerOpen
}

// CloseWidgetDrawer closes the bottom Widget Gallery drawer cleanly.
func (s *State) CloseWidgetDrawer() {
	s.WidgetDrawerOpen = false
	s.WidgetDrawerClosing = false
	s.CancelWidgetPull()
}

// BeginWidgetPull starts a tactile 1:1 pull into Desktop Mode.
func (s *State) BeginWidgetPull(p WidgetDragPayload, winX, winY, fromW, fromH float32, useTouch bool, touchID uint64) {
	s.BeginWidgetPullIn(true, p, winX, winY, fromW, fromH, useTouch, touchID)
}

// BeginWidgetPullIn starts a tactile 1:1 pull scoped to the target mode.
func (s *State) BeginWidgetPullIn(isDesktop bool, p WidgetDragPayload, winX, winY, fromW, fromH float32, useTouch bool, touchID uint64) {
	s.WidgetPull = WidgetPullState{
		Active:    true,
		IsDesktop: isDesktop,
		Payload:   p,
		StartX:    winX,
		StartY:    winY,
		CurX:      winX,
		CurY:      winY,
		FromW:     fromW,
		FromH:     fromH,
		UseTouch:  useTouch,
		TouchID:   touchID,
	}
	s.DropPreview = DropPreviewState{}
}

// UpdateWidgetPull moves the lifted ghost card in window DIPs. Once pulled out
// of the drawer (or moved past a short threshold), the drawer tucks down and
// the target grid highlights the exact landing cell with live neighbor parting.
func (s *State) UpdateWidgetPull(winX, winY, velX, drawerTopY float32) {
	wp := &s.WidgetPull
	if !wp.Active {
		return
	}
	wp.CurX = winX
	wp.CurY = winY
	wp.VelX = velX
	dx := winX - wp.StartX
	dy := winY - wp.StartY
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if !wp.PulledOut && (winY < drawerTopY+20 || dist >= 22) {
		wp.PulledOut = true
	}
	if wp.PulledOut {
		s.UpdateWidgetDropIn(wp.IsDesktop, wp.Payload, winX, winY-s.StatusBarHeight())
	}
}

// EndWidgetPull commits the dragged widget directly into the highlighted cell
// of its originating mode if released above the peeking drawer bar.
func (s *State) EndWidgetPull(peekTopY float32) (grid.Slot, bool) {
	wp := s.WidgetPull
	s.WidgetPull = WidgetPullState{}
	if !wp.Active {
		s.DropPreview = DropPreviewState{}
		return grid.Slot{}, false
	}
	if !wp.PulledOut || wp.CurY >= peekTopY {
		s.DropPreview = DropPreviewState{}
		return grid.Slot{}, false
	}
	sl, ok := s.CommitWidgetDropIn(wp.IsDesktop, wp.Payload, wp.CurX, wp.CurY-s.StatusBarHeight())
	// Keep the Widget Gallery drawer open so it glides right back up after
	// dropping a widget, letting users place multiple widgets in one flow.
	return sl, ok
}

// CancelWidgetPull aborts an in-flight widget pull and restores the drawer.
func (s *State) CancelWidgetPull() {
	s.WidgetPull = WidgetPullState{}
	s.DropPreview = DropPreviewState{}
}

// DropPreviewState tracks a widget being dragged from the Widget Library over a grid.
type DropPreviewState struct {
	Active    bool
	IsDesktop bool
	Col       int
	Row       int
	ColSpan   int
	RowSpan   int
	Valid     bool
	Label     string
	Kind      string
	Arranged  []grid.Slot
}

// UpdateWidgetDrop computes the live grid cell preview in Desktop Mode.
func (s *State) UpdateWidgetDrop(p WidgetDragPayload, px, py float32) {
	s.UpdateWidgetDropIn(true, p, px, py)
}

// UpdateWidgetDropIn computes the live grid cell preview scoped to isDesktop.
func (s *State) UpdateWidgetDropIn(isDesktop bool, p WidgetDragPayload, px, py float32) {
	lay := s.CurrentLayout()
	colSpan, rowSpan := max(1, p.ColSpan), max(1, p.RowSpan)
	col, row, ok := lay.CellAt(px, py)
	if !ok {
		col = int((px - lay.OriginX) / max(1, lay.StepX()))
		row = int((py - lay.OriginY) / max(1, lay.StepY()))
	}
	col -= colSpan / 2
	row -= rowSpan / 2
	targetPage := 0
	if isDesktop {
		targetPage = s.ActivePage()
	}
	pageSlots := s.PageSlotsIn(isDesktop, targetPage)
	cand := lay.ClampSlot(grid.Slot{
		ID:      "__drop_preview__",
		Label:   p.Label,
		Page:    targetPage,
		Col:     col,
		Row:     row,
		ColSpan: colSpan,
		RowSpan: rowSpan,
	})
	canDirect := lay.CanPlace(cand, pageSlots, "")
	var arranged []grid.Slot
	valid := canDirect
	if !canDirect {
		if arr, ok := lay.PreviewArrange(cand, pageSlots); ok {
			arranged = arr
			valid = true
		}
	}
	s.DropPreview = DropPreviewState{
		Active:    true,
		IsDesktop: isDesktop,
		Col:       cand.Col,
		Row:       cand.Row,
		ColSpan:   cand.ColSpan,
		RowSpan:   cand.RowSpan,
		Valid:     valid,
		Label:     p.Label,
		Kind:      p.Kind,
		Arranged:  arranged,
	}
}

// ClearWidgetDrop clears any active cross-window Widget Library drop preview.
func (s *State) ClearWidgetDrop() {
	s.DropPreview = DropPreviewState{}
}

// CommitWidgetDrop drops a dragged widget directly onto the Desktop Mode grid at (px, py).
func (s *State) CommitWidgetDrop(p WidgetDragPayload, px, py float32) (grid.Slot, bool) {
	return s.CommitWidgetDropIn(true, p, px, py)
}

// CommitWidgetDropIn drops a dragged widget directly onto the specified mode's grid at (px, py),
// reflowing neighbors smoothly if needed or falling back to FindFirstFit.
func (s *State) CommitWidgetDropIn(isDesktop bool, p WidgetDragPayload, px, py float32) (grid.Slot, bool) {
	s.UpdateWidgetDropIn(isDesktop, p, px, py)
	dp := s.DropPreview
	s.DropPreview = DropPreviewState{}
	lay := s.CurrentLayout()
	targetPage := 0
	if isDesktop {
		targetPage = s.ActivePage()
	}
	col, row, colSpan, rowSpan := dp.Col, dp.Row, dp.ColSpan, dp.RowSpan
	if !dp.Valid {
		c2, r2, ok := lay.FindFirstFit(colSpan, rowSpan, s.PageSlotsIn(isDesktop, targetPage))
		if !ok {
			if isDesktop {
				s.ToastMessage = fmt.Sprintf("桌面没有足够的 %d×%d 空位，请先清理插槽或新建页面", colSpan, rowSpan)
			} else {
				s.ToastMessage = fmt.Sprintf("看板没有足够的 %d×%d 空位，请先调整尺寸或清理组件", colSpan, rowSpan)
			}
			return grid.Slot{}, false
		}
		col, row = c2, r2
	}
	itemSeq := s.nextItemSeq
	s.nextItemSeq++
	slotID := s.nextSlotIDFor(isDesktop)
	sl := grid.Slot{
		ID:      slotID,
		Label:   p.Label,
		Page:    targetPage,
		Col:     col,
		Row:     row,
		ColSpan: colSpan,
		RowSpan: rowSpan,
		Items: []grid.StackItem{
			{ID: fmt.Sprintf("%s-item-%d", slotID, itemSeq), Label: p.Label, Kind: p.Kind},
		},
		ActiveIndex: 0,
	}
	target := s.slotsPtr(isDesktop)
	if len(dp.Arranged) > 0 {
		byID := make(map[string]grid.Slot, len(dp.Arranged))
		for _, item := range dp.Arranged {
			if item.ID != "__drop_preview__" {
				byID[item.ID] = item
			}
		}
		slots := *target
		for i := range slots {
			if next, ok := byID[slots[i].ID]; ok {
				slots[i] = next
			}
		}
		*target = append(slots, sl)
	} else {
		*target = append(*target, sl)
	}
	s.SelectedSlotID = slotID
	where := "桌面"
	if !isDesktop {
		where = "看板"
	}
	s.ToastMessage = fmt.Sprintf("已将「%s」（%d×%d）放到%s C%d,R%d", p.Label, colSpan, rowSpan, where, col+1, row+1)
	s.SaveLayout()
	return sl, true
}

// AddWidgetSlot places a real widget slot in Desktop Mode at the first free cell.
func (s *State) AddWidgetSlot(kind, label string, colSpan, rowSpan int) (grid.Slot, bool) {
	return s.AddWidgetSlotIn(true, kind, label, colSpan, rowSpan)
}

// AddWidgetSlotIn places a real widget slot in the specified mode at the first free cell
// matching colSpan×rowSpan and selects it.
func (s *State) AddWidgetSlotIn(isDesktop bool, kind, label string, colSpan, rowSpan int) (grid.Slot, bool) {
	lay := s.CurrentLayout()
	if colSpan < 1 {
		colSpan = 2
	}
	if rowSpan < 1 {
		rowSpan = 1
	}
	targetPage := 0
	if isDesktop {
		targetPage = s.ActivePage()
	}
	col, row, ok := lay.FindFirstFit(colSpan, rowSpan, s.PageSlotsIn(isDesktop, targetPage))
	if !ok {
		if isDesktop {
			s.ToastMessage = fmt.Sprintf("桌面没有足够的 %d×%d 空位，请先清理插槽或新建页面", colSpan, rowSpan)
		} else {
			s.ToastMessage = fmt.Sprintf("看板没有足够的 %d×%d 空位，请先调整尺寸或清理组件", colSpan, rowSpan)
		}
		return grid.Slot{}, false
	}
	itemSeq := s.nextItemSeq
	s.nextItemSeq++
	slotID := s.nextSlotIDFor(isDesktop)
	sl := grid.Slot{
		ID:      slotID,
		Label:   label,
		Page:    targetPage,
		Col:     col,
		Row:     row,
		ColSpan: colSpan,
		RowSpan: rowSpan,
		Items: []grid.StackItem{
			{ID: fmt.Sprintf("%s-item-%d", slotID, itemSeq), Label: label, Kind: kind},
		},
		ActiveIndex: 0,
	}
	target := s.slotsPtr(isDesktop)
	*target = append(*target, sl)
	s.SelectedSlotID = slotID
	where := "桌面"
	if !isDesktop {
		where = "看板"
	}
	s.ToastMessage = fmt.Sprintf("已添加「%s」（%d×%d）到%s", label, colSpan, rowSpan, where)
	s.SaveLayout()
	return sl, true
}

// SetSurfaceMaterial updates the in-window surface material mode and persists it.
func (s *State) SetSurfaceMaterial(m tinadecui.SurfaceMaterial) {
	s.SurfaceMaterial = m
	s.ToastMessage = "界面材质已切换为：" + m.Label()
	s.SaveLayout()
}

// StepBodyFont adjusts the body font size within TinadecUI bounds.
func (s *State) StepBodyFont(delta int) {
	s.BodyFontSize = tinadecui.StepBodyFont(s.BodyFontSize, delta)
}

// ResetBodyFont restores the default TinadecUI body font size.
func (s *State) ResetBodyFont() {
	s.BodyFontSize = tinadecui.FontBody
	s.ToastMessage = "字号已重置为默认大小"
}

// Tokens builds the TinadecUI token set reflecting current appearance settings.
func (s *State) Tokens(vibrant bool) tinadecui.Tokens {
	mode := tinadecui.ModeLight
	if s.DarkMode {
		mode = tinadecui.ModeDark
	}
	return tinadecui.TokensForWithVibrancy(mode, tinadecui.AccentZinc, vibrant).
		WithSurfaceMaterial(s.SurfaceMaterial).
		WithBodyFont(s.BodyFontSize)
}
