package policies

import (
	"time"

	"github.com/gabrielmoura/nostr-relay-server/internal/security"
	"github.com/nbd-wtf/go-nostr"
)

// rejectFutureEvent rejects events whose created_at is further in the future
// than relay.future_event_limit_seconds. The policy is defined here but is not
// wired into the event pipeline yet.
func (p Policies) rejectFutureEvent(evt *nostr.Event) (bool, string) {
	if p.Config == nil || !p.Config.Relay.RejectFutureEvents {
		return false, ""
	}
	if evt == nil {
		return true, security.Reason(security.PrefixInvalid, "missing event")
	}
	limit := int64(p.Config.Relay.FutureEventLimitSeconds)
	if limit <= 0 {
		return false, ""
	}
	if int64(evt.CreatedAt) > time.Now().Unix()+limit {
		return true, security.Reason(security.PrefixInvalid, "event created_at is too far in the future")
	}
	return false, ""
}

// rejectPastEvent rejects events older than relay.past_event_limit_seconds.
// The policy is defined here but is not wired into the event pipeline yet.
func (p Policies) rejectPastEvent(evt *nostr.Event) (bool, string) {
	if p.Config == nil || !p.Config.Relay.RejectPastEvents {
		return false, ""
	}
	if evt == nil {
		return true, security.Reason(security.PrefixInvalid, "missing event")
	}
	limit := int64(p.Config.Relay.PastEventLimitSeconds)
	if limit <= 0 {
		return false, ""
	}
	if int64(evt.CreatedAt) < time.Now().Unix()-limit {
		return true, security.Reason(security.PrefixInvalid, "event created_at is too far in the past")
	}
	return false, ""
}
