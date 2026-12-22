// Package app implements the 阑山桌面 (LanMountainDesktop) componentized desktop
// grid foundation and standalone TinadecUI settings window.
package app

import (
	"fmt"
	"runtime"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/internal/plugin"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const appTitle = "阑山桌面"

// App owns the 阑山桌面 state, reactive UI signals, main desktop window,
// and standalone TinadecUI settings window.
type App struct {
	State             *State
	Widgets           *WidgetRegistry
	Plugins              *plugin.Manager
	pluginActionErr      string
	pluginActionInfo     string
	pluginTextSigs       map[string]*ui.Signal[string]
	pluginSubTab         string // ""/"installed" or "market"
	pluginMarketFilter   string // ""/"all", "js", "wasm"
	pluginMarketCategory string // ""/"all" or WidgetCat*
	pluginMarketQuerySig *ui.Signal[string]
	pluginMarketIndex    *plugin.MarketIndex
	pluginMarketLoading  bool
	pluginMarketErr      string
	pluginInstallingID   string
	pluginWindows        map[string]*pluginWindowState
	pluginWebViews       map[string]*pluginWebViewEntry
	pluginSessions       map[string]*mygo.Session
	updateChecking       bool
	updateInstalling     bool
	updateReady          bool
	updateUpToDate       bool
	updateErr            string
	updateProgress       float64
	updateDownloaded     int64
	updateTotal          int64
	updateAvail          *mygo.Update
	updateCheckedAt      time.Time
	feedbackKind         FeedbackKind
	feedbackTitleSig     *ui.Signal[string]
	feedbackBodySig      *ui.Signal[string]
	feedbackIncludeDiag  bool
	feedbackShowDiag     bool
	feedbackNotice       string
	feedbackNoticeWarn   bool
	tplTargetMode        string // "" (auto active mode), "desktop", or "board"
	tplPendingID         grid.TemplateID
	oobeWin              *mygo.Window
	oobeStepSig          *ui.Signal[int]
	oobeRevSig           *ui.Signal[int]
	oobeDesktopTpl       grid.TemplateID
	oobeBoardTpl         grid.TemplateID
	oobeStartMode        string // "board" (default) or "desktop"
	oobeArt              *oobeArtState
	wbEntries            map[string]*whiteboardEntry
	wbWindows            map[string]*mygo.Window
	tray                 *mygo.Tray
	quitting             bool
	win               *mygo.Window
	settingsWin       *mygo.Window
	widgetSettingsWin *mygo.Window
	widgetLibWin      *mygo.Window
	desktopWin        *mygo.Window
	// Per-window canvas dimensions so Board Mode (e.g. 770×467) and fullscreen
	// Desktop Mode (e.g. 1920×1080) NEVER clobber each other's geometry or hit zones!
	canvasW        float32
	canvasH        float32
	desktopCanvasW float32
	desktopCanvasH float32

	// Separate reactive signals so selection, dragging, stacking, and reflow stay silky.
	slotIDs            []string
	slotIDsVerSig      *ui.Signal[int]
	boardSlotIDs       []string
	boardSlotIDsVerSig *ui.Signal[int]
	slotsRevSig        *ui.Signal[int]
	selectedSig        *ui.Signal[string]
	selectedPopoverSig *ui.Signal[string]
	dragSig            *ui.Signal[int]
	stackOverlaySig  *ui.Signal[string]
	stackExpandedSig *ui.Signal[bool]
	stackSwipeSig    *ui.Signal[int]
	flyingCardsSig   *ui.Signal[int]
	wallpaperSig      *ui.Signal[int]
	dockSig           *ui.Signal[int]
	clockSig          *ui.Signal[int64]
	carouselSig             *ui.Signal[int]
	widgetDrawerSig         *ui.Signal[int]
	widgetDrawerExpandedSig *ui.Signal[bool]
	widgetSettingsRevSig    *ui.Signal[int]
	slotConfigSigs          map[string]*ui.Signal[int]
	weatherRevSig           *ui.Signal[int]
	weatherQuerySig         *ui.Signal[string]
	noteTitleSig            *ui.Signal[string]
	noteContentSig          *ui.Signal[string]
	noteEditorItemID        string
	editingNoteSig          *ui.Signal[string]
	inlineNoteTitleSig      *ui.Signal[string]
	inlineNoteBodySig       *ui.Signal[string]
	editingNoteItemID       string
	inlineNoteArea          *ui.TextAreaElement
	widgetSettingsSlotID string
	weatherSearchResults []PresetCity
	weatherSearchErr     string
	weatherSearching     bool
	widgetPullSig        *ui.Signal[int]
	desktopOpenSig       *ui.Signal[bool]
	pageSig              *ui.Signal[int]
	pageCountSig         *ui.Signal[int]
	pageSwipeSig         *ui.Signal[int]
	pageEdgeSig          *ui.Signal[int]
	edgePageTurnTimer    *time.Timer
	desktopPageTracker   SwipeTracker
	boardLayerSig        *ui.Signal[BoardLayer]
	boardAdjustSig       *ui.Signal[bool]
	boardResizingSig     *ui.Signal[bool]
	boardMovingSig       *ui.Signal[bool]
	boardMoveTimer       func()
	boardMoveAnchorX     float32
	boardMoveAnchorY     float32
	boardMoveTouchID     uint64
	boardResizeTimer     *time.Timer
	boardBoundsSaveTimer *time.Timer
	boardPresetStop      chan struct{}
	themeKeySig       *ui.Signal[string]
	settingsSecSig    *ui.Signal[string]
	settingsRevSig    *ui.Signal[int]
	widgetLibCatSig   *ui.Signal[string]
	widgetLibRevSig   *ui.Signal[int]
	widgetVariantIdx  map[string]int
	settingsScroll    map[string]*ui.ScrollState
	drawerScroll      *ui.ScrollState
	sliderSigs        map[string]*ui.Signal[float64]
	fontDragging      bool
	lastWheelAt       map[string]time.Time
	cancelClockTick   func()
	clockStop         chan struct{}
	clockRunning      bool
	stackRotateLast   map[string]time.Time
	stackRotateIdx    map[string]int
	widgetPullTracker SwipeTracker
	widgetPullAnchorX float32
	widgetPullAnchorY float32
	carouselSuppressClick bool
	carouselTracker       SwipeTracker
	carouselTrackerY      SwipeTracker
	desktopSwipeTracker   SwipeTracker
	moveTracker           SwipeTracker
	cancelOverlayClose    func()
	cancelOverlayExpand   func()
	cancelDrawerOpen      func()
	cancelDrawerClose     func()
	cancelSelectedPopover func()

	// Loaded Desktop Mode wallpaper resource (image, GIF/APNG, or native hw video).
	wallpaperLoadedPath string
	wallpaperKind       WallpaperKind
	wallpaperImage      *ui.Bitmap
	wallpaperSVG        *ui.SVG
	wallpaperPlayer     *ui.VideoPlayer
	wallpaperErr        string
}

// New constructs a fresh 阑山桌面 App instance.
func New() *App {
	a := &App{
		State:       NewState(),
		Widgets:     DefaultWidgetRegistry(),
		lastWheelAt: map[string]time.Time{},
	}
	a.ensureSignals()
	return a
}

func (a *App) ensureSignals() {
	if a.slotsRevSig != nil {
		return
	}
	if a.lastWheelAt == nil {
		a.lastWheelAt = map[string]time.Time{}
	}
	a.slotIDs = a.State.SlotIDsFor(true)
	a.slotIDsVerSig = ui.NewSignal(0)
	a.boardSlotIDs = a.State.SlotIDsFor(false)
	a.boardSlotIDsVerSig = ui.NewSignal(0)
	a.slotsRevSig = ui.NewSignal(0)
	a.selectedSig = ui.NewSignal(a.State.SelectedSlotID)
	a.selectedPopoverSig = ui.NewSignal("")
	a.dragSig = ui.NewSignal(0)
	a.stackOverlaySig = ui.NewSignal(a.State.StackOverlaySlotID)
	a.stackExpandedSig = ui.NewSignal(a.State.StackOverlaySlotID != "" && !a.State.StackOverlayClosing)
	a.stackSwipeSig = ui.NewSignal(0)
	a.flyingCardsSig = ui.NewSignal(0)
	a.wallpaperSig = ui.NewSignal(0)
	a.dockSig = ui.NewSignal(0)
	a.clockSig = ui.NewSignal(time.Now().Unix())
	a.carouselSig = ui.NewSignal(0)
	a.widgetDrawerSig = ui.NewSignal(0)
	a.widgetDrawerExpandedSig = ui.NewSignal(a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing)
	a.widgetSettingsRevSig = ui.NewSignal(0)
	a.slotConfigSigs = map[string]*ui.Signal[int]{}
	a.weatherRevSig = ui.NewSignal(0)
	a.weatherQuerySig = ui.NewSignal("")
	a.noteTitleSig = ui.NewSignal("")
	a.noteContentSig = ui.NewSignal("")
	a.editingNoteSig = ui.NewSignal("")
	a.inlineNoteTitleSig = ui.NewSignal("")
	a.inlineNoteBodySig = ui.NewSignal("")
	a.widgetPullSig = ui.NewSignal(0)
	a.desktopOpenSig = ui.NewSignal(a.DesktopOpen())
	a.pageSig = ui.NewSignal(a.State.ActivePage())
	a.pageCountSig = ui.NewSignal(max(1, a.State.DesktopPageCount))
	a.pageSwipeSig = ui.NewSignal(0)
	a.pageEdgeSig = ui.NewSignal(0)
	a.boardLayerSig = ui.NewSignal(a.State.BoardLayer)
	a.boardAdjustSig = ui.NewSignal(a.State.BoardAdjustMode)
	a.boardResizingSig = ui.NewSignal(false)
	a.boardMovingSig = ui.NewSignal(false)
	a.themeKeySig = ui.NewSignal(a.themeKey())
	a.settingsSecSig = ui.NewSignal(a.State.SettingsSection)
	a.settingsRevSig = ui.NewSignal(0)
	a.feedbackIncludeDiag = true
	a.feedbackTitleSig = ui.NewSignal("")
	a.feedbackBodySig = ui.NewSignal("")
	a.widgetLibCatSig = ui.NewSignal(WidgetCatAll)
	a.widgetLibRevSig = ui.NewSignal(0)
	a.widgetVariantIdx = map[string]int{}
	a.drawerScroll = ui.NewScrollState()
	a.settingsScroll = map[string]*ui.ScrollState{
		SettingsSectionGrid:       ui.NewScrollState(),
		SettingsSectionWindow:     ui.NewScrollState(),
		SettingsSectionBars:       ui.NewScrollState(),
		SettingsSectionWeather:    ui.NewScrollState(),
		SettingsSectionAppearance: ui.NewScrollState(),
		SettingsSectionPlugins:    ui.NewScrollState(),
		SettingsSectionUpdates:    ui.NewScrollState(),
	}
	a.sliderSigs = map[string]*ui.Signal[float64]{}
	a.syncSliderSigs()
}

func (a *App) settingsScrollState(sec string) *ui.ScrollState {
	if a.settingsScroll == nil {
		a.settingsScroll = map[string]*ui.ScrollState{}
	}
	st, ok := a.settingsScroll[sec]
	if !ok {
		st = ui.NewScrollState()
		a.settingsScroll[sec] = st
	}
	return st
}

func (a *App) sliderSig(key string, initial float64) *ui.Signal[float64] {
	if a.sliderSigs == nil {
		a.sliderSigs = map[string]*ui.Signal[float64]{}
	}
	sig, ok := a.sliderSigs[key]
	if !ok {
		sig = ui.NewSignal(initial)
		a.sliderSigs[key] = sig
	}
	return sig
}

// slotConfigSig returns a per-slot reactive version signal so editing one widget
// (e.g. typing in a Markdown note or changing a weather city) NEVER invalidates
// or re-animates any other widget, the status bar, or the Dock.
func (a *App) slotConfigSig(slotID string) *ui.Signal[int] {
	if a.slotConfigSigs == nil {
		a.slotConfigSigs = map[string]*ui.Signal[int]{}
	}
	sig, ok := a.slotConfigSigs[slotID]
	if !ok {
		sig = ui.NewSignal(0)
		a.slotConfigSigs[slotID] = sig
	}
	return sig
}

func (a *App) bumpSlotConfig(slotID string) {
	if slotID == "" {
		return
	}
	sig := a.slotConfigSig(slotID)
	sig.Set(sig.Peek() + 1)
}

func setSliderIfDiff(sig *ui.Signal[float64], v float64) {
	if sig != nil && sig.Peek() != v {
		sig.Set(v)
	}
}

func (a *App) syncSliderSigs() {
	if a.sliderSigs == nil {
		return
	}
	cfg := a.State.Grid.Normalized()
	setSliderIfDiff(a.sliderSig("density", float64(cfg.Density)), float64(cfg.Density))
	setSliderIfDiff(a.sliderSig("gap", float64(cfg.Gap)), float64(cfg.Gap))
	setSliderIfDiff(a.sliderSig("padX", float64(cfg.PaddingX)), float64(cfg.PaddingX))
	setSliderIfDiff(a.sliderSig("padY", float64(cfg.PaddingY)), float64(cfg.PaddingY))
	setSliderIfDiff(a.sliderSig("wpBlur", float64(a.State.WallpaperBlur)), float64(a.State.WallpaperBlur))
	setSliderIfDiff(a.sliderSig("wpDim", float64(int(float64(a.State.WallpaperDim)*100+0.5))), float64(int(float64(a.State.WallpaperDim)*100+0.5)))
	setSliderIfDiff(a.sliderSig("dockSize", float64(a.State.DockHeight())), float64(a.State.DockHeight()))
	setSliderIfDiff(a.sliderSig("statusBarH", float64(a.State.StatusBarHeight())), float64(a.State.StatusBarHeight()))
	setSliderIfDiff(a.sliderSig("fontSize", float64(tinadecui.ClampBodyFont(a.State.BodyFontSize))), float64(tinadecui.ClampBodyFont(a.State.BodyFontSize)))
	if sel := a.State.SelectedSlot(); sel != nil {
		setSliderIfDiff(a.sliderSig("slotCol", float64(sel.Col+1)), float64(sel.Col+1))
		setSliderIfDiff(a.sliderSig("slotRow", float64(sel.Row+1)), float64(sel.Row+1))
		setSliderIfDiff(a.sliderSig("slotColSpan", float64(sel.ColSpan)), float64(sel.ColSpan))
		setSliderIfDiff(a.sliderSig("slotRowSpan", float64(sel.RowSpan)), float64(sel.RowSpan))
	}
}

func (a *App) applyLanguage(pref string) {
	norm := i18n.NormalizePreference(pref)
	a.State.Language = norm
	sysLoc := mygo.App.Locale()
	resolved := i18n.Resolve(norm, sysLoc)
	i18n.SetActive(resolved)
	if norm == i18n.LangAuto {
		mygo.App.SetLocale("")
	} else {
		mygo.App.SetLocale(resolved)
	}
}

func (a *App) themeKey() string {
	return fmt.Sprintf("%v|%s|%s|%s|%.2f|%s|%v|%s",
		a.State.DarkMode,
		a.State.LogoStyle,
		a.State.EffectiveVibrancy(),
		a.State.SurfaceMaterial,
		tinadecui.ClampBodyFont(a.State.BodyFontSize),
		a.State.WindowMode,
		a.State.AlwaysOnTop,
		i18n.Active(),
	)
}

// selectSlotLive updates selection WITHOUT rebuilding desktop slot nodes.
func (a *App) cancelPopoverTimer() {
	if a.cancelSelectedPopover != nil {
		a.cancelSelectedPopover()
		a.cancelSelectedPopover = nil
	}
}

// hideSelectedPopover immediately dismisses the floating delete/action bubble.
func (a *App) hideSelectedPopover() {
	a.cancelPopoverTimer()
	if a.selectedPopoverSig != nil && a.selectedPopoverSig.Peek() != "" {
		a.selectedPopoverSig.Set("")
	}
}

// scheduleSelectedPopover reveals the floating action bubble after a brief dwell
// when a slot is selected in Edit Mode and not being dragged.
func (a *App) scheduleSelectedPopover(c *ui.Context, id string) {
	a.cancelPopoverTimer()
	if id == "" || !a.State.EditMode || a.State.WidgetDrawerOpen || a.State.StackOverlaySlotID != "" {
		if a.selectedPopoverSig != nil && a.selectedPopoverSig.Peek() != "" {
			a.selectedPopoverSig.Set("")
		}
		return
	}
	if c == nil {
		a.selectedPopoverSig.Set(id)
		return
	}
	a.cancelSelectedPopover = c.After(260*time.Millisecond, func() {
		a.cancelSelectedPopover = nil
		if a.State.EditMode && a.State.SelectedSlotID == id && !a.State.Drag.Active() && !a.State.WidgetDrawerOpen && a.State.StackOverlaySlotID == "" {
			a.selectedPopoverSig.Set(id)
		}
	})
}

func (a *App) selectSlotLive(id string) {
	if a.State.SelectedSlotID == id {
		return
	}
	a.State.SelectSlot(id)
	a.selectedSig.Set(id)
	if id == "" {
		a.hideSelectedPopover()
	}
	a.bumpSettings()
}

func (a *App) bumpDrag() {
	a.dragSig.Set(a.dragSig.Peek() + 1)
}

func (a *App) bumpSettings() {
	a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
}

func (a *App) bumpCarousel() {
	a.carouselSig.Set(a.carouselSig.Peek() + 1)
}

func (a *App) bumpStackSwipe() {
	a.stackSwipeSig.Set(a.stackSwipeSig.Peek() + 1)
}

func (a *App) bumpFlyingCards() {
	a.flyingCardsSig.Set(a.flyingCardsSig.Peek() + 1)
}

func (a *App) bumpWeather() {
	if a.weatherRevSig != nil {
		a.weatherRevSig.Set(a.weatherRevSig.Peek() + 1)
	}
}

func (a *App) bumpWallpaper() {
	a.wallpaperSig.Set(a.wallpaperSig.Peek() + 1)
}

func (a *App) bumpDock() {
	a.dockSig.Set(a.dockSig.Peek() + 1)
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
}

func (a *App) bumpWidgetDrawer() {
	a.widgetDrawerSig.Set(a.widgetDrawerSig.Peek() + 1)
}

func (a *App) bumpWidgetPull() {
	a.widgetPullSig.Set(a.widgetPullSig.Peek() + 1)
}

// openWidgetDrawerAnimated mounts the Widget Gallery drawer tucked below the
// bottom edge and springs it upward into place above the Dock.
func (a *App) openWidgetDrawerAnimated(c *ui.Context) {
	if a.cancelDrawerClose != nil {
		a.cancelDrawerClose()
		a.cancelDrawerClose = nil
	}
	if a.cancelDrawerOpen != nil {
		a.cancelDrawerOpen()
		a.cancelDrawerOpen = nil
	}
	a.State.WidgetDrawerOpen = true
	a.State.WidgetDrawerClosing = false
	if a.State.WidgetDrawerCat == "" {
		a.State.WidgetDrawerCat = WidgetCatAll
	}
	a.State.CloseStackOverlay()
	a.State.Drag = DragState{}
	a.hideSelectedPopover()
	// Keep expanded=false on frame 0 so the sheet mounts off-screen at the bottom.
	a.widgetDrawerExpandedSig.Set(false)
	if c != nil {
		a.cancelDrawerOpen = c.After(24*time.Millisecond, func() {
			a.cancelDrawerOpen = nil
			if a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
				a.widgetDrawerExpandedSig.Set(true)
			}
		})
	}
	a.bumpWidgetDrawer()
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	if c == nil {
		a.widgetDrawerExpandedSig.Set(true)
	}
}

// closeWidgetDrawerAnimated slides the Widget Gallery drawer back down past
// the bottom edge before unmounting it.
func (a *App) closeWidgetDrawerAnimated(c *ui.Context) {
	if !a.State.WidgetDrawerOpen {
		return
	}
	if a.cancelDrawerOpen != nil {
		a.cancelDrawerOpen()
		a.cancelDrawerOpen = nil
	}
	if a.cancelDrawerClose != nil {
		a.cancelDrawerClose()
		a.cancelDrawerClose = nil
	}
	a.State.WidgetDrawerClosing = true
	a.State.CancelWidgetPull()
	a.widgetDrawerExpandedSig.Set(false)
	a.bumpWidgetPull()
	a.bumpWidgetDrawer()
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	if c != nil {
		a.cancelDrawerClose = c.After(360*time.Millisecond, func() {
			a.cancelDrawerClose = nil
			if a.State.WidgetDrawerClosing {
				a.State.WidgetDrawerOpen = false
				a.State.WidgetDrawerClosing = false
				a.bumpWidgetDrawer()
				a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
			}
		})
	} else {
		a.State.WidgetDrawerOpen = false
		a.State.WidgetDrawerClosing = false
		a.bumpWidgetDrawer()
		a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	}
}

// toggleWidgetDrawerAnimated smoothly opens or closes the bottom Widget Gallery drawer.
func (a *App) toggleWidgetDrawerAnimated(c *ui.Context) {
	if a.State.WidgetDrawerOpen && !a.State.WidgetDrawerClosing {
		a.closeWidgetDrawerAnimated(c)
	} else {
		a.openWidgetDrawerAnimated(c)
	}
}

func (a *App) clockNow() time.Time {
	if a.clockSig == nil {
		return time.Now()
	}
	return time.Unix(a.clockSig.Get(), 0)
}

func (a *App) startClockTicker(c *ui.Context) {
	if a.clockRunning {
		return
	}
	a.clockRunning = true
	stop := make(chan struct{})
	a.clockStop = stop
	go func() {
		for {
			now := time.Now()
			next := now.Truncate(time.Second).Add(time.Second)
			wait := time.Until(next)
			if wait < 50*time.Millisecond {
				wait = time.Second
			}
			timer := time.NewTimer(wait)
			select {
			case <-stop:
				timer.Stop()
				return
			case <-timer.C:
				tickNow := time.Now()
				mygo.RunOnMain(func() {
					defer func() { _ = recover() }()
					if !a.clockRunning {
						return
					}
					a.clockSig.Set(tickNow.Unix())
					a.checkAutoRotateStacks(tickNow)
				})
			}
		}
	}()
}

func (a *App) stopClockTicker() {
	a.clockRunning = false
	if a.clockStop != nil {
		close(a.clockStop)
		a.clockStop = nil
	}
	if a.cancelClockTick != nil {
		a.cancelClockTick()
		a.cancelClockTick = nil
	}
}

func (a *App) markStackRotated(slotID string, now time.Time) {
	if a.stackRotateLast == nil {
		a.stackRotateLast = map[string]time.Time{}
	}
	a.stackRotateLast[slotID] = now
}

// checkAutoRotateStacks advances any stacked slot whose AutoRotate flag is enabled
// and whose configured interval has elapsed since its last switch. Skips editing,
// dragging, open stack overlay, and active inline Markdown note editing.
func (a *App) checkAutoRotateStacks(now time.Time) int {
	if a == nil || a.State == nil || a.State.EditMode || a.State.Drag.Active() {
		return 0
	}
	if a.stackRotateLast == nil {
		a.stackRotateLast = map[string]time.Time{}
	}
	if a.stackRotateIdx == nil {
		a.stackRotateIdx = map[string]int{}
	}
	rotated := 0
	scan := func(slots []grid.Slot) {
		for _, sl := range slots {
			if !sl.AutoRotate || sl.StackCount() <= 1 {
				continue
			}
			curIdx := sl.ClampedActiveIndex()
			if a.State.StackOverlaySlotID == sl.ID {
				a.stackRotateLast[sl.ID] = now
				a.stackRotateIdx[sl.ID] = curIdx
				continue
			}
			if a.editingNoteItemID != "" && a.editingNoteItemID == sl.ActiveItem().ID {
				a.stackRotateLast[sl.ID] = now
				a.stackRotateIdx[sl.ID] = curIdx
				continue
			}
			last, seen := a.stackRotateLast[sl.ID]
			prevIdx, seenIdx := a.stackRotateIdx[sl.ID]
			if !seen || (seenIdx && prevIdx != curIdx) {
				// Seed timer on startup or reset cleanly after any manual card switch.
				a.stackRotateLast[sl.ID] = now
				a.stackRotateIdx[sl.ID] = curIdx
				continue
			}
			interval := time.Duration(sl.EffectiveRotateInterval()) * time.Second
			if now.Sub(last) < interval {
				continue
			}
			if a.State.StepStack(sl.ID, +1, true) {
				a.stackRotateLast[sl.ID] = now
				a.stackRotateIdx[sl.ID] = (curIdx + 1) % sl.StackCount()
				rotated++
			}
		}
	}
	scan(a.State.Slots)
	scan(a.State.BoardSlots)
	if rotated > 0 {
		if a.slotsRevSig != nil {
			a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
		}
		a.bumpWidgetSettings()
	}
	return rotated
}

// launchFlyingUnstack pops itemID out of slotID onto the active mode's grid and animates a
// GPU-springing flying card directly from fromRect into its newly assigned slot.
func (a *App) launchFlyingUnstack(c *ui.Context, isDesktop bool, slotID, itemID string, fromRect grid.Rect) bool {
	sl, ok := a.State.SlotByIDIn(isDesktop, slotID)
	if !ok {
		return false
	}
	idx, _, found := findStackItemIndex(sl, itemID)
	if !found {
		return false
	}
	item := sl.EffectiveItems()[idx]
	newSlot, ok := a.State.UnstackItem(slotID, idx)
	if !ok {
		a.syncAll()
		return false
	}
	cw, ch := a.State.CanvasW, a.State.CanvasH
	if c != nil {
		cw, ch = a.canvasSizeFor(c, isDesktop)
	}
	lay := a.State.Grid.ComputeLayout(cw, ch)
	r := lay.SlotRect(newSlot.Col, newSlot.Row, newSlot.ColSpan, newSlot.RowSpan)
	toRect := grid.Rect{X: r.X, Y: a.State.StatusBarHeight() + r.Y, W: r.W, H: r.H}
	flyID := fmt.Sprintf("fly-%s-%d", item.ID, time.Now().UnixNano())
	a.State.FlyingCards = append(a.State.FlyingCards, FlyingCardState{
		ID:        flyID,
		IsDesktop: isDesktop,
		Label:     item.Label,
		Kind:      item.Kind,
		ColSpan:   newSlot.ColSpan,
		RowSpan:   newSlot.RowSpan,
		Item:      item,
		From:      fromRect,
		To:        toRect,
		Radius:    a.State.SlotRadius(),
		Landed:    false,
	})
	a.bumpFlyingCards()

	if c != nil {
		c.After(24*time.Millisecond, func() {
			for i := range a.State.FlyingCards {
				if a.State.FlyingCards[i].ID == flyID {
					a.State.FlyingCards[i].Landed = true
				}
			}
			a.bumpFlyingCards()
		})
		c.After(460*time.Millisecond, func() {
			next := a.State.FlyingCards[:0]
			for _, fc := range a.State.FlyingCards {
				if fc.ID != flyID {
					next = append(next, fc)
				}
			}
			a.State.FlyingCards = next
			a.bumpFlyingCards()
		})
	} else {
		for i := range a.State.FlyingCards {
			if a.State.FlyingCards[i].ID == flyID {
				a.State.FlyingCards[i].Landed = true
			}
		}
		a.bumpFlyingCards()
	}

	if next, stillExists := a.State.SlotByIDIn(isDesktop, slotID); stillExists && !next.IsStack() {
		a.syncAll()
		a.dismissStackOverlay(c)
	} else {
		a.syncAll()
	}
	return true
}

// openStackOverlayAnimated records the exact source slot rect in the owning mode's
// live canvas coordinates and launches a seamless anchor-origin expansion spring.
func (a *App) openStackOverlayAnimated(c *ui.Context, slotID string, isDesktop bool) {
	if a.cancelOverlayClose != nil {
		a.cancelOverlayClose()
		a.cancelOverlayClose = nil
	}
	if a.cancelOverlayExpand != nil {
		a.cancelOverlayExpand()
		a.cancelOverlayExpand = nil
	}
	var ok bool
	if c != nil {
		cw, ch := a.canvasSizeFor(c, isDesktop)
		ok = a.State.OpenStackOverlayIn(isDesktop, slotID, cw, ch)
	} else {
		_, _, ownerDesktop := a.State.slotPtrAndSlice(slotID)
		ok = a.State.OpenStackOverlayIn(ownerDesktop, slotID, a.State.CanvasW, a.State.CanvasH)
	}
	if !ok {
		return
	}
	// Arm the delayed expand timer BEFORE calling syncAll() so syncAll sees
	// cancelOverlayExpand != nil and keeps stackExpandedSig=false for the first
	// rendered frame (eliminating the open pop/flash).
	a.stackExpandedSig.Set(false)
	if c != nil {
		a.cancelOverlayExpand = c.After(32*time.Millisecond, func() {
			a.cancelOverlayExpand = nil
			if a.State.StackOverlaySlotID == slotID && !a.State.StackOverlayClosing {
				a.stackExpandedSig.Set(true)
			}
		})
	}
	a.syncAll()
	if c == nil {
		a.stackExpandedSig.Set(true)
	}
}

// dismissStackOverlay smoothly tucks every card back into its desktop grid slot
// before unmounting the overlay.
func (a *App) dismissStackOverlay(c *ui.Context) {
	if a.State.StackOverlaySlotID == "" {
		return
	}
	if a.cancelOverlayExpand != nil {
		a.cancelOverlayExpand()
		a.cancelOverlayExpand = nil
	}
	if a.cancelOverlayClose != nil {
		a.cancelOverlayClose()
		a.cancelOverlayClose = nil
	}
	a.State.StackOverlayClosing = true
	a.State.CarouselDragging = false
	a.State.CarouselDragDX = 0
	a.State.CarouselDragVel = 0
	a.stackExpandedSig.Set(false)
	a.bumpCarousel()
	if c != nil {
		a.cancelOverlayClose = c.After(290*time.Millisecond, func() {
			a.cancelOverlayClose = nil
			if a.State.StackOverlayClosing {
				a.State.CloseStackOverlay()
				a.syncAll()
			}
		})
	} else {
		a.State.CloseStackOverlay()
		a.syncAll()
	}
}

func (a *App) allowWheelFlip(key string) bool {
	now := time.Now()
	if prev, ok := a.lastWheelAt[key]; ok && now.Sub(prev) < 150*time.Millisecond {
		return false
	}
	a.lastWheelAt[key] = now
	return true
}

// syncAll propagates structural/theme/grid/stack changes to both windows.
func (a *App) syncAll() {
	a.themeKeySig.Set(a.themeKey())
	a.selectedSig.Set(a.State.SelectedSlotID)
	if !a.State.EditMode || a.State.SelectedSlotID == "" || a.State.WidgetDrawerOpen || a.State.StackOverlaySlotID != "" {
		a.hideSelectedPopover()
	} else if a.selectedPopoverSig.Peek() != "" && a.selectedPopoverSig.Peek() != a.State.SelectedSlotID {
		a.hideSelectedPopover()
	}
	a.stackOverlaySig.Set(a.State.StackOverlaySlotID)
	if a.State.StackOverlaySlotID == "" {
		a.stackExpandedSig.Set(false)
	} else if !a.State.StackOverlayClosing && a.cancelOverlayExpand == nil {
		a.stackExpandedSig.Set(true)
	}
	if !a.State.WidgetDrawerOpen {
		a.widgetDrawerExpandedSig.Set(false)
	} else if !a.State.WidgetDrawerClosing && a.cancelDrawerOpen == nil {
		a.widgetDrawerExpandedSig.Set(true)
	}
	a.syncSlotIDsIfChanged()
	a.syncSliderSigs()
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	a.dragSig.Set(a.dragSig.Peek() + 1)
	a.carouselSig.Set(a.carouselSig.Peek() + 1)
	a.settingsSecSig.Set(a.State.SettingsSection)
	a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
	if a.desktopOpenSig != nil {
		a.desktopOpenSig.Set(a.DesktopOpen())
	}
	if a.boardLayerSig != nil {
		a.boardLayerSig.Set(a.State.BoardLayer)
	}
	if a.pageSig != nil {
		a.pageSig.Set(a.State.ActivePage())
	}
	if a.pageCountSig != nil {
		a.pageCountSig.Set(max(1, a.State.DesktopPageCount))
	}
	a.applyBoardInteractivity()
	a.rebuildTrayMenu()
}

// applyBoardInteractivity locks Board Mode OS edge resizing while in Browse Mode
// and unlocks it cleanly whenever Edit Mode is active.
func (a *App) applyBoardInteractivity() {
	if !a.BoardOpen() {
		return
	}
	a.win.SetResizable(a.State.EditMode)
	if !a.State.EditMode {
		a.cancelBoardResizeAnim()
		if a.boardMovingSig != nil && a.boardMovingSig.Peek() {
			a.boardMovingSig.Set(false)
		}
		if a.boardAdjustSig != nil && a.boardAdjustSig.Peek() {
			a.boardAdjustSig.Set(false)
		}
	}
}

// BoardOpen reports whether the independent frameless Board Mode window is open.
func (a *App) BoardOpen() bool {
	return a.win != nil && !a.win.IsDestroyed()
}

// DesktopOpen reports whether the independent fullscreen Desktop Mode window is open.
func (a *App) DesktopOpen() bool {
	return a.desktopWin != nil && !a.desktopWin.IsDestroyed()
}

func (a *App) closeAuxWindowsIfNoModeOpen() {
	if a.BoardOpen() || a.DesktopOpen() {
		return
	}
	a.stopClockTicker()
	a.closeWallpaperPlayer()
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Close()
	}
	if a.widgetSettingsWin != nil && !a.widgetSettingsWin.IsDestroyed() {
		a.widgetSettingsWin.Close()
	}
	if a.widgetLibWin != nil && !a.widgetLibWin.IsDestroyed() {
		a.widgetLibWin.Close()
	}
}

// OpenBoardMode opens the independent frameless Board Mode window (no OS caption buttons).
// Users move it by long-pressing the bottom Dock bar and can pin it bottom / normal / top.
func (a *App) OpenBoardMode() {
	if a.BoardOpen() {
		a.restoreAndFocusWindow(a.win)
		return
	}
	initX, initY, initW, initH, hasPos, recovered := resolveBoardInitialBounds(a.State.BoardBounds, mygo.Screen.Displays())
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:             appTitle + " · 看板",
		Width:             initW,
		Height:            initH,
		MinWidth:          minBoardWidth,
		MinHeight:         minBoardHeight,
		DisableResize:     !a.State.EditMode,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		// Create with a non-empty Vibrancy so Windows enables WS_EX_NOREDIRECTIONBITMAP
		// at HWND creation time; applyWindowAppearance() then switches live to opaque/acrylic/mica.
		Vibrancy:        mygo.VibrancyMica,
		BackgroundColor: "light-dark(#f4f4f5, #09090b)",
		Content:         ui.View(a.BoardView),
	})
	if hasPos {
		w.SetBounds(mygo.Rectangle{X: initX, Y: initY, Width: initW, Height: initH})
	} else {
		w.Center()
	}
	a.win = w
	if recovered {
		a.captureBoardBoundsNow()
		a.State.SaveLayout()
	}
	w.OnResize(func() {
		a.markBoardResizing()
		a.scheduleSaveBoardBounds()
	})
	w.OnMove(func() {
		a.scheduleSaveBoardBounds()
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if resolveCloseAction(a.State.CloseToMinimize, a.quitting, e.Quitting) {
			e.PreventDefault()
			a.minimizeModeWindow(w)
		}
	})
	w.OnMinimize(func() {
		a.cancelBoardBoundsSaveTimer()
		w.SetSkipTaskbar(false)
		a.rebuildTrayMenu()
	})
	w.OnRestore(func() {
		a.ensureBoardWindowOnScreen(w)
		a.applyTaskbarVisibility()
		a.rebuildTrayMenu()
	})
	a.applyWindowAppearance()
	a.applyTaskbarVisibility()
	w.OnClosed(func() {
		a.cancelBoardResizeAnim()
		a.cancelBoardBoundsSaveTimer()
		a.State.SaveLayout()
		if a.win == w {
			a.win = nil
		}
		a.applyTaskbarVisibility()
		a.closeAuxWindowsIfNoModeOpen()
	})
	a.syncAll()
}

// CloseBoardMode closes the Board Mode window without closing Desktop Mode if it is open.
func (a *App) CloseBoardMode() {
	if a.BoardOpen() {
		a.captureBoardBoundsNow()
		a.State.SaveLayout()
		a.win.Close()
	}
}

// OpenDesktopMode opens the independent fullscreen Desktop Mode window alongside Board Mode.
func (a *App) OpenDesktopMode() {
	if a.DesktopOpen() {
		a.restoreAndFocusWindow(a.desktopWin)
		a.desktopWin.SetFullScreen(true)
		applyDesktopFullscreenCover(a.desktopWin, true)
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:             appTitle + " · 桌面",
		Width:             1320,
		Height:            840,
		MinWidth:          860,
		MinHeight:         560,
		FullScreen:        true,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		Vibrancy:          mygo.VibrancyNone,
		BackgroundColor:   "light-dark(#f4f4f5, #09090b)",
		Content:           ui.View(a.DesktopView),
	})
	a.desktopWin = w
	w.SetFullScreen(true)
	w.OnClose(func(e *mygo.CloseEvent) {
		if resolveCloseAction(a.State.CloseToMinimize, a.quitting, e.Quitting) {
			e.PreventDefault()
			a.minimizeModeWindow(w)
		}
	})
	w.OnMinimize(func() {
		if a.BoardOpen() {
			w.SetSkipTaskbar(true)
		} else {
			w.SetSkipTaskbar(false)
		}
		a.rebuildTrayMenu()
	})
	w.OnRestore(func() {
		w.SetFullScreen(true)
		a.applyTaskbarVisibility()
		applyDesktopFullscreenCover(w, true)
		a.rebuildTrayMenu()
	})
	w.OnFocus(func() {
		if !w.IsMinimized() && w.IsFullScreen() {
			setDesktopFullscreenMark(w.NativeHandle(), true)
		}
	})
	a.applyWindowAppearance()
	a.applyTaskbarVisibility()
	w.Show()
	w.Focus()
	applyDesktopFullscreenCover(w, true)
	w.OnClosed(func() {
		applyDesktopFullscreenCover(w, false)
		if a.desktopWin == w {
			a.desktopWin = nil
		}
		if a.desktopOpenSig != nil {
			a.desktopOpenSig.Set(false)
		}
		a.applyTaskbarVisibility()
		a.closeAuxWindowsIfNoModeOpen()
		a.syncAll()
	})
	if a.desktopOpenSig != nil {
		a.desktopOpenSig.Set(true)
	}
	a.syncAll()
}

// CloseDesktopMode closes the fullscreen Desktop Mode window without killing Board Mode.
func (a *App) CloseDesktopMode() {
	if a.DesktopOpen() {
		a.desktopWin.Close()
	}
}

// ToggleDesktopMode opens or closes the independent fullscreen Desktop Mode window.
func (a *App) ToggleDesktopMode() {
	if a.DesktopOpen() {
		a.CloseDesktopMode()
	} else {
		a.OpenDesktopMode()
	}
}

func (a *App) applyBoardLayer() {
	if !a.BoardOpen() {
		return
	}
	applyNativeBoardLayer(a.win, a.State.BoardLayer)
	if a.boardLayerSig != nil {
		a.boardLayerSig.Set(a.State.BoardLayer)
	}
	if a.pageSig != nil {
		a.pageSig.Set(a.State.ActivePage())
	}
	if a.pageCountSig != nil {
		a.pageCountSig.Set(max(1, a.State.DesktopPageCount))
	}
	a.applyBoardInteractivity()
	a.rebuildTrayMenu()
}

// syncGridLive updates the desktop grid canvas and settings readouts without
// rebuilding sliders or resetting scroll position during continuous slider drags.
func (a *App) syncGridLive() {
	a.syncSlotIDsIfChanged()
	a.syncSliderSigs()
	a.slotsRevSig.Set(a.slotsRevSig.Peek() + 1)
	a.dragSig.Set(a.dragSig.Peek() + 1)
	a.settingsRevSig.Set(a.settingsRevSig.Peek() + 1)
}

func (a *App) syncSlotIDsIfChanged() {
	sameSlice := func(a1, b1 []string) bool {
		if len(a1) != len(b1) {
			return false
		}
		for i := range a1 {
			if a1[i] != b1[i] {
				return false
			}
		}
		return true
	}
	nextDesk := a.State.SlotIDsFor(true)
	if !sameSlice(nextDesk, a.slotIDs) {
		a.slotIDs = nextDesk
		a.slotIDsVerSig.Set(a.slotIDsVerSig.Peek() + 1)
	}
	nextBoard := a.State.SlotIDsFor(false)
	if !sameSlice(nextBoard, a.boardSlotIDs) {
		a.boardSlotIDs = nextBoard
		a.boardSlotIDsVerSig.Set(a.boardSlotIDsVerSig.Peek() + 1)
	}
}

func (a *App) applyWindowAppearance() {
	src := mygo.ThemeLight
	if a.State.DarkMode {
		src = mygo.ThemeDark
	}
	boardVib := mygoVibrancyFor(a.State.Vibrancy)
	mygo.Theme.SetSource(src)
	if a.BoardOpen() {
		a.win.SetVibrancy(boardVib)
		a.win.SetWindowButtonsTheme(src)
		a.applyBoardLayer()
	}
	if a.DesktopOpen() {
		a.desktopWin.SetVibrancy(mygo.VibrancyNone)
		a.desktopWin.SetWindowButtonsTheme(src)
		a.desktopWin.SetAlwaysOnTop(false)
		setWindowDisableEdgeGestures(a.desktopWin.NativeHandle(), a.State.BlockWinGestures)
	}
	auxTop := a.DesktopOpen() || (a.BoardOpen() && a.State.BoardLayer == BoardLayerTop)
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.SetVibrancy(boardVib)
		a.settingsWin.SetWindowButtonsTheme(src)
		a.settingsWin.SetAlwaysOnTop(auxTop)
	}
	if a.widgetSettingsWin != nil && !a.widgetSettingsWin.IsDestroyed() {
		a.widgetSettingsWin.SetVibrancy(boardVib)
		a.widgetSettingsWin.SetWindowButtonsTheme(src)
		a.widgetSettingsWin.SetAlwaysOnTop(auxTop)
	}
	if a.widgetLibWin != nil && !a.widgetLibWin.IsDestroyed() {
		a.widgetLibWin.SetVibrancy(boardVib)
		a.widgetLibWin.SetWindowButtonsTheme(src)
		a.widgetLibWin.SetAlwaysOnTop(auxTop)
	}
	if a.oobeWin != nil && !a.oobeWin.IsDestroyed() {
		a.oobeWin.SetVibrancy(boardVib)
		a.oobeWin.SetWindowButtonsTheme(src)
	}
	for _, wbw := range a.wbWindows {
		if wbw != nil && !wbw.IsDestroyed() {
			wbw.SetVibrancy(boardVib)
			wbw.SetWindowButtonsTheme(src)
		}
	}
	for _, st := range a.pluginWindows {
		if st.win != nil && !st.win.IsDestroyed() {
			st.win.SetVibrancy(boardVib)
			st.win.SetWindowButtonsTheme(src)
			st.win.SetAlwaysOnTop(auxTop)
		}
	}
}

// Run loads any persisted grid layout, launches the frameless Board Mode window, and enters the event loop.
func (a *App) Run() error {
	a.State.SetCanvasSize(1320, 840-a.State.StatusBarHeight()-a.State.DockReserveHeight())
	_ = a.State.EnableDefaultPersistence()
	mygo.Updater.SetSource(newS3UpdateSource())
	mygo.Updater.SetPrereleases(a.State.ReceivePrereleases)
	// Immediately synchronize reactive slotIDs, slotsRev, theme, vibrancy, and logo
	// BEFORE creating the window so frame 0 renders the user's real saved board
	// instantly with zero default-template flash or stall.
	a.syncAll()
	mygo.App.SetLanguages(i18n.LangZhHans, i18n.LangZhHant, i18n.LangEn, i18n.LangJa)
	a.applyLanguage(a.State.Language)
	if a.State.DarkMode {
		mygo.Theme.SetSource(mygo.ThemeDark)
	} else {
		mygo.Theme.SetSource(mygo.ThemeLight)
	}

	mygo.App.OnReady(func() {
		_ = mygo.App.Dock.SetIcon(resources.IconPNG)
		a.InitPlugins()
		a.InitTray()
		if !a.State.OOBECompleted {
			a.OpenOOBEWindow()
			return
		}
		if mygo.App.WasOpenedAtLogin() && a.State.AutoStartMode == "desktop" {
			a.OpenBoardMode()
			a.OpenDesktopMode()
			return
		}
		a.OpenBoardMode()
	})
	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		a.quitting = true
	})
	err := mygo.App.Run()
	a.DestroyTray()
	a.stopClockTicker()
	if a.Plugins != nil {
		a.Plugins.CloseAll()
	}
	return err
}

// View renders the Board Mode component board canvas (default view used by tests).
func (a *App) View() {
	a.BoardView()
}

// BoardView renders the frameless Board Mode window (vibrant backdrop, Dock long-press move).
func (a *App) BoardView() {
	a.renderModeView(false)
}

// DesktopView renders the independent fullscreen Desktop Mode window (opaque custom wallpaper).
func (a *App) DesktopView() {
	a.renderModeView(true)
}

func (a *App) renderModeView(isDesktop bool) {
	a.ensureSignals()
	c := ui.Current()
	a.startClockTicker(c)

	ui.Effect(func() {
		_ = a.slotsRevSig.Get()
		if a.State.ToastMessage != "" {
			c.Toast(a.State.ToastMessage)
			a.State.ToastMessage = ""
		}
	})
	// Place toasts cleanly below the top notification bar so they never cover either bar or Dock buttons.
	ui.ToastViewport(func(v ui.Element) {
		v.Style(s.Of(s.AlignSelf(s.Center), s.Margin(max(float32(12), a.State.StatusBarHeight()+6), 0, 0, 0)))
	})

	ui.DynamicOn(func() string {
		return fmt.Sprintf("%s|%v|%v", a.themeKeySig.Get(), c.Vibrancy().Get(), isDesktop)
	}, func(string) {
		vibrant := !isDesktop && c.Vibrancy().Peek() && a.State.Vibrancy != VibrancyOpaque
		tok := a.State.Tokens(vibrant)
		tinadecui.ApplyTheme(c, tok)
		if vibrant {
			c.Root().Style(s.Background(s.Transparent))
		} else {
			c.Root().Style(s.Background(tok.Canvas))
		}
		a.renderDesktopShell(c, vibrant, isDesktop)
	})
}

func mygoVibrancyFor(mode VibrancyMode) mygo.Vibrancy {
	switch mode {
	case VibrancyAcrylic:
		if runtime.GOOS == "darwin" {
			return mygo.VibrancySidebar
		}
		return mygo.VibrancyAcrylic
	case VibrancyMica:
		if runtime.GOOS == "darwin" {
			return mygo.VibrancyUnderWindow
		}
		return mygo.VibrancyMica
	default:
		return mygo.VibrancyNone
	}
}
