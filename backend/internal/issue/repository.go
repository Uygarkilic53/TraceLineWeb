package issue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"traceline/internal/domain"
)

// MoveIssueRepoInput holds validated parameters for an atomic issue move/reorder operation.
type MoveIssueRepoInput struct {
	WorkspaceID      string
	IssueID          string
	TargetColumnID   string
	NewPosition      float64
	Version          int
	ActorUserID      string
	ClientMutationID *string
	Now              time.Time
}

// UpdateIssueRepoInput holds validated parameters for an atomic partial issue update.
type UpdateIssueRepoInput struct {
	WorkspaceID    string
	IssueID        string
	Title          *string
	SetDescription bool
	Description    *string
	Priority       *string
	SetAssigneeID  bool
	AssigneeID     *string
	SetCycleID     bool
	CycleID        *string
	ColumnID       *string
	Version        int
	ActorUserID    string
	Now            time.Time
}

// Repository defines data access operations for issues, comments, and issue activity logs.
type Repository interface {
	CheckColumnBelongsToProject(ctx context.Context, workspaceID, projectID, columnID string) (columnName, columnCategory string, err error)
	CheckUserIsMember(ctx context.Context, workspaceID, userID string) (bool, error)
	CreateIssueAtomic(ctx context.Context, issue *domain.Issue, log *domain.ActivityLog) (projectKey string, newSeq int, newPos float64, err error)
	GetIssueByID(ctx context.Context, workspaceID, issueID string) (*domain.IssueDetail, error)
	GetIssueActivityLogs(ctx context.Context, workspaceID, issueID string) ([]*domain.ActivityLog, error)
	GetIssueComments(ctx context.Context, workspaceID, issueID string) ([]*domain.Comment, error)
	CreateCommentAtomic(ctx context.Context, comment *domain.Comment, log *domain.ActivityLog) (*domain.Comment, string, error)
	UpdateComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, body string, now time.Time) (*domain.Comment, string, error)
	DeleteComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, actorRole string) (string, error)
	MoveIssueAtomic(ctx context.Context, input MoveIssueRepoInput) (*domain.MoveIssueResult, error)
	UpdateIssueAtomic(ctx context.Context, input UpdateIssueRepoInput) (*domain.IssueDetail, error)
}

// MemoryRepository provides in-memory issue store for unit testing.
type MemoryRepository struct {
	mu           sync.RWMutex
	columns      map[string]*domain.Column // key: colID
	cycles       map[string]*domain.Cycle  // key: cycleID
	members      map[string]bool           // key: wsID:userID
	users        map[string]*domain.UserSummary
	projects     map[string]*domain.Project
	issues       map[string]*domain.IssueDetail
	comments     map[string]*domain.Comment
	activityLogs []*domain.ActivityLog
}

// NewMemoryRepository constructs a new MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		columns:      make(map[string]*domain.Column),
		cycles:       make(map[string]*domain.Cycle),
		members:      make(map[string]bool),
		users:        make(map[string]*domain.UserSummary),
		projects:     make(map[string]*domain.Project),
		issues:       make(map[string]*domain.IssueDetail),
		comments:     make(map[string]*domain.Comment),
		activityLogs: make([]*domain.ActivityLog, 0),
	}
}

func (m *MemoryRepository) SetUser(u *domain.UserSummary) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *u
	m.users[u.ID] = &cpy
}

func (m *MemoryRepository) SetCycle(c *domain.Cycle) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *c
	m.cycles[c.ID] = &cpy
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

func (m *MemoryRepository) SetMember(workspaceID, userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.members[fmt.Sprintf("%s:%s", workspaceID, userID)] = true
}

func (m *MemoryRepository) CheckColumnBelongsToProject(ctx context.Context, workspaceID, projectID, columnID string) (string, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.columns[columnID]
	if !ok || c.WorkspaceID != workspaceID || c.ProjectID != projectID {
		return "", "", domain.ErrNotFound
	}
	return c.Name, c.Category, nil
}

func (m *MemoryRepository) CheckUserIsMember(ctx context.Context, workspaceID, userID string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	isMember := m.members[fmt.Sprintf("%s:%s", workspaceID, userID)]
	return isMember, nil
}

func (m *MemoryRepository) CreateIssueAtomic(ctx context.Context, iss *domain.Issue, log *domain.ActivityLog) (string, int, float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	p, ok := m.projects[iss.ProjectID]
	if !ok || p.WorkspaceID != iss.WorkspaceID {
		return "", 0, 0, domain.ErrNotFound
	}

	if iss.CycleID != nil {
		cyc, ok := m.cycles[*iss.CycleID]
		if !ok || cyc.WorkspaceID != iss.WorkspaceID || cyc.ProjectID != iss.ProjectID {
			return "", 0, 0, fmt.Errorf("%w: cycle does not exist in this project", domain.ErrInvalidInput)
		}
		if cyc.Status == domain.CycleStatusCompleted {
			return "", 0, 0, domain.ErrCompletedCycleAssignment
		}
	}

	p.IssueSeq++
	newSeq := p.IssueSeq
	iss.Number = newSeq

	var maxPos float64
	for _, existing := range m.issues {
		if existing.WorkspaceID == iss.WorkspaceID && existing.ProjectID == iss.ProjectID && existing.ColumnID == iss.ColumnID {
			if existing.Position > maxPos {
				maxPos = existing.Position
			}
		}
	}
	newPos := maxPos + 1000.0
	iss.Position = newPos

	key := domain.FormatIssueKey(p.Key, newSeq)
	colName := "Todo"
	colCat := "unstarted"
	if c, ok := m.columns[iss.ColumnID]; ok {
		colName = c.Name
		colCat = c.Category
	}

	detail := &domain.IssueDetail{
		ID:             iss.ID,
		WorkspaceID:    iss.WorkspaceID,
		ProjectID:      iss.ProjectID,
		ColumnID:       iss.ColumnID,
		CycleID:        iss.CycleID,
		Number:         iss.Number,
		Key:            key,
		Title:          iss.Title,
		Description:    iss.Description,
		Priority:       iss.Priority,
		AssigneeID:     iss.AssigneeID,
		ReporterID:     iss.ReporterID,
		Position:       newPos,
		Version:        1,
		DueDate:        iss.DueDate,
		EstimatePoints: iss.EstimatePoints,
		CreatedAt:      iss.CreatedAt,
		UpdatedAt:      iss.UpdatedAt,
		ColumnName:     colName,
		ColumnCategory: colCat,
		Labels:         []*domain.LabelSummary{},
	}
	m.issues[iss.ID] = detail

	if log != nil {
		if log.Metadata == nil {
			log.Metadata = make(map[string]interface{})
		}
		log.Metadata["issue_key"] = key
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	return p.Key, newSeq, newPos, nil
}

func (m *MemoryRepository) GetIssueByID(ctx context.Context, workspaceID, issueID string) (*domain.IssueDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	iss, ok := m.issues[issueID]
	if !ok || iss.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	return copyIssueDetail(iss), nil
}

func (m *MemoryRepository) GetIssueActivityLogs(ctx context.Context, workspaceID, issueID string) ([]*domain.ActivityLog, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var logs []*domain.ActivityLog
	for _, l := range m.activityLogs {
		if l.WorkspaceID == workspaceID {
			isMatch := (l.IssueID != nil && *l.IssueID == issueID) || (l.EntityType == "issue" && l.EntityID != nil && *l.EntityID == issueID)
			if isMatch {
				cpy := *l
				logs = append(logs, &cpy)
			}
		}
	}
	if logs == nil {
		logs = []*domain.ActivityLog{}
	}
	return logs, nil
}

func (m *MemoryRepository) GetIssueComments(ctx context.Context, workspaceID, issueID string) ([]*domain.Comment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	comments := make([]*domain.Comment, 0)
	for _, c := range m.comments {
		if c.WorkspaceID == workspaceID && c.IssueID == issueID {
			comments = append(comments, copyComment(c))
		}
	}
	sort.Slice(comments, func(i, j int) bool {
		if comments[i].CreatedAt.Equal(comments[j].CreatedAt) {
			return comments[i].ID < comments[j].ID
		}
		return comments[i].CreatedAt.Before(comments[j].CreatedAt)
	})
	return comments, nil
}

func (m *MemoryRepository) CreateCommentAtomic(ctx context.Context, comment *domain.Comment, log *domain.ActivityLog) (*domain.Comment, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	iss, ok := m.issues[comment.IssueID]
	if !ok || iss.WorkspaceID != comment.WorkspaceID {
		return nil, "", domain.ErrNotFound
	}

	cpy := copyComment(comment)
	if cpy.AuthorID != nil {
		if u, ok := m.users[*cpy.AuthorID]; ok {
			uc := *u
			cpy.Author = &uc
		}
	}
	m.comments[cpy.ID] = cpy

	if log != nil {
		l := *log
		if l.Metadata == nil {
			l.Metadata = make(map[string]interface{})
		}
		l.Metadata["issue_key"] = iss.Key
		m.activityLogs = append(m.activityLogs, &l)
	}

	return copyComment(cpy), iss.ProjectID, nil
}

func (m *MemoryRepository) UpdateComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, body string, now time.Time) (*domain.Comment, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	iss, ok := m.issues[issueID]
	if !ok || iss.WorkspaceID != workspaceID {
		return nil, "", domain.ErrNotFound
	}

	c, ok := m.comments[commentID]
	if !ok || c.WorkspaceID != workspaceID || c.IssueID != issueID {
		return nil, "", domain.ErrNotFound
	}
	if c.AuthorID == nil || *c.AuthorID != actorUserID {
		return nil, "", domain.ErrForbidden
	}

	c.Body = body
	c.UpdatedAt = now
	return copyComment(c), iss.ProjectID, nil
}

func (m *MemoryRepository) DeleteComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, actorRole string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	iss, ok := m.issues[issueID]
	if !ok || iss.WorkspaceID != workspaceID {
		return "", domain.ErrNotFound
	}

	c, ok := m.comments[commentID]
	if !ok || c.WorkspaceID != workspaceID || c.IssueID != issueID {
		return "", domain.ErrNotFound
	}

	isAuthor := c.AuthorID != nil && *c.AuthorID == actorUserID
	isPrivileged := actorRole == domain.RoleOwner || actorRole == domain.RoleAdmin
	if !isAuthor && !isPrivileged {
		return "", domain.ErrForbidden
	}

	delete(m.comments, commentID)
	return iss.ProjectID, nil
}

func (m *MemoryRepository) MoveIssueAtomic(ctx context.Context, input MoveIssueRepoInput) (*domain.MoveIssueResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.issues[input.IssueID]
	if !ok || existing.WorkspaceID != input.WorkspaceID {
		return nil, domain.ErrNotFound
	}

	toCol, ok := m.columns[input.TargetColumnID]
	if !ok || toCol.WorkspaceID != input.WorkspaceID || toCol.ProjectID != existing.ProjectID {
		return nil, fmt.Errorf("%w: target column does not exist in this project", domain.ErrInvalidInput)
	}

	if input.TargetColumnID != existing.ColumnID && toCol.WipLimit > 0 {
		count := 0
		for _, iss := range m.issues {
			if iss.WorkspaceID == input.WorkspaceID && iss.ProjectID == existing.ProjectID && iss.ColumnID == input.TargetColumnID {
				count++
			}
		}
		if _, err := domain.CheckWIPLimit(count, toCol.WipLimit, domain.WIPPolicyStrict); err != nil {
			return nil, &domain.WIPLimitError{
				ColumnID:   toCol.ID,
				ColumnName: toCol.Name,
				WIPLimit:   toCol.WipLimit,
			}
		}
	}

	if existing.Version != input.Version {
		return nil, &domain.ConflictError{
			CurrentIssue: copyIssueDetail(existing),
		}
	}

	oldColID := existing.ColumnID
	oldColName := existing.ColumnName

	existing.ColumnID = toCol.ID
	existing.ColumnName = toCol.Name
	existing.ColumnCategory = toCol.Category
	existing.Position = input.NewPosition
	existing.Version++
	existing.UpdatedAt = input.Now

	var colIssues []*domain.IssueDetail
	for _, iss := range m.issues {
		if iss.WorkspaceID == input.WorkspaceID && iss.ProjectID == existing.ProjectID && iss.ColumnID == toCol.ID {
			colIssues = append(colIssues, iss)
		}
	}
	sort.Slice(colIssues, func(i, j int) bool {
		if colIssues[i].Position == colIssues[j].Position {
			return colIssues[i].ID < colIssues[j].ID
		}
		return colIssues[i].Position < colIssues[j].Position
	})

	needsRebalance := false
	for i := 0; i < len(colIssues)-1; i++ {
		if domain.ShouldRebalance(colIssues[i].Position, colIssues[i+1].Position) {
			needsRebalance = true
			break
		}
	}

	colPositions := []domain.ColumnPosition{}
	if needsRebalance {
		rebalanced := domain.GenerateRebalancedPositions(len(colIssues))
		colPositions = make([]domain.ColumnPosition, len(colIssues))
		for i, ci := range colIssues {
			ci.Position = rebalanced[i]
			colPositions[i] = domain.ColumnPosition{
				IssueID:  ci.ID,
				Position: rebalanced[i],
				Version:  ci.Version,
			}
		}
	}

	if toCol.ID != oldColID {
		m.activityLogs = append(m.activityLogs, buildMovedActivityLog(
			input.WorkspaceID, existing.ID, input.ActorUserID, existing.Key,
			oldColID, oldColName, toCol.ID, toCol.Name, input.Now,
		))
	}

	return &domain.MoveIssueResult{
		Issue:           copyIssueDetail(existing),
		Rebalanced:      needsRebalance,
		ColumnPositions: colPositions,
	}, nil
}

func (m *MemoryRepository) UpdateIssueAtomic(ctx context.Context, input UpdateIssueRepoInput) (*domain.IssueDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.issues[input.IssueID]
	if !ok || existing.WorkspaceID != input.WorkspaceID {
		return nil, domain.ErrNotFound
	}

	if input.SetAssigneeID && input.AssigneeID != nil {
		if !m.members[fmt.Sprintf("%s:%s", input.WorkspaceID, *input.AssigneeID)] {
			return nil, domain.ErrInvalidAssignee
		}
	}

	if input.SetCycleID && input.CycleID != nil {
		cyc, ok := m.cycles[*input.CycleID]
		if !ok || cyc.WorkspaceID != input.WorkspaceID || cyc.ProjectID != existing.ProjectID {
			return nil, fmt.Errorf("%w: cycle does not exist in this project", domain.ErrInvalidInput)
		}
		if cyc.Status == domain.CycleStatusCompleted {
			return nil, domain.ErrCompletedCycleAssignment
		}
	}

	var targetCol *domain.Column
	newPos := existing.Position
	if input.ColumnID != nil && *input.ColumnID != existing.ColumnID {
		col, ok := m.columns[*input.ColumnID]
		if !ok || col.WorkspaceID != input.WorkspaceID || col.ProjectID != existing.ProjectID {
			return nil, fmt.Errorf("%w: target column does not exist in this project", domain.ErrInvalidInput)
		}
		if col.WipLimit > 0 {
			count := 0
			for _, iss := range m.issues {
				if iss.WorkspaceID == input.WorkspaceID && iss.ProjectID == existing.ProjectID && iss.ColumnID == col.ID {
					count++
				}
			}
			if _, err := domain.CheckWIPLimit(count, col.WipLimit, domain.WIPPolicyStrict); err != nil {
				return nil, &domain.WIPLimitError{
					ColumnID:   col.ID,
					ColumnName: col.Name,
					WIPLimit:   col.WipLimit,
				}
			}
		}
		var maxPos float64
		for _, iss := range m.issues {
			if iss.WorkspaceID == input.WorkspaceID && iss.ProjectID == existing.ProjectID && iss.ColumnID == col.ID && iss.Position > maxPos {
				maxPos = iss.Position
			}
		}
		newPos = maxPos + domain.InitialPositionOffset
		targetCol = col
	}

	if existing.Version != input.Version {
		return nil, &domain.ConflictError{
			CurrentIssue: copyIssueDetail(existing),
		}
	}

	oldColID := existing.ColumnID
	oldColName := existing.ColumnName
	oldPriority := existing.Priority
	oldAssigneeID := copyStrPtr(existing.AssigneeID)
	oldCycleID := copyStrPtr(existing.CycleID)
	oldTitle := existing.Title
	oldDesc := copyStrPtr(existing.Description)

	if input.Title != nil {
		existing.Title = *input.Title
	}
	if input.SetDescription {
		existing.Description = copyStrPtr(input.Description)
	}
	if input.Priority != nil {
		existing.Priority = *input.Priority
	}
	if input.SetAssigneeID {
		existing.AssigneeID = copyStrPtr(input.AssigneeID)
		if existing.AssigneeID == nil {
			existing.Assignee = nil
		}
	}
	if input.SetCycleID {
		existing.CycleID = copyStrPtr(input.CycleID)
	}
	if targetCol != nil {
		existing.ColumnID = targetCol.ID
		existing.ColumnName = targetCol.Name
		existing.ColumnCategory = targetCol.Category
		existing.Position = newPos
	}
	existing.Version++
	existing.UpdatedAt = input.Now

	logs := buildUpdateActivityLogs(
		input.WorkspaceID, existing.ID, input.ActorUserID, existing.Key,
		oldColID, oldColName, existing.ColumnID, existing.ColumnName,
		oldPriority, existing.Priority,
		oldAssigneeID, existing.AssigneeID,
		oldCycleID, existing.CycleID,
		oldTitle, existing.Title,
		oldDesc, existing.Description,
		input.Now,
	)
	m.activityLogs = append(m.activityLogs, logs...)

	return copyIssueDetail(existing), nil
}

// PostgresRepository handles PostgreSQL operations for issues.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a new PostgresRepository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CheckColumnBelongsToProject(ctx context.Context, workspaceID, projectID, columnID string) (string, string, error) {
	query := `
		SELECT name, category
		FROM columns
		WHERE id = $1 AND workspace_id = $2 AND project_id = $3
	`
	var name, category string
	err := r.pool.QueryRow(ctx, query, columnID, workspaceID, projectID).Scan(&name, &category)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", domain.ErrNotFound
		}
		return "", "", fmt.Errorf("check column: %w", err)
	}
	return name, category, nil
}

func (r *PostgresRepository) CheckUserIsMember(ctx context.Context, workspaceID, userID string) (bool, error) {
	query := `
		SELECT 1
		FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
	`
	var exists int
	err := r.pool.QueryRow(ctx, query, workspaceID, userID).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check membership: %w", err)
	}
	return true, nil
}

func (r *PostgresRepository) CreateIssueAtomic(ctx context.Context, iss *domain.Issue, log *domain.ActivityLog) (string, int, float64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", 0, 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Atomic project counter increment
	seqQuery := `
		UPDATE projects
		SET issue_seq = issue_seq + 1
		WHERE id = $1 AND workspace_id = $2
		RETURNING issue_seq, key
	`
	var newSeq int
	var projectKey string
	err = tx.QueryRow(ctx, seqQuery, iss.ProjectID, iss.WorkspaceID).Scan(&newSeq, &projectKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, 0, domain.ErrNotFound
		}
		return "", 0, 0, fmt.Errorf("increment issue_seq: %w", err)
	}

	// 1b. Validate optional cycle_id belongs to (workspace_id, project_id) and is not completed
	if iss.CycleID != nil {
		var cycleStatus string
		cycQuery := `SELECT status FROM cycles WHERE id = $1 AND workspace_id = $2 AND project_id = $3`
		err = tx.QueryRow(ctx, cycQuery, *iss.CycleID, iss.WorkspaceID, iss.ProjectID).Scan(&cycleStatus)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", 0, 0, fmt.Errorf("%w: cycle does not exist in this project", domain.ErrInvalidInput)
			}
			return "", 0, 0, fmt.Errorf("check cycle: %w", err)
		}
		if cycleStatus == domain.CycleStatusCompleted {
			return "", 0, 0, domain.ErrCompletedCycleAssignment
		}
	}

	// 2. Append position in target column
	posQuery := `
		SELECT COALESCE(MAX(position), 0) + 1000.0
		FROM issues
		WHERE workspace_id = $1 AND project_id = $2 AND column_id = $3
	`
	var newPos float64
	err = tx.QueryRow(ctx, posQuery, iss.WorkspaceID, iss.ProjectID, iss.ColumnID).Scan(&newPos)
	if err != nil {
		return "", 0, 0, fmt.Errorf("compute position: %w", err)
	}

	iss.Number = newSeq
	iss.Position = newPos

	// 3. Insert issue
	issueInsert := `
		INSERT INTO issues (id, workspace_id, project_id, column_id, cycle_id, number, title, description, priority, assignee_id, reporter_id, position, version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1, $13, $14)
	`
	_, err = tx.Exec(ctx, issueInsert,
		iss.ID, iss.WorkspaceID, iss.ProjectID, iss.ColumnID, iss.CycleID,
		iss.Number, iss.Title, iss.Description, iss.Priority, iss.AssigneeID, iss.ReporterID,
		iss.Position, iss.CreatedAt, iss.UpdatedAt,
	)
	if err != nil {
		return "", 0, 0, fmt.Errorf("insert issue: %w", err)
	}

	// 4. Insert activity log
	if log != nil {
		if log.Metadata == nil {
			log.Metadata = make(map[string]interface{})
		}
		log.Metadata["issue_key"] = domain.FormatIssueKey(projectKey, newSeq)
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
			return "", 0, 0, fmt.Errorf("insert issue activity log: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return "", 0, 0, fmt.Errorf("commit tx: %w", err)
	}

	return projectKey, newSeq, newPos, nil
}

func (r *PostgresRepository) GetIssueByID(ctx context.Context, workspaceID, issueID string) (*domain.IssueDetail, error) {
	return r.getIssueByID(ctx, r.pool, workspaceID, issueID)
}

type dbQueryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *PostgresRepository) getIssueByID(ctx context.Context, q dbQueryer, workspaceID, issueID string) (*domain.IssueDetail, error) {
	query := `
		SELECT i.id, i.workspace_id, i.project_id, i.column_id, i.cycle_id, i.number,
		       i.title, i.description, i.priority, i.assignee_id, i.reporter_id,
		       i.position, i.version, i.due_date, i.estimate_points, i.created_at, i.updated_at,
		       p.key, c.name, c.category,
		       u.id, u.full_name, u.email, u.avatar_url,
		       rep.id, rep.full_name, rep.email, rep.avatar_url
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		INNER JOIN columns c ON i.column_id = c.id AND i.workspace_id = c.workspace_id
		LEFT JOIN users u ON i.assignee_id = u.id
		LEFT JOIN users rep ON i.reporter_id = rep.id
		WHERE i.id = $1 AND i.workspace_id = $2
	`
	var (
		d                           domain.IssueDetail
		projKey, colName, colCat    string
		uID, uName, uEmail, uAvatar *string
		rID, rName, rEmail, rAvatar *string
	)
	err := q.QueryRow(ctx, query, issueID, workspaceID).Scan(
		&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ColumnID, &d.CycleID, &d.Number,
		&d.Title, &d.Description, &d.Priority, &d.AssigneeID, &d.ReporterID,
		&d.Position, &d.Version, &d.DueDate, &d.EstimatePoints, &d.CreatedAt, &d.UpdatedAt,
		&projKey, &colName, &colCat,
		&uID, &uName, &uEmail, &uAvatar,
		&rID, &rName, &rEmail, &rAvatar,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query issue: %w", err)
	}

	d.Key = domain.FormatIssueKey(projKey, d.Number)
	d.ColumnName = colName
	d.ColumnCategory = colCat
	d.Labels = []*domain.LabelSummary{}

	if uID != nil && *uID != "" {
		d.Assignee = &domain.UserSummary{
			ID:        *uID,
			FullName:  derefStr(uName),
			Email:     derefStr(uEmail),
			AvatarURL: uAvatar,
		}
	}
	if rID != nil && *rID != "" {
		d.Reporter = &domain.UserSummary{
			ID:        *rID,
			FullName:  derefStr(rName),
			Email:     derefStr(rEmail),
			AvatarURL: rAvatar,
		}
	}

	labelQuery := `
		SELECT l.id, l.name, l.color_hex
		FROM issue_labels il
		INNER JOIN labels l ON il.label_id = l.id AND il.workspace_id = l.workspace_id
		WHERE il.workspace_id = $1 AND il.issue_id = $2
		ORDER BY l.name ASC
	`
	lRows, err := q.Query(ctx, labelQuery, workspaceID, issueID)
	if err == nil {
		defer lRows.Close()
		for lRows.Next() {
			var lbl domain.LabelSummary
			if err := lRows.Scan(&lbl.ID, &lbl.Name, &lbl.ColorHex); err == nil {
				d.Labels = append(d.Labels, &lbl)
			}
		}
	}

	return &d, nil
}

func (r *PostgresRepository) MoveIssueAtomic(ctx context.Context, input MoveIssueRepoInput) (*domain.MoveIssueResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Fetch existing issue scoped by (id, workspace_id)
	var (
		projID, oldColID, projKey, oldColName string
		issueNum                              int
	)
	existingQuery := `
		SELECT i.project_id, i.column_id, i.number, p.key, c.name
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		INNER JOIN columns c ON i.column_id = c.id AND i.workspace_id = c.workspace_id
		WHERE i.id = $1 AND i.workspace_id = $2
		FOR UPDATE OF i
	`
	err = tx.QueryRow(ctx, existingQuery, input.IssueID, input.WorkspaceID).Scan(&projID, &oldColID, &issueNum, &projKey, &oldColName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("fetch issue: %w", err)
	}

	// 2. Verify target column belongs to (workspace_id, project_id) and lock row for WIP check
	var toColName string
	var toColWipLimit int
	colQuery := `
		SELECT name, wip_limit
		FROM columns
		WHERE id = $1 AND workspace_id = $2 AND project_id = $3
		FOR UPDATE
	`
	err = tx.QueryRow(ctx, colQuery, input.TargetColumnID, input.WorkspaceID, projID).Scan(&toColName, &toColWipLimit)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: target column does not exist in this project", domain.ErrInvalidInput)
		}
		return nil, fmt.Errorf("fetch target column: %w", err)
	}

	// 3. WIP Limit Enforcement on cross-column moves
	if input.TargetColumnID != oldColID && toColWipLimit > 0 {
		var count int
		countQuery := `
			SELECT COUNT(*)
			FROM issues
			WHERE workspace_id = $1 AND project_id = $2 AND column_id = $3
		`
		if err := tx.QueryRow(ctx, countQuery, input.WorkspaceID, projID, input.TargetColumnID).Scan(&count); err != nil {
			return nil, fmt.Errorf("count column issues: %w", err)
		}
		if _, err := domain.CheckWIPLimit(count, toColWipLimit, domain.WIPPolicyStrict); err != nil {
			return nil, &domain.WIPLimitError{
				ColumnID:   input.TargetColumnID,
				ColumnName: toColName,
				WIPLimit:   toColWipLimit,
			}
		}
	}

	// 4. Optimistic Concurrency Control (OCC) update
	occQuery := `
		UPDATE issues
		SET column_id = $1, position = $2, version = version + 1, updated_at = NOW()
		WHERE id = $3 AND workspace_id = $4 AND version = $5
		RETURNING version
	`
	var newVersion int
	err = tx.QueryRow(ctx, occQuery, input.TargetColumnID, input.NewPosition, input.IssueID, input.WorkspaceID, input.Version).Scan(&newVersion)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			latest, fetchErr := r.getIssueByID(ctx, tx, input.WorkspaceID, input.IssueID)
			if fetchErr != nil {
				return nil, &domain.ConflictError{}
			}
			return nil, &domain.ConflictError{CurrentIssue: latest}
		}
		return nil, fmt.Errorf("move issue occ update: %w", err)
	}

	// 5. Fractional Indexing Rebalance Guard
	listQuery := `
		SELECT id, position, version
		FROM issues
		WHERE workspace_id = $1 AND project_id = $2 AND column_id = $3
		ORDER BY position ASC, id ASC
		FOR UPDATE
	`
	rows, err := tx.Query(ctx, listQuery, input.WorkspaceID, projID, input.TargetColumnID)
	if err != nil {
		return nil, fmt.Errorf("list target column issues: %w", err)
	}
	type colIssueRow struct {
		id       string
		position float64
		version  int
	}
	var colIssues []colIssueRow
	for rows.Next() {
		var item colIssueRow
		if err := rows.Scan(&item.id, &item.position, &item.version); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan column issue: %w", err)
		}
		colIssues = append(colIssues, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate column issues: %w", err)
	}

	needsRebalance := false
	for i := 0; i < len(colIssues)-1; i++ {
		if domain.ShouldRebalance(colIssues[i].position, colIssues[i+1].position) {
			needsRebalance = true
			break
		}
	}

	colPositions := []domain.ColumnPosition{}
	if needsRebalance {
		rebalanced := domain.GenerateRebalancedPositions(len(colIssues))
		colPositions = make([]domain.ColumnPosition, len(colIssues))
		rebalanceStmt := `UPDATE issues SET position = $1 WHERE id = $2 AND workspace_id = $3`
		for i, item := range colIssues {
			if _, err := tx.Exec(ctx, rebalanceStmt, rebalanced[i], item.id, input.WorkspaceID); err != nil {
				return nil, fmt.Errorf("rebalance issue position: %w", err)
			}
			colPositions[i] = domain.ColumnPosition{
				IssueID:  item.id,
				Position: rebalanced[i],
				Version:  item.version,
			}
		}
	}

	// 6. Activity Logging (only on cross-column move)
	if input.TargetColumnID != oldColID {
		issueKey := domain.FormatIssueKey(projKey, issueNum)
		logEntry := buildMovedActivityLog(
			input.WorkspaceID, input.IssueID, input.ActorUserID, issueKey,
			oldColID, oldColName, input.TargetColumnID, toColName, input.Now,
		)
		if err := insertActivityLogTx(ctx, tx, logEntry); err != nil {
			return nil, err
		}
	}

	detail, err := r.getIssueByID(ctx, tx, input.WorkspaceID, input.IssueID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit move tx: %w", err)
	}

	return &domain.MoveIssueResult{
		Issue:           detail,
		Rebalanced:      needsRebalance,
		ColumnPositions: colPositions,
	}, nil
}

func (r *PostgresRepository) UpdateIssueAtomic(ctx context.Context, input UpdateIssueRepoInput) (*domain.IssueDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Fetch existing issue scoped by (id, workspace_id)
	var (
		projID, oldColID, oldColName, projKey string
		oldTitle, oldPriority                 string
		oldDesc, oldAssigneeID, oldCycleID    *string
		oldPos                                float64
		issueNum                              int
	)
	existingQuery := `
		SELECT i.project_id, i.column_id, i.cycle_id, i.number, i.title, i.description,
		       i.priority, i.assignee_id, i.position,
		       p.key, c.name
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		INNER JOIN columns c ON i.column_id = c.id AND i.workspace_id = c.workspace_id
		WHERE i.id = $1 AND i.workspace_id = $2
		FOR UPDATE OF i
	`
	err = tx.QueryRow(ctx, existingQuery, input.IssueID, input.WorkspaceID).Scan(
		&projID, &oldColID, &oldCycleID, &issueNum, &oldTitle, &oldDesc,
		&oldPriority, &oldAssigneeID, &oldPos,
		&projKey, &oldColName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("fetch issue for update: %w", err)
	}

	// 2. Validate assignee_id if set and non-nil
	if input.SetAssigneeID && input.AssigneeID != nil {
		var memberExists int
		memberQuery := `SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`
		err = tx.QueryRow(ctx, memberQuery, input.WorkspaceID, *input.AssigneeID).Scan(&memberExists)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, domain.ErrInvalidAssignee
			}
			return nil, fmt.Errorf("check assignee membership: %w", err)
		}
	}

	// 2b. Validate cycle_id if set and non-nil
	if input.SetCycleID && input.CycleID != nil {
		var cycleStatus string
		cycQuery := `SELECT status FROM cycles WHERE id = $1 AND workspace_id = $2 AND project_id = $3`
		err = tx.QueryRow(ctx, cycQuery, *input.CycleID, input.WorkspaceID, projID).Scan(&cycleStatus)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("%w: cycle does not exist in this project", domain.ErrInvalidInput)
			}
			return nil, fmt.Errorf("check target cycle: %w", err)
		}
		if cycleStatus == domain.CycleStatusCompleted {
			return nil, domain.ErrCompletedCycleAssignment
		}
	}

	// 3. Validate column_id and WIP limit if changing columns
	newColID := oldColID
	newColName := oldColName
	newPos := oldPos
	if input.ColumnID != nil && *input.ColumnID != oldColID {
		var toColWipLimit int
		colQuery := `
			SELECT name, wip_limit
			FROM columns
			WHERE id = $1 AND workspace_id = $2 AND project_id = $3
			FOR UPDATE
		`
		err = tx.QueryRow(ctx, colQuery, *input.ColumnID, input.WorkspaceID, projID).Scan(&newColName, &toColWipLimit)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("%w: target column does not exist in this project", domain.ErrInvalidInput)
			}
			return nil, fmt.Errorf("fetch target column: %w", err)
		}

		if toColWipLimit > 0 {
			var count int
			countQuery := `
				SELECT COUNT(*)
				FROM issues
				WHERE workspace_id = $1 AND project_id = $2 AND column_id = $3
			`
			if err := tx.QueryRow(ctx, countQuery, input.WorkspaceID, projID, *input.ColumnID).Scan(&count); err != nil {
				return nil, fmt.Errorf("count column issues: %w", err)
			}
			if _, err := domain.CheckWIPLimit(count, toColWipLimit, domain.WIPPolicyStrict); err != nil {
				return nil, &domain.WIPLimitError{
					ColumnID:   *input.ColumnID,
					ColumnName: newColName,
					WIPLimit:   toColWipLimit,
				}
			}
		}

		posQuery := `
			SELECT COALESCE(MAX(position), 0) + 1000.0
			FROM issues
			WHERE workspace_id = $1 AND project_id = $2 AND column_id = $3
		`
		if err := tx.QueryRow(ctx, posQuery, input.WorkspaceID, projID, *input.ColumnID).Scan(&newPos); err != nil {
			return nil, fmt.Errorf("compute target position: %w", err)
		}
		newColID = *input.ColumnID
	}

	newTitle := oldTitle
	if input.Title != nil {
		newTitle = *input.Title
	}
	newDesc := oldDesc
	if input.SetDescription {
		newDesc = input.Description
	}
	newPriority := oldPriority
	if input.Priority != nil {
		newPriority = *input.Priority
	}
	newAssigneeID := oldAssigneeID
	if input.SetAssigneeID {
		newAssigneeID = input.AssigneeID
	}
	newCycleID := oldCycleID
	if input.SetCycleID {
		newCycleID = input.CycleID
	}

	// 4. Apply OCC update
	occQuery := `
		UPDATE issues
		SET title = $1, description = $2, priority = $3, assignee_id = $4,
		    cycle_id = $5, column_id = $6, position = $7, version = version + 1, updated_at = NOW()
		WHERE id = $8 AND workspace_id = $9 AND version = $10
		RETURNING version
	`
	var updatedVersion int
	err = tx.QueryRow(ctx, occQuery,
		newTitle, newDesc, newPriority, newAssigneeID,
		newCycleID, newColID, newPos,
		input.IssueID, input.WorkspaceID, input.Version,
	).Scan(&updatedVersion)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			latest, fetchErr := r.getIssueByID(ctx, tx, input.WorkspaceID, input.IssueID)
			if fetchErr != nil {
				return nil, &domain.ConflictError{}
			}
			return nil, &domain.ConflictError{CurrentIssue: latest}
		}
		return nil, fmt.Errorf("update issue occ: %w", err)
	}

	// 5. Log meaningful field changes inside the same tx
	issueKey := domain.FormatIssueKey(projKey, issueNum)
	logs := buildUpdateActivityLogs(
		input.WorkspaceID, input.IssueID, input.ActorUserID, issueKey,
		oldColID, oldColName, newColID, newColName,
		oldPriority, newPriority,
		oldAssigneeID, newAssigneeID,
		oldCycleID, newCycleID,
		oldTitle, newTitle,
		oldDesc, newDesc,
		input.Now,
	)
	for _, l := range logs {
		if err := insertActivityLogTx(ctx, tx, l); err != nil {
			return nil, err
		}
	}

	detail, err := r.getIssueByID(ctx, tx, input.WorkspaceID, input.IssueID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update tx: %w", err)
	}

	return detail, nil
}

func (r *PostgresRepository) GetIssueActivityLogs(ctx context.Context, workspaceID, issueID string) ([]*domain.ActivityLog, error) {
	query := `
		SELECT a.id, a.workspace_id, a.issue_id, a.entity_type, a.entity_id, a.actor_id,
		       a.action_type, a.body, a.metadata, a.created_at,
		       u.id, u.full_name, u.email, u.avatar_url
		FROM activity_logs a
		LEFT JOIN users u ON a.actor_id = u.id
		WHERE a.workspace_id = $1 AND (a.issue_id = $2 OR (a.entity_type = 'issue' AND a.entity_id = $2))
		ORDER BY a.created_at ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID, issueID)
	if err != nil {
		return nil, fmt.Errorf("query activity logs: %w", err)
	}
	defer rows.Close()

	var logs []*domain.ActivityLog
	for rows.Next() {
		var (
			a                           domain.ActivityLog
			metaRaw                     []byte
			uID, uName, uEmail, uAvatar *string
		)
		err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.IssueID, &a.EntityType, &a.EntityID, &a.ActorID,
			&a.ActionType, &a.Body, &metaRaw, &a.CreatedAt,
			&uID, &uName, &uEmail, &uAvatar,
		)
		if err != nil {
			return nil, fmt.Errorf("scan activity log: %w", err)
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

		logs = append(logs, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activity logs: %w", err)
	}
	if logs == nil {
		logs = []*domain.ActivityLog{}
	}
	return logs, nil
}

func (r *PostgresRepository) GetIssueComments(ctx context.Context, workspaceID, issueID string) ([]*domain.Comment, error) {
	query := `
		SELECT c.id, c.workspace_id, c.issue_id, c.author_id, c.body, c.created_at, c.updated_at,
		       u.id, u.full_name, u.email, u.avatar_url
		FROM comments c
		LEFT JOIN users u ON c.author_id = u.id
		WHERE c.workspace_id = $1 AND c.issue_id = $2
		ORDER BY c.created_at ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID, issueID)
	if err != nil {
		return nil, fmt.Errorf("query issue comments: %w", err)
	}
	defer rows.Close()

	comments := make([]*domain.Comment, 0)
	for rows.Next() {
		var (
			c                           domain.Comment
			uID, uName, uEmail, uAvatar *string
		)
		if err := rows.Scan(
			&c.ID, &c.WorkspaceID, &c.IssueID, &c.AuthorID, &c.Body, &c.CreatedAt, &c.UpdatedAt,
			&uID, &uName, &uEmail, &uAvatar,
		); err != nil {
			return nil, fmt.Errorf("scan issue comment: %w", err)
		}
		if uID != nil && *uID != "" {
			c.Author = &domain.UserSummary{
				ID:        *uID,
				FullName:  derefStr(uName),
				Email:     derefStr(uEmail),
				AvatarURL: uAvatar,
			}
		}
		comments = append(comments, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate issue comments: %w", err)
	}
	return comments, nil
}

func (r *PostgresRepository) CreateCommentAtomic(ctx context.Context, comment *domain.Comment, log *domain.ActivityLog) (*domain.Comment, string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var projectID, projKey string
	var issueNum int
	issueQuery := `
		SELECT i.project_id, i.number, p.key
		FROM issues i
		INNER JOIN projects p ON i.project_id = p.id AND i.workspace_id = p.workspace_id
		WHERE i.id = $1 AND i.workspace_id = $2
	`
	if err := tx.QueryRow(ctx, issueQuery, comment.IssueID, comment.WorkspaceID).Scan(&projectID, &issueNum, &projKey); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", domain.ErrNotFound
		}
		return nil, "", fmt.Errorf("check issue for comment: %w", err)
	}

	insertComment := `
		INSERT INTO comments (id, workspace_id, issue_id, author_id, body, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	if _, err := tx.Exec(ctx, insertComment,
		comment.ID, comment.WorkspaceID, comment.IssueID, comment.AuthorID, comment.Body, comment.CreatedAt, comment.UpdatedAt,
	); err != nil {
		return nil, "", fmt.Errorf("insert comment: %w", err)
	}

	if log != nil {
		if log.Metadata == nil {
			log.Metadata = make(map[string]interface{})
		}
		log.Metadata["issue_key"] = domain.FormatIssueKey(projKey, issueNum)
		if err := insertActivityLogTx(ctx, tx, log); err != nil {
			return nil, "", err
		}
	}

	hydrated := copyComment(comment)
	if comment.AuthorID != nil {
		var u domain.UserSummary
		err := tx.QueryRow(ctx, `SELECT id, full_name, email, avatar_url FROM users WHERE id = $1`, *comment.AuthorID).Scan(
			&u.ID, &u.FullName, &u.Email, &u.AvatarURL,
		)
		if err == nil {
			hydrated.Author = &u
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, "", fmt.Errorf("commit create comment tx: %w", err)
	}
	return hydrated, projectID, nil
}

func (r *PostgresRepository) UpdateComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, body string, now time.Time) (*domain.Comment, string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		c         domain.Comment
		projectID string
	)
	selectQuery := `
		SELECT c.id, c.workspace_id, c.issue_id, c.author_id, c.body, c.created_at, c.updated_at, i.project_id
		FROM comments c
		INNER JOIN issues i ON c.issue_id = i.id AND c.workspace_id = i.workspace_id
		WHERE c.id = $1 AND c.issue_id = $2 AND c.workspace_id = $3
		FOR UPDATE OF c
	`
	err = tx.QueryRow(ctx, selectQuery, commentID, issueID, workspaceID).Scan(
		&c.ID, &c.WorkspaceID, &c.IssueID, &c.AuthorID, &c.Body, &c.CreatedAt, &c.UpdatedAt, &projectID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", domain.ErrNotFound
		}
		return nil, "", fmt.Errorf("lock comment: %w", err)
	}

	if c.AuthorID == nil || *c.AuthorID != actorUserID {
		return nil, "", domain.ErrForbidden
	}

	updateQuery := `
		UPDATE comments
		SET body = $1, updated_at = NOW()
		WHERE id = $2 AND issue_id = $3 AND workspace_id = $4
		RETURNING updated_at
	`
	if err := tx.QueryRow(ctx, updateQuery, body, commentID, issueID, workspaceID).Scan(&c.UpdatedAt); err != nil {
		return nil, "", fmt.Errorf("update comment: %w", err)
	}
	c.Body = body

	if c.AuthorID != nil {
		var u domain.UserSummary
		if err := tx.QueryRow(ctx, `SELECT id, full_name, email, avatar_url FROM users WHERE id = $1`, *c.AuthorID).Scan(
			&u.ID, &u.FullName, &u.Email, &u.AvatarURL,
		); err == nil {
			c.Author = &u
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, "", fmt.Errorf("commit update comment tx: %w", err)
	}
	return &c, projectID, nil
}

func (r *PostgresRepository) DeleteComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, actorRole string) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		authorID  *string
		projectID string
	)
	selectQuery := `
		SELECT c.author_id, i.project_id
		FROM comments c
		INNER JOIN issues i ON c.issue_id = i.id AND c.workspace_id = i.workspace_id
		WHERE c.id = $1 AND c.issue_id = $2 AND c.workspace_id = $3
		FOR UPDATE OF c
	`
	if err := tx.QueryRow(ctx, selectQuery, commentID, issueID, workspaceID).Scan(&authorID, &projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrNotFound
		}
		return "", fmt.Errorf("lock comment for delete: %w", err)
	}

	isAuthor := authorID != nil && *authorID == actorUserID
	isPrivileged := actorRole == domain.RoleOwner || actorRole == domain.RoleAdmin
	if !isAuthor && !isPrivileged {
		return "", domain.ErrForbidden
	}

	if _, err := tx.Exec(ctx, `DELETE FROM comments WHERE id = $1 AND issue_id = $2 AND workspace_id = $3`, commentID, issueID, workspaceID); err != nil {
		return "", fmt.Errorf("delete comment: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit delete comment tx: %w", err)
	}
	return projectID, nil
}

func copyComment(c *domain.Comment) *domain.Comment {
	if c == nil {
		return nil
	}
	cpy := *c
	cpy.AuthorID = copyStrPtr(c.AuthorID)
	if c.Author != nil {
		a := *c.Author
		a.AvatarURL = copyStrPtr(c.Author.AvatarURL)
		cpy.Author = &a
	}
	return &cpy
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func copyStrPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func strPtrEqual(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func copyIssueDetail(src *domain.IssueDetail) *domain.IssueDetail {
	if src == nil {
		return nil
	}
	cpy := *src
	cpy.CycleID = copyStrPtr(src.CycleID)
	cpy.Description = copyStrPtr(src.Description)
	cpy.AssigneeID = copyStrPtr(src.AssigneeID)
	if src.DueDate != nil {
		t := *src.DueDate
		cpy.DueDate = &t
	}
	if src.EstimatePoints != nil {
		v := *src.EstimatePoints
		cpy.EstimatePoints = &v
	}
	if src.Assignee != nil {
		a := *src.Assignee
		a.AvatarURL = copyStrPtr(src.Assignee.AvatarURL)
		cpy.Assignee = &a
	}
	if src.Reporter != nil {
		r := *src.Reporter
		r.AvatarURL = copyStrPtr(src.Reporter.AvatarURL)
		cpy.Reporter = &r
	}
	if src.Labels != nil {
		cpy.Labels = make([]*domain.LabelSummary, len(src.Labels))
		for i, lbl := range src.Labels {
			if lbl != nil {
				lCopy := *lbl
				cpy.Labels[i] = &lCopy
			}
		}
	} else {
		cpy.Labels = []*domain.LabelSummary{}
	}
	return &cpy
}

func newIssueActivityLog(workspaceID, issueID, actorID, actionType, body string, metadata map[string]interface{}, now time.Time) *domain.ActivityLog {
	id := uuid.New().String()
	issID := issueID
	entID := issueID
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
		ID:          id,
		WorkspaceID: workspaceID,
		IssueID:     &issID,
		EntityType:  "issue",
		EntityID:    &entID,
		ActorID:     actorPtr,
		ActionType:  actionType,
		Body:        bodyPtr,
		Metadata:    metadata,
		CreatedAt:   now,
	}
}

func buildMovedActivityLog(workspaceID, issueID, actorID, issueKey, fromColID, fromColName, toColID, toColName string, now time.Time) *domain.ActivityLog {
	return newIssueActivityLog(
		workspaceID, issueID, actorID,
		"ISSUE_MOVED",
		fmt.Sprintf("Moved from %s to %s", fromColName, toColName),
		map[string]interface{}{
			"from_column_id":     fromColID,
			"from_column_name":   fromColName,
			"to_column_id":       toColID,
			"to_column_name":     toColName,
			"target_column_name": toColName,
			"issue_key":          issueKey,
		},
		now,
	)
}

func buildUpdateActivityLogs(
	workspaceID, issueID, actorID, issueKey string,
	oldColID, oldColName, newColID, newColName string,
	oldPriority, newPriority string,
	oldAssigneeID, newAssigneeID *string,
	oldCycleID, newCycleID *string,
	oldTitle, newTitle string,
	oldDesc, newDesc *string,
	now time.Time,
) []*domain.ActivityLog {
	var logs []*domain.ActivityLog

	if newColID != oldColID {
		logs = append(logs, buildMovedActivityLog(
			workspaceID, issueID, actorID, issueKey,
			oldColID, oldColName, newColID, newColName, now,
		))
	}

	if newPriority != oldPriority {
		logs = append(logs, newIssueActivityLog(
			workspaceID, issueID, actorID,
			"PRIORITY_CHANGED",
			fmt.Sprintf("Priority changed from %s to %s", oldPriority, newPriority),
			map[string]interface{}{
				"from_priority": oldPriority,
				"to_priority":   newPriority,
				"issue_key":     issueKey,
			},
			now,
		))
	}

	if !strPtrEqual(oldAssigneeID, newAssigneeID) {
		var fromVal interface{}
		if oldAssigneeID != nil {
			fromVal = *oldAssigneeID
		}
		var toVal interface{}
		if newAssigneeID != nil {
			toVal = *newAssigneeID
		}
		logs = append(logs, newIssueActivityLog(
			workspaceID, issueID, actorID,
			"ASSIGNEE_CHANGED",
			"Assignee updated",
			map[string]interface{}{
				"from_assignee_id": fromVal,
				"to_assignee_id":   toVal,
				"issue_key":        issueKey,
			},
			now,
		))
	}

	if !strPtrEqual(oldCycleID, newCycleID) {
		var fromVal interface{}
		if oldCycleID != nil {
			fromVal = *oldCycleID
		}
		var toVal interface{}
		if newCycleID != nil {
			toVal = *newCycleID
		}
		logs = append(logs, newIssueActivityLog(
			workspaceID, issueID, actorID,
			"ISSUE_CYCLE_CHANGED",
			"Cycle assignment updated",
			map[string]interface{}{
				"from_cycle_id": fromVal,
				"to_cycle_id":   toVal,
				"issue_key":     issueKey,
			},
			now,
		))
	}

	var updatedFields []string
	if newTitle != oldTitle {
		updatedFields = append(updatedFields, "title")
	}
	if !strPtrEqual(oldDesc, newDesc) {
		updatedFields = append(updatedFields, "description")
	}
	if len(updatedFields) > 0 {
		logs = append(logs, newIssueActivityLog(
			workspaceID, issueID, actorID,
			"ISSUE_UPDATED",
			"Issue details updated",
			map[string]interface{}{
				"updated_fields": updatedFields,
				"issue_key":      issueKey,
			},
			now,
		))
	}

	return logs
}

func insertActivityLogTx(ctx context.Context, tx pgx.Tx, log *domain.ActivityLog) error {
	meta := log.Metadata
	if meta == nil {
		meta = make(map[string]interface{})
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte("{}")
	}
	logQuery := `
		INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	if _, err := tx.Exec(ctx, logQuery, log.ID, log.WorkspaceID, log.IssueID, log.EntityType, log.EntityID, log.ActorID, log.ActionType, log.Body, metaJSON, log.CreatedAt); err != nil {
		return fmt.Errorf("insert activity log (%s): %w", log.ActionType, err)
	}
	return nil
}
