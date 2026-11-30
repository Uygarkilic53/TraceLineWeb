package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
	"traceline/internal/domain"
)

// OAuthProfile contains normalized user profile information from an OAuth provider.
type OAuthProfile struct {
	Provider  string  `json:"provider"`
	OAuthID   string  `json:"oauth_id"`
	Email     string  `json:"email"`
	FullName  string  `json:"full_name"`
	AvatarURL *string `json:"avatar_url"`
}

// OAuthProviderConfig holds client IDs and secrets for OAuth providers.
type OAuthProviderConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	GitHubClientID     string
	GitHubClientSecret string
	RedirectBaseURL    string
}

// OAuthClient defines operations for handling OAuth handshakes.
type OAuthClient interface {
	IsProviderConfigured(provider string) bool
	GetAuthURL(provider, state string) (string, error)
	ExchangeCode(ctx context.Context, provider, code string) (*OAuthProfile, error)
}

// DefaultOAuthClient implements OAuthClient using golang.org/x/oauth2.
type DefaultOAuthClient struct {
	cfg          OAuthProviderConfig
	googleConfig *oauth2.Config
	githubConfig *oauth2.Config
	httpClient   *http.Client
}

// NewDefaultOAuthClient initializes OAuth configs for Google and GitHub.
func NewDefaultOAuthClient(cfg OAuthProviderConfig, httpClient *http.Client) *DefaultOAuthClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	redirectBase := strings.TrimRight(cfg.RedirectBaseURL, "/")
	if redirectBase == "" {
		redirectBase = "http://localhost:8080"
	}

	var googleConf *oauth2.Config
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		googleConf = &oauth2.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			RedirectURL:  fmt.Sprintf("%s/api/v1/auth/oauth/google/callback", redirectBase),
			Scopes: []string{
				"openid",
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/userinfo.profile",
			},
			Endpoint: google.Endpoint,
		}
	}

	var githubConf *oauth2.Config
	if cfg.GitHubClientID != "" && cfg.GitHubClientSecret != "" {
		githubConf = &oauth2.Config{
			ClientID:     cfg.GitHubClientID,
			ClientSecret: cfg.GitHubClientSecret,
			RedirectURL:  fmt.Sprintf("%s/api/v1/auth/oauth/github/callback", redirectBase),
			Scopes: []string{
				"read:user",
				"user:email",
			},
			Endpoint: github.Endpoint,
		}
	}

	return &DefaultOAuthClient{
		cfg:          cfg,
		googleConfig: googleConf,
		githubConfig: githubConf,
		httpClient:   httpClient,
	}
}

// IsProviderConfigured returns true if the specified provider credentials are present.
func (c *DefaultOAuthClient) IsProviderConfigured(provider string) bool {
	switch strings.ToLower(provider) {
	case "google":
		return c.googleConfig != nil
	case "github":
		return c.githubConfig != nil
	default:
		return false
	}
}

// GetAuthURL generates the provider's authorization consent URL.
func (c *DefaultOAuthClient) GetAuthURL(provider, state string) (string, error) {
	switch strings.ToLower(provider) {
	case "google":
		if c.googleConfig == nil {
			return "", fmt.Errorf("google OAuth is not configured: define GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET in backend/.env")
		}
		return c.googleConfig.AuthCodeURL(state, oauth2.AccessTypeOffline), nil
	case "github":
		if c.githubConfig == nil {
			return "", fmt.Errorf("GitHub OAuth is not configured. Please define GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET in backend/.env")
		}
		return c.githubConfig.AuthCodeURL(state), nil
	default:
		return "", fmt.Errorf("%w: unsupported provider '%s'", domain.ErrInvalidInput, provider)
	}
}

// ExchangeCode exchanges an authorization code for user profile info.
func (c *DefaultOAuthClient) ExchangeCode(ctx context.Context, provider, code string) (*OAuthProfile, error) {
	switch strings.ToLower(provider) {
	case "google":
		return c.exchangeGoogle(ctx, code)
	case "github":
		return c.exchangeGitHub(ctx, code)
	default:
		return nil, fmt.Errorf("%w: unsupported provider '%s'", domain.ErrInvalidInput, provider)
	}
}

func (c *DefaultOAuthClient) exchangeGoogle(ctx context.Context, code string) (*OAuthProfile, error) {
	if c.googleConfig == nil {
		return nil, domain.ErrOAuthNotConfigured
	}

	token, err := c.googleConfig.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("exchange google code: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.googleapis.com/oauth2/v3/userinfo", nil)
	if err != nil {
		return nil, fmt.Errorf("create google userinfo request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch google userinfo: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("google userinfo returned %d: %s", resp.StatusCode, string(body))
	}

	var gInfo struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gInfo); err != nil {
		return nil, fmt.Errorf("decode google userinfo: %w", err)
	}

	if !gInfo.EmailVerified || gInfo.Email == "" {
		return nil, domain.ErrOAuthNoVerifiedEmail
	}

	fullName := strings.TrimSpace(gInfo.Name)
	if fullName == "" {
		fullName = strings.Split(gInfo.Email, "@")[0]
	}

	var avatar *string
	if gInfo.Picture != "" {
		av := gInfo.Picture
		avatar = &av
	}

	return &OAuthProfile{
		Provider:  "google",
		OAuthID:   gInfo.Sub,
		Email:     strings.ToLower(gInfo.Email),
		FullName:  fullName,
		AvatarURL: avatar,
	}, nil
}

func (c *DefaultOAuthClient) exchangeGitHub(ctx context.Context, code string) (*OAuthProfile, error) {
	if c.githubConfig == nil {
		return nil, domain.ErrOAuthNotConfigured
	}

	token, err := c.githubConfig.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("exchange github code: %w", err)
	}

	// 1. Fetch user profile
	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return nil, fmt.Errorf("create github user request: %w", err)
	}
	userReq.Header.Set("Authorization", "Bearer "+token.AccessToken)
	userReq.Header.Set("Accept", "application/vnd.github.v3+json")

	userResp, err := c.httpClient.Do(userReq)
	if err != nil {
		return nil, fmt.Errorf("fetch github user: %w", err)
	}
	defer func() { _ = userResp.Body.Close() }()

	if userResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(userResp.Body)
		return nil, fmt.Errorf("github user returned %d: %s", userResp.StatusCode, string(body))
	}

	var ghUser struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
		Email     string `json:"email"`
	}
	if err := json.NewDecoder(userResp.Body).Decode(&ghUser); err != nil {
		return nil, fmt.Errorf("decode github user: %w", err)
	}

	// 2. Fetch user emails to get verified primary email
	emailReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
	if err != nil {
		return nil, fmt.Errorf("create github emails request: %w", err)
	}
	emailReq.Header.Set("Authorization", "Bearer "+token.AccessToken)
	emailReq.Header.Set("Accept", "application/vnd.github.v3+json")

	emailResp, err := c.httpClient.Do(emailReq)
	if err != nil {
		return nil, fmt.Errorf("fetch github emails: %w", err)
	}
	defer func() { _ = emailResp.Body.Close() }()

	var targetEmail string
	if emailResp.StatusCode == http.StatusOK {
		var emails []struct {
			Email    string `json:"email"`
			Primary  bool   `json:"primary"`
			Verified bool   `json:"verified"`
		}
		if err := json.NewDecoder(emailResp.Body).Decode(&emails); err == nil {
			// Find primary & verified email
			for _, e := range emails {
				if e.Primary && e.Verified && e.Email != "" {
					targetEmail = e.Email
					break
				}
			}
			// If no primary verified, search for any verified email
			if targetEmail == "" {
				for _, e := range emails {
					if e.Verified && e.Email != "" {
						targetEmail = e.Email
						break
					}
				}
			}
		}
	}

	// If emails endpoint didn't provide a verified email, fallback to user profile email if non-empty
	if targetEmail == "" && ghUser.Email != "" {
		targetEmail = ghUser.Email
	}

	if targetEmail == "" {
		return nil, domain.ErrOAuthNoVerifiedEmail
	}

	fullName := strings.TrimSpace(ghUser.Name)
	if fullName == "" {
		fullName = ghUser.Login
	}
	if fullName == "" {
		fullName = strings.Split(targetEmail, "@")[0]
	}

	var avatar *string
	if ghUser.AvatarURL != "" {
		av := ghUser.AvatarURL
		avatar = &av
	}

	return &OAuthProfile{
		Provider:  "github",
		OAuthID:   strconv.FormatInt(ghUser.ID, 10),
		Email:     strings.ToLower(targetEmail),
		FullName:  fullName,
		AvatarURL: avatar,
	}, nil
}
