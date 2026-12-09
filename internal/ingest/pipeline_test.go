package ingest

import (
	"context"
	"errors"
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/infra/ingestion"
	nostrcustom "github.com/gabrielmoura/nostr-relay-server/infra/nostr-custom"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

type fakeEventStore struct {
	events        map[string]*nostr.Event
	deletedIDs    []string
	vanishPubkeys []string
	inserted      []*nostr.Event
	queryErr      error
	deleteErr     error
	insertErr     error
}

func newFakeEventStore(events ...*nostr.Event) *fakeEventStore {
	store := &fakeEventStore{events: make(map[string]*nostr.Event, len(events))}
	for _, event := range events {
		store.events[event.ID] = event
	}
	return store
}

func (f *fakeEventStore) QueryEvents(_ context.Context, filter nostr.Filter) ([]*nostr.Event, error) {
	if f.queryErr != nil {
		return nil, f.queryErr
	}
	var out []*nostr.Event
	for _, id := range filter.IDs {
		if event, ok := f.events[id]; ok {
			out = append(out, event)
		}
	}
	return out, nil
}

func (f *fakeEventStore) DeleteEvent(_ context.Context, id, _ string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.events, id)
	f.deletedIDs = append(f.deletedIDs, id)
	return nil
}

func (f *fakeEventStore) DeleteAllEventsByPubkey(_ context.Context, pubkey string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	for id, event := range f.events {
		if event.PubKey == pubkey {
			delete(f.events, id)
		}
	}
	f.vanishPubkeys = append(f.vanishPubkeys, pubkey)
	return nil
}

func (f *fakeEventStore) InsertEvent(_ context.Context, event *nostr.Event) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	f.inserted = append(f.inserted, event)
	return nil
}

func deletionEvent(author string, targets ...string) *nostr.Event {
	tags := make(nostr.Tags, 0, len(targets))
	for _, target := range targets {
		tags = append(tags, nostr.Tag{"e", target})
	}
	return &nostr.Event{ID: "deletion-event", PubKey: author, Kind: nostr.KindDeletion, Tags: tags}
}

func TestApplyDeletionRemovesOwnedTarget(t *testing.T) {
	target := &nostr.Event{ID: "target", PubKey: "author", Kind: 1}
	store := newFakeEventStore(target)
	sink := &DurableSink{Store: store}

	outcome := sink.applyDeletion(context.Background(), deletionEvent("author", "target"))

	require.False(t, outcome.Rejected)
	require.Empty(t, store.events)
	require.Equal(t, []string{"target"}, store.deletedIDs)
}

func TestApplyDeletionRejectsForeignTarget(t *testing.T) {
	target := &nostr.Event{ID: "target", PubKey: "someone-else", Kind: 1}
	store := newFakeEventStore(target)
	sink := &DurableSink{Store: store}

	outcome := sink.applyDeletion(context.Background(), deletionEvent("author", "target"))

	require.True(t, outcome.Rejected)
	require.Contains(t, outcome.Reason, "does not own")
	require.Len(t, store.events, 1)
	require.Empty(t, store.deletedIDs)
}

func TestApplyDeletionWithoutTagsIsRejected(t *testing.T) {
	sink := &DurableSink{Store: newFakeEventStore()}

	outcome := sink.applyDeletion(context.Background(), deletionEvent("author"))

	require.True(t, outcome.Rejected)
	require.Contains(t, outcome.Reason, "no e tags")
}

func TestApplyDeletionIgnoresUnknownTarget(t *testing.T) {
	store := newFakeEventStore()
	sink := &DurableSink{Store: store}

	outcome := sink.applyDeletion(context.Background(), deletionEvent("author", "missing"))

	require.False(t, outcome.Rejected)
	require.Empty(t, store.deletedIDs)
}

func TestApplyDeletionReportsQueryFailure(t *testing.T) {
	store := newFakeEventStore()
	store.queryErr = errors.New("db down")
	sink := &DurableSink{Store: store}

	outcome := sink.applyDeletion(context.Background(), deletionEvent("author", "target"))

	require.True(t, outcome.Rejected)
	require.Contains(t, outcome.Reason, "failed to query")
}

func TestApplyVanishDeletesAuthorEventsAndStoresEvidence(t *testing.T) {
	vanish := &nostr.Event{ID: "vanish", PubKey: "author", Kind: nostrcustom.KindVanish}
	store := newFakeEventStore(
		&nostr.Event{ID: "note", PubKey: "author", Kind: 1},
		&nostr.Event{ID: "other", PubKey: "other", Kind: 1},
	)
	sink := &DurableSink{Store: store, VanishEnabled: true}

	outcome := sink.applyVanish(context.Background(), vanish)

	require.True(t, outcome.Stored)
	require.Equal(t, []string{"author"}, store.vanishPubkeys)
	require.Len(t, store.inserted, 1)
	require.Contains(t, store.events, "other")
}

func TestVanishAppliesOnlyForMatchingRelayTag(t *testing.T) {
	sink := &DurableSink{VanishEnabled: true, CanonicalURL: "wss://relay.example.com"}

	require.False(t, sink.vanishApplies(&nostr.Event{Tags: nostr.Tags{{"relay", "wss://other.example.com"}}}))
	require.True(t, sink.vanishApplies(&nostr.Event{Tags: nostr.Tags{{"relay", "wss://relay.example.com"}}}))
	require.True(t, sink.vanishApplies(&nostr.Event{Tags: nostr.Tags{{"relay", "ALL_RELAYS"}}}))

	disabled := &DurableSink{VanishEnabled: false, CanonicalURL: "wss://relay.example.com"}
	require.False(t, disabled.vanishApplies(&nostr.Event{Tags: nostr.Tags{{"relay", "wss://relay.example.com"}}}))
}

func TestOutcomeFromReceiptMarksEmptyReceiptUncertain(t *testing.T) {
	outcome := outcomeFromReceipt(ingestion.Receipt{})

	require.True(t, outcome.Uncertain)
	require.Contains(t, outcome.Reason, "unavailable")
}
