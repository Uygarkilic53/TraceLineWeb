package controllers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"traceline/internal/cycle"
	_ "traceline/internal/domain"
	"traceline/internal/middleware"
)

// CycleController handles HTTP requests for project cycles.
type CycleController struct {
	service *cycle.Service
}

// NewCycleController constructs a new CycleController.
func NewCycleController(service *cycle.Service) *CycleController {
	return &CycleController{service: service}
}

// CreateCycleRequest represents the payload for creating a sprint cycle.
type CreateCycleRequest struct {
	Name      string  `json:"name" example:"Sprint 24"`
	StartDate *string `json:"start_date,omitempty" example:"2026-12-01T00:00:00Z"`
	EndDate   *string `json:"end_date,omitempty" example:"2026-12-14T23:59:59Z"`
	Status    string  `json:"status,omitempty" example:"upcoming" enums:"upcoming,active"`
}

func (r *CreateCycleRequest) UnmarshalJSON(data []byte) error {
	type Alias CreateCycleRequest
	aux := &struct {
		StartDateCamel *string `json:"startDate"`
		EndDateCamel   *string `json:"endDate"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.StartDate == nil && aux.StartDateCamel != nil {
		r.StartDate = aux.StartDateCamel
	}
	if r.EndDate == nil && aux.EndDateCamel != nil {
		r.EndDate = aux.EndDateCamel
	}
	return nil
}

// UpdateCycleRequest represents the partial update payload for a cycle.
type UpdateCycleRequest struct {
	Name         *string `json:"name,omitempty" example:"Sprint 24 — Core"`
	StartDate    *string `json:"start_date,omitempty" example:"2026-12-01T00:00:00Z"`
	EndDate      *string `json:"end_date,omitempty" example:"2026-12-14T23:59:59Z"`
	Status       *string `json:"status,omitempty" example:"active" enums:"upcoming,active,completed"`
	SetStartDate bool    `json:"-"`
	SetEndDate   bool    `json:"-"`
}

func (r *UpdateCycleRequest) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if _, ok := raw["start_date"]; ok {
		r.SetStartDate = true
	} else if _, ok := raw["startDate"]; ok {
		r.SetStartDate = true
	}
	if _, ok := raw["end_date"]; ok {
		r.SetEndDate = true
	} else if _, ok := raw["endDate"]; ok {
		r.SetEndDate = true
	}

	type Alias UpdateCycleRequest
	aux := &struct {
		StartDateCamel *string `json:"startDate"`
		EndDateCamel   *string `json:"endDate"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.StartDate == nil && aux.StartDateCamel != nil {
		r.StartDate = aux.StartDateCamel
	}
	if r.EndDate == nil && aux.EndDateCamel != nil {
		r.EndDate = aux.EndDateCamel
	}
	return nil
}

func parseFlexibleDatePtr(s *string) (*time.Time, error) {
	if s == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		utc := t.UTC()
		return &utc, nil
	}
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		utc := t.UTC()
		return &utc, nil
	}
	return nil, fmt.Errorf("invalid date format (expected RFC3339 or YYYY-MM-DD)")
}

// ListCycles godoc
// @Summary List cycles in a project
// @Description Returns all cycles for a project with aggregated issue/point stats, optionally filtered by status.
// @Tags cycles
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param status query string false "Optional cycle status filter" Enums(upcoming, active, completed)
// @Success 200 {array} domain.CycleWithStats "List of cycles with stats"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid status filter"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Project or workspace not found"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/cycles [get]
func (ctrl *CycleController) ListCycles(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	projectID := c.Param("projectId")

	var statusFilter *string
	if raw := c.QueryParam("status"); raw != "" {
		statusFilter = &raw
	}

	cycles, err := ctrl.service.ListCycles(c.Request().Context(), workspaceID, projectID, statusFilter)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, cycles)
}

// CreateCycle godoc
// @Summary Create a new sprint cycle
// @Description Creates a new cycle (defaulting to upcoming; active allowed if no other active cycle exists) and logs CYCLE_CREATED. Restricted to owner, admin, and member roles.
// @Tags cycles
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param request body CreateCycleRequest true "Cycle Creation Payload"
// @Success 201 {object} domain.CycleWithStats "Cycle created successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Project or workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Active cycle already exists for project"
// @Failure 422 {object} middleware.ErrorEnvelope "Invalid cycle status transition"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/cycles [post]
func (ctrl *CycleController) CreateCycle(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := c.Param("projectId")

	var req CreateCycleRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	startDate, err := parseFlexibleDatePtr(req.StartDate)
	if err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid start_date: "+err.Error(), nil)
	}
	endDate, err := parseFlexibleDatePtr(req.EndDate)
	if err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid end_date: "+err.Error(), nil)
	}

	created, err := ctrl.service.CreateCycle(c.Request().Context(), workspaceID, projectID, actorUserID, cycle.CreateCycleInput{
		Name:      req.Name,
		StartDate: startDate,
		EndDate:   endDate,
		Status:    req.Status,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, created)
}

// GetCycle godoc
// @Summary Get cycle details and assigned issues
// @Description Retrieves a cycle with aggregated metrics and all issues assigned to it.
// @Tags cycles
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param cycleId path string true "Cycle UUID"
// @Success 200 {object} domain.CycleDetailResponse "Cycle details and assigned issues"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Cycle or workspace not found"
// @Router /api/v1/workspaces/{slug}/cycles/{cycleId} [get]
func (ctrl *CycleController) GetCycle(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	cycleID := c.Param("cycleId")

	detail, err := ctrl.service.GetCycle(c.Request().Context(), workspaceID, cycleID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, detail)
}

// UpdateCycle godoc
// @Summary Update cycle metadata or transition status
// @Description Updates cycle fields and enforces strict one-way transitions (upcoming -> active -> completed) with single-active-cycle protection. Restricted to owner, admin, and member roles.
// @Tags cycles
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param cycleId path string true "Cycle UUID"
// @Param request body UpdateCycleRequest true "Cycle Update Payload"
// @Success 200 {object} domain.CycleWithStats "Cycle updated successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Cycle or workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Active cycle already exists for project"
// @Failure 422 {object} middleware.ErrorEnvelope "Invalid cycle status transition"
// @Router /api/v1/workspaces/{slug}/cycles/{cycleId} [patch]
func (ctrl *CycleController) UpdateCycle(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	cycleID := c.Param("cycleId")

	var req UpdateCycleRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	var startDate *time.Time
	if req.SetStartDate {
		parsed, err := parseFlexibleDatePtr(req.StartDate)
		if err != nil {
			return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid start_date: "+err.Error(), nil)
		}
		startDate = parsed
	}
	var endDate *time.Time
	if req.SetEndDate {
		parsed, err := parseFlexibleDatePtr(req.EndDate)
		if err != nil {
			return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid end_date: "+err.Error(), nil)
		}
		endDate = parsed
	}

	updated, err := ctrl.service.UpdateCycle(c.Request().Context(), workspaceID, cycleID, actorUserID, cycle.UpdateCycleInput{
		Name:         req.Name,
		SetStartDate: req.SetStartDate,
		StartDate:    startDate,
		SetEndDate:   req.SetEndDate,
		EndDate:      endDate,
		Status:       req.Status,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, updated)
}

// DeleteCycle godoc
// @Summary Delete a sprint cycle
// @Description Deletes a cycle scoped by workspace_id (unassigning issues via ON DELETE SET NULL) and logs CYCLE_DELETED. Restricted to owner, admin, and member roles.
// @Tags cycles
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param cycleId path string true "Cycle UUID"
// @Success 204 "Cycle deleted"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Cycle or workspace not found"
// @Router /api/v1/workspaces/{slug}/cycles/{cycleId} [delete]
func (ctrl *CycleController) DeleteCycle(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	cycleID := c.Param("cycleId")

	if err := ctrl.service.DeleteCycle(c.Request().Context(), workspaceID, cycleID, actorUserID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}
