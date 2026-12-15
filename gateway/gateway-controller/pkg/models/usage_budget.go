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

	// MaxUsageBudgets caps how many budgets a gateway holds. Each distinct
	// (window, scope, filters) combination is one Moesif query per poll cycle,
	// so an unbounded count would let cycles overrun their time budget and
	// freeze enforcement.
	MaxUsageBudgets = 500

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
