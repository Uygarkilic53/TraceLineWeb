package auth

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"traceline/internal/domain"
)

// Repository defines data access operations for users, refresh tokens, and password reset tokens.
type Repository interface {
	CreateUser(ctx context.Context, user *domain.User) error
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
	GetUserByOAuth(ctx context.Context, provider, oauthID string) (*domain.User, error)
	UpdateUser(ctx context.Context, user *domain.User) error
	UpdatePassword(ctx context.Context, userID, passwordHash string) error

	CreateRefreshToken(ctx context.Context, token *domain.RefreshTokenRecord) error
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*domain.RefreshTokenRecord, error)
	RevokeRefreshToken(ctx context.Context, id string) error
	RevokeRefreshTokenFamily(ctx context.Context, familyID string) error

	CreatePasswordResetToken(ctx context.Context, token *domain.PasswordResetTokenRecord) error
	GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (*domain.PasswordResetTokenRecord, error)
	MarkPasswordResetTokenUsed(ctx context.Context, id string) error
}

// MemoryRepository is a thread-safe in-memory repository for unit tests and local mock runs.
type MemoryRepository struct {
	mu           sync.RWMutex
	usersByID    map[string]*domain.User
	usersByEmail map[string]*domain.User
	usersByOAuth map[string]*domain.User
	tokensByHash map[string]*domain.RefreshTokenRecord
	tokensByID   map[string]*domain.RefreshTokenRecord
	resetsByHash map[string]*domain.PasswordResetTokenRecord
	resetsByID   map[string]*domain.PasswordResetTokenRecord
}

// NewMemoryRepository initializes an in-memory repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		usersByID:    make(map[string]*domain.User),
		usersByEmail: make(map[string]*domain.User),
		usersByOAuth: make(map[string]*domain.User),
		tokensByHash: make(map[string]*domain.RefreshTokenRecord),
		tokensByID:   make(map[string]*domain.RefreshTokenRecord),
		resetsByHash: make(map[string]*domain.PasswordResetTokenRecord),
		resetsByID:   make(map[string]*domain.PasswordResetTokenRecord),
	}
}

func (m *MemoryRepository) CreateUser(ctx context.Context, user *domain.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	normEmail := strings.ToLower(user.Email)
	if _, exists := m.usersByEmail[normEmail]; exists {
		return domain.ErrEmailAlreadyInUse
	}

	if user.AuthProvider == "" {
		user.AuthProvider = "local"
	}

	cpy := *user
	m.usersByID[user.ID] = &cpy
	m.usersByEmail[normEmail] = &cpy
	if user.OAuthID != nil && *user.OAuthID != "" {
		m.usersByOAuth[fmt.Sprintf("%s:%s", user.AuthProvider, *user.OAuthID)] = &cpy
	}
	return nil
}

func (m *MemoryRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	user, ok := m.usersByEmail[strings.ToLower(email)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *user
	return &cpy, nil
}

func (m *MemoryRepository) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	user, ok := m.usersByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *user
	return &cpy, nil
}

func (m *MemoryRepository) GetUserByOAuth(ctx context.Context, provider, oauthID string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	user, ok := m.usersByOAuth[fmt.Sprintf("%s:%s", provider, oauthID)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *user
	return &cpy, nil
}

func (m *MemoryRepository) UpdateUser(ctx context.Context, user *domain.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.usersByID[user.ID]
	if !ok {
		return domain.ErrNotFound
	}
	existing.FullName = user.FullName
	existing.AvatarURL = user.AvatarURL
	existing.UpdatedAt = time.Now()
	cpy := *existing
	m.usersByID[user.ID] = &cpy
	m.usersByEmail[strings.ToLower(user.Email)] = &cpy
	if existing.OAuthID != nil && *existing.OAuthID != "" {
		m.usersByOAuth[fmt.Sprintf("%s:%s", existing.AuthProvider, *existing.OAuthID)] = &cpy
	}
	return nil
}

func (m *MemoryRepository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	user, ok := m.usersByID[userID]
	if !ok {
		return domain.ErrNotFound
	}
	user.PasswordHash = passwordHash
	user.UpdatedAt = time.Now()
	return nil
}

func (m *MemoryRepository) CreateRefreshToken(ctx context.Context, token *domain.RefreshTokenRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cpy := *token
	m.tokensByHash[token.TokenHash] = &cpy
	m.tokensByID[token.ID] = &cpy
	return nil
}

func (m *MemoryRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*domain.RefreshTokenRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tok, ok := m.tokensByHash[tokenHash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *tok
	return &cpy, nil
}

func (m *MemoryRepository) RevokeRefreshToken(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tok, ok := m.tokensByID[id]
	if !ok {
		return domain.ErrNotFound
	}
	if tok.RevokedAt != nil {
		return domain.ErrTokenReuse
	}
	now := time.Now()
	tok.RevokedAt = &now
	return nil
}

func (m *MemoryRepository) RevokeRefreshTokenFamily(ctx context.Context, familyID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for _, tok := range m.tokensByID {
		if tok.FamilyID == familyID && tok.RevokedAt == nil {
			tok.RevokedAt = &now
		}
	}
	return nil
}

func (m *MemoryRepository) CreatePasswordResetToken(ctx context.Context, token *domain.PasswordResetTokenRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cpy := *token
	m.resetsByHash[token.TokenHash] = &cpy
	m.resetsByID[token.ID] = &cpy
	return nil
}

func (m *MemoryRepository) GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (*domain.PasswordResetTokenRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tok, ok := m.resetsByHash[tokenHash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *tok
	return &cpy, nil
}

func (m *MemoryRepository) MarkPasswordResetTokenUsed(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tok, ok := m.resetsByID[id]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now()
	tok.UsedAt = &now
	return nil
}

// PostgresRepository provides PostgreSQL data access using pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository creates a new PostgresRepository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CreateUser(ctx context.Context, user *domain.User) error {
	query := `
		INSERT INTO users (id, email, password_hash, full_name, avatar_url, auth_provider, oauth_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	provider := user.AuthProvider
	if provider == "" {
		provider = "local"
	}
	_, err := r.pool.Exec(ctx, query,
		user.ID,
		strings.ToLower(user.Email),
		user.PasswordHash,
		user.FullName,
		user.AvatarURL,
		provider,
		user.OAuthID,
		user.CreatedAt,
		user.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "unique constraint") || strings.Contains(err.Error(), "users_email") {
			return domain.ErrEmailAlreadyInUse
		}
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (r *PostgresRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT id, email, password_hash, full_name, avatar_url, COALESCE(auth_provider, 'local'), oauth_id, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
	`
	var u domain.User
	err := r.pool.QueryRow(ctx, query, email).Scan(
		&u.ID,
		&u.Email,
		&u.PasswordHash,
		&u.FullName,
		&u.AvatarURL,
		&u.AuthProvider,
		&u.OAuthID,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return &u, nil
}

func (r *PostgresRepository) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	query := `
		SELECT id, email, password_hash, full_name, avatar_url, COALESCE(auth_provider, 'local'), oauth_id, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	var u domain.User
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&u.ID,
		&u.Email,
		&u.PasswordHash,
		&u.FullName,
		&u.AvatarURL,
		&u.AuthProvider,
		&u.OAuthID,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return &u, nil
}

func (r *PostgresRepository) GetUserByOAuth(ctx context.Context, provider, oauthID string) (*domain.User, error) {
	query := `
		SELECT id, email, password_hash, full_name, avatar_url, COALESCE(auth_provider, 'local'), oauth_id, created_at, updated_at
		FROM users
		WHERE auth_provider = $1 AND oauth_id = $2
	`
	var u domain.User
	err := r.pool.QueryRow(ctx, query, provider, oauthID).Scan(
		&u.ID,
		&u.Email,
		&u.PasswordHash,
		&u.FullName,
		&u.AvatarURL,
		&u.AuthProvider,
		&u.OAuthID,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get user by oauth: %w", err)
	}
	return &u, nil
}

func (r *PostgresRepository) UpdateUser(ctx context.Context, user *domain.User) error {
	query := `
		UPDATE users
		SET full_name = $1, avatar_url = $2, updated_at = NOW()
		WHERE id = $3
	`
	tag, err := r.pool.Exec(ctx, query, user.FullName, user.AvatarURL, user.ID)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	query := `
		UPDATE users
		SET password_hash = $1, updated_at = NOW()
		WHERE id = $2
	`
	tag, err := r.pool.Exec(ctx, query, passwordHash, userID)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) CreateRefreshToken(ctx context.Context, token *domain.RefreshTokenRecord) error {
	query := `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, revoked_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := r.pool.Exec(ctx, query,
		token.ID,
		token.UserID,
		token.FamilyID,
		token.TokenHash,
		token.ExpiresAt,
		token.RevokedAt,
		token.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}
	return nil
}

func (r *PostgresRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*domain.RefreshTokenRecord, error) {
	query := `
		SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, created_at
		FROM refresh_tokens
		WHERE token_hash = $1
	`
	var t domain.RefreshTokenRecord
	err := r.pool.QueryRow(ctx, query, tokenHash).Scan(
		&t.ID,
		&t.UserID,
		&t.FamilyID,
		&t.TokenHash,
		&t.ExpiresAt,
		&t.RevokedAt,
		&t.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get refresh token by hash: %w", err)
	}
	return &t, nil
}

func (r *PostgresRepository) RevokeRefreshToken(ctx context.Context, id string) error {
	query := `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE id = $1 AND revoked_at IS NULL
	`
	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrTokenReuse
	}
	return nil
}

func (r *PostgresRepository) RevokeRefreshTokenFamily(ctx context.Context, familyID string) error {
	query := `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE family_id = $1 AND revoked_at IS NULL
	`
	_, err := r.pool.Exec(ctx, query, familyID)
	if err != nil {
		return fmt.Errorf("revoke refresh token family: %w", err)
	}
	return nil
}

func (r *PostgresRepository) CreatePasswordResetToken(ctx context.Context, token *domain.PasswordResetTokenRecord) error {
	query := `
		INSERT INTO password_reset_tokens (id, user_id, token_hash, expires_at, used_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err := r.pool.Exec(ctx, query,
		token.ID,
		token.UserID,
		token.TokenHash,
		token.ExpiresAt,
		token.UsedAt,
		token.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create password reset token: %w", err)
	}
	return nil
}

func (r *PostgresRepository) GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (*domain.PasswordResetTokenRecord, error) {
	query := `
		SELECT id, user_id, token_hash, expires_at, used_at, created_at
		FROM password_reset_tokens
		WHERE token_hash = $1
	`
	var t domain.PasswordResetTokenRecord
	err := r.pool.QueryRow(ctx, query, tokenHash).Scan(
		&t.ID,
		&t.UserID,
		&t.TokenHash,
		&t.ExpiresAt,
		&t.UsedAt,
		&t.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get password reset token: %w", err)
	}
	return &t, nil
}

func (r *PostgresRepository) MarkPasswordResetTokenUsed(ctx context.Context, id string) error {
	query := `
		UPDATE password_reset_tokens
		SET used_at = NOW()
		WHERE id = $1 AND used_at IS NULL
	`
	_, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("mark password reset token used: %w", err)
	}
	return nil
}
