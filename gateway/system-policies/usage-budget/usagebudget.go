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
	now := time.Now()
	for _, scope := range scopeOrder {
		id := ids[scope]
		if id == "" {
			continue
		}
		for _, e := range idx.byScope[scope][id] {
			// An entry from a window that has since reset no longer applies,
			// even if the controller has not published a newer state yet.
			if !e.ResetAt.IsZero() && !now.Before(e.ResetAt) {
				continue
			}
			if !filtersMatch(e.Filters, ids) {
				continue
			}
			slog.Debug("usage-budget: blocking request", "budgetId", e.BudgetID, "scope", e.Scope)
			return budgetExceeded(e, now)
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
