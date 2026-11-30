package cycle

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"traceline/internal/domain"
)

// CreateCycleInput holds parameters for creating a new sprint cycle.
type CreateCycleInput struct {
	Name      string
	StartDate *time.Time
	EndDate   *time.Time
	Status    string
}

// UpdateCycleInput holds partial update fields for a sprint cycle.
type UpdateCycleInput struct {
	Name         *string
	SetStartDate bool
	StartDate    *time.Time
	SetEndDate   bool
	EndDate      *time.Time
	Status       *string
}

// Service implements business rules for project cycles.
type Service struct {
	repo Repository
}

// NewService constructs a new Cycle Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// ListCycles returns all cycles for a project with aggregated stats, optionally filtered by status.
func (s *Service) ListCycles(ctx context.Context, workspaceID, projectID string, statusFilter *string) ([]*domain.CycleWithStats, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}

	var normalizedFilter *string
	if statusFilter != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*statusFilter))
		if trimmed != "" {
			if !domain.IsValidCycleStatus(trimmed) {
				return nil, fmt.Errorf("%w: invalid cycle status filter", domain.ErrInvalidInput)
			}
			normalizedFilter = &trimmed
		}
	}

	return s.repo.ListCycles(ctx, workspaceID, projectID, normalizedFilter)
}

// CreateCycle validates inputs and creates a cycle atomically with CYCLE_CREATED audit log.
func (s *Service) CreateCycle(ctx context.Context, workspaceID, projectID, actorUserID string, input CreateCycleInput) (*domain.CycleWithStats, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: cycle name is required", domain.ErrInvalidInput)
	}
	if len(name) > 100 {
		return nil, fmt.Errorf("%w: cycle name exceeds maximum length of 100 characters", domain.ErrInvalidInput)
	}

	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status == "" {
		status = domain.CycleStatusUpcoming
	}
	if !domain.IsValidCycleStatus(status) {
		return nil, fmt.Errorf("%w: invalid cycle status", domain.ErrInvalidInput)
	}
	if status == domain.CycleStatusCompleted {
		return nil, fmt.Errorf("%w: cycles cannot be created directly in completed status", domain.ErrInvalidCycleTransition)
	}

	if input.StartDate != nil && input.EndDate != nil && input.EndDate.Before(*input.StartDate) {
		return nil, fmt.Errorf("%w: end_date must be on or after start_date", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	cycleID := uuid.New().String()
	c := &domain.Cycle{
		ID:          cycleID,
		WorkspaceID: workspaceID,
		ProjectID:   projectID,
		Name:        name,
		StartDate:   copyTimePtr(input.StartDate),
		EndDate:     copyTimePtr(input.EndDate),
		Status:      status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	logEntry := buildCycleActivityLog(
		workspaceID, cycleID, actorUserID,
		"CYCLE_CREATED",
		fmt.Sprintf("Cycle '%s' created", name),
		map[string]interface{}{
			"name":       name,
			"project_id": projectID,
			"status":     status,
		},
		now,
	)

	return s.repo.CreateCycleAtomic(ctx, c, logEntry)
}

// GetCycle returns a single cycle with stats and all its assigned issues.
func (s *Service) GetCycle(ctx context.Context, workspaceID, cycleID string) (*domain.CycleDetailResponse, error) {
	if strings.TrimSpace(cycleID) == "" {
		return nil, fmt.Errorf("%w: cycle_id is required", domain.ErrInvalidInput)
	}
	cws, issues, err := s.repo.GetCycleWithIssues(ctx, workspaceID, cycleID)
	if err != nil {
		return nil, err
	}
	return &domain.CycleDetailResponse{
		Cycle:  cws,
		Issues: issues,
	}, nil
}

// UpdateCycle validates partial updates and strict one-way status transitions (upcoming -> active -> completed).
func (s *Service) UpdateCycle(ctx context.Context, workspaceID, cycleID, actorUserID string, input UpdateCycleInput) (*domain.CycleWithStats, error) {
	if strings.TrimSpace(cycleID) == "" {
		return nil, fmt.Errorf("%w: cycle_id is required", domain.ErrInvalidInput)
	}

	var namePtr *string
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: cycle name cannot be empty", domain.ErrInvalidInput)
		}
		if len(trimmed) > 100 {
			return nil, fmt.Errorf("%w: cycle name exceeds maximum length of 100 characters", domain.ErrInvalidInput)
		}
		namePtr = &trimmed
	}

	var statusPtr *string
	if input.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*input.Status))
		if !domain.IsValidCycleStatus(st) {
			return nil, fmt.Errorf("%w: invalid cycle status", domain.ErrInvalidInput)
		}
		statusPtr = &st
	}

	return s.repo.UpdateCycleAtomic(ctx, UpdateCycleRepoInput{
		WorkspaceID:  workspaceID,
		CycleID:      cycleID,
		Name:         namePtr,
		SetStartDate: input.SetStartDate,
		StartDate:    input.StartDate,
		SetEndDate:   input.SetEndDate,
		EndDate:      input.EndDate,
		Status:       statusPtr,
		ActorUserID:  actorUserID,
		Now:          time.Now().UTC(),
	})
}

// DeleteCycle deletes a cycle scoped by workspace_id and records CYCLE_DELETED.
func (s *Service) DeleteCycle(ctx context.Context, workspaceID, cycleID, actorUserID string) error {
	if strings.TrimSpace(cycleID) == "" {
		return fmt.Errorf("%w: cycle_id is required", domain.ErrInvalidInput)
	}
	return s.repo.DeleteCycleAtomic(ctx, workspaceID, cycleID, actorUserID, time.Now().UTC())
}
