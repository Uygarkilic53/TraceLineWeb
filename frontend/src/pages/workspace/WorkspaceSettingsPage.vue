<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useAuthStore } from '@/stores/authStore';
import { useToast, getErrorMessage } from '@/composables/useToast';
import AppLayout from '@/layouts/AppLayout.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { MemberDetail, WorkspaceRole } from '@/types/schema';
import { UserPlus, Trash2, X, Mail, ArrowLeft, Save, LogOut, ShieldAlert } from 'lucide-vue-next';

const route = useRoute();
const router = useRouter();
const workspaceStore = useWorkspaceStore();
const authStore = useAuthStore();
const toast = useToast();

const showInviteModal = ref(false);
const inviteEmail = ref('');
const inviteRole = ref<WorkspaceRole>('member');
const isInviting = ref(false);
const isLoadingDetails = ref(false);
const busyMemberId = ref<string | null>(null);
const busyInvitationId = ref<string | null>(null);

// Editable general settings
const workspaceName = ref('');
const workspaceLogoUrl = ref('');
const settingsError = ref<string | null>(null);
const isSavingSettings = ref(false);

// Danger zone modals
const showLeaveModal = ref(false);
const isLeaving = ref(false);
const leaveError = ref<string | null>(null);

const showDeleteWorkspaceModal = ref(false);
const deleteConfirmSlug = ref('');
const isDeletingWorkspace = ref(false);
const deleteWorkspaceError = ref<string | null>(null);

const activeSlug = computed(() => {
  const paramSlug = route.params.slug;
  const resolved = Array.isArray(paramSlug) ? paramSlug[0] : paramSlug;
  return resolved || workspaceStore.activeSlug;
});

const isOwner = computed(() => workspaceStore.currentRole === 'owner');

watch(
  () => workspaceStore.currentWorkspace,
  (ws) => {
    if (!ws) return;
    workspaceName.value = ws.name || '';
    workspaceLogoUrl.value = ws.logoUrl ?? ws.logo_url ?? '';
  },
  { immediate: true }
);

function getMemberId(member: MemberDetail): string {
  return member.user_id || member.userId || member.id;
}

function getMemberName(member: MemberDetail): string {
  return member.fullName || member.full_name || member.email || 'Teammate';
}

function getMemberInitials(member: MemberDetail): string {
  const name = getMemberName(member);
  const parts = name.trim().split(/\s+/);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  return name.substring(0, 2).toUpperCase();
}

async function loadSettingsData(slug: string): Promise<void> {
  if (!slug) return;
  if (slug !== workspaceStore.activeSlug) {
    workspaceStore.switchWorkspaceBySlug(slug);
  }
  isLoadingDetails.value = true;
  try {
    await workspaceStore.fetchWorkspaceDetails(slug);
    if (workspaceStore.isOwnerOrAdmin) {
      await workspaceStore.fetchWorkspaceInvitations(slug);
    }
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to load workspace settings');
  } finally {
    isLoadingDetails.value = false;
  }
}

watch(
  activeSlug,
  (slug) => {
    if (slug) {
      void loadSettingsData(slug);
    }
  },
  { immediate: true }
);

async function handleSaveWorkspaceSettings(): Promise<void> {
  settingsError.value = null;
  const slug = activeSlug.value;
  if (!slug || !workspaceStore.isOwnerOrAdmin) return;

  const trimmedName = workspaceName.value.trim();
  if (trimmedName.length < 2 || trimmedName.length > 100) {
    settingsError.value = 'Workspace name must be between 2 and 100 characters.';
    return;
  }

  const trimmedLogo = workspaceLogoUrl.value.trim();
  if (trimmedLogo && !trimmedLogo.startsWith('https://') && !trimmedLogo.startsWith('http://')) {
    settingsError.value = 'Logo URL must start with http:// or https://.';
    return;
  }

  isSavingSettings.value = true;
  try {
    await workspaceStore.updateWorkspace(slug, {
      name: trimmedName,
      logo_url: trimmedLogo || null,
      clear_logo: !trimmedLogo,
    });
    toast.success('Workspace settings saved.');
  } catch (err: unknown) {
    settingsError.value = getErrorMessage(err, 'Failed to save workspace settings.');
  } finally {
    isSavingSettings.value = false;
  }
}

async function handleLeaveWorkspace(): Promise<void> {
  leaveError.value = null;
  const slug = activeSlug.value;
  if (!slug || isLeaving.value) return;

  isLeaving.value = true;
  try {
    await workspaceStore.leaveWorkspace(slug);
    showLeaveModal.value = false;
    toast.success(`You left ${slug}.`);
    await router.push('/workspaces');
  } catch (err: unknown) {
    leaveError.value = getErrorMessage(err, 'Failed to leave workspace.');
  } finally {
    isLeaving.value = false;
  }
}

async function handleDeleteWorkspace(): Promise<void> {
  deleteWorkspaceError.value = null;
  const slug = activeSlug.value;
  if (!slug || !isOwner.value || isDeletingWorkspace.value) return;

  if (deleteConfirmSlug.value.trim() !== slug) {
    deleteWorkspaceError.value = `Type "${slug}" exactly to confirm deletion.`;
    return;
  }

  isDeletingWorkspace.value = true;
  try {
    await workspaceStore.deleteWorkspace(slug, deleteConfirmSlug.value.trim());
    showDeleteWorkspaceModal.value = false;
    toast.success(`Workspace "${slug}" permanently deleted.`);
    await router.push('/workspaces');
  } catch (err: unknown) {
    deleteWorkspaceError.value = getErrorMessage(err, 'Failed to delete workspace.');
  } finally {
    isDeletingWorkspace.value = false;
  }
}

async function handleInviteMember(): Promise<void> {
  const slug = activeSlug.value;
  const email = inviteEmail.value.trim();
  if (!slug) {
    toast.error('No active workspace selected.');
    return;
  }
  if (!email) {
    toast.error('Email is required.');
    return;
  }

  isInviting.value = true;
  try {
    await workspaceStore.inviteMember(slug, email, inviteRole.value);
    toast.success(`Invitation sent to ${email} as ${inviteRole.value}.`);
    inviteEmail.value = '';
    inviteRole.value = 'member';
    showInviteModal.value = false;
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to send invitation');
  } finally {
    isInviting.value = false;
  }
}

async function handleRoleChange(member: MemberDetail, nextRole: WorkspaceRole): Promise<void> {
  const slug = activeSlug.value;
  if (!slug || !workspaceStore.isOwnerOrAdmin) return;
  const userId = getMemberId(member);
  busyMemberId.value = userId;
  try {
    await workspaceStore.updateMemberRole(slug, userId, nextRole);
    toast.success(`Updated role for ${getMemberName(member)} to ${nextRole}.`);
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to update role');
  } finally {
    busyMemberId.value = null;
  }
}

async function handleRemoveMember(member: MemberDetail): Promise<void> {
  const slug = activeSlug.value;
  if (!slug || !workspaceStore.isOwnerOrAdmin) return;
  const userId = getMemberId(member);
  busyMemberId.value = userId;
  try {
    await workspaceStore.removeMember(slug, userId);
    toast.success(`Removed ${getMemberName(member)} from workspace.`);
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to remove member');
  } finally {
    busyMemberId.value = null;
  }
}

async function handleCancelInvitation(invitationId: string): Promise<void> {
  const slug = activeSlug.value;
  if (!slug || !workspaceStore.isOwnerOrAdmin) return;
  busyInvitationId.value = invitationId;
  try {
    await workspaceStore.cancelInvitation(slug, invitationId);
    toast.info('Invitation canceled.');
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to cancel invitation');
  } finally {
    busyInvitationId.value = null;
  }
}
</script>

<template>
  <AppLayout>
    <div class="flex flex-col w-full pb-16">
      <!-- Breadcrumb & Header -->
      <div class="py-4 border-b border-outline-variant/10 flex flex-wrap items-center justify-between gap-4">
        <div>
          <div class="flex items-center gap-2 text-xs text-on-surface-variant font-mono mb-1">
            <button
              type="button"
              @click="router.push('/workspaces')"
              class="inline-flex items-center gap-1 hover:text-primary transition-colors cursor-pointer"
            >
              <ArrowLeft class="w-3.5 h-3.5 shrink-0" />
              <span>Workspaces</span>
            </button>
            <span>/</span>
            <span>{{ workspaceStore.activeWorkspaceName }}</span>
            <span>/</span>
            <span>Settings</span>
          </div>
          <h1 class="text-xl font-bold text-on-surface">Workspace Settings &amp; Membership</h1>
        </div>

        <button
          v-if="workspaceStore.isOwnerOrAdmin"
          type="button"
          @click="showInviteModal = true"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 shadow-md transition-all cursor-pointer"
        >
          <UserPlus class="w-3.5 h-3.5 shrink-0" />
          <span>Invite Member</span>
        </button>
      </div>

      <!-- Settings Cards Grid -->
      <div class="relative flex flex-col gap-6 mt-6 max-w-4xl">
        <LoadingSpinner v-if="isLoadingDetails && workspaceStore.members.length === 0" size="md" label="Loading workspace details..." />

        <!-- 1. Workspace Profile -->
        <form
          @submit.prevent="handleSaveWorkspaceSettings"
          class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-on-surface">Workspace Tenancy Information</h3>
            <div class="flex items-center gap-2">
              <span class="px-2.5 py-0.5 rounded-full bg-surface-container text-[11px] font-mono text-on-surface-variant capitalize">
                Role: {{ workspaceStore.currentRole || 'member' }}
              </span>
              <button
                v-if="workspaceStore.isOwnerOrAdmin"
                type="submit"
                data-testid="save-workspace-settings-btn"
                :disabled="isSavingSettings"
                class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors cursor-pointer disabled:opacity-60"
              >
                <LoadingSpinner v-if="isSavingSettings" size="xs" />
                <Save v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Save Changes</span>
              </button>
            </div>
          </div>

          <p
            v-if="settingsError"
            data-testid="workspace-settings-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ settingsError }}
          </p>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            <div>
              <label for="ws-name-input" class="block text-outline mb-1.5">Workspace Name</label>
              <input
                id="ws-name-input"
                v-model="workspaceName"
                type="text"
                maxlength="100"
                :readonly="!workspaceStore.isOwnerOrAdmin"
                :disabled="isSavingSettings"
                class="w-full px-3 py-2 rounded-xl border border-outline-variant/25 focus:outline-none focus:border-primary"
                :class="workspaceStore.isOwnerOrAdmin ? 'bg-surface-container text-on-surface' : 'bg-surface-container-low text-on-surface-variant'"
              />
            </div>

            <div>
              <label for="ws-slug-input" class="block text-outline mb-1.5">Tenancy Slug</label>
              <input
                id="ws-slug-input"
                :value="activeSlug"
                disabled
                class="w-full bg-surface-container-low text-outline font-mono px-3 py-2 rounded-xl border border-outline-variant/20 cursor-not-allowed"
              />
            </div>

            <div class="sm:col-span-2">
              <label for="ws-logo-input" class="block text-outline mb-1.5">Logo URL (optional)</label>
              <input
                id="ws-logo-input"
                v-model="workspaceLogoUrl"
                type="url"
                maxlength="500"
                placeholder="https://example.com/logo.png"
                :readonly="!workspaceStore.isOwnerOrAdmin"
                :disabled="isSavingSettings"
                class="w-full px-3 py-2 rounded-xl border border-outline-variant/25 focus:outline-none focus:border-primary font-mono"
                :class="workspaceStore.isOwnerOrAdmin ? 'bg-surface-container text-on-surface' : 'bg-surface-container-low text-on-surface-variant'"
              />
            </div>
          </div>
        </form>

        <!-- 2. Team Members & Roles -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Active Team Members</h3>
              <p class="text-xs text-on-surface-variant mt-0.5">Role-based access control (RBAC) enforced per tenancy</p>
            </div>
            <span class="text-xs font-mono text-outline">{{ workspaceStore.members.length }} Members</span>
          </div>

          <div class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead>
                <tr class="border-b border-outline-variant/15 text-outline text-[11px] font-mono">
                  <th class="py-2.5 px-3">Member</th>
                  <th class="py-2.5 px-3">Email</th>
                  <th class="py-2.5 px-3">Role</th>
                  <th v-if="workspaceStore.isOwnerOrAdmin" class="py-2.5 px-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-outline-variant/10 text-on-surface">
                <tr v-for="m in workspaceStore.members" :key="getMemberId(m)" class="hover:bg-surface-container-low transition-colors">
                  <td class="py-3 px-3 flex items-center gap-2.5">
                    <div class="w-7 h-7 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[11px] shrink-0 overflow-hidden">
                      <img
                        v-if="m.avatarUrl || m.avatar_url"
                        :src="(m.avatarUrl || m.avatar_url)!"
                        :alt="getMemberName(m)"
                        class="w-full h-full object-cover"
                      />
                      <span v-else>{{ getMemberInitials(m) }}</span>
                    </div>
                    <span class="font-medium truncate">{{ getMemberName(m) }}</span>
                  </td>
                  <td class="py-3 px-3 font-mono text-outline">{{ m.email }}</td>
                  <td class="py-3 px-3">
                    <select
                      v-if="workspaceStore.isOwnerOrAdmin && getMemberId(m) !== authStore.user?.id"
                      :value="m.role"
                      :disabled="busyMemberId === getMemberId(m)"
                      @change="handleRoleChange(m, ($event.target as HTMLSelectElement).value as WorkspaceRole)"
                      class="px-2 py-1 rounded-lg bg-surface-container border border-outline-variant/20 text-[11px] font-mono capitalize focus:outline-none focus:ring-1 focus:ring-primary"
                    >
                      <option value="owner">owner</option>
                      <option value="admin">admin</option>
                      <option value="member">member</option>
                      <option value="viewer">viewer</option>
                    </select>
                    <span v-else class="px-2 py-0.5 rounded-full text-[10px] font-mono font-medium capitalize bg-surface-container text-on-surface-variant">
                      {{ m.role }}
                    </span>
                  </td>
                  <td v-if="workspaceStore.isOwnerOrAdmin" class="py-3 px-3 text-right">
                    <button
                      v-if="getMemberId(m) !== authStore.user?.id"
                      type="button"
                      :disabled="busyMemberId === getMemberId(m)"
                      @click="handleRemoveMember(m)"
                      class="text-outline hover:text-error transition-colors p-1 cursor-pointer disabled:opacity-50"
                      title="Remove Member"
                      aria-label="Remove Member"
                    >
                      <LoadingSpinner v-if="busyMemberId === getMemberId(m)" size="xs" />
                      <Trash2 v-else class="w-4 h-4 shrink-0" />
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- 3. Pending Invitations (owner/admin) -->
        <div
          v-if="workspaceStore.isOwnerOrAdmin && workspaceStore.invitations.length > 0"
          class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4"
        >
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-semibold text-on-surface flex items-center gap-2">
              <Mail class="w-4 h-4 text-primary shrink-0" />
              <span>Pending Invitations</span>
            </h3>
            <span class="text-xs font-mono text-outline">{{ workspaceStore.invitations.length }} Pending</span>
          </div>

          <div class="divide-y divide-outline-variant/10">
            <div
              v-for="inv in workspaceStore.invitations"
              :key="inv.id"
              class="py-3 flex items-center justify-between gap-3 text-xs"
            >
              <div class="flex flex-col min-w-0">
                <span class="font-medium text-on-surface truncate">
                  {{ inv.invitee_email || inv.inviteeEmail || inv.invitee_name || inv.inviteeName }}
                </span>
                <span class="text-[11px] font-mono text-outline capitalize">
                  Role: {{ inv.role }} · Status: {{ inv.status }}
                </span>
              </div>

              <button
                type="button"
                :disabled="busyInvitationId === inv.id"
                @click="handleCancelInvitation(inv.id)"
                class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-surface-container hover:bg-error-container/20 text-outline hover:text-error text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="busyInvitationId === inv.id" size="xs" />
                <X v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Cancel</span>
              </button>
            </div>
          </div>
        </div>

        <!-- 4. Workspace Danger Zone -->
        <div class="p-6 rounded-2xl bg-error-container/10 border border-error/30 shadow-sm flex flex-col gap-4">
          <div class="flex items-center gap-2 text-error">
            <ShieldAlert class="w-4 h-4 shrink-0" />
            <h3 class="text-sm font-semibold">Danger Zone</h3>
          </div>

          <!-- Leave Workspace -->
          <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3 pt-2 border-t border-error/20">
            <div>
              <p class="text-xs font-semibold text-on-surface">Leave Workspace</p>
              <p class="text-[11px] text-on-surface-variant">
                Remove yourself from this workspace. Sole remaining owners must transfer ownership before leaving.
              </p>
            </div>
            <button
              type="button"
              data-testid="leave-workspace-btn"
              @click="leaveError = null; showLeaveModal = true"
              class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl border border-error/40 text-error hover:bg-error/10 text-xs font-semibold transition-colors cursor-pointer shrink-0 self-start sm:self-center"
            >
              <LogOut class="w-3.5 h-3.5 shrink-0" />
              <span>Leave Workspace</span>
            </button>
          </div>

          <!-- Delete Workspace (Owner Only) -->
          <div
            v-if="isOwner"
            class="flex flex-col sm:flex-row sm:items-center justify-between gap-3 pt-3 border-t border-error/20"
          >
            <div>
              <p class="text-xs font-semibold text-error">Delete Workspace</p>
              <p class="text-[11px] text-on-surface-variant">
                Permanently delete <span class="font-mono font-semibold">{{ activeSlug }}</span> and all nested projects, columns, cycles, and issues.
              </p>
            </div>
            <button
              type="button"
              data-testid="delete-workspace-btn"
              @click="deleteConfirmSlug = ''; deleteWorkspaceError = null; showDeleteWorkspaceModal = true"
              class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-error text-on-error hover:bg-error/90 text-xs font-semibold transition-colors cursor-pointer shrink-0 self-start sm:self-center"
            >
              <Trash2 class="w-3.5 h-3.5 shrink-0" />
              <span>Delete Workspace</span>
            </button>
          </div>
        </div>
      </div>

      <!-- Leave Workspace Confirmation Modal -->
      <div v-if="showLeaveModal" class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4">
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Leave Workspace"
          data-testid="leave-workspace-modal"
          class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4"
        >
          <div class="flex items-start justify-between">
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Leave "{{ workspaceStore.activeWorkspaceName }}"?</h3>
              <p class="text-xs text-on-surface-variant mt-1">
                You will lose access to all projects and boards in this workspace until re-invited.
              </p>
            </div>
            <button
              type="button"
              @click="showLeaveModal = false"
              class="text-outline hover:text-on-surface p-1 cursor-pointer"
              title="Close modal"
              aria-label="Close modal"
            >
              <X class="w-4 h-4 shrink-0" />
            </button>
          </div>

          <p
            v-if="leaveError"
            data-testid="leave-workspace-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ leaveError }}
          </p>

          <div class="flex gap-2 pt-1">
            <button
              type="button"
              @click="showLeaveModal = false"
              :disabled="isLeaving"
              class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="button"
              data-testid="confirm-leave-workspace-btn"
              :disabled="isLeaving"
              @click="handleLeaveWorkspace"
              class="flex-1 flex items-center justify-center gap-1.5 py-2 px-3 rounded-xl bg-error text-on-error text-xs font-semibold hover:bg-error/90 cursor-pointer disabled:opacity-60"
            >
              <LoadingSpinner v-if="isLeaving" size="xs" />
              <span>Leave Workspace</span>
            </button>
          </div>
        </div>
      </div>

      <!-- Delete Workspace Confirmation Modal -->
      <div v-if="showDeleteWorkspaceModal" class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4">
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Delete Workspace"
          data-testid="delete-workspace-modal"
          class="bg-surface-container-low border border-error/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4"
        >
          <div class="flex items-start justify-between">
            <div>
              <h3 class="text-sm font-semibold text-error">Delete Workspace Permanently</h3>
              <p class="text-xs text-on-surface-variant mt-1">
                Type <span class="font-mono font-bold text-on-surface">{{ activeSlug }}</span> to confirm permanent deletion.
              </p>
            </div>
            <button
              type="button"
              @click="showDeleteWorkspaceModal = false"
              class="text-outline hover:text-on-surface p-1 cursor-pointer"
              title="Close modal"
              aria-label="Close modal"
            >
              <X class="w-4 h-4 shrink-0" />
            </button>
          </div>

          <p
            v-if="deleteWorkspaceError"
            data-testid="delete-workspace-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ deleteWorkspaceError }}
          </p>

          <form @submit.prevent="handleDeleteWorkspace" class="space-y-3 text-xs">
            <input
              v-model="deleteConfirmSlug"
              type="text"
              data-testid="delete-workspace-confirm-input"
              :disabled="isDeletingWorkspace"
              :placeholder="activeSlug"
              class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-error font-mono"
            />
            <div class="flex gap-2">
              <button
                type="button"
                @click="showDeleteWorkspaceModal = false"
                :disabled="isDeletingWorkspace"
                class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface cursor-pointer"
              >
                Cancel
              </button>
              <button
                type="submit"
                data-testid="confirm-delete-workspace-btn"
                :disabled="isDeletingWorkspace || deleteConfirmSlug.trim() !== activeSlug"
                class="flex-1 flex items-center justify-center gap-1.5 py-2 px-3 rounded-xl bg-error text-on-error text-xs font-semibold hover:bg-error/90 cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="isDeletingWorkspace" size="xs" />
                <span>Delete Permanently</span>
              </button>
            </div>
          </form>
        </div>
      </div>

      <!-- Invite Member Modal -->
      <div v-if="showInviteModal" class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4">
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Invite Workspace Contributor"
          class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4"
        >
          <div class="flex items-start justify-between">
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Invite Workspace Contributor</h3>
              <p class="text-[11px] text-on-surface-variant">An in-app invitation will be sent to the user</p>
            </div>
            <button
              type="button"
              @click="showInviteModal = false"
              class="text-outline hover:text-on-surface p-1 cursor-pointer"
              title="Close modal"
              aria-label="Close modal"
            >
              <X class="w-4 h-4 shrink-0" />
            </button>
          </div>

          <form @submit.prevent="handleInviteMember" class="space-y-3.5 text-xs">
            <div>
              <label class="block text-outline mb-1">Email Address</label>
              <input
                v-model="inviteEmail"
                type="email"
                required
                :disabled="isInviting"
                placeholder="colleague@company.com"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary"
              />
            </div>

            <div>
              <label class="block text-outline mb-1">Assigned Role</label>
              <select
                v-model="inviteRole"
                :disabled="isInviting"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none capitalize"
              >
                <option value="admin">Admin</option>
                <option value="member">Member</option>
                <option value="viewer">Viewer</option>
              </select>
            </div>

            <div class="flex gap-2 pt-2">
              <button
                type="button"
                @click="showInviteModal = false"
                :disabled="isInviting"
                class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-all cursor-pointer"
              >
                Cancel
              </button>
              <button
                type="submit"
                :disabled="isInviting"
                class="flex-1 flex items-center justify-center gap-1.5 py-2 px-3 rounded-xl bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all cursor-pointer disabled:opacity-60"
              >
                <LoadingSpinner v-if="isInviting" size="xs" />
                <span>Send Invite</span>
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  </AppLayout>
</template>
