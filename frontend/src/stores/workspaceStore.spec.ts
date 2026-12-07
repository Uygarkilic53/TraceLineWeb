import { describe, it, expect, beforeEach, vi } from 'vitest';
import { setActivePinia, createPinia } from 'pinia';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useAuthStore } from '@/stores/authStore';
import * as workspaceApi from '@/api/workspace';
import type {
  WorkspaceInvitation,
  WorkspaceWithRole,
  AcceptInvitationResult,
  User,
} from '@/types/schema';

vi.mock('@/api/workspace', () => ({
  createWorkspace: vi.fn(),
  getWorkspaces: vi.fn(),
  getWorkspace: vi.fn(),
  addWorkspaceMember: vi.fn(),
  updateWorkspaceMemberRole: vi.fn(),
  removeWorkspaceMember: vi.fn(),
  createWorkspaceInvitation: vi.fn(),
  getWorkspaceInvitations: vi.fn(),
  cancelWorkspaceInvitation: vi.fn(),
  getNotifications: vi.fn(),
  acceptWorkspaceInvitation: vi.fn(),
  declineWorkspaceInvitation: vi.fn(),
  updateWorkspace: vi.fn(),
  leaveWorkspace: vi.fn(),
  deleteWorkspace: vi.fn(),
}));

const mockInvitation: WorkspaceInvitation = {
  id: 'inv-1',
  workspace_id: 'ws-2',
  workspaceId: 'ws-2',
  workspace_name: 'Beta Ops',
  workspaceName: 'Beta Ops',
  workspace_slug: 'beta-ops',
  workspaceSlug: 'beta-ops',
  inviter_id: 'usr-owner',
  inviterId: 'usr-owner',
  inviter_name: 'Alice Owner',
  inviterName: 'Alice Owner',
  inviter_email: 'alice@traceline.dev',
  inviterEmail: 'alice@traceline.dev',
  inviter_avatar_url: null,
  inviterAvatarUrl: null,
  invitee_id: 'usr-bob',
  inviteeId: 'usr-bob',
  invitee_name: 'Bob Member',
  inviteeName: 'Bob Member',
  invitee_email: 'bob@traceline.dev',
  inviteeEmail: 'bob@traceline.dev',
  invitee_avatar_url: null,
  inviteeAvatarUrl: null,
  role: 'member',
  status: 'pending',
  created_at: '2026-11-24T12:00:00Z',
  createdAt: '2026-11-24T12:00:00Z',
  responded_at: null,
  respondedAt: null,
};

const mockWorkspace: WorkspaceWithRole = {
  id: 'ws-2',
  name: 'Beta Ops',
  slug: 'beta-ops',
  role: 'member',
  createdAt: '2026-11-24T12:00:00Z',
  updatedAt: '2026-11-24T12:00:00Z',
};

describe('useWorkspaceStore invitations & sync', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    setActivePinia(createPinia());
  });

  it('inviteMember calls API and adds invitation to invitations state', async () => {
    vi.mocked(workspaceApi.createWorkspaceInvitation).mockResolvedValue(mockInvitation);

    const store = useWorkspaceStore();
    const created = await store.inviteMember('beta-ops', 'bob@traceline.dev', 'member');

    expect(workspaceApi.createWorkspaceInvitation).toHaveBeenCalledWith(
      'beta-ops',
      'bob@traceline.dev',
      'member'
    );
    expect(created.id).toBe('inv-1');
    expect(store.invitations).toHaveLength(1);
    expect(store.invitations[0]).toEqual(mockInvitation);
  });

  it('cancelInvitation calls API and removes invitation from invitations state', async () => {
    vi.mocked(workspaceApi.cancelWorkspaceInvitation).mockResolvedValue(undefined);

    const store = useWorkspaceStore();
    store.invitations = [mockInvitation];

    await store.cancelInvitation('beta-ops', 'inv-1');

    expect(workspaceApi.cancelWorkspaceInvitation).toHaveBeenCalledWith('beta-ops', 'inv-1');
    expect(store.invitations).toHaveLength(0);
  });

  it('acceptInvitation removes notification, adds workspace immediately, and sets currentWorkspace when none was active', async () => {
    const acceptResult: AcceptInvitationResult = {
      workspace: mockWorkspace,
      member: {
        id: 'usr-bob',
        fullName: 'Bob Member',
        email: 'bob@traceline.dev',
        role: 'member',
      },
    };
    vi.mocked(workspaceApi.acceptWorkspaceInvitation).mockResolvedValue(acceptResult);
    vi.mocked(workspaceApi.getWorkspaces).mockResolvedValue([mockWorkspace]);
    vi.mocked(workspaceApi.getWorkspace).mockResolvedValue({
      ...mockWorkspace,
      members: [acceptResult.member],
    });

    const store = useWorkspaceStore();
    store.notifications = [mockInvitation];
    expect(store.currentWorkspace).toBeNull();
    expect(store.workspaces).toHaveLength(0);

    const res = await store.acceptInvitation('inv-1');

    expect(workspaceApi.acceptWorkspaceInvitation).toHaveBeenCalledWith('inv-1');
    expect(res.workspace.slug).toBe('beta-ops');
    expect(store.notifications).toHaveLength(0);
    expect(store.workspaces).toHaveLength(1);
    expect(store.workspaces[0].slug).toBe('beta-ops');
    expect(store.currentWorkspace?.slug).toBe('beta-ops');
    expect(store.currentRole).toBe('member');
  });

  it('declineInvitation removes notification and does NOT add workspace to workspaces', async () => {
    vi.mocked(workspaceApi.declineWorkspaceInvitation).mockResolvedValue({
      message: 'Invitation declined',
    });

    const store = useWorkspaceStore();
    store.notifications = [mockInvitation];

    await store.declineInvitation('inv-1');

    expect(workspaceApi.declineWorkspaceInvitation).toHaveBeenCalledWith('inv-1');
    expect(store.notifications).toHaveLength(0);
    expect(store.workspaces).toHaveLength(0);
    expect(store.currentWorkspace).toBeNull();
  });

  it('syncWorkspaces updates workspaces silently without setting isLoading and preserves state on error', async () => {
    const existingWs: WorkspaceWithRole = {
      id: 'ws-1',
      name: 'Alpha Core',
      slug: 'alpha-core',
      role: 'owner',
    };
    const store = useWorkspaceStore();
    store.setWorkspaces([existingWs]);
    store.setCurrentWorkspace(existingWs);

    vi.mocked(workspaceApi.getWorkspaces).mockImplementation(async () => {
      // isLoading must remain false throughout silent sync
      expect(store.isLoading).toBe(false);
      return [existingWs, mockWorkspace];
    });

    const synced = await store.syncWorkspaces();

    expect(store.isLoading).toBe(false);
    expect(synced).toHaveLength(2);
    expect(store.workspaces).toHaveLength(2);
    expect(store.currentWorkspace?.slug).toBe('alpha-core');

    // Transient error must not clear existing workspaces or set errorMessage
    vi.mocked(workspaceApi.getWorkspaces).mockRejectedValue(new Error('Network timeout'));
    const fallback = await store.syncWorkspaces();

    expect(store.isLoading).toBe(false);
    expect(store.errorMessage).toBeNull();
    expect(fallback).toHaveLength(2);
    expect(store.workspaces).toHaveLength(2);
  });

  it('createWorkspace initializes members with the authenticated creator as owner and clears stale workspace state', async () => {
    const authUser: User = {
      id: 'usr-owner',
      email: 'alice@traceline.dev',
      fullName: 'Alice Owner',
      avatarUrl: null,
      createdAt: '2026-11-24T00:00:00Z',
      updatedAt: '2026-11-24T00:00:00Z',
    };
    const authStore = useAuthStore();
    authStore.setSession('tok-123', authUser);

    const store = useWorkspaceStore();
    store.invitations = [mockInvitation];
    store.members = [
      { id: 'usr-old-1', fullName: 'Old One', email: 'old1@traceline.dev', role: 'owner' },
      { id: 'usr-old-2', fullName: 'Old Two', email: 'old2@traceline.dev', role: 'member' },
    ];

    vi.mocked(workspaceApi.createWorkspace).mockResolvedValue({
      id: 'ws-new',
      name: 'Gamma Lab',
      slug: 'gamma-lab',
    });

    await store.createWorkspace('Gamma Lab', 'gamma-lab');

    expect(store.currentWorkspace?.slug).toBe('gamma-lab');
    expect(store.currentRole).toBe('owner');
    expect(store.invitations).toHaveLength(0);
    expect(store.members).toHaveLength(1);
    expect(store.members[0]).toMatchObject({
      id: 'usr-owner',
      user_id: 'usr-owner',
      userId: 'usr-owner',
      email: 'alice@traceline.dev',
      role: 'owner',
    });
  });

  it('syncWorkspaceDetails populates members and ignores stale responses after switching workspaces', async () => {
    const ws1: WorkspaceWithRole = { id: 'ws-1', name: 'Alpha', slug: 'alpha', role: 'owner' };
    const ws2: WorkspaceWithRole = { id: 'ws-2', name: 'Beta', slug: 'beta', role: 'admin' };

    const store = useWorkspaceStore();
    store.setWorkspaces([ws1, ws2]);
    store.setCurrentWorkspace(ws1);

    vi.mocked(workspaceApi.getWorkspace).mockResolvedValueOnce({
      ...ws1,
      members: [{ id: 'usr-1', fullName: 'Alpha Owner', email: 'a@traceline.dev', role: 'owner' }],
    });

    await store.syncWorkspaceDetails('alpha');
    expect(store.members).toHaveLength(1);

    // Switch to beta before a stale alpha response resolves
    store.switchWorkspaceBySlug('beta');
    expect(store.members).toHaveLength(0);

    vi.mocked(workspaceApi.getWorkspace).mockResolvedValueOnce({
      ...ws1,
      members: [{ id: 'usr-1', fullName: 'Alpha Owner', email: 'a@traceline.dev', role: 'owner' }],
    });

    await store.syncWorkspaceDetails('alpha');
    expect(store.currentWorkspace?.slug).toBe('beta');
    expect(store.members).toHaveLength(0);
  });

  it('removeMember filters out member matching id, user_id, or userId', async () => {
    vi.mocked(workspaceApi.removeWorkspaceMember).mockResolvedValue(undefined);

    const store = useWorkspaceStore();
    store.members = [
      { id: 'usr-owner', fullName: 'Owner', email: 'owner@traceline.dev', role: 'owner' },
      { id: 'usr-target', user_id: 'usr-target', fullName: 'Target', email: 'target@traceline.dev', role: 'member' },
    ];

    await store.removeMember('alpha', 'usr-target');

    expect(workspaceApi.removeWorkspaceMember).toHaveBeenCalledWith('alpha', 'usr-target');
    expect(store.members).toHaveLength(1);
    expect(store.members[0].id).toBe('usr-owner');
  });
});
