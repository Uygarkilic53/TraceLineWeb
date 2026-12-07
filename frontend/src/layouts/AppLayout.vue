<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue';
import { useRoute, useRouter, RouterLink } from 'vue-router';
import { useQuery, useQueryClient } from '@tanstack/vue-query';
import { useAuthStore } from '@/stores/authStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { useToast } from '@/composables/useToast';
import { useCommandPalette } from '@/composables/useCommandPalette';
import { listCycles } from '@/api/cycle';
import {
  getInitials,
  getInviterName,
  getInviterAvatar,
  getInvitationWorkspaceName,
  formatWorkspaceRole,
  workspaceRoleBadgeClass,
} from '@/composables/useInvitationDisplay';
import ToastContainer from '@/components/ToastContainer.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import CreateWorkspaceModal from '@/components/CreateWorkspaceModal.vue';
import CreateProjectModal from '@/components/CreateProjectModal.vue';
import CreateIssueModal from '@/components/CreateIssueModal.vue';
import WorkspaceMembersModal from '@/components/WorkspaceMembersModal.vue';
import CommandPaletteModal from '@/components/CommandPaletteModal.vue';
import TracelineIcon from '@/components/TracelineIcon.vue';
import type { Priority, WorkspaceInvitation } from '@/types/schema';
import {
  Layers,
  ChevronsUpDown,
  Check,
  Plus,
  Search,
  X,
  Sun,
  Moon,
  User,
  Users,
  LogOut,
  Filter,
  Menu,
  Bell,
  Mail,
  Kanban,
  Repeat,
  Activity,
  Building2,
  Cookie,
} from 'lucide-vue-next';

const route = useRoute();
const router = useRouter();
const queryClient = useQueryClient();
const authStore = useAuthStore();
const workspaceStore = useWorkspaceStore();
const boardStore = useBoardStore();
const cookieConsentStore = useCookieConsentStore();
const toast = useToast();

const isMobileSidebarOpen = ref(false);
const isMobileFilterOpen = ref(false);
const isWorkspaceDropdownOpen = ref(false);
const isProfileDropdownOpen = ref(false);
const isNotificationsOpen = ref(false);
const isCreateWorkspaceModalOpen = ref(false);
const isCreateProjectModalOpen = ref(false);
const isCreateIssueModalOpen = ref(false);
const isMembersModalOpen = ref(false);

const commandPalette = useCommandPalette({
  registerGlobalShortcuts: true,
  queryClient,
  router,
  onCreateIssue: () => {
    isCreateIssueModalOpen.value = true;
  },
  onCreateProject: () => {
    isCreateProjectModalOpen.value = true;
  },
  hasOpenOverlay: () =>
    isCreateWorkspaceModalOpen.value ||
    isCreateProjectModalOpen.value ||
    isCreateIssueModalOpen.value ||
    isMembersModalOpen.value,
});

const processingInvitationId = ref<string | null>(null);
const processingAction = ref<'accept' | 'decline' | null>(null);

const workspaceDropdownRef = ref<HTMLElement | null>(null);
const profileDropdownRef = ref<HTMLElement | null>(null);
const notificationDropdownRef = ref<HTMLElement | null>(null);

let syncIntervalId: number | null = null;
let isSyncInFlight = false;

const isBoardRoute = computed(() => {
  return !!route.params.projectId || route.name === 'Board' || route.name === 'BoardBySlug';
});

const { data: projectCycles } = useQuery({
  queryKey: computed(() => ['cycles', workspaceStore.activeSlug, workspaceStore.currentProject?.id || '']),
  queryFn: () => listCycles(workspaceStore.activeSlug, workspaceStore.currentProject!.id),
  enabled: computed(() => isBoardRoute.value && !!workspaceStore.activeSlug && !!workspaceStore.currentProject?.id),
});

const issuesNavTarget = computed(() => {
  const slug = workspaceStore.activeSlug;
  const projId = workspaceStore.currentProject?.id;
  if (slug && projId) return `/w/${slug}/projects/${projId}`;
  if (slug) return `/workspaces/${slug}/board`;
  return '/board';
});

const cyclesNavTarget = computed(() => {
  const slug = workspaceStore.activeSlug;
  return slug ? `/workspaces/${slug}/cycles` : '/cycles';
});

const telemetryNavTarget = computed(() => {
  const slug = workspaceStore.activeSlug;
  return slug ? `/workspaces/${slug}/telemetry` : '/telemetry';
});

const hasActiveFilters = computed(() => {
  const f = boardStore.activeFilters;
  return (
    !!f.searchQuery ||
    f.priority !== null ||
    f.assigneeId !== null ||
    f.cycleId !== null ||
    f.labelIds.length > 0
  );
});

const isLiveConnection = computed(() => boardStore.connectionStatus === 'connected');
const isReconnecting = computed(
  () => boardStore.connectionStatus === 'connecting' || boardStore.connectionStatus === 'reconnecting'
);

const connectionLabel = computed(() => {
  switch (boardStore.connectionStatus) {
    case 'connected':
      return 'Live';
    case 'connecting':
    case 'reconnecting':
      return 'Reconnecting...';
    default:
      return 'Offline';
  }
});

const connectionDotClass = computed(() => {
  switch (boardStore.connectionStatus) {
    case 'connected':
      return 'bg-emerald-400 ws-live-dot';
    case 'connecting':
    case 'reconnecting':
      return 'bg-amber-400 animate-pulse';
    default:
      return 'bg-error/75';
  }
});

function closeMobileSidebar(): void {
  isMobileSidebarOpen.value = false;
}

function toggleWorkspaceDropdown(): void {
  isWorkspaceDropdownOpen.value = !isWorkspaceDropdownOpen.value;
}

function closeWorkspaceDropdown(): void {
  isWorkspaceDropdownOpen.value = false;
}

function toggleProfileDropdown(): void {
  isProfileDropdownOpen.value = !isProfileDropdownOpen.value;
}

function closeProfileDropdown(): void {
  isProfileDropdownOpen.value = false;
}

function toggleNotificationsDropdown(): void {
  isNotificationsOpen.value = !isNotificationsOpen.value;
  if (isNotificationsOpen.value) {
    closeWorkspaceDropdown();
    closeProfileDropdown();
  }
}

function closeNotificationsDropdown(): void {
  isNotificationsOpen.value = false;
}

async function handleAcceptInvitation(inv: WorkspaceInvitation): Promise<void> {
  if (processingInvitationId.value) return;

  const hadActiveWorkspace = !!workspaceStore.activeSlug;
  processingInvitationId.value = inv.id;
  processingAction.value = 'accept';

  try {
    const res = await workspaceStore.acceptInvitation(inv.id);
    await queryClient.invalidateQueries({ queryKey: ['workspaces'] });
    toast.success(`Joined workspace ${res.workspace.name}.`);
    closeNotificationsDropdown();

    if (!hadActiveWorkspace) {
      router.push(`/w/${res.workspace.slug}`);
    }
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : 'Failed to accept invitation.';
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
    const msg = err instanceof Error ? err.message : 'Failed to decline invitation.';
    toast.error(msg);
  } finally {
    processingInvitationId.value = null;
    processingAction.value = null;
  }
}

function handleSelectWorkspace(slug: string): void {
  closeWorkspaceDropdown();
  closeMobileSidebar();
  workspaceStore.switchWorkspaceBySlug(slug);
  void workspaceStore.syncWorkspaceDetails(slug);
  router.push(`/w/${slug}`);
}

function handleOpenCreateWorkspace(): void {
  closeWorkspaceDropdown();
  closeMobileSidebar();
  isCreateWorkspaceModalOpen.value = true;
}

function handleWorkspaceCreated(newSlug: string): void {
  closeMobileSidebar();
  void workspaceStore.syncWorkspaceDetails(newSlug);
  router.push(`/w/${newSlug}`);
}

function handleOpenMembersModal(): void {
  closeMobileSidebar();
  isMembersModalOpen.value = true;
  const slug = workspaceStore.activeSlug;
  if (slug) {
    void workspaceStore.syncWorkspaceDetails(slug);
  }
}

function handleProjectCreated(projectId: string): void {
  closeMobileSidebar();
  const slug = workspaceStore.activeSlug;
  if (slug) {
    router.push(`/w/${slug}/projects/${projectId}`);
  }
}

function handleSelectProject(projectId: string): void {
  closeMobileSidebar();
  const slug = workspaceStore.activeSlug;
  if (slug) {
    router.push(`/w/${slug}/projects/${projectId}`);
  }
}

function handleSearchInput(e: Event): void {
  const val = (e.target as HTMLInputElement).value;
  boardStore.setSearchFilter(val);
}

function handlePriorityChange(e: Event): void {
  const val = (e.target as HTMLSelectElement).value;
  boardStore.setPriorityFilter((val || null) as Priority | null);
}

function handleAssigneeChange(e: Event): void {
  const val = (e.target as HTMLSelectElement).value;
  boardStore.setAssigneeFilter(val || null);
}

function handleCycleChange(e: Event): void {
  const val = (e.target as HTMLSelectElement).value;
  boardStore.setCycleFilter(val || null);
}

function handleLabelChange(e: Event): void {
  const val = (e.target as HTMLSelectElement).value;
  boardStore.setLabelFilter(val ? [val] : []);
}

function handleClearFilters(): void {
  boardStore.resetFilters();
}

function toggleTheme(): void {
  boardStore.toggleTheme();
}

function handleNavigateProfile(): void {
  closeProfileDropdown();
  closeMobileSidebar();
  router.push('/profile');
}

function handleOpenCookiePreferences(): void {
  closeProfileDropdown();
  closeMobileSidebar();
  cookieConsentStore.openPreferencesModal();
}

async function handleLogout(): Promise<void> {
  closeProfileDropdown();
  closeMobileSidebar();
  try {
    await authStore.logout();
    toast.info('Signed out successfully.');
    router.push('/auth');
  } catch {
    router.push('/auth');
  }
}

function handleClickOutside(e: MouseEvent): void {
  if (workspaceDropdownRef.value && !workspaceDropdownRef.value.contains(e.target as Node)) {
    closeWorkspaceDropdown();
  }
  if (profileDropdownRef.value && !profileDropdownRef.value.contains(e.target as Node)) {
    closeProfileDropdown();
  }
  if (notificationDropdownRef.value && !notificationDropdownRef.value.contains(e.target as Node)) {
    closeNotificationsDropdown();
  }
}

async function runSilentSync(): Promise<void> {
  if (isSyncInFlight || !authStore.isAuthenticated) return;
  isSyncInFlight = true;
  try {
    const tasks: Promise<unknown>[] = [
      workspaceStore.fetchNotifications(),
      workspaceStore.syncWorkspaces(),
    ];
    const slug = workspaceStore.activeSlug;
    if (slug) {
      tasks.push(workspaceStore.syncWorkspaceDetails(slug));
      if (workspaceStore.isOwnerOrAdmin) {
        tasks.push(workspaceStore.fetchWorkspaceInvitations(slug));
      }
    }
    await Promise.all(tasks);
  } finally {
    isSyncInFlight = false;
  }
}

function handleWindowFocus(): void {
  void runSilentSync();
}

function handleVisibilityChange(): void {
  if (document.visibilityState === 'visible') {
    void runSilentSync();
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside);
  window.addEventListener('focus', handleWindowFocus);
  document.addEventListener('visibilitychange', handleVisibilityChange);
  void runSilentSync();
  syncIntervalId = window.setInterval(() => {
    void runSilentSync();
  }, 4000);
});

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside);
  window.removeEventListener('focus', handleWindowFocus);
  document.removeEventListener('visibilitychange', handleVisibilityChange);
  if (syncIntervalId !== null) {
    window.clearInterval(syncIntervalId);
    syncIntervalId = null;
  }
});
</script>

<template>
  <div class="bg-surface font-body text-on-surface antialiased min-h-screen">
    <ToastContainer />

    <!-- Modals -->
    <CreateWorkspaceModal
      :is-open="isCreateWorkspaceModalOpen"
      @close="isCreateWorkspaceModalOpen = false"
      @created="handleWorkspaceCreated"
    />
    <CreateProjectModal
      :is-open="isCreateProjectModalOpen"
      @close="isCreateProjectModalOpen = false"
      @created="handleProjectCreated"
    />
    <CreateIssueModal
      :is-open="isCreateIssueModalOpen"
      @close="isCreateIssueModalOpen = false"
    />
    <WorkspaceMembersModal
      :is-open="isMembersModalOpen"
      @close="isMembersModalOpen = false"
    />
    <CommandPaletteModal
      :is-open="commandPalette.isOpen.value"
      @close="commandPalette.close()"
      @create-issue="isCreateIssueModalOpen = true"
      @create-project="isCreateProjectModalOpen = true"
    />

    <!-- Mobile Sidebar Backdrop Overlay -->
    <div
      v-if="isMobileSidebarOpen"
      class="fixed inset-0 bg-surface-container-lowest/80 backdrop-blur-sm z-40 lg:hidden transition-opacity"
      @click="closeMobileSidebar"
    ></div>

    <!-- Left Sidebar (Responsive Drawer on mobile/tablet, Fixed on lg+) -->
    <aside
      class="fixed left-0 top-0 h-full w-64 bg-surface-container-lowest z-50 lg:z-40 flex flex-col justify-between shadow-[0_1px_8px_rgba(0,0,0,0.04)] border-r border-outline-variant/15 transition-transform duration-200 ease-in-out"
      :class="[isMobileSidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0']"
    >
      <div class="flex flex-col min-h-0">
        <!-- Brand Header -->
        <div class="h-16 px-5 flex items-center justify-between border-b border-outline-variant/10 shrink-0">
          <div
            class="flex items-center gap-2.5 cursor-pointer"
            @click="workspaceStore.activeSlug ? router.push(`/w/${workspaceStore.activeSlug}`) : router.push('/board')"
          >
            <TracelineIcon :size="28" :badge="true" />
            <div class="flex flex-col">
              <span class="font-bold text-sm tracking-tight text-on-surface">Traceline</span>
            </div>
          </div>

          <!-- Close sidebar button on mobile -->
          <button
            @click="closeMobileSidebar"
            class="lg:hidden w-7 h-7 rounded-lg flex items-center justify-center text-outline hover:text-on-surface hover:bg-surface-container transition-colors"
            title="Close navigation"
            aria-label="Close navigation"
          >
            <X class="w-4 h-4 shrink-0" />
          </button>
        </div>

        <!-- Workspace Quick Switcher Dropdown -->
        <div class="px-3 py-2.5 relative shrink-0" ref="workspaceDropdownRef">
          <button
            @click.stop="toggleWorkspaceDropdown"
            class="w-full flex items-center justify-between px-3 py-2 rounded-lg bg-surface-container-low hover:bg-surface-container transition-colors group text-left cursor-pointer border border-outline-variant/10"
            aria-haspopup="true"
            :aria-expanded="isWorkspaceDropdownOpen"
          >
            <div class="flex items-center gap-2.5 min-w-0">
              <div class="w-6 h-6 rounded bg-primary-container text-on-primary-container flex items-center justify-center shrink-0">
                <Layers class="w-3.5 h-3.5" />
              </div>
              <div class="flex flex-col items-start min-w-0">
                <span class="text-xs font-semibold text-on-surface truncate w-32">
                  {{ workspaceStore.activeSlug ? workspaceStore.activeWorkspaceName : 'No Workspace' }}
                </span>
                <span class="text-[10px] text-on-surface-variant font-mono">
                  {{ workspaceStore.activeSlug ? `/w/${workspaceStore.activeSlug}` : 'Create or join' }}
                </span>
              </div>
            </div>
            <ChevronsUpDown class="w-4 h-4 text-on-surface-variant group-hover:text-on-surface shrink-0" />
          </button>

          <!-- Workspace Selection Menu -->
          <transition
            enter-active-class="transition duration-100 ease-out"
            enter-from-class="transform scale-95 opacity-0"
            enter-to-class="transform scale-100 opacity-100"
            leave-active-class="transition duration-75 ease-in"
            leave-from-class="transform scale-100 opacity-100"
            leave-to-class="transform scale-95 opacity-0"
          >
            <div
              v-if="isWorkspaceDropdownOpen"
              class="absolute left-3 right-3 mt-1 rounded-xl bg-surface-container-low border border-outline-variant/20 shadow-xl py-1.5 z-50 text-xs text-on-surface backdrop-blur-md"
            >
              <div class="px-3 py-1 text-[10px] font-mono text-outline uppercase tracking-wider">
                Workspaces
              </div>
              <div class="max-h-52 overflow-y-auto py-1">
                <button
                  v-for="ws in workspaceStore.workspaces"
                  :key="ws.id"
                  @click="handleSelectWorkspace(ws.slug)"
                  class="w-full flex items-center justify-between px-3 py-2 text-left hover:bg-surface-container transition-colors cursor-pointer"
                  :class="{ 'bg-surface-container-high/60 font-semibold text-primary': ws.slug === workspaceStore.activeSlug }"
                >
                  <div class="flex flex-col min-w-0">
                    <span class="truncate text-xs">{{ ws.name }}</span>
                    <span class="text-[10px] text-outline font-mono">/w/{{ ws.slug }}</span>
                  </div>
                  <Check v-if="ws.slug === workspaceStore.activeSlug" class="w-3.5 h-3.5 text-primary shrink-0" />
                </button>
              </div>

              <!-- + New Workspace Button -->
              <div class="pt-1 mt-1 border-t border-outline-variant/15">
                <button
                  @click="handleOpenCreateWorkspace"
                  class="w-full flex items-center gap-2 px-3 py-2 text-left text-primary hover:bg-primary/10 transition-colors cursor-pointer font-medium"
                >
                  <Plus class="w-3.5 h-3.5 shrink-0" />
                  <span>New Workspace</span>
                </button>
              </div>
            </div>
          </transition>
        </div>

        <!-- Primary Navigation Section -->
        <nav class="px-3 pb-2 flex flex-col gap-0.5 shrink-0" aria-label="Main navigation">
          <button
            type="button"
            @click="commandPalette.open(); closeMobileSidebar();"
            class="w-full flex items-center justify-between px-2.5 py-1.5 mb-1.5 rounded-lg bg-surface-container-low hover:bg-surface-container border border-outline-variant/15 text-xs text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer"
            title="Open Command Palette (Cmd/Ctrl + K)"
          >
            <div class="flex items-center gap-2 min-w-0">
              <Search class="w-3.5 h-3.5 shrink-0 text-outline" />
              <span class="truncate">Quick Search...</span>
            </div>
            <kbd class="text-[10px] font-mono px-1.5 py-0.5 rounded bg-surface-container-high text-outline shrink-0">⌘K</kbd>
          </button>

          <RouterLink
            :to="issuesNavTarget"
            @click="closeMobileSidebar"
            :class="[
              isBoardRoute
                ? 'bg-primary-container text-on-primary-container font-semibold'
                : 'text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
            ]"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg text-xs transition-colors"
          >
            <Kanban class="w-4 h-4 shrink-0" />
            <span class="truncate">Issues</span>
          </RouterLink>

          <RouterLink
            :to="cyclesNavTarget"
            @click="closeMobileSidebar"
            :class="[
              route.name === 'Cycles' || route.name === 'CyclesBySlug'
                ? 'bg-primary-container text-on-primary-container font-semibold'
                : 'text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
            ]"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg text-xs transition-colors"
          >
            <Repeat class="w-4 h-4 shrink-0" />
            <span class="truncate">Cycles</span>
          </RouterLink>

          <RouterLink
            :to="telemetryNavTarget"
            @click="closeMobileSidebar"
            :class="[
              route.name === 'Telemetry' || route.name === 'TelemetryBySlug'
                ? 'bg-primary-container text-on-primary-container font-semibold'
                : 'text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
            ]"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg text-xs transition-colors"
          >
            <Activity class="w-4 h-4 shrink-0" />
            <span class="truncate">Telemetry</span>
          </RouterLink>

          <RouterLink
            to="/workspaces"
            @click="closeMobileSidebar"
            :class="[
              route.name === 'WorkspaceSwitch' || route.name === 'WorkspaceSettings' || route.name === 'WorkspaceSettingsBySlug'
                ? 'bg-primary-container text-on-primary-container font-semibold'
                : 'text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
            ]"
            class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg text-xs transition-colors"
          >
            <Building2 class="w-4 h-4 shrink-0" />
            <span class="truncate">Workspaces</span>
          </RouterLink>

          <button
            v-if="workspaceStore.activeSlug"
            type="button"
            @click="handleOpenMembersModal"
            class="w-full flex items-center justify-between px-2.5 py-1.5 rounded-lg text-xs text-on-surface-variant hover:bg-surface-container hover:text-on-surface transition-colors cursor-pointer group"
          >
            <div class="flex items-center gap-2.5 min-w-0">
              <Users class="w-4 h-4 shrink-0 text-on-surface-variant group-hover:text-primary transition-colors" />
              <span class="font-medium truncate">Members</span>
            </div>
            <span class="text-[10px] font-mono px-1.5 py-0.5 rounded-md bg-surface-container text-outline group-hover:text-on-surface transition-colors">
              {{ workspaceStore.members.length }}
            </span>
          </button>
        </nav>

        <!-- Projects Section Navigation -->
        <div class="px-3 py-2 flex flex-col flex-1 min-h-0 overflow-y-auto">
          <div class="flex items-center justify-between px-2 py-1 text-[10px] font-mono text-outline uppercase tracking-wider">
            <span>Projects</span>
            <!-- + New Project button visible for owner/admin -->
            <button
              v-if="workspaceStore.isOwnerOrAdmin"
              @click="isCreateProjectModalOpen = true; closeMobileSidebar();"
              class="w-5 h-5 rounded flex items-center justify-center text-outline hover:text-primary hover:bg-surface-container transition-colors cursor-pointer"
              title="Create new project"
              aria-label="Create new project"
            >
              <Plus class="w-3.5 h-3.5" />
            </button>
          </div>

          <!-- Project List -->
          <div class="flex flex-col gap-0.5 mt-1">
            <button
              v-for="proj in workspaceStore.projects"
              :key="proj.id"
              @click="handleSelectProject(proj.id)"
              :class="[
                workspaceStore.currentProject?.id === proj.id
                  ? 'bg-primary-container text-on-primary-container font-semibold'
                  : 'text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
              ]"
              class="flex items-center justify-between px-2.5 py-1.5 text-xs rounded-lg transition-colors text-left cursor-pointer group"
            >
              <div class="flex items-center gap-2 min-w-0">
                <span class="font-mono text-[11px] px-1 py-0.2 rounded bg-surface-container-high/50 text-outline group-hover:text-on-surface shrink-0">
                  {{ proj.key }}
                </span>
                <span class="truncate">{{ proj.name }}</span>
              </div>
            </button>

            <div
              v-if="workspaceStore.projects.length === 0"
              class="px-2 py-3 text-center text-xs text-outline italic"
            >
              No projects yet.
            </div>
          </div>
        </div>
      </div>

      <!-- User Profile / Logout Footer -->
      <div class="p-3 border-t border-outline-variant/15 shrink-0" ref="profileDropdownRef">
        <button
          @click.stop="toggleProfileDropdown"
          class="w-full flex items-center gap-2.5 px-3 py-2 rounded-lg bg-surface-container-low hover:bg-surface-container transition-colors group text-left cursor-pointer border border-outline-variant/10"
          aria-haspopup="true"
          :aria-expanded="isProfileDropdownOpen"
        >
          <div class="w-6 h-6 rounded-full bg-primary-container text-on-primary-container font-bold text-xs flex items-center justify-center shrink-0 overflow-hidden">
            <img
              v-if="authStore.userAvatar"
              :src="authStore.userAvatar"
              :alt="authStore.displayName"
              class="w-full h-full object-cover"
            />
            <span v-else>{{ authStore.userInitials }}</span>
          </div>
          <div class="flex flex-col min-w-0">
            <span class="text-xs font-medium text-on-surface truncate">
              {{ authStore.displayName }}
            </span>
            <span class="text-[10px] text-outline truncate font-mono">
              {{ authStore.userEmail || 'developer@traceline.app' }}
            </span>
          </div>
          <ChevronsUpDown class="w-4 h-4 text-outline ml-auto group-hover:text-on-surface shrink-0" />
        </button>

        <!-- Profile Dropdown Menu -->
        <transition
          enter-active-class="transition duration-100 ease-out"
          enter-from-class="transform scale-95 opacity-0"
          enter-to-class="transform scale-100 opacity-100"
          leave-active-class="transition duration-75 ease-in"
          leave-from-class="transform scale-100 opacity-100"
          leave-to-class="transform scale-95 opacity-0"
        >
          <div
            v-if="isProfileDropdownOpen"
            class="absolute bottom-16 left-3 right-3 rounded-xl bg-surface-container-low border border-outline-variant/20 shadow-2xl py-1.5 z-50 text-xs text-on-surface backdrop-blur-md"
          >
            <div class="px-3.5 py-2 border-b border-outline-variant/15 flex items-center gap-2.5">
              <div class="w-8 h-8 rounded-full bg-primary-container text-on-primary-container font-semibold text-xs flex items-center justify-center shrink-0 overflow-hidden">
                <img
                  v-if="authStore.userAvatar"
                  :src="authStore.userAvatar"
                  :alt="authStore.displayName"
                  class="w-full h-full object-cover"
                />
                <span v-else>{{ authStore.userInitials }}</span>
              </div>
              <div class="flex flex-col min-w-0">
                <p class="font-semibold text-on-surface truncate">{{ authStore.displayName }}</p>
                <p class="text-[11px] text-on-surface-variant font-mono truncate">{{ authStore.userEmail }}</p>
              </div>
            </div>

            <div class="py-1">
              <button
                @click="handleNavigateProfile"
                class="w-full flex items-center gap-2.5 px-3.5 py-2 text-left text-on-surface hover:bg-surface-container hover:text-primary transition-colors cursor-pointer"
              >
                <User class="w-4 h-4 text-on-surface-variant" />
                <span>Profile</span>
              </button>

              <button
                @click="handleOpenCookiePreferences"
                class="w-full flex items-center gap-2.5 px-3.5 py-2 text-left text-on-surface hover:bg-surface-container hover:text-primary transition-colors cursor-pointer"
              >
                <Cookie class="w-4 h-4 shrink-0 text-on-surface-variant" />
                <span>Cookie Preferences</span>
              </button>

              <button
                @click="handleLogout"
                class="w-full flex items-center gap-2.5 px-3.5 py-2 text-left text-error hover:bg-error-container/20 transition-colors cursor-pointer"
              >
                <LogOut class="w-4 h-4" />
                <span>Logout</span>
              </button>
            </div>
          </div>
        </transition>
      </div>
    </aside>

    <!-- Top Navigation Header & Main Content Area -->
    <div class="lg:pl-64">
      <header
        class="fixed top-0 left-0 lg:left-64 right-0 h-16 bg-surface/80 backdrop-blur-xl z-30 shadow-[0_1px_8px_rgba(0,0,0,0.04)] border-b border-outline-variant/15 flex items-center px-4 sm:px-6"
      >
        <div class="w-full flex items-center justify-between gap-3 min-w-0">
          <!-- Left: Hamburger toggle button + Active project name/badge -->
          <div class="flex items-center gap-2.5 min-w-0 shrink">
            <button
              @click="isMobileSidebarOpen = !isMobileSidebarOpen"
              class="lg:hidden w-8 h-8 rounded-lg flex items-center justify-center text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-colors shrink-0"
              aria-label="Toggle navigation menu"
              title="Open menu"
            >
              <Menu class="w-5 h-5 shrink-0" />
            </button>

            <div v-if="workspaceStore.currentProject" class="flex items-center gap-2 min-w-0">
              <span class="px-2 py-0.5 rounded font-mono text-xs font-bold bg-primary-container text-on-primary-container shrink-0">
                {{ workspaceStore.activeProjectKey }}
              </span>
              <span class="font-semibold text-sm text-on-surface truncate">
                {{ workspaceStore.activeProjectName }}
              </span>
            </div>
            <div v-else class="flex items-center gap-2 min-w-0">
              <span class="font-semibold text-sm text-on-surface truncate">
                {{ workspaceStore.activeSlug ? workspaceStore.activeWorkspaceName : 'Traceline Board' }}
              </span>
            </div>
          </div>

          <!-- Desktop Filter Bar (md+) -->
          <div v-if="isBoardRoute" class="hidden md:flex items-center gap-2 flex-1 max-w-xl justify-center min-w-0">
            <!-- Search Input -->
            <div class="relative w-full max-w-xs">
              <Search class="w-3.5 h-3.5 text-outline absolute left-2.5 top-2.5 pointer-events-none shrink-0" />
              <input
                :value="boardStore.activeFilters.searchQuery"
                @input="handleSearchInput"
                type="text"
                placeholder="Search issues..."
                class="w-full pl-8 pr-3 py-1.5 text-xs rounded-lg bg-surface-container text-on-surface placeholder:text-outline focus:outline-none focus:ring-1 focus:ring-primary border border-outline-variant/20 transition-all"
              />
            </div>

            <!-- Priority Filter -->
            <select
              :value="boardStore.activeFilters.priority || ''"
              @change="handlePriorityChange"
              class="bg-surface-container text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary capitalize shrink-0"
            >
              <option value="">All Priorities</option>
              <option value="urgent">Urgent</option>
              <option value="high">High</option>
              <option value="medium">Medium</option>
              <option value="low">Low</option>
              <option value="none">None</option>
            </select>

            <!-- Assignee Filter -->
            <select
              :value="boardStore.activeFilters.assigneeId || ''"
              @change="handleAssigneeChange"
              class="bg-surface-container text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary shrink-0 max-w-[130px]"
            >
              <option value="">All Assignees</option>
              <option v-for="m in workspaceStore.members" :key="m.user_id || m.userId || m.id" :value="m.user_id || m.userId || m.id">
                {{ m.fullName || m.full_name || m.email }}
              </option>
            </select>

            <!-- Cycle Filter -->
            <select
              :value="boardStore.activeFilters.cycleId || ''"
              @change="handleCycleChange"
              aria-label="Filter by cycle"
              class="bg-surface-container text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary shrink-0 max-w-[140px]"
            >
              <option value="">All Cycles</option>
              <option v-for="cyc in (projectCycles || [])" :key="cyc.id" :value="cyc.id">
                {{ cyc.name }} ({{ cyc.status }})
              </option>
            </select>

            <!-- Label Filter -->
            <select
              :value="boardStore.activeFilters.labelIds[0] || ''"
              @change="handleLabelChange"
              aria-label="Filter by label"
              class="bg-surface-container text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary shrink-0 max-w-[130px]"
            >
              <option value="">All Labels</option>
              <option v-for="lbl in boardStore.labels" :key="lbl.id" :value="lbl.id">
                {{ lbl.name }}
              </option>
            </select>

            <!-- Clear filters button -->
            <button
              v-if="hasActiveFilters"
              @click="handleClearFilters"
              class="flex items-center gap-1 px-2 py-1 text-xs text-outline hover:text-on-surface hover:bg-surface-container rounded-lg transition-colors cursor-pointer shrink-0"
              title="Clear active filters"
            >
              <X class="w-3.5 h-3.5 shrink-0" />
              <span>Clear</span>
            </button>
          </div>

          <!-- Right Action Controls: Live WS Status, Mobile filter toggle, + New Issue, Theme Toggle -->
          <div class="flex items-center gap-2 shrink-0">
            <!-- Live WebSocket Connection Status Indicator -->
            <div
              v-if="isBoardRoute"
              data-testid="ws-connection-status"
              class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-surface-container border border-outline-variant/20 text-[11px] font-mono shrink-0"
              :title="`Realtime sync: ${connectionLabel}`"
              aria-live="polite"
            >
              <span
                class="w-2 h-2 rounded-full shrink-0"
                :class="connectionDotClass"
              ></span>
              <span
                v-if="isReconnecting"
                class="text-on-surface-variant inline-flex items-baseline"
              >Reconnecting<span class="ws-reconnect-dot-1">.</span><span class="ws-reconnect-dot-2">.</span><span class="ws-reconnect-dot-3">.</span></span>
              <span
                v-else
                class="text-on-surface-variant"
                :class="{ 'ws-live-text': isLiveConnection }"
              >
                {{ connectionLabel }}
              </span>
            </div>

            <!-- Mobile Filter Toggle Button (< md) -->
            <button
              v-if="isBoardRoute"
              @click="isMobileFilterOpen = !isMobileFilterOpen"
              class="md:hidden relative w-8 h-8 rounded-lg bg-surface-container flex items-center justify-center text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer"
              title="Toggle filters"
              aria-label="Toggle filters"
            >
              <Filter class="w-4 h-4 shrink-0" />
              <span
                v-if="hasActiveFilters"
                class="w-2 h-2 rounded-full bg-primary absolute top-1.5 right-1.5 ring-2 ring-surface"
              ></span>
            </button>

            <!-- + New Issue Button -->
            <button
              v-if="workspaceStore.canCreateIssue && workspaceStore.currentProject"
              @click="isCreateIssueModalOpen = true"
              class="flex items-center gap-1.5 px-2.5 sm:px-3 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow cursor-pointer shrink-0"
            >
              <Plus class="w-3.5 h-3.5 shrink-0" />
              <span class="hidden sm:inline">New Issue</span>
            </button>

            <!-- Notification Bell Dropdown -->
            <div class="relative shrink-0" ref="notificationDropdownRef">
              <button
                type="button"
                @click.stop="toggleNotificationsDropdown"
                class="relative w-8 h-8 rounded-lg bg-surface-container flex items-center justify-center text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer shrink-0"
                title="Notifications"
                aria-label="Notifications"
                aria-haspopup="true"
                :aria-expanded="isNotificationsOpen"
              >
                <Bell class="w-4 h-4 shrink-0" />
                <span
                  v-if="workspaceStore.notifications.length > 0"
                  class="absolute -top-1 -right-1 min-w-[16px] h-4 px-1 rounded-full bg-primary text-on-primary text-[10px] font-bold flex items-center justify-center ring-2 ring-surface leading-none"
                >
                  {{ workspaceStore.notifications.length > 99 ? '99+' : workspaceStore.notifications.length }}
                </span>
              </button>

              <transition
                enter-active-class="transition duration-100 ease-out"
                enter-from-class="transform scale-95 opacity-0"
                enter-to-class="transform scale-100 opacity-100"
                leave-active-class="transition duration-75 ease-in"
                leave-from-class="transform scale-100 opacity-100"
                leave-to-class="transform scale-95 opacity-0"
              >
                <div
                  v-if="isNotificationsOpen"
                  class="absolute right-0 mt-2 w-80 sm:w-96 rounded-xl bg-surface-container-low border border-outline-variant/20 shadow-2xl z-50 text-xs text-on-surface overflow-hidden backdrop-blur-md"
                >
                  <div class="px-4 py-2.5 border-b border-outline-variant/15 bg-surface-container flex items-center justify-between">
                    <div class="flex items-center gap-2">
                      <span class="font-semibold text-on-surface">Notifications</span>
                      <span
                        v-if="workspaceStore.notifications.length > 0"
                        class="px-1.5 py-0.5 rounded-md bg-primary-container text-on-primary-container text-[10px] font-mono font-semibold"
                      >
                        {{ workspaceStore.notifications.length }}
                      </span>
                    </div>
                  </div>

                  <div
                    v-if="workspaceStore.notifications.length === 0"
                    class="px-4 py-8 flex flex-col items-center justify-center text-center gap-2 text-outline"
                  >
                    <Mail class="w-5 h-5 shrink-0 opacity-70" />
                    <span>No pending notifications</span>
                  </div>

                  <ul v-else class="max-h-80 overflow-y-auto divide-y divide-outline-variant/10">
                    <li
                      v-for="inv in workspaceStore.notifications"
                      :key="inv.id"
                      class="p-3.5 flex flex-col gap-2.5 hover:bg-surface-container/40 transition-colors"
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
                          <div class="mt-1 flex items-center gap-1.5">
                            <span
                              class="px-2 py-0.5 rounded-full text-[10px] font-medium"
                              :class="workspaceRoleBadgeClass(inv.role)"
                            >
                              {{ formatWorkspaceRole(inv.role) }}
                            </span>
                          </div>
                        </div>
                      </div>

                      <div class="flex items-center justify-end gap-2">
                        <button
                          type="button"
                          @click="handleDeclineInvitation(inv)"
                          :disabled="processingInvitationId === inv.id"
                          class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-surface-container hover:bg-surface-container-high text-on-surface-variant hover:text-on-surface text-[11px] font-medium border border-outline-variant/20 transition-colors cursor-pointer disabled:opacity-50"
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
                          class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-primary text-on-primary hover:bg-primary/90 text-[11px] font-semibold transition-colors shadow cursor-pointer disabled:opacity-50"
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
              </transition>
            </div>

            <!-- Theme Toggle -->
            <button
              @click="toggleTheme"
              class="w-8 h-8 rounded-lg bg-surface-container flex items-center justify-center text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer shrink-0"
              title="Toggle theme"
              aria-label="Toggle theme"
            >
              <Sun v-if="boardStore.currentTheme === 'dark'" class="w-4 h-4 shrink-0" />
              <Moon v-else class="w-4 h-4 shrink-0" />
            </button>

            <!-- Command Palette Trigger -->
            <button
              type="button"
              @click="commandPalette.open()"
              data-testid="header-cmdk-btn"
              class="hidden sm:inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-surface-container hover:bg-surface-container-high border border-outline-variant/20 text-[11px] font-mono text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer shrink-0"
              title="Command Palette (Cmd/Ctrl + K)"
              aria-label="Open Command Palette"
            >
              <span>⌘K</span>
            </button>
          </div>
        </div>
      </header>

      <!-- Expandable Mobile Filter Sub-bar (< md) -->
      <transition
        enter-active-class="transition duration-150 ease-out"
        enter-from-class="transform -translate-y-2 opacity-0"
        enter-to-class="transform translate-y-0 opacity-100"
        leave-active-class="transition duration-100 ease-in"
        leave-from-class="transform translate-y-0 opacity-100"
        leave-to-class="transform -translate-y-2 opacity-0"
      >
        <div
          v-if="isBoardRoute && isMobileFilterOpen"
          class="md:hidden fixed top-16 left-0 right-0 z-20 bg-surface-container-low border-b border-outline-variant/20 px-4 py-3 flex flex-col gap-2.5 shadow-md"
        >
          <div class="relative w-full">
            <Search class="w-3.5 h-3.5 text-outline absolute left-2.5 top-2.5 pointer-events-none shrink-0" />
            <input
              :value="boardStore.activeFilters.searchQuery"
              @input="handleSearchInput"
              type="text"
              placeholder="Search issues..."
              class="w-full pl-8 pr-3 py-1.5 text-xs rounded-lg bg-surface text-on-surface placeholder:text-outline focus:outline-none focus:ring-1 focus:ring-primary border border-outline-variant/20"
            />
          </div>

          <div class="flex items-center gap-2">
            <select
              :value="boardStore.activeFilters.priority || ''"
              @change="handlePriorityChange"
              class="flex-1 bg-surface text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary capitalize"
            >
              <option value="">All Priorities</option>
              <option value="urgent">Urgent</option>
              <option value="high">High</option>
              <option value="medium">Medium</option>
              <option value="low">Low</option>
              <option value="none">None</option>
            </select>

            <select
              :value="boardStore.activeFilters.assigneeId || ''"
              @change="handleAssigneeChange"
              class="flex-1 bg-surface text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="">All Assignees</option>
              <option v-for="m in workspaceStore.members" :key="m.user_id || m.userId || m.id" :value="m.user_id || m.userId || m.id">
                {{ m.fullName || m.full_name || m.email }}
              </option>
            </select>

            <select
              :value="boardStore.activeFilters.cycleId || ''"
              @change="handleCycleChange"
              aria-label="Filter by cycle"
              class="flex-1 bg-surface text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="">All Cycles</option>
              <option v-for="cyc in (projectCycles || [])" :key="cyc.id" :value="cyc.id">
                {{ cyc.name }}
              </option>
            </select>

            <select
              :value="boardStore.activeFilters.labelIds[0] || ''"
              @change="handleLabelChange"
              aria-label="Filter by label"
              class="flex-1 bg-surface text-xs text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="">All Labels</option>
              <option v-for="lbl in boardStore.labels" :key="lbl.id" :value="lbl.id">
                {{ lbl.name }}
              </option>
            </select>

            <button
              v-if="hasActiveFilters"
              @click="handleClearFilters"
              class="px-2.5 py-1.5 text-xs text-error hover:bg-error-container/20 rounded-lg transition-colors font-medium shrink-0"
            >
              Reset
            </button>
          </div>
        </div>
      </transition>

      <!-- Main Page Slot with Comfortable Responsive Spacing -->
      <main
        class="relative w-full min-h-screen bg-surface px-4 sm:px-6 lg:px-8 pb-8"
        :class="[isBoardRoute && isMobileFilterOpen ? 'pt-36' : 'pt-20']"
      >
        <slot />
      </main>
    </div>
  </div>
</template>

<style scoped>
@keyframes wsLiveDotPulse {
  0%,
  100% {
    opacity: 1;
    transform: scale(1);
  }
  50% {
    opacity: 0.5;
    transform: scale(0.88);
  }
}

@keyframes wsLiveTextPulse {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.65;
  }
}

@keyframes wsReconnectDot1 {
  0%,
  10% {
    opacity: 0;
  }
  18%,
  82% {
    opacity: 1;
  }
  92%,
  100% {
    opacity: 0;
  }
}

@keyframes wsReconnectDot2 {
  0%,
  30% {
    opacity: 0;
  }
  38%,
  82% {
    opacity: 1;
  }
  92%,
  100% {
    opacity: 0;
  }
}

@keyframes wsReconnectDot3 {
  0%,
  50% {
    opacity: 0;
  }
  58%,
  82% {
    opacity: 1;
  }
  92%,
  100% {
    opacity: 0;
  }
}

.ws-live-dot {
  animation: wsLiveDotPulse 2.4s ease-in-out infinite;
}

.ws-live-text {
  animation: wsLiveTextPulse 2.4s ease-in-out infinite;
}

.ws-reconnect-dot-1 {
  animation: wsReconnectDot1 1.4s ease-in-out infinite;
}

.ws-reconnect-dot-2 {
  animation: wsReconnectDot2 1.4s ease-in-out infinite;
}

.ws-reconnect-dot-3 {
  animation: wsReconnectDot3 1.4s ease-in-out infinite;
}

@media (prefers-reduced-motion: reduce) {
  .ws-live-dot,
  .ws-live-text,
  .ws-reconnect-dot-1,
  .ws-reconnect-dot-2,
  .ws-reconnect-dot-3 {
    animation: none;
    opacity: 1;
    transform: none;
  }
}
</style>
