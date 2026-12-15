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
		"bad handle":             func(b *UsageBudget) { b.Handle = "User Monthly" },
		"long handle":            func(b *UsageBudget) { b.Handle = strings.Repeat("a", 64) },
		"unknown scope":          func(b *UsageBudget) { b.Scope = "team" },
		"unknown mode":           func(b *UsageBudget) { b.Mode = "shared" },
		"total without target":   func(b *UsageBudget) { b.Mode = UsageBudgetModeTotal },
		"each with target":       func(b *UsageBudget) { b.Target = "proj-1" },
		"unknown metric":         func(b *UsageBudget) { b.Metric = "requests" },
		"zero limit":             func(b *UsageBudget) { b.Limit = 0 },
		"negative limit":         func(b *UsageBudget) { b.Limit = -1 },
		"calendar without unit":  func(b *UsageBudget) { b.WindowUnit = "" },
		"calendar with duration": func(b *UsageBudget) { b.WindowDuration = "24h" },
		"unknown unit":           func(b *UsageBudget) { b.WindowUnit = "year" },
		"rolling without dur":    func(b *UsageBudget) { b.WindowType, b.WindowUnit = UsageBudgetWindowRolling, "" },
		"rolling too short": func(b *UsageBudget) {
			b.WindowType, b.WindowUnit, b.WindowDuration = UsageBudgetWindowRolling, "", "30s"
		},
		"rolling too long": func(b *UsageBudget) {
			b.WindowType, b.WindowUnit, b.WindowDuration = UsageBudgetWindowRolling, "", "2161h"
		},
		"rolling with unit":      func(b *UsageBudget) { b.WindowType, b.WindowDuration = UsageBudgetWindowRolling, "24h" },
		"unknown window type":    func(b *UsageBudget) { b.WindowType = "sliding" },
		"bad time zone":          func(b *UsageBudget) { b.TimeZone = "Mars/Olympus" },
		"empty filter value":     func(b *UsageBudget) { b.Filters.APIs = []string{""} },
		"too many filter values": func(b *UsageBudget) { b.Filters.Plans = make([]string, 101) },
		"message too long":       func(b *UsageBudget) { b.Message = strings.Repeat("m", 1025) },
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
