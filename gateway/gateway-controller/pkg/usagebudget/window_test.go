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
