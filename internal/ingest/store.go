package ingest

import (
	stdjson "encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	json "github.com/gabrielmoura/nostr-relay-server/internal/jsonx"
	"github.com/nbd-wtf/go-nostr"
)

// StateVersion is the on-disk schema version of the ingest state file.
const StateVersion = 1

// Store persists the operator-edited settings so panel changes survive a
// restart. Writes are atomic (temp file + rename) and use 0600 permissions.
type Store struct {
	path string
	mu   sync.Mutex
}

type persistedState struct {
	Version   int            `json:"version"`
	Enabled   bool           `json:"enabled"`
	Relays    []string       `json:"relays"`
	Filters   []nostr.Filter `json:"filters"`
	UserAgent string         `json:"user_agent"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// NewStore returns a store rooted at path. An empty path falls back to
// DefaultStateFile.
func NewStore(path string) *Store {
	value := strings.TrimSpace(path)
	if value == "" {
		value = DefaultStateFile
	}
	return &Store{path: value}
}

// Path returns the file backing the store.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Load reads the persisted settings. found is false when the file does not
// exist, which lets the caller keep the configured defaults.
func (s *Store) Load() (settings Settings, found bool, err error) {
	if s == nil {
		return Settings{}, false, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	data, readErr := os.ReadFile(s.path)
	if errors.Is(readErr, os.ErrNotExist) {
		return Settings{}, false, nil
	}
	if readErr != nil {
		return Settings{}, false, fmt.Errorf("read ingest state %s: %w", s.path, readErr)
	}

	var persisted persistedState
	if unmarshalErr := json.Unmarshal(data, &persisted); unmarshalErr != nil {
		return Settings{}, false, fmt.Errorf("parse ingest state %s: %w", s.path, unmarshalErr)
	}

	normalized, normalizeErr := Settings{
		Enabled:   persisted.Enabled,
		Relays:    persisted.Relays,
		Filters:   persisted.Filters,
		UserAgent: persisted.UserAgent,
	}.Normalize()
	if normalizeErr != nil {
		return Settings{}, false, fmt.Errorf("invalid ingest state %s: %w", s.path, normalizeErr)
	}

	return normalized, true, nil
}

// Save writes the settings atomically. The parent directory is created with
// 0700 permissions when missing.
func (s *Store) Save(settings Settings) error {
	if s == nil {
		return errors.New("ingest state store is nil")
	}

	normalized, err := settings.Normalize()
	if err != nil {
		return err
	}

	data, err := stdjson.MarshalIndent(persistedState{
		Version:   StateVersion,
		Enabled:   normalized.Enabled,
		Relays:    normalized.Relays,
		Filters:   normalized.Filters,
		UserAgent: normalized.UserAgent,
		UpdatedAt: time.Now().UTC(),
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode ingest state: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create ingest state directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".ingest-*.json")
	if err != nil {
		return fmt.Errorf("create ingest state file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write ingest state: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod ingest state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync ingest state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close ingest state: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace ingest state: %w", err)
	}

	return nil
}
