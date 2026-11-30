package cycle_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/cycle"
	"traceline/internal/domain"
)

func strPtr(s string) *string { return &s }

func intPtr(v int) *int { return &v }

func setupCycleFixtures(t *testing.T) (*cycle.Service, *cycle.MemoryRepository, string, string, string) {
	t.Helper()
	repo := cycle.NewMemoryRepository()
	svc := cycle.NewService(repo)
	wsID := "ws-cycle-test"
	projID := "proj-cycle-test"
	actorID := "user-actor"
	repo.SetProject(wsID, projID)
	return svc, repo, wsID, projID, actorID
}

func TestService_CreateCycle_ValidationAndPolicies(t *testing.T) {
	ctx := context.Background()
	t1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	t0 := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		setup       func(svc *cycle.Service, wsID, projID, actorID string)
		input       cycle.CreateCycleInput
		expectedErr error
		wantStatus  string
	}{
		{
			name:        "empty name rejected",
			input:       cycle.CreateCycleInput{Name: "   "},
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name:        "invalid status rejected",
			input:       cycle.CreateCycleInput{Name: "Sprint 1", Status: "paused"},
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name:        "end_date before start_date rejected",
			input:       cycle.CreateCycleInput{Name: "Sprint 1", StartDate: &t1, EndDate: &t0},
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name:        "creating directly as completed rejected with 422 ErrInvalidCycleTransition",
			input:       cycle.CreateCycleInput{Name: "Sprint 1", Status: domain.CycleStatusCompleted},
			expectedErr: domain.ErrInvalidCycleTransition,
		},
		{
			name:       "default status is upcoming",
			input:      cycle.CreateCycleInput{Name: "Sprint Upcoming"},
			wantStatus: domain.CycleStatusUpcoming,
		},
		{
			name:       "creating first active cycle succeeds",
			input:      cycle.CreateCycleInput{Name: "Sprint Active", Status: domain.CycleStatusActive},
			wantStatus: domain.CycleStatusActive,
		},
		{
			name: "creating second active cycle returns ErrActiveCycleExists (409)",
			setup: func(svc *cycle.Service, wsID, projID, actorID string) {
				_, err := svc.CreateCycle(ctx, wsID, projID, actorID, cycle.CreateCycleInput{
					Name:   "Existing Active",
					Status: domain.CycleStatusActive,
				})
				require.NoError(t, err)
			},
			input:       cycle.CreateCycleInput{Name: "Second Active", Status: domain.CycleStatusActive},
			expectedErr: domain.ErrActiveCycleExists,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, wsID, projID, actorID := setupCycleFixtures(t)
			if tc.setup != nil {
				tc.setup(svc, wsID, projID, actorID)
			}
			res, err := svc.CreateCycle(ctx, wsID, projID, actorID, tc.input)
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, tc.wantStatus, res.Status)

			logs := repo.ActivityLogs()
			require.NotEmpty(t, logs)
			lastLog := logs[len(logs)-1]
			assert.Equal(t, "CYCLE_CREATED", lastLog.ActionType)
			assert.Equal(t, "cycle", lastLog.EntityType)
			assert.Nil(t, lastLog.IssueID)
		})
	}
}

func TestService_UpdateCycle_TransitionsAndActiveConflict(t *testing.T) {
	ctx := context.Background()

	transitionTests := []struct {
		name        string
		initial     string
		target      string
		expectedErr error
	}{
		{name: "upcoming -> active succeeds", initial: domain.CycleStatusUpcoming, target: domain.CycleStatusActive},
		{name: "active -> completed succeeds", initial: domain.CycleStatusActive, target: domain.CycleStatusCompleted},
		{name: "upcoming -> completed rejected", initial: domain.CycleStatusUpcoming, target: domain.CycleStatusCompleted, expectedErr: domain.ErrInvalidCycleTransition},
		{name: "active -> upcoming rejected", initial: domain.CycleStatusActive, target: domain.CycleStatusUpcoming, expectedErr: domain.ErrInvalidCycleTransition},
		{name: "completed -> active rejected", initial: domain.CycleStatusCompleted, target: domain.CycleStatusActive, expectedErr: domain.ErrInvalidCycleTransition},
		{name: "completed -> upcoming rejected", initial: domain.CycleStatusCompleted, target: domain.CycleStatusUpcoming, expectedErr: domain.ErrInvalidCycleTransition},
	}

	for _, tc := range transitionTests {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, wsID, projID, actorID := setupCycleFixtures(t)
			cyc, err := svc.CreateCycle(ctx, wsID, projID, actorID, cycle.CreateCycleInput{
				Name:   "Cycle X",
				Status: domain.CycleStatusUpcoming,
			})
			require.NoError(t, err)

			if tc.initial == domain.CycleStatusActive || tc.initial == domain.CycleStatusCompleted {
				_, err = svc.UpdateCycle(ctx, wsID, cyc.ID, actorID, cycle.UpdateCycleInput{
					Status: strPtr(domain.CycleStatusActive),
				})
				require.NoError(t, err)
			}
			if tc.initial == domain.CycleStatusCompleted {
				_, err = svc.UpdateCycle(ctx, wsID, cyc.ID, actorID, cycle.UpdateCycleInput{
					Status: strPtr(domain.CycleStatusCompleted),
				})
				require.NoError(t, err)
			}

			updated, err := svc.UpdateCycle(ctx, wsID, cyc.ID, actorID, cycle.UpdateCycleInput{
				Status: strPtr(tc.target),
			})
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.target, updated.Status)
			logs := repo.ActivityLogs()
			assert.Equal(t, "CYCLE_UPDATED", logs[len(logs)-1].ActionType)
		})
	}

	t.Run("promoting upcoming cycle while active cycle exists returns 409 ErrActiveCycleExists", func(t *testing.T) {
		svc, _, wsID, projID, actorID := setupCycleFixtures(t)
		_, err := svc.CreateCycle(ctx, wsID, projID, actorID, cycle.CreateCycleInput{
			Name:   "Active One",
			Status: domain.CycleStatusActive,
		})
		require.NoError(t, err)

		upcoming, err := svc.CreateCycle(ctx, wsID, projID, actorID, cycle.CreateCycleInput{
			Name:   "Upcoming Two",
			Status: domain.CycleStatusUpcoming,
		})
		require.NoError(t, err)

		_, err = svc.UpdateCycle(ctx, wsID, upcoming.ID, actorID, cycle.UpdateCycleInput{
			Status: strPtr(domain.CycleStatusActive),
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrActiveCycleExists)
	})
}

func TestService_CycleStatsAndDelete(t *testing.T) {
	ctx := context.Background()
	svc, repo, wsID, projID, actorID := setupCycleFixtures(t)

	cyc, err := svc.CreateCycle(ctx, wsID, projID, actorID, cycle.CreateCycleInput{
		Name:   "Sprint Stats",
		Status: domain.CycleStatusActive,
	})
	require.NoError(t, err)

	cycID := cyc.ID
	repo.SetIssue(&domain.IssueDetail{
		ID:             "iss-1",
		WorkspaceID:    wsID,
		ProjectID:      projID,
		ColumnID:       "col-done",
		ColumnCategory: "completed",
		CycleID:        &cycID,
		EstimatePoints: intPtr(5),
		Position:       1000,
	})
	repo.SetIssue(&domain.IssueDetail{
		ID:             "iss-2",
		WorkspaceID:    wsID,
		ProjectID:      projID,
		ColumnID:       "col-prog",
		ColumnCategory: "started",
		CycleID:        &cycID,
		EstimatePoints: intPtr(3),
		Position:       2000,
	})
	repo.SetIssue(&domain.IssueDetail{
		ID:             "iss-3",
		WorkspaceID:    wsID,
		ProjectID:      projID,
		ColumnID:       "col-todo",
		ColumnCategory: "unstarted",
		CycleID:        &cycID,
		EstimatePoints: intPtr(2),
		Position:       3000,
	})

	detail, err := svc.GetCycle(ctx, wsID, cycID)
	require.NoError(t, err)
	assert.Equal(t, 3, detail.Cycle.Stats.TotalIssues)
	assert.Equal(t, 1, detail.Cycle.Stats.CompletedIssues)
	assert.Equal(t, 1, detail.Cycle.Stats.StartedIssues)
	assert.Equal(t, 1, detail.Cycle.Stats.UnstartedIssues)
	assert.Equal(t, 10, detail.Cycle.Stats.TotalPoints)
	assert.Equal(t, 5, detail.Cycle.Stats.CompletedPoints)
	assert.InDelta(t, 33.3, detail.Cycle.Stats.CompletionRate, 0.1)
	assert.Len(t, detail.Issues, 3)

	require.NoError(t, svc.DeleteCycle(ctx, wsID, cycID, actorID))
	_, err = svc.GetCycle(ctx, wsID, cycID)
	assert.ErrorIs(t, err, domain.ErrNotFound)

	logs := repo.ActivityLogs()
	assert.Equal(t, "CYCLE_DELETED", logs[len(logs)-1].ActionType)
}
