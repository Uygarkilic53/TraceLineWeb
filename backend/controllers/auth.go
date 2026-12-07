package controllers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/middleware"
)

const (
	RefreshTokenCookieName = "refresh_token"
	AccessTokenCookieName  = "access_token"
)

// AuthController handles incoming HTTP requests for authentication.
type AuthController struct {
	service     *auth.Service
	frontendURL string
}

// AuthHandler is an alias for AuthController to support flexible nomenclature.
type AuthHandler = AuthController

// NewAuthController constructs a new AuthController.
func NewAuthController(service *auth.Service, frontendURL string) *AuthController {
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}
	return &AuthController{
		service:     service,
		frontendURL: frontendURL,
	}
}

// NewAuthHandler constructs a new AuthController (alias for NewAuthController).
func NewAuthHandler(service *auth.Service, frontendURL string) *AuthController {
	return NewAuthController(service, frontendURL)
}

// Request and Response DTOs
type RegisterRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	FullName   string `json:"full_name"`
	RememberMe *bool  `json:"remember_me,omitempty"`
}

func (r *RegisterRequest) UnmarshalJSON(data []byte) error {
	type Alias RegisterRequest
	aux := &struct {
		FullNameCamel   string `json:"fullName"`
		RememberMeCamel *bool  `json:"rememberMe"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.FullName == "" && aux.FullNameCamel != "" {
		r.FullName = aux.FullNameCamel
	}
	if r.RememberMe == nil && aux.RememberMeCamel != nil {
		r.RememberMe = aux.RememberMeCamel
	}
	return nil
}

type LoginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	RememberMe *bool  `json:"remember_me,omitempty"`
}

func (r *LoginRequest) UnmarshalJSON(data []byte) error {
	type Alias LoginRequest
	aux := &struct {
		RememberMeCamel *bool `json:"rememberMe"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.RememberMe == nil && aux.RememberMeCamel != nil {
		r.RememberMe = aux.RememberMeCamel
	}
	return nil
}

type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

type ResetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func (r *ResetPasswordRequest) UnmarshalJSON(data []byte) error {
	type Alias ResetPasswordRequest
	aux := &struct {
		NewPasswordCamel string `json:"newPassword"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.NewPassword == "" && aux.NewPasswordCamel != "" {
		r.NewPassword = aux.NewPasswordCamel
	}
	return nil
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type OAuthLoginRequest struct {
	Code      string `json:"code"`
	Email     string `json:"email"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url"`
}

func (r *OAuthLoginRequest) UnmarshalJSON(data []byte) error {
	type Alias OAuthLoginRequest
	aux := &struct {
		FullNameCamel  string `json:"fullName"`
		AvatarURLCamel string `json:"avatarUrl"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.FullName == "" && aux.FullNameCamel != "" {
		r.FullName = aux.FullNameCamel
	}
	if r.AvatarURL == "" && aux.AvatarURLCamel != "" {
		r.AvatarURL = aux.AvatarURLCamel
	}
	return nil
}

type AuthResponse struct {
	AccessToken      string       `json:"access_token"`
	AccessTokenCamel string       `json:"accessToken,omitempty"`
	User             *domain.User `json:"user"`
}

type ProvidersResponse struct {
	Google bool `json:"google"`
	GitHub bool `json:"github"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

type AvatarResponse struct {
	AvatarURL      string       `json:"avatar_url"`
	AvatarURLCamel string       `json:"avatarUrl,omitempty"`
	User           *domain.User `json:"user"`
}

type DeleteAvatarResponse struct {
	Message string       `json:"message"`
	User    *domain.User `json:"user,omitempty"`
}

type UpdateProfileRequest struct {
	FullName  *string `json:"full_name,omitempty"`
	RoleTitle *string `json:"role_title,omitempty"`
	Timezone  *string `json:"timezone,omitempty"`
}

func (r *UpdateProfileRequest) UnmarshalJSON(data []byte) error {
	type Alias UpdateProfileRequest
	aux := &struct {
		FullNameCamel  *string `json:"fullName"`
		RoleTitleCamel *string `json:"roleTitle"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.FullName == nil && aux.FullNameCamel != nil {
		r.FullName = aux.FullNameCamel
	}
	if r.RoleTitle == nil && aux.RoleTitleCamel != nil {
		r.RoleTitle = aux.RoleTitleCamel
	}
	return nil
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password,omitempty"`
	NewPassword     string `json:"new_password"`
}

func (r *ChangePasswordRequest) UnmarshalJSON(data []byte) error {
	type Alias ChangePasswordRequest
	aux := &struct {
		CurrentPasswordCamel string `json:"currentPassword"`
		NewPasswordCamel     string `json:"newPassword"`
		*Alias
	}{Alias: (*Alias)(r)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if r.CurrentPassword == "" && aux.CurrentPasswordCamel != "" {
		r.CurrentPassword = aux.CurrentPasswordCamel
	}
	if r.NewPassword == "" && aux.NewPasswordCamel != "" {
		r.NewPassword = aux.NewPasswordCamel
	}
	return nil
}

type SessionsListResponse struct {
	Sessions []*domain.SessionSummary `json:"sessions"`
}

type DeleteAccountRequest struct {
	Password     string `json:"password,omitempty"`
	Confirmation string `json:"confirmation"`
}

// Register handles POST /api/v1/auth/register
// @Summary Register a new user
// @Description Creates a new tenant user account and issues JWT access and refresh tokens.
// @Tags auth
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "Registration payload"
// @Success 201 {object} AuthResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 409 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/register [post]
func (h *AuthController) Register(c echo.Context) error {
	var req RegisterRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	result, err := h.service.Register(c.Request().Context(), auth.RegisterDTO{
		Email:      req.Email,
		Password:   req.Password,
		FullName:   req.FullName,
		RememberMe: req.RememberMe,
		UserAgent:  c.Request().UserAgent(),
		IPAddress:  c.RealIP(),
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	h.setAuthCookies(c, result)

	return c.JSON(http.StatusCreated, AuthResponse{
		AccessToken:      result.AccessToken,
		AccessTokenCamel: result.AccessToken,
		User:             result.User,
	})
}

// Login handles POST /api/v1/auth/login
// @Summary User login
// @Description Authenticates user credentials and issues tokens.
// @Tags auth
// @Accept json
// @Produce json
// @Param request body LoginRequest true "Login credentials"
// @Success 200 {object} AuthResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/login [post]
func (h *AuthController) Login(c echo.Context) error {
	var req LoginRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	result, err := h.service.Login(c.Request().Context(), auth.LoginDTO{
		Email:      req.Email,
		Password:   req.Password,
		RememberMe: req.RememberMe,
		UserAgent:  c.Request().UserAgent(),
		IPAddress:  c.RealIP(),
	})
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	h.setAuthCookies(c, result)

	return c.JSON(http.StatusOK, AuthResponse{
		AccessToken:      result.AccessToken,
		AccessTokenCamel: result.AccessToken,
		User:             result.User,
	})
}

// ForgotPassword handles POST /api/v1/auth/forgot-password
// @Summary Request password reset link
// @Description Dispatches a password recovery token email to the user if registered.
// @Tags auth
// @Accept json
// @Produce json
// @Param request body ForgotPasswordRequest true "Forgot password payload"
// @Success 200 {object} MessageResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/forgot-password [post]
func (h *AuthController) ForgotPassword(c echo.Context) error {
	var req ForgotPasswordRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	if strings.TrimSpace(req.Email) == "" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Email address is required", nil)
	}

	if err := h.service.ForgotPassword(c.Request().Context(), req.Email); err != nil {
		slog.Error("failed to process forgot-password request", "email", req.Email, "error", err)
	}

	return c.JSON(http.StatusOK, MessageResponse{
		Message: "If the email is associated with a Traceline account, a reset link has been dispatched to your inbox.",
	})
}

// ResetPassword handles POST /api/v1/auth/reset-password
// @Summary Reset user password
// @Description Validates token and updates user password.
// @Tags auth
// @Accept json
// @Produce json
// @Param request body ResetPasswordRequest true "Password reset payload"
// @Success 200 {object} MessageResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/reset-password [post]
func (h *AuthController) ResetPassword(c echo.Context) error {
	var req ResetPasswordRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	if strings.TrimSpace(req.Token) == "" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_TOKEN", "Reset token is required", nil)
	}

	err := h.service.ResetPassword(c.Request().Context(), req.Token, req.NewPassword)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Password updated successfully. You may now sign in with your new password.",
	})
}

// RefreshToken handles POST /api/v1/auth/refresh
// @Summary Rotate refresh token and issue new access token
// @Description Performs token rotation using HttpOnly cookie or request body token.
// @Tags auth
// @Accept json
// @Produce json
// @Param request body RefreshTokenRequest false "Optional refresh token body if cookies disabled"
// @Success 200 {object} AuthResponse
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/refresh [post]
func (h *AuthController) RefreshToken(c echo.Context) error {
	rawToken := h.getRefreshToken(c)
	if rawToken == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "MISSING_REFRESH_TOKEN", "No refresh token provided", nil)
	}

	ctx := auth.WithSessionMeta(c.Request().Context(), auth.SessionMeta{
		UserAgent: c.Request().UserAgent(),
		IPAddress: c.RealIP(),
	})
	result, err := h.service.RefreshToken(ctx, rawToken)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidToken) || errors.Is(err, domain.ErrTokenExpired) || errors.Is(err, domain.ErrTokenReuse) {
			h.clearAuthCookies(c)
		}
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	h.setAuthCookies(c, result)

	return c.JSON(http.StatusOK, AuthResponse{
		AccessToken:      result.AccessToken,
		AccessTokenCamel: result.AccessToken,
		User:             result.User,
	})
}

// Logout handles POST /api/v1/auth/logout
// @Summary Sign out user and revoke refresh token
// @Description Clears the refresh and access token cookies and revokes the active token in repository.
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} MessageResponse
// @Router /api/v1/auth/logout [post]
func (h *AuthController) Logout(c echo.Context) error {
	rawToken := h.getRefreshToken(c)
	if rawToken != "" {
		_ = h.service.Logout(c.Request().Context(), rawToken)
	}
	h.clearAuthCookies(c)
	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Logged out successfully",
	})
}

// Me handles GET /api/v1/auth/me
// @Summary Get currently authenticated user profile
// @Description Returns the profile details for the user identified by the Bearer access token.
// @Tags auth
// @Produce json
// @Security Bearer
// @Success 200 {object} map[string]interface{}
// @Failure 401 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/me [get]
func (h *AuthController) Me(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	user, err := h.service.GetUserByID(c.Request().Context(), userID)
	if err != nil {
		return middleware.ErrorResponse(c, http.StatusNotFound, "NOT_FOUND", "User not found", nil)
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"user": user,
	})
}

// GetProviders handles GET /api/v1/auth/providers
// @Summary Get supported OAuth providers status
// @Description Returns whether Google and GitHub OAuth providers are configured and active.
// @Tags auth
// @Produce json
// @Success 200 {object} ProvidersResponse
// @Router /api/v1/auth/providers [get]
func (h *AuthController) GetProviders(c echo.Context) error {
	providers := h.service.GetConfiguredOAuthProviders()
	return c.JSON(http.StatusOK, ProvidersResponse{
		Google: providers["google"],
		GitHub: providers["github"],
	})
}

// OAuthAuthorize handles GET /api/v1/auth/oauth/:provider
// @Summary OAuth provider authorization redirect
// @Description Initiates the OAuth flow by setting CSRF state cookie and redirecting to provider's consent page.
// @Tags auth
// @Param provider path string true "OAuth provider ('google' or 'github')"
// @Success 307 "Redirects to provider authorization URL"
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 503 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/oauth/{provider} [get]
func (h *AuthController) OAuthAuthorize(c echo.Context) error {
	provider := strings.ToLower(c.Param("provider"))
	if provider != "google" && provider != "github" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "UNSUPPORTED_PROVIDER", "Only 'google' and 'github' are supported", nil)
	}

	state, err := generateRandomHex(16)
	if err != nil {
		return middleware.ErrorResponse(c, http.StatusInternalServerError, "STATE_GEN_ERROR", "Failed to generate security state", nil)
	}

	// Set short-lived HttpOnly cookie for CSRF state validation (10 minutes)
	stateCookie := &http.Cookie{
		Name:     "oauth_state",
		Value:    state,
		Expires:  time.Now().Add(10 * time.Minute),
		Path:     "/api/v1/auth/oauth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(c),
	}
	c.SetCookie(stateCookie)

	authURL, err := h.service.GetOAuthAuthURL(provider, state)
	if err != nil {
		if c.QueryParam("format") == "json" {
			status, code, _ := middleware.MapDomainError(err)
			return middleware.ErrorResponse(c, status, code, err.Error(), nil)
		}
		errRedirect := fmt.Sprintf("%s/auth?oauth_error=%s", h.frontendURL, url.QueryEscape(err.Error()))
		return c.Redirect(http.StatusTemporaryRedirect, errRedirect)
	}

	return c.Redirect(http.StatusTemporaryRedirect, authURL)
}

// OAuthCallback handles GET /api/v1/auth/oauth/:provider/callback
// @Summary OAuth provider callback handler
// @Description Exchanges authorization code for credentials, provisions or logs in user, sets session cookie, and redirects to frontend.
// @Tags auth
// @Param provider path string true "OAuth provider ('google' or 'github')"
// @Param code query string false "Authorization code"
// @Param state query string false "CSRF state token"
// @Success 307 "Redirects to frontend with oauth_success=true or oauth_error"
// @Router /api/v1/auth/oauth/{provider}/callback [get]
func (h *AuthController) OAuthCallback(c echo.Context) error {
	provider := strings.ToLower(c.Param("provider"))
	if provider != "google" && provider != "github" {
		errRedirect := fmt.Sprintf("%s/auth?oauth_error=%s", h.frontendURL, url.QueryEscape("Unsupported OAuth provider"))
		return c.Redirect(http.StatusTemporaryRedirect, errRedirect)
	}

	// Check if provider returned an error query param
	if errParam := c.QueryParam("error"); errParam != "" {
		desc := c.QueryParam("error_description")
		if desc == "" {
			desc = errParam
		}
		errRedirect := fmt.Sprintf("%s/auth?oauth_error=%s", h.frontendURL, url.QueryEscape(desc))
		return c.Redirect(http.StatusTemporaryRedirect, errRedirect)
	}

	// Validate CSRF state
	stateCookie, err := c.Cookie("oauth_state")
	queryState := c.QueryParam("state")
	if err != nil || stateCookie.Value == "" || queryState == "" || stateCookie.Value != queryState {
		errRedirect := fmt.Sprintf("%s/auth?oauth_error=%s", h.frontendURL, url.QueryEscape("Security validation failed (invalid or expired OAuth state). Please try again."))
		return c.Redirect(http.StatusTemporaryRedirect, errRedirect)
	}

	// Clear state cookie
	c.SetCookie(&http.Cookie{
		Name:     "oauth_state",
		Value:    "",
		Expires:  time.Unix(0, 0),
		Path:     "/api/v1/auth/oauth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(c),
		MaxAge:   -1,
	})

	code := c.QueryParam("code")
	if code == "" {
		errRedirect := fmt.Sprintf("%s/auth?oauth_error=%s", h.frontendURL, url.QueryEscape("Missing OAuth authorization code"))
		return c.Redirect(http.StatusTemporaryRedirect, errRedirect)
	}

	ctx := auth.WithSessionMeta(c.Request().Context(), auth.SessionMeta{
		UserAgent: c.Request().UserAgent(),
		IPAddress: c.RealIP(),
	})
	result, err := h.service.HandleOAuthCallback(ctx, provider, code)
	if err != nil {
		_, _, msg := middleware.MapDomainError(err)
		errRedirect := fmt.Sprintf("%s/auth?oauth_error=%s", h.frontendURL, url.QueryEscape(msg))
		return c.Redirect(http.StatusTemporaryRedirect, errRedirect)
	}

	h.setAuthCookies(c, result)

	// Redirect to frontend with oauth_success=true (cookie is set for refresh token exchange)
	successRedirect := fmt.Sprintf("%s/auth?oauth_success=true", h.frontendURL)
	return c.Redirect(http.StatusTemporaryRedirect, successRedirect)
}

// OAuthLogin handles POST /api/v1/auth/oauth/:provider
// @Summary OAuth single sign-on direct login
// @Description Authenticates or provisions user via direct OAuth profile payload (for API integration/testing).
// @Tags auth
// @Accept json
// @Produce json
// @Param provider path string true "OAuth provider ('google' or 'github')"
// @Param request body OAuthLoginRequest false "OAuth profile payload"
// @Success 200 {object} AuthResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 409 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/oauth/{provider} [post]
func (h *AuthController) OAuthLogin(c echo.Context) error {
	provider := strings.ToLower(c.Param("provider"))
	if provider != "google" && provider != "github" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "UNSUPPORTED_PROVIDER", "Only 'google' and 'github' are supported", nil)
	}

	var req OAuthLoginRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	if req.Email == "" {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Email is required for direct OAuth authentication", nil)
	}

	ctx := auth.WithSessionMeta(c.Request().Context(), auth.SessionMeta{
		UserAgent: c.Request().UserAgent(),
		IPAddress: c.RealIP(),
	})
	result, err := h.service.OAuthLogin(ctx, provider, req.Email, req.FullName, req.AvatarURL)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	h.setAuthCookies(c, result)

	return c.JSON(http.StatusOK, AuthResponse{
		AccessToken:      result.AccessToken,
		AccessTokenCamel: result.AccessToken,
		User:             result.User,
	})
}

func generateRandomHex(byteCount int) (string, error) {
	b := make([]byte, byteCount)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func isHTTPSRequest(c echo.Context) bool {
	if c.Request().TLS != nil {
		return true
	}
	return strings.EqualFold(c.Request().Header.Get("X-Forwarded-Proto"), "https")
}

func maxAgeFromExpires(expires time.Time) int {
	seconds := int(time.Until(expires).Seconds())
	if seconds < 1 {
		return 1
	}
	return seconds
}

func (h *AuthController) setAuthCookies(c echo.Context, result *auth.AuthResult) {
	if result == nil {
		return
	}
	h.setRefreshTokenCookie(c, result.RefreshToken, result.RefreshTokenExpiresAt, result.RememberMe)
	h.setAccessTokenCookie(c, result.AccessToken, result.RememberMe)
}

func (h *AuthController) clearAuthCookies(c echo.Context) {
	h.clearRefreshTokenCookie(c)
	h.clearAccessTokenCookie(c)
}

func (h *AuthController) setRefreshTokenCookie(c echo.Context, token string, expires time.Time, rememberMe bool) {
	cookie := &http.Cookie{
		Name:     RefreshTokenCookieName,
		Value:    token,
		Path:     "/api/v1/auth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(c),
	}
	if rememberMe {
		cookie.Expires = expires
		cookie.MaxAge = maxAgeFromExpires(expires)
	}
	c.SetCookie(cookie)
}

func (h *AuthController) setAccessTokenCookie(c echo.Context, token string, rememberMe bool) {
	cookie := &http.Cookie{
		Name:     AccessTokenCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(c),
	}
	if rememberMe {
		ttl := h.service.AccessTokenExpires()
		if ttl <= 0 {
			ttl = 15 * time.Minute
		}
		expires := time.Now().Add(ttl)
		cookie.Expires = expires
		cookie.MaxAge = maxAgeFromExpires(expires)
	}
	c.SetCookie(cookie)
}

func (h *AuthController) clearRefreshTokenCookie(c echo.Context) {
	cookie := &http.Cookie{
		Name:     RefreshTokenCookieName,
		Value:    "",
		Expires:  time.Unix(0, 0),
		Path:     "/api/v1/auth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(c),
		MaxAge:   -1,
	}
	c.SetCookie(cookie)
}

func (h *AuthController) clearAccessTokenCookie(c echo.Context) {
	cookie := &http.Cookie{
		Name:     AccessTokenCookieName,
		Value:    "",
		Expires:  time.Unix(0, 0),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(c),
		MaxAge:   -1,
	}
	c.SetCookie(cookie)
}

func (h *AuthController) getRefreshToken(c echo.Context) string {
	if cookie, err := c.Cookie(RefreshTokenCookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	var req RefreshTokenRequest
	if err := c.Bind(&req); err == nil && req.RefreshToken != "" {
		return req.RefreshToken
	}
	return ""
}

// UploadAvatar handles POST /api/v1/auth/avatar
// @Summary Upload user avatar image
// @Description Accepts multipart/form-data with key 'avatar' (PNG, JPEG, WebP up to 5MB), uploads to Cloudinary under folder traceline/avatar, updates user avatar_url, and cleans up any previous custom avatar.
// @Tags auth
// @Accept mpfd
// @Produce json
// @Security Bearer
// @Param avatar formData file true "Avatar image file (PNG, JPEG, WebP, max 5MB)"
// @Success 200 {object} AvatarResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 401 {object} middleware.ErrorEnvelope
// @Failure 500 {object} middleware.ErrorEnvelope
// @Failure 503 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/avatar [post]
func (h *AuthController) UploadAvatar(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	fileHeader, err := c.FormFile("avatar")
	if err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_INPUT", "Multipart form field 'avatar' is required", nil)
	}

	user, avatarURL, err := h.service.UploadAvatar(c.Request().Context(), userID, fileHeader)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, AvatarResponse{
		AvatarURL:      avatarURL,
		AvatarURLCamel: avatarURL,
		User:           user,
	})
}

// DeleteAvatar handles DELETE /api/v1/auth/avatar
// @Summary Delete user avatar image
// @Description Removes current custom avatar from Cloudinary, clears avatar_url in database, and returns updated user profile.
// @Tags auth
// @Produce json
// @Security Bearer
// @Success 200 {object} DeleteAvatarResponse
// @Failure 401 {object} middleware.ErrorEnvelope
// @Failure 500 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/avatar [delete]
func (h *AuthController) DeleteAvatar(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	user, err := h.service.DeleteAvatar(c.Request().Context(), userID)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, DeleteAvatarResponse{
		Message: "Avatar removed successfully",
		User:    user,
	})
}

func (h *AuthController) getRefreshTokenCookie(c echo.Context) string {
	if cookie, err := c.Cookie(RefreshTokenCookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	return ""
}

// UpdateProfile handles PATCH /api/v1/auth/me
// @Summary Update current user profile
// @Description Updates full_name, role_title, and/or timezone for the authenticated user.
// @Tags auth
// @Accept json
// @Produce json
// @Security Bearer
// @Param request body UpdateProfileRequest true "Profile update payload"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/me [patch]
func (h *AuthController) UpdateProfile(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	var req UpdateProfileRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	user, err := h.service.UpdateProfile(c.Request().Context(), userID, req.FullName, req.RoleTitle, req.Timezone)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"user": user,
	})
}

// ChangePassword handles POST /api/v1/auth/change-password
// @Summary Change user password
// @Description Verifies current password (when set), sets new Argon2id hash, and revokes all other active sessions.
// @Tags auth
// @Accept json
// @Produce json
// @Security Bearer
// @Param request body ChangePasswordRequest true "Change password payload"
// @Success 200 {object} MessageResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/change-password [post]
func (h *AuthController) ChangePassword(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	var req ChangePasswordRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	err := h.service.ChangePassword(
		c.Request().Context(),
		userID,
		req.CurrentPassword,
		req.NewPassword,
		h.getRefreshTokenCookie(c),
	)
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Password updated successfully.",
	})
}

// ListSessions handles GET /api/v1/auth/sessions
// @Summary List active sessions
// @Description Lists all active non-revoked refresh token sessions for the authenticated user.
// @Tags auth
// @Produce json
// @Security Bearer
// @Success 200 {object} SessionsListResponse
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/sessions [get]
func (h *AuthController) ListSessions(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	sessions, err := h.service.ListSessions(c.Request().Context(), userID, h.getRefreshTokenCookie(c))
	if err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}
	if sessions == nil {
		sessions = []*domain.SessionSummary{}
	}

	return c.JSON(http.StatusOK, SessionsListResponse{
		Sessions: sessions,
	})
}

// RevokeSession handles DELETE /api/v1/auth/sessions/:sessionId
// @Summary Revoke a specific session
// @Description Revokes a single refresh token session family owned by the current user.
// @Tags auth
// @Produce json
// @Security Bearer
// @Param sessionId path string true "Session ID"
// @Success 200 {object} MessageResponse
// @Failure 401 {object} middleware.ErrorEnvelope
// @Failure 404 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/sessions/{sessionId} [delete]
func (h *AuthController) RevokeSession(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	sessionID := c.Param("sessionId")
	if err := h.service.RevokeSession(c.Request().Context(), userID, sessionID); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Session revoked successfully.",
	})
}

// RevokeOtherSessions handles DELETE /api/v1/auth/sessions
// @Summary Revoke all other sessions
// @Description Revokes every active session except the caller's current refresh token family.
// @Tags auth
// @Produce json
// @Security Bearer
// @Success 200 {object} MessageResponse
// @Failure 401 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/sessions [delete]
func (h *AuthController) RevokeOtherSessions(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	if err := h.service.RevokeOtherSessions(c.Request().Context(), userID, h.getRefreshTokenCookie(c)); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	return c.JSON(http.StatusOK, MessageResponse{
		Message: "All other device sessions revoked successfully.",
	})
}

// DeleteAccount handles DELETE /api/v1/auth/me
// @Summary Permanently delete user account
// @Description Permanently deletes the authenticated user account after password and confirmation checks, preventing orphaned single-owner workspaces.
// @Tags auth
// @Accept json
// @Produce json
// @Security Bearer
// @Param request body DeleteAccountRequest true "Account deletion payload"
// @Success 200 {object} MessageResponse
// @Failure 400 {object} middleware.ErrorEnvelope
// @Failure 401 {object} middleware.ErrorEnvelope
// @Failure 409 {object} middleware.ErrorEnvelope
// @Router /api/v1/auth/me [delete]
func (h *AuthController) DeleteAccount(c echo.Context) error {
	userID, ok := c.Get(middleware.ContextKeyUserID).(string)
	if !ok || userID == "" {
		return middleware.ErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED", "User context not found", nil)
	}

	var req DeleteAccountRequest
	if err := c.Bind(&req); err != nil {
		return middleware.ErrorResponse(c, http.StatusBadRequest, "INVALID_BODY", "Invalid JSON request body", nil)
	}

	if err := h.service.DeleteAccount(c.Request().Context(), userID, req.Password, req.Confirmation); err != nil {
		status, code, msg := middleware.MapDomainError(err)
		return middleware.ErrorResponse(c, status, code, msg, nil)
	}

	h.clearAuthCookies(c)
	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Account permanently deleted.",
	})
}
