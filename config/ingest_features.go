package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// applyIngestEnvironment overlays the ingest configuration with environment
// variables. Values read here take precedence over conf.yaml, matching the
// documented configuration order (flags > state file > env > file > defaults).
func applyIngestEnvironment(cfg *Config) error {
	if cfg == nil {
		return nil
	}

	if value, ok := os.LookupEnv("NRS_INGEST_ENABLED"); ok {
		enabled, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("NRS_INGEST_ENABLED must be a boolean: %w", err)
		}
		cfg.Ingest.Enabled = enabled
	}

	if value, ok := os.LookupEnv("NRS_INGEST_RELAYS"); ok {
		cfg.Ingest.Relays = splitRelayList(value)
	}

	if value, ok := os.LookupEnv("NRS_INGEST_FILTERS"); ok {
		filters, err := parseIngestFilters(value)
		if err != nil {
			return fmt.Errorf("NRS_INGEST_FILTERS: %w", err)
		}
		cfg.Ingest.Filters = filters
	}

	if value, ok := os.LookupEnv("NRS_INGEST_USER_AGENT"); ok {
		cfg.Ingest.UserAgent = strings.TrimSpace(value)
	}

	if value, ok := os.LookupEnv("NRS_INGEST_STATE_FILE"); ok {
		cfg.Ingest.StateFile = strings.TrimSpace(value)
	}

	return nil
}

func splitRelayList(value string) []string {
	parts := strings.Split(value, ",")
	relays := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		relays = append(relays, trimmed)
	}
	return relays
}

func parseIngestFilters(value string) ([]map[string]any, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return []map[string]any{}, nil
	}

	var filters []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &filters); err != nil {
		return nil, fmt.Errorf("must be a JSON array of filter objects: %w", err)
	}
	return filters, nil
}

// ValidateIngestFeatures enforces the invariants required to open a persistent
// subscription. Disabled ingestion stays inert regardless of the other fields.
func (cfg *Config) ValidateIngestFeatures() error {
	if cfg == nil || !cfg.Ingest.Enabled {
		return nil
	}

	if len(cfg.Ingest.Relays) == 0 {
		return fmt.Errorf("ingest.relays must contain at least one relay when ingest is enabled")
	}
	for _, raw := range cfg.Ingest.Relays {
		value := strings.TrimSpace(raw)
		if value == "" {
			return fmt.Errorf("ingest.relays contains an empty entry")
		}
		parsed, err := url.Parse(value)
		if err != nil {
			return fmt.Errorf("ingest.relays entry %q is invalid: %w", raw, err)
		}
		scheme := strings.ToLower(parsed.Scheme)
		if (scheme != "ws" && scheme != "wss") || parsed.Host == "" {
			return fmt.Errorf("ingest.relays entry %q must be a ws:// or wss:// URL", raw)
		}
	}

	if len(cfg.Ingest.Filters) == 0 {
		return fmt.Errorf("ingest.filters must contain at least one filter when ingest is enabled")
	}
	for index, filter := range cfg.Ingest.Filters {
		if len(filter) == 0 {
			return fmt.Errorf("ingest.filters[%d] is empty; refusing to subscribe to every event", index)
		}
	}

	return nil
}
