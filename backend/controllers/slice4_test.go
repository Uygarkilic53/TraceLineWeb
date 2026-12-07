package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/cycle"
	"traceline/internal/domain"
	"traceline/internal/middleware"
	"traceline/internal/telemetry"
	"traceline/internal/workspace"
	"traceline/routes"
)

// --- cycle.Repository implementation on UnifiedMemoryRepository ---

func (u *UnifiedMemoryRepository) CheckProjectExists(ctx context.Context, workspaceID, projectID string) (bool, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()
	p, ok := u.projects[projectID]
	return ok && p.WorkspaceID == workspaceID, nil
}

func (u *UnifiedMemoryRepository) computeCycleStatsLocked(workspaceID, cycleID string) domain.CycleStats {
	var stats domain.CycleStats
	for _, iss := range u.issues {
		if iss.WorkspaceID != workspaceID || iss.CycleID == nil || *iss.CycleID != cycleID || iss.ArchivedAt != nil {
			continue
		}
		stats.TotalIssues++
		pts := 0
		if iss.EstimatePoints != nil {
			pts = *iss.EstimatePoints
		}
		stats.TotalPoints += pts
		cat := iss.ColumnCategory
		if cat == "" {
			if col, ok := u.columns[iss.ColumnID]; ok {
				cat = col.Category
			}
		}
		switch cat {
		case "completed":
			stats.CompletedIssues++
			stats.CompletedPoints += pts
		case "started":
			stats.StartedIssues++
		case "unstarted":
			stats.UnstartedIssues++
		case "backlog":
			stats.BacklogIssues++
		case "canceled":
			stats.CanceledIssues++
		}
	}
	if stats.TotalIssues > 0 {
		stats.CompletionRate = math.Round((float64(stats.CompletedIssues)/float64(stats.TotalIssues))*1000) / 10
	}
	return stats
}

func toUnifiedCycleWithStats(c *domain.Cycle, stats domain.CycleStats) *domain.CycleWithStats {
	return &domain.CycleWithStats{
		ID:          c.ID,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		Name:        c.Name,
		StartDate:   c.StartDate,
		EndDate:     c.EndDate,
		Status:      c.Status,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
		Stats:       stats,
	}
}

func (u *UnifiedMemoryRepository) ListCycles(ctx context.Context, workspaceID, projectID string, statusFilter *string) ([]*domain.CycleWithStats, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	p, ok := u.projects[projectID]
	if !ok || p.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}

	out := make([]*domain.CycleWithStats, 0)
	for _, c := range u.cycles {
		if c.WorkspaceID != workspaceID || c.ProjectID != projectID {
			continue
		}
		if statusFilter != nil && c.Status != *statusFilter {
			continue
		}
		out = append(out, toUnifiedCycleWithStats(c, u.computeCycleStatsLocked(workspaceID, c.ID)))
	}
	return out, nil
}

func (u *UnifiedMemoryRepository) GetCycleWithIssues(ctx context.Context, workspaceID, cycleID string) (*domain.CycleWithStats, []*domain.IssueDetail, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	c, ok := u.cycles[cycleID]
	if !ok || c.WorkspaceID != workspaceID {
		return nil, nil, domain.ErrNotFound
	}
	issues := make([]*domain.IssueDetail, 0)
	for _, iss := range u.issues {
		if iss.WorkspaceID == workspaceID && iss.CycleID != nil && *iss.CycleID == cycleID && iss.ArchivedAt == nil {
			issues = append(issues, copyUnifiedIssueDetail(iss))
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		return issues[i].Position < issues[j].Position
	})
	return toUnifiedCycleWithStats(c, u.computeCycleStatsLocked(workspaceID, cycleID)), issues, nil
}

func (u *UnifiedMemoryRepository) CreateCycleAtomic(ctx context.Context, c *domain.Cycle, log *domain.ActivityLog) (*domain.CycleWithStats, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	p, ok := u.projects[c.ProjectID]
	if !ok || p.WorkspaceID != c.WorkspaceID {
		return nil, domain.ErrNotFound
	}
	if c.Status == domain.CycleStatusActive {
		for _, existing := range u.cycles {
			if existing.WorkspaceID == c.WorkspaceID && existing.ProjectID == c.ProjectID && existing.Status == domain.CycleStatusActive {
				return nil, domain.ErrActiveCycleExists
			}
		}
	}
	cpy := *c
	u.cycles[c.ID] = &cpy
	if log != nil {
		l := *log
		u.activityLogs = append(u.activityLogs, &l)
	}
	return toUnifiedCycleWithStats(&cpy, domain.CycleStats{}), nil
}

func (u *UnifiedMemoryRepository) UpdateCycleAtomic(ctx context.Context, input cycle.UpdateCycleRepoInput) (*domain.CycleWithStats, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	existing, ok := u.cycles[input.CycleID]
	if !ok || existing.WorkspaceID != input.WorkspaceID {
		return nil, domain.ErrNotFound
	}
	newName := existing.Name
	if input.Name != nil {
		newName = *input.Name
	}
	newStart := existing.StartDate
	if input.SetStartDate {
		newStart = input.StartDate
	}
	newEnd := existing.EndDate
	if input.SetEndDate {
		newEnd = input.EndDate
	}
	if newStart != nil && newEnd != nil && newEnd.Before(*newStart) {
		return nil, fmt.Errorf("%w: end_date must be on or after start_date", domain.ErrInvalidInput)
	}
	if input.Status != nil && *input.Status != existing.Status {
		valid := (existing.Status == domain.CycleStatusUpcoming && *input.Status == domain.CycleStatusActive) ||
			(existing.Status == domain.CycleStatusActive && *input.Status == domain.CycleStatusCompleted)
		if !valid {
			return nil, fmt.Errorf("%w: cannot transition from %s to %s", domain.ErrInvalidCycleTransition, existing.Status, *input.Status)
		}
		if *input.Status == domain.CycleStatusActive {
			for _, other := range u.cycles {
				if other.ID != existing.ID && other.WorkspaceID == existing.WorkspaceID && other.ProjectID == existing.ProjectID && other.Status == domain.CycleStatusActive {
					return nil, domain.ErrActiveCycleExists
				}
			}
		}
		existing.Status = *input.Status
	}
	existing.Name = newName
	existing.StartDate = newStart
	existing.EndDate = newEnd
	existing.UpdatedAt = input.Now

	entID := existing.ID
	actorID := input.ActorUserID
	body := fmt.Sprintf("Cycle '%s' updated", existing.Name)
	u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: input.WorkspaceID,
		EntityType:  "cycle",
		EntityID:    &entID,
		ActorID:     &actorID,
		ActionType:  "CYCLE_UPDATED",
		Body:        &body,
		Metadata:    map[string]interface{}{"name": existing.Name, "project_id": existing.ProjectID, "status": existing.Status},
		CreatedAt:   input.Now,
	})

	return toUnifiedCycleWithStats(existing, u.computeCycleStatsLocked(input.WorkspaceID, existing.ID)), nil
}

func (u *UnifiedMemoryRepository) DeleteCycleAtomic(ctx context.Context, workspaceID, cycleID, actorUserID string, now time.Time) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	existing, ok := u.cycles[cycleID]
	if !ok || existing.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	delete(u.cycles, cycleID)
	for _, iss := range u.issues {
		if iss.WorkspaceID == workspaceID && iss.CycleID != nil && *iss.CycleID == cycleID {
			iss.CycleID = nil
		}
	}
	entID := cycleID
	actorID := actorUserID
	body := fmt.Sprintf("Cycle '%s' deleted", existing.Name)
	u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		EntityType:  "cycle",
		EntityID:    &entID,
		ActorID:     &actorID,
		ActionType:  "CYCLE_DELETED",
		Body:        &body,
		Metadata:    map[string]interface{}{"name": existing.Name, "project_id": existing.ProjectID},
		CreatedAt:   now,
	})
	return nil
}

func setupSlice4TestApp(t *testing.T) *testSuite {
	t.Helper()
	ts := setupSlice2TestApp(t)

	wsSvc := workspace.NewService(ts.repo)
	cycleSvc := cycle.NewService(ts.repo)
	cycleCtrl := controllers.NewCycleController(cycleSvc)
	telemetrySvc := telemetry.NewService(ts.repo)
	telemetryCtrl := controllers.NewTelemetryController(telemetrySvc)

	api := ts.e.Group("/api/v1")
	authMW := middleware.AuthMiddleware(ts.tokenManager)
	routes.RegisterCycleRoutes(api, authMW, wsSvc, cycleCtrl)
	routes.RegisterTelemetryRoutes(api, authMW, wsSvc, telemetryCtrl)
	return ts
}

// --- issue.Repository comment methods & telemetry.Repository on UnifiedMemoryRepository ---

func (u *UnifiedMemoryRepository) GetIssueComments(ctx context.Context, workspaceID, issueID string) ([]*domain.Comment, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	out := make([]*domain.Comment, 0)
	for _, c := range u.comments {
		if c.WorkspaceID == workspaceID && c.IssueID == issueID {
			cpy := *c
			out = append(out, &cpy)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (u *UnifiedMemoryRepository) CreateCommentAtomic(ctx context.Context, comment *domain.Comment, log *domain.ActivityLog) (*domain.Comment, string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	iss, ok := u.issues[comment.IssueID]
	if !ok || iss.WorkspaceID != comment.WorkspaceID {
		return nil, "", domain.ErrNotFound
	}
	cpy := *comment
	if cpy.AuthorID != nil {
		if usr, ok := u.usersByID[*cpy.AuthorID]; ok {
			cpy.Author = &domain.UserSummary{ID: usr.ID, FullName: usr.FullName, Email: usr.Email, AvatarURL: usr.AvatarURL}
		}
	}
	u.comments[cpy.ID] = &cpy
	if log != nil {
		l := *log
		if l.Metadata == nil {
			l.Metadata = make(map[string]interface{})
		}
		l.Metadata["issue_key"] = iss.Key
		u.activityLogs = append(u.activityLogs, &l)
	}
	ret := cpy
	return &ret, iss.ProjectID, nil
}

func (u *UnifiedMemoryRepository) UpdateComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, body string, now time.Time) (*domain.Comment, string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	iss, ok := u.issues[issueID]
	if !ok || iss.WorkspaceID != workspaceID {
		return nil, "", domain.ErrNotFound
	}
	c, ok := u.comments[commentID]
	if !ok || c.WorkspaceID != workspaceID || c.IssueID != issueID {
		return nil, "", domain.ErrNotFound
	}
	if c.AuthorID == nil || *c.AuthorID != actorUserID {
		return nil, "", domain.ErrForbidden
	}
	c.Body = body
	c.UpdatedAt = now
	ret := *c
	return &ret, iss.ProjectID, nil
}

func (u *UnifiedMemoryRepository) DeleteComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, actorRole string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	iss, ok := u.issues[issueID]
	if !ok || iss.WorkspaceID != workspaceID {
		return "", domain.ErrNotFound
	}
	c, ok := u.comments[commentID]
	if !ok || c.WorkspaceID != workspaceID || c.IssueID != issueID {
		return "", domain.ErrNotFound
	}
	isAuthor := c.AuthorID != nil && *c.AuthorID == actorUserID
	isPrivileged := actorRole == domain.RoleOwner || actorRole == domain.RoleAdmin
	if !isAuthor && !isPrivileged {
		return "", domain.ErrForbidden
	}
	delete(u.comments, commentID)
	return iss.ProjectID, nil
}

func (u *UnifiedMemoryRepository) ListWorkspaceActivity(ctx context.Context, workspaceID string, filter domain.WorkspaceActivityFilter) (*domain.WorkspaceActivityResponse, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]*domain.ActivityLog, 0)
	for _, l := range u.activityLogs {
		if l.WorkspaceID != workspaceID {
			continue
		}
		if filter.ActorID != "" && (l.ActorID == nil || *l.ActorID != filter.ActorID) {
			continue
		}
		if filter.EntityType != "" && !strings.EqualFold(l.EntityType, filter.EntityType) {
			continue
		}
		if filter.ActionType != "" && !strings.EqualFold(l.ActionType, filter.ActionType) {
			continue
		}
		cpy := *l
		if cpy.Actor == nil && cpy.ActorID != nil {
			if usr, ok := u.usersByID[*cpy.ActorID]; ok {
				cpy.Actor = &domain.UserSummary{ID: usr.ID, FullName: usr.FullName, Email: usr.Email, AvatarURL: usr.AvatarURL}
			}
		}
		if q != "" {
			bodyMatch := cpy.Body != nil && strings.Contains(strings.ToLower(*cpy.Body), q)
			actionMatch := strings.Contains(strings.ToLower(cpy.ActionType), q)
			if !bodyMatch && !actionMatch {
				continue
			}
		}
		matched = append(matched, &cpy)
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})
	total := len(matched)
	start := filter.Offset
	if start > total {
		start = total
	}
	end := start + filter.Limit
	if end > total {
		end = total
	}
	return &domain.WorkspaceActivityResponse{
		Items:   matched[start:end],
		Total:   total,
		Limit:   filter.Limit,
		Offset:  filter.Offset,
		HasMore: end < total,
	}, nil
}

func (u *UnifiedMemoryRepository) GetProjectTelemetry(ctx context.Context, workspaceID, projectID string) (*domain.ProjectTelemetryResponse, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	proj, ok := u.projects[projectID]
	if !ok || proj.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	projCopy := *proj

	catMap := make(map[string]*domain.CategoryMetric)
	prioMap := make(map[string]int)
	colCounts := make(map[string]int)
	var projCols []*domain.Column
	for _, c := range u.columns {
		if c.WorkspaceID == workspaceID && c.ProjectID == projectID {
			projCols = append(projCols, c)
			if _, exists := catMap[c.Category]; !exists {
				catMap[c.Category] = &domain.CategoryMetric{Category: c.Category}
			}
		}
	}
	sort.Slice(projCols, func(i, j int) bool { return projCols[i].Position < projCols[j].Position })

	totalIssues := 0
	totalPoints := 0
	for _, iss := range u.issues {
		if iss.WorkspaceID != workspaceID || iss.ProjectID != projectID || iss.ArchivedAt != nil {
			continue
		}
		totalIssues++
		pts := 0
		if iss.EstimatePoints != nil {
			pts = *iss.EstimatePoints
		}
		totalPoints += pts
		colCounts[iss.ColumnID]++
		prioMap[iss.Priority]++
		if cm, ok := catMap[iss.ColumnCategory]; ok {
			cm.Count++
			cm.Points += pts
		}
	}

	byCat := make([]domain.CategoryMetric, 0, len(catMap))
	for _, cm := range catMap {
		byCat = append(byCat, *cm)
	}
	byPrio := make([]domain.PriorityMetric, 0, len(prioMap))
	for p, c := range prioMap {
		byPrio = append(byPrio, domain.PriorityMetric{Priority: p, Count: c})
	}
	wip := make([]domain.ColumnWipMetric, 0, len(projCols))
	for _, c := range projCols {
		cnt := colCounts[c.ID]
		pct := 0.0
		if c.WipLimit > 0 {
			pct = math.Round((float64(cnt)/float64(c.WipLimit))*1000) / 10
		}
		wip = append(wip, domain.ColumnWipMetric{
			ColumnID: c.ID, Name: c.Name, Category: c.Category,
			IssueCount: cnt, WipLimit: c.WipLimit, UtilizationPct: pct,
		})
	}
	recentCycles := make([]*domain.CycleWithStats, 0)
	for _, cyc := range u.cycles {
		if cyc.WorkspaceID == workspaceID && cyc.ProjectID == projectID {
			recentCycles = append(recentCycles, toUnifiedCycleWithStats(cyc, u.computeCycleStatsLocked(workspaceID, cyc.ID)))
		}
	}

	return &domain.ProjectTelemetryResponse{
		Project:        &projCopy,
		TotalIssues:    totalIssues,
		TotalPoints:    totalPoints,
		ByCategory:     byCat,
		ByPriority:     byPrio,
		WipUtilization: wip,
		RecentCycles:   recentCycles,
	}, nil
}

func doJSONRequest(t *testing.T, e *echo.Echo, method, path, token string, payload interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		require.NoError(t, err)
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestSlice4_CycleEndpoints_RBAC_Conflict_Transition_And_Isolation(t *testing.T) {
	ts := setupSlice4TestApp(t)
	base := fmt.Sprintf("/api/v1/workspaces/%s", ts.wsAlpha.Slug)

	// Viewer cannot create a cycle -> 403
	rec := doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/cycles", base, ts.projAlpha.ID), ts.viewerToken, map[string]interface{}{
		"name":   "Viewer Cycle",
		"status": "upcoming",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Creating cycle directly as completed -> 422 INVALID_CYCLE_TRANSITION
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/cycles", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"name":   "Already Done",
		"status": "completed",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "INVALID_CYCLE_TRANSITION")

	// Member creates active cycle -> 201
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/cycles", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"name":   "Sprint 1",
		"status": "active",
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var activeCycle domain.CycleWithStats
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &activeCycle))
	assert.Equal(t, "active", activeCycle.Status)

	// Member creates second active cycle -> 409 ACTIVE_CYCLE_EXISTS
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/cycles", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"name":   "Sprint 2",
		"status": "active",
	})
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "ACTIVE_CYCLE_EXISTS")

	// Member creates upcoming cycle -> 201
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/cycles", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"name": "Sprint 2",
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var upcomingCycle domain.CycleWithStats
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &upcomingCycle))
	assert.Equal(t, "upcoming", upcomingCycle.Status)

	// Viewer can list cycles -> 200
	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/projects/%s/cycles", base, ts.projAlpha.ID), ts.viewerToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	// Cross-tenant user gets 403 on alpha workspace
	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/cycles/%s", base, activeCycle.ID), ts.otherWSToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Cross-tenant cycleId access from beta workspace gets 404
	betaBase := fmt.Sprintf("/api/v1/workspaces/%s", ts.wsBeta.Slug)
	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/cycles/%s", betaBase, activeCycle.ID), ts.otherWSToken, nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	// Promoting upcoming -> active while active exists -> 409 ACTIVE_CYCLE_EXISTS
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/cycles/%s", base, upcomingCycle.ID), ts.memberToken, map[string]interface{}{
		"status": "active",
	})
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "ACTIVE_CYCLE_EXISTS")

	// Invalid upcoming -> completed -> 422 INVALID_CYCLE_TRANSITION
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/cycles/%s", base, upcomingCycle.ID), ts.memberToken, map[string]interface{}{
		"status": "completed",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "INVALID_CYCLE_TRANSITION")

	// Complete active cycle -> 200
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/cycles/%s", base, activeCycle.ID), ts.memberToken, map[string]interface{}{
		"status": "completed",
	})
	require.Equal(t, http.StatusOK, rec.Code)

	// Creating issue into completed cycle -> 422 COMPLETED_CYCLE_ASSIGNMENT
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/issues", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"title":     "Blocked Issue",
		"column_id": ts.colAlpha.ID,
		"cycle_id":  activeCycle.ID,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "COMPLETED_CYCLE_ASSIGNMENT")

	// Create issue in upcoming cycle -> 201
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/issues", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"title":     "Cycle Issue",
		"column_id": ts.colAlpha.ID,
		"cycle_id":  upcomingCycle.ID,
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var createdIssue domain.IssueDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &createdIssue))
	require.NotNil(t, createdIssue.CycleID)
	assert.Equal(t, upcomingCycle.ID, *createdIssue.CycleID)

	// Reassigning issue to completed cycle -> 422 COMPLETED_CYCLE_ASSIGNMENT
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/issues/%s", base, createdIssue.ID), ts.memberToken, map[string]interface{}{
		"cycle_id": activeCycle.ID,
		"version":  createdIssue.Version,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "COMPLETED_CYCLE_ASSIGNMENT")

	// Stale OCC version on unassign -> 409 VERSION_CONFLICT
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/issues/%s", base, createdIssue.ID), ts.memberToken, map[string]interface{}{
		"cycle_id": nil,
		"version":  99,
	})
	assert.Equal(t, http.StatusConflict, rec.Code)

	// Delete upcoming cycle -> 204 and issue cycle_id cleared
	rec = doJSONRequest(t, ts.e, http.MethodDelete, fmt.Sprintf("%s/cycles/%s", base, upcomingCycle.ID), ts.memberToken, nil)
	assert.Equal(t, http.StatusNoContent, rec.Code)

	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/issues/%s", base, createdIssue.ID), ts.viewerToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var timeline domain.IssueWithTimeline
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &timeline))
	assert.Nil(t, timeline.Issue.CycleID)
}

func TestSlice4_Comments_And_Telemetry_Endpoints(t *testing.T) {
	ts := setupSlice4TestApp(t)
	base := fmt.Sprintf("/api/v1/workspaces/%s", ts.wsAlpha.Slug)

	// Create an issue as member
	rec := doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/projects/%s/issues", base, ts.projAlpha.ID), ts.memberToken, map[string]interface{}{
		"title":     "Discuss telemetry",
		"column_id": ts.colAlpha.ID,
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var iss domain.IssueDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &iss))

	// Viewer cannot create comment -> 403
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/issues/%s/comments", base, iss.ID), ts.viewerToken, map[string]interface{}{
		"body": "Viewer comment",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Member creates comment -> 201
	rec = doJSONRequest(t, ts.e, http.MethodPost, fmt.Sprintf("%s/issues/%s/comments", base, iss.ID), ts.memberToken, map[string]interface{}{
		"body": "Original comment",
	})
	require.Equal(t, http.StatusCreated, rec.Code)
	var cmt domain.Comment
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &cmt))
	assert.Equal(t, "Original comment", cmt.Body)

	// Admin cannot edit member's comment -> 403
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/issues/%s/comments/%s", base, iss.ID, cmt.ID), ts.adminToken, map[string]interface{}{
		"body": "Admin hijack",
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Author edits own comment -> 200
	rec = doJSONRequest(t, ts.e, http.MethodPatch, fmt.Sprintf("%s/issues/%s/comments/%s", base, iss.ID, cmt.ID), ts.memberToken, map[string]interface{}{
		"body": "Edited by author",
	})
	require.Equal(t, http.StatusOK, rec.Code)

	// Admin can delete member's comment -> 204
	rec = doJSONRequest(t, ts.e, http.MethodDelete, fmt.Sprintf("%s/issues/%s/comments/%s", base, iss.ID, cmt.ID), ts.adminToken, nil)
	assert.Equal(t, http.StatusNoContent, rec.Code)

	// GetIssue returns empty comments + immutable COMMENT_ADDED in activity_logs
	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/issues/%s", base, iss.ID), ts.viewerToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var timeline domain.IssueWithTimeline
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &timeline))
	assert.Empty(t, timeline.Comments)
	hasCommentAdded := false
	for _, l := range timeline.ActivityLogs {
		if l.ActionType == "COMMENT_ADDED" {
			hasCommentAdded = true
		}
	}
	assert.True(t, hasCommentAdded)

	// Telemetry & Activity endpoints (viewer allowed)
	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/activity?limit=1&offset=0", base), ts.viewerToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var actRes domain.WorkspaceActivityResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &actRes))
	assert.GreaterOrEqual(t, actRes.Total, 2)
	assert.Len(t, actRes.Items, 1)
	assert.True(t, actRes.HasMore)

	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/projects/%s/telemetry", base, ts.projAlpha.ID), ts.viewerToken, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var telRes domain.ProjectTelemetryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &telRes))
	assert.Equal(t, 1, telRes.TotalIssues)
	assert.NotEmpty(t, telRes.WipUtilization)

	// Cross-tenant telemetry isolation -> 403
	rec = doJSONRequest(t, ts.e, http.MethodGet, fmt.Sprintf("%s/projects/%s/telemetry", base, ts.projAlpha.ID), ts.otherWSToken, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}
