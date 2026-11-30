package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/routes"
)

// mockAvatarStorage implements auth.AvatarStorage for controller tests
type mockAvatarStorage struct {
	uploadedURL string
	deletedURL  string
	err         error
}

func (m *mockAvatarStorage) IsConfigured() bool {
	return true
}

func (m *mockAvatarStorage) UploadAvatar(ctx context.Context, file io.Reader, filename string, publicID string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	m.uploadedURL = fmt.Sprintf("https://res.cloudinary.com/test_cloud/image/upload/v12345/traceline/avatar/%s.png", publicID)
	return m.uploadedURL, nil
}

func (m *mockAvatarStorage) DeleteAvatar(ctx context.Context, publicIDOrURL string) error {
	m.deletedURL = publicIDOrURL
	return nil
}

func (m *mockAvatarStorage) ExtractPublicID(avatarURL string) string {
	svc := auth.NewCloudinaryService("test_cloud", "test_key", "test_secret")
	return svc.ExtractPublicID(avatarURL)
}

func setupAvatarTestApp(t *testing.T) (*echo.Echo, *auth.Service, auth.Repository, *mockAvatarStorage, *auth.TokenManager, *domain.User) {
	repo := auth.NewMemoryRepository()
	hasher := auth.NewPasswordHasher(auth.DefaultArgon2Params)
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)
	storage := &mockAvatarStorage{}

	service := auth.NewService(
		repo,
		hasher,
		tokenManager,
		nil,
		nil,
		"http://localhost:5173",
		14*24*time.Hour,
	)
	service.SetAvatarStorage(storage)

	ctrl := controllers.NewAuthController(service, "http://localhost:5173")

	e := echo.New()
	e.Use(middleware.RequestID())

	api := e.Group("/api/v1")
	routes.RegisterAuthRoutes(api.Group("/auth"), ctrl, tokenManager)

	// Create a test user in repository
	user := &domain.User{
		ID:        "user-123",
		Email:     "avataruser@example.com",
		FullName:  "Avatar User",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := repo.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}

	return e, service, repo, storage, tokenManager, user
}

func createMultipartAvatarRequest(fieldName, filename, contentType string, content []byte) (*bytes.Buffer, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreatePart(map[string][]string{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, filename)},
		"Content-Type":        {contentType},
	})
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(content); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}

	return body, writer.FormDataContentType(), nil
}

func TestUploadAvatar_Success(t *testing.T) {
	e, _, repo, storage, tokenManager, user := setupAvatarTestApp(t)

	accessToken, err := tokenManager.GenerateAccessToken(user)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	// 1x1 valid PNG bytes
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
		0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}

	body, contentType, err := createMultipartAvatarRequest("avatar", "test.png", "image/png", pngBytes)
	if err != nil {
		t.Fatalf("failed to create multipart body: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/avatar", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	var res controllers.AvatarResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.AvatarURL == "" {
		t.Errorf("expected non-empty avatar_url")
	}
	if res.User == nil || res.User.AvatarURL == nil || *res.User.AvatarURL != res.AvatarURL {
		t.Errorf("expected user.avatar_url to match returned avatar_url")
	}

	// Verify database was updated
	updatedUser, _ := repo.GetUserByID(context.Background(), user.ID)
	if updatedUser == nil || updatedUser.AvatarURL == nil || *updatedUser.AvatarURL != res.AvatarURL {
		t.Errorf("database user avatar_url was not updated")
	}

	// Now upload a new avatar to verify old avatar is deleted
	oldURL := res.AvatarURL
	body2, contentType2, _ := createMultipartAvatarRequest("avatar", "test2.png", "image/png", pngBytes)
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/avatar", body2)
	req2.Header.Set("Content-Type", contentType2)
	req2.Header.Set("Authorization", "Bearer "+accessToken)
	rec2 := httptest.NewRecorder()
	e.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("second upload failed with code %d", rec2.Code)
	}

	if storage.deletedURL != oldURL {
		t.Errorf("expected storage.deletedURL to be %s, got %s", oldURL, storage.deletedURL)
	}
}

func TestUploadAvatar_InvalidFormat(t *testing.T) {
	e, _, _, _, tokenManager, user := setupAvatarTestApp(t)

	accessToken, _ := tokenManager.GenerateAccessToken(user)

	// Text content with text/plain
	body, contentType, err := createMultipartAvatarRequest("avatar", "test.txt", "text/plain", []byte("plain text content"))
	if err != nil {
		t.Fatalf("failed to create multipart body: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/avatar", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d. Body: %s", rec.Code, rec.Body.String())
	}
}

func TestUploadAvatar_ExceedsSizeLimit(t *testing.T) {
	e, _, _, _, tokenManager, user := setupAvatarTestApp(t)

	accessToken, _ := tokenManager.GenerateAccessToken(user)

	// 5MB + 1 byte payload
	largeContent := make([]byte, 5*1024*1024+1)
	body, contentType, err := createMultipartAvatarRequest("avatar", "large.png", "image/png", largeContent)
	if err != nil {
		t.Fatalf("failed to create multipart body: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/avatar", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 for oversized avatar, got %d. Body: %s", rec.Code, rec.Body.String())
	}
}

func TestUploadAvatar_Unauthenticated(t *testing.T) {
	e, _, _, _, _, _ := setupAvatarTestApp(t)

	body, contentType, _ := createMultipartAvatarRequest("avatar", "test.png", "image/png", []byte{0x89, 0x50, 0x4E, 0x47})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/avatar", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}

func TestDeleteAvatar_Success(t *testing.T) {
	e, _, repo, storage, tokenManager, user := setupAvatarTestApp(t)

	// Set an existing avatar on the user
	initialAvatar := "https://res.cloudinary.com/test_cloud/image/upload/v123/traceline/avatar/user123_existing.png"
	user.AvatarURL = &initialAvatar
	_ = repo.UpdateUser(context.Background(), user)

	accessToken, _ := tokenManager.GenerateAccessToken(user)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/avatar", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	var res controllers.DeleteAvatarResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.Message != "Avatar removed successfully" {
		t.Errorf("unexpected message: %s", res.Message)
	}
	if res.User != nil && res.User.AvatarURL != nil {
		t.Errorf("expected user.avatar_url to be nil, got: %v", *res.User.AvatarURL)
	}

	// Verify storage.DeleteAvatar was called
	if storage.deletedURL != initialAvatar {
		t.Errorf("expected deletedURL to be %s, got %s", initialAvatar, storage.deletedURL)
	}

	// Verify database record has avatar_url == nil
	updatedUser, _ := repo.GetUserByID(context.Background(), user.ID)
	if updatedUser.AvatarURL != nil {
		t.Errorf("expected DB avatar_url to be nil, got: %s", *updatedUser.AvatarURL)
	}
}

func TestDeleteAvatar_Unauthenticated(t *testing.T) {
	e, _, _, _, _, _ := setupAvatarTestApp(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/avatar", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}
