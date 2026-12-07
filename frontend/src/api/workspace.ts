/**
 * Workspace API Client
 */

import { request } from './client';
import type {
  Workspace,
  WorkspaceWithRole,
  WorkspaceDetail,
  MemberDetail,
  WorkspaceRole,
  WorkspaceInvitation,
  NotificationsResponse,
  AcceptInvitationResult,
  MessageResponse,
  Label,
} from '@/types/schema';

export async function createWorkspace(name: string, slug: string): Promise<Workspace> {
  return request<Workspace>('/api/v1/workspaces', {
    method: 'POST',
    body: JSON.stringify({ name, slug }),
  });
}

export async function getWorkspaces(): Promise<WorkspaceWithRole[]> {
  return request<WorkspaceWithRole[]>('/api/v1/workspaces', {
    method: 'GET',
  });
}

export async function getWorkspace(slug: string): Promise<WorkspaceDetail> {
  return request<WorkspaceDetail>(`/api/v1/workspaces/${encodeURIComponent(slug)}`, {
    method: 'GET',
  });
}

export async function addWorkspaceMember(
  slug: string,
  email: string,
  role: WorkspaceRole | string
): Promise<MemberDetail> {
  return request<MemberDetail>(`/api/v1/workspaces/${encodeURIComponent(slug)}/members`, {
    method: 'POST',
    body: JSON.stringify({ email, role }),
  });
}

export async function updateWorkspaceMemberRole(
  slug: string,
  userId: string,
  role: WorkspaceRole
): Promise<MemberDetail> {
  return request<MemberDetail>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/members/${encodeURIComponent(userId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify({ role }),
    }
  );
}

export async function removeWorkspaceMember(slug: string, userId: string): Promise<void> {
  await request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/members/${encodeURIComponent(userId)}`,
    {
      method: 'DELETE',
    }
  );
}

export async function createWorkspaceInvitation(
  slug: string,
  email: string,
  role: WorkspaceRole | string
): Promise<WorkspaceInvitation> {
  return request<WorkspaceInvitation>(`/api/v1/workspaces/${encodeURIComponent(slug)}/invitations`, {
    method: 'POST',
    body: JSON.stringify({ email, role }),
  });
}

export async function getWorkspaceInvitations(slug: string): Promise<WorkspaceInvitation[]> {
  return request<WorkspaceInvitation[]>(`/api/v1/workspaces/${encodeURIComponent(slug)}/invitations`, {
    method: 'GET',
  });
}

export async function cancelWorkspaceInvitation(slug: string, invitationId: string): Promise<void> {
  await request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/invitations/${encodeURIComponent(invitationId)}`,
    {
      method: 'DELETE',
    }
  );
}

export async function getNotifications(): Promise<NotificationsResponse> {
  return request<NotificationsResponse>('/api/v1/notifications', {
    method: 'GET',
  });
}

export async function acceptWorkspaceInvitation(invitationId: string): Promise<AcceptInvitationResult> {
  return request<AcceptInvitationResult>(
    `/api/v1/notifications/invitations/${encodeURIComponent(invitationId)}/accept`,
    {
      method: 'POST',
    }
  );
}

export async function declineWorkspaceInvitation(invitationId: string): Promise<MessageResponse> {
  return request<MessageResponse>(
    `/api/v1/notifications/invitations/${encodeURIComponent(invitationId)}/decline`,
    {
      method: 'POST',
    }
  );
}

export async function listLabels(slug: string): Promise<Label[]> {
  return request<Label[]>(`/api/v1/workspaces/${encodeURIComponent(slug)}/labels`, {
    method: 'GET',
  });
}

export async function createLabel(
  slug: string,
  payload: { name: string; color_hex?: string }
): Promise<Label> {
  return request<Label>(`/api/v1/workspaces/${encodeURIComponent(slug)}/labels`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function updateLabel(
  slug: string,
  labelId: string,
  payload: { name?: string; color_hex?: string }
): Promise<Label> {
  return request<Label>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/labels/${encodeURIComponent(labelId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }
  );
}

export async function deleteLabel(slug: string, labelId: string): Promise<void> {
  await request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/labels/${encodeURIComponent(labelId)}`,
    {
      method: 'DELETE',
    }
  );
}

export async function updateWorkspace(
  slug: string,
  payload: { name?: string; logo_url?: string | null; clear_logo?: boolean }
): Promise<Workspace> {
  return request<Workspace>(`/api/v1/workspaces/${encodeURIComponent(slug)}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export async function leaveWorkspace(slug: string): Promise<void> {
  await request<void>(`/api/v1/workspaces/${encodeURIComponent(slug)}/members/me`, {
    method: 'DELETE',
  });
}

export async function deleteWorkspace(slug: string, confirmSlug: string): Promise<void> {
  await request<void>(`/api/v1/workspaces/${encodeURIComponent(slug)}`, {
    method: 'DELETE',
    body: JSON.stringify({ confirm_slug: confirmSlug }),
  });
}
