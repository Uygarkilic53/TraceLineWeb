package project

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"traceline/internal/domain"
	"traceline/internal/realtime"
)

var labelHexRegex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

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

// CreateLabelInput holds parameters for creating a workspace label.
type CreateLabelInput struct {
	Name     string
	ColorHex string
}

// UpdateLabelInput holds parameters for updating a workspace label.
type UpdateLabelInput struct {
	Name     *string
	ColorHex *string
}

// ListLabels returns all labels scoped to a workspace.
func (s *Service) ListLabels(ctx context.Context, workspaceID string) ([]*domain.Label, error) {
	return s.repo.GetWorkspaceLabels(ctx, workspaceID)
}

// CreateLabel validates and creates a new workspace label.
func (s *Service) CreateLabel(ctx context.Context, workspaceID string, input CreateLabelInput) (*domain.Label, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) < 1 || len(name) > 50 {
		return nil, fmt.Errorf("%w: label name must be between 1 and 50 characters", domain.ErrInvalidInput)
	}
	color := strings.TrimSpace(input.ColorHex)
	if color == "" {
		color = "#6B7280"
	}
	if !labelHexRegex.MatchString(color) {
		return nil, fmt.Errorf("%w: color_hex must be a 6-digit hex color like #6B7280", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	return s.repo.CreateLabel(ctx, &domain.Label{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		Name:        name,
		ColorHex:    strings.ToUpper(color),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
}

// UpdateLabel validates and updates an existing workspace label.
func (s *Service) UpdateLabel(ctx context.Context, workspaceID, labelID string, input UpdateLabelInput) (*domain.Label, error) {
	lid := strings.TrimSpace(labelID)
	if lid == "" {
		return nil, fmt.Errorf("%w: label_id is required", domain.ErrInvalidInput)
	}

	var namePtr *string
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) < 1 || len(trimmed) > 50 {
			return nil, fmt.Errorf("%w: label name must be between 1 and 50 characters", domain.ErrInvalidInput)
		}
		namePtr = &trimmed
	}

	var colorPtr *string
	if input.ColorHex != nil {
		trimmed := strings.TrimSpace(*input.ColorHex)
		if !labelHexRegex.MatchString(trimmed) {
			return nil, fmt.Errorf("%w: color_hex must be a 6-digit hex color like #6B7280", domain.ErrInvalidInput)
		}
		upper := strings.ToUpper(trimmed)
		colorPtr = &upper
	}

	if namePtr == nil && colorPtr == nil {
		return nil, fmt.Errorf("%w: at least one of name or color_hex is required", domain.ErrInvalidInput)
	}

	return s.repo.UpdateLabel(ctx, workspaceID, lid, namePtr, colorPtr, time.Now().UTC())
}

// DeleteLabel deletes a workspace label by ID.
func (s *Service) DeleteLabel(ctx context.Context, workspaceID, labelID string) error {
	lid := strings.TrimSpace(labelID)
	if lid == "" {
		return fmt.Errorf("%w: label_id is required", domain.ErrInvalidInput)
	}
	return s.repo.DeleteLabel(ctx, workspaceID, lid)
}

func isValidColumnCategory(cat string) bool {
	switch cat {
	case "backlog", "unstarted", "started", "completed", "canceled":
		return true
	default:
		return false
	}
}

// UpdateProjectInput contains parameters for updating a project.
type UpdateProjectInput struct {
	Name             *string
	Description      *string
	ClearDescription bool
}

// UpdateProject updates a project's name and/or description.
func (s *Service) UpdateProject(ctx context.Context, workspaceID, projectID, actorUserID string, input UpdateProjectInput) (*domain.Project, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}
	var namePtr *string
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) < 1 || len(trimmed) > 100 {
			return nil, fmt.Errorf("%w: project name must be between 1 and 100 characters", domain.ErrInvalidInput)
		}
		namePtr = &trimmed
	}
	if namePtr == nil && input.Description == nil && !input.ClearDescription {
		return nil, fmt.Errorf("%w: at least one project field is required", domain.ErrInvalidInput)
	}
	return s.repo.UpdateProject(ctx, workspaceID, pid, namePtr, input.Description, input.ClearDescription, actorUserID, time.Now().UTC())
}

// DeleteProject permanently deletes a project and all nested columns/issues.
func (s *Service) DeleteProject(ctx context.Context, workspaceID, projectID string) error {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}
	return s.repo.DeleteProject(ctx, workspaceID, pid)
}

// CreateColumnInput contains parameters to create a new board column.
type CreateColumnInput struct {
	Name             string
	Category         string
	Position         *float64
	WipLimit         *int
	ClientMutationID *string
}

// CreateColumn creates a column inside a project and broadcasts COLUMN_UPDATED.
func (s *Service) CreateColumn(ctx context.Context, workspaceID, projectID, actorUserID string, input CreateColumnInput) (*domain.Column, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}
	name := strings.TrimSpace(input.Name)
	if len(name) < 1 || len(name) > 100 {
		return nil, fmt.Errorf("%w: column name must be between 1 and 100 characters", domain.ErrInvalidInput)
	}
	category := strings.ToLower(strings.TrimSpace(input.Category))
	if !isValidColumnCategory(category) {
		return nil, fmt.Errorf("%w: category must be one of backlog, unstarted, started, completed, canceled", domain.ErrInvalidInput)
	}
	wipLimit := 0
	if input.WipLimit != nil {
		if *input.WipLimit < 0 {
			return nil, fmt.Errorf("%w: wip_limit must be >= 0", domain.ErrInvalidInput)
		}
		wipLimit = *input.WipLimit
	}
	pos := 0.0
	if input.Position != nil {
		pos = *input.Position
	}

	now := time.Now().UTC()
	col := &domain.Column{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		ProjectID:   pid,
		Name:        name,
		Category:    category,
		Position:    pos,
		WipLimit:    wipLimit,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	created, err := s.repo.CreateColumn(ctx, col, actorUserID)
	if err != nil {
		return nil, err
	}
	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventColumnUpdated,
		WorkspaceID:      workspaceID,
		ProjectID:        created.ProjectID,
		ActorID:          actorUserID,
		ClientMutationID: input.ClientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"column": created,
		},
	})
	return created, nil
}

// UpdateColumnInput contains parameters to update a board column.
type UpdateColumnInput struct {
	Name             *string
	Category         *string
	Position         *float64
	WipLimit         *int
	ClientMutationID *string
}

// UpdateColumn updates a column's name, category, position, and/or WIP limit and broadcasts COLUMN_UPDATED.
func (s *Service) UpdateColumn(ctx context.Context, workspaceID, projectID, columnID, actorUserID string, input UpdateColumnInput) (*domain.Column, error) {
	pid := strings.TrimSpace(projectID)
	cid := strings.TrimSpace(columnID)
	if pid == "" || cid == "" {
		return nil, fmt.Errorf("%w: project_id and column_id are required", domain.ErrInvalidInput)
	}

	var namePtr *string
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) < 1 || len(trimmed) > 100 {
			return nil, fmt.Errorf("%w: column name must be between 1 and 100 characters", domain.ErrInvalidInput)
		}
		namePtr = &trimmed
	}
	var catPtr *string
	if input.Category != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*input.Category))
		if !isValidColumnCategory(trimmed) {
			return nil, fmt.Errorf("%w: category must be one of backlog, unstarted, started, completed, canceled", domain.ErrInvalidInput)
		}
		catPtr = &trimmed
	}
	if input.WipLimit != nil && *input.WipLimit < 0 {
		return nil, fmt.Errorf("%w: wip_limit must be >= 0", domain.ErrInvalidInput)
	}
	if namePtr == nil && catPtr == nil && input.Position == nil && input.WipLimit == nil {
		return nil, fmt.Errorf("%w: at least one column field is required", domain.ErrInvalidInput)
	}

	updated, err := s.repo.UpdateColumn(ctx, workspaceID, pid, cid, namePtr, catPtr, input.Position, input.WipLimit, actorUserID, time.Now().UTC())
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

// DeleteColumn deletes an empty column (fails with ErrColumnNotEmpty if any issue remains) and broadcasts COLUMN_DELETED.
func (s *Service) DeleteColumn(ctx context.Context, workspaceID, projectID, columnID, actorUserID string, clientMutationID *string) error {
	pid := strings.TrimSpace(projectID)
	cid := strings.TrimSpace(columnID)
	if pid == "" || cid == "" {
		return fmt.Errorf("%w: project_id and column_id are required", domain.ErrInvalidInput)
	}
	if err := s.repo.DeleteColumn(ctx, workspaceID, pid, cid, actorUserID, time.Now().UTC()); err != nil {
		return err
	}
	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventColumnDeleted,
		WorkspaceID:      workspaceID,
		ProjectID:        pid,
		ActorID:          actorUserID,
		ClientMutationID: clientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"column_id": cid,
		},
	})
	return nil
}
