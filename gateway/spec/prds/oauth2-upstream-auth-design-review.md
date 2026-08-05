# OAuth2 Upstream Auth — Design Review Notes

Companion to the full PRD: `oauth2-upstream-auth.md`. Bullet-form talking
points only — see the PRD for prose/rationale.

## Problem

- `upstream.auth` only supports a static pre-shared API key.
- No way to reach an OAuth2-secured backend without a customer-run
  token-minting sidecar or a pasted long-lived token.
- Competitive gap (Kong Upstream OAuth plugin has this), not a named
  customer ask — worth validating before further investment.

## Who it's for

- API publisher / operator configuring `LlmProvider` / `LlmProxy`.
- Not the end caller — upstream auth is invisible to them.

## Architecture

```
Register LlmProvider or LlmProxy (auth.type: oauth2)
  → gateway-controller validates params, attaches oauth2-generator policy
  → xDS (existing PolicyChainConfig channel, nothing new)
  → gateway-runtime: local cache? → Redis cache (only if cacheStrategy: redis)? → fetch from IdP
  → inject `<headerName>: <valuePrefix> <token>` (default `Authorization: Bearer <token>`), forward upstream
  → upstream responds → status in tokenPurgeStatusCodes (default [401])?
      → yes: purge cached token (every active tier), response still passes through
      → no: pass response through unchanged
```

- No new endpoint, no new xDS channel, no new tables.
- Credentials stored in the existing config JSON blob, same as `api-key`
  today. Opt-in encryption via existing `{{ secret "handle" }}` mechanism.

## Grants & client auth

| | |
|---|---|
| `grantType` | `client_credentials` (default) or `password` |
| `client_credentials` | RFC 6749 §4.4, delegates to `golang.org/x/oauth2/clientcredentials` |
| `password` | RFC 6749 §4.3, legacy-IdP bridging only, discouraged for new use |
| `clientAuthMethod` | `client_secret_basic` (default, HTTP Basic) or `client_secret_post` (form fields) |
| Not in scope | `private_key_jwt`, mTLS (`tls_client_auth`) — needs key/cert management, bigger feature |

## Caching — two tiers

1. In-process (local) — near-zero latency, per-replica.
2. Redis (shared) — cross-replica reuse, survives replica restart.

- Redis is opt-in (`cacheStrategy: memory` default, or `redis`), not a hard
  dependency — under `memory` it's never dialed at all, not even as a
  fail-open attempt.
- `redis.failureMode`: `open` (default, falls back to token endpoint
  after local-cache miss) or `closed` (Redis error ⇒ `502`). Only read when
  `cacheStrategy: redis`.
- TTL = token's own `expires_in`; falls back to `defaultTokenTTL` (default
  `1h`) only when the IdP omits it.

### Cache key — evolved across versions (real bug history, not just design)

| Design | Key | Problem |
|---|---|---|
| v0.4 | `<prefix><apiId>:<routeName>:<grantType>` | route-scoped, no credential in key |
| v0.5–v0.7 | `<prefix><apiId>` | apiId falls back to route name → collision risk |
| **v0.8 (current)** | SHA-256 hash of `grantType`, `tokenEndpoint`, `clientId`, `clientAuthMethod`, `username`, `params`, hash(`clientSecret`), hash(`password`) | fixed |

- Current design keys on **config identity**, not API/route identity.
- Two different APIs with identical oauth2 config → share a token (correct).
- One API with two different oauth2 configs (primary + `additionalProviders`)
  → never collide (this was the real bug).
- Any config change (secret rotation, grant change, scope change) →
  different hash → old entry just ages out, never reused.
- Secrets go into the key **hashed** (SHA-256), never raw — Redis key names
  leak into `MONITOR`/slowlog.

## Bugs found & fixed this cycle

- **Cross-credential cache collision (critical, found live).** apiId-only
  key let a wrong-secret config reuse another config's cached token — 200
  instead of expected 502. Caught by an actual E2E run, not review. Fixed by
  hashing `clientSecret`/`password` into the key.
- **Data race on shared token pointer.** `Token()` mutated `tok.Expiry` in
  place on the same `*Token` the inner `ReuseTokenSource` retains and can
  hand to a concurrent caller with no lock held. Fixed: copy before mutating.
- **Redis/Basic hashing duplication.** `hashSecret` duplicated
  `hashRedisPassword` — consolidated to one `hashSensitiveValue`.
- **E2E harness flakiness.** Fixed `trap` ordering, a 404-vs-000
  false-positive in readiness polling, a silent-failure gap in a
  recreate step, and a too-tight fixed sleep (measured propagation lag
  live, bumped 5s → 10s).
- **8 stale/inaccurate doc claims** across `v0.3`–`v0.8` docs (found via
  review, verified against actual source, fixed or annotated as historical
  limitation — not silently rewritten).
- **Purge not actually forcing a refetch (found while implementing response-phase purging).**
  Clearing the two-tier cache alone left `buildTokenSource`'s own inner
  `ReuseTokenSource` still serving its own cached token until its natural
  expiry. Caught by an end-to-end test, not review. Fixed by rebuilding the
  inner token source on `Purge()`.

## Failure modes

| Failure | Mode | Result |
|---|---|---|
| Token endpoint unreachable / bad response | always | `502`, generic message |
| Redis unavailable | `open` (default) | falls back to token endpoint |
| Redis unavailable | `closed` | `502` |
| Any auth failure | always | generic `502`, no detail leaked to client; real reason logged server-side only |

## Known limitations (not fixed, by design/scope)

- **No cross-replica stampede protection.** N replicas racing an expiry ⇒ N
  IdP calls, not 1. Verified directly. Would need distributed lock
  (Redis `SETNX`) — not implemented.
- ~~No response-phase visibility~~ **Resolved** — see Response-phase token
  purging below.
- **`params` is `client_credentials`-only, except `scope`** — `scope`
  specifically is mapped to `Config.Scopes` for the password grant too (the
  one extension point `PasswordCredentialsToken` actually has); every other
  `params` key (`audience`, `resource`, `tenant`, ...) still has no effect
  on that grant.
- Both accepted as lower-value than shipping the core feature.

## Response-phase token purging (shipped)

- `OnResponseHeaders` purges both cache tiers when the upstream responds
  with a status in `tokenPurgeStatusCodes` (default `[401]`,
  mirrors Kong's `purge_token_on_upstream_status_codes`; `403` excluded by
  default — usually insufficient scope, not a bad token).
- Response-header processing (`ResponseHeaderMode: Process`) only turns on
  when the list is non-empty; body is always `Skip` — status code alone is
  enough, so this stays safe for streamed upstream responses.
- Does **not** retry the request that triggered the purge — only the next
  request is guaranteed a fresh token.
- **Real bug caught while implementing this, not just a design nuance:**
  purging local + Redis alone wasn't enough. `buildTokenSource`'s per-grant
  `xoauth2.TokenSource` (a `clientcredentials.Config.TokenSource`/
  `ReuseTokenSource` wrapper) keeps its *own* internal cached token,
  independent of this policy's two-tier cache — so the next `Token()` call
  after a purge would still return the same rejected token until that inner
  cache's own natural expiry. Caught by an end-to-end test asserting a
  second real token-endpoint call happens post-purge, not by inspection.
  Fixed: `Purge()` now rebuilds the inner token source via
  `buildTokenSource` under the same mutex guarding the two-tier cache.
- Exposed on the typed schema as `oauth2TokenPurgeStatusCodes` (both
  `UpstreamAuth` and `LLMUpstreamAuth`) — nil (field omitted) vs. an
  explicit empty list both carry meaning end to end (Go struct field →
  transformer → policy param), the latter being how a publisher disables
  response-phase processing entirely rather than getting the `[401]`
  default.
- Verified with Go-level tests only so far (not re-run through the live
  Docker/E2E harness the rest of this feature went through).

## Testing / verification status

- Live E2E (Docker, real mock IdP + backend), not just unit tests.
- Verified live: both grants, both `clientAuthMethod`s, `params` (incl.
  secret-reference value), Redis caching both failure modes,
  `tokenRequestTimeout` (502 in ~526ms vs 3s IdP delay),
  `defaultTokenTTL` (3 requests ⇒ 1 IdP call when `expires_in` omitted),
  cache isolation across differently-credentialed providers on one API,
  cache sharing across identically-configured providers on different APIs.
- `go test -race` clean after the data-race fix.
- One-command runner: `gateway/dev-policies/oauth2-generator/e2e/run-e2e.sh`.
- **Correction (2026-07-29):** the note previously here claimed
  `gateway/dev-policies/` was gitignored repo-wide. That gitignore line is
  actually commented out — `git ls-files` confirms this test tooling is
  tracked and visible in a PR diff like any other path.

## Key tradeoffs

- Generic `params` map vs. typed `scope`/`audience` fields → chose generic
  (flexibility over validation).
- Credentials excluded vs. included in cache key → included (hashed); proven
  live that excluding them is an actual vulnerability, not just a nuance.
- No stampede lock → accepted for now, logged as the remaining top
  follow-up (response-phase eviction shipped — see above).

## Shipped

- `oauth2-generator` policy, `v1.0.0` (renamed from `upstream-oauth2-authentication`
  `v0.8.0` on 2026-07-29).
- Lives in `gateway-controllers/policies/oauth2-generator`, mirrored byte-identical
  into `gateway/dev-policies/oauth2-generator` (dual-repo — must stay in sync
  manually, no tooling enforces it).

### `v1.0.0` — rename + three new capabilities (2026-07-29)

Shipped policy-level first, then wired through to the CRD schema the same
day — see below.

1. **Static token path.** `bearerToken` param injects a directly-supplied
   credential as-is — no token endpoint, no grant, no caching. Mutually
   exclusive with `tokenEndpoint`/`clientId`/`clientSecret` (both-or-neither
   is a validation error). Why the rename: the policy no longer only does
   OAuth2.
2. **Configurable header.** `headerName` (default `Authorization`) +
   `valuePrefix` (default `Bearer`) — was hardcoded to
   `Authorization: Bearer <token>` before. Applies to both auth paths.
3. **Redis fully opt-in.** `cacheStrategy: memory` (default) never dials
   Redis; `redis` adds the shared tier. Modeled on Kong's `upstream-oauth`
   plugin's own `cache_strategy` setting (confirmed via Kong's plugin
   reference docs — same two-value, default-to-memory shape).

Covered by new unit tests (mutual-exclusion validation, custom
header/prefix, and a memory-strategy test pointed at an unreachable Redis
host proving it's never dialed). Not yet re-run through the live Docker/E2E
harness.

### CRD schema: policyName/policyVersion/policyParams (2026-07-29)

- `upstream.auth` (`UpstreamAuth`/`LLMUpstreamAuth`) gains `policyName`
  (override which policy `type` attaches - default `set-headers`/
  `oauth2-generator`), `policyVersion` (major-only pin, e.g. `v1`), and
  `policyParams` (generic bucket, `additionalProperties: true`).
- `policyParams` replaces the typed fields as the params bucket - any
  future `oauth2-generator` param reaches the policy with zero further
  schema changes. Reuses the existing generic `Policy{Name, Version,
  Params}` shape already used by every `globalPolicies`/`operationPolicies`
  entry, rather than inventing new typed fields.
- `type: other` added as a full escape hatch - `policyName`+`policyParams`
  required, no default/typed-field fallback, for any auth scheme that
  isn't `api-key`/`oauth2`.
- **Backward compat - api-key only:** `header`/`value` marked
  `deprecated: true` but still honored when `policyParams` is omitted;
  setting both is a validation error (ambiguous which wins).
- **The nine `oauth2*` typed fields were removed outright, not
  deprecated-and-kept.** No shipped config ever used them, so `oauth2`
  behaves like `other` (`policyParams` unconditionally required) except it
  keeps a built-in default `policyName` (`oauth2-generator`). All the
  now-dead param-building code (`buildOAuth2UpstreamAuthParams`,
  `GetUpstreamAuthOAuth2PolicyParams`, `OAuth2UpstreamAuthParams`,
  `oauth2UpstreamAuthFields`) was deleted from `llm_transformer.go`, along
  with the `oauth2GrantTypePtr`/`mcpOauth2GrantTypePtr` test helpers in
  `pkg/config/test_helpers.go`.
- **Version resolution asymmetry (pre-existing, unchanged):**
  `LLMProviderTransformer` eagerly resolves via its own resolver, so a
  `policyVersion` override is checked against that eager resolution and
  rejected if it doesn't match what's loaded. `MCPTransformer` never had a
  resolver — it already deferred to `PolicyValidator.ResolvePolicyVersion`
  downstream, so `policyVersion` there just passes through as a plain
  string to that same existing mechanism.
- Public `platform-api/resources/openapi.yaml` untouched - `LlmProvider` is
  governed only by `management-openapi.yaml`, and the public spec still has
  no `oauth2` type at all.

## `v1.1.0` — production hardening (2026-07-29)

Real-world-scenarios review → punch list → implemented items 1-2 below
(metrics, mTLS, and the CRD secret-redaction gap stay open, see follow-ups).

**Token-endpoint client:** `proxyURL` (explicit override; env vars already
worked implicitly before, just untested/unconfigurable per-config) +
`tlsCaCertPath`/`tlsInsecureSkipVerify` (private CA support), built into
*one* Transport on purpose — `jwt-auth`/`opaque-token-auth` in this repo
both silently drop env-proxy support the moment a custom TLS config is
added (bare `&http.Transport{TLSClientConfig: ...}`, no `Proxy` set); doing
both together in `buildTokenEndpointTransport` makes that regression
structurally impossible here. Plus `tokenRequestMaxRetries` (transient
errors only — network/429/5xx, never a 4xx credential rejection) and a
`circuitBreaker` (closed/open/half-open) so a sustained IdP outage fails
fast instead of every request paying full timeout — breaker state survives
`Purge()` since a purge (upstream-rejected-token) is a different signal
than "IdP unreachable." Also added `tokenRequestHeaders` (extra headers on
the token request — the exact gap flagged below as "Kong supports this, we
don't") via a `headerInjectingRoundTripper`, since neither
`clientcredentials.Config` nor `xoauth2.Config` expose a header hook;
`Authorization`/`Content-Type` are always ignored to prevent silently
breaking client auth. Renamed `params` → `tokenRequestParams` for clarity
against the new `tokenRequest*` family.

**Redis — reverted (2026-07-30):** Sentinel/Cluster (`addrs`/`masterName`)
and connection TLS (`tlsEnabled`/`tlsCaCertPath`/`tlsInsecureSkipVerify`) via
`redis.NewUniversalClient`/`redis.UniversalClient` were built and then
reverted at the user's request: "keep Redis the same as advanced
rate-limit." `redisClient` is back to `*redis.Client`, built from
`redis.Options`, no TLS/Sentinel/Cluster — matching
`advanced-ratelimit/redis_clients.go`'s `redisConnKey`/
`getOrCreateRedisClient` shape exactly. `loadCACertPool` stayed (still used
by the token endpoint's TLS support, item above — unrelated to this
revert).

New unit tests cover transport building (incl. the proxy-survives-TLS
regression check), breaker state transitions, retry classification, and
header injection's Authorization/Content-Type guard. Both mirrored copies
build, vet, and `go test` clean.

## Open follow-ups (priority order)

1. ~~Token purging on upstream rejection~~ **Shipped.**
2. ~~Expose the three `v1.0.0` capabilities above on the CRD schema~~
   **Shipped** — see "CRD schema" above.
3. ~~Token-endpoint TLS/proxy/retry/circuit-breaker~~ **Shipped** — see
   `v1.1.0` above.
4. Redis Sentinel/Cluster/TLS — shipped, then reverted (2026-07-30); see
   "Redis — reverted" above. Not currently planned; would be revisited only
   if a production Redis deployment for this policy actually needs it.
5. ~~`headers` support alongside `params`~~ **Shipped** —
   `tokenRequestHeaders`, see `v1.1.0` above.
6. Cross-replica stampede lock.
7. `private_key_jwt` / mTLS client auth — particularly relevant for
   regulated industries (banking, healthcare).
8. Metrics/observability instrumentation — needs an SDK-level capability
   first; no policy in this codebase emits metrics today.
9. CRD-level secret redaction for generic `policyParams`/`tokenRequestParams`
   buckets — platform-level gap, not fixable in this policy alone.
10. Attach a named customer/competitive reference before treating further
    grants as a validated priority.
