package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Hub manages project-scoped WebSocket rooms and fans out Redis Pub/Sub events to connected clients.
type Hub struct {
	mu          sync.RWMutex
	rooms       map[string]map[*Client]struct{}
	redisClient *redis.Client
	closed      bool
	wg          sync.WaitGroup
}

// NewHub creates a new WebSocket Hub. A nil redisClient disables Redis Pub/Sub subscription (local fallback mode).
func NewHub(redisClient *redis.Client) *Hub {
	return &Hub{
		rooms:       make(map[string]map[*Client]struct{}),
		redisClient: redisClient,
	}
}

// RoomKey returns the canonical room identifier {workspace_id}:{project_id}.
func RoomKey(workspaceID, projectID string) string {
	return workspaceID + ":" + projectID
}

// Register adds a client to its workspace/project room. Returns false if the Hub is already shut down.
func (h *Hub) Register(c *Client) bool {
	if c == nil || c.workspaceID == "" || c.projectID == "" {
		return false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return false
	}

	room, exists := h.rooms[c.roomKey]
	if !exists {
		room = make(map[*Client]struct{})
		h.rooms[c.roomKey] = room
	}
	room[c] = struct{}{}
	return true
}

// Unregister removes a client from its room, deletes the room if empty, and closes the client's send channel.
func (h *Hub) Unregister(c *Client) {
	if c == nil {
		return
	}

	h.mu.Lock()
	h.removeClientLocked(c)
	h.mu.Unlock()
}

func (h *Hub) removeClientLocked(c *Client) {
	if room, exists := h.rooms[c.roomKey]; exists {
		if _, present := room[c]; present {
			delete(room, c)
			if len(room) == 0 {
				delete(h.rooms, c.roomKey)
			}
		}
	}
	c.closeSend()
}

// BroadcastToRoom sends a payload to all clients in {workspace_id}:{project_id}.
// Slow clients whose outbound buffer is full are evicted immediately without blocking other clients.
func (h *Hub) BroadcastToRoom(workspaceID, projectID string, payload []byte) {
	if workspaceID == "" || projectID == "" || len(payload) == 0 {
		return
	}

	key := RoomKey(workspaceID, projectID)

	h.mu.RLock()
	if h.closed {
		h.mu.RUnlock()
		return
	}
	room := h.rooms[key]
	if len(room) == 0 {
		h.mu.RUnlock()
		return
	}

	var evict []*Client
	for client := range room {
		select {
		case client.send <- payload:
		default:
			evict = append(evict, client)
		}
	}
	h.mu.RUnlock()

	if len(evict) == 0 {
		return
	}

	h.mu.Lock()
	for _, client := range evict {
		h.removeClientLocked(client)
		client.closeConn()
	}
	h.mu.Unlock()
}

// Run subscribes to Redis Pub/Sub pattern ws:workspace:*:project:* (when a Redis client is configured)
// and fans out incoming events to the target room until ctx is cancelled, then performs graceful shutdown.
func (h *Hub) Run(ctx context.Context) {
	if h.redisClient == nil {
		<-ctx.Done()
		h.Shutdown()
		return
	}

	for {
		if ctx.Err() != nil {
			h.Shutdown()
			return
		}

		pubsub := h.redisClient.PSubscribe(ctx, ChannelPattern)
		ch := pubsub.Channel()

		reconnect := false
		for !reconnect {
			select {
			case <-ctx.Done():
				unsubCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = pubsub.Unsubscribe(unsubCtx, ChannelPattern)
				cancel()
				_ = pubsub.Close()
				h.Shutdown()
				return
			case msg, ok := <-ch:
				if !ok {
					_ = pubsub.Close()
					reconnect = true
					break
				}
				h.handleRedisMessage(msg)
			}
		}

		select {
		case <-ctx.Done():
			h.Shutdown()
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (h *Hub) handleRedisMessage(msg *redis.Message) {
	if msg == nil {
		return
	}

	payload := []byte(msg.Payload)
	var evt struct {
		WorkspaceID string `json:"workspace_id"`
		ProjectID   string `json:"project_id"`
	}
	if err := json.Unmarshal(payload, &evt); err != nil {
		slog.Warn("ignoring malformed realtime pubsub payload", "channel", msg.Channel, "error", err)
		return
	}

	wsID, projID := evt.WorkspaceID, evt.ProjectID
	if wsID == "" || projID == "" {
		parsedWS, parsedProj, ok := ParseProjectChannel(msg.Channel)
		if !ok {
			slog.Warn("ignoring realtime message without workspace/project scope", "channel", msg.Channel)
			return
		}
		if wsID == "" {
			wsID = parsedWS
		}
		if projID == "" {
			projID = parsedProj
		}
	}

	h.BroadcastToRoom(wsID, projID, payload)
}

// Shutdown closes all connected client channels (triggering WebSocket CloseNormalClosure frames)
// and waits for all client pump goroutines to exit.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		h.Wait()
		return
	}
	h.closed = true
	for key, room := range h.rooms {
		for client := range room {
			client.closeSend()
		}
		delete(h.rooms, key)
	}
	h.mu.Unlock()

	h.Wait()
}

// Wait blocks until all active client read/write pumps have exited.
func (h *Hub) Wait() {
	h.wg.Wait()
}

// RoomCount returns the number of active non-empty rooms.
func (h *Hub) RoomCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms)
}

// ClientCount returns the number of clients currently registered in a specific room.
func (h *Hub) ClientCount(workspaceID, projectID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[RoomKey(workspaceID, projectID)])
}
