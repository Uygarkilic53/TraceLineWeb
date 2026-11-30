package domain

import (
	"encoding/json"
	"regexp"
	"time"
)

var projectKeyRegex = regexp.MustCompile(`^[A-Z0-9]{2,10}$`)

// IsValidProjectKey validates project ticket prefixes (e.g., ENG, WEB, PROJ1).
func IsValidProjectKey(key string) bool {
	return projectKeyRegex.MatchString(key)
}

// Project represents a project scoped to a workspace.
type Project struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Key         string    `json:"key"`
	Description *string   `json:"description"`
	IssueSeq    int       `json:"issue_seq"`
	AccentColor string    `json:"accent_color"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (p Project) MarshalJSON() ([]byte, error) {
	type Alias Project
	return json.Marshal(&struct {
		WorkspaceIDCamel string  `json:"workspaceId,omitempty"`
		IssueSeqCamel    int     `json:"issueSeq,omitempty"`
		AccentColorCamel string  `json:"accentColor,omitempty"`
		CreatedAtCamel   string  `json:"createdAt,omitempty"`
		UpdatedAtCamel   string  `json:"updatedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel: p.WorkspaceID,
		IssueSeqCamel:    p.IssueSeq,
		AccentColorCamel: p.AccentColor,
		CreatedAtCamel:   p.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:   p.UpdatedAt.Format(time.RFC3339),
		Alias:            (Alias)(p),
	})
}

// Column represents a Kanban board column.
type Column struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	ProjectID   string    `json:"project_id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Position    float64   `json:"position"`
	WipLimit    int       `json:"wip_limit"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (c Column) MarshalJSON() ([]byte, error) {
	type Alias Column
	return json.Marshal(&struct {
		WorkspaceIDCamel string `json:"workspaceId,omitempty"`
		ProjectIDCamel   string `json:"projectId,omitempty"`
		WipLimitCamel    int    `json:"wipLimit,omitempty"`
		CreatedAtCamel   string `json:"createdAt,omitempty"`
		UpdatedAtCamel   string `json:"updatedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel: c.WorkspaceID,
		ProjectIDCamel:   c.ProjectID,
		WipLimitCamel:    c.WipLimit,
		CreatedAtCamel:   c.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:   c.UpdatedAt.Format(time.RFC3339),
		Alias:            (Alias)(c),
	})
}

// Label represents a workspace or project label.
type Label struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	ColorHex    string    `json:"color_hex"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (l Label) MarshalJSON() ([]byte, error) {
	type Alias Label
	return json.Marshal(&struct {
		WorkspaceIDCamel string `json:"workspaceId,omitempty"`
		ColorHexCamel    string `json:"colorHex,omitempty"`
		CreatedAtCamel   string `json:"createdAt,omitempty"`
		UpdatedAtCamel   string `json:"updatedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel: l.WorkspaceID,
		ColorHexCamel:    l.ColorHex,
		CreatedAtCamel:   l.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel:   l.UpdatedAt.Format(time.RFC3339),
		Alias:            (Alias)(l),
	})
}

// BoardResponse represents the composite board snapshot.
type BoardResponse struct {
	Project *Project       `json:"project"`
	Columns []*Column      `json:"columns"`
	Issues  []*IssueDetail `json:"issues"`
	Labels  []*Label       `json:"labels"`
}
