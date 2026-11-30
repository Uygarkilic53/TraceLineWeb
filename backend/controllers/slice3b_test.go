package controllers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/issue"
	"traceline/internal/middleware"
	"traceline/internal/project"
	"traceline/internal/realtime"
	"traceline/internal/workspace"
	"traceline/routes"
)

type slice3bTicketEntry struct {
	value     string
	expiresAt time.Time
}

type mockSlice3bRedisClient struct {
	mu      sync.Mutex
	entries map[string]slice3bTicketEntry
	now     func() time.Time
}

func newMockSlice3bRedisClient(now func() time.Time) *mockSlice3bRedisClient {
	return &mockSlice3bRedisClient{
		entries: make(map[string]slice3bTicketEntry),
		now:     now,
	}
}

func (m *mockSlice3bRedisClient) Set(_ context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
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
	m.entries[key] = slice3bTicketEntry{
		value:     strVal,
		expiresAt: m.now().Add(expiration),
	}
	m.mu.Unlock()
	return redis.NewStatusResult("OK", nil)
}

func (m *mockSlice3bRedisClient) GetDel(_ context.Context, key string) *redis.StringCmd {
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

type slice3bTestApp struct {
	*testSuite
	hub         *realtime.Hub
	redisMock   *mockSlice3bRedisClient
	ticketStore *realtime.RedisTicketStore
	publisher   *recordingSlice3bPublisher
	clock       time.Time
}

type recordingSlice3bPublisher struct {
	mu     sync.Mutex
	events []realtime.Event
}

func (p *recordingSlice3bPublisher) Publish(_ context.Context, evt realtime.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, evt)
	return nil
}

func (p *recordingSlice3bPublisher) list() []realtime.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]realtime.Event, len(p.events))
	copy(out, p.events)
	return out
}

func setupSlice3BTestApp(t *testing.T, withTicketStore bool) *slice3bTestApp {
	t.Helper()

	repo := NewUnifiedMemoryRepository()
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	wsSvc := workspace.NewService(repo)
	projSvc := project.NewService(repo)
	issueSvc := issue.NewService(repo)
	pub := &recordingSlice3bPublisher{}
	issueSvc.SetEventPublisher(pub)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	app := &slice3bTestApp{
		testSuite: &testSuite{
			repo:         repo,
			tokenManager: tokenManager,
		},
		clock:     now,
		publisher: pub,
	}
	app.redisMock = newMockSlice3bRedisClient(func() time.Time { return app.clock })
	app.hub = realtime.NewHub(nil)

	var ticketStore realtime.TicketStore
	if withTicketStore {
		app.ticketStore = realtime.NewRedisTicketStore(app.redisMock)
		ticketStore = app.ticketStore
	}

	wsCtrl := controllers.NewWorkspaceController(wsSvc)
	projCtrl := controllers.NewProjectController(projSvc)
	issueCtrl := controllers.NewIssueController(issueSvc)
	rtCtrl := controllers.NewRealtimeController(
		ticketStore,
		app.hub,
		projSvc,
		[]string{"http://localhost:5173", "http://127.0.0.1:5173"},
	)

	e := echo.New()
	e.Use(middleware.RequestID())
	api := e.Group("/api/v1")
	authMW := middleware.AuthMiddleware(tokenManager)
	routes.RegisterWorkspaceRoutes(api, authMW, wsSvc, wsCtrl, projCtrl, issueCtrl)
	routes.RegisterRealtimeRoutes(api, authMW, wsSvc, rtCtrl)
	app.e = e

	createUser := func(id, email, name string) *domain.User {
		u := &domain.User{
			ID:           id,
			Email:        email,
			PasswordHash: "hash",
			FullName:     name,
			AuthProvider: "local",
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		repo.SetUser(u)
		return u
	}

	app.ownerUser = createUser("usr-owner", "owner@alpha.com", "Alpha Owner")
	app.adminUser = createUser("usr-admin", "admin@alpha.com", "Alpha Admin")
	app.memberUser = createUser("usr-member", "member@alpha.com", "Alpha Member")
	app.viewerUser = createUser("usr-viewer", "viewer@alpha.com", "Alpha Viewer")
	app.otherWSUser = createUser("usr-other", "owner@beta.com", "Beta Owner")

	app.ownerToken, _ = tokenManager.GenerateAccessToken(app.ownerUser)
	app.adminToken, _ = tokenManager.GenerateAccessToken(app.adminUser)
	app.memberToken, _ = tokenManager.GenerateAccessToken(app.memberUser)
	app.viewerToken, _ = tokenManager.GenerateAccessToken(app.viewerUser)
	app.otherWSToken, _ = tokenManager.GenerateAccessToken(app.otherWSUser)

	wsA, err := wsSvc.CreateWorkspace(context.Background(), app.ownerUser.ID, workspace.CreateWorkspaceInput{
		Name: "Alpha Corp",
		Slug: "alpha-corp",
	})
	require.NoError(t, err)
	app.wsAlpha = wsA

	_, err = wsSvc.AddMember(context.Background(), wsA.ID, app.ownerUser.ID, workspace.AddMemberInput{Email: app.adminUser.Email, Role: domain.RoleAdmin})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, app.ownerUser.ID, workspace.AddMemberInput{Email: app.memberUser.Email, Role: domain.RoleMember})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, app.ownerUser.ID, workspace.AddMemberInput{Email: app.viewerUser.Email, Role: domain.RoleViewer})
	require.NoError(t, err)

	projA, err := projSvc.CreateProject(context.Background(), wsA.ID, app.ownerUser.ID, project.CreateProjectInput{
		Name: "Alpha Core",
		Key:  "ALP",
	})
	require.NoError(t, err)
	app.projAlpha = projA
	boardA, err := projSvc.GetBoard(context.Background(), wsA.ID, projA.ID)
	require.NoError(t, err)
	app.colAlpha = boardA.Columns[0]

	wsB, err := wsSvc.CreateWorkspace(context.Background(), app.otherWSUser.ID, workspace.CreateWorkspaceInput{
		Name: "Beta Corp",
		Slug: "beta-corp",
	})
	require.NoError(t, err)
	app.wsBeta = wsB
	projB, err := projSvc.CreateProject(context.Background(), wsB.ID, app.otherWSUser.ID, project.CreateProjectInput{
		Name: "Beta Core",
		Key:  "BET",
	})
	require.NoError(t, err)
	app.projBeta = projB
	boardB, err := projSvc.GetBoard(context.Background(), wsB.ID, projB.ID)
	require.NoError(t, err)
	app.colBeta = boardB.Columns[0]

	return app
}

func TestSlice3B_IssueWsTicket_HTTP(t *testing.T) {
	app := setupSlice3BTestApp(t, true)

	tests := []struct {
		name           string
		path           string
		token          string
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "owner issues ticket -> 201",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projAlpha.ID + "/ws-ticket",
			token:          app.ownerToken,
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "admin issues ticket -> 201",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projAlpha.ID + "/ws-ticket",
			token:          app.adminToken,
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "member issues ticket -> 201",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projAlpha.ID + "/ws-ticket",
			token:          app.memberToken,
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "viewer issues ticket -> 201",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projAlpha.ID + "/ws-ticket",
			token:          app.viewerToken,
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "project from another workspace -> 404 NOT_FOUND",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projBeta.ID + "/ws-ticket",
			token:          app.ownerToken,
			expectedStatus: http.StatusNotFound,
			expectedCode:   "NOT_FOUND",
		},
		{
			name:           "nonexistent project -> 404 NOT_FOUND",
			path:           "/api/v1/workspaces/alpha-corp/projects/nonexistent-project/ws-ticket",
			token:          app.ownerToken,
			expectedStatus: http.StatusNotFound,
			expectedCode:   "NOT_FOUND",
		},
		{
			name:           "non-member of workspace -> 403 FORBIDDEN",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projAlpha.ID + "/ws-ticket",
			token:          app.otherWSToken,
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "unauthenticated -> 401 UNAUTHORIZED",
			path:           "/api/v1/workspaces/alpha-corp/projects/" + app.projAlpha.ID + "/ws-ticket",
			token:          "",
			expectedStatus: http.StatusUnauthorized,
			expectedCode:   "UNAUTHORIZED",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, env := doRequest(app.e, http.MethodPost, tc.path, tc.token, nil)
			assert.Equal(t, tc.expectedStatus, rec.Code, "body=%s", rec.Body.String())
			if tc.expectedCode != "" {
				assert.Equal(t, tc.expectedCode, env.Error.Code)
			}
			if tc.expectedStatus == http.StatusCreated {
				var resp controllers.IssueWsTicketResponse
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
				assert.NotEmpty(t, resp.Ticket)
				assert.Equal(t, 30, resp.ExpiresInSeconds)
			}
		})
	}

	t.Run("nil ticket store returns 503 SERVICE_UNAVAILABLE", func(t *testing.T) {
		noRedisApp := setupSlice3BTestApp(t, false)
		rec, env := doRequest(noRedisApp.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/projects/"+noRedisApp.projAlpha.ID+"/ws-ticket", noRedisApp.ownerToken, nil)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Equal(t, "SERVICE_UNAVAILABLE", env.Error.Code)
	})
}

func TestSlice3B_ConnectWebSocket_HTTP(t *testing.T) {
	app := setupSlice3BTestApp(t, true)

	hubCtx, hubCancel := context.WithCancel(context.Background())
	hubDone := make(chan struct{})
	go func() {
		app.hub.Run(hubCtx)
		close(hubDone)
	}()

	srv := httptest.NewServer(app.e)
	defer func() {
		hubCancel()
		<-hubDone
		srv.Close()
	}()

	issueTicket := func(token, slug, projID string) string {
		rec, _ := doRequest(app.e, http.MethodPost, "/api/v1/workspaces/"+slug+"/projects/"+projID+"/ws-ticket", token, nil)
		require.Equal(t, http.StatusCreated, rec.Code)
		var resp controllers.IssueWsTicketResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		return resp.Ticket
	}

	wsBaseURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws"

	t.Run("valid ticket upgrades, receives room broadcast, and replay fails with 401", func(t *testing.T) {
		ticket := issueTicket(app.viewerToken, "alpha-corp", app.projAlpha.ID)

		headers := http.Header{}
		headers.Set("Origin", "http://localhost:5173")

		conn, resp, err := websocket.DefaultDialer.Dial(wsBaseURL+"?ticket="+ticket, headers)
		require.NoError(t, err)
		require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
		defer func() { _ = conn.Close() }()

		// Broadcast to Alpha room -> client receives it
		payload := `{"event":"ISSUE_CREATED","workspace_id":"` + app.wsAlpha.ID + `","project_id":"` + app.projAlpha.ID + `"}`
		app.hub.BroadcastToRoom(app.wsAlpha.ID, app.projAlpha.ID, []byte(payload))

		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := conn.ReadMessage()
		require.NoError(t, err)
		assert.Equal(t, payload, string(msg))

		// Replay same ticket -> 401 INVALID_TOKEN
		replayReq, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/ws?ticket="+ticket, nil)
		require.NoError(t, err)
		replayReq.Header.Set("Origin", "http://localhost:5173")
		replayResp, err := http.DefaultClient.Do(replayReq)
		require.NoError(t, err)
		defer func() { _ = replayResp.Body.Close() }()
		assert.Equal(t, http.StatusUnauthorized, replayResp.StatusCode)

		var env middleware.ErrorEnvelope
		require.NoError(t, json.NewDecoder(replayResp.Body).Decode(&env))
		assert.Equal(t, "INVALID_TOKEN", env.Error.Code)
	})

	t.Run("unknown, expired, and disallowed-origin requests return expected 401/403", func(t *testing.T) {
		expiredTicket := issueTicket(app.ownerToken, "alpha-corp", app.projAlpha.ID)
		app.clock = app.clock.Add(31 * time.Second)

		// Issue validTicket after advancing clock so only expiredTicket is expired
		validTicket := issueTicket(app.ownerToken, "alpha-corp", app.projAlpha.ID)

		tests := []struct {
			name           string
			query          string
			origin         string
			expectedStatus int
			expectedCode   string
		}{
			{
				name:           "missing ticket -> 401",
				query:          "",
				origin:         "http://localhost:5173",
				expectedStatus: http.StatusUnauthorized,
				expectedCode:   "INVALID_TOKEN",
			},
			{
				name:           "unknown ticket -> 401",
				query:          "?ticket=unknown-ticket-value",
				origin:         "http://localhost:5173",
				expectedStatus: http.StatusUnauthorized,
				expectedCode:   "INVALID_TOKEN",
			},
			{
				name:           "expired ticket -> 401",
				query:          "?ticket=" + expiredTicket,
				origin:         "http://localhost:5173",
				expectedStatus: http.StatusUnauthorized,
				expectedCode:   "INVALID_TOKEN",
			},
			{
				name:           "disallowed origin -> 403",
				query:          "?ticket=" + validTicket,
				origin:         "https://evil.example.com",
				expectedStatus: http.StatusForbidden,
				expectedCode:   "FORBIDDEN",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/ws"+tc.query, nil)
				require.NoError(t, err)
				if tc.origin != "" {
					req.Header.Set("Origin", tc.origin)
				}
				resp, err := http.DefaultClient.Do(req)
				require.NoError(t, err)
				defer func() { _ = resp.Body.Close() }()

				assert.Equal(t, tc.expectedStatus, resp.StatusCode)
				var env middleware.ErrorEnvelope
				require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
				assert.Equal(t, tc.expectedCode, env.Error.Code)
			})
		}

		// Verify validTicket was NOT consumed by the rejected origin attempt
		headers := http.Header{}
		headers.Set("Origin", "http://localhost:5173")
		conn, resp, err := websocket.DefaultDialer.Dial(wsBaseURL+"?ticket="+validTicket, headers)
		require.NoError(t, err)
		assert.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
		_ = conn.Close()
	})
}

func TestSlice3B_IssueMutationsForwardClientMutationID(t *testing.T) {
	app := setupSlice3BTestApp(t, true)

	// Create issue with client_mutation_id
	rec, _ := doRequest(app.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/projects/"+app.projAlpha.ID+"/issues", app.memberToken, map[string]interface{}{
		"title":              "WS Mutation Card",
		"column_id":          app.colAlpha.ID,
		"priority":           "high",
		"client_mutation_id": "mut-http-create",
	})
	require.Equal(t, http.StatusCreated, rec.Code)

	var created domain.IssueDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	// Update issue with camelCase clientMutationId
	rec, _ = doRequest(app.e, http.MethodPatch, "/api/v1/workspaces/alpha-corp/issues/"+created.ID, app.memberToken, map[string]interface{}{
		"title":            "WS Mutation Card Updated",
		"version":          created.Version,
		"clientMutationId": "mut-http-update",
	})
	require.Equal(t, http.StatusOK, rec.Code)

	events := app.publisher.list()
	require.Len(t, events, 2)
	assert.Equal(t, realtime.EventIssueCreated, events[0].Event)
	require.NotNil(t, events[0].ClientMutationID)
	assert.Equal(t, "mut-http-create", *events[0].ClientMutationID)

	assert.Equal(t, realtime.EventIssueUpdated, events[1].Event)
	require.NotNil(t, events[1].ClientMutationID)
	assert.Equal(t, "mut-http-update", *events[1].ClientMutationID)
}
