package plugin

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func validJSManifest() Manifest {
	return Manifest{
		ID:          "com.example.hello",
		Name:        "你好插件",
		Version:     "1.0.0",
		Author:      "开发者",
		Description: "双运行时骨架测试插件",
		Runtime:     RuntimeJS,
		Entry:       "main.js",
		Permissions: []string{"storage"},
		Widgets: []WidgetDef{
			{
				ID:      "hello",
				Name:    "问候卡",
				Summary: "显示问候文字",
				SettingsSchema: []SettingField{
					{Key: "greeting", Label: "问候语", Type: "text", Default: "你好"},
					{Key: "showIcon", Label: "显示图标", Type: "bool", Default: "true"},
				},
			},
		},
	}
}

func makeZip(t *testing.T, dst string, files map[string]string) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestManifestValidate(t *testing.T) {
	// Valid JS manifest gets default version, category, and variant.
	m := validJSManifest()
	if err := m.Validate(); err != nil {
		t.Fatalf("expected valid JS manifest, got: %v", err)
	}
	if m.ManifestVersion != CurrentManifestVersion || len(m.Widgets[0].Variants) != 1 {
		t.Fatalf("expected defaulted version & variant, got %+v", m)
	}

	// Valid Wasm manifest.
	w := validJSManifest()
	w.ID = "com.example.dial"
	w.Runtime = "WASM"
	w.Entry = "bin/widget.wasm"
	if err := w.Validate(); err != nil || w.Runtime != RuntimeWasm {
		t.Fatalf("expected valid normalized Wasm manifest, got runtime=%q err=%v", w.Runtime, err)
	}

	// Reject bad ID, unsupported runtime, and path traversal entry.
	badID := validJSManifest()
	badID.ID = "../evil"
	if err := badID.Validate(); err == nil {
		t.Fatal("expected bad id rejected")
	}

	badRT := validJSManifest()
	badRT.Runtime = "python"
	if err := badRT.Validate(); err == nil {
		t.Fatal("expected unsupported runtime rejected")
	}

	badEntry := validJSManifest()
	badEntry.Entry = "../secret.js"
	if err := badEntry.Validate(); err == nil {
		t.Fatal("expected path traversal entry rejected")
	}

	badSetting := validJSManifest()
	badSetting.Widgets[0].SettingsSchema[0].Type = "unknown"
	if err := badSetting.Validate(); err == nil {
		t.Fatal("expected unsupported setting type rejected")
	}
}

func TestManagerInstallScanToggleUninstall(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	var savedDisabled []string
	mgr := NewManager(pluginsDir, nil)
	mgr.SetDisabledPersistence(func(ids []string) {
		savedDisabled = append([]string(nil), ids...)
	})

	manifest := validJSManifest()
	rawManifest, _ := json.MarshalIndent(manifest, "", "  ")

	// Reject zip-slip archive.
	evilZip := filepath.Join(t.TempDir(), "evil.lmdpkg")
	makeZip(t, evilZip, map[string]string{
		"../escape.txt": "bad",
	})
	if _, err := mgr.InstallFromZip(evilZip); err == nil {
		t.Fatal("expected zip-slip package rejected")
	}

	// Accept single top-level wrapper folder zip.
	pkgZip := filepath.Join(t.TempDir(), "hello.lmdpkg")
	makeZip(t, pkgZip, map[string]string{
		"hello-plugin/manifest.json": string(rawManifest),
		"hello-plugin/main.js":       "export function render() { return { type: 'text', text: 'hi' }; }",
	})
	got, err := mgr.InstallFromZip(pkgZip)
	if err != nil {
		t.Fatalf("InstallFromZip failed: %v", err)
	}
	if got.ID != manifest.ID {
		t.Fatalf("expected installed id %q, got %q", manifest.ID, got.ID)
	}
	if !mgr.PendingRestart() {
		t.Fatal("expected PendingRestart=true after install")
	}

	// Disable persists via callback.
	mgr.SetEnabled(manifest.ID, false)
	if !reflect.DeepEqual(savedDisabled, []string{manifest.ID}) {
		t.Fatalf("expected disabled persistence [%q], got %v", manifest.ID, savedDisabled)
	}

	// Fresh scan respects disabled list & isolates missing runtime gracefully.
	mgr2 := NewManager(pluginsDir, savedDisabled)
	if err := mgr2.Scan(); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	list := mgr2.Plugins()
	if len(list) != 1 || list[0].Enabled {
		t.Fatalf("expected 1 disabled plugin after rescan, got %+v", list)
	}

	// Uninstall removes directory and clears disabled state.
	if err := mgr.Uninstall(manifest.ID); err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, manifest.ID)); !os.IsNotExist(err) {
		t.Fatalf("expected plugin dir removed, err=%v", err)
	}
	if len(savedDisabled) != 0 {
		t.Fatalf("expected disabled ID cleared on uninstall, got %v", savedDisabled)
	}
}
