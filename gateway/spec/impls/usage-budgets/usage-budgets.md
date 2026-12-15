# Usage budgets

Usage budgets cap token or cost usage per gateway layer over a day, week, month or rolling window. When a caller's budget is used up, the gateway returns `429` until the window resets or an operator raises the budget. Budgets are managed live through the management API; no restart or API redeploy is needed.

## How it works

1. Every LLM request is published to Moesif by the analytics publisher, with the caller's user, application, project, API, billing customer and subscription plan, plus prompt/completion tokens and LLM cost.
2. The gateway controller lists the budgets every `poll_interval` (plus up to half of it as random jitter), asks Moesif's search API for each budget's totals over its window, and computes the set of entities that are over budget.
3. The controller pushes that set to every policy engine as the `UsageBudgetState` lazy resource.
4. The `wso2_apip_sys_usage_budget` system policy, which the controller appends to the end of every `LlmProvider` and `LlmProxy` route chain, checks each request's layers against the set and returns `429` on a match.

The policy is attached automatically to LLM providers and LLM proxies only, after the API's own policies (so authentication and subscription policies have already identified the caller). API authors cannot attach or remove it. REST, MCP, WebSub and Agent APIs are never affected.

## Prerequisites

- The Moesif analytics publisher is enabled and samples **100%** of events. Totals are raw sums; sampling makes them undercount.
- A Moesif **management API key** with `read:events`.
- Postgres/SQL Server deployments: apply the updated `db-scripts` (they add the `usage_budgets` table; the statements are guarded and safe to re-run). SQLite creates the table automatically.

## Enable

```toml
[controller.usage_budgets]
enabled = true
moesif_management_api_key = '{{ env "APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY" "" }}'
```

| Setting | Default | Meaning |
|---|---|---|
| `moesif_base_url` | `https://api.moesif.com` | Moesif management API base URL (https only). |
| `poll_interval` | `60s` | Time between usage checks (min 15s). Up to half of it is added as jitter before every check. |
| `request_timeout` | `10s` | Timeout for one Moesif request. |
| `cycle_timeout` | `45s` | Time budget for one full check; must be shorter than `poll_interval`. |
| `max_response_bytes` | `8388608` | Cap on one Moesif response page. |
| `max_pages` | `100` | Max pages (1,000 entities each) per query. |
| `max_staleness` / `on_stale` | `10m` / `keep_last` | While Moesif is unreachable, `keep_last` keeps blocking from the last good result; `allow_all` unblocks everyone once data is older than `max_staleness`. |
| `max_state_entries` | `20000` | Cap on over-budget entries pushed to the runtimes. |

The controller refuses to start when `enabled = true` and the key is empty.

## Budgets

`POST /api/management/v1/usage-budgets`, `GET /usage-budgets`, `GET|PUT|DELETE /usage-budgets/{id}` (admin role; JSON or YAML).

| Field | Values |
|---|---|
| `id` | Lowercase letters, digits, hyphens (max 63). Shown in the 429. |
| `scope` | `user`, `application`, `project`, `api`, `customer`, `plan` |
| `mode` | `each` (default): every entity in the scope gets its own budget. `total`: one budget for `target`. |
| `target` | Entity ID; required for `mode: total`. |
| `metric` | `tokens` (prompt + completion) or `cost` (USD) |
| `limit` | Positive number. An entity is blocked once usage ≥ limit. |
| `window` | `{type: calendar, unit: day|week|month, timeZone}` (weeks start Monday) or `{type: rolling, duration: 1m–2160h}` |
| `filters` | Optional `api`, `plan`, `application`, `project` lists. Only matching usage counts, and only matching requests are blocked. |
| `message` | Text for the 429 body. |

Examples:

```bash
# Every user: 1M tokens per calendar month (Colombo time)
curl -u admin:… -X POST https://gateway:9090/api/management/v1/usage-budgets -H 'Content-Type: application/json' -d '{
  "id": "user-monthly", "scope": "user", "metric": "tokens", "limit": 1000000,
  "window": {"type": "calendar", "unit": "month", "timeZone": "Asia/Colombo"},
  "message": "Monthly token budget used."}'

# Project proj-7f3a: 100M tokens per month, shared by all its apps and users
curl … -d '{"id": "project-a-monthly", "scope": "project", "mode": "total", "target": "proj-7f3a",
  "metric": "tokens", "limit": 100000000, "window": {"type": "calendar", "unit": "month"}}'

# Free-plan users: $2 per rolling 24 hours
curl … -d '{"id": "free-daily-cost", "scope": "user", "metric": "cost", "limit": 2,
  "window": {"type": "rolling", "duration": "24h"}, "filters": {"plan": ["Free"]}}'

# Every application: 5M tokens per week on one API only
curl … -d '{"id": "gpt4o-per-app", "scope": "application", "metric": "tokens", "limit": 5000000,
  "window": {"type": "calendar", "unit": "week"}, "filters": {"api": ["<api-id>"]}}'
```

Raising a limit (`PUT`) or deleting a budget unblocks callers on the next check. A gateway holds at most 500 budgets.

## What a blocked caller sees

```
HTTP/1.1 429 Too Many Requests
Content-Type: application/json
Retry-After: 1209600
X-Budget-Id: project-a-monthly
X-Budget-Limit: 100000000
X-Budget-Reset: 2026-10-31T18:30:00Z

{"error":"usage_budget_exceeded","budget":"project-a-monthly","scope":"project",
 "message":"Usage budget exceeded.","resetAt":"2026-10-31T18:30:00Z"}
```

Rolling windows have no reset time; they return `Retry-After: 60`. Blocked requests carry the `x-wso2-usage-budget` analytics metadata.

## Behaviour to know

- **Lag:** usage reaches Moesif search in ~20–30 s, plus up to one poll interval and one push: expect blocking 1–2 minutes after a budget is crossed, and some overshoot. Keep `token-based-ratelimit` / `llm-cost-based-ratelimit` for burst control.
- **Anonymous traffic:** Moesif records unauthenticated callers as user `anonymous`; that bucket is never blocked by a user budget.
- **Project scope:** needs a project ID on the API. LLM providers and proxies deployed from the platform don't carry one yet, so project budgets currently apply to their usage only when the project ID is set.
- **Controller restart:** until the controller's first check after it starts (at most half a poll interval plus one cycle), the runtimes either keep the previous over-budget set or, if the controller pushes other lazy resources first, start with an empty one and let requests pass.
- **Window reset:** a block lifts at its window's reset time even if the controller has not checked Moesif since (for example while Moesif is unreachable).
- **Several controller replicas:** each replica checks Moesif independently (N replicas → N× queries).
- **Several gateways on one Moesif app:** usage from all of them counts toward the same budgets.
