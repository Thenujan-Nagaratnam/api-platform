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
		"user_id.raw":            {"alice": {Tokens: 1200}, "bob": {Tokens: 999}, "anonymous": {Tokens: 1e9}},
		"metadata.projectId.raw": {"proj-a": {Tokens: 100, Cost: 30}, "proj-b": {Cost: 99}},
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
