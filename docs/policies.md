# Policies

## Overview

This document consolidates the policies currently enforced by the relay and defines the target refactor for a single policy entrypoint used by WebSocket handlers, batch ingestion, and stream forwarding.

## Current Policies Found

### Event Policies

Content deduplication and similarity checks can operate in `observe`, `flag`, or `reject` mode. Deduplication uses normalized exact content; similarity uses 64-bit SimHash with four LSH bands. `flag` records an internal admin-review flag only after an event is persisted. `reject` returns a protocol-safe `restricted` reason without storing the content, normalized content, hash, or fingerprint.

| Policy | Current Location | Purpose |
|---|---|---|
| Event ID validation | `infra/handler/event/event.go` | Validates that `event.id` matches the serialized SHA256 |
| Signature validation | `infra/handler/event/event.go` | Verifies event signature |
| Banned user check | `internal/policies/event.go`, `internal/policies/req.go` | Rejects events from banned pubkeys |
| Maximum event size | `internal/policies/event.go` | Rejects oversized events |
| Expiration timestamp (NIP-40) | `internal/policies/event.go` | Rejects expired events |
| Minimum POW (NIP-13) | `internal/policies/event.go` | Enforces proof-of-work threshold |
| Large tag values | `internal/policies/event.go` | Rejects large indexable tags |
| Too many indexable tags | `internal/policies/event.go` | Limits single-letter tags |
| Base64 media rejection | `internal/policies/event.go` | Rejects inline media blobs in event content |
| Replaceable semantics | `infra/handler/event/event.go` | Deletes previous replaceable/addressable events before insert |
| Ephemeral semantics | `infra/handler/event/event.go` | Avoids persistence for ephemeral kinds |
| Inbox publication allowlist | `internal/policies/inbox.go` | Restricts `/inbox` EVENT to kinds `4`, `1059`, `21059`, `10050` and their required recipient tags |

### Request Policies

| Policy | Current Location | Purpose |
|---|---|---|
| Banned requester check | `internal/policies/req.go` | Blocks REQ for banned authenticated users |
| Empty filter rejection | `internal/policies/req.go` | Rejects empty subscriptions when disabled |
| Anti-sync-bot rule | `internal/policies/req.go` | Requires author constraint for certain note sync patterns |
| Protected kinds auth check | `internal/policies/req.go` | Restricts protected kinds without auth |
| Public kinds-only access | `internal/policies/req.go` | Restricts unauthenticated REQ filters when auth is enabled |
| Inbox owner-scoped read | `internal/policies/inbox.go` | Requires NIP-42 and filters scoped to the authenticated pubkey on `/inbox` |

### DM Inbox (`/inbox`)

`/inbox` separates anonymous publication from authenticated reads. On this
connection, `ValidateInboxEvent` bypasses only the positive kind allowlist and
the web-of-trust check; identity, blacklist, moderation, expiration, PoW, tag,
payload and spam policies remain active. `ValidateInboxFilters` runs before the
common request rules and requires explicit `4`, `1059`, `21059` or `10050`
filters scoped to the authenticated pubkey. Gift-wrap filters must be isolated
and addressed to the reader; `10050` reads must be author-scoped.

The full lifecycle, filter matrix and error contract are documented in
[`inbox-endpoint.md`](inbox-endpoint.md).

### Stream / Forwarding Rules

| Rule | Current Location | Purpose |
|---|---|---|
| Upstream forwarding kind allowlist | `infra/stream/event.go` | Limits which kinds are forwarded upstream |
| Downstream request forwarding | `infra/stream/req.go` | Pulls from relay pool when local query is empty |

## Defined Policies Not Yet Enforced

These policies are implemented as isolated rules in
`internal/policies/event_time.go` and validated at configuration load time, but
they are intentionally **not wired into `ValidateIncomingEvent`,
`ValidateBatchEvent` or `ValidateDMImportEvent` yet**. They do not affect
acceptance until the enforcement step is added.

| Policy | Config Keys | Default | Purpose |
|---|---|---|---|
| Future `created_at` window | `relay.reject_future_events`, `relay.future_event_limit_seconds` | `true`, `86400` | Rejects events whose `created_at` is more than one day in the future. |
| Past `created_at` window | `relay.reject_past_events`, `relay.past_event_limit_seconds` | `false`, `2592000` | Rejects events older than 30 days when explicitly enabled. |

`relay.future_event_limit_seconds` and `relay.past_event_limit_seconds` are
durations in seconds. An enabled policy requires a positive limit; a disabled
policy ignores its limit. The rules fail open when the limit is not positive,
so an invalid runtime override cannot reject every event.

## Target Refactor

### Single Policy Hub

Create a single policy hub with explicit entrypoints:

- `ValidateIncomingEvent(ctx, ws, evt)`
- `ValidateIncomingReq(ctx, ws, subID, filters)`
- `ValidateBatchEvent(ctx, evt)`
- `ShouldForwardEvent(evt)`
- `NormalizeFilter(filter)`

The hub should return structured decisions instead of mixing validation with transport concerns.

### Policy Execution Order

#### Incoming EVENT

1. Decode payload
2. Validate event ID
3. Validate signature
4. Validate banned pubkey
5. Validate event size
6. Validate expiration
7. Validate POW
8. Validate tag size/count
9. Validate content policy
10. Apply event-kind semantics (ephemeral/replaceable/addressable)
11. Enqueue for ingestion

#### Batch Ingestion

1. Deduplicate event IDs
2. Re-run storage-safe policy validation
3. Partition by semantic type
4. Execute replace/delete preparation
5. Insert valid events in batch
6. Cache and notify listeners
7. Forward eligible events upstream

#### Incoming REQ

1. Decode subscription id
2. Decode filters
3. Normalize filter limits
4. Validate requester auth policy
5. Validate non-empty filters
6. Validate anti-sync-bot rule
7. Validate protected kinds
8. Execute query / stream fallback
9. Register subscription

## Refactor Goals

- Keep transport code in `infra/handler` thin
- Move all policy decisions to one package
- Reuse the same rules in live ingest and batch ingest
- Avoid duplicate checks scattered across handlers
- Keep errors deterministic and protocol-safe

## Non-Goals

- No generic rule engine
- No DSL for policies
- No extra abstraction layers for rules that are used in only one place

## Planned Package Shape

```text
internal/policies/
  hub.go            # public entrypoints
  event_rules.go    # event-only rules
  req_rules.go      # request-only rules
  shared.go         # shared helpers, normalization, ban lookup
  decision.go       # small result structs
```

## Batch Ingestion Policy Requirements

The ingestion pipeline must enforce at least these checks before persistence:

- duplicate event id
- banned pubkey
- invalid signature or invalid id
- expired event
- insufficient POW
- invalid tag constraints
- disallowed content
- replaceable/addressable conflict resolution

## Stream Performance Refactor Requirements

`infra/stream` should:

- avoid synchronous hot-path forwarding in handlers
- use non-blocking enqueue with bounded workers
- separate upstream event forwarding from downstream REQ backfill
- deduplicate repeated forwarded requests when possible
- skip forwarding for unsupported kinds early
