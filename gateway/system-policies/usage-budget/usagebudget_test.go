/*
 * Copyright (c) 2026, WSO2 LLC. (https://www.wso2.com).
 *
 * WSO2 LLC. licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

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

// An entry published for a window that has since reset must not keep blocking,
// e.g. when Moesif is unreachable across a month boundary (keep_last).
func TestExpiredEntryDoesNotBlock(t *testing.T) {
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	storeState(t, "v-expired", map[string]interface{}{"budgetId": "user-monthly", "scope": "user", "entityId": "alice",
		"metric": "tokens", "limit": float64(1), "resetAt": past})
	if _, ok := blocked(t, newPolicy(t), caller{user: "alice"}); ok {
		t.Fatal("an entry whose window already reset must not block")
	}
}
