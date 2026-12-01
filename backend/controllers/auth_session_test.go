package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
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

func setupAuthSessionTestApp() (*echo.Echo, *auth.Service, auth.Repository) {
	repo := auth.NewMemoryRepository()
	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	service := auth.NewService(
		repo,
		hasher,
		tokenManager,
		nil,
		nil,
		"http://localhost:5173",
		14*24*time.Hour,
	)

	ctrl := controllers.NewAuthController(service, "http://localhost:5173")

	e := echo.New()
	e.Use(middleware.RequestID())
	routes.RegisterAuthRoutes(e.Group("/api/v1/auth"), ctrl, tokenManager)
	return e, service, repo
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestAuthSession_RememberMe_PersistentVsSessionCookies(t *testing.T) {
	e, _, _ := setupAuthSessionTestApp()

	// 1. Register with remember_me=true -> persistent 14-day cookies
	regBody, _ := json.Marshal(map[string]interface{}{
		"email":       "remember@traceline.dev",
		"password":    "StrongPass123!",
		"full_name":   "Remember User",
		"remember_me": true,
	})
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	e.ServeHTTP(regRec, regReq)
	require.Equal(t, http.StatusCreated, regRec.Code, regRec.Body.String())

	regCookies := regRec.Result().Cookies()
	regRefresh := findCookie(regCookies, controllers.RefreshTokenCookieName)
	regAccess := findCookie(regCookies, controllers.AccessTokenCookieName)
	require.NotNil(t, regRefresh)
	require.NotNil(t, regAccess)
	assert.True(t, regRefresh.HttpOnly)
	assert.True(t, regAccess.HttpOnly)
	assert.Greater(t, regRefresh.MaxAge, 13*24*3600)
	assert.False(t, regRefresh.Expires.IsZero())
	assert.Greater(t, regAccess.MaxAge, 0)

	// 2. Login with rememberMe=false (camelCase) -> session-only cookies (no MaxAge/Expires)
	loginBody, _ := json.Marshal(map[string]interface{}{
		"email":      "remember@traceline.dev",
		"password":   "StrongPass123!",
		"rememberMe": false,
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	e.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusOK, loginRec.Code, loginRec.Body.String())

	loginCookies := loginRec.Result().Cookies()
	loginRefresh := findCookie(loginCookies, controllers.RefreshTokenCookieName)
	loginAccess := findCookie(loginCookies, controllers.AccessTokenCookieName)
	require.NotNil(t, loginRefresh)
	require.NotNil(t, loginAccess)
	assert.Equal(t, 0, loginRefresh.MaxAge)
	assert.True(t, loginRefresh.Expires.IsZero())
	assert.Equal(t, 0, loginAccess.MaxAge)
	assert.True(t, loginAccess.Expires.IsZero())

	// 3. Refreshing a session-only token preserves session-only cookie attributes
	refreshReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refreshReq.AddCookie(loginRefresh)
	refreshRec := httptest.NewRecorder()
	e.ServeHTTP(refreshRec, refreshReq)
	require.Equal(t, http.StatusOK, refreshRec.Code, refreshRec.Body.String())

	rotatedRefresh := findCookie(refreshRec.Result().Cookies(), controllers.RefreshTokenCookieName)
	require.NotNil(t, rotatedRefresh)
	assert.NotEqual(t, loginRefresh.Value, rotatedRefresh.Value)
	assert.Equal(t, 0, rotatedRefresh.MaxAge)
	assert.True(t, rotatedRefresh.Expires.IsZero())

	// 4. Logout clears both refresh_token and access_token cookies
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.AddCookie(rotatedRefresh)
	logoutRec := httptest.NewRecorder()
	e.ServeHTTP(logoutRec, logoutReq)
	require.Equal(t, http.StatusOK, logoutRec.Code)

	clearedRefresh := findCookie(logoutRec.Result().Cookies(), controllers.RefreshTokenCookieName)
	clearedAccess := findCookie(logoutRec.Result().Cookies(), controllers.AccessTokenCookieName)
	require.NotNil(t, clearedRefresh)
	require.NotNil(t, clearedAccess)
	assert.Equal(t, -1, clearedRefresh.MaxAge)
	assert.Equal(t, -1, clearedAccess.MaxAge)
}

func TestAuthSession_AccessTokenCookieAuthAndHeaderPrecedence(t *testing.T) {
	e, _, _ := setupAuthSessionTestApp()

	regBody, _ := json.Marshal(map[string]interface{}{
		"email":     "cookie@traceline.dev",
		"password":  "StrongPass123!",
		"full_name": "Cookie User",
	})
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	e.ServeHTTP(regRec, regReq)
	require.Equal(t, http.StatusCreated, regRec.Code)

	accessCookie := findCookie(regRec.Result().Cookies(), controllers.AccessTokenCookieName)
	require.NotNil(t, accessCookie)

	// 1. Cookie-only /me succeeds without Authorization header
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.AddCookie(accessCookie)
	meRec := httptest.NewRecorder()
	e.ServeHTTP(meRec, meReq)
	require.Equal(t, http.StatusOK, meRec.Code, meRec.Body.String())
	assert.Contains(t, meRec.Body.String(), "cookie@traceline.dev")

	// 2. Explicit invalid Bearer header must still return 401 even when valid cookie is present
	badHeaderReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	badHeaderReq.AddCookie(accessCookie)
	badHeaderReq.Header.Set("Authorization", "Bearer invalid-token")
	badHeaderRec := httptest.NewRecorder()
	e.ServeHTTP(badHeaderRec, badHeaderReq)
	assert.Equal(t, http.StatusUnauthorized, badHeaderRec.Code)
}

func TestAuthSession_ConcurrentRefreshGraceAndReuseDetection(t *testing.T) {
	e, service, _ := setupAuthSessionTestApp()
	ctx := context.Background()

	initial, err := service.Register(ctx, auth.RegisterDTO{
		Email:    "concurrent@traceline.dev",
		Password: "StrongPass123!",
		FullName: "Concurrent User",
	})
	require.NoError(t, err)

	// 1. Concurrent refreshes with the same refresh token must all succeed without triggering reuse revocation
	const workers = 8
	var wg sync.WaitGroup
	results := make([]*auth.AuthResult, workers)
	errs := make([]error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = service.RefreshToken(ctx, initial.RefreshToken)
		}(i)
	}
	wg.Wait()

	for i := 0; i < workers; i++ {
		require.NoError(t, errs[i], "worker %d should succeed", i)
		require.NotNil(t, results[i])
		assert.Equal(t, results[0].RefreshToken, results[i].RefreshToken)
	}

	// 2. Sequential duplicate refresh within grace window also succeeds and returns same rotated token
	dupRes, err := service.RefreshToken(ctx, initial.RefreshToken)
	require.NoError(t, err)
	assert.Equal(t, results[0].RefreshToken, dupRes.RefreshToken)

	// 3. Rotating the new token to R3 succeeds
	r3Res, err := service.RefreshToken(ctx, dupRes.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, dupRes.RefreshToken, r3Res.RefreshToken)

	// 4. Replaying initial token AFTER R2 was already rotated to R3 must trigger ErrTokenReuse and revoke family
	_, err = service.RefreshToken(ctx, initial.RefreshToken)
	require.ErrorIs(t, err, domain.ErrTokenReuse)

	// 5. Family revocation means R3 is now also invalidated
	refreshReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refreshReq.AddCookie(&http.Cookie{
		Name:  controllers.RefreshTokenCookieName,
		Value: r3Res.RefreshToken,
	})
	refreshRec := httptest.NewRecorder()
	e.ServeHTTP(refreshRec, refreshReq)
	assert.Equal(t, http.StatusUnauthorized, refreshRec.Code)
}

func TestAuthSession_LogoutInvalidatesGraceCache(t *testing.T) {
	_, service, _ := setupAuthSessionTestApp()
	ctx := context.Background()

	initial, err := service.Register(ctx, auth.RegisterDTO{
		Email:    "logoutgrace@traceline.dev",
		Password: "StrongPass123!",
		FullName: "Logout Grace",
	})
	require.NoError(t, err)

	rotated, err := service.RefreshToken(ctx, initial.RefreshToken)
	require.NoError(t, err)

	require.NoError(t, service.Logout(ctx, rotated.RefreshToken))

	// Even within 15s, replaying initial token after logout must fail with ErrTokenReuse
	_, err = service.RefreshToken(ctx, initial.RefreshToken)
	require.ErrorIs(t, err, domain.ErrTokenReuse)
}

func TestAuthSession_LogoutWithRotatedTokenRevokesFamily(t *testing.T) {
	_, service, _ := setupAuthSessionTestApp()
	ctx := context.Background()

	initial, err := service.Register(ctx, auth.RegisterDTO{
		Email:    "logoutfamily@traceline.dev",
		Password: "StrongPass123!",
		FullName: "Logout Family",
	})
	require.NoError(t, err)

	rotated, err := service.RefreshToken(ctx, initial.RefreshToken)
	require.NoError(t, err)

	// Calling Logout with the earlier token in the family must revoke the entire session family
	require.NoError(t, service.Logout(ctx, initial.RefreshToken))

	_, err = service.RefreshToken(ctx, rotated.RefreshToken)
	require.ErrorIs(t, err, domain.ErrTokenReuse)
}

type cancelAwareRepo struct {
	auth.Repository
	onCreateRefresh func()
}

func (r *cancelAwareRepo) CreateRefreshToken(ctx context.Context, token *domain.RefreshTokenRecord) error {
	if r.onCreateRefresh != nil {
		r.onCreateRefresh()
	}
	// Simulate Postgres honoring ctx cancellation if caller passed a cancellable ctx directly
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.Repository.CreateRefreshToken(ctx, token)
}

func TestAuthSession_RefreshCompletesAtomicallyWhenCallerCancelsMidFlight(t *testing.T) {
	baseRepo := auth.NewMemoryRepository()
	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	reqCtx, cancelReq := context.WithCancel(context.Background())
	defer cancelReq()

	repo := &cancelAwareRepo{
		Repository: baseRepo,
		onCreateRefresh: func() {
			// Cancel HTTP caller context right before CreateRefreshToken runs (after RevokeRefreshToken)
			cancelReq()
		},
	}

	service := auth.NewService(
		repo,
		hasher,
		tokenManager,
		nil,
		nil,
		"http://localhost:5173",
		14*24*time.Hour,
	)

	initial, err := service.Register(context.Background(), auth.RegisterDTO{
		Email:    "midflight@traceline.dev",
		Password: "StrongPass123!",
		FullName: "Midflight Cancel",
	})
	require.NoError(t, err)

	// Wait until CreateRefreshToken triggers cancelReq()
	_, err = service.RefreshToken(reqCtx, initial.RefreshToken)
	require.ErrorIs(t, err, context.Canceled)

	// A reloaded page immediately retrying with the same refresh token must succeed via grace cache
	// instead of encountering an orphaned revoked token + ErrTokenReuse
	var retryRes *auth.AuthResult
	require.Eventually(t, func() bool {
		var retryErr error
		retryRes, retryErr = service.RefreshToken(context.Background(), initial.RefreshToken)
		return retryErr == nil && retryRes != nil
	}, time.Second, 10*time.Millisecond)
	assert.NotEqual(t, initial.RefreshToken, retryRes.RefreshToken)
}
