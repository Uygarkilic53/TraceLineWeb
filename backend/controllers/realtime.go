package controllers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/internal/realtime"
)

// ProjectOwnershipChecker verifies that a project belongs to the active workspace.
type ProjectOwnershipChecker interface {
	GetBoard(ctx context.Context, workspaceID, projectID string) (*domain.BoardResponse, error)
}

// IssueWsTicketResponse represents the single-use WebSocket handshake ticket payload.
type IssueWsTicketResponse struct {
	Ticket           string `json:"ticket" example:"xK9mP2vQ8..."`
	ExpiresInSeconds int    `json:"expires_in_seconds" example:"30"`
}

// RealtimeController handles WebSocket ticket issuance and WebSocket upgrades.
type RealtimeController struct {
	ticketStore    realtime.TicketStore
	hub            *realtime.Hub
	projectChecker ProjectOwnershipChecker
	allowedOrigins map[string]struct{}
}

// NewRealtimeController constructs a new RealtimeController.
func NewRealtimeController(
	ticketStore realtime.TicketStore,
	hub *realtime.Hub,
	projectChecker ProjectOwnershipChecker,
	allowedOrigins []string,
) *RealtimeController {
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		normalized := normalizeOrigin(o)
		if normalized != "" {
			originSet[normalized] = struct{}{}
		}
	}

	return &RealtimeController{
		ticketStore:    ticketStore,
		hub:            hub,
		projectChecker: projectChecker,
		allowedOrigins: originSet,
	}
}

func normalizeOrigin(raw string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "/"))
}

func (ctrl *RealtimeController) isOriginAllowed(r *http.Request) bool {
	origin := normalizeOrigin(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if _, ok := ctrl.allowedOrigins[origin]; ok {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// IssueTicket godoc
// @Summary Issue a single-use WebSocket handshake ticket
// @Description Issues an opaque single-use 30-second WebSocket ticket bound to the authenticated user, active workspace, and project. Accessible to all workspace members including viewers.
// @Tags realtime
// @Produce json
// @Security Bearer
// @Param slug path string true "Workspace Slug"
// @Param projectId path string true "Project UUID"
// @Success 201 {object} IssueWsTicketResponse "Single-use WebSocket ticket"
// @Failure 400 {object} middleware.ErrorEnvelope "Invalid project ID"
// @Failure 401 {object} middleware.ErrorEnvelope "Unauthorized"
// @Failure 403 {object} middleware.ErrorEnvelope "Forbidden: not a workspace member"
// @Failure 404 {object} middleware.ErrorEnvelope "Workspace or project not found"
// @Failure 503 {object} middleware.ErrorEnvelope "Realtime ticket service unavailable"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/workspaces/{slug}/projects/{projectId}/ws-ticket [post]
func (ctrl *RealtimeController) IssueTicket(c echo.Context) error {
	workspaceID, _ := c.Get(middleware.ContextKeyWorkspaceID).(string)
	userID, _ := c.Get(middleware.ContextKeyUserID).(string)
	projectID := strings.TrimSpace(c.Param("projectId"))
	if projectID == "" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Project ID is required", nil)
	}

	if ctrl.ticketStore == nil {
		return middleware.ErrorResponse(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "WebSocket ticket service is unavailable", nil)
	}

	if ctrl.projectChecker != nil {
		if _, err := ctrl.projectChecker.GetBoard(c.Request().Context(), workspaceID, projectID); err != nil {
			status, code, msg := middleware.MapDomainError(err)
			return middleware.ErrorResponse(c, status, code, msg, nil)
		}
	}

	ticket, expiresIn, err := ctrl.ticketStore.IssueTicket(c.Request().Context(), userID, workspaceID, projectID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusCreated, IssueWsTicketResponse{
		Ticket:           ticket,
		ExpiresInSeconds: expiresIn,
	})
}

// ConnectWebSocket godoc
// @Summary Connect to the real-time project WebSocket stream
// @Description Validates the request origin, atomically consumes a single-use WebSocket ticket, upgrades the HTTP connection to WebSocket, and subscribes the client to project board events.
// @Tags realtime
// @Produce json
// @Param ticket query string true "Single-use WebSocket handshake ticket"
// @Success 101 {string} string "Switching Protocols"
// @Failure 401 {object} middleware.ErrorEnvelope "Invalid, expired, or already-used ticket"
// @Failure 403 {object} middleware.ErrorEnvelope "WebSocket origin not allowed"
// @Failure 503 {object} middleware.ErrorEnvelope "Realtime hub unavailable"
// @Failure 500 {object} middleware.ErrorEnvelope "Internal server error"
// @Router /api/v1/ws [get]
func (ctrl *RealtimeController) ConnectWebSocket(c echo.Context) error {
	if !ctrl.isOriginAllowed(c.Request()) {
		return middleware.ErrorResponse(c, http.StatusForbidden, "FORBIDDEN", "WebSocket origin is not allowed", nil)
	}

	if ctrl.ticketStore == nil || ctrl.hub == nil {
		return middleware.ErrorResponse(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Realtime service is unavailable", nil)
	}

	ticket := c.QueryParam("ticket")
	payload, err := ctrl.ticketStore.ConsumeTicket(c.Request().Context(), ticket)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidToken) {
			return middleware.ErrorResponse(c, http.StatusUnauthorized, "INVALID_TOKEN", "WebSocket ticket is invalid, expired, or already used", nil)
		}
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return ctrl.isOriginAllowed(r)
		},
	}

	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return nil
	}

	client := realtime.NewClient(ctrl.hub, conn, payload.WorkspaceID, payload.ProjectID, payload.UserID)
	if !ctrl.hub.Register(client) {
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseGoingAway, "server shutting down"),
			time.Now().Add(time.Second),
		)
		_ = conn.Close()
		return nil
	}
	client.Start()
	return nil
}
