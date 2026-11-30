package realtime_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"traceline/internal/realtime"
)

func dialTestWSClient(
	t *testing.T,
	hub *realtime.Hub,
	workspaceID, projectID, userID string,
	opts ...realtime.ClientOption,
) (*websocket.Conn, *realtime.Client, func()) {
	t.Helper()

	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}

	var (
		mu         sync.Mutex
		srvClient  *realtime.Client
		readyCh    = make(chan struct{})
		readyOnce  sync.Once
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade error: %v", err)
			return
		}
		c := realtime.NewClient(hub, conn, workspaceID, projectID, userID, opts...)
		if !hub.Register(c) {
			_ = conn.Close()
			return
		}
		mu.Lock()
		srvClient = c
		mu.Unlock()
		c.Start()
		readyOnce.Do(func() { close(readyCh) })
	}))

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	dialerConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		srv.Close()
		t.Fatalf("dial test ws server: %v", err)
	}

	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		_ = dialerConn.Close()
		srv.Close()
		t.Fatal("timed out waiting for server ws registration")
	}

	mu.Lock()
	registered := srvClient
	mu.Unlock()

	cleanup := func() {
		_ = dialerConn.Close()
		srv.Close()
	}

	return dialerConn, registered, cleanup
}

func TestHub_RoomIsolation(t *testing.T) {
	tests := []struct {
		name          string
		targetWS      string
		targetProj    string
		payload       string
		wantReceivers []string
	}{
		{
			name:          "broadcast to ws1:proj1 delivers only to ws1:proj1",
			targetWS:      "ws1",
			targetProj:    "proj1",
			payload:       `{"event":"ISSUE_CREATED","workspace_id":"ws1","project_id":"proj1"}`,
			wantReceivers: []string{"ws1:proj1:a", "ws1:proj1:b"},
		},
		{
			name:          "broadcast to ws1:proj2 delivers only to ws1:proj2",
			targetWS:      "ws1",
			targetProj:    "proj2",
			payload:       `{"event":"ISSUE_MOVED","workspace_id":"ws1","project_id":"proj2"}`,
			wantReceivers: []string{"ws1:proj2:a"},
		},
		{
			name:          "broadcast to ws2:proj1 delivers only to ws2:proj1",
			targetWS:      "ws2",
			targetProj:    "proj1",
			payload:       `{"event":"ISSUE_UPDATED","workspace_id":"ws2","project_id":"proj1"}`,
			wantReceivers: []string{"ws2:proj1:a"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hub := realtime.NewHub(nil)
			ctx, cancel := context.WithCancel(context.Background())
			doneCh := make(chan struct{})
			go func() {
				hub.Run(ctx)
				close(doneCh)
			}()
			defer func() {
				cancel()
				<-doneCh
			}()

			specs := []struct {
				id   string
				ws   string
				proj string
			}{
				{id: "ws1:proj1:a", ws: "ws1", proj: "proj1"},
				{id: "ws1:proj1:b", ws: "ws1", proj: "proj1"},
				{id: "ws1:proj2:a", ws: "ws1", proj: "proj2"},
				{id: "ws2:proj1:a", ws: "ws2", proj: "proj1"},
			}

			msgChans := make(map[string]chan string, len(specs))
			for _, s := range specs {
				conn, _, cleanup := dialTestWSClient(t, hub, s.ws, s.proj, "user-"+s.id)
				defer cleanup()

				ch := make(chan string, 4)
				msgChans[s.id] = ch
				go func(c *websocket.Conn, out chan<- string) {
					for {
						_, msg, err := c.ReadMessage()
						if err != nil {
							return
						}
						out <- string(msg)
					}
				}(conn, ch)
			}

			hub.BroadcastToRoom(tc.targetWS, tc.targetProj, []byte(tc.payload))

			wantSet := make(map[string]bool, len(tc.wantReceivers))
			for _, id := range tc.wantReceivers {
				wantSet[id] = true
			}

			for id, ch := range msgChans {
				if wantSet[id] {
					select {
					case msg := <-ch:
						if msg != tc.payload {
							t.Fatalf("client %s expected %q, got %q", id, tc.payload, msg)
						}
					case <-time.After(2 * time.Second):
						t.Fatalf("client %s timed out waiting for expected message", id)
					}
				} else {
					select {
					case msg := <-ch:
						t.Fatalf("client %s in isolated room unexpectedly received message: %s", id, msg)
					case <-time.After(80 * time.Millisecond):
					}
				}
			}
		})
	}
}

func TestHub_UnregisterCleansEmptyRooms(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "removes room entry when last client disconnects"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hub := realtime.NewHub(nil)

			c1 := realtime.NewClient(hub, nil, "ws1", "proj1", "u1")
			c2 := realtime.NewClient(hub, nil, "ws1", "proj1", "u2")
			c3 := realtime.NewClient(hub, nil, "ws1", "proj2", "u3")

			if !hub.Register(c1) || !hub.Register(c2) || !hub.Register(c3) {
				t.Fatal("expected all clients to register")
			}

			if hub.RoomCount() != 2 {
				t.Fatalf("expected 2 rooms, got %d", hub.RoomCount())
			}
			if hub.ClientCount("ws1", "proj1") != 2 {
				t.Fatalf("expected 2 clients in ws1:proj1, got %d", hub.ClientCount("ws1", "proj1"))
			}

			hub.Unregister(c1)
			if hub.ClientCount("ws1", "proj1") != 1 || hub.RoomCount() != 2 {
				t.Fatalf("expected 1 client and 2 rooms after first unregister, got clients=%d rooms=%d",
					hub.ClientCount("ws1", "proj1"), hub.RoomCount())
			}

			hub.Unregister(c2)
			if hub.ClientCount("ws1", "proj1") != 0 || hub.RoomCount() != 1 {
				t.Fatalf("expected empty room deleted (clients=0, rooms=1), got clients=%d rooms=%d",
					hub.ClientCount("ws1", "proj1"), hub.RoomCount())
			}

			// Idempotent unregister
			hub.Unregister(c2)
			hub.Unregister(c3)
			if hub.RoomCount() != 0 {
				t.Fatalf("expected 0 rooms, got %d", hub.RoomCount())
			}
		})
	}
}

func TestHub_SlowClientEviction(t *testing.T) {
	tests := []struct {
		name       string
		bufferSize int
		messages   int
	}{
		{
			name:       "evicts slow client with full buffer without blocking fast peer",
			bufferSize: 2,
			messages:   5,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hub := realtime.NewHub(nil)
			ctx, cancel := context.WithCancel(context.Background())
			doneCh := make(chan struct{})
			go func() {
				hub.Run(ctx)
				close(doneCh)
			}()
			defer func() {
				cancel()
				<-doneCh
			}()

			// Passive slow client (pumps not started -> send buffer stays full)
			slowClient := realtime.NewClient(hub, nil, "ws1", "proj1", "slow-user", realtime.WithSendBufferSize(tc.bufferSize))
			if !hub.Register(slowClient) {
				t.Fatal("failed to register slow client")
			}

			// Active fast client in the same room
			fastConn, _, cleanupFast := dialTestWSClient(t, hub, "ws1", "proj1", "fast-user")
			defer cleanupFast()

			if hub.ClientCount("ws1", "proj1") != 2 {
				t.Fatalf("expected 2 clients before overflow, got %d", hub.ClientCount("ws1", "proj1"))
			}

			doneBroadcast := make(chan struct{})
			go func() {
				for i := 0; i < tc.messages; i++ {
					hub.BroadcastToRoom("ws1", "proj1", []byte(`{"event":"ISSUE_UPDATED"}`))
				}
				close(doneBroadcast)
			}()

			select {
			case <-doneBroadcast:
			case <-time.After(2 * time.Second):
				t.Fatal("BroadcastToRoom blocked/deadlocked on slow client")
			}

			// Slow client must have been evicted; only fast client remains
			if got := hub.ClientCount("ws1", "proj1"); got != 1 {
				t.Fatalf("expected slow client evicted leaving 1 client, got %d", got)
			}

			// Fast client must receive all messages cleanly
			for i := 0; i < tc.messages; i++ {
				_ = fastConn.SetReadDeadline(time.Now().Add(2 * time.Second))
				_, msg, err := fastConn.ReadMessage()
				if err != nil {
					t.Fatalf("fast client failed reading message %d: %v", i, err)
				}
				if string(msg) != `{"event":"ISSUE_UPDATED"}` {
					t.Fatalf("unexpected message: %s", string(msg))
				}
			}
		})
	}
}

func TestHub_GracefulShutdown(t *testing.T) {
	hub := realtime.NewHub(nil)
	ctx, cancel := context.WithCancel(context.Background())

	runDone := make(chan struct{})
	go func() {
		hub.Run(ctx)
		close(runDone)
	}()

	c1Conn, _, cleanup1 := dialTestWSClient(t, hub, "ws1", "proj1", "u1")
	defer cleanup1()
	c2Conn, _, cleanup2 := dialTestWSClient(t, hub, "ws2", "proj2", "u2")
	defer cleanup2()

	if hub.RoomCount() != 2 {
		t.Fatalf("expected 2 rooms before shutdown, got %d", hub.RoomCount())
	}

	cancel()

	select {
	case <-runDone:
	case <-time.After(3 * time.Second):
		t.Fatal("Hub.Run did not complete graceful shutdown in time")
	}

	// Both clients should observe CloseNormalClosure (1000)
	for idx, conn := range []*websocket.Conn{c1Conn, c2Conn} {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _, err := conn.ReadMessage()
		if !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
			t.Fatalf("client %d expected CloseNormalClosure (1000), got %v", idx, err)
		}
	}

	if hub.RoomCount() != 0 {
		t.Fatalf("expected 0 rooms after shutdown, got %d", hub.RoomCount())
	}

	// Registering after shutdown must fail cleanly
	late := realtime.NewClient(hub, nil, "ws1", "proj1", "late-user")
	if hub.Register(late) {
		t.Fatal("expected Register after shutdown to return false")
	}
}

func TestHub_HeartbeatPingPong(t *testing.T) {
	hub := realtime.NewHub(nil)
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		hub.Run(ctx)
		close(runDone)
	}()
	defer func() {
		cancel()
		<-runDone
	}()

	conn, _, cleanup := dialTestWSClient(
		t,
		hub,
		"ws1",
		"proj1",
		"ping-user",
		realtime.WithTimeouts(200*time.Millisecond, 100*time.Millisecond),
	)
	defer cleanup()

	pingReceived := make(chan struct{}, 4)
	conn.SetPingHandler(func(appData string) error {
		select {
		case pingReceived <- struct{}{}:
		default:
		}
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(200*time.Millisecond))
	})

	// Drive client reader loop briefly so gorilla/websocket processes control Ping frames
	readErrCh := make(chan error, 1)
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				readErrCh <- err
				return
			}
		}
	}()

	select {
	case <-pingReceived:
	case err := <-readErrCh:
		t.Fatalf("client connection closed before receiving ping: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for heartbeat ping frame")
	}

	// Connection should still be registered after pong
	if hub.ClientCount("ws1", "proj1") != 1 {
		t.Fatalf("expected client to remain connected after pong, count=%d", hub.ClientCount("ws1", "proj1"))
	}
}
