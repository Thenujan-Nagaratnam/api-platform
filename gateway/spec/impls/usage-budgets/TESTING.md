# Usage budgets — test procedure

## Automated

```bash
# Unit tests (from the repo root)
(cd gateway/gateway-controller && go test ./pkg/usagebudget/... ./pkg/models/... ./pkg/storage/... ./pkg/api/handlers/... ./pkg/config/... ./pkg/utils/... ./pkg/transform/... ./cmd/...)
(cd gateway/system-policies/usage-budget && go test -race ./...)
(cd gateway/gateway-runtime/policy-engine && go test ./internal/analytics/...)

# Management API integration scenarios (builds the coverage images first)
cd gateway/it && IT_FEATURE_PATHS=features/health.feature,features/usage-budgets.feature make test-all
```

On macOS with the Command Line Tools 27 SDK, cgo tests fail to link (`tapi error: malformed file`); prefix the `go test` commands with `SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk`.

## Live end-to-end against Moesif

Needs a Moesif application ID (collector) and a Moesif management API key with `read:events`.

1. **Build** (runtime first: the controller image copies the runtime's compiled policy output):
   ```bash
   cd gateway
   make build-gateway-runtime VERSION=usage-budgets
   make build-gateway-controller VERSION=usage-budgets
   ```
2. **Ports:** check nothing else owns the host ports first — `lsof -i :<port>` and `docker ps` for 9090, 8080, 9002 (or remap them in a compose override).
3. **Stack:** start `gateway/docker-compose.yaml` with an override that uses the `usage-budgets` images and sets:
   ```yaml
   environment:
     APIP_GW_ANALYTICS_PUBLISHERS_MOESIF_APPLICATION_ID: ${MOESIF_APPLICATION_ID}      # gateway-runtime
     APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY: ${MOESIF_MANAGEMENT_API_KEY}      # gateway-controller
   ```
   and a controller config override enabling analytics (Moesif publisher) and:
   ```toml
   [controller.usage_budgets]
   enabled = true
   poll_interval = "15s"
   cycle_timeout = "10s"
   request_timeout = "5s"
   max_staleness = "1m"
   ```
4. **Deploy** an LLM provider with only basic-auth in its policies (no usage-budget policy anywhere in its definition), backed by a mock LLM upstream. Through the policy-engine config dump, confirm every route chain of the provider **ends** with `wso2_apip_sys_usage_budget`, and that a REST API deployed alongside has no such entry.
5. **Create a budget:**
   ```bash
   curl -u admin:… -X POST http://localhost:9090/api/management/v1/usage-budgets -H 'Content-Type: application/json' -d '{
     "id":"e2e-user-daily","scope":"user","metric":"tokens","limit":300,
     "window":{"type":"calendar","unit":"day"}}'
   ```
6. **Exceed it:** send three chat completions (~150 tokens each) as the basic-auth user; expect 200s. Within ~2 minutes the next request returns `429` with `X-Budget-Id: e2e-user-daily`; a different user still gets 200.
7. **Raise it:** `PUT` the budget with `"limit": 100000`; within one poll the user gets 200 again.
8. **Delete it:** `DELETE /usage-budgets/e2e-user-daily`; the controller logs `Published usage budget state` with `over_budget=0`.
9. **Restart only the controller** while the user is blocked; requests pass until the controller's first check, then blocking returns.
10. Record the observed time from the last request to the first 429 below.

| Run | Usage sent → first 429 | Notes |
|---|---|---|
| | | |

## Rollout notes

- **Database:** Postgres and SQL Server deployments must apply the updated `db-scripts` (the `usage_budgets` table; guarded, idempotent) before enabling the feature. SQLite creates it automatically at startup without changing the schema version.
- **Token totals:** the built-in Anthropic provider template maps no total token count. The collector now derives `totalTokens` from prompt + completion, so Moesif dashboards stop showing 0 for Anthropic traffic. Budgets themselves always sum prompt + completion.
- **Replicas:** every controller replica polls Moesif independently (N replicas → N× search queries). Confirm Moesif's management API rate limits before using a short poll interval.
- **Sampling:** Moesif sampling must stay at 100% for budgets to be accurate.
- **API docs:** regenerate `docs/rest-apis/gateway` (`cd gateway/gateway-controller && make generate-apidocs`) before the PR.
