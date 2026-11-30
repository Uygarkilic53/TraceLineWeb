package controllers

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/internal/telemetry"
)

// TelemetryController handles HTTP requests for workspace audit logs and project telemetry.
type TelemetryController struct {
	service *telemetry.Service
}

// NewTelemetryController constructs a new TelemetryController.
func NewTelemetryController(service *telemetry.Service) *TelemetryController {
	return &TelemetryController{service: service}
}

// ListWorkspaceActivity godoc
// @Summary List workspace audit activity logs
// @Description Returns paginated, filterable workspace audit logs strictly scoped by workspace_id. Accessible by all workspace members.
// @Tags telemetry
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param limit query int false "Page limit (default 25, max 100)"
// @Param offset query int false "Pagination offset (default 0)"
// @Param actor_id query string false "Filter by actor user UUID"
// @Param entity_type query string false "Filter by entity type (workspace, project, member, cycle, issue)"
// @Param action_type query string false "Filter by action type (e.g. ISSUE_CREATED, COMMENT_ADDED)"
// @Param q query string false "Search query across log body, action type, actor name/email, and metadata"
// @Success 200 {object} domain.WorkspaceActivityResponse "Paginated workspace activity logs"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Router /api/v1/workspaces/{slug}/activity [get]
func (ctrl *TelemetryController) ListWorkspaceActivity(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)

	limit := 25
	if raw := c.QueryParam("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "limit must be an integer", nil)
		}
		limit = parsed
	}

	offset := 0
	if raw := c.QueryParam("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "offset must be an integer", nil)
		}
		offset = parsed
	}

	res, err := ctrl.service.ListWorkspaceActivity(c.Request().Context(), workspaceID, domain.WorkspaceActivityFilter{
		Limit:      limit,
		Offset:     offset,
		ActorID:    c.QueryParam("actor_id"),
		EntityType: c.QueryParam("entity_type"),
		ActionType: c.QueryParam("action_type"),
		Query:      c.QueryParam("q"),
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, res)
}

// GetProjectTelemetry godoc
// @Summary Get aggregated project telemetry metrics
// @Description Returns category breakdown, priority breakdown, column WIP utilization, and recent cycle stats for a project.
// @Tags telemetry
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Success 200 {object} domain.ProjectTelemetryResponse "Project telemetry metrics"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Project or workspace not found"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/telemetry [get]
func (ctrl *TelemetryController) GetProjectTelemetry(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	projectID := c.Param("projectId")

	res, err := ctrl.service.GetProjectTelemetry(c.Request().Context(), workspaceID, projectID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, res)
}
