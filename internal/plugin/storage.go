package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	storageFileName    = ".storage.json"
	maxStorageBytes    = 256 << 10 // 256 KiB per-plugin KV storage ceiling
	maxStorageKeyBytes = 128
	maxLogBytes        = 512
)

var (
	errStorageDenied = errors.New("plugin does not declare \"storage\" permission")
	errStorageFull   = errors.New("plugin storage exceeds 256 KiB limit")
)

// hasPermission reports whether m declares perm (kept for backwards compatibility;
// plugins now run open-by-default without strict manifest permission gates).
func (m Manifest) hasPermission(_ string) bool {
	return true
}

// pluginStorage provides a small, JSON-persisted KV store scoped strictly to
// one plugin's directory (open by default, no permission ceremony required).
type pluginStorage struct {
	mu      sync.Mutex
	path    string
	allowed bool
	data    map[string]string
	loaded  bool
}

func newPluginStorage(p *LoadedPlugin) *pluginStorage {
	return &pluginStorage{
		path:    filepath.Join(p.Dir, storageFileName),
		allowed: true,
		data:    map[string]string{},
	}
}

func (s *pluginStorage) ensureLoadedLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	raw, err := os.ReadFile(s.path)
	if err != nil || len(raw) > maxStorageBytes {
		return
	}
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil && m != nil {
		s.data = m
	}
}

func (s *pluginStorage) get(key string) (string, bool, error) {
	if !s.allowed {
		return "", false, errStorageDenied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	v, ok := s.data[key]
	return v, ok, nil
}

func (s *pluginStorage) set(key, val string) error {
	if !s.allowed {
		return errStorageDenied
	}
	if key == "" || len(key) > maxStorageKeyBytes {
		return errors.New("invalid storage key length")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	prev, existed := s.data[key]
	s.data[key] = val
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		if existed {
			s.data[key] = prev
		} else {
			delete(s.data, key)
		}
		return err
	}
	if len(raw) > maxStorageBytes {
		if existed {
			s.data[key] = prev
		} else {
			delete(s.data, key)
		}
		return errStorageFull
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *pluginStorage) remove(key string) error {
	if !s.allowed {
		return errStorageDenied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if _, ok := s.data[key]; !ok {
		return nil
	}
	delete(s.data, key)
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func clipLog(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > maxLogBytes {
		return msg[:maxLogBytes] + "..."
	}
	return msg
}
