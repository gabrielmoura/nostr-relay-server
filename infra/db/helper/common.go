package helper

import (
	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/nbd-wtf/go-nostr"
)

func QueryEventsSql(cfg *config.RelayConfig, filter nostr.Filter, doCount bool) (string, []any, error) {
	normalized, err := NormalizeAndValidateFilter(cfg, filter)
	if err != nil {
		return "", nil, err
	}
	return BuildQuery(normalized, cfg, doCount)
}

func NormalizeAndValidateFilter(cfg *config.RelayConfig, filter nostr.Filter) (nostr.Filter, error) {
	normalized := NormalizeFilter(cfg, filter)
	if err := ValidateFilterLimits(cfg, normalized); err != nil {
		return nostr.Filter{}, err
	}
	return normalized, nil
}

// countUncappedKinds lists the event kinds that may be counted exactly when
// the filter also scopes the count to at least one author.
var countUncappedKinds = map[int]struct{}{
	nostr.KindProfileMetadata:        {},
	nostr.KindRelayListMetadata:      {},
	14:                               {},
	15:                               {},
	13:                               {},
	1059:                             {},
	nostr.KindEncryptedDirectMessage: {},
	443:                              {},
	444:                              {},
	445:                              {},
	10051:                            {},
}

// IsUncappedCountFilter reports whether a normalized COUNT filter may return
// an exact total instead of the pagination cap. Only author-scoped filters
// restricted to authorized event kinds qualify. IDs, tags, search and time
// ranges keep the cap because they are not part of this contract.
func IsUncappedCountFilter(filter nostr.Filter) bool {
	if len(filter.Authors) == 0 || len(filter.Kinds) == 0 {
		return false
	}
	if len(filter.IDs) > 0 || len(filter.Tags) > 0 || filter.Search != "" || filter.Since != nil || filter.Until != nil {
		return false
	}
	for _, kind := range filter.Kinds {
		if _, ok := countUncappedKinds[kind]; !ok {
			return false
		}
	}
	return true
}

// NormalizeAndValidateCountFilter normalizes a COUNT filter and reports whether
// the total may be uncapped. Uncapped filters clear the limit so it does not
// reach the SQL or the query-cache identity; every other filter keeps the
// effective request limit, which caps the counted rows.
func NormalizeAndValidateCountFilter(cfg *config.RelayConfig, filter nostr.Filter) (nostr.Filter, bool, error) {
	normalized := NormalizeFilter(cfg, filter)
	uncapped := IsUncappedCountFilter(normalized)
	if uncapped {
		normalized.Limit = 0
	}
	if err := ValidateFilterLimits(cfg, normalized); err != nil {
		return nostr.Filter{}, false, err
	}
	return normalized, uncapped, nil
}
