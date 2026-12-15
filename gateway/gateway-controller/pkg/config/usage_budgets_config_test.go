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

package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validUsageBudgetsConfig() UsageBudgetsConfig {
	cfg := defaultConfig().Controller.UsageBudgets
	cfg.Enabled = true
	cfg.MoesifManagementAPIKey = "key"
	return cfg
}

func TestUsageBudgetsConfigDefaultsAreValidWhenDisabled(t *testing.T) {
	cfg := defaultConfig()
	assert.False(t, cfg.Controller.UsageBudgets.Enabled)
	assert.NoError(t, cfg.validateUsageBudgetsConfig())
}

func TestUsageBudgetsConfigValidation(t *testing.T) {
	cases := map[string]func(c *UsageBudgetsConfig){
		"missing key":          func(c *UsageBudgetsConfig) { c.MoesifManagementAPIKey = "" },
		"placeholder key":      func(c *UsageBudgetsConfig) { c.MoesifManagementAPIKey = "  " },
		"http base url":        func(c *UsageBudgetsConfig) { c.MoesifBaseURL = "http://api.moesif.com" },
		"no host":              func(c *UsageBudgetsConfig) { c.MoesifBaseURL = "https://" },
		"interval too short":   func(c *UsageBudgetsConfig) { c.PollInterval = 10 * time.Second },
		"cycle >= interval":    func(c *UsageBudgetsConfig) { c.CycleTimeout = c.PollInterval },
		"request > cycle":      func(c *UsageBudgetsConfig) { c.RequestTimeout = c.CycleTimeout + time.Second },
		"zero request timeout": func(c *UsageBudgetsConfig) { c.RequestTimeout = 0 },
		"zero max bytes":       func(c *UsageBudgetsConfig) { c.MaxResponseBytes = 0 },
		"zero max pages":       func(c *UsageBudgetsConfig) { c.MaxPages = 0 },
		"staleness < interval": func(c *UsageBudgetsConfig) { c.MaxStaleness = c.PollInterval - time.Second },
		"bad on_stale":         func(c *UsageBudgetsConfig) { c.OnStale = "block_all" },
		"zero max entries":     func(c *UsageBudgetsConfig) { c.MaxStateEntries = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := defaultConfig()
			cfg.Controller.UsageBudgets = validUsageBudgetsConfig()
			mutate(&cfg.Controller.UsageBudgets)
			assert.Error(t, cfg.validateUsageBudgetsConfig())
		})
	}
	cfg := defaultConfig()
	cfg.Controller.UsageBudgets = validUsageBudgetsConfig()
	assert.NoError(t, cfg.validateUsageBudgetsConfig())
}

func TestUsageBudgetsConfigErrorNeverContainsKey(t *testing.T) {
	cfg := defaultConfig()
	cfg.Controller.UsageBudgets = validUsageBudgetsConfig()
	cfg.Controller.UsageBudgets.MoesifManagementAPIKey = "super-secret"
	cfg.Controller.UsageBudgets.MoesifBaseURL = "ftp://x"
	err := cfg.validateUsageBudgetsConfig()
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "super-secret")
}

// The shipped template must load with usage budgets present but disabled, and
// with the documented defaults, so enabling the feature is a one-line change.
func TestShippedTemplateUsageBudgetsSection(t *testing.T) {
	t.Setenv("APIP_GW_CONTROLLER_AUTH_BASIC_ADMIN_USERNAME", "admin")
	t.Setenv("APIP_GW_CONTROLLER_AUTH_BASIC_ADMIN_PASSWORD_HASH", "$2a$10$abcdefghijklmnopqrstuuJ8aJ6JYfQ3vBq0wFz5mQyR1Qy4dZ5mK")
	cfg, err := LoadConfig("../../../configs/config-template.toml")
	require.NoError(t, err)
	ub := cfg.Controller.UsageBudgets
	assert.False(t, ub.Enabled)
	assert.Equal(t, "https://api.moesif.com", ub.MoesifBaseURL)
	assert.Equal(t, 60*time.Second, ub.PollInterval)
	assert.Equal(t, "keep_last", ub.OnStale)
	assert.Equal(t, 20000, ub.MaxStateEntries)
}
