// Package i18n provides lightweight, zero-dependency, live-switchable
// internationalization for 阑山桌面 (zh-Hans, zh-Hant, en, ja).
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Supported language preference values stored in layout.json.
const (
	LangAuto   = "auto"
	LangZhHans = "zh-Hans"
	LangZhHant = "zh-Hant"
	LangEn     = "en"
	LangJa     = "ja"
)

// Option describes one selectable UI language.
type Option struct {
	Code  string // "auto", "zh-Hans", "zh-Hant", "en", "ja"
	Label string // Native display name (always readable regardless of active locale)
}

// Options returns all supported language choices for Settings.
func Options() []Option {
	return []Option{
		{Code: LangAuto, Label: "Auto"},
		{Code: LangZhHans, Label: "简体中文"},
		{Code: LangZhHant, Label: "繁體中文"},
		{Code: LangEn, Label: "English"},
		{Code: LangJa, Label: "日本語"},
	}
}

var (
	catalogs = map[string]map[string]string{
		LangZhHans: zhHansMessages,
		LangZhHant: zhHantMessages,
		LangEn:     enMessages,
		LangJa:     jaMessages,
	}
	activeLang atomic.Value // string (resolved concrete BCP-47 tag)
)

func init() {
	activeLang.Store(LangZhHans)
}

// NormalizePreference validates a persisted language preference string.
func NormalizePreference(pref string) string {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "", "auto", "system":
		return LangAuto
	case "zh-hant", "zh-tw", "zh-hk", "zh-mo", "zh_tw", "zh_hk":
		return LangZhHant
	case "zh", "zh-hans", "zh-cn", "zh-sg", "zh_cn":
		return LangZhHans
	case "en", "en-us", "en-gb", "en_us", "en_gb":
		return LangEn
	case "ja", "ja-jp", "ja_jp":
		return LangJa
	default:
		return LangAuto
	}
}

// Resolve maps a preference ("auto" or concrete tag) and optional system tag
// into a concrete supported locale tag.
func Resolve(pref, systemLocale string) string {
	norm := NormalizePreference(pref)
	if norm != LangAuto {
		return norm
	}
	sys := strings.ToLower(strings.TrimSpace(systemLocale))
	switch {
	case strings.HasPrefix(sys, "zh-hant") || strings.HasPrefix(sys, "zh-tw") || strings.HasPrefix(sys, "zh-hk") || strings.HasPrefix(sys, "zh-mo"):
		return LangZhHant
	case strings.HasPrefix(sys, "zh"):
		return LangZhHans
	case strings.HasPrefix(sys, "ja"):
		return LangJa
	case strings.HasPrefix(sys, "en"):
		return LangEn
	default:
		return LangZhHans
	}
}

// SetActive sets the active resolved locale tag immediately.
func SetActive(tag string) {
	resolved := Resolve(tag, "")
	activeLang.Store(resolved)
}

// Active returns the currently active resolved locale tag.
func Active() string {
	if v, ok := activeLang.Load().(string); ok && v != "" {
		return v
	}
	return LangZhHans
}

// T looks up key in the active locale catalog, falling back to zh-Hans and then key.
func T(key string) string {
	lang := Active()
	if cat, ok := catalogs[lang]; ok {
		if msg, found := cat[key]; found {
			return msg
		}
	}
	if msg, found := zhHansMessages[key]; found {
		return msg
	}
	return key
}

// Tf looks up key and formats it with fmt.Sprintf.
func Tf(key string, args ...any) string {
	return fmt.Sprintf(T(key), args...)
}

// Catalog returns a copy of the message map for tag (for tests/diagnostics).
func Catalog(tag string) map[string]string {
	src := catalogs[tag]
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
