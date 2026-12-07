package workspace

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"traceline/internal/domain"
)

// MemberRoleCacheTTL is the short-lived TTL for cached tenant member roles.
const MemberRoleCacheTTL = 5 * time.Minute

// MemberRoleCache caches workspace member roles keyed by workspace_id and user_id.
type MemberRoleCache interface {
	GetMemberRole(ctx context.Context, workspaceID, userID string) (string, bool, error)
	SetMemberRole(ctx context.Context, workspaceID, userID, role string, ttl time.Duration) error
	DeleteMemberRole(ctx context.Context, workspaceID, userID string) error
}

// RedisRoleClient defines the minimal Redis command surface required by RedisRoleCache.
type RedisRoleClient interface {
	Get(ctx context.Context, key string) *redis.StringCmd
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	Del(ctx context.Context, keys ...string) *redis.IntCmd
}

// RedisRoleCache implements MemberRoleCache on top of Redis.
type RedisRoleCache struct {
	client RedisRoleClient
}

// NewRedisRoleCache constructs a Redis-backed MemberRoleCache.
func NewRedisRoleCache(client RedisRoleClient) *RedisRoleCache {
	return &RedisRoleCache{client: client}
}

// MemberRoleCacheKey returns the Redis key tenant:member:{workspace_id}:{user_id}.
func MemberRoleCacheKey(workspaceID, userID string) string {
	return fmt.Sprintf("tenant:member:%s:%s", workspaceID, userID)
}

func (c *RedisRoleCache) GetMemberRole(ctx context.Context, workspaceID, userID string) (string, bool, error) {
	if c == nil || c.client == nil {
		return "", false, nil
	}
	role, err := c.client.Get(ctx, MemberRoleCacheKey(workspaceID, userID)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}
		return "", false, err
	}
	if role == "" {
		return "", false, nil
	}
	return role, true, nil
}

func (c *RedisRoleCache) SetMemberRole(ctx context.Context, workspaceID, userID, role string, ttl time.Duration) error {
	if c == nil || c.client == nil {
		return nil
	}
	return c.client.Set(ctx, MemberRoleCacheKey(workspaceID, userID), role, ttl).Err()
}

func (c *RedisRoleCache) DeleteMemberRole(ctx context.Context, workspaceID, userID string) error {
	if c == nil || c.client == nil {
		return nil
	}
	return c.client.Del(ctx, MemberRoleCacheKey(workspaceID, userID)).Err()
}

// Service provides business logic for workspace and membership operations.
type Service struct {
	repo      Repository
	roleCache MemberRoleCache
}

// NewService constructs a new Workspace Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// SetRoleCache attaches an optional MemberRoleCache for tenant permission caching.
func (s *Service) SetRoleCache(cache MemberRoleCache) {
	s.roleCache = cache
}

// ResolveMemberWorkspace implements middleware.TenantResolver.
func (s *Service) ResolveMemberWorkspace(ctx context.Context, userID, slug string) (string, string, error) {
	ws, err := s.repo.GetWorkspaceBySlug(ctx, slug)
	if err != nil {
		return "", "", err
	}

	if s.roleCache != nil {
		cachedRole, hit, cacheErr := s.roleCache.GetMemberRole(ctx, ws.ID, userID)
		if cacheErr != nil {
			slog.Warn("failed to read tenant member role cache; falling back to database",
				"workspace_id", ws.ID,
				"user_id", userID,
				"error", cacheErr,
			)
		} else if hit && cachedRole != "" {
			return ws.ID, cachedRole, nil
		}
	}

	mem, err := s.repo.GetWorkspaceMember(ctx, ws.ID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", "", domain.ErrForbidden
		}
		return "", "", err
	}

	if s.roleCache != nil {
		if cacheErr := s.roleCache.SetMemberRole(ctx, ws.ID, userID, mem.Role, MemberRoleCacheTTL); cacheErr != nil {
			slog.Warn("failed to populate tenant member role cache",
				"workspace_id", ws.ID,
				"user_id", userID,
				"error", cacheErr,
			)
		}
	}

	return ws.ID, mem.Role, nil
}

// CreateWorkspaceInput contains parameters to create a new workspace.
type CreateWorkspaceInput struct {
	Name string
	Slug string
}

// CreateWorkspace provisions a new workspace, registers creator as owner, and logs the creation.
func (s *Service) CreateWorkspace(ctx context.Context, userID string, input CreateWorkspaceInput) (*domain.Workspace, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: workspace name is required", domain.ErrInvalidInput)
	}

	slug := strings.ToLower(strings.TrimSpace(input.Slug))
	if !domain.IsValidSlug(slug) {
		return nil, fmt.Errorf("%w: invalid slug format, must be lowercase alphanumeric with hyphens", domain.ErrInvalidInput)
	}

	wsID := uuid.New().String()
	now := time.Now()

	ws := &domain.Workspace{
		ID:        wsID,
		Name:      name,
		Slug:      slug,
		OwnerID:   userID,
		CreatedAt: now,
		UpdatedAt: now,
	}

	member := &domain.WorkspaceMember{
		WorkspaceID: wsID,
		UserID:      userID,
		Role:        domain.RoleOwner,
		JoinedAt:    now,
	}

	body := fmt.Sprintf("Workspace '%s' created", name)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: wsID,
		IssueID:     nil,
		EntityType:  "workspace",
		EntityID:    &wsID,
		ActorID:     &userID,
		ActionType:  "WORKSPACE_CREATED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"name": name,
			"slug": slug,
		},
		CreatedAt: now,
	}

	if err := s.repo.CreateWorkspace(ctx, ws, member, activity); err != nil {
		return nil, err
	}

	return ws, nil
}

// ListUserWorkspaces returns all workspaces the user has membership in.
func (s *Service) ListUserWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithRole, error) {
	return s.repo.ListUserWorkspaces(ctx, userID)
}

// GetWorkspaceBySlug retrieves workspace details and member list for an authorized workspace.
func (s *Service) GetWorkspaceBySlug(ctx context.Context, workspaceID, slug string) (*domain.WorkspaceDetail, error) {
	ws, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if ws.Slug != slug {
		return nil, domain.ErrNotFound
	}

	members, err := s.repo.GetWorkspaceMembers(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	return &domain.WorkspaceDetail{
		Workspace: *ws,
		Members:   members,
	}, nil
}

// AddMemberInput contains parameters to invite a user to a workspace.
type AddMemberInput struct {
	Email string
	Role  string
}

// AddMember adds an existing registered user to the workspace.
func (s *Service) AddMember(ctx context.Context, workspaceID, actorUserID string, input AddMemberInput) (*domain.MemberDetail, error) {
	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role != domain.RoleAdmin && role != domain.RoleMember && role != domain.RoleViewer {
		return nil, fmt.Errorf("%w: role must be admin, member, or viewer", domain.ErrInvalidInput)
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		return nil, fmt.Errorf("%w: email is required", domain.ErrInvalidInput)
	}

	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrUserNotFound) {
			return nil, fmt.Errorf("%w: user with email %s not found", domain.ErrUserNotFound, email)
		}
		return nil, err
	}

	now := time.Now()
	member := &domain.WorkspaceMember{
		WorkspaceID: workspaceID,
		UserID:      user.ID,
		Role:        role,
		JoinedAt:    now,
	}

	targetUserID := user.ID
	body := fmt.Sprintf("Added member %s as %s", user.Email, role)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetUserID,
		ActorID:     &actorUserID,
		ActionType:  "MEMBER_ADDED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"user_id":   user.ID,
			"email":     user.Email,
			"full_name": user.FullName,
			"role":      role,
		},
		CreatedAt: now,
	}

	if err := s.repo.AddMember(ctx, member, activity); err != nil {
		return nil, err
	}

	return &domain.MemberDetail{
		ID:        user.ID,
		FullName:  user.FullName,
		Email:     user.Email,
		AvatarURL: user.AvatarURL,
		Role:      role,
		JoinedAt:  now,
	}, nil
}

// UpdateMemberRole updates an existing workspace member's role with RBAC and last-owner safeguards.
func (s *Service) UpdateMemberRole(ctx context.Context, workspaceID, actorUserID, actorRole, targetUserID, newRole string) (*domain.MemberDetail, error) {
	role := strings.ToLower(strings.TrimSpace(newRole))
	if !domain.IsValidRole(role) {
		return nil, fmt.Errorf("%w: role must be owner, admin, member, or viewer", domain.ErrInvalidInput)
	}

	normalizedActorRole := strings.ToLower(strings.TrimSpace(actorRole))
	if normalizedActorRole != domain.RoleOwner && normalizedActorRole != domain.RoleAdmin {
		return nil, domain.ErrForbidden
	}

	target, err := s.repo.GetWorkspaceMemberDetail(ctx, workspaceID, targetUserID)
	if err != nil {
		return nil, err
	}

	if normalizedActorRole != domain.RoleOwner && (target.Role == domain.RoleOwner || role == domain.RoleOwner) {
		return nil, domain.ErrForbidden
	}

	if target.Role == domain.RoleOwner && role != domain.RoleOwner {
		ownerCount, err := s.repo.CountWorkspaceOwners(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
		if ownerCount <= 1 {
			return nil, domain.ErrLastOwnerRequired
		}
	}

	now := time.Now()
	body := fmt.Sprintf("Updated role for %s from %s to %s", target.FullName, target.Role, role)
	targetID := target.ID
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetID,
		ActorID:     &actorUserID,
		ActionType:  "MEMBER_ROLE_UPDATED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"user_id":     targetID,
			"from_role":   target.Role,
			"to_role":     role,
			"target_name": target.FullName,
		},
		CreatedAt: now,
	}

	updated, err := s.repo.UpdateMemberRole(ctx, workspaceID, targetUserID, role, activity)
	if err != nil {
		return nil, err
	}

	if s.roleCache != nil {
		if cacheErr := s.roleCache.DeleteMemberRole(ctx, workspaceID, targetUserID); cacheErr != nil {
			slog.Warn("failed to invalidate tenant member role cache after role update",
				"workspace_id", workspaceID,
				"user_id", targetUserID,
				"error", cacheErr,
			)
		}
	}

	return updated, nil
}

// RemoveMember removes a member from the workspace, unassigns their issues, and logs the action.
func (s *Service) RemoveMember(ctx context.Context, workspaceID, actorUserID, actorRole, targetUserID string) error {
	normalizedActorRole := strings.ToLower(strings.TrimSpace(actorRole))
	if normalizedActorRole != domain.RoleOwner && normalizedActorRole != domain.RoleAdmin {
		return domain.ErrForbidden
	}

	target, err := s.repo.GetWorkspaceMemberDetail(ctx, workspaceID, targetUserID)
	if err != nil {
		return err
	}

	if normalizedActorRole != domain.RoleOwner && target.Role == domain.RoleOwner {
		return domain.ErrForbidden
	}

	if target.Role == domain.RoleOwner {
		ownerCount, err := s.repo.CountWorkspaceOwners(ctx, workspaceID)
		if err != nil {
			return err
		}
		if ownerCount <= 1 {
			return domain.ErrLastOwnerRequired
		}
	}

	now := time.Now()
	body := fmt.Sprintf("Removed member %s (%s)", target.FullName, target.Email)
	targetID := target.ID
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetID,
		ActorID:     &actorUserID,
		ActionType:  "MEMBER_REMOVED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"user_id":   targetID,
			"email":     target.Email,
			"full_name": target.FullName,
			"role":      target.Role,
		},
		CreatedAt: now,
	}

	if err := s.repo.RemoveMember(ctx, workspaceID, targetUserID, activity); err != nil {
		return err
	}

	if s.roleCache != nil {
		if cacheErr := s.roleCache.DeleteMemberRole(ctx, workspaceID, targetUserID); cacheErr != nil {
			slog.Warn("failed to invalidate tenant member role cache after member removal",
				"workspace_id", workspaceID,
				"user_id", targetUserID,
				"error", cacheErr,
			)
		}
	}

	return nil
}

// CreateInvitationInput contains parameters to invite a registered user to a workspace.
type CreateInvitationInput struct {
	Email string
	Role  string
}

// CreateInvitation creates a pending workspace invitation for a registered user by email.
func (s *Service) CreateInvitation(ctx context.Context, workspaceID, actorUserID string, input CreateInvitationInput) (*domain.WorkspaceInvitation, error) {
	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role != domain.RoleAdmin && role != domain.RoleMember && role != domain.RoleViewer {
		return nil, fmt.Errorf("%w: role must be admin, member, or viewer", domain.ErrInvalidInput)
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		return nil, fmt.Errorf("%w: email is required", domain.ErrInvalidInput)
	}

	return s.repo.CreateInvitation(ctx, workspaceID, actorUserID, email, role)
}

// ListWorkspaceInvitations returns pending invitations for the given workspace.
func (s *Service) ListWorkspaceInvitations(ctx context.Context, workspaceID string) ([]*domain.WorkspaceInvitation, error) {
	invs, err := s.repo.ListWorkspaceInvitations(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if invs == nil {
		invs = []*domain.WorkspaceInvitation{}
	}
	return invs, nil
}

// CancelInvitation cancels a pending workspace invitation scoped to workspaceID.
func (s *Service) CancelInvitation(ctx context.Context, workspaceID, actorUserID, invitationID string) error {
	if strings.TrimSpace(invitationID) == "" {
		return fmt.Errorf("%w: invitation id is required", domain.ErrInvalidInput)
	}
	return s.repo.CancelInvitation(ctx, workspaceID, actorUserID, invitationID)
}

// ListUserPendingInvitations returns pending invitation notifications for the given user.
func (s *Service) ListUserPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	invs, err := s.repo.ListUserPendingInvitations(ctx, userID)
	if err != nil {
		return nil, err
	}
	if invs == nil {
		invs = []*domain.WorkspaceInvitation{}
	}
	return invs, nil
}

// AcceptInvitation accepts a pending invitation on behalf of the invited user.
func (s *Service) AcceptInvitation(ctx context.Context, userID, invitationID string) (*domain.AcceptInvitationResult, error) {
	if strings.TrimSpace(invitationID) == "" {
		return nil, fmt.Errorf("%w: invitation id is required", domain.ErrInvalidInput)
	}
	return s.repo.AcceptInvitation(ctx, userID, invitationID)
}

// DeclineInvitation declines a pending invitation on behalf of the invited user.
func (s *Service) DeclineInvitation(ctx context.Context, userID, invitationID string) error {
	if strings.TrimSpace(invitationID) == "" {
		return fmt.Errorf("%w: invitation id is required", domain.ErrInvalidInput)
	}
	return s.repo.DeclineInvitation(ctx, userID, invitationID)
}

// UpdateWorkspace updates workspace name and/or logo_url.
func (s *Service) UpdateWorkspace(ctx context.Context, workspaceID, actorUserID string, name *string, logoURL *string, clearLogo bool) (*domain.Workspace, error) {
	if name == nil && logoURL == nil && !clearLogo {
		return nil, fmt.Errorf("%w: at least one workspace field is required", domain.ErrInvalidInput)
	}

	trimmedName := ""
	if name != nil {
		trimmedName = strings.TrimSpace(*name)
		if len(trimmedName) < 2 || len(trimmedName) > 100 {
			return nil, fmt.Errorf("%w: workspace name must be between 2 and 100 characters", domain.ErrInvalidInput)
		}
	}

	var sanitizedLogo *string
	if clearLogo {
		sanitizedLogo = nil
	} else if logoURL != nil {
		trimmedLogo := strings.TrimSpace(*logoURL)
		if trimmedLogo == "" {
			clearLogo = true
		} else {
			if len(trimmedLogo) > 500 || (!strings.HasPrefix(trimmedLogo, "https://") && !strings.HasPrefix(trimmedLogo, "http://")) {
				return nil, fmt.Errorf("%w: logo_url must be a valid http(s) URL up to 500 characters", domain.ErrInvalidInput)
			}
			sanitizedLogo = &trimmedLogo
		}
	}

	wsID := workspaceID
	body := "Updated workspace settings"
	now := time.Now().UTC()
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "workspace",
		EntityID:    &wsID,
		ActorID:     &actorUserID,
		ActionType:  "WORKSPACE_UPDATED",
		Body:        &body,
		Metadata: map[string]interface{}{
			"name":       trimmedName,
			"clear_logo": clearLogo,
		},
		CreatedAt: now,
	}

	return s.repo.UpdateWorkspace(ctx, workspaceID, trimmedName, sanitizedLogo, clearLogo, activity)
}

// LeaveWorkspace removes the calling user from the workspace, blocking sole remaining owners.
func (s *Service) LeaveWorkspace(ctx context.Context, workspaceID, userID string) error {
	target, err := s.repo.GetWorkspaceMemberDetail(ctx, workspaceID, userID)
	if err != nil {
		return err
	}

	if target.Role == domain.RoleOwner {
		ownerCount, err := s.repo.CountWorkspaceOwners(ctx, workspaceID)
		if err != nil {
			return err
		}
		if ownerCount <= 1 {
			return domain.ErrLastOwnerRequired
		}
	}

	targetID := userID
	now := time.Now().UTC()
	body := fmt.Sprintf("%s left workspace", target.Email)
	activity := &domain.ActivityLog{
		ID:          uuid.New().String(),
		WorkspaceID: workspaceID,
		IssueID:     nil,
		EntityType:  "member",
		EntityID:    &targetID,
		ActorID:     &targetID,
		ActionType:  "MEMBER_LEFT",
		Body:        &body,
		Metadata: map[string]interface{}{
			"user_id":   targetID,
			"email":     target.Email,
			"full_name": target.FullName,
			"role":      target.Role,
		},
		CreatedAt: now,
	}

	if err := s.repo.RemoveMember(ctx, workspaceID, userID, activity); err != nil {
		return err
	}

	if s.roleCache != nil {
		if cacheErr := s.roleCache.DeleteMemberRole(ctx, workspaceID, userID); cacheErr != nil {
			slog.Warn("failed to invalidate tenant member role cache after member leave",
				"workspace_id", workspaceID,
				"user_id", userID,
				"error", cacheErr,
			)
		}
	}
	return nil
}

// DeleteWorkspace permanently deletes a workspace after verifying confirmSlug matches its slug.
func (s *Service) DeleteWorkspace(ctx context.Context, workspaceID, actorUserID, confirmSlug string) error {
	ws, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(confirmSlug), ws.Slug) {
		return fmt.Errorf("%w: confirmation slug does not match workspace slug", domain.ErrInvalidInput)
	}
	members, _ := s.repo.GetWorkspaceMembers(ctx, workspaceID)
	if err := s.repo.DeleteWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	if s.roleCache != nil {
		for _, m := range members {
			_ = s.roleCache.DeleteMemberRole(ctx, workspaceID, m.ID)
		}
	}
	return nil
}

// CheckAndTransferOwnershipOnUserDelete delegates sole-owner checking/transfer to workspace repository.
func (s *Service) CheckAndTransferOwnershipOnUserDelete(ctx context.Context, userID string) error {
	return s.repo.CheckAndTransferOwnershipOnUserDelete(ctx, userID)
}
