package project

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"traceline/internal/domain"
	"traceline/internal/realtime"
)

// Service provides business logic for project, column, and board operations.
type Service struct {
	repo      Repository
	publisher realtime.EventPublisher
}

// NewService constructs a new Project Service.
func NewService(repo Repository) *Service {
	return &Service{
		repo:      repo,
		publisher: realtime.NewNoopEventPublisher(),
	}
}

// SetEventPublisher configures the realtime EventPublisher used after committed mutations.
func (s *Service) SetEventPublisher(pub realtime.EventPublisher) {
	if pub == nil {
		s.publisher = realtime.NewNoopEventPublisher()
		return
	}
	s.publisher = pub
}

func (s *Service) publishEvent(ctx context.Context, evt realtime.Event) {
	if s.publisher == nil {
		return
	}
	if evt.Timestamp.IsZero() {
		evt.Timestamp = time.Now().UTC()
	}
	if err := s.publisher.Publish(ctx, evt); err != nil {
		slog.Warn("failed to publish realtime event",
			"event", evt.Event,
			"workspace_id", evt.WorkspaceID,
			"project_id", evt.ProjectID,
			"error", err,
		)
	}
}

// CreateProjectInput contains parameters for creating a project.
type CreateProjectInput struct {
	Name        string
	Key         string
	Description *string
}

// CreateProject provisions a project, seeds 4 default columns, and records the activity.
func (s *Service) CreateProject(ctx context.Context, workspaceID, actorUserID string, input CreateProjectInput) (*domain.Project, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: project name is required", domain.ErrInvalidInput)
	}

	key := strings.ToUpper(strings.TrimSpace(input.Key))
	if !domain.IsValidProjectKey(key) {
		return nil, fmt.Errorf("%w: project key must be 2-10 uppercase alphanumeric characters", domain.ErrInvalidInput)
	}

	projectID := uuid.New().String()
	now := time.Now()

	p := &domain.Project{
		ID:          projectID,
		WorkspaceID: workspaceID,
		Name:        name,
		Key:         key,
		Description: input.Description,
		IssueSeq:    0,
		AccentColor: "#4F46E5",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// Default columns: Backlog (1000.0), Todo (2000.0), In Progress (3000.0), Done (4000.0)
	defaultCols := []struct {
		name     string
		category string
		position float64
	}{
		{"Backlog", "backlog", 1000.0},
		{"Todo", "unstarted", 2000.0},
		{"In Progress", "started", 3000.0},
		{"Done", "completed", 4000.0},
	}

	columns := make([]*domain.Column, 0, len(defaultCols))
	for _, dc := range defaultCols {
		columns = append(columns, &domain.Column{
			ID:          uuid.New().String(),
			WorkspaceID: workspaceID,
			ProjectID:   projectID,
			Name:        dc.name,
			Category:    dc.category,
			Position:    dc.position,
			WipLimit:    0,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}

	body := fmt.Sprintf("Project '%s' (%s) created", name, key)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "project",
		EntityID:    &projectID,
		ActorID:     &actorUserID,
		ActionType:  "PROJECT_CREATED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"name": name,
			"key":  key,
		},
		CreatedAt: now,
	}

	if err := s.repo.CreateProjectWithColumns(ctx, p, columns, activity); err != nil {
		return nil, err
	}

	return p, nil
}

// ListProjects retrieves all projects scoped strictly to the workspace.
func (s *Service) ListProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error) {
	return s.repo.ListProjects(ctx, workspaceID)
}

// GetBoard returns the composite board snapshot for a project.
func (s *Service) GetBoard(ctx context.Context, workspaceID, projectID string) (*domain.BoardResponse, error) {
	proj, err := s.repo.GetProjectByID(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}

	cols, err := s.repo.GetColumnsByProjectID(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}

	issues, err := s.repo.GetIssuesByProjectID(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}

	labels, err := s.repo.GetWorkspaceLabels(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	return &domain.BoardResponse{
		Project: proj,
		Columns: cols,
		Issues:  issues,
		Labels:  labels,
	}, nil
}

// UpdateColumnWIPLimitInput holds parameters for updating a column's WIP limit.
type UpdateColumnWIPLimitInput struct {
	WipLimit         int
	ClientMutationID *string
}

// UpdateColumnWIPLimit validates and updates a column's WIP limit scoped to workspace and project,
// records an audit activity log entry, and broadcasts a COLUMN_UPDATED realtime event.
func (s *Service) UpdateColumnWIPLimit(ctx context.Context, workspaceID, projectID, columnID, actorUserID string, input UpdateColumnWIPLimitInput) (*domain.Column, error) {
	pid := strings.TrimSpace(projectID)
	cid := strings.TrimSpace(columnID)
	if pid == "" || cid == "" {
		return nil, fmt.Errorf("%w: project_id and column_id are required", domain.ErrInvalidInput)
	}
	if input.WipLimit < 0 {
		return nil, fmt.Errorf("%w: wip_limit must be >= 0", domain.ErrInvalidInput)
	}

	updated, err := s.repo.UpdateColumnWIPLimit(ctx, workspaceID, pid, cid, input.WipLimit, actorUserID, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventColumnUpdated,
		WorkspaceID:      workspaceID,
		ProjectID:        updated.ProjectID,
		ActorID:          actorUserID,
		ClientMutationID: input.ClientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"column": updated,
		},
	})

	return updated, nil
}
