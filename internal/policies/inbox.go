package policies

import (
	"context"

	"github.com/gabrielmoura/nostr-relay-server/internal/dto"
	"github.com/gabrielmoura/nostr-relay-server/internal/security"
	"github.com/nbd-wtf/go-nostr"
)

const (
	KindGiftWrap          = 1059
	KindEphemeralGiftWrap = 21059
	KindDMRelayList       = 10050
)

// IsInboxPublishKind reports whether a kind is a relay-visible private-message
// layer. NIP-17 kinds 13/14/15 are inner seal/rumor layers: they are unsigned or
// unaddressable and must travel inside a gift wrap, so they are never accepted
// as standalone inbox events.
func IsInboxPublishKind(kind int) bool {
	switch kind {
	case nostr.KindEncryptedDirectMessage, KindGiftWrap, KindEphemeralGiftWrap, KindDMRelayList:
		return true
	default:
		return false
	}
}

// ValidateInboxEvent applies the inbox admission policy: only private-message
// kinds, with sender-independent admission so anonymous users can publish.
// Positive kind allowlists and WoT are intentionally bypassed; explicit
// moderation, identity, expiration, payload and spam checks are retained.
func (p Policies) ValidateInboxEvent(ctx context.Context, evt *nostr.Event) (bool, string) {
	if evt == nil {
		return true, "invalid: missing event"
	}
	if !IsInboxPublishKind(evt.Kind) {
		return true, security.Reason(security.PrefixRestricted, "inbox only accepts private-message kinds")
	}
	if reject, reason := validateInboxEventShape(evt); reject {
		return true, reason
	}
	if reject, reason := p.validateEventIdentity(evt); reject {
		return true, reason
	}
	return p.validateStorageEventWithDMImport(ctx, evt, true)
}

func validateInboxEventShape(evt *nostr.Event) (bool, string) {
	switch evt.Kind {
	case nostr.KindEncryptedDirectMessage:
		if !hasTag(evt.Tags, "p") {
			return true, security.Reason(security.PrefixInvalid, "kind 4 requires a recipient p tag")
		}
	case KindGiftWrap, KindEphemeralGiftWrap:
		if countTag(evt.Tags, "p") != 1 {
			return true, security.Reason(security.PrefixInvalid, "gift wrap requires exactly one recipient p tag")
		}
	}
	return false, ""
}

func hasTag(tags nostr.Tags, name string) bool {
	return countTag(tags, name) > 0
}

func countTag(tags nostr.Tags, name string) int {
	count := 0
	for _, tag := range tags {
		if len(tag) >= 2 && tag[0] == name {
			count++
		}
	}
	return count
}

// ValidateInboxFilters requires an authenticated reader and rejects any filter
// that is not explicitly scoped to that reader's private-message data.
func (p Policies) ValidateInboxFilters(ws *dto.WsServer, filters nostr.Filters) (bool, string) {
	if !ws.Inbox {
		return false, ""
	}
	if ws.Authed == "" {
		return true, "auth-required: inbox reads require NIP-42 authentication"
	}
	for _, filter := range filters {
		if reject, reason := validateInboxFilter(ws.Authed, filter); reject {
			return true, reason
		}
	}
	return false, ""
}

func validateInboxFilter(authed string, filter nostr.Filter) (bool, string) {
	if len(filter.Kinds) == 0 {
		return true, security.Reason(security.PrefixRestricted, "inbox requires an explicit private-message kind filter")
	}

	var hasKind4, hasGiftWrap, hasRelayList bool
	for _, kind := range filter.Kinds {
		switch kind {
		case nostr.KindEncryptedDirectMessage:
			hasKind4 = true
		case KindGiftWrap, KindEphemeralGiftWrap:
			hasGiftWrap = true
		case KindDMRelayList:
			hasRelayList = true
		default:
			return true, security.Reason(security.PrefixRestricted, "inbox only serves private-message kinds")
		}
	}

	for _, author := range filter.Authors {
		if author != authed {
			return true, security.Reason(security.PrefixRestricted, "inbox filters must be scoped to the authenticated pubkey")
		}
	}
	for _, receiver := range filter.Tags["p"] {
		if receiver != authed {
			return true, security.Reason(security.PrefixRestricted, "inbox filters must be scoped to the authenticated pubkey")
		}
	}

	scopedByAuthor := containsString(filter.Authors, authed)
	scopedByRecipient := containsString(filter.Tags["p"], authed)

	if hasRelayList && !scopedByAuthor {
		return true, security.Reason(security.PrefixRestricted, "DM relay list filters must be scoped to the authenticated pubkey")
	}
	if hasGiftWrap && !scopedByRecipient {
		return true, security.Reason(security.PrefixRestricted, "gift wrap filters must target the authenticated pubkey")
	}
	if hasKind4 && !scopedByAuthor && !scopedByRecipient {
		return true, security.Reason(security.PrefixRestricted, "direct message filters must be scoped to the authenticated pubkey")
	}
	return false, ""
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
