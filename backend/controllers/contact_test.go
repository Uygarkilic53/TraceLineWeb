package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/routes"
)

func setupContactTestApp(t *testing.T) (*echo.Echo, *auth.MockMailer, *auth.TokenManager) {
	t.Helper()

	mailer := auth.NewMockMailer()
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)
	contactCtrl := controllers.NewContactController(mailer, "admin@mail.maildog.io", tokenManager, nil)

	e := echo.New()
	e.Use(middleware.RequestID())
	routes.SetupRoutes(e, routes.RouterConfig{
		ContactController: contactCtrl,
		TokenValidator:    tokenManager,
	})
	return e, mailer, tokenManager
}

func TestSubmitContact_GuestAndAuthenticated(t *testing.T) {
	e, mailer, tokenManager := setupContactTestApp(t)

	t.Run("guest submission succeeds with 202 and empty UserID", func(t *testing.T) {
		payload := map[string]string{
			"reason":   "bug_report",
			"name":     "Jane Doe",
			"email":    "jane@example.com",
			"subject":  "Card drag jitter",
			"message":  "When dragging a card across columns on mobile, the scroll jumps.",
			"page_url": "/w/acme/projects/123",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.RemoteAddr = "10.0.0.1:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusAccepted, rec.Code, "body=%s", rec.Body.String())
		var resp controllers.MessageResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Contains(t, resp.Message, "Traceline")

		last := mailer.GetLastContactEmail()
		require.NotNil(t, last)
		assert.Equal(t, "admin@mail.maildog.io", last.To)
		assert.Equal(t, "bug_report", last.Input.Reason)
		assert.Equal(t, "Jane Doe", last.Input.SenderName)
		assert.Equal(t, "jane@example.com", last.Input.SenderEmail)
		assert.Empty(t, last.Input.UserID)
		assert.Equal(t, "/w/acme/projects/123", last.Input.PageURL)
	})

	t.Run("authenticated submission attaches verified UserID", func(t *testing.T) {
		user := &domain.User{ID: "usr-auth-1", Email: "signed@example.com", FullName: "Signed User"}
		token, err := tokenManager.GenerateAccessToken(user)
		require.NoError(t, err)

		payload := map[string]string{
			"reason":         "feature_request",
			"name":           "Signed User",
			"email":          "signed@example.com",
			"subject":        "Dark mode contrast",
			"message":        "Would love a high-contrast option in workspace settings.",
			"workspace_slug": "acme",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer "+token)
		req.RemoteAddr = "10.0.0.2:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusAccepted, rec.Code)
		last := mailer.GetLastContactEmail()
		require.NotNil(t, last)
		assert.Equal(t, "usr-auth-1", last.Input.UserID)
		assert.Equal(t, "acme", last.Input.WorkspaceSlug)
	})

	t.Run("invalid or expired bearer token does not block contact submission", func(t *testing.T) {
		payload := map[string]string{
			"reason":  "account_issue",
			"name":    "Locked Out",
			"email":   "locked@example.com",
			"subject": "Cannot sign in",
			"message": "My session expired and I cannot log back in right now.",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer invalid.jwt.token")
		req.RemoteAddr = "10.0.0.3:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusAccepted, rec.Code)
		last := mailer.GetLastContactEmail()
		require.NotNil(t, last)
		assert.Empty(t, last.Input.UserID)
	})
}

func TestSubmitContact_ValidationHoneypotRateLimitAndErrors(t *testing.T) {
	e, mailer, _ := setupContactTestApp(t)

	t.Run("invalid fields and invalid reason return 400 VALIDATION_ERROR", func(t *testing.T) {
		payload := map[string]string{
			"reason":  "invalid_reason",
			"name":    "A",
			"email":   "not-an-email",
			"subject": "Hi",
			"message": "Short",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.RemoteAddr = "10.0.1.1:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		var env middleware.ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
		assert.Contains(t, env.Error.Details, "reason")
		assert.Contains(t, env.Error.Details, "name")
		assert.Contains(t, env.Error.Details, "email")
		assert.Contains(t, env.Error.Details, "subject")
		assert.Contains(t, env.Error.Details, "message")
	})

	t.Run("honeypot short-circuits with 200 without sending email", func(t *testing.T) {
		before := len(mailer.SentContactEmails)
		payload := map[string]string{
			"reason":  "general",
			"name":    "Bot User",
			"email":   "bot@example.com",
			"subject": "Spam subject",
			"message": "This is a bot submission with filled honeypot.",
			"website": "https://spam.example.com",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.RemoteAddr = "10.0.1.2:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Len(t, mailer.SentContactEmails, before)
	})

	t.Run("rate limit enforces 429 on 6th request from same IP", func(t *testing.T) {
		payload := map[string]string{
			"reason":  "general",
			"name":    "Rate Tester",
			"email":   "rate@example.com",
			"subject": "Testing rate limit",
			"message": "Valid message content exceeding ten characters.",
		}
		body, _ := json.Marshal(payload)
		for i := 0; i < 5; i++ {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.RemoteAddr = "10.0.1.99:1234"
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			require.Equal(t, http.StatusAccepted, rec.Code)
		}

		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.RemoteAddr = "10.0.1.99:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusTooManyRequests, rec.Code)
		var env middleware.ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		assert.Equal(t, "RATE_LIMIT_EXCEEDED", env.Error.Code)
	})

	t.Run("mailer failure returns 503 EMAIL_DELIVERY_FAILED", func(t *testing.T) {
		mailer.ShouldFail = true
		defer func() { mailer.ShouldFail = false }()

		payload := map[string]string{
			"reason":  "general",
			"name":    "Jane Doe",
			"email":   "jane@example.com",
			"subject": "SMTP outage test",
			"message": "Testing how the API behaves when SMTP fails.",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/contact", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.RemoteAddr = "10.0.1.4:1234"
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		var env middleware.ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		assert.Equal(t, "EMAIL_DELIVERY_FAILED", env.Error.Code)
	})

	t.Run("SMTP header builder strips CR/LF injection and HTML escapes fields", func(t *testing.T) {
		rawMsg, cleanTo := auth.BuildContactAdminRawMessage("no-reply@traceline.app", "admin@mail.maildog.io\r\nBcc: evil@attacker.com", auth.ContactEmailInput{
			Reason:      "security_abuse",
			SenderName:  "Mallory\r\nCc: victim@example.com",
			SenderEmail: "mallory@example.com",
			Subject:     "Alert\r\nX-Injected: bad",
			Message:     "<script>alert(1)</script>",
			SubmittedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
		})
		assert.NotContains(t, cleanTo, "\r")
		assert.NotContains(t, cleanTo, "\n")

		headerSection := strings.SplitN(rawMsg, "\r\n\r\n", 2)[0]
		for _, line := range strings.Split(headerSection, "\r\n") {
			assert.False(t, strings.HasPrefix(line, "Bcc:"), "unexpected injected header line: %s", line)
			assert.False(t, strings.HasPrefix(line, "X-Injected:"), "unexpected injected header line: %s", line)
			assert.False(t, strings.HasPrefix(line, "Cc:"), "unexpected injected header line: %s", line)
		}
		assert.Contains(t, rawMsg, "&lt;script&gt;alert(1)&lt;/script&gt;")
	})
}
