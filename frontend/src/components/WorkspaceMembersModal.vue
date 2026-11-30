<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useQueryClient } from '@tanstack/vue-query';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useAuthStore } from '@/stores/authStore';
import { useToast } from '@/composables/useToast';
import { ApiError } from '@/api/client';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import {
  getInitials,
  getInviteeAvatar,
  getInviteeEmail,
  getInviteeName,
  formatWorkspaceRole,
  workspaceRoleBadgeClass,
} from '@/composables/useInvitationDisplay';
import type { MemberDetail, WorkspaceInvitation, WorkspaceRole } from '@/types/schema';
import { Users, X, UserPlus, Trash2, AlertCircle, Clock } from 'lucide-vue-next';

const props = defineProps<{
  isOpen: boolean;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

const workspaceStore = useWorkspaceStore();
const authStore = useAuthStore();
const toast = useToast();
const queryClient = useQueryClient();

const inviteEmail = ref('');
const inviteRole = ref<Exclude<WorkspaceRole, 'owner'>>('member');
const isAdding = ref(false);
const isLoadingRoster = ref(false);
const addError = ref<string | null>(null);

const updatingUserId = ref<string | null>(null);
const removingUserId = ref<string | null>(null);
const confirmRemoveUserId = ref<string | null>(null);
const cancelingInvitationId = ref<string | null>(null);

const members = computed(() => workspaceStore.members);
const pendingInvitations = computed(() =>
  workspaceStore.invitations.filter((inv) => !inv.status || inv.status === 'pending')
);
const ownerCount = computed(() => members.value.filter((m) => m.role === 'owner').length);

function getMemberId(member: MemberDetail): string {
  return member.id || member.user_id || member.userId || '';
}

function matchesUserId(member: MemberDetail, userId: string | undefined): boolean {
  if (!userId) return false;
  return member.id === userId || member.user_id === userId || member.userId === userId;
}

const currentMemberRole = computed<WorkspaceRole | null>(() => {
  if (workspaceStore.currentRole) {
    return workspaceStore.currentRole;
  }
  const uid = authStore.user?.id;
  if (!uid) return null;
  const self = members.value.find((m) => matchesUserId(m, uid));
  return self?.role ?? null;
});

const canManageMembers = computed(
  () => currentMemberRole.value === 'owner' || currentMemberRole.value === 'admin'
);
const isActorOwner = computed(() => currentMemberRole.value === 'owner');

watch(
  () => props.isOpen,
  async (open) => {
    if (!open) return;

    inviteEmail.value = '';
    inviteRole.value = 'member';
    addError.value = null;
    confirmRemoveUserId.value = null;

    const slug = workspaceStore.activeSlug;
    if (slug) {
      isLoadingRoster.value = members.value.length === 0;
      try {
        const wasManager = canManageMembers.value;
        const tasks: Promise<unknown>[] = [workspaceStore.fetchWorkspaceDetails(slug)];
        if (wasManager) {
          tasks.push(workspaceStore.fetchWorkspaceInvitations(slug));
        }
        await Promise.all(tasks);
        if (!wasManager && canManageMembers.value) {
          await workspaceStore.fetchWorkspaceInvitations(slug);
        }
      } catch {
        // Keep existing members if refresh fails
      } finally {
        isLoadingRoster.value = false;
      }
    }
  }
);

function handleClose(): void {
  if (isAdding.value || updatingUserId.value || removingUserId.value || cancelingInvitationId.value) return;
  emit('close');
}

function getMemberName(member: MemberDetail): string {
  return member.fullName || member.full_name || member.email;
}

function getMemberAvatar(member: MemberDetail): string | null {
  return member.avatarUrl || member.avatar_url || null;
}

function getMemberInitials(member: MemberDetail): string {
  return getInitials(getMemberName(member));
}

function formatRoleLabel(role: WorkspaceRole): string {
  return formatWorkspaceRole(role);
}

function roleBadgeClass(role: WorkspaceRole): string {
  return workspaceRoleBadgeClass(role);
}

function isLastOwner(member: MemberDetail): boolean {
  return member.role === 'owner' && ownerCount.value <= 1;
}

function canEditRole(member: MemberDetail): boolean {
  if (!canManageMembers.value) return false;
  if (!isActorOwner.value && member.role === 'owner') return false;
  return true;
}

function canRemoveMember(member: MemberDetail): boolean {
  if (!canManageMembers.value) return false;
  if (!isActorOwner.value && member.role === 'owner') return false;
  if (isLastOwner(member)) return false;
  return true;
}

function resolveAddMemberError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === 'INVITATION_PENDING') {
      return 'An invitation is already pending for this user.';
    }
    if (err.status === 404 || err.code === 'USER_NOT_FOUND') {
      return 'No registered user found with that email.';
    }
    if (err.status === 409 || err.code === 'ALREADY_MEMBER') {
      return 'This user is already a member of the workspace.';
    }
    return err.message;
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return 'Failed to send invitation.';
}

async function invalidateWorkspaceQuery(slug: string): Promise<void> {
  await queryClient.invalidateQueries({ queryKey: ['workspace', slug] });
}

async function handleAddMember(): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const email = inviteEmail.value.trim();

  if (!slug) {
    addError.value = 'No active workspace selected.';
    return;
  }

  if (!email) {
    addError.value = 'Please enter a valid email address.';
    return;
  }

  addError.value = null;
  isAdding.value = true;

  try {
    const invitation = await workspaceStore.inviteMember(slug, email, inviteRole.value);
    await invalidateWorkspaceQuery(slug);
    const label = getInviteeName(invitation, email);
    inviteEmail.value = '';
    inviteRole.value = 'member';
    toast.success(`Invitation sent to ${label}.`);
  } catch (err: unknown) {
    addError.value = resolveAddMemberError(err);
  } finally {
    isAdding.value = false;
  }
}

async function handleCancelInvitation(invitation: WorkspaceInvitation): Promise<void> {
  const slug = workspaceStore.activeSlug;
  if (!slug || cancelingInvitationId.value) return;

  cancelingInvitationId.value = invitation.id;
  try {
    await workspaceStore.cancelInvitation(slug, invitation.id);
    toast.info(`Canceled invitation for ${getInviteeName(invitation)}.`);
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : 'Failed to cancel invitation.';
    toast.error(msg);
  } finally {
    cancelingInvitationId.value = null;
  }
}

async function handleRoleChange(member: MemberDetail, event: Event): Promise<void> {
  const selectEl = event.target as HTMLSelectElement;
  const nextRole = selectEl.value as WorkspaceRole;

  if (nextRole === member.role) return;

  if (isLastOwner(member) && nextRole !== 'owner') {
    selectEl.value = member.role;
    toast.error('The last remaining owner cannot be demoted.');
    return;
  }

  const slug = workspaceStore.activeSlug;
  const memberId = getMemberId(member);
  if (!slug || !memberId) return;

  updatingUserId.value = memberId;
  try {
    const updated = await workspaceStore.updateMemberRole(slug, memberId, nextRole);
    if (matchesUserId(member, authStore.user?.id)) {
      workspaceStore.setCurrentRole(updated.role);
    }
    await invalidateWorkspaceQuery(slug);
    toast.success(`Updated ${getMemberName(updated)} to ${formatRoleLabel(updated.role)}.`);
  } catch (err: unknown) {
    selectEl.value = member.role;
    const msg = err instanceof Error ? err.message : 'Failed to update member role.';
    toast.error(msg);
  } finally {
    updatingUserId.value = null;
  }
}

async function handleConfirmRemove(member: MemberDetail): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const memberId = getMemberId(member);
  if (!slug || !memberId) return;

  if (isLastOwner(member)) {
    confirmRemoveUserId.value = null;
    toast.error('Cannot remove the last remaining owner.');
    return;
  }

  removingUserId.value = memberId;
  try {
    await workspaceStore.removeMember(slug, memberId);
    confirmRemoveUserId.value = null;
    await invalidateWorkspaceQuery(slug);
    toast.success(`Removed ${getMemberName(member)} from the workspace.`);
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : 'Failed to remove member.';
    toast.error(msg);
  } finally {
    removingUserId.value = null;
  }
}
</script>

<template>
  <div v-if="isOpen" class="fixed inset-0 z-50 flex items-center justify-center p-4">
    <!-- Backdrop -->
    <div
      class="fixed inset-0 bg-surface-container-lowest/80 backdrop-blur-sm transition-opacity"
      @click="handleClose"
    ></div>

    <!-- Modal Box -->
    <div
      class="relative z-10 w-full max-w-2xl rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150 flex flex-col max-h-[85vh]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="workspace-members-title"
    >
      <!-- Header -->
      <div class="px-5 sm:px-6 py-4 border-b border-outline-variant/15 flex items-center justify-between bg-surface-container shrink-0">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-8 h-8 rounded-lg bg-primary-container text-on-primary-container flex items-center justify-center shrink-0">
            <Users class="w-4 h-4 shrink-0" />
          </div>
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <h3 id="workspace-members-title" class="text-sm font-semibold text-on-surface truncate">
                Workspace Members
              </h3>
              <span class="px-1.5 py-0.5 rounded-md bg-surface-container-high text-[10px] font-mono text-on-surface-variant">
                {{ members.length }}
              </span>
            </div>
            <p class="text-[11px] text-on-surface-variant truncate">
              Manage access and roles for {{ workspaceStore.activeWorkspaceName }}
            </p>
          </div>
        </div>
        <button
          type="button"
          @click="handleClose"
          :disabled="isAdding || !!updatingUserId || !!removingUserId || !!cancelingInvitationId"
          aria-label="Close modal"
          title="Close modal"
          class="w-7 h-7 rounded-lg flex items-center justify-center text-outline hover:text-on-surface hover:bg-surface-container-high transition-colors shrink-0 cursor-pointer disabled:opacity-50"
        >
          <X class="w-4 h-4 shrink-0" />
        </button>
      </div>

      <!-- Add Member Form (Owner & Admin only) -->
      <form
        v-if="canManageMembers"
        @submit.prevent="handleAddMember"
        class="px-5 sm:px-6 py-4 border-b border-outline-variant/15 bg-surface-container-low shrink-0"
      >
        <label for="add-member-email" class="block text-xs font-medium text-on-surface mb-2">
          Invite Member by Email
        </label>
        <div class="flex flex-col sm:flex-row items-stretch sm:items-center gap-2">
          <input
            id="add-member-email"
            v-model="inviteEmail"
            @input="addError = null"
            :disabled="isAdding"
            type="email"
            required
            placeholder="teammate@company.com"
            class="flex-1 px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline"
            :class="{ 'border-error focus:ring-error focus:border-error': !!addError }"
          />

          <select
            v-model="inviteRole"
            :disabled="isAdding"
            aria-label="Member role"
            class="px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all shrink-0"
          >
            <option value="member">Member</option>
            <option value="admin">Admin</option>
            <option value="viewer">Viewer</option>
          </select>

          <button
            type="submit"
            :disabled="isAdding || !inviteEmail.trim()"
            class="flex items-center justify-center gap-2 px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer shrink-0"
          >
            <LoadingSpinner v-if="isAdding" size="xs" />
            <UserPlus v-else class="w-3.5 h-3.5 shrink-0" />
            <span>Send Invite</span>
          </button>
        </div>

        <!-- Inline Validation / API Error (404 / 409) -->
        <p
          v-if="addError"
          role="alert"
          class="mt-2 flex items-center gap-1.5 text-xs text-error"
        >
          <AlertCircle class="w-3.5 h-3.5 shrink-0" />
          <span>{{ addError }}</span>
        </p>
      </form>

      <!-- Member Roster -->
      <div class="flex-1 overflow-y-auto px-5 sm:px-6 py-4">
        <div v-if="isLoadingRoster" class="py-10 flex items-center justify-center">
          <LoadingSpinner size="md" label="Loading members..." />
        </div>

        <div
          v-else-if="members.length === 0"
          class="py-10 text-center text-xs text-outline"
        >
          No workspace members found.
        </div>

        <ul v-else class="divide-y divide-outline-variant/10">
          <li
            v-for="member in members"
            :key="getMemberId(member) || member.email"
            class="py-3 first:pt-0 last:pb-0 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
          >
            <!-- Member Identity -->
            <div class="flex items-center gap-3 min-w-0">
              <div class="w-9 h-9 rounded-full bg-primary-container text-on-primary-container font-semibold text-xs flex items-center justify-center shrink-0 overflow-hidden border border-outline-variant/20">
                <img
                  v-if="getMemberAvatar(member)"
                  :src="getMemberAvatar(member) || ''"
                  :alt="getMemberName(member)"
                  class="w-full h-full object-cover"
                />
                <span v-else>{{ getMemberInitials(member) }}</span>
              </div>

              <div class="min-w-0">
                <div class="flex items-center gap-1.5 min-w-0">
                  <span class="text-xs font-semibold text-on-surface truncate">
                    {{ getMemberName(member) }}
                  </span>
                  <span
                    v-if="matchesUserId(member, authStore.user?.id)"
                    class="text-[10px] font-mono text-primary shrink-0"
                  >
                    (You)
                  </span>
                </div>
                <p class="text-[11px] text-on-surface-variant font-mono truncate">
                  {{ member.email }}
                </p>
              </div>
            </div>

            <!-- Role & Actions -->
            <div class="flex items-center justify-end gap-2 shrink-0">
              <!-- Inline Role Selector (when editable) -->
              <template v-if="canEditRole(member)">
                <div class="flex items-center gap-1.5">
                  <LoadingSpinner v-if="updatingUserId === getMemberId(member)" size="xs" />

                  <select
                    v-if="!isLastOwner(member)"
                    :value="member.role"
                    @change="handleRoleChange(member, $event)"
                    :disabled="updatingUserId === getMemberId(member) || removingUserId === getMemberId(member)"
                    :aria-label="`Role for ${getMemberName(member)}`"
                    class="px-2.5 py-1 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary transition-all cursor-pointer disabled:opacity-50"
                  >
                    <option v-if="isActorOwner" value="owner">Owner</option>
                    <option value="admin">Admin</option>
                    <option value="member">Member</option>
                    <option value="viewer">Viewer</option>
                  </select>

                  <!-- Guard for last remaining owner -->
                  <span
                    v-else
                    title="The last remaining owner cannot be demoted"
                    class="px-2.5 py-1 rounded-full text-[11px] font-medium cursor-not-allowed"
                    :class="roleBadgeClass(member.role)"
                  >
                    {{ formatRoleLabel(member.role) }}
                  </span>
                </div>
              </template>

              <!-- Read-only Role Badge -->
              <span
                v-else
                class="px-2.5 py-1 rounded-full text-[11px] font-medium"
                :class="roleBadgeClass(member.role)"
              >
                {{ formatRoleLabel(member.role) }}
              </span>

              <!-- Remove Action with Inline Confirmation -->
              <template v-if="canRemoveMember(member)">
                <div
                  v-if="confirmRemoveUserId === getMemberId(member)"
                  class="flex items-center gap-1.5"
                >
                  <button
                    type="button"
                    @click="handleConfirmRemove(member)"
                    :disabled="removingUserId === getMemberId(member)"
                    class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-error text-on-primary text-[11px] font-semibold hover:bg-error/90 transition-colors cursor-pointer disabled:opacity-50"
                  >
                    <LoadingSpinner v-if="removingUserId === getMemberId(member)" size="xs" />
                    <span>Confirm</span>
                  </button>
                  <button
                    type="button"
                    @click="confirmRemoveUserId = null"
                    :disabled="removingUserId === getMemberId(member)"
                    class="px-2.5 py-1 rounded-lg bg-surface-container text-on-surface-variant hover:text-on-surface text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-50"
                  >
                    Cancel
                  </button>
                </div>

                <button
                  v-else
                  type="button"
                  @click="confirmRemoveUserId = getMemberId(member)"
                  :disabled="updatingUserId === getMemberId(member) || !!removingUserId"
                  :title="`Remove ${getMemberName(member)}`"
                  :aria-label="`Remove ${getMemberName(member)}`"
                  class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-error/30 bg-error-container/10 text-error hover:bg-error-container/25 text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-50 shrink-0"
                >
                  <Trash2 class="w-3.5 h-3.5 shrink-0" />
                  <span>Remove</span>
                </button>
              </template>

              <!-- Disabled Remove button indicator for last owner (Owner/Admin view) -->
              <button
                v-else-if="canManageMembers && isLastOwner(member)"
                type="button"
                disabled
                title="Cannot remove the last remaining owner"
                aria-label="Cannot remove the last remaining owner"
                class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-outline-variant/20 text-outline/40 text-[11px] font-medium cursor-not-allowed shrink-0"
              >
                <Trash2 class="w-3.5 h-3.5 shrink-0" />
                <span>Remove</span>
              </button>
            </div>
          </li>
        </ul>

        <!-- Pending Invitations (Owner & Admin only) -->
        <div
          v-if="canManageMembers && pendingInvitations.length > 0"
          class="mt-6 pt-5 border-t border-outline-variant/15"
        >
          <div class="flex items-center justify-between mb-3">
            <div class="flex items-center gap-2">
              <h4 class="text-xs font-semibold text-on-surface">Pending Invitations</h4>
              <span class="px-1.5 py-0.5 rounded-md bg-surface-container-high text-[10px] font-mono text-on-surface-variant">
                {{ pendingInvitations.length }}
              </span>
            </div>
          </div>

          <ul class="divide-y divide-outline-variant/10">
            <li
              v-for="inv in pendingInvitations"
              :key="inv.id"
              class="py-2.5 first:pt-0 last:pb-0 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5"
            >
              <div class="flex items-center gap-3 min-w-0">
                <div class="w-8 h-8 rounded-full bg-surface-container-high text-on-surface-variant font-semibold text-xs flex items-center justify-center shrink-0 overflow-hidden border border-outline-variant/20">
                  <img
                    v-if="getInviteeAvatar(inv)"
                    :src="getInviteeAvatar(inv) || ''"
                    :alt="getInviteeName(inv)"
                    class="w-full h-full object-cover"
                  />
                  <span v-else>{{ getInitials(getInviteeName(inv)) }}</span>
                </div>

                <div class="min-w-0">
                  <p class="text-xs font-semibold text-on-surface truncate">
                    {{ getInviteeName(inv) }}
                  </p>
                  <p v-if="getInviteeEmail(inv)" class="text-[11px] text-on-surface-variant font-mono truncate">
                    {{ getInviteeEmail(inv) }}
                  </p>
                </div>
              </div>

              <div class="flex items-center justify-end gap-2 shrink-0">
                <span
                  class="px-2 py-0.5 rounded-full text-[11px] font-medium"
                  :class="roleBadgeClass(inv.role)"
                >
                  {{ formatRoleLabel(inv.role) }}
                </span>

                <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-amber-500/10 text-amber-400 text-[11px] font-medium border border-amber-500/20">
                  <Clock class="w-3 h-3 shrink-0" />
                  <span>Pending</span>
                </span>

                <button
                  type="button"
                  @click="handleCancelInvitation(inv)"
                  :disabled="cancelingInvitationId === inv.id"
                  title="Cancel invitation"
                  aria-label="Cancel invitation"
                  class="w-7 h-7 rounded-lg flex items-center justify-center text-outline hover:text-error hover:bg-error-container/20 transition-colors cursor-pointer disabled:opacity-50"
                >
                  <LoadingSpinner v-if="cancelingInvitationId === inv.id" size="xs" />
                  <X v-else class="w-4 h-4 shrink-0" />
                </button>
              </div>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>
