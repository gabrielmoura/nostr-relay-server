package down

import (
	"context"
	"fmt"
	"sync"

	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/infra/metrics"
	"github.com/gabrielmoura/nostr-relay-server/internal/db"
	"github.com/gabrielmoura/nostr-relay-server/pkg/nostrpool"
	"github.com/nbd-wtf/go-nostr"
	"go.uber.org/zap"
)

type RelayDownloadResult struct {
	Relay      string `json:"relay"`
	Status     string `json:"status"`
	Received   int    `json:"events_received"`
	Persisted  int    `json:"inserted_events"`
	Duplicates int    `json:"duplicate_events"`
	Pages      int    `json:"pages"`
	Error      string `json:"error,omitempty"`
}

type DownloadSummary struct {
	EventsReceived   int `json:"events_received"`
	InsertedEvents   int `json:"inserted_events"`
	DuplicateEvents  int `json:"duplicate_events"`
	Pages            int `json:"pages"`
	SuccessfulRelays int `json:"successful_relays"`
	FailedRelays     int `json:"failed_relays"`
}

func DownloadRuntime(ctx context.Context, options *DownloadOptions) (DownloadSummary, []RelayDownloadResult, error) {
	if options == nil {
		return DownloadSummary{}, nil, fmt.Errorf("download options cannot be nil")
	}

	errCh := make(chan error, len(options.RelayURLs))
	resultsCh := make(chan RelayDownloadResult, len(options.RelayURLs))
	var wg sync.WaitGroup

	for _, relayURL := range options.RelayURLs {
		relayURL := relayURL
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := downloadRelayRuntime(ctx, relayURL, options)
			resultsCh <- result
			errCh <- err
		}()
	}

	wg.Wait()
	close(errCh)
	close(resultsCh)

	summary := DownloadSummary{}
	results := make([]RelayDownloadResult, 0, len(options.RelayURLs))
	errorCount := 0

	for result := range resultsCh {
		results = append(results, result)
		summary.EventsReceived += result.Received
		summary.InsertedEvents += result.Persisted
		summary.DuplicateEvents += result.Duplicates
		summary.Pages += result.Pages
		if result.Status == "completed" {
			summary.SuccessfulRelays++
		} else {
			summary.FailedRelays++
		}
	}

	for err := range errCh {
		if err == nil {
			continue
		}
		errorCount++
		log.Logger.Error("Relay download failed", zap.Error(err))
	}

	if errorCount == len(options.RelayURLs) {
		return summary, results, fmt.Errorf("download failed for all configured relays")
	}

	return summary, results, nil
}

func downloadRelayRuntime(ctx context.Context, relayURL string, options *DownloadOptions) (RelayDownloadResult, error) {
	if pool := nostrpool.Default(); pool != nil {
		return downloadRelayPool(ctx, relayURL, options, pool)
	}
	return downloadRelayDirect(ctx, relayURL, options)
}

// downloadRelayPool reuses the server's supervised connection and releases
// only the finite page subscriptions after their EOSE.
func downloadRelayPool(ctx context.Context, relayURL string, options *DownloadOptions, pool *nostrpool.Pool) (RelayDownloadResult, error) {
	result := RelayDownloadResult{Relay: relayURL, Status: "running"}
	metricRelay := metrics.ExternalRelayLabel
	log.Logger.Info("Downloading through relay pool", zap.String("url", relayURL))
	if _, err := pool.Add(relayURL); err != nil {
		metrics.NostrDownloadFailuresTotal.WithLabelValues(metricRelay).Inc()
		result.Status, result.Error = "failed", err.Error()
		return result, fmt.Errorf("add relay %q to pool: %w", relayURL, err)
	}

	stats, err := fetchAndStoreEventsFromPool(ctx, pool, relayURL, options.Filter, options.Timeout, db.DbQueries)
	if err != nil {
		metrics.NostrDownloadFailuresTotal.WithLabelValues(metricRelay).Inc()
		result.Status, result.Error = "failed", err.Error()
		return result, fmt.Errorf("download relay %q through pool: %w", relayURL, err)
	}
	return completeDownloadResult(result, metricRelay, relayURL, stats), nil
}

// downloadRelayDirect is used by the standalone CLI, which cannot share the
// server process' in-memory pool.
func downloadRelayDirect(ctx context.Context, relayURL string, options *DownloadOptions) (RelayDownloadResult, error) {
	result := RelayDownloadResult{Relay: relayURL, Status: "running"}
	metricRelay := metrics.ExternalRelayLabel
	log.Logger.Info("Connecting to relay", zap.String("url", relayURL))

	client, err := nostr.RelayConnect(ctx, relayURL)
	if err != nil {
		metrics.NostrDownloadFailuresTotal.WithLabelValues(metricRelay).Inc()
		result.Status = "failed"
		result.Error = err.Error()
		return result, fmt.Errorf("connect relay %q: %w", relayURL, err)
	}
	defer client.Close()

	stats, err := fetchAndStoreEvents(ctx, client, options.Filter, options.Timeout, db.DbQueries)
	if err != nil {
		metrics.NostrDownloadFailuresTotal.WithLabelValues(metricRelay).Inc()
		result.Status = "failed"
		result.Error = err.Error()
		return result, fmt.Errorf("download relay %q: %w", relayURL, err)
	}

	return completeDownloadResult(result, metricRelay, relayURL, stats), nil
}

func completeDownloadResult(result RelayDownloadResult, metricRelay, relayURL string, stats FetchStats) RelayDownloadResult {
	metrics.NostrDownloadEventsReceivedTotal.WithLabelValues(metricRelay).Add(float64(stats.Received))
	metrics.NostrDownloadEventsPersistedTotal.WithLabelValues(metricRelay).Add(float64(stats.Persisted))
	metrics.NostrDownloadDuplicatesTotal.WithLabelValues(metricRelay).Add(float64(stats.Duplicates))
	result.Status, result.Received, result.Persisted, result.Duplicates, result.Pages = "completed", stats.Received, stats.Persisted, stats.Duplicates, stats.Pages
	log.Logger.Info(
		"Download completed",
		zap.String("url", relayURL),
		zap.Int("events_received", stats.Received),
		zap.Int("inserted_events", stats.Persisted),
		zap.Int("duplicate_events", stats.Duplicates),
		zap.Int("pages", stats.Pages),
	)

	return result
}
