# OAuth2 Upstream Authentication for LLM Providers, LLM Proxies, and MCP Servers

## What is the problem we are trying to solve? And why should it be solved now?

An API publisher connecting the gateway to an OAuth2-secured backend — Azure
OpenAI behind an Entra ID app registration, a self-hosted model behind a
corporate OAuth2 proxy, an internal service behind Okta/Auth0, or any other
IdP-fronted service — has no native way to do it today. `upstream.auth` only
supports a static, pre-shared API key (`type: api-key`, the only auth type
currently in production). To reach an OAuth2-secured backend, the publisher
has to build and operate their own token-minting sidecar, or paste in a
long-lived token that silently expires and breaks traffic with no warning.
Either way, the complexity and operational risk of token acquisition,
caching, and rotation sits with the customer instead of the platform.

This is driven by a competitive/capability gap rather than a specific named
customer ask: our own API Manager AI Gateway already supports this, and
comparable third-party gateways (e.g. Kong's Upstream OAuth plugin) support
it natively too. No specific customer has requested this by name — worth
validating before treating further investment beyond the initial scope here
(additional grants, `private_key_jwt`/mTLS support) as a confirmed priority.

## Who are we solving the problem for

The API publisher / platform operator who configures an `LlmProvider`,
`LlmProxy`, or `Mcp` resource — the person who decides how the gateway
authenticates to the upstream backend. Not the end consumer calling the
gateway's public API; that caller is unaffected by upstream auth mechanics.

## Solution

### Architecture

```
Registers LlmProvider/LlmProxy/Mcp (upstream.auth.type: oauth2)
│
▼
gateway-controller validates params, attaches a new oauth2-generator policy
│  (existing PolicyChainConfig xDS distribution — no new channel)
▼
policy picks ONE auth path: static token, or token-endpoint + client creds
│
├─ static token  ─────────────────────────────────────┐
│                                                       ▼
└─ token endpoint: local cache? → Redis cache          inject <headerName>: <valuePrefix> <credential>
   (only if cacheStrategy: redis)? → fetch from IdP ──┘
                                                        forward upstream
```

The gateway generates an upstream credential one of two mutually exclusive
ways, then injects it into a configurable header before forwarding the
request. Configuring both, or neither, is a validation error.

### Two authentication paths

**1. Token endpoint + client credentials** — the gateway acts as a
confidential OAuth2 client: it exchanges its own configured credentials for
an access token at a configured token endpoint, caches it, and injects it
before forwarding each request.

```yaml
upstream:
  url: https://my-backend.example.com
  auth:
    type: oauth2
    policyParams:
      grantType: client_credentials  # or "password" — optional, defaults to client_credentials
      tokenEndpoint: https://idp.example.com/oauth2/token
      clientId: {{ secret "backend-client-id" }}
      clientSecret: {{ secret "backend-client-secret" }}
      clientAuthMethod: client_secret_basic  # or "client_secret_post" — optional, defaults to client_secret_basic
      tokenRequestParams:
        scope: chat.completions
      tokenRequestHeaders:
        Ocp-Apim-Subscription-Key: {{ secret "apim-subscription-key" }}
      tokenRequestTimeout: 10s
      defaultTokenTTL: 1h
      tokenPurgeStatusCodes: [401]
```

Grant types proposed: client credentials (RFC 6749 §4.4, the standard
machine-to-machine grant) and resource owner password (RFC 6749 §4.3, for
legacy identity providers only). Client auth methods proposed:
`client_secret_basic` and `client_secret_post`.

**2. Directly supplied token** — for backends behind a long-lived or static
credential (a personal access token, a pre-issued bearer token). No token
endpoint call, no grant, no caching — the configured value is injected as-is
on every request.

```yaml
upstream:
  url: https://my-backend.example.com
  auth:
    type: oauth2
    policyParams:
      bearerToken: {{ secret "backend-pat" }}
```

Named for the common case, but usable with any `valuePrefix` (below), not
only an actual Bearer-scheme token. On any failure of either path
(unreachable endpoint, invalid credentials, malformed response), the policy
returns a generic `502 Bad Gateway` — matching the org's existing
auth-failure conventions (never a differentiated response that reveals *why*
auth failed).

### Header injection

For both new oauth2 auth paths, the header the credential is injected into
is configurable via two `oauth2-generator` params:

| Param | Default | Purpose |
|---|---|---|
| `headerName` | `Authorization` | Which header carries the credential |
| `valuePrefix` | `Bearer` | Prefix before the credential value, followed by a single space |

Example for a backend that expects a raw token in a custom header, no scheme
prefix:

```yaml
policyParams:
  headerName: X-Api-Token
  valuePrefix: ""
```

This doesn't change anything about `api-key`, which already gets
configurable header injection from the existing `set-headers` policy
underneath it. The one `api-key`-related change bundled with this proposal
is a CRD field change only, not a capability change: see CRD schema below.

### Token-endpoint connectivity and resilience

The token-endpoint call (path 1 above) also needs to account for enterprise
network topology and identity-provider reliability, since it's a live
network call the gateway makes on the customer's behalf:

| Param | Purpose |
|---|---|
| `proxyURL` | Explicit proxy override for reaching the token endpoint, for identity providers only reachable through a corporate/egress proxy |
| `tlsCaCertPath` | Trust a private/internal CA for the token endpoint's TLS connection — common for on-prem/internal identity providers |
| `tlsInsecureSkipVerify` | Disable TLS verification entirely — non-production use only |
| `tokenRequestMaxRetries` | Bounded retry for transient failures (network errors, an IdP 429/5xx) — a rejected credential (4xx) is never retried |
| `circuitBreakerEnabled` / `circuitBreakerFailureThreshold` / `circuitBreakerCooldown` | Once consecutive token fetches fail past the threshold, fail fast instead of every request paying the full token-endpoint timeout against an identity provider that's already down |

Without this, a sustained identity-provider outage would degrade every
gateway request's latency, not just OAuth2 token acquisition — see "Need
for high-performance or low latency" below.

### Caching

Caching applies only to the token-endpoint path — the static-token path has
nothing to cache. Two tiers, the second opt-in:

1. In-process — always active, near-zero latency on the hot path.
2. Redis — opt-in via `systemParameters.cacheStrategy` (`memory` default, or
   `redis`). Under `memory`, Redis is never dialed at all. This mirrors
   Kong's `upstream-oauth` plugin, whose own `cache_strategy` setting
   defaults to `memory` and offers `redis` as the shared-tier option.

If both tiers miss (or only the in-process tier is active), a token is
fetched from the IdP and cached. `systemParameters.redis.failureMode`
controls whether a Redis outage falls back to fetching directly from the
token endpoint (`open`, default) or is treated as an auth failure (`closed`)
— the same pattern the existing `advanced-ratelimit` policy already uses for
its own Redis tier.

If the upstream backend rejects a cached credential (`tokenPurgeStatusCodes`,
default `[401]`) — e.g. it was revoked out-of-band at the identity provider —
the policy purges it from every active cache tier so the next request
fetches a fresh one. Not applicable to the static-token path.

### Retrying a request rejected for a stale token

Purging on a rejection helps the *next* request; the request that hit the
stale token still fails. An opt-in `retryOnUnauthorized` param (default
`false`) would let the gateway recover that request too:

1. The backend answers `401` to a request.
2. The policy drops the token that request carried from every cache tier —
   but only if it is still the current one. If another request already
   replaced it, the newer token is kept.
3. The gateway resends the same request once. The policy obtains a token
   for the resend; concurrent requests that were rejected with the same
   stale token share a single token-endpoint call rather than each making
   their own.
4. The client receives the backend's answer to the resend. If the backend
   rejects the new token too, no third attempt is made and the client gets
   a fixed `502` with error `upstream_auth_failed` — the gateway's own
   credential was refused, so passing the backend's `401` on would wrongly
   read as a client-authentication failure.

Only `401` triggers a resend; a `403` (the token was accepted but lacks
permission) passes through unchanged, since a new token would not change
the answer. The param has no meaning for the static-token path — there is
no fresher token to fetch — and configuring it there is rejected.

The resend would use the gateway's general per-attempt retry mechanism:
the policy's definition declares that it may cause one extra attempt, and
the gateway sizes and places the retry from that declaration alone. Adding
this behaviour therefore needs no gateway change, and a single operation
can combine it with other retrying policies (for example model failover)
within the gateway's overall retry cap. The request body is buffered for
the resend up to the gateway's configured retry buffer; a larger request is
still served, without the resend.

The Redis cache key would be derived from a hash of the OAuth2 configuration
itself (grant type, token endpoint, client ID, client auth method, username,
and any `tokenRequestParams`/`tokenRequestHeaders`), so identical configs
share a cache entry regardless of which API/route each is attached to.
`clientSecret`/`password` would be hashed before inclusion, so raw secrets
never appear as part of a Redis key.

### CRD schema

`upstream.auth` today hard-wires `type: api-key` to the existing
`set-headers` policy via two typed fields (`header`/`value`) that map onto
that policy's own parameters. This proposal introduces `type: oauth2` using
a generic `Policy{Name, Version, Params}` shape — the same shape every
`globalPolicies`/`operationPolicies` entry already uses — instead of adding
nine more typed fields for oauth2's various knobs, and brings `api-key` onto
the same shape by deprecating `header`/`value` in favor of exposing
`policyParams` directly (mapping onto `set-headers`' own parameter schema).
This is a CRD field change only — `api-key`'s actual behavior and
capabilities are unchanged; existing configs using `header`/`value` keep
working exactly as they do today.

- **`policyParams`** (generic bucket, required for `type: oauth2` — there is
  no typed-field alternative, since oauth2 has no production usage to stay
  backward compatible with) carries every current or future
  `oauth2-generator` param with zero further CRD/codegen changes per new
  param.
- **`policyName`** overrides which policy `type: oauth2` attaches (default
  `oauth2-generator`) — point it at a fork or a newer major version.
- **`policyVersion`** (major-only, e.g. `v1`) optionally pins the version; a
  value not actually loaded in this gateway build fails validation rather
  than silently falling back.
- **`type: other`** is a full escape hatch for a custom auth scheme entirely
  — `policyName` and `policyParams` both required, no default.

```yaml
# oauth2 always uses policyParams — no typed-field alternative
upstream:
  auth:
    type: oauth2
    policyParams: { ... }
```

```yaml
# full escape hatch for a custom auth scheme
upstream:
  auth:
    type: other
    policyName: my-custom-auth-policy
    policyParams: { ... }
```

`api-key`'s `header`/`value` fields are marked deprecated but remain fully
honored — the legacy path only runs when `policyParams` is omitted for
`type: api-key`. Setting both is a validation error. Since `header`/`value`
are already in production, nothing about this deprecation is allowed to
break an existing config; it only changes which field new configs should
prefer.

### API specification

The only "API" this proposal introduces is the parameter schema
`oauth2-generator` accepts (a JSON-Schema-shaped `policy-definition.yaml`,
the same mechanism every policy in this codebase already registers with) and
the corresponding CRD schema fragment on `upstream.auth`. Both are additive —
no existing field on `LlmProvider`/`LlmProxy`/`Mcp`/`api-key` changes shape.

Proposed CRD fragment (OpenAPI v3 / JSON Schema, additive to the existing
`AuthConfig` type):

```yaml
AuthConfig:
  type: object
  properties:
    type:
      type: string
      enum: ["api-key", "oauth2", "other"]
    header:            # api-key only — deprecated, still honored
      type: string
    value:             # api-key only — deprecated, still honored
      type: string
    policyName:
      type: string
    policyVersion:
      type: string
    policyParams:
      type: object
      additionalProperties: true
```

Proposed `oauth2-generator` policy parameter schema (abridged — full schema
lives in `policy-definition.yaml` once implemented):

```yaml
parameters:
  type: object
  additionalProperties: false
  properties:
    bearerToken: { type: string }
    grantType: { type: string, enum: ["client_credentials", "password"], default: "client_credentials" }
    tokenEndpoint: { type: string }
    clientId: { type: string }
    clientSecret: { type: string, minLength: 1 }
    clientAuthMethod: { type: string, enum: ["client_secret_basic", "client_secret_post"], default: "client_secret_basic" }
    username: { type: string }
    password: { type: string, minLength: 1 }
    headerName: { type: string, default: "Authorization" }
    valuePrefix: { type: string, default: "Bearer" }
    tokenRequestParams: { type: object, additionalProperties: { type: string } }
    tokenRequestHeaders: { type: object, additionalProperties: { type: string } }
    tokenRequestTimeout: { type: string, default: "10s" }
    defaultTokenTTL: { type: string, default: "1h" }
    tokenPurgeStatusCodes: { type: array, items: { type: integer }, default: [401] }
    proxyURL: { type: string }
    tlsCaCertPath: { type: string }
    tlsInsecureSkipVerify: { type: boolean, default: false }
    tokenRequestMaxRetries: { type: integer, default: 2 }
    circuitBreakerEnabled: { type: boolean, default: true }
    circuitBreakerFailureThreshold: { type: integer, default: 5 }
    circuitBreakerCooldown: { type: string, default: "30s" }
systemParameters:
  type: object
  properties:
    cacheStrategy: { type: string, enum: ["memory", "redis"], default: "memory" }
    redis:
      type: object
      properties:
        host: { type: string, default: "localhost" }
        port: { type: integer, default: 6379 }
        username: { type: string }
        password: { type: string }
        db: { type: integer, default: 0 }
        keyPrefix: { type: string, default: "oauth2-generator:token:v1:" }
        failureMode: { type: string, enum: ["open", "closed"], default: "open" }
```

### Impact on persistent data

None on the control plane's own storage — `policyParams`/`policyName`/
`policyVersion` are additive fields on the existing `AuthConfig` CRD type, no
migration required. On the data plane, the only new persistent-ish state is
the optional Redis cache entry per OAuth2 config, which is fully ephemeral
(expires with the token's own TTL) and reconstructible at any time from the
token endpoint — losing it never loses data, only a cache warm-up cost.

### Alternatives considered

- **Typed `oauth2*` CRD fields, mirroring `api-key`'s `header`/`value`
  pattern.** Rejected: oauth2 needs on the order of fifteen parameters
  (grant type, endpoints, client auth method, TTLs, retry/circuit-breaker
  tuning, custom headers, ...), and any future addition would need a new CRD
  field plus a codegen run. The generic `policyParams` bucket avoids that
  entirely, at the cost of losing CRD-level (as opposed to policy-level)
  schema validation for those fields — judged an acceptable tradeoff given
  `api-key` is the only typed auth type actually in production today, and
  even it already carries deprecated fields as a result of this same
  pattern.
- **Redis as a hard dependency for caching**, always dialed. Rejected: it
  would force an infrastructure dependency and a new failure mode onto every
  customer, including single-replica or lower-tier deployments that don't
  need cross-replica cache sharing. Making it opt-in via `cacheStrategy`
  (mirroring Kong's own default) keeps the default deployment dependency-free.
- **Status quo (customer-run sidecar or pasted long-lived token).** This is
  the problem being solved, not an alternative solution — kept only as the
  baseline to compare against. It leaves all operational risk (silent
  expiry, no rotation, no shared caching) with the customer.
- **A full pluggable third-party auth-scheme execution model** (e.g. an
  arbitrary webhook or user-supplied binary invoked per request) from day
  one. Rejected as over-engineering for the current ask: the
  `policyName`/`policyVersion` override plus `type: other` escape hatch
  already gets comparable extensibility (attach any policy, including a
  custom fork) using primitives (policy attachment) the platform already
  has, without introducing a new code-execution surface to secure.

### Surprises

- This would be the **first** auth type on `upstream.auth` to use the
  generic `policyParams` bucket instead of typed CRD fields, rather than
  following `api-key`'s existing typed-field pattern — a schema-philosophy
  shift for this field going forward, not just a one-off for oauth2.

## The challenges and how the proposed solutions handle them

### Security considerations

- **Information leakage during authentication failures.** Risk: exposing
  detailed IdP errors to the client could leak backend configuration or
  credentials. Mitigation: fail closed on every auth failure with a generic
  `502 Bad Gateway` and a masked message; underlying errors (`invalid_client`,
  malformed response, etc.) are restricted to server-side logs only, and
  `clientSecret`/`password`/`bearerToken` are never logged raw.
- **Security of cached bearer tokens in Redis.** Risk: unauthorized access
  to the Redis tier could expose active bearer tokens (stored as plaintext
  JSON, no field-level encryption). Mitigation: network access to Redis must
  be restricted to the same security posture as the token endpoint itself;
  cache entries expire with the token's own TTL, no separate longer-lived
  retention. Only relevant when `cacheStrategy: redis` is explicitly opted
  into — under the `memory` default there's no Redis exposure at all.
- **Static-token path has no rotation mechanism.** Risk: a long-lived token
  configured via `bearerToken` can't be refreshed by the policy itself if it
  expires or is revoked — there's no token endpoint to retry against.
  Accepted tradeoff: rotation is the publisher's responsibility, same as any
  statically-configured credential.
- **Client authentication is shared-secret only at launch** (`client_secret_
  basic`/`client_secret_post`). `private_key_jwt`/mTLS client auth (RFC
  8705/7523), which some regulated-industry security reviews mandate over
  shared secrets, is out of scope for this proposal and would follow as a
  phase 2 if a customer need materializes — consistent with the "no named
  customer ask yet" framing above.
- **Communication between data and control planes.** No new channel: the
  control plane (`gateway-controller`) validates `upstream.auth` config,
  resolves any `{{ secret "..." }}` references, and renders the resulting
  `PolicyChainConfig` exactly as it does for every other policy today; the
  data plane (`gateway-runtime`) attaches `oauth2-generator` and independently
  talks to the identity provider (and, optionally, Redis) — this reuses the
  existing xDS policy-config distribution path rather than inventing one.
- **Running user-provided code.** Not applicable — this policy accepts only
  declarative configuration (grant type, endpoints, credential references,
  headers); no user-supplied code is ever executed.

### Cloud cost (in real money) considerations

No new mandatory infrastructure. The default `cacheStrategy: memory` needs
nothing beyond the existing `gateway-runtime` process. Customers who opt into
`cacheStrategy: redis` and already run Redis for `advanced-ratelimit` can
reuse that same deployment rather than standing up a dedicated instance.

### Limitations imposed by current architecture

- The `LlmProvider`/`LlmProxy` CRD transformer already eagerly resolves a
  policy's version at transform time, while the `Mcp` transformer defers
  version resolution to a separate, shared downstream validation mechanism.
  This is a pre-existing asymmetry, unrelated to this proposal; `policyVersion`
  simply plugs into whichever mechanism each transformer already has, so the
  asymmetry is inherited rather than fixed here.
- Backward compatibility only has to account for `api-key`'s `header`/`value`
  fields, since those are the only auth-related fields actually in
  production. Because `oauth2` has zero production usage today, this
  proposal can make `policyParams` the sole path for it from day one, with
  no deprecated typed-field fallback to carry forward — avoiding the schema
  debt `api-key` already has.

### Need for high-performance or low latency

The two-tier cache (in-process, then Redis when opted in) exists
specifically so the hot path — a token already cached and valid — never
pays a network round trip to the IdP, and a shared-cache miss only costs one
round trip to Redis before falling back to the IdP. A bounded
`tokenRequestTimeout` (default 10s) keeps a single token-endpoint call from
blocking a request indefinitely; the static-token path pays no caching cost
at all, since there's nothing to look up. On a sustained identity-provider
outage, `tokenRequestMaxRetries` bounds how long a single request waits
before giving up, and the circuit breaker (`circuitBreakerEnabled` and
friends, see above) stops every subsequent request from also paying that
same full retry-and-timeout cost once the outage is established.

### Key tradeoffs

- **Generic `policyParams` bucket vs. typed CRD fields.** Chosen: generic.
  Gains flexibility and avoids per-param schema churn, at the cost of
  CRD-level (schema-time) validation — invalid values are only caught once
  they reach the policy itself, not at CRD admission time. Judged acceptable
  since IdP-specific parameters vary too widely for a fixed typed set to stay
  useful for long.
- **Redis opt-in (`memory` default) vs. Redis always-on.** Chosen: opt-in.
  Every deployment stays dependency-free by default; the cost is that a
  fresh gateway-runtime replica always starts with a cold in-process cache
  (one IdP round trip) rather than immediately inheriting a shared warm
  token from Redis, unless the customer explicitly opts in.
- **Resend once on `401` vs. never.** Chosen: once, opt-in. Recovers the
  request that discovered a revoked token instead of failing it, at the
  cost of up to one extra backend round trip for that request. Off by
  default, because a backend that answers `401` for reasons other than a
  stale token would see every such request twice.
- No cross-replica cache-stampede protection is proposed at launch: many
  replicas independently missing cache at once (e.g. a coordinated restart)
  will each call the IdP simultaneously. In-process reuse of a single token
  only collapses concurrent callers within one gateway-runtime replica.
  Closing this fully would need a distributed lock across replicas — not
  proposed here, since it adds complexity for a failure mode most IdPs' own
  rate limits tolerate in practice.

### Scale up with Choreo/Asgardeo/Product

Not applicable at this stage — this is a `gateway-runtime` data-plane
policy plus a `gateway-controller` CRD change. Exposing the same
`type: oauth2` capability through Choreo's or Asgardeo's own control planes
would be separate follow-on work, out of scope here.

---

Git Discussion: [https://github.com/wso2/api-platform/discussions/2721](https://github.com/wso2/api-platform/discussions/2721)
