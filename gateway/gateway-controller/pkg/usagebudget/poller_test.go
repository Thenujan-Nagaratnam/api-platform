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

func (panicSource) Usage(context.Context, UsageQuery) (map[string]EntityUsage, error) {
	panic("bad data")
}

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
