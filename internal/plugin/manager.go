package plugin

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// DefaultPluginsDir returns the per-user plugins directory (%APPDATA%\LanMountainDesktop\plugins).
func DefaultPluginsDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LanMountainDesktop", "plugins"), nil
}

// LoadedPlugin represents one discovered plugin directory inside PluginsDir.
type LoadedPlugin struct {
	Manifest Manifest
	Dir      string
	Enabled  bool
	Runtime  Runtime
	Hooks    HostHooks
	LoadErr  string
}

// Manager discovers, validates, installs, enables/disables, and uninstalls
// external JS and Wasm plugins. Changes take effect cleanly on next restart.
type Manager struct {
	mu              sync.RWMutex
	dir             string
	factories       map[string]RuntimeFactory
	plugins         []*LoadedPlugin
	disabled        map[string]bool
	pendingRestart  bool
	hooks           HostHooks
	onDisabledSaved func([]string)
}

// NewManager constructs a plugin Manager rooted at dir.
func NewManager(dir string, disabledIDs []string) *Manager {
	dis := map[string]bool{}
	for _, id := range disabledIDs {
		if id != "" {
			dis[id] = true
		}
	}
	return &Manager{
		dir:       dir,
		factories: map[string]RuntimeFactory{},
		disabled:  dis,
	}
}

// RegisterRuntime registers a runtime factory (e.g. "js" -> goja, "wasm" -> wazero).
func (m *Manager) RegisterRuntime(name string, f RuntimeFactory) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.factories == nil {
		m.factories = map[string]RuntimeFactory{}
	}
	m.factories[strings.ToLower(strings.TrimSpace(name))] = f
}

// HasRuntime reports whether a runtime factory has been registered for name.
func (m *Manager) HasRuntime(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.factories[strings.ToLower(strings.TrimSpace(name))]
	return ok && f != nil
}

// SetDisabledPersistence registers a callback invoked whenever disabled plugin IDs change.
func (m *Manager) SetDisabledPersistence(fn func([]string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onDisabledSaved = fn
}

// SetHostHooks registers host callbacks exposed to plugins (open/close windows,
// open browser URLs, and refresh widgets).
func (m *Manager) SetHostHooks(hooks HostHooks) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hooks = hooks
	for _, p := range m.plugins {
		p.Hooks = hooks
	}
}

// Dir returns the managed plugins directory path.
func (m *Manager) Dir() string {
	return m.dir
}

// EnsureDir creates the plugins directory if it does not yet exist.
func (m *Manager) EnsureDir() error {
	if m.dir == "" {
		return errors.New("plugins directory not configured")
	}
	return os.MkdirAll(m.dir, 0o755)
}

// PendingRestart reports whether an install, uninstall, or enable/disable change
// is waiting for an application restart to take effect.
func (m *Manager) PendingRestart() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.pendingRestart
}

// DisabledIDs returns a sorted slice of disabled plugin IDs for persistence.
func (m *Manager) DisabledIDs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]string, 0, len(m.disabled))
	for id, off := range m.disabled {
		if off {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Plugins returns a snapshot slice of all discovered plugins sorted by name.
func (m *Manager) Plugins() []*LoadedPlugin {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*LoadedPlugin, len(m.plugins))
	copy(out, m.plugins)
	return out
}

// Scan inspects m.dir once on startup, validates every manifest.json, and
// initializes runtimes for enabled plugins. Errors are isolated per plugin.
func (m *Manager) Scan() error {
	if err := m.EnsureDir(); err != nil {
		return err
	}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return err
	}

	m.mu.Lock()
	factories := make(map[string]RuntimeFactory, len(m.factories))
	for k, v := range m.factories {
		factories[k] = v
	}
	disabled := make(map[string]bool, len(m.disabled))
	for k, v := range m.disabled {
		disabled[k] = v
	}
	m.mu.Unlock()

	found := make([]*LoadedPlugin, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		pDir := filepath.Join(m.dir, entry.Name())
		manifest, err := LoadManifest(pDir)
		if err != nil {
			found = append(found, &LoadedPlugin{
				Manifest: Manifest{ID: entry.Name(), Name: entry.Name()},
				Dir:      pDir,
				Enabled:  false,
				LoadErr:  err.Error(),
			})
			continue
		}
		entryPath := filepath.Join(pDir, filepath.FromSlash(manifest.Entry))
		m.mu.RLock()
		hooks := m.hooks
		m.mu.RUnlock()
		lp := &LoadedPlugin{
			Manifest: manifest,
			Dir:      pDir,
			Enabled:  !disabled[manifest.ID],
			Hooks:    hooks,
		}
		if _, err := os.Stat(entryPath); err != nil {
			lp.LoadErr = fmt.Sprintf("missing entry file %q", manifest.Entry)
		} else if lp.Enabled {
			if factory, ok := factories[manifest.Runtime]; ok && factory != nil {
				rt, rtErr := factory(lp)
				if rtErr != nil {
					lp.LoadErr = rtErr.Error()
				} else {
					lp.Runtime = rt
				}
			} else {
				lp.LoadErr = fmt.Sprintf("未注册 %s 运行时", strings.ToUpper(manifest.Runtime))
			}
		}
		found = append(found, lp)
	}

	sort.Slice(found, func(i, j int) bool {
		return found[i].Manifest.Name < found[j].Manifest.Name
	})

	m.mu.Lock()
	m.plugins = found
	m.mu.Unlock()
	return nil
}

// SetEnabled marks a plugin enabled/disabled for the next startup and persists it.
func (m *Manager) SetEnabled(pluginID string, enabled bool) {
	var snapshot []string
	var cb func([]string)
	m.mu.Lock()
	if enabled {
		delete(m.disabled, pluginID)
	} else {
		m.disabled[pluginID] = true
	}
	for _, p := range m.plugins {
		if p.Manifest.ID == pluginID {
			p.Enabled = enabled
		}
	}
	m.pendingRestart = true
	cb = m.onDisabledSaved
	snapshot = make([]string, 0, len(m.disabled))
	for id, off := range m.disabled {
		if off {
			snapshot = append(snapshot, id)
		}
	}
	sort.Strings(snapshot)
	m.mu.Unlock()
	if cb != nil {
		cb(snapshot)
	}
}

// InstallFromZip validates and safely extracts a .lmdpkg / .zip package into m.dir.
// Supports both root-level manifest.json and single top-level wrapper folder zips.
func (m *Manager) InstallFromZip(zipPath string) (Manifest, error) {
	if err := m.EnsureDir(); err != nil {
		return Manifest{}, err
	}
	tmp, err := os.MkdirTemp("", "lmd-plugin-*")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(tmp)

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("open package: %w", err)
	}
	defer zr.Close()

	cleanRoot := filepath.Clean(tmp) + string(os.PathSeparator)
	for _, f := range zr.File {
		name := filepath.FromSlash(f.Name)
		if name == "" || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return Manifest{}, fmt.Errorf("unsafe archive entry %q", f.Name)
		}
		dst := filepath.Clean(filepath.Join(tmp, name))
		if !strings.HasPrefix(dst, cleanRoot) && dst != filepath.Clean(tmp) {
			return Manifest{}, fmt.Errorf("archive entry escapes destination: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return Manifest{}, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return Manifest{}, err
		}
		if err := extractZipFile(f, dst); err != nil {
			return Manifest{}, err
		}
	}

	srcDir, err := locateManifestRoot(tmp)
	if err != nil {
		return Manifest{}, err
	}
	return m.InstallFromDir(srcDir)
}

func extractZipFile(f *zip.File, dst string) error {
	const maxPluginFileBytes = 64 << 20 // 64 MiB safety ceiling per file
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, io.LimitReader(rc, maxPluginFileBytes))
	return err
}

func locateManifestRoot(root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "manifest.json")); err == nil {
		return root, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "__MACOSX" {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	if len(dirs) == 1 {
		if _, err := os.Stat(filepath.Join(dirs[0], "manifest.json")); err == nil {
			return dirs[0], nil
		}
	}
	return "", errors.New("未在插件包中找到 manifest.json")
}

// InstallFromDir validates srcDir/manifest.json and copies it cleanly into m.dir/<id>.
func (m *Manager) InstallFromDir(srcDir string) (Manifest, error) {
	if err := m.EnsureDir(); err != nil {
		return Manifest{}, err
	}
	manifest, err := LoadManifest(srcDir)
	if err != nil {
		return Manifest{}, err
	}
	entryPath := filepath.Join(srcDir, filepath.FromSlash(manifest.Entry))
	if _, err := os.Stat(entryPath); err != nil {
		return Manifest{}, fmt.Errorf("entry file %q not found", manifest.Entry)
	}
	dstDir := filepath.Join(m.dir, manifest.ID)
	stageDir := dstDir + ".installing"
	_ = os.RemoveAll(stageDir)
	if err := copyDir(srcDir, stageDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return Manifest{}, err
	}
	_ = os.RemoveAll(dstDir)
	if err := os.Rename(stageDir, dstDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return Manifest{}, err
	}

	m.mu.Lock()
	m.pendingRestart = true
	// Update live list metadata cleanly so Settings reflects the new install immediately.
	replaced := false
	entry := &LoadedPlugin{Manifest: manifest, Dir: dstDir, Enabled: !m.disabled[manifest.ID]}
	for i := range m.plugins {
		if m.plugins[i].Manifest.ID == manifest.ID {
			m.plugins[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		m.plugins = append(m.plugins, entry)
	}
	sort.Slice(m.plugins, func(i, j int) bool {
		return m.plugins[i].Manifest.Name < m.plugins[j].Manifest.Name
	})
	m.mu.Unlock()
	return manifest, nil
}

// Uninstall removes pluginID's directory from disk and flags restart required.
func (m *Manager) Uninstall(pluginID string) error {
	if !isSafeID(pluginID) {
		return fmt.Errorf("invalid plugin id %q", pluginID)
	}
	target := filepath.Join(m.dir, pluginID)
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	var cb func([]string)
	var snapshot []string
	m.mu.Lock()
	delete(m.disabled, pluginID)
	next := m.plugins[:0]
	for _, p := range m.plugins {
		if p.Manifest.ID == pluginID {
			if p.Runtime != nil {
				_ = p.Runtime.Close()
			}
			continue
		}
		next = append(next, p)
	}
	m.plugins = next
	m.pendingRestart = true
	cb = m.onDisabledSaved
	snapshot = make([]string, 0, len(m.disabled))
	for id, off := range m.disabled {
		if off {
			snapshot = append(snapshot, id)
		}
	}
	sort.Strings(snapshot)
	m.mu.Unlock()
	if cb != nil {
		cb(snapshot)
	}
	return nil
}

// CloseAll shuts down every active plugin runtime cleanly on app exit.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.plugins {
		if p.Runtime != nil {
			_ = p.Runtime.Close()
			p.Runtime = nil
		}
	}
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}
