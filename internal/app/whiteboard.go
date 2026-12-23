package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

var iconWhiteboard = tinadecui.ParseIcon(
	`<path d="M12 20h9"/>` +
		`<path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/>`,
)

type wbSwatch struct {
	id  string
	hex string
	col ink.Color
}

func wbSwatches(_ bool) []wbSwatch {
	return []wbSwatch{
		{id: "black", hex: "#18181b", col: ink.Color{R: 24, G: 24, B: 27, A: 255}},
		{id: "white", hex: "#f4f4f5", col: ink.Color{R: 244, G: 244, B: 245, A: 255}},
		{id: "blue", hex: "#2563eb", col: ink.Color{R: 37, G: 99, B: 235, A: 255}},
		{id: "emerald", hex: "#10b981", col: ink.Color{R: 16, G: 185, B: 129, A: 255}},
		{id: "red", hex: "#ef4444", col: ink.Color{R: 239, G: 68, B: 68, A: 255}},
		{id: "amber", hex: "#f59e0b", col: ink.Color{R: 245, G: 158, B: 11, A: 255}},
	}
}

func wbSwatchByID(id string) wbSwatch {
	sws := wbSwatches(false)
	for _, sw := range sws {
		if sw.id == id {
			return sw
		}
	}
	return sws[0]
}

// whiteboardRunOnMain marshals editor/signal access back onto the UI thread.
// Replaced only in tests to deterministically pump queued main-thread work.
var whiteboardRunOnMain = mygo.RunOnMain

type whiteboardEntry struct {
	itemID     string
	editor     *ink.Editor
	revSig     *ui.Signal[int]
	penColorID string
	hlColorID  string
	unsub      func()
	mu         sync.Mutex
	saveTimer  *time.Timer
	writeMu    sync.Mutex
	dirtySeq   uint64
	savedSeq   uint64
}

func (e *whiteboardEntry) activeColorID(tool ink.Tool) string {
	if tool == ink.HighlighterTool {
		return e.hlColorID
	}
	return e.penColorID
}

func safeWhiteboardFile(id string) string {
	var b strings.Builder
	for i := 0; i < len(id); i++ {
		ch := id[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	res := b.String()
	if res == "" {
		return "default"
	}
	return res
}

func (a *App) whiteboardPath(itemID string) string {
	if a.State == nil || a.State.layoutPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.State.layoutPath), "whiteboards", safeWhiteboardFile(itemID)+".myinkgo")
}

func (a *App) loadWhiteboardSnapshot(itemID string) ink.Snapshot {
	p := a.whiteboardPath(itemID)
	if p == "" {
		return ink.Snapshot{}
	}
	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 {
		return ink.Snapshot{}
	}
	snap, err := ink.Decode(bytes.NewReader(data), ink.DecodeOptions{})
	if err != nil {
		return ink.Snapshot{}
	}
	return snap
}

func writeWhiteboardAtomic(p string, snap ink.Snapshot) error {
	var buf bytes.Buffer
	if err := ink.Encode(&buf, snap); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (a *App) markWhiteboardSavedOnMain(entry *whiteboardEntry, seq uint64) {
	if entry.editor == nil {
		return
	}
	entry.mu.Lock()
	if seq > entry.savedSeq {
		entry.savedSeq = seq
	}
	latest := entry.dirtySeq
	entry.mu.Unlock()
	if latest == seq && !entry.editor.Active() {
		entry.editor.MarkSaved()
	}
}

// saveWhiteboardNow captures and persists the whiteboard synchronously.
// Must be called on the UI thread (myinkgo Editor and ui.Signal are single-owner).
func (a *App) saveWhiteboardNow(entry *whiteboardEntry) {
	p := a.whiteboardPath(entry.itemID)
	if p == "" || entry.editor == nil {
		return
	}
	entry.mu.Lock()
	if entry.saveTimer != nil {
		entry.saveTimer.Stop()
		entry.saveTimer = nil
	}
	seq := entry.dirtySeq
	entry.mu.Unlock()

	snap := entry.editor.Snapshot()
	entry.writeMu.Lock()
	err := writeWhiteboardAtomic(p, snap)
	entry.writeMu.Unlock()
	if err == nil {
		a.markWhiteboardSavedOnMain(entry, seq)
	}
}

// saveWhiteboardFromMain snapshots on the UI thread, writes the file off-thread,
// and calls MarkSaved back on the UI thread so ui.Signal never races ui.frame.
// Must be called on the UI thread.
func (a *App) saveWhiteboardFromMain(entry *whiteboardEntry) {
	p := a.whiteboardPath(entry.itemID)
	if p == "" || entry.editor == nil {
		return
	}
	entry.mu.Lock()
	if entry.saveTimer != nil {
		entry.saveTimer.Stop()
		entry.saveTimer = nil
	}
	seq := entry.dirtySeq
	alreadySaved := seq == entry.savedSeq
	entry.mu.Unlock()
	if alreadySaved {
		return
	}

	snap := entry.editor.Snapshot()
	go func() {
		entry.writeMu.Lock()
		err := writeWhiteboardAtomic(p, snap)
		entry.writeMu.Unlock()
		if err != nil {
			return
		}
		whiteboardRunOnMain(func() {
			a.markWhiteboardSavedOnMain(entry, seq)
		})
	}()
}

func (a *App) scheduleWhiteboardSave(entry *whiteboardEntry) {
	if a.whiteboardPath(entry.itemID) == "" {
		return
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	entry.dirtySeq++
	if entry.saveTimer != nil {
		entry.saveTimer.Stop()
	}
	entry.saveTimer = time.AfterFunc(250*time.Millisecond, func() {
		whiteboardRunOnMain(func() {
			a.saveWhiteboardFromMain(entry)
		})
	})
}

func (a *App) ensureWhiteboard(item grid.StackItem, dark bool) *whiteboardEntry {
	if a.wbEntries == nil {
		a.wbEntries = map[string]*whiteboardEntry{}
	}
	key := item.ID
	if key == "" {
		key = "__preview__"
	}
	if entry, ok := a.wbEntries[key]; ok {
		return entry
	}
	snap := ink.Snapshot{}
	if item.ID != "" {
		snap = a.loadWhiteboardSnapshot(item.ID)
	}
	finger := item.ConfigBool("fingerDraw", true)
	smooth := ink.SmoothingNatural
	if item.ConfigString("smoothing", "natural") == "off" {
		smooth = ink.SmoothingOff
	}
	ed, err := ink.NewEditor(snap, ink.EditorOptions{
		FingerDrawing:  finger,
		EraserRadius:   14,
		EraserBehavior: ink.SpeedEraser,
	})
	if err != nil {
		ed, _ = ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{FingerDrawing: true})
	}
	penColorID := "black"
	if dark {
		penColorID = "white"
	}
	hlColorID := "amber"

	pen := ink.DefaultPen()
	pen.Color = wbSwatchByID(penColorID).col
	pen.Width = 4.2
	pen.Smoothing = smooth
	_ = ed.SetBrush(pen)

	hl := ink.DefaultHighlighter()
	hlCol := wbSwatchByID(hlColorID).col
	hl.Color = ink.Color{R: hlCol.R, G: hlCol.G, B: hlCol.B, A: 100}
	hl.Smoothing = smooth
	_ = ed.SetBrush(hl)

	_ = ed.SetTool(ink.PenTool)

	entry := &whiteboardEntry{
		itemID:     key,
		editor:     ed,
		revSig:     ui.NewSignal(0),
		penColorID: penColorID,
		hlColorID:  hlColorID,
	}
	entry.unsub = ed.Observe(func(u ink.Update) {
		if u.State || u.Dry || u.Reset {
			entry.revSig.Set(entry.revSig.Peek() + 1)
		}
		if u.Dry && !ed.Active() && item.ID != "" {
			a.scheduleWhiteboardSave(entry)
		}
	})
	a.wbEntries[key] = entry
	return entry
}

func (a *App) applyWhiteboardColor(entry *whiteboardEntry, sw wbSwatch) {
	curTool := entry.editor.Tool()
	if curTool == ink.HighlighterTool {
		entry.hlColorID = sw.id
		hl := ink.DefaultHighlighter()
		hl.Color = ink.Color{R: sw.col.R, G: sw.col.G, B: sw.col.B, A: 100}
		hl.Smoothing = entry.editor.Brush().Smoothing
		_ = entry.editor.SetBrush(hl)
	} else {
		entry.penColorID = sw.id
		pen := entry.editor.Brush()
		if pen.Kind != ink.Pen {
			pen = ink.DefaultPen()
		}
		pen.Color = sw.col
		_ = entry.editor.SetBrush(pen)
		_ = entry.editor.SetTool(ink.PenTool)
	}
	entry.revSig.Set(entry.revSig.Peek() + 1)
}

func renderWhiteboardPaper(t tinadecui.Tokens, bgStyle string) ui.Element {
	paper := ui.Box().
		IgnoreInput(true).
		Style(s.Of(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
		))
	if bgStyle == "" || bgStyle == "plain" {
		return paper
	}
	paper.Draw(func(p *ui.Painter, r ui.Rect) {
		col := t.TextMuted.Alpha(0.30)
		if t.Dark {
			col = s.RGBA(255, 255, 255, 0.14)
		}
		switch bgStyle {
		case "dots":
			step := float32(22)
			for y := r.Y + 14; y < r.Y+r.H-8; y += step {
				for x := r.X + 14; x < r.X+r.W-8; x += step {
					p.Fill(ui.Rect{X: x, Y: y, W: 1.9, H: 1.9}, col, 1)
				}
			}
		case "grid":
			step := float32(24)
			for y := r.Y + step; y < r.Y+r.H; y += step {
				p.Line(r.X, y, r.X+r.W, y, 0.8, col.Alpha(0.55))
			}
			for x := r.X + step; x < r.X+r.W; x += step {
				p.Line(x, r.Y, x, r.Y+r.H, 0.8, col.Alpha(0.55))
			}
		case "lines":
			step := float32(26)
			for y := r.Y + 28; y < r.Y+r.H-8; y += step {
				p.Line(r.X+12, y, r.X+r.W-12, y, 0.9, col.Alpha(0.65))
			}
		}
	})
	return paper
}

func (a *App) renderWhiteboardToolbar(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, entry *whiteboardEntry, compact bool, inPopout bool) {
	ui.DynamicOn(entry.revSig.Get, func(int) {
		state := entry.editor.State()
		barBG := t.Panel.Alpha(0.90)
		if t.Dark {
			barBG = s.RGBA(28, 28, 32, 0.92)
		}

		toolBtn := func(icon *ui.SVG, tip string, active bool, fn func()) {
			bg := s.Transparent
			fg := t.TextSecondary
			if active {
				bg = t.TextPrimary
				fg = t.Panel
			}
			btn := ui.Box().
				Style(s.Of(
					s.Size(26),
					s.Radius(7),
					s.Background(bg),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
				)).
				OnClick(fn)
			btn.Children(func() {
				ui.Icon(icon).Style(s.Of(s.Size(13.5), s.TextColor(fg)))
			})
			_ = tip
		}

		ui.Row().
			Style(s.Of(
				s.Align(s.Center),
				s.Gap(4),
				s.Padding(4, 6),
				s.Radius(11),
				s.Background(barBG),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault.Alpha(0.55)),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.08)}),
			)).
			Children(func() {
				toolBtn(iconWhiteboard, i18n.T("wb.tool.pen"), state.Tool == ink.PenTool, func() {
					_ = entry.editor.SetTool(ink.PenTool)
					entry.revSig.Set(entry.revSig.Peek() + 1)
				})
				toolBtn(iconPluginHighlighter, i18n.T("wb.tool.highlighter"), state.Tool == ink.HighlighterTool, func() {
					_ = entry.editor.SetTool(ink.HighlighterTool)
					entry.revSig.Set(entry.revSig.Peek() + 1)
				})
				toolBtn(iconPluginEraser, i18n.T("wb.tool.eraser"), state.Tool == ink.PartialEraserTool, func() {
					_ = entry.editor.SetTool(ink.PartialEraserTool)
					entry.revSig.Set(entry.revSig.Peek() + 1)
				})
				toolBtn(tinadecui.IconCompass, i18n.T("wb.tool.pan"), state.Tool == ink.PanTool, func() {
					_ = entry.editor.SetTool(ink.PanTool)
					entry.revSig.Set(entry.revSig.Peek() + 1)
				})

				if !compact {
					ui.Box().Style(s.Of(s.Width(1), s.Height(14), s.Margin(0, 2), s.Background(t.BorderDefault.Alpha(0.45))))
					activeColorID := entry.activeColorID(state.Tool)
					for _, sw := range wbSwatches(t.Dark) {
						swOpt := sw
						active := activeColorID == swOpt.id && (state.Tool == ink.PenTool || state.Tool == ink.HighlighterTool)
						ringCol := s.Transparent
						if active {
							ringCol = t.TextPrimary
						}
						dotBorder := s.Transparent
						if !t.Dark && swOpt.id == "white" {
							dotBorder = s.RGBA(0, 0, 0, 0.22)
						} else if t.Dark && swOpt.id == "black" {
							dotBorder = s.RGBA(255, 255, 255, 0.28)
						}
						dot := ui.Box().
							Style(s.Of(
								s.Size(18),
								s.Radius(9),
								s.BorderWidth(1.5),
								s.BorderColor(ringCol),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Cursor(s.CursorPointer),
								s.NoShrink(true),
							)).
							OnClick(func() {
								a.applyWhiteboardColor(entry, swOpt)
							})
						dot.Children(func() {
							ui.Box().Style(s.Of(
								s.Size(12),
								s.Radius(6),
								s.Background(s.RGB(swOpt.col.R, swOpt.col.G, swOpt.col.B)),
								s.BorderWidth(1),
								s.BorderColor(dotBorder),
							))
						})
					}
				}

				ui.Box().Style(s.Of(s.Width(1), s.Height(14), s.Margin(0, 2), s.Background(t.BorderDefault.Alpha(0.45))))
				toolBtn(tinadecui.IconUndo, i18n.T("wb.undo"), false, func() {
					if state.CanUndo {
						_, _ = entry.editor.Undo()
					}
				})
				if !compact {
					toolBtn(tinadecui.IconTrash, i18n.T("wb.clear"), false, func() {
						_, _ = entry.editor.Clear()
					})
				}
				if !inPopout && item.ID != "" {
					toolBtn(tinadecui.IconExternalLink, i18n.T("wb.expand"), false, func() {
						a.openWhiteboardWindow(item)
					})
				}
			})
	})
}

func (a *App) renderWhiteboardWidget(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	entry := a.ensureWhiteboard(item, t.Dark)
	bgStyle := item.ConfigString("bgStyle", "dots")
	title := item.ConfigString("title", i18n.T("wb.name"))
	compact := cardW < 400

	rootBG := t.Panel
	if t.Dark {
		rootBG = s.RGB(20, 20, 23)
	}

	root := ui.Box().Style(s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Radius(a.State.SlotRadius()),
		s.Background(rootBG),
		s.Overflow(s.Clip),
	))
	root.Children(func() {
		renderWhiteboardPaper(t, bgStyle)

		// Live myinkgo vector ink canvas. Disabled for pointer hits while arranging the grid in EditMode.
		inkWrap := ui.Box().
			IgnoreInput(a.State.EditMode).
			Style(s.Of(
				s.Position(s.Absolute),
				s.Left(0),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
			))
		inkWrap.Children(func() {
			myinkui.Canvas(entry.editor, s.Width(s.Fill), s.Height(s.Fill))
		})

		// Subtle top-left badge showing whiteboard title & stroke count only when empty or spacious.
		ui.Row().
			IgnoreInput(true).
			Style(s.Of(
				s.Position(s.Absolute),
				s.Left(12),
				s.Top(10),
				s.Align(s.Center),
				s.Gap(5),
			)).
			Children(func() {
				ui.Icon(iconWhiteboard).Style(s.Of(s.Size(12), s.TextColor(t.TextMuted.Alpha(0.75))))
				ui.Text(title).Style(s.Of(
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.TextColor(t.TextMuted.Alpha(0.8)),
					s.SingleLine(true),
				))
			})

		// Floating mini toolbar pinned cleanly at the bottom center (hidden in EditMode or tiny thumbnails).
		if !a.State.EditMode && item.ID != "" && cardH >= 155 && cardW >= 200 {
			ui.Row().
				Style(s.Of(
					s.Position(s.Absolute),
					s.Left(8),
					s.Right(8),
					s.Bottom(8),
					s.Justify(s.Center),
				)).
				Children(func() {
					a.renderWhiteboardToolbar(c, t, item, entry, compact, false)
				})
		}
	})
}

func (a *App) openWhiteboardWindow(item grid.StackItem) {
	if a.wbWindows == nil {
		a.wbWindows = map[string]*mygo.Window{}
	}
	if existing, ok := a.wbWindows[item.ID]; ok && existing != nil && !existing.IsDestroyed() {
		existing.Show()
		existing.Focus()
		return
	}
	title := item.ConfigString("title", i18n.T("wb.name"))
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                fmt.Sprintf("%s · %s", appTitle, title),
		Width:                960,
		Height:               680,
		MinWidth:             560,
		MinHeight:            420,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TitleBarHeight:       int(topBarHeight),
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16},
		Vibrancy:             mygo.VibrancyMica,
		BackgroundColor:      "light-dark(#ffffff, #09090b)",
		Content: ui.View(func() {
			a.renderWhiteboardPopoutView(item)
		}),
	})
	a.wbWindows[item.ID] = w
	a.applyWindowAppearance()
	w.OnClosed(func() {
		if entry, ok := a.wbEntries[item.ID]; ok {
			a.saveWhiteboardNow(entry)
		}
		delete(a.wbWindows, item.ID)
	})
}

func (a *App) renderWhiteboardPopoutView(item grid.StackItem) {
	a.ensureSignals()
	c := ui.Current()
	ui.DynamicOn(a.themeKeySig.Get, func(string) {
		tok := a.State.Tokens(false)
		tinadecui.ApplyTheme(c, tok)
		entry := a.ensureWhiteboard(item, tok.Dark)
		bgStyle := item.ConfigString("bgStyle", "dots")

		bgCol := tok.Panel
		if tok.Dark {
			bgCol = s.RGB(20, 20, 23)
		}
		c.Root().Style(s.Background(bgCol))

		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			renderWhiteboardPaper(tok, bgStyle)
			myinkui.Canvas(entry.editor, s.Width(s.Fill), s.Height(s.Fill))

			// Top draggable strip with title & Undo/Redo/Clear buttons.
			hdr := ui.Row().Style(s.Of(
				s.Position(s.Absolute),
				s.Left(0),
				s.Right(0),
				s.Top(0),
				s.Height(46),
				s.Padding(0, 16),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			))
			hdr.DragWindow()
			hdr.Children(func() {
				ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Icon(iconWhiteboard).Style(s.Of(s.Size(15), s.TextColor(tok.TextPrimary)))
					ui.Text(item.ConfigString("title", i18n.T("wb.name"))).Style(s.Of(
						s.FontSize(tok.Type.Section),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.TextPrimary),
					))
				})
				ui.DynamicOn(entry.revSig.Get, func(int) {
					st := entry.editor.State()
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6))).Children(func() {
						tinadecui.ButtonWith(c, i18n.T("wb.undo"), tinadecui.ButtonOptions{
							Variant:  tinadecui.ButtonSecondary,
							Size:     tinadecui.SizeSM,
							Disabled: !st.CanUndo,
							OnClick:  func() { _, _ = entry.editor.Undo() },
						})
						tinadecui.ButtonWith(c, i18n.T("wb.redo"), tinadecui.ButtonOptions{
							Variant:  tinadecui.ButtonSecondary,
							Size:     tinadecui.SizeSM,
							Disabled: !st.CanRedo,
							OnClick:  func() { _, _ = entry.editor.Redo() },
						})
						tinadecui.ButtonWith(c, i18n.T("wb.clear"), tinadecui.ButtonOptions{
							Variant: tinadecui.ButtonGhost,
							Size:    tinadecui.SizeSM,
							Icon:    tinadecui.IconTrash,
							OnClick: func() { _, _ = entry.editor.Clear() },
						})
					})
				})
			})

			// Floating bottom toolbar.
			ui.Row().
				Style(s.Of(
					s.Position(s.Absolute),
					s.Left(16),
					s.Right(16),
					s.Bottom(18),
					s.Justify(s.Center),
				)).
				Children(func() {
					a.renderWhiteboardToolbar(c, tok, item, entry, false, true)
				})
		})
	})
}

func (a *App) renderWhiteboardSettings(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
	entry := a.ensureWhiteboard(item, t.Dark)
	bgStyle := item.ConfigString("bgStyle", "dots")
	smooth := item.ConfigString("smoothing", "natural")
	finger := item.ConfigBool("fingerDraw", true)

	a.settingsCard(t, i18n.T("wb.settings.title"), func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			ui.Text(i18n.T("wb.bg.label")).Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
			styles := []struct {
				id, label string
				icon      *ui.SVG
			}{
				{"plain", i18n.T("wb.bg.plain"), tinadecui.IconFileText},
				{"dots", i18n.T("wb.bg.dots"), tinadecui.IconGrid},
				{"grid", i18n.T("wb.bg.grid"), tinadecui.IconColumns},
				{"lines", i18n.T("wb.bg.lines"), tinadecui.IconList},
			}
			ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true))).Children(func() {
				for _, st := range styles {
					opt := st
					renderIconPill(c, opt.icon, opt.label, bgStyle == opt.id, func() {
						a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
							it.SetConfig("bgStyle", opt.id)
						})
					})
				}
			})
		})

		renderToggleRowWithDesc(c, iconWhiteboard, i18n.T("wb.finger.title"), i18n.T("wb.finger.desc"), finger, func() {
			next := !finger
			entry.editor.SetFingerDrawing(next)
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
				if next {
					it.SetConfig("fingerDraw", "true")
				} else {
					it.SetConfig("fingerDraw", "false")
				}
			})
		})

		renderToggleRowWithDesc(c, tinadecui.IconSparkles, i18n.T("wb.smooth.title"), i18n.T("wb.smooth.desc"), smooth != "off", func() {
			next := "off"
			mode := ink.SmoothingOff
			if smooth == "off" {
				next = "natural"
				mode = ink.SmoothingNatural
			}
			b := entry.editor.Brush()
			b.Smoothing = mode
			_ = entry.editor.SetBrush(b)
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
				it.SetConfig("smoothing", next)
			})
		})

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Margin(4, 0, 0, 0))).Children(func() {
			tinadecui.ButtonWith(c, i18n.T("wb.expand"), tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonPrimary,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconExternalLink,
				OnClick: func() {
					a.openWhiteboardWindow(item)
				},
			})
			tinadecui.ButtonWith(c, i18n.T("wb.clear"), tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonGhost,
				Size:    tinadecui.SizeSM,
				Icon:    tinadecui.IconTrash,
				OnClick: func() {
					_, _ = entry.editor.Clear()
				},
			})
		})
	})
}
