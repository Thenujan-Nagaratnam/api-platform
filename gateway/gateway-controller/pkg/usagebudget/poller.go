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
