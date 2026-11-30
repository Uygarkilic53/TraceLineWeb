package controllers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	_ "traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/internal/project"
)

// ProjectController handles HTTP requests for projects, columns, and board views.
type ProjectController struct {
	service *project.Service
}

// NewProjectController constructs a new ProjectController.
func NewProjectController(service *project.Service) *ProjectController {
	return &ProjectController{service: service}
}

// CreateProjectRequest represents payload to create a new project.
type CreateProjectRequest struct {
	Name        string  `json:"name" example:"Engineering Core"`
	Key         string  `json:"key" example:"ENG"`
	Description *string `json:"description,omitempty" example:"Main engineering tracking board"`
}

// CreateProject godoc
// @Summary Create a new project in a workspace
// @Description Creates a new project, seeds 4 default Kanban columns (Backlog, Todo, In Progress, Done), and logs activity. Restricted to owner and admin roles.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param request body CreateProjectRequest true "Project Creation Payload"
// @Success 201 {object} domain.Project "Project created successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Project key already exists in workspace"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/projects [post]
func (ctrl *ProjectController) CreateProject(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)

	var req CreateProjectRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	p, err := ctrl.service.CreateProject(c.Request().Context(), workspaceID, actorUserID, project.CreateProjectInput{
		Name:        req.Name,
		Key:         req.Key,
		Description: req.Description,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, p)
}

// ListProjects godoc
// @Summary List all projects in a workspace
// @Description Returns all projects belonging to the active workspace. Accessible by any workspace member.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Success 200 {array} domain.Project "List of projects"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/projects [get]
func (ctrl *ProjectController) ListProjects(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)

	projects, err := ctrl.service.ListProjects(c.Request().Context(), workspaceID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, projects)
}

// GetBoard godoc
// @Summary Get project board snapshot
// @Description Returns a composite board snapshot including project details, ordered columns, issues with assignees and labels, and workspace labels.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Success 200 {object} domain.BoardResponse "Composite board view"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Project not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/board [get]
func (ctrl *ProjectController) GetBoard(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	projectID := c.Param("projectId")

	board, err := ctrl.service.GetBoard(c.Request().Context(), workspaceID, projectID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, board)
}

// UpdateColumnWIPLimitRequest represents payload to update a column's WIP limit.
type UpdateColumnWIPLimitRequest struct {
	WipLimit         *int    `json:"wip_limit" example:"3"`
	ClientMutationID *string `json:"client_mutation_id,omitempty" example:"mut-123"`
}

func (r *UpdateColumnWIPLimitRequest) UnmarshalJSON(data []byte) error {
	type Alias UpdateColumnWIPLimitRequest
	aux := &struct {
		WipLimitCamel         *int    `json:"wipLimit"`
		ClientMutationIDCamel *string `json:"clientMutationId"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.WipLimit == nil && aux.WipLimitCamel != nil {
		r.WipLimit = aux.WipLimitCamel
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// UpdateColumnWIPLimit godoc
// @Summary Update a column's WIP limit
// @Description Updates the WIP limit (0 = unlimited) for a Kanban column scoped to the workspace and project, records an activity log entry, and broadcasts a COLUMN_UPDATED realtime event. Restricted strictly to workspace owner role.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param columnId path string true "Column UUID"
// @Param client_mutation_id header string false "Optional client mutation UUID for WS echo suppression"
// @Param request body UpdateColumnWIPLimitRequest true "Column WIP Limit Payload"
// @Success 200 {object} domain.Column "Updated column"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: owner role required"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace, project, or column not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/columns/{columnId} [patch]
func (ctrl *ProjectController) UpdateColumnWIPLimit(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := c.Param("projectId")
	columnID := c.Param("columnId")

	var req UpdateColumnWIPLimitRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}
	if req.WipLimit == nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "wip_limit is required", nil)
	}
	if *req.WipLimit < 0 {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "wip_limit must be >= 0", nil)
	}

	clientMutationID := resolveClientMutationID(c, req.ClientMutationID)

	updated, err := ctrl.service.UpdateColumnWIPLimit(c.Request().Context(), workspaceID, projectID, columnID, actorUserID, project.UpdateColumnWIPLimitInput{
		WipLimit:         *req.WipLimit,
		ClientMutationID: clientMutationID,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, updated)
}

func resolveClientMutationID(c echo.Context, bodyVal *string) *string {
	if bodyVal != nil {
		if trimmed := strings.TrimSpace(*bodyVal); trimmed != "" {
			return &trimmed
		}
	}
	for _, header := range []string{"client_mutation_id", "X-Client-Mutation-ID", middleware.HeaderXRequestID} {
		if raw := strings.TrimSpace(c.Request().Header.Get(header)); raw != "" {
			return &raw
		}
	}
	return nil
}
