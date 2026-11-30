package auth

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"traceline/internal/domain"
)

const (
	// CloudinaryAvatarFolder defines the exact folder path where user avatars are stored.
	CloudinaryAvatarFolder = "traceline/avatar"
	DefaultCloudinaryBase  = "https://api.cloudinary.com/v1_1"
)

// AvatarStorage defines the contract for uploading and removing avatar assets.
type AvatarStorage interface {
	IsConfigured() bool
	UploadAvatar(ctx context.Context, file io.Reader, filename string, publicID string) (string, error)
	DeleteAvatar(ctx context.Context, publicIDOrURL string) error
	ExtractPublicID(avatarURL string) string
}

// CloudinaryService implements AvatarStorage using direct HTTP REST requests without external SDKs.
type CloudinaryService struct {
	cloudName  string
	apiKey     string
	apiSecret  string
	baseURL    string
	httpClient *http.Client
}

// NewCloudinaryService creates a production CloudinaryService.
func NewCloudinaryService(cloudName, apiKey, apiSecret string) *CloudinaryService {
	return NewCloudinaryServiceWithClient(cloudName, apiKey, apiSecret, DefaultCloudinaryBase, &http.Client{
		Timeout: 30 * time.Second,
	})
}

// NewCloudinaryServiceWithClient creates a CloudinaryService with customized baseURL and HTTP client (useful for testing).
func NewCloudinaryServiceWithClient(cloudName, apiKey, apiSecret, baseURL string, httpClient *http.Client) *CloudinaryService {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	if baseURL == "" {
		baseURL = DefaultCloudinaryBase
	}
	return &CloudinaryService{
		cloudName:  cloudName,
		apiKey:     apiKey,
		apiSecret:  apiSecret,
		baseURL:    strings.TrimSuffix(baseURL, "/"),
		httpClient: httpClient,
	}
}

// IsConfigured returns true when Cloudinary credentials are fully populated.
func (c *CloudinaryService) IsConfigured() bool {
	return strings.TrimSpace(c.cloudName) != "" &&
		strings.TrimSpace(c.apiKey) != "" &&
		strings.TrimSpace(c.apiSecret) != ""
}

// UploadAvatar uploads the image file to Cloudinary under folder "traceline/avatar".
func (c *CloudinaryService) UploadAvatar(ctx context.Context, file io.Reader, filename string, publicID string) (string, error) {
	if !c.IsConfigured() {
		return "", domain.ErrAvatarStorageNotConfigured
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	folder := CloudinaryAvatarFolder

	// Build parameters to sign
	paramsToSign := map[string]string{
		"folder":    folder,
		"timestamp": timestamp,
	}
	if publicID != "" {
		paramsToSign["public_id"] = publicID
	}

	signature := generateCloudinarySignature(paramsToSign, c.apiSecret)

	// Prepare multipart form body
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	if err := writer.WriteField("api_key", c.apiKey); err != nil {
		return "", fmt.Errorf("write api_key field: %w", err)
	}
	if err := writer.WriteField("timestamp", timestamp); err != nil {
		return "", fmt.Errorf("write timestamp field: %w", err)
	}
	if err := writer.WriteField("folder", folder); err != nil {
		return "", fmt.Errorf("write folder field: %w", err)
	}
	if publicID != "" {
		if err := writer.WriteField("public_id", publicID); err != nil {
			return "", fmt.Errorf("write public_id field: %w", err)
		}
	}
	if err := writer.WriteField("signature", signature); err != nil {
		return "", fmt.Errorf("write signature field: %w", err)
	}

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("create file form field: %w", err)
	}
	if _, err := io.Copy(part, file); err != nil {
		return "", fmt.Errorf("copy file data: %w", err)
	}

	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("close multipart writer: %w", err)
	}

	uploadURL := fmt.Sprintf("%s/%s/image/upload", c.baseURL, url.PathEscape(c.cloudName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, &body)
	if err != nil {
		return "", fmt.Errorf("create upload request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("perform upload request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read upload response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("cloudinary upload failed (status %d): %s", resp.StatusCode, string(respBytes))
	}

	var parsedResp struct {
		SecureURL string `json:"secure_url"`
		URL       string `json:"url"`
		Error     *struct {
			Message string `json:"message"`
		} `json:"error,omitempty"`
	}

	if err := json.Unmarshal(respBytes, &parsedResp); err != nil {
		return "", fmt.Errorf("parse cloudinary upload response: %w", err)
	}

	if parsedResp.Error != nil && parsedResp.Error.Message != "" {
		return "", fmt.Errorf("cloudinary error: %s", parsedResp.Error.Message)
	}

	if parsedResp.SecureURL != "" {
		return parsedResp.SecureURL, nil
	}
	if parsedResp.URL != "" {
		return parsedResp.URL, nil
	}

	return "", fmt.Errorf("cloudinary upload returned empty url")
}

// DeleteAvatar removes the specified avatar by publicID or URL from Cloudinary.
func (c *CloudinaryService) DeleteAvatar(ctx context.Context, publicIDOrURL string) error {
	if !c.IsConfigured() {
		return nil
	}

	publicID := publicIDOrURL
	if strings.Contains(publicIDOrURL, "://") {
		publicID = c.ExtractPublicID(publicIDOrURL)
		if publicID == "" {
			// External avatar (OAuth image, etc.) not managed on Cloudinary
			return nil
		}
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	paramsToSign := map[string]string{
		"public_id": publicID,
		"timestamp": timestamp,
	}
	signature := generateCloudinarySignature(paramsToSign, c.apiSecret)

	formData := url.Values{}
	formData.Set("api_key", c.apiKey)
	formData.Set("public_id", publicID)
	formData.Set("timestamp", timestamp)
	formData.Set("signature", signature)

	destroyURL := fmt.Sprintf("%s/%s/image/destroy", c.baseURL, url.PathEscape(c.cloudName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, destroyURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return fmt.Errorf("create destroy request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("perform destroy request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read destroy response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return fmt.Errorf("cloudinary delete failed (status %d): %s", resp.StatusCode, string(respBytes))
	}

	var parsedResp struct {
		Result string `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error,omitempty"`
	}

	if err := json.Unmarshal(respBytes, &parsedResp); err != nil {
		return fmt.Errorf("parse cloudinary destroy response: %w", err)
	}

	if parsedResp.Error != nil && parsedResp.Error.Message != "" {
		return fmt.Errorf("cloudinary destroy error: %s", parsedResp.Error.Message)
	}

	return nil
}

// ExtractPublicID derives the Cloudinary public ID (e.g., "traceline/avatar/...") from an image URL.
func (c *CloudinaryService) ExtractPublicID(avatarURL string) string {
	if avatarURL == "" {
		return ""
	}

	// Only process Cloudinary or traceline/avatar URLs
	if !strings.Contains(avatarURL, "cloudinary.com") && !strings.Contains(avatarURL, CloudinaryAvatarFolder) {
		return ""
	}

	// Strip query string
	if idx := strings.Index(avatarURL, "?"); idx != -1 {
		avatarURL = avatarURL[:idx]
	}

	folderPrefix := CloudinaryAvatarFolder + "/"
	idx := strings.Index(avatarURL, folderPrefix)
	if idx == -1 {
		return ""
	}

	relative := avatarURL[idx:]
	ext := filepath.Ext(relative)
	if ext != "" {
		relative = strings.TrimSuffix(relative, ext)
	}

	return relative
}

// generateCloudinarySignature creates a SHA-1 hash of alphabetically sorted key=value pairs followed by apiSecret.
func generateCloudinarySignature(params map[string]string, apiSecret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		if params[k] != "" {
			parts = append(parts, fmt.Sprintf("%s=%s", k, params[k]))
		}
	}

	toSign := strings.Join(parts, "&") + apiSecret
	h := sha1.New()
	h.Write([]byte(toSign))
	return hex.EncodeToString(h.Sum(nil))
}

// NoopAvatarStorage provides a fallback implementation when Cloudinary is disabled or in mock environments.
type NoopAvatarStorage struct{}

func NewNoopAvatarStorage() *NoopAvatarStorage {
	return &NoopAvatarStorage{}
}

func (n *NoopAvatarStorage) IsConfigured() bool {
	return false
}

func (n *NoopAvatarStorage) UploadAvatar(ctx context.Context, file io.Reader, filename string, publicID string) (string, error) {
	return "", domain.ErrAvatarStorageNotConfigured
}

func (n *NoopAvatarStorage) DeleteAvatar(ctx context.Context, publicIDOrURL string) error {
	return nil
}

func (n *NoopAvatarStorage) ExtractPublicID(avatarURL string) string {
	return ""
}
