package db

import (
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

func TestPreparedQueryForFilter_OnlySelectsEquivalentStatements(t *testing.T) {
	cfg := &config.RelayConfig{}
	since := nostr.Timestamp(100)

	tests := []struct {
		name       string
		filter     nostr.Filter
		fakeDelete bool
		statement  string
		params     []any
		ok         bool
	}{
		{
			name:      "id only",
			filter:    nostr.Filter{IDs: []string{"id"}},
			statement: "ps_event_by_id",
			params:    []any{"id"},
			ok:        true,
		},
		{
			name:      "author and kind",
			filter:    nostr.Filter{Authors: []string{"author"}, Kinds: []int{1}, Limit: 4},
			statement: "ps_events_by_pubkey_kind",
			params:    []any{"author", 1, 4},
			ok:        true,
		},
		{
			name:      "kind and since",
			filter:    nostr.Filter{Kinds: []int{1}, Since: &since, Limit: 4},
			statement: "ps_events_by_kind",
			params:    []any{1, since, 4},
			ok:        true,
		},
		{
			name:   "id with author is dynamic",
			filter: nostr.Filter{IDs: []string{"id"}, Authors: []string{"author"}},
		},
		{
			name:   "author with time range is dynamic",
			filter: nostr.Filter{Authors: []string{"author"}, Since: &since},
		},
		{
			name:       "fake deletion is dynamic",
			filter:     nostr.Filter{Authors: []string{"author"}},
			fakeDelete: true,
		},
		{
			name:   "search is dynamic",
			filter: nostr.Filter{Authors: []string{"author"}, Search: "nostr"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg.FakeDeletion = tt.fakeDelete
			statement, params, ok := preparedQueryForFilter(cfg, tt.filter)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.statement, statement)
			require.Equal(t, tt.params, params)
		})
	}
}

func TestPreparedCountForFilter_SelectsExactStatement(t *testing.T) {
	cfg := &config.RelayConfig{}
	since := nostr.Timestamp(100)

	tests := []struct {
		name      string
		filter    nostr.Filter
		statement string
		params    []any
		ok        bool
	}{
		{
			name:      "author and one kind",
			filter:    nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}},
			statement: "ps_count_by_author_kind",
			params:    []any{"author", 4},
			ok:        true,
		},
		{
			name:      "author and multiple kinds",
			filter:    nostr.Filter{Authors: []string{"author"}, Kinds: []int{14, 15}},
			statement: "ps_count_by_author_kinds",
			params:    []any{"author", []int{14, 15}},
			ok:        true,
		},
		{
			name:      "author only",
			filter:    nostr.Filter{Authors: []string{"author"}},
			statement: "ps_count_by_author",
			params:    []any{"author"},
			ok:        true,
		},
		{
			name:      "kind only",
			filter:    nostr.Filter{Kinds: []int{1}},
			statement: "ps_count_by_kind",
			params:    []any{1},
			ok:        true,
		},
		{
			name:   "multiple authors are dynamic",
			filter: nostr.Filter{Authors: []string{"a", "b"}},
		},
		{
			name:   "author with time range is dynamic",
			filter: nostr.Filter{Authors: []string{"author"}, Since: &since},
		},
		{
			name:   "tags are dynamic",
			filter: nostr.Filter{Kinds: []int{1}, Tags: nostr.TagMap{"p": {"a"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statement, params, ok := preparedCountForFilter(cfg, tt.filter, true)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.statement, statement)
			require.Equal(t, tt.params, params)
		})
	}
}

func TestPreparedCountForFilter_SelectsCappedStatement(t *testing.T) {
	cfg := &config.RelayConfig{}

	tests := []struct {
		name      string
		filter    nostr.Filter
		statement string
		params    []any
		ok        bool
	}{
		{
			name:      "author only",
			filter:    nostr.Filter{Authors: []string{"author"}, Limit: 5},
			statement: "ps_count_capped_by_author",
			params:    []any{"author", 5},
			ok:        true,
		},
		{
			name:      "kind only",
			filter:    nostr.Filter{Kinds: []int{1}, Limit: 5},
			statement: "ps_count_capped_by_kind",
			params:    []any{1, 5},
			ok:        true,
		},
		{
			name:      "author and kind",
			filter:    nostr.Filter{Authors: []string{"author"}, Kinds: []int{1}, Limit: 5},
			statement: "ps_count_capped_by_author_kind",
			params:    []any{"author", 1, 5},
			ok:        true,
		},
		{
			name:   "multiple authors are dynamic",
			filter: nostr.Filter{Authors: []string{"a", "b"}, Limit: 5},
		},
		{
			name:   "missing limit falls back to exact dynamic",
			filter: nostr.Filter{Authors: []string{"a"}},
		},
		{
			name:   "time range is dynamic",
			filter: nostr.Filter{Authors: []string{"a"}, Since: new(nostr.Timestamp), Limit: 5},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statement, params, ok := preparedCountForFilter(cfg, tt.filter, false)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.statement, statement)
			require.Equal(t, tt.params, params)
		})
	}
}
