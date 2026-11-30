package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"traceline/internal/auth"
)

func TestExtractPublicID(t *testing.T) {
	svc := auth.NewCloudinaryService("test_cloud", "test_key", "test_secret")

	tests := []struct {
		url      string
		expected string
	}{
		{
			url:      "https://res.cloudinary.com/test_cloud/image/upload/v1732456789/traceline/avatar/user123_456.png",
			expected: "traceline/avatar/user123_456",
		},
		{
			url:      "https://res.cloudinary.com/test_cloud/image/upload/traceline/avatar/user-abc-xyz.webp?param=value",
			expected: "traceline/avatar/user-abc-xyz",
		},
		{
			url:      "https://res.cloudinary.com/test_cloud/image/upload/w_500,h_500/v1234/traceline/avatar/custom_id.jpeg",
			expected: "traceline/avatar/custom_id",
		},
		{
			url:      "https://lh3.googleusercontent.com/a/ACg8oc...",
			expected: "",
		},
		{
			url:      "https://avatars.githubusercontent.com/u/123456",
			expected: "",
		},
		{
			url:      "",
			expected: "",
		},
	}

	for _, tc := range tests {
		actual := svc.ExtractPublicID(tc.url)
		if actual != tc.expected {
			t.Errorf("ExtractPublicID(%q): expected %q, got %q", tc.url, tc.expected, actual)
		}
	}
}

func TestCloudinaryService_UploadAvatar(t *testing.T) {
	var capturedFolder, capturedPublicID, capturedAPIKey, capturedSignature string
	var capturedFileBytes []byte

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/image/upload") {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		err := r.ParseMultipartForm(10 * 1024 * 1024)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		capturedFolder = r.FormValue("folder")
		capturedPublicID = r.FormValue("public_id")
		capturedAPIKey = r.FormValue("api_key")
		capturedSignature = r.FormValue("signature")

		file, _, err := r.FormFile("file")
		if err == nil {
			capturedFileBytes, _ = io.ReadAll(file)
			_ = file.Close()
		}

		resp := map[string]interface{}{
			"public_id":  capturedFolder + "/" + capturedPublicID,
			"secure_url": "https://res.cloudinary.com/test_cloud/image/upload/v123/traceline/avatar/test_id.png",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	svc := auth.NewCloudinaryServiceWithClient("test_cloud", "test_key", "test_secret", ts.URL, ts.Client())

	fileContent := []byte("fake-png-content")
	secureURL, err := svc.UploadAvatar(context.Background(), bytes.NewReader(fileContent), "avatar.png", "test_id")
	if err != nil {
		t.Fatalf("unexpected upload error: %v", err)
	}

	if secureURL != "https://res.cloudinary.com/test_cloud/image/upload/v123/traceline/avatar/test_id.png" {
		t.Errorf("unexpected secure URL: %s", secureURL)
	}
	if capturedFolder != "traceline/avatar" {
		t.Errorf("expected folder 'traceline/avatar', got '%s'", capturedFolder)
	}
	if capturedPublicID != "test_id" {
		t.Errorf("expected public_id 'test_id', got '%s'", capturedPublicID)
	}
	if capturedAPIKey != "test_key" {
		t.Errorf("expected api_key 'test_key', got '%s'", capturedAPIKey)
	}
	if capturedSignature == "" {
		t.Errorf("expected non-empty signature")
	}
	if string(capturedFileBytes) != "fake-png-content" {
		t.Errorf("expected file bytes 'fake-png-content', got '%s'", string(capturedFileBytes))
	}
}

func TestCloudinaryService_DeleteAvatar(t *testing.T) {
	var capturedPublicID, capturedAPIKey, capturedSignature string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/image/destroy") {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		_ = r.ParseForm()
		capturedPublicID = r.FormValue("public_id")
		capturedAPIKey = r.FormValue("api_key")
		capturedSignature = r.FormValue("signature")

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
	}))
	defer ts.Close()

	svc := auth.NewCloudinaryServiceWithClient("test_cloud", "test_key", "test_secret", ts.URL, ts.Client())

	// Test deleting by URL
	err := svc.DeleteAvatar(context.Background(), "https://res.cloudinary.com/test_cloud/image/upload/v123/traceline/avatar/my_avatar.png")
	if err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}

	if capturedPublicID != "traceline/avatar/my_avatar" {
		t.Errorf("expected public_id 'traceline/avatar/my_avatar', got '%s'", capturedPublicID)
	}
	if capturedAPIKey != "test_key" {
		t.Errorf("expected api_key 'test_key', got '%s'", capturedAPIKey)
	}
	if capturedSignature == "" {
		t.Errorf("expected non-empty signature")
	}

	// Test deleting an external non-Cloudinary URL (should safely do nothing)
	capturedPublicID = ""
	err = svc.DeleteAvatar(context.Background(), "https://lh3.googleusercontent.com/avatar.jpg")
	if err != nil {
		t.Fatalf("unexpected error deleting external url: %v", err)
	}
	if capturedPublicID != "" {
		t.Errorf("expected no HTTP destroy call for external URL, but captured: %s", capturedPublicID)
	}
}
