package config_test

import (
	"reflect"
	"testing"

	"traceline/internal/config"
)

func TestCloudinaryConfig_ParseURL(t *testing.T) {
	t.Setenv("CLOUDINARY_URL", "cloudinary://test_api_key:test_api_secret@test_cloud_name")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	if cfg.CloudinaryCloudName != "test_cloud_name" {
		t.Errorf("expected cloud_name 'test_cloud_name', got '%s'", cfg.CloudinaryCloudName)
	}
	if cfg.CloudinaryAPIKey != "test_api_key" {
		t.Errorf("expected api_key 'test_api_key', got '%s'", cfg.CloudinaryAPIKey)
	}
	if cfg.CloudinaryAPISecret != "test_api_secret" {
		t.Errorf("expected api_secret 'test_api_secret', got '%s'", cfg.CloudinaryAPISecret)
	}
	if !cfg.IsCloudinaryConfigured() {
		t.Errorf("expected IsCloudinaryConfigured to be true")
	}
}

func TestCloudinaryConfig_FallbackEnvVars(t *testing.T) {
	t.Setenv("CLOUDINARY_URL", "")
	t.Setenv("CLOUDINARY_CLOUD_NAME", "my_cloud")
	t.Setenv("CLOUDINARY_API_KEY", "my_key")
	t.Setenv("CLOUDINARY_API_SECRET", "my_secret")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	if cfg.CloudinaryCloudName != "my_cloud" {
		t.Errorf("expected 'my_cloud', got '%s'", cfg.CloudinaryCloudName)
	}
	if cfg.CloudinaryAPIKey != "my_key" {
		t.Errorf("expected 'my_key', got '%s'", cfg.CloudinaryAPIKey)
	}
	if cfg.CloudinaryAPISecret != "my_secret" {
		t.Errorf("expected 'my_secret', got '%s'", cfg.CloudinaryAPISecret)
	}
	if !cfg.IsCloudinaryConfigured() {
		t.Errorf("expected IsCloudinaryConfigured to be true")
	}
}

func TestCloudinaryConfig_Unconfigured(t *testing.T) {
	t.Setenv("CLOUDINARY_URL", "")
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	t.Setenv("CLOUDINARY_API_KEY", "")
	t.Setenv("CLOUDINARY_API_SECRET", "")

	cfg := &config.Config{}
	if cfg.IsCloudinaryConfigured() {
		t.Errorf("expected IsCloudinaryConfigured to be false for empty config")
	}
}

func TestRedisAndAllowedOriginsConfig(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		expectedRedis   string
		expectedOrigins []string
	}{
		{
			name: "defaults include frontend URL and local dev origins",
			env: map[string]string{
				"REDIS_URL":          "",
				"redis_url":          "",
				"FRONTEND_URL":       "http://localhost:3000/",
				"ALLOWED_ORIGINS":    "",
				"WS_ALLOWED_ORIGINS": "",
			},
			expectedRedis: "redis://localhost:6379/0",
			expectedOrigins: []string{
				"http://localhost:3000",
				"http://localhost:5173",
				"http://localhost:8080",
				"http://127.0.0.1:5173",
				"http://127.0.0.1:8080",
			},
		},
		{
			name: "deduplicates default frontend URL when matching localhost 8080",
			env: map[string]string{
				"REDIS_URL":          "",
				"redis_url":          "",
				"FRONTEND_URL":       "http://localhost:8080",
				"ALLOWED_ORIGINS":    "",
				"WS_ALLOWED_ORIGINS": "",
			},
			expectedRedis: "redis://localhost:6379/0",
			expectedOrigins: []string{
				"http://localhost:8080",
				"http://localhost:5173",
				"http://127.0.0.1:5173",
				"http://127.0.0.1:8080",
			},
		},
		{
			name: "parses ALLOWED_ORIGINS and custom REDIS_URL",
			env: map[string]string{
				"REDIS_URL":          "redis://redis:6379/2",
				"FRONTEND_URL":       "http://localhost:8080",
				"ALLOWED_ORIGINS":    " https://app.traceline.io/ , http://localhost:5173 , , https://app.traceline.io ",
				"WS_ALLOWED_ORIGINS": "https://ignored.example.com",
			},
			expectedRedis: "redis://redis:6379/2",
			expectedOrigins: []string{
				"https://app.traceline.io",
				"http://localhost:5173",
			},
		},
		{
			name: "falls back to WS_ALLOWED_ORIGINS when ALLOWED_ORIGINS is empty",
			env: map[string]string{
				"REDIS_URL":          "redis://localhost:6379/0",
				"FRONTEND_URL":       "http://localhost:8080",
				"ALLOWED_ORIGINS":    "",
				"WS_ALLOWED_ORIGINS": "https://ws.traceline.io, http://127.0.0.1:5173",
			},
			expectedRedis: "redis://localhost:6379/0",
			expectedOrigins: []string{
				"https://ws.traceline.io",
				"http://127.0.0.1:5173",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			cfg, err := config.Load()
			if err != nil {
				t.Fatalf("unexpected error loading config: %v", err)
			}

			if cfg.RedisURL != tc.expectedRedis {
				t.Errorf("expected RedisURL %q, got %q", tc.expectedRedis, cfg.RedisURL)
			}
			if !reflect.DeepEqual(cfg.AllowedOrigins, tc.expectedOrigins) {
				t.Errorf("expected AllowedOrigins %v, got %v", tc.expectedOrigins, cfg.AllowedOrigins)
			}
		})
	}
}

func TestContactAdminEmailConfig(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		expected string
	}{
		{
			name: "defaults to admin@mail.maildog.io when empty",
			env: map[string]string{
				"CONTACT_ADMIN_EMAIL": "",
			},
			expected: "admin@mail.maildog.io",
		},
		{
			name: "normalizes bare domain without @",
			env: map[string]string{
				"CONTACT_ADMIN_EMAIL": "mail.maildog.io",
			},
			expected: "admin@mail.maildog.io",
		},
		{
			name: "uses explicit email address",
			env: map[string]string{
				"CONTACT_ADMIN_EMAIL": "support@traceline.app",
			},
			expected: "support@traceline.app",
		},
		{
			name: "falls back to lowercase contact_admin_email",
			env: map[string]string{
				"contact_admin_email": "ops@traceline.app",
			},
			expected: "ops@traceline.app",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := config.Load()
			if err != nil {
				t.Fatalf("unexpected error loading config: %v", err)
			}
			if cfg.ContactAdminEmail != tc.expected {
				t.Errorf("expected ContactAdminEmail %q, got %q", tc.expected, cfg.ContactAdminEmail)
			}
		})
	}
}
