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
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"traceline/internal/domain"
)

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
}

type LoginDTO struct {
	Email      string
	Password   string
	RememberMe *bool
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
	repo                Repository
	hasher              *PasswordHasher
	tokenManager        *TokenManager
	mailer              Mailer
	oauthClient         OAuthClient
	avatarStorage       AvatarStorage
	frontendURL         string
	refreshTokenExpires time.Duration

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
		AvatarURL:    nil,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, err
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

	s.refreshMu.Lock()
	flight, exists := s.refreshFlights[tokenHash]
	if !exists {
		flight = &refreshFlight{done: make(chan struct{})}
		s.refreshFlights[tokenHash] = flight
		go func() {
			opCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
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
	newRecord := &domain.RefreshTokenRecord{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		FamilyID:  record.FamilyID,
		TokenHash: newTokenHash,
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

	// New user: auto-register with OAuth credentials
	randomPass, _ := generateRandomHex(16)
	hash, err := s.hasher.HashPassword(randomPass + "A1!")
	if err != nil {
		return nil, fmt.Errorf("hash oauth placeholder password: %w", err)
	}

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
		PasswordHash: hash,
		FullName:     fullName,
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

	// Auto-register OAuth user
	randomPass, _ := generateRandomHex(16)
	hash, err := s.hasher.HashPassword(randomPass + "A1!")
	if err != nil {
		return nil, fmt.Errorf("hash oauth placeholder password: %w", err)
	}

	now := time.Now()
	var av *string
	if avatarURL != "" {
		av = &avatarURL
	}
	user = &domain.User{
		ID:           uuid.New().String(),
		Email:        email,
		PasswordHash: hash,
		FullName:     fullName,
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

	tokenRecord := &domain.RefreshTokenRecord{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		FamilyID:  familyID,
		TokenHash: domain.HashToken(rawRefreshToken),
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

	publicID := fmt.Sprintf("%s_%d", user.ID, time.Now().UnixNano())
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
