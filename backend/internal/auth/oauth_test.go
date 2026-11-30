package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/routes"
)

// MockOAuthClient simulates Google and GitHub OAuth handshakes.
type MockOAuthClient struct {
	configured map[string]bool
	profiles   map[string]*auth.OAuthProfile
	err        error
}

func NewMockOAuthClient() *MockOAuthClient {
	return &MockOAuthClient{
		configured: map[string]bool{
			"google": true,
			"github": true,
		},
		profiles: make(map[string]*auth.OAuthProfile),
	}
}

func (m *MockOAuthClient) IsProviderConfigured(provider string) bool {
	return m.configured[provider]
}

func (m *MockOAuthClient) GetAuthURL(provider, state string) (string, error) {
	if !m.configured[provider] {
		return "", domain.ErrOAuthNotConfigured
	}
	return "https://oauth.example.com/auth?state=" + state + "&provider=" + provider, nil
}

func (m *MockOAuthClient) ExchangeCode(ctx context.Context, provider, code string) (*auth.OAuthProfile, error) {
	if m.err != nil {
		return nil, m.err
	}
	p, ok := m.profiles[code]
	if !ok {
		return nil, errors.New("invalid code")
	}
	return p, nil
}

type dummyMailer struct{}

func (d *dummyMailer) SendPasswordResetEmail(ctx context.Context, toEmail, resetLink string) error {
	return nil
}

func setupTestAuthService(mockOAuth *MockOAuthClient) (*auth.Service, auth.Repository) {
	repo := auth.NewMemoryRepository()
	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	tokenManager := auth.NewTokenManager("test-jwt-secret-key-32-bytes-long!", 15*time.Minute)
	mailer := &dummyMailer{}

	service := auth.NewService(
		repo,
		hasher,
		tokenManager,
		mailer,
		mockOAuth,
		"http://localhost:5173",
		14*24*time.Hour,
	)
	return service, repo
}

func TestOAuth_HandleCallback_NewUser(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.profiles["valid_google_code"] = &auth.OAuthProfile{
		Provider: "google",
		OAuthID:  "google_user_123",
		Email:    "newuser@gmail.com",
		FullName: "Google User",
	}

	service, repo := setupTestAuthService(mockOAuth)
	ctx := context.Background()

	res, err := service.HandleOAuthCallback(ctx, "google", "valid_google_code")
	require.NoError(t, err)
	assert.NotEmpty(t, res.AccessToken)
	assert.NotEmpty(t, res.RefreshToken)
	assert.Equal(t, "newuser@gmail.com", res.User.Email)
	assert.Equal(t, "google", res.User.AuthProvider)
	require.NotNil(t, res.User.OAuthID)
	assert.Equal(t, "google_user_123", *res.User.OAuthID)

	// Verify user persisted in repository
	savedUser, err := repo.GetUserByEmail(ctx, "newuser@gmail.com")
	require.NoError(t, err)
	assert.Equal(t, "google", savedUser.AuthProvider)
}

func TestOAuth_HandleCallback_ExistingOAuthUser(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.profiles["code_step1"] = &auth.OAuthProfile{
		Provider: "github",
		OAuthID:  "gh_999",
		Email:    "dev@github.com",
		FullName: "GitHub Dev",
	}
	mockOAuth.profiles["code_step2"] = &auth.OAuthProfile{
		Provider: "github",
		OAuthID:  "gh_999",
		Email:    "dev@github.com",
		FullName: "GitHub Dev Renamed",
	}

	service, repo := setupTestAuthService(mockOAuth)
	ctx := context.Background()

	// 1. Initial login (registers user)
	res1, err := service.HandleOAuthCallback(ctx, "github", "code_step1")
	require.NoError(t, err)
	assert.Equal(t, "GitHub Dev", res1.User.FullName)

	// 2. Subsequent login with updated name (should succeed and update name)
	res2, err := service.HandleOAuthCallback(ctx, "github", "code_step2")
	require.NoError(t, err)
	assert.Equal(t, "GitHub Dev Renamed", res2.User.FullName)
	assert.Equal(t, res1.User.ID, res2.User.ID)

	savedUser, err := repo.GetUserByEmail(ctx, "dev@github.com")
	require.NoError(t, err)
	assert.Equal(t, "GitHub Dev Renamed", savedUser.FullName)
}

func TestOAuth_HandleCallback_ConflictWithPasswordAccount(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.profiles["google_code"] = &auth.OAuthProfile{
		Provider: "google",
		OAuthID:  "goog_456",
		Email:    "existing.local@example.com",
		FullName: "Local User",
	}

	service, _ := setupTestAuthService(mockOAuth)
	ctx := context.Background()

	// Register with email and password first
	_, err := service.Register(ctx, auth.RegisterDTO{
		Email:    "existing.local@example.com",
		Password: "Password123!",
		FullName: "Local User",
	})
	require.NoError(t, err)

	// Attempt to log in with Google using the same email (must reject)
	_, err = service.HandleOAuthCallback(ctx, "google", "google_code")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrEmailExistsWithPassword))
}

func TestOAuth_HandleCallback_ConflictWithOtherProvider(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.profiles["gh_code"] = &auth.OAuthProfile{
		Provider: "github",
		OAuthID:  "gh_111",
		Email:    "shared@example.com",
		FullName: "Shared User",
	}
	mockOAuth.profiles["goog_code"] = &auth.OAuthProfile{
		Provider: "google",
		OAuthID:  "goog_222",
		Email:    "shared@example.com",
		FullName: "Shared User",
	}

	service, _ := setupTestAuthService(mockOAuth)
	ctx := context.Background()

	// 1. First register with GitHub
	_, err := service.HandleOAuthCallback(ctx, "github", "gh_code")
	require.NoError(t, err)

	// 2. Attempt login with Google using same email (must reject)
	_, err = service.HandleOAuthCallback(ctx, "google", "goog_code")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrEmailExistsWithOtherProvider))
}

func TestOAuth_HandleCallback_NoVerifiedEmail(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.err = domain.ErrOAuthNoVerifiedEmail

	service, _ := setupTestAuthService(mockOAuth)
	ctx := context.Background()

	_, err := service.HandleOAuthCallback(ctx, "github", "some_code")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrOAuthNoVerifiedEmail))
}

func TestOAuth_GetConfiguredProviders(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.configured["google"] = true
	mockOAuth.configured["github"] = false

	service, _ := setupTestAuthService(mockOAuth)
	providers := service.GetConfiguredOAuthProviders()
	assert.True(t, providers["google"])
	assert.False(t, providers["github"])
}

func TestOAuth_HTTP_Endpoints(t *testing.T) {
	mockOAuth := NewMockOAuthClient()
	mockOAuth.profiles["test_code"] = &auth.OAuthProfile{
		Provider: "google",
		OAuthID:  "g_user_789",
		Email:    "httptest@gmail.com",
		FullName: "HTTP User",
	}

	service, _ := setupTestAuthService(mockOAuth)
	tokenManager := auth.NewTokenManager("test-jwt-secret-key-32-bytes-long!", 15*time.Minute)
	authCtrl := controllers.NewAuthController(service, "http://localhost:5173")

	e := echo.New()
	routes.RegisterAuthRoutes(e.Group("/api/v1/auth"), authCtrl, tokenManager)

	t.Run("GET /api/v1/auth/providers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/providers", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"google":true`)
		assert.Contains(t, rec.Body.String(), `"github":true`)
	})

	t.Run("GET /api/v1/auth/oauth/google - sets state and redirects", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/google", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusTemporaryRedirect, rec.Code)
		location := rec.Header().Get("Location")
		assert.Contains(t, location, "https://oauth.example.com/auth")
		assert.Contains(t, location, "provider=google")

		cookies := rec.Result().Cookies()
		var stateCookie *http.Cookie
		for _, c := range cookies {
			if c.Name == "oauth_state" {
				stateCookie = c
				break
			}
		}
		require.NotNil(t, stateCookie, "oauth_state cookie must be set")
		assert.NotEmpty(t, stateCookie.Value)
		assert.True(t, stateCookie.HttpOnly)
	})

	t.Run("GET /api/v1/auth/oauth/google/callback - invalid state redirects with error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/google/callback?code=test_code&state=wrong_state", nil)
		req.AddCookie(&http.Cookie{
			Name:  "oauth_state",
			Value: "correct_state",
		})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusTemporaryRedirect, rec.Code)
		location := rec.Header().Get("Location")
		assert.Contains(t, location, "oauth_error")
		assert.Contains(t, location, "Security+validation+failed")
	})

	t.Run("GET /api/v1/auth/oauth/google/callback - valid state sets session cookie and redirects", func(t *testing.T) {
		state := "correct_state_123"
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/google/callback?code=test_code&state="+state, nil)
		req.AddCookie(&http.Cookie{
			Name:  "oauth_state",
			Value: state,
		})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusTemporaryRedirect, rec.Code)
		location := rec.Header().Get("Location")
		assert.Equal(t, "http://localhost:5173/auth?oauth_success=true", location)

		cookies := rec.Result().Cookies()
		var refreshCookie *http.Cookie
		for _, c := range cookies {
			if c.Name == controllers.RefreshTokenCookieName {
				refreshCookie = c
				break
			}
		}
		require.NotNil(t, refreshCookie, "refresh_token cookie must be set")
		assert.NotEmpty(t, refreshCookie.Value)
		assert.True(t, refreshCookie.HttpOnly)
	})
}
