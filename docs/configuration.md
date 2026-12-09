# Configuration Reference

This document describes the `conf.yaml` structure supported by the relay.

- Loader: `config.LoadConfig()`
- Source: `conf.yaml` (searched in `.`, `../..`, `/etc/nrs`)
- Parser: Viper (`yaml`)

## Quick Notes

- `db.postgres_uri` is required.
- If `app_env` is empty, runtime fallback is `production`.
- Cron expressions use **6 fields** (`sec min hour day month weekday`) because scheduler uses `cron.WithSeconds()`.
- `stream.stream_up` / `stream.stream_down` are the active keys.
- If `nip86.enabled=true`, runtime requires a valid `admin_pubkey` and non-empty `relay_information.url`.

Operational CLI helpers:

- `nrserver conf print` prints default template.
- `nrserver conf effective` prints loaded effective runtime configuration.
- `nrserver conf validate` validates required fields and enabled cron schedules.
- `nrserver conf write --file <path>` writes template config file.

## Full YAML Skeleton

```yaml
port: 4869
app_env: production
admin_token: ""
admin_pubkey: ""

nip86:
  enabled: false
  auth_window_seconds: 60
  cache_ttl_seconds: 300

ws:
  rate_limit: 1
  burst: 5
  auth: false
  auth_mode: none

anon:
  i2p: ""
  enable_i2p: false

relay_information:
  url: http://localhost:9090
  name: Nostr Relay Server
  description: A Nostr Relay Server
  banner: ""
  pub_key: ""
  self: ""
  priv_key: ""
  contact: ""
  supported_nips: [] # runtime adds only capabilities implemented and enabled
  software: https://github.com/gabrielmoura/nostr-relay-server
  version: 0.1.0
  canonical_url: ws://localhost:9090
  terms_of_service: ""
  limitation:
    max_message_length: null
    max_subscriptions: null
    max_filters: null
    max_limit: null
    default_limit: null
    max_subid_length: null
    max_event_tags: null
    max_content_length: null
    min_pow_difficulty: null
    created_at_lower_limit: null
    created_at_upper_limit: null
    auth_required: null
    payment_required: null
    restricted_writes: null
  relay_countries: []
  language_tags: []
  tags: []
  posting_policy: ""
  privacy_policy: ""
  payments_url: ""
  retention: []
  nip50: []
  supported_nip_extensions: []
  supported_grasps: []
  fees:
    admission: []
    subscription: []
    publication: []
  # Empty uses the embedded /nostr.png icon derived from canonical_url.
  icon: ""

relay:
  query_limit: 100
  query_ids_limit: 500
  query_authors_limit: 500
  query_kinds_limit: 10
  query_tags_limit: 100
  keep_recent_events: true
  max_size_event_in_bytes: 100000
  filter_limit: 99999999
  reporting_limit: 5
  reporting_auto_ban_enabled: false
  enable_anonymous_req: true
  max_tag_value_length: 100
  protected_kinds: [30078, 4]
  minimum_pow_limit: 0
  fake_deletion: false
  vanish_event: false
  enable_empty_filter: false

marmot:
  enabled: false
  mip00:
    enabled: false
    accept_kind_30443: true
    accept_kind_10051: true
    accept_legacy_kind_443: false
    validation_mode: basic
    require_i_tag: true
    require_base64_encoding_tag: true
    require_relays_tag: true
    require_mls_extensions: true
    require_mls_proposals: true
    require_ws_relay_urls: true
    max_relays_per_event: 10
    max_content_size_bytes: 262144
    advertise_in_relay_document: false

db:
  max_conns: 10
  min_conns: 1
  max_conn_lifetime_minutes: 30
  max_conn_idle_minutes: 5
  health_check_period_seconds: 30
  postgres_uri: postgres://user:password@localhost:5432/dbname

redis:
  enabled: false
  addr: 127.0.0.1:6379
  password: ""
  db: 0
  pool_size: 10
  subscription_cleanup_interval_seconds: 60
  subscription_stale_after_seconds: 120
  cache:
    ban_ttl: 3600
    profile_ttl: 300
    query_ttl: 30
    query_meta_ttl: 30
    event_ttl: 600
    dedup_ttl: 3600

ingestion:
  batch_size: 1000
  batch_timeout_ms: 100
  workers: 4
  queue_size: 10000

cron:
  enabled: true
  db_optimization:
    enabled: false
    schedule: "0 30 3 * * *"
    analyze: true
    vacuum_analyze: false
    reindex_event: false
  reported_events_fetch:
    enabled: false
    schedule: "0 */30 * * * *"
    relays: []
    lookback_hours: 24
    limit_per_relay: 200
  delete_old_events:
    enabled: false
    schedule: "0 0 4 * * *"
    older_than_days: 365
    batch_size: 2000
  nip40:
    enabled: false
    schedule: "0 */15 * * * *"
    batch_size: 2000

stream:
  relays: []
  stream_up: true
  stream_down: false

enable_negentropy: false
negentropy_auth: false
negentropy_rate_limit:
  enabled: true
  requests_per_second: 100
  burst: 200
  max_clients: 10000
  idle_ttl_seconds: 600

api:
  enabled: false
  rate_limit:
    enabled: true
    requests_per_second: 30
    burst: 60
    max_clients: 10000
    idle_ttl_seconds: 600

security:
  enabled: true
  trusted_proxies: []
  whitelist:
    enabled: false
    pubkeys: []
    ips: []
    cidrs: []
  limits:
    max_limit: 500
    max_filters_per_req: 16
    max_message_length: 131072
    max_event_tags: 400
    max_content_length: 65535
    max_connections_per_ip: 0
  defense:
    enabled: false
    use_redis: true
    block_ttl_seconds: 300
    event:
      window_seconds: 60
      throttle_after: 0
      restrict_after: 0
      temporary_block_after: 0
    req:
      window_seconds: 60
      throttle_after: 0
      restrict_after: 0
      temporary_block_after: 0
    content_dedup:
      enabled: false
      mode: observe # observe, flag, or reject
      window_seconds: 3600
      threshold_pubkeys: 3
      min_content_length: 32
      kinds: [1]
      bypass_pubkeys: []
    content_similarity:
      enabled: false
      mode: observe # observe, flag, or reject
      window_seconds: 3600
      threshold_pubkeys: 3
      hamming_threshold: 3
      min_content_length: 32
      kinds: [1]
      bypass_pubkeys: []

store:
  enabled: false
  api_path: http://localhost:9090/upload
  media_path: http://localhost:9090/blob
  accepted_mimetypes: []
  allow_adult_content: false
  allow_violent_content: false
  names: []

nip29:
  enabled: false
  relay_scope: ""
  cache_ttl_seconds: 60
  membership_cache_ttl_seconds: 30
  ban_cache_ttl_seconds: 30
  timeline_cache_ttl_seconds: 300
  group_creator_role: admin
  default_roles:
    - name: admin
      description: Full group administration
    - name: moderator
      description: Moderation without ownership
  create:
    enabled: true
    max_groups_per_pubkey: 10
  moderation:
    allow_private_groups: true
    require_recent_moderation: true
    recent_window_seconds: 60
  admission:
    default_closed: false
    default_private: false
    default_restricted: false
    default_hidden: false
    require_membership_for_write: true
  invite:
    enabled: false
    default_max_uses: 1
    default_ttl_seconds: 86400
    allow_multi_use: false
  pow:
    enabled: false
    default_min_difficulty: 0
    moderation_min_difficulty: 0
  timeline:
    enabled: true
    required_on_moderation: false
    min_references: 0
    recent_window: 50
  advanced:
    emit_member_list_events: true
    emit_role_events: true
    cache_membership_lookup: true
    cache_group_metadata: true
```

## Key-by-Key Reference

## Admin Surfaces and Feature Flags

The relay now has two separate administration surfaces with different trust models:

- `admin_token` protects the **internal** `/admin/*` HTTP API and the embedded dashboard at `/panel`.
- `nip86.enabled` + `admin_pubkey` enable the **external** NIP-86 JSON-RPC surface on `/`.

Recommended operator posture:

- keep `admin_token` enabled whenever the internal server is reachable by anything beyond localhost
- keep `nip86.enabled=false` unless you explicitly need remote relay management from Nostr-native tooling
- do not store production private keys, `db.postgres_uri`, or live admin values in versioned example files

### Suggested User Profiles

#### Local development / single operator

- enable PostgreSQL
- keep Redis optional
- keep `nip86.enabled=false`
- set `admin_token` if you access `/panel` outside localhost

#### Public relay with internal dashboard

- set `admin_token`
- keep the internal server behind VPN, reverse proxy auth, or a private network
- enable only the feature blocks you actually use (`store`, `stream`, `nip29`, cron jobs)

#### Remote automation with NIP-86

- enable `nip86.enabled=true`
- set `admin_pubkey`
- verify `relay_information.url` matches the externally reachable HTTP URL exactly
- treat NIP-86 as a privileged operator surface with the same care as SSH or DB admin credentials

## Blossom Media Processing Flags

The Blossom media pipeline is runtime-adjustable. The configuration keys below control cost-heavy BUD-05 worker steps without changing public endpoint contracts.

Defaults:

- `store.media_processing.enabled = true`
- `store.media_processing.extract_metadata = true`
- `store.media_processing.generate_blurhash = true`
- `store.media_processing.image.generate_thumbnail = true`
- `store.media_processing.image.generate_webp = true`
- `store.media_processing.video.generate_thumbnail = false`
- `store.media_processing.video.generate_poster_webp = true`
- `store.media_processing.streaming.enable_hls = false`
- `store.media_processing.streaming.enable_dash = false`

Operational intent:

- keep metadata extraction enabled unless CPU pressure is extreme; it powers BUD-08 enrichment and operator visibility
- keep Blurhash enabled by default because it is lightweight and improves preview UX
- keep image thumbnails enabled by default for browsing and moderation
- keep video thumbnails disabled by default to avoid extra transcode cost on constrained hosts
- keep HLS/DASH disabled by default until the environment explicitly provisions the storage and bandwidth budget

### Security

| Key | Type | Default | Description |
|---|---|---:|---|
| `security.enabled` | bool | `true` | Enables the incremental hardening layer. |
| `security.trusted_proxies` | list | `[]` | Exact IPs or CIDRs for reverse proxies allowed to supply `X-Forwarded-For`. Empty keeps the direct TCP peer; entries must be unpadded IP/CIDR values, never hostnames. |
| `security.whitelist.enabled` | bool | `false` | Enables whitelist evaluation. |
| `security.whitelist.pubkeys` | list | `[]` | Author whitelist entries. Accepts hex pubkeys or `npub` values. |
| `security.whitelist.ips` | list | `[]` | Exact IP addresses that bypass request, event, and connection restrictions. |
| `security.whitelist.cidrs` | list | `[]` | CIDR ranges that bypass request, event, and connection restrictions. |
| `security.limits.max_limit` | int | `500` | Clamp for `REQ` filter `limit`. |
| `security.limits.max_filters_per_req` | int | `16` | Maximum number of filters accepted in a single `REQ` / `COUNT`. |
| `security.limits.max_message_length` | int | `131072` | Maximum websocket JSON payload size in bytes. |
| `security.limits.max_event_tags` | int | `400` | Maximum number of tags per event. |
| `security.limits.max_content_length` | int | `65535` | Maximum Unicode rune count for event content. |
| `security.limits.max_connections_per_ip` | int | `0` | Simultaneous websocket connection cap per IP. `0` disables the cap. |
| `security.defense.enabled` | bool | `false` | Enables Redis-backed progressive abuse defense. |
| `security.defense.use_redis` | bool | `true` | Uses Redis counters and TTLs when defense is enabled. |
| `security.defense.block_ttl_seconds` | int | `300` | Temporary block TTL after the highest defense threshold is reached. |
| `security.defense.event.*` | object | see skeleton | Thresholds for EVENT escalation. |
| `security.defense.req.*` | object | see skeleton | Thresholds for REQ/COUNT escalation. |

### Root

| Key | Type | Default | Description |
|---|---|---:|---|
| `port` | int | `9090` | External server port. Internal server uses `port+1`. |
| `app_env` | string | `production` (runtime fallback) | Environment mode. |
| `admin_token` | string | `""` | If set, `/admin` requires `X-Admin-Token`. |
| `admin_pubkey` | string | `""` | Relay administrator pubkey for NIP-86. Accepts hex or `npub`; runtime should normalize to lowercase hex. |

### NIP-86

| Key | Type | Default | Description |
|---|---|---:|---|
| `nip86.enabled` | bool | `false` | Enables the external NIP-86 JSON-RPC relay-management API on `/`. |
| `nip86.auth_window_seconds` | int | `60` | Freshness window used when validating NIP-98 authorization events. |
| `nip86.cache_ttl_seconds` | int | `300` | TTL used for targeted hot-path cache entries such as blocked IP and banned event lookups. |

Operational notes:

- enabling NIP-86 appends NIP `86` to the advertised supported NIPs
- config validation should be considered failed if `nip86.enabled=true` but `admin_pubkey` is missing
- `blockip` disconnect is immediate only for websocket sessions visible to the local process
| `enable_negentropy` | bool | `false` | Enables Negentropy flow (`NEG-OPEN`, `NEG-MSG`, `NEG-CLOSE`) and related sync handlers. |
| `negentropy_auth` | bool | `false` | Requires NIP-42 authentication for Negentropy sessions and restricts them to the relay identity in `relay_information.pub_key`. |

### Marmot

| Key | Type | Default | Description |
|---|---|---:|---|
| `marmot.enabled` | bool | `false` | Master switch for all future Marmot-related relay behavior. Disabled mode must be fully inert. |
| `marmot.mip00.enabled` | bool | `false` | Enables explicit relay-side handling for Marmot `MIP-00` event kinds. |
| `marmot.mip00.accept_kind_30443` | bool | `true` | Allows Marmot KeyPackage events when `marmot.mip00.enabled=true`. |
| `marmot.mip00.accept_kind_10051` | bool | `true` | Allows Marmot relay-list events when `marmot.mip00.enabled=true`. |
| `marmot.mip00.accept_legacy_kind_443` | bool | `false` | Optional compatibility toggle for pre-cutover legacy KeyPackage events. |
| `marmot.mip00.validation_mode` | string | `basic` | `off`, `basic`, or reserved future `strict`. `basic` validates only Nostr-level shape and tags. |
| `marmot.mip00.require_i_tag` | bool | `true` | Requires the KeyPackageRef `i` tag on `kind:30443`. |
| `marmot.mip00.require_base64_encoding_tag` | bool | `true` | Requires `encoding=base64` on `kind:30443`. |
| `marmot.mip00.require_relays_tag` | bool | `true` | Requires relay discovery tags on Marmot events that depend on them. |
| `marmot.mip00.require_mls_extensions` | bool | `true` | Requires `mls_extensions` and mandatory Marmot extension IDs in `basic` mode. |
| `marmot.mip00.require_mls_proposals` | bool | `true` | Requires `mls_proposals` and mandatory self-remove signaling in `basic` mode. |
| `marmot.mip00.require_ws_relay_urls` | bool | `true` | Requires relay URLs to be `ws://` or `wss://`. |
| `marmot.mip00.max_relays_per_event` | int | `10` | Caps relay URL fan-out accepted in a single Marmot event. |
| `marmot.mip00.max_content_size_bytes` | int | `262144` | Upper bound for accepted KeyPackage payload size before deeper parsing is even considered. |
| `marmot.mip00.advertise_in_relay_document` | bool | `false` | Controls project-defined operator-facing compatibility disclosure; this must not append a fake NIP number to `supported_nips`. |

Operational notes:

- `marmot.mip00.enabled=false` means the relay falls back to generic event behavior with no Marmot-specific validation or metrics
- `validation_mode=strict` is reserved for a later MLS-aware phase and should be rejected until the strict validator exists
- this module documents relay-side `MIP-00` compatibility only; it does not imply support for the full Marmot stack (`MIP-01` to `MIP-04`)

### NIP-86 Operational Note

- `admin_token` protects the internal admin panel.
- `admin_pubkey` protects the external NIP-86 JSON-RPC endpoint on `/`.
- `nip86.enabled` must be `true` before the external JSON-RPC management surface is activated.
- These mechanisms are intentionally separate because panel automation and Nostr-native relay management have different trust models.

### Negentropy and Sync Operational Notes

When `enable_negentropy=true`:

- The WebSocket router accepts Negentropy messages and opens reconciliation sessions.
- The relay can interoperate with peers using legacy `NEG-HAVE` / `NEG-NEED` as well as Strfry-style data transfer (`EVENT` + `REQ`).
- The sync CLI (`nrserver sync`) performs reconciliation and event transfer with batched REQ ids to reduce rejection risk on strict relays.

When `negentropy_auth=true`:

- `NEG-OPEN`, `NEG-MSG`, `NEG-HAVE`, `NEG-NEED` and `NEG-CLOSE` require a successful NIP-42 `AUTH` on the same websocket connection.
- the authorized pubkey is `relay_information.pub_key`, not `admin_pubkey`
- the relay process must know `relay_information.priv_key` if the local sync CLI is expected to authenticate against remote relays that also require Negentropy auth
- the relay returns `auth-required:` when the websocket is unauthenticated and `restricted:` when the authenticated pubkey is not the relay identity

### Per-IP rate limits

Negentropy reception and the public read API use independent token buckets per
client IP. Both limits are enabled by default with intentionally generous
bursts. `enabled: false` disables only the corresponding limiter.

| Key | Type | Default | Description |
|---|---|---:|---|
| `negentropy_rate_limit.enabled` | bool | `true` | Limits incoming `NEG-*` messages by websocket client IP. |
| `negentropy_rate_limit.requests_per_second` | number | `100` | Sustained Negentropy messages per IP per second. |
| `negentropy_rate_limit.burst` | int | `200` | Immediate Negentropy message burst per IP. |
| `api.rate_limit.enabled` | bool | `true` | Limits requests to `/api/v1/*` by client IP when the API is enabled. |
| `api.rate_limit.requests_per_second` | number | `30` | Sustained API requests per IP per second. |
| `api.rate_limit.burst` | int | `60` | Immediate API request burst per IP. |
| `*.rate_limit.max_clients` | int | `10000` | Maximum active IP buckets held by one relay process. |
| `*.rate_limit.idle_ttl_seconds` | int | `600` | Idle time before an IP bucket is reclaimed. |

An API request exceeding its limit returns HTTP `429` with
`{"error":"rate limit exceeded"}`. A limited websocket Negentropy message
receives `NEG-ERR` with the `rate-limited:` prefix when it has a subscription
ID, otherwise it receives `NOTICE`. The IP is the direct TCP peer; do not
trust forwarded-client headers without an explicit trusted-proxy boundary.
Set `security.trusted_proxies` only to immediate reverse-proxy IPs or CIDRs,
and configure those proxies to overwrite (not append) incoming
`X-Forwarded-For` headers. For reverse-proxy deployments, enforce the
client-IP limit at the proxy until such a boundary is configured. Limits are
process-local; deployments with
multiple relay replicas need an upstream or shared rate limiter when a
cluster-wide limit is required.

Recommended production posture:

- Keep `relay.query_ids_limit` consistent with your expected sync profile.
- Monitor Negentropy-specific metrics on `/metrics`:
  - `nostr_negentropy_v2_requests_total{operation,result}`
  - `nostr_negentropy_v2_cache_total{backend,result}`
  - `nostr_negentropy_v2_sessions_active`
  - `nostr_negentropy_v2_protocol_errors_total`
  - `nostr_negentropy_v2_events_imported_total`
- If Redis is enabled, Negentropy V2 cache paths can leverage Redis TTL-backed storage; otherwise memory cache is used.

### `ws`

| Key | Type | Default | Description |
|---|---|---:|---|
| `ws.rate_limit` | number | `1` | WS request rate limiter (token/sec). |
| `ws.burst` | int | `5` | Rate limiter burst. |
| `ws.auth` | bool | `false` | Legacy compatibility flag. If `true` and `ws.auth_mode` is empty, mode behaves as `strict`. |
| `ws.auth_mode` | string | `none` | Authentication mode: `strict`, `flexible`, `optional`, `none`. |

Authentication modes:

- `strict`: authentication required for everything (`REQ`/`EVENT`).
- `flexible`: authentication required for `EVENT`; `REQ` remains open.
- `optional`: authentication is accepted as identity, but not required.
- `none`: authentication disabled (default).

### `anon`

| Key | Type | Default | Description |
|---|---|---:|---|
| `anon.i2p` | string | `""` | I2P endpoint metadata. |
| `anon.enable_i2p` | bool | `false` | Enables I2P mode. |

### `relay_information`

| Key | Type | Default | Description |
|---|---|---:|---|
| `relay_information.url` | string | `http://localhost:<port>` | Public relay info URL. |
| `relay_information.name` | string | `Nostr Relay Server` | Display name. |
| `relay_information.description` | string | `A Nostr Relay Server` | Description for NIP-11. |
| `relay_information.banner` | string | `""` | Optional banner URL for NIP-11. |
| `relay_information.pub_key` | string | `""` | Administrative contact pubkey. Accepts 32-byte hex or `npub`; runtime stores normalized hex. If empty and `priv_key` is present, runtime derives it automatically. |
| `relay_information.self` | string | `""` | Relay identity pubkey for NIP-11 `self`. If `priv_key` is set, it is derived automatically and an explicit value must match that key. |
| `relay_information.priv_key` | string | `""` | Relay private key (keep secret). Accepts 32-byte hex or `nsec`; runtime stores normalized hex. |
| `relay_information.contact` | string | `""` | Contact metadata. |
| `relay_information.supported_nips` | int[] | `[]` | Additional operator-declared NIPs. Runtime always reconciles known relay capabilities; see [NIP support matrix](nip-support.md). |
| `relay_information.software` | string | repo URL | Software URL. |
| `relay_information.version` | string | `0.1.0` | Version string. |
| `relay_information.canonical_url` | string | `ws://localhost:<port>` | Canonical websocket URL. This must match the real websocket endpoint path and scheme used by clients. Trailing `/` is tolerated, but `/relay` and `/` are different paths for NIP-42 validation. |
| `relay_information.terms_of_service` | string | `""` | Optional terms of service URL exposed in NIP-11. |
| `relay_information.relay_countries` | string[] | `[]` | Optional country/region tags exposed in NIP-11. |
| `relay_information.language_tags` | string[] | `[]` | Optional language tags exposed in NIP-11. |
| `relay_information.tags` | string[] | `[]` | Optional topical tags exposed in NIP-11. |
| `relay_information.posting_policy` | string | `""` | Optional posting policy URL/text reference exposed in NIP-11. |
| `relay_information.privacy_policy` | string | `""` | Optional privacy policy URL exposed for clients such as Amethyst. |
| `relay_information.payments_url` | string | `""` | Optional payments page for pay-to-relay setups. |
| `relay_information.retention` | list | `[]` | Optional retention entries with `kinds`, `time` (seconds), and `count`; advertise only rules the relay enforces. |
| `relay_information.nip50` | string[] | `[]` | Optional NIP-50 search metadata. It must describe the implemented search behavior. |
| `relay_information.supported_nip_extensions` | string[] | `[]` | Optional non-numeric NIP extensions recognized by compatible clients. |
| `relay_information.supported_grasps` | string[] | `[]` | Optional GRASP extension identifiers recognized by compatible clients. |
| `relay_information.icon` | string | `""` | Optional explicit relay icon URL. When empty, NIP-11 derives `/nostr.png` from the `relay_information.canonical_url` origin (converting `ws`/`wss` to `http`/`https`), then falls back to `relay_information.url`. |

`relay_information.limitation`:

All fields are optional. At runtime, the relay fills `max_message_length`, `max_filters`, `max_limit`, `max_event_tags`, `max_content_length`, `min_pow_difficulty`, and `auth_required` from the effective security/relay configuration when they were not explicitly set here. Do not treat this block as the enforcement source of truth.

| Key | Type | Default | Description |
|---|---|---:|---|
| `max_message_length` | int | unset | Advertised maximum inbound websocket frame/message size. |
| `max_subscriptions` | int | unset | Maximum active subscriptions per websocket connection; enforced by the relay when configured. |
| `max_filters` | int | unset | Optional advertised per-request filter count limit. |
| `max_limit` | int | unset | Optional advertised filter `limit` clamp. |
| `default_limit` | int | unset | Optional advertised default limit when filter omits `limit`. |
| `max_subid_length` | int | unset | Optional advertised maximum subscription id length. |
| `max_event_tags` | int | unset | Optional advertised maximum tag count per event. |
| `max_content_length` | int | unset | Optional advertised maximum content length. |
| `min_pow_difficulty` | int | unset | Optional advertised PoW requirement. |
| `created_at_lower_limit` | int | unset | Optional advertised lower `created_at` bound. |
| `created_at_upper_limit` | int | unset | Optional advertised upper `created_at` bound. |
| `auth_required` | bool | unset | Optional advertised auth requirement. |
| `payment_required` | bool | unset | Optional advertised payment requirement. |
| `restricted_writes` | bool | unset | Optional advertised restricted writes flag. |

`relay_information.fees`:

Supports the standard NIP-11 fee groups:

- `admission`
- `subscription`
- `publication`

### `relay`

| Key | Type | Default | Description |
|---|---|---:|---|
| `relay.query_limit` | int | `100` | Max events returned per query. |
| `relay.query_ids_limit` | int | `500` | Max IDs in filter. |
| `relay.query_authors_limit` | int | `500` | Max authors in filter. |
| `relay.query_kinds_limit` | int | `10` | Max kinds in filter. |
| `relay.query_tags_limit` | int | `100` | Max tag filters. |
| `relay.max_tag_value_length` | int | `100` | Max tag value length accepted. |
| `relay.keep_recent_events` | bool | `true` | Keep recency strategy enabled. |
| `relay.max_size_event_in_bytes` | int | `100000` | Max event payload size. |
| `relay.filter_limit` | int | `99999999` | Internal filter guard limit. |
| `relay.reporting_limit` | int64 | `5` | Reports threshold for moderation actions. |
| `relay.reporting_auto_ban_enabled` | bool | `false` | Apply a ban when reports reach `relay.reporting_limit`; reports are still recorded when disabled. |
| `relay.enable_anonymous_req` | bool | `true` | Allow unauthenticated REQ. |
| `relay.protected_kinds` | int[] | `[30078,4]` | Kinds requiring stricter checks. |
| `relay.minimum_pow_limit` | int | `0` | Minimum POW required. |
| `relay.fake_deletion` | bool | `false` | Soft-delete instead of hard delete. |
| `relay.vanish_event` | bool | `false` | Enable vanish-event behavior. |
| `relay.enable_empty_filter` | bool | zero value (`false`) | Allow empty filters in REQ. |
| `relay.reject_future_events` | bool | `true` | Reject events whose `created_at` is beyond `relay.future_event_limit_seconds`. Defined but not enforced yet. |
| `relay.future_event_limit_seconds` | int | `86400` | Future `created_at` tolerance in seconds. Must be positive when the policy is enabled. |
| `relay.reject_past_events` | bool | `false` | Reject events older than `relay.past_event_limit_seconds`. Defined but not enforced yet. |
| `relay.past_event_limit_seconds` | int | `2592000` | Past `created_at` tolerance in seconds (30 days). Must be positive when the policy is enabled. |

### `db`

| Key | Type | Default | Description |
|---|---|---:|---|
| `db.max_conns` | int32 | `10` | pgx pool max connections. |
| `db.min_conns` | int32 | `1` | pgx pool min connections. |
| `db.max_conn_lifetime_minutes` | int32 | `30` | Connection max lifetime. |
| `db.max_conn_idle_minutes` | int32 | `5` | Idle connection eviction. |
| `db.health_check_period_seconds` | int32 | `30` | pgx health check period. |
| `db.postgres_uri` | string | **required** | PostgreSQL DSN. |

When the optional pool settings are omitted, these defaults are applied before the PostgreSQL pool is created.

### `redis`

| Key | Type | Default | Description |
|---|---|---:|---|
| `redis.enabled` | bool | `false` | Enable Redis integration. |
| `redis.addr` | string | `127.0.0.1:6379` | Redis address. |
| `redis.password` | string | `""` | Redis password. |
| `redis.db` | int | `0` | Redis DB index. |
| `redis.pool_size` | int | `10` | Redis pool size. |
| `redis.subscription_cleanup_interval_seconds` | int | `60` | Cleanup interval. |
| `redis.subscription_stale_after_seconds` | int | `120` | Stale subscription threshold. |

`redis.cache`:

| Key | Type | Default |
|---|---|---:|
| `redis.cache.ban_ttl` | int | `3600` |
| `redis.cache.profile_ttl` | int | `300` |
| `redis.cache.query_ttl` | int | `30` |
| `redis.cache.query_meta_ttl` | int | `30` |
| `redis.cache.event_ttl` | int | `600` |
| `redis.cache.dedup_ttl` | int | `3600` |

`redis.queue` (planned):

| Key | Type | Default | Description |
|---|---|---:|---|
| `redis.queue.enabled` | bool | `false` | Enables Redis-backed operational queue mode. |
| `redis.queue.consumer_group` | string | `nrserver` | Redis Streams consumer group name. |
| `redis.queue.worker_count` | int | `2` | Number of embedded workers started by `server` when enabled. |
| `redis.queue.block_ms` | int | `5000` | `XREADGROUP` blocking time. |
| `redis.queue.batch_size` | int | `32` | Max stream entries read per worker iteration. |
| `redis.queue.max_len_approx` | int | `100000` | Approximate stream trim bound per queue/priority. |
| `redis.queue.body_ttl_seconds` | int | `259200` | Payload retention after dispatch. |
| `redis.queue.result_ttl_seconds` | int | `259200` | Structured result retention for detail endpoints. |
| `redis.queue.metrics_ttl_seconds` | int | `172800` | TTL for minute-bucket metrics hashes. |
| `redis.queue.reclaim_idle_seconds` | int | `120` | Idle threshold before pending messages are reclaimed. |
| `redis.queue.reclaim_batch_size` | int | `100` | Max pending entries reclaimed per sweep. |
| `redis.queue.promote_batch_size` | int | `100` | Max delayed jobs promoted per tick. |
| `redis.queue.promote_interval_ms` | int | `1000` | Delay promoter wake interval. |
| `redis.queue.recent_jobs_list_limit` | int | `1000` | Max recent jobs retained in the queue ordering index. |

### `jobs` (planned)

| Key | Type | Default | Description |
|---|---|---:|---|
| `jobs.enabled` | bool | `false` | Enables queue-backed operational jobs. |
| `jobs.default_queue` | string | `default` | Fallback queue name. |
| `jobs.default_timeout_seconds` | int | `300` | Default handler timeout. |
| `jobs.default_max_attempts` | int | `5` | Default retry ceiling. |
| `jobs.retry_base_delay_ms` | int | `1000` | Base retry backoff. |
| `jobs.retry_max_delay_ms` | int | `300000` | Max retry backoff. |
| `jobs.retry_jitter_ms` | int | `250` | Jitter added to retries. |
| `jobs.active_worker_window_seconds` | int | `120` | HyperLogLog activity window. |
| `jobs.download.queue` | string | `admin` | Queue used by admin download jobs. |
| `jobs.sync.queue` | string | `admin` | Queue used by admin sync jobs. |
| `jobs.cron.queue` | string | `cron` | Queue used by cron-dispatched jobs. |

### `ingestion`

| Key | Type | Default | Description |
|---|---|---:|---|
| `ingestion.batch_size` | int | `1000` | Batch insert size. |
| `ingestion.batch_timeout_ms` | int | `100` | Max wait to flush batch. |
| `ingestion.workers` | int | `4` | Ingestion worker count. |
| `ingestion.queue_size` | int | `10000` | Ingestion queue size. |

### `cron`

Global switch:

| Key | Type | Default | Description |
|---|---|---:|---|
| `cron.enabled` | bool | `true` | Enables cron scheduler command jobs. |

`cron.db_optimization`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Run DB optimization routine. |
| `schedule` | string | `0 30 3 * * *` | Cron expression (with seconds). |
| `analyze` | bool | `true` | Run `ANALYZE`. |
| `vacuum_analyze` | bool | `false` | Run `VACUUM (ANALYZE)`. |
| `reindex_event` | bool | `false` | Run `REINDEX TABLE CONCURRENTLY event`. |

`cron.reported_events_fetch`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Enable automatic fetch of report events (kind 1984). |
| `schedule` | string | `0 */30 * * * *` | Cron expression. |
| `relays` | string[] | `[]` | Explicit relay list (required when enabled). |
| `lookback_hours` | int | `24` | Lookback window for report search. |
| `limit_per_relay` | int | `200` | Max fetched events per relay run. |

`cron.delete_old_events`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Enable retention cleanup. |
| `schedule` | string | `0 0 4 * * *` | Cron expression. |
| `older_than_days` | int | `365` | Delete events older than N days. |
| `batch_size` | int | `2000` | Batch deletion chunk size. |

`cron.nip40`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Enable NIP-40 expiration cleanup (`expiration` tag). |
| `schedule` | string | `0 */15 * * * *` | Cron expression for expiration cleanup. |
| `batch_size` | int | `2000` | Batch deletion chunk size per run. |

`cron.daily_stats`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Generate daily UTC event-statistics snapshots. Requires `redis.enabled=true`. |
| `schedule` | string | `0 10 0 * * *` | Six-field cron expression; the default runs at 00:10 UTC. |
| `redis_namespace` | string | `daily_stats` | Redis key namespace. It cannot contain `{` or `}` so all keys retain the same Redis Cluster hash slot. |
| `ttl_days` | int | `400` | Snapshot retention period in days. |
| `lock_ttl_seconds` | int | `1860` | Distributed-lock TTL. The default covers the default 30-minute cron timeout plus one minute of margin. |

Each run recomputes the three latest closed UTC days. Snapshots count only events where `deleted_by IS NULL`; hashtag rankings normalize `t` tag values with trim + lowercase and count a tag at most once per event.

### `stream`

| Key | Type | Default | Description |
|---|---|---:|---|
| `stream.relays` | string[] | `[]` | Relay pool targets for forwarding. |
| `stream.stream_up` | bool | `true` | Enable upstream forward of selected kinds. |
| `stream.stream_down` | bool | `false` | Enable downstream REQ backfill via pool. |

### `store`

| Key | Type | Default | Description |
|---|---|---:|---|
| `store.enabled` | bool | `false` | Enable Blossom storage mode. |
| `store.api_path` | string | `http://localhost:<port>/upload` | Upload endpoint URL. |
| `store.media_path` | string | `http://localhost:<port>/blob` | Download base URL. |
| `store.accepted_mimetypes` | string[] | prefilled | Allowed MIME list for uploads. |
| `store.allow_blob` | bool | `false` | Store uploads of undetectable types as `application/octet-stream` (`bin` extension). When `false`, those uploads return `415` with `X-Reason`. |
| `store.allow_adult_content` | bool | zero value (`false`) | Content policy toggle. |
| `store.allow_violent_content` | bool | zero value (`false`) | Content policy toggle. |
| `store.names` | string[] | zero value (`[]`) | Custom names/tags. |
| `store.backend` | string | `local` | Blob backend: `local` keeps `files/<sha256>`; `s3` uses the configured S3-compatible bucket. |
| `store.s3.endpoint` | string | `""` | Required with `store.backend=s3`; HTTP(S) S3 endpoint, for example `http://rustfs:9000` in Compose. |
| `store.s3.region` | string | `""` | Optional S3 signing region. |
| `store.s3.bucket` | string | `""` | Required existing bucket. The relay never creates it. |
| `store.s3.access_key` / `store.s3.secret_key` | string | `""` | Required credentials. Prefer `NRS_STORE_S3_ACCESS_KEY` and `NRS_STORE_S3_SECRET_KEY`; generated config output redacts both. |
| `store.s3.use_path_style` | bool | `false` | Use path-style bucket addressing; normally required by local S3 deployments. |
| `store.s3.key_prefix` | string | `""` | Optional remote key prefix; object names remain `<prefix>/<sha256>`. |
| `store.s3.fallback_local` | bool | `false` | Read a legacy local blob only after S3 positively returns not found. Writes and deletes remain S3-only. |
| `store.s3.redirect_downloads` | bool | `false` | Reserved configuration for a future redirect rollout; downloads currently stream through the relay. |
| `store.s3.presign_ttl` | duration | `5m` | Reserved pre-signed URL lifetime; must be greater than zero when S3 is enabled. |

For the RustFS Compose overlay, migration sequence, rollback boundary and HTTP
Range verification, see [Blossom S3 storage](blossom-s3-storage.md).

`store.backend: s3` uses the standard S3 SigV4 API and is compatible with AWS
S3, MinIO, RustFS and other S3-compatible providers. The bucket must already
exist; the relay never creates it or manages bucket-level versioning,
server-side encryption, object lock or lifecycle policies. Static
access/secret keys are required (IAM roles and instance profiles are not used
in this implementation). Use `use_path_style: true` for MinIO, RustFS and most
self-hosted endpoints.

Blossom uploads resolve the file type from magic bytes first. If magic bytes are
inconclusive, the filename extension (`X-Filename`, `X-File-Name` or
`Content-Disposition`) is used, then `Content-Type`; empty, invalid and
`application/octet-stream` content types are ignored. Types supplied by the
client still pass through `store.accepted_mimetypes`. With
`store.allow_blob: false` (default), an unresolved type is rejected with `415`
and an `X-Reason` header. With `store.allow_blob: true`, it is stored as
`application/octet-stream` with a `bin` extension and downloaded with the same
content type.

### `nip29`

`nip29` is fully optional. When `nip29.enabled=false`, the relay must behave exactly as today.

| Key | Type | Default | Description |
|---|---|---:|---|
| `nip29.enabled` | bool | `false` | Enables the optional NIP-29 groups module. |
| `nip29.relay_scope` | string | `""` | Explicit logical relay scope for group state; defaults to canonical relay identity when empty. |
| `nip29.cache_ttl_seconds` | int | `60` | Default metadata/state cache TTL. |
| `nip29.membership_cache_ttl_seconds` | int | `30` | Membership lookup cache TTL. |
| `nip29.ban_cache_ttl_seconds` | int | `30` | Group ban lookup cache TTL. |
| `nip29.timeline_cache_ttl_seconds` | int | `300` | TTL for recent timeline references in Redis. |
| `nip29.group_creator_role` | string | `admin` | Role granted to group creator. |

`nip29.create`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `true` | Allows relay-side group creation. |
| `max_groups_per_pubkey` | int | `10` | Hard limit for groups created per pubkey. |

`nip29.moderation`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `allow_private_groups` | bool | `true` | Allows `private` groups to be created/edited. |
| `require_recent_moderation` | bool | `true` | Reject stale moderation actions. |
| `recent_window_seconds` | int | `60` | Recency window for moderation actions. |

`nip29.admission`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `default_closed` | bool | `false` | Default join policy for new groups. |
| `default_private` | bool | `false` | Default read policy for new groups. |
| `default_restricted` | bool | `false` | Default write policy for new groups. |
| `default_hidden` | bool | `false` | Default metadata visibility policy. |
| `require_membership_for_write` | bool | `true` | Default write restriction policy. |

`nip29.invite`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Enables invite-code flow for `kind:9009` / `9021 code`. |
| `default_max_uses` | int | `1` | Default invite use count. |
| `default_ttl_seconds` | int | `86400` | Default invite expiration. |
| `allow_multi_use` | bool | `false` | Allows multi-use invites when explicitly requested. |

`nip29.pow`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `false` | Enables NIP-13 PoW checks for groups. |
| `default_min_difficulty` | int | `0` | Default minimum PoW difficulty for group writes. |
| `moderation_min_difficulty` | int | `0` | Optional stricter PoW for moderation actions. |

`nip29.timeline`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `enabled` | bool | `true` | Enables timeline reference enforcement. Set `false` to allow group events without validating `previous` references. |
| `required_on_moderation` | bool | `false` | Requires `previous` on moderation actions. |
| `min_references` | int | `0` | Minimum accepted `previous` references. |
| `recent_window` | int | `50` | Number of recent group events tracked for validation. |

`nip29.advanced`:

| Key | Type | Default | Description |
|---|---|---:|---|
| `emit_member_list_events` | bool | `true` | Emit `39002` events after membership changes. |
| `emit_role_events` | bool | `true` | Emit `39003` events after role changes. |
| `cache_membership_lookup` | bool | `true` | Use Redis for membership lookup when available. |
| `cache_group_metadata` | bool | `true` | Use Redis for group metadata caching when available. |

## Production Example (Strict Retention + Report Fetch)

```yaml
cron:
  enabled: true
  db_optimization:
    enabled: true
    schedule: "0 15 3 * * *"
    analyze: true
    vacuum_analyze: false
    reindex_event: false
  reported_events_fetch:
    enabled: true
    schedule: "0 */20 * * * *"
    relays:
      - "wss://relay.damus.io"
      - "wss://nos.lol"
      - "wss://relay.primal.net"
    lookback_hours: 24
    limit_per_relay: 300
  delete_old_events:
    enabled: true
    schedule: "0 0 4 * * *"
    older_than_days: 365
    batch_size: 2000
  nip40:
    enabled: true
    schedule: "0 */15 * * * *"
    batch_size: 2000
```

## Validation Checklist

- `db.postgres_uri` is set and reachable.
- If `cron.reported_events_fetch.enabled=true`, `relays` is non-empty.
- If `cron.nip40.enabled=true`, review the schedule to avoid oversized cleanup windows.
- `stream.relays` contains only valid `ws://`/`wss://` URLs.
- `admin_token` is set in production internal networks.
- Retention (`older_than_days`) matches compliance requirements.
