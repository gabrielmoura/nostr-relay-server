package ingest

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

func TestNormalizeRelaysTrimsDeduplicatesAndCanonicalizes(t *testing.T) {
	relays, err := NormalizeRelays([]string{
		" wss://relay.example.com/ ",
		"wss://relay.example.com",
		"ws://localhost:7777",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"wss://relay.example.com", "ws://localhost:7777"}, relays)
}

func TestNormalizeRelaysRejectsUnsupportedScheme(t *testing.T) {
	_, err := NormalizeRelays([]string{"https://relay.example.com"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "ws:// or wss://")
}

func TestNormalizeRelaysRejectsMissingHost(t *testing.T) {
	_, err := NormalizeRelays([]string{"wss://"})
	require.Error(t, err)
}

func TestNormalizeAppliesDefaultUserAgent(t *testing.T) {
	settings, err := Settings{
		Relays:  []string{"wss://relay.example.com"},
		Filters: []nostr.Filter{{Kinds: []int{1}}},
	}.Normalize()
	require.NoError(t, err)
	require.Equal(t, DefaultUserAgent, settings.UserAgent)
	require.False(t, settings.Enabled)
}

func TestNormalizeRequiresRelayAndFilterWhenEnabled(t *testing.T) {
	_, err := Settings{Enabled: true, UserAgent: "ua"}.Normalize()
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one relay")

	_, err = Settings{
		Enabled: true,
		Relays:  []string{"wss://relay.example.com"},
	}.Normalize()
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one filter")
}

func TestNormalizeAllowsDisabledEmptySettings(t *testing.T) {
	settings, err := DefaultSettings().Normalize()
	require.NoError(t, err)
	require.Empty(t, settings.Relays)
	require.Empty(t, settings.Filters)
	require.Equal(t, DefaultUserAgent, settings.UserAgent)
}

func TestParseFiltersAcceptsTagKeys(t *testing.T) {
	filters, err := ParseFilters([]map[string]any{{
		"kinds": []any{float64(1)},
		"#e":    []any{"abc"},
		"limit": float64(50),
		"since": float64(1700000000),
	}})
	require.NoError(t, err)
	require.Len(t, filters, 1)
	require.Equal(t, []int{1}, filters[0].Kinds)
	require.Equal(t, []string{"abc"}, filters[0].Tags["e"])
	require.Equal(t, 50, filters[0].Limit)
	require.NotNil(t, filters[0].Since)
	require.Equal(t, nostr.Timestamp(1700000000), *filters[0].Since)
}

func TestParseFiltersRejectsWrongTypes(t *testing.T) {
	_, err := ParseFilters([]map[string]any{{"kinds": "not-a-list"}})
	require.Error(t, err)
}

func TestRawFiltersRoundTrip(t *testing.T) {
	original := []nostr.Filter{{
		Kinds:   []int{1, 7},
		Authors: []string{"pubkey"},
		Tags:    nostr.TagMap{"t": []string{"nostr"}},
	}}

	raw, err := RawFilters(original)
	require.NoError(t, err)
	require.Len(t, raw, 1)

	roundTripped, err := ParseFilters(raw)
	require.NoError(t, err)
	require.Equal(t, original, roundTripped)
}

func TestSameSubscriptionDetectsFilterAndAgentChanges(t *testing.T) {
	base := Settings{
		UserAgent: "ua",
		Filters:   []nostr.Filter{{Kinds: []int{1}}},
	}
	require.True(t, SameSubscription(base, base))
	require.False(t, SameSubscription(base, Settings{UserAgent: "other", Filters: base.Filters}))
	require.False(t, SameSubscription(base, Settings{UserAgent: "ua", Filters: []nostr.Filter{{Kinds: []int{7}}}}))
}
