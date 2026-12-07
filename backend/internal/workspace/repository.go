package workspace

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

// Repository defines data access operations for workspaces, members, invitations, and workspace activity.
type Repository interface {
	CreateWorkspace(ctx context.Context, ws *domain.Workspace, member *domain.WorkspaceMember, log *domain.ActivityLog) error
	UpdateWorkspace(ctx context.Context, workspaceID, name string, logoURL *string, clearLogo bool, log *domain.ActivityLog) (*domain.Workspace, error)
	DeleteWorkspace(ctx context.Context, workspaceID string) error
	CheckAndTransferOwnershipOnUserDelete(ctx context.Context, userID string) error
	GetWorkspaceBySlug(ctx context.Context, slug string) (*domain.Workspace, error)
	GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error)
	ListUserWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithRole, error)
	GetWorkspaceMember(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error)
	GetWorkspaceMemberDetail(ctx context.Context, workspaceID, userID string) (*domain.MemberDetail, error)
	GetWorkspaceMembers(ctx context.Context, workspaceID string) ([]*domain.MemberDetail, error)
	AddMember(ctx context.Context, member *domain.WorkspaceMember, log *domain.ActivityLog) error
	UpdateMemberRole(ctx context.Context, workspaceID, userID, role string, log *domain.ActivityLog) (*domain.MemberDetail, error)
	RemoveMember(ctx context.Context, workspaceID, userID string, log *domain.ActivityLog) error
	CountWorkspaceOwners(ctx context.Context, workspaceID string) (int, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	CreateInvitation(ctx context.Context, workspaceID, actorUserID, email, role string) (*domain.WorkspaceInvitation, error)
	ListWorkspaceInvitations(ctx context.Context, workspaceID string) ([]*domain.WorkspaceInvitation, error)
	CancelInvitation(ctx context.Context, workspaceID, actorUserID, invitationID string) error
	ListUserPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error)
	AcceptInvitation(ctx context.Context, userID, invitationID string) (*domain.AcceptInvitationResult, error)
	DeclineInvitation(ctx context.Context, userID, invitationID string) error
}

// MemoryRepository provides a thread-safe in-memory store for workspaces.
type MemoryRepository struct {
	mu             sync.RWMutex
	workspacesByID map[string]*domain.Workspace
	workspacesSlug map[string]*domain.Workspace
	members        map[string]*domain.WorkspaceMember // key: workspaceID:userID
	invitations    map[string]*domain.WorkspaceInvitation
	usersByID      map[string]*domain.User
	usersByEmail   map[string]*domain.User
	issues         map[string]*domain.Issue
	activityLogs   []*domain.ActivityLog
}

// NewMemoryRepository constructs a new MemoryRepository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		workspacesByID: make(map[string]*domain.Workspace),
		workspacesSlug: make(map[string]*domain.Workspace),
		members:        make(map[string]*domain.WorkspaceMember),
		invitations:    make(map[string]*domain.WorkspaceInvitation),
		usersByID:      make(map[string]*domain.User),
		usersByEmail:   make(map[string]*domain.User),
		issues:         make(map[string]*domain.Issue),
		activityLogs:   make([]*domain.ActivityLog, 0),
	}
}

func (m *MemoryRepository) SetUser(user *domain.User) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *user
	m.usersByID[user.ID] = &cpy
	m.usersByEmail[strings.ToLower(strings.TrimSpace(user.Email))] = &cpy
}

// SetIssue stores an issue in memory for testing assignee unassignment on member removal.
func (m *MemoryRepository) SetIssue(issue *domain.Issue) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := *issue
	m.issues[issue.ID] = &cpy
}

// GetIssue retrieves a stored issue copy by ID.
func (m *MemoryRepository) GetIssue(issueID string) (*domain.Issue, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	iss, ok := m.issues[issueID]
	if !ok {
		return nil, false
	}
	cpy := *iss
	return &cpy, true
}

// GetActivityLogs returns a snapshot of recorded activity logs.
func (m *MemoryRepository) GetActivityLogs() []*domain.ActivityLog {
	m.mu.RLock()
	defer m.mu.RUnlock()
	logs := make([]*domain.ActivityLog, 0, len(m.activityLogs))
	for _, l := range m.activityLogs {
		cpy := *l
		logs = append(logs, &cpy)
	}
	return logs
}

func (m *MemoryRepository) CreateWorkspace(ctx context.Context, ws *domain.Workspace, member *domain.WorkspaceMember, log *domain.ActivityLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.workspacesSlug[ws.Slug]; exists {
		return domain.ErrSlugAlreadyInUse
	}

	wsCopy := *ws
	m.workspacesByID[ws.ID] = &wsCopy
	m.workspacesSlug[ws.Slug] = &wsCopy

	memKey := fmt.Sprintf("%s:%s", member.WorkspaceID, member.UserID)
	memCopy := *member
	m.members[memKey] = &memCopy

	if log != nil {
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	return nil
}

func (m *MemoryRepository) GetWorkspaceBySlug(ctx context.Context, slug string) (*domain.Workspace, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ws, ok := m.workspacesSlug[slug]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *ws
	return &cpy, nil
}

func (m *MemoryRepository) GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ws, ok := m.workspacesByID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *ws
	return &cpy, nil
}

func (m *MemoryRepository) ListUserWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithRole, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*domain.WorkspaceWithRole
	for _, mem := range m.members {
		if mem.UserID == userID {
			if ws, ok := m.workspacesByID[mem.WorkspaceID]; ok {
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

func (m *MemoryRepository) GetWorkspaceMember(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := m.members[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *mem
	return &cpy, nil
}

func (m *MemoryRepository) buildMemberDetailLocked(mem *domain.WorkspaceMember) *domain.MemberDetail {
	user, ok := m.usersByID[mem.UserID]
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

func (m *MemoryRepository) countOwnersLocked(workspaceID string) int {
	count := 0
	for _, mem := range m.members {
		if mem.WorkspaceID == workspaceID && mem.Role == domain.RoleOwner {
			count++
		}
	}
	return count
}

func (m *MemoryRepository) GetWorkspaceMemberDetail(ctx context.Context, workspaceID, userID string) (*domain.MemberDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := m.members[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return m.buildMemberDetailLocked(mem), nil
}

func (m *MemoryRepository) GetWorkspaceMembers(ctx context.Context, workspaceID string) ([]*domain.MemberDetail, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var details []*domain.MemberDetail
	for _, mem := range m.members {
		if mem.WorkspaceID == workspaceID {
			details = append(details, m.buildMemberDetailLocked(mem))
		}
	}
	return details, nil
}

func (m *MemoryRepository) AddMember(ctx context.Context, member *domain.WorkspaceMember, log *domain.ActivityLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := fmt.Sprintf("%s:%s", member.WorkspaceID, member.UserID)
	if _, exists := m.members[key]; exists {
		return domain.ErrMemberAlreadyExists
	}

	memCopy := *member
	m.members[key] = &memCopy

	if log != nil {
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	return nil
}

func (m *MemoryRepository) UpdateMemberRole(ctx context.Context, workspaceID, userID, role string, log *domain.ActivityLog) (*domain.MemberDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := m.members[key]
	if !ok {
		return nil, domain.ErrNotFound
	}

	if mem.Role == domain.RoleOwner && role != domain.RoleOwner {
		if m.countOwnersLocked(workspaceID) <= 1 {
			return nil, domain.ErrLastOwnerRequired
		}
	}

	mem.Role = role

	if log != nil {
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	return m.buildMemberDetailLocked(mem), nil
}

func (m *MemoryRepository) RemoveMember(ctx context.Context, workspaceID, userID string, log *domain.ActivityLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := fmt.Sprintf("%s:%s", workspaceID, userID)
	mem, ok := m.members[key]
	if !ok {
		return domain.ErrNotFound
	}

	if mem.Role == domain.RoleOwner {
		if m.countOwnersLocked(workspaceID) <= 1 {
			return domain.ErrLastOwnerRequired
		}
	}

	delete(m.members, key)

	now := time.Now()
	for _, iss := range m.issues {
		if iss.WorkspaceID == workspaceID && iss.AssigneeID != nil && *iss.AssigneeID == userID {
			iss.AssigneeID = nil
			iss.UpdatedAt = now
		}
	}

	if log != nil {
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	return nil
}

func (m *MemoryRepository) CountWorkspaceOwners(ctx context.Context, workspaceID string) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.countOwnersLocked(workspaceID), nil
}

func (m *MemoryRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	u, ok := m.usersByEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cpy := *u
	return &cpy, nil
}

func copyStrPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func copyTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func copyWorkspaceInvitation(inv *domain.WorkspaceInvitation) *domain.WorkspaceInvitation {
	if inv == nil {
		return nil
	}
	cpy := *inv
	cpy.InviterAvatarURL = copyStrPtr(inv.InviterAvatarURL)
	cpy.InviteeAvatarURL = copyStrPtr(inv.InviteeAvatarURL)
	cpy.RespondedAt = copyTimePtr(inv.RespondedAt)
	return &cpy
}

func (m *MemoryRepository) CreateInvitation(ctx context.Context, workspaceID, actorUserID, email, role string) (*domain.WorkspaceInvitation, error) {
	normalizedRole := strings.ToLower(strings.TrimSpace(role))
	if normalizedRole != domain.RoleAdmin && normalizedRole != domain.RoleMember && normalizedRole != domain.RoleViewer {
		return nil, fmt.Errorf("%w: role must be admin, member, or viewer", domain.ErrInvalidInput)
	}
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	if normalizedEmail == "" {
		return nil, fmt.Errorf("%w: email is required", domain.ErrInvalidInput)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	ws, ok := m.workspacesByID[workspaceID]
	if !ok {
		return nil, domain.ErrNotFound
	}

	invitee, ok := m.usersByEmail[normalizedEmail]
	if !ok {
		return nil, fmt.Errorf("%w: user with email %s not found", domain.ErrUserNotFound, normalizedEmail)
	}

	memKey := fmt.Sprintf("%s:%s", workspaceID, invitee.ID)
	if _, exists := m.members[memKey]; exists {
		return nil, domain.ErrMemberAlreadyExists
	}

	for _, existing := range m.invitations {
		if existing.WorkspaceID == workspaceID && existing.InviteeID == invitee.ID && existing.Status == domain.InvitationStatusPending {
			return nil, domain.ErrInvitationAlreadyPending
		}
	}

	inviterName := "Unknown User"
	inviterEmail := ""
	var inviterAvatar *string
	if inviter, ok := m.usersByID[actorUserID]; ok {
		inviterName = inviter.FullName
		inviterEmail = inviter.Email
		inviterAvatar = copyStrPtr(inviter.AvatarURL)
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
		InviteeAvatarURL: copyStrPtr(invitee.AvatarURL),
		Role:             normalizedRole,
		Status:           domain.InvitationStatusPending,
		CreatedAt:        now,
	}
	m.invitations[inv.ID] = inv

	targetUserID := invitee.ID
	body := fmt.Sprintf("Invited %s as %s", invitee.Email, normalizedRole)
	m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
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

	return copyWorkspaceInvitation(inv), nil
}

func (m *MemoryRepository) ListWorkspaceInvitations(ctx context.Context, workspaceID string) ([]*domain.WorkspaceInvitation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	results := []*domain.WorkspaceInvitation{}
	for _, inv := range m.invitations {
		if inv.WorkspaceID == workspaceID && inv.Status == domain.InvitationStatusPending {
			results = append(results, copyWorkspaceInvitation(inv))
		}
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

func (m *MemoryRepository) CancelInvitation(ctx context.Context, workspaceID, actorUserID, invitationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	inv, ok := m.invitations[invitationID]
	if !ok || inv.WorkspaceID != workspaceID || inv.Status != domain.InvitationStatusPending {
		return domain.ErrNotFound
	}

	inv.Status = domain.InvitationStatusCanceled

	now := time.Now()
	targetUserID := inv.InviteeID
	body := fmt.Sprintf("Canceled invitation for %s", inv.InviteeEmail)
	m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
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

func (m *MemoryRepository) ListUserPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	results := []*domain.WorkspaceInvitation{}
	for _, inv := range m.invitations {
		if inv.InviteeID == userID && inv.Status == domain.InvitationStatusPending {
			results = append(results, copyWorkspaceInvitation(inv))
		}
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

func (m *MemoryRepository) AcceptInvitation(ctx context.Context, userID, invitationID string) (*domain.AcceptInvitationResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	inv, ok := m.invitations[invitationID]
	if !ok || inv.InviteeID != userID {
		return nil, domain.ErrNotFound
	}
	if inv.Status != domain.InvitationStatusPending {
		return nil, fmt.Errorf("%w: invitation is no longer pending", domain.ErrInvalidInput)
	}

	ws, ok := m.workspacesByID[inv.WorkspaceID]
	if !ok {
		return nil, domain.ErrNotFound
	}

	now := time.Now()
	inv.Status = domain.InvitationStatusAccepted
	inv.RespondedAt = &now

	memKey := fmt.Sprintf("%s:%s", inv.WorkspaceID, userID)
	mem, exists := m.members[memKey]
	if !exists {
		mem = &domain.WorkspaceMember{
			WorkspaceID: inv.WorkspaceID,
			UserID:      userID,
			Role:        inv.Role,
			JoinedAt:    now,
		}
		m.members[memKey] = mem
	}

	detail := m.buildMemberDetailLocked(mem)
	targetUserID := userID
	body := fmt.Sprintf("Accepted invitation and joined as %s", mem.Role)
	m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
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
			LogoURL:   copyStrPtr(ws.LogoURL),
			Role:      mem.Role,
			CreatedAt: ws.CreatedAt,
			UpdatedAt: ws.UpdatedAt,
		},
		Member: detail,
	}, nil
}

func (m *MemoryRepository) DeclineInvitation(ctx context.Context, userID, invitationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	inv, ok := m.invitations[invitationID]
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
	m.activityLogs = append(m.activityLogs, &domain.ActivityLog{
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

func (m *MemoryRepository) UpdateWorkspace(ctx context.Context, workspaceID, name string, logoURL *string, clearLogo bool, log *domain.ActivityLog) (*domain.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ws, ok := m.workspacesByID[workspaceID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if name != "" {
		ws.Name = name
	}
	if clearLogo {
		ws.LogoURL = nil
	} else if logoURL != nil {
		ws.LogoURL = copyStrPtr(logoURL)
	}
	ws.UpdatedAt = time.Now()

	if log != nil {
		logCopy := *log
		m.activityLogs = append(m.activityLogs, &logCopy)
	}

	cpy := *ws
	cpy.LogoURL = copyStrPtr(ws.LogoURL)
	return &cpy, nil
}

func (m *MemoryRepository) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	ws, ok := m.workspacesByID[workspaceID]
	if !ok {
		return domain.ErrNotFound
	}
	delete(m.workspacesByID, workspaceID)
	delete(m.workspacesSlug, ws.Slug)

	for k := range m.members {
		if strings.HasPrefix(k, workspaceID+":") {
			delete(m.members, k)
		}
	}
	for id, inv := range m.invitations {
		if inv.WorkspaceID == workspaceID {
			delete(m.invitations, id)
		}
	}
	for id, iss := range m.issues {
		if iss.WorkspaceID == workspaceID {
			delete(m.issues, id)
		}
	}
	filteredLogs := m.activityLogs[:0]
	for _, l := range m.activityLogs {
		if l.WorkspaceID != workspaceID {
			filteredLogs = append(filteredLogs, l)
		}
	}
	m.activityLogs = filteredLogs
	return nil
}

func (m *MemoryRepository) CheckAndTransferOwnershipOnUserDelete(ctx context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	type transfer struct {
		ws          *domain.Workspace
		nextOwnerID string
	}
	var transfers []transfer
	for _, ws := range m.workspacesByID {
		memKey := fmt.Sprintf("%s:%s", ws.ID, userID)
		mem := m.members[memKey]
		isOwner := ws.OwnerID == userID || (mem != nil && mem.Role == domain.RoleOwner)
		if !isOwner {
			continue
		}
		var earliest *domain.WorkspaceMember
		otherOwners := 0
		for _, candidate := range m.members {
			if candidate.WorkspaceID == ws.ID && candidate.UserID != userID && candidate.Role == domain.RoleOwner {
				otherOwners++
				if earliest == nil || candidate.JoinedAt.Before(earliest.JoinedAt) {
					earliest = candidate
				}
			}
		}
		if otherOwners == 0 || earliest == nil {
			return domain.ErrSoleWorkspaceOwner
		}
		transfers = append(transfers, transfer{ws: ws, nextOwnerID: earliest.UserID})
	}

	now := time.Now()
	for _, t := range transfers {
		if t.ws.OwnerID == userID {
			t.ws.OwnerID = t.nextOwnerID
			t.ws.UpdatedAt = now
		}
	}
	for k, mem := range m.members {
		if mem.UserID == userID {
			delete(m.members, k)
		}
	}
	for _, iss := range m.issues {
		if iss.AssigneeID != nil && *iss.AssigneeID == userID {
			iss.AssigneeID = nil
			iss.UpdatedAt = now
		}
	}
	return nil
}

// PostgresRepository handles PostgreSQL operations via pgxpool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a new PostgresRepository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func insertActivityLogTx(ctx context.Context, tx pgx.Tx, log *domain.ActivityLog) error {
	if log == nil {
		return nil
	}
	metaJSON, err := json.Marshal(log.Metadata)
	if err != nil {
		metaJSON = []byte("{}")
	}
	logQuery := `
		INSERT INTO activity_logs (id, workspace_id, issue_id, entity_type, entity_id, actor_id, action_type, body, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	if _, err = tx.Exec(ctx, logQuery, log.ID, log.WorkspaceID, log.IssueID, log.EntityType, log.EntityID, log.ActorID, log.ActionType, log.Body, metaJSON, log.CreatedAt); err != nil {
		return fmt.Errorf("insert activity log: %w", err)
	}
	return nil
}

func countOwnersForUpdateTx(ctx context.Context, tx pgx.Tx, workspaceID string) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id
		FROM workspace_members
		WHERE workspace_id = $1 AND role = 'owner'
		FOR UPDATE
	`, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("lock workspace owners: %w", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return 0, fmt.Errorf("scan workspace owner: %w", err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate workspace owners: %w", err)
	}
	return count, nil
}

func (r *PostgresRepository) CreateWorkspace(ctx context.Context, ws *domain.Workspace, member *domain.WorkspaceMember, log *domain.ActivityLog) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	wsQuery := `
		INSERT INTO workspaces (id, name, slug, owner_id, logo_url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err = tx.Exec(ctx, wsQuery, ws.ID, ws.Name, ws.Slug, ws.OwnerID, ws.LogoURL, ws.CreatedAt, ws.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrSlugAlreadyInUse
		}
		return fmt.Errorf("insert workspace: %w", err)
	}

	memQuery := `
		INSERT INTO workspace_members (workspace_id, user_id, role, joined_at)
		VALUES ($1, $2, $3, $4)
	`
	_, err = tx.Exec(ctx, memQuery, member.WorkspaceID, member.UserID, member.Role, member.JoinedAt)
	if err != nil {
		return fmt.Errorf("insert workspace_member: %w", err)
	}

	if err := insertActivityLogTx(ctx, tx, log); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) GetWorkspaceBySlug(ctx context.Context, slug string) (*domain.Workspace, error) {
	query := `
		SELECT id, name, slug, owner_id, logo_url, created_at, updated_at
		FROM workspaces
		WHERE slug = $1
	`
	var ws domain.Workspace
	err := r.pool.QueryRow(ctx, query, slug).Scan(
		&ws.ID, &ws.Name, &ws.Slug, &ws.OwnerID, &ws.LogoURL, &ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query workspace by slug: %w", err)
	}
	return &ws, nil
}

func (r *PostgresRepository) GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error) {
	query := `
		SELECT id, name, slug, owner_id, logo_url, created_at, updated_at
		FROM workspaces
		WHERE id = $1
	`
	var ws domain.Workspace
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&ws.ID, &ws.Name, &ws.Slug, &ws.OwnerID, &ws.LogoURL, &ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query workspace by id: %w", err)
	}
	return &ws, nil
}

func (r *PostgresRepository) ListUserWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithRole, error) {
	query := `
		SELECT w.id, w.name, w.slug, w.owner_id, w.logo_url, wm.role, w.created_at, w.updated_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON w.id = wm.workspace_id
		WHERE wm.user_id = $1
		ORDER BY w.name ASC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query user workspaces: %w", err)
	}
	defer rows.Close()

	var results []*domain.WorkspaceWithRole
	for rows.Next() {
		var w domain.WorkspaceWithRole
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &w.OwnerID, &w.LogoURL, &w.Role, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user workspace: %w", err)
		}
		results = append(results, &w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user workspaces: %w", err)
	}
	if results == nil {
		results = []*domain.WorkspaceWithRole{}
	}
	return results, nil
}

func (r *PostgresRepository) GetWorkspaceMember(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	query := `
		SELECT workspace_id, user_id, role, joined_at
		FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
	`
	var mem domain.WorkspaceMember
	err := r.pool.QueryRow(ctx, query, workspaceID, userID).Scan(&mem.WorkspaceID, &mem.UserID, &mem.Role, &mem.JoinedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query workspace member: %w", err)
	}
	return &mem, nil
}

func (r *PostgresRepository) GetWorkspaceMemberDetail(ctx context.Context, workspaceID, userID string) (*domain.MemberDetail, error) {
	query := `
		SELECT u.id, u.full_name, u.email, u.avatar_url, wm.role, wm.joined_at
		FROM workspace_members wm
		INNER JOIN users u ON wm.user_id = u.id
		WHERE wm.workspace_id = $1 AND wm.user_id = $2
	`
	var m domain.MemberDetail
	err := r.pool.QueryRow(ctx, query, workspaceID, userID).Scan(&m.ID, &m.FullName, &m.Email, &m.AvatarURL, &m.Role, &m.JoinedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query workspace member detail: %w", err)
	}
	return &m, nil
}

func (r *PostgresRepository) GetWorkspaceMembers(ctx context.Context, workspaceID string) ([]*domain.MemberDetail, error) {
	query := `
		SELECT u.id, u.full_name, u.email, u.avatar_url, wm.role, wm.joined_at
		FROM workspace_members wm
		INNER JOIN users u ON wm.user_id = u.id
		WHERE wm.workspace_id = $1
		ORDER BY wm.joined_at ASC
	`
	rows, err := r.pool.Query(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("query workspace members: %w", err)
	}
	defer rows.Close()

	var members []*domain.MemberDetail
	for rows.Next() {
		var m domain.MemberDetail
		if err := rows.Scan(&m.ID, &m.FullName, &m.Email, &m.AvatarURL, &m.Role, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan member detail: %w", err)
		}
		members = append(members, &m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}
	if members == nil {
		members = []*domain.MemberDetail{}
	}
	return members, nil
}

func (r *PostgresRepository) AddMember(ctx context.Context, member *domain.WorkspaceMember, log *domain.ActivityLog) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
		INSERT INTO workspace_members (workspace_id, user_id, role, joined_at)
		VALUES ($1, $2, $3, $4)
	`
	_, err = tx.Exec(ctx, query, member.WorkspaceID, member.UserID, member.Role, member.JoinedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrMemberAlreadyExists
		}
		return fmt.Errorf("insert member: %w", err)
	}

	if err := insertActivityLogTx(ctx, tx, log); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) UpdateMemberRole(ctx context.Context, workspaceID, userID, role string, log *domain.ActivityLog) (*domain.MemberDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentRole string
	err = tx.QueryRow(ctx, `
		SELECT role
		FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
		FOR UPDATE
	`, workspaceID, userID).Scan(&currentRole)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock workspace member: %w", err)
	}

	if currentRole == domain.RoleOwner && role != domain.RoleOwner {
		ownerCount, err := countOwnersForUpdateTx(ctx, tx, workspaceID)
		if err != nil {
			return nil, err
		}
		if ownerCount <= 1 {
			return nil, domain.ErrLastOwnerRequired
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workspace_members
		SET role = $3
		WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, userID, role); err != nil {
		return nil, fmt.Errorf("update member role: %w", err)
	}

	var detail domain.MemberDetail
	err = tx.QueryRow(ctx, `
		SELECT u.id, u.full_name, u.email, u.avatar_url, wm.role, wm.joined_at
		FROM workspace_members wm
		INNER JOIN users u ON wm.user_id = u.id
		WHERE wm.workspace_id = $1 AND wm.user_id = $2
	`, workspaceID, userID).Scan(&detail.ID, &detail.FullName, &detail.Email, &detail.AvatarURL, &detail.Role, &detail.JoinedAt)
	if err != nil {
		return nil, fmt.Errorf("query updated member detail: %w", err)
	}

	if err := insertActivityLogTx(ctx, tx, log); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (r *PostgresRepository) RemoveMember(ctx context.Context, workspaceID, userID string, log *domain.ActivityLog) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentRole string
	err = tx.QueryRow(ctx, `
		SELECT role
		FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
		FOR UPDATE
	`, workspaceID, userID).Scan(&currentRole)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("lock workspace member: %w", err)
	}

	if currentRole == domain.RoleOwner {
		ownerCount, err := countOwnersForUpdateTx(ctx, tx, workspaceID)
		if err != nil {
			return err
		}
		if ownerCount <= 1 {
			return domain.ErrLastOwnerRequired
		}
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, userID)
	if err != nil {
		return fmt.Errorf("delete workspace member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}

	if _, err := tx.Exec(ctx, `
		UPDATE issues
		SET assignee_id = NULL, updated_at = NOW()
		WHERE workspace_id = $1 AND assignee_id = $2
	`, workspaceID, userID); err != nil {
		return fmt.Errorf("unassign member issues: %w", err)
	}

	if err := insertActivityLogTx(ctx, tx, log); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) CountWorkspaceOwners(ctx context.Context, workspaceID string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM workspace_members
		WHERE workspace_id = $1 AND role = 'owner'
	`, workspaceID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count workspace owners: %w", err)
	}
	return count, nil
}

func (r *PostgresRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT id, email, password_hash, full_name, avatar_url, auth_provider, oauth_id, created_at, updated_at
		FROM users
		WHERE LOWER(TRIM(email)) = LOWER(TRIM($1))
	`
	var user domain.User
	err := r.pool.QueryRow(ctx, query, email).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.FullName, &user.AvatarURL,
		&user.AuthProvider, &user.OAuthID, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query user by email: %w", err)
	}
	return &user, nil
}

func isInvalidUUIDErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

const invitationSelectCols = `
	SELECT wi.id, wi.workspace_id, w.name, w.slug,
	       wi.inviter_id, inviter.full_name, inviter.email, inviter.avatar_url,
	       wi.invitee_id, invitee.full_name, invitee.email, invitee.avatar_url,
	       wi.role, wi.status, wi.created_at, wi.responded_at
	FROM workspace_invitations wi
	INNER JOIN workspaces w ON wi.workspace_id = w.id
	INNER JOIN users inviter ON wi.inviter_id = inviter.id
	INNER JOIN users invitee ON wi.invitee_id = invitee.id
`

func scanInvitations(rows pgx.Rows) ([]*domain.WorkspaceInvitation, error) {
	results := []*domain.WorkspaceInvitation{}
	for rows.Next() {
		var inv domain.WorkspaceInvitation
		if err := rows.Scan(
			&inv.ID, &inv.WorkspaceID, &inv.WorkspaceName, &inv.WorkspaceSlug,
			&inv.InviterID, &inv.InviterName, &inv.InviterEmail, &inv.InviterAvatarURL,
			&inv.InviteeID, &inv.InviteeName, &inv.InviteeEmail, &inv.InviteeAvatarURL,
			&inv.Role, &inv.Status, &inv.CreatedAt, &inv.RespondedAt,
		); err != nil {
			return nil, fmt.Errorf("scan workspace invitation: %w", err)
		}
		results = append(results, &inv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspace invitations: %w", err)
	}
	return results, nil
}

func (r *PostgresRepository) CreateInvitation(ctx context.Context, workspaceID, actorUserID, email, role string) (*domain.WorkspaceInvitation, error) {
	normalizedRole := strings.ToLower(strings.TrimSpace(role))
	if normalizedRole != domain.RoleAdmin && normalizedRole != domain.RoleMember && normalizedRole != domain.RoleViewer {
		return nil, fmt.Errorf("%w: role must be admin, member, or viewer", domain.ErrInvalidInput)
	}
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	if normalizedEmail == "" {
		return nil, fmt.Errorf("%w: email is required", domain.ErrInvalidInput)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var wsName, wsSlug string
	if err := tx.QueryRow(ctx, `SELECT name, slug FROM workspaces WHERE id = $1`, workspaceID).Scan(&wsName, &wsSlug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDErr(err) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("query workspace: %w", err)
	}

	var invitee domain.User
	err = tx.QueryRow(ctx, `
		SELECT id, full_name, email, avatar_url
		FROM users
		WHERE LOWER(TRIM(email)) = LOWER(TRIM($1))
	`, normalizedEmail).Scan(&invitee.ID, &invitee.FullName, &invitee.Email, &invitee.AvatarURL)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: user with email %s not found", domain.ErrUserNotFound, normalizedEmail)
		}
		return nil, fmt.Errorf("query invitee user: %w", err)
	}

	var existingMember int
	err = tx.QueryRow(ctx, `
		SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, invitee.ID).Scan(&existingMember)
	if err == nil {
		return nil, domain.ErrMemberAlreadyExists
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check existing member: %w", err)
	}

	invID := uuid.New().String()
	now := time.Now()
	_, err = tx.Exec(ctx, `
		INSERT INTO workspace_invitations (id, workspace_id, inviter_id, invitee_id, role, status, created_at)
		VALUES ($1, $2, $3, $4, $5, 'pending', $6)
	`, invID, workspaceID, actorUserID, invitee.ID, normalizedRole, now)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrInvitationAlreadyPending
		}
		return nil, fmt.Errorf("insert workspace invitation: %w", err)
	}

	var inviterName, inviterEmail string
	var inviterAvatar *string
	if err := tx.QueryRow(ctx, `
		SELECT full_name, email, avatar_url FROM users WHERE id = $1
	`, actorUserID).Scan(&inviterName, &inviterEmail, &inviterAvatar); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("query inviter user: %w", err)
	}

	targetUserID := invitee.ID
	body := fmt.Sprintf("Invited %s as %s", invitee.Email, normalizedRole)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &actorUserID,
		ActionType:  "MEMBER_INVITED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": invID,
			"user_id":       invitee.ID,
			"email":         invitee.Email,
			"full_name":     invitee.FullName,
			"role":          normalizedRole,
		},
		CreatedAt: now,
	}
	if err := insertActivityLogTx(ctx, tx, activity); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &domain.WorkspaceInvitation{
		ID:               invID,
		WorkspaceID:      workspaceID,
		WorkspaceName:    wsName,
		WorkspaceSlug:    wsSlug,
		InviterID:        actorUserID,
		InviterName:      inviterName,
		InviterEmail:     inviterEmail,
		InviterAvatarURL: inviterAvatar,
		InviteeID:        invitee.ID,
		InviteeName:      invitee.FullName,
		InviteeEmail:     invitee.Email,
		InviteeAvatarURL: invitee.AvatarURL,
		Role:             normalizedRole,
		Status:           domain.InvitationStatusPending,
		CreatedAt:        now,
	}, nil
}

func (r *PostgresRepository) ListWorkspaceInvitations(ctx context.Context, workspaceID string) ([]*domain.WorkspaceInvitation, error) {
	rows, err := r.pool.Query(ctx, invitationSelectCols+`
		WHERE wi.workspace_id = $1 AND wi.status = 'pending'
		ORDER BY wi.created_at DESC
	`, workspaceID)
	if err != nil {
		if isInvalidUUIDErr(err) {
			return []*domain.WorkspaceInvitation{}, nil
		}
		return nil, fmt.Errorf("query workspace invitations: %w", err)
	}
	defer rows.Close()
	return scanInvitations(rows)
}

func (r *PostgresRepository) CancelInvitation(ctx context.Context, workspaceID, actorUserID, invitationID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var inviteeID, role string
	err = tx.QueryRow(ctx, `
		UPDATE workspace_invitations
		SET status = 'canceled'
		WHERE id = $1 AND workspace_id = $2 AND status = 'pending'
		RETURNING invitee_id, role
	`, invitationID, workspaceID).Scan(&inviteeID, &role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDErr(err) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("cancel workspace invitation: %w", err)
	}

	var inviteeEmail, inviteeFullName string
	_ = tx.QueryRow(ctx, `SELECT email, full_name FROM users WHERE id = $1`, inviteeID).Scan(&inviteeEmail, &inviteeFullName)

	body := fmt.Sprintf("Canceled invitation for %s", inviteeEmail)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &inviteeID,
		ActorID:     &actorUserID,
		ActionType:  "INVITATION_CANCELED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": invitationID,
			"user_id":       inviteeID,
			"email":         inviteeEmail,
			"full_name":     inviteeFullName,
			"role":          role,
		},
		CreatedAt: time.Now(),
	}
	if err := insertActivityLogTx(ctx, tx, activity); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListUserPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	rows, err := r.pool.Query(ctx, invitationSelectCols+`
		WHERE wi.invitee_id = $1 AND wi.status = 'pending'
		ORDER BY wi.created_at DESC
	`, userID)
	if err != nil {
		if isInvalidUUIDErr(err) {
			return []*domain.WorkspaceInvitation{}, nil
		}
		return nil, fmt.Errorf("query user pending invitations: %w", err)
	}
	defer rows.Close()
	return scanInvitations(rows)
}

func (r *PostgresRepository) AcceptInvitation(ctx context.Context, userID, invitationID string) (*domain.AcceptInvitationResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var workspaceID, role string
	var respondedAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE workspace_invitations
		SET status = 'accepted', responded_at = NOW()
		WHERE id = $1 AND invitee_id = $2 AND status = 'pending'
		RETURNING workspace_id, role, responded_at
	`, invitationID, userID).Scan(&workspaceID, &role, &respondedAt)
	if err != nil {
		if isInvalidUUIDErr(err) {
			return nil, domain.ErrNotFound
		}
		if errors.Is(err, pgx.ErrNoRows) {
			var existingStatus string
			checkErr := tx.QueryRow(ctx, `
				SELECT status FROM workspace_invitations WHERE id = $1 AND invitee_id = $2
			`, invitationID, userID).Scan(&existingStatus)
			if checkErr == nil {
				return nil, fmt.Errorf("%w: invitation is no longer pending", domain.ErrInvalidInput)
			}
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("accept workspace invitation: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role, joined_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (workspace_id, user_id) DO NOTHING
	`, workspaceID, userID, role, respondedAt); err != nil {
		return nil, fmt.Errorf("insert workspace member from invitation: %w", err)
	}

	var ws domain.WorkspaceWithRole
	err = tx.QueryRow(ctx, `
		SELECT w.id, w.name, w.slug, w.owner_id, w.logo_url, wm.role, w.created_at, w.updated_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON w.id = wm.workspace_id
		WHERE w.id = $1 AND wm.user_id = $2
	`, workspaceID, userID).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.OwnerID, &ws.LogoURL, &ws.Role, &ws.CreatedAt, &ws.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("query accepted workspace: %w", err)
	}

	var member domain.MemberDetail
	err = tx.QueryRow(ctx, `
		SELECT u.id, u.full_name, u.email, u.avatar_url, wm.role, wm.joined_at
		FROM workspace_members wm
		INNER JOIN users u ON wm.user_id = u.id
		WHERE wm.workspace_id = $1 AND wm.user_id = $2
	`, workspaceID, userID).Scan(&member.ID, &member.FullName, &member.Email, &member.AvatarURL, &member.Role, &member.JoinedAt)
	if err != nil {
		return nil, fmt.Errorf("query accepted member detail: %w", err)
	}

	targetUserID := userID
	body := fmt.Sprintf("Accepted invitation and joined as %s", member.Role)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &userID,
		ActionType:  "MEMBER_ADDED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": invitationID,
			"user_id":       userID,
			"email":         member.Email,
			"full_name":     member.FullName,
			"role":          member.Role,
		},
		CreatedAt: respondedAt,
	}
	if err := insertActivityLogTx(ctx, tx, activity); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &domain.AcceptInvitationResult{
		Workspace: &ws,
		Member:    &member,
	}, nil
}

func (r *PostgresRepository) DeclineInvitation(ctx context.Context, userID, invitationID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var workspaceID, role string
	var respondedAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE workspace_invitations
		SET status = 'declined', responded_at = NOW()
		WHERE id = $1 AND invitee_id = $2 AND status = 'pending'
		RETURNING workspace_id, role, responded_at
	`, invitationID, userID).Scan(&workspaceID, &role, &respondedAt)
	if err != nil {
		if isInvalidUUIDErr(err) {
			return domain.ErrNotFound
		}
		if errors.Is(err, pgx.ErrNoRows) {
			var existingStatus string
			checkErr := tx.QueryRow(ctx, `
				SELECT status FROM workspace_invitations WHERE id = $1 AND invitee_id = $2
			`, invitationID, userID).Scan(&existingStatus)
			if checkErr == nil {
				return fmt.Errorf("%w: invitation is no longer pending", domain.ErrInvalidInput)
			}
			return domain.ErrNotFound
		}
		return fmt.Errorf("decline workspace invitation: %w", err)
	}

	var userEmail, userFullName string
	_ = tx.QueryRow(ctx, `SELECT email, full_name FROM users WHERE id = $1`, userID).Scan(&userEmail, &userFullName)

	targetUserID := userID
	body := fmt.Sprintf("%s declined workspace invitation", userEmail)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &userID,
		ActionType:  "INVITATION_DECLINED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"invitation_id": invitationID,
			"user_id":       userID,
			"email":         userEmail,
			"full_name":     userFullName,
			"role":          role,
		},
		CreatedAt: respondedAt,
	}
	if err := insertActivityLogTx(ctx, tx, activity); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) UpdateWorkspace(ctx context.Context, workspaceID, name string, logoURL *string, clearLogo bool, log *domain.ActivityLog) (*domain.Workspace, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current domain.Workspace
	err = tx.QueryRow(ctx, `
		SELECT id, name, slug, owner_id, logo_url, created_at, updated_at
		FROM workspaces
		WHERE id = $1
		FOR UPDATE
	`, workspaceID).Scan(&current.ID, &current.Name, &current.Slug, &current.OwnerID, &current.LogoURL, &current.CreatedAt, &current.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock workspace: %w", err)
	}

	nextName := current.Name
	if name != "" {
		nextName = name
	}
	nextLogo := current.LogoURL
	if clearLogo {
		nextLogo = nil
	} else if logoURL != nil {
		nextLogo = logoURL
	}

	var updated domain.Workspace
	err = tx.QueryRow(ctx, `
		UPDATE workspaces
		SET name = $1, logo_url = $2, updated_at = NOW()
		WHERE id = $3
		RETURNING id, name, slug, owner_id, logo_url, created_at, updated_at
	`, nextName, nextLogo, workspaceID).Scan(
		&updated.ID, &updated.Name, &updated.Slug, &updated.OwnerID, &updated.LogoURL, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update workspace: %w", err)
	}

	if err := insertActivityLogTx(ctx, tx, log); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *PostgresRepository) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM issues WHERE workspace_id = $1`, workspaceID); err != nil {
		return fmt.Errorf("delete workspace issues: %w", err)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, workspaceID)
	if err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) CheckAndTransferOwnershipOnUserDelete(ctx context.Context, userID string) error {
	return nil
}
