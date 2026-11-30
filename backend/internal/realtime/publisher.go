package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"traceline/internal/domain"
)

// EventPublisher publishes real-time board events to subscribers.
type EventPublisher interface {
	Publish(ctx context.Context, event Event) error
}

// RedisPublisherClient defines the minimal Redis command surface required by RedisEventPublisher.
type RedisPublisherClient interface {
	Publish(ctx context.Context, channel string, message interface{}) *redis.IntCmd
}

// RedisEventPublisher publishes board events to project-scoped Redis Pub/Sub channels.
type RedisEventPublisher struct {
	client RedisPublisherClient
}

// NewRedisEventPublisher creates a new Redis-backed EventPublisher.
func NewRedisEventPublisher(client RedisPublisherClient) *RedisEventPublisher {
	return &RedisEventPublisher{client: client}
}

// Publish serializes the event as JSON and publishes it to ws:workspace:{workspace_id}:project:{project_id}.
func (p *RedisEventPublisher) Publish(ctx context.Context, event Event) error {
	if p == nil || p.client == nil {
		return errors.New("redis event publisher client is not configured")
	}
	if event.WorkspaceID == "" || event.ProjectID == "" {
		return domain.ErrInvalidInput
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal realtime event: %w", err)
	}

	channel := ProjectChannel(event.WorkspaceID, event.ProjectID)
	if err := p.client.Publish(ctx, channel, payload).Err(); err != nil {
		return fmt.Errorf("publish realtime event: %w", err)
	}
	return nil
}

// NoopEventPublisher is a no-op EventPublisher used in unit tests and local environments without Redis.
type NoopEventPublisher struct{}

// NewNoopEventPublisher creates a no-op EventPublisher.
func NewNoopEventPublisher() *NoopEventPublisher {
	return &NoopEventPublisher{}
}

// Publish implements EventPublisher as a no-op.
func (p *NoopEventPublisher) Publish(_ context.Context, _ Event) error {
	return nil
}
