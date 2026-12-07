# DM Inbox Endpoint (`/inbox`)

## Purpose

`/inbox` is a dedicated WebSocket entrypoint for relay-visible private-message
envelopes. It separates two operations that the public root endpoint treats as
one policy surface:

- **Publish is open.** Any client can deliver an event addressed to a recipient,
  even without authenticating to the relay. This lets a sender deposit a DM on a
  relay chosen by the recipient.
- **Read is owner-scoped.** `REQ` and `COUNT` require NIP-42 and only expose
  events in which the authenticated pubkey is the author or a `p` recipient.

The endpoint is a relay capability, not a new NIP. It does not change the
NIP-11 `supported_nips` list and does not imply that the relay decrypts or
interprets NIP-04/NIP-17/NIP-59 payloads.

## Connection lifecycle

1. Client upgrades `GET /inbox` to WebSocket.
2. The upgrade reuses the root handler but skips NIP-11 and the public UI.
   A non-upgrade request receives `426 Upgrade Required`.
3. NIP-86 IP blocking and the usual WebSocket limits still apply, but the
   endpoint does not serve NIP-86 JSON-RPC.
4. The relay sends an `AUTH` challenge immediately, even when NIP-42 is
   disabled for the root endpoint.
5. Negentropy messages are rejected with a `NOTICE`.
6. DM-import dispatch is disabled on this connection.

The root `/` endpoint keeps its existing behavior; `/inbox` is additive.

```text
Client                         Relay
  |  GET /inbox (Upgrade)         |
  |----------------------------->|
  |  AUTH <challenge>             |
  |<-----------------------------|
  |  AUTH kind:22242              |
  |----------------------------->|
  |  OK / authenticated           |
  |<-----------------------------|
  |  EVENT (no auth required)     |
  |----------------------------->|
  |  OK true (queued)             |
  |<-----------------------------|
  |  REQ / COUNT (auth required)  |
  |----------------------------->|
  |  EVENT* / COUNT result        |
  |<-----------------------------|
```

## Accepted kinds

Only relay-visible private-message layers are accepted. The inner NIP-17 layers
are deliberately rejected as standalone events because they are unsigned or
unaddressable.

| Kind | Meaning | Accepted | Persistence |
|---|---|---|---|
| `4` | NIP-04 encrypted direct message | Yes | Stored |
| `1059` | NIP-59 gift wrap | Yes | Stored |
| `21059` | NIP-59 ephemeral gift wrap | Yes | Live delivery only, never stored |
| `10050` | NIP-17 DM relay list | Yes | Stored as a replaceable event |
| `13` | NIP-59 seal | No | Must travel inside a gift wrap |
| `14` | NIP-17 rumor (direct message) | No | Must travel inside a gift wrap |
| `15` | NIP-17 rumor (file message) | No | Must travel inside a gift wrap |

Shape requirements:

| Kind | Required shape |
|---|---|
| `4` | At least one `p` tag with a recipient value |
| `1059`, `21059` | Exactly one `p` tag with a recipient value |
| `10050` | No additional tag requirement; normal replaceable semantics apply |

## Publish flow

Publication through `/inbox` does not require NIP-42.

```text
EVENT
  -> processInboxEvent
  -> security.S.ValidateEvent (rate limits, temporary defenses)
  -> policies.P.ValidateInboxEvent
       1. inbox kind allowlist
       2. per-kind recipient shape
       3. event identity and signature
       4. storage policy with DM-import bypass
  -> ingestion.PushInbox
  -> ingestion worker flush
       -> insertInboxBatch (revalidates before persistence)
       -> persist non-ephemeral events
       -> notify listener, stream, pubsub, cache
  -> OK true once the event is queued
```

`ValidateInboxEvent` intentionally bypasses only the positive kind allowlist and
the web-of-trust check. It retains:

- event ID and signature validation;
- configured kind blacklists;
- banned pubkeys and banned event IDs;
- NIP-40 expiration, minimum PoW, tag limits and base64-media rejection;
- Marmot MIP-00 validation;
- content deduplication/similarity spam checks;
- maximum event size and security payload limits.

Because `OK true` is returned when the event enters the ingestion queue, a later
database error is logged and reflected in ingestion metrics rather than in a
second `OK` for that event. This matches the existing ingestion contract.

When the queue is full the relay returns:

```json
["OK","<event-id>",false,"error: ingestion queue is full"]
```

## Read flow

`REQ` and `COUNT` are validated by the same inbox filter policy before the
common request rules run.

```text
REQ / COUNT
  -> ValidateInboxFilters
       1. connection must be marked Inbox
       2. NIP-42 identity required
       3. explicit private-message kinds required
       4. every author and every p value must equal the authenticated pubkey
  -> common filter normalization and security limits
  -> common DM access rule (kind 4 / 1059 / 21059)
  -> query or count
  -> dmimport.VisibleToWithConcord per delivered event
```

Unauthenticated requests receive both an `AUTH` challenge and a `CLOSED`
envelope with an `auth-required:` reason. `COUNT` follows the same rule.

### Filter rules

| Filter | Result |
|---|---|
| `{"kinds":[4],"authors":[self]}` | Allowed (sent DMs) |
| `{"kinds":[4],"#p":[self]}` | Allowed (received DMs) |
| `{"kinds":[4],"authors":[self],"#p":[self]}` | Allowed |
| `{"kinds":[4]}` | Rejected: no owner scope |
| `{"kinds":[4],"authors":[other]}` | Rejected: foreign author |
| `{"kinds":[4],"#p":[other]}` | Rejected: foreign recipient |
| `{"kinds":[1059],"#p":[self]}` | Allowed (single kind) |
| `{"kinds":[21059],"#p":[self]}` | Allowed (single kind) |
| `{"kinds":[1059]}` / `{"kinds":[21059]}` | Rejected: no recipient |
| `{"kinds":[1059,4],"#p":[self],"authors":[self]}` | Rejected: gift-wrap filters must be isolated |
| `{"kinds":[10050],"authors":[self]}` | Allowed |
| `{"kinds":[10050]}` / `{"kinds":[10050],"#p":[self]}` | Rejected: relay list reads are author-scoped |
| `{"kinds":[1],"authors":[self]}` | Rejected: non-private-message kind |
| `{}` / no `kinds` | Rejected: explicit kinds required |
| Any filter without NIP-42 | Rejected: `auth-required:` |

Examples:

```json
["REQ","dm-in",{"kinds":[1059],"#p":["<hex-pubkey>"],"limit":50}]
["REQ","dm-out",{"kinds":[4],"authors":["<hex-pubkey>"],"limit":50}]
["REQ","dm-relays",{"kinds":[10050],"authors":["<hex-pubkey>"],"limit":1}]
["COUNT","dm-count",{"kinds":[4],"#p":["<hex-pubkey>"]}]
```

## Live delivery and visibility

- Accepted stored and ephemeral events are delivered through the existing
  listener/pubsub paths.
- `21059` is ephemeral: it is delivered live but never written to PostgreSQL.
- Recipient visibility for `4`, `1059` and `21059` is enforced during `REQ`,
  `COUNT`, live delivery and query-cache surfaces through
  `dmimport.VisibleToWithConcord`.
- `10050` is a replaceable list; normal replaceable semantics select the newest
  event per pubkey.

## Interoperability boundaries

- The relay does not decrypt NIP-04, NIP-17 or NIP-59 content.
- Accepting `21059` on `/inbox` does not enable NIP-59 unwrapping anywhere else.
  The Cordn coordinator remains plaintext-only and still rejects encrypted
  ContextVM envelopes, as documented in
  [`cordn-concord-architecture.md`](cordn-concord-architecture.md).
- Concord gift-wrap queries on `/` keep their separate author-scoped policy.
- NIP-04, NIP-17 and NIP-59 are not advertised as dedicated relay NIPs; see
  [`nip-support.md`](nip-support.md).

## Errors and notices

| Situation | Response |
|---|---|
| Non-private-message kind | `OK false`, `restricted: inbox only accepts private-message kinds` |
| Kind `4` without `p` | `OK false`, `invalid: kind 4 requires a recipient p tag` |
| Gift wrap without exactly one `p` | `OK false`, `invalid: gift wrap requires exactly one recipient p tag` |
| Queue full | `OK false`, `error: ingestion queue is full` |
| Read without NIP-42 | `AUTH` challenge and `CLOSED`, `auth-required: inbox reads require NIP-42 authentication` |
| Filter without kinds | `CLOSED`, `restricted: inbox requires an explicit private-message kind filter` |
| Foreign author or recipient | `CLOSED`, `restricted: inbox filters must be scoped to the authenticated pubkey` |
| Negentropy message | `NOTICE`, `restricted: negentropy is not available on the inbox endpoint` |

## Deployment notes

- NIP-42 validation compares the client `relay` tag with
  `relay_information.canonical_url` and configured auth relay aliases, plus any
  active privacy-network auth URLs. At least one `ws://` or `wss://` URL must
  match what clients use, otherwise authentication fails with `relay_mismatch`.
- `/inbox` enables NIP-42 for itself even when relay-wide authentication and DM
  import are disabled.
- Because publication is anonymous and bypasses the web of trust, operators
  should rely on rate limits, content moderation, blacklists and standard
  security limits for this surface.
- Clients should fetch relay metadata from `/`; `/inbox` does not serve NIP-11.

## Tests

- `internal/policies/inbox_test.go` — accepted kinds, shape rules and filter
  scoping.
- `internal/dmimport/admission_test.go` — `21059` authorization and visibility.
- `internal/policies/dm_import_test.go` — `21059` filter access.
- `infra/handler/ws/message_router_test.go` — negentropy rejection on inbox.
- `infra/handler/http/root_test.go` — inbox upgrade marks the connection and
  skips NIP-11.

## Related implementation

| File | Responsibility |
|---|---|
| `internal/policies/inbox.go` | Kind allowlist, event shape and owner-scoped filter policy |
| `infra/net/router.go` | `/inbox` route registration |
| `infra/handler/http/root.go` | `InboxUpgrade` and shared upgrade path |
| `infra/handler/event/service.go` | `processEvent` dispatch and `processInboxEvent` |
| `infra/ingestion/ingestion.go` | `PushInbox`, inbox batch split and revalidation |
| `infra/handler/auth/auth.go` | Inbox NIP-42 availability and challenge gates |
| `infra/handler/ws/connection.go` | Initial AUTH challenge and DM-import dispatch exclusion |
| `infra/handler/ws/message_router.go` | Negentropy rejection |
| `internal/policies/hub.go` | Inbox filter validation entrypoint |
| `internal/policies/rules.go` | Gift-wrap and `21059` access rules on regular queries |
| `internal/dmimport/admission.go` | `21059` authorization and recipient visibility |
| `infra/stream/stream.go` | No persistence for forwarded ephemeral events |
