package config

import (
	"testing"

	"github.com/spf13/viper"
)

func TestEventTimePolicyDefaults(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	setDefaults(false)

	if !viper.GetBool("relay.reject_future_events") {
		t.Fatal("expected future event rejection to be enabled by default")
	}
	if got := viper.GetInt("relay.future_event_limit_seconds"); got != 24*60*60 {
		t.Fatalf("future_event_limit_seconds = %d, want %d", got, 24*60*60)
	}
	if viper.GetBool("relay.reject_past_events") {
		t.Fatal("expected past event rejection to be disabled by default")
	}
	if got := viper.GetInt("relay.past_event_limit_seconds"); got != 30*24*60*60 {
		t.Fatalf("past_event_limit_seconds = %d, want %d", got, 30*24*60*60)
	}
}

func TestValidateEventTimePolicies(t *testing.T) {
	tests := []struct {
		name    string
		relay   RelayConfig
		wantErr bool
	}{
		{
			name: "defaults are valid",
			relay: RelayConfig{
				RejectFutureEvents:      true,
				FutureEventLimitSeconds: 24 * 60 * 60,
				RejectPastEvents:        false,
				PastEventLimitSeconds:   30 * 24 * 60 * 60,
			},
		},
		{
			name: "future policy requires a positive limit",
			relay: RelayConfig{
				RejectFutureEvents:      true,
				FutureEventLimitSeconds: 0,
			},
			wantErr: true,
		},
		{
			name: "past policy requires a positive limit",
			relay: RelayConfig{
				RejectPastEvents:      true,
				PastEventLimitSeconds: 0,
			},
			wantErr: true,
		},
		{
			name: "disabled policies ignore zero limits",
			relay: RelayConfig{
				RejectFutureEvents:      false,
				FutureEventLimitSeconds: 0,
				RejectPastEvents:        false,
				PastEventLimitSeconds:   0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{Relay: tt.relay}
			if err := cfg.ValidateEventTimePolicies(); (err != nil) != tt.wantErr {
				t.Fatalf("ValidateEventTimePolicies() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
