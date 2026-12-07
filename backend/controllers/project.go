package controllers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"traceline/internal/domain"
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

// UpdateColumnWIPLimit godoc (legacy entrypoint retained for direct unit tests; HTTP route delegates to UpdateColumn)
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

// CreateLabelRequest represents payload to create or update a workspace label.
type CreateLabelRequest struct {
	Name          string  `json:"name" example:"Backend"`
	ColorHex      string  `json:"color_hex,omitempty" example:"#4F46E5"`
	ColorHexCamel string  `json:"-"`
}

func (r *CreateLabelRequest) UnmarshalJSON(data []byte) error {
	type Alias CreateLabelRequest
	aux := &struct {
		ColorHexCamel string `json:"colorHex"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.ColorHex == "" && aux.ColorHexCamel != "" {
		r.ColorHex = aux.ColorHexCamel
	}
	return nil
}

// UpdateLabelRequest represents payload to update a workspace label.
type UpdateLabelRequest struct {
	Name     *string `json:"name,omitempty"`
	ColorHex *string `json:"color_hex,omitempty"`
}

func (r *UpdateLabelRequest) UnmarshalJSON(data []byte) error {
	type Alias UpdateLabelRequest
	aux := &struct {
		ColorHexCamel *string `json:"colorHex"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.ColorHex == nil && aux.ColorHexCamel != nil {
		r.ColorHex = aux.ColorHexCamel
	}
	return nil
}

// ListLabels godoc
// @Summary List workspace labels
// @Description Returns all labels scoped to the active workspace.
// @Tags labels
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Success 200 {array} domain.Label
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Router /api/v1/workspaces/{slug}/labels [get]
func (ctrl *ProjectController) ListLabels(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	labels, err := ctrl.service.ListLabels(c.Request().Context(), workspaceID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, labels)
}

// CreateLabel godoc
// @Summary Create a workspace label
// @Description Creates a workspace-scoped label. Restricted to owner, admin, and member roles.
// @Tags labels
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param request body CreateLabelRequest true "Label Payload"
// @Success 201 {object} domain.Label
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 409 {object} middleware.ErrorEnvelope "Label name already exists"
// @Router /api/v1/workspaces/{slug}/labels [post]
func (ctrl *ProjectController) CreateLabel(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	var req CreateLabelRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}
	lbl, err := ctrl.service.CreateLabel(c.Request().Context(), workspaceID, project.CreateLabelInput{
		Name:     req.Name,
		ColorHex: req.ColorHex,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusCreated, lbl)
}

// UpdateLabel godoc
// @Summary Update a workspace label
// @Description Updates a workspace label's name or color_hex. Restricted to owner, admin, and member roles.
// @Tags labels
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param labelId path string true "Label UUID"
// @Param request body UpdateLabelRequest true "Update Label Payload"
// @Success 200 {object} domain.Label
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Label not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Label name already exists"
// @Router /api/v1/workspaces/{slug}/labels/{labelId} [patch]
func (ctrl *ProjectController) UpdateLabel(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	labelID := c.Param("labelId")
	var req UpdateLabelRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}
	lbl, err := ctrl.service.UpdateLabel(c.Request().Context(), workspaceID, labelID, project.UpdateLabelInput{
		Name:     req.Name,
		ColorHex: req.ColorHex,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, lbl)
}

// DeleteLabel godoc
// @Summary Delete a workspace label
// @Description Deletes a workspace label and detaches it from issues. Restricted to owner, admin, and member roles.
// @Tags labels
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param labelId path string true "Label UUID"
// @Success 204 "Label deleted"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Label not found"
// @Router /api/v1/workspaces/{slug}/labels/{labelId} [delete]
func (ctrl *ProjectController) DeleteLabel(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	labelID := c.Param("labelId")
	if err := ctrl.service.DeleteLabel(c.Request().Context(), workspaceID, labelID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}

// UpdateProjectRequest represents payload to update project name or description.
type UpdateProjectRequest struct {
	Name             *string `json:"name,omitempty"`
	Description      *string `json:"description,omitempty"`
	ClearDescription bool    `json:"-"`
}

func (r *UpdateProjectRequest) UnmarshalJSON(data []byte) error {
	type Alias UpdateProjectRequest
	if err := json.Unmarshal(data, (*Alias)(r)); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err == nil {
		if v, ok := raw["description"]; ok && string(v) == "null" {
			r.ClearDescription = true
		}
	}
	return nil
}

// UpdateProject godoc
// @Summary Update project settings
// @Description Updates a project's name or description. Restricted to owner and admin roles.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param request body UpdateProjectRequest true "Update Project Payload"
// @Success 200 {object} domain.Project
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 403 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Router /api/v1/workspaces/{slug}/projects/{projectId} [patch]
func (ctrl *ProjectController) UpdateProject(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := c.Param("projectId")

	var req UpdateProjectRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	updated, err := ctrl.service.UpdateProject(c.Request().Context(), workspaceID, projectID, actorUserID, project.UpdateProjectInput{
		Name:             req.Name,
		Description:      req.Description,
		ClearDescription: req.ClearDescription,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, updated)
}

// DeleteProject godoc
// @Summary Permanently delete a project
// @Description Deletes a project along with all nested columns and issues. Restricted to owner and admin roles.
// @Tags projects
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Success 204 "Project deleted"
// @Failure 403 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Router /api/v1/workspaces/{slug}/projects/{projectId} [delete]
func (ctrl *ProjectController) DeleteProject(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	projectID := c.Param("projectId")

	if err := ctrl.service.DeleteProject(c.Request().Context(), workspaceID, projectID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}

// CreateColumnRequest represents payload to create a board column.
type CreateColumnRequest struct {
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	Position         *float64 `json:"position,omitempty"`
	WipLimit         *int     `json:"wip_limit,omitempty"`
	ClientMutationID *string  `json:"client_mutation_id,omitempty"`
}

func (r *CreateColumnRequest) UnmarshalJSON(data []byte) error {
	type Alias CreateColumnRequest
	aux := &struct {
		WipLimitCamel         *int    `json:"wipLimit"`
		ClientMutationIDCamel *string `json:"clientMutationId"`
		*Alias
	}{Alias: (*Alias)(r)}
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

// CreateColumn godoc
// @Summary Create a board column
// @Description Adds a new column to a project board and broadcasts COLUMN_UPDATED. Restricted to owner and admin roles.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param request body CreateColumnRequest true "Create Column Payload"
// @Success 201 {object} domain.Column
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 403 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/columns [post]
func (ctrl *ProjectController) CreateColumn(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := c.Param("projectId")

	var req CreateColumnRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	col, err := ctrl.service.CreateColumn(c.Request().Context(), workspaceID, projectID, actorUserID, project.CreateColumnInput{
		Name:             req.Name,
		Category:         req.Category,
		Position:         req.Position,
		WipLimit:         req.WipLimit,
		ClientMutationID: resolveClientMutationID(c, req.ClientMutationID),
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusCreated, col)
}

// UpdateColumnRequest represents payload to update column properties and/or WIP limit.
type UpdateColumnRequest struct {
	Name             *string  `json:"name,omitempty"`
	Category         *string  `json:"category,omitempty"`
	Position         *float64 `json:"position,omitempty"`
	WipLimit         *int     `json:"wip_limit,omitempty"`
	ClientMutationID *string  `json:"client_mutation_id,omitempty"`
}

func (r *UpdateColumnRequest) UnmarshalJSON(data []byte) error {
	type Alias UpdateColumnRequest
	aux := &struct {
		WipLimitCamel         *int    `json:"wipLimit"`
		ClientMutationIDCamel *string `json:"clientMutationId"`
		*Alias
	}{Alias: (*Alias)(r)}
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

// UpdateColumn godoc
// @Summary Update a board column
// @Description Updates column name, category, position, or WIP limit. Owners and admins may edit name/category/position; changing wip_limit requires owner role.
// @Tags projects
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param columnId path string true "Column UUID"
// @Param request body UpdateColumnRequest true "Update Column Payload"
// @Success 200 {object} domain.Column
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 403 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/columns/{columnId} [patch]
func (ctrl *ProjectController) UpdateColumn(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	actorRole, _ := c.Get(middleware.ContextKeyWorkspaceRole).(string)
	projectID := c.Param("projectId")
	columnID := c.Param("columnId")

	var req UpdateColumnRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	if req.WipLimit != nil && actorRole != domain.RoleOwner {
		return middleware.ErrorResponse(c, http.StatusForbidden, "FORBIDDEN", "Only workspace owners can update column WIP limits", nil)
	}
	if req.Name == nil && req.Category == nil && req.Position == nil && req.WipLimit == nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "At least one of name, category, position, or wip_limit is required", nil)
	}
	if req.WipLimit != nil && *req.WipLimit < 0 {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "wip_limit must be >= 0", nil)
	}

	clientMutationID := resolveClientMutationID(c, req.ClientMutationID)

	if req.WipLimit != nil && req.Name == nil && req.Category == nil && req.Position == nil {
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

	updated, err := ctrl.service.UpdateColumn(c.Request().Context(), workspaceID, projectID, columnID, actorUserID, project.UpdateColumnInput{
		Name:             req.Name,
		Category:         req.Category,
		Position:         req.Position,
		WipLimit:         req.WipLimit,
		ClientMutationID: clientMutationID,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, updated)
}

// DeleteColumn godoc
// @Summary Delete an empty board column
// @Description Deletes a column from a project board (fails with 422 COLUMN_NOT_EMPTY if any issue including archived belongs to it) and broadcasts COLUMN_DELETED. Restricted to owner and admin roles.
// @Tags projects
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param columnId path string true "Column UUID"
// @Success 204 "Column deleted"
// @Failure 403 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Failure 422 {object} middleware.ErrorEnvelope
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/columns/{columnId} [delete]
func (ctrl *ProjectController) DeleteColumn(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := c.Param("projectId")
	columnID := c.Param("columnId")

	if err := ctrl.service.DeleteColumn(c.Request().Context(), workspaceID, projectID, columnID, actorUserID, resolveClientMutationID(c, nil)); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}
