package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const defaultMarkdownNoteContent = `# 本周公告
记得把**重要事项**随时记在这里，点击卡片即可直接写字与排版。

- 周三下午 3 点 **产品评审**
- 周五前同步本周进展
> 保持专注，稳步推进。`

const defaultMarkdownNoteTitle = "公告板"

var (
	iconNote = tinadecui.ParseIcon(
		`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>` +
			`<polyline points="14 2 14 8 20 8"/>` +
			`<line x1="8" y1="13" x2="16" y2="13"/>` +
			`<line x1="8" y1="17" x2="13" y2="17"/>`,
	)
)

// NoteAccent defines a tasteful sticky-note color tint working cleanly in Light & Dark mode.
type NoteAccent struct {
	ID    string
	Label string
	Tint  s.Color
}

func noteAccents() []NoteAccent {
	return []NoteAccent{
		{ID: "default", Label: "默认", Tint: s.RGB(161, 161, 170)},
		{ID: "amber", Label: "暖琥珀", Tint: s.RGB(245, 158, 11)},
		{ID: "emerald", Label: "青竹绿", Tint: s.RGB(16, 185, 129)},
		{ID: "sky", Label: "晴空蓝", Tint: s.RGB(56, 189, 248)},
		{ID: "rose", Label: "蔷薇粉", Tint: s.RGB(244, 63, 94)},
		{ID: "violet", Label: "暮光紫", Tint: s.RGB(168, 85, 247)},
	}
}

func resolveNoteAccent(id string, t tinadecui.Tokens) (accent s.Color, hasTint bool) {
	switch id {
	case "amber":
		return s.RGB(245, 158, 11), true
	case "emerald":
		return s.RGB(16, 185, 129), true
	case "sky":
		return s.RGB(56, 189, 248), true
	case "rose":
		return s.RGB(244, 63, 94), true
	case "violet":
		return s.RGB(168, 85, 247), true
	default:
		return t.Accent, false
	}
}

// Markdown AST types (lightweight pure-Go block + inline parser).
type mdBlockKind int

const (
	mdParagraph mdBlockKind = iota
	mdHeading
	mdTask
	mdBullet
	mdOrdered
	mdQuote
	mdRule
)

type mdBlock struct {
	kind    mdBlockKind
	level   int    // heading level 1..3
	lineIdx int    // 0-based source line index (used for live checkbox toggle!)
	checked bool   // task checkbox state
	index   string // ordered list label e.g. "1."
	text    string
}

type mdSpanKind int

const (
	mdSpanText mdSpanKind = iota
	mdSpanBold
	mdSpanItalic
	mdSpanCode
	mdSpanStrike
)

type mdSpan struct {
	kind mdSpanKind
	text string
}

// parseMarkdownBlocks parses lines of note content into renderable structured blocks.
func parseMarkdownBlocks(raw string) []mdBlock {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []mdBlock
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if trim == "---" || trim == "***" || trim == "___" {
			out = append(out, mdBlock{kind: mdRule, lineIdx: i})
			continue
		}
		if strings.HasPrefix(trim, "### ") {
			out = append(out, mdBlock{kind: mdHeading, level: 3, lineIdx: i, text: strings.TrimSpace(trim[4:])})
			continue
		}
		if strings.HasPrefix(trim, "## ") {
			out = append(out, mdBlock{kind: mdHeading, level: 2, lineIdx: i, text: strings.TrimSpace(trim[3:])})
			continue
		}
		if strings.HasPrefix(trim, "# ") {
			out = append(out, mdBlock{kind: mdHeading, level: 1, lineIdx: i, text: strings.TrimSpace(trim[2:])})
			continue
		}
		if strings.HasPrefix(trim, "- [ ] ") || strings.HasPrefix(trim, "* [ ] ") {
			out = append(out, mdBlock{kind: mdTask, lineIdx: i, checked: false, text: strings.TrimSpace(trim[6:])})
			continue
		}
		if strings.HasPrefix(trim, "- [x] ") || strings.HasPrefix(trim, "- [X] ") ||
			strings.HasPrefix(trim, "* [x] ") || strings.HasPrefix(trim, "* [X] ") {
			out = append(out, mdBlock{kind: mdTask, lineIdx: i, checked: true, text: strings.TrimSpace(trim[6:])})
			continue
		}
		if strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ") {
			out = append(out, mdBlock{kind: mdBullet, lineIdx: i, text: strings.TrimSpace(trim[2:])})
			continue
		}
		if strings.HasPrefix(trim, "> ") {
			out = append(out, mdBlock{kind: mdQuote, lineIdx: i, text: strings.TrimSpace(trim[2:])})
			continue
		}
		if dot := strings.IndexByte(trim, '.'); dot > 0 && dot <= 3 && dot+1 < len(trim) && trim[dot+1] == ' ' {
			digits := true
			for k := 0; k < dot; k++ {
				if trim[k] < '0' || trim[k] > '9' {
					digits = false
					break
				}
			}
			if digits {
				out = append(out, mdBlock{kind: mdOrdered, lineIdx: i, index: trim[:dot+1], text: strings.TrimSpace(trim[dot+2:])})
				continue
			}
		}
		out = append(out, mdBlock{kind: mdParagraph, lineIdx: i, text: trim})
	}
	return out
}

// parseMarkdownInline tokenizes **bold**, *italic*, `code`, and ~~strike~~ spans.
func parseMarkdownInline(input string) []mdSpan {
	var spans []mdSpan
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			spans = append(spans, mdSpan{kind: mdSpanText, text: buf.String()})
			buf.Reset()
		}
	}

	i := 0
	n := len(input)
	for i < n {
		if strings.HasPrefix(input[i:], "**") {
			if end := strings.Index(input[i+2:], "**"); end > 0 {
				flush()
				spans = append(spans, mdSpan{kind: mdSpanBold, text: input[i+2 : i+2+end]})
				i += 2 + end + 2
				continue
			}
		}
		if strings.HasPrefix(input[i:], "~~") {
			if end := strings.Index(input[i+2:], "~~"); end > 0 {
				flush()
				spans = append(spans, mdSpan{kind: mdSpanStrike, text: input[i+2 : i+2+end]})
				i += 2 + end + 2
				continue
			}
		}
		if input[i] == '`' {
			if end := strings.IndexByte(input[i+1:], '`'); end > 0 {
				flush()
				spans = append(spans, mdSpan{kind: mdSpanCode, text: input[i+1 : i+1+end]})
				i += 1 + end + 1
				continue
			}
		}
		if input[i] == '*' {
			if end := strings.IndexByte(input[i+1:], '*'); end > 0 {
				flush()
				spans = append(spans, mdSpan{kind: mdSpanItalic, text: input[i+1 : i+1+end]})
				i += 1 + end + 1
				continue
			}
		}
		buf.WriteByte(input[i])
		i++
	}
	flush()
	return spans
}

// toggleMarkdownTaskLine flips `- [ ]` <-> `- [x]` on lineIdx and returns the updated text.
func toggleMarkdownTaskLine(raw string, lineIdx int) (string, bool) {
	sep := "\n"
	if strings.Contains(raw, "\r\n") {
		sep = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if lineIdx < 0 || lineIdx >= len(lines) {
		return raw, false
	}
	line := lines[lineIdx]
	switch {
	case strings.Contains(line, "- [ ] "):
		lines[lineIdx] = strings.Replace(line, "- [ ] ", "- [x] ", 1)
	case strings.Contains(line, "* [ ] "):
		lines[lineIdx] = strings.Replace(line, "* [ ] ", "* [x] ", 1)
	case strings.Contains(line, "- [x] "):
		lines[lineIdx] = strings.Replace(line, "- [x] ", "- [ ] ", 1)
	case strings.Contains(line, "- [X] "):
		lines[lineIdx] = strings.Replace(line, "- [X] ", "- [ ] ", 1)
	case strings.Contains(line, "* [x] "):
		lines[lineIdx] = strings.Replace(line, "* [x] ", "* [ ] ", 1)
	case strings.Contains(line, "* [X] "):
		lines[lineIdx] = strings.Replace(line, "* [X] ", "* [ ] ", 1)
	default:
		return raw, false
	}
	return strings.Join(lines, sep), true
}

func (a *App) findSlotIDForItem(itemID string) string {
	if itemID == "" {
		return ""
	}
	for _, sl := range a.State.Slots {
		for _, it := range sl.Items {
			if it.ID == itemID {
				return sl.ID
			}
		}
	}
	for _, sl := range a.State.BoardSlots {
		for _, it := range sl.Items {
			if it.ID == itemID {
				return sl.ID
			}
		}
	}
	return ""
}

func (a *App) toggleMarkdownTaskForItem(itemID string, lineIdx int) {
	slotID := a.findSlotIDForItem(itemID)
	if slotID == "" {
		return
	}
	a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
		cur := it.ConfigString("content", defaultMarkdownNoteContent)
		if next, ok := toggleMarkdownTaskLine(cur, lineIdx); ok {
			it.SetConfig("content", next)
		}
	})
}

// beginInlineNoteEdit enters direct in-place rich-text noticeboard editing on item.
func (a *App) beginInlineNoteEdit(item grid.StackItem) {
	if a.State.EditMode || item.ID == "" {
		return
	}
	a.editingNoteItemID = item.ID
	if a.inlineNoteTitleSig != nil {
		a.inlineNoteTitleSig.Set(item.ConfigString("title", defaultMarkdownNoteTitle))
	}
	if a.inlineNoteBodySig != nil {
		a.inlineNoteBodySig.Set(item.ConfigString("content", defaultMarkdownNoteContent))
	}
	if a.editingNoteSig != nil {
		a.editingNoteSig.Set(item.ID)
	}
	if slotID := a.findSlotIDForItem(item.ID); slotID != "" {
		a.bumpSlotConfig(slotID)
	}
}

// endInlineNoteEdit commits any pending inline edits and returns to rendered board mode.
func (a *App) endInlineNoteEdit() {
	if a.editingNoteItemID == "" {
		return
	}
	id := a.editingNoteItemID
	slotID := a.findSlotIDForItem(id)
	if slotID != "" {
		titleVal := a.inlineNoteTitleSig.Peek()
		bodyVal := a.inlineNoteBodySig.Peek()
		a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
			it.SetConfig("title", titleVal)
			it.SetConfig("content", bodyVal)
		})
	}
	a.editingNoteItemID = ""
	a.inlineNoteArea = nil
	if a.editingNoteSig != nil {
		a.editingNoteSig.Set("")
	}
	if slotID != "" {
		a.bumpSlotConfig(slotID)
	}
}

// wrapInlineFormat wraps the currently selected text in marker (e.g. "**" or "`"),
// or inserts a ready-to-overwrite placeholder when nothing is selected.
func (a *App) wrapInlineFormat(slotID, marker, placeholder string) {
	cur := a.inlineNoteBodySig.Peek()
	runes := []rune(cur)
	if a.inlineNoteArea != nil {
		start, end := a.inlineNoteArea.TextSelection()
		if start > end {
			start, end = end, start
		}
		start = max(0, min(start, len(runes)))
		end = max(0, min(end, len(runes)))
		if start != end {
			selected := string(runes[start:end])
			// Toggle off if selection is already wrapped with marker.
			var rep string
			if strings.HasPrefix(selected, marker) && strings.HasSuffix(selected, marker) && len(selected) >= len(marker)*2 {
				rep = selected[len(marker) : len(selected)-len(marker)]
			} else {
				rep = marker + selected + marker
			}
			a.inlineNoteArea.ReplaceText(start, end, rep)
			a.inlineNoteArea.SetTextSelection(start, start+utf8.RuneCountInString(rep))
			a.persistInlineBody(slotID, a.inlineNoteBodySig.Peek())
			return
		}
		ins := marker + placeholder + marker
		a.inlineNoteArea.ReplaceText(start, end, ins)
		mLen := utf8.RuneCountInString(marker)
		pLen := utf8.RuneCountInString(placeholder)
		a.inlineNoteArea.SetTextSelection(start+mLen, start+mLen+pLen)
		a.persistInlineBody(slotID, a.inlineNoteBodySig.Peek())
		return
	}
	// Fallback when editor element isn't mounted (e.g. unit test helper).
	next := cur + marker + placeholder + marker
	a.inlineNoteBodySig.Set(next)
	a.persistInlineBody(slotID, next)
}

// toggleLinePrefix toggles a Markdown block prefix (e.g. "# ", "- ", "- [ ] ", "> ")
// on the active caret line, keeping undo history clean via ReplaceText.
func (a *App) toggleLinePrefix(slotID, prefix string) {
	cur := a.inlineNoteBodySig.Peek()
	runes := []rune(cur)
	caret := len(runes)
	if a.inlineNoteArea != nil {
		start, _ := a.inlineNoteArea.TextSelection()
		caret = max(0, min(start, len(runes)))
	}
	lineStart := caret
	for lineStart > 0 && runes[lineStart-1] != '\n' {
		lineStart--
	}
	lineEnd := caret
	for lineEnd < len(runes) && runes[lineEnd] != '\n' {
		lineEnd++
	}
	lineStr := string(runes[lineStart:lineEnd])
	var nextLine string
	if strings.HasPrefix(lineStr, prefix) {
		nextLine = strings.TrimPrefix(lineStr, prefix)
	} else {
		// Strip conflicting block heading/list prefixes so toggling feels clean & smart.
		for _, old := range []string{"### ", "## ", "# ", "- [ ] ", "- [x] ", "- [X] ", "- ", "* ", "> ", "1. "} {
			if strings.HasPrefix(lineStr, old) {
				lineStr = strings.TrimPrefix(lineStr, old)
				break
			}
		}
		nextLine = prefix + lineStr
	}
	if a.inlineNoteArea != nil {
		a.inlineNoteArea.ReplaceText(lineStart, lineEnd, nextLine)
		newCaret := lineStart + utf8.RuneCountInString(nextLine)
		a.inlineNoteArea.SetTextSelection(newCaret, newCaret)
		a.persistInlineBody(slotID, a.inlineNoteBodySig.Peek())
		return
	}
	out := string(runes[:lineStart]) + nextLine + string(runes[lineEnd:])
	a.inlineNoteBodySig.Set(out)
	a.persistInlineBody(slotID, out)
}

func (a *App) insertDividerLine(slotID string) {
	cur := a.inlineNoteBodySig.Peek()
	runes := []rune(cur)
	caret := len(runes)
	if a.inlineNoteArea != nil {
		_, end := a.inlineNoteArea.TextSelection()
		caret = max(0, min(end, len(runes)))
	}
	prefix := "\n---\n"
	if caret == 0 || (caret > 0 && runes[caret-1] == '\n') {
		prefix = "---\n"
	}
	if a.inlineNoteArea != nil {
		a.inlineNoteArea.ReplaceText(caret, caret, prefix)
		a.persistInlineBody(slotID, a.inlineNoteBodySig.Peek())
		return
	}
	next := cur + prefix
	a.inlineNoteBodySig.Set(next)
	a.persistInlineBody(slotID, next)
}

func (a *App) persistInlineBody(slotID, body string) {
	if slotID == "" {
		return
	}
	a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
		it.SetConfig("content", body)
	})
}

func renderInlineSpans(t tinadecui.Tokens, text string, baseSize float32, baseColor s.Color, accent s.Color, dim bool, strikethrough bool) {
	spans := parseMarkdownInline(text)
	if len(spans) == 0 {
		return
	}
	fg := baseColor
	if dim {
		fg = t.TextMuted
	}
	ui.Row().
		Style(s.Of(s.Wrap(true), s.Align(s.Center), s.Gap(2), s.MinWidth(0), s.Grow(1))).
		Children(func() {
			for _, sp := range spans {
				switch sp.kind {
				case mdSpanBold:
					ui.Text(sp.text).Style(s.Of(
						s.FontSize(baseSize),
						s.FontWeight(s.Bold),
						s.TextColor(fg),
					))
				case mdSpanItalic:
					ui.Text(sp.text).Style(s.Of(
						s.FontSize(baseSize),
						s.TextColor(t.TextSecondary),
					))
				case mdSpanStrike:
					ui.Text(sp.text).Style(s.Of(
						s.FontSize(baseSize),
						s.TextColor(t.TextMuted),
					))
				case mdSpanCode:
					ui.Box().
						Style(s.Of(
							s.Padding(0.5, 4),
							s.Radius(4),
							s.Background(accent.Alpha(0.14)),
						)).
						Children(func() {
							ui.Text(sp.text).Style(s.Of(
								s.FontSize(max(float32(8), baseSize-1)),
								s.FontWeight(s.Medium),
								s.TextColor(accent),
								s.SingleLine(true),
							))
						})
				default:
					col := fg
					if strikethrough {
						col = t.TextMuted
					}
					ui.Text(sp.text).Style(s.Of(
						s.FontSize(baseSize),
						s.TextColor(col),
					))
				}
			}
		})
}

// renderMarkdownNoteWidget renders either 「Markdown 便签」(locked 1:1) or
// 「Markdown 宽便签」(locked 2:1). Clicking the card in Browse Mode opens direct
// in-place noticeboard editing with a rich formatting toolbar (bold, headings,
// lists, quotes, code, checkboxes, divider, color tints).
func (a *App) renderMarkdownNoteWidget(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, colSpan, rowSpan int, cardW, cardH float32) {
	w, h := effectiveClockBox(colSpan, rowSpan, cardW, cardH)
	// Free-aspect balanced scaling: legible on tall, wide, compact, or large sticky notes alike.
	sc := clampf32(min(w, h)/286.0, 0.58, 1.32)

	title := item.ConfigString("title", defaultMarkdownNoteTitle)
	showHeader := item.ConfigBool("showHeader", true)
	rawContent := item.ConfigString("content", defaultMarkdownNoteContent)
	accentColor, hasTint := resolveNoteAccent(item.ConfigString("accent", "amber"), t)
	fontScale := float32(1.0)
	switch item.ConfigString("fontSize", "standard") {
	case "compact":
		fontScale = 0.86
	case "large":
		fontScale = 1.15
	}

	bgTint := s.Transparent
	if hasTint {
		alpha := float32(0.065)
		if t.Dark {
			alpha = 0.085
		}
		bgTint = accentColor.Alpha(alpha)
	}

	baseFS := max(float32(11), 17.5*sc*fontScale)
	blocks := parseMarkdownBlocks(rawContent)
	interactive := !a.State.EditMode && item.ID != ""

	// Live in-place noticeboard editor right on the desktop card!
	if !a.State.EditMode && item.ID != "" && a.editingNoteItemID == item.ID {
		a.renderInlineMarkdownEditor(c, t, item, accentColor, bgTint, sc, fontScale)
		return
	}

	root := ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(15*sc, 18*sc),
			s.Gap(7*sc),
			s.Radius(a.State.SlotRadius()),
			s.Background(bgTint),
			s.Overflow(s.Clip),
		))
	if !interactive {
		root.IgnoreInput(true)
	}

	renderEditButton := func() {
		pencil := ui.Box().
			Role(ui.RoleButton).
			Label("编辑公告").
			Tooltip("点击编辑公告内容").
			Style(s.Of(
				s.Size(max(float32(22), 26*sc)),
				s.Radius(max(float32(6), 7*sc)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(t.Panel.Alpha(0.55)),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault.Alpha(0.35)),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(accentColor.Alpha(0.18)), s.BorderColor(accentColor.Alpha(0.45))),
				ui.Animate(&slotMicroTransition),
			)).
			OnClick(func() {
				a.beginInlineNoteEdit(item)
			})
		pencil.Children(func() {
			ui.Icon(tinadecui.IconEdit).Style(s.Of(
				s.Size(max(float32(11), 13.5*sc)),
				s.TextColor(t.TextSecondary),
				s.NoShrink(true),
			))
		})
	}

	root.Children(func() {
		if showHeader && title != "" {
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6*sc))).
				Children(func() {
					ui.Row().IgnoreInput(true).Style(s.Of(s.Align(s.Center), s.Gap(7*sc), s.MinWidth(0))).Children(func() {
						ui.Box().Style(s.Of(
							s.Width(max(float32(3), 4*sc)),
							s.Height(max(float32(11), 16*sc)),
							s.Radius(999),
							s.Background(accentColor),
							s.NoShrink(true),
						))
						ui.Text(title).Style(s.Of(
							s.FontSize(max(float32(11), 14.5*sc)),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextSecondary),
							s.SingleLine(true),
						))
					})
					if interactive {
						renderEditButton()
					}
				})
		} else if interactive {
			// When header is hidden or title is empty (e.g. legacy notes), keep the dedicated
			// edit button cleanly tucked in the top-right corner instead of making the whole card click-to-edit.
			ui.Box().
				Style(s.Of(
					s.Position(s.Absolute),
					s.Top(max(float32(8), 11*sc)),
					s.Right(max(float32(8), 12*sc)),
					s.ZIndex(10),
				)).
				Children(func() {
					renderEditButton()
				})
		}

		ui.Column().
			Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Gap(5*sc), s.Overflow(s.Clip))).
			Children(func() {
				for _, blk := range blocks {
					b := blk
					switch b.kind {
					case mdRule:
						ui.Box().
							IgnoreInput(true).
							Style(s.Of(
								s.Width(s.Fill),
								s.Height(max(float32(0.75), 1*sc)),
								s.Margin(3*sc, 0),
								s.Background(t.BorderDefault.Alpha(0.45)),
							))

					case mdHeading:
						hs := baseFS * 1.12
						switch b.level {
						case 1:
							hs = baseFS * 1.42
						case 2:
							hs = baseFS * 1.24
						}
						ui.Box().IgnoreInput(true).Style(s.Of(s.Width(s.Fill))).Children(func() {
							ui.Text(b.text).Style(s.Of(
								s.FontSize(hs),
								s.FontWeight(s.Bold),
								s.TextColor(t.TextPrimary),
								s.SingleLine(true),
							))
						})

					case mdTask:
						row := ui.Row().
							Style(s.Of(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Gap(7*sc),
								s.MinWidth(0),
							))
						if interactive {
							row.Role(ui.RoleCheckBox).
								Label(b.text).
								Style(s.Cursor(s.CursorPointer)).
								OnClick(func() {
									a.toggleMarkdownTaskForItem(item.ID, b.lineIdx)
								})
						} else {
							row.IgnoreInput(true)
						}
						row.Children(func() {
							boxSz := max(float32(13), 18*sc)
							boxBG := s.Transparent
							boxBD := t.TextMuted.Alpha(0.65)
							if b.checked {
								boxBG = accentColor
								boxBD = accentColor
							}
							ui.Box().
								IgnoreInput(true).
								Style(s.Of(
									s.Size(boxSz),
									s.Radius(max(float32(2), 4.5*sc)),
									s.Background(boxBG),
									s.BorderWidth(max(float32(1), 1.4*sc)),
									s.BorderColor(boxBD),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.NoShrink(true),
									ui.Animate(&slotMicroTransition),
								)).
								Children(func() {
									if b.checked {
										ui.Icon(tinadecui.IconCheck).Style(s.Of(
											s.Size(boxSz*0.72),
											s.TextColor(s.RGB(255, 255, 255)),
										))
									}
								})
							renderInlineSpans(t, b.text, baseFS, t.TextPrimary, accentColor, b.checked, b.checked)
						})

					case mdBullet:
						ui.Row().
							IgnoreInput(true).
							Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(7*sc), s.MinWidth(0))).
							Children(func() {
								ui.Box().Style(s.Of(
									s.Size(max(float32(3), 5*sc)),
									s.Radius(999),
									s.Background(accentColor.Alpha(0.85)),
									s.NoShrink(true),
								))
								renderInlineSpans(t, b.text, baseFS, t.TextPrimary, accentColor, false, false)
							})

					case mdOrdered:
						ui.Row().
							IgnoreInput(true).
							Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6*sc), s.MinWidth(0))).
							Children(func() {
								ui.Text(b.index).Style(s.Of(
									s.FontSize(baseFS),
									s.FontWeight(s.Semibold),
									s.TextColor(accentColor),
									s.NoShrink(true),
								))
								renderInlineSpans(t, b.text, baseFS, t.TextPrimary, accentColor, false, false)
							})

					case mdQuote:
						ui.Row().
							IgnoreInput(true).
							Style(s.Of(
								s.Width(s.Fill),
								s.Padding(3*sc, 8*sc),
								s.Gap(6*sc),
								s.Align(s.Center),
								s.Radius(max(float32(3), 6*sc)),
								s.Background(accentColor.Alpha(0.09)),
							)).
							Children(func() {
								ui.Box().Style(s.Of(
									s.Width(max(float32(2), 3*sc)),
									s.Height(max(float32(10), baseFS*1.1)),
									s.Radius(999),
									s.Background(accentColor.Alpha(0.75)),
									s.NoShrink(true),
								))
								renderInlineSpans(t, b.text, baseFS*0.94, t.TextSecondary, accentColor, false, false)
							})

					default:
						ui.Box().IgnoreInput(true).Style(s.Of(s.Width(s.Fill))).Children(func() {
							renderInlineSpans(t, b.text, baseFS, t.TextPrimary, accentColor, false, false)
						})
					}
				}
			})
	})
}

// renderInlineMarkdownEditor turns the desktop note card directly into a live
// Sticky Notes / Noticeboard editor with inline title, seamless writing area,
// rich-text formatting toolbar (B, H1, H2, lists, task, quote, code, rule),
// and one-tap color dots.
func (a *App) renderInlineMarkdownEditor(c *ui.Context, t tinadecui.Tokens, item grid.StackItem, accentColor s.Color, bgTint s.Color, sc, fontScale float32) {
	slotID := a.findSlotIDForItem(item.ID)
	curAccent := item.ConfigString("accent", "amber")
	editorFS := max(float32(14.5), 16.5*sc*fontScale)

	ui.Column().
		Style(s.Of(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(10, 12, 8, 12),
			s.Gap(6),
			s.Radius(a.State.SlotRadius()),
			s.Background(bgTint),
			s.BorderWidth(2),
			s.BorderColor(accentColor.Alpha(0.82)),
			s.Overflow(s.Clip),
			s.Enter(s.Of(s.Opacity(0.85), s.Scale(0.985))),
			ui.Animate(&slotMicroTransition),
		)).
		Children(func() {
			// Inline editable title bar + Done pill.
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8))).
				Children(func() {
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0))).Children(func() {
						ui.Box().Style(s.Of(s.Width(3.5), s.Height(14), s.Radius(999), s.Background(accentColor), s.NoShrink(true)))
						ui.TextInput(a.inlineNoteTitleSig).
							Placeholder("公告标题...").
							Style(s.Of(
								s.Grow(1),
								s.MinWidth(0),
								s.Height(26),
								s.Padding(0, 4),
								s.Background(s.Transparent),
								s.BorderWidth(0),
								s.FontSize(max(float32(15), 16.5*sc)),
								s.FontWeight(s.Semibold),
								s.TextColor(t.TextPrimary),
							))
					})

					doneBtn := ui.Row().
						Role(ui.RoleButton).
						Label("完成编辑").
						Style(s.Of(
							s.Height(24),
							s.Padding(0, 10),
							s.Gap(4),
							s.Align(s.Center),
							s.Radius(999),
							s.Background(accentColor),
							s.Cursor(s.CursorPointer),
							s.NoShrink(true),
							s.Hover(s.Of(s.Scale(1.04))),
							ui.Animate(&slotMicroTransition),
						)).
						OnClick(func() {
							a.endInlineNoteEdit()
						})
					doneBtn.Children(func() {
						ui.Icon(tinadecui.IconCheck).Style(s.Of(s.Size(12), s.TextColor(s.RGB(255, 255, 255))))
						ui.Text("完成").Style(s.Of(
							s.FontSize(11),
							s.FontWeight(s.Semibold),
							s.TextColor(s.RGB(255, 255, 255)),
							s.SingleLine(true),
						))
					})
				})

			// Seamless full-bleed writing area directly on the sticky note paper.
			ta := ui.TextArea(a.inlineNoteBodySig).
				Placeholder("在此直接输入公告内容… 支持加粗、标题、列表、引用与待办").
				OnSubmit(func() {
					a.endInlineNoteEdit()
				}).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						a.endInlineNoteEdit()
						return true
					}
					return false
				})
			ta.Style(s.Of(
				s.Grow(1),
				s.Width(s.Fill),
				s.MinHeight(40),
				s.Padding(4, 2),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.FontSize(editorFS),
				s.TextColor(t.TextPrimary),
			))
			a.inlineNoteArea = ta

			// Auto-save live keystrokes back to StackItem.Config.
			ui.Effect(func() {
				titleVal := a.inlineNoteTitleSig.Get()
				bodyVal := a.inlineNoteBodySig.Get()
				if a.editingNoteItemID != item.ID || slotID == "" {
					return
				}
				curT := item.ConfigString("title", defaultMarkdownNoteTitle)
				curB := item.ConfigString("content", defaultMarkdownNoteContent)
				if titleVal != curT || bodyVal != curB {
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
						it.SetConfig("title", titleVal)
						it.SetConfig("content", bodyVal)
					})
				}
			})

			// Crisp floating bottom rich-text formatting toolbar + color swatches.
			toolBarBG := t.Panel.Alpha(0.75)
			if t.Dark {
				toolBarBG = s.RGBA(24, 24, 28, 0.72)
			}
			ui.Column().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(6, 7),
					s.Gap(5),
					s.Radius(12),
					s.Background(toolBarBG),
					s.BorderWidth(1),
					s.BorderColor(t.BorderCard),
					s.Enter(s.Of(s.Opacity(0), s.Y(6))),
					ui.Animate(&slotMicroTransition),
				)).
				Children(func() {
					// Row 1: Rich-text formatting tools (compact so all 9 sit cleanly on one row on 3×3/4×2).
					ui.Row().
						Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2))).
						Children(func() {
							toolBtn := func(lbl, tip string, bold bool, onClick func()) {
								w := s.FontWeight(s.Medium)
								if bold {
									w = s.FontWeight(s.Bold)
								}
								btn := ui.Box().
									Role(ui.RoleButton).
									Label(tip).
									Tooltip(tip).
									Style(s.Of(
										s.Height(25),
										s.MinWidth(21),
										s.Padding(0, 3.5),
										s.Radius(6),
										s.Background(t.Raised.Alpha(0.78)),
										s.Align(s.Center),
										s.Justify(s.Center),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Of(s.Background(accentColor.Alpha(0.22)), s.Scale(1.05))),
										ui.Animate(&slotMicroTransition),
									)).
									OnClick(onClick)
								btn.Children(func() {
									ui.Text(lbl).Style(s.Of(
										s.FontSize(11),
										w,
										s.TextColor(t.TextPrimary),
										s.SingleLine(true),
									))
								})
							}

							toolBtn("B", "加粗选中文本", true, func() { a.wrapInlineFormat(slotID, "**", "加粗文字") })
							toolBtn("H1", "设为一级标题", true, func() { a.toggleLinePrefix(slotID, "# ") })
							toolBtn("H2", "设为二级标题", true, func() { a.toggleLinePrefix(slotID, "## ") })
							toolBtn("•", "无序列表", false, func() { a.toggleLinePrefix(slotID, "- ") })
							toolBtn("1.", "有序列表", false, func() { a.toggleLinePrefix(slotID, "1. ") })
							toolBtn("☑", "待办勾选框", false, func() { a.toggleLinePrefix(slotID, "- [ ] ") })
							toolBtn("❝", "引用块", false, func() { a.toggleLinePrefix(slotID, "> ") })
							toolBtn("</>", "行内代码", false, func() { a.wrapInlineFormat(slotID, "`", "code") })
							toolBtn("—", "插入分割线", false, func() { a.insertDividerLine(slotID) })
						})

					// Row 2: Live sticky-note color tint swatches.
					ui.Row().
						Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6))).
						Children(func() {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6))).Children(func() {
								for _, ac := range noteAccents() {
									opt := ac
									active := curAccent == opt.ID
									ring := s.Transparent
									if active {
										ring = t.TextPrimary
									}
									ui.Box().
										Role(ui.RoleButton).
										Label(opt.Label).
										Tooltip("切换为" + opt.Label).
										Style(s.Of(
											s.Size(17),
											s.Radius(9),
											s.Background(opt.Tint),
											s.BorderWidth(2),
											s.BorderColor(ring),
											s.Cursor(s.CursorPointer),
											s.Hover(s.Of(s.Scale(1.18))),
											ui.Animate(&slotMicroTransition),
										)).
										OnClick(func() {
											a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
												it.SetConfig("accent", opt.ID)
											})
										})
								}
							})
							ui.Text("Esc 完成").Style(s.Of(
								s.FontSize(9.5),
								s.TextColor(t.TextMuted),
								s.SingleLine(true),
							))
						})
				})
		})
}

// renderMarkdownNoteSettings renders the dedicated standalone editor & style
// controls for Markdown sticky note / noticeboard widgets (real-time preview + persistence).
func (a *App) renderMarkdownNoteSettings(c *ui.Context, t tinadecui.Tokens, slotID string, item grid.StackItem) {
	if a.noteEditorItemID != item.ID {
		a.noteEditorItemID = item.ID
		a.noteTitleSig.Set(item.ConfigString("title", defaultMarkdownNoteTitle))
		a.noteContentSig.Set(item.ConfigString("content", defaultMarkdownNoteContent))
	}

	a.settingsCard(t, "便签标题与内容（Markdown）", func() {
		ui.TextInput(a.noteTitleSig).
			Placeholder("输入公告板标题（留空可隐藏）").
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(34),
				s.Padding(0, 10),
				s.Radius(tinadecui.RadiusControlMD),
				s.Background(t.Raised),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault.Alpha(0.6)),
				s.FontSize(t.Type.Compact),
				s.TextColor(t.TextPrimary),
			))

		appendSnippet := func(snippet string) {
			cur := a.noteContentSig.Peek()
			if cur != "" && !strings.HasSuffix(cur, "\n") {
				cur += "\n"
			}
			next := cur + snippet
			a.noteContentSig.Set(next)
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
				it.SetConfig("content", next)
			})
		}

		ui.Row().
			Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(6))).
			Children(func() {
				snippets := []struct{ lbl, text string }{
					{"B 加粗", "**重点内容**"},
					{"H1 标题", "# 大标题"},
					{"H2 小标题", "## 小标题"},
					{"• 列表", "- 要点内容"},
					{"☑ 待办", "- [ ] 新任务"},
					{"❝ 引用", "> 引用文本"},
					{"</> 代码", "`code`"},
					{"— 分割线", "---"},
				}
				for _, sn := range snippets {
					opt := sn
					tinadecui.TagPill(c, opt.lbl, false, func() {
						appendSnippet(opt.text)
					})
				}
			})

		ui.TextArea(a.noteContentSig).
			Placeholder("支持 # 标题、**粗体**、`代码`、- 列表、> 引用、- [ ] 待办清单、--- 分割线").
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(196),
				s.Padding(10, 12),
				s.Radius(tinadecui.RadiusControlMD+2),
				s.Background(t.Raised),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault.Alpha(0.6)),
				s.FontSize(t.Type.Compact),
				s.TextColor(t.TextPrimary),
			))

		ui.Effect(func() {
			titleVal := a.noteTitleSig.Get()
			contentVal := a.noteContentSig.Get()
			if a.noteEditorItemID != item.ID {
				return
			}
			curTitle := item.ConfigString("title", defaultMarkdownNoteTitle)
			curContent := item.ConfigString("content", defaultMarkdownNoteContent)
			if titleVal != curTitle || contentVal != curContent {
				a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
					it.SetConfig("title", titleVal)
					it.SetConfig("content", contentVal)
				})
			}
		})
	})

	a.settingsCard(t, "便签主题色", func() {
		cur := item.ConfigString("accent", "amber")
		ui.Row().
			Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Gap(8))).
			Children(func() {
				for _, ac := range noteAccents() {
					opt := ac
					active := cur == opt.ID
					border := t.BorderCard
					bw := float32(1)
					if active {
						border = opt.Tint
						bw = 2
					}
					chip := ui.Row().
						Role(ui.RoleButton).
						Label(opt.Label).
						Style(s.Of(
							s.Padding(6, 10),
							s.Gap(6),
							s.Align(s.Center),
							s.Radius(999),
							s.Background(opt.Tint.Alpha(0.14)),
							s.BorderWidth(bw),
							s.BorderColor(border),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Of(s.Scale(1.04))),
							ui.Animate(&slotMicroTransition),
						)).
						OnClick(func() {
							a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
								it.SetConfig("accent", opt.ID)
							})
						})
					chip.Children(func() {
						ui.Box().Style(s.Of(s.Size(10), s.Radius(5), s.Background(opt.Tint)))
						ui.Text(opt.Label).Style(s.Of(
							s.FontSize(t.Type.Meta),
							s.FontWeight(s.Semibold),
							s.TextColor(t.TextPrimary),
							s.SingleLine(true),
						))
					})
				}
			})
	})

	a.settingsCard(t, "显示选项", func() {
		a.widgetConfigToggleRow(c, t, "显示标题栏", "关闭后全卡片纯粹展示正文内容", item.ConfigBool("showHeader", true), func(v bool) {
			a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
				it.SetConfig("showHeader", fmt.Sprintf("%v", v))
			})
		})
		curFS := item.ConfigString("fontSize", "standard")
		fsIdx := 1
		switch curFS {
		case "compact":
			fsIdx = 0
		case "large":
			fsIdx = 2
		}
		ui.Row().
			Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 0, 2, 0))).
			Children(func() {
				ui.Text("正文字号").Style(s.Of(s.FontSize(t.Type.Compact), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
				tinadecui.SegmentedTabsControlled(c, fsIdx, []string{"紧凑", "标准", "偏大"}, func(idx int) {
					next := "standard"
					if idx == 0 {
						next = "compact"
					} else if idx == 2 {
						next = "large"
					}
					a.updateWidgetItemConfig(slotID, func(it *grid.StackItem) {
						it.SetConfig("fontSize", next)
					})
				})
			})
	})
}
