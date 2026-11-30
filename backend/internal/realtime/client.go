package realtime

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	defaultWriteWait      = 10 * time.Second
	defaultPongWait       = 60 * time.Second
	defaultMaxMessageSize = 4096
	defaultSendBufferSize = 256
)

// ClientOption configures optional Client parameters (primarily for tests).
type ClientOption func(*Client)

// WithSendBufferSize overrides the outbound channel capacity for a client.
func WithSendBufferSize(size int) ClientOption {
	return func(c *Client) {
		if size > 0 {
			c.send = make(chan []byte, size)
		}
	}
}

// WithTimeouts overrides writeWait and pongWait (and derives pingPeriod = 90% of pongWait).
func WithTimeouts(writeWait, pongWait time.Duration) ClientOption {
	return func(c *Client) {
		if writeWait > 0 {
			c.writeWait = writeWait
		}
		if pongWait > 0 {
			c.pongWait = pongWait
			c.pingPeriod = (pongWait * 9) / 10
		}
	}
}

// Client represents a single authenticated WebSocket connection subscribed to one project room.
type Client struct {
	hub         *Hub
	conn        *websocket.Conn
	send        chan []byte
	workspaceID string
	projectID   string
	userID      string
	roomKey     string

	writeWait      time.Duration
	pongWait       time.Duration
	pingPeriod     time.Duration
	maxMessageSize int64

	closeSendOnce sync.Once
	closeConnOnce sync.Once
}

// NewClient constructs a WebSocket client bound to a workspace/project room.
func NewClient(hub *Hub, conn *websocket.Conn, workspaceID, projectID, userID string, opts ...ClientOption) *Client {
	c := &Client{
		hub:            hub,
		conn:           conn,
		send:           make(chan []byte, defaultSendBufferSize),
		workspaceID:    workspaceID,
		projectID:      projectID,
		userID:         userID,
		roomKey:        RoomKey(workspaceID, projectID),
		writeWait:      defaultWriteWait,
		pongWait:       defaultPongWait,
		pingPeriod:     (defaultPongWait * 9) / 10,
		maxMessageSize: defaultMaxMessageSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Start registers the client's pumps with the Hub's WaitGroup and runs readPump/writePump concurrently.
// If the Hub is already shutting down or the client is no longer registered, it closes the connection cleanly.
func (c *Client) Start() {
	if c == nil || c.hub == nil || c.conn == nil {
		return
	}

	c.hub.mu.Lock()
	if c.hub.closed {
		c.hub.mu.Unlock()
		c.closeSend()
		c.closeConn()
		return
	}
	if _, ok := c.hub.rooms[c.roomKey][c]; !ok {
		c.hub.mu.Unlock()
		c.closeSend()
		c.closeConn()
		return
	}
	c.hub.wg.Add(2)
	c.hub.mu.Unlock()

	go c.writePump()
	go c.readPump()
}

func (c *Client) closeSend() {
	c.closeSendOnce.Do(func() {
		close(c.send)
	})
}

func (c *Client) closeConn() {
	c.closeConnOnce.Do(func() {
		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
}

func (c *Client) readPump() {
	defer func() {
		c.hub.Unregister(c)
		c.closeConn()
		c.hub.wg.Done()
	}()

	c.conn.SetReadLimit(c.maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(c.pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(c.pongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(c.pingPeriod)
	defer func() {
		ticker.Stop()
		c.closeConn()
		c.hub.wg.Done()
	}()

	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(c.writeWait))
			if !ok {
				// Hub closed the outbound channel: send WebSocket CloseNormalClosure (1000).
				_ = c.conn.WriteMessage(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
				)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(c.writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
