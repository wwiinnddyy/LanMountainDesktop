// Package plugin defines the unified dual-runtime (JS + Wasm) plugin manifest,
// declarative UI/Canvas DSL, settings schema, runtime interface, and safe
// install/scan/enable/uninstall manager for 阑山桌面.
package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Supported plugin execution runtimes.
const (
	RuntimeJS   = "js"
	RuntimeWasm = "wasm"
)

// Supported manifest schema version.
const CurrentManifestVersion = 1

// WidgetKind returns the globally namespaced StackItem.Kind for a plugin widget.
func WidgetKind(pluginID, widgetID string) string {
	return "plugin:" + pluginID + ":" + widgetID
}

// Manifest describes a 阑山桌面 plugin package stored inside manifest.json.
type Manifest struct {
	ManifestVersion int         `json:"manifestVersion,omitempty"`
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Version         string      `json:"version"`
	Author          string      `json:"author,omitempty"`
	Description     string      `json:"description,omitempty"`
	Runtime         string      `json:"runtime"` // "js" or "wasm"
	Entry           string      `json:"entry"`   // relative path inside plugin dir
	Permissions     []string    `json:"permissions,omitempty"`
	Widgets         []WidgetDef `json:"widgets"`
}

// WidgetDef declares one widget exported by a plugin.
type WidgetDef struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Category       string         `json:"category,omitempty"`
	Summary        string         `json:"summary,omitempty"`
	Icon           string         `json:"icon,omitempty"` // optional relative SVG path or built-in token name
	Proportional   bool           `json:"proportional,omitempty"`
	RefreshSeconds int            `json:"refreshSeconds,omitempty"`
	Variants       []VariantDef   `json:"variants,omitempty"`
	SettingsSchema []SettingField `json:"settingsSchema,omitempty"`
}

// VariantDef declares an initial or preset grid span for a plugin widget.
type VariantDef struct {
	ColSpan     int    `json:"colSpan"`
	RowSpan     int    `json:"rowSpan"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// SettingField declares a single auto-rendered configuration field in the
// standalone Widget Settings window.
type SettingField struct {
	Key     string          `json:"key"`
	Label   string          `json:"label"`
	Desc    string          `json:"desc,omitempty"`
	Type    string          `json:"type"` // "bool", "text", "number", "select", "color"
	Default string          `json:"default,omitempty"`
	Min     float64         `json:"min,omitempty"`
	Max     float64         `json:"max,omitempty"`
	Step    float64         `json:"step,omitempty"`
	Options []SettingOption `json:"options,omitempty"`
}

// SettingOption describes one selectable choice inside a "select" SettingField.
type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// LoadManifest reads, parses, and validates manifest.json from dir.
func LoadManifest(dir string) (Manifest, error) {
	path := filepath.Join(dir, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest.json: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest.json: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks manifest integrity, safe identifiers, entry paths, and widget definitions.
func (m *Manifest) Validate() error {
	if m.ManifestVersion == 0 {
		m.ManifestVersion = CurrentManifestVersion
	}
	if !isSafeID(m.ID) {
		return fmt.Errorf("invalid plugin id %q (use a-z, 0-9, '.', '_', '-')", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("manifest missing name")
	}
	if strings.TrimSpace(m.Version) == "" {
		return errors.New("manifest missing version")
	}
	m.Runtime = strings.ToLower(strings.TrimSpace(m.Runtime))
	if m.Runtime != RuntimeJS && m.Runtime != RuntimeWasm {
		return fmt.Errorf("unsupported runtime %q (expected %q or %q)", m.Runtime, RuntimeJS, RuntimeWasm)
	}
	if err := validateRelPath(m.Entry); err != nil {
		return fmt.Errorf("invalid entry %q: %w", m.Entry, err)
	}
	if len(m.Widgets) == 0 {
		return errors.New("manifest must declare at least one widget")
	}
	seen := map[string]bool{}
	for i := range m.Widgets {
		w := &m.Widgets[i]
		if !isSafeID(w.ID) {
			return fmt.Errorf("invalid widget id %q", w.ID)
		}
		if seen[w.ID] {
			return fmt.Errorf("duplicate widget id %q", w.ID)
		}
		seen[w.ID] = true
		if strings.TrimSpace(w.Name) == "" {
			return fmt.Errorf("widget %q missing name", w.ID)
		}
		if w.Category == "" {
			w.Category = "tools"
		}
		if len(w.Variants) == 0 {
			lbl := "自由缩放"
			if w.Proportional {
				lbl = "2×2"
			}
			w.Variants = []VariantDef{{ColSpan: 2, RowSpan: 2, Label: lbl}}
		}
		for j := range w.Variants {
			v := &w.Variants[j]
			if v.ColSpan < 1 {
				v.ColSpan = 1
			}
			if v.RowSpan < 1 {
				v.RowSpan = 1
			}
			if strings.TrimSpace(v.Label) == "" {
				v.Label = fmt.Sprintf("%d×%d", v.ColSpan, v.RowSpan)
			}
		}
		for j := range w.SettingsSchema {
			f := &w.SettingsSchema[j]
			if strings.TrimSpace(f.Key) == "" || strings.TrimSpace(f.Label) == "" {
				return fmt.Errorf("widget %q setting field #%d missing key or label", w.ID, j+1)
			}
			switch f.Type {
			case "bool", "text", "number", "select", "color":
			default:
				return fmt.Errorf("widget %q setting %q has unsupported type %q", w.ID, f.Key, f.Type)
			}
		}
	}
	return nil
}

func isSafeID(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '_' || ch == '-'
		if !ok {
			return false
		}
	}
	return !strings.Contains(s, "..")
}

func validateRelPath(p string) error {
	p = strings.TrimSpace(p)
	if p == "" {
		return errors.New("empty path")
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return errors.New("must be relative")
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return errors.New("must stay inside plugin directory")
	}
	return nil
}
