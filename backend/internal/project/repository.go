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
	CreateLabel(ctx context.Context, label *domain.Label) (*domain.Label, error)
	UpdateLabel(ctx context.Context, workspaceID, labelID string, name, colorHex *string, now time.Time) (*domain.Label, error)
	DeleteLabel(ctx context.Context, workspaceID, labelID string) error
	UpdateColumnWIPLimit(ctx context.Context, workspaceID, projectID, columnID string, wipLimit int, actorUserID string, now time.Time) (*domain.Column, error)
	UpdateProject(ctx context.Context, workspaceID, projectID string, name, description *string, clearDescription bool, actorUserID string, now time.Time) (*domain.Project, error)
	DeleteProject(ctx context.Context, workspaceID, projectID string) error
	CreateColumn(ctx context.Context, col *domain.Column, actorUserID string) (*domain.Column, error)
	UpdateColumn(ctx context.Context, workspaceID, projectID, columnID string, name, category *string, position *float64, wipLimit *int, actorUserID string, now time.Time) (*domain.Column, error)
	DeleteColumn(ctx context.Context, workspaceID, projectID, columnID, actorUserID string, now time.Time) error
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
		if i.WorkspaceID == workspaceID && i.ProjectID == projectID && i.ArchivedAt == nil {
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
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

func (m *MemoryRepository) CreateLabel(ctx context.Context, label *domain.Label) (*domain.Label, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.labels {
		if existing.WorkspaceID == label.WorkspaceID && strings.EqualFold(existing.Name, label.Name) {
			return nil, domain.ErrLabelNameInUse
		}
	}
	cpy := *label
	m.labels[label.ID] = &cpy
	ret := *label
	return &ret, nil
}

func (m *MemoryRepository) UpdateLabel(ctx context.Context, workspaceID, labelID string, name, colorHex *string, now time.Time) (*domain.Label, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	lbl, ok := m.labels[labelID]
	if !ok || lbl.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	if name != nil {
		for _, other := range m.labels {
			if other.ID != labelID && other.WorkspaceID == workspaceID && strings.EqualFold(other.Name, *name) {
				return nil, domain.ErrLabelNameInUse
			}
		}
		lbl.Name = *name
	}
	if colorHex != nil {
		lbl.ColorHex = *colorHex
	}
	lbl.UpdatedAt = now
	cpy := *lbl
	return &cpy, nil
}

func (m *MemoryRepository) DeleteLabel(ctx context.Context, workspaceID, labelID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	lbl, ok := m.labels[labelID]
	if !ok || lbl.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	delete(m.labels, labelID)
	for _, iss := range m.issues {
		if iss.WorkspaceID != workspaceID || len(iss.Labels) == 0 {
			continue
		}
		filtered := iss.Labels[:0]
		for _, item := range iss.Labels {
			if item != nil && item.ID != labelID {
				filtered = append(filtered, item)
			}
		}
		iss.Labels = filtered
	}
	return nil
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

func (m *MemoryRepository) UpdateProject(ctx context.Context, workspaceID, projectID string, name, description *string, clearDescription bool, actorUserID string, now time.Time) (*domain.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	p, ok := m.projects[projectID]
	if !ok || p.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	if name != nil {
		p.Name = *name
	}
	if clearDescription {
		p.Description = nil
	} else if description != nil {
		v := *description
		p.Description = &v
	}
	p.UpdatedAt = now
	cpy := *p
	return &cpy, nil
}

func (m *MemoryRepository) DeleteProject(ctx context.Context, workspaceID, projectID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	p, ok := m.projects[projectID]
	if !ok || p.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	delete(m.projects, projectID)
	for id, col := range m.columns {
		if col.WorkspaceID == workspaceID && col.ProjectID == projectID {
			delete(m.columns, id)
		}
	}
	for id, iss := range m.issues {
		if iss.WorkspaceID == workspaceID && iss.ProjectID == projectID {
			delete(m.issues, id)
		}
	}
	return nil
}

func (m *MemoryRepository) CreateColumn(ctx context.Context, col *domain.Column, actorUserID string) (*domain.Column, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	p, ok := m.projects[col.ProjectID]
	if !ok || p.WorkspaceID != col.WorkspaceID {
		return nil, domain.ErrNotFound
	}
	if col.Position == 0 {
		maxPos := 0.0
		for _, c := range m.columns {
			if c.WorkspaceID == col.WorkspaceID && c.ProjectID == col.ProjectID && c.Position > maxPos {
				maxPos = c.Position
			}
		}
		col.Position = maxPos + 1000.0
	}
	cpy := *col
	m.columns[col.ID] = &cpy

	body := fmt.Sprintf("Created column '%s'", col.Name)
	colIDCopy := col.ID
	var actorPtr *string
	if strings.TrimSpace(actorUserID) != "" {
		a := strings.TrimSpace(actorUserID)
		actorPtr = &a
	}
	m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: col.WorkspaceID,
		EntityType:  "column",
		EntityID:    &colIDCopy,
		ActorID:     actorPtr,
		ActionType:  "COLUMN_CREATED",
		Body:        &body,
		Metadata:    map[string]interface{}{"project_id": col.ProjectID, "column_id": col.ID, "name": col.Name, "category": col.Category},
		CreatedAt:   col.CreatedAt,
	})
	ret := *col
	return &ret, nil
}

func (m *MemoryRepository) UpdateColumn(ctx context.Context, workspaceID, projectID, columnID string, name, category *string, position *float64, wipLimit *int, actorUserID string, now time.Time) (*domain.Column, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.columns[columnID]
	if !ok || c.WorkspaceID != workspaceID || c.ProjectID != projectID {
		return nil, domain.ErrNotFound
	}
	oldLimit := c.WipLimit
	if name != nil {
		c.Name = *name
	}
	if category != nil {
		c.Category = *category
	}
	if position != nil {
		c.Position = *position
	}
	if wipLimit != nil {
		c.WipLimit = *wipLimit
	}
	c.UpdatedAt = now

	if wipLimit != nil && *wipLimit != oldLimit {
		m.activityLogs = append(m.activityLogs, BuildColumnWIPActivityLog(workspaceID, projectID, c.ID, c.Name, actorUserID, oldLimit, *wipLimit, now))
	} else {
		body := fmt.Sprintf("Updated column '%s'", c.Name)
		colIDCopy := c.ID
		var actorPtr *string
		if strings.TrimSpace(actorUserID) != "" {
			a := strings.TrimSpace(actorUserID)
			actorPtr = &a
		}
		m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
			ID:          uuid.New().String(),
			WorkspaceID: workspaceID,
			EntityType:  "column",
			EntityID:    &colIDCopy,
			ActorID:     actorPtr,
			ActionType:  "COLUMN_UPDATED",
			Body:        &body,
			Metadata:    map[string]interface{}{"project_id": projectID, "column_id": c.ID, "name": c.Name, "category": c.Category, "position": c.Position},
			CreatedAt:   now,
		})
	}
	cpy := *c
	return &cpy, nil
}

func (m *MemoryRepository) DeleteColumn(ctx context.Context, workspaceID, projectID, columnID, actorUserID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.columns[columnID]
	if !ok || c.WorkspaceID != workspaceID || c.ProjectID != projectID {
		return domain.ErrNotFound
	}
	for _, iss := range m.issues {
		if iss.WorkspaceID == workspaceID && iss.ProjectID == projectID && iss.ColumnID == columnID {
			return domain.ErrColumnNotEmpty
		}
	}
	delete(m.columns, columnID)
	body := fmt.Sprintf("Deleted column '%s'", c.Name)
	colIDCopy := c.ID
	var actorPtr *string
	if strings.TrimSpace(actorUserID) != "" {
		a := strings.TrimSpace(actorUserID)
		actorPtr = &a
	}
	m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		EntityType:  "column",
		EntityID:    &colIDCopy,
		ActorID:     actorPtr,
		ActionType:  "COLUMN_DELETED",
		Body:        &body,
		Metadata:    map[string]interface{}{"project_id": projectID, "column_id": columnID, "name": c.Name},
		CreatedAt:   now,
	})
	return nil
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
		       i.title, i.description, i.priority, i.assignee_id, COALESCE(i.reporter_id::text, ''),
		       i.position, i.version, i.due_date, i.estimate_points, i.archived_at, i.created_at, i.updated_at,
		       p.key, c.name, c.category,
		       u.id, u.full_name, u.email, u.avatar_url,
		       r.id, r.full_name, r.email, r.avatar_url
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		INNER JOIN columns c ON i.column_id = c.id AND i.workspace_id = c.workspace_id
		LEFT JOIN users u ON i.assignee_id = u.id
		LEFT JOIN users r ON i.reporter_id = r.id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.archived_at IS NULL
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
			&d.Position, &d.Version, &d.DueDate, &d.EstimatePoints, &d.ArchivedAt, &d.CreatedAt, &d.UpdatedAt,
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

func (r *PostgresRepository) CreateLabel(ctx context.Context, label *domain.Label) (*domain.Label, error) {
	query := `
		INSERT INTO labels (id, workspace_id, name, color_hex, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, workspace_id, name, color_hex, created_at, updated_at
	`
	var out domain.Label
	err := r.pool.QueryRow(ctx, query, label.ID, label.WorkspaceID, label.Name, label.ColorHex, label.CreatedAt, label.UpdatedAt).Scan(
		&out.ID, &out.WorkspaceID, &out.Name, &out.ColorHex, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrLabelNameInUse
		}
		return nil, fmt.Errorf("insert label: %w", err)
	}
	return &out, nil
}

func (r *PostgresRepository) UpdateLabel(ctx context.Context, workspaceID, labelID string, name, colorHex *string, now time.Time) (*domain.Label, error) {
	var existing domain.Label
	err := r.pool.QueryRow(ctx, `
		SELECT id, workspace_id, name, color_hex, created_at, updated_at
		FROM labels
		WHERE id = $1 AND workspace_id = $2
	`, labelID, workspaceID).Scan(&existing.ID, &existing.WorkspaceID, &existing.Name, &existing.ColorHex, &existing.CreatedAt, &existing.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("fetch label: %w", err)
	}

	nextName := existing.Name
	if name != nil {
		nextName = *name
	}
	nextColor := existing.ColorHex
	if colorHex != nil {
		nextColor = *colorHex
	}

	var updated domain.Label
	err = r.pool.QueryRow(ctx, `
		UPDATE labels
		SET name = $1, color_hex = $2, updated_at = $3
		WHERE id = $4 AND workspace_id = $5
		RETURNING id, workspace_id, name, color_hex, created_at, updated_at
	`, nextName, nextColor, now, labelID, workspaceID).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.Name, &updated.ColorHex, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrLabelNameInUse
		}
		return nil, fmt.Errorf("update label: %w", err)
	}
	return &updated, nil
}

func (r *PostgresRepository) DeleteLabel(ctx context.Context, workspaceID, labelID string) error {
	res, err := r.pool.Exec(ctx, `DELETE FROM labels WHERE id = $1 AND workspace_id = $2`, labelID, workspaceID)
	if err != nil {
		return fmt.Errorf("delete label: %w", err)
	}
	if res.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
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

func (r *PostgresRepository) UpdateProject(ctx context.Context, workspaceID, projectID string, name, description *string, clearDescription bool, actorUserID string, now time.Time) (*domain.Project, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current domain.Project
	err = tx.QueryRow(ctx, `
		SELECT id, workspace_id, name, key, description, issue_seq, accent_color, created_at, updated_at
		FROM projects
		WHERE id = $1 AND workspace_id = $2
		FOR UPDATE
	`, projectID, workspaceID).Scan(&current.ID, &current.WorkspaceID, &current.Name, &current.Key, &current.Description, &current.IssueSeq, &current.AccentColor, &current.CreatedAt, &current.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock project: %w", err)
	}

	nextName := current.Name
	if name != nil {
		nextName = *name
	}
	nextDesc := current.Description
	if clearDescription {
		nextDesc = nil
	} else if description != nil {
		v := *description
		nextDesc = &v
	}

	var updated domain.Project
	err = tx.QueryRow(ctx, `
		UPDATE projects
		SET name = $1, description = $2, updated_at = $3
		WHERE id = $4 AND workspace_id = $5
		RETURNING id, workspace_id, name, key, description, issue_seq, accent_color, created_at, updated_at
	`, nextName, nextDesc, now, projectID, workspaceID).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.Name, &updated.Key, &updated.Description,
		&updated.IssueSeq, &updated.AccentColor, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update project: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *PostgresRepository) DeleteProject(ctx context.Context, workspaceID, projectID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Delete issues first because fk_issues_project_column has ON DELETE RESTRICT
	if _, err := tx.Exec(ctx, `DELETE FROM issues WHERE workspace_id = $1 AND project_id = $2`, workspaceID, projectID); err != nil {
		return fmt.Errorf("delete project issues: %w", err)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM projects WHERE id = $1 AND workspace_id = $2`, projectID, workspaceID)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) CreateColumn(ctx context.Context, col *domain.Column, actorUserID string) (*domain.Column, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2`, col.ProjectID, col.WorkspaceID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("check project: %w", err)
	}

	if col.Position == 0 {
		var maxPos float64
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) FROM columns WHERE workspace_id = $1 AND project_id = $2`, col.WorkspaceID, col.ProjectID).Scan(&maxPos)
		col.Position = maxPos + 1000.0
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO columns (id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, col.ID, col.WorkspaceID, col.ProjectID, col.Name, col.Category, col.Position, col.WipLimit, col.CreatedAt, col.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert column: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	cpy := *col
	return &cpy, nil
}

func (r *PostgresRepository) UpdateColumn(ctx context.Context, workspaceID, projectID, columnID string, name, category *string, position *float64, wipLimit *int, actorUserID string, now time.Time) (*domain.Column, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing domain.Column
	err = tx.QueryRow(ctx, `
		SELECT id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at
		FROM columns
		WHERE id = $1 AND workspace_id = $2 AND project_id = $3
		FOR UPDATE
	`, columnID, workspaceID, projectID).Scan(
		&existing.ID, &existing.WorkspaceID, &existing.ProjectID, &existing.Name,
		&existing.Category, &existing.Position, &existing.WipLimit, &existing.CreatedAt, &existing.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock column: %w", err)
	}

	nextName := existing.Name
	if name != nil {
		nextName = *name
	}
	nextCategory := existing.Category
	if category != nil {
		nextCategory = *category
	}
	nextPosition := existing.Position
	if position != nil {
		nextPosition = *position
	}
	nextWipLimit := existing.WipLimit
	if wipLimit != nil {
		nextWipLimit = *wipLimit
	}

	var updated domain.Column
	err = tx.QueryRow(ctx, `
		UPDATE columns
		SET name = $1, category = $2, position = $3, wip_limit = $4, updated_at = $5
		WHERE id = $6 AND workspace_id = $7 AND project_id = $8
		RETURNING id, workspace_id, project_id, name, category, position, wip_limit, created_at, updated_at
	`, nextName, nextCategory, nextPosition, nextWipLimit, now, columnID, workspaceID, projectID).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.ProjectID, &updated.Name,
		&updated.Category, &updated.Position, &updated.WipLimit, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update column: %w", err)
	}

	if wipLimit != nil && *wipLimit != existing.WipLimit {
		activity := BuildColumnWIPActivityLog(workspaceID, projectID, updated.ID, updated.Name, actorUserID, existing.WipLimit, *wipLimit, now)
		metaJSON, _ := json.Marshal(activity.Metadata)
		_, err = tx.Exec(ctx, `
			INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`, activity.ID, activity.WorkspaceID, activity.IssueID, activity.EntityType, activity.EntityID, activity.ActorID, activity.ActionType, activity.Body, metaJSON, activity.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("insert wip activity log: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *PostgresRepository) DeleteColumn(ctx context.Context, workspaceID, projectID, columnID, actorUserID string, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM columns WHERE id = $1 AND workspace_id = $2 AND project_id = $3 FOR UPDATE`, columnID, workspaceID, projectID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("lock column: %w", err)
	}

	var issueCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM issues WHERE workspace_id = $1 AND project_id = $2 AND column_id = $3`, workspaceID, projectID, columnID).Scan(&issueCount); err != nil {
		return fmt.Errorf("count column issues: %w", err)
	}
	if issueCount > 0 {
		return domain.ErrColumnNotEmpty
	}

	if _, err := tx.Exec(ctx, `DELETE FROM columns WHERE id = $1 AND workspace_id = $2 AND project_id = $3`, columnID, workspaceID, projectID); err != nil {
		return fmt.Errorf("delete column: %w", err)
	}
	return tx.Commit(ctx)
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
