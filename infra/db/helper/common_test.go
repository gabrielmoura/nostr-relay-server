package helper

import (
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

func testConfig() *config.RelayConfig {
	return &config.RelayConfig{
		QueryIDsLimit:     5,
		QueryAuthorsLimit: 10,
		QueryKindsLimit:   10,
		QueryTagsLimit:    10,
		QueryLimit:        5,
	}
}

func TestNormalizeFilter_SortsAndClamps(t *testing.T) {
	cfg := testConfig()
	filter := nostr.Filter{
		IDs:     []string{"id2", "id1"},
		Authors: []string{"b", "a"},
		Kinds:   []int{7, 1},
		Tags: nostr.TagMap{
			"#p": {"v2", "v1"},
			"#e": {"x2", "x1"},
		},
		Limit: 999,
	}

	normalized := NormalizeFilter(cfg, filter)
	require.Equal(t, []string{"id1", "id2"}, normalized.IDs)
	require.Equal(t, []string{"a", "b"}, normalized.Authors)
	require.Equal(t, []int{1, 7}, normalized.Kinds)
	require.Equal(t, []string{"x1", "x2"}, normalized.Tags["#e"])
	require.Equal(t, []string{"v1", "v2"}, normalized.Tags["#p"])
	require.Equal(t, cfg.QueryLimit, normalized.Limit)
}

func TestQueryEventsSQL_BuildsEventQuery(t *testing.T) {
	cfg := testConfig()
	filter := nostr.Filter{
		IDs:     []string{"id2", "id1"},
		Authors: []string{"author1"},
		Kinds:   []int{1},
		Tags: nostr.TagMap{
			"#p": {"val2", "val1"},
		},
		Search: "nostr relay",
		Limit:  3,
	}

	query, params, err := QueryEventsSql(cfg, filter, false)
	require.NoError(t, err)
	require.NotContains(t, query, "?")
	require.Contains(t, query, "SELECT id, pubkey, created_at, kind, tags, content, sig FROM event WHERE")
	require.Contains(t, query, "id = ANY($1::text[])")
	require.Contains(t, query, "pubkey = ANY($2::text[])")
	require.Contains(t, query, "kind = ANY($3::integer[])")
	require.Contains(t, query, "(tagvalues && $4::text[] AND (tags @> $5::jsonb OR tags @> $6::jsonb))")
	require.Contains(t, query, "content_search @@ plainto_tsquery('simple', $7)")
	require.Contains(t, query, "ORDER BY ts_rank_cd(content_search, plainto_tsquery('simple', $7)) DESC, created_at DESC, id LIMIT $8")
	require.NotContains(t, query, "ILIKE")
	require.Equal(t, []any{[]string{"id1", "id2"}, []string{"author1"}, []int{1}, []string{"val1", "val2"}, `[["p","val1"]]`, `[["p","val2"]]`, "nostr relay", 3}, params)
}

func TestQueryEventsSQL_BuildsCountQuery(t *testing.T) {
	cfg := testConfig()
	query, params, err := QueryEventsSql(cfg, nostr.Filter{Authors: []string{"author1", "author2"}, Limit: 3}, true)
	require.NoError(t, err)
	require.Contains(t, query, "SELECT COUNT(*) FROM event WHERE")
	require.NotContains(t, query, "ORDER BY")
	require.NotContains(t, query, "LIMIT")
	require.Equal(t, []any{[]string{"author1", "author2"}}, params)
}

func TestIsUncappedCountFilter(t *testing.T) {
	since := nostr.Timestamp(100)

	tests := []struct {
		name   string
		filter nostr.Filter
		want   bool
	}{
		{
			name:   "author and allowlisted kind",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}},
			want:   true,
		},
		{
			name:   "author and allowlisted kind list",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{14, 15, 1059}},
			want:   true,
		},
		{
			name:   "multiple authors and allowlisted kinds",
			filter: nostr.Filter{Authors: []string{"a", "b"}, Kinds: []int{0, 10002}},
			want:   true,
		},
		{
			name:   "author without kinds",
			filter: nostr.Filter{Authors: []string{"author"}},
			want:   false,
		},
		{
			name:   "kind without author",
			filter: nostr.Filter{Kinds: []int{4}},
			want:   false,
		},
		{
			name:   "not allowlisted kind",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{1}},
			want:   false,
		},
		{
			name:   "mixed allowlisted and other kinds",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{4, 1}},
			want:   false,
		},
		{
			name:   "author kind and tag",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}, Tags: nostr.TagMap{"p": {"x"}}},
			want:   false,
		},
		{
			name:   "author kind and since",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}, Since: &since},
			want:   false,
		},
		{
			name:   "author kind and search",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}, Search: "dm"},
			want:   false,
		},
		{
			name:   "author kind and ids",
			filter: nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}, IDs: []string{"id"}},
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, IsUncappedCountFilter(tt.filter))
		})
	}
}

func TestNormalizeAndValidateCountFilter_KeepsCapOnlyForEligibleFilters(t *testing.T) {
	cfg := testConfig()

	t.Run("author and allowlisted kinds is uncapped", func(t *testing.T) {
		normalized, uncapped, err := NormalizeAndValidateCountFilter(cfg, nostr.Filter{
			Authors: []string{"b", "a"},
			Kinds:   []int{15, 14},
			Limit:   999,
		})
		require.NoError(t, err)
		require.True(t, uncapped)
		require.Equal(t, []string{"a", "b"}, normalized.Authors)
		require.Equal(t, []int{14, 15}, normalized.Kinds)
		require.Zero(t, normalized.Limit)
	})

	t.Run("author without kinds keeps the cap", func(t *testing.T) {
		normalized, uncapped, err := NormalizeAndValidateCountFilter(cfg, nostr.Filter{
			Authors: []string{"a"},
			Limit:   999,
		})
		require.NoError(t, err)
		require.False(t, uncapped)
		require.Equal(t, cfg.QueryLimit, normalized.Limit)
	})

	t.Run("other kinds keep the requested cap", func(t *testing.T) {
		normalized, uncapped, err := NormalizeAndValidateCountFilter(cfg, nostr.Filter{
			Authors: []string{"a"},
			Kinds:   []int{1},
			Limit:   3,
		})
		require.NoError(t, err)
		require.False(t, uncapped)
		require.Equal(t, 3, normalized.Limit)
	})
}

func TestBuildCountQuery_CapsOnlyWhenLimitIsPositive(t *testing.T) {
	cfg := testConfig()

	exact, params, err := BuildCountQuery(nostr.Filter{Authors: []string{"author"}, Kinds: []int{4}}, cfg, 0)
	require.NoError(t, err)
	require.Contains(t, exact, "SELECT COUNT(*) FROM event WHERE")
	require.NotContains(t, exact, "LIMIT")
	require.Equal(t, []any{[]string{"author"}, []int{4}}, params)

	capped, params, err := BuildCountQuery(nostr.Filter{Authors: []string{"author"}, Limit: 5}, cfg, 5)
	require.NoError(t, err)
	require.Contains(t, capped, "SELECT COUNT(*) FROM (SELECT 1 FROM event WHERE")
	require.Contains(t, capped, "LIMIT $2) AS capped")
	require.Equal(t, []any{[]string{"author"}, 5}, params)
}

func TestQueryEventsSQL_ValidatesLimits(t *testing.T) {
	cfg := testConfig()
	_, _, err := QueryEventsSql(cfg, nostr.Filter{IDs: []string{"1", "2", "3", "4", "5", "6"}}, false)
	require.ErrorIs(t, err, ErrTooManyIDs)

	_, _, err = QueryEventsSql(cfg, nostr.Filter{Tags: nostr.TagMap{"#e": {}}}, false)
	require.ErrorIs(t, err, ErrEmptyTagSet)

	_, _, err = QueryEventsSql(cfg, nostr.Filter{Tags: nostr.TagMap{"#e": {"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}}}, false)
	require.ErrorIs(t, err, ErrTooManyTagValues)
}

func TestQueryEventsSQL_FakeDeletion(t *testing.T) {
	cfg := testConfig()
	cfg.FakeDeletion = true
	query, _, err := QueryEventsSql(cfg, nostr.Filter{Authors: []string{"author1"}}, false)
	require.NoError(t, err)
	require.Contains(t, query, "deleted_by IS NULL")
}

func TestQueryEventsSQL_SearchWithoutTermsReturnsNoRows(t *testing.T) {
	cfg := testConfig()

	for name, search := range map[string]string{
		"spaces":     "   ",
		"extensions": "domain:example.com include:spam",
		"emoji":      "👩🏽‍💻",
	} {
		t.Run(name, func(t *testing.T) {
			query, params, err := QueryEventsSql(cfg, nostr.Filter{Search: search}, false)
			require.NoError(t, err)
			require.Contains(t, query, "WHERE FALSE")
			require.Empty(t, params[:len(params)-1])
		})
	}
}

func TestQueryEventsSQL_RejectsTooLongSearch(t *testing.T) {
	cfg := testConfig()
	_, _, err := QueryEventsSql(cfg, nostr.Filter{Search: string(make([]byte, maxSearchLength+1))}, false)
	require.ErrorIs(t, err, ErrSearchTooLong)
}

func TestTagPayload_EscapesJSONStrings(t *testing.T) {
	require.Equal(t, `[["p","value\"with\\escape"]]`, tagPayload("p", `value"with\escape`))
}

func TestFilterHash_IsStable(t *testing.T) {
	cfg := testConfig()
	first := nostr.Filter{
		IDs:     []string{"b", "a"},
		Authors: []string{"pub2", "pub1"},
		Kinds:   []int{7, 1},
		Tags: nostr.TagMap{
			"#p": {"2", "1"},
		},
	}
	second := nostr.Filter{
		IDs:     []string{"a", "b"},
		Authors: []string{"pub1", "pub2"},
		Kinds:   []int{1, 7},
		Tags: nostr.TagMap{
			"#p": {"1", "2"},
		},
	}
	require.Equal(t, FilterHash(cfg, first, false), FilterHash(cfg, second, false))
}
