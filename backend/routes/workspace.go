package routes

import (
	"github.com/labstack/echo/v4"
	"traceline/controllers"
	"traceline/internal/domain"
	"traceline/internal/middleware"
)

// RegisterWorkspaceRoutes mounts all workspace, member, project, board, and issue routes onto the Echo API group.
func RegisterWorkspaceRoutes(
	api *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	tenantResolver middleware.TenantResolver,
	wsCtrl *controllers.WorkspaceController,
	projCtrl *controllers.ProjectController,
	issueCtrl *controllers.IssueController,
) {
	// Root workspace collection (authenticated user)
	api.POST("/workspaces", wsCtrl.CreateWorkspace, authMiddleware)
	api.GET("/workspaces", wsCtrl.ListWorkspaces, authMiddleware)

	// In-app notifications & invitation responses (authenticated user)
	api.GET("/notifications", wsCtrl.ListNotifications, authMiddleware)
	api.POST("/notifications/invitations/:invitationId/accept", wsCtrl.AcceptInvitation, authMiddleware)
	api.POST("/notifications/invitations/:invitationId/decline", wsCtrl.DeclineInvitation, authMiddleware)

	// Tenant-scoped routes under /api/v1/workspaces/:slug
	tenant := api.Group("/workspaces/:slug", authMiddleware, middleware.TenantMiddleware(tenantResolver))

	// Workspace details & lifecycle
	tenant.GET("", wsCtrl.GetWorkspace)
	tenant.PATCH("", wsCtrl.UpdateWorkspace, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.DELETE("", wsCtrl.DeleteWorkspace, middleware.RBACMiddleware(domain.RoleOwner))

	// Workspace members administration
	tenant.DELETE("/members/me", wsCtrl.LeaveWorkspace)
	tenant.POST("/members", wsCtrl.AddMember, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.PATCH("/members/:userId", wsCtrl.UpdateMemberRole, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.DELETE("/members/:userId", wsCtrl.RemoveMember, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))

	// Workspace invitations (restricted to owner and admin)
	tenant.POST("/invitations", wsCtrl.CreateInvitation, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.GET("/invitations", wsCtrl.ListWorkspaceInvitations, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.DELETE("/invitations/:invitationId", wsCtrl.CancelInvitation, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))

	// Projects
	tenant.POST("/projects", projCtrl.CreateProject, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.GET("/projects", projCtrl.ListProjects)
	tenant.PATCH("/projects/:projectId", projCtrl.UpdateProject, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.DELETE("/projects/:projectId", projCtrl.DeleteProject, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.GET("/projects/:projectId/board", projCtrl.GetBoard)
	tenant.POST("/projects/:projectId/columns", projCtrl.CreateColumn, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.PATCH("/projects/:projectId/columns/:columnId", projCtrl.UpdateColumn, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))
	tenant.DELETE("/projects/:projectId/columns/:columnId", projCtrl.DeleteColumn, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))

	// Labels
	tenant.GET("/labels", projCtrl.ListLabels)
	tenant.POST("/labels", projCtrl.CreateLabel, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.PATCH("/labels/:labelId", projCtrl.UpdateLabel, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.DELETE("/labels/:labelId", projCtrl.DeleteLabel, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))

	// Issues
	tenant.POST("/projects/:projectId/issues", issueCtrl.CreateIssue, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.GET("/projects/:projectId/issues/archived", issueCtrl.ListArchivedIssues)
	tenant.GET("/issues/:issueId", issueCtrl.GetIssue)
	tenant.PATCH("/issues/:issueId/move", issueCtrl.MoveIssue, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.PATCH("/issues/:issueId", issueCtrl.UpdateIssue, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.POST("/issues/:issueId/archive", issueCtrl.ArchiveIssue, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.POST("/issues/:issueId/restore", issueCtrl.RestoreIssue, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.DELETE("/issues/:issueId", issueCtrl.DeleteIssue, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin))

	// Issue Comments
	tenant.POST("/issues/:issueId/comments", issueCtrl.CreateComment, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.PATCH("/issues/:issueId/comments/:commentId", issueCtrl.UpdateComment, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.DELETE("/issues/:issueId/comments/:commentId", issueCtrl.DeleteComment, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
}

// RegisterRealtimeRoutes mounts WebSocket ticket issuance and WebSocket upgrade endpoints.
func RegisterRealtimeRoutes(
	api *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	tenantResolver middleware.TenantResolver,
	realtimeCtrl *controllers.RealtimeController,
) {
	if realtimeCtrl == nil {
		return
	}

	// Authenticated tenant-scoped WS ticket endpoint (all roles including viewer)
	tenant := api.Group("/workspaces/:slug", authMiddleware, middleware.TenantMiddleware(tenantResolver))
	tenant.POST("/projects/:projectId/ws-ticket", realtimeCtrl.IssueTicket)

	// WebSocket upgrade endpoint authenticated via single-use ticket query parameter
	api.GET("/ws", realtimeCtrl.ConnectWebSocket)
}

// RegisterCycleRoutes mounts project cycle CRUD routes onto the tenant-scoped Echo API group.
func RegisterCycleRoutes(
	api *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	tenantResolver middleware.TenantResolver,
	cycleCtrl *controllers.CycleController,
) {
	if cycleCtrl == nil {
		return
	}

	tenant := api.Group("/workspaces/:slug", authMiddleware, middleware.TenantMiddleware(tenantResolver))
	tenant.GET("/projects/:projectId/cycles", cycleCtrl.ListCycles)
	tenant.POST("/projects/:projectId/cycles", cycleCtrl.CreateCycle, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.GET("/cycles/:cycleId", cycleCtrl.GetCycle)
	tenant.PATCH("/cycles/:cycleId", cycleCtrl.UpdateCycle, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
	tenant.DELETE("/cycles/:cycleId", cycleCtrl.DeleteCycle, middleware.RBACMiddleware(domain.RoleOwner, domain.RoleAdmin, domain.RoleMember))
}

// RegisterTelemetryRoutes mounts workspace audit activity and project telemetry endpoints.
func RegisterTelemetryRoutes(
	api *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	tenantResolver middleware.TenantResolver,
	telemetryCtrl *controllers.TelemetryController,
) {
	if telemetryCtrl == nil {
		return
	}

	tenant := api.Group("/workspaces/:slug", authMiddleware, middleware.TenantMiddleware(tenantResolver))
	tenant.GET("/activity", telemetryCtrl.ListWorkspaceActivity)
	tenant.GET("/projects/:projectId/telemetry", telemetryCtrl.GetProjectTelemetry)
}
