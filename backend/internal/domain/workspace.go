package domain

import (
	"encoding/json"
	"regexp"
	"time"
)

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleViewer = "viewer"
)

var slugRegex = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// IsValidRole checks if the role is one of the valid workspace roles.
func IsValidRole(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleMember, RoleViewer:
		return true
	default:
		return false
	}
}

// IsValidSlug checks if the workspace slug adheres to URL-safe hyphen-separated rules.
func IsValidSlug(slug string) bool {
	if len(slug) < 2 || len(slug) > 100 {
		return false
	}
	return slugRegex.MatchString(slug)
}

// Workspace represents a tenant in Traceline.
type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	OwnerID   string    `json:"owner_id"`
	LogoURL   *string   `json:"logo_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (w Workspace) MarshalJSON() ([]byte, error) {
	type Alias Workspace
	return json.Marshal(&struct {
		OwnerIDCamel   string  `json:"ownerId,omitempty"`
		LogoURLCamel   *string `json:"logoUrl,omitempty"`
		CreatedAtCamel string  `json:"createdAt,omitempty"`
		UpdatedAtCamel string  `json:"updatedAt,omitempty"`
		Alias
	}{
		OwnerIDCamel:   w.OwnerID,
		LogoURLCamel:   w.LogoURL,
		CreatedAtCamel: w.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel: w.UpdatedAt.Format(time.RFC3339),
		Alias:          (Alias)(w),
	})
}

// WorkspaceWithRole represents a workspace alongside the requesting user's role.
type WorkspaceWithRole struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	OwnerID   string    `json:"owner_id"`
	LogoURL   *string   `json:"logo_url"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (w WorkspaceWithRole) MarshalJSON() ([]byte, error) {
	type Alias WorkspaceWithRole
	return json.Marshal(&struct {
		OwnerIDCamel   string  `json:"ownerId,omitempty"`
		LogoURLCamel   *string `json:"logoUrl,omitempty"`
		CreatedAtCamel string  `json:"createdAt,omitempty"`
		UpdatedAtCamel string  `json:"updatedAt,omitempty"`
		Alias
	}{
		OwnerIDCamel:   w.OwnerID,
		LogoURLCamel:   w.LogoURL,
		CreatedAtCamel: w.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel: w.UpdatedAt.Format(time.RFC3339),
		Alias:          (Alias)(w),
	})
}

// WorkspaceMember represents the membership link between a user and a workspace.
type WorkspaceMember struct {
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
}

// MemberDetail provides the user profile details for a workspace member.
type MemberDetail struct {
	ID        string    `json:"id"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email"`
	AvatarURL *string   `json:"avatar_url"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

func (m MemberDetail) MarshalJSON() ([]byte, error) {
	type Alias MemberDetail
	return json.Marshal(&struct {
		UserIDSnake    string  `json:"user_id"`
		UserIDCamel    string  `json:"userId"`
		FullNameCamel  string  `json:"fullName,omitempty"`
		AvatarURLCamel *string `json:"avatarUrl,omitempty"`
		JoinedAtCamel  string  `json:"joinedAt,omitempty"`
		Alias
	}{
		UserIDSnake:    m.ID,
		UserIDCamel:    m.ID,
		FullNameCamel:  m.FullName,
		AvatarURLCamel: m.AvatarURL,
		JoinedAtCamel:  m.JoinedAt.Format(time.RFC3339),
		Alias:          (Alias)(m),
	})
}

// WorkspaceDetail includes workspace metadata and its list of members.
type WorkspaceDetail struct {
	Workspace
	Members []*MemberDetail `json:"members"`
}

func (w WorkspaceDetail) MarshalJSON() ([]byte, error) {
	type WorkspaceAlias Workspace
	members := w.Members
	if members == nil {
		members = []*MemberDetail{}
	}
	return json.Marshal(&struct {
		OwnerIDCamel   string          `json:"ownerId,omitempty"`
		LogoURLCamel   *string         `json:"logoUrl,omitempty"`
		CreatedAtCamel string          `json:"createdAt,omitempty"`
		UpdatedAtCamel string          `json:"updatedAt,omitempty"`
		Members        []*MemberDetail `json:"members"`
		WorkspaceAlias
	}{
		OwnerIDCamel:   w.OwnerID,
		LogoURLCamel:   w.LogoURL,
		CreatedAtCamel: w.CreatedAt.Format(time.RFC3339),
		UpdatedAtCamel: w.UpdatedAt.Format(time.RFC3339),
		Members:        members,
		WorkspaceAlias: (WorkspaceAlias)(w.Workspace),
	})
}

const (
	InvitationStatusPending  = "pending"
	InvitationStatusAccepted = "accepted"
	InvitationStatusDeclined = "declined"
	InvitationStatusCanceled = "canceled"
)

// WorkspaceInvitation represents a consent-based invitation to join a workspace.
type WorkspaceInvitation struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspace_id"`
	WorkspaceName    string     `json:"workspace_name"`
	WorkspaceSlug    string     `json:"workspace_slug"`
	InviterID        string     `json:"inviter_id"`
	InviterName      string     `json:"inviter_name"`
	InviterEmail     string     `json:"inviter_email"`
	InviterAvatarURL *string    `json:"inviter_avatar_url"`
	InviteeID        string     `json:"invitee_id"`
	InviteeName      string     `json:"invitee_name"`
	InviteeEmail     string     `json:"invitee_email"`
	InviteeAvatarURL *string    `json:"invitee_avatar_url"`
	Role             string     `json:"role"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	RespondedAt      *time.Time `json:"responded_at"`
}

func (inv WorkspaceInvitation) MarshalJSON() ([]byte, error) {
	type Alias WorkspaceInvitation
	var respondedAtCamel *string
	if inv.RespondedAt != nil {
		formatted := inv.RespondedAt.Format(time.RFC3339)
		respondedAtCamel = &formatted
	}
	return json.Marshal(&struct {
		WorkspaceIDCamel      string  `json:"workspaceId,omitempty"`
		WorkspaceNameCamel    string  `json:"workspaceName,omitempty"`
		WorkspaceSlugCamel    string  `json:"workspaceSlug,omitempty"`
		InviterIDCamel        string  `json:"inviterId,omitempty"`
		InviterNameCamel      string  `json:"inviterName,omitempty"`
		InviterEmailCamel     string  `json:"inviterEmail,omitempty"`
		InviterAvatarURLCamel *string `json:"inviterAvatarUrl,omitempty"`
		InviteeIDCamel        string  `json:"inviteeId,omitempty"`
		InviteeNameCamel      string  `json:"inviteeName,omitempty"`
		InviteeEmailCamel     string  `json:"inviteeEmail,omitempty"`
		InviteeAvatarURLCamel *string `json:"inviteeAvatarUrl,omitempty"`
		CreatedAtCamel        string  `json:"createdAt,omitempty"`
		RespondedAtCamel      *string `json:"respondedAt,omitempty"`
		Alias
	}{
		WorkspaceIDCamel:      inv.WorkspaceID,
		WorkspaceNameCamel:    inv.WorkspaceName,
		WorkspaceSlugCamel:    inv.WorkspaceSlug,
		InviterIDCamel:        inv.InviterID,
		InviterNameCamel:      inv.InviterName,
		InviterEmailCamel:     inv.InviterEmail,
		InviterAvatarURLCamel: inv.InviterAvatarURL,
		InviteeIDCamel:        inv.InviteeID,
		InviteeNameCamel:      inv.InviteeName,
		InviteeEmailCamel:     inv.InviteeEmail,
		InviteeAvatarURLCamel: inv.InviteeAvatarURL,
		CreatedAtCamel:        inv.CreatedAt.Format(time.RFC3339),
		RespondedAtCamel:      respondedAtCamel,
		Alias:                 (Alias)(inv),
	})
}

// InvitationNotification aliases WorkspaceInvitation for in-app notification payloads.
type InvitationNotification = WorkspaceInvitation

// AcceptInvitationResult holds the joined workspace and member detail after accepting an invitation.
type AcceptInvitationResult struct {
	Workspace *WorkspaceWithRole `json:"workspace"`
	Member    *MemberDetail      `json:"member"`
}

// NotificationsResponse wraps pending invitation notifications for the current user.
type NotificationsResponse struct {
	Invitations []*InvitationNotification `json:"invitations"`
}

func (n NotificationsResponse) MarshalJSON() ([]byte, error) {
	invs := n.Invitations
	if invs == nil {
		invs = []*InvitationNotification{}
	}
	return json.Marshal(&struct {
		Invitations []*InvitationNotification `json:"invitations"`
	}{
		Invitations: invs,
	})
}
