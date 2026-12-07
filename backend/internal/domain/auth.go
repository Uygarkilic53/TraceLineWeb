package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// User represents a registered system user.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	FullName     string    `json:"full_name"`
	RoleTitle    string    `json:"role_title"`
	Timezone     string    `json:"timezone"`
	AvatarURL    *string   `json:"avatar_url"`
	AuthProvider string    `json:"auth_provider"`
	OAuthID      *string   `json:"oauth_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// MarshalJSON provides dual snake_case and camelCase serialization for seamless frontend integration.
func (u User) MarshalJSON() ([]byte, error) {
	type Alias User
	provider := u.AuthProvider
	if provider == "" {
		provider = "local"
	}
	tz := u.Timezone
	if tz == "" {
		tz = "UTC"
	}
	alias := (Alias)(u)
	alias.Timezone = tz
	hasPassword := u.PasswordHash != ""
	return json.Marshal(&struct {
		FullNameCamel     string  `json:"fullName,omitempty"`
		RoleTitleCamel    string  `json:"roleTitle"`
		HasPassword       bool    `json:"has_password"`
		HasPasswordCamel  bool    `json:"hasPassword"`
		AvatarURLCamel    *string `json:"avatarUrl,omitempty"`
		AuthProviderCamel string  `json:"authProvider,omitempty"`
		OAuthIDCamel      *string `json:"oauthId,omitempty"`
		CreatedAtCamel    string  `json:"createdAt,omitempty"`
		UpdatedAtCamel    string  `json:"updatedAt,omitempty"`
		Alias
	}{
		FullNameCamel:     u.FullName,
		RoleTitleCamel:    u.RoleTitle,
		HasPassword:       hasPassword,
		HasPasswordCamel:  hasPassword,
		AvatarURLCamel:    u.AvatarURL,
		AuthProviderCamel: provider,
		OAuthIDCamel:      u.OAuthID,
		CreatedAtCamel:    u.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:    u.UpdatedAt.Format(time.RFC3339),
		Alias:             alias,
	})
}

// UnmarshalJSON supports unmarshaling from both snake_case and camelCase payloads.
func (u *User) UnmarshalJSON(data []byte) error {
	type Alias User
	aux := &struct {
		FullNameCamel     string  `json:"fullName"`
		RoleTitleCamel    string  `json:"roleTitle"`
		TimezoneCamel     string  `json:"timezoneCamel"`
		AvatarURLCamel    *string `json:"avatarUrl"`
		AuthProviderCamel string  `json:"authProvider"`
		OAuthIDCamel      *string `json:"oauthId"`
		*Alias
	}{
		Alias: (*Alias)(u),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if u.FullName == "" && aux.FullNameCamel != "" {
		u.FullName = aux.FullNameCamel
	}
	if u.RoleTitle == "" && aux.RoleTitleCamel != "" {
		u.RoleTitle = aux.RoleTitleCamel
	}
	if u.Timezone == "" {
		if aux.TimezoneCamel != "" {
			u.Timezone = aux.TimezoneCamel
		} else {
			u.Timezone = "UTC"
		}
	}
	if u.AvatarURL == nil && aux.AvatarURLCamel != nil {
		u.AvatarURL = aux.AvatarURLCamel
	}
	if u.AuthProvider == "" {
		if aux.AuthProviderCamel != "" {
			u.AuthProvider = aux.AuthProviderCamel
		} else {
			u.AuthProvider = "local"
		}
	}
	if u.OAuthID == nil && aux.OAuthIDCamel != nil {
		u.OAuthID = aux.OAuthIDCamel
	}
	return nil
}

// PasswordResetTokenRecord represents a single-use password reset token entity.
type PasswordResetTokenRecord struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// IsUsed checks whether the reset token has already been consumed.
func (p *PasswordResetTokenRecord) IsUsed() bool {
	return p.UsedAt != nil
}

// IsExpired checks whether the reset token lifetime has passed.
func (p *PasswordResetTokenRecord) IsExpired(now time.Time) bool {
	return now.After(p.ExpiresAt)
}

// HashToken computes the SHA-256 hex digest of a raw opaque refresh token or reset token.
func HashToken(rawToken string) string {
	hash := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(hash[:])
}

// RefreshTokenRecord represents an active or revoked refresh token entity.
type RefreshTokenRecord struct {
	ID        string
	UserID    string
	FamilyID  string
	TokenHash string
	UserAgent string
	IPAddress string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// SessionSummary represents an active refresh-token-backed user session for display/revocation.
type SessionSummary struct {
	ID        string    `json:"id"`
	FamilyID  string    `json:"family_id"`
	UserAgent string    `json:"user_agent"`
	IPAddress string    `json:"ip_address"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	IsCurrent bool      `json:"is_current"`
}

func (s SessionSummary) MarshalJSON() ([]byte, error) {
	type Alias SessionSummary
	return json.Marshal(&struct {
		FamilyIDCamel  string `json:"familyId"`
		UserAgentCamel string `json:"userAgent"`
		IPAddressCamel string `json:"ipAddress"`
		CreatedAtCamel string `json:"createdAt"`
		ExpiresAtCamel string `json:"expiresAt"`
		IsCurrentCamel bool   `json:"isCurrent"`
		Alias
	}{
		FamilyIDCamel:  s.FamilyID,
		UserAgentCamel: s.UserAgent,
		IPAddressCamel: s.IPAddress,
		CreatedAtCamel: s.CreatedAt.Format(time.RFC3339),
		ExpiresAtCamel: s.ExpiresAt.Format(time.RFC3339),
		IsCurrentCamel: s.IsCurrent,
		Alias:          (Alias)(s),
	})
}

// IsRevoked checks whether the token has already been invalidated.
func (r *RefreshTokenRecord) IsRevoked() bool {
	return r.RevokedAt != nil
}

// IsExpired checks whether the token's lifetime has passed.
func (r *RefreshTokenRecord) IsExpired(now time.Time) bool {
	return now.After(r.ExpiresAt)
}

// EvaluateTokenRefresh determines whether a token can be rotated safely.
// If the token is already revoked, it signals reuse detection (indicating potential theft).
func EvaluateTokenRefresh(token *RefreshTokenRecord, now time.Time) error {
	if token == nil {
		return ErrNotFound
	}
	if token.IsRevoked() {
		return ErrTokenReuse
	}
	if token.IsExpired(now) {
		return ErrTokenExpired
	}
	return nil
}
