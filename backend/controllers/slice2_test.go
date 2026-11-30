package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/controllers"
	"traceline/internal/auth"
	"traceline/internal/domain"
	"traceline/internal/issue"
	"traceline/internal/middleware"
	"traceline/internal/project"
	"traceline/internal/workspace"
	"traceline/routes"
)

// UnifiedMemoryRepository provides an integrated, thread-safe in-memory store
// that implements workspace.Repository, project.Repository, and issue.Repository.
type UnifiedMemoryRepository struct {
	mu             sync.RWMutex
	workspacesByID map[string]*domain.Workspace
	workspacesSlug map[string]*domain.Workspace
	members        map[string]*domain.WorkspaceMember // key: wsID:userID
	invitations    map[string]*domain.WorkspaceInvitation
	usersByID      map[string]*domain.User
	usersByEmail   map[string]*domain.User
	projects       map[string]*domain.Project // key: projectID
	columns        map[string]*domain.Column  // key: columnID
	cycles         map[string]*domain.Cycle   // key: cycleID
	issues         map[string]*domain.IssueDetail
	comments       map[string]*domain.Comment
	labels         map[string]*domain.Label
	activityLogs   []*domain.ActivityLog
}

func NewUnifiedMemoryRepository() *UnifiedMemoryRepository {
	return &UnifiedMemoryRepository{
		workspacesByID: make(map[string]*domain.Workspace),
		workspacesSlug: make(map[string]*domain.Workspace),
		members:        make(map[string]*domain.WorkspaceMember),
		invitations:    make(map[string]*domain.WorkspaceInvitation),
		usersByID:      make(map[string]*domain.User),
		usersByEmail:   make(map[string]*domain.User),
		projects:       make(map[string]*domain.Project),
		columns:        make(map[string]*domain.Column),
		cycles:         make(map[string]*domain.Cycle),
		issues:         make(map[string]*domain.IssueDetail),
		comments:       make(map[string]*domain.Comment),
		labels:         make(map[string]*domain.Label),
		activityLogs:   make([]*domain.ActivityLog, 0),
	}
}

func (u *UnifiedMemoryRepository) SetUser(user *domain.User) {
	u.mu.Lock()
	defer u.mu.Unlock()
	cpy := *user
	u.usersByID[user.ID] = &cpy
	u.usersByEmail[strings.ToLower(user.Email)] = &cpy
}

// --- workspace.Repository implementation ---

func (u *UnifiedMemoryRepository) CreateWorkspace(ctx context.Context, ws *domain.Workspace, member *domain.WorkspaceMember, log *domain.ActivityLog) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	if _, exists := u.workspacesSlug[ws.Slug]; exists {
		return domain.ErrSlugAlreadyInUse
	}

	wsCopy := *ws
	u.workspacesByID[ws.ID] = &wsCopy
	u.workspacesSlug[ws.Slug] = &wsCopy

	memKey := fmt.Sprintf("%s:%s", member.WorkspaceID, member.UserID)
	memCopy := *member
	u.members[memKey] = &memCopy

	if log != nil {
		logCopy := *log
		u.activityLogs = append(u.activityLogs, &logCopy)
	}
	return nil
}

func (u *UnifiedMemoryRepository) GetWorkspaceBySlug(ctx context.Context, slug string) (*domain.Workspace, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	ws, ok := u.workspacesSlug[slug]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *ws
	return &cpy, nil
}

func (u *UnifiedMemoryRepository) GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	ws, ok := u.workspacesByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *ws
	return &cpy, nil
}

func (u *UnifiedMemoryRepository) ListUserWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithRole, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var result []*domain.WorkspaceWithRole
	for _, mem := range u.members {
		if mem.UserID == userID {
			if ws, ok := u.workspacesByID[mem.WorkspaceID]; ok {
				result = append(result, &domain.WorkspaceWithRole{
					ID:        ws.ID,
					Name:      ws.Name,
					Slug:      ws.Slug,
					OwnerID:   ws.OwnerID,
					LogoURL:   ws.LogoURL,
					Role:      mem.Role,
					CreatedAt: ws.CreatedAt,
					UpdatedAt: ws.UpdatedAt,
				})
			}
		}
	}
	return result, nil
}

func (u *UnifiedMemoryRepository) GetWorkspaceMember(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := u.members[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *mem
	return &cpy, nil
}

func (u *UnifiedMemoryRepository) buildMemberDetailLocked(mem *domain.WorkspaceMember) *domain.MemberDetail {
	user, ok := u.usersByID[mem.UserID]
	fullName := "Unknown User"
	email := ""
	var avatar *string
	if ok {
		fullName = user.FullName
		email = user.Email
		avatar = user.AvatarURL
	}
	return &domain.MemberDetail{
		ID:        mem.UserID,
		FullName:  fullName,
		Email:     email,
		AvatarURL: avatar,
		Role:      mem.Role,
		JoinedAt:  mem.JoinedAt,
	}
}

func (u *UnifiedMemoryRepository) countOwnersLocked(workspaceID string) int {
	count := 0
	for _, mem := range u.members {
		if mem.WorkspaceID == workspaceID && mem.Role == domain.RoleOwner {
			count++
		}
	}
	return count
}

func (u *UnifiedMemoryRepository) GetWorkspaceMemberDetail(ctx context.Context, workspaceID, userID string) (*domain.MemberDetail, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := u.members[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return u.buildMemberDetailLocked(mem), nil
}

func (u *UnifiedMemoryRepository) GetWorkspaceMembers(ctx context.Context, workspaceID string) ([]*domain.MemberDetail, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var details []*domain.MemberDetail
	for _, mem := range u.members {
		if mem.WorkspaceID == workspaceID {
			details = append(details, u.buildMemberDetailLocked(mem))
		}
	}
	return details, nil
}

func (u *UnifiedMemoryRepository) AddMember(ctx context.Context, member *domain.WorkspaceMember, log *domain.ActivityLog) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	key := fmt.Sprintf("%s:%s", member.WorkspaceID, member.UserID)
	if _, exists := u.members[key]; exists {
		return domain.ErrMemberAlreadyExists
	}

	memCopy := *member
	u.members[key] = &memCopy

	if log != nil {
		logCopy := *log
		u.activityLogs = append(u.activityLogs, &logCopy)
	}
	return nil
}

func (u *UnifiedMemoryRepository) UpdateMemberRole(ctx context.Context, workspaceID, userID, role string, log *domain.ActivityLog) (*domain.MemberDetail, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := u.members[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if mem.Role == domain.RoleOwner && role != domain.RoleOwner && u.countOwnersLocked(workspaceID) <= 1 {
		return nil, domain.ErrLastOwnerRequired
	}
	mem.Role = role

	if log != nil {
		logCopy := *log
		u.activityLogs = append(u.activityLogs, &logCopy)
	}
	return u.buildMemberDetailLocked(mem), nil
}

func (u *UnifiedMemoryRepository) RemoveMember(ctx context.Context, workspaceID, userID string, log *domain.ActivityLog) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := u.members[key]
	if !ok {
		return domain.ErrNotFound
	}
	if mem.Role == domain.RoleOwner && u.countOwnersLocked(workspaceID) <= 1 {
		return domain.ErrLastOwnerRequired
	}
	delete(u.members, key)

	now := time.Now()
	for _, iss := range u.issues {
		if iss.WorkspaceID == workspaceID && iss.AssigneeID != nil && *iss.AssigneeID == userID {
			iss.AssigneeID = nil
			iss.Assignee = nil
			iss.UpdatedAt = now
		}
	}

	if log != nil {
		logCopy := *log
		u.activityLogs = append(u.activityLogs, &logCopy)
	}
	return nil
}

func (u *UnifiedMemoryRepository) CountWorkspaceOwners(ctx context.Context, workspaceID string) (int, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	return u.countOwnersLocked(workspaceID), nil
}

func (u *UnifiedMemoryRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	user, ok := u.usersByEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *user
	return &cpy, nil
}

func copyUnifiedInvitation(inv *domain.WorkspaceInvitation) *domain.WorkspaceInvitation {
	if inv == nil {
		return nil
	}
	cpy := *inv
	cpy.InviterAvatarURL = copyUnifiedStrPtr(inv.InviterAvatarURL)
	cpy.InviteeAvatarURL = copyUnifiedStrPtr(inv.InviteeAvatarURL)
	if inv.RespondedAt != nil {
		t := *inv.RespondedAt
		cpy.RespondedAt = &t
	}
	return &cpy
}

func (u *UnifiedMemoryRepository) CreateInvitation(ctx context.Context, workspaceID, actorUserID, email, role string) (*domain.WorkspaceInvitation, error) {
	normalizedRole := strings.ToLower(strings.TrimSpace(role))
	if normalizedRole != domain.RoleAdmin && normalizedRole != domain.RoleMember && normalizedRole != domain.RoleViewer {
		return nil, fmt.Errorf("%w: role must be admin, member, or viewer", domain.ErrInvalidInput)
	}
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	if normalizedEmail == "" {
		return nil, fmt.Errorf("%w: email is required", domain.ErrInvalidInput)
	}

	u.mu.Lock()
	defer u.mu.Unlock()

	ws, ok := u.workspacesByID[workspaceID]
	if !ok {
		return nil, domain.ErrNotFound
	}

	invitee, ok := u.usersByEmail[normalizedEmail]
	if !ok {
		return nil, fmt.Errorf("%w: user with email %s not found", domain.ErrUserNotFound, normalizedEmail)
	}

	memKey := fmt.Sprintf("%s:%s", workspaceID, invitee.ID)
	if _, exists := u.members[memKey]; exists {
		return nil, domain.ErrMemberAlreadyExists
	}

	for _, existing := range u.invitations {
		if existing.WorkspaceID == workspaceID && existing.InviteeID == invitee.ID && existing.Status == domain.InvitationStatusPending {
			return nil, domain.ErrInvitationAlreadyPending
		}
	}

	inviterName := "Unknown User"
	inviterEmail := ""
	var inviterAvatar *string
	if inviter, ok := u.usersByID[actorUserID]; ok {
		inviterName = inviter.FullName
		inviterEmail = inviter.Email
		inviterAvatar = copyUnifiedStrPtr(inviter.AvatarURL)
	}

	now := time.Now()
	inv := &domain.WorkspaceInvitation{
		ID:               uuid.New().String(),
		WorkspaceID:      workspaceID,
		WorkspaceName:    ws.Name,
		WorkspaceSlug:    ws.Slug,
		InviterID:        actorUserID,
		InviterName:      inviterName,
		InviterEmail:     inviterEmail,
		InviterAvatarURL: inviterAvatar,
		InviteeID:        invitee.ID,
		InviteeName:      invitee.FullName,
		InviteeEmail:     invitee.Email,
		InviteeAvatarURL: copyUnifiedStrPtr(invitee.AvatarURL),
		Role:             normalizedRole,
		Status:           domain.InvitationStatusPending,
		CreatedAt:        now,
	}
	u.invitations[inv.ID] = inv

	targetUserID := invitee.ID
	body := fmt.Sprintf("Invited %s as %s", invitee.Email, normalizedRole)
	u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &actorUserID,
		ActionType:  "MEMBER_INVITED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": inv.ID,
			"user_id":       invitee.ID,
			"email":         invitee.Email,
			"full_name":     invitee.FullName,
			"role":          normalizedRole,
		},
		CreatedAt: now,
	})

	return copyUnifiedInvitation(inv), nil
}

func (u *UnifiedMemoryRepository) ListWorkspaceInvitations(ctx context.Context, workspaceID string) ([]*domain.WorkspaceInvitation, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	results := []*domain.WorkspaceInvitation{}
	for _, inv := range u.invitations {
		if inv.WorkspaceID == workspaceID && inv.Status == domain.InvitationStatusPending {
			results = append(results, copyUnifiedInvitation(inv))
		}
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

func (u *UnifiedMemoryRepository) CancelInvitation(ctx context.Context, workspaceID, actorUserID, invitationID string) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	inv, ok := u.invitations[invitationID]
	if !ok || inv.WorkspaceID != workspaceID || inv.Status != domain.InvitationStatusPending {
		return domain.ErrNotFound
	}
	inv.Status = domain.InvitationStatusCanceled

	now := time.Now()
	targetUserID := inv.InviteeID
	body := fmt.Sprintf("Canceled invitation for %s", inv.InviteeEmail)
	u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &actorUserID,
		ActionType:  "INVITATION_CANCELED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": inv.ID,
			"user_id":       inv.InviteeID,
			"email":         inv.InviteeEmail,
			"full_name":     inv.InviteeName,
			"role":          inv.Role,
		},
		CreatedAt: now,
	})
	return nil
}

func (u *UnifiedMemoryRepository) ListUserPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	results := []*domain.WorkspaceInvitation{}
	for _, inv := range u.invitations {
		if inv.InviteeID == userID && inv.Status == domain.InvitationStatusPending {
			results = append(results, copyUnifiedInvitation(inv))
		}
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

func (u *UnifiedMemoryRepository) AcceptInvitation(ctx context.Context, userID, invitationID string) (*domain.AcceptInvitationResult, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	inv, ok := u.invitations[invitationID]
	if !ok || inv.InviteeID != userID {
		return nil, domain.ErrNotFound
	}
	if inv.Status != domain.InvitationStatusPending {
		return nil, fmt.Errorf("%w: invitation is no longer pending", domain.ErrInvalidInput)
	}

	ws, ok := u.workspacesByID[inv.WorkspaceID]
	if !ok {
		return nil, domain.ErrNotFound
	}

	now := time.Now()
	inv.Status = domain.InvitationStatusAccepted
	inv.RespondedAt = &now

	memKey := fmt.Sprintf("%s:%s", inv.WorkspaceID, userID)
	mem, exists := u.members[memKey]
	if !exists {
		mem = &domain.WorkspaceMember{
			WorkspaceID: inv.WorkspaceID,
			UserID:      userID,
			Role:        inv.Role,
			JoinedAt:    now,
		}
		u.members[memKey] = mem
	}

	detail := u.buildMemberDetailLocked(mem)
	targetUserID := userID
	body := fmt.Sprintf("Accepted invitation and joined as %s", mem.Role)
	u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: inv.WorkspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &userID,
		ActionType:  "MEMBER_ADDED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": inv.ID,
			"user_id":       userID,
			"email":         detail.Email,
			"full_name":     detail.FullName,
			"role":          mem.Role,
		},
		CreatedAt: now,
	})

	return &domain.AcceptInvitationResult{
		Workspace: &domain.WorkspaceWithRole{
			ID:        ws.ID,
			Name:      ws.Name,
			Slug:      ws.Slug,
			OwnerID:   ws.OwnerID,
			LogoURL:   copyUnifiedStrPtr(ws.LogoURL),
			Role:      mem.Role,
			CreatedAt: ws.CreatedAt,
			UpdatedAt: ws.UpdatedAt,
		},
		Member: detail,
	}, nil
}

func (u *UnifiedMemoryRepository) DeclineInvitation(ctx context.Context, userID, invitationID string) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	inv, ok := u.invitations[invitationID]
	if !ok || inv.InviteeID != userID {
		return domain.ErrNotFound
	}
	if inv.Status != domain.InvitationStatusPending {
		return fmt.Errorf("%w: invitation is no longer pending", domain.ErrInvalidInput)
	}

	now := time.Now()
	inv.Status = domain.InvitationStatusDeclined
	inv.RespondedAt = &now

	targetUserID := userID
	body := fmt.Sprintf("%s declined workspace invitation", inv.InviteeEmail)
	u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: inv.WorkspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &userID,
		ActionType:  "INVITATION_DECLINED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": inv.ID,
			"user_id":       userID,
			"email":         inv.InviteeEmail,
			"full_name":     inv.InviteeName,
			"role":          inv.Role,
		},
		CreatedAt: now,
	})
	return nil
}

// --- project.Repository implementation ---

func (u *UnifiedMemoryRepository) CreateProjectWithColumns(ctx context.Context, p *domain.Project, cols []*domain.Column, log *domain.ActivityLog) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	for _, existing := range u.projects {
		if existing.WorkspaceID == p.WorkspaceID && strings.EqualFold(existing.Key, p.Key) {
			return domain.ErrProjectKeyInUse
		}
	}

	pCopy := *p
	u.projects[p.ID] = &pCopy

	for _, c := range cols {
		cCopy := *c
		u.columns[c.ID] = &cCopy
	}

	if log != nil {
		logCopy := *log
		u.activityLogs = append(u.activityLogs, &logCopy)
	}
	return nil
}

func (u *UnifiedMemoryRepository) GetProjectByID(ctx context.Context, workspaceID, projectID string) (*domain.Project, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	p, ok := u.projects[projectID]
	if !ok || p.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	cpy := *p
	return &cpy, nil
}

func (u *UnifiedMemoryRepository) ListProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var result []*domain.Project
	for _, p := range u.projects {
		if p.WorkspaceID == workspaceID {
			cpy := *p
			result = append(result, &cpy)
		}
	}
	return result, nil
}

func (u *UnifiedMemoryRepository) GetColumnsByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.Column, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var result []*domain.Column
	for _, c := range u.columns {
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

func (u *UnifiedMemoryRepository) GetIssuesByProjectID(ctx context.Context, workspaceID, projectID string) ([]*domain.IssueDetail, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var result []*domain.IssueDetail
	for _, iss := range u.issues {
		if iss.WorkspaceID == workspaceID && iss.ProjectID == projectID {
			cpy := *iss
			result = append(result, &cpy)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Position < result[j].Position
	})
	return result, nil
}

func (u *UnifiedMemoryRepository) GetWorkspaceLabels(ctx context.Context, workspaceID string) ([]*domain.Label, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var result []*domain.Label
	for _, l := range u.labels {
		if l.WorkspaceID == workspaceID {
			cpy := *l
			result = append(result, &cpy)
		}
	}
	return result, nil
}

func (u *UnifiedMemoryRepository) UpdateColumnWIPLimit(ctx context.Context, workspaceID, projectID, columnID string, wipLimit int, actorUserID string, now time.Time) (*domain.Column, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	c, ok := u.columns[columnID]
	if !ok || c.WorkspaceID != workspaceID || c.ProjectID != projectID {
		return nil, domain.ErrNotFound
	}

	oldLimit := c.WipLimit
	c.WipLimit = wipLimit
	c.UpdatedAt = now

	activity := project.BuildColumnWIPActivityLog(workspaceID, projectID, c.ID, c.Name, actorUserID, oldLimit, wipLimit, now)
	u.activityLogs = append(u.activityLogs, activity)

	cpy := *c
	return &cpy, nil
}

// --- issue.Repository implementation ---

func (u *UnifiedMemoryRepository) CheckColumnBelongsToProject(ctx context.Context, workspaceID, projectID, columnID string) (string, string, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	col, ok := u.columns[columnID]
	if !ok || col.WorkspaceID != workspaceID || col.ProjectID != projectID {
		return "", "", domain.ErrNotFound
	}
	return col.Name, col.Category, nil
}

func (u *UnifiedMemoryRepository) CheckUserIsMember(ctx context.Context, workspaceID, userID string) (bool, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	_, ok := u.members[key]
	return ok, nil
}

func (u *UnifiedMemoryRepository) CreateIssueAtomic(ctx context.Context, iss *domain.Issue, log *domain.ActivityLog) (string, int, float64, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	p, ok := u.projects[iss.ProjectID]
	if !ok || p.WorkspaceID != iss.WorkspaceID {
		return "", 0, 0, domain.ErrNotFound
	}

	if iss.CycleID != nil {
		cyc, ok := u.cycles[*iss.CycleID]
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
	for _, existing := range u.issues {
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
	if c, ok := u.columns[iss.ColumnID]; ok {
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
	u.issues[iss.ID] = detail

	if log != nil {
		logCopy := *log
		if logCopy.Metadata == nil {
			logCopy.Metadata = make(map[string]interface{})
		}
		logCopy.Metadata["issue_key"] = key
		u.activityLogs = append(u.activityLogs, &logCopy)
	}

	return p.Key, newSeq, newPos, nil
}

func (u *UnifiedMemoryRepository) GetIssueByID(ctx context.Context, workspaceID, issueID string) (*domain.IssueDetail, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	iss, ok := u.issues[issueID]
	if !ok || iss.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	cpy := *iss
	return &cpy, nil
}

func (u *UnifiedMemoryRepository) GetIssueActivityLogs(ctx context.Context, workspaceID, issueID string) ([]*domain.ActivityLog, error) {
	u.mu.RLock()
	defer u.mu.RUnlock()

	var logs []*domain.ActivityLog
	for _, l := range u.activityLogs {
		if l.WorkspaceID == workspaceID {
			match := (l.IssueID != nil && *l.IssueID == issueID) || (l.EntityType == "issue" && l.EntityID != nil && *l.EntityID == issueID)
			if match {
				cpy := *l
				logs = append(logs, &cpy)
			}
		}
	}
	return logs, nil
}

func copyUnifiedStrPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func unifiedStrPtrEqual(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func copyUnifiedIssueDetail(src *domain.IssueDetail) *domain.IssueDetail {
	if src == nil {
		return nil
	}
	cpy := *src
	cpy.CycleID = copyUnifiedStrPtr(src.CycleID)
	cpy.Description = copyUnifiedStrPtr(src.Description)
	cpy.AssigneeID = copyUnifiedStrPtr(src.AssigneeID)
	if src.Assignee != nil {
		a := *src.Assignee
		cpy.Assignee = &a
	}
	if src.Reporter != nil {
		r := *src.Reporter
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

func (u *UnifiedMemoryRepository) MoveIssueAtomic(ctx context.Context, input issue.MoveIssueRepoInput) (*domain.MoveIssueResult, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	existing, ok := u.issues[input.IssueID]
	if !ok || existing.WorkspaceID != input.WorkspaceID {
		return nil, domain.ErrNotFound
	}

	toCol, ok := u.columns[input.TargetColumnID]
	if !ok || toCol.WorkspaceID != input.WorkspaceID || toCol.ProjectID != existing.ProjectID {
		return nil, fmt.Errorf("%w: target column does not exist in this project", domain.ErrInvalidInput)
	}

	if input.TargetColumnID != existing.ColumnID && toCol.WipLimit > 0 {
		count := 0
		for _, iss := range u.issues {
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
			CurrentIssue: copyUnifiedIssueDetail(existing),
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
	for _, iss := range u.issues {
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
		issID := existing.ID
		entID := existing.ID
		actorID := input.ActorUserID
		body := fmt.Sprintf("Moved from %s to %s", oldColName, toCol.Name)
		u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
			ID:          uuid.New().String(),
			WorkspaceID: input.WorkspaceID,
			IssueID:     &issID,
			EntityType:  "issue",
			EntityID:    &entID,
			ActorID:     &actorID,
			ActionType:  "ISSUE_MOVED",
			Body:        &body,
			Metadata: map[string]interface{}{
				"from_column_id":     oldColID,
				"from_column_name":   oldColName,
				"to_column_id":       toCol.ID,
				"to_column_name":     toCol.Name,
				"target_column_name": toCol.Name,
				"issue_key":          existing.Key,
			},
			CreatedAt: input.Now,
		})
	}

	return &domain.MoveIssueResult{
		Issue:           copyUnifiedIssueDetail(existing),
		Rebalanced:      needsRebalance,
		ColumnPositions: colPositions,
	}, nil
}

func (u *UnifiedMemoryRepository) UpdateIssueAtomic(ctx context.Context, input issue.UpdateIssueRepoInput) (*domain.IssueDetail, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	existing, ok := u.issues[input.IssueID]
	if !ok || existing.WorkspaceID != input.WorkspaceID {
		return nil, domain.ErrNotFound
	}

	if input.SetAssigneeID && input.AssigneeID != nil {
		if _, isMember := u.members[fmt.Sprintf("%s:%s", input.WorkspaceID, *input.AssigneeID)]; !isMember {
			return nil, domain.ErrInvalidAssignee
		}
	}

	if input.SetCycleID && input.CycleID != nil {
		cyc, ok := u.cycles[*input.CycleID]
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
		col, ok := u.columns[*input.ColumnID]
		if !ok || col.WorkspaceID != input.WorkspaceID || col.ProjectID != existing.ProjectID {
			return nil, fmt.Errorf("%w: target column does not exist in this project", domain.ErrInvalidInput)
		}
		if col.WipLimit > 0 {
			count := 0
			for _, iss := range u.issues {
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
		for _, iss := range u.issues {
			if iss.WorkspaceID == input.WorkspaceID && iss.ProjectID == existing.ProjectID && iss.ColumnID == col.ID && iss.Position > maxPos {
				maxPos = iss.Position
			}
		}
		newPos = maxPos + domain.InitialPositionOffset
		targetCol = col
	}

	if existing.Version != input.Version {
		return nil, &domain.ConflictError{
			CurrentIssue: copyUnifiedIssueDetail(existing),
		}
	}

	oldColID := existing.ColumnID
	oldColName := existing.ColumnName
	oldPriority := existing.Priority
	oldAssigneeID := copyUnifiedStrPtr(existing.AssigneeID)
	oldCycleID := copyUnifiedStrPtr(existing.CycleID)
	oldTitle := existing.Title
	oldDesc := copyUnifiedStrPtr(existing.Description)

	if input.Title != nil {
		existing.Title = *input.Title
	}
	if input.SetDescription {
		existing.Description = copyUnifiedStrPtr(input.Description)
	}
	if input.Priority != nil {
		existing.Priority = *input.Priority
	}
	if input.SetAssigneeID {
		existing.AssigneeID = copyUnifiedStrPtr(input.AssigneeID)
		if existing.AssigneeID == nil {
			existing.Assignee = nil
		} else if usr, ok := u.usersByID[*existing.AssigneeID]; ok {
			existing.Assignee = &domain.UserSummary{
				ID:        usr.ID,
				FullName:  usr.FullName,
				Email:     usr.Email,
				AvatarURL: copyUnifiedStrPtr(usr.AvatarURL),
			}
		}
	}
	if input.SetCycleID {
		existing.CycleID = copyUnifiedStrPtr(input.CycleID)
	}
	if targetCol != nil {
		existing.ColumnID = targetCol.ID
		existing.ColumnName = targetCol.Name
		existing.ColumnCategory = targetCol.Category
		existing.Position = newPos
	}
	existing.Version++
	existing.UpdatedAt = input.Now

	issID := existing.ID
	entID := existing.ID
	actorID := input.ActorUserID
	appendLog := func(actionType, body string, meta map[string]interface{}) {
		u.activityLogs = append(u.activityLogs, &domain.ActivityLog{
			ID:          uuid.New().String(),
			WorkspaceID: input.WorkspaceID,
			IssueID:     &issID,
			EntityType:  "issue",
			EntityID:    &entID,
			ActorID:     &actorID,
			ActionType:  actionType,
			Body:        &body,
			Metadata:    meta,
			CreatedAt:   input.Now,
		})
	}

	if existing.ColumnID != oldColID {
		appendLog("ISSUE_MOVED", fmt.Sprintf("Moved from %s to %s", oldColName, existing.ColumnName), map[string]interface{}{
			"from_column_id":     oldColID,
			"from_column_name":   oldColName,
			"to_column_id":       existing.ColumnID,
			"to_column_name":     existing.ColumnName,
			"target_column_name": existing.ColumnName,
			"issue_key":          existing.Key,
		})
	}
	if existing.Priority != oldPriority {
		appendLog("PRIORITY_CHANGED", fmt.Sprintf("Priority changed from %s to %s", oldPriority, existing.Priority), map[string]interface{}{
			"from_priority": oldPriority,
			"to_priority":   existing.Priority,
			"issue_key":     existing.Key,
		})
	}
	if !unifiedStrPtrEqual(oldAssigneeID, existing.AssigneeID) {
		var fromVal, toVal interface{}
		if oldAssigneeID != nil {
			fromVal = *oldAssigneeID
		}
		if existing.AssigneeID != nil {
			toVal = *existing.AssigneeID
		}
		appendLog("ASSIGNEE_CHANGED", "Assignee updated", map[string]interface{}{
			"from_assignee_id": fromVal,
			"to_assignee_id":   toVal,
			"issue_key":        existing.Key,
		})
	}
	if !unifiedStrPtrEqual(oldCycleID, existing.CycleID) {
		var fromVal, toVal interface{}
		if oldCycleID != nil {
			fromVal = *oldCycleID
		}
		if existing.CycleID != nil {
			toVal = *existing.CycleID
		}
		appendLog("ISSUE_CYCLE_CHANGED", "Cycle assignment updated", map[string]interface{}{
			"from_cycle_id": fromVal,
			"to_cycle_id":   toVal,
			"issue_key":     existing.Key,
		})
	}
	var updatedFields []string
	if existing.Title != oldTitle {
		updatedFields = append(updatedFields, "title")
	}
	if !unifiedStrPtrEqual(oldDesc, existing.Description) {
		updatedFields = append(updatedFields, "description")
	}
	if len(updatedFields) > 0 {
		appendLog("ISSUE_UPDATED", "Issue details updated", map[string]interface{}{
			"updated_fields": updatedFields,
			"issue_key":      existing.Key,
		})
	}

	return copyUnifiedIssueDetail(existing), nil
}

// --- Test Fixtures & Harness ---

type testSuite struct {
	e            *echo.Echo
	repo         *UnifiedMemoryRepository
	tokenManager *auth.TokenManager

	// Users
	ownerUser   *domain.User
	adminUser   *domain.User
	memberUser  *domain.User
	viewerUser  *domain.User
	otherWSUser *domain.User

	// Tokens
	ownerToken   string
	adminToken   string
	memberToken  string
	viewerToken  string
	otherWSToken string

	// Workspaces
	wsAlpha *domain.Workspace
	wsBeta  *domain.Workspace

	// Pre-seeded Project & Column in Alpha
	projAlpha *domain.Project
	colAlpha  *domain.Column

	// Pre-seeded Project in Beta
	projBeta *domain.Project
	colBeta  *domain.Column
}

func setupSlice2TestApp(t *testing.T) *testSuite {
	repo := NewUnifiedMemoryRepository()
	tokenManager := auth.NewTokenManager("test-secret-key-at-least-32-bytes-long!", 15*time.Minute)

	wsSvc := workspace.NewService(repo)
	projSvc := project.NewService(repo)
	issueSvc := issue.NewService(repo)

	wsCtrl := controllers.NewWorkspaceController(wsSvc)
	projCtrl := controllers.NewProjectController(projSvc)
	issueCtrl := controllers.NewIssueController(issueSvc)

	e := echo.New()
	e.Use(middleware.RequestID())

	api := e.Group("/api/v1")
	authMW := middleware.AuthMiddleware(tokenManager)
	routes.RegisterWorkspaceRoutes(api, authMW, wsSvc, wsCtrl, projCtrl, issueCtrl)

	now := time.Now()

	// Seed Users
	createUser := func(id, email, name string) *domain.User {
		u := &domain.User{
			ID:           id,
			Email:        email,
			PasswordHash: "hash",
			FullName:     name,
			AuthProvider: "local",
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		repo.SetUser(u)
		return u
	}

	owner := createUser("usr-owner", "owner@alpha.com", "Alpha Owner")
	admin := createUser("usr-admin", "admin@alpha.com", "Alpha Admin")
	member := createUser("usr-member", "member@alpha.com", "Alpha Member")
	viewer := createUser("usr-viewer", "viewer@alpha.com", "Alpha Viewer")
	other := createUser("usr-other", "owner@beta.com", "Beta Owner")

	ownerToken, _ := tokenManager.GenerateAccessToken(owner)
	adminToken, _ := tokenManager.GenerateAccessToken(admin)
	memberToken, _ := tokenManager.GenerateAccessToken(member)
	viewerToken, _ := tokenManager.GenerateAccessToken(viewer)
	otherToken, _ := tokenManager.GenerateAccessToken(other)

	// Workspace Alpha
	wsA, err := wsSvc.CreateWorkspace(context.Background(), owner.ID, workspace.CreateWorkspaceInput{
		Name: "Workspace Alpha",
		Slug: "alpha-corp",
	})
	require.NoError(t, err)

	// Add admin, member, viewer to Alpha
	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{
		Email: admin.Email,
		Role:  domain.RoleAdmin,
	})
	require.NoError(t, err)

	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{
		Email: member.Email,
		Role:  domain.RoleMember,
	})
	require.NoError(t, err)

	_, err = wsSvc.AddMember(context.Background(), wsA.ID, owner.ID, workspace.AddMemberInput{
		Email: viewer.Email,
		Role:  domain.RoleViewer,
	})
	require.NoError(t, err)

	// Workspace Beta (owned by other)
	wsB, err := wsSvc.CreateWorkspace(context.Background(), other.ID, workspace.CreateWorkspaceInput{
		Name: "Workspace Beta",
		Slug: "beta-corp",
	})
	require.NoError(t, err)

	// Create initial project in Alpha
	projA, err := projSvc.CreateProject(context.Background(), wsA.ID, owner.ID, project.CreateProjectInput{
		Name: "Alpha Project",
		Key:  "ALP",
	})
	require.NoError(t, err)

	colsA, err := repo.GetColumnsByProjectID(context.Background(), wsA.ID, projA.ID)
	require.NoError(t, err)
	require.NotEmpty(t, colsA)

	// Create initial project in Beta
	projB, err := projSvc.CreateProject(context.Background(), wsB.ID, other.ID, project.CreateProjectInput{
		Name: "Beta Project",
		Key:  "BET",
	})
	require.NoError(t, err)

	colsB, err := repo.GetColumnsByProjectID(context.Background(), wsB.ID, projB.ID)
	require.NoError(t, err)
	require.NotEmpty(t, colsB)

	return &testSuite{
		e:            e,
		repo:         repo,
		tokenManager: tokenManager,
		ownerUser:    owner,
		adminUser:    admin,
		memberUser:   member,
		viewerUser:   viewer,
		otherWSUser:  other,
		ownerToken:   ownerToken,
		adminToken:   adminToken,
		memberToken:  memberToken,
		viewerToken:  viewerToken,
		otherWSToken: otherToken,
		wsAlpha:      wsA,
		wsBeta:       wsB,
		projAlpha:    projA,
		colAlpha:     colsA[0], // Backlog
		projBeta:     projB,
		colBeta:      colsB[0],
	}
}

func doRequest(e *echo.Echo, method, path, token string, body interface{}) (*httptest.ResponseRecorder, middleware.ErrorEnvelope) {
	var bodyReader *bytes.Buffer
	if body != nil {
		raw, _ := json.Marshal(body)
		bodyReader = bytes.NewBuffer(raw)
	} else {
		bodyReader = bytes.NewBuffer(nil)
	}

	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	var env middleware.ErrorEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

// ============================================================================
// 1. MULTI-TENANT ISOLATION TESTS
// ============================================================================

func TestSlice2_MultiTenantIsolation_TableDriven(t *testing.T) {
	s := setupSlice2TestApp(t)

	// Pre-seed an issue in Beta
	betaIssueID := uuid.New().String()
	s.repo.issues[betaIssueID] = &domain.IssueDetail{
		ID:          betaIssueID,
		WorkspaceID: s.wsBeta.ID,
		ProjectID:   s.projBeta.ID,
		ColumnID:    s.colBeta.ID,
		Number:      1,
		Key:         "BET-1",
		Title:       "Beta Secret Task",
		Position:    1000.0,
		Version:     1,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	tests := []struct {
		name           string
		method         string
		path           string
		token          string
		body           interface{}
		expectedStatus int
		expectedCode   string
	}{
		// Cross-tenant accesses: User from Alpha trying to access Beta's routes -> 403 FORBIDDEN
		{
			name:           "Alpha Owner reading Beta workspace detail -> 403",
			method:         http.MethodGet,
			path:           "/api/v1/workspaces/beta-corp",
			token:          s.ownerToken,
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "Alpha Member listing Beta projects -> 403",
			method:         http.MethodGet,
			path:           "/api/v1/workspaces/beta-corp/projects",
			token:          s.memberToken,
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "Alpha Owner creating project in Beta -> 403",
			method:         http.MethodPost,
			path:           "/api/v1/workspaces/beta-corp/projects",
			token:          s.ownerToken,
			body:           map[string]string{"name": "Sneaky Project", "key": "SNK"},
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "Alpha Admin adding member to Beta -> 403",
			method:         http.MethodPost,
			path:           "/api/v1/workspaces/beta-corp/members",
			token:          s.adminToken,
			body:           map[string]string{"email": "stranger@test.com", "role": "member"},
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "Alpha Member viewing Beta board -> 403",
			method:         http.MethodGet,
			path:           fmt.Sprintf("/api/v1/workspaces/beta-corp/projects/%s/board", s.projBeta.ID),
			token:          s.memberToken,
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "Alpha Member creating issue in Beta project -> 403",
			method:         http.MethodPost,
			path:           fmt.Sprintf("/api/v1/workspaces/beta-corp/projects/%s/issues", s.projBeta.ID),
			token:          s.memberToken,
			body:           map[string]string{"title": "Sneaky Issue", "column_id": s.colBeta.ID},
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},
		{
			name:           "Alpha Member reading Beta issue timeline -> 403",
			method:         http.MethodGet,
			path:           fmt.Sprintf("/api/v1/workspaces/beta-corp/issues/%s", betaIssueID),
			token:          s.memberToken,
			expectedStatus: http.StatusForbidden,
			expectedCode:   "FORBIDDEN",
		},

		// Non-existent workspace slug -> 404 NOT_FOUND
		{
			name:           "Reading non-existent workspace -> 404",
			method:         http.MethodGet,
			path:           "/api/v1/workspaces/non-existent-slug",
			token:          s.ownerToken,
			expectedStatus: http.StatusNotFound,
			expectedCode:   "NOT_FOUND",
		},
		{
			name:           "Listing projects in non-existent workspace -> 404",
			method:         http.MethodGet,
			path:           "/api/v1/workspaces/non-existent-slug/projects",
			token:          s.ownerToken,
			expectedStatus: http.StatusNotFound,
			expectedCode:   "NOT_FOUND",
		},

		// Cross-tenant entity access inside Alpha route: Alpha user querying Beta resource -> 404 / 400
		{
			name:           "Alpha member requesting Beta project board inside Alpha slug -> 404",
			method:         http.MethodGet,
			path:           fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/board", s.projBeta.ID),
			token:          s.memberToken,
			expectedStatus: http.StatusNotFound,
			expectedCode:   "NOT_FOUND",
		},
		{
			name:           "Alpha member requesting Beta issue detail inside Alpha slug -> 404",
			method:         http.MethodGet,
			path:           fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", betaIssueID),
			token:          s.memberToken,
			expectedStatus: http.StatusNotFound,
			expectedCode:   "NOT_FOUND",
		},
		{
			name:   "Creating issue in Alpha project with Beta's column ID -> 400",
			method: http.MethodPost,
			path:   fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", s.projAlpha.ID),
			token:  s.memberToken,
			body: map[string]string{
				"title":     "Invalid Column Issue",
				"column_id": s.colBeta.ID, // belongs to Beta!
			},
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "INVALID_INPUT",
		},
		{
			name:   "Creating issue in Alpha assigning user from Beta (not in Alpha) -> 400",
			method: http.MethodPost,
			path:   fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", s.projAlpha.ID),
			token:  s.memberToken,
			body: map[string]string{
				"title":       "Foreign Assignee Issue",
				"column_id":   s.colAlpha.ID,
				"assignee_id": s.otherWSUser.ID, // member of Beta only
			},
			expectedStatus: http.StatusBadRequest,
			expectedCode:   "INVALID_ASSIGNEE",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, env := doRequest(s.e, tc.method, tc.path, tc.token, tc.body)
			assert.Equal(t, tc.expectedStatus, rec.Code, "Response body: %s", rec.Body.String())
			assert.Equal(t, tc.expectedCode, env.Error.Code)
			assert.NotEmpty(t, env.Error.Message)
			assert.NotEmpty(t, env.Error.RequestID)
		})
	}
}

// ============================================================================
// 2. RBAC ENFORCEMENT TESTS
// ============================================================================

func TestSlice2_RBACEnforcement_TableDriven(t *testing.T) {
	s := setupSlice2TestApp(t)

	// Roles under test: owner, admin, member, viewer
	roles := []struct {
		role  string
		token string
	}{
		{"owner", s.ownerToken},
		{"admin", s.adminToken},
		{"member", s.memberToken},
		{"viewer", s.viewerToken},
	}

	// 1. POST /api/v1/workspaces/:slug/projects (Restricted to owner and admin)
	for _, r := range roles {
		t.Run(fmt.Sprintf("CreateProject by %s", r.role), func(t *testing.T) {
			key := fmt.Sprintf("P%s", strings.ToUpper(r.role[:2]))
			body := controllers.CreateProjectRequest{
				Name: fmt.Sprintf("Project by %s", r.role),
				Key:  key,
			}
			rec, env := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/projects", r.token, body)

			if r.role == "owner" || r.role == "admin" {
				assert.Equal(t, http.StatusCreated, rec.Code, "Body: %s", rec.Body.String())
				var created domain.Project
				err := json.Unmarshal(rec.Body.Bytes(), &created)
				require.NoError(t, err)
				assert.Equal(t, key, created.Key)
			} else {
				// member and viewer MUST be rejected with 403 Forbidden
				assert.Equal(t, http.StatusForbidden, rec.Code, "Body: %s", rec.Body.String())
				assert.Equal(t, "FORBIDDEN", env.Error.Code)
				assert.Contains(t, env.Error.Message, "Insufficient permissions")
			}
		})
	}

	// 2. POST /api/v1/workspaces/:slug/members (Restricted to owner and admin)
	for _, r := range roles {
		t.Run(fmt.Sprintf("AddMember by %s", r.role), func(t *testing.T) {
			// Seed a new registered user to invite
			newEmail := fmt.Sprintf("invitee_%s@alpha.com", r.role)
			s.repo.SetUser(&domain.User{
				ID:        uuid.New().String(),
				Email:     newEmail,
				FullName:  "New Invitee",
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			})

			body := controllers.AddMemberRequest{
				Email: newEmail,
				Role:  domain.RoleMember,
			}
			rec, env := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/members", r.token, body)

			if r.role == "owner" || r.role == "admin" {
				assert.Equal(t, http.StatusCreated, rec.Code, "Body: %s", rec.Body.String())
			} else {
				// member and viewer MUST be rejected with 403 Forbidden
				assert.Equal(t, http.StatusForbidden, rec.Code, "Body: %s", rec.Body.String())
				assert.Equal(t, "FORBIDDEN", env.Error.Code)
			}
		})
	}

	// 3. POST /api/v1/workspaces/:slug/projects/:projectId/issues (Restricted to owner, admin, member; viewer forbidden)
	for _, r := range roles {
		t.Run(fmt.Sprintf("CreateIssue by %s", r.role), func(t *testing.T) {
			body := controllers.CreateIssueRequest{
				Title:    fmt.Sprintf("Task created by %s", r.role),
				ColumnID: s.colAlpha.ID,
				Priority: "medium",
			}
			path := fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", s.projAlpha.ID)
			rec, env := doRequest(s.e, http.MethodPost, path, r.token, body)

			if r.role == "owner" || r.role == "admin" || r.role == "member" {
				// owner, admin, member can create issues
				assert.Equal(t, http.StatusCreated, rec.Code, "Body: %s", rec.Body.String())
				var created domain.IssueDetail
				err := json.Unmarshal(rec.Body.Bytes(), &created)
				require.NoError(t, err)
				assert.NotEmpty(t, created.Key)
			} else {
				// viewer MUST receive 403 Forbidden
				assert.Equal(t, http.StatusForbidden, rec.Code, "Body: %s", rec.Body.String())
				assert.Equal(t, "FORBIDDEN", env.Error.Code)
			}
		})
	}

	// 4. Read operations (Accessible by ALL workspace members including viewer)
	readEndpoints := []struct {
		name   string
		method string
		path   string
	}{
		{"GetWorkspace", http.MethodGet, "/api/v1/workspaces/alpha-corp"},
		{"ListProjects", http.MethodGet, "/api/v1/workspaces/alpha-corp/projects"},
		{"GetBoard", http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/board", s.projAlpha.ID)},
	}

	for _, ep := range readEndpoints {
		for _, r := range roles {
			t.Run(fmt.Sprintf("%s by %s", ep.name, r.role), func(t *testing.T) {
				rec, _ := doRequest(s.e, ep.method, ep.path, r.token, nil)
				assert.Equal(t, http.StatusOK, rec.Code, "Body: %s", rec.Body.String())
			})
		}
	}
}

// ============================================================================
// 3. ATOMIC ISSUE SEQUENCING & PROJECT SEEDING TESTS
// ============================================================================

func TestSlice2_ProjectSeedingAndAtomicIssueSeq_HTTP(t *testing.T) {
	s := setupSlice2TestApp(t)

	// Step 1: Create a brand new project via HTTP POST
	projReq := controllers.CreateProjectRequest{
		Name: "Tracking System",
		Key:  "TRACK",
	}
	rec, _ := doRequest(s.e, http.MethodPost, "/api/v1/workspaces/alpha-corp/projects", s.ownerToken, projReq)
	require.Equal(t, http.StatusCreated, rec.Code)

	var proj domain.Project
	err := json.Unmarshal(rec.Body.Bytes(), &proj)
	require.NoError(t, err)
	assert.Equal(t, "TRACK", proj.Key)
	assert.Equal(t, 0, proj.IssueSeq)

	// Step 2: Fetch board to verify 4 seeded default columns
	recBoard, _ := doRequest(s.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/board", proj.ID), s.memberToken, nil)
	require.Equal(t, http.StatusOK, recBoard.Code)

	var board domain.BoardResponse
	err = json.Unmarshal(recBoard.Body.Bytes(), &board)
	require.NoError(t, err)
	require.Len(t, board.Columns, 4)

	colNames := []string{board.Columns[0].Name, board.Columns[1].Name, board.Columns[2].Name, board.Columns[3].Name}
	assert.Equal(t, []string{"Backlog", "Todo", "In Progress", "Done"}, colNames)

	colCategories := []string{board.Columns[0].Category, board.Columns[1].Category, board.Columns[2].Category, board.Columns[3].Category}
	assert.Equal(t, []string{"backlog", "unstarted", "started", "completed"}, colCategories)

	colPositions := []float64{board.Columns[0].Position, board.Columns[1].Position, board.Columns[2].Position, board.Columns[3].Position}
	assert.Equal(t, []float64{1000.0, 2000.0, 3000.0, 4000.0}, colPositions)

	// Step 3: Sequential Issue Creation
	todoCol := board.Columns[1] // Todo column

	iss1Req := controllers.CreateIssueRequest{
		Title:    "Sequential Task 1",
		ColumnID: todoCol.ID,
		Priority: "urgent",
	}
	rec1, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", proj.ID), s.memberToken, iss1Req)
	require.Equal(t, http.StatusCreated, rec1.Code)
	var iss1 domain.IssueDetail
	_ = json.Unmarshal(rec1.Body.Bytes(), &iss1)
	assert.Equal(t, 1, iss1.Number)
	assert.Equal(t, "TRACK-1", iss1.Key)
	assert.Equal(t, 1000.0, iss1.Position)

	iss2Req := controllers.CreateIssueRequest{
		Title:    "Sequential Task 2",
		ColumnID: todoCol.ID,
		Priority: "high",
	}
	rec2, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", proj.ID), s.memberToken, iss2Req)
	require.Equal(t, http.StatusCreated, rec2.Code)
	var iss2 domain.IssueDetail
	_ = json.Unmarshal(rec2.Body.Bytes(), &iss2)
	assert.Equal(t, 2, iss2.Number)
	assert.Equal(t, "TRACK-2", iss2.Key)
	assert.Equal(t, 2000.0, iss2.Position)

	// Step 4: Verify timeline for issue 1 contains ISSUE_CREATED
	recTimeline, _ := doRequest(s.e, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/alpha-corp/issues/%s", iss1.ID), s.viewerToken, nil)
	require.Equal(t, http.StatusOK, recTimeline.Code)
	var timeline domain.IssueWithTimeline
	_ = json.Unmarshal(recTimeline.Body.Bytes(), &timeline)
	assert.Equal(t, iss1.ID, timeline.Issue.ID)
	assert.NotEmpty(t, timeline.ActivityLogs)
	assert.Equal(t, "ISSUE_CREATED", timeline.ActivityLogs[0].ActionType)

	// Step 5: Concurrent Issue Creation (30 concurrent workers)
	const concurrentCount = 30
	var wg sync.WaitGroup
	wg.Add(concurrentCount)

	type concurrentResult struct {
		statusCode int
		issue      domain.IssueDetail
		errBody    string
	}
	results := make(chan concurrentResult, concurrentCount)

	for i := 0; i < concurrentCount; i++ {
		go func(idx int) {
			defer wg.Done()
			reqBody := controllers.CreateIssueRequest{
				Title:    fmt.Sprintf("Concurrent Task %d", idx),
				ColumnID: todoCol.ID,
			}
			recConc, _ := doRequest(s.e, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/alpha-corp/projects/%s/issues", proj.ID), s.memberToken, reqBody)

			var createdIss domain.IssueDetail
			if recConc.Code == http.StatusCreated {
				_ = json.Unmarshal(recConc.Body.Bytes(), &createdIss)
			}
			results <- concurrentResult{
				statusCode: recConc.Code,
				issue:      createdIss,
				errBody:    recConc.Body.String(),
			}
		}(i)
	}

	wg.Wait()
	close(results)

	seenNumbers := make(map[int]bool)
	seenKeys := make(map[string]bool)

	for res := range results {
		require.Equal(t, http.StatusCreated, res.statusCode, "Concurrent request failed: %s", res.errBody)
		num := res.issue.Number
		assert.False(t, seenNumbers[num], "duplicate issue number detected: %d", num)
		seenNumbers[num] = true

		key := res.issue.Key
		assert.False(t, seenKeys[key], "duplicate issue key detected: %s", key)
		seenKeys[key] = true

		// Numbers should range from 3 to 32 (since 1 and 2 were created sequentially)
		assert.GreaterOrEqual(t, num, 3)
		assert.LessOrEqual(t, num, 2+concurrentCount)
	}

	assert.Equal(t, concurrentCount, len(seenNumbers), "expected %d unique issue numbers", concurrentCount)

	// Verify project counter in repository equals 32
	updatedProj, err := s.repo.GetProjectByID(context.Background(), s.wsAlpha.ID, proj.ID)
	require.NoError(t, err)
	assert.Equal(t, 2+concurrentCount, updatedProj.IssueSeq)
}
