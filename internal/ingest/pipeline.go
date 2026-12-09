package ingest

import (
	"context"
	"errors"
	"fmt"
	"strings"

	dbstore "github.com/gabrielmoura/nostr-relay-server/infra/db"
	"github.com/gabrielmoura/nostr-relay-server/infra/handler/listener"
	"github.com/gabrielmoura/nostr-relay-server/infra/ingestion"
	nostrcustom "github.com/gabrielmoura/nostr-relay-server/infra/nostr-custom"
	"github.com/gabrielmoura/nostr-relay-server/internal/policies"
	"github.com/nbd-wtf/go-nostr"
	"go.uber.org/zap"
)

// Outcome is the result of ingesting one received event. Exactly one of the
// result flags is expected to be true; a handled special event (NIP-09
// deletion) leaves all of them false because nothing is stored.
type Outcome struct {
	Stored    bool
	Duplicate bool
	Rejected  bool
	Uncertain bool
	Reason    string
}

// Sink ingests one event received from a remote relay.
type Sink interface {
	Ingest(ctx context.Context, evt *nostr.Event) Outcome
}

// EventStore is the subset of the relay database required by ingest side
// effects. It is an interface so the pipeline can be tested without Postgres.
type EventStore interface {
	QueryEvents(ctx context.Context, filter nostr.Filter) ([]*nostr.Event, error)
	DeleteEvent(ctx context.Context, id, reasonID string) error
	DeleteAllEventsByPubkey(ctx context.Context, pubkey string) error
	InsertEvent(ctx context.Context, evt *nostr.Event) error
}

// DurableSink validates remote events with the relay write policy and persists
// them through the durable ingestion queue. NIP-09 deletions and NIP-62 vanish
// requests are applied directly, mirroring the local relay write path.
type DurableSink struct {
	Store EventStore

	// VanishEnabled mirrors relay.vanish_event: the relay only honours NIP-62
	// requests when the feature is enabled.
	VanishEnabled bool
	// CanonicalURL is matched against the "relay" tag of vanish events.
	CanonicalURL string
}

// Ingest implements Sink.
func (s *DurableSink) Ingest(ctx context.Context, evt *nostr.Event) Outcome {
	if evt == nil {
		return Outcome{Rejected: true, Reason: "invalid: missing event"}
	}
	if policies.P == nil {
		return Outcome{Rejected: true, Reason: "error: write policy unavailable"}
	}

	// Full local write policy: identity, size, bans, expiry, PoW, tag limits,
	// kind allowlists, web of trust, content defense and NIP-29 groups.
	if reject, reason := policies.P.ValidateIncomingEvent(ctx, evt); reject {
		return Outcome{Rejected: true, Reason: reason}
	}

	switch {
	case evt.Kind == nostr.KindDeletion:
		return s.applyDeletion(ctx, evt)
	case evt.Kind == nostrcustom.KindVanish && s.vanishApplies(evt):
		return s.applyVanish(ctx, evt)
	}

	receipt, _ := ingestion.PushDurable(ctx, evt)
	return outcomeFromReceipt(receipt)
}

func outcomeFromReceipt(receipt ingestion.Receipt) Outcome {
	outcome := Outcome{
		Stored:    receipt.Inserted,
		Duplicate: receipt.Duplicate,
		Rejected:  receipt.Rejected,
		Uncertain: receipt.Uncertain,
		Reason:    receipt.Reason,
	}
	if !outcome.Stored && !outcome.Duplicate && !outcome.Rejected && !outcome.Uncertain {
		outcome.Uncertain = true
		if outcome.Reason == "" {
			outcome.Reason = "error: ingestion queue unavailable"
		}
	}
	return outcome
}

// applyDeletion implements the NIP-09 subset supported by the relay: every "e"
// tag is looked up and removed only when the deletion author owns the target.
// The deletion event itself is not stored, matching the local relay path.
func (s *DurableSink) applyDeletion(ctx context.Context, evt *nostr.Event) Outcome {
	if s.Store == nil {
		return Outcome{Rejected: true, Reason: "error: event store unavailable"}
	}

	ids := make([]string, 0, len(evt.Tags))
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			if value := strings.TrimSpace(tag[1]); value != "" {
				ids = append(ids, value)
			}
		}
	}
	if len(ids) == 0 {
		return Outcome{Rejected: true, Reason: "invalid: deletion event has no e tags"}
	}

	for _, id := range ids {
		targets, err := s.Store.QueryEvents(ctx, nostr.Filter{IDs: []string{id}})
		if err != nil {
			return Outcome{Rejected: true, Reason: "error: failed to query deletion target"}
		}
		for _, target := range targets {
			if target == nil {
				continue
			}
			if target.PubKey != evt.PubKey {
				return Outcome{Rejected: true, Reason: "restricted: deletion author does not own target"}
			}
			if err := s.Store.DeleteEvent(ctx, target.ID, evt.ID); err != nil {
				logger().Warn("ingest deletion failed",
					zap.String("relay_event_id", evt.ID),
					zap.String("target_id", target.ID),
					zap.Error(err))
				return Outcome{Rejected: true, Reason: "error: failed to delete target event"}
			}
		}
	}

	listener.NotifyListeners(evt)
	return Outcome{}
}

func (s *DurableSink) vanishApplies(evt *nostr.Event) bool {
	if !s.VanishEnabled {
		return false
	}
	for _, tag := range evt.Tags {
		if len(tag) > 1 && tag[0] == "relay" {
			if tag[1] == s.CanonicalURL || tag[1] == "ALL_RELAYS" {
				return true
			}
		}
	}
	return false
}

// applyVanish implements NIP-62: remove every stored event of the author and
// keep the vanish event as evidence.
func (s *DurableSink) applyVanish(ctx context.Context, evt *nostr.Event) Outcome {
	if s.Store == nil {
		return Outcome{Rejected: true, Reason: "error: event store unavailable"}
	}

	if err := s.Store.DeleteAllEventsByPubkey(ctx, evt.PubKey); err != nil {
		logger().Warn("ingest vanish deletion failed",
			zap.String("pubkey", evt.PubKey),
			zap.String("event_id", evt.ID),
			zap.Error(err))
		return Outcome{Rejected: true, Reason: "error: failed to delete events for pubkey"}
	}

	if err := s.Store.InsertEvent(ctx, evt); err != nil && !errors.Is(err, dbstore.ErrDupEvent) {
		// Deletion is the primary effect; a failed evidence insert must not
		// turn a successful vanish into a retry loop.
		logger().Warn("ingest vanish evidence insert failed",
			zap.String("pubkey", evt.PubKey),
			zap.String("event_id", evt.ID),
			zap.Error(err))
		return Outcome{Reason: fmt.Sprintf("vanish applied without stored evidence: %v", err)}
	}

	listener.NotifyListeners(evt)
	return Outcome{Stored: true}
}
