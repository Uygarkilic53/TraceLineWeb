package workspace_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"traceline/internal/domain"
	"traceline/internal/workspace"
)

func setupWorkspaceWithUsers(t *testing.T) (*workspace.MemoryRepository, *workspace.Service, *domain.Workspace, map[string]*domain.User) {
	t.Helper()
	repo := workspace.NewMemoryRepository()
	svc := workspace.NewService(repo)
	ctx := context.Background()

	users := map[string]*domain.User{
		"owner1": {
			ID:       "user-owner-1",
			Email:    "owner1@acme.com",
			FullName: "Owner One",
		},
		"owner2": {
			ID:       "user-owner-2",
			Email:    "owner2@acme.com",
			FullName: "Owner Two",
		},
		"admin": {
			ID:       "user-admin-1",
			Email:    "admin@acme.com",
			FullName: "Admin User",
		},
		"member": {
			ID:       "user-member-1",
			Email:    "member@acme.com",
			FullName: "Member User",
		},
		"viewer": {
			ID:       "user-viewer-1",
			Email:    "viewer@acme.com",
			FullName: "Viewer User",
		},
		"outsider": {
			ID:       "user-outsider-1",
			Email:    "outsider@acme.com",
			FullName: "Outsider User",
		},
	}

	for _, u := range users {
		repo.SetUser(u)
	}

	ws, err := svc.CreateWorkspace(ctx, users["owner1"].ID, workspace.CreateWorkspaceInput{
		Name: "Acme Corp",
		Slug: "acme-corp",
	})
	require.NoError(t, err)

	return repo, svc, ws, users
}

func TestService_AddMember(t *testing.T) {
	ctx := context.Background()

	t.Run("adding existing user succeeds and logs MEMBER_ADDED with member metadata", func(t *testing.T) {
		repo, svc, ws, users := setupWorkspaceWithUsers(t)

		detail, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
			Email: "  MEMBER@ACME.COM ",
			Role:  domain.RoleMember,
		})
		require.NoError(t, err)
		require.NotNil(t, detail)
		assert.Equal(t, users["member"].ID, detail.ID)
		assert.Equal(t, users["member"].FullName, detail.FullName)
		assert.Equal(t, users["member"].Email, detail.Email)
		assert.Equal(t, domain.RoleMember, detail.Role)

		// Verify MemberDetail JSON includes both id and user_id/userId
		raw, err := json.Marshal(detail)
		require.NoError(t, err)
		var decoded map[string]interface{}
		require.NoError(t, json.Unmarshal(raw, &decoded))
		assert.Equal(t, users["member"].ID, decoded["id"])
		assert.Equal(t, users["member"].ID, decoded["user_id"])
		assert.Equal(t, users["member"].ID, decoded["userId"])

		logs := repo.GetActivityLogs()
		var addedLog *domain.ActivityLog
		for _, l := range logs {
			if l.ActionType == "MEMBER_ADDED" {
				addedLog = l
			}
		}
		require.NotNil(t, addedLog)
		assert.Equal(t, "member", addedLog.EntityType)
		require.NotNil(t, addedLog.EntityID)
		assert.Equal(t, users["member"].ID, *addedLog.EntityID)
		assert.Equal(t, users["member"].Email, addedLog.Metadata["email"])
		assert.Equal(t, users["member"].FullName, addedLog.Metadata["full_name"])
		assert.Equal(t, domain.RoleMember, addedLog.Metadata["role"])
	})

	tests := []struct {
		name        string
		setup       func(t *testing.T, svc *workspace.Service, ws *domain.Workspace, users map[string]*domain.User)
		input       workspace.AddMemberInput
		expectedErr error
	}{
		{
			name: "non-existent email returns ErrUserNotFound",
			input: workspace.AddMemberInput{
				Email: "nobody@acme.com",
				Role:  domain.RoleMember,
			},
			expectedErr: domain.ErrUserNotFound,
		},
		{
			name: "existing member returns ErrMemberAlreadyExists",
			setup: func(t *testing.T, svc *workspace.Service, ws *domain.Workspace, users map[string]*domain.User) {
				_, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
					Email: users["member"].Email,
					Role:  domain.RoleMember,
				})
				require.NoError(t, err)
			},
			input: workspace.AddMemberInput{
				Email: "member@acme.com",
				Role:  domain.RoleAdmin,
			},
			expectedErr: domain.ErrMemberAlreadyExists,
		},
		{
			name: "assigning owner on AddMember returns ErrInvalidInput",
			input: workspace.AddMemberInput{
				Email: "outsider@acme.com",
				Role:  domain.RoleOwner,
			},
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name: "invalid role returns ErrInvalidInput",
			input: workspace.AddMemberInput{
				Email: "outsider@acme.com",
				Role:  "superadmin",
			},
			expectedErr: domain.ErrInvalidInput,
		},
		{
			name: "empty email returns ErrInvalidInput",
			input: workspace.AddMemberInput{
				Email: "   ",
				Role:  domain.RoleMember,
			},
			expectedErr: domain.ErrInvalidInput,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, svc, ws, users := setupWorkspaceWithUsers(t)
			if tc.setup != nil {
				tc.setup(t, svc, ws, users)
			}
			_, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, tc.input)
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.expectedErr)
		})
	}
}

func TestService_UpdateMemberRole_RBACAndLastOwner(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		addSecond   bool
		actorRole   string
		actorKey    string
		targetKey   string
		newRole     string
		expectedErr error
		expectRole  string
	}{
		{
			name:        "admin cannot modify an owner",
			actorRole:   domain.RoleAdmin,
			actorKey:    "admin",
			targetKey:   "owner1",
			newRole:     domain.RoleMember,
			expectedErr: domain.ErrForbidden,
		},
		{
			name:        "admin cannot promote member to owner",
			actorRole:   domain.RoleAdmin,
			actorKey:    "admin",
			targetKey:   "member",
			newRole:     domain.RoleOwner,
			expectedErr: domain.ErrForbidden,
		},
		{
			name:        "member cannot update roles",
			actorRole:   domain.RoleMember,
			actorKey:    "member",
			targetKey:   "viewer",
			newRole:     domain.RoleMember,
			expectedErr: domain.ErrForbidden,
		},
		{
			name:        "admin can update member to viewer",
			actorRole:   domain.RoleAdmin,
			actorKey:    "admin",
			targetKey:   "member",
			newRole:     domain.RoleViewer,
			expectRole:  domain.RoleViewer,
		},
		{
			name:        "last owner cannot be demoted",
			actorRole:   domain.RoleOwner,
			actorKey:    "owner1",
			targetKey:   "owner1",
			newRole:     domain.RoleAdmin,
			expectedErr: domain.ErrLastOwnerRequired,
		},
		{
			name:       "owner can promote member to owner then demote one owner when 2 exist",
			addSecond:  true,
			actorRole:  domain.RoleOwner,
			actorKey:   "owner1",
			targetKey:  "owner2",
			newRole:    domain.RoleAdmin,
			expectRole: domain.RoleAdmin,
		},
		{
			name:        "target not in workspace returns ErrNotFound",
			actorRole:   domain.RoleOwner,
			actorKey:    "owner1",
			targetKey:   "outsider",
			newRole:     domain.RoleMember,
			expectedErr: domain.ErrNotFound,
		},
		{
			name:        "invalid role returns ErrInvalidInput",
			actorRole:   domain.RoleOwner,
			actorKey:    "owner1",
			targetKey:   "member",
			newRole:     "invalid-role",
			expectedErr: domain.ErrInvalidInput,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo, svc, ws, users := setupWorkspaceWithUsers(t)

			_, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
				Email: users["admin"].Email,
				Role:  domain.RoleAdmin,
			})
			require.NoError(t, err)
			_, err = svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
				Email: users["member"].Email,
				Role:  domain.RoleMember,
			})
			require.NoError(t, err)
			_, err = svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
				Email: users["viewer"].Email,
				Role:  domain.RoleViewer,
			})
			require.NoError(t, err)

			if tc.addSecond {
				_, err = svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
					Email: users["owner2"].Email,
					Role:  domain.RoleAdmin,
				})
				require.NoError(t, err)
				_, err = svc.UpdateMemberRole(ctx, ws.ID, users["owner1"].ID, domain.RoleOwner, users["owner2"].ID, domain.RoleOwner)
				require.NoError(t, err)
			}

			updated, err := svc.UpdateMemberRole(ctx, ws.ID, users[tc.actorKey].ID, tc.actorRole, users[tc.targetKey].ID, tc.newRole)
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, updated)
			assert.Equal(t, tc.expectRole, updated.Role)

			logs := repo.GetActivityLogs()
			var roleLog *domain.ActivityLog
			for _, l := range logs {
				if l.ActionType == "MEMBER_ROLE_UPDATED" {
					roleLog = l
				}
			}
			require.NotNil(t, roleLog)
			assert.Equal(t, "member", roleLog.EntityType)
			require.NotNil(t, roleLog.EntityID)
			assert.Equal(t, users[tc.targetKey].ID, *roleLog.EntityID)
			assert.Equal(t, tc.expectRole, roleLog.Metadata["to_role"])
			assert.Equal(t, users[tc.targetKey].FullName, roleLog.Metadata["target_name"])
			assert.NotEmpty(t, roleLog.Metadata["from_role"])
		})
	}
}

func TestService_RemoveMember_RBACLastOwnerAndUnassignsIssues(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		addSecond   bool
		actorRole   string
		actorKey    string
		targetKey   string
		expectedErr error
	}{
		{
			name:        "admin cannot remove an owner",
			actorRole:   domain.RoleAdmin,
			actorKey:    "admin",
			targetKey:   "owner1",
			expectedErr: domain.ErrForbidden,
		},
		{
			name:        "member cannot remove another member",
			actorRole:   domain.RoleMember,
			actorKey:    "member",
			targetKey:   "viewer",
			expectedErr: domain.ErrForbidden,
		},
		{
			name:        "last owner cannot be removed",
			actorRole:   domain.RoleOwner,
			actorKey:    "owner1",
			targetKey:   "owner1",
			expectedErr: domain.ErrLastOwnerRequired,
		},
		{
			name:      "second owner can be removed when two owners exist",
			addSecond: true,
			actorRole: domain.RoleOwner,
			actorKey:  "owner1",
			targetKey: "owner2",
		},
		{
			name:      "admin can remove member and unassign their issues",
			actorRole: domain.RoleAdmin,
			actorKey:  "admin",
			targetKey: "member",
		},
		{
			name:        "removing non-member returns ErrNotFound",
			actorRole:   domain.RoleOwner,
			actorKey:    "owner1",
			targetKey:   "outsider",
			expectedErr: domain.ErrNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo, svc, ws, users := setupWorkspaceWithUsers(t)

			_, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
				Email: users["admin"].Email,
				Role:  domain.RoleAdmin,
			})
			require.NoError(t, err)
			_, err = svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
				Email: users["member"].Email,
				Role:  domain.RoleMember,
			})
			require.NoError(t, err)
			_, err = svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
				Email: users["viewer"].Email,
				Role:  domain.RoleViewer,
			})
			require.NoError(t, err)

			if tc.addSecond {
				_, err = svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
					Email: users["owner2"].Email,
					Role:  domain.RoleAdmin,
				})
				require.NoError(t, err)
				_, err = svc.UpdateMemberRole(ctx, ws.ID, users["owner1"].ID, domain.RoleOwner, users["owner2"].ID, domain.RoleOwner)
				require.NoError(t, err)
			}

			// Assign an issue in this workspace and one in another workspace to target user
			targetID := users[tc.targetKey].ID
			repo.SetIssue(&domain.Issue{
				ID:          "issue-ws-1",
				WorkspaceID: ws.ID,
				AssigneeID:  &targetID,
			})
			repo.SetIssue(&domain.Issue{
				ID:          "issue-other-ws",
				WorkspaceID: "ws-other",
				AssigneeID:  &targetID,
			})

			err = svc.RemoveMember(ctx, ws.ID, users[tc.actorKey].ID, tc.actorRole, targetID)
			if tc.expectedErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
				return
			}

			require.NoError(t, err)

			// Verify target is no longer a member
			_, err = repo.GetWorkspaceMember(ctx, ws.ID, targetID)
			assert.ErrorIs(t, err, domain.ErrNotFound)

			// Verify issue in this workspace was unassigned, while other workspace issue stayed untouched
			issSameWS, ok := repo.GetIssue("issue-ws-1")
			require.True(t, ok)
			assert.Nil(t, issSameWS.AssigneeID)

			issOtherWS, ok := repo.GetIssue("issue-other-ws")
			require.True(t, ok)
			require.NotNil(t, issOtherWS.AssigneeID)
			assert.Equal(t, targetID, *issOtherWS.AssigneeID)

			// Verify MEMBER_REMOVED activity log
			logs := repo.GetActivityLogs()
			var removedLog *domain.ActivityLog
			for _, l := range logs {
				if l.ActionType == "MEMBER_REMOVED" {
					removedLog = l
				}
			}
			require.NotNil(t, removedLog)
			assert.Equal(t, "member", removedLog.EntityType)
			require.NotNil(t, removedLog.EntityID)
			assert.Equal(t, targetID, *removedLog.EntityID)
			assert.Equal(t, users[tc.targetKey].Email, removedLog.Metadata["email"])
			assert.Equal(t, users[tc.targetKey].FullName, removedLog.Metadata["full_name"])
			assert.NotEmpty(t, removedLog.Metadata["role"])
		})
	}
}

func TestService_InvitationsAndNotifications(t *testing.T) {
	ctx := context.Background()

	t.Run("create, list, accept invitation grants membership and logs activity", func(t *testing.T) {
		repo, svc, ws, users := setupWorkspaceWithUsers(t)

		inv, err := svc.CreateInvitation(ctx, ws.ID, users["owner1"].ID, workspace.CreateInvitationInput{
			Email: "  OUTSIDER@ACME.COM ",
			Role:  domain.RoleMember,
		})
		require.NoError(t, err)
		require.NotNil(t, inv)
		assert.Equal(t, ws.ID, inv.WorkspaceID)
		assert.Equal(t, ws.Name, inv.WorkspaceName)
		assert.Equal(t, ws.Slug, inv.WorkspaceSlug)
		assert.Equal(t, users["owner1"].ID, inv.InviterID)
		assert.Equal(t, users["outsider"].ID, inv.InviteeID)
		assert.Equal(t, domain.RoleMember, inv.Role)
		assert.Equal(t, domain.InvitationStatusPending, inv.Status)

		// Verify WorkspaceInvitation JSON includes both snake_case and camelCase fields
		raw, err := json.Marshal(inv)
		require.NoError(t, err)
		var decoded map[string]interface{}
		require.NoError(t, json.Unmarshal(raw, &decoded))
		assert.Equal(t, ws.ID, decoded["workspace_id"])
		assert.Equal(t, ws.ID, decoded["workspaceId"])
		assert.Equal(t, ws.Slug, decoded["workspace_slug"])
		assert.Equal(t, ws.Slug, decoded["workspaceSlug"])
		assert.Equal(t, users["owner1"].ID, decoded["inviter_id"])
		assert.Equal(t, users["owner1"].ID, decoded["inviterId"])
		assert.Equal(t, users["outsider"].ID, decoded["invitee_id"])
		assert.Equal(t, users["outsider"].ID, decoded["inviteeId"])

		// Duplicate pending invitation returns ErrInvitationAlreadyPending
		_, err = svc.CreateInvitation(ctx, ws.ID, users["owner1"].ID, workspace.CreateInvitationInput{
			Email: users["outsider"].Email,
			Role:  domain.RoleAdmin,
		})
		assert.ErrorIs(t, err, domain.ErrInvitationAlreadyPending)

		// List workspace invitations & user pending notifications
		wsInvs, err := svc.ListWorkspaceInvitations(ctx, ws.ID)
		require.NoError(t, err)
		require.Len(t, wsInvs, 1)
		assert.Equal(t, inv.ID, wsInvs[0].ID)

		userInvs, err := svc.ListUserPendingInvitations(ctx, users["outsider"].ID)
		require.NoError(t, err)
		require.Len(t, userInvs, 1)
		assert.Equal(t, inv.ID, userInvs[0].ID)

		// Another user cannot accept outsider's invitation
		_, err = svc.AcceptInvitation(ctx, users["member"].ID, inv.ID)
		assert.ErrorIs(t, err, domain.ErrNotFound)

		// Outsider accepts invitation
		res, err := svc.AcceptInvitation(ctx, users["outsider"].ID, inv.ID)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.NotNil(t, res.Workspace)
		require.NotNil(t, res.Member)
		assert.Equal(t, ws.ID, res.Workspace.ID)
		assert.Equal(t, domain.RoleMember, res.Workspace.Role)
		assert.Equal(t, users["outsider"].ID, res.Member.ID)
		assert.Equal(t, domain.RoleMember, res.Member.Role)

		// Verify outsider is now a workspace member and ListUserWorkspaces includes ws
		mem, err := repo.GetWorkspaceMember(ctx, ws.ID, users["outsider"].ID)
		require.NoError(t, err)
		assert.Equal(t, domain.RoleMember, mem.Role)

		workspaces, err := svc.ListUserWorkspaces(ctx, users["outsider"].ID)
		require.NoError(t, err)
		require.Len(t, workspaces, 1)
		assert.Equal(t, ws.ID, workspaces[0].ID)

		// Pending lists should now be empty
		wsInvsAfter, err := svc.ListWorkspaceInvitations(ctx, ws.ID)
		require.NoError(t, err)
		assert.Empty(t, wsInvsAfter)

		userInvsAfter, err := svc.ListUserPendingInvitations(ctx, users["outsider"].ID)
		require.NoError(t, err)
		assert.Empty(t, userInvsAfter)

		// Accepting again returns ErrInvalidInput
		_, err = svc.AcceptInvitation(ctx, users["outsider"].ID, inv.ID)
		assert.ErrorIs(t, err, domain.ErrInvalidInput)

		// Inviting an already-active member returns ErrMemberAlreadyExists
		_, err = svc.CreateInvitation(ctx, ws.ID, users["owner1"].ID, workspace.CreateInvitationInput{
			Email: users["outsider"].Email,
			Role:  domain.RoleAdmin,
		})
		assert.ErrorIs(t, err, domain.ErrMemberAlreadyExists)

		// Verify MEMBER_INVITED and MEMBER_ADDED logs
		logs := repo.GetActivityLogs()
		actions := make(map[string]bool)
		for _, l := range logs {
			actions[l.ActionType] = true
		}
		assert.True(t, actions["MEMBER_INVITED"])
		assert.True(t, actions["MEMBER_ADDED"])
	})

	t.Run("decline invitation does not grant membership and logs INVITATION_DECLINED", func(t *testing.T) {
		repo, svc, ws, users := setupWorkspaceWithUsers(t)

		inv, err := svc.CreateInvitation(ctx, ws.ID, users["owner1"].ID, workspace.CreateInvitationInput{
			Email: users["outsider"].Email,
			Role:  domain.RoleViewer,
		})
		require.NoError(t, err)

		// Another user cannot decline
		err = svc.DeclineInvitation(ctx, users["member"].ID, inv.ID)
		assert.ErrorIs(t, err, domain.ErrNotFound)

		// Outsider declines
		err = svc.DeclineInvitation(ctx, users["outsider"].ID, inv.ID)
		require.NoError(t, err)

		// Outsider is NOT a member
		_, err = repo.GetWorkspaceMember(ctx, ws.ID, users["outsider"].ID)
		assert.ErrorIs(t, err, domain.ErrNotFound)

		// Declining again returns ErrInvalidInput
		err = svc.DeclineInvitation(ctx, users["outsider"].ID, inv.ID)
		assert.ErrorIs(t, err, domain.ErrInvalidInput)

		// User can be re-invited after declining
		inv2, err := svc.CreateInvitation(ctx, ws.ID, users["owner1"].ID, workspace.CreateInvitationInput{
			Email: users["outsider"].Email,
			Role:  domain.RoleMember,
		})
		require.NoError(t, err)
		assert.NotEqual(t, inv.ID, inv2.ID)

		// Cancel invitation
		err = svc.CancelInvitation(ctx, ws.ID, users["owner1"].ID, inv2.ID)
		require.NoError(t, err)

		// Canceling again returns ErrNotFound
		err = svc.CancelInvitation(ctx, ws.ID, users["owner1"].ID, inv2.ID)
		assert.ErrorIs(t, err, domain.ErrNotFound)

		logs := repo.GetActivityLogs()
		actions := make(map[string]bool)
		for _, l := range logs {
			actions[l.ActionType] = true
		}
		assert.True(t, actions["INVITATION_DECLINED"])
		assert.True(t, actions["INVITATION_CANCELED"])
	})

	t.Run("create invitation validation errors", func(t *testing.T) {
		_, svc, ws, users := setupWorkspaceWithUsers(t)

		tests := []struct {
			name        string
			input       workspace.CreateInvitationInput
			expectedErr error
		}{
			{
				name:        "owner role rejected",
				input:       workspace.CreateInvitationInput{Email: users["outsider"].Email, Role: domain.RoleOwner},
				expectedErr: domain.ErrInvalidInput,
			},
			{
				name:        "invalid role rejected",
				input:       workspace.CreateInvitationInput{Email: users["outsider"].Email, Role: "superadmin"},
				expectedErr: domain.ErrInvalidInput,
			},
			{
				name:        "empty email rejected",
				input:       workspace.CreateInvitationInput{Email: "  ", Role: domain.RoleMember},
				expectedErr: domain.ErrInvalidInput,
			},
			{
				name:        "unknown email returns ErrUserNotFound",
				input:       workspace.CreateInvitationInput{Email: "nobody@acme.com", Role: domain.RoleMember},
				expectedErr: domain.ErrUserNotFound,
			},
			{
				name:        "existing owner returns ErrMemberAlreadyExists",
				input:       workspace.CreateInvitationInput{Email: users["owner1"].Email, Role: domain.RoleMember},
				expectedErr: domain.ErrMemberAlreadyExists,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				_, err := svc.CreateInvitation(ctx, ws.ID, users["owner1"].ID, tc.input)
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.expectedErr)
			})
		}
	})
}

type mockRoleCache struct {
	data       map[string]string
	lastTTL    time.Duration
	getErr     error
	setErr     error
	delErr     error
	getCalls   int
	setCalls   int
	delCalls   int
	deletedKey string
}

func newMockRoleCache() *mockRoleCache {
	return &mockRoleCache{data: make(map[string]string)}
}

func (m *mockRoleCache) GetMemberRole(_ context.Context, workspaceID, userID string) (string, bool, error) {
	m.getCalls++
	if m.getErr != nil {
		return "", false, m.getErr
	}
	role, ok := m.data[workspace.MemberRoleCacheKey(workspaceID, userID)]
	return role, ok, nil
}

func (m *mockRoleCache) SetMemberRole(_ context.Context, workspaceID, userID, role string, ttl time.Duration) error {
	m.setCalls++
	m.lastTTL = ttl
	if m.setErr != nil {
		return m.setErr
	}
	m.data[workspace.MemberRoleCacheKey(workspaceID, userID)] = role
	return nil
}

func (m *mockRoleCache) DeleteMemberRole(_ context.Context, workspaceID, userID string) error {
	m.delCalls++
	key := workspace.MemberRoleCacheKey(workspaceID, userID)
	m.deletedKey = key
	if m.delErr != nil {
		return m.delErr
	}
	delete(m.data, key)
	return nil
}

type mockRedisRoleClient struct {
	store  map[string]string
	ttl    time.Duration
	getErr error
}

func (m *mockRedisRoleClient) Get(_ context.Context, key string) *redis.StringCmd {
	if m.getErr != nil {
		return redis.NewStringResult("", m.getErr)
	}
	val, ok := m.store[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(val, nil)
}

func (m *mockRedisRoleClient) Set(_ context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	m.ttl = expiration
	m.store[key] = value.(string)
	return redis.NewStatusResult("OK", nil)
}

func (m *mockRedisRoleClient) Del(_ context.Context, keys ...string) *redis.IntCmd {
	var deleted int64
	for _, k := range keys {
		if _, ok := m.store[k]; ok {
			delete(m.store, k)
			deleted++
		}
	}
	return redis.NewIntResult(deleted, nil)
}

func TestService_RoleCacheAndInvalidation(t *testing.T) {
	ctx := context.Background()

	t.Run("ResolveMemberWorkspace caches role for 5m and falls back on cache error", func(t *testing.T) {
		_, svc, ws, users := setupWorkspaceWithUsers(t)
		cache := newMockRoleCache()
		svc.SetRoleCache(cache)

		_, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
			Email: users["member"].Email,
			Role:  domain.RoleMember,
		})
		require.NoError(t, err)

		// Cache miss -> queries repo and populates tenant:member:{ws}:{user} with 5m TTL
		wsID, role, err := svc.ResolveMemberWorkspace(ctx, users["member"].ID, ws.Slug)
		require.NoError(t, err)
		assert.Equal(t, ws.ID, wsID)
		assert.Equal(t, domain.RoleMember, role)
		assert.Equal(t, 1, cache.getCalls)
		assert.Equal(t, 1, cache.setCalls)
		assert.Equal(t, workspace.MemberRoleCacheTTL, cache.lastTTL)
		key := workspace.MemberRoleCacheKey(ws.ID, users["member"].ID)
		assert.Equal(t, "tenant:member:"+ws.ID+":"+users["member"].ID, key)
		assert.Equal(t, domain.RoleMember, cache.data[key])

		// Cache hit -> returns cached role without re-setting cache
		cache.data[key] = domain.RoleAdmin
		wsID, role, err = svc.ResolveMemberWorkspace(ctx, users["member"].ID, ws.Slug)
		require.NoError(t, err)
		assert.Equal(t, ws.ID, wsID)
		assert.Equal(t, domain.RoleAdmin, role)
		assert.Equal(t, 1, cache.setCalls)

		// Cache error -> falls back cleanly to repo
		cache.getErr = errors.New("redis timeout")
		wsID, role, err = svc.ResolveMemberWorkspace(ctx, users["member"].ID, ws.Slug)
		require.NoError(t, err)
		assert.Equal(t, ws.ID, wsID)
		assert.Equal(t, domain.RoleMember, role)
	})

	t.Run("UpdateMemberRole and RemoveMember invalidate cache on commit and not on failure", func(t *testing.T) {
		_, svc, ws, users := setupWorkspaceWithUsers(t)
		cache := newMockRoleCache()
		svc.SetRoleCache(cache)

		_, err := svc.AddMember(ctx, ws.ID, users["owner1"].ID, workspace.AddMemberInput{
			Email: users["member"].Email,
			Role:  domain.RoleMember,
		})
		require.NoError(t, err)

		// Warm cache
		_, _, err = svc.ResolveMemberWorkspace(ctx, users["member"].ID, ws.Slug)
		require.NoError(t, err)
		key := workspace.MemberRoleCacheKey(ws.ID, users["member"].ID)
		require.Contains(t, cache.data, key)

		// Failed UpdateMemberRole (viewer actor forbidden) must NOT invalidate cache
		_, err = svc.UpdateMemberRole(ctx, ws.ID, users["viewer"].ID, domain.RoleViewer, users["member"].ID, domain.RoleAdmin)
		require.ErrorIs(t, err, domain.ErrForbidden)
		assert.Equal(t, 0, cache.delCalls)
		assert.Contains(t, cache.data, key)

		// Committed UpdateMemberRole invalidates cache immediately
		updated, err := svc.UpdateMemberRole(ctx, ws.ID, users["owner1"].ID, domain.RoleOwner, users["member"].ID, domain.RoleAdmin)
		require.NoError(t, err)
		assert.Equal(t, domain.RoleAdmin, updated.Role)
		assert.Equal(t, 1, cache.delCalls)
		assert.Equal(t, key, cache.deletedKey)
		assert.NotContains(t, cache.data, key)

		// Re-warm cache
		_, role, err := svc.ResolveMemberWorkspace(ctx, users["member"].ID, ws.Slug)
		require.NoError(t, err)
		assert.Equal(t, domain.RoleAdmin, role)
		require.Contains(t, cache.data, key)

		// Failed RemoveMember (last owner error) must NOT invalidate owner's cache
		err = svc.RemoveMember(ctx, ws.ID, users["owner1"].ID, domain.RoleOwner, users["owner1"].ID)
		require.ErrorIs(t, err, domain.ErrLastOwnerRequired)
		assert.Equal(t, 1, cache.delCalls)

		// Committed RemoveMember invalidates target's cache immediately
		err = svc.RemoveMember(ctx, ws.ID, users["owner1"].ID, domain.RoleOwner, users["member"].ID)
		require.NoError(t, err)
		assert.Equal(t, 2, cache.delCalls)
		assert.NotContains(t, cache.data, key)
	})

	t.Run("RedisRoleCache key format, TTL, miss, hit, and delete", func(t *testing.T) {
		client := &mockRedisRoleClient{store: make(map[string]string)}
		cache := workspace.NewRedisRoleCache(client)

		_, hit, err := cache.GetMemberRole(ctx, "ws-1", "u-1")
		require.NoError(t, err)
		assert.False(t, hit)

		require.NoError(t, cache.SetMemberRole(ctx, "ws-1", "u-1", domain.RoleMember, workspace.MemberRoleCacheTTL))
		assert.Equal(t, 5*time.Minute, client.ttl)
		assert.Equal(t, domain.RoleMember, client.store["tenant:member:ws-1:u-1"])

		role, hit, err := cache.GetMemberRole(ctx, "ws-1", "u-1")
		require.NoError(t, err)
		assert.True(t, hit)
		assert.Equal(t, domain.RoleMember, role)

		require.NoError(t, cache.DeleteMemberRole(ctx, "ws-1", "u-1"))
		_, hit, err = cache.GetMemberRole(ctx, "ws-1", "u-1")
		require.NoError(t, err)
		assert.False(t, hit)
	})
}
