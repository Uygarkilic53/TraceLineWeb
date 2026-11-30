package domain

import (
	"encoding/json"
	"time"
)

const (
	CycleStatusUpcoming  = "upcoming"
	CycleStatusActive    = "active"
	CycleStatusCompleted = "completed"
)

// IsValidCycleStatus checks if the status is one of upcoming, active, or completed.
func IsValidCycleStatus(status string) bool {
	switch status {
	case CycleStatusUpcoming, CycleStatusActive, CycleStatusCompleted:
		return true
	default:
		return false
	}
}

// Cycle represents a time-boxed development sprint scoped to a project.
type Cycle struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	ProjectID   string     `json:"project_id"`
	Name        string     `json:"name"`
	StartDate   *time.Time `json:"start_date"`
	EndDate     *time.Time `json:"end_date"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (c Cycle) MarshalJSON() ([]byte, error) {
	type Alias Cycle
	return json.Marshal(&struct {
		WorkspaceIDCamel string  `json:"workspaceId,omitempty"`
		ProjectIDCamel   string  `json:"projectId,omitempty"`
		StartDateCamel   *string `json:"startDate,omitempty"`
		EndDateCamel     *string `json:"endDate,omitempty"`
		CreatedAtCamel   string  `json:"createdAt,omitempty"`
		UpdatedAtCamel   string  `json:"updatedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel: c.WorkspaceID,
		ProjectIDCamel:   c.ProjectID,
		StartDateCamel:   formatTimePtr(c.StartDate),
		EndDateCamel:     formatTimePtr(c.EndDate),
		CreatedAtCamel:   c.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:   c.UpdatedAt.Format(time.RFC3339),
		Alias:            (Alias)(c),
	})
}

// CycleStats aggregates issue and story-point metrics across column categories for a cycle.
type CycleStats struct {
	TotalIssues     int     `json:"total_issues"`
	CompletedIssues int     `json:"completed_issues"`
	StartedIssues   int     `json:"started_issues"`
	UnstartedIssues int     `json:"unstarted_issues"`
	BacklogIssues   int     `json:"backlog_issues"`
	CanceledIssues  int     `json:"canceled_issues"`
	TotalPoints     int     `json:"total_points"`
	CompletedPoints int     `json:"completed_points"`
	CompletionRate  float64 `json:"completion_rate"`
}

func (s CycleStats) MarshalJSON() ([]byte, error) {
	type Alias CycleStats
	return json.Marshal(&struct {
		TotalIssuesCamel     int     `json:"totalIssues"`
		CompletedIssuesCamel int     `json:"completedIssues"`
		StartedIssuesCamel   int     `json:"startedIssues"`
		UnstartedIssuesCamel int     `json:"unstartedIssues"`
		BacklogIssuesCamel   int     `json:"backlogIssues"`
		CanceledIssuesCamel  int     `json:"canceledIssues"`
		TotalPointsCamel     int     `json:"totalPoints"`
		CompletedPointsCamel int     `json:"completedPoints"`
		CompletionRateCamel  float64 `json:"completionRate"`
		Alias
	}{
		TotalIssuesCamel:     s.TotalIssues,
		CompletedIssuesCamel: s.CompletedIssues,
		StartedIssuesCamel:   s.StartedIssues,
		UnstartedIssuesCamel: s.UnstartedIssues,
		BacklogIssuesCamel:   s.BacklogIssues,
		CanceledIssuesCamel:  s.CanceledIssues,
		TotalPointsCamel:     s.TotalPoints,
		CompletedPointsCamel: s.CompletedPoints,
		CompletionRateCamel:  s.CompletionRate,
		Alias:                (Alias)(s),
	})
}

// CycleWithStats combines a Cycle record with aggregated issue/point completion metrics.
type CycleWithStats struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	ProjectID   string     `json:"project_id"`
	Name        string     `json:"name"`
	StartDate   *time.Time `json:"start_date"`
	EndDate     *time.Time `json:"end_date"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Stats       CycleStats `json:"stats"`
}

func (c CycleWithStats) MarshalJSON() ([]byte, error) {
	type Alias CycleWithStats
	return json.Marshal(&struct {
		WorkspaceIDCamel string  `json:"workspaceId,omitempty"`
		ProjectIDCamel   string  `json:"projectId,omitempty"`
		StartDateCamel   *string `json:"startDate,omitempty"`
		EndDateCamel     *string `json:"endDate,omitempty"`
		CreatedAtCamel   string  `json:"createdAt,omitempty"`
		UpdatedAtCamel   string  `json:"updatedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel: c.WorkspaceID,
		ProjectIDCamel:   c.ProjectID,
		StartDateCamel:   formatTimePtr(c.StartDate),
		EndDateCamel:     formatTimePtr(c.EndDate),
		CreatedAtCamel:   c.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:   c.UpdatedAt.Format(time.RFC3339),
		Alias:            (Alias)(c),
	})
}

// CycleDetailResponse bundles a cycle's stats and its assigned issues.
type CycleDetailResponse struct {
	Cycle  *CycleWithStats `json:"cycle"`
	Issues []*IssueDetail  `json:"issues"`
}

func (r CycleDetailResponse) MarshalJSON() ([]byte, error) {
	type Alias CycleDetailResponse
	issues := r.Issues
	if issues == nil {
		issues = []*IssueDetail{}
	}
	cpy := r
	cpy.Issues = issues
	return json.Marshal((Alias)(cpy))
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}
