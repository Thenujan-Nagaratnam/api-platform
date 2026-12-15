# Contract: What a Policy Author Provides

A policy that retries, or must run per attempt, changes **only** its own `policy-definition.yaml` and code.

## Declarations (`retryBehavior` in `policy-definition.yaml`)

| Key | Required | Meaning |
|---|---|---|
| `runs` | no (default `onClientRequest`) | When this policy runs if the gateway may send the request more than once: `onClientRequest`, `onEveryAttempt`, or `onBoth` |
| `canRetry` | no | Present only if the policy can ask for the request to be sent again |
| `canRetry.enabledByParam` | no | The boolean param that turns retrying on; absent means always on |
| `canRetry.maxAttempts` / `maxAttemptsFromParam` / `maxAttemptsFromLongestList` | exactly one | The most sends this policy can cause, the first included: a number, a numeric param, or the longest list at a param path plus a number |
| `canRetry.perAttemptTimeout` / `perAttemptTimeoutFromParam` | at most one | How long one attempt may wait for the backend to start answering; the tightest value on an operation wins |
| `canRetry.seesConnectionFailures` | no (default `false`) | Also report connection failures, resets and timeouts to this policy |
| `sameOperation[]` | no | `{policy, allowed: never}` or `{policy, allowed: onlyIf, onlyIf: {runsBeforeThisPolicy, paramNotSet}}` |
| `x-wso2-refers-to: attached-provider` (in a param's schema) | no | The value must name a provider attached to the API or proxy |

### Examples

```yaml
# oauth2-generator: refreshes its token and retries once on a 401
retryBehavior:
  runs: onEveryAttempt
  canRetry:
    enabledByParam: retryOnUnauthorized
    maxAttempts: 2

# model-failover: picks a chain per request, tries one target per attempt
retryBehavior:
  runs: onBoth
  canRetry:
    maxAttemptsFromLongestList: { path: chains[].fallbacks, plus: 1 }
    perAttemptTimeoutFromParam: perAttemptTimeout
    seesConnectionFailures: true
  sameOperation:
    - { policy: llm-header-router, allowed: never }
    - policy: model-round-robin
      allowed: onlyIf
      onlyIf: { runsBeforeThisPolicy: true, paramNotSet: "models[].provider" }

# sign-per-attempt (sample): never retries, but must run again on every attempt
retryBehavior:
  runs: onEveryAttempt
```

On an LlmProxy, a policy whose execution condition reads `selected_provider` (the per-provider transformers and credentials) runs on every attempt without declaring anything; other undeclared policies run once per client request.

## Runtime behaviour the gateway guarantees

Policies use `github.com/wso2/api-platform/sdk/core/attempts`:

| Policy calls (response phase) | Gateway does |
|---|---|
| returns plain modifications | Passes the response on; no retry caused by this policy |
| returns `attempts.Retry(shared, name, reason, giveUp)` with attempts left | Resends the original request; on the next attempt `attempts.Current(shared)` shows `Number`, `RequestedBy` and `Reason` |
| returns `attempts.Retry(...)` with this policy's attempts used up | No retry; the call returns `giveUp` (or a plain pass), which the client gets with every internal tag removed |

| Also guaranteed | |
|---|---|
| Per-request policies run once per client request | Per-attempt policies run once per attempt |
| No retry after a response starts streaming | Internal `x-wso2-attempt-*` headers never reach a client or a backend, and are stripped when a client sends them |
| A body over `router.failover.max_request_body_bytes` (4 MiB default) is sent once | `attempts.Current` is nil on unsplit operations |
| Per-policy state across attempts: `Attempt.Get`/`Set`; per-request state and close hooks: `attempts.CurrentRequest` | Transport failures reported to policies declaring `seesConnectionFailures`: `attempts.TransportFailure` |

## Registration errors

Checked when the API is deployed, planning each operation (API-level policies, then operation-level) the way the gateway builds it:

| Condition | Result |
|---|---|
| A `maxAttempts*` or per-attempt-timeout source is missing, the wrong type, or out of range | `400` naming the operation, the policy and the param |
| Operation's combined retries exceed 10 (a gateway constant) | `400` naming the operation and the cap |
| An `x-wso2-refers-to: attached-provider` value is not attached | `400` with the field path |
| A `sameOperation` rule is broken | `400` naming both policies and the rule |
| A definition's `retryBehavior` block is malformed | the gateway refuses to start |
