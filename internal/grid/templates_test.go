package grid

import "testing"

func TestBuildTemplateSlotsResponsiveAndNonOverlapping(t *testing.T) {
	cfg := DefaultConfig()
	cases := []struct {
		name           string
		w, h           float32
		allowMultiPage bool
	}{
		{"desktop_1080p", 1920, 980, true},
		{"desktop_default", 1320, 794, true},
		{"desktop_compact", 960, 600, true},
		{"board_default", 1320, 770, false},
		{"board_square", 640, 530, false},
		{"board_portrait", 420, 630, false},
	}

	for _, tpl := range BuiltInTemplates() {
		for _, tc := range cases {
			lay := cfg.ComputeLayout(tc.w, tc.h)
			slots, pages := BuildTemplateSlots(tpl, lay, "t-", tc.allowMultiPage)
			if tpl.ID == TemplateBlank {
				if len(slots) != 0 || pages != 1 {
					t.Fatalf("blank template on %s: want 0 slots / 1 page, got %d / %d", tc.name, len(slots), pages)
				}
				continue
			}
			if len(slots) == 0 {
				t.Fatalf("template %s on %s (%dx%d): produced 0 slots", tpl.ID, tc.name, lay.Cols, lay.Rows)
			}
			if !tc.allowMultiPage && pages != 1 {
				t.Fatalf("template %s on %s (single page): got %d pages", tpl.ID, tc.name, pages)
			}
			// Verify every slot fits bounds and never overlaps another slot on the same page.
			for i, a := range slots {
				if a.Col < 0 || a.Row < 0 || a.Col+a.ColSpan > lay.Cols || a.Row+a.RowSpan > lay.Rows {
					t.Fatalf("template %s on %s (%dx%d): slot %s out of bounds (%d,%d %dx%d)",
						tpl.ID, tc.name, lay.Cols, lay.Rows, a.ID, a.Col, a.Row, a.ColSpan, a.RowSpan)
				}
				if a.ActiveItem().Kind == "" {
					t.Fatalf("template %s on %s: slot %s must use a real built-in widget kind", tpl.ID, tc.name, a.ID)
				}
				for j := i + 1; j < len(slots); j++ {
					b := slots[j]
					if a.Page != b.Page {
						continue
					}
					if a.Col < b.Col+b.ColSpan && b.Col < a.Col+a.ColSpan && a.Row < b.Row+b.RowSpan && b.Row < a.Row+a.RowSpan {
						t.Fatalf("template %s on %s: slot %s overlaps %s on page %d", tpl.ID, tc.name, a.ID, b.ID, a.Page)
					}
				}
			}
		}
	}
}
