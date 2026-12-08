package policies

import (
	"strings"
	"testing"
	"time"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/nbd-wtf/go-nostr"
)

func newEventTimePolicyConfig() *config.Config {
	return &config.Config{
		Relay: config.RelayConfig{
			RejectFutureEvents:      true,
			FutureEventLimitSeconds: 24 * 60 * 60,
			RejectPastEvents:        false,
			PastEventLimitSeconds:   30 * 24 * 60 * 60,
		},
	}
}

func eventAt(offset time.Duration) *nostr.Event {
	return &nostr.Event{CreatedAt: nostr.Timestamp(time.Now().Add(offset).Unix())}
}

func TestRejectFutureEvent(t *testing.T) {
	p := Policies{Config: newEventTimePolicyConfig()}

	if reject, reason := p.rejectFutureEvent(eventAt(12 * time.Hour)); reject {
		t.Fatalf("rejectFutureEvent() = (true, %q), want accepted", reason)
	}

	reject, reason := p.rejectFutureEvent(eventAt(48 * time.Hour))
	if !reject {
		t.Fatal("expected event beyond the future limit to be rejected")
	}
	if !strings.HasPrefix(reason, "invalid:") {
		t.Fatalf("unexpected reason: %q", reason)
	}
}

func TestRejectFutureEventDisabled(t *testing.T) {
	cfg := newEventTimePolicyConfig()
	cfg.Relay.RejectFutureEvents = false
	p := Policies{Config: cfg}

	if reject, reason := p.rejectFutureEvent(eventAt(30 * 24 * time.Hour)); reject {
		t.Fatalf("rejectFutureEvent() = (true, %q), want accepted when disabled", reason)
	}
}

func TestRejectFutureEventIgnoresNonPositiveLimit(t *testing.T) {
	cfg := newEventTimePolicyConfig()
	cfg.Relay.FutureEventLimitSeconds = 0
	p := Policies{Config: cfg}

	if reject, reason := p.rejectFutureEvent(eventAt(30 * 24 * time.Hour)); reject {
		t.Fatalf("rejectFutureEvent() = (true, %q), want fail-open on invalid limit", reason)
	}
}

func TestRejectPastEvent(t *testing.T) {
	cfg := newEventTimePolicyConfig()
	cfg.Relay.RejectPastEvents = true
	p := Policies{Config: cfg}

	if reject, reason := p.rejectPastEvent(eventAt(-10 * 24 * time.Hour)); reject {
		t.Fatalf("rejectPastEvent() = (true, %q), want accepted", reason)
	}

	reject, reason := p.rejectPastEvent(eventAt(-40 * 24 * time.Hour))
	if !reject {
		t.Fatal("expected event beyond the past limit to be rejected")
	}
	if !strings.HasPrefix(reason, "invalid:") {
		t.Fatalf("unexpected reason: %q", reason)
	}
}

func TestRejectPastEventDisabled(t *testing.T) {
	p := Policies{Config: newEventTimePolicyConfig()}

	if reject, reason := p.rejectPastEvent(eventAt(-60 * 24 * time.Hour)); reject {
		t.Fatalf("rejectPastEvent() = (true, %q), want accepted when disabled", reason)
	}
}

func TestEventTimePoliciesRejectMissingEvent(t *testing.T) {
	cfg := newEventTimePolicyConfig()
	cfg.Relay.RejectPastEvents = true
	p := Policies{Config: cfg}

	if reject, reason := p.rejectFutureEvent(nil); !reject {
		t.Fatalf("rejectFutureEvent(nil) = (false, %q), want rejected", reason)
	}
	if reject, reason := p.rejectPastEvent(nil); !reject {
		t.Fatalf("rejectPastEvent(nil) = (false, %q), want rejected", reason)
	}
}

func TestEventTimePoliciesWithoutConfigAreInert(t *testing.T) {
	p := Policies{}

	if reject, reason := p.rejectFutureEvent(eventAt(30 * 24 * time.Hour)); reject {
		t.Fatalf("rejectFutureEvent() = (true, %q), want inert without config", reason)
	}
	if reject, reason := p.rejectPastEvent(eventAt(-60 * 24 * time.Hour)); reject {
		t.Fatalf("rejectPastEvent() = (true, %q), want inert without config", reason)
	}
}
