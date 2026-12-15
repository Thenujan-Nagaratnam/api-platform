# Gateway Usage Budgets (v1) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Operators define token/cost budgets per gateway layer (user, application, project, API, customer, plan) through the gateway management API; the controller reads usage from Moesif, and a system policy, attached automatically to every LLM provider and LLM proxy route, returns 429 to callers whose budget is exhausted, all without restarts.

**Architecture:** Budgets are rows in a new `usage_budgets` controller table, managed by `/api/management/v1/usage-budgets` CRUD. A poller in each gateway-controller replica lists budgets every cycle, computes each budget's absolute UTC window, runs one Moesif search-API composite aggregation per (window, filters, scope) group, compares totals with limits, and publishes the over-budget set as one lazy resource (`UsageBudgetState`/`current`) over the existing lazy-resource xDS channel. The `wso2_apip_sys_usage_budget` system policy (`gateway/system-policies/usage-budget`) is appended by the controller to the end of every `LlmProvider`/`LlmProxy` route chain when the feature is enabled (after the API's own auth and subscription policies); it reads that resource from `policy.GetLazyResourceStoreInstance()`, resolves the caller's layer IDs, and short-circuits with a budget-aware 429.

**Tech Stack:** Go 1.26, oapi-codegen v2.5.1 (std-http-server), sqlx over SQLite/Postgres/SQL Server, koanf config, `httpkit/httpclient` + `httpkit/netguard`, policy SDK `sdk/core/policy/v1alpha2` (v0.4.1), godog ITs.

**Spec:** "Gateway Usage Budgets Design" — https://claude.ai/artifact/CWLDCsWXkyVRuUZSWSUH9e (option 2). Feasibility evidence: KB `moesif-token-budget-signal-to-gateway.md`. This plan implements the v1 slice defined under "v1 scope" below; anything outside it is a follow-up.

### v1 scope (decided)

In: scopes `user|application|project|api|customer|plan`; modes `each|total`; metrics `tokens|cost`; calendar `day|week|month` windows in an IANA time zone, and rolling windows (`duration`); filters on `api|plan|application|project`; 429 with `Retry-After`/`X-Budget-*`; automatic attachment to LlmProvider/LlmProxy routes only; collector `totalTokens` fallback.

Out (follow-ups): budgets on non-LLM kinds (REST, MCP, WebSub); a per-API opt-out; Moesif profile overrides; model filters (needs body phase); `team` scope; `X-Budget-Remaining` on success; usage/status in `GET /usage-budgets`; control-plane/portal sync; `ap` CLI commands; leader election (every controller replica polls); populating `projectId` for LLM deployments in platform-api (project scope works for REST APIs only until then).

## Repos and branches

| Repo | Worktree | Branch |
|---|---|---|
| api-platform | `/Users/thenujan/Desktop/Git-Repos/api-platform-worktrees/usage-budgets` (`AP` below) | `usage-budgets` off `upstream/main` 991178bdf |

`GC` = `AP/gateway/gateway-controller`. `PE` = `AP/gateway/gateway-runtime/policy-engine`. Everything lives in api-platform: the policy is a system policy, so the gateway-controllers `usage-budgets` branch (created earlier) stays unused.

## Global Constraints

- Commits only when the user approves committing; never push; never add a `Co-Authored-By` or other AI-attribution trailer.
- Do not run docker builds, `make build-*`, or stack restarts — give the user the exact commands (Tasks 10–11).
- Management API base path is `/api/management/v1`; every new route gets an explicit `{"admin"}` entry in `generateAuthConfig()` (`GC/cmd/controller/main.go`) — routes missing there return 403.
- `usage_budgets` is a new table: guarded `CREATE TABLE IF NOT EXISTS` (SQL Server: `IF OBJECT_ID(...) IS NULL`) in all three dialect files, no enum `CHECK` constraints (validate in Go, rule R4), `PRIMARY KEY (gateway_id, uuid)`, `UNIQUE(gateway_id, handle)`, `data_version` + `created_by`/`updated_by` audit columns (R5). Do not touch any existing table. Do not bump `currentSchemaVersion` (5).
- Moesif management API key: config only via `{{ env "APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY" "" }}`; never logged, never in error messages, sent only to the configured Moesif base URL. Startup fails when `enabled = true` and the key is empty (GO-AUTH-011).
- Outbound Moesif client: `httpclient.New` with `SSRF{Enabled: true, Policy: netguard.PublicOnly()}`, per-request timeout, response-size cap; jitter waited **before** every poll; a malformed/failed Moesif response keeps the last published state and never panics or exits (go-network-service-hardening 4, 6).
- No `// TODO`/`FIXME` deferrals anywhere (every repo rule).
- Moesif field names (verified 7 Oct 2026): group-by `user_id.raw`, `metadata.applicationId.raw`, `metadata.projectId.raw`, `metadata.apiId.raw`, `metadata.billingCustomerId.raw`, `metadata.subscriptionPlanName.raw`; sums `metadata.aiTokenUsage.promptTokens`, `metadata.aiTokenUsage.completionTokens`, `metadata.aiMetadata.llmCost`. Tokens = prompt + completion (never `totalTokens`).
- Lazy resource: type `UsageBudgetState`, ID `current`, one resource holding every entry.
- Policy: `wso2_apip_sys_usage_budget` v1.0.0 (chain version `v1`), attached only to `LlmProvider`/`LlmProxy` chains, appended **after** the API's own policies, and only when `controller.usage_budgets.enabled`. Request-time metadata keys: `x-wso2-application-id`, `x-wso2-billing-customer-id`, `x-wso2-subscription-plan-name`.

## Review Focus

- **Anonymous callers:** Moesif records unauthenticated traffic as user `anonymous`; an `each` user budget must never block the `anonymous` bucket (that would block every unauthenticated caller at once). Pinned in Task 6.
- **Non-LLM APIs:** REST, MCP, WebSub and Agent routes must never get the policy, even with the feature on, and LLM chains must keep the API's own policies first. Pinned in Task 10 (`TestRestAPITransformer_UsageBudgetPolicyAppendedForLLMKindsOnly`).
- **Filtered budgets on other APIs:** a budget with `filters.api: [X]` must never block the same user on API Y. Pinned in Task 9 (`TestFilterLimitsToMatchingAPI`).
- **Controller restart / Moesif outage:** after a controller restart the runtime's state is replaced with an empty set until the first successful cycle (≤ interval/2 + cycle time); during an outage the last set keeps blocking (`keep_last`) unless `on_stale = "allow_all"` and `max_staleness` passed. Pinned in Task 7 (`TestFailureKeepsLastState`, `TestAllowAllAfterStaleness`).
- **Pre-existing SQLite databases:** a v5 database created before this change has no `usage_budgets` table; startup must create it without bumping the schema version. Pinned in Task 2 (`TestUsageBudgetsTableCreatedOnExistingDatabase`).
- **Window rollover and time zones:** a `month` budget in `Asia/Colombo` must reset at local midnight on the 1st (18:30 UTC the day before), weeks start Monday, DST days are 23/25 h. Pinned in Task 4.

---

### Task 1: Collector computes `totalTokens` when the template has no total

**Files:**
- Modify: `PE/internal/analytics/analytics.go` (token block, ~L588–602)
- Test: `PE/internal/analytics/analytics_test.go`

**Interfaces:** none (behaviour-only change to `prepareAnalyticEvent`).

- [ ] **Step 1: Write the failing tests** — append to `analytics_test.go`:

```go
func TestPrepareAnalyticEvent_TotalTokensFallsBackToPromptPlusCompletion(t *testing.T) {
	analytics := NewAnalytics(&config.Config{})
	logEntry := createLogEntryWithMetadata(map[string]string{
		AIProviderNameMetadataKey:       "anthropic",
		ModelIDMetadataKey:              "claude-sonnet",
		PromptTokenCountMetadataKey:     "120",
		CompletionTokenCountMetadataKey: "30",
	})

	event := analytics.prepareAnalyticEvent(logEntry)

	usage, ok := event.Properties["aiTokenUsage"].(dto.AITokenUsage)
	require.True(t, ok)
	assert.Equal(t, 120, usage.PromptToken)
	assert.Equal(t, 30, usage.CompletionToken)
	assert.Equal(t, 150, usage.TotalToken)
}

func TestPrepareAnalyticEvent_ProviderTotalTokensWins(t *testing.T) {
	analytics := NewAnalytics(&config.Config{})
	logEntry := createLogEntryWithMetadata(map[string]string{
		AIProviderNameMetadataKey:       "openai",
		PromptTokenCountMetadataKey:     "100",
		CompletionTokenCountMetadataKey: "50",
		TotalTokenCountMetadataKey:      "170", // includes reasoning tokens
	})

	event := analytics.prepareAnalyticEvent(logEntry)

	usage, ok := event.Properties["aiTokenUsage"].(dto.AITokenUsage)
	require.True(t, ok)
	assert.Equal(t, 170, usage.TotalToken)
}
```

- [ ] **Step 2: Run to verify the first fails**

Run: `cd AP/gateway/gateway-runtime/policy-engine && go test ./internal/analytics/ -run 'TestPrepareAnalyticEvent_(TotalTokensFallsBack|ProviderTotalTokensWins)' -v`
Expected: `TotalTokensFallsBack...` FAIL (`expected: 150, actual: 0`); `ProviderTotalTokensWins` PASS.

- [ ] **Step 3: Implement** — directly after the `// Total tokens` if/else block and before `hour := time.Now().Hour()`:

```go
		// Some provider templates (e.g. the built-in Anthropic template) map
		// prompt and completion counts but no total; derive it so total-token
		// consumers (dashboards, usage budgets) don't see zero usage.
		if aiTokenUsage.TotalToken == 0 && (aiTokenUsage.PromptToken > 0 || aiTokenUsage.CompletionToken > 0) {
			aiTokenUsage.TotalToken = aiTokenUsage.PromptToken + aiTokenUsage.CompletionToken
		}
```

- [ ] **Step 4: Run the package tests**

Run: `cd AP/gateway/gateway-runtime/policy-engine && go test ./internal/analytics/...`
Expected: PASS.

- [ ] **Step 5: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-runtime/policy-engine/internal/analytics/analytics.go gateway/gateway-runtime/policy-engine/internal/analytics/analytics_test.go
git -C AP commit -m "analytics: derive totalTokens from prompt+completion when the template has no total"
```

---

### Task 2: `UsageBudget` model, validation, schema and storage

**Files:**
- Create: `GC/pkg/models/usage_budget.go`, `GC/pkg/models/usage_budget_test.go`
- Modify: `GC/pkg/storage/gateway-controller-db.sql`, `GC/pkg/storage/gateway-controller-db.postgres.sql`, `GC/pkg/storage/gateway-controller-db.sqlserver.sql` (append the table at the end of the table section, before any trailing `PRAGMA`)
- Modify: `GC/pkg/storage/sqlite.go` (`initSchema`), `GC/pkg/storage/interface.go` (after the subscription-plan methods, ~L302), `GC/pkg/storage/sql_store.go` (new methods after the subscription-plan methods, ~L3130)
- Modify (stubs so they compile): `GC/pkg/api/handlers/handlers_test.go` (`MockStorage`), `GC/pkg/utils/mock_db_test.go` (`testMockDB`), `GC/pkg/utils/subscription_resource_test.go` (`recordingSubscriptionDB`), `GC/pkg/secrets/service_test.go` (`minimalStorage`), `GC/pkg/controlplane/api_deleted_test.go` (`mockStorageForDeletion`), `GC/pkg/subscriptionxds/subscription_snapshot_test.go` (`MockStorage`)
- Test: `GC/pkg/storage/sqlite_test.go` (add `"usage_budgets"` to the expected-table list at ~L84–99, plus new tests)

**Interfaces:**
- Produces (package `models`):

```go
const (
	UsageBudgetScopeUser, UsageBudgetScopeApplication, UsageBudgetScopeProject = "user", "application", "project"
	UsageBudgetScopeAPI, UsageBudgetScopeCustomer, UsageBudgetScopePlan        = "api", "customer", "plan"
	UsageBudgetModeEach, UsageBudgetModeTotal                                  = "each", "total"
	UsageBudgetMetricTokens, UsageBudgetMetricCost                             = "tokens", "cost"
	UsageBudgetWindowCalendar, UsageBudgetWindowRolling                        = "calendar", "rolling"
	UsageBudgetUnitDay, UsageBudgetUnitWeek, UsageBudgetUnitMonth              = "day", "week", "month"
)
type UsageBudgetFilters struct {
	APIs         []string `json:"api,omitempty"`
	Plans        []string `json:"plan,omitempty"`
	Applications []string `json:"application,omitempty"`
	Projects     []string `json:"project,omitempty"`
}
type UsageBudget struct {
	UUID, GatewayID, Handle, Scope, Mode, Target, Metric string
	Limit                                                 float64
	WindowType, WindowUnit, WindowDuration, TimeZone      string
	Filters                                               UsageBudgetFilters
	Message, CreatedBy, UpdatedBy                         string
	CreatedAt, UpdatedAt                                  time.Time
}
func NormalizeUsageBudget(b *UsageBudget)          // trims strings, defaults Mode=each, TimeZone=UTC
func ValidateUsageBudget(b *UsageBudget) error     // expects a normalized budget
```

- Produces (`storage.Storage`):

```go
SaveUsageBudget(b *models.UsageBudget) error                  // ErrConflict on duplicate handle
GetUsageBudgetByHandle(handle string) (*models.UsageBudget, error) // ErrNotFound when missing
ListUsageBudgets() ([]*models.UsageBudget, error)             // ordered by handle
UpdateUsageBudget(b *models.UsageBudget) error                // by handle; ErrNotFound when missing
DeleteUsageBudget(handle string) error                        // ErrNotFound when missing
```

- [ ] **Step 1: Write the failing model test** — `GC/pkg/models/usage_budget_test.go`:

```go
package models

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validBudget() *UsageBudget {
	return &UsageBudget{
		Handle: "user-monthly", Scope: UsageBudgetScopeUser, Metric: UsageBudgetMetricTokens,
		Limit: 1000000, WindowType: UsageBudgetWindowCalendar, WindowUnit: UsageBudgetUnitMonth,
	}
}

func TestNormalizeUsageBudgetDefaults(t *testing.T) {
	b := validBudget()
	b.Handle = "  user-monthly "
	NormalizeUsageBudget(b)
	assert.Equal(t, "user-monthly", b.Handle)
	assert.Equal(t, UsageBudgetModeEach, b.Mode)
	assert.Equal(t, "UTC", b.TimeZone)
	require.NoError(t, ValidateUsageBudget(b))
}

func TestValidateUsageBudgetRejects(t *testing.T) {
	cases := map[string]func(b *UsageBudget){
		"bad handle":              func(b *UsageBudget) { b.Handle = "User Monthly" },
		"long handle":             func(b *UsageBudget) { b.Handle = strings.Repeat("a", 64) },
		"unknown scope":           func(b *UsageBudget) { b.Scope = "team" },
		"unknown mode":            func(b *UsageBudget) { b.Mode = "shared" },
		"total without target":    func(b *UsageBudget) { b.Mode = UsageBudgetModeTotal },
		"each with target":        func(b *UsageBudget) { b.Target = "proj-1" },
		"unknown metric":          func(b *UsageBudget) { b.Metric = "requests" },
		"zero limit":              func(b *UsageBudget) { b.Limit = 0 },
		"negative limit":          func(b *UsageBudget) { b.Limit = -1 },
		"calendar without unit":   func(b *UsageBudget) { b.WindowUnit = "" },
		"calendar with duration":  func(b *UsageBudget) { b.WindowDuration = "24h" },
		"unknown unit":            func(b *UsageBudget) { b.WindowUnit = "year" },
		"rolling without dur":     func(b *UsageBudget) { b.WindowType, b.WindowUnit = UsageBudgetWindowRolling, "" },
		"rolling too short":       func(b *UsageBudget) { b.WindowType, b.WindowUnit, b.WindowDuration = UsageBudgetWindowRolling, "", "30s" },
		"rolling too long":        func(b *UsageBudget) { b.WindowType, b.WindowUnit, b.WindowDuration = UsageBudgetWindowRolling, "", "2161h" },
		"rolling with unit":       func(b *UsageBudget) { b.WindowType, b.WindowDuration = UsageBudgetWindowRolling, "24h" },
		"unknown window type":     func(b *UsageBudget) { b.WindowType = "sliding" },
		"bad time zone":           func(b *UsageBudget) { b.TimeZone = "Mars/Olympus" },
		"empty filter value":      func(b *UsageBudget) { b.Filters.APIs = []string{""} },
		"too many filter values":  func(b *UsageBudget) { b.Filters.Plans = make([]string, 101) },
		"message too long":        func(b *UsageBudget) { b.Message = strings.Repeat("m", 1025) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b := validBudget()
			NormalizeUsageBudget(b)
			mutate(b)
			assert.Error(t, ValidateUsageBudget(b))
		})
	}
}

func TestValidateUsageBudgetAcceptsTotalAndRolling(t *testing.T) {
	b := validBudget()
	b.Scope, b.Mode, b.Target = UsageBudgetScopeProject, UsageBudgetModeTotal, "proj-7f3a"
	b.WindowType, b.WindowUnit, b.WindowDuration = UsageBudgetWindowRolling, "", "24h"
	b.TimeZone = "Asia/Colombo"
	b.Filters.APIs = []string{"gpt4o-proxy"}
	NormalizeUsageBudget(b)
	assert.NoError(t, ValidateUsageBudget(b))
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/models/ -run UsageBudget -v`
Expected: FAIL — `undefined: UsageBudget`.

- [ ] **Step 3: Implement the model** — `GC/pkg/models/usage_budget.go` (add the repo's standard Apache-2.0 header copied from `subscription_plan.go`):

```go
package models

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // budgets name IANA zones; the container image may ship no zoneinfo
)

const (
	UsageBudgetScopeUser        = "user"
	UsageBudgetScopeApplication = "application"
	UsageBudgetScopeProject     = "project"
	UsageBudgetScopeAPI         = "api"
	UsageBudgetScopeCustomer    = "customer"
	UsageBudgetScopePlan        = "plan"

	UsageBudgetModeEach  = "each"
	UsageBudgetModeTotal = "total"

	UsageBudgetMetricTokens = "tokens"
	UsageBudgetMetricCost   = "cost"

	UsageBudgetWindowCalendar = "calendar"
	UsageBudgetWindowRolling  = "rolling"

	UsageBudgetUnitDay   = "day"
	UsageBudgetUnitWeek  = "week"
	UsageBudgetUnitMonth = "month"

	usageBudgetMinRolling     = time.Minute
	usageBudgetMaxRolling     = 90 * 24 * time.Hour
	usageBudgetMaxFilterItems = 100
	usageBudgetMaxValueLen    = 255
	usageBudgetMaxMessageLen  = 1024
)

var usageBudgetHandlePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// UsageBudgetFilters narrows which usage counts toward a budget, and which
// requests the budget can block. An empty list means "any".
type UsageBudgetFilters struct {
	APIs         []string `json:"api,omitempty"`
	Plans        []string `json:"plan,omitempty"`
	Applications []string `json:"application,omitempty"`
	Projects     []string `json:"project,omitempty"`
}

// IsEmpty reports whether no filter is set.
func (f UsageBudgetFilters) IsEmpty() bool {
	return len(f.APIs) == 0 && len(f.Plans) == 0 && len(f.Applications) == 0 && len(f.Projects) == 0
}

// UsageBudget is a token or cost budget for one gateway layer. Handle is the
// operator-chosen ID used in the management API path and in 429 responses.
type UsageBudget struct {
	UUID           string             `json:"uuid" db:"uuid"`
	GatewayID      string             `json:"gatewayId" db:"gateway_id"`
	Handle         string             `json:"id" db:"handle"`
	Scope          string             `json:"scope" db:"scope"`
	Mode           string             `json:"mode" db:"mode"`
	Target         string             `json:"target,omitempty" db:"target"`
	Metric         string             `json:"metric" db:"metric"`
	Limit          float64            `json:"limit" db:"limit_value"`
	WindowType     string             `json:"windowType" db:"window_type"`
	WindowUnit     string             `json:"windowUnit,omitempty" db:"window_unit"`
	WindowDuration string             `json:"windowDuration,omitempty" db:"window_duration"`
	TimeZone       string             `json:"timeZone" db:"time_zone"`
	Filters        UsageBudgetFilters `json:"filters" db:"filters"`
	Message        string             `json:"message,omitempty" db:"message"`
	CreatedBy      string             `json:"createdBy,omitempty" db:"created_by"`
	UpdatedBy      string             `json:"updatedBy,omitempty" db:"updated_by"`
	CreatedAt      time.Time          `json:"createdAt" db:"created_at"`
	UpdatedAt      time.Time          `json:"updatedAt" db:"updated_at"`
}

// NormalizeUsageBudget trims every string field and applies defaults
// (mode "each", time zone "UTC"). Call it before ValidateUsageBudget.
func NormalizeUsageBudget(b *UsageBudget) {
	b.Handle = strings.TrimSpace(b.Handle)
	b.Scope = strings.TrimSpace(b.Scope)
	b.Mode = strings.TrimSpace(b.Mode)
	b.Target = strings.TrimSpace(b.Target)
	b.Metric = strings.TrimSpace(b.Metric)
	b.WindowType = strings.TrimSpace(b.WindowType)
	b.WindowUnit = strings.TrimSpace(b.WindowUnit)
	b.WindowDuration = strings.TrimSpace(b.WindowDuration)
	b.TimeZone = strings.TrimSpace(b.TimeZone)
	b.Message = strings.TrimSpace(b.Message)
	if b.Mode == "" {
		b.Mode = UsageBudgetModeEach
	}
	if b.TimeZone == "" {
		b.TimeZone = "UTC"
	}
	for _, list := range []*[]string{&b.Filters.APIs, &b.Filters.Plans, &b.Filters.Applications, &b.Filters.Projects} {
		for i := range *list {
			(*list)[i] = strings.TrimSpace((*list)[i])
		}
	}
}

// ValidateUsageBudget returns a client-safe error describing the first
// invalid field of a normalized budget.
func ValidateUsageBudget(b *UsageBudget) error {
	if !usageBudgetHandlePattern.MatchString(b.Handle) {
		return errors.New("id must be 1-63 lowercase letters, digits or hyphens, starting and ending with a letter or digit")
	}
	switch b.Scope {
	case UsageBudgetScopeUser, UsageBudgetScopeApplication, UsageBudgetScopeProject,
		UsageBudgetScopeAPI, UsageBudgetScopeCustomer, UsageBudgetScopePlan:
	default:
		return errors.New("scope must be one of user, application, project, api, customer, plan")
	}
	switch b.Mode {
	case UsageBudgetModeEach:
		if b.Target != "" {
			return errors.New("target is only allowed when mode is total")
		}
	case UsageBudgetModeTotal:
		if b.Target == "" || len(b.Target) > usageBudgetMaxValueLen {
			return errors.New("target is required (max 255 characters) when mode is total")
		}
	default:
		return errors.New("mode must be each or total")
	}
	if b.Metric != UsageBudgetMetricTokens && b.Metric != UsageBudgetMetricCost {
		return errors.New("metric must be tokens or cost")
	}
	if math.IsNaN(b.Limit) || math.IsInf(b.Limit, 0) || b.Limit <= 0 {
		return errors.New("limit must be a positive number")
	}
	switch b.WindowType {
	case UsageBudgetWindowCalendar:
		if b.WindowDuration != "" {
			return errors.New("window.duration is only allowed for rolling windows")
		}
		switch b.WindowUnit {
		case UsageBudgetUnitDay, UsageBudgetUnitWeek, UsageBudgetUnitMonth:
		default:
			return errors.New("window.unit must be day, week or month for calendar windows")
		}
	case UsageBudgetWindowRolling:
		if b.WindowUnit != "" {
			return errors.New("window.unit is only allowed for calendar windows")
		}
		d, err := time.ParseDuration(b.WindowDuration)
		if err != nil || d < usageBudgetMinRolling || d > usageBudgetMaxRolling {
			return errors.New("window.duration must be a duration between 1m and 2160h for rolling windows")
		}
	default:
		return errors.New("window.type must be calendar or rolling")
	}
	if _, err := time.LoadLocation(b.TimeZone); err != nil {
		return fmt.Errorf("window.timeZone %q is not a known IANA time zone", b.TimeZone)
	}
	for name, list := range map[string][]string{"api": b.Filters.APIs, "plan": b.Filters.Plans,
		"application": b.Filters.Applications, "project": b.Filters.Projects} {
		if len(list) > usageBudgetMaxFilterItems {
			return fmt.Errorf("filters.%s allows at most %d values", name, usageBudgetMaxFilterItems)
		}
		for _, v := range list {
			if v == "" || len(v) > usageBudgetMaxValueLen {
				return fmt.Errorf("filters.%s values must be 1-255 characters", name)
			}
		}
	}
	if len(b.Message) > usageBudgetMaxMessageLen {
		return errors.New("message must be at most 1024 characters")
	}
	return nil
}
```

- [ ] **Step 4: Run the model tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/models/ -run UsageBudget -v`
Expected: PASS.

- [ ] **Step 5: Add the table to all three schema files.**

SQLite (`gateway-controller-db.sql`) — append after the last `CREATE TABLE`/index block, before `PRAGMA user_version = 5;`. The text between the two marker comments must be byte-identical to the `usageBudgetsSchemaSQL` constant in Step 7:

```sql
-- usage_budgets:begin
CREATE TABLE IF NOT EXISTS usage_budgets (
    uuid TEXT NOT NULL,
    gateway_id TEXT NOT NULL,
    handle TEXT NOT NULL,
    scope TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'each',
    target TEXT,
    metric TEXT NOT NULL,
    limit_value REAL NOT NULL,
    window_type TEXT NOT NULL,
    window_unit TEXT,
    window_duration TEXT,
    time_zone TEXT NOT NULL DEFAULT 'UTC',
    filters TEXT,
    message TEXT,
    data_version TEXT NOT NULL DEFAULT '1.0',
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (gateway_id, uuid),
    UNIQUE(gateway_id, handle)
);
-- usage_budgets:end
```

Postgres (`gateway-controller-db.postgres.sql`) — same position and columns:

```sql
CREATE TABLE IF NOT EXISTS usage_budgets (
    uuid TEXT NOT NULL,
    gateway_id TEXT NOT NULL,
    handle TEXT NOT NULL,
    scope TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'each',
    target TEXT,
    metric TEXT NOT NULL,
    limit_value DOUBLE PRECISION NOT NULL,
    window_type TEXT NOT NULL,
    window_unit TEXT,
    window_duration TEXT,
    time_zone TEXT NOT NULL DEFAULT 'UTC',
    filters TEXT,
    message TEXT,
    data_version TEXT NOT NULL DEFAULT '1.0',
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (gateway_id, uuid),
    UNIQUE(gateway_id, handle)
);
```

SQL Server (`gateway-controller-db.sqlserver.sql`) — same position, follow the file's existing `GO`/terminator convention around neighbouring tables:

```sql
IF OBJECT_ID(N'dbo.usage_budgets', N'U') IS NULL
CREATE TABLE dbo.usage_budgets (
    uuid NVARCHAR(64) NOT NULL,
    gateway_id NVARCHAR(64) NOT NULL,
    handle NVARCHAR(64) NOT NULL,
    scope NVARCHAR(32) NOT NULL,
    mode NVARCHAR(32) NOT NULL DEFAULT 'each',
    target NVARCHAR(255),
    metric NVARCHAR(32) NOT NULL,
    limit_value FLOAT NOT NULL,
    window_type NVARCHAR(32) NOT NULL,
    window_unit NVARCHAR(32),
    window_duration NVARCHAR(32),
    time_zone NVARCHAR(64) NOT NULL DEFAULT 'UTC',
    filters NVARCHAR(MAX),
    message NVARCHAR(1024),
    data_version NVARCHAR(20) NOT NULL DEFAULT '1.0',
    created_by NVARCHAR(200),
    updated_by NVARCHAR(200),
    created_at DATETIME2(7) NOT NULL DEFAULT SYSUTCDATETIME(),
    updated_at DATETIME2(7) NOT NULL DEFAULT SYSUTCDATETIME(),
    PRIMARY KEY (gateway_id, uuid),
    UNIQUE(gateway_id, handle)
);
```

- [ ] **Step 6: Write the failing storage tests** — in `GC/pkg/storage/sqlite_test.go` add `"usage_budgets"` to the expected tables list (~L84–99), then append:

```go
func newTestUsageBudget(handle string) *models.UsageBudget {
	return &models.UsageBudget{
		UUID: uuid.New().String(), Handle: handle, Scope: models.UsageBudgetScopeApplication,
		Mode: models.UsageBudgetModeEach, Metric: models.UsageBudgetMetricTokens, Limit: 5000000,
		WindowType: models.UsageBudgetWindowCalendar, WindowUnit: models.UsageBudgetUnitWeek, TimeZone: "UTC",
		Filters:   models.UsageBudgetFilters{APIs: []string{"gpt4o-proxy"}},
		Message:   "Weekly budget used.", CreatedBy: "admin", UpdatedBy: "admin",
	}
}

func TestUsageBudgetCRUD(t *testing.T) {
	store := setupTestStorage(t)

	b := newTestUsageBudget("app-weekly")
	assert.NilError(t, store.SaveUsageBudget(b))
	assert.Assert(t, IsConflictError(store.SaveUsageBudget(newTestUsageBudget("app-weekly"))))

	got, err := store.GetUsageBudgetByHandle("app-weekly")
	assert.NilError(t, err)
	assert.Equal(t, got.UUID, b.UUID)
	assert.Equal(t, got.Limit, 5000000.0)
	assert.DeepEqual(t, got.Filters.APIs, []string{"gpt4o-proxy"})
	assert.Equal(t, got.GatewayID, "platform-gateway-id")

	got.Limit = 7500000.5
	got.Filters = models.UsageBudgetFilters{}
	got.UpdatedBy = "ops"
	assert.NilError(t, store.UpdateUsageBudget(got))
	again, err := store.GetUsageBudgetByHandle("app-weekly")
	assert.NilError(t, err)
	assert.Equal(t, again.Limit, 7500000.5)
	assert.Assert(t, again.Filters.IsEmpty())
	assert.Equal(t, again.CreatedBy, "admin")
	assert.Equal(t, again.UpdatedBy, "ops")

	assert.NilError(t, store.SaveUsageBudget(newTestUsageBudget("a-first")))
	list, err := store.ListUsageBudgets()
	assert.NilError(t, err)
	assert.Equal(t, len(list), 2)
	assert.Equal(t, list[0].Handle, "a-first")

	assert.NilError(t, store.DeleteUsageBudget("app-weekly"))
	_, err = store.GetUsageBudgetByHandle("app-weekly")
	assert.Assert(t, IsNotFoundError(err))
	assert.Assert(t, IsNotFoundError(store.DeleteUsageBudget("app-weekly")))
	assert.Assert(t, IsNotFoundError(store.UpdateUsageBudget(newTestUsageBudget("missing"))))
}

func TestUsageBudgetsTableCreatedOnExistingDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "existing.db")
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	metrics.Init()
	cfg := BackendConfig{Type: "sqlite", SQLitePath: dbPath, GatewayID: "platform-gateway-id"}

	first, err := NewStorage(cfg, logger)
	assert.NilError(t, err)
	_, err = first.(*sqlStore).db.Exec("DROP TABLE usage_budgets") // simulate a database created before this table existed
	assert.NilError(t, err)
	assert.NilError(t, first.Close())

	second, err := NewStorage(cfg, logger)
	assert.NilError(t, err)
	defer second.Close()
	assert.NilError(t, second.SaveUsageBudget(newTestUsageBudget("after-upgrade")))
}

func TestUsageBudgetsSchemaSQLMatchesSchemaFile(t *testing.T) {
	assert.Assert(t, strings.Contains(schemaSQL, usageBudgetsSchemaSQL),
		"usageBudgetsSchemaSQL must be byte-identical to the usage_budgets block in gateway-controller-db.sql")
}
```

Before running, check the actual field/method names this test assumes and adjust only the test if they differ: `grep -n "db \*sqlx.DB\|db  *\*sqlx.DB\|func (s \*sqlStore) Close" GC/pkg/storage/sql_store.go` (the field holding the `*sqlx.DB`, and `Close`), and confirm `uuid`, `strings`, `filepath` imports exist in `sqlite_test.go`.

- [ ] **Step 7: Run to verify they fail**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/storage/ -run 'UsageBudget|TestSQLiteStorage' -v`
Expected: FAIL to compile — `store.SaveUsageBudget undefined`, `undefined: usageBudgetsSchemaSQL`.

- [ ] **Step 8: Implement the SQLite upgrade path** — in `GC/pkg/storage/sqlite.go` add below `currentSchemaVersion`:

```go
// usageBudgetsSchemaSQL is the usage_budgets block of gateway-controller-db.sql.
// It is also run against existing databases at the current schema version,
// because initSchema applies the full schema file only to empty databases.
// TestUsageBudgetsSchemaSQLMatchesSchemaFile keeps the two in sync.
const usageBudgetsSchemaSQL = `-- usage_budgets:begin
CREATE TABLE IF NOT EXISTS usage_budgets (
    uuid TEXT NOT NULL,
    gateway_id TEXT NOT NULL,
    handle TEXT NOT NULL,
    scope TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'each',
    target TEXT,
    metric TEXT NOT NULL,
    limit_value REAL NOT NULL,
    window_type TEXT NOT NULL,
    window_unit TEXT,
    window_duration TEXT,
    time_zone TEXT NOT NULL DEFAULT 'UTC',
    filters TEXT,
    message TEXT,
    data_version TEXT NOT NULL DEFAULT '1.0',
    created_by TEXT,
    updated_by TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (gateway_id, uuid),
    UNIQUE(gateway_id, handle)
);
-- usage_budgets:end`
```

and change the version branch in `initSchema`:

```go
	} else if version != currentSchemaVersion {
		return fmt.Errorf("unsupported schema version %d, expected %d; delete the database to recreate", version, currentSchemaVersion)
	} else if _, err := s.db.Exec(usageBudgetsSchemaSQL); err != nil {
		return fmt.Errorf("failed to ensure usage_budgets table: %w", err)
	}
```

(Postgres/SQL Server: the controller never runs DDL; operators apply the guarded scripts — called out in Task 11's release note.)

- [ ] **Step 9: Implement storage** — add the five methods to `storage.Storage` in `interface.go` (doc comments matching the neighbours), then in `sql_store.go`:

```go
// SaveUsageBudget inserts a usage budget for this gateway.
func (s *sqlStore) SaveUsageBudget(b *models.UsageBudget) error {
	if b == nil {
		return fmt.Errorf("failed to insert usage budget: nil budget")
	}
	filters, err := marshalUsageBudgetFilters(b.Filters)
	if err != nil {
		return fmt.Errorf("failed to insert usage budget: %w", err)
	}
	b.GatewayID = s.gatewayId
	now := time.Now()
	b.CreatedAt, b.UpdatedAt = now, now
	query := `
		INSERT INTO usage_budgets (uuid, gateway_id, handle, scope, mode, target, metric, limit_value,
			window_type, window_unit, window_duration, time_zone, filters, message,
			created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = s.exec(query, b.UUID, s.gatewayId, b.Handle, b.Scope, b.Mode, nullIfEmpty(b.Target), b.Metric, b.Limit,
		b.WindowType, nullIfEmpty(b.WindowUnit), nullIfEmpty(b.WindowDuration), b.TimeZone, filters, nullIfEmpty(b.Message),
		nullIfEmpty(b.CreatedBy), nullIfEmpty(b.UpdatedBy), b.CreatedAt, b.UpdatedAt)
	if err != nil {
		if s.isUniqueViolation(err) {
			return fmt.Errorf("%w: usage budget already exists", ErrConflict)
		}
		return fmt.Errorf("failed to insert usage budget: %w", err)
	}
	return nil
}

const usageBudgetColumns = `uuid, gateway_id, handle, scope, mode, target, metric, limit_value,
	window_type, window_unit, window_duration, time_zone, filters, message,
	created_by, updated_by, created_at, updated_at`

type usageBudgetScanner interface{ Scan(dest ...any) error }

func scanUsageBudget(row usageBudgetScanner) (*models.UsageBudget, error) {
	b := &models.UsageBudget{}
	var target, unit, duration, filters, message, createdBy, updatedBy sql.NullString
	if err := row.Scan(&b.UUID, &b.GatewayID, &b.Handle, &b.Scope, &b.Mode, &target, &b.Metric, &b.Limit,
		&b.WindowType, &unit, &duration, &b.TimeZone, &filters, &message,
		&createdBy, &updatedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	b.Target, b.WindowUnit, b.WindowDuration = target.String, unit.String, duration.String
	b.Message, b.CreatedBy, b.UpdatedBy = message.String, createdBy.String, updatedBy.String
	if filters.Valid && filters.String != "" {
		if err := json.Unmarshal([]byte(filters.String), &b.Filters); err != nil {
			return nil, fmt.Errorf("usage budget %s has unreadable filters: %w", b.Handle, err)
		}
	}
	return b, nil
}

// GetUsageBudgetByHandle returns the budget with the given handle.
func (s *sqlStore) GetUsageBudgetByHandle(handle string) (*models.UsageBudget, error) {
	query := `SELECT ` + usageBudgetColumns + ` FROM usage_budgets WHERE gateway_id = ? AND handle = ?`
	b, err := scanUsageBudget(s.queryRow(query, s.gatewayId, handle))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: usage budget %s", ErrNotFound, handle)
		}
		return nil, fmt.Errorf("failed to get usage budget: %w", err)
	}
	return b, nil
}

// ListUsageBudgets returns every budget for this gateway, ordered by handle.
func (s *sqlStore) ListUsageBudgets() ([]*models.UsageBudget, error) {
	query := `SELECT ` + usageBudgetColumns + ` FROM usage_budgets WHERE gateway_id = ? ORDER BY handle`
	rows, err := s.query(query, s.gatewayId)
	if err != nil {
		return nil, fmt.Errorf("failed to list usage budgets: %w", err)
	}
	defer rows.Close()
	budgets := []*models.UsageBudget{}
	for rows.Next() {
		b, err := scanUsageBudget(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan usage budget: %w", err)
		}
		budgets = append(budgets, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to list usage budgets: %w", err)
	}
	return budgets, nil
}

// UpdateUsageBudget replaces the mutable fields of the budget with b.Handle.
// uuid, handle, created_at and created_by are never changed (R7).
func (s *sqlStore) UpdateUsageBudget(b *models.UsageBudget) error {
	if b == nil {
		return fmt.Errorf("failed to update usage budget: nil budget")
	}
	filters, err := marshalUsageBudgetFilters(b.Filters)
	if err != nil {
		return fmt.Errorf("failed to update usage budget: %w", err)
	}
	b.UpdatedAt = time.Now()
	query := `
		UPDATE usage_budgets SET scope = ?, mode = ?, target = ?, metric = ?, limit_value = ?,
			window_type = ?, window_unit = ?, window_duration = ?, time_zone = ?, filters = ?, message = ?,
			updated_by = ?, updated_at = ?
		WHERE gateway_id = ? AND handle = ?
	`
	res, err := s.exec(query, b.Scope, b.Mode, nullIfEmpty(b.Target), b.Metric, b.Limit,
		b.WindowType, nullIfEmpty(b.WindowUnit), nullIfEmpty(b.WindowDuration), b.TimeZone, filters, nullIfEmpty(b.Message),
		nullIfEmpty(b.UpdatedBy), b.UpdatedAt, s.gatewayId, b.Handle)
	if err != nil {
		return fmt.Errorf("failed to update usage budget: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("%w: usage budget %s", ErrNotFound, b.Handle)
	}
	return nil
}

// DeleteUsageBudget removes the budget with the given handle.
func (s *sqlStore) DeleteUsageBudget(handle string) error {
	res, err := s.exec(`DELETE FROM usage_budgets WHERE gateway_id = ? AND handle = ?`, s.gatewayId, handle)
	if err != nil {
		return fmt.Errorf("failed to delete usage budget: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("%w: usage budget %s", ErrNotFound, handle)
	}
	return nil
}

func marshalUsageBudgetFilters(f models.UsageBudgetFilters) (any, error) {
	if f.IsEmpty() {
		return nil, nil
	}
	data, err := json.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("encode filters: %w", err)
	}
	return string(data), nil
}
```

Check with `grep -n "func nullIfEmpty\|func (s \*sqlStore) exec\|func (s \*sqlStore) query(" GC/pkg/storage/*.go`: if `nullIfEmpty` does not exist, add it next to `marshalUsageBudgetFilters`:

```go
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
```

and confirm `s.exec` returns `(sql.Result, error)` and `s.query` returns `(*sqlx.Rows or *sql.Rows, error)`; both satisfy the code above. Add the `encoding/json` import if missing.

- [ ] **Step 10: Stub the other `Storage` implementations** so the module compiles. In `MockStorage` (`handlers_test.go`) add a map-backed implementation (handlers tests in Task 3 rely on it):

```go
// in the MockStorage struct:
	usageBudgets map[string]*models.UsageBudget
// in NewMockStorage():
	usageBudgets: make(map[string]*models.UsageBudget),

func (m *MockStorage) SaveUsageBudget(b *models.UsageBudget) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	if _, exists := m.usageBudgets[b.Handle]; exists {
		return fmt.Errorf("%w: usage budget already exists", storage.ErrConflict)
	}
	copy := *b
	m.usageBudgets[b.Handle] = &copy
	return nil
}

func (m *MockStorage) GetUsageBudgetByHandle(handle string) (*models.UsageBudget, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	b, ok := m.usageBudgets[handle]
	if !ok {
		return nil, fmt.Errorf("%w: usage budget %s", storage.ErrNotFound, handle)
	}
	copy := *b
	return &copy, nil
}

func (m *MockStorage) ListUsageBudgets() ([]*models.UsageBudget, error) {
	out := make([]*models.UsageBudget, 0, len(m.usageBudgets))
	for _, b := range m.usageBudgets {
		copy := *b
		out = append(out, &copy)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Handle < out[j].Handle })
	return out, nil
}

func (m *MockStorage) UpdateUsageBudget(b *models.UsageBudget) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	if _, ok := m.usageBudgets[b.Handle]; !ok {
		return fmt.Errorf("%w: usage budget %s", storage.ErrNotFound, b.Handle)
	}
	copy := *b
	m.usageBudgets[b.Handle] = &copy
	return nil
}

func (m *MockStorage) DeleteUsageBudget(handle string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	if _, ok := m.usageBudgets[handle]; !ok {
		return fmt.Errorf("%w: usage budget %s", storage.ErrNotFound, handle)
	}
	delete(m.usageBudgets, handle)
	return nil
}
```

For the other five fakes (`testMockDB`, `recordingSubscriptionDB`, `minimalStorage`, `mockStorageForDeletion`, subscriptionxds `MockStorage`) add inert stubs, e.g.:

```go
func (m *testMockDB) SaveUsageBudget(*models.UsageBudget) error { return nil }
func (m *testMockDB) GetUsageBudgetByHandle(string) (*models.UsageBudget, error) { return nil, storage.ErrNotFound }
func (m *testMockDB) ListUsageBudgets() ([]*models.UsageBudget, error) { return nil, nil }
func (m *testMockDB) UpdateUsageBudget(*models.UsageBudget) error { return nil }
func (m *testMockDB) DeleteUsageBudget(string) error { return nil }
```

(use each file's receiver name and its existing import alias for `storage`/`models`; a fake that embeds `storage.Storage` needs nothing). Find any fake this list missed with `cd GC && go vet ./... 2>&1 | grep "does not implement"`.

- [ ] **Step 11: Run storage and module tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/storage/ -run 'UsageBudget|TestSQLiteStorage|Schema' -v && go build ./... && go vet ./...`
Expected: PASS (including `schema_consistency_test.go`, which compares tables/columns across the three dialect files); build and vet clean.

- [ ] **Step 12: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/models/usage_budget*.go gateway/gateway-controller/pkg/storage gateway/gateway-controller/pkg/api/handlers/handlers_test.go gateway/gateway-controller/pkg/utils gateway/gateway-controller/pkg/secrets/service_test.go gateway/gateway-controller/pkg/controlplane/api_deleted_test.go gateway/gateway-controller/pkg/subscriptionxds/subscription_snapshot_test.go
git -C AP commit -m "gateway-controller: add usage_budgets table, model and storage"
```

---

### Task 3: `/usage-budgets` management API

**Files:**
- Modify: `GC/api/management-openapi.yaml` (paths after `/subscription-plans/{planId}` ~L675; schemas after `SubscriptionPlanListResponse` ~L4137)
- Regenerate: `GC/pkg/api/management/generated.go` (committed)
- Create: `GC/pkg/api/handlers/usage_budget_handler.go`, `GC/pkg/api/handlers/usage_budget_handler_test.go`
- Modify: `GC/cmd/controller/main.go` (`relativeRoles` in `generateAuthConfig()`, after the subscription plan block ~L1036), `GC/cmd/controller/main_test.go` (route-coverage test)

**Interfaces:**
- Consumes: Task 2 `models.UsageBudget`, `NormalizeUsageBudget`, `ValidateUsageBudget`, storage methods.
- Produces: generated `api.UsageBudget`, `api.UsageBudgetWindow`, `api.UsageBudgetFilters`, `api.UsageBudgetListResponse`; `APIServer` methods `CreateUsageBudget(w, r)`, `ListUsageBudgets(w, r)`, `GetUsageBudget(w, r, budgetId string)`, `UpdateUsageBudget(w, r, budgetId string)`, `DeleteUsageBudget(w, r, budgetId string)`.

- [ ] **Step 1: Add the OpenAPI paths and schemas.** Paths:

```yaml
  /usage-budgets:
    post:
      summary: Create a usage budget
      description: Creates a token or cost budget for one gateway layer. Takes effect on the next usage poll.
      operationId: createUsageBudget
      x-basicauth-roles: [admin]
      tags: [Usage Budgets]
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: '#/components/schemas/UsageBudget' }
          application/yaml:
            schema: { $ref: '#/components/schemas/UsageBudget' }
      responses:
        '201':
          description: Created
          content:
            application/json:
              schema: { $ref: '#/components/schemas/UsageBudget' }
        '400': { description: Invalid budget, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
        '409': { description: A budget with this id exists, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
        '500': { description: Internal error, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
    get:
      summary: List usage budgets
      operationId: listUsageBudgets
      x-basicauth-roles: [admin]
      tags: [Usage Budgets]
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema: { $ref: '#/components/schemas/UsageBudgetListResponse' }
        '500': { description: Internal error, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
  /usage-budgets/{budgetId}:
    parameters:
      - name: budgetId
        in: path
        required: true
        schema: { type: string }
        description: The budget id (the `id` field of the budget).
    get:
      summary: Get a usage budget
      operationId: getUsageBudget
      x-basicauth-roles: [admin]
      tags: [Usage Budgets]
      responses:
        '200': { description: OK, content: { application/json: { schema: { $ref: '#/components/schemas/UsageBudget' } } } }
        '404': { description: Not found, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
        '500': { description: Internal error, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
    put:
      summary: Replace a usage budget
      description: Replaces every field of the budget. The body id, when present, must equal the path id.
      operationId: updateUsageBudget
      x-basicauth-roles: [admin]
      tags: [Usage Budgets]
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: '#/components/schemas/UsageBudget' }
          application/yaml:
            schema: { $ref: '#/components/schemas/UsageBudget' }
      responses:
        '200': { description: OK, content: { application/json: { schema: { $ref: '#/components/schemas/UsageBudget' } } } }
        '400': { description: Invalid budget, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
        '404': { description: Not found, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
        '500': { description: Internal error, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
    delete:
      summary: Delete a usage budget
      description: Anything the budget blocked is unblocked on the next usage poll.
      operationId: deleteUsageBudget
      x-basicauth-roles: [admin]
      tags: [Usage Budgets]
      responses:
        '204': { description: Deleted }
        '404': { description: Not found, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
        '500': { description: Internal error, content: { application/json: { schema: { $ref: '#/components/schemas/ErrorResponse' } } } }
```

Schemas:

```yaml
    UsageBudget:
      type: object
      required: [scope, metric, limit, window]
      properties:
        id:
          type: string
          description: Budget id, unique per gateway. Required on create; optional on replace (defaults to the path id).
          pattern: '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'
          example: project-a-monthly
        scope:
          type: string
          enum: [user, application, project, api, customer, plan]
          description: The layer whose IDs are counted and blocked.
        mode:
          type: string
          enum: [each, total]
          default: each
          description: each gives every entity in the scope its own budget; total gives one budget to `target`.
        target:
          type: string
          maxLength: 255
          description: The entity ID the budget applies to. Required when mode is total.
        metric:
          type: string
          enum: [tokens, cost]
          description: tokens is prompt plus completion tokens; cost is the LLM cost in USD.
        limit:
          type: number
          format: double
          minimum: 0
          exclusiveMinimum: true
        window: { $ref: '#/components/schemas/UsageBudgetWindow' }
        filters: { $ref: '#/components/schemas/UsageBudgetFilters' }
        message:
          type: string
          maxLength: 1024
          description: Text for the 429 response body.
        createdAt: { type: string, format: date-time, readOnly: true }
        updatedAt: { type: string, format: date-time, readOnly: true }
    UsageBudgetWindow:
      type: object
      required: [type]
      properties:
        type: { type: string, enum: [calendar, rolling] }
        unit:
          type: string
          enum: [day, week, month]
          description: Calendar windows only. Weeks start on Monday.
        duration:
          type: string
          example: 24h
          description: Rolling windows only. A Go duration between 1m and 2160h.
        timeZone:
          type: string
          default: UTC
          example: Asia/Colombo
          description: IANA time zone for calendar boundaries.
    UsageBudgetFilters:
      type: object
      description: Only matching usage counts toward the budget, and only matching requests are blocked. Each list is "any of".
      properties:
        api: { type: array, maxItems: 100, items: { type: string } }
        plan: { type: array, maxItems: 100, items: { type: string } }
        application: { type: array, maxItems: 100, items: { type: string } }
        project: { type: array, maxItems: 100, items: { type: string } }
    UsageBudgetListResponse:
      type: object
      required: [usageBudgets, count]
      properties:
        usageBudgets:
          type: array
          items: { $ref: '#/components/schemas/UsageBudget' }
        count: { type: integer }
```

- [ ] **Step 2: Regenerate and confirm names**

Run: `cd AP/gateway/gateway-controller && make generate-server-code && grep -n "type UsageBudget struct\|type UsageBudgetWindow struct\|type UsageBudgetFilters struct\|UsageBudgetScope\b\|UsageBudget(w http.ResponseWriter" pkg/api/management/generated.go`
Expected: the four types and five `ServerInterface` methods exist. The handler code below assumes oapi-codegen's usual naming: `Id *string`, `Scope UsageBudgetScope`, `Mode *UsageBudgetMode`, `Target *string`, `Metric UsageBudgetMetric`, `Limit float64`, `Window UsageBudgetWindow{Type UsageBudgetWindowType; Unit *UsageBudgetWindowUnit; Duration *string; TimeZone *string}`, `Filters *UsageBudgetFilters{Api, Plan, Application, Project *[]string}`, `Message *string`, `CreatedAt, UpdatedAt *time.Time`. If a generated name differs, use the generated one in the handler; do not edit `generated.go` by hand. `go build ./...` now fails with "*APIServer does not implement ServerInterface" — expected until Step 5.

- [ ] **Step 3: Write the failing handler tests** — `usage_budget_handler_test.go` (package `handlers`; reuses `createTestAPIServerWithDB`, `NewMockStorage`, `createTestContextWithHeader` from `handlers_test.go`):

```go
package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/wso2/api-platform/gateway/gateway-controller/pkg/api/management"
)

const budgetJSON = `{"id":"app-weekly","scope":"application","metric":"tokens","limit":5000000,
  "window":{"type":"calendar","unit":"week","timeZone":"Asia/Colombo"},
  "filters":{"api":["gpt4o-proxy"]},"message":"Weekly budget used."}`

func TestCreateAndGetUsageBudget(t *testing.T) {
	db := NewMockStorage()
	server := createTestAPIServerWithDB(db)

	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var created api.UsageBudget
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(t, "app-weekly", *created.Id)
	assert.Equal(t, "each", string(*created.Mode))
	assert.NotNil(t, created.CreatedAt)

	stored, err := db.GetUsageBudgetByHandle("app-weekly")
	require.NoError(t, err)
	assert.Equal(t, "Asia/Colombo", stored.TimeZone)
	assert.Equal(t, []string{"gpt4o-proxy"}, stored.Filters.APIs)
	assert.NotEmpty(t, stored.UUID)

	w, r = createTestContextWithHeader(http.MethodGet, "/usage-budgets/app-weekly", nil, nil)
	server.GetUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCreateUsageBudgetAcceptsYAML(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	body := "id: proj-total\nscope: project\nmode: total\ntarget: proj-7f3a\nmetric: cost\nlimit: 25.5\nwindow:\n  type: rolling\n  duration: 24h\n"
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(body), map[string]string{"Content-Type": "application/yaml"})
	server.CreateUsageBudget(w, r)
	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
}

func TestCreateUsageBudgetValidation(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	for name, body := range map[string]string{
		"malformed":         `{`,
		"missing id":        `{"scope":"user","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}`,
		"total no target":   `{"id":"x","scope":"project","mode":"total","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}`,
		"zero limit":        `{"id":"x","scope":"user","metric":"tokens","limit":0,"window":{"type":"calendar","unit":"day"}}`,
		"bad tz":            `{"id":"x","scope":"user","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day","timeZone":"Nowhere/X"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(body), map[string]string{"Content-Type": "application/json"})
			server.CreateUsageBudget(w, r)
			assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		})
	}
}

func TestCreateUsageBudgetConflict(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	for _, want := range []int{http.StatusCreated, http.StatusConflict} {
		w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
		server.CreateUsageBudget(w, r)
		assert.Equal(t, want, w.Code)
	}
}

func TestUpdateAndDeleteUsageBudget(t *testing.T) {
	db := NewMockStorage()
	server := createTestAPIServerWithDB(db)
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)
	require.Equal(t, http.StatusCreated, w.Code)

	replace := `{"scope":"application","metric":"cost","limit":12.5,"window":{"type":"calendar","unit":"month"}}`
	w, r = createTestContextWithHeader(http.MethodPut, "/usage-budgets/app-weekly", []byte(replace), map[string]string{"Content-Type": "application/json"})
	server.UpdateUsageBudget(w, r, "app-weekly")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	stored, _ := db.GetUsageBudgetByHandle("app-weekly")
	assert.Equal(t, "cost", stored.Metric)
	assert.True(t, stored.Filters.IsEmpty(), "PUT replaces the whole budget")

	mismatch := `{"id":"other","scope":"user","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}`
	w, r = createTestContextWithHeader(http.MethodPut, "/usage-budgets/app-weekly", []byte(mismatch), map[string]string{"Content-Type": "application/json"})
	server.UpdateUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	w, r = createTestContextWithHeader(http.MethodPut, "/usage-budgets/missing", []byte(replace), map[string]string{"Content-Type": "application/json"})
	server.UpdateUsageBudget(w, r, "missing")
	assert.Equal(t, http.StatusNotFound, w.Code)

	w, r = createTestContextWithHeader(http.MethodDelete, "/usage-budgets/app-weekly", nil, nil)
	server.DeleteUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusNoContent, w.Code)
	w, r = createTestContextWithHeader(http.MethodDelete, "/usage-budgets/app-weekly", nil, nil)
	server.DeleteUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestListUsageBudgets(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)

	w, r = createTestContextWithHeader(http.MethodGet, "/usage-budgets", nil, nil)
	server.ListUsageBudgets(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	var list api.UsageBudgetListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	assert.Equal(t, 1, list.Count)
	assert.Equal(t, "app-weekly", *list.UsageBudgets[0].Id)
}
```

- [ ] **Step 4: Run to verify they fail**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/api/handlers/ -run UsageBudget -v`
Expected: FAIL to compile — `server.CreateUsageBudget undefined` / `*APIServer does not implement`.

- [ ] **Step 5: Implement the handler** — `usage_budget_handler.go` (Apache header; imports `log/slog`, `net/http`, `github.com/google/uuid`, `httputil "github.com/wso2/api-platform/httpkit/httputil"`, the handlers package's existing `middleware`, `handlerkit`, `api`, `models`, `storage` imports — copy the exact import paths from `subscription_plan_handler.go`):

```go
// CreateUsageBudget implements ServerInterface.CreateUsageBudget (POST /usage-budgets).
func (s *APIServer) CreateUsageBudget(w http.ResponseWriter, r *http.Request) {
	log := s.usageBudgetLogger(r)
	var req api.UsageBudget
	if err := s.bindRequestBody(r, &req); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Id == nil || *req.Id == "" {
		writeUsageBudgetError(w, http.StatusBadRequest, "id is required")
		return
	}
	b := usageBudgetFromAPI(req, *req.Id)
	b.UUID = uuid.New().String()
	b.CreatedBy = s.usageBudgetActor(r)
	b.UpdatedBy = b.CreatedBy
	models.NormalizeUsageBudget(b)
	if err := models.ValidateUsageBudget(b); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.SaveUsageBudget(b); err != nil {
		if storage.IsConflictError(err) {
			writeUsageBudgetError(w, http.StatusConflict, "A usage budget with this id already exists")
			return
		}
		log.Error("Failed to save usage budget", slog.String("budget_id", b.Handle), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to save usage budget")
		return
	}
	log.Info("Usage budget created", slog.String("budget_id", b.Handle))
	httputil.WriteJSON(w, http.StatusCreated, usageBudgetToAPI(b))
}

// ListUsageBudgets implements ServerInterface.ListUsageBudgets (GET /usage-budgets).
func (s *APIServer) ListUsageBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := s.db.ListUsageBudgets()
	if err != nil {
		s.usageBudgetLogger(r).Error("Failed to list usage budgets", slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to list usage budgets")
		return
	}
	items := make([]api.UsageBudget, 0, len(budgets))
	for _, b := range budgets {
		items = append(items, usageBudgetToAPI(b))
	}
	httputil.WriteJSON(w, http.StatusOK, api.UsageBudgetListResponse{UsageBudgets: items, Count: len(items)})
}

// GetUsageBudget implements ServerInterface.GetUsageBudget (GET /usage-budgets/{budgetId}).
func (s *APIServer) GetUsageBudget(w http.ResponseWriter, r *http.Request, budgetId string) {
	b, err := s.db.GetUsageBudgetByHandle(budgetId)
	if err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		s.usageBudgetLogger(r).Error("Failed to get usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to get usage budget")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, usageBudgetToAPI(b))
}

// UpdateUsageBudget implements ServerInterface.UpdateUsageBudget (PUT /usage-budgets/{budgetId}).
// It replaces every mutable field; omitted optional fields are cleared.
func (s *APIServer) UpdateUsageBudget(w http.ResponseWriter, r *http.Request, budgetId string) {
	log := s.usageBudgetLogger(r)
	existing, err := s.db.GetUsageBudgetByHandle(budgetId)
	if err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		log.Error("Failed to get usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to update usage budget")
		return
	}
	var req api.UsageBudget
	if err := s.bindRequestBody(r, &req); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Id != nil && *req.Id != "" && *req.Id != budgetId {
		writeUsageBudgetError(w, http.StatusBadRequest, "id in the body must match the path")
		return
	}
	b := usageBudgetFromAPI(req, budgetId)
	b.UUID, b.CreatedBy, b.CreatedAt = existing.UUID, existing.CreatedBy, existing.CreatedAt
	b.UpdatedBy = s.usageBudgetActor(r)
	models.NormalizeUsageBudget(b)
	if err := models.ValidateUsageBudget(b); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.UpdateUsageBudget(b); err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		log.Error("Failed to update usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to update usage budget")
		return
	}
	log.Info("Usage budget updated", slog.String("budget_id", budgetId))
	httputil.WriteJSON(w, http.StatusOK, usageBudgetToAPI(b))
}

// DeleteUsageBudget implements ServerInterface.DeleteUsageBudget (DELETE /usage-budgets/{budgetId}).
func (s *APIServer) DeleteUsageBudget(w http.ResponseWriter, r *http.Request, budgetId string) {
	if err := s.db.DeleteUsageBudget(budgetId); err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		s.usageBudgetLogger(r).Error("Failed to delete usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to delete usage budget")
		return
	}
	s.usageBudgetLogger(r).Info("Usage budget deleted", slog.String("budget_id", budgetId))
	w.WriteHeader(http.StatusNoContent)
}

func (s *APIServer) usageBudgetLogger(r *http.Request) *slog.Logger {
	log := middleware.GetLogger(r, s.logger)
	if correlationID := middleware.GetCorrelationID(r); correlationID != "" {
		log = log.With(slog.String("correlation_id", correlationID))
	}
	return log
}

// usageBudgetActor returns the authenticated user for the audit columns, or
// "" when the request carries no auth context (unit tests, auth disabled).
func (s *APIServer) usageBudgetActor(r *http.Request) string {
	if user, ok := authenticators.GetAuthContext(r); ok && user != nil {
		return user.UserID
	}
	return ""
}

func writeUsageBudgetError(w http.ResponseWriter, status int, message string) {
	httputil.WriteJSON(w, status, api.ErrorResponse{Status: "error", Message: message})
}

func usageBudgetFromAPI(req api.UsageBudget, handle string) *models.UsageBudget {
	b := &models.UsageBudget{
		Handle:     handle,
		Scope:      string(req.Scope),
		Metric:     string(req.Metric),
		Limit:      req.Limit,
		WindowType: string(req.Window.Type),
	}
	if req.Mode != nil {
		b.Mode = string(*req.Mode)
	}
	if req.Target != nil {
		b.Target = *req.Target
	}
	if req.Window.Unit != nil {
		b.WindowUnit = string(*req.Window.Unit)
	}
	if req.Window.Duration != nil {
		b.WindowDuration = *req.Window.Duration
	}
	if req.Window.TimeZone != nil {
		b.TimeZone = *req.Window.TimeZone
	}
	if req.Message != nil {
		b.Message = *req.Message
	}
	if f := req.Filters; f != nil {
		b.Filters = models.UsageBudgetFilters{
			APIs: derefStrings(f.Api), Plans: derefStrings(f.Plan),
			Applications: derefStrings(f.Application), Projects: derefStrings(f.Project),
		}
	}
	return b
}

func usageBudgetToAPI(b *models.UsageBudget) api.UsageBudget {
	mode := api.UsageBudgetMode(b.Mode)
	tz := b.TimeZone
	out := api.UsageBudget{
		Id:        &b.Handle,
		Scope:     api.UsageBudgetScope(b.Scope),
		Mode:      &mode,
		Metric:    api.UsageBudgetMetric(b.Metric),
		Limit:     b.Limit,
		Window:    api.UsageBudgetWindow{Type: api.UsageBudgetWindowType(b.WindowType), TimeZone: &tz},
		CreatedAt: &b.CreatedAt,
		UpdatedAt: &b.UpdatedAt,
	}
	if b.Target != "" {
		out.Target = &b.Target
	}
	if b.WindowUnit != "" {
		unit := api.UsageBudgetWindowUnit(b.WindowUnit)
		out.Window.Unit = &unit
	}
	if b.WindowDuration != "" {
		out.Window.Duration = &b.WindowDuration
	}
	if b.Message != "" {
		out.Message = &b.Message
	}
	if !b.Filters.IsEmpty() {
		out.Filters = &api.UsageBudgetFilters{
			Api: optionalStrings(b.Filters.APIs), Plan: optionalStrings(b.Filters.Plans),
			Application: optionalStrings(b.Filters.Applications), Project: optionalStrings(b.Filters.Projects),
		}
	}
	return out
}

func derefStrings(p *[]string) []string {
	if p == nil {
		return nil
	}
	return append([]string(nil), (*p)...)
}

func optionalStrings(s []string) *[]string {
	if len(s) == 0 {
		return nil
	}
	c := append([]string(nil), s...)
	return &c
}
```

Before writing `usageBudgetActor`, confirm the auth-context accessor: `grep -n "func GetAuthContext" -A3 AP/common/authenticators/*.go` and use its exact import path (the `UserID` field is on `common/models.AuthContext`). If `derefStrings`/`optionalStrings` names collide with existing helpers in the package (`grep -rn "func derefStrings\|func optionalStrings" GC/pkg/api/handlers`), reuse the existing ones instead.

- [ ] **Step 6: Run handler tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/api/handlers/ -run UsageBudget -v`
Expected: PASS.

- [ ] **Step 7: Authorization map + coverage test** — in `generateAuthConfig()` after the subscription plan block:

```go
		// Usage budget endpoints
		"POST /usage-budgets":              {"admin"},
		"GET /usage-budgets":               {"admin"},
		"GET /usage-budgets/{budgetId}":    {"admin"},
		"PUT /usage-budgets/{budgetId}":    {"admin"},
		"DELETE /usage-budgets/{budgetId}": {"admin"},
```

In `main_test.go`, copy the `"Every Agent management route has a role entry"` case (~L763–807) to a `"Every usage budget route requires admin"` case that asserts each of the 10 keys (5 prefixed with `/api/management/v1`, 5 unprefixed) maps exactly to `[]string{"admin"}`.

Run: `cd AP/gateway/gateway-controller && go test ./cmd/controller/ -run 'Auth|Role' -v && go build ./... && go vet ./...`
Expected: PASS, clean.

- [ ] **Step 8: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/api/management-openapi.yaml gateway/gateway-controller/pkg/api gateway/gateway-controller/cmd/controller
git -C AP commit -m "gateway-controller: add /usage-budgets management API"
```

---

### Task 4: Window computation

**Files:**
- Create: `GC/pkg/usagebudget/window.go`, `GC/pkg/usagebudget/window_test.go`

**Interfaces:**
- Consumes: `models.UsageBudget` (validated).
- Produces:

```go
type Window struct {
	Start   time.Time // inclusive, UTC
	End     time.Time // the query end ("now"), UTC, truncated to the second
	ResetAt time.Time // UTC start of the next calendar window; zero for rolling windows
}
func ComputeWindow(b *models.UsageBudget, now time.Time) (Window, error)
```

- [ ] **Step 1: Write the failing tests** — `window_test.go`:

```go
package usagebudget

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

func calendar(unit, tz string) *models.UsageBudget {
	return &models.UsageBudget{WindowType: models.UsageBudgetWindowCalendar, WindowUnit: unit, TimeZone: tz}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	require.NoError(t, err)
	return v
}

func TestCalendarWindows(t *testing.T) {
	cases := []struct {
		name, unit, tz, now, start, reset string
	}{
		{"utc day", "day", "UTC", "2026-10-07T09:06:39Z", "2026-10-07T00:00:00Z", "2026-10-08T00:00:00Z"},
		{"colombo day before local midnight", "day", "Asia/Colombo", "2026-10-07T18:00:00Z", "2026-10-06T18:30:00Z", "2026-10-07T18:30:00Z"},
		{"colombo day after local midnight", "day", "Asia/Colombo", "2026-10-07T18:45:00Z", "2026-10-07T18:30:00Z", "2026-10-08T18:30:00Z"},
		{"week starts monday (wednesday)", "week", "UTC", "2026-10-07T09:00:00Z", "2026-10-05T00:00:00Z", "2026-10-12T00:00:00Z"},
		{"week on sunday", "week", "UTC", "2026-10-11T23:59:59Z", "2026-10-05T00:00:00Z", "2026-10-12T00:00:00Z"},
		{"week on monday midnight", "week", "UTC", "2026-10-12T00:00:00Z", "2026-10-12T00:00:00Z", "2026-10-19T00:00:00Z"},
		{"colombo month", "month", "Asia/Colombo", "2026-10-07T09:00:00Z", "2026-09-30T18:30:00Z", "2026-10-31T18:30:00Z"},
		{"month rollover in december", "month", "UTC", "2026-12-31T23:00:00Z", "2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z"},
		{"dst day is 23h (new york spring forward)", "day", "America/New_York", "2026-03-08T12:00:00Z", "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, err := ComputeWindow(calendar(c.unit, c.tz), mustTime(t, c.now))
			require.NoError(t, err)
			assert.Equal(t, mustTime(t, c.start), w.Start)
			assert.Equal(t, mustTime(t, c.reset), w.ResetAt)
			assert.Equal(t, mustTime(t, c.now), w.End)
			assert.Equal(t, time.UTC, w.Start.Location())
		})
	}
}

func TestRollingWindow(t *testing.T) {
	b := &models.UsageBudget{WindowType: models.UsageBudgetWindowRolling, WindowDuration: "24h", TimeZone: "UTC"}
	now := mustTime(t, "2026-10-07T09:06:39Z").Add(250 * time.Millisecond)
	w, err := ComputeWindow(b, now)
	require.NoError(t, err)
	assert.Equal(t, mustTime(t, "2026-10-06T09:06:39Z"), w.Start)
	assert.Equal(t, mustTime(t, "2026-10-07T09:06:39Z"), w.End)
	assert.True(t, w.ResetAt.IsZero())
}

func TestComputeWindowErrors(t *testing.T) {
	_, err := ComputeWindow(&models.UsageBudget{WindowType: "sliding"}, time.Now())
	assert.Error(t, err)
	_, err = ComputeWindow(&models.UsageBudget{WindowType: models.UsageBudgetWindowRolling, WindowDuration: "x"}, time.Now())
	assert.Error(t, err)
	_, err = ComputeWindow(calendar("day", "Nowhere/X"), time.Now())
	assert.Error(t, err)
	_, err = ComputeWindow(calendar("year", "UTC"), time.Now())
	assert.Error(t, err)
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -run Window -v`
Expected: FAIL — package has no Go files / `undefined: ComputeWindow`.

- [ ] **Step 3: Implement** — `window.go` (Apache header):

```go
// Package usagebudget evaluates usage budgets against Moesif usage and
// publishes the over-budget set to the policy engines.
package usagebudget

import (
	"fmt"
	"time"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

// Window is the absolute time range a budget counts usage over. Moesif's
// relative ranges snap to the hour and ignore time zones, so every query is
// sent with these absolute UTC bounds.
type Window struct {
	Start   time.Time
	End     time.Time
	ResetAt time.Time
}

// ComputeWindow returns the window of b that contains now. Calendar windows
// follow b.TimeZone (weeks start on Monday); rolling windows end at now.
func ComputeWindow(b *models.UsageBudget, now time.Time) (Window, error) {
	end := now.UTC().Truncate(time.Second)
	switch b.WindowType {
	case models.UsageBudgetWindowRolling:
		d, err := time.ParseDuration(b.WindowDuration)
		if err != nil || d <= 0 {
			return Window{}, fmt.Errorf("invalid rolling window duration %q", b.WindowDuration)
		}
		return Window{Start: end.Add(-d), End: end}, nil
	case models.UsageBudgetWindowCalendar:
		loc, err := time.LoadLocation(b.TimeZone)
		if err != nil {
			return Window{}, fmt.Errorf("invalid time zone %q: %w", b.TimeZone, err)
		}
		local := now.In(loc)
		y, m, d := local.Date()
		var start, next time.Time
		switch b.WindowUnit {
		case models.UsageBudgetUnitDay:
			start = time.Date(y, m, d, 0, 0, 0, 0, loc)
			next = time.Date(y, m, d+1, 0, 0, 0, 0, loc)
		case models.UsageBudgetUnitWeek:
			sinceMonday := (int(local.Weekday()) + 6) % 7
			start = time.Date(y, m, d-sinceMonday, 0, 0, 0, 0, loc)
			next = time.Date(y, m, d-sinceMonday+7, 0, 0, 0, 0, loc)
		case models.UsageBudgetUnitMonth:
			start = time.Date(y, m, 1, 0, 0, 0, 0, loc)
			next = time.Date(y, m+1, 1, 0, 0, 0, 0, loc)
		default:
			return Window{}, fmt.Errorf("invalid calendar window unit %q", b.WindowUnit)
		}
		return Window{Start: start.UTC(), End: end, ResetAt: next.UTC()}, nil
	default:
		return Window{}, fmt.Errorf("invalid window type %q", b.WindowType)
	}
}
```

(`time.Date` normalises `d+1`, `d-sinceMonday` and `m+1` overflow, and uses the zone's offset at that local wall time, which is what makes DST days 23/25 h.)

- [ ] **Step 4: Run tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -run Window -v`
Expected: PASS.

- [ ] **Step 5: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/usagebudget/window*.go
git -C AP commit -m "gateway-controller: compute absolute UTC windows for usage budgets"
```

---

### Task 5: Moesif search client (composite aggregation with paging)

**Files:**
- Create: `GC/pkg/usagebudget/moesif.go`, `GC/pkg/usagebudget/moesif_test.go`

**Interfaces:**
- Produces:

```go
type UsageQuery struct {
	From, To time.Time
	Field    string              // Moesif field to group by, e.g. "metadata.applicationId.raw"
	Filters  map[string][]string // Moesif field -> allowed values; empty = no filter
}
func (q UsageQuery) Key() string // stable cache key for one cycle
type EntityUsage struct{ Tokens, Cost float64 }
type UsageSource interface {
	Usage(ctx context.Context, q UsageQuery) (map[string]EntityUsage, error)
}
func NewMoesifClient(baseURL, apiKey string, hc *http.Client, maxPages int, maxBytes int64) *MoesifClient // implements UsageSource
```

- [ ] **Step 1: Write the failing tests** — `moesif_test.go`:

```go
package usagebudget

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func bucket(id string, prompt, completion, cost float64) map[string]any {
	return map[string]any{"key": map[string]any{"id": id}, "doc_count": 1,
		"prompt": map[string]any{"value": prompt}, "completion": map[string]any{"value": completion},
		"cost": map[string]any{"value": cost}}
}

func searchResponse(afterKey any, buckets ...map[string]any) []byte {
	agg := map[string]any{"buckets": buckets}
	if afterKey != nil {
		agg["after_key"] = afterKey
	}
	b, _ := json.Marshal(map[string]any{"aggregations": map[string]any{"entities": agg}})
	return b
}

func testQuery() UsageQuery {
	return UsageQuery{
		From:    time.Date(2026, 9, 30, 18, 30, 0, 0, time.UTC),
		To:      time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC),
		Field:   "metadata.applicationId.raw",
		Filters: map[string][]string{"metadata.apiId.raw": {"gpt4o-proxy"}},
	}
}

func TestUsagePagesAndSums(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/search/~/search/events", r.URL.Path)
		assert.Equal(t, "2026-09-30T18:30:00Z", r.URL.Query().Get("from"))
		assert.Equal(t, "2026-10-07T09:00:00Z", r.URL.Query().Get("to"))
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		bodies = append(bodies, body)
		if len(bodies) == 1 {
			w.Write(searchResponse(map[string]any{"id": "app-2"}, bucket("app-1", 100, 50, 0.5), bucket("app-2", 10, 5, 0.01)))
			return
		}
		w.Write(searchResponse(nil, bucket("app-3", 1, 1, 0)))
	}))
	defer srv.Close()

	c := NewMoesifClient(srv.URL, "test-key", srv.Client(), 10, 1<<20)
	usage, err := c.Usage(context.Background(), testQuery())
	require.NoError(t, err)
	assert.Equal(t, map[string]EntityUsage{
		"app-1": {Tokens: 150, Cost: 0.5}, "app-2": {Tokens: 15, Cost: 0.01}, "app-3": {Tokens: 2},
	}, usage)

	require.Len(t, bodies, 2)
	composite := bodies[0]["aggs"].(map[string]any)["entities"].(map[string]any)["composite"].(map[string]any)
	assert.Nil(t, composite["after"])
	assert.EqualValues(t, 1000, composite["size"])
	second := bodies[1]["aggs"].(map[string]any)["entities"].(map[string]any)["composite"].(map[string]any)
	assert.Equal(t, map[string]any{"id": "app-2"}, second["after"])
	filter := bodies[0]["query"].(map[string]any)["bool"].(map[string]any)["filter"].([]any)
	assert.Equal(t, map[string]any{"terms": map[string]any{"metadata.apiId.raw": []any{"gpt4o-proxy"}}}, filter[0])
}

func TestUsageErrors(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"json":   func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "{not json") },
		"size":   func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, strings.Repeat(" ", 2048)) },
		"no aggregation": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"hits":{}}`) },
		"too many pages": func(w http.ResponseWriter, _ *http.Request) {
			w.Write(searchResponse(map[string]any{"id": "x"}, bucket("x", 1, 1, 0)))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			c := NewMoesifClient(srv.URL, "secret-key-value", srv.Client(), 3, 1024)
			_, err := c.Usage(context.Background(), testQuery())
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "secret-key-value")
		})
	}
}

func TestUsageSkipsEmptyKeys(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(searchResponse(nil, bucket("", 999, 0, 0), bucket("app-1", 1, 0, 0)))
	}))
	defer srv.Close()
	usage, err := NewMoesifClient(srv.URL, "k", srv.Client(), 3, 1<<20).Usage(context.Background(), testQuery())
	require.NoError(t, err)
	assert.Equal(t, map[string]EntityUsage{"app-1": {Tokens: 1}}, usage)
}

func TestQueryKeyIsStable(t *testing.T) {
	a := testQuery()
	a.Filters = map[string][]string{"b": {"2", "1"}, "a": {"x"}}
	b := testQuery()
	b.Filters = map[string][]string{"a": {"x"}, "b": {"1", "2"}}
	assert.Equal(t, a.Key(), b.Key())
	c := testQuery()
	c.Field = "user_id.raw"
	assert.NotEqual(t, a.Key(), c.Key())
	assert.NotEqual(t, testQuery().Key(), fmt.Sprint(testQuery().From))
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -run 'Usage|QueryKey' -v`
Expected: FAIL — `undefined: NewMoesifClient`.

- [ ] **Step 3: Implement** — `moesif.go`:

```go
package usagebudget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	compositePageSize     = 1000
	promptTokensField     = "metadata.aiTokenUsage.promptTokens"
	completionTokensField = "metadata.aiTokenUsage.completionTokens"
	costField             = "metadata.aiMetadata.llmCost"
	searchPath            = "/search/~/search/events"
)

// UsageQuery asks for the per-entity usage of one group-by field over one
// absolute window, restricted by optional term filters.
type UsageQuery struct {
	From, To time.Time
	Field    string
	Filters  map[string][]string
}

// Key identifies the query within one evaluation cycle, independent of map
// and slice ordering, so budgets sharing a window and filters share a query.
func (q UsageQuery) Key() string {
	fields := make([]string, 0, len(q.Filters))
	for f := range q.Filters {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s|%d|%d", q.Field, q.From.Unix(), q.To.Unix())
	for _, f := range fields {
		values := slices.Clone(q.Filters[f])
		sort.Strings(values)
		fmt.Fprintf(&sb, "|%s=%s", f, strings.Join(values, ","))
	}
	return sb.String()
}

// EntityUsage is the summed usage of one entity. Tokens is prompt plus
// completion tokens; Cost is the LLM cost in USD.
type EntityUsage struct {
	Tokens float64
	Cost   float64
}

// UsageSource returns per-entity usage for a query.
type UsageSource interface {
	Usage(ctx context.Context, q UsageQuery) (map[string]EntityUsage, error)
}

// MoesifClient reads usage from Moesif's management search API.
type MoesifClient struct {
	baseURL  string
	apiKey   string
	http     *http.Client
	maxPages int
	maxBytes int64
}

// NewMoesifClient builds a client. hc must already carry the per-request
// timeout and SSRF guard; maxBytes caps each response page.
func NewMoesifClient(baseURL, apiKey string, hc *http.Client, maxPages int, maxBytes int64) *MoesifClient {
	return &MoesifClient{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, http: hc, maxPages: maxPages, maxBytes: maxBytes}
}

type searchResult struct {
	Aggregations *struct {
		Entities *struct {
			AfterKey map[string]any `json:"after_key"`
			Buckets  []struct {
				Key struct {
					ID string `json:"id"`
				} `json:"key"`
				Prompt     struct{ Value float64 } `json:"prompt"`
				Completion struct{ Value float64 } `json:"completion"`
				Cost       struct{ Value float64 } `json:"cost"`
			} `json:"buckets"`
		} `json:"entities"`
	} `json:"aggregations"`
}

// Usage pages through a composite aggregation until Moesif returns no
// after_key. Any failed page fails the whole query, so a partially read
// layer never looks like low usage.
func (c *MoesifClient) Usage(ctx context.Context, q UsageQuery) (map[string]EntityUsage, error) {
	out := make(map[string]EntityUsage)
	var after map[string]any
	for page := 0; page < c.maxPages; page++ {
		res, err := c.searchPage(ctx, q, after)
		if err != nil {
			return nil, err
		}
		if res.Aggregations == nil || res.Aggregations.Entities == nil {
			return nil, errors.New("moesif search response has no entities aggregation")
		}
		agg := res.Aggregations.Entities
		for _, b := range agg.Buckets {
			if b.Key.ID == "" {
				continue
			}
			u := out[b.Key.ID]
			u.Tokens += b.Prompt.Value + b.Completion.Value
			u.Cost += b.Cost.Value
			out[b.Key.ID] = u
		}
		if len(agg.AfterKey) == 0 || len(agg.Buckets) == 0 {
			return out, nil
		}
		after = agg.AfterKey
	}
	return nil, fmt.Errorf("moesif search exceeded %d pages for %s", c.maxPages, q.Field)
}

func (c *MoesifClient) searchPage(ctx context.Context, q UsageQuery, after map[string]any) (*searchResult, error) {
	body, err := json.Marshal(searchBody(q, after))
	if err != nil {
		return nil, fmt.Errorf("encode moesif search: %w", err)
	}
	params := url.Values{}
	params.Set("from", q.From.UTC().Format(time.RFC3339))
	params.Set("to", q.To.UTC().Format(time.RFC3339))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+searchPath+"?"+params.Encode(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build moesif search request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("moesif search request failed: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read moesif search response: %w", err)
	}
	if int64(len(data)) > c.maxBytes {
		return nil, fmt.Errorf("moesif search response exceeds %d bytes", c.maxBytes)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("moesif search returned status %d", resp.StatusCode)
	}
	var res searchResult
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("decode moesif search response: %w", err)
	}
	return &res, nil
}

func searchBody(q UsageQuery, after map[string]any) map[string]any {
	fields := make([]string, 0, len(q.Filters))
	for f := range q.Filters {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	filters := make([]any, 0, len(fields))
	for _, f := range fields {
		filters = append(filters, map[string]any{"terms": map[string]any{f: q.Filters[f]}})
	}
	composite := map[string]any{
		"size":    compositePageSize,
		"sources": []any{map[string]any{"id": map[string]any{"terms": map[string]any{"field": q.Field}}}},
	}
	if after != nil {
		composite["after"] = after
	}
	sum := func(field string) map[string]any { return map[string]any{"sum": map[string]any{"field": field}} }
	return map[string]any{
		"size":  0,
		"query": map[string]any{"bool": map[string]any{"filter": filters}},
		"aggs": map[string]any{"entities": map[string]any{
			"composite": composite,
			"aggs": map[string]any{
				"prompt":     sum(promptTokensField),
				"completion": sum(completionTokensField),
				"cost":       sum(costField),
			},
		}},
	}
}
```

Note: the `"too many pages"` test case passes because the handler always returns an `after_key` with a non-empty bucket. The `"size"` case passes because 2048 bytes > `maxBytes` 1024. The error strings never include `c.apiKey`; a `*url.Error` from `Do` contains the URL, which carries only `from`/`to`.

- [ ] **Step 4: Run tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -v`
Expected: PASS.

- [ ] **Step 5: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/usagebudget/moesif*.go
git -C AP commit -m "gateway-controller: Moesif search client for usage budgets"
```

---

### Task 6: Evaluator

**Files:**
- Create: `GC/pkg/usagebudget/evaluator.go`, `GC/pkg/usagebudget/evaluator_test.go`

**Interfaces:**
- Consumes: `ComputeWindow` (Task 4), `UsageQuery`/`UsageSource`/`EntityUsage` (Task 5), `models.UsageBudget`.
- Produces:

```go
type Exceeded struct {
	BudgetID, Scope, EntityID, Metric, Message string
	Limit   float64
	ResetAt time.Time // zero for rolling windows
	Filters models.UsageBudgetFilters
}
func Evaluate(ctx context.Context, budgets []*models.UsageBudget, src UsageSource, now time.Time, logger *slog.Logger) ([]Exceeded, error)
```

- [ ] **Step 1: Write the failing tests** — `evaluator_test.go`:

```go
package usagebudget

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

type fakeSource struct {
	byField map[string]map[string]EntityUsage
	queries []UsageQuery
	err     error
}

func (f *fakeSource) Usage(_ context.Context, q UsageQuery) (map[string]EntityUsage, error) {
	f.queries = append(f.queries, q)
	if f.err != nil {
		return nil, f.err
	}
	return f.byField[q.Field], nil
}

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))
var evalNow = time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

func budget(handle, scope, metric string, limit float64) *models.UsageBudget {
	b := &models.UsageBudget{Handle: handle, Scope: scope, Mode: models.UsageBudgetModeEach, Metric: metric, Limit: limit,
		WindowType: models.UsageBudgetWindowCalendar, WindowUnit: models.UsageBudgetUnitMonth, TimeZone: "UTC"}
	return b
}

func TestEvaluateEachAndTotal(t *testing.T) {
	src := &fakeSource{byField: map[string]map[string]EntityUsage{
		"user_id.raw":             {"alice": {Tokens: 1200}, "bob": {Tokens: 999}, "anonymous": {Tokens: 1e9}},
		"metadata.projectId.raw":  {"proj-a": {Tokens: 100, Cost: 30}, "proj-b": {Cost: 99}},
	}}
	total := budget("proj-a-cost", models.UsageBudgetScopeProject, models.UsageBudgetMetricCost, 25)
	total.Mode, total.Target = models.UsageBudgetModeTotal, "proj-a"

	got, err := Evaluate(context.Background(), []*models.UsageBudget{
		budget("user-monthly", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1000), total,
	}, src, evalNow, discard)
	require.NoError(t, err)

	require.Len(t, got, 2)
	assert.Equal(t, Exceeded{BudgetID: "proj-a-cost", Scope: "project", EntityID: "proj-a", Metric: "cost",
		Limit: 25, ResetAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}, got[0])
	assert.Equal(t, "user-monthly", got[1].BudgetID)
	assert.Equal(t, "alice", got[1].EntityID) // bob is under; anonymous is never blocked
}

func TestEvaluateLimitIsInclusive(t *testing.T) {
	src := &fakeSource{byField: map[string]map[string]EntityUsage{"user_id.raw": {"alice": {Tokens: 1000}}}}
	got, err := Evaluate(context.Background(), []*models.UsageBudget{
		budget("b", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1000)}, src, evalNow, discard)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestEvaluateSharesQueriesAndAppliesFilters(t *testing.T) {
	src := &fakeSource{byField: map[string]map[string]EntityUsage{}}
	a := budget("a", models.UsageBudgetScopeApplication, models.UsageBudgetMetricTokens, 10)
	b := budget("b", models.UsageBudgetScopeApplication, models.UsageBudgetMetricCost, 10)
	c := budget("c", models.UsageBudgetScopeApplication, models.UsageBudgetMetricTokens, 10)
	c.Filters = models.UsageBudgetFilters{APIs: []string{"gpt4o-proxy"}, Plans: []string{"Free"}}

	_, err := Evaluate(context.Background(), []*models.UsageBudget{a, b, c}, src, evalNow, discard)
	require.NoError(t, err)
	require.Len(t, src.queries, 2, "a and b share one query; c has filters")
	assert.Equal(t, map[string][]string{"metadata.apiId.raw": {"gpt4o-proxy"}, "metadata.subscriptionPlanName.raw": {"Free"}}, src.queries[1].Filters)
	assert.Equal(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), src.queries[0].From)
}

func TestEvaluateFailsWholeCycleOnQueryError(t *testing.T) {
	_, err := Evaluate(context.Background(), []*models.UsageBudget{
		budget("a", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1)}, &fakeSource{err: errors.New("boom")}, evalNow, discard)
	assert.Error(t, err)
}

func TestEvaluateSkipsInvalidBudget(t *testing.T) {
	src := &fakeSource{byField: map[string]map[string]EntityUsage{"user_id.raw": {"alice": {Tokens: 5}}}}
	bad := budget("bad", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1)
	bad.TimeZone = "Nowhere/X"
	unknown := budget("unknown", "team", models.UsageBudgetMetricTokens, 1)
	got, err := Evaluate(context.Background(), []*models.UsageBudget{bad, unknown,
		budget("good", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1)}, src, evalNow, discard)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "good", got[0].BudgetID)
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -run Evaluate -v`
Expected: FAIL — `undefined: Evaluate`.

- [ ] **Step 3: Implement** — `evaluator.go`:

```go
package usagebudget

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

// anonymousUserID is what the analytics publisher sends as Moesif user_id
// for unauthenticated traffic. It is one bucket for every anonymous caller,
// so it is never treated as a user that can exhaust a budget.
const anonymousUserID = "anonymous"

// scopeFields maps a budget scope to the Moesif field usage is grouped by.
var scopeFields = map[string]string{
	models.UsageBudgetScopeUser:        "user_id.raw",
	models.UsageBudgetScopeApplication: "metadata.applicationId.raw",
	models.UsageBudgetScopeProject:     "metadata.projectId.raw",
	models.UsageBudgetScopeAPI:         "metadata.apiId.raw",
	models.UsageBudgetScopeCustomer:    "metadata.billingCustomerId.raw",
	models.UsageBudgetScopePlan:        "metadata.subscriptionPlanName.raw",
}

// Exceeded is one entity that has used up one budget.
type Exceeded struct {
	BudgetID string
	Scope    string
	EntityID string
	Metric   string
	Message  string
	Limit    float64
	ResetAt  time.Time
	Filters  models.UsageBudgetFilters
}

// Evaluate compares current usage with every budget. Budgets that cannot be
// evaluated (an invalid window or scope) are logged and skipped; a failed
// usage query fails the whole cycle so the caller keeps the previous state.
// The result is sorted by budget, scope and entity.
func Evaluate(ctx context.Context, budgets []*models.UsageBudget, src UsageSource, now time.Time, logger *slog.Logger) ([]Exceeded, error) {
	results := make(map[string]map[string]EntityUsage)
	out := []Exceeded{}
	for _, b := range budgets {
		field, ok := scopeFields[b.Scope]
		if !ok {
			logger.Warn("Skipping usage budget with unknown scope", slog.String("budget_id", b.Handle), slog.String("scope", b.Scope))
			continue
		}
		w, err := ComputeWindow(b, now)
		if err != nil {
			logger.Warn("Skipping usage budget with invalid window", slog.String("budget_id", b.Handle), slog.Any("error", err))
			continue
		}
		q := UsageQuery{From: w.Start, To: w.End, Field: field, Filters: filterFields(b.Filters)}
		usage, cached := results[q.Key()]
		if !cached {
			if usage, err = src.Usage(ctx, q); err != nil {
				return nil, err
			}
			results[q.Key()] = usage
		}
		check := func(entityID string, u EntityUsage) {
			used := u.Tokens
			if b.Metric == models.UsageBudgetMetricCost {
				used = u.Cost
			}
			if used >= b.Limit {
				out = append(out, Exceeded{BudgetID: b.Handle, Scope: b.Scope, EntityID: entityID, Metric: b.Metric,
					Message: b.Message, Limit: b.Limit, ResetAt: w.ResetAt, Filters: b.Filters})
			}
		}
		if b.Mode == models.UsageBudgetModeTotal {
			if u, ok := usage[b.Target]; ok {
				check(b.Target, u)
			}
			continue
		}
		for entityID, u := range usage {
			if entityID == "" || (b.Scope == models.UsageBudgetScopeUser && entityID == anonymousUserID) {
				continue
			}
			check(entityID, u)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BudgetID != out[j].BudgetID {
			return out[i].BudgetID < out[j].BudgetID
		}
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].EntityID < out[j].EntityID
	})
	return out, nil
}

func filterFields(f models.UsageBudgetFilters) map[string][]string {
	out := map[string][]string{}
	add := func(scope string, values []string) {
		if len(values) > 0 {
			out[scopeFields[scope]] = values
		}
	}
	add(models.UsageBudgetScopeAPI, f.APIs)
	add(models.UsageBudgetScopePlan, f.Plans)
	add(models.UsageBudgetScopeApplication, f.Applications)
	add(models.UsageBudgetScopeProject, f.Projects)
	return out
}
```

- [ ] **Step 4: Run tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -v`
Expected: PASS.

- [ ] **Step 5: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/usagebudget/evaluator*.go
git -C AP commit -m "gateway-controller: evaluate usage budgets against Moesif usage"
```

---

### Task 7: State resource and poller

**Files:**
- Create: `GC/pkg/usagebudget/state.go`, `GC/pkg/usagebudget/poller.go`, `GC/pkg/usagebudget/poller_test.go`

**Interfaces:**
- Consumes: `Evaluate`, `Exceeded`, `UsageSource` (Tasks 5–6); `storage.LazyResource` (`GC/pkg/storage/lazy_resource_store.go`); `ListUsageBudgets()` (Task 2).
- Produces:

```go
const LazyResourceTypeUsageBudgetState = "UsageBudgetState"
const StateResourceID = "current"
func BuildStateResource(entries []Exceeded, generatedAt time.Time) (*storage.LazyResource, string) // resource, version

type BudgetLister interface{ ListUsageBudgets() ([]*models.UsageBudget, error) }
type StatePublisher interface {
	StoreResource(resource *storage.LazyResource, correlationID string) error
}
type PollerConfig struct {
	Interval, CycleTimeout, MaxStaleness time.Duration
	OnStale         string // "keep_last" | "allow_all"
	MaxStateEntries int
}
func NewPoller(cfg PollerConfig, budgets BudgetLister, source UsageSource, publisher StatePublisher, logger *slog.Logger) *Poller
func (p *Poller) Start(parent context.Context)
func (p *Poller) Stop()
```

Lazy resource shape (the policy in Task 9 parses exactly this):

```json
{"version": "<16 hex chars>", "generatedAt": "2026-10-07T09:00:00Z",
 "entries": [{"budgetId": "...", "scope": "user", "entityId": "alice", "metric": "tokens",
              "limit": 1000, "resetAt": "2026-11-01T00:00:00Z", "message": "...",
              "filters": {"api": ["..."], "plan": ["..."], "application": ["..."], "project": ["..."]}}]}
```

`resetAt`, `message` and `filters` are omitted when empty. `version` hashes the entries only, so an unchanged set is never re-pushed.

- [ ] **Step 1: Write the failing tests** — `poller_test.go`:

```go
package usagebudget

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/storage"
)

type fakeLister struct {
	budgets []*models.UsageBudget
	err     error
}

func (f *fakeLister) ListUsageBudgets() ([]*models.UsageBudget, error) { return f.budgets, f.err }

type fakePublisher struct {
	mu        sync.Mutex
	published []*storage.LazyResource
}

func (f *fakePublisher) StoreResource(r *storage.LazyResource, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.published = append(f.published, r)
	return nil
}

func (f *fakePublisher) entries(i int) []any { return f.published[i].Resource["entries"].([]any) }

func newTestPoller(lister BudgetLister, src UsageSource, pub StatePublisher, onStale string) *Poller {
	p := NewPoller(PollerConfig{Interval: time.Minute, CycleTimeout: 10 * time.Second, MaxStaleness: 5 * time.Minute,
		OnStale: onStale, MaxStateEntries: 100}, lister, src, pub, discard)
	p.now = func() time.Time { return evalNow }
	p.startedAt = evalNow
	return p
}

func overBudgetSource() *fakeSource {
	return &fakeSource{byField: map[string]map[string]EntityUsage{"user_id.raw": {"alice": {Tokens: 5000}}}}
}

func TestPollerPublishesOnlyOnChange(t *testing.T) {
	lister := &fakeLister{budgets: []*models.UsageBudget{budget("b", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1000)}}
	pub := &fakePublisher{}
	p := newTestPoller(lister, overBudgetSource(), pub, OnStaleKeepLast)

	p.cycle(context.Background())
	p.cycle(context.Background())
	require.Len(t, pub.published, 1)
	res := pub.published[0]
	assert.Equal(t, LazyResourceTypeUsageBudgetState, res.ResourceType)
	assert.Equal(t, StateResourceID, res.ID)
	entry := pub.entries(0)[0].(map[string]any)
	assert.Equal(t, "alice", entry["entityId"])
	assert.Equal(t, "2026-11-01T00:00:00Z", entry["resetAt"])

	lister.budgets = nil // budget deleted -> empty set published
	p.cycle(context.Background())
	require.Len(t, pub.published, 2)
	assert.Empty(t, pub.entries(1))
}

func TestFailureKeepsLastState(t *testing.T) {
	lister := &fakeLister{budgets: []*models.UsageBudget{budget("b", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1000)}}
	src := overBudgetSource()
	pub := &fakePublisher{}
	p := newTestPoller(lister, src, pub, OnStaleKeepLast)
	p.cycle(context.Background())
	require.Len(t, pub.published, 1)

	src.err = errors.New("moesif down")
	p.now = func() time.Time { return evalNow.Add(time.Hour) } // far past max staleness
	p.cycle(context.Background())
	lister.err = errors.New("db down")
	p.cycle(context.Background())
	assert.Len(t, pub.published, 1, "keep_last never clears the set")
}

func TestAllowAllAfterStaleness(t *testing.T) {
	lister := &fakeLister{budgets: []*models.UsageBudget{budget("b", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1000)}}
	src := overBudgetSource()
	pub := &fakePublisher{}
	p := newTestPoller(lister, src, pub, OnStaleAllowAll)
	p.cycle(context.Background())

	src.err = errors.New("moesif down")
	p.now = func() time.Time { return evalNow.Add(4 * time.Minute) }
	p.cycle(context.Background())
	require.Len(t, pub.published, 1, "still within max staleness")

	p.now = func() time.Time { return evalNow.Add(6 * time.Minute) }
	p.cycle(context.Background())
	require.Len(t, pub.published, 2)
	assert.Empty(t, pub.entries(1))
}

func TestStateTruncatedToMaxEntries(t *testing.T) {
	usage := map[string]EntityUsage{}
	for _, id := range []string{"u1", "u2", "u3"} {
		usage[id] = EntityUsage{Tokens: 10}
	}
	pub := &fakePublisher{}
	p := newTestPoller(&fakeLister{budgets: []*models.UsageBudget{budget("b", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1)}},
		&fakeSource{byField: map[string]map[string]EntityUsage{"user_id.raw": usage}}, pub, OnStaleKeepLast)
	p.cfg.MaxStateEntries = 2
	p.cycle(context.Background())
	assert.Len(t, pub.entries(0), 2)
}

type panicSource struct{}

func (panicSource) Usage(context.Context, UsageQuery) (map[string]EntityUsage, error) { panic("bad data") }

func TestCyclePanicIsRecovered(t *testing.T) {
	p := newTestPoller(&fakeLister{budgets: []*models.UsageBudget{budget("b", models.UsageBudgetScopeUser, models.UsageBudgetMetricTokens, 1)}},
		panicSource{}, &fakePublisher{}, OnStaleKeepLast)
	assert.NotPanics(t, func() { p.cycle(context.Background()) })
}

func TestStartStop(t *testing.T) {
	p := newTestPoller(&fakeLister{}, &fakeSource{}, &fakePublisher{}, OnStaleKeepLast)
	p.Start(context.Background())
	done := make(chan struct{})
	go func() { p.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not return")
	}
}

func TestNextDelayJitterBounds(t *testing.T) {
	for i := 0; i < 200; i++ {
		first := nextDelay(time.Minute, true)
		assert.True(t, first >= 0 && first < 30*time.Second, first)
		later := nextDelay(time.Minute, false)
		assert.True(t, later >= time.Minute && later < 90*time.Second, later)
	}
}

func TestBuildStateResourceVersionIgnoresGeneratedAt(t *testing.T) {
	entries := []Exceeded{{BudgetID: "b", Scope: "user", EntityID: "alice", Metric: "tokens", Limit: 1,
		Filters: models.UsageBudgetFilters{APIs: []string{"x"}}}}
	r1, v1 := BuildStateResource(entries, evalNow)
	_, v2 := BuildStateResource(entries, evalNow.Add(time.Hour))
	assert.Equal(t, v1, v2)
	assert.Len(t, v1, 16)
	e := r1.Resource["entries"].([]any)[0].(map[string]any)
	assert.Equal(t, map[string]any{"api": []string{"x"}}, e["filters"])
	assert.NotContains(t, e, "resetAt")
	_, v3 := BuildStateResource(nil, evalNow)
	assert.NotEqual(t, v1, v3)
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/usagebudget/ -run 'Poller|Failure|AllowAll|Truncated|Panic|StartStop|Jitter|BuildState' -v`
Expected: FAIL — `undefined: NewPoller`.

- [ ] **Step 3: Implement `state.go`:**

```go
package usagebudget

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/storage"
)

const (
	// LazyResourceTypeUsageBudgetState is the lazy resource type the
	// usage-budget policy reads.
	LazyResourceTypeUsageBudgetState = "UsageBudgetState"
	// StateResourceID is the single resource that carries the whole
	// over-budget set: every lazy-resource write re-sends the full lazy
	// state, so one resource per entity would mean one push per entity.
	StateResourceID = "current"
)

// BuildStateResource converts the over-budget set into the lazy resource the
// policy reads. The returned version depends only on the entries.
func BuildStateResource(entries []Exceeded, generatedAt time.Time) (*storage.LazyResource, string) {
	items := make([]any, 0, len(entries))
	for _, e := range entries {
		item := map[string]any{
			"budgetId": e.BudgetID, "scope": e.Scope, "entityId": e.EntityID,
			"metric": e.Metric, "limit": e.Limit,
		}
		if !e.ResetAt.IsZero() {
			item["resetAt"] = e.ResetAt.UTC().Format(time.RFC3339)
		}
		if e.Message != "" {
			item["message"] = e.Message
		}
		if f := filtersMap(e.Filters); len(f) > 0 {
			item["filters"] = f
		}
		items = append(items, item)
	}
	canonical, _ := json.Marshal(items) // map keys marshal sorted; values are plain JSON types
	sum := sha256.Sum256(canonical)
	version := hex.EncodeToString(sum[:8])
	return &storage.LazyResource{
		ID:           StateResourceID,
		ResourceType: LazyResourceTypeUsageBudgetState,
		Resource: map[string]interface{}{
			"version":     version,
			"generatedAt": generatedAt.UTC().Format(time.RFC3339),
			"entries":     items,
		},
	}, version
}

func filtersMap(f models.UsageBudgetFilters) map[string]any {
	out := map[string]any{}
	if len(f.APIs) > 0 {
		out["api"] = f.APIs
	}
	if len(f.Plans) > 0 {
		out["plan"] = f.Plans
	}
	if len(f.Applications) > 0 {
		out["application"] = f.Applications
	}
	if len(f.Projects) > 0 {
		out["project"] = f.Projects
	}
	return out
}
```

- [ ] **Step 4: Implement `poller.go`:**

```go
package usagebudget

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/storage"
)

const (
	OnStaleKeepLast = "keep_last"
	OnStaleAllowAll = "allow_all"
)

// BudgetLister lists the configured budgets (storage.Storage satisfies it).
type BudgetLister interface {
	ListUsageBudgets() ([]*models.UsageBudget, error)
}

// StatePublisher stores a lazy resource and pushes it to the policy engines
// (lazyresourcexds.LazyResourceStateManager satisfies it).
type StatePublisher interface {
	StoreResource(resource *storage.LazyResource, correlationID string) error
}

// PollerConfig holds the poller's timing and failure settings.
type PollerConfig struct {
	Interval        time.Duration
	CycleTimeout    time.Duration
	MaxStaleness    time.Duration
	OnStale         string
	MaxStateEntries int
}

// Poller periodically evaluates every budget and publishes the over-budget set.
type Poller struct {
	cfg       PollerConfig
	budgets   BudgetLister
	source    UsageSource
	publisher StatePublisher
	logger    *slog.Logger
	now       func() time.Time

	startedAt     time.Time
	lastSuccess   time.Time
	lastPublished string
	cancel        context.CancelFunc
	done          chan struct{}
}

// NewPoller builds a poller; call Start to run it.
func NewPoller(cfg PollerConfig, budgets BudgetLister, source UsageSource, publisher StatePublisher, logger *slog.Logger) *Poller {
	return &Poller{cfg: cfg, budgets: budgets, source: source, publisher: publisher,
		logger: logger.With(slog.String("component", "usage-budget-poller")), now: time.Now}
}

// Start runs the poll loop until Stop is called or parent is cancelled.
func (p *Poller) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	p.cancel = cancel
	p.done = make(chan struct{})
	p.startedAt = p.now()
	go func() {
		defer close(p.done)
		first := true
		for {
			timer := time.NewTimer(nextDelay(p.cfg.Interval, first))
			first = false
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			p.cycle(ctx)
		}
	}()
}

// Stop ends the poll loop and waits for an in-flight cycle to finish.
func (p *Poller) Stop() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	<-p.done
}

// nextDelay waits before every poll — not after — so controllers restarted
// together don't query Moesif in lockstep: up to interval/2 before the first
// poll, then interval plus up to interval/2.
func nextDelay(interval time.Duration, first bool) time.Duration {
	var jitter time.Duration
	if half := interval / 2; half > 0 {
		jitter = rand.N(half)
	}
	if first {
		return jitter
	}
	return interval + jitter
}

// cycle runs one evaluation. It never panics and never exits: bad or missing
// Moesif data keeps the previously published state.
func (p *Poller) cycle(parent context.Context) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("Usage budget cycle panicked; keeping previous state", slog.Any("panic", r))
		}
	}()
	ctx, cancel := context.WithTimeout(parent, p.cfg.CycleTimeout)
	defer cancel()
	if err := p.evaluateAndPublish(ctx); err != nil {
		p.logger.Warn("Usage budget cycle failed; keeping previous state", slog.Any("error", err))
		p.handleFailure()
	}
}

func (p *Poller) evaluateAndPublish(ctx context.Context) error {
	budgets, err := p.budgets.ListUsageBudgets()
	if err != nil {
		return fmt.Errorf("list usage budgets: %w", err)
	}
	entries, err := Evaluate(ctx, budgets, p.source, p.now(), p.logger)
	if err != nil {
		return fmt.Errorf("evaluate usage budgets: %w", err)
	}
	if p.cfg.MaxStateEntries > 0 && len(entries) > p.cfg.MaxStateEntries {
		p.logger.Error("Over-budget set exceeds max_state_entries; extra entries are not enforced",
			slog.Int("entries", len(entries)), slog.Int("max_state_entries", p.cfg.MaxStateEntries))
		entries = entries[:p.cfg.MaxStateEntries]
	}
	p.lastSuccess = p.now()
	return p.publish(entries)
}

func (p *Poller) handleFailure() {
	if p.cfg.OnStale != OnStaleAllowAll {
		return
	}
	since := p.lastSuccess
	if since.IsZero() {
		since = p.startedAt
	}
	if p.now().Sub(since) < p.cfg.MaxStaleness {
		return
	}
	p.logger.Warn("Usage data is stale beyond max_staleness; unblocking all callers (on_stale = allow_all)")
	if err := p.publish(nil); err != nil {
		p.logger.Error("Failed to publish empty usage budget state", slog.Any("error", err))
	}
}

func (p *Poller) publish(entries []Exceeded) error {
	resource, version := BuildStateResource(entries, p.now())
	if version == p.lastPublished {
		return nil
	}
	if err := p.publisher.StoreResource(resource, uuid.New().String()); err != nil {
		return fmt.Errorf("publish usage budget state: %w", err)
	}
	p.lastPublished = version
	p.logger.Info("Published usage budget state", slog.Int("over_budget", len(entries)), slog.String("version", version))
	return nil
}
```

(Fields read by `cycle` are only touched by the single poll goroutine, and tests call `cycle` directly without `Start`, so no locking is needed.)

- [ ] **Step 5: Run tests with the race detector**

Run: `cd AP/gateway/gateway-controller && go test -race ./pkg/usagebudget/ -v`
Expected: PASS.

- [ ] **Step 6: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/usagebudget/state.go gateway/gateway-controller/pkg/usagebudget/poller*.go
git -C AP commit -m "gateway-controller: poll usage and publish the over-budget set as a lazy resource"
```

---

### Task 8: Controller config and wiring

**Files:**
- Modify: `GC/pkg/config/config.go` (new struct, field on `Controller` ~L197–211, defaults in `defaultConfig()` ~L1052, validation called from `Validate()` ~L1387)
- Modify: `GC/pkg/config/config_test.go` (or the existing validation test file — `grep -ln "func TestValidate" GC/pkg/config/`)
- Modify: `AP/gateway/configs/config-template.toml` (new section after `[controller.event_hub.database]`, before `[router]`)
- Modify: `GC/cmd/controller/main.go` (start after the lazy-resource manager and `db` exist; stop in the shutdown sequence ~L887–941)

**Interfaces:**
- Consumes: `usagebudget.NewMoesifClient`, `NewPoller`, `PollerConfig`, `OnStale*` (Tasks 5, 7); `httpclient.New`, `httpclient.DefaultConfig`, `httpclient.SSRFConfig`, `netguard.PublicOnly` (`AP/httpkit`).
- Produces: `config.UsageBudgetsConfig` at `cfg.Controller.UsageBudgets`.

- [ ] **Step 1: Write the failing config tests** — follow the existing validation test style in that file:

```go
func validUsageBudgetsConfig() UsageBudgetsConfig {
	cfg := defaultConfig().Controller.UsageBudgets
	cfg.Enabled = true
	cfg.MoesifManagementAPIKey = "key"
	return cfg
}

func TestUsageBudgetsConfigDefaultsAreValidWhenDisabled(t *testing.T) {
	cfg := defaultConfig()
	assert.False(t, cfg.Controller.UsageBudgets.Enabled)
	assert.NoError(t, cfg.validateUsageBudgetsConfig())
}

func TestUsageBudgetsConfigValidation(t *testing.T) {
	cases := map[string]func(c *UsageBudgetsConfig){
		"missing key":          func(c *UsageBudgetsConfig) { c.MoesifManagementAPIKey = "" },
		"placeholder key":      func(c *UsageBudgetsConfig) { c.MoesifManagementAPIKey = "  " },
		"http base url":        func(c *UsageBudgetsConfig) { c.MoesifBaseURL = "http://api.moesif.com" },
		"no host":              func(c *UsageBudgetsConfig) { c.MoesifBaseURL = "https://" },
		"interval too short":   func(c *UsageBudgetsConfig) { c.PollInterval = 10 * time.Second },
		"cycle >= interval":    func(c *UsageBudgetsConfig) { c.CycleTimeout = c.PollInterval },
		"request > cycle":      func(c *UsageBudgetsConfig) { c.RequestTimeout = c.CycleTimeout + time.Second },
		"zero request timeout": func(c *UsageBudgetsConfig) { c.RequestTimeout = 0 },
		"zero max bytes":       func(c *UsageBudgetsConfig) { c.MaxResponseBytes = 0 },
		"zero max pages":       func(c *UsageBudgetsConfig) { c.MaxPages = 0 },
		"staleness < interval": func(c *UsageBudgetsConfig) { c.MaxStaleness = c.PollInterval - time.Second },
		"bad on_stale":         func(c *UsageBudgetsConfig) { c.OnStale = "block_all" },
		"zero max entries":     func(c *UsageBudgetsConfig) { c.MaxStateEntries = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := defaultConfig()
			cfg.Controller.UsageBudgets = validUsageBudgetsConfig()
			mutate(&cfg.Controller.UsageBudgets)
			assert.Error(t, cfg.validateUsageBudgetsConfig())
		})
	}
	cfg := defaultConfig()
	cfg.Controller.UsageBudgets = validUsageBudgetsConfig()
	assert.NoError(t, cfg.validateUsageBudgetsConfig())
}

func TestUsageBudgetsConfigErrorNeverContainsKey(t *testing.T) {
	cfg := defaultConfig()
	cfg.Controller.UsageBudgets = validUsageBudgetsConfig()
	cfg.Controller.UsageBudgets.MoesifManagementAPIKey = "super-secret"
	cfg.Controller.UsageBudgets.MoesifBaseURL = "ftp://x"
	err := cfg.validateUsageBudgetsConfig()
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "super-secret")
}
```

(Adapt `assert`/`require` to whatever assertion library the existing config test file imports.)

- [ ] **Step 2: Run to verify it fails**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/config/ -run UsageBudgets -v`
Expected: FAIL — `undefined: UsageBudgetsConfig`.

- [ ] **Step 3: Implement config** — in `config.go` add the field to `Controller`:

```go
	UsageBudgets UsageBudgetsConfig `koanf:"usage_budgets"`
```

the struct:

```go
// UsageBudgetsConfig controls usage-budget enforcement: the controller polls
// Moesif for per-layer usage, compares it with the budgets managed through
// /usage-budgets, and pushes the over-budget set to the policy engines.
// Budgets themselves are never configured here.
type UsageBudgetsConfig struct {
	Enabled bool `koanf:"enabled"`
	// MoesifManagementAPIKey is a Moesif management API key with read:events.
	// Supply it via the APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY
	// environment variable; it is never logged.
	MoesifManagementAPIKey string        `koanf:"moesif_management_api_key"`
	MoesifBaseURL          string        `koanf:"moesif_base_url"`
	PollInterval           time.Duration `koanf:"poll_interval"`
	RequestTimeout         time.Duration `koanf:"request_timeout"`
	CycleTimeout           time.Duration `koanf:"cycle_timeout"`
	MaxResponseBytes       int64         `koanf:"max_response_bytes"`
	MaxPages               int           `koanf:"max_pages"`
	MaxStaleness           time.Duration `koanf:"max_staleness"`
	// OnStale is "keep_last" (keep blocking from the last good state) or
	// "allow_all" (unblock everyone once data is older than MaxStaleness).
	OnStale         string `koanf:"on_stale"`
	MaxStateEntries int    `koanf:"max_state_entries"`
}
```

defaults inside the `Controller` literal of `defaultConfig()`:

```go
			UsageBudgets: UsageBudgetsConfig{
				Enabled:          false,
				MoesifBaseURL:    "https://api.moesif.com",
				PollInterval:     60 * time.Second,
				RequestTimeout:   10 * time.Second,
				CycleTimeout:     45 * time.Second,
				MaxResponseBytes: 8 << 20,
				MaxPages:         100,
				MaxStaleness:     10 * time.Minute,
				OnStale:          "keep_last",
				MaxStateEntries:  20000,
			},
```

validation (add `if err := c.validateUsageBudgetsConfig(); err != nil { return err }` to `Validate()` next to the other `validate*Config` calls):

```go
// validateUsageBudgetsConfig fails startup when usage budgets are enabled
// without a key or with unsafe timing; nothing is checked when disabled.
func (c *Config) validateUsageBudgetsConfig() error {
	ub := c.Controller.UsageBudgets
	if !ub.Enabled {
		return nil
	}
	if strings.TrimSpace(ub.MoesifManagementAPIKey) == "" {
		return fmt.Errorf("controller.usage_budgets.enabled is true but moesif_management_api_key is empty — set APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY")
	}
	u, err := url.Parse(ub.MoesifBaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("controller.usage_budgets.moesif_base_url must be an https URL")
	}
	if ub.PollInterval < 15*time.Second {
		return fmt.Errorf("controller.usage_budgets.poll_interval must be at least 15s")
	}
	if ub.CycleTimeout <= 0 || ub.CycleTimeout >= ub.PollInterval {
		return fmt.Errorf("controller.usage_budgets.cycle_timeout must be positive and shorter than poll_interval")
	}
	if ub.RequestTimeout <= 0 || ub.RequestTimeout > ub.CycleTimeout {
		return fmt.Errorf("controller.usage_budgets.request_timeout must be positive and at most cycle_timeout")
	}
	if ub.MaxResponseBytes <= 0 || ub.MaxPages <= 0 || ub.MaxStateEntries <= 0 {
		return fmt.Errorf("controller.usage_budgets.max_response_bytes, max_pages and max_state_entries must be positive")
	}
	if ub.MaxStaleness < ub.PollInterval {
		return fmt.Errorf("controller.usage_budgets.max_staleness must be at least poll_interval")
	}
	if ub.OnStale != "keep_last" && ub.OnStale != "allow_all" {
		return fmt.Errorf("controller.usage_budgets.on_stale must be keep_last or allow_all")
	}
	return nil
}
```

(The literals `"keep_last"`/`"allow_all"` are duplicated rather than importing `usagebudget` into `config`, which would create a dependency from config onto a feature package. `net/url` and `strings` are likely already imported — check.)

- [ ] **Step 4: Run config tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/config/ -v`
Expected: PASS (all existing tests too — the disabled default must not affect them).

- [ ] **Step 5: Config template** — add to `gateway/configs/config-template.toml` before `[router]`:

```toml
[controller.usage_budgets]
# Usage budgets: token/cost budgets per gateway layer (user, application,
# project, API, customer, plan), managed through /api/management/v1/usage-budgets.
# The controller polls Moesif's search API for current usage and pushes the
# over-budget set to every policy engine; the usage-budget policy enforces it.
# Requires the Moesif analytics publisher, with event sampling at 100%.
enabled = false
# Moesif management API key with read:events. Never put the key in this file.
moesif_management_api_key = '{{ env "APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY" "" }}'
moesif_base_url = "https://api.moesif.com"
# Jitter of up to half the interval is added before every poll.
poll_interval = "60s"
request_timeout = "10s"
cycle_timeout = "45s"
max_response_bytes = 8388608
max_pages = 100
# keep_last: keep blocking from the last good state while Moesif is unreachable.
# allow_all: unblock everyone once usage data is older than max_staleness.
max_staleness = "10m"
on_stale = "keep_last"
max_state_entries = 20000
```

Then check the template still loads: `cd AP/gateway/gateway-controller && go test ./pkg/config/ -run 'Template|Load' -v` (if a template-loading test exists; otherwise `grep -rn "config-template.toml" GC --include=*_test.go` to find it).

- [ ] **Step 6: Wire into `main.go`** — imports `"github.com/wso2/api-platform/gateway/gateway-controller/pkg/usagebudget"`, `"github.com/wso2/api-platform/httpkit/netguard"` (and `httpclient` is already imported for `sharedHTTPClient`). After `lazyResourceXDSManager` and `db` are both created and before the server start blocks:

```go
	var usageBudgetPoller *usagebudget.Poller
	if ub := cfg.Controller.UsageBudgets; ub.Enabled {
		moesifHTTPCfg := httpclient.DefaultConfig()
		moesifHTTPCfg.Timeouts.Overall = ub.RequestTimeout
		moesifHTTPCfg.Timeouts.MaxResponseBytes = ub.MaxResponseBytes
		moesifHTTPCfg.SSRF = httpclient.SSRFConfig{Enabled: true, Policy: netguard.PublicOnly()}
		moesifHTTP, err := httpclient.New(moesifHTTPCfg)
		if err != nil {
			log.Error("Failed to create Moesif HTTP client for usage budgets", slog.Any("error", err))
			os.Exit(1)
		}
		usageBudgetPoller = usagebudget.NewPoller(usagebudget.PollerConfig{
			Interval:        ub.PollInterval,
			CycleTimeout:    ub.CycleTimeout,
			MaxStaleness:    ub.MaxStaleness,
			OnStale:         ub.OnStale,
			MaxStateEntries: ub.MaxStateEntries,
		}, db, usagebudget.NewMoesifClient(ub.MoesifBaseURL, ub.MoesifManagementAPIKey, moesifHTTP, ub.MaxPages, ub.MaxResponseBytes),
			lazyResourceXDSManager, log)
		usageBudgetPoller.Start(context.Background())
		log.Info("Usage budget poller started", slog.Duration("poll_interval", ub.PollInterval))
	}
```

In the shutdown sequence, next to `evtListener.Stop()`:

```go
	if usageBudgetPoller != nil {
		usageBudgetPoller.Stop()
	}
```

Match `main.go`'s existing fatal-startup style (if it uses `log.Error(...)` + `os.Exit(1)` or a helper, use the same). `os.Exit` here is for a locally verified startup failure, which go-network-service-hardening allows.

- [ ] **Step 7: Build and test the whole controller**

Run: `cd AP/gateway/gateway-controller && go build ./... && go vet ./... && go test ./...`
Expected: PASS (SQLite tests need cgo; if the host `go test` can't link because of the macOS CLT issue seen earlier, run `go test ./pkg/usagebudget/ ./pkg/config/ ./pkg/models/` with `CGO_ENABLED=0` and report the storage/handlers packages as needing the user's build).

- [ ] **Step 8: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/config gateway/gateway-controller/cmd/controller/main.go gateway/configs/config-template.toml
git -C AP commit -m "gateway-controller: configure and start the usage budget poller"
```

---

### Task 9: `wso2_apip_sys_usage_budget` system policy

**Files:**
- Create in `AP/gateway/system-policies/usage-budget/`: `go.mod`, `go.sum`, `policy-definition.yaml`, `usagebudget.go`, `state.go`, `usagebudget_test.go`
- Modify: `AP/gateway/system-policies/system-build-lock.yaml`, `AP/go.work`

**Interfaces:**
- Consumes: lazy resource `UsageBudgetState`/`current` with the JSON shape in Task 7; SDK `policy.GetLazyResourceStoreInstance().GetResourceByIDAndType(id, type) (*policy.LazyResource, error)`, `StoreResource(*policy.LazyResource) error`, `RemoveResourceByIDAndType(id, type) error`, `policy.ImmediateResponse{StatusCode int; Headers map[string]string; Body []byte; AnalyticsMetadata map[string]any}`.
- Produces: `GetPolicy(policy.PolicyMetadata, map[string]interface{}) (policy.Policy, error)` for policy `wso2_apip_sys_usage_budget` v1.0.0 (no parameters). Task 10 injects it.

- [ ] **Step 1: Module files.** `go.mod` (mirror `system-policies/analytics/go.mod`):

```
module github.com/wso2/api-platform/gateway/system-policies/usage-budget

go 1.26.5

require github.com/wso2/api-platform/sdk/core v0.4.1
```

`policy-definition.yaml`:

```yaml
name: wso2_apip_sys_usage_budget
version: v1.0.0
description: |
  The gateway's internal usage-budget system policy. Attached by the gateway
  controller to the end of every LlmProvider and LlmProxy route chain when
  controller.usage_budgets is enabled, never by an API author. It blocks
  callers whose user, application, project, API, billing customer or
  subscription plan has used up a usage budget (managed through
  /usage-budgets), using the over-budget set the controller computes from
  Moesif usage and pushes as the UsageBudgetState lazy resource. Callers are
  identified after the API's own authentication and subscription policies
  have run. With no published state every request passes.

parameters:
  type: object
  additionalProperties: false
  properties: {}
```

Add to `system-build-lock.yaml` (alphabetical, after analytics):

```yaml
  - name: wso2_apip_sys_usage_budget
    filePath: ./usage-budget
```

Add `./gateway/system-policies/usage-budget` to the `use (...)` block in `AP/go.work` after `./gateway/system-policies/analytics`. Then: `cd AP/gateway/system-policies/usage-budget && go mod tidy` (produces `go.sum`; the workspace resolves `sdk/core` locally).

- [ ] **Step 2: Write the failing tests** — `usagebudget_test.go`:

```go
package usagebudget

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	policy "github.com/wso2/api-platform/sdk/core/policy/v1alpha2"
)

func storeState(t *testing.T, version string, entries ...map[string]interface{}) {
	t.Helper()
	items := make([]interface{}, 0, len(entries))
	for _, e := range entries {
		items = append(items, e)
	}
	err := policy.GetLazyResourceStoreInstance().StoreResource(&policy.LazyResource{
		ID: stateResourceID, ResourceType: resourceTypeState,
		Resource: map[string]interface{}{"version": version, "entries": items},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = policy.GetLazyResourceStoreInstance().RemoveResourceByIDAndType(stateResourceID, resourceTypeState)
		cachedIndex.Store(nil)
	})
}

type caller struct {
	user, app, project, api, customer, plan string
}

func request(c caller) *policy.RequestHeaderContext {
	shared := &policy.SharedContext{ProjectID: c.project, APIId: c.api, Metadata: map[string]interface{}{}}
	if c.user != "" {
		shared.AuthContext = &policy.AuthContext{Authenticated: true, Subject: c.user}
	}
	if c.app != "" {
		shared.Metadata["x-wso2-application-id"] = c.app
	}
	if c.customer != "" {
		shared.Metadata["x-wso2-billing-customer-id"] = c.customer
	}
	if c.plan != "" {
		shared.Metadata["x-wso2-subscription-plan-name"] = c.plan
	}
	return &policy.RequestHeaderContext{SharedContext: shared}
}

func newPolicy(t *testing.T) *UsageBudgetPolicy {
	t.Helper()
	p, err := GetPolicy(policy.PolicyMetadata{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p.(*UsageBudgetPolicy)
}

func blocked(t *testing.T, p *UsageBudgetPolicy, c caller) (policy.ImmediateResponse, bool) {
	t.Helper()
	resp, ok := p.OnRequestHeaders(context.Background(), request(c), nil).(policy.ImmediateResponse)
	return resp, ok
}

func TestBlocksUserOverBudget(t *testing.T) {
	reset := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	storeState(t, "v1", map[string]interface{}{"budgetId": "user-monthly", "scope": "user", "entityId": "alice",
		"metric": "tokens", "limit": float64(1000000), "resetAt": reset.Format(time.RFC3339), "message": "Monthly token budget used."})
	p := newPolicy(t)

	resp, ok := blocked(t, p, caller{user: "alice", api: "api-1"})
	if !ok {
		t.Fatal("alice should be blocked")
	}
	if resp.StatusCode != 429 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if resp.Headers["X-Budget-Id"] != "user-monthly" || resp.Headers["X-Budget-Limit"] != "1000000" ||
		resp.Headers["X-Budget-Reset"] != reset.Format(time.RFC3339) || resp.Headers["Content-Type"] != "application/json" {
		t.Fatalf("headers = %v", resp.Headers)
	}
	retry, _ := strconv.Atoi(resp.Headers["Retry-After"])
	if retry < 7190 || retry > 7200 {
		t.Fatalf("Retry-After = %d", retry)
	}
	var body map[string]string
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "usage_budget_exceeded" || body["budget"] != "user-monthly" || body["scope"] != "user" ||
		body["message"] != "Monthly token budget used." || body["resetAt"] == "" {
		t.Fatalf("body = %v", body)
	}
	if resp.AnalyticsMetadata["x-wso2-usage-budget"] != "user-monthly" {
		t.Fatalf("analytics metadata = %v", resp.AnalyticsMetadata)
	}
	if _, ok := blocked(t, p, caller{user: "bob", api: "api-1"}); ok {
		t.Fatal("bob should pass")
	}
}

func TestEveryLayerIsChecked(t *testing.T) {
	cases := []struct {
		scope, entity string
		c             caller
	}{
		{"application", "app-1", caller{app: "app-1"}},
		{"project", "proj-1", caller{project: "proj-1"}},
		{"api", "api-1", caller{api: "api-1"}},
		{"customer", "cus-1", caller{customer: "cus-1"}},
		{"plan", "Free", caller{plan: "Free"}},
	}
	for _, tc := range cases {
		t.Run(tc.scope, func(t *testing.T) {
			storeState(t, "v-"+tc.scope, map[string]interface{}{"budgetId": "b-" + tc.scope, "scope": tc.scope,
				"entityId": tc.entity, "metric": "tokens", "limit": float64(1)})
			if _, ok := blocked(t, newPolicy(t), tc.c); !ok {
				t.Fatalf("%s %s should be blocked", tc.scope, tc.entity)
			}
		})
	}
}

func TestFilterLimitsToMatchingAPI(t *testing.T) {
	storeState(t, "v2", map[string]interface{}{"budgetId": "gpt4o-per-user", "scope": "user", "entityId": "alice",
		"metric": "tokens", "limit": float64(5), "filters": map[string]interface{}{"api": []interface{}{"gpt4o-proxy"}}})
	p := newPolicy(t)
	if _, ok := blocked(t, p, caller{user: "alice", api: "gpt4o-proxy"}); !ok {
		t.Fatal("alice on gpt4o-proxy should be blocked")
	}
	if _, ok := blocked(t, p, caller{user: "alice", api: "claude-proxy"}); ok {
		t.Fatal("alice on another API must not be blocked by an api-filtered budget")
	}
}

func TestPlanFilterNeedsPlanOnRequest(t *testing.T) {
	storeState(t, "v3", map[string]interface{}{"budgetId": "free-users", "scope": "user", "entityId": "alice",
		"metric": "cost", "limit": float64(2), "filters": map[string]interface{}{"plan": []interface{}{"Free"}}})
	p := newPolicy(t)
	if _, ok := blocked(t, p, caller{user: "alice"}); ok {
		t.Fatal("request without a plan must not match a plan-filtered budget")
	}
	if _, ok := blocked(t, p, caller{user: "alice", plan: "Free"}); !ok {
		t.Fatal("alice on Free should be blocked")
	}
}

func TestRollingWindowUsesDefaultRetryAfter(t *testing.T) {
	storeState(t, "v5", map[string]interface{}{"budgetId": "daily-rolling", "scope": "user", "entityId": "alice",
		"metric": "tokens", "limit": float64(1)})
	resp, ok := blocked(t, newPolicy(t), caller{user: "alice"})
	if !ok || resp.Headers["Retry-After"] != "60" {
		t.Fatalf("got %v %v", ok, resp.Headers)
	}
	if _, present := resp.Headers["X-Budget-Reset"]; present {
		t.Fatal("rolling budgets have no reset header")
	}
}

func TestNoStateOrNoContextPasses(t *testing.T) {
	cachedIndex.Store(nil)
	p := newPolicy(t)
	if _, ok := blocked(t, p, caller{user: "alice"}); ok {
		t.Fatal("no state must pass")
	}
	if _, ok := p.OnRequestHeaders(context.Background(), &policy.RequestHeaderContext{}, nil).(policy.ImmediateResponse); ok {
		t.Fatal("nil shared context must pass")
	}
}

func TestMalformedEntriesAreSkipped(t *testing.T) {
	storeState(t, "v6",
		map[string]interface{}{"budgetId": "", "scope": "user", "entityId": "alice"},
		map[string]interface{}{"budgetId": "b", "scope": "user"},
		map[string]interface{}{"budgetId": "b", "scope": "user", "entityId": "carol", "limit": "not-a-number", "resetAt": "nope"},
	)
	p := newPolicy(t)
	if _, ok := blocked(t, p, caller{user: "alice"}); ok {
		t.Fatal("entry without budgetId must be skipped")
	}
	if _, ok := blocked(t, p, caller{user: "carol"}); !ok {
		t.Fatal("bad limit/resetAt values degrade, they don't drop the entry")
	}
}

func TestIndexIsCachedByVersion(t *testing.T) {
	storeState(t, "same", map[string]interface{}{"budgetId": "b", "scope": "user", "entityId": "alice", "limit": float64(1)})
	first := currentIndex()
	second := currentIndex()
	if first == nil || first != second {
		t.Fatal("same version must reuse the parsed index")
	}
}

func TestUserIDMatchesAnalyticsAuthChainWalk(t *testing.T) {
	chain := &policy.AuthContext{Authenticated: false, Subject: "outer",
		Previous: &policy.AuthContext{Authenticated: true, Subject: ""}}
	chain.Previous.Previous = &policy.AuthContext{Authenticated: true, Subject: "inner"}
	if got := authenticatedSubject(chain); got != "inner" {
		t.Fatalf("got %q", got)
	}
}

func TestModeIsRequestHeadersOnly(t *testing.T) {
	m := newPolicy(t).Mode()
	if m.RequestHeaderMode != policy.HeaderModeProcess || m.RequestBodyMode != policy.BodyModeSkip ||
		m.ResponseHeaderMode != policy.HeaderModeSkip || m.ResponseBodyMode != policy.BodyModeSkip {
		t.Fatalf("mode = %+v", m)
	}
}
```

- [ ] **Step 3: Run to verify it fails**

Run: `cd AP/gateway/system-policies/usage-budget && go test ./... -v`
Expected: FAIL — `undefined: GetPolicy`.

- [ ] **Step 4: Implement `state.go`:**

```go
package usagebudget

import (
	"sync/atomic"
	"time"

	policy "github.com/wso2/api-platform/sdk/core/policy/v1alpha2"
)

const (
	resourceTypeState = "UsageBudgetState"
	stateResourceID   = "current"
)

// entry is one entity that has used up one budget, as published by the
// gateway controller.
type entry struct {
	BudgetID string
	Scope    string
	EntityID string
	Message  string
	Limit    float64
	ResetAt  time.Time
	Filters  map[string][]string
}

type index struct {
	version string
	byScope map[string]map[string][]entry
}

var cachedIndex atomic.Pointer[index]

// currentIndex returns the over-budget set indexed by scope and entity ID, or
// nil when the controller has published none. The parsed index is reused
// until the controller publishes a different version.
func currentIndex() *index {
	res, err := policy.GetLazyResourceStoreInstance().GetResourceByIDAndType(stateResourceID, resourceTypeState)
	if err != nil || res == nil {
		return nil
	}
	version, _ := res.Resource["version"].(string)
	if cached := cachedIndex.Load(); cached != nil && version != "" && cached.version == version {
		return cached
	}
	idx := parseIndex(version, res.Resource)
	cachedIndex.Store(idx)
	return idx
}

func parseIndex(version string, resource map[string]interface{}) *index {
	idx := &index{version: version, byScope: map[string]map[string][]entry{}}
	items, _ := resource["entries"].([]interface{})
	for _, raw := range items {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		e := entry{
			BudgetID: stringOf(m["budgetId"]),
			Scope:    stringOf(m["scope"]),
			EntityID: stringOf(m["entityId"]),
			Message:  stringOf(m["message"]),
		}
		if e.BudgetID == "" || e.Scope == "" || e.EntityID == "" {
			continue
		}
		e.Limit, _ = m["limit"].(float64)
		if t, err := time.Parse(time.RFC3339, stringOf(m["resetAt"])); err == nil {
			e.ResetAt = t
		}
		if filters, ok := m["filters"].(map[string]interface{}); ok {
			e.Filters = map[string][]string{}
			for dim, values := range filters {
				list, _ := values.([]interface{})
				for _, v := range list {
					if s := stringOf(v); s != "" {
						e.Filters[dim] = append(e.Filters[dim], s)
					}
				}
			}
		}
		if idx.byScope[e.Scope] == nil {
			idx.byScope[e.Scope] = map[string][]entry{}
		}
		idx.byScope[e.Scope][e.EntityID] = append(idx.byScope[e.Scope][e.EntityID], e)
	}
	return idx
}

func stringOf(v interface{}) string {
	s, _ := v.(string)
	return s
}
```

- [ ] **Step 5: Implement `usagebudget.go`** (Apache header copied from `system-policies/analytics/analytics.go`):

```go
// Package usagebudget is the gateway's usage-budget system policy: it blocks
// callers whose user, application, project, API, customer or plan has used up
// a usage budget.
package usagebudget

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"time"

	policy "github.com/wso2/api-platform/sdk/core/policy/v1alpha2"
)

const (
	defaultRetryAfterSeconds = 60
	defaultMessage           = "Usage budget exceeded."
	analyticsBudgetKey       = "x-wso2-usage-budget"

	applicationIDMetadataKey = "x-wso2-application-id"
	customerIDMetadataKey    = "x-wso2-billing-customer-id"
	planNameMetadataKey      = "x-wso2-subscription-plan-name"
)

// scopeOrder is the order layers are checked in; the first exhausted budget
// found is the one reported.
var scopeOrder = []string{"user", "application", "project", "api", "customer", "plan"}

// UsageBudgetPolicy blocks callers that have used up a usage budget.
type UsageBudgetPolicy struct{}

// GetPolicy is the v1alpha2 factory entry point. The policy takes no
// parameters: which budgets apply is decided by each budget's filters.
func GetPolicy(_ policy.PolicyMetadata, _ map[string]interface{}) (policy.Policy, error) {
	return &UsageBudgetPolicy{}, nil
}

// Mode processes request headers only: the decision needs nothing but the
// caller's identity, so no body is buffered and no response phase runs.
func (p *UsageBudgetPolicy) Mode() policy.ProcessingMode {
	return policy.ProcessingMode{
		RequestHeaderMode:  policy.HeaderModeProcess,
		RequestBodyMode:    policy.BodyModeSkip,
		ResponseHeaderMode: policy.HeaderModeSkip,
		ResponseBodyMode:   policy.BodyModeSkip,
	}
}

// OnRequestHeaders returns 429 when any layer of the caller has used up a
// budget that applies to this request, and passes the request otherwise.
// With no published state (controller restarting) every request passes:
// budgets are a quota, not an authorization decision.
func (p *UsageBudgetPolicy) OnRequestHeaders(_ context.Context, reqCtx *policy.RequestHeaderContext, _ map[string]any) policy.RequestHeaderAction {
	pass := policy.UpstreamRequestHeaderModifications{}
	if reqCtx == nil || reqCtx.SharedContext == nil {
		return pass
	}
	idx := currentIndex()
	if idx == nil {
		return pass
	}
	ids := callerIDs(reqCtx.SharedContext)
	for _, scope := range scopeOrder {
		id := ids[scope]
		if id == "" {
			continue
		}
		for _, e := range idx.byScope[scope][id] {
			if !filtersMatch(e.Filters, ids) {
				continue
			}
			slog.Debug("usage-budget: blocking request", "budgetId", e.BudgetID, "scope", e.Scope)
			return budgetExceeded(e, time.Now())
		}
	}
	return pass
}

// callerIDs resolves the caller's ID for every layer, using the same sources
// the analytics publisher sends to Moesif, so the IDs the controller counts
// are the IDs checked here.
func callerIDs(sc *policy.SharedContext) map[string]string {
	return map[string]string{
		"user":        authenticatedSubject(sc.AuthContext),
		"application": metadataString(sc.Metadata, applicationIDMetadataKey),
		"project":     sc.ProjectID,
		"api":         sc.APIId,
		"customer":    metadataString(sc.Metadata, customerIDMetadataKey),
		"plan":        metadataString(sc.Metadata, planNameMetadataKey),
	}
}

// filtersMatch reports whether the request falls inside a budget's filters:
// every non-empty filter list must contain the request's value for that layer.
func filtersMatch(filters map[string][]string, ids map[string]string) bool {
	for dim, allowed := range filters {
		if len(allowed) > 0 && !slices.Contains(allowed, ids[dim]) {
			return false
		}
	}
	return true
}

func budgetExceeded(e entry, now time.Time) policy.ImmediateResponse {
	message := e.Message
	if message == "" {
		message = defaultMessage
	}
	retryAfter := defaultRetryAfterSeconds
	headers := map[string]string{
		"Content-Type":   "application/json",
		"X-Budget-Id":    e.BudgetID,
		"X-Budget-Limit": strconv.FormatFloat(e.Limit, 'f', -1, 64),
	}
	body := map[string]string{"error": "usage_budget_exceeded", "budget": e.BudgetID, "scope": e.Scope, "message": message}
	if !e.ResetAt.IsZero() {
		if s := int(math.Ceil(e.ResetAt.Sub(now).Seconds())); s > 0 {
			retryAfter = s
		}
		reset := e.ResetAt.UTC().Format(time.RFC3339)
		headers["X-Budget-Reset"] = reset
		body["resetAt"] = reset
	}
	headers["Retry-After"] = strconv.Itoa(retryAfter)
	payload, _ := json.Marshal(body) // map[string]string always marshals
	return policy.ImmediateResponse{
		StatusCode:        429,
		Headers:           headers,
		Body:              payload,
		AnalyticsMetadata: map[string]any{analyticsBudgetKey: e.BudgetID},
	}
}

// authenticatedSubject mirrors how the analytics system policy derives the
// x-wso2-user-id it sends to Moesif as user_id: the most recent authenticated
// layer of the auth chain that carries a subject.
func authenticatedSubject(chain *policy.AuthContext) string {
	for c := chain; c != nil; c = c.Previous {
		if c.Authenticated && c.Subject != "" {
			return c.Subject
		}
	}
	return ""
}

func metadataString(md map[string]interface{}, key string) string {
	s, _ := md[key].(string)
	return s
}
```

Note on `TestMalformedEntriesAreSkipped`: the second entry (`"budgetId": "b"` without `entityId`) is skipped; alice is in no valid entry, so she passes.

- [ ] **Step 6: Run tests**

Run: `cd AP/gateway/system-policies/usage-budget && go vet ./... && go test -race -cover ./...`
Expected: PASS, coverage ≥ 85%.

- [ ] **Step 7: Commit** (after user approval)

```bash
git -C AP add gateway/system-policies/usage-budget gateway/system-policies/system-build-lock.yaml go.work
git -C AP commit -m "gateway: add usage-budget system policy"
```

---

### Task 10: Auto-attach the policy to LLM routes

**Files:**
- Modify: `GC/pkg/constants/constants.go` (next to `ANALYTICS_SYSTEM_POLICY_NAME`, ~L203)
- Modify: `GC/pkg/utils/system_policies.go` (new trailing-policy list and function after `InjectSystemPolicies`)
- Modify: `GC/pkg/transform/restapi.go` (~L253), `GC/pkg/policy/builder.go` (~L127)
- Test: `GC/pkg/utils/system_policies_test.go`, `GC/pkg/transform/restapi_test.go`, `GC/pkg/transform/a2a_policy_contract_test.go` (build-lock check)

**Interfaces:**
- Consumes: `cfg.Controller.UsageBudgets.Enabled` (Task 8); `models.KindLlmProvider`, `models.KindLlmProxy` (`ArtifactKind = string` aliases).
- Produces:

```go
const USAGE_BUDGET_SYSTEM_POLICY_NAME = "wso2_apip_sys_usage_budget"
const USAGE_BUDGET_SYSTEM_POLICY_VERSION = "v1"
func AppendTrailingSystemPolicies(policies []policyenginev1.PolicyInstance, cfg *config.Config, kind string) []policyenginev1.PolicyInstance
```

Why trailing: `InjectSystemPolicies` prepends system policies, so they run before the API's authentication and subscription policies — the user, application, customer and plan would still be unknown. The usage-budget policy must run after them.

- [ ] **Step 1: Write the failing tests** — append to `system_policies_test.go` (add `require` and `models` imports):

```go
func usageBudgetsEnabledConfig() *config.Config {
	cfg := &config.Config{}
	cfg.Controller.UsageBudgets.Enabled = true
	return cfg
}

func TestAppendTrailingSystemPolicies_LLMKinds(t *testing.T) {
	base := make([]policyenginev1.PolicyInstance, 1, 4) // spare capacity: the input must not be written through
	base[0] = policyenginev1.PolicyInstance{Name: "api-key-auth", Version: "v1", Enabled: true}
	for _, kind := range []string{models.KindLlmProvider, models.KindLlmProxy} {
		got := AppendTrailingSystemPolicies(base, usageBudgetsEnabledConfig(), kind)
		require.Len(t, got, 2, kind)
		assert.Equal(t, "api-key-auth", got[0].Name)
		assert.Equal(t, constants.USAGE_BUDGET_SYSTEM_POLICY_NAME, got[1].Name)
		assert.Equal(t, constants.USAGE_BUDGET_SYSTEM_POLICY_VERSION, got[1].Version)
		assert.True(t, got[1].Enabled)
	}
	assert.Len(t, base, 1)
	assert.Equal(t, "", base[:2][1].Name, "the caller's backing array must be untouched")
}

func TestAppendTrailingSystemPolicies_NotAttached(t *testing.T) {
	base := []policyenginev1.PolicyInstance{{Name: "api-key-auth", Version: "v1"}}
	for _, kind := range []string{models.KindRestApi, models.KindLlmProviderTemplate, "Mcp", "WebSubApi", ""} {
		assert.Len(t, AppendTrailingSystemPolicies(base, usageBudgetsEnabledConfig(), kind), 1, kind)
	}
	assert.Len(t, AppendTrailingSystemPolicies(base, &config.Config{}, models.KindLlmProvider), 1, "disabled")
	assert.Len(t, AppendTrailingSystemPolicies(base, nil, models.KindLlmProvider), 1, "nil config")
}
```

(Confirm `models.KindLlmProviderTemplate` exists: `grep -n "KindLlmProviderTemplate\|KindRestApi" GC/pkg/models/stored_config.go`.)

In `restapi_test.go`, after `TestRestAPITransformer_EmptyVersionUsesResolvedVersionInChain`:

```go
func TestRestAPITransformer_UsageBudgetPolicyAppendedForLLMKindsOnly(t *testing.T) {
	defs := map[string]models.PolicyDefinition{
		"header-mutate|v2.0.0": {Name: "header-mutate", Version: "v2.0.0"},
	}
	sysCfg := &config.Config{}
	sysCfg.Controller.UsageBudgets.Enabled = true
	transformer := NewRestAPITransformer(testRouterCfg(), sysCfg, defs)

	for kind, wantBudget := range map[string]bool{
		models.KindLlmProvider: true, models.KindLlmProxy: true, models.KindRestApi: false,
	} {
		cfg := makeRestAPIStoredConfig([]api.Policy{{Name: "header-mutate", Version: ""}}, nil)
		cfg.Kind = kind
		rdc, err := transformer.Transform(cfg)
		require.NoError(t, err, kind)
		chain, ok := rdc.PolicyChains["GET|/test/hello|main.local"]
		require.True(t, ok, kind)
		last := chain.Policies[len(chain.Policies)-1]
		if wantBudget {
			require.Len(t, chain.Policies, 2, kind)
			assert.Equal(t, "header-mutate", chain.Policies[0].Name, "API policies run first")
			assert.Equal(t, constants.USAGE_BUDGET_SYSTEM_POLICY_NAME, last.Name, kind)
		} else {
			require.Len(t, chain.Policies, 1, kind)
		}
	}
}
```

(Check `restapi_test.go` imports `constants`; add it if not.) In `a2a_policy_contract_test.go`, generalize `TestA2APolicyIsInTheSystemBuildLock` into a table over `constants.A2A_SYSTEM_POLICY_NAME` and `constants.USAGE_BUDGET_SYSTEM_POLICY_NAME` (same body, `t.Run` per name), so a missing build-lock entry fails the controller's tests instead of failing deployments.

- [ ] **Step 2: Run to verify they fail**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/utils/ ./pkg/transform/ -run 'Trailing|UsageBudget|SystemBuildLock' -v`
Expected: FAIL — `undefined: AppendTrailingSystemPolicies` / `constants.USAGE_BUDGET_SYSTEM_POLICY_NAME`.

- [ ] **Step 3: Implement.** In `constants.go`, below `ANALYTICS_SYSTEM_POLICY_VERSION`:

```go
	// USAGE_BUDGET_SYSTEM_POLICY_NAME is the system policy that blocks callers
	// over a usage budget (gateway/system-policies/usage-budget). It is appended
	// after an LLM API's own policies when controller.usage_budgets is enabled,
	// so authentication and subscription policies have already identified the
	// caller. The wso2_apip_sys_ prefix keeps it out of the control-plane
	// manifest, so API authors cannot attach it.
	USAGE_BUDGET_SYSTEM_POLICY_NAME    = "wso2_apip_sys_usage_budget"
	USAGE_BUDGET_SYSTEM_POLICY_VERSION = "v1"
```

In `system_policies.go`, after `InjectSystemPolicies` (add the `models` import if missing):

```go
// trailingSystemPolicyConfig is a system policy appended after an API's own
// policies rather than before them, for policies that need what the API's
// authentication and subscription policies resolved. Enabled also receives
// the artifact kind, so a policy can be limited to some kinds.
type trailingSystemPolicyConfig struct {
	Name    string
	Version string
	Enabled func(cfg *config.Config, kind string) bool
}

var trailingSystemPolicies = []trailingSystemPolicyConfig{
	{
		// Usage budgets apply to LLM traffic only: token and cost usage is
		// recorded for LlmProvider and LlmProxy routes.
		Name:    constants.USAGE_BUDGET_SYSTEM_POLICY_NAME,
		Version: constants.USAGE_BUDGET_SYSTEM_POLICY_VERSION,
		Enabled: func(cfg *config.Config, kind string) bool {
			return cfg != nil && cfg.Controller.UsageBudgets.Enabled &&
				(kind == models.KindLlmProvider || kind == models.KindLlmProxy)
		},
	},
}

// AppendTrailingSystemPolicies returns the chain with every enabled trailing
// system policy for an artifact of the given kind appended at the end. The
// input slice is never modified.
func AppendTrailingSystemPolicies(policies []policyenginev1.PolicyInstance, cfg *config.Config, kind string) []policyenginev1.PolicyInstance {
	var trailing []policyenginev1.PolicyInstance
	for _, sysPol := range trailingSystemPolicies {
		if sysPol.Enabled(cfg, kind) {
			trailing = append(trailing, policyenginev1.PolicyInstance{
				Name:    sysPol.Name,
				Version: sysPol.Version,
				Enabled: true,
			})
		}
	}
	if len(trailing) == 0 {
		return policies
	}
	out := make([]policyenginev1.PolicyInstance, 0, len(policies)+len(trailing))
	out = append(out, policies...)
	return append(out, trailing...)
}
```

In `restapi.go` (~L253), inside `Transform(cfg *models.StoredConfig)` — LLM providers and proxies reach this point through `LLMTransformer`, which passes their real kind in `tempCfg.Kind`:

```go
			chain := t.buildPolicyChain(apiPolicies, op.Policies)
			injected := utils.InjectSystemPolicies(chain, t.systemConfig, nil)
			injected = utils.AppendTrailingSystemPolicies(injected, t.systemConfig, cfg.Kind)
			rdc.PolicyChains[chainKey] = sdkChainToModel(injected)
```

In `builder.go` (~L127), inside `DerivePolicyFromAPIConfig(cfg *models.StoredConfig, ...)`:

```go
				injectedPolicies := utils.InjectSystemPolicies(finalPolicies, systemConfig, props)
				injectedPolicies = utils.AppendTrailingSystemPolicies(injectedPolicies, systemConfig, cfg.Kind)
```

(The Agent transformer's call sites are left alone — not an LLM kind. Confirm `systemConfig` is non-nil-checked the same way; `AppendTrailingSystemPolicies` handles nil.)

- [ ] **Step 4: Run tests**

Run: `cd AP/gateway/gateway-controller && go test ./pkg/utils/ ./pkg/transform/ ./pkg/policy/ -v -run 'SystemPolic|Trailing|UsageBudget|SystemBuildLock|Chain' && go build ./... && go vet ./...`
Expected: PASS; existing chain-order tests (e.g. `TestAgentChainOrderIsSystemThenCommonThenOperation`) unaffected.

- [ ] **Step 5: Commit** (after user approval)

```bash
git -C AP add gateway/gateway-controller/pkg/constants/constants.go gateway/gateway-controller/pkg/utils/system_policies*.go gateway/gateway-controller/pkg/transform gateway/gateway-controller/pkg/policy/builder.go
git -C AP commit -m "gateway-controller: attach the usage-budget system policy to LLM routes"
```

---

### Task 11: Integration test for the management API

**Files:**
- Create: `AP/gateway/it/features/usage-budgets.feature`
- Modify: `AP/gateway/it/suite_test.go` (`getFeaturePaths()` default list, next to the subscription-plan features ~L64–72)

**Interfaces:** uses only the existing generic steps (`gateway/it/steps/http_steps.go`, `steps/assert_steps.go`). Before writing, open `gateway/it/features/secrets.feature` and copy its exact step phrasing for: background, sending a request with a body, and asserting status/JSON fields — adjust the step text below to match the registered regexes exactly.

- [ ] **Step 1: Write the feature**

```gherkin
Feature: Usage budget management API
  Background:
    Given the gateway services are running
    And I authenticate using basic auth as "admin"

  Scenario: Create, read, replace, list and delete a usage budget
    When I set header "Content-Type" to "application/json"
    And I send a POST request to the "gateway-controller" service at "/usage-budgets" with body:
      """
      {"id":"it-app-weekly","scope":"application","metric":"tokens","limit":5000000,
       "window":{"type":"calendar","unit":"week","timeZone":"Asia/Colombo"},
       "filters":{"api":["it-api"]},"message":"Weekly budget used."}
      """
    Then the response status should be 201
    And the JSON response field "id" should be "it-app-weekly"
    And the JSON response field "mode" should be "each"

    When I send a GET request to the "gateway-controller" service at "/usage-budgets/it-app-weekly"
    Then the response status should be 200
    And the JSON response field "window.timeZone" should be "Asia/Colombo"

    When I send a PUT request to the "gateway-controller" service at "/usage-budgets/it-app-weekly" with body:
      """
      {"scope":"application","metric":"cost","limit":12.5,"window":{"type":"rolling","duration":"24h"}}
      """
    Then the response status should be 200
    And the JSON response field "metric" should be "cost"

    When I send a GET request to the "gateway-controller" service at "/usage-budgets"
    Then the response status should be 200

    When I send a DELETE request to the "gateway-controller" service at "/usage-budgets/it-app-weekly"
    Then the response status should be 204
    When I send a GET request to the "gateway-controller" service at "/usage-budgets/it-app-weekly"
    Then the response status should be 404

  Scenario: Invalid budgets are rejected
    When I set header "Content-Type" to "application/json"
    And I send a POST request to the "gateway-controller" service at "/usage-budgets" with body:
      """
      {"id":"it-bad","scope":"project","mode":"total","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}
      """
    Then the response status should be 400

  Scenario: Non-admin users cannot manage budgets
    Given I authenticate using basic auth as "developer"
    When I send a GET request to the "gateway-controller" service at "/usage-budgets"
    Then the response status should be 403
```

(If the IT config has no non-admin basic-auth user, drop the third scenario and rely on the `main_test.go` role-map test from Task 3; check `gateway/it/test-config.toml` `[[controller.auth.basic.users]]`.)

- [ ] **Step 2: Register the feature** in `getFeaturePaths()`.

- [ ] **Step 3: Hand the run to the user.** The IT suite needs fresh gateway images; per Global Constraints, give the user:

```bash
cd AP/gateway && CGO_ENABLED=0 make build-gateway-runtime VERSION=usage-budgets && make build-gateway-controller VERSION=usage-budgets
cd AP/gateway/it && go test -run 'TestFeatures' -v -args -godog.paths=features/usage-budgets.feature
```

(Read `gateway/it/README.md` / the `Makefile` `it` target first and give the exact invocation it documents; the image tags the IT compose file expects may differ.)
Expected: all scenarios pass.

- [ ] **Step 4: Commit** (after user approval)

```bash
git -C AP add gateway/it/features/usage-budgets.feature gateway/it/suite_test.go
git -C AP commit -m "gateway/it: usage budget management API scenarios"
```

---

### Task 12: Live end-to-end check against Moesif, operator guide and release notes

**Files:**
- Create: `AP/gateway/spec/impls/usage-budgets/usage-budgets.md` (operator guide), `AP/gateway/spec/impls/usage-budgets/TESTING.md`

**Interfaces:** whole system. No build-file changes are needed: the runtime image compiles every policy listed in `system-policies/system-build-lock.yaml` (Task 9), and the controller attaches it (Task 10).

- [ ] **Step 1: Write the operator guide** `usage-budgets.md`: what the feature does; prerequisites (Moesif analytics publisher at 100% sampling; `[controller.usage_budgets] enabled = true` with `APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY`, a Moesif management key with `read:events`); that the policy is attached automatically to every LlmProvider/LlmProxy route, after the API's own policies, and to no other kind; one example per pattern — `each` user/month, `total` project/month, rolling 24h cost with a plan filter, per-application weekly with an API filter — as `curl -u admin:… -X POST …/api/management/v1/usage-budgets` bodies in the `window: {type, unit|duration, timeZone}` shape; the 429 response (status, `Retry-After`, `X-Budget-Id`, `X-Budget-Limit`, `X-Budget-Reset`, JSON body); behaviour notes (1–2 min lag and overshoot; tokens = prompt + completion; the `anonymous` user is never blocked; a filtered budget only blocks matching requests; project scope needs a project ID, which LLM providers/proxies deployed from the platform don't carry yet; `keep_last` vs `allow_all`; requests pass while the controller has published no state, e.g. right after a controller restart; every controller replica polls Moesif).

- [ ] **Step 2: Write `TESTING.md`** with the exact live procedure, then give the user the commands (they run builds and the stack):
  1. Build: `cd AP/gateway && CGO_ENABLED=0 make build-gateway-runtime VERSION=usage-budgets && make build-gateway-controller VERSION=usage-budgets` (`build-gateway-runtime` first: the controller image copies the runtime's compiled policy output).
  2. Stack: reuse the earlier `moesif-quota-live` compose layout (controller on host port 29090, runtime 18080, prism mock LLM backend) with images tagged `usage-budgets`, plus env `APIP_GW_ANALYTICS_PUBLISHERS_MOESIF_APPLICATION_ID`, `APIP_GW_USAGE_BUDGETS_MOESIF_MANAGEMENT_API_KEY`, and a config override enabling `[controller.usage_budgets]` with `poll_interval = "15s"`, `cycle_timeout = "10s"`, `request_timeout = "5s"`, `max_staleness = "1m"`. Check host ports with `lsof -i :<port>` and `docker ps` first.
  3. Deploy the LLM provider with basic-auth only (no usage-budget policy in its definition); confirm through the policy-engine admin config dump that its route chains end with `wso2_apip_sys_usage_budget`, and that a REST API deployed alongside has no such entry.
  4. Create budget `e2e-user-daily` (`scope: user`, `metric: tokens`, `limit: 300`, `window: {type: calendar, unit: day}`).
  5. Send three chat completions as `llm-e2e-user` (each ~150 tokens); expect 200s; within ~2 minutes the next request returns 429 with `X-Budget-Id: e2e-user-daily`; another user still gets 200.
  6. `PUT` the budget with `limit: 100000`; within one poll the user gets 200 again (unblock).
  7. `DELETE` the budget; confirm the controller log shows `Published usage budget state` with `over_budget=0`.
  8. Restart only the controller; confirm requests pass until the first cycle, then blocking returns (documents the restart window from Review Focus).
  9. Record observed latencies (usage sent → 429) in TESTING.md.

- [ ] **Step 3: Release-note text** — add to TESTING.md a "Rollout notes" section stating: Postgres/SQL Server deployments must apply the updated `db-scripts` (the `usage_budgets` table, guarded and idempotent) before enabling the feature; SQLite creates it automatically; the Anthropic provider template has no `totalTokens` mapping, so dashboards relied on the collector fix from Task 1; every controller replica polls Moesif (N replicas = N× queries) until leader election is added.

- [ ] **Step 4: Restore build artefacts** the user's build rewrote: `git -C AP status --short` and `git -C AP checkout -- gateway/build-manifest.yaml` if it changed.

- [ ] **Step 5: Commit** (after user approval)

```bash
git -C AP add gateway/spec/impls/usage-budgets gateway/spec/plans/2026-10-07-usage-budgets.md
git -C AP commit -m "docs: usage budgets plan, operator guide and live test procedure"
```
