package ingest

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	json "github.com/gabrielmoura/nostr-relay-server/internal/jsonx"
	"github.com/nbd-wtf/go-nostr"
)

const (
	// DefaultUserAgent is sent in the WebSocket handshake of every configured
	// relay when the operator does not set one.
	DefaultUserAgent = "NostrRelayServer"
	// DefaultStateFile holds the operator-edited A/B/C values between restarts.
	DefaultStateFile = "data/ingest.json"

	maxRelays  = 256
	maxFilters = 64
)

// Settings is the runtime configuration of continuous ingestion: the relay
// list (A), the NIP-01 filters (B) and the User-Agent (C). It is the value the
// admin panel edits and the state file persists.
type Settings struct {
	Enabled   bool           `json:"enabled"`
	Relays    []string       `json:"relays"`
	Filters   []nostr.Filter `json:"filters"`
	UserAgent string         `json:"user_agent"`
}

// DefaultSettings returns the disabled baseline used when no source configures
// ingestion.
func DefaultSettings() Settings {
	return Settings{UserAgent: DefaultUserAgent}
}

// SettingsFromConfig converts the YAML/JSON representation of filters into the
// typed runtime settings. Raw filters stay generic in the configuration layer
// because NIP-01 tag keys such as "#e" do not map cleanly through mapstructure.
func SettingsFromConfig(enabled bool, relays []string, rawFilters []map[string]any, userAgent string) (Settings, error) {
	filters, err := ParseFilters(rawFilters)
	if err != nil {
		return Settings{}, err
	}
	return Settings{
		Enabled:   enabled,
		Relays:    relays,
		Filters:   filters,
		UserAgent: userAgent,
	}.Normalize()
}

// ParseFilters decodes NIP-01 filter objects from configuration or GraphQL
// input. Each entry is validated by the go-nostr JSON decoder.
func ParseFilters(raw []map[string]any) ([]nostr.Filter, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > maxFilters {
		return nil, fmt.Errorf("too many filters: %d (max %d)", len(raw), maxFilters)
	}

	filters := make([]nostr.Filter, 0, len(raw))
	for index, item := range raw {
		encoded, err := json.Marshal(item)
		if err != nil {
			return nil, fmt.Errorf("filter %d: %w", index, err)
		}
		var filter nostr.Filter
		if err := json.Unmarshal(encoded, &filter); err != nil {
			return nil, fmt.Errorf("filter %d: %w", index, err)
		}
		filters = append(filters, filter)
	}
	return filters, nil
}

// RawFilters converts typed filters back to the generic form accepted by the
// configuration and GraphQL layers.
func RawFilters(filters []nostr.Filter) ([]map[string]any, error) {
	if len(filters) == 0 {
		return []map[string]any{}, nil
	}
	raw := make([]map[string]any, 0, len(filters))
	for index, filter := range filters {
		encoded, err := json.Marshal(filter)
		if err != nil {
			return nil, fmt.Errorf("filter %d: %w", index, err)
		}
		var item map[string]any
		if err := json.Unmarshal(encoded, &item); err != nil {
			return nil, fmt.Errorf("filter %d: %w", index, err)
		}
		raw = append(raw, item)
	}
	return raw, nil
}

// Normalize trims and de-duplicates the relay list, applies the default
// User-Agent and rejects settings that cannot produce a valid subscription.
func (s Settings) Normalize() (Settings, error) {
	out := s

	out.UserAgent = strings.TrimSpace(out.UserAgent)
	if out.UserAgent == "" {
		out.UserAgent = DefaultUserAgent
	}

	relays, err := NormalizeRelays(out.Relays)
	if err != nil {
		return Settings{}, err
	}
	out.Relays = relays

	if len(out.Filters) > maxFilters {
		return Settings{}, fmt.Errorf("too many filters: %d (max %d)", len(out.Filters), maxFilters)
	}
	if out.Enabled {
		if len(out.Relays) == 0 {
			return Settings{}, errors.New("ingest requires at least one relay")
		}
		if len(out.Filters) == 0 {
			return Settings{}, errors.New("ingest requires at least one filter")
		}
	}

	return out, nil
}

// NormalizeRelays validates and canonicalizes relay URLs. Duplicate entries are
// removed while the operator-provided order is preserved.
func NormalizeRelays(relays []string) ([]string, error) {
	if len(relays) == 0 {
		return []string{}, nil
	}
	if len(relays) > maxRelays {
		return nil, fmt.Errorf("too many relays: %d (max %d)", len(relays), maxRelays)
	}

	out := make([]string, 0, len(relays))
	seen := make(map[string]struct{}, len(relays))
	for _, raw := range relays {
		normalized, err := normalizeRelayURL(raw)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out, nil
}

func normalizeRelayURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("relay URL cannot be empty")
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("invalid relay URL %q: %w", raw, err)
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "ws" && parsed.Scheme != "wss" {
		return "", fmt.Errorf("invalid relay URL %q: expected ws:// or wss://", raw)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("invalid relay URL %q: missing host", raw)
	}

	return strings.TrimRight(parsed.String(), "/"), nil
}

// SameSubscription reports whether two settings require the same REQ and
// handshake. A change forces every relay worker to reconnect.
func SameSubscription(a, b Settings) bool {
	if a.UserAgent != b.UserAgent {
		return false
	}
	if len(a.Filters) != len(b.Filters) {
		return false
	}
	for index := range a.Filters {
		left, errLeft := json.Marshal(a.Filters[index])
		right, errRight := json.Marshal(b.Filters[index])
		if errLeft != nil || errRight != nil || string(left) != string(right) {
			return false
		}
	}
	return true
}
