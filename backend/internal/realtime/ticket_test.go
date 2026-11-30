package realtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"traceline/internal/domain"
	"traceline/internal/realtime"
)

type ticketEntry struct {
	value     string
	expiresAt time.Time
}

type mockRedisTicketClient struct {
	mu      sync.Mutex
	entries map[string]ticketEntry
	now     func() time.Time
	setErr  error
	getErr  error
}

func newMockRedisTicketClient(now func() time.Time) *mockRedisTicketClient {
	return &mockRedisTicketClient{
		entries: make(map[string]ticketEntry),
		now:     now,
	}
}

func (m *mockRedisTicketClient) Set(_ context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	if m.setErr != nil {
		return redis.NewStatusResult("", m.setErr)
	}
	var strVal string
	switch v := value.(type) {
	case []byte:
		strVal = string(v)
	case string:
		strVal = v
	default:
		b, _ := json.Marshal(v)
		strVal = string(b)
	}

	m.mu.Lock()
	m.entries[key] = ticketEntry{
		value:     strVal,
		expiresAt: m.now().Add(expiration),
	}
	m.mu.Unlock()

	return redis.NewStatusResult("OK", nil)
}

func (m *mockRedisTicketClient) GetDel(_ context.Context, key string) *redis.StringCmd {
	if m.getErr != nil {
		return redis.NewStringResult("", m.getErr)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	delete(m.entries, key)

	if !m.now().Before(entry.expiresAt) {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(entry.value, nil)
}

type mockRedisPublisherClient struct {
	lastChannel string
	lastMessage []byte
	err         error
}

func (m *mockRedisPublisherClient) Publish(_ context.Context, channel string, message interface{}) *redis.IntCmd {
	m.lastChannel = channel
	switch v := message.(type) {
	case []byte:
		m.lastMessage = v
	case string:
		m.lastMessage = []byte(v)
	}
	if m.err != nil {
		return redis.NewIntResult(0, m.err)
	}
	return redis.NewIntResult(1, nil)
}

func TestRedisTicketStore_IssueAndConsumeSingleUse(t *testing.T) {
	currentTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	client := newMockRedisTicketClient(func() time.Time { return currentTime })
	store := realtime.NewRedisTicketStore(client)

	ctx := context.Background()
	token, expiresIn, err := store.IssueTicket(ctx, "user-1", "ws-1", "proj-1")
	if err != nil {
		t.Fatalf("expected no error issuing ticket, got %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty opaque token")
	}
	if expiresIn != int(realtime.TicketTTL.Seconds()) {
		t.Fatalf("expected expiresIn %d, got %d", int(realtime.TicketTTL.Seconds()), expiresIn)
	}

	// Verify key format and TTL in mock store
	entry, ok := client.entries[realtime.TicketKey(token)]
	if !ok {
		t.Fatalf("expected ticket stored under key %s", realtime.TicketKey(token))
	}
	if gotTTL := entry.expiresAt.Sub(currentTime); gotTTL != 30*time.Second {
		t.Fatalf("expected 30s TTL, got %v", gotTTL)
	}

	// First consume succeeds
	payload, err := store.ConsumeTicket(ctx, token)
	if err != nil {
		t.Fatalf("expected first consume to succeed, got %v", err)
	}
	if payload.UserID != "user-1" || payload.WorkspaceID != "ws-1" || payload.ProjectID != "proj-1" {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	// Replay attempt must fail with domain.ErrInvalidToken
	replayPayload, err := store.ConsumeTicket(ctx, token)
	if !errors.Is(err, domain.ErrInvalidToken) {
		t.Fatalf("expected domain.ErrInvalidToken on replay, got %v", err)
	}
	if replayPayload != nil {
		t.Fatalf("expected nil payload on replay, got %+v", replayPayload)
	}
}

func TestRedisTicketStore_InvalidAndExpiredTickets(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(t *testing.T, client *mockRedisTicketClient, store *realtime.RedisTicketStore, clock *time.Time) string
		wantErr   error
		checkBody bool
	}{
		{
			name: "empty token returns ErrInvalidToken",
			setup: func(_ *testing.T, _ *mockRedisTicketClient, _ *realtime.RedisTicketStore, _ *time.Time) string {
				return "   "
			},
			wantErr: domain.ErrInvalidToken,
		},
		{
			name: "unknown token returns ErrInvalidToken",
			setup: func(_ *testing.T, _ *mockRedisTicketClient, _ *realtime.RedisTicketStore, _ *time.Time) string {
				return "nonexistent-opaque-token"
			},
			wantErr: domain.ErrInvalidToken,
		},
		{
			name: "expired token returns ErrInvalidToken",
			setup: func(t *testing.T, _ *mockRedisTicketClient, store *realtime.RedisTicketStore, clock *time.Time) string {
				t.Helper()
				tok, _, err := store.IssueTicket(context.Background(), "user-1", "ws-1", "proj-1")
				if err != nil {
					t.Fatalf("issue ticket: %v", err)
				}
				*clock = clock.Add(31 * time.Second)
				return tok
			},
			wantErr: domain.ErrInvalidToken,
		},
		{
			name: "malformed json payload returns ErrInvalidToken",
			setup: func(_ *testing.T, client *mockRedisTicketClient, _ *realtime.RedisTicketStore, clock *time.Time) string {
				tok := "bad-json-token"
				client.entries[realtime.TicketKey(tok)] = ticketEntry{
					value:     "{not-json",
					expiresAt: clock.Add(realtime.TicketTTL),
				}
				return tok
			},
			wantErr: domain.ErrInvalidToken,
		},
		{
			name: "incomplete payload returns ErrInvalidToken",
			setup: func(_ *testing.T, client *mockRedisTicketClient, _ *realtime.RedisTicketStore, clock *time.Time) string {
				tok := "missing-project-token"
				client.entries[realtime.TicketKey(tok)] = ticketEntry{
					value:     `{"user_id":"user-1","workspace_id":"ws-1","project_id":""}`,
					expiresAt: clock.Add(realtime.TicketTTL),
				}
				return tok
			},
			wantErr: domain.ErrInvalidToken,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
			client := newMockRedisTicketClient(func() time.Time { return clock })
			store := realtime.NewRedisTicketStore(client)

			token := tc.setup(t, client, store, &clock)
			payload, err := store.ConsumeTicket(context.Background(), token)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
			if payload != nil {
				t.Fatalf("expected nil payload on error, got %+v", payload)
			}
		})
	}
}

func TestRedisTicketStore_IssueValidationAndErrors(t *testing.T) {
	tests := []struct {
		name        string
		userID      string
		workspaceID string
		projectID   string
		setErr      error
		wantErr     error
	}{
		{
			name:        "missing user id",
			userID:      "",
			workspaceID: "ws-1",
			projectID:   "proj-1",
			wantErr:     domain.ErrInvalidInput,
		},
		{
			name:        "missing workspace id",
			userID:      "user-1",
			workspaceID: "",
			projectID:   "proj-1",
			wantErr:     domain.ErrInvalidInput,
		},
		{
			name:        "missing project id",
			userID:      "user-1",
			workspaceID: "ws-1",
			projectID:   "",
			wantErr:     domain.ErrInvalidInput,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newMockRedisTicketClient(time.Now)
			store := realtime.NewRedisTicketStore(client)

			_, _, err := store.IssueTicket(context.Background(), tc.userID, tc.workspaceID, tc.projectID)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}

	t.Run("propagates redis errors", func(t *testing.T) {
		boom := errors.New("redis connection refused")
		client := newMockRedisTicketClient(time.Now)
		client.setErr = boom
		store := realtime.NewRedisTicketStore(client)

		if _, _, err := store.IssueTicket(context.Background(), "u1", "w1", "p1"); !errors.Is(err, boom) {
			t.Fatalf("expected set error %v, got %v", boom, err)
		}

		client.setErr = nil
		client.getErr = boom
		if _, err := store.ConsumeTicket(context.Background(), "tok"); !errors.Is(err, boom) {
			t.Fatalf("expected getdel error %v, got %v", boom, err)
		}
	})
}

func TestChannelHelpersAndEventPublisher(t *testing.T) {
	ch := realtime.ProjectChannel("ws-123", "proj-456")
	if ch != "ws:workspace:ws-123:project:proj-456" {
		t.Fatalf("unexpected channel: %s", ch)
	}
	wsID, projID, ok := realtime.ParseProjectChannel(ch)
	if !ok || wsID != "ws-123" || projID != "proj-456" {
		t.Fatalf("unexpected parse result: ws=%q proj=%q ok=%v", wsID, projID, ok)
	}
	if _, _, ok := realtime.ParseProjectChannel("ws:workspace::project:proj-1"); ok {
		t.Fatal("expected empty workspace segment to fail ParseProjectChannel")
	}

	mockPub := &mockRedisPublisherClient{}
	pub := realtime.NewRedisEventPublisher(mockPub)
	mutID := "mut-1"
	err := pub.Publish(context.Background(), realtime.Event{
		Event:            realtime.EventIssueMoved,
		WorkspaceID:      "ws-123",
		ProjectID:        "proj-456",
		ActorID:          "user-1",
		ClientMutationID: &mutID,
		Data:             map[string]string{"issue_id": "issue-9"},
	})
	if err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if mockPub.lastChannel != "ws:workspace:ws-123:project:proj-456" {
		t.Fatalf("expected channel ws:workspace:ws-123:project:proj-456, got %s", mockPub.lastChannel)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(mockPub.lastMessage, &decoded); err != nil {
		t.Fatalf("unmarshal published event: %v", err)
	}
	for _, key := range []string{"event", "workspace_id", "project_id", "actor_id", "client_mutation_id", "timestamp", "data"} {
		if _, exists := decoded[key]; !exists {
			t.Fatalf("expected JSON key %q in event payload, got %s", key, string(mockPub.lastMessage))
		}
	}

	noop := realtime.NewNoopEventPublisher()
	if err := noop.Publish(context.Background(), realtime.Event{}); err != nil {
		t.Fatalf("expected noop publish to return nil, got %v", err)
	}
}
