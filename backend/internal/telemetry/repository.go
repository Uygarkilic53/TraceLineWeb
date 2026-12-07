package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"traceline/internal/domain"
)

// Repository defines data access operations for workspace activity and project telemetry.
type Repository interface {
	ListWorkspaceActivity(ctx context.Context, workspaceID string, filter domain.WorkspaceActivityFilter) (*domain.WorkspaceActivityResponse, error)
	GetProjectTelemetry(ctx context.Context, workspaceID, projectID string) (*domain.ProjectTelemetryResponse, error)
}

// MemoryRepository provides an in-memory telemetry repository for unit testing.
type MemoryRepository struct {
	mu           sync.RWMutex
	projects     map[string]*domain.Project
	columns      map[string]*domain.Column
	issues       map[string]*domain.IssueDetail
	cycles       map[string]*domain.Cycle
	users        map[string]*domain.UserSummary
	activityLogs []*domain.ActivityLog
}

// NewMemoryRepository constructs a new MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		projects:     make(map[string]*domain.Project),
		columns:      make(map[string]*domain.Column),
		issues:       make(map[string]*domain.IssueDetail),
		cycles:       make(map[string]*domain.Cycle),
		users:        make(map[string]*domain.UserSummary),
		activityLogs: make([]*domain.ActivityLog, 0),
	}
}

func (m *MemoryRepository) SetProject(p *domain.Project) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *p
	m.projects[p.ID] = &cpy
}

func (m *MemoryRepository) SetColumn(c *domain.Column) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *c
	m.columns[c.ID] = &cpy
}

func (m *MemoryRepository) SetIssue(i *domain.IssueDetail) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *i
	m.issues[i.ID] = &cpy
}

func (m *MemoryRepository) SetCycle(c *domain.Cycle) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *c
	m.cycles[c.ID] = &cpy
}

func (m *MemoryRepository) SetUser(u *domain.UserSummary) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *u
	m.users[u.ID] = &cpy
}

func (m *MemoryRepository) AddActivityLog(l *domain.ActivityLog) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *l
	m.activityLogs = append(m.activityLogs, &cpy)
}

func (m *MemoryRepository) ListWorkspaceActivity(ctx context.Context, workspaceID string, filter domain.WorkspaceActivityFilter) (*domain.WorkspaceActivityResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]*domain.ActivityLog, 0)
	for _, l := range m.activityLogs {
		if l.WorkspaceID != workspaceID {
			continue
		}
		if filter.ActorID != "" && (l.ActorID == nil || *l.ActorID != filter.ActorID) {
			continue
		}
		if filter.EntityType != "" && !strings.EqualFold(l.EntityType, filter.EntityType) {
			continue
		}
		if filter.ActionType != "" && !strings.EqualFold(l.ActionType, filter.ActionType) {
			continue
		}

		cpy := *l
		if cpy.Actor == nil && cpy.ActorID != nil {
			if u, ok := m.users[*cpy.ActorID]; ok {
				uc := *u
				cpy.Actor = &uc
			}
		}

		if q != "" {
			bodyMatch := cpy.Body != nil && strings.Contains(strings.ToLower(*cpy.Body), q)
			actionMatch := strings.Contains(strings.ToLower(cpy.ActionType), q)
			actorMatch := cpy.Actor != nil && (strings.Contains(strings.ToLower(cpy.Actor.FullName), q) || strings.Contains(strings.ToLower(cpy.Actor.Email), q))
			keyMatch := false
			if cpy.Metadata != nil {
				if raw, err := json.Marshal(cpy.Metadata); err == nil {
					keyMatch = strings.Contains(strings.ToLower(string(raw)), q)
				}
			}
			if !bodyMatch && !actionMatch && !actorMatch && !keyMatch {
				continue
			}
		}

		matched = append(matched, &cpy)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	total := len(matched)
	start := filter.Offset
	if start > total {
		start = total
	}
	end := start + filter.Limit
	if end > total {
		end = total
	}
	items := matched[start:end]

	return &domain.WorkspaceActivityResponse{
		Items:   items,
		Total:   total,
		Limit:   filter.Limit,
		Offset:  filter.Offset,
		HasMore: end < total,
	}, nil
}

func (m *MemoryRepository) GetProjectTelemetry(ctx context.Context, workspaceID, projectID string) (*domain.ProjectTelemetryResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	proj, ok := m.projects[projectID]
	if !ok || proj.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	projCopy := *proj

	catMap := make(map[string]*domain.CategoryMetric)
	prioMap := make(map[string]int)
	colIssueCounts := make(map[string]int)
	var projCols []*domain.Column
	for _, col := range m.columns {
		if col.WorkspaceID == workspaceID && col.ProjectID == projectID {
			projCols = append(projCols, col)
			if _, exists := catMap[col.Category]; !exists {
				catMap[col.Category] = &domain.CategoryMetric{Category: col.Category}
			}
		}
	}
	sort.Slice(projCols, func(i, j int) bool {
		return projCols[i].Position < projCols[j].Position
	})

	totalIssues := 0
	totalPoints := 0
	for _, iss := range m.issues {
		if iss.WorkspaceID != workspaceID || iss.ProjectID != projectID || iss.ArchivedAt != nil {
			continue
		}
		totalIssues++
		pts := 0
		if iss.EstimatePoints != nil {
			pts = *iss.EstimatePoints
		}
		totalPoints += pts
		colIssueCounts[iss.ColumnID]++
		prioMap[iss.Priority]++

		cat := iss.ColumnCategory
		if cat == "" {
			if col, ok := m.columns[iss.ColumnID]; ok {
				cat = col.Category
			}
		}
		if cat != "" {
			if _, exists := catMap[cat]; !exists {
				catMap[cat] = &domain.CategoryMetric{Category: cat}
			}
			catMap[cat].Count++
			catMap[cat].Points += pts
		}
	}

	byCategory := make([]domain.CategoryMetric, 0, len(catMap))
	for _, cm := range catMap {
		byCategory = append(byCategory, *cm)
	}
	sort.Slice(byCategory, func(i, j int) bool { return byCategory[i].Category < byCategory[j].Category })

	byPriority := make([]domain.PriorityMetric, 0, len(prioMap))
	for p, c := range prioMap {
		byPriority = append(byPriority, domain.PriorityMetric{Priority: p, Count: c})
	}
	sort.Slice(byPriority, func(i, j int) bool { return byPriority[i].Priority < byPriority[j].Priority })

	wip := make([]domain.ColumnWipMetric, 0, len(projCols))
	for _, col := range projCols {
		cnt := colIssueCounts[col.ID]
		pct := 0.0
		if col.WipLimit > 0 {
			pct = math.Round((float64(cnt)/float64(col.WipLimit))*1000) / 10
		}
		wip = append(wip, domain.ColumnWipMetric{
			ColumnID:       col.ID,
			Name:           col.Name,
			Category:       col.Category,
			IssueCount:     cnt,
			WipLimit:       col.WipLimit,
			UtilizationPct: pct,
		})
	}

	recentCycles := make([]*domain.CycleWithStats, 0)
	for _, cyc := range m.cycles {
		if cyc.WorkspaceID != workspaceID || cyc.ProjectID != projectID {
			continue
		}
		var stats domain.CycleStats
		for _, iss := range m.issues {
			if iss.WorkspaceID != workspaceID || iss.CycleID == nil || *iss.CycleID != cyc.ID || iss.ArchivedAt != nil {
				continue
			}
			stats.TotalIssues++
			pts := 0
			if iss.EstimatePoints != nil {
				pts = *iss.EstimatePoints
			}
			stats.TotalPoints += pts
			cat := iss.ColumnCategory
			if cat == "" {
				if col, ok := m.columns[iss.ColumnID]; ok {
					cat = col.Category
				}
			}
			switch cat {
			case "completed":
				stats.CompletedIssues++
				stats.CompletedPoints += pts
			case "started":
				stats.StartedIssues++
			case "unstarted":
				stats.UnstartedIssues++
			case "backlog":
				stats.BacklogIssues++
			case "canceled":
				stats.CanceledIssues++
			}
		}
		if stats.TotalIssues > 0 {
			stats.CompletionRate = math.Round((float64(stats.CompletedIssues)/float64(stats.TotalIssues))*1000) / 10
		}
		recentCycles = append(recentCycles, &domain.CycleWithStats{
			ID:          cyc.ID,
			WorkspaceID: cyc.WorkspaceID,
			ProjectID:   cyc.ProjectID,
			Name:        cyc.Name,
			StartDate:   cyc.StartDate,
			EndDate:     cyc.EndDate,
			Status:      cyc.Status,
			CreatedAt:   cyc.CreatedAt,
			UpdatedAt:   cyc.UpdatedAt,
			Stats:       stats,
		})
	}
	sort.Slice(recentCycles, func(i, j int) bool {
		return recentCycles[i].CreatedAt.After(recentCycles[j].CreatedAt)
	})
	if len(recentCycles) > 6 {
		recentCycles = recentCycles[:6]
	}

	return &domain.ProjectTelemetryResponse{
		Project:        &projCopy,
		TotalIssues:    totalIssues,
		TotalPoints:    totalPoints,
		ByCategory:     byCategory,
		ByPriority:     byPriority,
		WipUtilization: wip,
		RecentCycles:   recentCycles,
	}, nil
}

// PostgresRepository implements Repository backed by PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a new PostgresRepository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) ListWorkspaceActivity(ctx context.Context, workspaceID string, filter domain.WorkspaceActivityFilter) (*domain.WorkspaceActivityResponse, error) {
	whereParts := []string{"a.workspace_id = $1"}
	args := []interface{}{workspaceID}

	if filter.ActorID != "" {
		args = append(args, filter.ActorID)
		whereParts = append(whereParts, fmt.Sprintf("a.actor_id = $%d", len(args)))
	}
	if filter.EntityType != "" {
		args = append(args, filter.EntityType)
		whereParts = append(whereParts, fmt.Sprintf("LOWER(a.entity_type) = LOWER($%d)", len(args)))
	}
	if filter.ActionType != "" {
		args = append(args, filter.ActionType)
		whereParts = append(whereParts, fmt.Sprintf("LOWER(a.action_type) = LOWER($%d)", len(args)))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, "%"+q+"%")
		idx := len(args)
		whereParts = append(whereParts, fmt.Sprintf("(COALESCE(a.body, '') ILIKE $%d OR a.action_type ILIKE $%d OR COALESCE(u.full_name, '') ILIKE $%d OR COALESCE(u.email, '') ILIKE $%d OR a.metadata::text ILIKE $%d)", idx, idx, idx, idx, idx))
	}

	whereClause := strings.Join(whereParts, " AND ")

	countQuery := fmt.Sprintf(`
		SELECT COUNT(*)
		FROM activity_logs a
		LEFT JOIN users u ON a.actor_id = u.id
		WHERE %s
	`, whereClause)
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count workspace activity: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	listArgs := append(append([]interface{}{}, args...), filter.Limit, filter.Offset)
	listQuery := fmt.Sprintf(`
		SELECT a.id, a.workspace_id, a.issue_id, COALESCE(a.entity_type, 'issue'), a.entity_id,
		       a.actor_id, a.action_type, a.body, a.metadata, a.created_at,
		       u.id, u.full_name, u.email, u.avatar_url
		FROM activity_logs a
		LEFT JOIN users u ON a.actor_id = u.id
		WHERE %s
		ORDER BY a.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, limitIdx, offsetIdx)

	rows, err := r.pool.Query(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("query workspace activity: %w", err)
	}
	defer rows.Close()

	items := make([]*domain.ActivityLog, 0)
	for rows.Next() {
		var (
			a                           domain.ActivityLog
			metaRaw                     []byte
			uID, uName, uEmail, uAvatar *string
		)
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.IssueID, &a.EntityType, &a.EntityID,
			&a.ActorID, &a.ActionType, &a.Body, &metaRaw, &a.CreatedAt,
			&uID, &uName, &uEmail, &uAvatar,
		); err != nil {
			return nil, fmt.Errorf("scan workspace activity: %w", err)
		}
		if len(metaRaw) > 0 {
			var meta map[string]interface{}
			if err := json.Unmarshal(metaRaw, &meta); err == nil {
				a.Metadata = meta
			}
		}
		if a.Metadata == nil {
			a.Metadata = make(map[string]interface{})
		}
		if uID != nil && *uID != "" {
			a.Actor = &domain.UserSummary{
				ID:        *uID,
				FullName:  derefStr(uName),
				Email:     derefStr(uEmail),
				AvatarURL: uAvatar,
			}
		}
		items = append(items, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspace activity: %w", err)
	}

	return &domain.WorkspaceActivityResponse{
		Items:   items,
		Total:   total,
		Limit:   filter.Limit,
		Offset:  filter.Offset,
		HasMore: filter.Offset+len(items) < total,
	}, nil
}

func (r *PostgresRepository) GetProjectTelemetry(ctx context.Context, workspaceID, projectID string) (*domain.ProjectTelemetryResponse, error) {
	var proj domain.Project
	projQuery := `
		SELECT id, workspace_id, name, key, description, issue_seq, accent_color, created_at, updated_at
		FROM projects
		WHERE id = $1 AND workspace_id = $2
	`
	err := r.pool.QueryRow(ctx, projQuery, projectID, workspaceID).Scan(
		&proj.ID, &proj.WorkspaceID, &proj.Name, &proj.Key, &proj.Description,
		&proj.IssueSeq, &proj.AccentColor, &proj.CreatedAt, &proj.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query project telemetry: %w", err)
	}

	// Category breakdown
	catQuery := `
		SELECT col.category,
		       COUNT(i.id)::int AS count,
		       COALESCE(SUM(COALESCE(i.estimate_points, 0)), 0)::int AS points
		FROM columns col
		LEFT JOIN issues i ON i.column_id = col.id AND i.workspace_id = col.workspace_id AND i.archived_at IS NULL
		WHERE col.workspace_id = $1 AND col.project_id = $2
		GROUP BY col.category
		ORDER BY col.category ASC
	`
	catRows, err := r.pool.Query(ctx, catQuery, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("query category metrics: %w", err)
	}
	defer catRows.Close()

	byCategory := make([]domain.CategoryMetric, 0)
	totalIssues := 0
	totalPoints := 0
	for catRows.Next() {
		var cm domain.CategoryMetric
		if err := catRows.Scan(&cm.Category, &cm.Count, &cm.Points); err != nil {
			return nil, fmt.Errorf("scan category metric: %w", err)
		}
		totalIssues += cm.Count
		totalPoints += cm.Points
		byCategory = append(byCategory, cm)
	}
	if err := catRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate category metrics: %w", err)
	}

	// Priority breakdown
	prioQuery := `
		SELECT priority, COUNT(*)::int AS count
		FROM issues
		WHERE workspace_id = $1 AND project_id = $2 AND archived_at IS NULL
		GROUP BY priority
		ORDER BY priority ASC
	`
	prioRows, err := r.pool.Query(ctx, prioQuery, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("query priority metrics: %w", err)
	}
	defer prioRows.Close()

	byPriority := make([]domain.PriorityMetric, 0)
	for prioRows.Next() {
		var pm domain.PriorityMetric
		if err := prioRows.Scan(&pm.Priority, &pm.Count); err != nil {
			return nil, fmt.Errorf("scan priority metric: %w", err)
		}
		byPriority = append(byPriority, pm)
	}
	if err := prioRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate priority metrics: %w", err)
	}

	// WIP utilization per column
	wipQuery := `
		SELECT col.id, col.name, col.category, COUNT(i.id)::int AS issue_count, col.wip_limit
		FROM columns col
		LEFT JOIN issues i ON i.column_id = col.id AND i.workspace_id = col.workspace_id AND i.archived_at IS NULL
		WHERE col.workspace_id = $1 AND col.project_id = $2
		GROUP BY col.id
		ORDER BY col.position ASC
	`
	wipRows, err := r.pool.Query(ctx, wipQuery, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("query wip metrics: %w", err)
	}
	defer wipRows.Close()

	wip := make([]domain.ColumnWipMetric, 0)
	for wipRows.Next() {
		var wm domain.ColumnWipMetric
		if err := wipRows.Scan(&wm.ColumnID, &wm.Name, &wm.Category, &wm.IssueCount, &wm.WipLimit); err != nil {
			return nil, fmt.Errorf("scan wip metric: %w", err)
		}
		if wm.WipLimit > 0 {
			wm.UtilizationPct = math.Round((float64(wm.IssueCount)/float64(wm.WipLimit))*1000) / 10
		}
		wip = append(wip, wm)
	}
	if err := wipRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wip metrics: %w", err)
	}

	// Recent cycles
	cyclesQuery := `
		SELECT c.id, c.workspace_id, c.project_id, c.name, c.start_date, c.end_date, c.status, c.created_at, c.updated_at,
		       COUNT(i.id)::int AS total_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'completed')::int AS completed_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'started')::int AS started_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'unstarted')::int AS unstarted_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'backlog')::int AS backlog_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'canceled')::int AS canceled_issues,
		       COALESCE(SUM(COALESCE(i.estimate_points, 0)), 0)::int AS total_points,
		       COALESCE(SUM(COALESCE(i.estimate_points, 0)) FILTER (WHERE col.category = 'completed'), 0)::int AS completed_points
		FROM cycles c
		LEFT JOIN issues i ON i.cycle_id = c.id AND i.workspace_id = c.workspace_id AND i.archived_at IS NULL
		LEFT JOIN columns col ON i.column_id = col.id AND i.workspace_id = col.workspace_id
		WHERE c.workspace_id = $1 AND c.project_id = $2
		GROUP BY c.id
		ORDER BY CASE c.status WHEN 'active' THEN 0 WHEN 'upcoming' THEN 1 ELSE 2 END,
		         COALESCE(c.start_date, c.created_at) DESC,
		         c.created_at DESC
		LIMIT 6
	`
	cycRows, err := r.pool.Query(ctx, cyclesQuery, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("query recent cycles: %w", err)
	}
	defer cycRows.Close()

	recentCycles := make([]*domain.CycleWithStats, 0)
	for cycRows.Next() {
		var (
			c     domain.CycleWithStats
			stats domain.CycleStats
		)
		if err := cycRows.Scan(
			&c.ID, &c.WorkspaceID, &c.ProjectID, &c.Name, &c.StartDate, &c.EndDate, &c.Status, &c.CreatedAt, &c.UpdatedAt,
			&stats.TotalIssues, &stats.CompletedIssues, &stats.StartedIssues,
			&stats.UnstartedIssues, &stats.BacklogIssues, &stats.CanceledIssues,
			&stats.TotalPoints, &stats.CompletedPoints,
		); err != nil {
			return nil, fmt.Errorf("scan recent cycle: %w", err)
		}
		if stats.TotalIssues > 0 {
			stats.CompletionRate = math.Round((float64(stats.CompletedIssues)/float64(stats.TotalIssues))*1000) / 10
		}
		c.Stats = stats
		recentCycles = append(recentCycles, &c)
	}
	if err := cycRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent cycles: %w", err)
	}

	return &domain.ProjectTelemetryResponse{
		Project:        &proj,
		TotalIssues:    totalIssues,
		TotalPoints:    totalPoints,
		ByCategory:     byCategory,
		ByPriority:     byPriority,
		WipUtilization: wip,
		RecentCycles:   recentCycles,
	}, nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
