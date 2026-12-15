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
	"sync/atomic"
	"time"

	policy "github.com/wso2/api-platform/sdk/core/policy/v1alpha2"
)

const (
	resourceTypeState = "UsageBudgetState"
	stateResourceID   = "current"
)

// entry is one entity that has used up one budget, as published by the
// gateway controller.
type entry struct {
	BudgetID string
	Scope    string
	EntityID string
	Message  string
	Limit    float64
	ResetAt  time.Time
	Filters  map[string][]string
}

type index struct {
	version string
	byScope map[string]map[string][]entry
}

var cachedIndex atomic.Pointer[index]

// currentIndex returns the over-budget set indexed by scope and entity ID, or
// nil when the controller has published none. The parsed index is reused
// until the controller publishes a different version.
func currentIndex() *index {
	res, err := policy.GetLazyResourceStoreInstance().GetResourceByIDAndType(stateResourceID, resourceTypeState)
	if err != nil || res == nil {
		return nil
	}
	version, _ := res.Resource["version"].(string)
	if cached := cachedIndex.Load(); cached != nil && version != "" && cached.version == version {
		return cached
	}
	idx := parseIndex(version, res.Resource)
	cachedIndex.Store(idx)
	return idx
}

func parseIndex(version string, resource map[string]interface{}) *index {
	idx := &index{version: version, byScope: map[string]map[string][]entry{}}
	items, _ := resource["entries"].([]interface{})
	for _, raw := range items {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		e := entry{
			BudgetID: stringOf(m["budgetId"]),
			Scope:    stringOf(m["scope"]),
			EntityID: stringOf(m["entityId"]),
			Message:  stringOf(m["message"]),
		}
		if e.BudgetID == "" || e.Scope == "" || e.EntityID == "" {
			continue
		}
		e.Limit, _ = m["limit"].(float64)
		if t, err := time.Parse(time.RFC3339, stringOf(m["resetAt"])); err == nil {
			e.ResetAt = t
		}
		if filters, ok := m["filters"].(map[string]interface{}); ok {
			e.Filters = map[string][]string{}
			for dim, values := range filters {
				list, _ := values.([]interface{})
				for _, v := range list {
					if s := stringOf(v); s != "" {
						e.Filters[dim] = append(e.Filters[dim], s)
					}
				}
			}
		}
		if idx.byScope[e.Scope] == nil {
			idx.byScope[e.Scope] = map[string][]entry{}
		}
		idx.byScope[e.Scope][e.EntityID] = append(idx.byScope[e.Scope][e.EntityID], e)
	}
	return idx
}

func stringOf(v interface{}) string {
	s, _ := v.(string)
	return s
}
