package controllers

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
	"traceline/internal/auth"
	"traceline/internal/middleware"
)

const (
	contactRateLimitMax    = 5
	contactRateLimitWindow = 15 * time.Minute
)

var validContactReasons = map[string]bool{
	"bug_report":      true,
	"account_issue":   true,
	"feature_request": true,
	"security_abuse":  true,
	"general":         true,
}

// ContactSubmitRequest represents a public or authenticated contact support submission.
type ContactSubmitRequest struct {
	Reason        string `json:"reason"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Subject       string `json:"subject"`
	Message       string `json:"message"`
	PageURL       string `json:"page_url,omitempty"`
	WorkspaceSlug string `json:"workspace_slug,omitempty"`
	Website       string `json:"website,omitempty"`
}

// ContactController handles public support contact form submissions.
type ContactController struct {
	mailer         auth.ContactMailer
	adminEmail     string
	tokenValidator middleware.TokenValidator
	redisClient    *redis.Client

	mu      sync.Mutex
	buckets map[string][]time.Time
}

// NewContactController creates a ContactController with optional Redis rate-limiting and optional JWT enrichment.
func NewContactController(
	mailer auth.ContactMailer,
	adminEmail string,
	tokenValidator middleware.TokenValidator,
	redisClient *redis.Client,
) *ContactController {
	return &ContactController{
		mailer:         mailer,
		adminEmail:     strings.TrimSpace(adminEmail),
		tokenValidator: tokenValidator,
		redisClient:    redisClient,
		buckets:        make(map[string][]time.Time),
	}
}

// SubmitContact godoc
// @Summary Submit a contact support message
// @Description Public endpoint allowing guests and signed-in users to send a one-way support message to Traceline admins via SMTP.
// @Tags contact
// @Accept json
// @Produce json
// @Param request body ContactSubmitRequest true "Contact submission payload"
// @Success 202 {object} MessageResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 429 {object} middleware.ErrorEnvelope
// @Failure 503 {object} middleware.ErrorEnvelope
// @Router /api/v1/contact [post]
func (ctrl *ContactController) SubmitContact(c echo.Context) error {
	var req ContactSubmitRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request payload", nil)
	}

	// Invisible honeypot short-circuit for automated bots
	if strings.TrimSpace(req.Website) != "" {
		return c.JSON(http.StatusOK, MessageResponse{
			Message: "Your message has been sent to the Traceline team.",
		})
	}

	// Per-IP rate limiting (5 submissions per 15 minutes)
	clientIP := strings.TrimSpace(c.RealIP())
	if clientIP == "" {
		clientIP = "unknown"
	}
	if !ctrl.allowRequest(c.Request().Context(), clientIP) {
		return middleware.ErrorResponse(c, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many support requests from this IP. Please try again in 15 minutes.", nil)
	}

	// Validate fields
	reason := strings.TrimSpace(req.Reason)
	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(req.Email)
	subject := strings.TrimSpace(req.Subject)
	message := strings.TrimSpace(req.Message)
	pageURL := strings.TrimSpace(req.PageURL)
	workspaceSlug := strings.TrimSpace(req.WorkspaceSlug)

	fieldErrors := make(map[string]interface{})
	if !validContactReasons[reason] {
		fieldErrors["reason"] = "Reason must be one of bug_report, account_issue, feature_request, security_abuse, or general"
	}
	if nameLen := utf8.RuneCountInString(name); nameLen < 2 || nameLen > 100 {
		fieldErrors["name"] = "Name must be between 2 and 100 characters"
	}
	if !isValidContactEmail(email) {
		fieldErrors["email"] = "Please provide a valid email address"
	}
	if subjLen := utf8.RuneCountInString(subject); subjLen < 3 || subjLen > 150 {
		fieldErrors["subject"] = "Subject must be between 3 and 150 characters"
	}
	if msgLen := utf8.RuneCountInString(message); msgLen < 10 || msgLen > 3000 {
		fieldErrors["message"] = "Message must be between 10 and 3000 characters"
	}
	if utf8.RuneCountInString(pageURL) > 300 {
		fieldErrors["page_url"] = "Page URL cannot exceed 300 characters"
	}
	if utf8.RuneCountInString(workspaceSlug) > 100 {
		fieldErrors["workspace_slug"] = "Workspace slug cannot exceed 100 characters"
	}

	if len(fieldErrors) > 0 {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "VALIDATION_ERROR", "Please fix the highlighted fields", fieldErrors)
	}

	// Optional auth enrichment: attach verified user_id if present, ignore invalid/expired tokens
	userID := ctrl.extractOptionalUserID(c)

	if ctrl.mailer == nil || ctrl.adminEmail == "" {
		return middleware.ErrorResponse(c, http.StatusServiceUnavailable, "EMAIL_DELIVERY_FAILED", "Contact email delivery is currently unavailable. Please try again later.", nil)
	}

	input := auth.ContactEmailInput{
		Reason:        reason,
		SenderName:    name,
		SenderEmail:   email,
		Subject:       subject,
		Message:       message,
		PageURL:       pageURL,
		UserID:        userID,
		WorkspaceSlug: workspaceSlug,
		SubmittedAt:   time.Now().UTC(),
	}

	if err := ctrl.mailer.SendContactAdminEmail(c.Request().Context(), ctrl.adminEmail, input); err != nil {
		return middleware.ErrorResponse(c, http.StatusServiceUnavailable, "EMAIL_DELIVERY_FAILED", "Unable to deliver your message right now. Please try again shortly.", nil)
	}

	return c.JSON(http.StatusAccepted, MessageResponse{
		Message: "Your message has been sent to the Traceline team.",
	})
}

func (ctrl *ContactController) extractOptionalUserID(c echo.Context) string {
	if ctrl.tokenValidator == nil {
		return ""
	}
	var token string
	authHeader := c.Request().Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	} else if cookie, err := c.Cookie(AccessTokenCookieName); err == nil && cookie != nil {
		token = strings.TrimSpace(cookie.Value)
	}
	if token == "" {
		return ""
	}
	userID, err := ctrl.tokenValidator.ValidateTokenUserID(token)
	if err != nil {
		return ""
	}
	return userID
}

func (ctrl *ContactController) allowRequest(ctx context.Context, clientIP string) bool {
	if ctrl.redisClient != nil {
		key := "ratelimit:contact:" + clientIP
		count, err := ctrl.redisClient.Incr(ctx, key).Result()
		if err == nil {
			if count == 1 {
				_ = ctrl.redisClient.Expire(ctx, key, contactRateLimitWindow).Err()
			}
			return count <= contactRateLimitMax
		}
	}

	now := time.Now().UTC()
	cutoff := now.Add(-contactRateLimitWindow)

	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()

	hits := ctrl.buckets[clientIP]
	filtered := hits[:0]
	for _, ts := range hits {
		if ts.After(cutoff) {
			filtered = append(filtered, ts)
		}
	}
	if len(filtered) >= contactRateLimitMax {
		ctrl.buckets[clientIP] = filtered
		return false
	}
	filtered = append(filtered, now)
	ctrl.buckets[clientIP] = filtered
	return true
}

func isValidContactEmail(raw string) bool {
	if raw == "" || len(raw) > 255 || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil {
		return false
	}
	if addr.Address != raw {
		return false
	}
	parts := strings.Split(addr.Address, "@")
	return len(parts) == 2 && parts[0] != "" && strings.Contains(parts[1], ".")
}
