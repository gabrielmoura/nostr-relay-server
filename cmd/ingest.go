package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/gabrielmoura/nostr-relay-server/infra/handler/listener"
	"github.com/gabrielmoura/nostr-relay-server/infra/ingestion"
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/internal/db"
	"github.com/gabrielmoura/nostr-relay-server/internal/groups"
	"github.com/gabrielmoura/nostr-relay-server/internal/ingest"
	policies2 "github.com/gabrielmoura/nostr-relay-server/internal/policies"
	"github.com/gabrielmoura/nostr-relay-server/internal/security"
	"github.com/gabrielmoura/nostr-relay-server/internal/wot"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

var ingestCmd = &cobra.Command{
	Use:   "ingest",
	Short: "Continuously ingest events from remote relays",
	Long: "Open persistent subscriptions to one or more remote relays, validate every\n" +
		"received event with the relay write policy and persist accepted events in the\n" +
		"local database.\n\n" +
		"Configuration is resolved in this order: flags > state file > environment >\n" +
		"conf.yaml > defaults. The command runs until it receives an interrupt or\n" +
		"SIGTERM.\n\n" +
		"Examples:\n" +
		"  nrserver ingest --relay wss://relay.damus.io --filter '{\"kinds\":[1]}'\n" +
		"  nrserver ingest --relay wss://relay.example.com --filter-file ./filter.json\n" +
		"  nrserver ingest --relay wss://a.example.com --relay wss://b.example.com --user-agent my-ingestor",
	Run: runIngest,
}

func init() {
	rootCmd.AddCommand(ingestCmd)
	ingestCmd.Flags().StringSliceP("relay", "r", nil, "Remote relay URL (ws:// or wss://); repeatable")
	ingestCmd.Flags().String("filter", "", "NIP-01 filter JSON object or array of objects")
	ingestCmd.Flags().String("filter-file", "", "Path to a JSON file containing a filter object or array")
	ingestCmd.Flags().String("user-agent", "", "User-Agent sent in the WebSocket handshake")
	ingestCmd.Flags().String("state-file", "", "Path to the persisted ingest state file")
}

func runIngest(cmd *cobra.Command, _ []string) {
	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals()...)
	defer stop()

	if err := config.LoadConfig(); err != nil {
		cobra.CheckErr(fmt.Errorf("load config: %w", err))
	}
	log.Init()

	if err := db.Init(ctx); err != nil {
		cobra.CheckErr(fmt.Errorf("init database: %w", err))
	}
	defer db.Close()

	if err := security.Init(); err != nil {
		cobra.CheckErr(fmt.Errorf("init security: %w", err))
	}
	policies2.Init()
	if err := groups.Init(db.DbQueries); err != nil {
		cobra.CheckErr(fmt.Errorf("init NIP-29 groups: %w", err))
	}
	listener.Init()

	ingestion.Init()
	ingestion.Start(ctx)
	defer ingestion.Stop()

	wot.Start(ctx)

	settings, store, err := resolveIngestSettings(cmd)
	if err != nil {
		cobra.CheckErr(err)
	}
	settings, err = applyIngestFlagOverrides(cmd, settings)
	if err != nil {
		cobra.CheckErr(err)
	}

	manager := ingest.NewManager(store, newIngestSink())
	if err := manager.Start(ctx, settings); err != nil {
		cobra.CheckErr(fmt.Errorf("start ingest manager: %w", err))
	}
	defer manager.Stop()

	ingest.SetManager(manager)
	defer ingest.SetManager(nil)

	log.Logger.Info("ingest command running",
		zap.Int("relays", len(settings.Relays)),
		zap.Int("filters", len(settings.Filters)),
		zap.String("user_agent", settings.UserAgent))

	<-ctx.Done()
	log.Logger.Info("ingest command stopping")
}

// newIngestSink builds the durable sink shared by the CLI and the server.
func newIngestSink() *ingest.DurableSink {
	return &ingest.DurableSink{
		Store:         db.DbQueries,
		VanishEnabled: config.Cfg.Relay.VanishEvent,
		CanonicalURL:  config.Cfg.RelayInformation.CanonicalURL,
	}
}

// resolveIngestSettings builds the effective settings from conf.yaml/env and
// then applies the persisted state file, which the admin panel edits.
func resolveIngestSettings(cmd *cobra.Command) (ingest.Settings, *ingest.Store, error) {
	stateFile := config.Cfg.Ingest.StateFile
	if cmd != nil {
		if value, err := cmd.Flags().GetString("state-file"); err == nil {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				stateFile = trimmed
			}
		}
	}

	settings, err := ingest.SettingsFromConfig(
		config.Cfg.Ingest.Enabled,
		config.Cfg.Ingest.Relays,
		config.Cfg.Ingest.Filters,
		config.Cfg.Ingest.UserAgent,
	)
	if err != nil {
		return ingest.Settings{}, nil, fmt.Errorf("ingest configuration: %w", err)
	}

	store := ingest.NewStore(stateFile)
	persisted, found, err := store.Load()
	if err != nil {
		return ingest.Settings{}, nil, err
	}
	if found {
		settings = persisted
	}

	return settings, store, nil
}

// applyIngestFlagOverrides applies explicit CLI flags on top of the resolved
// settings. Running the command implies ingestion must be enabled.
func applyIngestFlagOverrides(cmd *cobra.Command, settings ingest.Settings) (ingest.Settings, error) {
	relays, _ := cmd.Flags().GetStringSlice("relay")
	if len(relays) > 0 {
		settings.Relays = relays
	}

	filters, provided, err := ingestFiltersFromFlags(cmd)
	if err != nil {
		return ingest.Settings{}, err
	}
	if provided {
		parsed, err := ingest.ParseFilters(filters)
		if err != nil {
			return ingest.Settings{}, fmt.Errorf("parse filters: %w", err)
		}
		settings.Filters = parsed
	}

	if userAgent, _ := cmd.Flags().GetString("user-agent"); strings.TrimSpace(userAgent) != "" {
		settings.UserAgent = userAgent
	}

	settings.Enabled = true
	return settings.Normalize()
}

func ingestFiltersFromFlags(cmd *cobra.Command) ([]map[string]any, bool, error) {
	raw, _ := cmd.Flags().GetString("filter")
	file, _ := cmd.Flags().GetString("filter-file")

	if path := strings.TrimSpace(file); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, false, fmt.Errorf("read filter file: %w", err)
		}
		raw = string(data)
	}

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false, nil
	}

	if strings.HasPrefix(trimmed, "[") {
		var filters []map[string]any
		if err := json.Unmarshal([]byte(trimmed), &filters); err != nil {
			return nil, false, fmt.Errorf("parse filter array: %w", err)
		}
		return filters, true, nil
	}

	var filter map[string]any
	if err := json.Unmarshal([]byte(trimmed), &filter); err != nil {
		return nil, false, fmt.Errorf("parse filter object: %w", err)
	}
	return []map[string]any{filter}, true, nil
}
