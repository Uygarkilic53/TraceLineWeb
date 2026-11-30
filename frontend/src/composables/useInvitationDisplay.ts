import type { WorkspaceInvitation, WorkspaceRole } from '@/types/schema';

/** Compute 1-2 uppercase initials from a display name or email. */
export function getInitials(label: string): string {
  const trimmed = label.trim();
  if (!trimmed) return 'TL';
  const parts = trimmed.split(/\s+/);
  if (parts.length === 1) {
    return parts[0].substring(0, 2).toUpperCase();
  }
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

export function getInviterName(inv: WorkspaceInvitation): string {
  return inv.inviterName || inv.inviter_name || inv.inviterEmail || inv.inviter_email || 'A teammate';
}

export function getInviterAvatar(inv: WorkspaceInvitation): string | null {
  return inv.inviterAvatarUrl ?? inv.inviter_avatar_url ?? null;
}

export function getInviteeEmail(inv: WorkspaceInvitation): string {
  return inv.inviteeEmail || inv.invitee_email || '';
}

export function getInviteeName(inv: WorkspaceInvitation, fallbackEmail = ''): string {
  return inv.inviteeName || inv.invitee_name || getInviteeEmail(inv) || fallbackEmail || 'Pending User';
}

export function getInviteeAvatar(inv: WorkspaceInvitation): string | null {
  return inv.inviteeAvatarUrl ?? inv.invitee_avatar_url ?? null;
}

export function getInvitationWorkspaceName(inv: WorkspaceInvitation): string {
  return inv.workspaceName || inv.workspace_name || inv.workspaceSlug || inv.workspace_slug || 'Workspace';
}

export function formatWorkspaceRole(role: WorkspaceRole): string {
  switch (role) {
    case 'owner':
      return 'Owner';
    case 'admin':
      return 'Admin';
    case 'member':
      return 'Member';
    case 'viewer':
      return 'Viewer';
  }
}

export function workspaceRoleBadgeClass(role: WorkspaceRole): string {
  switch (role) {
    case 'owner':
      return 'bg-primary-container text-on-primary-container';
    case 'admin':
      return 'bg-secondary-container text-on-secondary-container';
    case 'member':
      return 'bg-surface-container-high text-on-surface';
    case 'viewer':
      return 'bg-surface-container text-on-surface-variant border border-outline-variant/20';
  }
}
