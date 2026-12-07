package graph

import (
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/graph/model"
)

func TestDecodeRESTLabelsNormalizesLowercaseTargetTypesAndSkipsInvalidTargets(t *testing.T) {
	payload := []byte(`{
		"items": [
			{
				"id": "evt-1",
				"pubkey": "pk-1",
				"author_npub": "npub1example",
				"created_at": 1700000000,
				"kind": 1985,
				"content": "spam",
				"namespace": "ugc",
				"labels": ["spam"],
				"target": {"type": "event", "value": "target-evt-1", "relay_hint": "wss://relay.example"},
				"tags": [["e", "target-evt-1"], ["L", "ugc"], ["l", "spam", "ugc"]]
			},
			{
				"id": "evt-2",
				"pubkey": "pk-2",
				"created_at": 1700000001,
				"kind": 1985,
				"content": "",
				"namespace": "ugc",
				"labels": ["bot"],
				"target": {"type": "", "value": ""},
				"tags": [["L", "ugc"], ["l", "bot", "ugc"]]
			},
			{
				"id": "evt-3",
				"pubkey": "pk-3",
				"created_at": 1700000002,
				"kind": 1985,
				"content": "",
				"namespace": "#t",
				"labels": ["news"],
				"target": {"type": "pubkey", "value": "pk-target"},
				"tags": [["p", "pk-target"]]
			}
		],
		"total": 3,
		"limit": 50,
		"offset": 0,
		"has_more": false
	}`)

	items, pageInfo, err := decodeRESTPage[restAdminLabelEvent](payload)
	if err != nil {
		t.Fatalf("decodeRESTPage() error = %v", err)
	}
	if pageInfo.Total != 3 {
		t.Fatalf("pageInfo.Total = %d, want 3", pageInfo.Total)
	}

	mapped := mapValidLabelEvents(items)
	if len(mapped) != 2 {
		t.Fatalf("len(mapped) = %d, want 2", len(mapped))
	}
	if mapped[0].Target.Type != model.LabelTargetTypeEvent || mapped[1].Target.Type != model.LabelTargetTypePubkey {
		t.Fatalf("mapped target types = (%q, %q), want (EVENT, PUBKEY)", mapped[0].Target.Type, mapped[1].Target.Type)
	}
	if len(mapped[0].Tags) != 3 || len(mapped[0].Tags[0].Values) != 2 {
		t.Fatalf("mapped[0].Tags = %#v", mapped[0].Tags)
	}
}
