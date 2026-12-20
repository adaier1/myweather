// Package settings persists data-source settings saved through the web UI.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"weather-bigscreen/internal/config"
)

// Store reads and writes runtime overrides as a JSON file. A store with an
// empty path is memory-only: Save succeeds without touching the filesystem.
type Store struct {
	path string
	mu   sync.Mutex
}

// NewStore creates a store for path. Empty path or "none"/"memory" disables
// persistence.
func NewStore(path string) *Store {
	p := strings.TrimSpace(path)
	switch strings.ToLower(p) {
	case "", "none", "off", "memory", "disabled":
		p = ""
	}
	return &Store{path: p}
}

// Path returns the configured settings file path (empty when memory-only).
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Persistent reports whether settings are written to disk.
func (s *Store) Persistent() bool {
	return s != nil && s.path != ""
}

// Load returns persisted overrides. A missing file is not an error.
func (s *Store) Load() (config.Overrides, bool, error) {
	var ov config.Overrides
	if s == nil || s.path == "" {
		return ov, false, nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ov, false, nil
		}
		return ov, false, fmt.Errorf("read settings file: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return ov, false, nil
	}
	if err := json.Unmarshal(data, &ov); err != nil {
		return ov, false, fmt.Errorf("decode settings file: %w", err)
	}
	return ov, true, nil
}

// Save writes overrides atomically with owner-only permissions. The file
// contains API keys in plain text; protect the mounted volume accordingly.
func (s *Store) Save(ov config.Overrides) error {
	if s == nil || s.path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	data, err := json.MarshalIndent(ov, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	data = append(data, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write settings file: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace settings file: %w", err)
	}
	_ = os.Chmod(s.path, 0o600)
	return nil
}
