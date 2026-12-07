package issue

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"traceline/internal/domain"
	"traceline/internal/realtime"
)

// Service provides business logic for issue lifecycle and activity timelines.
type Service struct {
	repo      Repository
	publisher realtime.EventPublisher
}

// NewService constructs a new Issue Service.
func NewService(repo Repository) *Service {
	return &Service{
		repo:      repo,
		publisher: realtime.NewNoopEventPublisher(),
	}
}

// SetEventPublisher configures the realtime EventPublisher used after committed mutations.
func (s *Service) SetEventPublisher(pub realtime.EventPublisher) {
	if pub == nil {
		s.publisher = realtime.NewNoopEventPublisher()
		return
	}
	s.publisher = pub
}

func (s *Service) publishEvent(ctx context.Context, evt realtime.Event) {
	if s.publisher == nil {
		return
	}
	if evt.Timestamp.IsZero() {
		evt.Timestamp = time.Now().UTC()
	}
	if err := s.publisher.Publish(ctx, evt); err != nil {
		slog.Warn("failed to publish realtime event",
			"event", evt.Event,
			"workspace_id", evt.WorkspaceID,
			"project_id", evt.ProjectID,
			"error", err,
		)
	}
}

// CreateIssueInput holds parameters for creating a new task issue.
type CreateIssueInput struct {
	Title            string
	Description      *string
	ColumnID         string
	CycleID          *string
	Priority         string
	AssigneeID       *string
	DueDate          *string
	EstimatePoints   *int
	LabelIDs         []string
	ClientMutationID *string
}

// CreateIssue validates column and assignee, atomically increments the issue number, assigns column position, and logs the creation.
func (s *Service) CreateIssue(ctx context.Context, workspaceID, projectID, actorUserID string, input CreateIssueInput) (*domain.IssueDetail, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: issue title is required", domain.ErrInvalidInput)
	}

	columnID := strings.TrimSpace(input.ColumnID)
	if columnID == "" {
		return nil, fmt.Errorf("%w: column_id is required", domain.ErrInvalidInput)
	}

	priority := strings.ToLower(strings.TrimSpace(input.Priority))
	if priority == "" {
		priority = "none"
	}
	switch priority {
	case "urgent", "high", "medium", "low", "none":
	default:
		return nil, fmt.Errorf("%w: invalid priority value", domain.ErrInvalidInput)
	}

	colName, colCat, err := s.repo.CheckColumnBelongsToProject(ctx, workspaceID, projectID, columnID)
	if err != nil {
		return nil, fmt.Errorf("%w: column does not exist in this project", domain.ErrInvalidInput)
	}

	var validAssigneeID *string
	if input.AssigneeID != nil && strings.TrimSpace(*input.AssigneeID) != "" {
		trimmed := strings.TrimSpace(*input.AssigneeID)
		isMember, err := s.repo.CheckUserIsMember(ctx, workspaceID, trimmed)
		if err != nil {
			return nil, err
		}
		if !isMember {
			return nil, domain.ErrInvalidAssignee
		}
		validAssigneeID = &trimmed
	}

	var validCycleID *string
	if input.CycleID != nil && strings.TrimSpace(*input.CycleID) != "" {
		trimmed := strings.TrimSpace(*input.CycleID)
		validCycleID = &trimmed
	}

	dueDatePtr, err := parseOptionalDueDate(input.DueDate)
	if err != nil {
		return nil, err
	}

	if input.EstimatePoints != nil && (*input.EstimatePoints < 0 || *input.EstimatePoints > 100) {
		return nil, fmt.Errorf("%w: estimate_points must be between 0 and 100", domain.ErrInvalidInput)
	}

	dedupedLabels := dedupeNonEmptyStrings(input.LabelIDs)

	issueID := uuid.New().String()
	now := time.Now()

	iss := &domain.Issue{
		ID:             issueID,
		WorkspaceID:    workspaceID,
		ProjectID:      projectID,
		ColumnID:       columnID,
		CycleID:        validCycleID,
		Title:          title,
		Description:    input.Description,
		Priority:       priority,
		AssigneeID:     validAssigneeID,
		ReporterID:     actorUserID,
		DueDate:        dueDatePtr,
		EstimatePoints: input.EstimatePoints,
		LabelIDs:       dedupedLabels,
		Version:        1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	logID := uuid.New().String()
	body := fmt.Sprintf("Issue '%s' created", title)
	activity := &domain.ActivityLog{
		ID:          logID,
		WorkspaceID: workspaceID,
		IssueID:     &issueID,
		EntityType:  "issue",
		EntityID:    &issueID,
		ActorID:     &actorUserID,
		ActionType:  "ISSUE_CREATED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"title":       title,
			"column_name": colName,
		},
		CreatedAt: now,
	}

	projectKey, newSeq, newPos, err := s.repo.CreateIssueAtomic(ctx, iss, activity)
	if err != nil {
		return nil, err
	}

	activity.Metadata["issue_key"] = domain.FormatIssueKey(projectKey, newSeq)

	detail, err := s.repo.GetIssueByID(ctx, workspaceID, issueID)
	if err != nil {
		// Fallback to locally synthesized detail if read-after-write fails
		detail = &domain.IssueDetail{
			ID:             issueID,
			WorkspaceID:    workspaceID,
			ProjectID:      projectID,
			ColumnID:       columnID,
			CycleID:        validCycleID,
			Number:         newSeq,
			Key:            domain.FormatIssueKey(projectKey, newSeq),
			Title:          title,
			Description:    input.Description,
			Priority:       priority,
			AssigneeID:     validAssigneeID,
			ReporterID:     actorUserID,
			Position:       newPos,
			Version:        1,
			CreatedAt:      now,
			UpdatedAt:      now,
			ColumnName:     colName,
			ColumnCategory: colCat,
			Labels:         []*domain.LabelSummary{},
		}
	}

	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventIssueCreated,
		WorkspaceID:      workspaceID,
		ProjectID:        projectID,
		ActorID:          actorUserID,
		ClientMutationID: input.ClientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"issue": detail,
		},
	})

	return detail, nil
}

// GetIssueWithTimeline returns issue details, comments, and its chronological activity log timeline.
func (s *Service) GetIssueWithTimeline(ctx context.Context, workspaceID, issueID string) (*domain.IssueWithTimeline, error) {
	detail, err := s.repo.GetIssueByID(ctx, workspaceID, issueID)
	if err != nil {
		return nil, err
	}

	comments, err := s.repo.GetIssueComments(ctx, workspaceID, issueID)
	if err != nil {
		return nil, err
	}
	if comments == nil {
		comments = []*domain.Comment{}
	}

	timeline, err := s.repo.GetIssueActivityLogs(ctx, workspaceID, issueID)
	if err != nil {
		return nil, err
	}
	if timeline == nil {
		timeline = []*domain.ActivityLog{}
	}

	return &domain.IssueWithTimeline{
		Issue:        detail,
		Comments:     comments,
		ActivityLogs: timeline,
	}, nil
}

// CreateComment creates a mutable comment on an issue, appends an immutable COMMENT_ADDED activity log, and broadcasts COMMENT_CREATED.
func (s *Service) CreateComment(ctx context.Context, workspaceID, issueID, actorUserID, body string, clientMutationID *string) (*domain.Comment, error) {
	trimmedIssueID := strings.TrimSpace(issueID)
	if trimmedIssueID == "" {
		return nil, fmt.Errorf("%w: issue_id is required", domain.ErrInvalidInput)
	}
	trimmedBody := strings.TrimSpace(body)
	if trimmedBody == "" {
		return nil, fmt.Errorf("%w: comment body is required", domain.ErrInvalidInput)
	}
	if len(trimmedBody) > 10000 {
		return nil, fmt.Errorf("%w: comment body exceeds maximum length of 10000 characters", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	commentID := uuid.New().String()
	authorPtr := actorUserID
	comment := &domain.Comment{
		ID:          commentID,
		WorkspaceID: workspaceID,
		IssueID:     trimmedIssueID,
		AuthorID:    &authorPtr,
		Body:        trimmedBody,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	logEntry := newIssueActivityLog(
		workspaceID, trimmedIssueID, actorUserID,
		"COMMENT_ADDED",
		trimmedBody,
		map[string]interface{}{
			"comment_id": commentID,
		},
		now,
	)

	created, projectID, err := s.repo.CreateCommentAtomic(ctx, comment, logEntry)
	if err != nil {
		return nil, err
	}

	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventCommentCreated,
		WorkspaceID:      workspaceID,
		ProjectID:        projectID,
		ActorID:          actorUserID,
		ClientMutationID: clientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"issue_id": trimmedIssueID,
			"comment":  created,
		},
	})

	return created, nil
}

// UpdateComment updates a comment's body (author-only) without modifying immutable activity_logs and broadcasts COMMENT_UPDATED.
func (s *Service) UpdateComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, body string, clientMutationID *string) (*domain.Comment, error) {
	trimmedIssueID := strings.TrimSpace(issueID)
	trimmedCommentID := strings.TrimSpace(commentID)
	if trimmedIssueID == "" || trimmedCommentID == "" {
		return nil, fmt.Errorf("%w: issue_id and comment_id are required", domain.ErrInvalidInput)
	}
	trimmedBody := strings.TrimSpace(body)
	if trimmedBody == "" {
		return nil, fmt.Errorf("%w: comment body is required", domain.ErrInvalidInput)
	}
	if len(trimmedBody) > 10000 {
		return nil, fmt.Errorf("%w: comment body exceeds maximum length of 10000 characters", domain.ErrInvalidInput)
	}

	updated, projectID, err := s.repo.UpdateComment(ctx, workspaceID, trimmedIssueID, trimmedCommentID, actorUserID, trimmedBody, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventCommentUpdated,
		WorkspaceID:      workspaceID,
		ProjectID:        projectID,
		ActorID:          actorUserID,
		ClientMutationID: clientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"issue_id": trimmedIssueID,
			"comment":  updated,
		},
	})

	return updated, nil
}

// DeleteComment deletes a comment (author or admin/owner) without modifying/deleting activity_logs and broadcasts COMMENT_DELETED.
func (s *Service) DeleteComment(ctx context.Context, workspaceID, issueID, commentID, actorUserID, actorRole string, clientMutationID *string) error {
	trimmedIssueID := strings.TrimSpace(issueID)
	trimmedCommentID := strings.TrimSpace(commentID)
	if trimmedIssueID == "" || trimmedCommentID == "" {
		return fmt.Errorf("%w: issue_id and comment_id are required", domain.ErrInvalidInput)
	}

	projectID, err := s.repo.DeleteComment(ctx, workspaceID, trimmedIssueID, trimmedCommentID, actorUserID, actorRole)
	if err != nil {
		return err
	}

	s.publishEvent(ctx, realtime.Event{
		Event:            realtime.EventCommentDeleted,
		WorkspaceID:      workspaceID,
		ProjectID:        projectID,
		ActorID:          actorUserID,
		ClientMutationID: clientMutationID,
		Timestamp:        time.Now().UTC(),
		Data: map[string]interface{}{
			"issue_id":   trimmedIssueID,
			"comment_id": trimmedCommentID,
		},
	})

	return nil
}

// MoveIssueInput holds parameters for moving or reordering an issue card.
type MoveIssueInput struct {
	TargetColumnID   string
	NewPosition      float64
	Version          int
	ClientMutationID *string
}

// MoveIssue validates move parameters and atomically moves/reorders the issue with OCC, WIP checks, and rebalancing.
func (s *Service) MoveIssue(ctx context.Context, workspaceID, actorUserID, issueID string, input MoveIssueInput) (*domain.MoveIssueResult, error) {
	id := strings.TrimSpace(issueID)
	if id == "" {
		return nil, fmt.Errorf("%w: issue_id is required", domain.ErrInvalidInput)
	}

	targetColID := strings.TrimSpace(input.TargetColumnID)
	if targetColID == "" {
		return nil, fmt.Errorf("%w: target_column_id is required", domain.ErrInvalidInput)
	}

	if input.Version < 1 {
		return nil, fmt.Errorf("%w: version must be >= 1", domain.ErrInvalidInput)
	}

	if input.NewPosition <= 0 || math.IsNaN(input.NewPosition) || math.IsInf(input.NewPosition, 0) {
		return nil, fmt.Errorf("%w: new_position must be a positive finite number", domain.ErrInvalidInput)
	}

	result, err := s.repo.MoveIssueAtomic(ctx, MoveIssueRepoInput{
		WorkspaceID:      workspaceID,
		IssueID:          id,
		TargetColumnID:   targetColID,
		NewPosition:      input.NewPosition,
		Version:          input.Version,
		ActorUserID:      actorUserID,
		ClientMutationID: input.ClientMutationID,
		Now:              time.Now(),
	})
	if err != nil {
		return nil, err
	}

	if result != nil && result.Issue != nil {
		now := time.Now().UTC()
		s.publishEvent(ctx, realtime.Event{
			Event:            realtime.EventIssueMoved,
			WorkspaceID:      workspaceID,
			ProjectID:        result.Issue.ProjectID,
			ActorID:          actorUserID,
			ClientMutationID: input.ClientMutationID,
			Timestamp:        now,
			Data: map[string]interface{}{
				"issue":     result.Issue,
				"issue_id":  result.Issue.ID,
				"column_id": result.Issue.ColumnID,
				"position":  result.Issue.Position,
				"version":   result.Issue.Version,
			},
		})

		if result.Rebalanced {
			positions := result.ColumnPositions
			if positions == nil {
				positions = []domain.ColumnPosition{}
			}
			s.publishEvent(ctx, realtime.Event{
				Event:            realtime.EventBoardRebalanced,
				WorkspaceID:      workspaceID,
				ProjectID:        result.Issue.ProjectID,
				ActorID:          actorUserID,
				ClientMutationID: input.ClientMutationID,
				Timestamp:        now,
				Data: map[string]interface{}{
					"column_id": result.Issue.ColumnID,
					"positions": positions,
				},
			})
		}
	}

	return result, nil
}

// UpdateIssueInput holds partial update fields for editing an issue.
type UpdateIssueInput struct {
	Title             *string
	SetDescription    bool
	Description       *string
	Priority          *string
	SetAssigneeID     bool
	AssigneeID        *string
	SetCycleID        bool
	CycleID           *string
	ColumnID          *string
	SetDueDate        bool
	DueDate           *string
	SetEstimatePoints bool
	EstimatePoints    *int
	SetLabelIDs       bool
	LabelIDs          []string
	Version           int
	ClientMutationID  *string
}

// UpdateIssue validates partial update inputs and atomically updates the issue with OCC, WIP checks, and activity logging.
func (s *Service) UpdateIssue(ctx context.Context, workspaceID, actorUserID, issueID string, input UpdateIssueInput) (*domain.IssueDetail, error) {
	id := strings.TrimSpace(issueID)
	if id == "" {
		return nil, fmt.Errorf("%w: issue_id is required", domain.ErrInvalidInput)
	}

	if input.Version < 1 {
		return nil, fmt.Errorf("%w: version must be >= 1", domain.ErrInvalidInput)
	}

	var titlePtr *string
	if input.Title != nil {
		trimmed := strings.TrimSpace(*input.Title)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: title cannot be empty", domain.ErrInvalidInput)
		}
		if len(trimmed) > 255 {
			return nil, fmt.Errorf("%w: title exceeds maximum length of 255 characters", domain.ErrInvalidInput)
		}
		titlePtr = &trimmed
	}

	var priorityPtr *string
	if input.Priority != nil {
		p := strings.ToLower(strings.TrimSpace(*input.Priority))
		switch p {
		case "urgent", "high", "medium", "low", "none":
		default:
			return nil, fmt.Errorf("%w: invalid priority value", domain.ErrInvalidInput)
		}
		priorityPtr = &p
	}

	var assigneePtr *string
	if input.SetAssigneeID && input.AssigneeID != nil {
		trimmed := strings.TrimSpace(*input.AssigneeID)
		if trimmed != "" {
			assigneePtr = &trimmed
		}
	}

	var cyclePtr *string
	if input.SetCycleID && input.CycleID != nil {
		trimmed := strings.TrimSpace(*input.CycleID)
		if trimmed != "" {
			cyclePtr = &trimmed
		}
	}

	var columnPtr *string
	if input.ColumnID != nil {
		trimmed := strings.TrimSpace(*input.ColumnID)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: column_id cannot be empty", domain.ErrInvalidInput)
		}
		columnPtr = &trimmed
	}

	var dueDatePtr *time.Time
	if input.SetDueDate {
		var err error
		dueDatePtr, err = parseOptionalDueDate(input.DueDate)
		if err != nil {
			return nil, err
		}
	}

	if input.SetEstimatePoints && input.EstimatePoints != nil && (*input.EstimatePoints < 0 || *input.EstimatePoints > 100) {
		return nil, fmt.Errorf("%w: estimate_points must be between 0 and 100", domain.ErrInvalidInput)
	}

	var dedupedLabels []string
	if input.SetLabelIDs {
		dedupedLabels = dedupeNonEmptyStrings(input.LabelIDs)
	}

	updated, err := s.repo.UpdateIssueAtomic(ctx, UpdateIssueRepoInput{
		WorkspaceID:       workspaceID,
		IssueID:           id,
		Title:             titlePtr,
		SetDescription:    input.SetDescription,
		Description:       input.Description,
		Priority:          priorityPtr,
		SetAssigneeID:     input.SetAssigneeID,
		AssigneeID:        assigneePtr,
		SetCycleID:        input.SetCycleID,
		CycleID:           cyclePtr,
		ColumnID:          columnPtr,
		SetDueDate:        input.SetDueDate,
		DueDate:           dueDatePtr,
		SetEstimatePoints: input.SetEstimatePoints,
		EstimatePoints:    input.EstimatePoints,
		SetLabelIDs:       input.SetLabelIDs,
		LabelIDs:          dedupedLabels,
		Version:           input.Version,
		ActorUserID:       actorUserID,
		Now:               time.Now(),
	})
	if err != nil {
		return nil, err
	}

	if updated != nil {
		changedFields := make([]string, 0, 6)
		if titlePtr != nil {
			changedFields = append(changedFields, "title")
		}
		if input.SetDescription {
			changedFields = append(changedFields, "description")
		}
		if priorityPtr != nil {
			changedFields = append(changedFields, "priority")
		}
		if input.SetAssigneeID {
			changedFields = append(changedFields, "assignee_id")
		}
		if input.SetCycleID {
			changedFields = append(changedFields, "cycle_id")
		}
		if columnPtr != nil {
			changedFields = append(changedFields, "column_id")
		}
		if input.SetDueDate {
			changedFields = append(changedFields, "due_date")
		}
		if input.SetEstimatePoints {
			changedFields = append(changedFields, "estimate_points")
		}
		if input.SetLabelIDs {
			changedFields = append(changedFields, "labels")
		}

		s.publishEvent(ctx, realtime.Event{
			Event:            realtime.EventIssueUpdated,
			WorkspaceID:      workspaceID,
			ProjectID:        updated.ProjectID,
			ActorID:          actorUserID,
			ClientMutationID: input.ClientMutationID,
			Timestamp:        time.Now().UTC(),
			Data: map[string]interface{}{
				"issue":          updated,
				"changed_fields": changedFields,
			},
		})
	}

	return updated, nil
}

// ArchiveIssueInput holds parameters for archiving an issue.
type ArchiveIssueInput struct {
	Version          int
	ClientMutationID *string
}

// RestoreIssueInput holds parameters for restoring an archived issue.
type RestoreIssueInput struct {
	Version          int
	ColumnID         *string
	ClientMutationID *string
}

// ListArchivedIssues returns archived issues for a workspace project ordered newest-archived first.
func (s *Service) ListArchivedIssues(ctx context.Context, workspaceID, projectID, query string, limit, offset int) ([]*domain.IssueDetail, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, fmt.Errorf("%w: project_id is required", domain.ErrInvalidInput)
	}
	return s.repo.ListArchivedIssues(ctx, workspaceID, pid, query, limit, offset)
}

// ArchiveIssue soft-archives an issue with OCC and publishes EventIssueArchived.
func (s *Service) ArchiveIssue(ctx context.Context, workspaceID, actorUserID, issueID string, input ArchiveIssueInput) (*domain.IssueDetail, error) {
	id := strings.TrimSpace(issueID)
	if id == "" {
		return nil, fmt.Errorf("%w: issue_id is required", domain.ErrInvalidInput)
	}
	if input.Version < 1 {
		return nil, fmt.Errorf("%w: version must be >= 1", domain.ErrInvalidInput)
	}
	archived, err := s.repo.ArchiveIssueAtomic(ctx, workspaceID, id, actorUserID, input.Version, time.Now())
	if err != nil {
		return nil, err
	}
	if archived != nil {
		s.publishEvent(ctx, realtime.Event{
			Event:            realtime.EventIssueArchived,
			WorkspaceID:      workspaceID,
			ProjectID:        archived.ProjectID,
			ActorID:          actorUserID,
			ClientMutationID: input.ClientMutationID,
			Timestamp:        time.Now().UTC(),
			Data: map[string]interface{}{
				"issue_id": archived.ID,
				"issue":    archived,
			},
		})
	}
	return archived, nil
}

// RestoreIssue restores an archived issue with OCC and WIP checks and publishes EventIssueRestored.
func (s *Service) RestoreIssue(ctx context.Context, workspaceID, actorUserID, issueID string, input RestoreIssueInput) (*domain.IssueDetail, error) {
	id := strings.TrimSpace(issueID)
	if id == "" {
		return nil, fmt.Errorf("%w: issue_id is required", domain.ErrInvalidInput)
	}
	if input.Version < 1 {
		return nil, fmt.Errorf("%w: version must be >= 1", domain.ErrInvalidInput)
	}
	var colPtr *string
	if input.ColumnID != nil {
		trimmed := strings.TrimSpace(*input.ColumnID)
		if trimmed != "" {
			colPtr = &trimmed
		}
	}
	restored, err := s.repo.RestoreIssueAtomic(ctx, workspaceID, id, actorUserID, input.Version, colPtr, time.Now())
	if err != nil {
		return nil, err
	}
	if restored != nil {
		s.publishEvent(ctx, realtime.Event{
			Event:            realtime.EventIssueRestored,
			WorkspaceID:      workspaceID,
			ProjectID:        restored.ProjectID,
			ActorID:          actorUserID,
			ClientMutationID: input.ClientMutationID,
			Timestamp:        time.Now().UTC(),
			Data: map[string]interface{}{
				"issue_id": restored.ID,
				"issue":    restored,
			},
		})
	}
	return restored, nil
}

// DeleteIssue permanently deletes an issue while preserving a workspace audit log and publishing EventIssueDeleted.
func (s *Service) DeleteIssue(ctx context.Context, workspaceID, actorUserID, issueID string, clientMutationID *string) (*domain.DeletedIssueInfo, error) {
	id := strings.TrimSpace(issueID)
	if id == "" {
		return nil, fmt.Errorf("%w: issue_id is required", domain.ErrInvalidInput)
	}
	info, err := s.repo.DeleteIssueAtomic(ctx, workspaceID, id, actorUserID, time.Now())
	if err != nil {
		return nil, err
	}
	if info != nil {
		s.publishEvent(ctx, realtime.Event{
			Event:            realtime.EventIssueDeleted,
			WorkspaceID:      workspaceID,
			ProjectID:        info.ProjectID,
			ActorID:          actorUserID,
			ClientMutationID: clientMutationID,
			Timestamp:        time.Now().UTC(),
			Data: map[string]interface{}{
				"issue_id":  info.IssueID,
				"column_id": info.ColumnID,
				"key":       info.Key,
			},
		})
	}
	return info, nil
}

func parseOptionalDueDate(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		utc := t.UTC()
		return &utc, nil
	}
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		utc := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		return &utc, nil
	}
	return nil, fmt.Errorf("%w: due_date must be YYYY-MM-DD or RFC3339 timestamp", domain.ErrInvalidInput)
}

func dedupeNonEmptyStrings(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}
