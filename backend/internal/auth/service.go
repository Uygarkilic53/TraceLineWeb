package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/mail"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"traceline/internal/domain"
)

type sessionMetaContextKey struct{}

// SessionMeta captures client metadata attached to newly issued or rotated refresh tokens.
type SessionMeta struct {
	UserAgent string
	IPAddress string
}

// WithSessionMeta attaches SessionMeta to a context for auth service calls.
func WithSessionMeta(ctx context.Context, meta SessionMeta) context.Context {
	return context.WithValue(ctx, sessionMetaContextKey{}, meta)
}

// SessionMetaFromContext extracts SessionMeta from a context if present.
func SessionMetaFromContext(ctx context.Context) SessionMeta {
	if ctx == nil {
		return SessionMeta{}
	}
	if meta, ok := ctx.Value(sessionMetaContextKey{}).(SessionMeta); ok {
		return meta
	}
	return SessionMeta{}
}

var timezonePattern = regexp.MustCompile(`^[A-Za-z0-9_/+:-]{1,64}$`)

const (
	sessionRefreshExpires = 24 * time.Hour
	refreshGracePeriod    = 15 * time.Second
)

// DTOs for Service layer
type RegisterDTO struct {
	Email      string
	Password   string
	FullName   string
	RememberMe *bool
	UserAgent  string
	IPAddress  string
}

type LoginDTO struct {
	Email      string
	Password   string
	RememberMe *bool
	UserAgent  string
	IPAddress  string
}

type AuthResult struct {
	User                  *domain.User
	AccessToken           string
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
	RememberMe            bool
}

type recentRefreshEntry struct {
	result       *AuthResult
	familyID     string
	userID       string
	newTokenHash string
	expiresAt    time.Time
}

type refreshFlight struct {
	done   chan struct{}
	result *AuthResult
	err    error
}

type Service struct {
	repo                  Repository
	hasher                *PasswordHasher
	tokenManager          *TokenManager
	mailer                Mailer
	oauthClient           OAuthClient
	avatarStorage         AvatarStorage
	accountWorkspaceGuard func(ctx context.Context, userID string) error
	frontendURL           string
	refreshTokenExpires   time.Duration

	refreshMu       sync.Mutex
	recentRefreshes map[string]*recentRefreshEntry
	refreshFlights  map[string]*refreshFlight
}

func NewService(
	repo Repository,
	hasher *PasswordHasher,
	tokenManager *TokenManager,
	mailer Mailer,
	oauthClient OAuthClient,
	frontendURL string,
	refreshTokenExpires time.Duration,
) *Service {
	if refreshTokenExpires <= 0 {
		refreshTokenExpires = 14 * 24 * time.Hour
	}
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}
	return &Service{
		repo:                repo,
		hasher:              hasher,
		tokenManager:        tokenManager,
		mailer:              mailer,
		oauthClient:         oauthClient,
		avatarStorage:       NewNoopAvatarStorage(),
		frontendURL:         frontendURL,
		refreshTokenExpires: refreshTokenExpires,
		recentRefreshes:     make(map[string]*recentRefreshEntry),
		refreshFlights:      make(map[string]*refreshFlight),
	}
}

// AccessTokenExpires returns the configured access token lifetime.
func (s *Service) AccessTokenExpires() time.Duration {
	if s.tokenManager == nil {
		return 15 * time.Minute
	}
	return s.tokenManager.AccessExpires()
}

// SetAvatarStorage configures the avatar storage backend (e.g. Cloudinary).
func (s *Service) SetAvatarStorage(storage AvatarStorage) {
	if storage != nil {
		s.avatarStorage = storage
	}
}

// SetAccountWorkspaceGuard registers a cross-domain guard that blocks deleting a user
// who is sole owner of a workspace and transfers workspace.owner_id to a co-owner.
func (s *Service) SetAccountWorkspaceGuard(guard func(ctx context.Context, userID string) error) {
	s.accountWorkspaceGuard = guard
}

// Register creates a new user, hashes password with Argon2id, and generates initial tokens.
func (s *Service) Register(ctx context.Context, dto RegisterDTO) (*AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(dto.Email))
	if err := validateEmail(email); err != nil {
		return nil, err
	}

	fullName := strings.TrimSpace(dto.FullName)
	if fullName == "" {
		return nil, fmt.Errorf("%w: full name is required", domain.ErrInvalidInput)
	}

	if err := ValidatePasswordStrength(dto.Password); err != nil {
		return nil, err
	}

	// Check if email already registered
	existing, err := s.repo.GetUserByEmail(ctx, email)
	if err == nil && existing != nil {
		return nil, domain.ErrEmailAlreadyInUse
	}

	hash, err := s.hasher.HashPassword(dto.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	now := time.Now()
	user := &domain.User{
		ID:           uuid.New().String(),
		Email:        email,
		PasswordHash: hash,
		FullName:     fullName,
		Timezone:     "UTC",
		AvatarURL:    nil,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, err
	}

	if dto.UserAgent != "" || dto.IPAddress != "" {
		ctx = WithSessionMeta(ctx, SessionMeta{UserAgent: dto.UserAgent, IPAddress: dto.IPAddress})
	}
	return s.issueAuthSession(ctx, user, resolveRememberMe(dto.RememberMe))
}

// Login verifies user credentials and issues tokens.
func (s *Service) Login(ctx context.Context, dto LoginDTO) (*AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(dto.Email))
	if email == "" || dto.Password == "" {
		return nil, domain.ErrInvalidCredentials
	}

	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}

	valid, err := s.hasher.VerifyPassword(dto.Password, user.PasswordHash)
	if err != nil || !valid {
		return nil, domain.ErrInvalidCredentials
	}

	if dto.UserAgent != "" || dto.IPAddress != "" {
		ctx = WithSessionMeta(ctx, SessionMeta{UserAgent: dto.UserAgent, IPAddress: dto.IPAddress})
	}
	return s.issueAuthSession(ctx, user, resolveRememberMe(dto.RememberMe))
}

// ForgotPassword generates a secure single-use token and dispatches an email via Maildog.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" {
		return nil
	}

	user, err := s.repo.GetUserByEmail(ctx, normEmail)
	if err != nil {
		// Silent return to prevent user enumeration
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}

	rawToken, err := generateRandomHex(32)
	if err != nil {
		return fmt.Errorf("generate reset token: %w", err)
	}

	tokenRecord := &domain.PasswordResetTokenRecord{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		TokenHash: domain.HashToken(rawToken),
		ExpiresAt: time.Now().Add(1 * time.Hour),
		UsedAt:    nil,
		CreatedAt: time.Now(),
	}

	if err := s.repo.CreatePasswordResetToken(ctx, tokenRecord); err != nil {
		return fmt.Errorf("save reset token: %w", err)
	}

	resetLink := fmt.Sprintf("%s?resetToken=%s", s.frontendURL, rawToken)
	if s.mailer != nil {
		if err := s.mailer.SendPasswordResetEmail(ctx, user.Email, resetLink); err != nil {
			return fmt.Errorf("dispatch reset email: %w", err)
		}
	}

	return nil
}

// ResetPassword validates token, updates password, and consumes token.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return domain.ErrInvalidToken
	}

	if err := ValidatePasswordStrength(newPassword); err != nil {
		return err
	}

	tokenHash := domain.HashToken(rawToken)
	record, err := s.repo.GetPasswordResetTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrInvalidToken
		}
		return err
	}

	if record.IsUsed() || record.IsExpired(time.Now()) {
		return domain.ErrInvalidToken
	}

	newHash, err := s.hasher.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	if err := s.repo.UpdatePassword(ctx, record.UserID, newHash); err != nil {
		return fmt.Errorf("update user password: %w", err)
	}

	if err := s.repo.MarkPasswordResetTokenUsed(ctx, record.ID); err != nil {
		return fmt.Errorf("mark token used: %w", err)
	}

	s.invalidateRecentRefreshUser(record.UserID)

	return nil
}

// RefreshToken implements Refresh Token Rotation with reuse detection and
// a short concurrent-refresh grace window so multi-tab or parallel 401 retries
// do not falsely invalidate an active user session.
func (s *Service) RefreshToken(ctx context.Context, rawRefreshToken string) (*AuthResult, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil, domain.ErrInvalidToken
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tokenHash := domain.HashToken(rawRefreshToken)

	meta := SessionMetaFromContext(ctx)
	s.refreshMu.Lock()
	flight, exists := s.refreshFlights[tokenHash]
	if !exists {
		flight = &refreshFlight{done: make(chan struct{})}
		s.refreshFlights[tokenHash] = flight
		go func() {
			opCtx, cancel := context.WithTimeout(WithSessionMeta(context.WithoutCancel(ctx), meta), 10*time.Second)
			defer cancel()

			res, err := s.executeRefreshToken(opCtx, tokenHash)

			s.refreshMu.Lock()
			flight.result = cloneAuthResult(res)
			flight.err = err
			delete(s.refreshFlights, tokenHash)
			close(flight.done)
			s.refreshMu.Unlock()
		}()
	}
	s.refreshMu.Unlock()

	select {
	case <-flight.done:
		return cloneAuthResult(flight.result), flight.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) executeRefreshToken(ctx context.Context, tokenHash string) (*AuthResult, error) {
	record, err := s.repo.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrInvalidToken
		}
		return nil, err
	}

	now := time.Now()
	evalErr := domain.EvaluateTokenRefresh(record, now)
	if evalErr != nil {
		if errors.Is(evalErr, domain.ErrTokenReuse) {
			if graceRes := s.tryResolveRecentRefresh(ctx, tokenHash, now); graceRes != nil {
				return graceRes, nil
			}
			// Invalidate all tokens belonging to this family (potential theft)
			_ = s.repo.RevokeRefreshTokenFamily(ctx, record.FamilyID)
			s.invalidateRecentRefreshFamily(record.FamilyID)
		}
		return nil, evalErr
	}

	// Revoke current refresh token
	if err := s.repo.RevokeRefreshToken(ctx, record.ID); err != nil {
		if errors.Is(err, domain.ErrTokenReuse) {
			if graceRes := s.tryResolveRecentRefresh(ctx, tokenHash, now); graceRes != nil {
				return graceRes, nil
			}
			_ = s.repo.RevokeRefreshTokenFamily(ctx, record.FamilyID)
			s.invalidateRecentRefreshFamily(record.FamilyID)
			return nil, domain.ErrTokenReuse
		}
		return nil, fmt.Errorf("revoke old refresh token: %w", err)
	}

	user, err := s.repo.GetUserByID(ctx, record.UserID)
	if err != nil {
		return nil, fmt.Errorf("get user for refresh: %w", err)
	}

	// Issue new token under same family_id, preserving remember-me persistence
	newRawToken, err := generateRandomHex(32)
	if err != nil {
		return nil, fmt.Errorf("generate rotated token: %w", err)
	}

	rememberMe := s.isRememberMeRecord(record)
	newExpiresAt := now.Add(s.refreshDurationForRememberMe(rememberMe))
	newTokenHash := domain.HashToken(newRawToken)
	meta := SessionMetaFromContext(ctx)
	ua := strings.TrimSpace(meta.UserAgent)
	if ua == "" {
		ua = record.UserAgent
	}
	ip := strings.TrimSpace(meta.IPAddress)
	if ip == "" {
		ip = record.IPAddress
	}
	newRecord := &domain.RefreshTokenRecord{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		FamilyID:  record.FamilyID,
		TokenHash: newTokenHash,
		UserAgent: ua,
		IPAddress: ip,
		ExpiresAt: newExpiresAt,
		RevokedAt: nil,
		CreatedAt: now,
	}

	if err := s.repo.CreateRefreshToken(ctx, newRecord); err != nil {
		return nil, fmt.Errorf("store rotated refresh token: %w", err)
	}

	accessToken, err := s.tokenManager.GenerateAccessToken(user)
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}

	res := &AuthResult{
		User:                  user,
		AccessToken:           accessToken,
		RefreshToken:          newRawToken,
		RefreshTokenExpiresAt: newExpiresAt,
		RememberMe:            rememberMe,
	}
	s.storeRecentRefresh(tokenHash, record.FamilyID, user.ID, newTokenHash, res, now)
	return res, nil
}

// Logout revokes the refresh token family for the given refresh token.
func (s *Service) Logout(ctx context.Context, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil
	}
	tokenHash := domain.HashToken(rawRefreshToken)
	record, err := s.repo.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		return nil
	}
	s.invalidateRecentRefreshFamily(record.FamilyID)
	return s.repo.RevokeRefreshTokenFamily(ctx, record.FamilyID)
}

// GetUserByID returns user profile by ID.
func (s *Service) GetUserByID(ctx context.Context, userID string) (*domain.User, error) {
	return s.repo.GetUserByID(ctx, userID)
}

// GetOAuthAuthURL generates the redirect URL for Google or GitHub consent.
func (s *Service) GetOAuthAuthURL(provider, state string) (string, error) {
	if s.oauthClient == nil {
		return "", domain.ErrOAuthNotConfigured
	}
	return s.oauthClient.GetAuthURL(provider, state)
}

// GetConfiguredOAuthProviders returns a map of supported providers and their configuration status.
func (s *Service) GetConfiguredOAuthProviders() map[string]bool {
	providers := map[string]bool{
		"google": false,
		"github": false,
	}
	if s.oauthClient != nil {
		providers["google"] = s.oauthClient.IsProviderConfigured("google")
		providers["github"] = s.oauthClient.IsProviderConfigured("github")
	}
	return providers
}

// HandleOAuthCallback handles the authorization code exchange and user authentication/registration.
func (s *Service) HandleOAuthCallback(ctx context.Context, provider, code string) (*AuthResult, error) {
	if s.oauthClient == nil {
		return nil, domain.ErrOAuthNotConfigured
	}

	profile, err := s.oauthClient.ExchangeCode(ctx, provider, code)
	if err != nil {
		return nil, err
	}

	normEmail := strings.ToLower(strings.TrimSpace(profile.Email))
	if normEmail == "" {
		return nil, domain.ErrOAuthNoVerifiedEmail
	}

	user, err := s.repo.GetUserByEmail(ctx, normEmail)
	if err == nil && user != nil {
		// Existing account found with this email
		if user.AuthProvider == "local" || user.AuthProvider == "" {
			return nil, domain.ErrEmailExistsWithPassword
		}
		if user.AuthProvider != provider {
			return nil, domain.ErrEmailExistsWithOtherProvider
		}

		// Same OAuth provider: sync avatar or full name if changed
		updated := false
		if profile.FullName != "" && profile.FullName != user.FullName {
			user.FullName = profile.FullName
			updated = true
		}
		if profile.AvatarURL != nil && *profile.AvatarURL != "" {
			if user.AvatarURL == nil || *user.AvatarURL != *profile.AvatarURL {
				user.AvatarURL = profile.AvatarURL
				updated = true
			}
		}
		if updated {
			_ = s.repo.UpdateUser(ctx, user)
		}

		return s.issueAuthSession(ctx, user, true)
	}

	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	// New user: auto-register with OAuth credentials (no local password set)
	now := time.Now()
	var av *string
	if profile.AvatarURL != nil && *profile.AvatarURL != "" {
		av = profile.AvatarURL
	}

	fullName := profile.FullName
	if fullName == "" {
		fullName = strings.Split(normEmail, "@")[0]
	}

	user = &domain.User{
		ID:           uuid.New().String(),
		Email:        normEmail,
		PasswordHash: "",
		FullName:     fullName,
		Timezone:     "UTC",
		AvatarURL:    av,
		AuthProvider: provider,
		OAuthID:      &profile.OAuthID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, fmt.Errorf("create oauth user: %w", err)
	}

	return s.issueAuthSession(ctx, user, true)
}

// OAuthLogin handles direct profile payload logins (e.g. for testing).
func (s *Service) OAuthLogin(ctx context.Context, provider, email, fullName, avatarURL string) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, fmt.Errorf("%w: oauth email is required", domain.ErrInvalidInput)
	}

	if fullName == "" {
		fullName = strings.Split(email, "@")[0]
	}

	user, err := s.repo.GetUserByEmail(ctx, email)
	if err == nil && user != nil {
		if user.AuthProvider == "local" || user.AuthProvider == "" {
			return nil, domain.ErrEmailExistsWithPassword
		}
		if user.AuthProvider != provider {
			return nil, domain.ErrEmailExistsWithOtherProvider
		}
		return s.issueAuthSession(ctx, user, true)
	}

	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	// Auto-register OAuth user (no local password set)
	now := time.Now()
	var av *string
	if avatarURL != "" {
		av = &avatarURL
	}
	user = &domain.User{
		ID:           uuid.New().String(),
		Email:        email,
		PasswordHash: "",
		FullName:     fullName,
		Timezone:     "UTC",
		AvatarURL:    av,
		AuthProvider: provider,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, fmt.Errorf("create oauth user: %w", err)
	}

	return s.issueAuthSession(ctx, user, true)
}

func resolveRememberMe(ptr *bool) bool {
	if ptr == nil {
		return true
	}
	return *ptr
}

func (s *Service) refreshDurationForRememberMe(rememberMe bool) time.Duration {
	if !rememberMe && s.refreshTokenExpires > sessionRefreshExpires {
		return sessionRefreshExpires
	}
	return s.refreshTokenExpires
}

func (s *Service) isRememberMeRecord(record *domain.RefreshTokenRecord) bool {
	if record == nil {
		return true
	}
	if s.refreshTokenExpires <= sessionRefreshExpires {
		return true
	}
	return record.ExpiresAt.Sub(record.CreatedAt) > sessionRefreshExpires
}

func cloneAuthResult(res *AuthResult) *AuthResult {
	if res == nil {
		return nil
	}
	cpy := *res
	if res.User != nil {
		u := *res.User
		cpy.User = &u
	}
	return &cpy
}

func (s *Service) storeRecentRefresh(oldTokenHash, familyID, userID, newTokenHash string, res *AuthResult, now time.Time) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	for k, entry := range s.recentRefreshes {
		if now.After(entry.expiresAt) {
			delete(s.recentRefreshes, k)
		}
	}
	s.recentRefreshes[oldTokenHash] = &recentRefreshEntry{
		result:       cloneAuthResult(res),
		familyID:     familyID,
		userID:       userID,
		newTokenHash: newTokenHash,
		expiresAt:    now.Add(refreshGracePeriod),
	}
}

func (s *Service) tryResolveRecentRefresh(ctx context.Context, oldTokenHash string, now time.Time) *AuthResult {
	s.refreshMu.Lock()
	entry, ok := s.recentRefreshes[oldTokenHash]
	if !ok || !now.Before(entry.expiresAt) {
		if ok {
			delete(s.recentRefreshes, oldTokenHash)
		}
		s.refreshMu.Unlock()
		return nil
	}
	newTokenHash := entry.newTokenHash
	resCopy := cloneAuthResult(entry.result)
	s.refreshMu.Unlock()

	// Ensure the replacement token has not been revoked or logged out
	newRecord, err := s.repo.GetRefreshTokenByHash(ctx, newTokenHash)
	if err != nil || domain.EvaluateTokenRefresh(newRecord, now) != nil {
		s.refreshMu.Lock()
		delete(s.recentRefreshes, oldTokenHash)
		s.refreshMu.Unlock()
		return nil
	}

	return resCopy
}

func (s *Service) invalidateRecentRefreshFamily(familyID string) {
	if familyID == "" {
		return
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	for k, entry := range s.recentRefreshes {
		if entry.familyID == familyID {
			delete(s.recentRefreshes, k)
		}
	}
}

func (s *Service) invalidateRecentRefreshUser(userID string) {
	if userID == "" {
		return
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	for k, entry := range s.recentRefreshes {
		if entry.userID == userID {
			delete(s.recentRefreshes, k)
		}
	}
}

func (s *Service) issueAuthSession(ctx context.Context, user *domain.User, rememberMe bool) (*AuthResult, error) {
	accessToken, err := s.tokenManager.GenerateAccessToken(user)
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}

	rawRefreshToken, err := generateRandomHex(32)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	now := time.Now()
	expiresAt := now.Add(s.refreshDurationForRememberMe(rememberMe))
	familyID := uuid.New().String()

	meta := SessionMetaFromContext(ctx)
	tokenRecord := &domain.RefreshTokenRecord{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		FamilyID:  familyID,
		TokenHash: domain.HashToken(rawRefreshToken),
		UserAgent: strings.TrimSpace(meta.UserAgent),
		IPAddress: strings.TrimSpace(meta.IPAddress),
		ExpiresAt: expiresAt,
		RevokedAt: nil,
		CreatedAt: now,
	}

	if err := s.repo.CreateRefreshToken(ctx, tokenRecord); err != nil {
		return nil, fmt.Errorf("save refresh token: %w", err)
	}

	return &AuthResult{
		User:                  user,
		AccessToken:           accessToken,
		RefreshToken:          rawRefreshToken,
		RefreshTokenExpiresAt: expiresAt,
		RememberMe:            rememberMe,
	}, nil
}

func generateRandomHex(byteCount int) (string, error) {
	b := make([]byte, byteCount)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func validateEmail(email string) error {
	if email == "" {
		return fmt.Errorf("%w: email cannot be empty", domain.ErrInvalidInput)
	}
	_, err := mail.ParseAddress(email)
	if err != nil || !strings.Contains(email, ".") {
		return fmt.Errorf("%w: invalid email address format", domain.ErrInvalidInput)
	}
	return nil
}

const (
	// MaxAvatarSizeBytes enforces the 5MB upload limit.
	MaxAvatarSizeBytes = 5 * 1024 * 1024
)

// UploadAvatar validates image file specs, uploads to Cloudinary (under traceline/avatar),
// updates the user record, and deletes any previously set avatar.
func (s *Service) UploadAvatar(ctx context.Context, userID string, fileHeader *multipart.FileHeader) (*domain.User, string, error) {
	if err := validateAvatarFile(fileHeader); err != nil {
		return nil, "", err
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, "", err
	}

	f, err := fileHeader.Open()
	if err != nil {
		return nil, "", fmt.Errorf("open avatar file: %w", err)
	}
	defer func() { _ = f.Close() }()

	publicID := fmt.Sprintf("%s_%d_%s", user.ID, time.Now().UnixNano(), uuid.NewString()[:8])
	newAvatarURL, err := s.avatarStorage.UploadAvatar(ctx, f, fileHeader.Filename, publicID)
	if err != nil {
		return nil, "", err
	}

	oldAvatarURL := user.AvatarURL
	user.AvatarURL = &newAvatarURL
	user.UpdatedAt = time.Now()

	if err := s.repo.UpdateUser(ctx, user); err != nil {
		return nil, "", fmt.Errorf("update user avatar: %w", err)
	}

	// Clean up old avatar from Cloudinary if previously set
	if oldAvatarURL != nil && *oldAvatarURL != "" && *oldAvatarURL != newAvatarURL {
		_ = s.avatarStorage.DeleteAvatar(ctx, *oldAvatarURL)
	}

	return user, newAvatarURL, nil
}

// DeleteAvatar removes the authenticated user's custom avatar from Cloudinary and clears avatar_url in the database.
func (s *Service) DeleteAvatar(ctx context.Context, userID string) (*domain.User, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user.AvatarURL != nil && *user.AvatarURL != "" {
		_ = s.avatarStorage.DeleteAvatar(ctx, *user.AvatarURL)
		user.AvatarURL = nil
		user.UpdatedAt = time.Now()
		if err := s.repo.UpdateUser(ctx, user); err != nil {
			return nil, fmt.Errorf("clear user avatar: %w", err)
		}
	}

	return user, nil
}

func validateAvatarFile(fileHeader *multipart.FileHeader) error {
	if fileHeader == nil {
		return fmt.Errorf("%w: avatar file is required", domain.ErrInvalidInput)
	}

	if fileHeader.Size <= 0 {
		return fmt.Errorf("%w: avatar file is empty", domain.ErrInvalidInput)
	}

	if fileHeader.Size > MaxAvatarSizeBytes {
		return domain.ErrAvatarTooLarge
	}

	contentType := strings.ToLower(strings.TrimSpace(fileHeader.Header.Get("Content-Type")))

	f, err := fileHeader.Open()
	if err != nil {
		return fmt.Errorf("open avatar file: %w", err)
	}
	defer func() { _ = f.Close() }()

	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	sniffed := strings.ToLower(http.DetectContentType(buf[:n]))

	isAllowed := func(ct string) bool {
		return ct == "image/png" || ct == "image/jpeg" || ct == "image/jpg" || ct == "image/webp"
	}

	isWebP := func(b []byte) bool {
		return len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	}

	if !isAllowed(contentType) && !isAllowed(sniffed) && !isWebP(buf[:n]) {
		return domain.ErrInvalidAvatarFormat
	}

	return nil
}

// UpdateProfile updates the authenticated user's profile fields (full_name, role_title, timezone).
func (s *Service) UpdateProfile(ctx context.Context, userID string, fullName, roleTitle, timezone *string) (*domain.User, error) {
	if fullName == nil && roleTitle == nil && timezone == nil {
		return nil, fmt.Errorf("%w: at least one profile field is required", domain.ErrInvalidInput)
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if fullName != nil {
		trimmed := strings.TrimSpace(*fullName)
		if trimmed == "" || len(trimmed) > 100 {
			return nil, fmt.Errorf("%w: full_name must be between 1 and 100 characters", domain.ErrInvalidInput)
		}
		user.FullName = trimmed
	}

	if roleTitle != nil {
		trimmed := strings.TrimSpace(*roleTitle)
		if len(trimmed) > 100 {
			return nil, fmt.Errorf("%w: role_title must be 100 characters or less", domain.ErrInvalidInput)
		}
		user.RoleTitle = trimmed
	}

	if timezone != nil {
		trimmed := strings.TrimSpace(*timezone)
		if !timezonePattern.MatchString(trimmed) {
			return nil, fmt.Errorf("%w: invalid timezone format", domain.ErrInvalidInput)
		}
		user.Timezone = trimmed
	}

	user.UpdatedAt = time.Now()
	if err := s.repo.UpdateUser(ctx, user); err != nil {
		return nil, err
	}
	return s.repo.GetUserByID(ctx, userID)
}

// ChangePassword verifies current credentials (when a password exists), updates the password,
// and revokes all other active sessions while optionally keeping the caller's current session family.
func (s *Service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword, currentRawRefreshToken string) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.PasswordHash != "" {
		if currentPassword == "" {
			return domain.ErrInvalidCredentials
		}
		valid, err := s.hasher.VerifyPassword(currentPassword, user.PasswordHash)
		if err != nil || !valid {
			return domain.ErrInvalidCredentials
		}
	}

	if err := ValidatePasswordStrength(newPassword); err != nil {
		return err
	}

	newHash, err := s.hasher.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	if err := s.repo.UpdatePassword(ctx, userID, newHash); err != nil {
		return fmt.Errorf("update user password: %w", err)
	}

	keepFamilyID := s.resolveCurrentFamilyID(ctx, userID, currentRawRefreshToken)
	if err := s.repo.RevokeOtherRefreshTokenFamilies(ctx, userID, keepFamilyID); err != nil {
		return err
	}
	s.invalidateRecentRefreshUser(userID)
	return nil
}

// ListSessions returns active device sessions for the authenticated user, sorted current-first then newest-first.
func (s *Service) ListSessions(ctx context.Context, userID, currentRawRefreshToken string) ([]*domain.SessionSummary, error) {
	tokens, err := s.repo.ListActiveRefreshTokensByUserID(ctx, userID, time.Now())
	if err != nil {
		return nil, err
	}

	currentFamilyID := s.resolveCurrentFamilyID(ctx, userID, currentRawRefreshToken)
	currentHash := ""
	if strings.TrimSpace(currentRawRefreshToken) != "" {
		currentHash = domain.HashToken(currentRawRefreshToken)
	}

	byFamily := make(map[string]*domain.SessionSummary)
	order := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		isCurr := (currentFamilyID != "" && tok.FamilyID == currentFamilyID) || (currentHash != "" && tok.TokenHash == currentHash)
		existing, ok := byFamily[tok.FamilyID]
		if !ok {
			byFamily[tok.FamilyID] = &domain.SessionSummary{
				ID:        tok.ID,
				FamilyID:  tok.FamilyID,
				UserAgent: tok.UserAgent,
				IPAddress: tok.IPAddress,
				CreatedAt: tok.CreatedAt,
				ExpiresAt: tok.ExpiresAt,
				IsCurrent: isCurr,
			}
			order = append(order, tok.FamilyID)
		} else {
			if tok.CreatedAt.After(existing.CreatedAt) {
				existing.ID = tok.ID
				existing.CreatedAt = tok.CreatedAt
				existing.ExpiresAt = tok.ExpiresAt
				if tok.UserAgent != "" {
					existing.UserAgent = tok.UserAgent
				}
				if tok.IPAddress != "" {
					existing.IPAddress = tok.IPAddress
				}
			}
			if isCurr {
				existing.IsCurrent = true
			}
		}
	}

	out := make([]*domain.SessionSummary, 0, len(order))
	for _, famID := range order {
		out = append(out, byFamily[famID])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsCurrent != out[j].IsCurrent {
			return out[i].IsCurrent
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// RevokeSession revokes a single session owned by userID.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return fmt.Errorf("%w: session_id is required", domain.ErrInvalidInput)
	}
	if err := s.repo.RevokeRefreshTokenByUser(ctx, userID, sessionID); err != nil {
		return err
	}
	s.invalidateRecentRefreshUser(userID)
	return nil
}

// RevokeOtherSessions revokes all active sessions except the caller's current session family.
func (s *Service) RevokeOtherSessions(ctx context.Context, userID, currentRawRefreshToken string) error {
	keepFamilyID := s.resolveCurrentFamilyID(ctx, userID, currentRawRefreshToken)
	if err := s.repo.RevokeOtherRefreshTokenFamilies(ctx, userID, keepFamilyID); err != nil {
		return err
	}
	s.invalidateRecentRefreshUser(userID)
	return nil
}

// DeleteAccount verifies confirmation/credentials, checks workspace ownership transfer constraints,
// deletes the user account permanently, and cleans up any uploaded avatar.
func (s *Service) DeleteAccount(ctx context.Context, userID, password, confirmation string) error {
	if !strings.EqualFold(strings.TrimSpace(confirmation), "DELETE") {
		return fmt.Errorf("%w: confirmation must be DELETE", domain.ErrInvalidInput)
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.PasswordHash != "" {
		if password == "" {
			return domain.ErrInvalidCredentials
		}
		valid, err := s.hasher.VerifyPassword(password, user.PasswordHash)
		if err != nil || !valid {
			return domain.ErrInvalidCredentials
		}
	}

	if s.accountWorkspaceGuard != nil {
		if err := s.accountWorkspaceGuard(ctx, userID); err != nil {
			return err
		}
	}

	if err := s.repo.DeleteUserAccount(ctx, userID); err != nil {
		return err
	}

	s.invalidateRecentRefreshUser(userID)
	if user.AvatarURL != nil && *user.AvatarURL != "" && s.avatarStorage != nil {
		_ = s.avatarStorage.DeleteAvatar(ctx, *user.AvatarURL)
	}
	return nil
}

func (s *Service) resolveCurrentFamilyID(ctx context.Context, userID, rawRefreshToken string) string {
	rawRefreshToken = strings.TrimSpace(rawRefreshToken)
	if rawRefreshToken == "" {
		return ""
	}
	rec, err := s.repo.GetRefreshTokenByHash(ctx, domain.HashToken(rawRefreshToken))
	if err != nil || rec == nil || rec.UserID != userID {
		return ""
	}
	return rec.FamilyID
}
