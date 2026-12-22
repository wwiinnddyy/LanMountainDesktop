package app

import (
	"testing"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestStackedClockAutoRefreshesWithoutSwitchingCards(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	a := New()
	defer a.stopClockTicker()
	a.State.Slots = []grid.Slot{
		{
			ID: "stk-clk", Label: "时钟叠层", Col: 0, Row: 0, ColSpan: 4, RowSpan: 2,
			Items: []grid.StackItem{
				{ID: "clk-1", Label: "数字时钟", Kind: grid.StackItemKindClock, Config: map[string]string{"showSeconds": "true"}},
				{ID: "note-1", Label: "便签", Kind: grid.StackItemKindMarkdownNote},
			},
			ActiveIndex: 0,
		},
	}
	t0 := time.Date(2026, 12, 23, 10, 20, 30, 0, time.Local)
	a.clockSig.Set(t0.Unix())
	a.syncAll()

	tt := ui.NewTester(a.DesktopView, 1280, 720)
	tt.Frame()
	if !tt.HasText("10:20") || !tt.HasText("30") {
		t.Fatalf("expected initial clock 10:20:30 inside stack, texts=%v", tt.Texts())
	}

	// Advance clock by 1 second WITHOUT switching cards -> MUST update live!
	a.clockSig.Set(t0.Add(time.Second).Unix())
	tt.Frame()
	if !tt.HasText("31") {
		t.Fatalf("stacked digital clock froze at :30 instead of updating to :31, texts=%v", tt.Texts())
	}

	// Advance clock by 1 minute -> HH:MM MUST update live!
	a.clockSig.Set(t0.Add(time.Minute).Unix())
	tt.Frame()
	if !tt.HasText("10:21") {
		t.Fatalf("stacked digital clock failed to advance to 10:21, texts=%v", tt.Texts())
	}

	// Static widgets stay at refresh bucket 0 (no needless per-second redraws).
	if got := a.widgetRefreshBucket(grid.StackItem{Kind: grid.StackItemKindMarkdownNote}); got != 0 {
		t.Fatalf("expected static note refresh bucket 0, got %d", got)
	}
	if got := a.widgetRefreshBucket(grid.StackItem{Kind: grid.StackItemKindWhiteboard}); got != 0 {
		t.Fatalf("expected whiteboard refresh bucket 0, got %d", got)
	}

	// Plugin widget with RefreshSeconds=30 buckets cleanly every 30s.
	const plugKind = "plugin:test:ticker"
	a.RegisterWidget(&WidgetProvider{
		Spec:   WidgetSpec{ID: "ticker", Kind: plugKind, Name: "Ticker", Category: WidgetCatTools, RefreshSeconds: 30},
		IsReal: true,
	})
	defer a.UnregisterWidget(plugKind)
	a.clockSig.Set(600)
	b0 := a.widgetRefreshBucket(grid.StackItem{Kind: plugKind})
	a.clockSig.Set(629)
	b1 := a.widgetRefreshBucket(grid.StackItem{Kind: plugKind})
	a.clockSig.Set(630)
	b2 := a.widgetRefreshBucket(grid.StackItem{Kind: plugKind})
	if b0 != b1 || b2 == b1 {
		t.Fatalf("expected RefreshSeconds=30 bucket unchanged at +29s and changed at +30s: b0=%d b1=%d b2=%d", b0, b1, b2)
	}
}

func TestStackAutoRotateBehaviorAndSettingsUI(t *testing.T) {
	defer i18n.SetActive(i18n.LangZhHans)

	a := New()
	defer a.stopClockTicker()
	a.State.Slots = []grid.Slot{
		{
			ID: "stk-rot", Label: "轮换叠层", Col: 0, Row: 0, ColSpan: 4, RowSpan: 2,
			AutoRotate:        true,
			RotateIntervalSec: 300, // 5 minutes
			Items: []grid.StackItem{
				{ID: "c1", Label: "数字时钟", Kind: grid.StackItemKindClock},
				{ID: "c2", Label: "世界时钟", Kind: grid.StackItemKindWorldClock},
			},
			ActiveIndex: 0,
		},
	}
	a.syncAll()

	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)
	// Initial seed must NOT flip immediately.
	if n := a.checkAutoRotateStacks(base); n != 0 || a.State.Slots[0].ActiveIndex != 0 {
		t.Fatalf("expected initial seed without immediate switch, rotated=%d idx=%d", n, a.State.Slots[0].ActiveIndex)
	}
	// Just before 5 min -> still card 0.
	if n := a.checkAutoRotateStacks(base.Add(299 * time.Second)); n != 0 {
		t.Fatalf("rotated too early at 299s: %d", n)
	}
	// Pause during EditMode.
	a.State.EditMode = true
	if n := a.checkAutoRotateStacks(base.Add(305 * time.Second)); n != 0 {
		t.Fatalf("should pause auto-rotate during EditMode")
	}
	a.State.EditMode = false

	// At 5 min -> rotates smoothly to card 1.
	if n := a.checkAutoRotateStacks(base.Add(300 * time.Second)); n != 1 || a.State.Slots[0].ActiveIndex != 1 {
		t.Fatalf("expected rotate to card 1 at 300s, rotated=%d idx=%d", n, a.State.Slots[0].ActiveIndex)
	}

	// Manual switch back to card 0 resets timer so it doesn't double-jump right away.
	if !a.State.StepStack("stk-rot", -1, true) {
		t.Fatal("manual StepStack failed")
	}
	if n := a.checkAutoRotateStacks(base.Add(310 * time.Second)); n != 0 {
		t.Fatalf("expected manual switch to reset rotation timer")
	}
	if n := a.checkAutoRotateStacks(base.Add(610 * time.Second)); n != 1 || a.State.Slots[0].ActiveIndex != 1 {
		t.Fatalf("expected rotate 300s after manual switch, rotated=%d idx=%d", n, a.State.Slots[0].ActiveIndex)
	}

	// Verify AutoRotate controls render cleanly inside Widget Settings window.
	a.widgetSettingsSlotID = "stk-rot"
	ws := ui.NewTester(a.WidgetSettingsView, 860, 620)
	ws.Frame()
	for _, want := range []string{"叠放自动切换", "自动轮换卡片", "5 分钟"} {
		if !ws.HasText(want) {
			t.Fatalf("expected %q in WidgetSettingsView for stacked slot, texts=%v", want, ws.Texts())
		}
	}
}
