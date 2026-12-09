package ingest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ingest.json")
	store := NewStore(path)

	settings := Settings{
		Enabled:   true,
		Relays:    []string{"wss://relay.example.com"},
		Filters:   []nostr.Filter{{Kinds: []int{1}, Tags: nostr.TagMap{"t": []string{"nostr"}}}},
		UserAgent: "custom-agent",
	}

	require.NoError(t, store.Save(settings))

	loaded, found, err := store.Load()
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, settings, loaded)
}

func TestStoreLoadMissingFile(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "missing.json"))

	_, found, err := store.Load()
	require.NoError(t, err)
	require.False(t, found)
}

func TestStoreWritesPrivatePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "ingest.json")
	store := NewStore(path)

	require.NoError(t, store.Save(Settings{
		Relays:    []string{"wss://relay.example.com"},
		Filters:   []nostr.Filter{{Kinds: []int{1}}},
		UserAgent: "ua",
	}))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestStoreRejectsCorruptState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ingest.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	_, _, err := NewStore(path).Load()
	require.Error(t, err)
	require.Contains(t, err.Error(), "parse ingest state")
}

func TestStoreRejectsInvalidState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ingest.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"enabled":true,"relays":[],"filters":[]}`), 0o600))

	_, _, err := NewStore(path).Load()
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one relay")
}

func TestNewStoreFallsBackToDefaultPath(t *testing.T) {
	require.Equal(t, DefaultStateFile, NewStore("  ").Path())
}
