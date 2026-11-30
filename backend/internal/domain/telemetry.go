package domain

import "encoding/json"

// WorkspaceActivityFilter specifies query filters and pagination bounds for GET /activity.
type WorkspaceActivityFilter struct {
	Limit      int
	Offset     int
	ActorID    string
	EntityType string
	ActionType string
	Query      string
}

// WorkspaceActivityResponse represents paginated workspace audit logs.
type WorkspaceActivityResponse struct {
	Items   []*ActivityLog `json:"items"`
	Total   int            `json:"total"`
	Limit   int            `json:"limit"`
	Offset  int            `json:"offset"`
	HasMore bool           `json:"has_more"`
}

func (r WorkspaceActivityResponse) MarshalJSON() ([]byte, error) {
	type Alias WorkspaceActivityResponse
	items := r.Items
	if items == nil {
		items = []*ActivityLog{}
	}
	cpy := r
	cpy.Items = items
	return json.Marshal(&struct {
		HasMoreCamel bool `json:"hasMore"`
		Alias
	}{
		HasMoreCamel: cpy.HasMore,
		Alias:        (Alias)(cpy),
	})
}

// CategoryMetric summarizes issue count and story points by column category.
type CategoryMetric struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
	Points   int    `json:"points"`
}

// PriorityMetric summarizes issue counts by priority level.
type PriorityMetric struct {
	Priority string `json:"priority"`
	Count    int    `json:"count"`
}

// ColumnWipMetric summarizes current load vs WIP limit for a Kanban column.
type ColumnWipMetric struct {
	ColumnID       string  `json:"column_id"`
	Name           string  `json:"name"`
	Category       string  `json:"category"`
	IssueCount     int     `json:"issue_count"`
	WipLimit       int     `json:"wip_limit"`
	UtilizationPct float64 `json:"utilization_pct"`
}

func (m ColumnWipMetric) MarshalJSON() ([]byte, error) {
	type Alias ColumnWipMetric
	return json.Marshal(&struct {
		ColumnIDCamel       string  `json:"columnId"`
		IssueCountCamel     int     `json:"issueCount"`
		WipLimitCamel       int     `json:"wipLimit"`
		UtilizationPctCamel float64 `json:"utilizationPct"`
		Alias
	}{
		ColumnIDCamel:       m.ColumnID,
		IssueCountCamel:     m.IssueCount,
		WipLimitCamel:       m.WipLimit,
		UtilizationPctCamel: m.UtilizationPct,
		Alias:               (Alias)(m),
	})
}

// ProjectTelemetryResponse bundles SQL-aggregated project health, WIP, and cycle metrics.
type ProjectTelemetryResponse struct {
	Project        *Project          `json:"project"`
	TotalIssues    int               `json:"total_issues"`
	TotalPoints    int               `json:"total_points"`
	ByCategory     []CategoryMetric  `json:"by_category"`
	ByPriority     []PriorityMetric  `json:"by_priority"`
	WipUtilization []ColumnWipMetric `json:"wip_utilization"`
	RecentCycles   []*CycleWithStats `json:"recent_cycles"`
}

func (r ProjectTelemetryResponse) MarshalJSON() ([]byte, error) {
	type Alias ProjectTelemetryResponse
	byCategory := r.ByCategory
	if byCategory == nil {
		byCategory = []CategoryMetric{}
	}
	byPriority := r.ByPriority
	if byPriority == nil {
		byPriority = []PriorityMetric{}
	}
	wip := r.WipUtilization
	if wip == nil {
		wip = []ColumnWipMetric{}
	}
	cycles := r.RecentCycles
	if cycles == nil {
		cycles = []*CycleWithStats{}
	}
	cpy := r
	cpy.ByCategory = byCategory
	cpy.ByPriority = byPriority
	cpy.WipUtilization = wip
	cpy.RecentCycles = cycles
	return json.Marshal(&struct {
		TotalIssuesCamel    int               `json:"totalIssues"`
		TotalPointsCamel    int               `json:"totalPoints"`
		ByCategoryCamel     []CategoryMetric  `json:"byCategory"`
		ByPriorityCamel     []PriorityMetric  `json:"byPriority"`
		WipUtilizationCamel []ColumnWipMetric `json:"wipUtilization"`
		RecentCyclesCamel   []*CycleWithStats `json:"recentCycles"`
		Alias
	}{
		TotalIssuesCamel:    cpy.TotalIssues,
		TotalPointsCamel:    cpy.TotalPoints,
		ByCategoryCamel:     byCategory,
		ByPriorityCamel:     byPriority,
		WipUtilizationCamel: wip,
		RecentCyclesCamel:   cycles,
		Alias:               (Alias)(cpy),
	})
}
