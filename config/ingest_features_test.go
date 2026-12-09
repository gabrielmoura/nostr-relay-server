package config

import (
	"os"
	"testing"
)

func TestValidateIngestFeatures(t *testing.T) {
	base := Config{Ingest: IngestConfig{
		Enabled: true,
		Relays:  []string{"wss://relay.example.com"},
		Filters: []map[string]any{{"kinds": []any{float64(1)}}},
	}}
	if err := base.ValidateIngestFeatures(); err != nil {
		t.Fatalf("valid config: %v", err)
	}

	base.Ingest.Enabled = false
	base.Ingest.Relays = nil
	base.Ingest.Filters = nil
	if err := base.ValidateIngestFeatures(); err != nil {
		t.Fatalf("disabled feature must be inert: %v", err)
	}
}

func TestValidateIngestFeaturesRejectsMissingParts(t *testing.T) {
	cfg := Config{Ingest: IngestConfig{
		Enabled: true,
		Filters: []map[string]any{{"kinds": []any{float64(1)}}},
	}}
	if err := cfg.ValidateIngestFeatures(); err == nil {
		t.Fatal("expected missing relays to fail")
	}

	cfg.Ingest.Relays = []string{"wss://relay.example.com"}
	cfg.Ingest.Filters = nil
	if err := cfg.ValidateIngestFeatures(); err == nil {
		t.Fatal("expected missing filters to fail")
	}

	cfg.Ingest.Filters = []map[string]any{{}}
	if err := cfg.ValidateIngestFeatures(); err == nil {
		t.Fatal("expected empty filter to fail")
	}
}

func TestValidateIngestFeaturesRejectsInvalidRelay(t *testing.T) {
	cfg := Config{Ingest: IngestConfig{
		Enabled: true,
		Relays:  []string{"https://relay.example.com"},
		Filters: []map[string]any{{"kinds": []any{float64(1)}}},
	}}
	if err := cfg.ValidateIngestFeatures(); err == nil {
		t.Fatal("expected non-websocket relay to fail")
	}
}

func TestApplyIngestEnvironment(t *testing.T) {
	t.Setenv("NRS_INGEST_ENABLED", "true")
	t.Setenv("NRS_INGEST_RELAYS", "wss://a.example.com, wss://b.example.com,")
	t.Setenv("NRS_INGEST_FILTERS", `[{"kinds":[1],"#t":["nostr"]}]`)
	t.Setenv("NRS_INGEST_USER_AGENT", " custom-agent ")
	t.Setenv("NRS_INGEST_STATE_FILE", " custom/ingest.json ")

	cfg := &Config{}
	if err := applyIngestEnvironment(cfg); err != nil {
		t.Fatalf("apply ingest environment: %v", err)
	}

	if !cfg.Ingest.Enabled {
		t.Fatal("expected enabled to be parsed")
	}
	if len(cfg.Ingest.Relays) != 2 || cfg.Ingest.Relays[0] != "wss://a.example.com" || cfg.Ingest.Relays[1] != "wss://b.example.com" {
		t.Fatalf("unexpected relays: %#v", cfg.Ingest.Relays)
	}
	if len(cfg.Ingest.Filters) != 1 {
		t.Fatalf("unexpected filters: %#v", cfg.Ingest.Filters)
	}
	if cfg.Ingest.Filters[0]["kinds"] == nil {
		t.Fatalf("filter lost its kinds: %#v", cfg.Ingest.Filters[0])
	}
	if cfg.Ingest.UserAgent != "custom-agent" {
		t.Fatalf("unexpected user agent: %q", cfg.Ingest.UserAgent)
	}
	if cfg.Ingest.StateFile != "custom/ingest.json" {
		t.Fatalf("unexpected state file: %q", cfg.Ingest.StateFile)
	}
}

func TestApplyIngestEnvironmentRejectsInvalidValues(t *testing.T) {
	t.Setenv("NRS_INGEST_ENABLED", "not-a-bool")
	if err := applyIngestEnvironment(&Config{}); err == nil {
		t.Fatal("expected invalid boolean to fail")
	}

	os.Unsetenv("NRS_INGEST_ENABLED")
	t.Setenv("NRS_INGEST_FILTERS", "not-json")
	if err := applyIngestEnvironment(&Config{}); err == nil {
		t.Fatal("expected invalid filter JSON to fail")
	}
}
