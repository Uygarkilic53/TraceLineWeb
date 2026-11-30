package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/issue"
	"traceline/internal/middleware"
	"traceline/internal/project"
	"traceline/internal/realtime"
	"traceline/internal/telemetry"
	"traceline/internal/workspace"
	"traceline/routes"
)

type wipTestApp struct {
	*testSuite
	publisher *recordingSlice3bPublisher
}

func setupColumnWIPTestApp(t *testing.T) *wipTestApp {
	t.Helper()

	repo := NewUnifiedMemoryRepository()
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	wsSvc := workspace.NewService(repo)
	projSvc := project.NewService(repo)
	pub := &recordingSlice3bPublisher{}
	projSvc.SetEventPublisher(pub)
	issueSvc := issue.NewService(repo)
	telemetrySvc := telemetry.NewService(repo)

	wsCtrl := controllers.NewWorkspaceController(wsSvc)
	projCtrl := controllers.NewProjectController(projSvc)
	issueCtrl := controllers.NewIssueController(issueSvc)
	telemetryCtrl := controllers.NewTelemetryController(telemetrySvc)

	e := echo.New()
	e.Use(middleware.RequestID())
	api := e.Group("/api/v1")
	authMW := middleware.AuthMiddleware(tokenManager)
	routes.RegisterWorkspaceRoutes(api, authMW, wsSvc, wsCtrl, projCtrl, issueCtrl)
	routes.RegisterTelemetryRoutes(api, authMW, wsSvc, telemetryCtrl)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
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

	owner := createUser("usr-owner", "owner@alpha.com", "Alpha Owner")
	admin := createUser("usr-admin", "admin@alpha.com", "Alpha Admin")
	member := createUser("usr-member", "member@alpha.com", "Alpha Member")
	viewer := createUser("usr-viewer", "viewer@alpha.com", "Alpha Viewer")
	other := createUser("usr-other", "owner@beta.com", "Beta Owner")

	ownerToken, _ := tokenManager.GenerateAccessToken(owner)
	adminToken, _ := tokenManager.GenerateAccessToken(admin)
	memberToken, _ := tokenManager.GenerateAccessToken(member)
	viewerToken, _ := tokenManager.GenerateAccessToken(viewer)
	otherToken, _ := tokenManager.GenerateAccessToken(other)

	wsA, err := wsSvc.CreateWorkspace(context.Background(), owner.ID, workspace.CreateWorkspaceInput{
		Name: "Alpha Corp",
		Slug: "alpha-corp",
	})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{Email: admin.Email, Role: domain.RoleAdmin})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{Email: member.Email, Role: domain.RoleMember})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{Email: viewer.Email, Role: domain.RoleViewer})
	require.NoError(t, err)

	projA, err := projSvc.CreateProject(context.Background(), wsA.ID, owner.ID, project.CreateProjectInput{
		Name: "Alpha Core",
		Key:  "ALP",
	})
	require.NoError(t, err)
	boardA, err := projSvc.GetBoard(context.Background(), wsA.ID, projA.ID)
	require.NoError(t, err)

	wsB, err := wsSvc.CreateWorkspace(context.Background(), other.ID, workspace.CreateWorkspaceInput{
		Name: "Beta Corp",
		Slug: "beta-corp",
	})
	require.NoError(t, err)
	projB, err := projSvc.CreateProject(context.Background(), wsB.ID, other.ID, project.CreateProjectInput{
		Name: "Beta Core",
		Key:  "BET",
	})
	require.NoError(t, err)
	boardB, err := projSvc.GetBoard(context.Background(), wsB.ID, projB.ID)
	require.NoError(t, err)

	return &wipTestApp{
		publisher: pub,
		testSuite: &testSuite{
			e:            e,
			repo:         repo,
			tokenManager: tokenManager,
			ownerUser:    owner,
			adminUser:    admin,
			memberUser:   member,
			viewerUser:   viewer,
			otherWSUser:  other,
			ownerToken:   ownerToken,
			adminToken:   adminToken,
			memberToken:  memberToken,
			viewerToken:  viewerToken,
			otherWSToken: otherToken,
			wsAlpha:      wsA,
			wsBeta:       wsB,
			projAlpha:    projA,
			colAlpha:     boardA.Columns[2], // In Progress
			projBeta:     projB,
			colBeta:      boardB.Columns[2],
		},
	}
}

func TestUpdateColumnWIPLimit_RBAC(t *testing.T) {
	app := setupColumnWIPTestApp(t)
	path := fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/%s", app.projAlpha.ID, app.colAlpha.ID)

	t.Run("owner succeeds -> 200 OK, broadcasts COLUMN_UPDATED, and records activity_logs", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(`{"wip_limit": 5}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer "+app.ownerToken)
		req.Header.Set("client_mutation_id", "mut-col-hdr")
		rec := httptest.NewRecorder()
		app.e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

		var col domain.Column
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &col))
		assert.Equal(t, app.colAlpha.ID, col.ID)
		assert.Equal(t, 5, col.WipLimit)

		// Verify COLUMN_UPDATED event published with client_mutation_id from header
		events := app.publisher.list()
		require.Len(t, events, 1)
		assert.Equal(t, realtime.EventColumnUpdated, events[0].Event)
		assert.Equal(t, app.wsAlpha.ID, events[0].WorkspaceID)
		assert.Equal(t, app.projAlpha.ID, events[0].ProjectID)
		require.NotNil(t, events[0].ClientMutationID)
		assert.Equal(t, "mut-col-hdr", *events[0].ClientMutationID)

		// Verify GET /activity returns the COLUMN_WIP_UPDATED entry (entity_type = 'column')
		actRec, _ := doRequest(app.e, http.MethodGet, "/api/v1/workspaces/alpha-corp/activity?entity_type=column&action_type=COLUMN_WIP_UPDATED", app.viewerToken, nil)
		require.Equal(t, http.StatusOK, actRec.Code, "body=%s", actRec.Body.String())
		var actResp domain.WorkspaceActivityResponse
		require.NoError(t, json.Unmarshal(actRec.Body.Bytes(), &actResp))
		require.Len(t, actResp.Items, 1)
		assert.Equal(t, "column", actResp.Items[0].EntityType)
		assert.Equal(t, "COLUMN_WIP_UPDATED", actResp.Items[0].ActionType)
		require.NotNil(t, actResp.Items[0].EntityID)
		assert.Equal(t, app.colAlpha.ID, *actResp.Items[0].EntityID)
		assert.Equal(t, float64(5), actResp.Items[0].Metadata["new_wip_limit"])
	})

	t.Run("owner can reset wip_limit to 0 (unlimited) and forward X-Request-ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(`{"wip_limit": 0}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer "+app.ownerToken)
		req.Header.Set(middleware.HeaderXRequestID, "req-wip-reset")
		rec := httptest.NewRecorder()
		app.e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

		var col domain.Column
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &col))
		assert.Equal(t, 0, col.WipLimit)

		events := app.publisher.list()
		require.Len(t, events, 2)
		require.NotNil(t, events[1].ClientMutationID)
		assert.Equal(t, "req-wip-reset", *events[1].ClientMutationID)
	})

	forbiddenRoles := []struct {
		name  string
		token string
	}{
		{"admin -> 403", app.adminToken},
		{"member -> 403", app.memberToken},
		{"viewer -> 403", app.viewerToken},
		{"non-member -> 403", app.otherWSToken},
	}

	for _, tc := range forbiddenRoles {
		t.Run(tc.name, func(t *testing.T) {
			rec, env := doRequest(app.e, http.MethodPatch, path, tc.token, map[string]interface{}{
				"wip_limit": 2,
			})
			assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
			assert.Equal(t, "FORBIDDEN", env.Error.Code)
		})
	}

	t.Run("unauthenticated -> 401", func(t *testing.T) {
		rec, env := doRequest(app.e, http.MethodPatch, path, "", map[string]interface{}{
			"wip_limit": 2,
		})
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "UNAUTHORIZED", env.Error.Code)
	})
}

func TestUpdateColumnWIPLimit_ValidationAndScoping(t *testing.T) {
	app := setupColumnWIPTestApp(t)
	validPath := fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/%s", app.projAlpha.ID, app.colAlpha.ID)

	t.Run("negative wip_limit -> 400 INVALID_INPUT", func(t *testing.T) {
		rec, env := doRequest(app.e, http.MethodPatch, validPath, app.ownerToken, map[string]interface{}{
			"wip_limit": -3,
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "INVALID_INPUT", env.Error.Code)
	})

	t.Run("missing wip_limit -> 400 INVALID_INPUT", func(t *testing.T) {
		rec, env := doRequest(app.e, http.MethodPatch, validPath, app.ownerToken, map[string]interface{}{})
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "INVALID_INPUT", env.Error.Code)
	})

	t.Run("malformed JSON -> 400 INVALID_INPUT", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, validPath, bytes.NewBufferString(`{"wip_limit": "abc"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer "+app.ownerToken)
		rec := httptest.NewRecorder()
		app.e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		var env middleware.ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		assert.Equal(t, "INVALID_INPUT", env.Error.Code)
	})

	t.Run("column from wrong workspace -> 404 NOT_FOUND", func(t *testing.T) {
		crossWSPath := fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/%s", app.projBeta.ID, app.colBeta.ID)
		rec, env := doRequest(app.e, http.MethodPatch, crossWSPath, app.ownerToken, map[string]interface{}{
			"wip_limit": 2,
		})
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "NOT_FOUND", env.Error.Code)
	})

	t.Run("column belonging to alpha project queried under beta project -> 404 NOT_FOUND", func(t *testing.T) {
		wrongProjPath := fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/%s", app.projBeta.ID, app.colAlpha.ID)
		rec, env := doRequest(app.e, http.MethodPatch, wrongProjPath, app.ownerToken, map[string]interface{}{
			"wip_limit": 2,
		})
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "NOT_FOUND", env.Error.Code)
	})

	t.Run("nonexistent column -> 404 NOT_FOUND", func(t *testing.T) {
		missingColPath := fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/nonexistent-col", app.projAlpha.ID)
		rec, env := doRequest(app.e, http.MethodPatch, missingColPath, app.ownerToken, map[string]interface{}{
			"wip_limit": 2,
		})
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "NOT_FOUND", env.Error.Code)
	})
}
