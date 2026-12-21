package app

import (
	"fmt"
	"net/url"
	"runtime"
	"strings"

	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	issuesNewURL      = "https://github.com/wwiinnddyy/LanMountainDesktop/issues/new"
	maxIssueURLLength = 3800
)

var (
	iconMessageSq = tinadecui.ParseIcon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)
	iconCopyDoc   = tinadecui.ParseIcon(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
)

// FeedbackKind selects the prefilled GitHub Issue category & label.
type FeedbackKind int

const (
	FeedbackBug FeedbackKind = iota
	FeedbackFeature
	FeedbackPlugin
)

func (k FeedbackKind) label() string {
	switch k {
	case FeedbackFeature:
		return "enhancement"
	case FeedbackPlugin:
		return "plugin"
	default:
		return "bug"
	}
}

func (k FeedbackKind) titlePrefix() string {
	switch k {
	case FeedbackFeature:
		return "[Feature] "
	case FeedbackPlugin:
		return "[Plugin] "
	default:
		return "[Bug] "
	}
}

// buildFeedbackDiagnostics builds a concise, privacy-safe Markdown diagnostics
// block (no note contents, no local file paths, no credentials/API keys).
func (a *App) buildFeedbackDiagnostics() string {
	var b strings.Builder
	fmt.Fprintf(&b, "- Version: `v%s`\n", a.appVersionString())
	fmt.Fprintf(&b, "- OS / Arch: `%s/%s`\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "- Go: `%s`\n", runtime.Version())
	fmt.Fprintf(&b, "- Language: `%s`\n", i18n.Active())
	fmt.Fprintf(&b, "- Modes: board=%v, desktop=%v, layer=`%s`\n", a.BoardOpen(), a.DesktopOpen(), a.State.BoardLayer.String())
	fmt.Fprintf(&b, "- Grid / Theme: density=%d, dark=%v, material=%d\n", a.State.Grid.Density, a.State.DarkMode, a.State.SurfaceMaterial)

	if a.Plugins != nil {
		plugins := a.Plugins.Plugins()
		if len(plugins) == 0 {
			b.WriteString("- Plugins: none\n")
		} else {
			items := make([]string, 0, len(plugins))
			for _, p := range plugins {
				items = append(items, fmt.Sprintf("%s@%s (%s)", p.Manifest.ID, p.Manifest.Version, p.Manifest.Runtime))
			}
			fmt.Fprintf(&b, "- Plugins (%d): %s\n", len(items), strings.Join(items, ", "))
		}
	} else {
		b.WriteString("- Plugins: none\n")
	}

	var errs []string
	if msg := strings.TrimSpace(a.updateErr); msg != "" {
		errs = append(errs, "update: "+truncateFeedbackLine(msg, 160))
	}
	if msg := strings.TrimSpace(a.pluginActionErr); msg != "" {
		errs = append(errs, "plugin: "+truncateFeedbackLine(msg, 160))
	}
	if len(errs) > 0 {
		fmt.Fprintf(&b, "- Recent errors: %s\n", strings.Join(errs, " | "))
	}
	return strings.TrimRight(b.String(), "\n")
}

func truncateFeedbackLine(s string, maxRunes int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

func buildFeedbackBody(kind FeedbackKind, desc string, includeDiag bool, diag string) string {
	var b strings.Builder
	desc = strings.TrimSpace(desc)
	switch kind {
	case FeedbackFeature:
		b.WriteString("### Proposal\n\n")
		if desc != "" {
			b.WriteString(desc)
		} else {
			b.WriteString("<!-- Describe the feature or improvement -->")
		}
	case FeedbackPlugin:
		b.WriteString("### Plugin Issue\n\n")
		if desc != "" {
			b.WriteString(desc)
		} else {
			b.WriteString("<!-- Describe the plugin name/ID and what happened -->")
		}
	default:
		b.WriteString("### Description\n\n")
		if desc != "" {
			b.WriteString(desc)
		} else {
			b.WriteString("<!-- Describe what happened and steps to reproduce -->")
		}
	}
	if includeDiag && strings.TrimSpace(diag) != "" {
		b.WriteString("\n\n### Environment\n\n")
		b.WriteString(diag)
	}
	return b.String()
}

// buildFeedbackIssueURL constructs a prefilled GitHub Issues URL. If the full
// encoded URL exceeds maxIssueURLLength, it returns a safe shortened URL with a
// paste placeholder and copiedFull=true so the caller can copy fullBody to clipboard.
func buildFeedbackIssueURL(kind FeedbackKind, rawTitle, desc string, includeDiag bool, diag string) (issueURL string, fullBody string, truncated bool) {
	fullBody = buildFeedbackBody(kind, desc, includeDiag, diag)
	title := strings.TrimSpace(rawTitle)
	if title != "" {
		if !strings.HasPrefix(title, "[") {
			title = kind.titlePrefix() + title
		}
	} else {
		title = kind.titlePrefix()
	}

	encode := func(body string) string {
		q := url.Values{}
		q.Set("labels", kind.label())
		q.Set("title", title)
		q.Set("body", body)
		return issuesNewURL + "?" + q.Encode()
	}

	issueURL = encode(fullBody)
	if len(issueURL) <= maxIssueURLLength {
		return issueURL, fullBody, false
	}

	shortNote := "<!-- The full report was copied to your clipboard. Please press Ctrl+V / Cmd+V to replace this line. -->"
	if includeDiag && strings.TrimSpace(diag) != "" {
		withDiag := shortNote + "\n\n### Environment\n\n" + diag
		if u := encode(withDiag); len(u) <= maxIssueURLLength {
			return u, fullBody, true
		}
	}
	return encode(shortNote), fullBody, true
}

func (a *App) ensureFeedbackSignals() {
	if a.feedbackTitleSig == nil {
		a.feedbackTitleSig = ui.NewSignal("")
	}
	if a.feedbackBodySig == nil {
		a.feedbackBodySig = ui.NewSignal("")
	}
}

func (a *App) renderFeedbackCard(c *ui.Context) {
	a.ensureFeedbackSignals()
	t := tinadecui.CurrentTokens(c)
	diag := a.buildFeedbackDiagnostics()

	renderIconSection(c, iconMessageSq, i18n.T("feedback.title"), i18n.T("feedback.sub"), nil, func() {
		// Category switcher.
		tinadecui.SegmentedTabsControlled(c, int(a.feedbackKind), []string{
			i18n.T("feedback.kind.bug"),
			i18n.T("feedback.kind.feature"),
			i18n.T("feedback.kind.plugin"),
		}, func(idx int) {
			next := FeedbackKind(idx)
			if next != a.feedbackKind {
				a.feedbackKind = next
				a.feedbackNotice = ""
				a.bumpSettings()
			}
		})

		// Title input.
		titlePH := i18n.T("feedback.title.ph.bug")
		if a.feedbackKind == FeedbackFeature {
			titlePH = i18n.T("feedback.title.ph.feature")
		} else if a.feedbackKind == FeedbackPlugin {
			titlePH = i18n.T("feedback.title.ph.plugin")
		}
		ui.TextInput(a.feedbackTitleSig).
			Placeholder(titlePH).
			Style(s.Of(
				s.Width(s.Fill),
				s.Height(36),
				s.Padding(0, 12),
				s.Radius(tinadecui.RadiusControlMD),
				s.Background(t.Raised.Alpha(0.75)),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault),
				s.FontSize(t.Type.Compact),
				s.TextColor(t.TextPrimary),
			))

		// Description textarea.
		ui.TextArea(a.feedbackBodySig).
			Placeholder(i18n.T("feedback.body.ph")).
			Style(s.Of(
				s.Width(s.Fill),
				s.MinHeight(92),
				s.Padding(10, 12),
				s.Radius(tinadecui.RadiusControlMD),
				s.Background(t.Raised.Alpha(0.75)),
				s.BorderWidth(1),
				s.BorderColor(t.BorderDefault),
				s.FontSize(t.Type.Compact),
				s.TextColor(t.TextPrimary),
			))

		// Privacy-transparent diagnostics toggle + preview button.
		renderToggleRowWithDesc(
			c,
			tinadecui.IconShield,
			i18n.T("feedback.diag.title"),
			i18n.T("feedback.diag.desc"),
			a.feedbackIncludeDiag,
			func() {
				a.feedbackIncludeDiag = !a.feedbackIncludeDiag
				a.feedbackNotice = ""
				a.bumpSettings()
			},
		)

		prevIcon := tinadecui.IconChevronRight
		prevLbl := i18n.T("feedback.diag.preview")
		if a.feedbackShowDiag {
			prevIcon = tinadecui.IconChevronDown
			prevLbl = i18n.T("feedback.diag.hide")
		}
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true))).Children(func() {
			tinadecui.ButtonWith(c, prevLbl, tinadecui.ButtonOptions{
				Variant: tinadecui.ButtonGhost,
				Size:    tinadecui.SizeSM,
				Icon:    prevIcon,
				OnClick: func() {
					a.feedbackShowDiag = !a.feedbackShowDiag
					a.bumpSettings()
				},
			})

			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Wrap(true))).Children(func() {
				tinadecui.ButtonWith(c, i18n.T("feedback.copyDiag"), tinadecui.ButtonOptions{
					Variant: tinadecui.ButtonSecondary,
					Size:    tinadecui.SizeSM,
					Icon:    iconCopyDoc,
					OnClick: func() {
						c.WriteClipboard(diag)
						a.feedbackNotice = i18n.T("feedback.notice.copied")
						a.feedbackNoticeWarn = false
						a.bumpSettings()
					},
				})
				tinadecui.ButtonWith(c, i18n.T("feedback.submit"), tinadecui.ButtonOptions{
					Variant: tinadecui.ButtonPrimary,
					Size:    tinadecui.SizeSM,
					Icon:    tinadecui.IconExternalLink,
					OnClick: func() {
						issueURL, fullBody, truncated := buildFeedbackIssueURL(
							a.feedbackKind,
							a.feedbackTitleSig.Peek(),
							a.feedbackBodySig.Peek(),
							a.feedbackIncludeDiag,
							diag,
						)
						if truncated {
							c.WriteClipboard(fullBody)
							a.feedbackNotice = i18n.T("feedback.notice.truncated")
							a.feedbackNoticeWarn = true
						} else {
							a.feedbackNotice = i18n.T("feedback.notice.opened")
							a.feedbackNoticeWarn = false
						}
						c.OpenURL(issueURL)
						a.bumpSettings()
					},
				})
			})
		})

		if a.feedbackShowDiag {
			ui.Box().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(10, 12),
					s.Radius(tinadecui.RadiusControlMD),
					s.Background(t.Raised.Alpha(0.55)),
					s.BorderWidth(1),
					s.BorderColor(t.BorderDefault.Alpha(0.5)),
				)).
				Children(func() {
					ui.Text(diag).Style(s.Of(
						s.FontSize(t.Type.Meta),
						s.TextColor(t.TextSecondary),
						s.LineHeight(1.5),
					))
				})
		}

		if a.feedbackNotice != "" {
			toneBG := t.Success.Alpha(0.10)
			toneBD := t.Success.Alpha(0.28)
			toneFG := t.Success
			toneIcon := tinadecui.IconCheck
			if a.feedbackNoticeWarn {
				toneBG = t.Info.Alpha(0.10)
				toneBD = t.Info.Alpha(0.28)
				toneFG = t.Info
				toneIcon = tinadecui.IconAlert
			}
			ui.Row().
				Style(s.Of(
					s.Width(s.Fill),
					s.Padding(8, 12),
					s.Gap(8),
					s.Align(s.Center),
					s.Radius(tinadecui.RadiusControlMD),
					s.Background(toneBG),
					s.BorderWidth(1),
					s.BorderColor(toneBD),
				)).
				Children(func() {
					ui.Icon(toneIcon).Style(s.Of(s.Size(14), s.TextColor(toneFG), s.NoShrink(true)))
					ui.Text(a.feedbackNotice).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextPrimary), s.Grow(1)))
				})
		}
	})
}
