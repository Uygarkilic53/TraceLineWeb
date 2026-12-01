<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useAuthStore } from '@/stores/authStore';
import { useToast } from '@/composables/useToast';
import AppLayout from '@/layouts/AppLayout.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { MemberDetail, WorkspaceRole } from '@/types/schema';
import { UserPlus, Trash2, X, Mail, ArrowLeft } from 'lucide-vue-next';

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

const activeSlug = computed(() => {
  const paramSlug = route.params.slug;
  const resolved = Array.isArray(paramSlug) ? paramSlug[0] : paramSlug;
  return resolved || workspaceStore.activeSlug;
});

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
          <h1 class="text-xl font-bold text-on-surface">Workspace Settings & Membership</h1>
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
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-semibold text-on-surface">Workspace Tenancy Information</h3>
            <span class="px-2.5 py-0.5 rounded-full bg-surface-container text-[11px] font-mono text-on-surface-variant capitalize">
              Role: {{ workspaceStore.currentRole || 'member' }}
            </span>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            <div>
              <label class="block text-outline mb-1.5">Workspace Name</label>
              <input
                :value="workspaceStore.activeWorkspaceName"
                readonly
                class="w-full bg-surface-container-low text-on-surface px-3 py-2 rounded-xl border border-outline-variant/20 focus:outline-none"
              />
            </div>

            <div>
              <label class="block text-outline mb-1.5">Tenancy Slug</label>
              <input
                :value="activeSlug"
                disabled
                class="w-full bg-surface-container-low text-outline font-mono px-3 py-2 rounded-xl border border-outline-variant/20 cursor-not-allowed"
              />
            </div>
          </div>
        </div>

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
