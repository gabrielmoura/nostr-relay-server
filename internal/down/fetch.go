package down

import (
	"context"
	"errors"
	"fmt"
	"time"

	dbmodel "github.com/gabrielmoura/nostr-relay-server/infra/db"
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/infra/metrics"
	jobcore "github.com/gabrielmoura/nostr-relay-server/internal/jobs"
	"github.com/gabrielmoura/nostr-relay-server/pkg/nostrpool"
	"github.com/nbd-wtf/go-nostr"
	"go.uber.org/zap"
)

const pageSize = 500

type eventStore interface {
	InsertEvent(context.Context, *nostr.Event) error
}

type FetchStats struct {
	Received   int
	Persisted  int
	Duplicates int
	Pages      int
}

func fetchAndStoreEvents(
	ctx context.Context,
	client *nostr.Relay,
	baseFilter nostr.Filter,
	timeout time.Duration,
	store eventStore,
) (FetchStats, error) {

	currentUntil := initialUntil(baseFilter.Until)
	stats := FetchStats{}

	for {
		pageStart := time.Now()
		pageFilter := baseFilter.Clone()
		until := nostr.Timestamp(currentUntil)
		pageFilter.Until = &until
		pageFilter.Limit = pageSize
		pageFilter.LimitZero = false

		pageCtx, cancel := context.WithTimeout(ctx, timeout)
		sub, err := client.Subscribe(pageCtx, []nostr.Filter{pageFilter})
		if err != nil {
			cancel()
			return stats, fmt.Errorf("subscribe relay %q: %w", client.URL, err)
		}

		pageCount := 0
		lastTimestamp := currentUntil

		for evt := range sub.Events {
			stats.Received++
			eventTimestamp := evt.CreatedAt.Time().Unix()
			if eventTimestamp < lastTimestamp {
				lastTimestamp = eventTimestamp
			}

			pageCount++
			if err := store.InsertEvent(ctx, evt); err != nil {
				if errors.Is(err, dbmodel.ErrDupEvent) {
					stats.Duplicates++
					continue
				}

				log.Logger.Error("Failed to persist event", zap.Error(err), zap.String("id", evt.ID))
				continue
			}

			stats.Persisted++
		}

		sub.Unsub()
		cancel()
		stats.Pages++
		metrics.NostrDownloadPageLatencySeconds.WithLabelValues(metrics.ExternalRelayLabel).Observe(time.Since(pageStart).Seconds())
		jobcore.ReportProgress(ctx, int64(stats.Received), 0, "download")

		if pageCount < pageSize {
			break
		}

		if lastTimestamp <= 0 || lastTimestamp >= currentUntil {
			break
		}

		currentUntil = lastTimestamp - 1
	}

	return stats, nil
}

// fetchAndStoreEventsFromPool uses finite subscriptions for each page. Closing
// a page subscription sends CLOSE but deliberately leaves the relay connection
// alive for other jobs, stream, and ingest.
func fetchAndStoreEventsFromPool(
	ctx context.Context,
	pool *nostrpool.Pool,
	relayURL string,
	baseFilter nostr.Filter,
	timeout time.Duration,
	store eventStore,
) (FetchStats, error) {
	currentUntil := initialUntil(baseFilter.Until)
	stats := FetchStats{}

	for {
		pageStart := time.Now()
		pageFilter := baseFilter.Clone()
		until := nostr.Timestamp(currentUntil)
		pageFilter.Until = &until
		pageFilter.Limit = pageSize
		pageFilter.LimitZero = false

		pageCtx, cancel := context.WithTimeout(ctx, timeout)
		// The page deadline is the sole EOSE timeout. A pool-level synthetic
		// EOSE would make a stalled relay look like a complete download.
		sub, err := pool.Subscribe(pageCtx, nostr.Filters{pageFilter}, nostrpool.On(relayURL), nostrpool.CloseOnEOSE(), nostrpool.EOSETimeout(0), nostrpool.Label("download"))
		if err != nil {
			cancel()
			return stats, fmt.Errorf("subscribe relay %q through pool: %w", relayURL, err)
		}

		pageCount := 0
		lastTimestamp := currentUntil
		for delivery := range sub.Events() {
			evt := delivery.Event
			stats.Received++
			eventTimestamp := evt.CreatedAt.Time().Unix()
			if eventTimestamp < lastTimestamp {
				lastTimestamp = eventTimestamp
			}
			pageCount++
			if err := store.InsertEvent(ctx, evt); err != nil {
				if errors.Is(err, dbmodel.ErrDupEvent) {
					stats.Duplicates++
					continue
				}
				log.Logger.Error("Failed to persist event", zap.Error(err), zap.String("id", evt.ID))
				continue
			}
			stats.Persisted++
		}
		subErr := sub.Err()
		sub.Close()
		cancel()
		if subErr != nil && !errors.Is(subErr, context.Canceled) {
			return stats, fmt.Errorf("pooled page subscription: %w", subErr)
		}

		stats.Pages++
		metrics.NostrDownloadPageLatencySeconds.WithLabelValues(metrics.ExternalRelayLabel).Observe(time.Since(pageStart).Seconds())
		jobcore.ReportProgress(ctx, int64(stats.Received), 0, "download")
		if pageCount < pageSize || lastTimestamp <= 0 || lastTimestamp >= currentUntil {
			break
		}
		currentUntil = lastTimestamp - 1
	}
	return stats, nil
}

func initialUntil(input *nostr.Timestamp) int64 {
	if input == nil {
		return nostr.Now().Time().Unix()
	}

	return input.Time().Unix()
}
