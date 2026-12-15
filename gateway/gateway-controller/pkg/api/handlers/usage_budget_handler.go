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
	"fmt"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/wso2/api-platform/common/authenticators"
	api "github.com/wso2/api-platform/gateway/gateway-controller/pkg/api/management"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/api/middleware"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/models"
	"github.com/wso2/api-platform/gateway/gateway-controller/pkg/storage"
	"github.com/wso2/api-platform/httpkit/httputil"
)

// CreateUsageBudget implements ServerInterface.CreateUsageBudget (POST /usage-budgets).
func (s *APIServer) CreateUsageBudget(w http.ResponseWriter, r *http.Request) {
	log := s.usageBudgetLogger(r)
	var req api.UsageBudget
	if err := s.bindRequestBody(r, &req); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Id == nil || *req.Id == "" {
		writeUsageBudgetError(w, http.StatusBadRequest, "id is required")
		return
	}
	b := usageBudgetFromAPI(req, *req.Id)
	b.UUID = uuid.New().String()
	b.CreatedBy = s.usageBudgetActor(r)
	b.UpdatedBy = b.CreatedBy
	models.NormalizeUsageBudget(b)
	if err := models.ValidateUsageBudget(b); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := s.db.ListUsageBudgets()
	if err != nil {
		log.Error("Failed to count usage budgets", slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to save usage budget")
		return
	}
	if len(existing) >= models.MaxUsageBudgets {
		writeUsageBudgetError(w, http.StatusBadRequest, fmt.Sprintf("A gateway can hold at most %d usage budgets", models.MaxUsageBudgets))
		return
	}
	if err := s.db.SaveUsageBudget(b); err != nil {
		if storage.IsConflictError(err) {
			writeUsageBudgetError(w, http.StatusConflict, "A usage budget with this id already exists")
			return
		}
		log.Error("Failed to save usage budget", slog.String("budget_id", b.Handle), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to save usage budget")
		return
	}
	log.Info("Usage budget created", slog.String("budget_id", b.Handle))
	httputil.WriteJSON(w, http.StatusCreated, usageBudgetToAPI(b))
}

// ListUsageBudgets implements ServerInterface.ListUsageBudgets (GET /usage-budgets).
func (s *APIServer) ListUsageBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := s.db.ListUsageBudgets()
	if err != nil {
		s.usageBudgetLogger(r).Error("Failed to list usage budgets", slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to list usage budgets")
		return
	}
	items := make([]api.UsageBudget, 0, len(budgets))
	for _, b := range budgets {
		items = append(items, usageBudgetToAPI(b))
	}
	httputil.WriteJSON(w, http.StatusOK, api.UsageBudgetListResponse{UsageBudgets: items, Count: len(items)})
}

// GetUsageBudget implements ServerInterface.GetUsageBudget (GET /usage-budgets/{budgetId}).
func (s *APIServer) GetUsageBudget(w http.ResponseWriter, r *http.Request, budgetId string) {
	b, err := s.db.GetUsageBudgetByHandle(budgetId)
	if err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		s.usageBudgetLogger(r).Error("Failed to get usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to get usage budget")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, usageBudgetToAPI(b))
}

// UpdateUsageBudget implements ServerInterface.UpdateUsageBudget (PUT /usage-budgets/{budgetId}).
// It replaces every mutable field; omitted optional fields are cleared.
func (s *APIServer) UpdateUsageBudget(w http.ResponseWriter, r *http.Request, budgetId string) {
	log := s.usageBudgetLogger(r)
	existing, err := s.db.GetUsageBudgetByHandle(budgetId)
	if err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		log.Error("Failed to get usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to update usage budget")
		return
	}
	var req api.UsageBudget
	if err := s.bindRequestBody(r, &req); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Id != nil && *req.Id != "" && *req.Id != budgetId {
		writeUsageBudgetError(w, http.StatusBadRequest, "id in the body must match the path")
		return
	}
	b := usageBudgetFromAPI(req, budgetId)
	b.UUID, b.CreatedBy, b.CreatedAt = existing.UUID, existing.CreatedBy, existing.CreatedAt
	b.UpdatedBy = s.usageBudgetActor(r)
	models.NormalizeUsageBudget(b)
	if err := models.ValidateUsageBudget(b); err != nil {
		writeUsageBudgetError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.UpdateUsageBudget(b); err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		log.Error("Failed to update usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to update usage budget")
		return
	}
	log.Info("Usage budget updated", slog.String("budget_id", budgetId))
	httputil.WriteJSON(w, http.StatusOK, usageBudgetToAPI(b))
}

// DeleteUsageBudget implements ServerInterface.DeleteUsageBudget (DELETE /usage-budgets/{budgetId}).
func (s *APIServer) DeleteUsageBudget(w http.ResponseWriter, r *http.Request, budgetId string) {
	if err := s.db.DeleteUsageBudget(budgetId); err != nil {
		if storage.IsNotFoundError(err) {
			writeUsageBudgetError(w, http.StatusNotFound, "Usage budget not found")
			return
		}
		s.usageBudgetLogger(r).Error("Failed to delete usage budget", slog.String("budget_id", budgetId), slog.Any("error", err))
		writeUsageBudgetError(w, http.StatusInternalServerError, "Failed to delete usage budget")
		return
	}
	s.usageBudgetLogger(r).Info("Usage budget deleted", slog.String("budget_id", budgetId))
	w.WriteHeader(http.StatusNoContent)
}

func (s *APIServer) usageBudgetLogger(r *http.Request) *slog.Logger {
	log := middleware.GetLogger(r, s.logger)
	if correlationID := middleware.GetCorrelationID(r); correlationID != "" {
		log = log.With(slog.String("correlation_id", correlationID))
	}
	return log
}

// usageBudgetActor returns the authenticated user for the audit columns, or
// "" when the request carries no auth context (unit tests, auth disabled).
func (s *APIServer) usageBudgetActor(r *http.Request) string {
	if user, ok := authenticators.GetAuthContext(r); ok {
		return user.UserID
	}
	return ""
}

func writeUsageBudgetError(w http.ResponseWriter, status int, message string) {
	httputil.WriteJSON(w, status, api.ErrorResponse{Status: "error", Message: message})
}

func usageBudgetFromAPI(req api.UsageBudget, handle string) *models.UsageBudget {
	b := &models.UsageBudget{
		Handle:     handle,
		Scope:      string(req.Scope),
		Metric:     string(req.Metric),
		Limit:      req.Limit,
		WindowType: string(req.Window.Type),
	}
	if req.Mode != nil {
		b.Mode = string(*req.Mode)
	}
	if req.Target != nil {
		b.Target = *req.Target
	}
	if req.Window.Unit != nil {
		b.WindowUnit = string(*req.Window.Unit)
	}
	if req.Window.Duration != nil {
		b.WindowDuration = *req.Window.Duration
	}
	if req.Window.TimeZone != nil {
		b.TimeZone = *req.Window.TimeZone
	}
	if req.Message != nil {
		b.Message = *req.Message
	}
	if f := req.Filters; f != nil {
		b.Filters = models.UsageBudgetFilters{
			APIs: derefStrings(f.Api), Plans: derefStrings(f.Plan),
			Applications: derefStrings(f.Application), Projects: derefStrings(f.Project),
		}
	}
	return b
}

func usageBudgetToAPI(b *models.UsageBudget) api.UsageBudget {
	mode := api.UsageBudgetMode(b.Mode)
	tz := b.TimeZone
	out := api.UsageBudget{
		Id:        &b.Handle,
		Scope:     api.UsageBudgetScope(b.Scope),
		Mode:      &mode,
		Metric:    api.UsageBudgetMetric(b.Metric),
		Limit:     b.Limit,
		Window:    api.UsageBudgetWindow{Type: api.UsageBudgetWindowType(b.WindowType), TimeZone: &tz},
		CreatedAt: &b.CreatedAt,
		UpdatedAt: &b.UpdatedAt,
	}
	if b.Target != "" {
		out.Target = &b.Target
	}
	if b.WindowUnit != "" {
		unit := api.UsageBudgetWindowUnit(b.WindowUnit)
		out.Window.Unit = &unit
	}
	if b.WindowDuration != "" {
		out.Window.Duration = &b.WindowDuration
	}
	if b.Message != "" {
		out.Message = &b.Message
	}
	if !b.Filters.IsEmpty() {
		out.Filters = &api.UsageBudgetFilters{
			Api: optionalStrings(b.Filters.APIs), Plan: optionalStrings(b.Filters.Plans),
			Application: optionalStrings(b.Filters.Applications), Project: optionalStrings(b.Filters.Projects),
		}
	}
	return out
}

func derefStrings(p *[]string) []string {
	if p == nil {
		return nil
	}
	return append([]string(nil), (*p)...)
}

func optionalStrings(s []string) *[]string {
	if len(s) == 0 {
		return nil
	}
	c := append([]string(nil), s...)
	return &c
}
