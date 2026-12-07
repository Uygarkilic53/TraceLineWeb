package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds all application configuration settings.
type Config struct {
	Port                string
	DatabaseURL         string
	JWTSecret           string
	JWTAccessExpires    time.Duration
	RefreshTokenExpires time.Duration
	FrontendURL         string
	RedisURL            string
	AllowedOrigins      []string

	// Maildog Sandbox SMTP Settings
	MaildogHost       string
	MaildogPort       int
	MaildogUsername   string
	MaildogPassword   string
	MaildogFrom       string
	ContactAdminEmail string

	// OAuth SSO Settings (Google & GitHub)
	GoogleClientID       string
	GoogleClientSecret   string
	GitHubClientID       string
	GitHubClientSecret   string
	OAuthRedirectBaseURL string

	// Cloudinary Settings
	CloudinaryURL       string
	CloudinaryCloudName string
	CloudinaryAPIKey    string
	CloudinaryAPISecret string
}

// Load loads the configuration from environment variables, falling back to .env files.
func Load() (*Config, error) {
	// Attempt to load .env from current dir and common parent dirs
	candidatePaths := []string{
		".env",
		"../.env",
		"../../.env",
		"backend/.env",
		"../backend/.env",
		"../../backend/.env",
	}

	for _, p := range candidatePaths {
		if abs, err := filepath.Abs(p); err == nil {
			if _, statErr := os.Stat(abs); statErr == nil {
				_ = loadDotEnvFile(abs)
				break
			}
		}
	}

	port := getEnv("PORT", "8080")

	// Database Configuration:
	// Priority 1: Direct DATABASE_URL or database_url connection string
	// Priority 2: Assembled from individual DB_* variables (DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, DB_NAME, DB_SSLMODE)
	// Priority 3: Empty string (no hardcoded credentials; caller falls back gracefully)
	dbURL := getEnv("DATABASE_URL", getEnv("database_url", ""))
	if dbURL == "" {
		dbHost := getEnv("DB_HOST", getEnv("dbhost", ""))
		if dbHost != "" {
			dbPort := getEnv("DB_PORT", getEnv("dbport", "5432"))
			dbUser := getEnv("DB_USER", getEnv("dbuser", "postgres"))
			dbPassword := getEnv("DB_PASSWORD", getEnv("dbpassword", ""))
			dbName := getEnv("DB_NAME", getEnv("dbname", "traceline"))
			dbSSLMode := getEnv("DB_SSLMODE", getEnv("dbsslmode", "disable"))

			if dbPassword != "" {
				dbURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
					url.QueryEscape(dbUser), url.QueryEscape(dbPassword), dbHost, dbPort, dbName, dbSSLMode)
			} else {
				dbURL = fmt.Sprintf("postgres://%s@%s:%s/%s?sslmode=%s",
					url.QueryEscape(dbUser), dbHost, dbPort, dbName, dbSSLMode)
			}
		}
	}

	jwtSecret := getEnv("JWT_SECRET", getEnv("jwt_secret", "traceline-dev-secret-key-32-bytes-long!"))
	frontendURL := getEnv("FRONTEND_URL", getEnv("frontend_url", "http://localhost:8080"))
	redisURL := getEnv("REDIS_URL", getEnv("redis_url", "redis://localhost:6379/0"))
	rawAllowedOrigins := getEnv("ALLOWED_ORIGINS", getEnv("WS_ALLOWED_ORIGINS", ""))
	allowedOrigins := parseAllowedOrigins(rawAllowedOrigins, frontendURL)

	// Maildog variables can be lowercase or uppercase
	maildogHost := getEnv("MAILDOG_HOST", getEnv("maildoghost", "mail.maildog.io"))
	maildogPortStr := getEnv("MAILDOG_PORT", getEnv("maildogport", "2525"))
	maildogPort, err := strconv.Atoi(maildogPortStr)
	if err != nil {
		maildogPort = 2525
	}

	maildogUsername := getEnv("MAILDOG_USERNAME", getEnv("maildogusername", ""))
	maildogPassword := getEnv("MAILDOG_PASSWORD", getEnv("maildogpassword", ""))
	maildogFrom := getEnv("MAILDOG_FROM", "no-reply@traceline.app")
	contactAdminEmail := normalizeContactAdminEmail(getEnv("CONTACT_ADMIN_EMAIL", getEnv("contact_admin_email", "")))

	googleClientID := getEnv("GOOGLE_CLIENT_ID", getEnv("google_client_id", ""))
	googleClientSecret := getEnv("GOOGLE_CLIENT_SECRET", getEnv("google_client_secret", ""))
	githubClientID := getEnv("GITHUB_CLIENT_ID", getEnv("github_client_id", ""))
	githubClientSecret := getEnv("GITHUB_CLIENT_SECRET", getEnv("github_client_secret", ""))
	oauthRedirectBaseURL := getEnv("OAUTH_REDIRECT_BASE_URL", getEnv("oauth_redirect_base_url", fmt.Sprintf("http://localhost:%s", port)))

	cloudinaryURL := getEnv("CLOUDINARY_URL", getEnv("cloudinary_url", ""))
	var cloudinaryCloudName, cloudinaryAPIKey, cloudinaryAPISecret string

	if cloudinaryURL != "" {
		if u, err := url.Parse(cloudinaryURL); err == nil {
			cloudinaryCloudName = u.Hostname()
			if cloudinaryCloudName == "" {
				cloudinaryCloudName = u.Host
			}
			if u.User != nil {
				cloudinaryAPIKey = u.User.Username()
				cloudinaryAPISecret, _ = u.User.Password()
			}
		}
	}

	if cloudinaryCloudName == "" {
		cloudinaryCloudName = getEnv("CLOUDINARY_CLOUD_NAME", getEnv("cloudinary_cloud_name", ""))
	}
	if cloudinaryAPIKey == "" {
		cloudinaryAPIKey = getEnv("CLOUDINARY_API_KEY", getEnv("cloudinary_api_key", ""))
	}
	if cloudinaryAPISecret == "" {
		cloudinaryAPISecret = getEnv("CLOUDINARY_API_SECRET", getEnv("cloudinary_api_secret", ""))
	}

	return &Config{
		Port:                 port,
		DatabaseURL:          dbURL,
		JWTSecret:            jwtSecret,
		JWTAccessExpires:     15 * time.Minute,
		RefreshTokenExpires:  14 * 24 * time.Hour,
		FrontendURL:          frontendURL,
		RedisURL:             redisURL,
		AllowedOrigins:       allowedOrigins,
		MaildogHost:          maildogHost,
		MaildogPort:          maildogPort,
		MaildogUsername:      maildogUsername,
		MaildogPassword:      maildogPassword,
		MaildogFrom:          maildogFrom,
		ContactAdminEmail:    contactAdminEmail,
		GoogleClientID:       googleClientID,
		GoogleClientSecret:   googleClientSecret,
		GitHubClientID:       githubClientID,
		GitHubClientSecret:   githubClientSecret,
		OAuthRedirectBaseURL: oauthRedirectBaseURL,
		CloudinaryURL:        cloudinaryURL,
		CloudinaryCloudName:  cloudinaryCloudName,
		CloudinaryAPIKey:     cloudinaryAPIKey,
		CloudinaryAPISecret:  cloudinaryAPISecret,
	}, nil
}

// IsCloudinaryConfigured returns true if Cloudinary credentials are set.
func (c *Config) IsCloudinaryConfigured() bool {
	return strings.TrimSpace(c.CloudinaryCloudName) != "" &&
		strings.TrimSpace(c.CloudinaryAPIKey) != "" &&
		strings.TrimSpace(c.CloudinaryAPISecret) != ""
}

// IsGoogleConfigured returns true if Google OAuth credentials are set.
func (c *Config) IsGoogleConfigured() bool {
	return strings.TrimSpace(c.GoogleClientID) != "" && strings.TrimSpace(c.GoogleClientSecret) != ""
}

// IsGitHubConfigured returns true if GitHub OAuth credentials are set.
func (c *Config) IsGitHubConfigured() bool {
	return strings.TrimSpace(c.GitHubClientID) != "" && strings.TrimSpace(c.GitHubClientSecret) != ""
}

func parseAllowedOrigins(raw, frontendURL string) []string {
	var candidates []string
	if strings.TrimSpace(raw) != "" {
		candidates = strings.Split(raw, ",")
	} else {
		candidates = []string{
			frontendURL,
			"http://localhost:5173",
			"http://localhost:8080",
			"http://127.0.0.1:5173",
			"http://127.0.0.1:8080",
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	origins := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		origin := strings.TrimRight(strings.TrimSpace(candidate), "/")
		if origin == "" {
			continue
		}
		if _, exists := seen[origin]; exists {
			continue
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	return origins
}

func normalizeContactAdminEmail(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return "admin@mail.maildog.io"
	}
	if !strings.Contains(val, "@") {
		return "admin@" + strings.TrimLeft(val, "@")
	}
	return val
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return fallback
}

func loadDotEnvFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			if _, exists := os.LookupEnv(k); !exists {
				_ = os.Setenv(k, v)
			}
		}
	}
	return scanner.Err()
}
