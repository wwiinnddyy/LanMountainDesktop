package app

import (
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var stackRotatePresets = []struct {
	sec      int
	labelKey string
}{
	{30, "stack.rotate.30s"},
	{60, "stack.rotate.1m"},
	{180, "stack.rotate.3m"},
	{300, "stack.rotate.5m"},
	{600, "stack.rotate.10m"},
	{1800, "stack.rotate.30m"},
}

func (a *App) updateSlotAutoRotate(slotID string, fn func(*grid.Slot)) {
	list, idx, _ := a.State.slotPtrAndSlice(slotID)
	if list == nil || idx < 0 {
		return
	}
	fn(&(*list)[idx])
	a.markStackRotated(slotID, time.Now())
	a.State.SaveLayout()
	a.bumpSettings()
	a.bumpWidgetSettings()
}

func (a *App) renderStackAutoRotateCard(c *ui.Context, t tinadecui.Tokens, sl grid.Slot) {
	slotID := sl.ID
	enabled := sl.AutoRotate
	interval := sl.EffectiveRotateInterval()
	a.settingsCard(t, i18n.T("stack.rotate.title"), func() {
		a.widgetConfigToggleRow(c, t, i18n.T("stack.rotate.toggle"), i18n.T("stack.rotate.desc"), enabled, func(next bool) {
			a.updateSlotAutoRotate(slotID, func(s2 *grid.Slot) {
				s2.AutoRotate = next
				if next && s2.RotateIntervalSec < 10 {
					s2.RotateIntervalSec = grid.DefaultStackRotateSec
				}
			})
		})
		if enabled {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Margin(2, 0, 0, 0))).Children(func() {
				ui.Text(i18n.T("stack.rotate.interval")).Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.FontWeight(s.Medium),
					s.TextColor(t.TextSecondary),
				))
				ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true))).Children(func() {
					for _, pr := range stackRotatePresets {
						p := pr
						tinadecui.TagPill(c, i18n.T(p.labelKey), interval == p.sec, func() {
							a.updateSlotAutoRotate(slotID, func(s2 *grid.Slot) {
								s2.RotateIntervalSec = p.sec
							})
						})
					}
				})
			})
		}
	})
}
