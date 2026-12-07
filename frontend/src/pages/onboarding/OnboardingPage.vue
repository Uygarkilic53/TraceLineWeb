<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted } from 'vue';
import { useRouter } from 'vue-router';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useAuthStore } from '@/stores/authStore';
import { useToast } from '@/composables/useToast';
import {
  getInitials,
  getInviterName,
  getInviterAvatar,
  getInvitationWorkspaceName,
  formatWorkspaceRole,
  workspaceRoleBadgeClass,
} from '@/composables/useInvitationDisplay';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import TracelineIcon from '@/components/TracelineIcon.vue';
import type { WorkspaceInvitation } from '@/types/schema';
import { ArrowRight, Sparkles, Bell, Check, X, LogOut } from 'lucide-vue-next';

const router = useRouter();
const workspaceStore = useWorkspaceStore();
const authStore = useAuthStore();
const toast = useToast();

const name = ref('');
const slug = ref('');
const isSlugManuallyEdited = ref(false);
const isSubmitting = ref(false);
const errorMessage = ref<string | null>(null);
const processingInvitationId = ref<string | null>(null);
const processingAction = ref<'accept' | 'decline' | null>(null);

let notificationIntervalId: number | null = null;

onMounted(() => {
  void workspaceStore.fetchNotifications();
  notificationIntervalId = window.setInterval(() => {
    void workspaceStore.fetchNotifications();
  }, 4000);
});

onUnmounted(() => {
  if (notificationIntervalId !== null) {
    window.clearInterval(notificationIntervalId);
    notificationIntervalId = null;
  }
});

async function handleAcceptInvitation(inv: WorkspaceInvitation): Promise<void> {
  if (processingInvitationId.value) return;

  processingInvitationId.value = inv.id;
  processingAction.value = 'accept';
  try {
    const res = await workspaceStore.acceptInvitation(inv.id);
    toast.success(`Joined workspace ${res.workspace.name}!`);
    router.push(`/w/${res.workspace.slug}`);
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : 'Failed to accept invitation';
    toast.error(msg);
  } finally {
    processingInvitationId.value = null;
    processingAction.value = null;
  }
}

async function handleDeclineInvitation(inv: WorkspaceInvitation): Promise<void> {
  if (processingInvitationId.value) return;

  processingInvitationId.value = inv.id;
  processingAction.value = 'decline';
  try {
    await workspaceStore.declineInvitation(inv.id);
    toast.info(`Declined invitation to ${getInvitationWorkspaceName(inv)}.`);
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : 'Failed to decline invitation';
    toast.error(msg);
  } finally {
    processingInvitationId.value = null;
    processingAction.value = null;
  }
}

function slugify(text: string): string {
  return text
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

watch(
  () => name.value,
  (val) => {
    if (!isSlugManuallyEdited.value) {
      slug.value = slugify(val);
    }
  }
);

function onSlugInput(): void {
  isSlugManuallyEdited.value = true;
  slug.value = slugify(slug.value);
}

async function handleCreateWorkspace(): Promise<void> {
  const trimmedName = name.value.trim();
  const trimmedSlug = slug.value.trim();

  if (!trimmedName) {
    errorMessage.value = 'Workspace name is required.';
    return;
  }

  if (!trimmedSlug || trimmedSlug.length < 2) {
    errorMessage.value = 'Slug must be at least 2 characters (alphanumeric and hyphens).';
    return;
  }

  errorMessage.value = null;
  isSubmitting.value = true;

  try {
    const ws = await workspaceStore.createWorkspace(trimmedName, trimmedSlug);
    toast.success(`Welcome to ${ws.name}!`);
    router.push(`/w/${ws.slug}`);
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : 'Failed to create workspace';
  } finally {
    isSubmitting.value = false;
  }
}

function handleSkip(): void {
  if (isSubmitting.value) return;
  workspaceStore.skipOnboarding();
  router.push('/board');
}

async function handleSignOut(): Promise<void> {
  await authStore.logout();
  router.push('/auth');
}
</script>

<template>
  <div class="min-h-screen bg-surface flex flex-col items-center justify-center p-6 text-on-surface relative">
    <div class="fixed top-4 right-4 z-20 flex items-center gap-3">
      <span class="hidden sm:inline text-xs text-on-surface-variant">
        Signed in as <span class="font-medium text-on-surface">{{ authStore.userEmail || authStore.displayName }}</span>
      </span>
      <button
        type="button"
        data-testid="onboarding-signout-btn"
        @click="handleSignOut"
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-surface-container-low hover:bg-surface-container-high border border-outline-variant/25 text-xs font-medium text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer"
      >
        <LogOut class="w-3.5 h-3.5 shrink-0" />
        <span>Sign Out</span>
      </button>
    </div>
    <div class="w-full max-w-md flex flex-col gap-8 animate-in fade-in duration-300">
      <!-- Brand & Welcome Hero -->
      <div class="flex flex-col items-center text-center gap-3">
        <div class="p-3 rounded-2xl bg-surface-container-high border border-outline-variant/20 shadow-sm">
          <TracelineIcon :size="40" :badge="true" />
        </div>
        <div class="flex items-center gap-1.5 px-3 py-1 rounded-full bg-primary-container/20 text-primary text-xs font-medium">
          <Sparkles class="w-3.5 h-3.5 shrink-0" />
          <span>Quick Onboarding</span>
        </div>
        <h1 class="text-2xl font-bold tracking-tight text-on-surface">
          Create your workspace
        </h1>
        <p class="text-xs text-on-surface-variant max-w-sm leading-relaxed">
          Welcome to Traceline, {{ authStore.displayName }}. Set up a tenant workspace to begin managing issues and real-time sprint cycles.
        </p>
      </div>

      <!-- Pending Workspace Invitations Card -->
      <div
        v-if="workspaceStore.notifications.length > 0"
        class="p-5 rounded-2xl bg-surface-container-low border border-primary/30 shadow-xl flex flex-col gap-3"
      >
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2">
            <Bell class="w-4 h-4 shrink-0 text-primary" />
            <h2 class="text-xs font-semibold text-on-surface">Pending Workspace Invitations</h2>
          </div>
          <span class="px-1.5 py-0.5 rounded-md bg-primary-container text-on-primary-container text-[10px] font-mono font-semibold">
            {{ workspaceStore.notifications.length }}
          </span>
        </div>

        <ul class="divide-y divide-outline-variant/15">
          <li
            v-for="inv in workspaceStore.notifications"
            :key="inv.id"
            class="py-3 first:pt-1 last:pb-0 flex flex-col gap-2.5"
          >
            <div class="flex items-start gap-2.5 min-w-0">
              <div class="w-8 h-8 rounded-full bg-primary-container text-on-primary-container font-semibold text-xs flex items-center justify-center shrink-0 overflow-hidden border border-outline-variant/20">
                <img
                  v-if="getInviterAvatar(inv)"
                  :src="getInviterAvatar(inv) || ''"
                  :alt="getInviterName(inv)"
                  class="w-full h-full object-cover"
                />
                <span v-else>{{ getInitials(getInviterName(inv)) }}</span>
              </div>

              <div class="flex-1 min-w-0">
                <p class="text-xs text-on-surface leading-snug">
                  <span class="font-semibold">{{ getInviterName(inv) }}</span>
                  invited you to workspace
                  <span class="font-semibold text-primary">{{ getInvitationWorkspaceName(inv) }}</span>
                </p>
                <span
                  class="inline-block mt-1 px-2 py-0.5 rounded-full text-[10px] font-medium"
                  :class="workspaceRoleBadgeClass(inv.role)"
                >
                  {{ formatWorkspaceRole(inv.role) }}
                </span>
              </div>
            </div>

            <div class="flex items-center justify-end gap-2">
              <button
                type="button"
                @click="handleDeclineInvitation(inv)"
                :disabled="processingInvitationId === inv.id"
                class="flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-surface-container hover:bg-surface-container-high text-on-surface-variant hover:text-on-surface text-xs font-medium border border-outline-variant/20 transition-colors cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner
                  v-if="processingInvitationId === inv.id && processingAction === 'decline'"
                  size="xs"
                />
                <X v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Decline</span>
              </button>

              <button
                type="button"
                @click="handleAcceptInvitation(inv)"
                :disabled="processingInvitationId === inv.id"
                class="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-primary text-on-primary hover:bg-primary/90 text-xs font-semibold transition-colors shadow cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner
                  v-if="processingInvitationId === inv.id && processingAction === 'accept'"
                  size="xs"
                />
                <Check v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Accept</span>
              </button>
            </div>
          </li>
        </ul>
      </div>

      <!-- Creation Card -->
      <div class="p-6 rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-xl flex flex-col gap-5">
        <!-- Error Alert -->
        <div
          v-if="errorMessage"
          class="p-3 rounded-lg bg-error-container/20 border border-error/30 text-error text-xs"
        >
          {{ errorMessage }}
        </div>

        <form @submit.prevent="handleCreateWorkspace" class="flex flex-col gap-4">
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5">Workspace Name</label>
            <div class="relative">
              <input
                v-model="name"
                :disabled="isSubmitting"
                type="text"
                required
                placeholder="e.g. Acme Engineering"
                class="w-full px-3.5 py-2.5 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5">Workspace URL Slug</label>
            <div class="flex items-center rounded-lg bg-surface border border-outline-variant/30 overflow-hidden focus-within:ring-1 focus-within:ring-primary focus-within:border-primary transition-all">
              <span class="px-3 py-2.5 text-xs text-outline font-mono bg-surface-container-high/50 border-r border-outline-variant/20 select-none">
                /w/
              </span>
              <input
                v-model="slug"
                @input="onSlugInput"
                :disabled="isSubmitting"
                type="text"
                required
                placeholder="acme-engineering"
                class="w-full px-3 py-2.5 bg-transparent text-xs text-on-surface font-mono focus:outline-none placeholder:text-outline"
              />
            </div>
            <span class="block text-[11px] text-outline mt-1 font-mono">
              Team members will use this URL to access your boards.
            </span>
          </div>

          <button
            type="submit"
            :disabled="isSubmitting || !name.trim() || !slug.trim()"
            class="flex items-center justify-center gap-2 w-full py-2.5 mt-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
          >
            <LoadingSpinner v-if="isSubmitting" size="xs" />
            <span v-else>Get Started</span>
            <ArrowRight v-if="!isSubmitting" class="w-4 h-4 shrink-0" />
          </button>

          <button
            type="button"
            @click="handleSkip"
            :disabled="isSubmitting"
            class="flex items-center justify-center w-full py-2.5 rounded-lg bg-surface-container hover:bg-surface-container-high text-on-surface-variant hover:text-on-surface text-xs font-medium border border-outline-variant/20 transition-all cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <span>Skip for now</span>
          </button>
        </form>
      </div>
    </div>
  </div>
</template>
