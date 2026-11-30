package telemetry

import (
	"context"
	"fmt"
	"strings"

	"traceline/internal/domain"
)

const (
	defaultActivityLimit = 25
	maxActivityLimit     = 100
)

// Service implements business rules for workspace audit logs and project telemetry.
type Service struct {
	repo Repository
}

// NewService constructs a new Telemetry Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// ListWorkspaceActivity validates pagination bounds and returns tenant-scoped audit logs.
func (s *Service) ListWorkspaceActivity(ctx context.Context, workspaceID string, filter domain.WorkspaceActivityFilter) (*domain.WorkspaceActivityResponse, error) {
	if filter.Limit <= 0 {
		filter.Limit = defaultActivityLimit
	} else if filter.Limit > maxActivityLimit {
		filter.Limit = maxActivityLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	filter.ActorID = strings.TrimSpace(filter.ActorID)
	filter.EntityType = strings.TrimSpace(filter.EntityType)
	filter.ActionType = strings.TrimSpace(filter.ActionType)
	filter.Query = strings.TrimSpace(filter.Query)

	return s.repo.ListWorkspaceActivity(ctx, workspaceID, filter)
}

// GetProjectTelemetry validates projectID and returns SQL-aggregated project telemetry metrics.
func (s *Service) GetProjectTelemetry(ctx context.Context, workspaceID, projectID string) (*domain.ProjectTelemetryResponse, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}
	return s.repo.GetProjectTelemetry(ctx, workspaceID, strings.TrimSpace(projectID))
}
