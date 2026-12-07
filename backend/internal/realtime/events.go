package realtime

import (
	"fmt"
	"strings"
	"time"
)

const (
	// ChannelPattern matches all project-scoped WebSocket broadcast channels in Redis Pub/Sub.
	ChannelPattern = "ws:workspace:*:project:*"

	EventIssueCreated    = "ISSUE_CREATED"
	EventIssueUpdated    = "ISSUE_UPDATED"
	EventIssueMoved      = "ISSUE_MOVED"
	EventIssueArchived   = "ISSUE_ARCHIVED"
	EventIssueRestored   = "ISSUE_RESTORED"
	EventIssueDeleted    = "ISSUE_DELETED"
	EventBoardRebalanced = "BOARD_REBALANCED"
	EventCommentCreated  = "COMMENT_CREATED"
	EventCommentUpdated  = "COMMENT_UPDATED"
	EventCommentDeleted  = "COMMENT_DELETED"
	EventColumnUpdated   = "COLUMN_UPDATED"
	EventColumnDeleted   = "COLUMN_DELETED"
)

// ProjectChannel returns the Redis Pub/Sub channel name for a workspace project board.
func ProjectChannel(workspaceID, projectID string) string {
	return fmt.Sprintf("ws:workspace:%s:project:%s", workspaceID, projectID)
}

// ParseProjectChannel extracts workspaceID and projectID from a channel matching ws:workspace:{workspace_id}:project:{project_id}.
func ParseProjectChannel(channel string) (workspaceID, projectID string, ok bool) {
	parts := strings.Split(channel, ":")
	if len(parts) != 5 {
		return "", "", false
	}
	if parts[0] != "ws" || parts[1] != "workspace" || parts[3] != "project" {
		return "", "", false
	}
	if parts[2] == "" || parts[4] == "" {
		return "", "", false
	}
	return parts[2], parts[4], true
}

// Event represents a real-time board broadcast envelope sent over Redis Pub/Sub and WebSockets.
type Event struct {
	Event            string      `json:"event"`
	WorkspaceID      string      `json:"workspace_id"`
	ProjectID        string      `json:"project_id"`
	ActorID          string      `json:"actor_id"`
	ClientMutationID *string     `json:"client_mutation_id"`
	Timestamp        time.Time   `json:"timestamp"`
	Data             interface{} `json:"data"`
}
