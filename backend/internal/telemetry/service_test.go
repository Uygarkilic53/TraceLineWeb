package telemetry_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/domain"
	"traceline/internal/telemetry"
)

func intPtr(v int) *int       { return &v }
func strPtr(s string) *string { return &s }

func TestService_ListWorkspaceActivity_PaginationFiltersAndIsolation(t *testing.T) {
	ctx := context.Background()
	repo := telemetry.NewMemoryRepository()
	svc := telemetry.NewService(repo)

	wsA := "ws-alpha"
	wsB := "ws-beta"
	u1 := "usr-1"
	u2 := "usr-2"
	repo.SetUser(&domain.UserSummary{ID: u1, FullName: "Alice Dev", Email: "alice@acme.dev"})
	repo.SetUser(&domain.UserSummary{ID: u2, FullName: "Bob Ops", Email: "bob@acme.dev"})

	base := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	repo.AddActivityLog(&domain.ActivityLog{
		ID: "log-1", WorkspaceID: wsA, EntityType: "issue", ActorID: &u1,
		ActionType: "ISSUE_CREATED", Body: strPtr("Created ENG-1"), Metadata: map[string]interface{}{"issue_key": "ENG-1"},
		CreatedAt: base.Add(1 * time.Minute),
	})
	repo.AddActivityLog(&domain.ActivityLog{
		ID: "log-2", WorkspaceID: wsA, EntityType: "cycle", ActorID: &u2,
		ActionType: "CYCLE_CREATED", Body: strPtr("Created Sprint 1"), Metadata: map[string]interface{}{"name": "Sprint 1"},
		CreatedAt: base.Add(2 * time.Minute),
	})
	repo.AddActivityLog(&domain.ActivityLog{
		ID: "log-3", WorkspaceID: wsA, EntityType: "issue", ActorID: &u1,
		ActionType: "COMMENT_ADDED", Body: strPtr("Reviewed PR #42"), Metadata: map[string]interface{}{"issue_key": "ENG-1"},
		CreatedAt: base.Add(3 * time.Minute),
	})
	repo.AddActivityLog(&domain.ActivityLog{
		ID: "log-other-ws", WorkspaceID: wsB, EntityType: "issue", ActorID: &u1,
		ActionType: "ISSUE_CREATED", Body: strPtr("Secret Beta Log"),
		CreatedAt: base.Add(4 * time.Minute),
	})

	tests := []struct {
		name        string
		filter      domain.WorkspaceActivityFilter
		wantTotal   int
		wantCount   int
		wantLimit   int
		wantOffset  int
		wantHasMore bool
		firstID     string
	}{
		{
			name:        "default limit and strict workspace isolation",
			filter:      domain.WorkspaceActivityFilter{Limit: 0, Offset: -5},
			wantTotal:   3,
			wantCount:   3,
			wantLimit:   25,
			wantOffset:  0,
			wantHasMore: false,
			firstID:     "log-3",
		},
		{
			name:        "clamps limit above 100",
			filter:      domain.WorkspaceActivityFilter{Limit: 500, Offset: 0},
			wantTotal:   3,
			wantCount:   3,
			wantLimit:   100,
			wantOffset:  0,
			wantHasMore: false,
			firstID:     "log-3",
		},
		{
			name:        "paginates with has_more=true",
			filter:      domain.WorkspaceActivityFilter{Limit: 2, Offset: 0},
			wantTotal:   3,
			wantCount:   2,
			wantLimit:   2,
			wantOffset:  0,
			wantHasMore: true,
			firstID:     "log-3",
		},
		{
			name:        "filters by actor_id and entity_type",
			filter:      domain.WorkspaceActivityFilter{Limit: 25, ActorID: u1, EntityType: "issue"},
			wantTotal:   2,
			wantCount:   2,
			wantLimit:   25,
			wantOffset:  0,
			wantHasMore: false,
			firstID:     "log-3",
		},
		{
			name:        "filters by action_type and query q",
			filter:      domain.WorkspaceActivityFilter{Limit: 25, ActionType: "COMMENT_ADDED", Query: "PR #42"},
			wantTotal:   1,
			wantCount:   1,
			wantLimit:   25,
			wantOffset:  0,
			wantHasMore: false,
			firstID:     "log-3",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := svc.ListWorkspaceActivity(ctx, wsA, tc.filter)
			require.NoError(t, err)
			assert.Equal(t, tc.wantTotal, res.Total)
			assert.Len(t, res.Items, tc.wantCount)
			assert.Equal(t, tc.wantLimit, res.Limit)
			assert.Equal(t, tc.wantOffset, res.Offset)
			assert.Equal(t, tc.wantHasMore, res.HasMore)
			if tc.firstID != "" && len(res.Items) > 0 {
				assert.Equal(t, tc.firstID, res.Items[0].ID)
			}
		})
	}
}

func TestService_GetProjectTelemetry_Aggregation(t *testing.T) {
	ctx := context.Background()
	repo := telemetry.NewMemoryRepository()
	svc := telemetry.NewService(repo)

	wsID := "ws-1"
	projID := "proj-1"
	repo.SetProject(&domain.Project{ID: projID, WorkspaceID: wsID, Name: "Core", Key: "ENG"})
	repo.SetColumn(&domain.Column{ID: "col-1", WorkspaceID: wsID, ProjectID: projID, Name: "In Progress", Category: "started", Position: 1000, WipLimit: 4})
	repo.SetColumn(&domain.Column{ID: "col-2", WorkspaceID: wsID, ProjectID: projID, Name: "Done", Category: "completed", Position: 2000, WipLimit: 0})

	cycID := "cyc-1"
	repo.SetCycle(&domain.Cycle{ID: cycID, WorkspaceID: wsID, ProjectID: projID, Name: "Sprint 1", Status: "active"})
	repo.SetIssue(&domain.IssueDetail{ID: "i1", WorkspaceID: wsID, ProjectID: projID, ColumnID: "col-1", ColumnCategory: "started", Priority: "urgent", CycleID: &cycID, EstimatePoints: intPtr(5)})
	repo.SetIssue(&domain.IssueDetail{ID: "i2", WorkspaceID: wsID, ProjectID: projID, ColumnID: "col-1", ColumnCategory: "started", Priority: "high", EstimatePoints: intPtr(3)})
	repo.SetIssue(&domain.IssueDetail{ID: "i3", WorkspaceID: wsID, ProjectID: projID, ColumnID: "col-2", ColumnCategory: "completed", Priority: "urgent", CycleID: &cycID, EstimatePoints: intPtr(8)})

	res, err := svc.GetProjectTelemetry(ctx, wsID, projID)
	require.NoError(t, err)
	assert.Equal(t, 3, res.TotalIssues)
	assert.Equal(t, 16, res.TotalPoints)
	require.Len(t, res.WipUtilization, 2)
	assert.Equal(t, 2, res.WipUtilization[0].IssueCount)
	assert.Equal(t, 4, res.WipUtilization[0].WipLimit)
	assert.InDelta(t, 50.0, res.WipUtilization[0].UtilizationPct, 0.1)

	require.Len(t, res.RecentCycles, 1)
	assert.Equal(t, 2, res.RecentCycles[0].Stats.TotalIssues)
	assert.Equal(t, 1, res.RecentCycles[0].Stats.CompletedIssues)
	assert.InDelta(t, 50.0, res.RecentCycles[0].Stats.CompletionRate, 0.1)

	// Cross-workspace project returns ErrNotFound
	_, err = svc.GetProjectTelemetry(ctx, "other-ws", projID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}
