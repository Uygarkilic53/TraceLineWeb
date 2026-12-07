package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/routes"
)

func setupProfileTestApp(t *testing.T) (*echo.Echo, *auth.Service, auth.Repository, *mockAvatarStorage) {
	t.Helper()
	repo := auth.NewMemoryRepository()
	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)
	storage := &mockAvatarStorage{}

	svc := auth.NewService(
		repo,
		hasher,
		tokenManager,
		nil,
		nil,
		"http://localhost:5173",
		14*24*time.Hour,
	)
	svc.SetAvatarStorage(storage)

	ctrl := controllers.NewAuthController(svc, "http://localhost:5173")
	e := echo.New()
	e.Use(middleware.RequestID())
	api := e.Group("/api/v1")
	routes.RegisterAuthRoutes(api.Group("/auth"), ctrl, tokenManager)
	return e, svc, repo, storage
}

func extractRefreshCookie(res *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range res.Result().Cookies() {
		if c.Name == controllers.RefreshTokenCookieName {
			return c
		}
	}
	return nil
}

func TestProfileAndHasPassword(t *testing.T) {
	e, _, _, _ := setupProfileTestApp(t)

	// 1. Register local user
	regBody := `{"email":"alice@example.com","password":"StrongPassword123!","full_name":"Alice Smith"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(regBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 register, got %d: %s", rec.Code, rec.Body.String())
	}

	var regResp struct {
		AccessToken string                 `json:"access_token"`
		User        map[string]interface{} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &regResp)
	if hasPwd, _ := regResp.User["has_password"].(bool); !hasPwd {
		t.Fatalf("expected local user has_password=true, got %v", regResp.User["has_password"])
	}

	// 2. Reject invalid full_name
	badReq := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", strings.NewReader(`{"full_name":"   "}`))
	badReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	badReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	badRec := httptest.NewRecorder()
	e.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty full_name, got %d", badRec.Code)
	}

	// 3. Valid PATCH /me persists role_title and timezone
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", strings.NewReader(`{"full_name":"Alice Cooper","role_title":"Staff Engineer","timezone":"America/New_York"}`))
	patchReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	patchReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	patchRec := httptest.NewRecorder()
	e.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("expected 200 patch profile, got %d: %s", patchRec.Code, patchRec.Body.String())
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	meRec := httptest.NewRecorder()
	e.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 get me, got %d", meRec.Code)
	}
	var meResp struct {
		User map[string]interface{} `json:"user"`
	}
	_ = json.Unmarshal(meRec.Body.Bytes(), &meResp)
	if meResp.User["full_name"] != "Alice Cooper" || meResp.User["role_title"] != "Staff Engineer" || meResp.User["timezone"] != "America/New_York" {
		t.Fatalf("unexpected updated user profile: %+v", meResp.User)
	}

	// 4. Direct OAuth login creates user with has_password=false and can set initial password without current_password
	oauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oauth/google", strings.NewReader(`{"email":"oauthuser@example.com","full_name":"OAuth User"}`))
	oauthReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	oauthRec := httptest.NewRecorder()
	e.ServeHTTP(oauthRec, oauthReq)
	if oauthRec.Code != http.StatusOK {
		t.Fatalf("expected 200 oauth login, got %d: %s", oauthRec.Code, oauthRec.Body.String())
	}
	var oauthResp struct {
		AccessToken string                 `json:"access_token"`
		User        map[string]interface{} `json:"user"`
	}
	_ = json.Unmarshal(oauthRec.Body.Bytes(), &oauthResp)
	if hasPwd, _ := oauthResp.User["has_password"].(bool); hasPwd {
		t.Fatalf("expected OAuth user has_password=false initially")
	}

	setPwdReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", strings.NewReader(`{"new_password":"NewOAuthPassword123!"}`))
	setPwdReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	setPwdReq.Header.Set(echo.HeaderAuthorization, "Bearer "+oauthResp.AccessToken)
	setPwdRec := httptest.NewRecorder()
	e.ServeHTTP(setPwdRec, setPwdReq)
	if setPwdRec.Code != http.StatusOK {
		t.Fatalf("expected 200 setting initial password for OAuth user, got %d: %s", setPwdRec.Code, setPwdRec.Body.String())
	}

	oauthMeReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	oauthMeReq.Header.Set(echo.HeaderAuthorization, "Bearer "+oauthResp.AccessToken)
	oauthMeRec := httptest.NewRecorder()
	e.ServeHTTP(oauthMeRec, oauthMeReq)
	var oauthMeResp struct {
		User map[string]interface{} `json:"user"`
	}
	_ = json.Unmarshal(oauthMeRec.Body.Bytes(), &oauthMeResp)
	if hasPwd, _ := oauthMeResp.User["has_password"].(bool); !hasPwd {
		t.Fatalf("expected OAuth user has_password=true after setting password")
	}
}

func TestChangePasswordAndSessions(t *testing.T) {
	e, _, _, _ := setupProfileTestApp(t)

	// Register Alice
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"alice@example.com","password":"Password123!","full_name":"Alice"}`))
	regReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	regReq.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X) Chrome/122.0")
	regRec := httptest.NewRecorder()
	e.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 register, got %d", regRec.Code)
	}
	var regResp struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regResp)
	cookie1 := extractRefreshCookie(regRec)
	if cookie1 == nil {
		t.Fatalf("expected refresh cookie on register")
	}

	// Second login (Desktop Firefox)
	loginReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"alice@example.com","password":"Password123!"}`))
	loginReq2.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	loginReq2.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Firefox/124.0")
	loginRec2 := httptest.NewRecorder()
	e.ServeHTTP(loginRec2, loginReq2)
	if loginRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 second login, got %d", loginRec2.Code)
	}
	cookie2 := extractRefreshCookie(loginRec2)

	// Wrong current password -> 401
	wrongPwdReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", strings.NewReader(`{"current_password":"WrongPassword!","new_password":"BrandNewPassword123!"}`))
	wrongPwdReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	wrongPwdReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	wrongPwdRec := httptest.NewRecorder()
	e.ServeHTTP(wrongPwdRec, wrongPwdReq)
	if wrongPwdRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong current password, got %d", wrongPwdRec.Code)
	}

	// List sessions from session 1 cookie -> 2 sessions, session 1 marked current
	sessReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/sessions", nil)
	sessReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	sessReq.AddCookie(cookie1)
	sessRec := httptest.NewRecorder()
	e.ServeHTTP(sessRec, sessReq)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("expected 200 list sessions, got %d: %s", sessRec.Code, sessRec.Body.String())
	}
	var sessResp struct {
		Sessions []struct {
			ID        string `json:"id"`
			UserAgent string `json:"user_agent"`
			IsCurrent bool   `json:"is_current"`
		} `json:"sessions"`
	}
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessResp)
	if len(sessResp.Sessions) != 2 {
		t.Fatalf("expected 2 active sessions, got %d", len(sessResp.Sessions))
	}
	if !sessResp.Sessions[0].IsCurrent {
		t.Fatalf("expected current session first, got %+v", sessResp.Sessions)
	}

	// Cross-user isolation: register Bob and ensure Bob cannot revoke Alice's session
	bobReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"bob@example.com","password":"BobPassword123!","full_name":"Bob"}`))
	bobReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	bobRec := httptest.NewRecorder()
	e.ServeHTTP(bobRec, bobReq)
	var bobResp struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(bobRec.Body.Bytes(), &bobResp)

	crossReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/sessions/"+sessResp.Sessions[1].ID, nil)
	crossReq.Header.Set(echo.HeaderAuthorization, "Bearer "+bobResp.AccessToken)
	crossRec := httptest.NewRecorder()
	e.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when revoking another user's session, got %d", crossRec.Code)
	}

	// Valid change password with session 1 cookie -> keeps session 1, revokes session 2
	chgReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", strings.NewReader(`{"current_password":"Password123!","new_password":"BrandNewPassword123!"}`))
	chgReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	chgReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	chgReq.AddCookie(cookie1)
	chgRec := httptest.NewRecorder()
	e.ServeHTTP(chgRec, chgReq)
	if chgRec.Code != http.StatusOK {
		t.Fatalf("expected 200 change password, got %d: %s", chgRec.Code, chgRec.Body.String())
	}

	// Session 2 refresh must fail (revoked)
	ref2Req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	ref2Req.AddCookie(cookie2)
	ref2Rec := httptest.NewRecorder()
	e.ServeHTTP(ref2Rec, ref2Req)
	if ref2Rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected revoked session 2 refresh to fail with 401, got %d", ref2Rec.Code)
	}

	// Session 1 still works
	sessAfterReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/sessions", nil)
	sessAfterReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	sessAfterReq.AddCookie(cookie1)
	sessAfterRec := httptest.NewRecorder()
	e.ServeHTTP(sessAfterRec, sessAfterReq)
	var sessAfterResp struct {
		Sessions []struct {
			ID        string `json:"id"`
			IsCurrent bool   `json:"is_current"`
		} `json:"sessions"`
	}
	_ = json.Unmarshal(sessAfterRec.Body.Bytes(), &sessAfterResp)
	if len(sessAfterResp.Sessions) != 1 || !sessAfterResp.Sessions[0].IsCurrent {
		t.Fatalf("expected only current session to remain after change-password, got %+v", sessAfterResp.Sessions)
	}

	// Login again and revoke others via DELETE /sessions
	loginReq3 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"alice@example.com","password":"BrandNewPassword123!"}`))
	loginReq3.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	loginRec3 := httptest.NewRecorder()
	e.ServeHTTP(loginRec3, loginReq3)
	if loginRec3.Code != http.StatusOK {
		t.Fatalf("expected login with new password 200, got %d", loginRec3.Code)
	}

	revOthersReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/sessions", nil)
	revOthersReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	revOthersReq.AddCookie(cookie1)
	revOthersRec := httptest.NewRecorder()
	e.ServeHTTP(revOthersRec, revOthersReq)
	if revOthersRec.Code != http.StatusOK {
		t.Fatalf("expected 200 revoke other sessions, got %d", revOthersRec.Code)
	}

	// Also verify DELETE /sessions/:sessionId works on the remaining session
	delCurrReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/sessions/"+sessAfterResp.Sessions[0].ID, nil)
	delCurrReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	delCurrRec := httptest.NewRecorder()
	e.ServeHTTP(delCurrRec, delCurrReq)
	if delCurrRec.Code != http.StatusOK {
		t.Fatalf("expected 200 revoke single session, got %d", delCurrRec.Code)
	}
}

func TestDeleteAccount_GuardAndCleanup(t *testing.T) {
	e, svc, repo, storage := setupProfileTestApp(t)

	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"owner@example.com","password":"OwnerPassword123!","full_name":"Owner"}`))
	regReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	regRec := httptest.NewRecorder()
	e.ServeHTTP(regRec, regReq)
	var regResp struct {
		AccessToken string       `json:"access_token"`
		User        domain.User  `json:"user"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regResp)

	// Set avatar so cleanup can be verified
	user, _ := repo.GetUserByID(context.Background(), regResp.User.ID)
	av := "https://res.cloudinary.com/test_cloud/image/upload/v12345/traceline/avatar/owner.png"
	user.AvatarURL = &av
	_ = repo.UpdateUser(context.Background(), user)

	// 1. Bad confirmation -> 400
	badConf := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/me", bytes.NewBufferString(`{"password":"OwnerPassword123!","confirmation":"NOPE"}`))
	badConf.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	badConf.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	badConfRec := httptest.NewRecorder()
	e.ServeHTTP(badConfRec, badConf)
	if badConfRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad confirmation, got %d", badConfRec.Code)
	}

	// 2. Wrong password -> 401
	badPwd := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/me", bytes.NewBufferString(`{"password":"WrongPassword!","confirmation":"DELETE"}`))
	badPwd.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	badPwd.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	badPwdRec := httptest.NewRecorder()
	e.ServeHTTP(badPwdRec, badPwd)
	if badPwdRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", badPwdRec.Code)
	}

	// 3. Sole workspace owner guard -> 409 SOLE_WORKSPACE_OWNER
	svc.SetAccountWorkspaceGuard(func(ctx context.Context, userID string) error {
		return domain.ErrSoleWorkspaceOwner
	})
	guardReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/me", bytes.NewBufferString(`{"password":"OwnerPassword123!","confirmation":"DELETE"}`))
	guardReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	guardReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	guardRec := httptest.NewRecorder()
	e.ServeHTTP(guardRec, guardReq)
	if guardRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 SOLE_WORKSPACE_OWNER, got %d: %s", guardRec.Code, guardRec.Body.String())
	}

	// 4. Co-owner present (guard succeeds) -> 200 + avatar deleted + user gone
	svc.SetAccountWorkspaceGuard(func(ctx context.Context, userID string) error {
		return nil
	})
	okReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/me", bytes.NewBufferString(`{"password":"OwnerPassword123!","confirmation":"DELETE"}`))
	okReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	okReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	okRec := httptest.NewRecorder()
	e.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 delete account, got %d: %s", okRec.Code, okRec.Body.String())
	}
	if storage.deletedURL != av {
		t.Fatalf("expected avatar %q cleaned up, got %q", av, storage.deletedURL)
	}
	if c := extractRefreshCookie(okRec); c == nil || c.MaxAge != -1 {
		t.Fatalf("expected refresh cookie cleared on account deletion")
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.Header.Set(echo.HeaderAuthorization, "Bearer "+regResp.AccessToken)
	meRec := httptest.NewRecorder()
	e.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after account deletion, got %d", meRec.Code)
	}
}
