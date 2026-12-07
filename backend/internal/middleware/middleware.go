package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"traceline/internal/domain"
)

const (
	HeaderXRequestID        = "X-Request-ID"
	ContextKeyUserID        = "user_id"
	ContextKeyClaims        = "claims"
	ContextKeyWorkspaceID   = "workspace_id"
	ContextKeyWorkspaceRole = "workspace_role"
	ContextKeyWorkspaceSlug = "workspace_slug"
)

// TokenValidator defines the contract required to authenticate access tokens.
type TokenValidator interface {
	ValidateTokenUserID(tokenStr string) (userID string, err error)
}

// TenantResolver defines the contract required to resolve workspace and membership.
type TenantResolver interface {
	ResolveMemberWorkspace(ctx context.Context, userID, slug string) (workspaceID string, role string, err error)
}

// RequestID attaches a unique UUID request ID to each request.
func RequestID() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			reqID := c.Request().Header.Get(HeaderXRequestID)
			if reqID == "" {
				reqID = "req_" + uuid.New().String()
			}
			c.Response().Header().Set(HeaderXRequestID, reqID)
			c.Set(HeaderXRequestID, reqID)
			return next(c)
		}
	}
}

// CORS provides permissive CORS headers with credentials allowed for frontend integration.
func CORS(frontendURL string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			origin := c.Request().Header.Get("Origin")
			if origin == "" {
				origin = frontendURL
			}

			c.Response().Header().Set("Access-Control-Allow-Origin", origin)
			c.Response().Header().Set("Access-Control-Allow-Credentials", "true")
			c.Response().Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Response().Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, X-Request-ID, client_mutation_id")

			if c.Request().Method == http.MethodOptions {
				return c.NoContent(http.StatusNoContent)
			}
			return next(c)
		}
	}
}

// AuthMiddleware verifies the JWT access token in the Authorization: Bearer header
// or falls back to the HttpOnly access_token cookie when no Authorization header is provided.
func AuthMiddleware(validator TokenValidator) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			var tokenStr string
			authHeader := c.Request().Header.Get("Authorization")
			if authHeader != "" {
				parts := strings.SplitN(authHeader, " ", 2)
				if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
					return ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid authorization header format", nil)
				}
				tokenStr = parts[1]
			} else if cookie, err := c.Cookie("access_token"); err == nil && cookie.Value != "" {
				tokenStr = cookie.Value
			} else {
				return ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Missing authorization header", nil)
			}

			userID, err := validator.ValidateTokenUserID(tokenStr)
			if err != nil {
				return ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired access token", nil)
			}

			c.Set(ContextKeyUserID, userID)
			return next(c)
		}
	}
}

// TenantMiddleware resolves the :slug route parameter into a workspace_id and checks user membership.
func TenantMiddleware(resolver TenantResolver) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			userID, _ := c.Get(ContextKeyUserID).(string)
			if userID == "" {
				return ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", nil)
			}

			slug := c.Param("slug")
			if slug == "" {
				return ErrorResponse(c, http.StatusBadRequest, "INVALID_SLUG", "Workspace slug is required", nil)
			}

			workspaceID, role, err := resolver.ResolveMemberWorkspace(c.Request().Context(), userID, slug)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return ErrorResponse(c, http.StatusNotFound, "NOT_FOUND", "Workspace not found", nil)
				}
				if errors.Is(err, domain.ErrForbidden) {
					return ErrorResponse(c, http.StatusForbidden, "FORBIDDEN", "Access forbidden: you are not a member of this workspace", nil)
				}
				return ErrorResponse(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to resolve workspace", nil)
			}

			c.Set(ContextKeyWorkspaceID, workspaceID)
			c.Set(ContextKeyWorkspaceRole, role)
			c.Set(ContextKeyWorkspaceSlug, slug)

			return next(c)
		}
	}
}

// RBACMiddleware enforces workspace role permissions (owner, admin, member, viewer).
func RBACMiddleware(allowedRoles ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			role, _ := c.Get(ContextKeyWorkspaceRole).(string)
			if role == "" {
				return ErrorResponse(c, http.StatusForbidden, "FORBIDDEN", "Workspace membership required", nil)
			}

			for _, allowed := range allowedRoles {
				if strings.EqualFold(role, allowed) {
					return next(c)
				}
			}

			return ErrorResponse(c, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions for this operation", nil)
		}
	}
}

// ErrorEnvelope matches the standard Project.md Section 6.3 structure.
type ErrorEnvelope struct {
	Error ErrorDetails `json:"error"`
}

type ErrorDetails struct {
	Code           string                 `json:"code"`
	Message        string                 `json:"message"`
	RequestID      string                 `json:"request_id"`
	RequestIDCamel string                 `json:"requestId,omitempty"`
	Details        map[string]interface{} `json:"details"`
}

// ErrorResponse sends a formatted error envelope.
func ErrorResponse(c echo.Context, status int, code, message string, details map[string]interface{}) error {
	reqID, _ := c.Get(HeaderXRequestID).(string)
	if reqID == "" {
		reqID = c.Response().Header().Get(HeaderXRequestID)
	}
	if details == nil {
		details = make(map[string]interface{})
	}

	return c.JSON(status, ErrorEnvelope{
		Error: ErrorDetails{
			Code:           code,
			Message:        message,
			RequestID:      reqID,
			RequestIDCamel: reqID,
			Details:        details,
		},
	})
}

// MapDomainError maps core domain errors to HTTP status code and error code string.
func MapDomainError(err error) (int, string, string) {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		return http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password"
	case errors.Is(err, domain.ErrEmailAlreadyInUse):
		return http.StatusConflict, "EMAIL_EXISTS", "Email is already registered"
	case errors.Is(err, domain.ErrEmailExistsWithPassword):
		return http.StatusConflict, "EMAIL_EXISTS_WITH_PASSWORD", err.Error()
	case errors.Is(err, domain.ErrEmailExistsWithOtherProvider):
		return http.StatusConflict, "EMAIL_EXISTS_WITH_OTHER_PROVIDER", err.Error()
	case errors.Is(err, domain.ErrOAuthNoVerifiedEmail):
		return http.StatusBadRequest, "OAUTH_NO_VERIFIED_EMAIL", err.Error()
	case errors.Is(err, domain.ErrOAuthNotConfigured):
		return http.StatusServiceUnavailable, "OAUTH_NOT_CONFIGURED", err.Error()
	case errors.Is(err, domain.ErrWeakPassword):
		return http.StatusBadRequest, "WEAK_PASSWORD", err.Error()
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusBadRequest, "INVALID_INPUT", err.Error()
	case errors.Is(err, domain.ErrInvalidToken), errors.Is(err, domain.ErrTokenExpired):
		return http.StatusUnauthorized, "INVALID_TOKEN", "Token is invalid or has expired"
	case errors.Is(err, domain.ErrTokenReuse):
		return http.StatusUnauthorized, "TOKEN_REUSE_DETECTED", "Refresh token was revoked; session invalidated"
	case errors.Is(err, domain.ErrUserNotFound):
		return http.StatusNotFound, "USER_NOT_FOUND", err.Error()
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND", "Requested resource was not found"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "FORBIDDEN", err.Error()
	case errors.Is(err, domain.ErrSlugAlreadyInUse):
		return http.StatusConflict, "SLUG_ALREADY_EXISTS", "Workspace slug is already in use"
	case errors.Is(err, domain.ErrProjectKeyInUse):
		return http.StatusConflict, "PROJECT_KEY_EXISTS", "Project key is already in use in this workspace"
	case errors.Is(err, domain.ErrMemberAlreadyExists):
		return http.StatusConflict, "ALREADY_MEMBER", "User is already a member of this workspace"
	case errors.Is(err, domain.ErrInvitationAlreadyPending):
		return http.StatusConflict, "INVITATION_PENDING", err.Error()
	case errors.Is(err, domain.ErrLastOwnerRequired):
		return http.StatusBadRequest, "LAST_OWNER_REQUIRED", err.Error()
	case errors.Is(err, domain.ErrWIPLimitExceeded):
		return http.StatusUnprocessableEntity, "WIP_LIMIT_EXCEEDED", err.Error()
	case errors.Is(err, domain.ErrInvalidAssignee):
		return http.StatusBadRequest, "INVALID_ASSIGNEE", err.Error()
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, "VERSION_CONFLICT", err.Error()
	case errors.Is(err, domain.ErrAvatarStorageNotConfigured):
		return http.StatusServiceUnavailable, "STORAGE_NOT_CONFIGURED", err.Error()
	case errors.Is(err, domain.ErrInvalidAvatarFormat):
		return http.StatusBadRequest, "INVALID_AVATAR_FORMAT", err.Error()
	case errors.Is(err, domain.ErrAvatarTooLarge):
		return http.StatusBadRequest, "AVATAR_TOO_LARGE", err.Error()
	case errors.Is(err, domain.ErrActiveCycleExists):
		return http.StatusConflict, "ACTIVE_CYCLE_EXISTS", err.Error()
	case errors.Is(err, domain.ErrInvalidCycleTransition):
		return http.StatusUnprocessableEntity, "INVALID_CYCLE_TRANSITION", err.Error()
	case errors.Is(err, domain.ErrCompletedCycleAssignment):
		return http.StatusUnprocessableEntity, "COMPLETED_CYCLE_ASSIGNMENT", err.Error()
	case errors.Is(err, domain.ErrLabelNameInUse):
		return http.StatusConflict, "LABEL_NAME_IN_USE", err.Error()
	case errors.Is(err, domain.ErrSoleWorkspaceOwner):
		return http.StatusConflict, "SOLE_WORKSPACE_OWNER", err.Error()
	case errors.Is(err, domain.ErrColumnNotEmpty):
		return http.StatusUnprocessableEntity, "COLUMN_NOT_EMPTY", err.Error()
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred"
	}
}
