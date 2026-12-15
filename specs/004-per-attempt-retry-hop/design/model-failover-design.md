# LLM Model Failover for LLM Proxies and Providers

## What is the problem we are trying to solve? And why should it be solved now?

LLM providers rate-limit, have regional outages and sometimes hang. Today an LLM proxy sends each request to one provider, so any of these reaches the application as an error, and every team ends up writing its own retry-and-fallback logic, with its own keys and request formats per provider.

Why now: [customer requests: names]. Comparable AI gateways already offer model fallback, so this is a gap in our LLM gateway offering.

## Who are we solving the problem for

- **API publishers / platform teams** who expose LLM proxies and providers and want them to stay available.
- **Application developers** who call those proxies and want one answer, not provider-specific failures.

## Solution

A publisher attaches the `model-failover` policy to an LLM proxy (or provider) operation. Each requested model gets an ordered fallback chain. When the current target fails, the gateway resends the same request to the next target, with that target's model, API key and request format. The client sees a single answer, or one fixed error if the whole chain fails. Targets that keep failing are suspended for a while and brought back with a few test requests.

### Architecture

> **[Fig 1 · Architecture]**

- **gateway-controller (deploy time):** validates the params, then turns the operation into two routes and two policy chains.
- **Envoy (request time):** the front route runs once per client request and holds the retry policy. The per-attempt route sits on an internal, in-memory listener and runs once per attempt.
- **Policy engine:** runs model-failover on both routes. The front part builds the plan; the per-attempt part picks each attempt's target. It also keeps target health in memory.

### One operation, two routes

> **[Fig 2 · One operation, two routes]**

- **Front route:** your policies (guardrails, rate limits) and model-failover's front part. It holds Envoy's retry policy: *retry when the response carries the internal retry tag*, plus connect failures and resets.
- **Per-attempt route:** model-failover's per-attempt part, plus each attached provider's key and transformer. Only the selected provider's key and transformer run.
- **No per-target clusters:** the proxy's existing upstream (one per attached provider) is selected per attempt.

### Why a second listener

> **[Fig 4 · Why a second listener]**

Envoy retries inside the router, after the filters have run, so with one listener the policy runs only once per request. The front router therefore sends each attempt to an internal listener. Each attempt arrives there as a new request, so ext_proc (the same filter, the same policy engine) runs again and the policy chooses that attempt's target.

### Request flow

> **[Fig 3 · Request flow]**

1. **Front:** model-failover reads the model, picks its chain and builds the plan, skipping suspended targets.
2. **Per attempt:** it takes the plan's next target, sets the model and selects that provider. Envoy replays the original request each time.
3. **On a configured failure** (status code, connection failure, reset, timeout): record it for health, and tag the response for retry if a target is left.
4. **Front, final response:** an untagged answer goes to the client, with internal headers removed. The front part turns two cases into the fixed exhaustion error and records the timeout for health:
   - the last attempt timing out;
   - running out of retries.

### Where each policy runs

> **[Fig 7 · Where each policy runs]**

| Policy | Route |
|---|---|
| model-failover | Both (front: plan; per attempt: target) |
| Provider keys and transformers (conditioned on `selected_provider`) | Per attempt |
| Everything else (guardrails, rate limits, …) | Front, once per request |

### Target health

> **[Fig 5 · Target health]**

- **Healthy → Suspended:** after `suspendAfterConsecutiveFailures` failures in a row. Only failures that also trigger failover count.
- **Suspended → Probing:** after `suspendDuration`.
- **Probing → Healthy:** after `recoverAfterSuccessfulProbes` successful probes, with at most `probeConcurrency` probe requests at once. Any failed probe suspends the target again.
- **Scope:** health is kept per API, per provider and model, per gateway instance.
- **All targets unavailable:** fixed `503 all_targets_unavailable`, without calling any provider.

> **[Fig 6 · Seeing transport failures]**

Connection failures, resets and timeouts are labelled by Envoy's local-reply rule, so the policy can count them. A per-boot secret header, moved into Envoy's private metadata by a small Lua filter, keeps the labels to internal hops only.

### API specification

There are no new REST APIs. The policy is configured through the existing LlmProxy / LlmProvider APIs:

```yaml
- name: model-failover
  version: v0
  params:
    chains:
      - primary: { model: gpt-4o }          # on the proxy's primary provider
        fallbacks:
          - { model: gpt-4o, provider: azure-openai }
          - { model: claude-sonnet, provider: anthropic }
    failoverOn:
      statusCodes: [429, 500, 502, 503, 504]
      connectFailure: true
      reset: true
      timeout: true
    perAttemptTimeout: 30s
    suspendAfterConsecutiveFailures: 3
    suspendDuration: 30s
    probeConcurrency: 1
    recoverAfterSuccessfulProbes: 2
```

Exhaustion response (fixed body, no provider details):

```json
HTTP 503
{"error":{"message":"All configured model targets are currently unavailable. Please retry later.","type":"model_failover_exhausted","param":null,"code":"all_targets_unavailable"}}
```

### Impact on persistent data

None. Target health and per-request state are in memory.

### Alternatives considered

| Alternative | Why not |
|---|---|
| Envoy composite cluster per chain, plus outlier detection | Envoy picks the member by attempt number, so it can't skip a suspended target mid-chain. Its own failure replies are invisible to ext_proc. It needs a cluster per member and per suffix ([envoyproxy/envoy#11307](https://github.com/envoyproxy/envoy/issues/11307)). |
| Policy calls the providers itself (HTTP client in the policy) | Bypasses Envoy's streaming, connection pooling, timeouts and observability. |
| Retry in each client | Duplicated logic and provider keys in every application; nothing shared about target health. |
| Single listener, ext_proc only | ext_proc doesn't run again on retries, so the target and key can't change per attempt. |

### Surprises

- Envoy retries inside the router, so the per-attempt work needs a second, internal listener.
- Envoy treats a per-attempt timeout as a reset. With `failoverOn.timeout: false`, the policy has to answer the retried attempt itself (with a 504).
- `PolicyMetadata.APIId` is empty for controller-built chains, so health is keyed by the request's API id instead.

## The challenges and how the proposed solutions handle them

### Security considerations

- The internal listener has no port and can't be reached from outside.
- Internal `x-wso2-attempt-*` headers never reach a client or a provider, and client-sent copies are stripped.
- Each attempt carries only the selected provider's key.
- The exhaustion error is fixed and never reveals providers or upstream errors.
- Communication between the data and control planes is the existing xDS and policy xDS; there is no new channel.
- No user-provided code runs.

### Cloud cost considerations

- No new services or ports.
- Failover adds provider calls only when a target fails, bounded by the chain length.
- Suspension avoids paying for calls to targets that are known to be down.

### Limitations imposed by current architecture

- Target health is per gateway instance (replicas can briefly disagree).
- Request bodies over the 4 MiB replay buffer get a single attempt.
- No failover after a response has started streaming.
- Clients send OpenAI Chat Completions requests.
- Backward compatibility: operations without model-failover are built exactly as before.

### Need for high performance or low latency

- A healthy request pays one in-memory listener hop and one extra policy-engine call per attempt.
- `perAttemptTimeout` bounds each attempt, and suspended targets are skipped, so known-bad providers add no latency.

### Key tradeoffs

- **Two policy parts vs one:** the front part only exists because only the front route sees the final response: the last attempt's timeout and running out of retries. Without it, the client would get raw errors and those timeouts wouldn't count toward health.
- **Replica-local health vs a shared store:** no new dependency, at the cost of brief disagreement between replicas.
- **Fixed suspension window vs backoff:** simple and predictable; repeat failures don't back off.
- **Extra hop per attempt vs Envoy-only routing:** costs a little latency, but gives per-attempt control, mid-chain skip and visibility of transport failures.
