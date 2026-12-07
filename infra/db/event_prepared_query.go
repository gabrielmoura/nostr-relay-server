package db

import (
	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/nbd-wtf/go-nostr"
)

func preparedQueryForFilter(cfg *config.RelayConfig, filter nostr.Filter) (string, []any, bool) {
	if cfg.FakeDeletion || filter.Search != "" || len(filter.Tags) > 0 {
		return "", nil, false
	}
	if len(filter.IDs) == 1 && len(filter.Authors) == 0 && len(filter.Kinds) == 0 && filter.Since == nil && filter.Until == nil {
		return "ps_event_by_id", []any{filter.IDs[0]}, true
	}
	if len(filter.IDs) == 0 && len(filter.Authors) == 1 && len(filter.Kinds) == 1 && filter.Since == nil && filter.Until == nil {
		return "ps_events_by_pubkey_kind", []any{filter.Authors[0], filter.Kinds[0], filter.Limit}, true
	}
	if len(filter.IDs) == 0 && len(filter.Authors) == 1 && len(filter.Kinds) == 0 && filter.Since == nil && filter.Until == nil {
		return "ps_events_by_pubkey", []any{filter.Authors[0], filter.Limit}, true
	}
	if len(filter.IDs) == 0 && len(filter.Authors) == 0 && len(filter.Kinds) == 1 && filter.Since != nil && filter.Until == nil {
		return "ps_events_by_kind", []any{filter.Kinds[0], *filter.Since, filter.Limit}, true
	}
	return "", nil, false
}

func preparedCountForFilter(cfg *config.RelayConfig, filter nostr.Filter, uncapped bool) (string, []any, bool) {
	if cfg.FakeDeletion || filter.Search != "" || len(filter.Tags) > 0 || len(filter.IDs) > 0 || filter.Since != nil || filter.Until != nil {
		return "", nil, false
	}

	if uncapped {
		switch {
		case len(filter.Authors) == 1 && len(filter.Kinds) == 1:
			return "ps_count_by_author_kind", []any{filter.Authors[0], filter.Kinds[0]}, true
		case len(filter.Authors) == 1 && len(filter.Kinds) > 1:
			return "ps_count_by_author_kinds", []any{filter.Authors[0], filter.Kinds}, true
		case len(filter.Authors) == 1 && len(filter.Kinds) == 0:
			return "ps_count_by_author", []any{filter.Authors[0]}, true
		case len(filter.Authors) == 0 && len(filter.Kinds) == 1:
			return "ps_count_by_kind", []any{filter.Kinds[0]}, true
		default:
			return "", nil, false
		}
	}

	// A missing positive limit means the caller wants an exact count; let the
	// dynamic builder decide instead of preparing an ineffective LIMIT 0.
	if filter.Limit <= 0 {
		return "", nil, false
	}

	switch {
	case len(filter.Authors) == 1 && len(filter.Kinds) == 1:
		return "ps_count_capped_by_author_kind", []any{filter.Authors[0], filter.Kinds[0], filter.Limit}, true
	case len(filter.Authors) == 1 && len(filter.Kinds) == 0:
		return "ps_count_capped_by_author", []any{filter.Authors[0], filter.Limit}, true
	case len(filter.Authors) == 0 && len(filter.Kinds) == 1:
		return "ps_count_capped_by_kind", []any{filter.Kinds[0], filter.Limit}, true
	default:
		return "", nil, false
	}
}
