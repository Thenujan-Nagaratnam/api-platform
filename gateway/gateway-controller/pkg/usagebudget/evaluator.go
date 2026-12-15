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
