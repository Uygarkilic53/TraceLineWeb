package realtime

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"traceline/internal/domain"
)

const (
	// TicketTTL is the lifetime of a single-use WebSocket handshake ticket.
	TicketTTL = 30 * time.Second

	ticketKeyPrefix = "ws:ticket:"
	ticketByteLen   = 32
)

// TicketPayload is stored in Redis for a single-use WebSocket handshake ticket.
type TicketPayload struct {
	UserID      string `json:"user_id"`
	WorkspaceID string `json:"workspace_id"`
	ProjectID   string `json:"project_id"`
}

// TicketStore issues and atomically consumes single-use WebSocket handshake tickets.
type TicketStore interface {
	IssueTicket(ctx context.Context, userID, workspaceID, projectID string) (string, int, error)
	ConsumeTicket(ctx context.Context, token string) (*TicketPayload, error)
}

// RedisTicketClient defines the minimal Redis command surface required by RedisTicketStore.
type RedisTicketClient interface {
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	GetDel(ctx context.Context, key string) *redis.StringCmd
}

// RedisTicketStore persists single-use opaque WebSocket tickets in Redis with a 30s TTL.
type RedisTicketStore struct {
	client RedisTicketClient
	ttl    time.Duration
}

// NewRedisTicketStore creates a new Redis-backed TicketStore.
func NewRedisTicketStore(client RedisTicketClient) *RedisTicketStore {
	return &RedisTicketStore{
		client: client,
		ttl:    TicketTTL,
	}
}

// TicketKey returns the Redis key used to store a handshake ticket.
func TicketKey(token string) string {
	return ticketKeyPrefix + token
}

// IssueTicket creates a cryptographically random 32-byte opaque ticket bound to the user, workspace, and project.
func (s *RedisTicketStore) IssueTicket(ctx context.Context, userID, workspaceID, projectID string) (string, int, error) {
	if s == nil || s.client == nil {
		return "", 0, errors.New("redis ticket client is not configured")
	}
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(projectID) == "" {
		return "", 0, domain.ErrInvalidInput
	}

	rawToken := make([]byte, ticketByteLen)
	if _, err := rand.Read(rawToken); err != nil {
		return "", 0, fmt.Errorf("generate ticket token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(rawToken)

	payloadBytes, err := json.Marshal(TicketPayload{
		UserID:      userID,
		WorkspaceID: workspaceID,
		ProjectID:   projectID,
	})
	if err != nil {
		return "", 0, fmt.Errorf("marshal ticket payload: %w", err)
	}

	if err := s.client.Set(ctx, TicketKey(token), payloadBytes, s.ttl).Err(); err != nil {
		return "", 0, fmt.Errorf("store ticket in redis: %w", err)
	}

	return token, int(s.ttl.Seconds()), nil
}

// ConsumeTicket atomically retrieves and deletes a WebSocket ticket using Redis GETDEL.
func (s *RedisTicketStore) ConsumeTicket(ctx context.Context, token string) (*TicketPayload, error) {
	if s == nil || s.client == nil {
		return nil, errors.New("redis ticket client is not configured")
	}
	trimmedToken := strings.TrimSpace(token)
	if trimmedToken == "" {
		return nil, domain.ErrInvalidToken
	}

	rawPayload, err := s.client.GetDel(ctx, TicketKey(trimmedToken)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, domain.ErrInvalidToken
		}
		return nil, fmt.Errorf("consume ticket from redis: %w", err)
	}
	if strings.TrimSpace(rawPayload) == "" {
		return nil, domain.ErrInvalidToken
	}

	var payload TicketPayload
	if err := json.Unmarshal([]byte(rawPayload), &payload); err != nil {
		return nil, domain.ErrInvalidToken
	}
	if payload.UserID == "" || payload.WorkspaceID == "" || payload.ProjectID == "" {
		return nil, domain.ErrInvalidToken
	}

	return &payload, nil
}
