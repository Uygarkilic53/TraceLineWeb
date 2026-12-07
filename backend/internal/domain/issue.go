package domain

import (
	"encoding/json"
	"fmt"
	"time"
)

// UserSummary provides minimal user profile representation for assignees/reporters.
type UserSummary struct {
	ID        string  `json:"id"`
	FullName  string  `json:"full_name"`
	Email     string  `json:"email"`
	AvatarURL *string `json:"avatar_url"`
}

func (u UserSummary) MarshalJSON() ([]byte, error) {
	type Alias UserSummary
	return json.Marshal(&struct {
		FullNameCamel  string  `json:"fullName,omitempty"`
		AvatarURLCamel *string `json:"avatarUrl,omitempty"`
		Alias
	}{
		FullNameCamel:  u.FullName,
		AvatarURLCamel: u.AvatarURL,
		Alias:          (Alias)(u),
	})
}

// LabelSummary provides label representation embedded within issue cards.
type LabelSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ColorHex string `json:"color_hex"`
}

func (l LabelSummary) MarshalJSON() ([]byte, error) {
	type Alias LabelSummary
	return json.Marshal(&struct {
		ColorHexCamel string `json:"colorHex,omitempty"`
		Alias
	}{
		ColorHexCamel: l.ColorHex,
		Alias:         (Alias)(l),
	})
}

// Issue represents an issue record in PostgreSQL.
type Issue struct {
	ID             string     `json:"id"`
	WorkspaceID    string     `json:"workspace_id"`
	ProjectID      string     `json:"project_id"`
	ColumnID       string     `json:"column_id"`
	CycleID        *string    `json:"cycle_id"`
	Number         int        `json:"number"`
	Title          string     `json:"title"`
	Description    *string    `json:"description"`
	Priority       string     `json:"priority"`
	AssigneeID     *string    `json:"assignee_id"`
	ReporterID     string     `json:"reporter_id"`
	Position       float64    `json:"position"`
	Version        int        `json:"version"`
	DueDate        *time.Time `json:"due_date"`
	EstimatePoints *int       `json:"estimate_points"`
	ArchivedAt     *time.Time `json:"archived_at"`
	LabelIDs       []string   `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// DeletedIssueInfo identifies a permanently deleted issue for event broadcasting and API responses.
type DeletedIssueInfo struct {
	IssueID     string `json:"issue_id"`
	WorkspaceID string `json:"workspace_id"`
	ProjectID   string `json:"project_id"`
	ColumnID    string `json:"column_id"`
	Key         string `json:"key"`
	Title       string `json:"title"`
}

// IssueDetail is the rich payload returned on create/fetch and board views.
type IssueDetail struct {
	ID             string          `json:"id"`
	WorkspaceID    string          `json:"workspace_id"`
	ProjectID      string          `json:"project_id"`
	ColumnID       string          `json:"column_id"`
	CycleID        *string         `json:"cycle_id"`
	Number         int             `json:"number"`
	Key            string          `json:"key"` // e.g. "ENG-1"
	Title          string          `json:"title"`
	Description    *string         `json:"description"`
	Priority       string          `json:"priority"`
	AssigneeID     *string         `json:"assignee_id"`
	ReporterID     string          `json:"reporter_id"`
	Position       float64         `json:"position"`
	Version        int             `json:"version"`
	DueDate        *time.Time      `json:"due_date"`
	EstimatePoints *int            `json:"estimate_points"`
	ArchivedAt     *time.Time      `json:"archived_at"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	Assignee       *UserSummary    `json:"assignee,omitempty"`
	Reporter       *UserSummary    `json:"reporter,omitempty"`
	ColumnName     string          `json:"column_name,omitempty"`
	ColumnCategory string          `json:"column_category,omitempty"`
	Labels         []*LabelSummary `json:"labels"`
}

func (i IssueDetail) MarshalJSON() ([]byte, error) {
	type Alias IssueDetail
	labels := i.Labels
	if labels == nil {
		labels = []*LabelSummary{}
	}
	var dueDateCamel *string
	if i.DueDate != nil {
		s := i.DueDate.UTC().Format(time.RFC3339)
		dueDateCamel = &s
	}
	var archivedAtCamel *string
	if i.ArchivedAt != nil {
		s := i.ArchivedAt.UTC().Format(time.RFC3339)
		archivedAtCamel = &s
	}
	return json.Marshal(&struct {
		WorkspaceIDCamel    string          `json:"workspaceId,omitempty"`
		ProjectIDCamel      string          `json:"projectId,omitempty"`
		ColumnIDCamel       string          `json:"columnId,omitempty"`
		CycleIDCamel        *string         `json:"cycleId,omitempty"`
		AssigneeIDCamel     *string         `json:"assigneeId,omitempty"`
		ReporterIDCamel     string          `json:"reporterId,omitempty"`
		DueDateCamel        *string         `json:"dueDate,omitempty"`
		EstimatePointsCamel *int            `json:"estimatePoints,omitempty"`
		ArchivedAtCamel     *string         `json:"archivedAt,omitempty"`
		ColumnNameCamel     string          `json:"columnName,omitempty"`
		ColumnCategoryCamel string          `json:"columnCategory,omitempty"`
		CreatedAtCamel      string          `json:"createdAt,omitempty"`
		UpdatedAtCamel      string          `json:"updatedAt,omitempty"`
		LabelsNonNil        []*LabelSummary `json:"labels"`
		Alias
	}{
		WorkspaceIDCamel:    i.WorkspaceID,
		ProjectIDCamel:      i.ProjectID,
		ColumnIDCamel:       i.ColumnID,
		CycleIDCamel:        i.CycleID,
		AssigneeIDCamel:     i.AssigneeID,
		ReporterIDCamel:     i.ReporterID,
		DueDateCamel:        dueDateCamel,
		EstimatePointsCamel: i.EstimatePoints,
		ArchivedAtCamel:     archivedAtCamel,
		ColumnNameCamel:     i.ColumnName,
		ColumnCategoryCamel: i.ColumnCategory,
		CreatedAtCamel:      i.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:      i.UpdatedAt.Format(time.RFC3339),
		LabelsNonNil:        labels,
		Alias:               (Alias)(i),
	})
}

// ActivityLog represents audit logs and issue comments.
type ActivityLog struct {
	ID          string                 `json:"id"`
	WorkspaceID string                 `json:"workspace_id"`
	IssueID     *string                `json:"issue_id"`
	EntityType  string                 `json:"entity_type"`
	EntityID    *string                `json:"entity_id"`
	ActorID     *string                `json:"actor_id"`
	ActionType  string                 `json:"action_type"`
	Body        *string                `json:"body"`
	Metadata    map[string]interface{} `json:"metadata"`
	CreatedAt   time.Time              `json:"created_at"`
	Actor       *UserSummary           `json:"actor,omitempty"`
}

func (a ActivityLog) MarshalJSON() ([]byte, error) {
	type Alias ActivityLog
	meta := a.Metadata
	if meta == nil {
		meta = make(map[string]interface{})
	}
	return json.Marshal(&struct {
		WorkspaceIDCamel string                 `json:"workspaceId,omitempty"`
		IssueIDCamel     *string                `json:"issueId,omitempty"`
		EntityTypeCamel  string                 `json:"entityType,omitempty"`
		EntityIDCamel    *string                `json:"entityId,omitempty"`
		ActorIDCamel     *string                `json:"actorId,omitempty"`
		ActionTypeCamel  string                 `json:"actionType,omitempty"`
		CreatedAtCamel   string                 `json:"createdAt,omitempty"`
		MetadataNonNil   map[string]interface{} `json:"metadata"`
		Alias
	}{
		WorkspaceIDCamel: a.WorkspaceID,
		IssueIDCamel:     a.IssueID,
		EntityTypeCamel:  a.EntityType,
		EntityIDCamel:    a.EntityID,
		ActorIDCamel:     a.ActorID,
		ActionTypeCamel:  a.ActionType,
		CreatedAtCamel:   a.CreatedAt.Format(time.RFC3339),
		MetadataNonNil:   meta,
		Alias:            (Alias)(a),
	})
}

// Comment represents a mutable user comment on an issue (stored in comments table).
type Comment struct {
	ID          string       `json:"id"`
	WorkspaceID string       `json:"workspace_id"`
	IssueID     string       `json:"issue_id"`
	AuthorID    *string      `json:"author_id"`
	Body        string       `json:"body"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	Author      *UserSummary `json:"author,omitempty"`
}

func (c Comment) MarshalJSON() ([]byte, error) {
	type Alias Comment
	return json.Marshal(&struct {
		WorkspaceIDCamel string  `json:"workspaceId,omitempty"`
		IssueIDCamel     string  `json:"issueId,omitempty"`
		AuthorIDCamel    *string `json:"authorId,omitempty"`
		CreatedAtCamel   string  `json:"createdAt,omitempty"`
		UpdatedAtCamel   string  `json:"updatedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel: c.WorkspaceID,
		IssueIDCamel:     c.IssueID,
		AuthorIDCamel:    c.AuthorID,
		CreatedAtCamel:   c.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:   c.UpdatedAt.Format(time.RFC3339),
		Alias:            (Alias)(c),
	})
}

// IssueWithTimeline bundles issue details, comments, and chronological activity log entries.
type IssueWithTimeline struct {
	Issue        *IssueDetail   `json:"issue"`
	Comments     []*Comment     `json:"comments"`
	ActivityLogs []*ActivityLog `json:"activity_logs"`
}

func (t IssueWithTimeline) MarshalJSON() ([]byte, error) {
	type Alias IssueWithTimeline
	comments := t.Comments
	if comments == nil {
		comments = []*Comment{}
	}
	logs := t.ActivityLogs
	if logs == nil {
		logs = []*ActivityLog{}
	}
	cpy := t
	cpy.Comments = comments
	cpy.ActivityLogs = logs
	return json.Marshal((Alias)(cpy))
}

// ColumnPosition represents an issue's position and version in a column after a move/rebalance.
type ColumnPosition struct {
	IssueID  string  `json:"issue_id"`
	Position float64 `json:"position"`
	Version  int     `json:"version"`
}

func (c ColumnPosition) MarshalJSON() ([]byte, error) {
	type Alias ColumnPosition
	return json.Marshal(&struct {
		IssueIDCamel string `json:"issueId,omitempty"`
		Alias
	}{
		IssueIDCamel: c.IssueID,
		Alias:        (Alias)(c),
	})
}

// MoveIssueResult is returned after moving or reordering an issue.
type MoveIssueResult struct {
	Issue           *IssueDetail     `json:"issue"`
	Rebalanced      bool             `json:"rebalanced"`
	ColumnPositions []ColumnPosition `json:"column_positions"`
}

func (m MoveIssueResult) MarshalJSON() ([]byte, error) {
	type Alias MoveIssueResult
	positions := m.ColumnPositions
	if positions == nil {
		positions = []ColumnPosition{}
	}
	cpy := m
	cpy.ColumnPositions = positions
	return json.Marshal(&struct {
		ColumnPositionsCamel []ColumnPosition `json:"columnPositions"`
		Alias
	}{
		ColumnPositionsCamel: positions,
		Alias:                (Alias)(cpy),
	})
}

// ConflictError wraps ErrConflict and carries the latest server-side IssueDetail for OCC conflict resolution.
type ConflictError struct {
	CurrentIssue *IssueDetail
	Message      string
}

func (e *ConflictError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return ErrConflict.Error()
}

func (e *ConflictError) Unwrap() error {
	return ErrConflict
}

// WIPLimitError wraps ErrWIPLimitExceeded with the column name and configured WIP limit.
type WIPLimitError struct {
	ColumnID   string
	ColumnName string
	WIPLimit   int
}

func (e *WIPLimitError) Error() string {
	return fmt.Sprintf("Column '%s' has reached its WIP limit of %d", e.ColumnName, e.WIPLimit)
}

func (e *WIPLimitError) Unwrap() error {
	return ErrWIPLimitExceeded
}
