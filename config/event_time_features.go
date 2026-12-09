package config

import "fmt"

// ValidateEventTimePolicies rejects enabled time-window policies without a
// positive limit. Disabled policies stay inert regardless of the stored limit,
// which keeps configuration rollouts backwards compatible.
func (cfg *Config) ValidateEventTimePolicies() error {
	if cfg == nil {
		return nil
	}
	if cfg.Relay.RejectFutureEvents && cfg.Relay.FutureEventLimitSeconds <= 0 {
		return fmt.Errorf("relay.future_event_limit_seconds must be positive when relay.reject_future_events is enabled")
	}
	if cfg.Relay.RejectPastEvents && cfg.Relay.PastEventLimitSeconds <= 0 {
		return fmt.Errorf("relay.past_event_limit_seconds must be positive when relay.reject_past_events is enabled")
	}
	return nil
}
