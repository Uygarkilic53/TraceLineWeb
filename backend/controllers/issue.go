package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"traceline/internal/domain"
	"traceline/internal/issue"
	"traceline/internal/middleware"
)

// IssueController handles HTTP requests for issue creation, details, and activity logs.
type IssueController struct {
	service *issue.Service
}

// NewIssueController constructs a new IssueController.
func NewIssueController(service *issue.Service) *IssueController {
	return &IssueController{service: service}
}

// CreateIssueRequest represents payload for creating a task card.
type CreateIssueRequest struct {
	Title            string   `json:"title" example:"Implement authentication flow"`
	Description      *string  `json:"description,omitempty" example:"Detailed breakdown of JWT refresh tokens"`
	ColumnID         string   `json:"column_id" example:"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"`
	CycleID          *string  `json:"cycle_id,omitempty" example:"c2eebc99-9c0b-4ef8-bb6d-6bb9bd380a33"`
	Priority         string   `json:"priority,omitempty" example:"high" enums:"urgent,high,medium,low,none"`
	AssigneeID       *string  `json:"assignee_id,omitempty" example:"b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22"`
	DueDate          *string  `json:"due_date,omitempty" example:"2026-12-31"`
	EstimatePoints   *int     `json:"estimate_points,omitempty" example:"5"`
	LabelIDs         []string `json:"label_ids,omitempty"`
	ClientMutationID *string  `json:"client_mutation_id,omitempty" example:"mut-123"`
}

func (r *CreateIssueRequest) UnmarshalJSON(data []byte) error {
	type Alias CreateIssueRequest
	aux := &struct {
		ColumnIDCamel         string   `json:"columnId"`
		CycleIDCamel          *string  `json:"cycleId"`
		AssigneeIDCamel       *string  `json:"assigneeId"`
		DueDateCamel          *string  `json:"dueDate"`
		EstimatePointsCamel   *int     `json:"estimatePoints"`
		LabelIDsCamel         []string `json:"labelIds"`
		ClientMutationIDCamel *string  `json:"clientMutationId"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.ColumnID == "" && aux.ColumnIDCamel != "" {
		r.ColumnID = aux.ColumnIDCamel
	}
	if r.CycleID == nil && aux.CycleIDCamel != nil {
		r.CycleID = aux.CycleIDCamel
	}
	if r.AssigneeID == nil && aux.AssigneeIDCamel != nil {
		r.AssigneeID = aux.AssigneeIDCamel
	}
	if r.DueDate == nil && aux.DueDateCamel != nil {
		r.DueDate = aux.DueDateCamel
	}
	if r.EstimatePoints == nil && aux.EstimatePointsCamel != nil {
		r.EstimatePoints = aux.EstimatePointsCamel
	}
	if len(r.LabelIDs) == 0 && len(aux.LabelIDsCamel) > 0 {
		r.LabelIDs = aux.LabelIDsCamel
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// CreateIssue godoc
// @Summary Create a new issue in a project
// @Description Creates a new task issue with atomic sequence numbering (e.g., ENG-42), fractional column positioning, and audit log tracking. Restricted to owner, admin, and member roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param request body CreateIssueRequest true "Issue Creation Payload"
// @Success 201 {object} domain.IssueDetail "Issue created successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input or column/assignee mismatch"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace or project not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/issues [post]
func (ctrl *IssueController) CreateIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := c.Param("projectId")

	var req CreateIssueRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	created, err := ctrl.service.CreateIssue(c.Request().Context(), workspaceID, projectID, actorUserID, issue.CreateIssueInput{
		Title:            req.Title,
		Description:      req.Description,
		ColumnID:         req.ColumnID,
		CycleID:          req.CycleID,
		Priority:         req.Priority,
		AssigneeID:       req.AssigneeID,
		DueDate:          req.DueDate,
		EstimatePoints:   req.EstimatePoints,
		LabelIDs:         req.LabelIDs,
		ClientMutationID: req.ClientMutationID,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, created)
}

// GetIssue godoc
// @Summary Get issue details and activity timeline
// @Description Retrieves issue details with computed ticket key and chronological activity history logs. Accessible by workspace members.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Success 200 {object} domain.IssueWithTimeline "Issue details and activity timeline"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/issues/{issueId} [get]
func (ctrl *IssueController) GetIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	issueID := c.Param("issueId")

	detail, err := ctrl.service.GetIssueWithTimeline(c.Request().Context(), workspaceID, issueID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, detail)
}

// MoveIssueRequest represents the payload for moving or reordering an issue card.
type MoveIssueRequest struct {
	TargetColumnID   string   `json:"target_column_id" example:"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"`
	NewPosition      *float64 `json:"new_position" example:"1500.0"`
	Version          int      `json:"version" example:"1"`
	ClientMutationID *string  `json:"client_mutation_id,omitempty" example:"mut-123"`
}

func (r *MoveIssueRequest) UnmarshalJSON(data []byte) error {
	type Alias MoveIssueRequest
	aux := &struct {
		TargetColumnIDCamel   string   `json:"targetColumnId"`
		NewPositionCamel      *float64 `json:"newPosition"`
		ClientMutationIDCamel *string  `json:"clientMutationId"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.TargetColumnID == "" && aux.TargetColumnIDCamel != "" {
		r.TargetColumnID = aux.TargetColumnIDCamel
	}
	if r.NewPosition == nil && aux.NewPositionCamel != nil {
		r.NewPosition = aux.NewPositionCamel
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// UpdateIssueRequest represents the partial update payload for an issue.
type UpdateIssueRequest struct {
	Title             *string  `json:"title,omitempty" example:"Updated authentication flow"`
	Description       *string  `json:"description,omitempty" example:"Updated JWT refresh breakdown"`
	Priority          *string  `json:"priority,omitempty" example:"high" enums:"urgent,high,medium,low,none"`
	AssigneeID        *string  `json:"assignee_id,omitempty" example:"b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22"`
	CycleID           *string  `json:"cycle_id,omitempty" example:"c2eebc99-9c0b-4ef8-bb6d-6bb9bd380a33"`
	ColumnID          *string  `json:"column_id,omitempty" example:"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"`
	DueDate           *string  `json:"due_date,omitempty" example:"2026-12-31"`
	EstimatePoints    *int     `json:"estimate_points,omitempty" example:"5"`
	LabelIDs          []string `json:"label_ids,omitempty"`
	Version           int      `json:"version" example:"1"`
	ClientMutationID  *string  `json:"client_mutation_id,omitempty" example:"mut-123"`
	SetDescription    bool     `json:"-"`
	SetAssigneeID     bool     `json:"-"`
	SetCycleID        bool     `json:"-"`
	SetDueDate        bool     `json:"-"`
	SetEstimatePoints bool     `json:"-"`
	SetLabelIDs       bool     `json:"-"`
}

func (r *UpdateIssueRequest) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if _, ok := raw["description"]; ok {
		r.SetDescription = true
	}
	if _, ok := raw["assignee_id"]; ok {
		r.SetAssigneeID = true
	} else if _, ok := raw["assigneeId"]; ok {
		r.SetAssigneeID = true
	}
	if _, ok := raw["cycle_id"]; ok {
		r.SetCycleID = true
	} else if _, ok := raw["cycleId"]; ok {
		r.SetCycleID = true
	}
	if _, ok := raw["due_date"]; ok {
		r.SetDueDate = true
	} else if _, ok := raw["dueDate"]; ok {
		r.SetDueDate = true
	}
	if _, ok := raw["estimate_points"]; ok {
		r.SetEstimatePoints = true
	} else if _, ok := raw["estimatePoints"]; ok {
		r.SetEstimatePoints = true
	}
	if _, ok := raw["label_ids"]; ok {
		r.SetLabelIDs = true
	} else if _, ok := raw["labelIds"]; ok {
		r.SetLabelIDs = true
	}

	type Alias UpdateIssueRequest
	aux := &struct {
		AssigneeIDCamel       *string  `json:"assigneeId"`
		CycleIDCamel          *string  `json:"cycleId"`
		ColumnIDCamel         *string  `json:"columnId"`
		DueDateCamel          *string  `json:"dueDate"`
		EstimatePointsCamel   *int     `json:"estimatePoints"`
		LabelIDsCamel         []string `json:"labelIds"`
		ClientMutationIDCamel *string  `json:"clientMutationId"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.AssigneeID == nil && aux.AssigneeIDCamel != nil {
		r.AssigneeID = aux.AssigneeIDCamel
	}
	if r.CycleID == nil && aux.CycleIDCamel != nil {
		r.CycleID = aux.CycleIDCamel
	}
	if r.ColumnID == nil && aux.ColumnIDCamel != nil {
		r.ColumnID = aux.ColumnIDCamel
	}
	if r.DueDate == nil && aux.DueDateCamel != nil {
		r.DueDate = aux.DueDateCamel
	}
	if r.EstimatePoints == nil && aux.EstimatePointsCamel != nil {
		r.EstimatePoints = aux.EstimatePointsCamel
	}
	if len(r.LabelIDs) == 0 && len(aux.LabelIDsCamel) > 0 {
		r.LabelIDs = aux.LabelIDsCamel
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// MoveIssue godoc
// @Summary Move or reorder an issue
// @Description Moves an issue within a column or across columns using fractional indexing, WIP limit enforcement, optimistic concurrency control (OCC), automatic column rebalancing when adjacent gaps drop below 0.0001, and cross-column activity logging. Restricted to owner, admin, and member roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param request body MoveIssueRequest true "Move Issue Payload"
// @Success 200 {object} domain.MoveIssueResult "Issue moved successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input or column mismatch"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue or workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Version conflict (OCC) with current issue state"
// @Failure 422 {object} middleware.ErrorEnvelope "Destination column WIP limit exceeded"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/issues/{issueId}/move [patch]
func (ctrl *IssueController) MoveIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")

	var req MoveIssueRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}
	if req.NewPosition == nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "new_position is required", nil)
	}

	result, err := ctrl.service.MoveIssue(c.Request().Context(), workspaceID, actorUserID, issueID, issue.MoveIssueInput{
		TargetColumnID:   req.TargetColumnID,
		NewPosition:      *req.NewPosition,
		Version:          req.Version,
		ClientMutationID: req.ClientMutationID,
	})
	if err != nil {
		return handleIssueMutationError(c, err)
	}

	return c.JSON(http.StatusOK, result)
}

// UpdateIssue godoc
// @Summary Partially update an issue
// @Description Updates issue fields (title, description, priority, assignee_id, column_id) with optimistic concurrency control (OCC), WIP limit enforcement on column changes, and field-level activity logging. Restricted to owner, admin, and member roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param request body UpdateIssueRequest true "Update Issue Payload"
// @Success 200 {object} domain.IssueDetail "Issue updated successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input or assignee"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue or workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Version conflict (OCC) with current issue state"
// @Failure 422 {object} middleware.ErrorEnvelope "Destination column WIP limit exceeded"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/issues/{issueId} [patch]
func (ctrl *IssueController) UpdateIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")

	var req UpdateIssueRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	updated, err := ctrl.service.UpdateIssue(c.Request().Context(), workspaceID, actorUserID, issueID, issue.UpdateIssueInput{
		Title:             req.Title,
		SetDescription:    req.SetDescription,
		Description:       req.Description,
		Priority:          req.Priority,
		SetAssigneeID:     req.SetAssigneeID,
		AssigneeID:        req.AssigneeID,
		SetCycleID:        req.SetCycleID,
		CycleID:           req.CycleID,
		ColumnID:          req.ColumnID,
		SetDueDate:        req.SetDueDate,
		DueDate:           req.DueDate,
		SetEstimatePoints: req.SetEstimatePoints,
		EstimatePoints:    req.EstimatePoints,
		SetLabelIDs:       req.SetLabelIDs,
		LabelIDs:          req.LabelIDs,
		Version:           req.Version,
		ClientMutationID:  req.ClientMutationID,
	})
	if err != nil {
		return handleIssueMutationError(c, err)
	}

	return c.JSON(http.StatusOK, updated)
}

func handleIssueMutationError(c echo.Context, err error) error {
	var conflictErr *domain.ConflictError
	if errors.As(err, &conflictErr) {
		details := map[string]interface{}{
			"current_issue": conflictErr.CurrentIssue,
		}
		return middleware.ErrorResponse(c, http.StatusConflict, "VERSION_CONFLICT", conflictErr.Error(), details)
	}
	if errors.Is(err, domain.ErrWIPLimitExceeded) {
		return middleware.ErrorResponse(c, http.StatusUnprocessableEntity, "WIP_LIMIT_EXCEEDED", err.Error(), nil)
	}
	status, code, msg := middleware.MapDomainError(err)
	return middleware.ErrorResponse(c, status, code, msg, nil)
}

// CommentRequest represents payload for creating or updating an issue comment.
type CommentRequest struct {
	Body             string  `json:"body" example:"Looks good to merge once tests pass."`
	ClientMutationID *string `json:"client_mutation_id,omitempty" example:"mut-123"`
}

func (r *CommentRequest) UnmarshalJSON(data []byte) error {
	type Alias CommentRequest
	aux := &struct {
		ClientMutationIDCamel *string `json:"clientMutationId"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// CreateComment godoc
// @Summary Create a comment on an issue
// @Description Creates a mutable comment in the comments table and appends an immutable COMMENT_ADDED audit entry in the same transaction. Restricted to owner, admin, and member roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param request body CommentRequest true "Comment Payload"
// @Success 201 {object} domain.Comment "Comment created"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue or workspace not found"
// @Router /api/v1/workspaces/{slug}/issues/{issueId}/comments [post]
func (ctrl *IssueController) CreateComment(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")

	var req CommentRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	created, err := ctrl.service.CreateComment(c.Request().Context(), workspaceID, issueID, actorUserID, req.Body, req.ClientMutationID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusCreated, created)
}

// UpdateComment godoc
// @Summary Update an issue comment
// @Description Updates a comment body (author-only) without mutating immutable activity_logs.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param commentId path string true "Comment UUID"
// @Param request body CommentRequest true "Comment Update Payload"
// @Success 200 {object} domain.Comment "Comment updated"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: only the author can edit this comment"
// @Failure 404 {object} middleware.ErrorEnvelope "Comment or issue not found"
// @Router /api/v1/workspaces/{slug}/issues/{issueId}/comments/{commentId} [patch]
func (ctrl *IssueController) UpdateComment(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")
	commentID := c.Param("commentId")

	var req CommentRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	updated, err := ctrl.service.UpdateComment(c.Request().Context(), workspaceID, issueID, commentID, actorUserID, req.Body, req.ClientMutationID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, updated)
}

// DeleteComment godoc
// @Summary Delete an issue comment
// @Description Deletes a comment (allowed for comment author, admin, or owner) without deleting immutable activity_logs.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param commentId path string true "Comment UUID"
// @Param client_mutation_id query string false "Optional client mutation UUID for WS echo suppression"
// @Success 204 "Comment deleted"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Comment or issue not found"
// @Router /api/v1/workspaces/{slug}/issues/{issueId}/comments/{commentId} [delete]
func (ctrl *IssueController) DeleteComment(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	actorRole, _ := c.Get(middleware.ContextKeyWorkspaceRole).(string)
	issueID := c.Param("issueId")
	commentID := c.Param("commentId")

	var mutPtr *string
	if raw := c.QueryParam("client_mutation_id"); raw != "" {
		mutPtr = &raw
	} else if rawCamel := c.QueryParam("clientMutationId"); rawCamel != "" {
		mutPtr = &rawCamel
	}

	if err := ctrl.service.DeleteComment(c.Request().Context(), workspaceID, issueID, commentID, actorUserID, actorRole, mutPtr); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}

// ArchiveIssueRequest represents payload for archiving an issue.
type ArchiveIssueRequest struct {
	Version          int     `json:"version" example:"1"`
	ClientMutationID *string `json:"client_mutation_id,omitempty"`
}

func (r *ArchiveIssueRequest) UnmarshalJSON(data []byte) error {
	type Alias ArchiveIssueRequest
	aux := &struct {
		ClientMutationIDCamel *string `json:"clientMutationId"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// RestoreIssueRequest represents payload for restoring an archived issue.
type RestoreIssueRequest struct {
	Version          int     `json:"version" example:"2"`
	ColumnID         *string `json:"column_id,omitempty"`
	ClientMutationID *string `json:"client_mutation_id,omitempty"`
}

func (r *RestoreIssueRequest) UnmarshalJSON(data []byte) error {
	type Alias RestoreIssueRequest
	aux := &struct {
		ColumnIDCamel         *string `json:"columnId"`
		ClientMutationIDCamel *string `json:"clientMutationId"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.ColumnID == nil && aux.ColumnIDCamel != nil {
		r.ColumnID = aux.ColumnIDCamel
	}
	if r.ClientMutationID == nil && aux.ClientMutationIDCamel != nil {
		r.ClientMutationID = aux.ClientMutationIDCamel
	}
	return nil
}

// DeleteIssueResponse represents response after permanently deleting an issue.
type DeleteIssueResponse struct {
	Message string `json:"message"`
	IssueID string `json:"issue_id"`
}

// ListArchivedIssues godoc
// @Summary List archived issues for a project
// @Description Returns soft-archived issues in the specified project ordered by archived_at descending.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Param q query string false "Search query matching title or key"
// @Param limit query int false "Max results (default 50)"
// @Param offset query int false "Pagination offset"
// @Success 200 {array} domain.IssueDetail
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Project or workspace not found"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/issues/archived [get]
func (ctrl *IssueController) ListArchivedIssues(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	projectID := c.Param("projectId")
	q := c.QueryParam("q")
	limit := 50
	if raw := c.QueryParam("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	offset := 0
	if raw := c.QueryParam("offset"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	items, err := ctrl.service.ListArchivedIssues(c.Request().Context(), workspaceID, projectID, q, limit, offset)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, items)
}

// ArchiveIssue godoc
// @Summary Soft-archive an issue
// @Description Archives an issue with OCC version check, logs ISSUE_ARCHIVED, and broadcasts ISSUE_ARCHIVED over WebSockets. Restricted to owner, admin, and member roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param request body ArchiveIssueRequest true "Archive Issue Payload"
// @Success 200 {object} domain.IssueDetail
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue or workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Version conflict (OCC)"
// @Router /api/v1/workspaces/{slug}/issues/{issueId}/archive [post]
func (ctrl *IssueController) ArchiveIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")

	var req ArchiveIssueRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	archived, err := ctrl.service.ArchiveIssue(c.Request().Context(), workspaceID, actorUserID, issueID, issue.ArchiveIssueInput{
		Version:          req.Version,
		ClientMutationID: req.ClientMutationID,
	})
	if err != nil {
		return handleIssueMutationError(c, err)
	}
	return c.JSON(http.StatusOK, archived)
}

// RestoreIssue godoc
// @Summary Restore an archived issue
// @Description Restores a soft-archived issue back to the board with OCC version check and destination WIP limit enforcement. Restricted to owner, admin, and member roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param request body RestoreIssueRequest true "Restore Issue Payload"
// @Success 200 {object} domain.IssueDetail
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue or workspace not found"
// @Failure 409 {object} middleware.ErrorEnvelope "Version conflict (OCC)"
// @Failure 422 {object} middleware.ErrorEnvelope "Destination column WIP limit exceeded"
// @Router /api/v1/workspaces/{slug}/issues/{issueId}/restore [post]
func (ctrl *IssueController) RestoreIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")

	var req RestoreIssueRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	restored, err := ctrl.service.RestoreIssue(c.Request().Context(), workspaceID, actorUserID, issueID, issue.RestoreIssueInput{
		Version:          req.Version,
		ColumnID:         req.ColumnID,
		ClientMutationID: req.ClientMutationID,
	})
	if err != nil {
		return handleIssueMutationError(c, err)
	}
	return c.JSON(http.StatusOK, restored)
}

// DeleteIssue godoc
// @Summary Permanently delete an issue
// @Description Permanently removes an issue and its comments while preserving an immutable workspace audit log. Restricted to owner and admin roles.
// @Tags issues
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param issueId path string true "Issue UUID"
// @Param client_mutation_id query string false "Optional client mutation UUID for WS echo suppression"
// @Success 200 {object} DeleteIssueResponse
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Issue or workspace not found"
// @Router /api/v1/workspaces/{slug}/issues/{issueId} [delete]
func (ctrl *IssueController) DeleteIssue(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	issueID := c.Param("issueId")

	var mutPtr *string
	if raw := c.QueryParam("client_mutation_id"); raw != "" {
		mutPtr = &raw
	} else if rawCamel := c.QueryParam("clientMutationId"); rawCamel != "" {
		mutPtr = &rawCamel
	} else if c.Request().ContentLength > 0 {
		var body struct {
			ClientMutationID      *string `json:"client_mutation_id"`
			ClientMutationIDCamel *string `json:"clientMutationId"`
		}
		if err := c.Bind(&body); err == nil {
			if body.ClientMutationID != nil {
				mutPtr = body.ClientMutationID
			} else if body.ClientMutationIDCamel != nil {
				mutPtr = body.ClientMutationIDCamel
			}
		}
	}

	info, err := ctrl.service.DeleteIssue(c.Request().Context(), workspaceID, actorUserID, issueID, mutPtr)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, DeleteIssueResponse{
		Message: "Issue permanently deleted.",
		IssueID: info.IssueID,
	})
}
