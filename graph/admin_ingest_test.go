package graph

import (
	"bytes"
	stdjson "encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/graph/model"
	"github.com/gabrielmoura/nostr-relay-server/internal/ingest"
)

func TestIngestStatusResolverRequiresManager(t *testing.T) {
	previous := ingest.GetManager()
	ingest.SetManager(nil)
	t.Cleanup(func() { ingest.SetManager(previous) })

	_, err := (&Resolver{}).ingestStatus(t.Context())
	if err == nil {
		t.Fatal("expected missing manager to fail")
	}
}

func TestUpdateIngestSettingsAppliesAndPersists(t *testing.T) {
	store := ingest.NewStore(filepath.Join(t.TempDir(), "ingest.json"))
	manager := ingest.NewManager(store, nil)
	if err := manager.Start(t.Context(), ingest.Settings{UserAgent: "base-agent"}); err != nil {
		t.Fatalf("start manager: %v", err)
	}
	t.Cleanup(manager.Stop)

	previous := ingest.GetManager()
	ingest.SetManager(manager)
	t.Cleanup(func() { ingest.SetManager(previous) })

	userAgent := "custom-agent"
	status, err := (&Resolver{}).updateIngestSettings(t.Context(), model.AdminIngestSettingsInput{
		Enabled:   false,
		Relays:    []string{"wss://relay.example.com"},
		Filters:   []map[string]any{{"kinds": []any{float64(1)}}},
		UserAgent: &userAgent,
	})
	if err != nil {
		t.Fatalf("update ingest settings: %v", err)
	}

	if status.Enabled {
		t.Fatal("expected ingest to stay disabled")
	}
	if status.UserAgent != "custom-agent" {
		t.Fatalf("userAgent = %q, want custom-agent", status.UserAgent)
	}
	if len(status.Filters) != 1 {
		t.Fatalf("filters = %#v, want one filter", status.Filters)
	}

	persisted, found, err := store.Load()
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if !found {
		t.Fatal("expected settings to be persisted")
	}
	if persisted.UserAgent != "custom-agent" || len(persisted.Relays) != 1 || persisted.Relays[0] != "wss://relay.example.com" {
		t.Fatalf("persisted settings = %#v", persisted)
	}
}

func TestUpdateIngestSettingsRejectsInvalidRelay(t *testing.T) {
	manager := ingest.NewManager(nil, nil)
	if err := manager.Start(t.Context(), ingest.Settings{}); err != nil {
		t.Fatalf("start manager: %v", err)
	}
	t.Cleanup(manager.Stop)

	previous := ingest.GetManager()
	ingest.SetManager(manager)
	t.Cleanup(func() { ingest.SetManager(previous) })

	_, err := (&Resolver{}).updateIngestSettings(t.Context(), model.AdminIngestSettingsInput{
		Enabled: true,
		Relays:  []string{"https://relay.example.com"},
		Filters: []map[string]any{{"kinds": []any{float64(1)}}},
	})
	if err == nil {
		t.Fatal("expected invalid relay to fail")
	}
}

func TestIngestStatusGraphQLQuery(t *testing.T) {
	manager := ingest.NewManager(nil, nil)
	if err := manager.Start(t.Context(), ingest.Settings{UserAgent: "graphql-agent"}); err != nil {
		t.Fatalf("start manager: %v", err)
	}
	t.Cleanup(manager.Stop)

	previous := ingest.GetManager()
	ingest.SetManager(manager)
	t.Cleanup(func() { ingest.SetManager(previous) })

	query := `query { ingestStatus { enabled running userAgent filters relays { url state connected } } }`
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewBufferString(`{"query":`+stdjsonQuote(query)+`}`))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	httpHandler(&Resolver{}).ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var response struct {
		Data struct {
			IngestStatus struct {
				Enabled   bool             `json:"enabled"`
				Running   bool             `json:"running"`
				UserAgent string           `json:"userAgent"`
				Filters   []map[string]any `json:"filters"`
				Relays    []struct {
					URL       string `json:"url"`
					State     string `json:"state"`
					Connected bool   `json:"connected"`
				} `json:"relays"`
			} `json:"ingestStatus"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := stdjson.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Errors) != 0 {
		t.Fatalf("GraphQL errors = %#v, want none", response.Errors)
	}
	if response.Data.IngestStatus.Running != true {
		t.Fatal("expected running ingest manager")
	}
	if response.Data.IngestStatus.UserAgent != "graphql-agent" {
		t.Fatalf("userAgent = %q", response.Data.IngestStatus.UserAgent)
	}
	if len(response.Data.IngestStatus.Relays) != 0 {
		t.Fatalf("relays = %#v, want none", response.Data.IngestStatus.Relays)
	}
}
