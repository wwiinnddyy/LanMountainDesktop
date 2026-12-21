package i18n

import (
	"sort"
	"strings"
	"testing"
)

func TestCatalogKeyParityAndNonEmpty(t *testing.T) {
	base := Catalog(LangZhHans)
	if len(base) == 0 {
		t.Fatal("expected non-empty zh-Hans catalog")
	}

	baseKeys := make([]string, 0, len(base))
	for k, v := range base {
		baseKeys = append(baseKeys, k)
		if strings.TrimSpace(v) == "" {
			t.Errorf("zh-Hans key %q is empty", k)
		}
	}
	sort.Strings(baseKeys)

	for _, lang := range []string{LangZhHant, LangEn, LangJa} {
		cat := Catalog(lang)
		if len(cat) == 0 {
			t.Fatalf("expected non-empty %s catalog", lang)
		}
		for _, k := range baseKeys {
			v, ok := cat[k]
			if !ok {
				t.Errorf("%s missing key %q", lang, k)
				continue
			}
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s key %q is empty", lang, k)
			}
			// Format verb parity (%s, %d, etc.)
			if strings.Count(base[k], "%s") != strings.Count(v, "%s") ||
				strings.Count(base[k], "%d") != strings.Count(v, "%d") {
				t.Errorf("%s key %q format verbs mismatch: zh-Hans=%q %s=%q", lang, k, base[k], lang, v)
			}
		}
		for k := range cat {
			if _, ok := base[k]; !ok {
				t.Errorf("%s has orphan extra key %q not in zh-Hans", lang, k)
			}
		}
	}
}

func TestNormalizePreferenceAndResolve(t *testing.T) {
	normCases := []struct {
		in   string
		want string
	}{
		{"", LangAuto},
		{"auto", LangAuto},
		{"SYSTEM", LangAuto},
		{"unknown", LangAuto},
		{"zh", LangZhHans},
		{"zh-CN", LangZhHans},
		{"zh-Hans", LangZhHans},
		{"zh_cn", LangZhHans},
		{"zh-TW", LangZhHant},
		{"zh-HK", LangZhHant},
		{"zh-MO", LangZhHant},
		{"zh-Hant", LangZhHant},
		{"en", LangEn},
		{"en-US", LangEn},
		{"en_GB", LangEn},
		{"ja", LangJa},
		{"ja-JP", LangJa},
	}
	for _, tc := range normCases {
		if got := NormalizePreference(tc.in); got != tc.want {
			t.Errorf("NormalizePreference(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	resolveCases := []struct {
		pref string
		sys  string
		want string
	}{
		{LangAuto, "zh-TW", LangZhHant},
		{LangAuto, "zh-HK", LangZhHant},
		{LangAuto, "zh-Hant-TW", LangZhHant},
		{LangAuto, "zh-CN", LangZhHans},
		{LangAuto, "zh-Hans", LangZhHans},
		{LangAuto, "ja-JP", LangJa},
		{LangAuto, "en-US", LangEn},
		{LangAuto, "fr-FR", LangZhHans},
		{LangAuto, "", LangZhHans},
		{LangEn, "ja-JP", LangEn},
		{LangJa, "en-US", LangJa},
		{LangZhHant, "en-US", LangZhHant},
	}
	for _, tc := range resolveCases {
		if got := Resolve(tc.pref, tc.sys); got != tc.want {
			t.Errorf("Resolve(%q, %q) = %q, want %q", tc.pref, tc.sys, got, tc.want)
		}
	}
}

func TestActiveFallbackAndFormat(t *testing.T) {
	defer SetActive(LangZhHans)

	SetActive(LangEn)
	if Active() != LangEn {
		t.Fatalf("Active() = %q, want %q", Active(), LangEn)
	}
	if got := T("app.title"); got != "LanMountain" {
		t.Fatalf("en app.title = %q", got)
	}
	if got := T("does.not.exist"); got != "does.not.exist" {
		t.Fatalf("missing key fallback = %q", got)
	}
	if got := Tf("updates.status.available", "1.2.3"); !strings.Contains(got, "1.2.3") {
		t.Fatalf("Tf unexpected output: %q", got)
	}

	SetActive(LangJa)
	if Active() != LangJa {
		t.Fatalf("Active() = %q, want %q", Active(), LangJa)
	}
	if got := T("nav.settings"); got != "nav.settings" {
		// unknown key falls back to key itself
		t.Fatalf("unexpected fallback: %q", got)
	}

	SetActive(LangZhHant)
	if Active() != LangZhHant {
		t.Fatalf("Active() = %q, want %q", Active(), LangZhHant)
	}
	if got := T("nav.updates"); got != "關於與更新" {
		t.Fatalf("zh-Hant nav.updates = %q", got)
	}
}
