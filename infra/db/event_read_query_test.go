package db

import (
	"context"
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

func TestCountEvents_AppliesCapUnlessFilterIsAuthorScopedToAllowedKinds(t *testing.T) {
	previous := config.Cfg
	config.Cfg = &config.Config{Relay: config.RelayConfig{
		QueryLimit:        100,
		QueryIDsLimit:     10,
		QueryAuthorsLimit: 10,
		QueryKindsLimit:   10,
		QueryTagsLimit:    10,
	}}
	t.Cleanup(func() { config.Cfg = previous })

	t.Run("author scoped allowlisted kind is exact", func(t *testing.T) {
		fake := &countDBTX{count: 7}
		count, err := New(fake).CountEvents(context.Background(), nostr.Filter{
			Authors: []string{"author"},
			Kinds:   []int{nostr.KindEncryptedDirectMessage},
			Limit:   500,
		})

		require.NoError(t, err)
		require.EqualValues(t, 7, count)
		require.Equal(t, "ps_count_by_author_kind", fake.query)
		require.Equal(t, []any{"author", nostr.KindEncryptedDirectMessage}, fake.args)
	})

	t.Run("author scoped allowed kind list is exact", func(t *testing.T) {
		fake := &countDBTX{count: 9}
		count, err := New(fake).CountEvents(context.Background(), nostr.Filter{
			Authors: []string{"author"},
			Kinds:   []int{14, 15, 1059},
			Limit:   500,
		})

		require.NoError(t, err)
		require.EqualValues(t, 9, count)
		require.Equal(t, "ps_count_by_author_kinds", fake.query)
		require.Equal(t, []any{"author", []int{14, 15, 1059}}, fake.args)
	})

	t.Run("multiple authors with allowed kinds stay exact", func(t *testing.T) {
		fake := &countDBTX{count: 11}
		count, err := New(fake).CountEvents(context.Background(), nostr.Filter{
			Authors: []string{"author-1", "author-2"},
			Kinds:   []int{4},
			Limit:   500,
		})

		require.NoError(t, err)
		require.EqualValues(t, 11, count)
		require.Contains(t, fake.query, "SELECT COUNT(*) FROM event WHERE")
		require.NotContains(t, fake.query, "LIMIT")
		require.Equal(t, []any{[]string{"author-1", "author-2"}, []int{4}}, fake.args)
	})

	t.Run("author without kinds is capped", func(t *testing.T) {
		fake := &countDBTX{count: 100}
		count, err := New(fake).CountEvents(context.Background(), nostr.Filter{
			Authors: []string{"author"},
			Limit:   500,
		})

		require.NoError(t, err)
		require.EqualValues(t, 100, count)
		require.Equal(t, "ps_count_capped_by_author", fake.query)
		require.Equal(t, []any{"author", 100}, fake.args)
	})

	t.Run("non allowlisted kind is capped", func(t *testing.T) {
		fake := &countDBTX{count: 100}
		count, err := New(fake).CountEvents(context.Background(), nostr.Filter{
			Authors: []string{"author"},
			Kinds:   []int{nostr.KindTextNote},
			Limit:   500,
		})

		require.NoError(t, err)
		require.EqualValues(t, 100, count)
		require.Equal(t, "ps_count_capped_by_author_kind", fake.query)
		require.Equal(t, []any{"author", nostr.KindTextNote, 100}, fake.args)
	})

	t.Run("dynamic filter is capped", func(t *testing.T) {
		fake := &countDBTX{count: 4}
		count, err := New(fake).CountEvents(context.Background(), nostr.Filter{
			Authors: []string{"author-1", "author-2"},
			Limit:   500,
		})

		require.NoError(t, err)
		require.EqualValues(t, 4, count)
		require.Contains(t, fake.query, "SELECT COUNT(*) FROM (SELECT 1 FROM event WHERE")
		require.Contains(t, fake.query, "LIMIT $2) AS capped")
		require.Equal(t, []any{[]string{"author-1", "author-2"}, 100}, fake.args)
	})
}

func TestCountEventsExact_IgnoresCap(t *testing.T) {
	previous := config.Cfg
	config.Cfg = &config.Config{Relay: config.RelayConfig{
		QueryLimit:        100,
		QueryIDsLimit:     10,
		QueryAuthorsLimit: 10,
		QueryKindsLimit:   10,
		QueryTagsLimit:    10,
	}}
	t.Cleanup(func() { config.Cfg = previous })

	fake := &countDBTX{count: 5000}
	count, err := New(fake).CountEventsExact(context.Background(), nostr.Filter{
		Authors: []string{"author"},
		Limit:   10,
	})

	require.NoError(t, err)
	require.EqualValues(t, 5000, count)
	require.Equal(t, "ps_count_by_author", fake.query)
	require.Equal(t, []any{"author"}, fake.args)
}

type countDBTX struct {
	query string
	args  []any
	count int64
}

func (d *countDBTX) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (d *countDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (d *countDBTX) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	d.query = query
	d.args = args
	return countRow(d.count)
}

func (d *countDBTX) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults {
	return nil
}

type countRow int64

func (r countRow) Scan(dest ...any) error {
	if len(dest) != 1 {
		return nil
	}
	if target, ok := dest[0].(*int64); ok {
		*target = int64(r)
	}
	return nil
}
