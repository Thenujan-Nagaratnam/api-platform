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
