import { describe, it, expect, beforeEach, vi } from 'vitest';
import { defineComponent, ref, nextTick } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { VueQueryPlugin } from '@tanstack/vue-query';
import WorkspaceMembersModal from '@/components/WorkspaceMembersModal.vue';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useAuthStore } from '@/stores/authStore';
import * as workspaceApi from '@/api/workspace';
import type { MemberDetail, User, WorkspaceInvitation, WorkspaceWithRole } from '@/types/schema';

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

const ownerMember: MemberDetail = {
  id: 'usr-owner',
  user_id: 'usr-owner',
  userId: 'usr-owner',
  fullName: 'Alice Owner',
  email: 'alice@traceline.dev',
  role: 'owner',
};

const adminMember: MemberDetail = {
  id: 'usr-admin',
  user_id: 'usr-admin',
  userId: 'usr-admin',
  fullName: 'Bob Admin',
  email: 'bob@traceline.dev',
  role: 'admin',
};

const regularMember: MemberDetail = {
  id: 'usr-member',
  user_id: 'usr-member',
  userId: 'usr-member',
  fullName: 'Carol Member',
  email: 'carol@traceline.dev',
  role: 'member',
};

const pendingInvitation: WorkspaceInvitation = {
  id: 'inv-pending',
  workspace_id: 'ws-1',
  invitee_email: 'dave@traceline.dev',
  invitee_name: 'Dave Pending',
  role: 'member',
  status: 'pending',
};

const activeWorkspace: WorkspaceWithRole = {
  id: 'ws-1',
  name: 'Alpha Core',
  slug: 'alpha-core',
  role: 'owner',
};

function makeAuthUser(id: string, email: string, fullName: string): User {
  return {
    id,
    email,
    fullName,
    avatarUrl: null,
    createdAt: '2026-11-24T00:00:00Z',
    updatedAt: '2026-11-24T00:00:00Z',
  };
}

function mountModalHost() {
  const isOpen = ref(false);
  const Host = defineComponent({
    components: { WorkspaceMembersModal },
    setup() {
      return { isOpen };
    },
    template: '<WorkspaceMembersModal :is-open="isOpen" @close="isOpen = false" />',
  });
  const wrapper = mount(Host, {
    global: { plugins: [VueQueryPlugin] },
  });
  return { wrapper, isOpen };
}

describe('WorkspaceMembersModal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    setActivePinia(createPinia());
  });

  it('shows clear Remove button + inline Confirm/Cancel for owner and keeps pending invitations separate', async () => {
    const authStore = useAuthStore();
    authStore.setSession('tok-owner', makeAuthUser('usr-owner', 'alice@traceline.dev', 'Alice Owner'));

    const workspaceStore = useWorkspaceStore();
    workspaceStore.setWorkspaces([activeWorkspace]);
    workspaceStore.setCurrentWorkspace(activeWorkspace);
    workspaceStore.setMembers([ownerMember, regularMember]);
    workspaceStore.invitations = [pendingInvitation];

    vi.mocked(workspaceApi.getWorkspace).mockResolvedValue({
      ...activeWorkspace,
      members: [ownerMember, regularMember],
    });
    vi.mocked(workspaceApi.getWorkspaceInvitations).mockResolvedValue([pendingInvitation]);
    vi.mocked(workspaceApi.removeWorkspaceMember).mockResolvedValue(undefined);

    const { wrapper, isOpen } = mountModalHost();
    isOpen.value = true;
    await nextTick();
    await flushPromises();

    // Accepted roster shows 2 members, Pending Invitations shows 1
    expect(wrapper.text()).toContain('Carol Member');
    expect(wrapper.text()).toContain('Pending Invitations');
    expect(wrapper.text()).toContain('Dave Pending');

    // Last owner Remove button must be disabled
    const disabledOwnerRemove = wrapper.find('button[aria-label="Cannot remove the last remaining owner"]');
    expect(disabledOwnerRemove.exists()).toBe(true);
    expect((disabledOwnerRemove.element as HTMLButtonElement).disabled).toBe(true);

    // Non-owner member has a clearly labeled Remove button with text "Remove"
    const removeBtn = wrapper.find('button[aria-label="Remove Carol Member"]');
    expect(removeBtn.exists()).toBe(true);
    expect(removeBtn.text()).toContain('Remove');

    await removeBtn.trigger('click');

    // Inline Confirm / Cancel buttons appear
    const confirmBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Confirm');
    const cancelBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Cancel');
    expect(confirmBtn).toBeDefined();
    expect(cancelBtn).toBeDefined();

    await confirmBtn!.trigger('click');
    await flushPromises();

    expect(workspaceApi.removeWorkspaceMember).toHaveBeenCalledWith('alpha-core', 'usr-member');
    expect(workspaceStore.members).toHaveLength(1);
    expect(wrapper.text()).not.toContain('Carol Member');
  });

  it('derives currentMemberRole from members fallback (user_id/userId) when currentRole is null and enforces admin RBAC', async () => {
    const authStore = useAuthStore();
    authStore.setSession('tok-admin', makeAuthUser('usr-admin', 'bob@traceline.dev', 'Bob Admin'));

    const workspaceStore = useWorkspaceStore();
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Alpha Core', slug: 'alpha-core' });
    workspaceStore.setCurrentRole(null);
    workspaceStore.setMembers([
      ownerMember,
      {
        ...adminMember,
        id: '',
        user_id: 'usr-admin',
      },
      regularMember,
    ]);

    vi.mocked(workspaceApi.getWorkspace).mockResolvedValue({
      id: 'ws-1',
      name: 'Alpha Core',
      slug: 'alpha-core',
      members: workspaceStore.members,
    });
    vi.mocked(workspaceApi.getWorkspaceInvitations).mockResolvedValue([]);

    const { wrapper, isOpen } = mountModalHost();
    isOpen.value = true;
    await nextTick();
    await flushPromises();

    // Admin sees Invite form via fallback currentMemberRole
    expect(wrapper.find('#add-member-email').exists()).toBe(true);

    // Admin can remove regular member, but cannot remove an owner
    expect(wrapper.find('button[aria-label="Remove Carol Member"]').exists()).toBe(true);
    expect(wrapper.find('button[aria-label="Remove Alice Owner"]').exists()).toBe(false);
  });
});
