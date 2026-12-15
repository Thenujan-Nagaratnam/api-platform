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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/storage"
)

const (
	// LazyResourceTypeUsageBudgetState is the lazy resource type the
	// usage-budget policy reads.
	LazyResourceTypeUsageBudgetState = "UsageBudgetState"
	// StateResourceID is the single resource that carries the whole
	// over-budget set: every lazy-resource write re-sends the full lazy
	// state, so one resource per entity would mean one push per entity.
	StateResourceID = "current"
)

// BuildStateResource converts the over-budget set into the lazy resource the
// policy reads. The returned version depends only on the entries.
func BuildStateResource(entries []Exceeded, generatedAt time.Time) (*storage.LazyResource, string) {
	items := make([]any, 0, len(entries))
	for _, e := range entries {
		item := map[string]any{
			"budgetId": e.BudgetID, "scope": e.Scope, "entityId": e.EntityID,
			"metric": e.Metric, "limit": e.Limit,
		}
		if !e.ResetAt.IsZero() {
			item["resetAt"] = e.ResetAt.UTC().Format(time.RFC3339)
		}
		if e.Message != "" {
			item["message"] = e.Message
		}
		if f := filtersMap(e.Filters); len(f) > 0 {
			item["filters"] = f
		}
		items = append(items, item)
	}
	canonical, _ := json.Marshal(items) // map keys marshal sorted; values are plain JSON types
	sum := sha256.Sum256(canonical)
	version := hex.EncodeToString(sum[:8])
	return &storage.LazyResource{
		ID:           StateResourceID,
		ResourceType: LazyResourceTypeUsageBudgetState,
		Resource: map[string]interface{}{
			"version":     version,
			"generatedAt": generatedAt.UTC().Format(time.RFC3339),
			"entries":     items,
		},
	}, version
}

func filtersMap(f models.UsageBudgetFilters) map[string]any {
	out := map[string]any{}
	if len(f.APIs) > 0 {
		out["api"] = f.APIs
	}
	if len(f.Plans) > 0 {
		out["plan"] = f.Plans
	}
	if len(f.Applications) > 0 {
		out["application"] = f.Applications
	}
	if len(f.Projects) > 0 {
		out["project"] = f.Projects
	}
	return out
}
