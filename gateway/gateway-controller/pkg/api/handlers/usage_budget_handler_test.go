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

package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/wso2/api-platform/gateway/gateway-controller/pkg/api/management"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
)

const budgetJSON = `{"id":"app-weekly","scope":"application","metric":"tokens","limit":5000000,
  "window":{"type":"calendar","unit":"week","timeZone":"Asia/Colombo"},
  "filters":{"api":["gpt4o-proxy"]},"message":"Weekly budget used."}`

func TestCreateAndGetUsageBudget(t *testing.T) {
	db := NewMockStorage()
	server := createTestAPIServerWithDB(db)

	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var created api.UsageBudget
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(t, "app-weekly", *created.Id)
	assert.Equal(t, "each", string(*created.Mode))
	assert.NotNil(t, created.CreatedAt)

	stored, err := db.GetUsageBudgetByHandle("app-weekly")
	require.NoError(t, err)
	assert.Equal(t, "Asia/Colombo", stored.TimeZone)
	assert.Equal(t, []string{"gpt4o-proxy"}, stored.Filters.APIs)
	assert.NotEmpty(t, stored.UUID)

	w, r = createTestContextWithHeader(http.MethodGet, "/usage-budgets/app-weekly", nil, nil)
	server.GetUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCreateUsageBudgetAcceptsYAML(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	body := "id: proj-total\nscope: project\nmode: total\ntarget: proj-7f3a\nmetric: cost\nlimit: 25.5\nwindow:\n  type: rolling\n  duration: 24h\n"
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(body), map[string]string{"Content-Type": "application/yaml"})
	server.CreateUsageBudget(w, r)
	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
}

func TestCreateUsageBudgetValidation(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	for name, body := range map[string]string{
		"malformed":       `{`,
		"missing id":      `{"scope":"user","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}`,
		"total no target": `{"id":"x","scope":"project","mode":"total","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}`,
		"zero limit":      `{"id":"x","scope":"user","metric":"tokens","limit":0,"window":{"type":"calendar","unit":"day"}}`,
		"bad tz":          `{"id":"x","scope":"user","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day","timeZone":"Nowhere/X"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(body), map[string]string{"Content-Type": "application/json"})
			server.CreateUsageBudget(w, r)
			assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		})
	}
}

func TestCreateUsageBudgetConflict(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	for _, want := range []int{http.StatusCreated, http.StatusConflict} {
		w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
		server.CreateUsageBudget(w, r)
		assert.Equal(t, want, w.Code)
	}
}

func TestUpdateAndDeleteUsageBudget(t *testing.T) {
	db := NewMockStorage()
	server := createTestAPIServerWithDB(db)
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)
	require.Equal(t, http.StatusCreated, w.Code)

	replace := `{"scope":"application","metric":"cost","limit":12.5,"window":{"type":"calendar","unit":"month"}}`
	w, r = createTestContextWithHeader(http.MethodPut, "/usage-budgets/app-weekly", []byte(replace), map[string]string{"Content-Type": "application/json"})
	server.UpdateUsageBudget(w, r, "app-weekly")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	stored, _ := db.GetUsageBudgetByHandle("app-weekly")
	assert.Equal(t, "cost", stored.Metric)
	assert.True(t, stored.Filters.IsEmpty(), "PUT replaces the whole budget")

	mismatch := `{"id":"other","scope":"user","metric":"tokens","limit":1,"window":{"type":"calendar","unit":"day"}}`
	w, r = createTestContextWithHeader(http.MethodPut, "/usage-budgets/app-weekly", []byte(mismatch), map[string]string{"Content-Type": "application/json"})
	server.UpdateUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	w, r = createTestContextWithHeader(http.MethodPut, "/usage-budgets/missing", []byte(replace), map[string]string{"Content-Type": "application/json"})
	server.UpdateUsageBudget(w, r, "missing")
	assert.Equal(t, http.StatusNotFound, w.Code)

	w, r = createTestContextWithHeader(http.MethodDelete, "/usage-budgets/app-weekly", nil, nil)
	server.DeleteUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusNoContent, w.Code)
	w, r = createTestContextWithHeader(http.MethodDelete, "/usage-budgets/app-weekly", nil, nil)
	server.DeleteUsageBudget(w, r, "app-weekly")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestListUsageBudgets(t *testing.T) {
	server := createTestAPIServerWithDB(NewMockStorage())
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)

	w, r = createTestContextWithHeader(http.MethodGet, "/usage-budgets", nil, nil)
	server.ListUsageBudgets(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	var list api.UsageBudgetListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	assert.Equal(t, 1, list.Count)
	assert.Equal(t, "app-weekly", *list.UsageBudgets[0].Id)
}

// Every distinct budget window/filter/scope is a Moesif query in each poll
// cycle, so the number of budgets is capped to keep a cycle bounded.
func TestCreateUsageBudgetRejectedAtCap(t *testing.T) {
	db := NewMockStorage()
	for i := 0; i < models.MaxUsageBudgets; i++ {
		id := fmt.Sprintf("b-%d", i)
		db.usageBudgets[id] = &models.UsageBudget{Handle: id}
	}
	server := createTestAPIServerWithDB(db)
	w, r := createTestContextWithHeader(http.MethodPost, "/usage-budgets", []byte(budgetJSON), map[string]string{"Content-Type": "application/json"})
	server.CreateUsageBudget(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	_, err := db.GetUsageBudgetByHandle("app-weekly")
	assert.Error(t, err)
}
