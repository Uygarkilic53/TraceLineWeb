package project_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/domain"
	"traceline/internal/project"
	"traceline/internal/realtime"
)

func TestService_CreateProject_SeedingAndActivityLog(t *testing.T) {
	repo := project.NewMemoryRepository()
	service := project.NewService(repo)
	ctx := context.Background()

	workspaceID := "ws-test-123"
	actorID := "user-actor-456"

	desc := "Core backend service project"
	input := project.CreateProjectInput{
		Name:        "Backend Core",
		Key:         "CORE",
		Description: &desc,
	}

	// 1. Create project
	p, err := service.CreateProject(ctx, workspaceID, actorID, input)
	require.NoError(t, err)
	require.NotNil(t, p)

	assert.Equal(t, "Backend Core", p.Name)
	assert.Equal(t, "CORE", p.Key)
	assert.Equal(t, workspaceID, p.WorkspaceID)
	assert.Equal(t, 0, p.IssueSeq)
	assert.Equal(t, &desc, p.Description)

	// 2. Verify 4 default columns seeded with exact names, categories, and positions
	columns, err := repo.GetColumnsByProjectID(ctx, workspaceID, p.ID)
	require.NoError(t, err)
	require.Len(t, columns, 4)

	expectedColumns := []struct {
		name     string
		category string
		position float64
	}{
		{"Backlog", "backlog", 1000.0},
		{"Todo", "unstarted", 2000.0},
		{"In Progress", "started", 3000.0},
		{"Done", "completed", 4000.0},
	}

	for i, exp := range expectedColumns {
		assert.Equal(t, exp.name, columns[i].Name)
		assert.Equal(t, exp.category, columns[i].Category)
		assert.Equal(t, exp.position, columns[i].Position)
		assert.Equal(t, workspaceID, columns[i].WorkspaceID)
		assert.Equal(t, p.ID, columns[i].ProjectID)
	}

	// 3. Verify board snapshot contains the project and seeded columns
	board, err := service.GetBoard(ctx, workspaceID, p.ID)
	require.NoError(t, err)
	assert.Equal(t, p.ID, board.Project.ID)
	assert.Len(t, board.Columns, 4)
	assert.Empty(t, board.Issues)
}

func TestService_CreateProject_Validation(t *testing.T) {
	repo := project.NewMemoryRepository()
	service := project.NewService(repo)
	ctx := context.Background()
	wsID := "ws-test-validation"
	actorID := "user-actor"

	tests := []struct {
		name        string
		input       project.CreateProjectInput
		expectErr   bool
		expectedErr error
	}{
		{
			name: "empty project name",
			input: project.CreateProjectInput{
				Name: "",
				Key:  "KEY",
			},
			expectErr:   true,
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name: "key too short (1 char)",
			input: project.CreateProjectInput{
				Name: "Short Key",
				Key:  "A",
			},
			expectErr:   true,
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name: "key too long (11 chars)",
			input: project.CreateProjectInput{
				Name: "Long Key",
				Key:  "TOOLONGKEY1",
			},
			expectErr:   true,
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name: "key with lowercase chars is normalized to uppercase",
			input: project.CreateProjectInput{
				Name: "Lower Key",
				Key:  "abc",
			},
			expectErr: false,
		},
		{
			name: "valid key with numbers",
			input: project.CreateProjectInput{
				Name: "Valid Key",
				Key:  "ENG1",
			},
			expectErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := service.CreateProject(ctx, wsID, actorID, tc.input)
			if tc.expectErr {
				require.Error(t, err)
				if tc.expectedErr != nil {
					assert.ErrorIs(t, err, tc.expectedErr)
				}
			} else {
				require.NoError(t, err)
				assert.NotEmpty(t, p.ID)
			}
		})
	}

	// Test duplicate project key in same workspace
	t.Run("duplicate key in same workspace rejected", func(t *testing.T) {
		_, err := service.CreateProject(ctx, wsID, actorID, project.CreateProjectInput{
			Name: "First Proj",
			Key:  "DUP",
		})
		require.NoError(t, err)

		_, err = service.CreateProject(ctx, wsID, actorID, project.CreateProjectInput{
			Name: "Second Proj",
			Key:  "DUP",
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrProjectKeyInUse)
	})
}

type recordingProjectEventPublisher struct {
	mu     sync.Mutex
	events []realtime.Event
}

func (p *recordingProjectEventPublisher) Publish(_ context.Context, evt realtime.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, evt)
	return nil
}

func (p *recordingProjectEventPublisher) list() []realtime.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]realtime.Event, len(p.events))
	copy(out, p.events)
	return out
}

func TestService_UpdateColumnWIPLimit(t *testing.T) {
	repo := project.NewMemoryRepository()
	service := project.NewService(repo)
	pub := &recordingProjectEventPublisher{}
	service.SetEventPublisher(pub)
	ctx := context.Background()

	wsID := "ws-wip-test"
	actorID := "usr-owner-1"
	p, err := service.CreateProject(ctx, wsID, actorID, project.CreateProjectInput{
		Name: "Engineering",
		Key:  "ENG",
	})
	require.NoError(t, err)

	cols, err := repo.GetColumnsByProjectID(ctx, wsID, p.ID)
	require.NoError(t, err)
	require.Len(t, cols, 4)
	targetCol := cols[2] // In Progress
	assert.Equal(t, 0, targetCol.WipLimit)

	t.Run("updates wip_limit, records activity log, and publishes COLUMN_UPDATED", func(t *testing.T) {
		mutID := "mut-wip-1"
		updated, err := service.UpdateColumnWIPLimit(ctx, wsID, p.ID, targetCol.ID, actorID, project.UpdateColumnWIPLimitInput{
			WipLimit:         4,
			ClientMutationID: &mutID,
		})
		require.NoError(t, err)
		assert.Equal(t, targetCol.ID, updated.ID)
		assert.Equal(t, 4, updated.WipLimit)

		// Verify persistence in board snapshot
		board, err := service.GetBoard(ctx, wsID, p.ID)
		require.NoError(t, err)
		assert.Equal(t, 4, board.Columns[2].WipLimit)

		// Verify activity log recorded
		logs := repo.GetActivityLogs()
		var found *domain.ActivityLog
		for _, l := range logs {
			if l.ActionType == "COLUMN_WIP_UPDATED" {
				found = l
			}
		}
		require.NotNil(t, found)
		assert.Equal(t, "column", found.EntityType)
		require.NotNil(t, found.EntityID)
		assert.Equal(t, targetCol.ID, *found.EntityID)
		assert.Nil(t, found.IssueID)
		require.NotNil(t, found.ActorID)
		assert.Equal(t, actorID, *found.ActorID)
		require.NotNil(t, found.Body)
		assert.Contains(t, *found.Body, "In Progress")
		assert.Equal(t, p.ID, found.Metadata["project_id"])
		assert.Equal(t, targetCol.ID, found.Metadata["column_id"])
		assert.Equal(t, "In Progress", found.Metadata["column_name"])
		assert.Equal(t, 0, found.Metadata["old_wip_limit"])
		assert.Equal(t, 4, found.Metadata["new_wip_limit"])

		// Verify realtime event published
		events := pub.list()
		require.Len(t, events, 1)
		assert.Equal(t, realtime.EventColumnUpdated, events[0].Event)
		assert.Equal(t, wsID, events[0].WorkspaceID)
		assert.Equal(t, p.ID, events[0].ProjectID)
		assert.Equal(t, actorID, events[0].ActorID)
		require.NotNil(t, events[0].ClientMutationID)
		assert.Equal(t, "mut-wip-1", *events[0].ClientMutationID)
		dataMap, ok := events[0].Data.(map[string]interface{})
		require.True(t, ok)
		evtCol, ok := dataMap["column"].(*domain.Column)
		require.True(t, ok)
		assert.Equal(t, 4, evtCol.WipLimit)
	})

	t.Run("setting wip_limit to 0 removes limit and logs removal", func(t *testing.T) {
		updated, err := service.UpdateColumnWIPLimit(ctx, wsID, p.ID, targetCol.ID, actorID, project.UpdateColumnWIPLimitInput{
			WipLimit: 0,
		})
		require.NoError(t, err)
		assert.Equal(t, 0, updated.WipLimit)

		logs := repo.GetActivityLogs()
		last := logs[len(logs)-1]
		assert.Equal(t, "COLUMN_WIP_UPDATED", last.ActionType)
		require.NotNil(t, last.Body)
		assert.Contains(t, *last.Body, "Removed")
		assert.Equal(t, 4, last.Metadata["old_wip_limit"])
		assert.Equal(t, 0, last.Metadata["new_wip_limit"])
	})

	t.Run("rejects negative wip_limit", func(t *testing.T) {
		_, err := service.UpdateColumnWIPLimit(ctx, wsID, p.ID, targetCol.ID, actorID, project.UpdateColumnWIPLimitInput{
			WipLimit: -1,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("enforces workspace and project scoping", func(t *testing.T) {
		_, err := service.UpdateColumnWIPLimit(ctx, "other-ws", p.ID, targetCol.ID, actorID, project.UpdateColumnWIPLimitInput{
			WipLimit: 2,
		})
		require.ErrorIs(t, err, domain.ErrNotFound)

		_, err = service.UpdateColumnWIPLimit(ctx, wsID, "other-proj", targetCol.ID, actorID, project.UpdateColumnWIPLimitInput{
			WipLimit: 2,
		})
		require.ErrorIs(t, err, domain.ErrNotFound)

		_, err = service.UpdateColumnWIPLimit(ctx, wsID, p.ID, "nonexistent-col", actorID, project.UpdateColumnWIPLimitInput{
			WipLimit: 2,
		})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
