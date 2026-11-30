package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"traceline/internal/domain"
)

// Repository defines data access operations for projects, columns, and board views.
type Repository interface {
	CreateProjectWithColumns(ctx context.Context, project *domain.Project, columns []*domain.Column, log *domain.ActivityLog) error
	GetProjectByID(ctx context.Context, workspaceID, projectID string) (*domain.Project, error)
	ListProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error)
	GetColumnsByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.Column, error)
	GetIssuesByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.IssueDetail, error)
	GetWorkspaceLabels(ctx context.Context, workspaceID string) ([]*domain.Label, error)
	UpdateColumnWIPLimit(ctx context.Context, workspaceID, projectID, columnID string, wipLimit int, actorUserID string, now time.Time) (*domain.Column, error)
}

// MemoryRepository provides in-memory project storage for unit tests.
type MemoryRepository struct {
	mu           sync.RWMutex
	projects     map[string]*domain.Project // key: projectID
	columns      map[string]*domain.Column  // key: columnID
	issues       map[string]*domain.IssueDetail
	labels       map[string]*domain.Label
	activityLogs []*domain.ActivityLog
}

// NewMemoryRepository constructs a new MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		projects:     make(map[string]*domain.Project),
		columns:      make(map[string]*domain.Column),
		issues:       make(map[string]*domain.IssueDetail),
		labels:       make(map[string]*domain.Label),
		activityLogs: make([]*domain.ActivityLog, 0),
	}
}

func (m *MemoryRepository) CreateProjectWithColumns(ctx context.Context, p *domain.Project, cols []*domain.Column, log *domain.ActivityLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.projects {
		if existing.WorkspaceID == p.WorkspaceID && strings.EqualFold(existing.Key, p.Key) {
			return domain.ErrProjectKeyInUse
		}
	}

	pCopy := *p
	m.projects[p.ID] = &pCopy

	for _, c := range cols {
		cCopy := *c
		m.columns[c.ID] = &cCopy
	}

	if log != nil {
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	return nil
}

func (m *MemoryRepository) GetProjectByID(ctx context.Context, workspaceID, projectID string) (*domain.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	p, ok := m.projects[projectID]
	if !ok || p.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	cpy := *p
	return &cpy, nil
}

func (m *MemoryRepository) ListProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*domain.Project
	for _, p := range m.projects {
		if p.WorkspaceID == workspaceID {
			cpy := *p
			result = append(result, &cpy)
		}
	}
	return result, nil
}

func (m *MemoryRepository) GetColumnsByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.Column, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*domain.Column
	for _, c := range m.columns {
		if c.WorkspaceID == workspaceID && c.ProjectID == projectID {
			cpy := *c
			result = append(result, &cpy)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Position < result[j].Position
	})
	return result, nil
}

func (m *MemoryRepository) GetIssuesByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.IssueDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*domain.IssueDetail
	for _, i := range m.issues {
		if i.WorkspaceID == workspaceID && i.ProjectID == projectID {
			cpy := *i
			result = append(result, &cpy)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Position < result[j].Position
	})
	return result, nil
}

func (m *MemoryRepository) GetWorkspaceLabels(ctx context.Context, workspaceID string) ([]*domain.Label, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*domain.Label
	for _, l := range m.labels {
		if l.WorkspaceID == workspaceID {
			cpy := *l
			result = append(result, &cpy)
		}
	}
	return result, nil
}

// GetActivityLogs returns a copy of stored activity logs (intended for unit tests).
func (m *MemoryRepository) GetActivityLogs() []*domain.ActivityLog {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]*domain.ActivityLog, 0, len(m.activityLogs))
	for _, l := range m.activityLogs {
		cpy := *l
		out = append(out, &cpy)
	}
	return out
}

func (m *MemoryRepository) UpdateColumnWIPLimit(ctx context.Context, workspaceID, projectID, columnID string, wipLimit int, actorUserID string, now time.Time) (*domain.Column, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.columns[columnID]
	if !ok || c.WorkspaceID != workspaceID || c.ProjectID != projectID {
		return nil, domain.ErrNotFound
	}

	oldLimit := c.WipLimit
	c.WipLimit = wipLimit
	c.UpdatedAt = now

	activity := BuildColumnWIPActivityLog(workspaceID, projectID, c.ID, c.Name, actorUserID, oldLimit, wipLimit, now)
	m.activityLogs = append(m.activityLogs, activity)

	cpy := *c
	return &cpy, nil
}

// BuildColumnWIPActivityLog constructs the audit log entry for a column WIP limit update.
func BuildColumnWIPActivityLog(workspaceID, projectID, columnID, columnName, actorUserID string, oldLimit, newLimit int, now time.Time) *domain.ActivityLog {
	var body string
	if newLimit == 0 {
		body = fmt.Sprintf("Removed '%s' WIP limit", columnName)
	} else {
		body = fmt.Sprintf("Updated '%s' WIP limit from %d to %d", columnName, oldLimit, newLimit)
	}

	var actorPtr *string
	if strings.TrimSpace(actorUserID) != "" {
		trimmed := strings.TrimSpace(actorUserID)
		actorPtr = &trimmed
	}
	colIDCopy := columnID

	return &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "column",
		EntityID:    &colIDCopy,
		ActorID:     actorPtr,
		ActionType:  "COLUMN_WIP_UPDATED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"project_id":    projectID,
			"column_id":     columnID,
			"column_name":   columnName,
			"old_wip_limit": oldLimit,
			"new_wip_limit": newLimit,
		},
		CreatedAt: now,
	}
}

// PostgresRepository provides PostgreSQL data access for projects.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a new PostgresRepository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CreateProjectWithColumns(ctx context.Context, p *domain.Project, cols []*domain.Column, log *domain.ActivityLog) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	projectQuery := `
		INSERT INTO projects (id, workspace_id, name, key, description, issue_seq, accent_color, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	_, err = tx.Exec(ctx, projectQuery, p.ID, p.WorkspaceID, p.Name, p.Key, p.Description, p.IssueSeq, p.AccentColor, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrProjectKeyInUse
		}
		return fmt.Errorf("insert project: %w", err)
	}

	colQuery := `
		INSERT INTO columns (id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	for _, col := range cols {
		_, err = tx.Exec(ctx, colQuery, col.ID, col.WorkspaceID, col.ProjectID, col.Name, col.Category, col.Position, col.WipLimit, col.CreatedAt, col.UpdatedAt)
		if err != nil {
			return fmt.Errorf("insert default column %s: %w", col.Name, err)
		}
	}

	if log != nil {
		metaJSON, err := json.Marshal(log.Metadata)
		if err != nil {
			metaJSON = []byte("{}")
		}
		logQuery := `
			INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`
		_, err = tx.Exec(ctx, logQuery, log.ID, log.WorkspaceID, log.IssueID, log.EntityType, log.EntityID, log.ActorID, log.ActionType, log.Body, metaJSON, log.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert activity log: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) GetProjectByID(ctx context.Context, workspaceID, projectID string) (*domain.Project, error) {
	query := `
		SELECT id, workspace_id, name, key, description, issue_seq, accent_color, created_at, updated_at
		FROM projects
		WHERE id = $1 AND workspace_id = $2
	`
	var p domain.Project
	err := r.pool.QueryRow(ctx, query, projectID, workspaceID).Scan(
		&p.ID, &p.WorkspaceID, &p.Name, &p.Key, &p.Description, &p.IssueSeq, &p.AccentColor, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query project by id: %w", err)
	}
	return &p, nil
}

func (r *PostgresRepository) ListProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error) {
	query := `
		SELECT id, workspace_id, name, key, description, issue_seq, accent_color, created_at, updated_at
		FROM projects
		WHERE workspace_id = $1
		ORDER BY created_at ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("query projects: %w", err)
	}
	defer rows.Close()

	var projects []*domain.Project
	for rows.Next() {
		var p domain.Project
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Key, &p.Description, &p.IssueSeq, &p.AccentColor, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		projects = append(projects, &p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	if projects == nil {
		projects = []*domain.Project{}
	}
	return projects, nil
}

func (r *PostgresRepository) GetColumnsByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.Column, error) {
	query := `
		SELECT id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at
		FROM columns
		WHERE workspace_id = $1 AND project_id = $2
		ORDER BY position ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("query columns: %w", err)
	}
	defer rows.Close()

	var columns []*domain.Column
	for rows.Next() {
		var c domain.Column
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.ProjectID, &c.Name, &c.Category, &c.Position, &c.WipLimit, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan column: %w", err)
		}
		columns = append(columns, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate columns: %w", err)
	}
	if columns == nil {
		columns = []*domain.Column{}
	}
	return columns, nil
}

func (r *PostgresRepository) GetIssuesByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.IssueDetail, error) {
	query := `
		SELECT i.id, i.workspace_id, i.project_id, i.column_id, i.cycle_id, i.number,
		       i.title, i.description, i.priority, i.assignee_id, i.reporter_id,
		       i.position, i.version, i.due_date, i.estimate_points, i.created_at, i.updated_at,
		       p.key, c.name, c.category,
		       u.id, u.full_name, u.email, u.avatar_url,
		       r.id, r.full_name, r.email, r.avatar_url
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		INNER JOIN columns c ON i.column_id = c.id AND i.workspace_id = c.workspace_id
		LEFT JOIN users u ON i.assignee_id = u.id
		LEFT JOIN users r ON i.reporter_id = r.id
		WHERE i.workspace_id = $1 AND i.project_id = $2
		ORDER BY i.position ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("query issues: %w", err)
	}
	defer rows.Close()

	var issues []*domain.IssueDetail
	issueMap := make(map[string]*domain.IssueDetail)

	for rows.Next() {
		var (
			d                                domain.IssueDetail
			projKey, colName, colCat         string
			uID, uName, uEmail, uAvatar      *string
			rID, rName, rEmail, rAvatar      *string
		)
		err := rows.Scan(
			&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ColumnID, &d.CycleID, &d.Number,
			&d.Title, &d.Description, &d.Priority, &d.AssigneeID, &d.ReporterID,
			&d.Position, &d.Version, &d.DueDate, &d.EstimatePoints, &d.CreatedAt, &d.UpdatedAt,
			&projKey, &colName, &colCat,
			&uID, &uName, &uEmail, &uAvatar,
			&rID, &rName, &rEmail, &rAvatar,
		)
		if err != nil {
			return nil, fmt.Errorf("scan issue: %w", err)
		}

		d.Key = domain.FormatIssueKey(projKey, d.Number)
		d.ColumnName = colName
		d.ColumnCategory = colCat
		d.Labels = []*domain.LabelSummary{}

		if uID != nil && *uID != "" {
			d.Assignee = &domain.UserSummary{
				ID:        *uID,
				FullName:  derefString(uName),
				Email:     derefString(uEmail),
				AvatarURL: uAvatar,
			}
		}
		if rID != nil && *rID != "" {
			d.Reporter = &domain.UserSummary{
				ID:        *rID,
				FullName:  derefString(rName),
				Email:     derefString(rEmail),
				AvatarURL: rAvatar,
			}
		}

		issues = append(issues, &d)
		issueMap[d.ID] = &d
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate issues: %w", err)
	}

	if len(issues) > 0 {
		labelQuery := `
			SELECT il.issue_id, l.id, l.name, l.color_hex
			FROM issue_labels il
			INNER JOIN labels l ON il.label_id = l.id AND il.workspace_id = l.workspace_id
			WHERE il.workspace_id = $1
			ORDER BY l.name ASC
		`
		labelRows, err := r.pool.Query(ctx, labelQuery, workspaceID)
		if err == nil {
			defer labelRows.Close()
			for labelRows.Next() {
				var issueID string
				var lbl domain.LabelSummary
				if err := labelRows.Scan(&issueID, &lbl.ID, &lbl.Name, &lbl.ColorHex); err == nil {
					if iss, found := issueMap[issueID]; found {
						iss.Labels = append(iss.Labels, &lbl)
					}
				}
			}
		}
	}

	if issues == nil {
		issues = []*domain.IssueDetail{}
	}
	return issues, nil
}

func (r *PostgresRepository) GetWorkspaceLabels(ctx context.Context, workspaceID string) ([]*domain.Label, error) {
	query := `
		SELECT id, workspace_id, name, color_hex, created_at, updated_at
		FROM labels
		WHERE workspace_id = $1
		ORDER BY name ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("query labels: %w", err)
	}
	defer rows.Close()

	var labels []*domain.Label
	for rows.Next() {
		var l domain.Label
		if err := rows.Scan(&l.ID, &l.WorkspaceID, &l.Name, &l.ColorHex, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan label: %w", err)
		}
		labels = append(labels, &l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate labels: %w", err)
	}
	if labels == nil {
		labels = []*domain.Label{}
	}
	return labels, nil
}

func (r *PostgresRepository) UpdateColumnWIPLimit(ctx context.Context, workspaceID, projectID, columnID string, wipLimit int, actorUserID string, now time.Time) (*domain.Column, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing domain.Column
	selectQuery := `
		SELECT id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at
		FROM columns
		WHERE id = $1 AND workspace_id = $2 AND project_id = $3
		FOR UPDATE
	`
	err = tx.QueryRow(ctx, selectQuery, columnID, workspaceID, projectID).Scan(
		&existing.ID, &existing.WorkspaceID, &existing.ProjectID, &existing.Name,
		&existing.Category, &existing.Position, &existing.WipLimit, &existing.CreatedAt, &existing.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query column for wip update: %w", err)
	}

	var updated domain.Column
	updateQuery := `
		UPDATE columns
		SET wip_limit = $1, updated_at = $2
		WHERE id = $3 AND workspace_id = $4 AND project_id = $5
		RETURNING id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at
	`
	err = tx.QueryRow(ctx, updateQuery, wipLimit, now, columnID, workspaceID, projectID).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.ProjectID, &updated.Name,
		&updated.Category, &updated.Position, &updated.WipLimit, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update column wip_limit: %w", err)
	}

	activity := BuildColumnWIPActivityLog(workspaceID, projectID, updated.ID, updated.Name, actorUserID, existing.WipLimit, wipLimit, now)
	metaJSON, err := json.Marshal(activity.Metadata)
	if err != nil {
		metaJSON = []byte("{}")
	}
	logQuery := `
		INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	if _, err = tx.Exec(ctx, logQuery,
		activity.ID, activity.WorkspaceID, activity.IssueID, activity.EntityType,
		activity.EntityID, activity.ActorID, activity.ActionType, activity.Body, metaJSON, activity.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("insert column wip activity log: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit column wip update: %w", err)
	}
	return &updated, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
