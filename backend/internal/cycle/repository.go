package cycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"traceline/internal/domain"
)

// UpdateCycleRepoInput holds validated parameters for updating a cycle atomically.
type UpdateCycleRepoInput struct {
	WorkspaceID  string
	CycleID      string
	Name         *string
	SetStartDate bool
	StartDate    *time.Time
	SetEndDate   bool
	EndDate      *time.Time
	Status       *string
	ActorUserID  string
	Now          time.Time
}

// Repository defines data access operations for cycles and cycle stats.
type Repository interface {
	CheckProjectExists(ctx context.Context, workspaceID, projectID string) (bool, error)
	ListCycles(ctx context.Context, workspaceID, projectID string, statusFilter *string) ([]*domain.CycleWithStats, error)
	GetCycleWithIssues(ctx context.Context, workspaceID, cycleID string) (*domain.CycleWithStats, []*domain.IssueDetail, error)
	CreateCycleAtomic(ctx context.Context, cycle *domain.Cycle, log *domain.ActivityLog) (*domain.CycleWithStats, error)
	UpdateCycleAtomic(ctx context.Context, input UpdateCycleRepoInput) (*domain.CycleWithStats, error)
	DeleteCycleAtomic(ctx context.Context, workspaceID, cycleID, actorUserID string, now time.Time) error
}

// MemoryRepository provides an in-memory cycle repository for unit tests.
type MemoryRepository struct {
	mu           sync.RWMutex
	projects     map[string]bool // key: wsID:projID
	cycles       map[string]*domain.Cycle
	columns      map[string]*domain.Column
	issues       map[string]*domain.IssueDetail
	activityLogs []*domain.ActivityLog
}

// NewMemoryRepository constructs a new MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		projects:     make(map[string]bool),
		cycles:       make(map[string]*domain.Cycle),
		columns:      make(map[string]*domain.Column),
		issues:       make(map[string]*domain.IssueDetail),
		activityLogs: make([]*domain.ActivityLog, 0),
	}
}

func (m *MemoryRepository) SetProject(workspaceID, projectID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[workspaceID+":"+projectID] = true
}

func (m *MemoryRepository) SetColumn(col *domain.Column) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *col
	m.columns[col.ID] = &cpy
}

func (m *MemoryRepository) SetIssue(iss *domain.IssueDetail) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *iss
	m.issues[iss.ID] = &cpy
}

func (m *MemoryRepository) ActivityLogs() []*domain.ActivityLog {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*domain.ActivityLog, len(m.activityLogs))
	copy(out, m.activityLogs)
	return out
}

func (m *MemoryRepository) CheckProjectExists(ctx context.Context, workspaceID, projectID string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.projects[workspaceID+":"+projectID], nil
}

func (m *MemoryRepository) computeStatsLocked(workspaceID, cycleID string) domain.CycleStats {
	var stats domain.CycleStats
	for _, iss := range m.issues {
		if iss.WorkspaceID != workspaceID || iss.CycleID == nil || *iss.CycleID != cycleID || iss.ArchivedAt != nil {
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
	stats.CompletionRate = computeCompletionRate(stats.CompletedIssues, stats.TotalIssues)
	return stats
}

func (m *MemoryRepository) ListCycles(ctx context.Context, workspaceID, projectID string, statusFilter *string) ([]*domain.CycleWithStats, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if !m.projects[workspaceID+":"+projectID] {
		return nil, domain.ErrNotFound
	}

	result := make([]*domain.CycleWithStats, 0)
	for _, c := range m.cycles {
		if c.WorkspaceID != workspaceID || c.ProjectID != projectID {
			continue
		}
		if statusFilter != nil && c.Status != *statusFilter {
			continue
		}
		result = append(result, buildCycleWithStats(c, m.computeStatsLocked(workspaceID, c.ID)))
	}

	sortCyclesWithStats(result)
	return result, nil
}

func (m *MemoryRepository) GetCycleWithIssues(ctx context.Context, workspaceID, cycleID string) (*domain.CycleWithStats, []*domain.IssueDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.cycles[cycleID]
	if !ok || c.WorkspaceID != workspaceID {
		return nil, nil, domain.ErrNotFound
	}

	stats := m.computeStatsLocked(workspaceID, cycleID)
	issues := make([]*domain.IssueDetail, 0)
	for _, iss := range m.issues {
		if iss.WorkspaceID == workspaceID && iss.CycleID != nil && *iss.CycleID == cycleID && iss.ArchivedAt == nil {
			cpy := *iss
			issues = append(issues, &cpy)
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		return issues[i].Position < issues[j].Position
	})

	return buildCycleWithStats(c, stats), issues, nil
}

func (m *MemoryRepository) CreateCycleAtomic(ctx context.Context, cycle *domain.Cycle, log *domain.ActivityLog) (*domain.CycleWithStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.projects[cycle.WorkspaceID+":"+cycle.ProjectID] {
		return nil, domain.ErrNotFound
	}

	if cycle.Status == domain.CycleStatusActive {
		for _, existing := range m.cycles {
			if existing.WorkspaceID == cycle.WorkspaceID && existing.ProjectID == cycle.ProjectID && existing.Status == domain.CycleStatusActive {
				return nil, domain.ErrActiveCycleExists
			}
		}
	}

	cpy := copyCycle(cycle)
	m.cycles[cycle.ID] = cpy
	if log != nil {
		l := *log
		m.activityLogs = append(m.activityLogs, &l)
	}

	return buildCycleWithStats(cpy, domain.CycleStats{}), nil
}

func (m *MemoryRepository) UpdateCycleAtomic(ctx context.Context, input UpdateCycleRepoInput) (*domain.CycleWithStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.cycles[input.CycleID]
	if !ok || existing.WorkspaceID != input.WorkspaceID {
		return nil, domain.ErrNotFound
	}

	newName := existing.Name
	if input.Name != nil {
		newName = *input.Name
	}
	newStart := copyTimePtr(existing.StartDate)
	if input.SetStartDate {
		newStart = copyTimePtr(input.StartDate)
	}
	newEnd := copyTimePtr(existing.EndDate)
	if input.SetEndDate {
		newEnd = copyTimePtr(input.EndDate)
	}
	if newStart != nil && newEnd != nil && newEnd.Before(*newStart) {
		return nil, fmt.Errorf("%w: end_date must be on or after start_date", domain.ErrInvalidInput)
	}

	oldStatus := existing.Status
	newStatus := existing.Status
	if input.Status != nil && *input.Status != existing.Status {
		if !isAllowedTransition(existing.Status, *input.Status) {
			return nil, fmt.Errorf("%w: cannot transition from %s to %s", domain.ErrInvalidCycleTransition, existing.Status, *input.Status)
		}
		if *input.Status == domain.CycleStatusActive {
			for _, other := range m.cycles {
				if other.ID != existing.ID && other.WorkspaceID == existing.WorkspaceID && other.ProjectID == existing.ProjectID && other.Status == domain.CycleStatusActive {
					return nil, domain.ErrActiveCycleExists
				}
			}
		}
		newStatus = *input.Status
	}

	existing.Name = newName
	existing.StartDate = newStart
	existing.EndDate = newEnd
	existing.Status = newStatus
	existing.UpdatedAt = input.Now

	m.activityLogs = append(m.activityLogs, buildCycleActivityLog(
		input.WorkspaceID, existing.ID, input.ActorUserID,
		"CYCLE_UPDATED",
		fmt.Sprintf("Cycle '%s' updated", existing.Name),
		map[string]interface{}{
			"name":        existing.Name,
			"project_id":  existing.ProjectID,
			"from_status": oldStatus,
			"to_status":   existing.Status,
		},
		input.Now,
	))

	return buildCycleWithStats(existing, m.computeStatsLocked(input.WorkspaceID, existing.ID)), nil
}

func (m *MemoryRepository) DeleteCycleAtomic(ctx context.Context, workspaceID, cycleID, actorUserID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.cycles[cycleID]
	if !ok || existing.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}

	delete(m.cycles, cycleID)
	for _, iss := range m.issues {
		if iss.WorkspaceID == workspaceID && iss.CycleID != nil && *iss.CycleID == cycleID {
			iss.CycleID = nil
		}
	}

	m.activityLogs = append(m.activityLogs, buildCycleActivityLog(
		workspaceID, cycleID, actorUserID,
		"CYCLE_DELETED",
		fmt.Sprintf("Cycle '%s' deleted", existing.Name),
		map[string]interface{}{
			"name":       existing.Name,
			"project_id": existing.ProjectID,
			"status":     existing.Status,
		},
		now,
	))

	return nil
}

// PostgresRepository implements Repository backed by PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a new PostgresRepository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CheckProjectExists(ctx context.Context, workspaceID, projectID string) (bool, error) {
	var exists int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2`, projectID, workspaceID).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check project exists: %w", err)
	}
	return true, nil
}

func (r *PostgresRepository) ListCycles(ctx context.Context, workspaceID, projectID string, statusFilter *string) ([]*domain.CycleWithStats, error) {
	exists, err := r.CheckProjectExists(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.ErrNotFound
	}

	query := `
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
	`
	args := []interface{}{workspaceID, projectID}
	if statusFilter != nil {
		query += ` AND c.status = $3`
		args = append(args, *statusFilter)
	}
	query += `
		GROUP BY c.id
		ORDER BY CASE c.status WHEN 'active' THEN 0 WHEN 'upcoming' THEN 1 ELSE 2 END,
		         COALESCE(c.start_date, c.created_at) DESC,
		         c.created_at DESC
	`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list cycles: %w", err)
	}
	defer rows.Close()

	cycles := make([]*domain.CycleWithStats, 0)
	for rows.Next() {
		item, err := scanCycleWithStats(rows)
		if err != nil {
			return nil, fmt.Errorf("scan cycle: %w", err)
		}
		cycles = append(cycles, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cycles: %w", err)
	}
	return cycles, nil
}

func (r *PostgresRepository) GetCycleWithIssues(ctx context.Context, workspaceID, cycleID string) (*domain.CycleWithStats, []*domain.IssueDetail, error) {
	cycleQuery := `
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
		WHERE c.id = $1 AND c.workspace_id = $2
		GROUP BY c.id
	`
	row := r.pool.QueryRow(ctx, cycleQuery, cycleID, workspaceID)
	cws, err := scanCycleWithStats(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, fmt.Errorf("get cycle: %w", err)
	}

	issuesQuery := `
		SELECT i.id, i.workspace_id, i.project_id, i.column_id, i.cycle_id, i.number,
		       i.title, i.description, i.priority, i.assignee_id, COALESCE(i.reporter_id::text, ''),
		       i.position, i.version, i.due_date, i.estimate_points, i.created_at, i.updated_at,
		       p.key, c.name, c.category,
		       u.id, u.full_name, u.email, u.avatar_url,
		       rep.id, rep.full_name, rep.email, rep.avatar_url
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		INNER JOIN columns c ON i.column_id = c.id AND i.workspace_id = c.workspace_id
		LEFT JOIN users u ON i.assignee_id = u.id
		LEFT JOIN users rep ON i.reporter_id = rep.id
		WHERE i.workspace_id = $1 AND i.cycle_id = $2 AND i.archived_at IS NULL
		ORDER BY c.position ASC, i.position ASC
	`
	rows, err := r.pool.Query(ctx, issuesQuery, workspaceID, cycleID)
	if err != nil {
		return nil, nil, fmt.Errorf("query cycle issues: %w", err)
	}
	defer rows.Close()

	issues := make([]*domain.IssueDetail, 0)
	for rows.Next() {
		var (
			d                           domain.IssueDetail
			projKey, colName, colCat    string
			uID, uName, uEmail, uAvatar *string
			rID, rName, rEmail, rAvatar *string
		)
		if err := rows.Scan(
			&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ColumnID, &d.CycleID, &d.Number,
			&d.Title, &d.Description, &d.Priority, &d.AssigneeID, &d.ReporterID,
			&d.Position, &d.Version, &d.DueDate, &d.EstimatePoints, &d.CreatedAt, &d.UpdatedAt,
			&projKey, &colName, &colCat,
			&uID, &uName, &uEmail, &uAvatar,
			&rID, &rName, &rEmail, &rAvatar,
		); err != nil {
			return nil, nil, fmt.Errorf("scan cycle issue: %w", err)
		}
		d.Key = domain.FormatIssueKey(projKey, d.Number)
		d.ColumnName = colName
		d.ColumnCategory = colCat
		d.Labels = []*domain.LabelSummary{}
		if uID != nil && *uID != "" {
			d.Assignee = &domain.UserSummary{ID: *uID, FullName: derefStr(uName), Email: derefStr(uEmail), AvatarURL: uAvatar}
		}
		if rID != nil && *rID != "" {
			d.Reporter = &domain.UserSummary{ID: *rID, FullName: derefStr(rName), Email: derefStr(rEmail), AvatarURL: rAvatar}
		}
		issues = append(issues, &d)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate cycle issues: %w", err)
	}

	return cws, issues, nil
}

func (r *PostgresRepository) CreateCycleAtomic(ctx context.Context, cycle *domain.Cycle, log *domain.ActivityLog) (*domain.CycleWithStats, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var projExists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2`, cycle.ProjectID, cycle.WorkspaceID).Scan(&projExists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("check project: %w", err)
	}

	insertQuery := `
		INSERT INTO cycles (id, workspace_id, project_id, name, start_date, end_date, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	_, err = tx.Exec(ctx, insertQuery,
		cycle.ID, cycle.WorkspaceID, cycle.ProjectID, cycle.Name,
		cycle.StartDate, cycle.EndDate, cycle.Status, cycle.CreatedAt, cycle.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_cycles_one_active_per_project" {
			return nil, domain.ErrActiveCycleExists
		}
		return nil, fmt.Errorf("insert cycle: %w", err)
	}

	if log != nil {
		if err := insertCycleActivityLogTx(ctx, tx, log); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create cycle tx: %w", err)
	}

	return buildCycleWithStats(cycle, domain.CycleStats{}), nil
}

func (r *PostgresRepository) UpdateCycleAtomic(ctx context.Context, input UpdateCycleRepoInput) (*domain.CycleWithStats, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing domain.Cycle
	selectQuery := `
		SELECT id, workspace_id, project_id, name, start_date, end_date, status, created_at, updated_at
		FROM cycles
		WHERE id = $1 AND workspace_id = $2
		FOR UPDATE
	`
	err = tx.QueryRow(ctx, selectQuery, input.CycleID, input.WorkspaceID).Scan(
		&existing.ID, &existing.WorkspaceID, &existing.ProjectID, &existing.Name,
		&existing.StartDate, &existing.EndDate, &existing.Status, &existing.CreatedAt, &existing.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock cycle: %w", err)
	}

	newName := existing.Name
	if input.Name != nil {
		newName = *input.Name
	}
	newStart := existing.StartDate
	if input.SetStartDate {
		newStart = input.StartDate
	}
	newEnd := existing.EndDate
	if input.SetEndDate {
		newEnd = input.EndDate
	}
	if newStart != nil && newEnd != nil && newEnd.Before(*newStart) {
		return nil, fmt.Errorf("%w: end_date must be on or after start_date", domain.ErrInvalidInput)
	}

	oldStatus := existing.Status
	newStatus := existing.Status
	if input.Status != nil && *input.Status != existing.Status {
		if !isAllowedTransition(existing.Status, *input.Status) {
			return nil, fmt.Errorf("%w: cannot transition from %s to %s", domain.ErrInvalidCycleTransition, existing.Status, *input.Status)
		}
		newStatus = *input.Status
	}

	updateQuery := `
		UPDATE cycles
		SET name = $1, start_date = $2, end_date = $3, status = $4, updated_at = NOW()
		WHERE id = $5 AND workspace_id = $6
		RETURNING updated_at
	`
	var updatedAt time.Time
	err = tx.QueryRow(ctx, updateQuery, newName, newStart, newEnd, newStatus, input.CycleID, input.WorkspaceID).Scan(&updatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_cycles_one_active_per_project" {
			return nil, domain.ErrActiveCycleExists
		}
		return nil, fmt.Errorf("update cycle: %w", err)
	}

	existing.Name = newName
	existing.StartDate = newStart
	existing.EndDate = newEnd
	existing.Status = newStatus
	existing.UpdatedAt = updatedAt

	logEntry := buildCycleActivityLog(
		input.WorkspaceID, existing.ID, input.ActorUserID,
		"CYCLE_UPDATED",
		fmt.Sprintf("Cycle '%s' updated", existing.Name),
		map[string]interface{}{
			"name":        existing.Name,
			"project_id":  existing.ProjectID,
			"from_status": oldStatus,
			"to_status":   existing.Status,
		},
		input.Now,
	)
	if err := insertCycleActivityLogTx(ctx, tx, logEntry); err != nil {
		return nil, err
	}

	statsQuery := `
		SELECT COUNT(i.id)::int AS total_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'completed')::int AS completed_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'started')::int AS started_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'unstarted')::int AS unstarted_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'backlog')::int AS backlog_issues,
		       COUNT(i.id) FILTER (WHERE col.category = 'canceled')::int AS canceled_issues,
		       COALESCE(SUM(COALESCE(i.estimate_points, 0)), 0)::int AS total_points,
		       COALESCE(SUM(COALESCE(i.estimate_points, 0)) FILTER (WHERE col.category = 'completed'), 0)::int AS completed_points
		FROM issues i
		LEFT JOIN columns col ON i.column_id = col.id AND i.workspace_id = col.workspace_id
		WHERE i.workspace_id = $1 AND i.cycle_id = $2 AND i.archived_at IS NULL
	`
	var stats domain.CycleStats
	if err := tx.QueryRow(ctx, statsQuery, input.WorkspaceID, existing.ID).Scan(
		&stats.TotalIssues, &stats.CompletedIssues, &stats.StartedIssues,
		&stats.UnstartedIssues, &stats.BacklogIssues, &stats.CanceledIssues,
		&stats.TotalPoints, &stats.CompletedPoints,
	); err != nil {
		return nil, fmt.Errorf("compute cycle stats: %w", err)
	}
	stats.CompletionRate = computeCompletionRate(stats.CompletedIssues, stats.TotalIssues)

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update cycle tx: %w", err)
	}

	return buildCycleWithStats(&existing, stats), nil
}

func (r *PostgresRepository) DeleteCycleAtomic(ctx context.Context, workspaceID, cycleID, actorUserID string, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var projectID, name, status string
	err = tx.QueryRow(ctx,
		`SELECT project_id, name, status FROM cycles WHERE id = $1 AND workspace_id = $2 FOR UPDATE`,
		cycleID, workspaceID,
	).Scan(&projectID, &name, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("lock cycle for delete: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM cycles WHERE id = $1 AND workspace_id = $2`, cycleID, workspaceID); err != nil {
		return fmt.Errorf("delete cycle: %w", err)
	}

	logEntry := buildCycleActivityLog(
		workspaceID, cycleID, actorUserID,
		"CYCLE_DELETED",
		fmt.Sprintf("Cycle '%s' deleted", name),
		map[string]interface{}{
			"name":       name,
			"project_id": projectID,
			"status":     status,
		},
		now,
	)
	if err := insertCycleActivityLogTx(ctx, tx, logEntry); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete cycle tx: %w", err)
	}

	return nil
}

func scanCycleWithStats(row pgx.Row) (*domain.CycleWithStats, error) {
	var (
		c     domain.CycleWithStats
		stats domain.CycleStats
	)
	err := row.Scan(
		&c.ID, &c.WorkspaceID, &c.ProjectID, &c.Name, &c.StartDate, &c.EndDate, &c.Status, &c.CreatedAt, &c.UpdatedAt,
		&stats.TotalIssues, &stats.CompletedIssues, &stats.StartedIssues,
		&stats.UnstartedIssues, &stats.BacklogIssues, &stats.CanceledIssues,
		&stats.TotalPoints, &stats.CompletedPoints,
	)
	if err != nil {
		return nil, err
	}
	stats.CompletionRate = computeCompletionRate(stats.CompletedIssues, stats.TotalIssues)
	c.Stats = stats
	return &c, nil
}

func isAllowedTransition(from, to string) bool {
	if from == domain.CycleStatusUpcoming && to == domain.CycleStatusActive {
		return true
	}
	if from == domain.CycleStatusActive && to == domain.CycleStatusCompleted {
		return true
	}
	return false
}

func computeCompletionRate(completed, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round((float64(completed)/float64(total))*1000) / 10
}

func buildCycleWithStats(c *domain.Cycle, stats domain.CycleStats) *domain.CycleWithStats {
	return &domain.CycleWithStats{
		ID:          c.ID,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		Name:        c.Name,
		StartDate:   copyTimePtr(c.StartDate),
		EndDate:     copyTimePtr(c.EndDate),
		Status:      c.Status,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
		Stats:       stats,
	}
}

func copyCycle(c *domain.Cycle) *domain.Cycle {
	cpy := *c
	cpy.StartDate = copyTimePtr(c.StartDate)
	cpy.EndDate = copyTimePtr(c.EndDate)
	return &cpy
}

func copyTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sortCyclesWithStats(items []*domain.CycleWithStats) {
	rank := func(status string) int {
		switch status {
		case domain.CycleStatusActive:
			return 0
		case domain.CycleStatusUpcoming:
			return 1
		default:
			return 2
		}
	}
	sort.Slice(items, func(i, j int) bool {
		ri, rj := rank(items[i].Status), rank(items[j].Status)
		if ri != rj {
			return ri < rj
		}
		ti := items[i].CreatedAt
		if items[i].StartDate != nil {
			ti = *items[i].StartDate
		}
		tj := items[j].CreatedAt
		if items[j].StartDate != nil {
			tj = *items[j].StartDate
		}
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
}

func buildCycleActivityLog(workspaceID, cycleID, actorID, actionType, body string, metadata map[string]interface{}, now time.Time) *domain.ActivityLog {
	entID := cycleID
	var actorPtr *string
	if actorID != "" {
		a := actorID
		actorPtr = &a
	}
	var bodyPtr *string
	if body != "" {
		b := body
		bodyPtr = &b
	}
	return &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "cycle",
		EntityID:    &entID,
		ActorID:     actorPtr,
		ActionType:  actionType,
		Body:        bodyPtr,
		Metadata:    metadata,
		CreatedAt:   now,
	}
}

func insertCycleActivityLogTx(ctx context.Context, tx pgx.Tx, log *domain.ActivityLog) error {
	meta := log.Metadata
	if meta == nil {
		meta = make(map[string]interface{})
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte("{}")
	}
	query := `
		INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	if _, err := tx.Exec(ctx, query, log.ID, log.WorkspaceID, log.IssueID, log.EntityType, log.EntityID, log.ActorID, log.ActionType, log.Body, metaJSON, log.CreatedAt); err != nil {
		return fmt.Errorf("insert cycle activity log (%s): %w", log.ActionType, err)
	}
	return nil
}
