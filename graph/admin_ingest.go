package graph

import (
	"context"
	"fmt"
	"time"

	"github.com/gabrielmoura/nostr-relay-server/graph/model"
	"github.com/gabrielmoura/nostr-relay-server/internal/ingest"
)

// ingestStatus returns the current continuous-ingest snapshot.
func (r *Resolver) ingestStatus(_ context.Context) (*model.AdminIngestStatus, error) {
	manager := ingest.GetManager()
	if manager == nil {
		return nil, fmt.Errorf("ingest manager is not available")
	}
	return ingestStatusModel(manager.Status())
}

// updateIngestSettings validates and applies A/B/C changes at runtime. The
// manager persists accepted settings and reconciles the relay workers.
func (r *Resolver) updateIngestSettings(_ context.Context, input model.AdminIngestSettingsInput) (*model.AdminIngestStatus, error) {
	manager := ingest.GetManager()
	if manager == nil {
		return nil, fmt.Errorf("ingest manager is not available")
	}

	filters, err := ingest.ParseFilters(input.Filters)
	if err != nil {
		return nil, err
	}

	userAgent := ""
	if input.UserAgent != nil {
		userAgent = *input.UserAgent
	}

	settings := ingest.Settings{
		Enabled:   input.Enabled,
		Relays:    input.Relays,
		Filters:   filters,
		UserAgent: userAgent,
	}
	if err := manager.Apply(settings); err != nil {
		return nil, err
	}

	return ingestStatusModel(manager.Status())
}

func ingestStatusModel(status ingest.Status) (*model.AdminIngestStatus, error) {
	filters, err := ingest.RawFilters(status.Filters)
	if err != nil {
		return nil, err
	}

	relays := make([]*model.AdminIngestRelayStatus, 0, len(status.Relays))
	for _, relay := range status.Relays {
		relays = append(relays, &model.AdminIngestRelayStatus{
			URL:         relay.URL,
			State:       relay.State,
			Connected:   relay.Connected,
			LastError:   optionalString(relay.LastError),
			ConnectedAt: optionalUnixSeconds(relay.ConnectedAt),
			LastEventAt: optionalUnixSeconds(relay.LastEventAt),
			Reconnects:  int(relay.Reconnects),
			Received:    int(relay.Received),
			Stored:      int(relay.Stored),
			Duplicates:  int(relay.Duplicates),
			Rejected:    int(relay.Rejected),
			Uncertain:   int(relay.Uncertain),
		})
	}

	return &model.AdminIngestStatus{
		Enabled:   status.Enabled,
		Running:   status.Running,
		UserAgent: status.UserAgent,
		Filters:   filters,
		Relays:    relays,
		UpdatedAt: optionalUnixSeconds(status.UpdatedAt),
	}, nil
}

func optionalUnixSeconds(value time.Time) *int {
	if value.IsZero() {
		return nil
	}
	seconds := int(value.Unix())
	return &seconds
}
