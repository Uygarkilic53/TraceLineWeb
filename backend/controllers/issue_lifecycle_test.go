package controllers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/cycle"
	"traceline/internal/domain"
	"traceline/internal/issue"
	"traceline/internal/middleware"
	"traceline/internal/project"
	"traceline/internal/realtime"
	"traceline/internal/telemetry"
	"traceline/internal/workspace"
	"traceline/routes"

	"github.com/labstack/echo/v4"
)

type lifecycleTestApp struct {
	*testSuite
	publisher *recordingSlice3bPublisher
}

func setupIssueLifecycleTestApp(t *testing.T) *lifecycleTestApp {
	t.Helper()

	repo := NewUnifiedMemoryRepository()
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	wsSvc := workspace.NewService(repo)
	projSvc := project.NewService(repo)
	issueSvc := issue.NewService(repo)
	pub := &recordingSlice3bPublisher{}
	issueSvc.SetEventPublisher(pub)
	cycleSvc := cycle.NewService(repo)
	telemetrySvc := telemetry.NewService(repo)

	wsCtrl := controllers.NewWorkspaceController(wsSvc)
	projCtrl := controllers.NewProjectController(projSvc)
	issueCtrl := controllers.NewIssueController(issueSvc)
	cycleCtrl := controllers.NewCycleController(cycleSvc)
	telemetryCtrl := controllers.NewTelemetryController(telemetrySvc)

	e := echo.New()
	e.Use(middleware.RequestID())
	api := e.Group("/api/v1")
	authMW := middleware.AuthMiddleware(tokenManager)
	routes.RegisterWorkspaceRoutes(api, authMW, wsSvc, wsCtrl, projCtrl, issueCtrl)
	routes.RegisterCycleRoutes(api, authMW, wsSvc, cycleCtrl)
	routes.RegisterTelemetryRoutes(api, authMW, wsSvc, telemetryCtrl)

	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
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

	wsA, err := wsSvc.CreateWorkspace(context.Background(), owner.ID, workspace.CreateWorkspaceInput{Name: "Alpha Corp", Slug: "alpha-corp"})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{Email: admin.Email, Role: domain.RoleAdmin})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{Email: member.Email, Role: domain.RoleMember})
	require.NoError(t, err)
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{Email: viewer.Email, Role: domain.RoleViewer})
	require.NoError(t, err)

	projA, err := projSvc.CreateProject(context.Background(), wsA.ID, owner.ID, project.CreateProjectInput{Name: "Alpha Core", Key: "ALP"})
	require.NoError(t, err)
	boardA, err := projSvc.GetBoard(context.Background(), wsA.ID, projA.ID)
	require.NoError(t, err)

	wsB, err := wsSvc.CreateWorkspace(context.Background(), other.ID, workspace.CreateWorkspaceInput{Name: "Beta Corp", Slug: "beta-corp"})
	require.NoError(t, err)
	projB, err := projSvc.CreateProject(context.Background(), wsB.ID, other.ID, project.CreateProjectInput{Name: "Beta Core", Key: "BET"})
	require.NoError(t, err)
	boardB, err := projSvc.GetBoard(context.Background(), wsB.ID, projB.ID)
	require.NoError(t, err)

	return &lifecycleTestApp{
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
			colAlpha:     boardA.Columns[1], // Todo
			projBeta:     projB,
			colBeta:      boardB.Columns[1],
		},
	}
}

func TestIssueLifecycle_ArchiveRestoreDelete(t *testing.T) {
	app := setupIssueLifecycleTestApp(t)

	// Create a cycle and two issues
	cycRec, _ := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/cycles", app.projAlpha.ID), app.ownerToken, map[string]interface{}{
		"name": "Sprint 1",
	})
	require.Equal(t, http.StatusCreated, cycRec.Code)
	var cyc domain.CycleWithStats
	require.NoError(t, json.Unmarshal(cycRec.Body.Bytes(), &cyc))

	issRec, _ := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", app.projAlpha.ID), app.memberToken, map[string]interface{}{
		"title":     "Lifecycle Task",
		"column_id": app.colAlpha.ID,
		"cycle_id":  cyc.ID,
		"priority":  "high",
	})
	require.Equal(t, http.StatusCreated, issRec.Code)
	var iss domain.IssueDetail
	require.NoError(t, json.Unmarshal(issRec.Body.Bytes(), &iss))

	// Create Beta issue for cross-tenant test
	betaRec, _ := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/beta-corp/projects/%s/issues", app.projBeta.ID), app.otherWSToken, map[string]interface{}{
		"title":     "Beta Task",
		"column_id": app.colBeta.ID,
	})
	require.Equal(t, http.StatusCreated, betaRec.Code)
	var betaIss domain.IssueDetail
	require.NoError(t, json.Unmarshal(betaRec.Body.Bytes(), &betaIss))

	// Viewer cannot archive
	rec, env := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/archive", iss.ID), app.viewerToken, map[string]interface{}{
		"version": iss.Version,
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "FORBIDDEN", env.Error.Code)

	// Stale version on archive -> 409 VERSION_CONFLICT
	rec, env = doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/archive", iss.ID), app.memberToken, map[string]interface{}{
		"version": iss.Version + 10,
	})
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "VERSION_CONFLICT", env.Error.Code)

	// Member archives issue -> 200 OK
	rec, _ = doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/archive", iss.ID), app.memberToken, map[string]interface{}{
		"version":            iss.Version,
		"client_mutation_id": "mut-arch-1",
	})
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	var archived domain.IssueDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &archived))
	require.NotNil(t, archived.ArchivedAt)
	assert.Equal(t, iss.Version+1, archived.Version)

	// Verify ISSUE_ARCHIVED WS event published
	evts := app.publisher.list()
	require.NotEmpty(t, evts)
	assert.Equal(t, realtime.EventIssueArchived, evts[len(evts)-1].Event)

	// Verify archived issue excluded from board, cycle, and telemetry
	boardRec, _ := doRequest(app.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/board", app.projAlpha.ID), app.viewerToken, nil)
	require.Equal(t, http.StatusOK, boardRec.Code)
	var board domain.BoardResponse
	require.NoError(t, json.Unmarshal(boardRec.Body.Bytes(), &board))
	assert.Empty(t, board.Issues)

	cycDetailRec, _ := doRequest(app.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/cycles/%s", cyc.ID), app.viewerToken, nil)
	require.Equal(t, http.StatusOK, cycDetailRec.Code)
	var cycDetail domain.CycleDetailResponse
	require.NoError(t, json.Unmarshal(cycDetailRec.Body.Bytes(), &cycDetail))
	assert.Equal(t, 0, cycDetail.Cycle.Stats.TotalIssues)
	assert.Empty(t, cycDetail.Issues)

	telRec, _ := doRequest(app.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/telemetry", app.projAlpha.ID), app.viewerToken, nil)
	require.Equal(t, http.StatusOK, telRec.Code)
	var tel domain.ProjectTelemetryResponse
	require.NoError(t, json.Unmarshal(telRec.Body.Bytes(), &tel))
	assert.Equal(t, 0, tel.TotalIssues)

	// Verify GET /projects/:projectId/issues/archived lists it
	archListRec, _ := doRequest(app.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues/archived", app.projAlpha.ID), app.viewerToken, nil)
	require.Equal(t, http.StatusOK, archListRec.Code)
	var archList []domain.IssueDetail
	require.NoError(t, json.Unmarshal(archListRec.Body.Bytes(), &archList))
	require.Len(t, archList, 1)
	assert.Equal(t, iss.ID, archList[0].ID)

	// Set WIP limit = 1 on colAlpha and create another active issue to test WIP enforcement on restore
	wipRec, _ := doRequest(app.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/%s", app.projAlpha.ID, app.colAlpha.ID), app.ownerToken, map[string]interface{}{
		"wip_limit": 1,
	})
	require.Equal(t, http.StatusOK, wipRec.Code)

	blockerRec, _ := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", app.projAlpha.ID), app.memberToken, map[string]interface{}{
		"title":     "Blocker Active Task",
		"column_id": app.colAlpha.ID,
	})
	require.Equal(t, http.StatusCreated, blockerRec.Code)

	// Restore fails with 422 WIP_LIMIT_EXCEEDED while column is at capacity
	restFailRec, restFailEnv := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/restore", iss.ID), app.memberToken, map[string]interface{}{
		"version": archived.Version,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, restFailRec.Code)
	assert.Equal(t, "WIP_LIMIT_EXCEEDED", restFailEnv.Error.Code)

	// Clear WIP limit and test OCC 409 then successful restore
	_, _ = doRequest(app.e, http.MethodPatch, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/columns/%s", app.projAlpha.ID, app.colAlpha.ID), app.ownerToken, map[string]interface{}{
		"wip_limit": 0,
	})

	occRec, occEnv := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/restore", iss.ID), app.memberToken, map[string]interface{}{
		"version": 99,
	})
	assert.Equal(t, http.StatusConflict, occRec.Code)
	assert.Equal(t, "VERSION_CONFLICT", occEnv.Error.Code)

	restRec, _ := doRequest(app.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s/restore", iss.ID), app.memberToken, map[string]interface{}{
		"version":            archived.Version,
		"client_mutation_id": "mut-rest-1",
	})
	require.Equal(t, http.StatusOK, restRec.Code, "body=%s", restRec.Body.String())
	var restored domain.IssueDetail
	require.NoError(t, json.Unmarshal(restRec.Body.Bytes(), &restored))
	assert.Nil(t, restored.ArchivedAt)

	// Cross-tenant archive/delete returns 404
	crossRec, crossEnv := doRequest(app.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", betaIss.ID), app.ownerToken, nil)
	assert.Equal(t, http.StatusNotFound, crossRec.Code)
	assert.Equal(t, "NOT_FOUND", crossEnv.Error.Code)

	// Hard delete RBAC: member & viewer -> 403
	delMemRec, delMemEnv := doRequest(app.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), app.memberToken, nil)
	assert.Equal(t, http.StatusForbidden, delMemRec.Code)
	assert.Equal(t, "FORBIDDEN", delMemEnv.Error.Code)

	delViewRec, _ := doRequest(app.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), app.viewerToken, nil)
	assert.Equal(t, http.StatusForbidden, delViewRec.Code)

	// Admin hard deletes issue -> 200 OK, WS event ISSUE_DELETED, and audit log preserved
	delAdminRec, _ := doRequest(app.e, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s?client_mutation_id=mut-del-1", iss.ID), app.adminToken, nil)
	require.Equal(t, http.StatusOK, delAdminRec.Code, "body=%s", delAdminRec.Body.String())

	evts = app.publisher.list()
	assert.Equal(t, realtime.EventIssueDeleted, evts[len(evts)-1].Event)

	// Issue is gone
	getGoneRec, _ := doRequest(app.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss.ID), app.ownerToken, nil)
	assert.Equal(t, http.StatusNotFound, getGoneRec.Code)

	// Audit log survived with ISSUE_DELETED and issue_id == nil
	actRec, _ := doRequest(app.e, http.MethodGet, "/api/v1/workspaces/alpha-corp/activity?action_type=ISSUE_DELETED", app.viewerToken, nil)
	require.Equal(t, http.StatusOK, actRec.Code)
	var actResp domain.WorkspaceActivityResponse
	require.NoError(t, json.Unmarshal(actRec.Body.Bytes(), &actResp))
	require.Len(t, actResp.Items, 1)
	assert.Nil(t, actResp.Items[0].IssueID)
	assert.Equal(t, "issue", actResp.Items[0].EntityType)
	assert.Equal(t, iss.Key, actResp.Items[0].Metadata["key"])
}
