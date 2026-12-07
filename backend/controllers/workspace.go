package controllers

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v4"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/internal/workspace"
)

// WorkspaceController handles HTTP requests for workspaces and member administration.
type WorkspaceController struct {
	service *workspace.Service
}

// NewWorkspaceController constructs a new WorkspaceController.
func NewWorkspaceController(service *workspace.Service) *WorkspaceController {
	return &WorkspaceController{service: service}
}

// CreateWorkspaceRequest represents payload to create a new workspace.
type CreateWorkspaceRequest struct {
	Name string `json:"name" example:"Acme Corp"`
	Slug string `json:"slug" example:"acme-corp"`
}

// AddMemberRequest represents payload to invite a member to a workspace.
type AddMemberRequest struct {
	Email string `json:"email" example:"colleague@acme.com"`
	Role  string `json:"role" example:"member" enums:"admin,member,viewer"`
}

// UpdateMemberRoleRequest represents payload to update a workspace member's role.
type UpdateMemberRoleRequest struct {
	Role string `json:"role" example:"admin" enums:"owner,admin,member,viewer"`
}

// CreateInvitationRequest represents payload to invite a user to join a workspace.
type CreateInvitationRequest struct {
	Email string `json:"email" example:"colleague@acme.com"`
	Role  string `json:"role" example:"member" enums:"admin,member,viewer"`
}

// DeclineInvitationResponse represents confirmation of declining an invitation.
type DeclineInvitationResponse struct {
	Message string `json:"message" example:"Invitation declined"`
}

// UpdateWorkspaceRequest represents payload to update workspace metadata.
type UpdateWorkspaceRequest struct {
	Name      *string `json:"name,omitempty" example:"Acme Engineering"`
	LogoURL   *string `json:"logo_url,omitempty" example:"https://example.com/logo.png"`
	ClearLogo bool    `json:"clear_logo,omitempty"`
}

func (r *UpdateWorkspaceRequest) UnmarshalJSON(data []byte) error {
	type Alias UpdateWorkspaceRequest
	aux := &struct {
		LogoURLCamel   *string `json:"logoUrl"`
		ClearLogoCamel bool    `json:"clearLogo"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.LogoURL == nil && aux.LogoURLCamel != nil {
		r.LogoURL = aux.LogoURLCamel
	}
	if !r.ClearLogo && aux.ClearLogoCamel {
		r.ClearLogo = true
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err == nil {
		if v, ok := raw["logo_url"]; ok && string(v) == "null" {
			r.ClearLogo = true
		}
		if v, ok := raw["logoUrl"]; ok && string(v) == "null" {
			r.ClearLogo = true
		}
	}
	return nil
}

// DeleteWorkspaceRequest represents payload to permanently delete a workspace.
type DeleteWorkspaceRequest struct {
	ConfirmSlug      string `json:"confirm_slug"`
	ConfirmSlugCamel string `json:"confirmSlug"`
}

// CreateWorkspace godoc
// @Summary Create a new workspace
// @Description Creates a new tenant workspace and registers the creator as the workspace owner.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param request body CreateWorkspaceRequest true "Workspace Creation Payload"
// @Success 201 {object} domain.Workspace "Workspace created successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 409 {object} middleware.ErrorEnvelope "Slug already in use"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces [post]
func (ctrl *WorkspaceController) CreateWorkspace(c echo.Context) error {
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)
	if userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", nil)
	}

	var req CreateWorkspaceRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	ws, err := ctrl.service.CreateWorkspace(c.Request().Context(), userID, workspace.CreateWorkspaceInput{
		Name: req.Name,
		Slug: req.Slug,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, ws)
}

// ListWorkspaces godoc
// @Summary List current user's workspaces
// @Description Returns all workspaces where the authenticated user is an active member.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Success 200 {array} domain.WorkspaceWithRole "User workspaces"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces [get]
func (ctrl *WorkspaceController) ListWorkspaces(c echo.Context) error {
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)
	if userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", nil)
	}

	workspaces, err := ctrl.service.ListUserWorkspaces(c.Request().Context(), userID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, workspaces)
}

// GetWorkspace godoc
// @Summary Get workspace metadata and member list
// @Description Retrieves details of a workspace including member profiles. Scoped to authorized tenant members.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Success 200 {object} domain.WorkspaceDetail "Workspace details"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug} [get]
func (ctrl *WorkspaceController) GetWorkspace(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	slug := c.Param("slug")

	detail, err := ctrl.service.GetWorkspaceBySlug(c.Request().Context(), workspaceID, slug)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, detail)
}

// AddMember godoc
// @Summary Add a member to a workspace
// @Description Adds a registered user by email to the workspace. Restricted to owner and admin roles.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param request body AddMemberRequest true "Member Invitation Payload"
// @Success 201 {object} domain.MemberDetail "Member added successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "User not found"
// @Failure 409 {object} middleware.ErrorEnvelope "User already a member"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/members [post]
func (ctrl *WorkspaceController) AddMember(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)

	var req AddMemberRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	member, err := ctrl.service.AddMember(c.Request().Context(), workspaceID, actorUserID, workspace.AddMemberInput{
		Email: req.Email,
		Role:  req.Role,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, member)
}

// UpdateMemberRole godoc
// @Summary Update a workspace member's role
// @Description Updates the RBAC role of a member in the workspace. Restricted to owner and admin roles; admins cannot modify owners or promote to owner, and the last remaining owner cannot be demoted.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param userId path string true "Target User ID"
// @Param request body UpdateMemberRoleRequest true "Role Update Payload"
// @Success 200 {object} domain.MemberDetail "Member role updated successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input or last owner required"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Member not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/members/{userId} [patch]
func (ctrl *WorkspaceController) UpdateMemberRole(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	actorRole, _ := c.Get(middleware.ContextKeyWorkspaceRole).(string)
	targetUserID := c.Param("userId")
	if targetUserID == "" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "User ID is required", nil)
	}

	var req UpdateMemberRoleRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	member, err := ctrl.service.UpdateMemberRole(c.Request().Context(), workspaceID, actorUserID, actorRole, targetUserID, req.Role)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, member)
}

// RemoveMember godoc
// @Summary Remove a member from a workspace
// @Description Removes a member from the workspace and unassigns any issues currently assigned to them in that workspace. Restricted to owner and admin roles; admins cannot remove owners, and the last remaining owner cannot be removed.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param userId path string true "Target User ID"
// @Success 204 "Member removed successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Last owner required"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Member not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/members/{userId} [delete]
func (ctrl *WorkspaceController) RemoveMember(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	actorRole, _ := c.Get(middleware.ContextKeyWorkspaceRole).(string)
	targetUserID := c.Param("userId")
	if targetUserID == "" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "User ID is required", nil)
	}

	if err := ctrl.service.RemoveMember(c.Request().Context(), workspaceID, actorUserID, actorRole, targetUserID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.NoContent(http.StatusNoContent)
}

// CreateInvitation godoc
// @Summary Invite a user to join a workspace
// @Description Creates a pending workspace invitation for a registered user by email. Restricted to owner and admin roles.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param request body CreateInvitationRequest true "Invitation Payload"
// @Success 201 {object} domain.WorkspaceInvitation "Invitation created successfully"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "User not found"
// @Failure 409 {object} middleware.ErrorEnvelope "User already a member or invitation already pending"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/invitations [post]
func (ctrl *WorkspaceController) CreateInvitation(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)

	var req CreateInvitationRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	inv, err := ctrl.service.CreateInvitation(c.Request().Context(), workspaceID, actorUserID, workspace.CreateInvitationInput{
		Email: req.Email,
		Role:  req.Role,
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, inv)
}

// ListWorkspaceInvitations godoc
// @Summary List pending invitations for a workspace
// @Description Returns pending invitations scoped to the active workspace. Restricted to owner and admin roles.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Success 200 {array} domain.WorkspaceInvitation "Pending workspace invitations"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/invitations [get]
func (ctrl *WorkspaceController) ListWorkspaceInvitations(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)

	invitations, err := ctrl.service.ListWorkspaceInvitations(c.Request().Context(), workspaceID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, invitations)
}

// CancelInvitation godoc
// @Summary Cancel a pending workspace invitation
// @Description Marks a pending invitation as canceled within the active workspace. Restricted to owner and admin roles.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param invitationId path string true "Invitation ID"
// @Success 204 "Invitation canceled successfully"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: insufficient permissions"
// @Failure 404 {object} middleware.ErrorEnvelope "Invitation not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/invitations/{invitationId} [delete]
func (ctrl *WorkspaceController) CancelInvitation(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)
	invitationID := c.Param("invitationId")

	if err := ctrl.service.CancelInvitation(c.Request().Context(), workspaceID, actorUserID, invitationID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.NoContent(http.StatusNoContent)
}

// ListNotifications godoc
// @Summary List pending in-app invitation notifications
// @Description Returns pending workspace invitations addressed to the currently authenticated user.
// @Tags notifications
// @Accept json
// @Produce json
// @Security Bearer
// @Success 200 {object} domain.NotificationsResponse "Pending invitation notifications"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/notifications [get]
func (ctrl *WorkspaceController) ListNotifications(c echo.Context) error {
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)
	if userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", nil)
	}

	invitations, err := ctrl.service.ListUserPendingInvitations(c.Request().Context(), userID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, domain.NotificationsResponse{
		Invitations: invitations,
	})
}

// AcceptInvitation godoc
// @Summary Accept a pending workspace invitation
// @Description Accepts a pending workspace invitation for the current user and grants workspace membership.
// @Tags notifications
// @Accept json
// @Produce json
// @Security Bearer
// @Param invitationId path string true "Invitation ID"
// @Success 200 {object} domain.AcceptInvitationResult "Invitation accepted and membership created"
// @Failure 400 {object} middleware.ErrorEnvelope "Invitation is no longer pending"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 404 {object} middleware.ErrorEnvelope "Invitation not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/notifications/invitations/{invitationId}/accept [post]
func (ctrl *WorkspaceController) AcceptInvitation(c echo.Context) error {
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)
	if userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", nil)
	}

	invitationID := c.Param("invitationId")
	result, err := ctrl.service.AcceptInvitation(c.Request().Context(), userID, invitationID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, result)
}

// DeclineInvitation godoc
// @Summary Decline a pending workspace invitation
// @Description Declines a pending workspace invitation for the current user without adding workspace membership.
// @Tags notifications
// @Accept json
// @Produce json
// @Security Bearer
// @Param invitationId path string true "Invitation ID"
// @Success 200 {object} DeclineInvitationResponse "Invitation declined"
// @Failure 400 {object} middleware.ErrorEnvelope "Invitation is no longer pending"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 404 {object} middleware.ErrorEnvelope "Invitation not found"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/notifications/invitations/{invitationId}/decline [post]
func (ctrl *WorkspaceController) DeclineInvitation(c echo.Context) error {
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)
	if userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", nil)
	}

	invitationID := c.Param("invitationId")
	if err := ctrl.service.DeclineInvitation(c.Request().Context(), userID, invitationID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, DeclineInvitationResponse{
		Message: "Invitation declined",
	})
}

// Ensure unused import safety
var _ = json.Marshal

// UpdateWorkspace godoc
// @Summary Update workspace settings
// @Description Updates workspace name and/or logo URL. Restricted to owner and admin roles.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param request body UpdateWorkspaceRequest true "Workspace Update Payload"
// @Success 200 {object} domain.Workspace
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid input"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace not found"
// @Router /api/v1/workspaces/{slug} [patch]
func (ctrl *WorkspaceController) UpdateWorkspace(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)

	var req UpdateWorkspaceRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Malformed request body", nil)
	}

	ws, err := ctrl.service.UpdateWorkspace(c.Request().Context(), workspaceID, actorUserID, req.Name, req.LogoURL, req.ClearLogo)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.JSON(http.StatusOK, ws)
}

// LeaveWorkspace godoc
// @Summary Leave workspace
// @Description Removes the currently authenticated member from the workspace, blocking sole remaining owners.
// @Tags workspaces
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Success 204 "Left workspace"
// @Failure 400 {object} middleware.ErrorEnvelope "Last owner required"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 404 {object} middleware.ErrorEnvelope "Member not found"
// @Router /api/v1/workspaces/{slug}/members/me [delete]
func (ctrl *WorkspaceController) LeaveWorkspace(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)

	if err := ctrl.service.LeaveWorkspace(c.Request().Context(), workspaceID, userID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}

// DeleteWorkspace godoc
// @Summary Permanently delete a workspace
// @Description Permanently deletes the workspace and all nested projects/issues after slug confirmation. Restricted strictly to owner role.
// @Tags workspaces
// @Accept json
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param request body DeleteWorkspaceRequest false "Slug confirmation payload"
// @Success 204 "Workspace deleted"
// @Failure 400 {object} middleware.ErrorEnvelope "Confirmation slug mismatch"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: owner required"
// @Router /api/v1/workspaces/{slug} [delete]
func (ctrl *WorkspaceController) DeleteWorkspace(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	actorUserID, _ := c.Get(middleware.ContextKeyUserID).(string)

	var req DeleteWorkspaceRequest
	_ = c.Bind(&req)
	confirmSlug := req.ConfirmSlug
	if confirmSlug == "" {
		confirmSlug = req.ConfirmSlugCamel
	}
	if confirmSlug == "" {
		confirmSlug = c.QueryParam("confirm_slug")
	}

	if err := ctrl.service.DeleteWorkspace(c.Request().Context(), workspaceID, actorUserID, confirmSlug); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	return c.NoContent(http.StatusNoContent)
}
