package controllers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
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

type settingsEventRecorder struct {
	events []realtime.Event
}

func (r *settingsEventRecorder) Publish(ctx context.Context, evt realtime.Event) error {
	r.events = append(r.events, evt)
	return nil
}

func setupSettingsTestEnv(t *testing.T) (*echo.Echo, *UnifiedMemoryRepository, *issue.Service, *settingsEventRecorder, map[string]string) {
	t.Helper()
	repo := NewUnifiedMemoryRepository()
	pub := &settingsEventRecorder{}
	tm := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	wsSvc := workspace.NewService(repo)
	projSvc := project.NewService(repo)
	projSvc.SetEventPublisher(pub)
	issueSvc := issue.NewService(repo)
	issueSvc.SetEventPublisher(pub)

	wsCtrl := controllers.NewWorkspaceController(wsSvc)
	projCtrl := controllers.NewProjectController(projSvc)
	issueCtrl := controllers.NewIssueController(issueSvc)

	e := echo.New()
	e.Use(middleware.RequestID())
	api := e.Group("/api/v1")
	routes.RegisterWorkspaceRoutes(api, middleware.AuthMiddleware(tm), wsSvc, wsCtrl, projCtrl, issueCtrl)

	users := []*domain.User{
		{ID: "u-owner", Email: "owner@acme.com", FullName: "Owner", CreatedAt: time.Now(), UpdatedAt: time.Now()},
		{ID: "u-admin", Email: "admin@acme.com", FullName: "Admin", CreatedAt: time.Now(), UpdatedAt: time.Now()},
		{ID: "u-member", Email: "member@acme.com", FullName: "Member", CreatedAt: time.Now(), UpdatedAt: time.Now()},
	}
	tokens := make(map[string]string)
	for _, u := range users {
		repo.SetUser(u)
		tok, err := tm.GenerateAccessToken(u)
		if err != nil {
			t.Fatalf("token gen error: %v", err)
		}
		tokens[u.ID] = tok
	}

	ws := &domain.Workspace{ID: "ws-1", Name: "Acme", Slug: "acme", OwnerID: "u-owner", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	_ = repo.CreateWorkspace(context.Background(), ws, &domain.WorkspaceMember{WorkspaceID: "ws-1", UserID: "u-owner", Role: domain.RoleOwner, JoinedAt: time.Now()}, nil)
	_ = repo.AddMember(context.Background(), &domain.WorkspaceMember{WorkspaceID: "ws-1", UserID: "u-admin", Role: domain.RoleAdmin, JoinedAt: time.Now()}, nil)
	_ = repo.AddMember(context.Background(), &domain.WorkspaceMember{WorkspaceID: "ws-1", UserID: "u-member", Role: domain.RoleMember, JoinedAt: time.Now()}, nil)

	p := &domain.Project{ID: "proj-1", WorkspaceID: "ws-1", Name: "Core", Key: "ENG", AccentColor: "#4F46E5", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	cols := []*domain.Column{
		{ID: "col-1", WorkspaceID: "ws-1", ProjectID: "proj-1", Name: "Backlog", Category: "backlog", Position: 1000, WipLimit: 0, CreatedAt: time.Now(), UpdatedAt: time.Now()},
		{ID: "col-2", WorkspaceID: "ws-1", ProjectID: "proj-1", Name: "Todo", Category: "unstarted", Position: 2000, WipLimit: 0, CreatedAt: time.Now(), UpdatedAt: time.Now()},
	}
	_ = repo.CreateProjectWithColumns(context.Background(), p, cols, nil)

	return e, repo, issueSvc, pub, tokens
}

func TestWorkspaceSettings_UpdateLeaveDelete(t *testing.T) {
	e, _, _, _, tokens := setupSettingsTestEnv(t)

	// 1. Member cannot PATCH workspace (403)
	mReq := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme", strings.NewReader(`{"name":"Hacked"}`))
	mReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	mReq.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-member"])
	mRec := httptest.NewRecorder()
	e.ServeHTTP(mRec, mReq)
	if mRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member PATCH workspace, got %d", mRec.Code)
	}

	// 2. Admin can PATCH workspace name + logo_url, then clear logo_url with null
	aReq := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme", strings.NewReader(`{"name":"Acme Labs","logo_url":"https://example.com/logo.png"}`))
	aReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	aReq.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	aRec := httptest.NewRecorder()
	e.ServeHTTP(aRec, aReq)
	if aRec.Code != http.StatusOK {
		t.Fatalf("expected 200 admin PATCH workspace, got %d: %s", aRec.Code, aRec.Body.String())
	}
	var updatedWS domain.Workspace
	_ = json.Unmarshal(aRec.Body.Bytes(), &updatedWS)
	if updatedWS.Name != "Acme Labs" || updatedWS.LogoURL == nil || *updatedWS.LogoURL != "https://example.com/logo.png" {
		t.Fatalf("unexpected updated workspace: %+v", updatedWS)
	}

	clrReq := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme", strings.NewReader(`{"logo_url":null}`))
	clrReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	clrReq.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-owner"])
	clrRec := httptest.NewRecorder()
	e.ServeHTTP(clrRec, clrReq)
	if clrRec.Code != http.StatusOK {
		t.Fatalf("expected 200 clearing logo_url, got %d", clrRec.Code)
	}
	_ = json.Unmarshal(clrRec.Body.Bytes(), &updatedWS)
	if updatedWS.LogoURL != nil {
		t.Fatalf("expected logo_url cleared to nil, got %v", *updatedWS.LogoURL)
	}

	// 3. Sole owner cannot leave workspace (400 LAST_OWNER_REQUIRED), member can leave (204)
	ownerLeave := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme/members/me", nil)
	ownerLeave.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-owner"])
	ownerLeaveRec := httptest.NewRecorder()
	e.ServeHTTP(ownerLeaveRec, ownerLeave)
	if ownerLeaveRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when sole owner leaves, got %d: %s", ownerLeaveRec.Code, ownerLeaveRec.Body.String())
	}

	memberLeave := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme/members/me", nil)
	memberLeave.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-member"])
	memberLeaveRec := httptest.NewRecorder()
	e.ServeHTTP(memberLeaveRec, memberLeave)
	if memberLeaveRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 when member leaves, got %d: %s", memberLeaveRec.Code, memberLeaveRec.Body.String())
	}

	// 4. Delete workspace: admin forbidden (403), wrong slug (400), owner valid (204)
	adminDel := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme", strings.NewReader(`{"confirm_slug":"acme"}`))
	adminDel.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	adminDel.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	adminDelRec := httptest.NewRecorder()
	e.ServeHTTP(adminDelRec, adminDel)
	if adminDelRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 admin delete workspace, got %d", adminDelRec.Code)
	}

	badSlugDel := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme", strings.NewReader(`{"confirm_slug":"wrong"}`))
	badSlugDel.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	badSlugDel.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-owner"])
	badSlugDelRec := httptest.NewRecorder()
	e.ServeHTTP(badSlugDelRec, badSlugDel)
	if badSlugDelRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 slug mismatch, got %d", badSlugDelRec.Code)
	}

	okDel := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme", strings.NewReader(`{"confirm_slug":"acme"}`))
	okDel.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	okDel.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-owner"])
	okDelRec := httptest.NewRecorder()
	e.ServeHTTP(okDelRec, okDel)
	if okDelRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 owner delete workspace, got %d: %s", okDelRec.Code, okDelRec.Body.String())
	}
}

func TestProjectAndColumnsSettings(t *testing.T) {
	e, _, issueSvc, pub, tokens := setupSettingsTestEnv(t)

	// 1. Admin creates a new column
	createCol := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/acme/projects/proj-1/columns", strings.NewReader(`{"name":"In Review","category":"started"}`))
	createCol.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	createCol.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	createRec := httptest.NewRecorder()
	e.ServeHTTP(createRec, createCol)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create column, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var newCol domain.Column
	_ = json.Unmarshal(createRec.Body.Bytes(), &newCol)
	if newCol.Position != 3000 {
		t.Fatalf("expected auto position 3000, got %v", newCol.Position)
	}

	// 2. Admin can rename/reorder column, but cannot set wip_limit (403)
	adminRename := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme/projects/proj-1/columns/"+newCol.ID, strings.NewReader(`{"name":"Code Review","position":1500}`))
	adminRename.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	adminRename.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	adminRenameRec := httptest.NewRecorder()
	e.ServeHTTP(adminRenameRec, adminRename)
	if adminRenameRec.Code != http.StatusOK {
		t.Fatalf("expected 200 admin rename/reorder column, got %d: %s", adminRenameRec.Code, adminRenameRec.Body.String())
	}

	adminWip := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme/projects/proj-1/columns/"+newCol.ID, strings.NewReader(`{"wip_limit":3}`))
	adminWip.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	adminWip.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	adminWipRec := httptest.NewRecorder()
	e.ServeHTTP(adminWipRec, adminWip)
	if adminWipRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 admin changing wip_limit, got %d", adminWipRec.Code)
	}

	// Owner sets wip_limit (200)
	ownerWip := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme/projects/proj-1/columns/"+newCol.ID, strings.NewReader(`{"wip_limit":3}`))
	ownerWip.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	ownerWip.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-owner"])
	ownerWipRec := httptest.NewRecorder()
	e.ServeHTTP(ownerWipRec, ownerWip)
	if ownerWipRec.Code != http.StatusOK {
		t.Fatalf("expected 200 owner changing wip_limit, got %d", ownerWipRec.Code)
	}

	// 3. Delete column blocked if an archived issue sits inside it (422 COLUMN_NOT_EMPTY)
	createdIss, err := issueSvc.CreateIssue(context.Background(), "ws-1", "proj-1", "u-owner", issue.CreateIssueInput{
		ColumnID: newCol.ID,
		Title:    "Archived blocker",
		Priority: "none",
	})
	if err != nil {
		t.Fatalf("failed to create blocker issue: %v", err)
	}
	if _, err := issueSvc.ArchiveIssue(context.Background(), "ws-1", "u-owner", createdIss.ID, issue.ArchiveIssueInput{
		Version: createdIss.Version,
	}); err != nil {
		t.Fatalf("failed to archive blocker issue: %v", err)
	}

	delNonEmpty := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme/projects/proj-1/columns/"+newCol.ID, nil)
	delNonEmpty.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	delNonEmptyRec := httptest.NewRecorder()
	e.ServeHTTP(delNonEmptyRec, delNonEmpty)
	if delNonEmptyRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 COLUMN_NOT_EMPTY, got %d: %s", delNonEmptyRec.Code, delNonEmptyRec.Body.String())
	}

	// Delete empty column col-2 -> 204 + COLUMN_DELETED event
	delEmpty := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme/projects/proj-1/columns/col-2", nil)
	delEmpty.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	delEmptyRec := httptest.NewRecorder()
	e.ServeHTTP(delEmptyRec, delEmpty)
	if delEmptyRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 delete empty column, got %d: %s", delEmptyRec.Code, delEmptyRec.Body.String())
	}

	foundDeletedEvt := false
	for _, evt := range pub.events {
		if evt.Event == realtime.EventColumnDeleted {
			foundDeletedEvt = true
			break
		}
	}
	if !foundDeletedEvt {
		t.Fatalf("expected COLUMN_DELETED realtime event broadcast")
	}

	// 4. Update & Delete Project
	updProj := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/acme/projects/proj-1", strings.NewReader(`{"name":"Platform Core","description":"Main platform"}`))
	updProj.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	updProj.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-admin"])
	updProjRec := httptest.NewRecorder()
	e.ServeHTTP(updProjRec, updProj)
	if updProjRec.Code != http.StatusOK {
		t.Fatalf("expected 200 update project, got %d: %s", updProjRec.Code, updProjRec.Body.String())
	}

	delProj := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/acme/projects/proj-1", nil)
	delProj.Header.Set(echo.HeaderAuthorization, "Bearer "+tokens["u-owner"])
	delProjRec := httptest.NewRecorder()
	e.ServeHTTP(delProjRec, delProj)
	if delProjRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 delete project, got %d: %s", delProjRec.Code, delProjRec.Body.String())
	}
}
