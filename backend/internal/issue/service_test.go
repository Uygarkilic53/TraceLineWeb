package issue_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/domain"
	"traceline/internal/issue"
	"traceline/internal/realtime"
)

func setupIssueTestFixtures(t *testing.T) (*issue.Service, *issue.MemoryRepository, string, string, string, string) {
	repo := issue.NewMemoryRepository()
	service := issue.NewService(repo)

	wsID := "ws-issue-test"
	projID := "proj-issue-test"
	colID := "col-todo"
	memberID := "user-assignee"

	repo.SetProject(&domain.Project{
		ID:          projID,
		WorkspaceID: wsID,
		Name:        "Issue Tracker",
		Key:         "ENG",
		IssueSeq:    0,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	})

	repo.SetColumn(&domain.Column{
		ID:          colID,
		WorkspaceID: wsID,
		ProjectID:   projID,
		Name:        "Todo",
		Category:    "unstarted",
		Position:    1000.0,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	})

	repo.SetMember(wsID, memberID)

	return service, repo, wsID, projID, colID, memberID
}

func TestService_CreateIssue_Sequential(t *testing.T) {
	service, _, wsID, projID, colID, memberID := setupIssueTestFixtures(t)
	ctx := context.Background()
	actorID := "user-reporter"

	desc := "First task details"
	i1, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:       "Task One",
		Description: &desc,
		ColumnID:    colID,
		Priority:    "high",
		AssigneeID:  &memberID,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, i1.Number)
	assert.Equal(t, "ENG-1", i1.Key)
	assert.Equal(t, 1000.0, i1.Position)
	assert.Equal(t, "Todo", i1.ColumnName)
	assert.Equal(t, "high", i1.Priority)

	// Second issue in same column
	i2, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "Task Two",
		ColumnID: colID,
		Priority: "medium",
	})
	require.NoError(t, err)
	assert.Equal(t, 2, i2.Number)
	assert.Equal(t, "ENG-2", i2.Key)
	assert.Equal(t, 2000.0, i2.Position)

	// Third issue in same column
	i3, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "Task Three",
		ColumnID: colID,
	})
	require.NoError(t, err)
	assert.Equal(t, 3, i3.Number)
	assert.Equal(t, "ENG-3", i3.Key)
	assert.Equal(t, 3000.0, i3.Position)
	assert.Equal(t, "none", i3.Priority) // default priority
}

func TestService_CreateIssue_ConcurrentAtomicIncrement(t *testing.T) {
	service, _, wsID, projID, colID, _ := setupIssueTestFixtures(t)
	ctx := context.Background()
	actorID := "user-reporter"

	const concurrency = 40
	var wg sync.WaitGroup
	wg.Add(concurrency)

	type result struct {
		issue *domain.IssueDetail
		err   error
	}

	results := make(chan result, concurrency)

	for i := 0; i < concurrency; i++ {
		go func(idx int) {
			defer wg.Done()
			iss, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
				Title:    fmt.Sprintf("Concurrent Issue %d", idx),
				ColumnID: colID,
				Priority: "low",
			})
			results <- result{issue: iss, err: err}
		}(i)
	}

	wg.Wait()
	close(results)

	numbers := make(map[int]bool)
	keys := make(map[string]bool)

	for res := range results {
		require.NoError(t, res.err)
		require.NotNil(t, res.issue)

		num := res.issue.Number
		assert.False(t, numbers[num], "duplicate issue number detected: %d", num)
		numbers[num] = true

		key := res.issue.Key
		assert.False(t, keys[key], "duplicate issue key detected: %s", key)
		keys[key] = true

		assert.GreaterOrEqual(t, num, 1)
		assert.LessOrEqual(t, num, concurrency)
	}

	assert.Equal(t, concurrency, len(numbers), "expected %d unique issue numbers", concurrency)
}

func TestService_CreateIssue_Validations(t *testing.T) {
	service, repo, wsID, projID, colID, memberID := setupIssueTestFixtures(t)
	ctx := context.Background()
	actorID := "user-reporter"

	// Missing title
	_, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "   ",
		ColumnID: colID,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidInput)

	// Missing column ID
	_, err = service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "Valid Title",
		ColumnID: "",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidInput)

	// Column does not exist in project
	_, err = service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "Valid Title",
		ColumnID: "non-existent-column",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidInput)

	// Invalid priority
	_, err = service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "Valid Title",
		ColumnID: colID,
		Priority: "invalid_priority",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidInput)

	// Assignee not a member of the workspace
	nonMemberID := "user-stranger"
	_, err = service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:      "Valid Title",
		ColumnID:   colID,
		AssigneeID: &nonMemberID,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInvalidAssignee)

	// Valid assignee succeeds
	iss, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:      "Valid Title With Assignee",
		ColumnID:   colID,
		AssigneeID: &memberID,
	})
	require.NoError(t, err)
	assert.NotNil(t, iss.AssigneeID)
	assert.Equal(t, memberID, *iss.AssigneeID)

	// Non-existent project
	repo.SetColumn(&domain.Column{
		ID:          "col-other",
		WorkspaceID: wsID,
		ProjectID:   "other-proj",
		Name:        "Other Col",
	})
	_, err = service.CreateIssue(ctx, wsID, "other-proj", actorID, issue.CreateIssueInput{
		Title:    "Issue in missing project",
		ColumnID: "col-other",
	})
	require.Error(t, err)
}

func TestService_GetIssueWithTimeline(t *testing.T) {
	service, _, wsID, projID, colID, _ := setupIssueTestFixtures(t)
	ctx := context.Background()
	actorID := "user-reporter"

	created, err := service.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
		Title:    "Issue to inspect",
		ColumnID: colID,
	})
	require.NoError(t, err)

	timeline, err := service.GetIssueWithTimeline(ctx, wsID, created.ID)
	require.NoError(t, err)
	require.NotNil(t, timeline)
	assert.Equal(t, created.ID, timeline.Issue.ID)
	assert.NotEmpty(t, timeline.ActivityLogs)

	log := timeline.ActivityLogs[0]
	assert.Equal(t, "ISSUE_CREATED", log.ActionType)
	assert.Equal(t, wsID, log.WorkspaceID)
	assert.Equal(t, "issue", log.EntityType)
}

func TestService_MoveIssue_FractionalAndRebalance(t *testing.T) {
	ctx := context.Background()
	actorID := "user-reporter"

	tests := []struct {
		name              string
		setupAndCalcPos   func(svc *issue.Service, repo *issue.MemoryRepository, wsID, projID, col1, col2 string) (moveIssueID string, newPos float64, expectedColID string)
		expectRebalanced  bool
		expectedFinalPos  float64
		expectedAllPos    []float64
	}{
		{
			name: "middle placement between two cards using (prev+next)/2.0",
			setupAndCalcPos: func(svc *issue.Service, repo *issue.MemoryRepository, wsID, projID, col1, col2 string) (string, float64, string) {
				i1, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "C1", ColumnID: col2})
				require.NoError(t, err) // 1000.0
				i2, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "C2", ColumnID: col2})
				require.NoError(t, err) // 2000.0
				moving, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "Moving", ColumnID: col1})
				require.NoError(t, err)
				return moving.ID, domain.CalculateMiddlePosition(i1.Position, i2.Position), col2
			},
			expectRebalanced: false,
			expectedFinalPos: 1500.0,
		},
		{
			name: "top placement before first card",
			setupAndCalcPos: func(svc *issue.Service, repo *issue.MemoryRepository, wsID, projID, col1, col2 string) (string, float64, string) {
				i1, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "C1", ColumnID: col2})
				require.NoError(t, err) // 1000.0
				moving, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "Moving", ColumnID: col1})
				require.NoError(t, err)
				return moving.ID, domain.CalculatePrependPosition(i1.Position), col2
			},
			expectRebalanced: false,
			expectedFinalPos: 500.0,
		},
		{
			name: "bottom placement after last card",
			setupAndCalcPos: func(svc *issue.Service, repo *issue.MemoryRepository, wsID, projID, col1, col2 string) (string, float64, string) {
				_, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "C1", ColumnID: col2})
				require.NoError(t, err) // 1000.0
				i2, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "C2", ColumnID: col2})
				require.NoError(t, err) // 2000.0
				moving, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "Moving", ColumnID: col1})
				require.NoError(t, err)
				return moving.ID, domain.CalculateAppendPosition(i2.Position), col2
			},
			expectRebalanced: false,
			expectedFinalPos: 3000.0,
		},
		{
			name: "automatic column rebalance triggered when gap < 0.0001",
			setupAndCalcPos: func(svc *issue.Service, repo *issue.MemoryRepository, wsID, projID, col1, col2 string) (string, float64, string) {
				i1, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "First", ColumnID: col2})
				require.NoError(t, err) // 1000.0
				i2, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "Second", ColumnID: col2})
				require.NoError(t, err) // 2000.0
				// Move Second tightly next to First (1000.0001 -> gap 0.0001, not yet rebalanced)
				res, err := svc.MoveIssue(ctx, wsID, actorID, i2.ID, issue.MoveIssueInput{
					TargetColumnID: col2,
					NewPosition:    1000.0001,
					Version:        i2.Version,
				})
				require.NoError(t, err)
				require.False(t, res.Rebalanced)

				// Now insert a third card between 1000.0 and 1000.0001 => 1000.00005 (gap 0.00005 < 0.0001)
				moving, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "TightCard", ColumnID: col1})
				require.NoError(t, err)
				return moving.ID, domain.CalculateMiddlePosition(i1.Position, res.Issue.Position), col2
			},
			expectRebalanced: true,
			expectedFinalPos: 2000.0, // First=1000.0, TightCard=2000.0, Second=3000.0
			expectedAllPos:   []float64{1000.0, 2000.0, 3000.0},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, wsID, projID, col1, _ := setupIssueTestFixtures(t)
			col2 := "col-in-progress"
			repo.SetColumn(&domain.Column{
				ID:          col2,
				WorkspaceID: wsID,
				ProjectID:   projID,
				Name:        "In Progress",
				Category:    "started",
				Position:    2000.0,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			})

			moveID, newPos, targetCol := tc.setupAndCalcPos(svc, repo, wsID, projID, col1, col2)

			res, err := svc.MoveIssue(ctx, wsID, actorID, moveID, issue.MoveIssueInput{
				TargetColumnID: targetCol,
				NewPosition:    newPos,
				Version:        1,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.expectRebalanced, res.Rebalanced)
			assert.Equal(t, tc.expectedFinalPos, res.Issue.Position)
			assert.Equal(t, 2, res.Issue.Version)
			assert.Equal(t, targetCol, res.Issue.ColumnID)

			if tc.expectRebalanced {
				require.Len(t, res.ColumnPositions, len(tc.expectedAllPos))
				for i, expectedPos := range tc.expectedAllPos {
					assert.Equal(t, expectedPos, res.ColumnPositions[i].Position)
				}
				// Verify persisted issue in repository matches returned position
				fetched, err := repo.GetIssueByID(ctx, wsID, moveID)
				require.NoError(t, err)
				assert.Equal(t, tc.expectedFinalPos, fetched.Position)
			} else {
				assert.Empty(t, res.ColumnPositions)
			}
		})
	}
}

func TestService_MoveIssue_OCC_WIP_And_Activity(t *testing.T) {
	ctx := context.Background()
	actorID := "user-reporter"

	t.Run("cross-column move increments version and logs ISSUE_MOVED", func(t *testing.T) {
		svc, repo, wsID, projID, col1, _ := setupIssueTestFixtures(t)
		col2 := "col-in-progress"
		repo.SetColumn(&domain.Column{
			ID:          col2,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "In Progress",
			Category:    "started",
			Position:    2000.0,
		})

		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Cross column task",
			ColumnID: col1,
		})
		require.NoError(t, err)
		assert.Equal(t, 1, created.Version)

		res, err := svc.MoveIssue(ctx, wsID, actorID, created.ID, issue.MoveIssueInput{
			TargetColumnID: col2,
			NewPosition:    1000.0,
			Version:        1,
		})
		require.NoError(t, err)
		assert.Equal(t, 2, res.Issue.Version)
		assert.Equal(t, "In Progress", res.Issue.ColumnName)

		logs, err := repo.GetIssueActivityLogs(ctx, wsID, created.ID)
		require.NoError(t, err)
		require.Len(t, logs, 2) // ISSUE_CREATED + ISSUE_MOVED
		movedLog := logs[1]
		assert.Equal(t, "ISSUE_MOVED", movedLog.ActionType)
		assert.Equal(t, col1, movedLog.Metadata["from_column_id"])
		assert.Equal(t, "Todo", movedLog.Metadata["from_column_name"])
		assert.Equal(t, col2, movedLog.Metadata["to_column_id"])
		assert.Equal(t, "In Progress", movedLog.Metadata["to_column_name"])
		assert.Equal(t, "In Progress", movedLog.Metadata["target_column_name"])
		assert.Equal(t, created.Key, movedLog.Metadata["issue_key"])
	})

	t.Run("same-column reorder increments version without ISSUE_MOVED log", func(t *testing.T) {
		svc, repo, wsID, projID, col1, _ := setupIssueTestFixtures(t)
		i1, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "One", ColumnID: col1})
		require.NoError(t, err)
		_, err = svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{Title: "Two", ColumnID: col1})
		require.NoError(t, err)

		res, err := svc.MoveIssue(ctx, wsID, actorID, i1.ID, issue.MoveIssueInput{
			TargetColumnID: col1,
			NewPosition:    3000.0,
			Version:        i1.Version,
		})
		require.NoError(t, err)
		assert.Equal(t, 2, res.Issue.Version)
		assert.Equal(t, 3000.0, res.Issue.Position)

		logs, err := repo.GetIssueActivityLogs(ctx, wsID, i1.ID)
		require.NoError(t, err)
		require.Len(t, logs, 1) // Only ISSUE_CREATED
		assert.Equal(t, "ISSUE_CREATED", logs[0].ActionType)
	})

	t.Run("stale version returns ErrConflict with CurrentIssue and mutates nothing", func(t *testing.T) {
		svc, repo, wsID, projID, col1, _ := setupIssueTestFixtures(t)
		col2 := "col-in-progress"
		repo.SetColumn(&domain.Column{
			ID:          col2,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "In Progress",
			Category:    "started",
			Position:    2000.0,
		})

		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Concurrent card",
			ColumnID: col1,
		})
		require.NoError(t, err)

		// First move succeeds (version 1 -> 2)
		_, err = svc.MoveIssue(ctx, wsID, actorID, created.ID, issue.MoveIssueInput{
			TargetColumnID: col2,
			NewPosition:    1000.0,
			Version:        1,
		})
		require.NoError(t, err)

		// Second move with stale version 1 fails
		_, err = svc.MoveIssue(ctx, wsID, actorID, created.ID, issue.MoveIssueInput{
			TargetColumnID: col1,
			NewPosition:    500.0,
			Version:        1,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrConflict)

		var conflictErr *domain.ConflictError
		require.True(t, errors.As(err, &conflictErr))
		require.NotNil(t, conflictErr.CurrentIssue)
		assert.Equal(t, 2, conflictErr.CurrentIssue.Version)
		assert.Equal(t, col2, conflictErr.CurrentIssue.ColumnID)

		// Verify DB state unchanged after failed move
		latest, err := repo.GetIssueByID(ctx, wsID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, 2, latest.Version)
		assert.Equal(t, col2, latest.ColumnID)
		assert.Equal(t, 1000.0, latest.Position)
	})

	t.Run("moving into column at WIP limit returns ErrWIPLimitExceeded", func(t *testing.T) {
		svc, repo, wsID, projID, col1, _ := setupIssueTestFixtures(t)
		colLimited := "col-review"
		repo.SetColumn(&domain.Column{
			ID:          colLimited,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "In Review",
			Category:    "started",
			Position:    3000.0,
			WipLimit:    1,
		})

		_, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Occupying card",
			ColumnID: colLimited,
		})
		require.NoError(t, err)

		candidate, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Blocked card",
			ColumnID: col1,
		})
		require.NoError(t, err)

		_, err = svc.MoveIssue(ctx, wsID, actorID, candidate.ID, issue.MoveIssueInput{
			TargetColumnID: colLimited,
			NewPosition:    2000.0,
			Version:        candidate.Version,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrWIPLimitExceeded)
		assert.Contains(t, err.Error(), "In Review")
		assert.Contains(t, err.Error(), "1")

		// Same-column reorder in a full WIP column is allowed
		sameColTarget, err := repo.GetIssueByID(ctx, wsID, candidate.ID)
		require.NoError(t, err)
		assert.Equal(t, col1, sameColTarget.ColumnID)
		assert.Equal(t, 1, sameColTarget.Version)
	})
}

func TestService_UpdateIssue(t *testing.T) {
	ctx := context.Background()
	actorID := "user-reporter"

	strPtr := func(s string) *string { return &s }

	t.Run("partial updates and clearing assignee to null with activity logging", func(t *testing.T) {
		svc, repo, wsID, projID, col1, memberID := setupIssueTestFixtures(t)
		col2 := "col-done"
		repo.SetColumn(&domain.Column{
			ID:          col2,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "Done",
			Category:    "completed",
			Position:    2000.0,
		})

		desc := "Initial description"
		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:       "Original title",
			Description: &desc,
			ColumnID:    col1,
			Priority:    "low",
			AssigneeID:  &memberID,
		})
		require.NoError(t, err)

		// 1. Update title, priority, column, and clear assignee to nil
		updated, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			Title:          strPtr("Updated title"),
			SetDescription: true,
			Description:    nil,
			Priority:       strPtr("urgent"),
			SetAssigneeID:  true,
			AssigneeID:     nil,
			ColumnID:       strPtr(col2),
			Version:        1,
		})
		require.NoError(t, err)
		assert.Equal(t, "Updated title", updated.Title)
		assert.Nil(t, updated.Description)
		assert.Equal(t, "urgent", updated.Priority)
		assert.Nil(t, updated.AssigneeID)
		assert.Equal(t, col2, updated.ColumnID)
		assert.Equal(t, 2, updated.Version)

		logs, err := repo.GetIssueActivityLogs(ctx, wsID, created.ID)
		require.NoError(t, err)
		actionTypes := make(map[string]*domain.ActivityLog)
		for _, l := range logs {
			actionTypes[l.ActionType] = l
		}
		require.Contains(t, actionTypes, "ISSUE_MOVED")
		require.Contains(t, actionTypes, "PRIORITY_CHANGED")
		require.Contains(t, actionTypes, "ASSIGNEE_CHANGED")
		require.Contains(t, actionTypes, "ISSUE_UPDATED")

		assert.Equal(t, "low", actionTypes["PRIORITY_CHANGED"].Metadata["from_priority"])
		assert.Equal(t, "urgent", actionTypes["PRIORITY_CHANGED"].Metadata["to_priority"])
		assert.Equal(t, memberID, actionTypes["ASSIGNEE_CHANGED"].Metadata["from_assignee_id"])
		assert.Nil(t, actionTypes["ASSIGNEE_CHANGED"].Metadata["to_assignee_id"])
		assert.Equal(t, []string{"title", "description"}, actionTypes["ISSUE_UPDATED"].Metadata["updated_fields"])

		// 2. Partial update omitting assignee preserves nil (or set value)
		reassigned, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			SetAssigneeID: true,
			AssigneeID:    &memberID,
			Version:       2,
		})
		require.NoError(t, err)
		require.NotNil(t, reassigned.AssigneeID)
		assert.Equal(t, memberID, *reassigned.AssigneeID)
		assert.Equal(t, 3, reassigned.Version)

		titleOnly, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			Title:   strPtr("Title only"),
			Version: 3,
		})
		require.NoError(t, err)
		require.NotNil(t, titleOnly.AssigneeID)
		assert.Equal(t, memberID, *titleOnly.AssigneeID)
		assert.Equal(t, "Title only", titleOnly.Title)
		assert.Equal(t, 4, titleOnly.Version)
	})

	t.Run("OCC conflict, WIP limit, and validation errors", func(t *testing.T) {
		svc, repo, wsID, projID, col1, _ := setupIssueTestFixtures(t)
		colLimited := "col-limited"
		repo.SetColumn(&domain.Column{
			ID:          colLimited,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "Limited",
			Category:    "started",
			Position:    2000.0,
			WipLimit:    1,
		})

		_, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Occupant",
			ColumnID: colLimited,
		})
		require.NoError(t, err)

		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Target issue",
			ColumnID: col1,
		})
		require.NoError(t, err)

		// Table-driven error assertions
		errCases := []struct {
			name        string
			input       issue.UpdateIssueInput
			expectedErr error
		}{
			{
				name:        "stale version conflict",
				input:       issue.UpdateIssueInput{Title: strPtr("Stale"), Version: 99},
				expectedErr: domain.ErrConflict,
			},
			{
				name:        "invalid version < 1",
				input:       issue.UpdateIssueInput{Title: strPtr("Bad ver"), Version: 0},
				expectedErr: domain.ErrInvalidInput,
			},
			{
				name:        "empty title",
				input:       issue.UpdateIssueInput{Title: strPtr("   "), Version: 1},
				expectedErr: domain.ErrInvalidInput,
			},
			{
				name:        "invalid priority",
				input:       issue.UpdateIssueInput{Priority: strPtr("blocker"), Version: 1},
				expectedErr: domain.ErrInvalidInput,
			},
			{
				name:        "non-member assignee",
				input:       issue.UpdateIssueInput{SetAssigneeID: true, AssigneeID: strPtr("stranger"), Version: 1},
				expectedErr: domain.ErrInvalidAssignee,
			},
			{
				name:        "WIP limit exceeded on column change",
				input:       issue.UpdateIssueInput{ColumnID: strPtr(colLimited), Version: 1},
				expectedErr: domain.ErrWIPLimitExceeded,
			},
		}

		for _, tc := range errCases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, tc.input)
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
				if errors.Is(tc.expectedErr, domain.ErrConflict) {
					var ce *domain.ConflictError
					require.True(t, errors.As(err, &ce))
					require.NotNil(t, ce.CurrentIssue)
					assert.Equal(t, 1, ce.CurrentIssue.Version)
				}
			})
		}
	})
}

type recordingPublisher struct {
	mu     sync.Mutex
	events []realtime.Event
	err    error
}

func (p *recordingPublisher) Publish(_ context.Context, evt realtime.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	p.events = append(p.events, evt)
	return nil
}

func (p *recordingPublisher) snapshot() []realtime.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]realtime.Event, len(p.events))
	copy(out, p.events)
	return out
}

func (p *recordingPublisher) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = nil
}

func TestService_RealtimeEventPublishing(t *testing.T) {
	ctx := context.Background()
	actorID := "user-actor"
	strPtr := func(s string) *string { return &s }

	t.Run("publishes events after committed Create, Move (with and without rebalance), and Update", func(t *testing.T) {
		svc, repo, wsID, projID, colID, _ := setupIssueTestFixtures(t)
		col2 := "col-wip-limited"
		repo.SetColumn(&domain.Column{
			ID:          col2,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "In Progress",
			Category:    "started",
			Position:    2000.0,
			WipLimit:    5,
		})

		pub := &recordingPublisher{}
		svc.SetEventPublisher(pub)

		mutCreate := "mut-create-1"
		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:            "Realtime Issue 1",
			ColumnID:         colID,
			Priority:         "high",
			ClientMutationID: &mutCreate,
		})
		require.NoError(t, err)

		events := pub.snapshot()
		require.Len(t, events, 1)
		assert.Equal(t, realtime.EventIssueCreated, events[0].Event)
		assert.Equal(t, wsID, events[0].WorkspaceID)
		assert.Equal(t, projID, events[0].ProjectID)
		assert.Equal(t, actorID, events[0].ActorID)
		require.NotNil(t, events[0].ClientMutationID)
		assert.Equal(t, mutCreate, *events[0].ClientMutationID)
		dataMap, ok := events[0].Data.(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, created, dataMap["issue"])
		pub.reset()

		// Move without rebalance
		mutMove := "mut-move-1"
		moved, err := svc.MoveIssue(ctx, wsID, actorID, created.ID, issue.MoveIssueInput{
			TargetColumnID:   col2,
			NewPosition:      1000.0,
			Version:          created.Version,
			ClientMutationID: &mutMove,
		})
		require.NoError(t, err)
		require.False(t, moved.Rebalanced)

		events = pub.snapshot()
		require.Len(t, events, 1)
		assert.Equal(t, realtime.EventIssueMoved, events[0].Event)
		assert.Equal(t, &mutMove, events[0].ClientMutationID)
		moveData := events[0].Data.(map[string]interface{})
		assert.Equal(t, moved.Issue.ID, moveData["issue_id"])
		assert.Equal(t, col2, moveData["column_id"])
		assert.Equal(t, moved.Issue.Position, moveData["position"])
		assert.Equal(t, moved.Issue.Version, moveData["version"])
		pub.reset()

		// Create another issue in col2 at pos 2000, then move created to 1000.00001 to trigger rebalance (< 0.0001 gap)
		second, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Realtime Issue 2",
			ColumnID: col2,
		})
		require.NoError(t, err)
		pub.reset()

		mutRebalance := "mut-rebalance-1"
		rebalancedMove, err := svc.MoveIssue(ctx, wsID, actorID, second.ID, issue.MoveIssueInput{
			TargetColumnID:   col2,
			NewPosition:      1000.00001,
			Version:          second.Version,
			ClientMutationID: &mutRebalance,
		})
		require.NoError(t, err)
		require.True(t, rebalancedMove.Rebalanced)

		events = pub.snapshot()
		require.Len(t, events, 2)
		assert.Equal(t, realtime.EventIssueMoved, events[0].Event)
		assert.Equal(t, realtime.EventBoardRebalanced, events[1].Event)
		rebData := events[1].Data.(map[string]interface{})
		assert.Equal(t, col2, rebData["column_id"])
		assert.Equal(t, rebalancedMove.ColumnPositions, rebData["positions"])
		pub.reset()

		// Update issue
		mutUpdate := "mut-update-1"
		updated, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			Title:            strPtr("Updated Realtime Title"),
			Version:          moved.Issue.Version,
			ClientMutationID: &mutUpdate,
		})
		require.NoError(t, err)

		events = pub.snapshot()
		require.Len(t, events, 1)
		assert.Equal(t, realtime.EventIssueUpdated, events[0].Event)
		assert.Equal(t, &mutUpdate, events[0].ClientMutationID)
		updData := events[0].Data.(map[string]interface{})
		assert.Equal(t, updated, updData["issue"])
		assert.Equal(t, []string{"title"}, updData["changed_fields"])
	})

	t.Run("failed or rolled-back transactions publish zero events", func(t *testing.T) {
		svc, repo, wsID, projID, colID, _ := setupIssueTestFixtures(t)
		colLimited := "col-wip-1"
		repo.SetColumn(&domain.Column{
			ID:          colLimited,
			WorkspaceID: wsID,
			ProjectID:   projID,
			Name:        "Limited",
			Category:    "started",
			Position:    2000.0,
			WipLimit:    1,
		})

		_, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Occupant",
			ColumnID: colLimited,
		})
		require.NoError(t, err)

		target, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Target",
			ColumnID: colID,
		})
		require.NoError(t, err)

		pub := &recordingPublisher{}
		svc.SetEventPublisher(pub)

		tests := []struct {
			name        string
			run         func() error
			expectedErr error
		}{
			{
				name: "409 version conflict on MoveIssue publishes no events",
				run: func() error {
					_, err := svc.MoveIssue(ctx, wsID, actorID, target.ID, issue.MoveIssueInput{
						TargetColumnID: colID,
						NewPosition:    500.0,
						Version:        999,
					})
					return err
				},
				expectedErr: domain.ErrConflict,
			},
			{
				name: "422 WIP limit exceeded on MoveIssue publishes no events",
				run: func() error {
					_, err := svc.MoveIssue(ctx, wsID, actorID, target.ID, issue.MoveIssueInput{
						TargetColumnID: colLimited,
						NewPosition:    1500.0,
						Version:        target.Version,
					})
					return err
				},
				expectedErr: domain.ErrWIPLimitExceeded,
			},
			{
				name: "409 version conflict on UpdateIssue publishes no events",
				run: func() error {
					_, err := svc.UpdateIssue(ctx, wsID, actorID, target.ID, issue.UpdateIssueInput{
						Title:   strPtr("Conflicting Edit"),
						Version: 999,
					})
					return err
				},
				expectedErr: domain.ErrConflict,
			},
			{
				name: "422 WIP limit exceeded on UpdateIssue publishes no events",
				run: func() error {
					_, err := svc.UpdateIssue(ctx, wsID, actorID, target.ID, issue.UpdateIssueInput{
						ColumnID: strPtr(colLimited),
						Version:  target.Version,
					})
					return err
				},
				expectedErr: domain.ErrWIPLimitExceeded,
			},
			{
				name: "404 NotFound on UpdateIssue publishes no events",
				run: func() error {
					_, err := svc.UpdateIssue(ctx, wsID, actorID, "missing-issue-id", issue.UpdateIssueInput{
						Title:   strPtr("Ghost"),
						Version: 1,
					})
					return err
				},
				expectedErr: domain.ErrNotFound,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pub.reset()
				err := tc.run()
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
				assert.Empty(t, pub.snapshot())
			})
		}
	})

	t.Run("publish failure logs warning and still returns committed result", func(t *testing.T) {
		svc, _, wsID, projID, colID, _ := setupIssueTestFixtures(t)
		svc.SetEventPublisher(&recordingPublisher{err: errors.New("redis down")})

		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Committed despite redis error",
			ColumnID: colID,
		})
		require.NoError(t, err)
		require.NotNil(t, created)
		assert.Equal(t, "Committed despite redis error", created.Title)

		moved, err := svc.MoveIssue(ctx, wsID, actorID, created.ID, issue.MoveIssueInput{
			TargetColumnID: colID,
			NewPosition:    500.0,
			Version:        created.Version,
		})
		require.NoError(t, err)
		require.NotNil(t, moved)

		updated, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			Title:   strPtr("Updated despite redis error"),
			Version: moved.Issue.Version,
		})
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.Equal(t, "Updated despite redis error", updated.Title)
	})
}

func TestService_CycleAssignment(t *testing.T) {
	ctx := context.Background()
	actorID := "user-reporter"

	t.Run("create and update issue cycle assignment with completed-cycle guard and OCC", func(t *testing.T) {
		svc, repo, wsID, projID, colID, _ := setupIssueTestFixtures(t)
		activeCycleID := "cyc-active"
		upcomingCycleID := "cyc-upcoming"
		completedCycleID := "cyc-completed"
		otherProjCycleID := "cyc-other-proj"

		repo.SetCycle(&domain.Cycle{ID: activeCycleID, WorkspaceID: wsID, ProjectID: projID, Name: "Active", Status: domain.CycleStatusActive})
		repo.SetCycle(&domain.Cycle{ID: upcomingCycleID, WorkspaceID: wsID, ProjectID: projID, Name: "Upcoming", Status: domain.CycleStatusUpcoming})
		repo.SetCycle(&domain.Cycle{ID: completedCycleID, WorkspaceID: wsID, ProjectID: projID, Name: "Completed", Status: domain.CycleStatusCompleted})
		repo.SetCycle(&domain.Cycle{ID: otherProjCycleID, WorkspaceID: wsID, ProjectID: "other-project", Name: "Other", Status: domain.CycleStatusActive})

		// Creating issue directly into a completed cycle fails with 422 ErrCompletedCycleAssignment
		_, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Blocked Create",
			ColumnID: colID,
			CycleID:  &completedCycleID,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrCompletedCycleAssignment)

		// Creating issue into active cycle succeeds
		created, err := svc.CreateIssue(ctx, wsID, projID, actorID, issue.CreateIssueInput{
			Title:    "Cycle Issue",
			ColumnID: colID,
			CycleID:  &activeCycleID,
		})
		require.NoError(t, err)
		require.NotNil(t, created.CycleID)
		assert.Equal(t, activeCycleID, *created.CycleID)

		// Assigning to completed cycle via UpdateIssue fails with 422 ErrCompletedCycleAssignment
		_, err = svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			SetCycleID: true,
			CycleID:    &completedCycleID,
			Version:    created.Version,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrCompletedCycleAssignment)

		// Cross-project cycle rejected
		_, err = svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			SetCycleID: true,
			CycleID:    &otherProjCycleID,
			Version:    created.Version,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrInvalidInput)

		// Reassigning to upcoming cycle bumps OCC version & logs ISSUE_CYCLE_CHANGED
		pub := &recordingPublisher{}
		svc.SetEventPublisher(pub)
		reassigned, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			SetCycleID: true,
			CycleID:    &upcomingCycleID,
			Version:    created.Version,
		})
		require.NoError(t, err)
		assert.Equal(t, created.Version+1, reassigned.Version)
		require.NotNil(t, reassigned.CycleID)
		assert.Equal(t, upcomingCycleID, *reassigned.CycleID)

		events := pub.snapshot()
		require.Len(t, events, 1)
		assert.Equal(t, realtime.EventIssueUpdated, events[0].Event)

		// Stale version fails with 409 ConflictError
		_, err = svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			SetCycleID: true,
			CycleID:    &activeCycleID,
			Version:    created.Version,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrConflict)

		// Unassigning (cycle_id = nil) from any cycle (even completed) succeeds
		repo.SetCycle(&domain.Cycle{ID: upcomingCycleID, WorkspaceID: wsID, ProjectID: projID, Name: "Upcoming", Status: domain.CycleStatusCompleted})
		unassigned, err := svc.UpdateIssue(ctx, wsID, actorID, created.ID, issue.UpdateIssueInput{
			SetCycleID: true,
			CycleID:    nil,
			Version:    reassigned.Version,
		})
		require.NoError(t, err)
		assert.Nil(t, unassigned.CycleID)

		logs, err := svc.GetIssueWithTimeline(ctx, wsID, created.ID)
		require.NoError(t, err)
		foundCycleLog := false
		for _, l := range logs.ActivityLogs {
			if l.ActionType == "ISSUE_CYCLE_CHANGED" {
				foundCycleLog = true
				break
			}
		}
		assert.True(t, foundCycleLog, "expected ISSUE_CYCLE_CHANGED in activity logs")
	})
}

func TestService_Comments_Lifecycle_Ownership_And_ImmutableAuditLog(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	ctx := context.Background()
	svc, repo, wsID, projID, colID, _ := setupIssueTestFixtures(t)
	pub := &recordingPublisher{}
	svc.SetEventPublisher(pub)

	authorID := "user-author"
	otherMemberID := "user-other-member"
	adminID := "user-admin"
	ownerID := "user-owner"
	repo.SetUser(&domain.UserSummary{ID: authorID, FullName: "Author User", Email: "author@acme.dev"})

	createdIssue, err := svc.CreateIssue(ctx, wsID, projID, authorID, issue.CreateIssueInput{
		Title:    "Commentable Issue",
		ColumnID: colID,
	})
	require.NoError(t, err)
	pub.reset()

	// Create comment -> appends COMMENT_ADDED in activity_logs + publishes COMMENT_CREATED
	comment, err := svc.CreateComment(ctx, wsID, createdIssue.ID, authorID, "Initial review note", strPtr("mut-c1"))
	require.NoError(t, err)
	assert.Equal(t, "Initial review note", comment.Body)
	require.NotNil(t, comment.Author)
	assert.Equal(t, "Author User", comment.Author.FullName)

	events := pub.snapshot()
	require.Len(t, events, 1)
	assert.Equal(t, realtime.EventCommentCreated, events[0].Event)

	// UpdateComment authorization table: only author succeeds; non-author/admin/owner get ErrForbidden
	updateTests := []struct {
		name    string
		actorID string
		wantErr error
	}{
		{name: "author can edit own comment", actorID: authorID},
		{name: "other member cannot edit comment", actorID: otherMemberID, wantErr: domain.ErrForbidden},
		{name: "admin cannot edit someone else's comment", actorID: adminID, wantErr: domain.ErrForbidden},
		{name: "owner cannot edit someone else's comment", actorID: ownerID, wantErr: domain.ErrForbidden},
	}

	for _, tc := range updateTests {
		t.Run(tc.name, func(t *testing.T) {
			pub.reset()
			updated, err := svc.UpdateComment(ctx, wsID, createdIssue.ID, comment.ID, tc.actorID, "Edited comment body", strPtr("mut-c2"))
			if tc.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, pub.snapshot())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "Edited comment body", updated.Body)
			evts := pub.snapshot()
			require.Len(t, evts, 1)
			assert.Equal(t, realtime.EventCommentUpdated, evts[0].Event)
		})
	}

	// Verify immutable COMMENT_ADDED in activity_logs was NOT modified
	timeline, err := svc.GetIssueWithTimeline(ctx, wsID, createdIssue.ID)
	require.NoError(t, err)
	require.Len(t, timeline.Comments, 1)
	assert.Equal(t, "Edited comment body", timeline.Comments[0].Body)
	var commentAddedLog *domain.ActivityLog
	for _, l := range timeline.ActivityLogs {
		if l.ActionType == "COMMENT_ADDED" {
			commentAddedLog = l
			break
		}
	}
	require.NotNil(t, commentAddedLog)
	require.NotNil(t, commentAddedLog.Body)
	assert.Equal(t, "Initial review note", *commentAddedLog.Body)

	// DeleteComment authorization table
	t.Run("non-author member cannot delete comment", func(t *testing.T) {
		err := svc.DeleteComment(ctx, wsID, createdIssue.ID, comment.ID, otherMemberID, domain.RoleMember, nil)
		assert.ErrorIs(t, err, domain.ErrForbidden)
	})

	t.Run("non-author viewer cannot delete comment", func(t *testing.T) {
		err := svc.DeleteComment(ctx, wsID, createdIssue.ID, comment.ID, "user-viewer", domain.RoleViewer, nil)
		assert.ErrorIs(t, err, domain.ErrForbidden)
	})

	t.Run("admin can delete another user's comment without deleting COMMENT_ADDED audit log", func(t *testing.T) {
		pub.reset()
		err := svc.DeleteComment(ctx, wsID, createdIssue.ID, comment.ID, adminID, domain.RoleAdmin, strPtr("mut-del"))
		require.NoError(t, err)

		evts := pub.snapshot()
		require.Len(t, evts, 1)
		assert.Equal(t, realtime.EventCommentDeleted, evts[0].Event)

		after, err := svc.GetIssueWithTimeline(ctx, wsID, createdIssue.ID)
		require.NoError(t, err)
		assert.Empty(t, after.Comments)
		foundImmutableLog := false
		for _, l := range after.ActivityLogs {
			if l.ActionType == "COMMENT_ADDED" {
				foundImmutableLog = true
				break
			}
		}
		assert.True(t, foundImmutableLog, "immutable COMMENT_ADDED audit log must remain after comment deletion")
	})
}
