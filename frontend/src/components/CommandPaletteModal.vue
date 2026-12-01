<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue';
import { useRouter } from 'vue-router';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useToast } from '@/composables/useToast';
import {
  useCommandPalette,
  getIssuesBoardPath,
  getCyclesPath,
  getTelemetryPath,
  getWorkspacesPath,
} from '@/composables/useCommandPalette';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { Issue } from '@/types/schema';
import {
  Search,
  Plus,
  Building2,
  SunMoon,
  Kanban,
  Repeat,
  Activity,
  FolderKanban,
  CornerDownLeft,
} from 'lucide-vue-next';

interface Props {
  isOpen: boolean;
}

const props = defineProps<Props>();
const emit = defineEmits<{
  (e: 'close'): void;
  (e: 'create-issue'): void;
  (e: 'create-project'): void;
}>();

interface PaletteItem {
  id: string;
  section: 'issues' | 'projects' | 'navigation' | 'actions';
  label: string;
  sublabel?: string;
  badge?: string;
  shortcut?: string;
  run: () => void;
}

const router = useRouter();
const boardStore = useBoardStore();
const workspaceStore = useWorkspaceStore();
const toast = useToast();
const { isHydrating } = useCommandPalette();

const searchQuery = ref('');
const activeIndex = ref(0);
const searchInputRef = ref<HTMLInputElement | null>(null);

const allIssues = computed<Issue[]>(() => Object.values(boardStore.issuesById));

function getIssueKey(issue: Issue): string {
  if (issue.key) return issue.key;
  const projKey = workspaceStore.activeProjectKey || 'ENG';
  return `${projKey}-${issue.number}`;
}

const matchedIssues = computed<Issue[]>(() => {
  const query = searchQuery.value.toLowerCase().trim();
  const list = allIssues.value;
  if (!query) return list.slice(0, 5);
  return list
    .filter((iss) => {
      const key = getIssueKey(iss).toLowerCase();
      return iss.title.toLowerCase().includes(query) || key.includes(query);
    })
    .slice(0, 6);
});

const matchedProjects = computed(() => {
  const query = searchQuery.value.toLowerCase().trim();
  const list = workspaceStore.projects;
  if (!query) return list.slice(0, 4);
  return list.filter(
    (p) => p.name.toLowerCase().includes(query) || p.key.toLowerCase().includes(query)
  );
});

function matchesCommandFilter(item: PaletteItem, rawQuery: string): boolean {
  const q = rawQuery.toLowerCase().trim();
  if (!q) return true;
  if (item.label.toLowerCase().includes(q)) return true;
  if (item.sublabel && item.sublabel.toLowerCase().includes(q)) return true;
  if (item.shortcut) {
    const shortcutLower = item.shortcut.toLowerCase();
    const shortcutNormalized = shortcutLower.replace(/⇧/g, 'shift').replace(/\s+/g, ' ').trim();
    const queryNormalized = q.replace(/\+/g, ' ').replace(/\s+/g, ' ').trim();
    const shortcutCompact = shortcutNormalized.replace(/\s+/g, '');
    const queryCompact = queryNormalized.replace(/\s+/g, '');
    if (
      shortcutLower.includes(q) ||
      shortcutNormalized.includes(queryNormalized) ||
      (queryCompact.length > 0 && shortcutCompact === queryCompact)
    ) {
      return true;
    }
  }
  return false;
}

const navigationItems = computed<PaletteItem[]>(() => {
  const slug = workspaceStore.activeSlug;
  const projectId = workspaceStore.currentProject?.id;
  const boardPath = getIssuesBoardPath(slug, projectId);
  const cyclesPath = getCyclesPath(slug);
  const telemetryPath = getTelemetryPath(slug);
  const workspacesPath = getWorkspacesPath();

  const nav: PaletteItem[] = [
    {
      id: 'nav-issues',
      section: 'navigation',
      label: 'Go to Issues Board',
      sublabel: workspaceStore.currentProject?.name || 'Kanban & List View',
      shortcut: 'G I',
      run: () => handleNavigate(boardPath),
    },
    {
      id: 'nav-cycles',
      section: 'navigation',
      label: 'Go to Cycles & Sprints',
      sublabel: 'Active, upcoming & completed sprints',
      shortcut: 'G C',
      run: () => handleNavigate(cyclesPath),
    },
    {
      id: 'nav-telemetry',
      section: 'navigation',
      label: 'Go to Telemetry & Audit Log',
      sublabel: 'Project analytics & workspace activity',
      shortcut: 'G T',
      run: () => handleNavigate(telemetryPath),
    },
    {
      id: 'nav-workspaces',
      section: 'navigation',
      label: 'Go to Workspaces',
      sublabel: 'Switch or provision workspaces',
      shortcut: 'G W',
      run: () => handleNavigate(workspacesPath),
    },
  ];

  return nav.filter((item) => matchesCommandFilter(item, searchQuery.value));
});

const actionItems = computed<PaletteItem[]>(() => {
  const actions: PaletteItem[] = [];

  if (workspaceStore.canCreateIssue && workspaceStore.currentProject) {
    actions.push({
      id: 'act-create-issue',
      section: 'actions',
      label: 'Create Issue',
      sublabel: `In ${workspaceStore.activeProjectName}`,
      shortcut: 'C',
      run: () => {
        handleClose();
        emit('create-issue');
      },
    });
  }

  if (workspaceStore.isOwnerOrAdmin && workspaceStore.activeSlug) {
    actions.push({
      id: 'act-create-project',
      section: 'actions',
      label: 'Create Project',
      sublabel: `In ${workspaceStore.activeWorkspaceName}`,
      shortcut: 'P',
      run: () => {
        handleClose();
        emit('create-project');
      },
    });
  }

  actions.push({
    id: 'act-switch-workspace',
    section: 'actions',
    label: `Switch Workspace (${workspaceStore.activeWorkspaceName})`,
    shortcut: 'G W',
    run: () => handleNavigate(getWorkspacesPath()),
  });

  actions.push({
    id: 'act-toggle-theme',
    section: 'actions',
    label: 'Toggle Theme (Dark / Light)',
    shortcut: '⇧ T',
    run: () => handleToggleTheme(),
  });

  return actions.filter((item) => matchesCommandFilter(item, searchQuery.value));
});

const issueItems = computed<PaletteItem[]>(() =>
  matchedIssues.value.map((iss) => ({
    id: `issue-${iss.id}`,
    section: 'issues',
    label: iss.title,
    badge: getIssueKey(iss),
    sublabel: iss.priority,
    run: () => handleSelectIssue(iss.id),
  }))
);

const projectItems = computed<PaletteItem[]>(() =>
  matchedProjects.value.map((proj) => ({
    id: `project-${proj.id}`,
    section: 'projects',
    label: proj.name,
    badge: proj.key,
    run: () => {
      const slug = workspaceStore.activeSlug;
      if (slug) {
        handleNavigate(`/w/${slug}/projects/${proj.id}`);
      }
    },
  }))
);

const flatItems = computed<PaletteItem[]>(() => [
  ...issueItems.value,
  ...projectItems.value,
  ...navigationItems.value,
  ...actionItems.value,
]);

const itemIndexMap = computed(() => {
  const map = new Map<string, number>();
  flatItems.value.forEach((item, idx) => map.set(item.id, idx));
  return map;
});

function getGlobalIndex(id: string): number {
  return itemIndexMap.value.get(id) ?? -1;
}

watch(
  () => props.isOpen,
  async (open) => {
    if (open) {
      searchQuery.value = '';
      activeIndex.value = 0;
      await nextTick();
      searchInputRef.value?.focus();
    }
  }
);

watch(flatItems, (items) => {
  if (items.length === 0) {
    activeIndex.value = -1;
  } else if (activeIndex.value < 0 || activeIndex.value >= items.length) {
    activeIndex.value = 0;
  }
});

watch(searchQuery, () => {
  activeIndex.value = flatItems.value.length > 0 ? 0 : -1;
});

function handleClose(): void {
  searchQuery.value = '';
  emit('close');
}

function handleSelectIssue(issueId: string): void {
  const slug = workspaceStore.activeSlug;
  const projectId = workspaceStore.currentProject?.id;
  boardStore.setActiveIssue(issueId);
  handleClose();
  if (slug && projectId) {
    router.push({ path: `/w/${slug}/projects/${projectId}`, query: { issue: issueId } });
  } else {
    router.push({ path: '/board', query: { issue: issueId } });
  }
}

function handleToggleTheme(): void {
  boardStore.toggleTheme();
  toast.info(`Switched to ${boardStore.currentTheme} theme`);
  handleClose();
}

function handleNavigate(path: string): void {
  handleClose();
  router.push(path);
}

function handleModalKeydown(e: KeyboardEvent): void {
  if (!props.isOpen) return;
  const total = flatItems.value.length;

  if (e.key === 'ArrowDown') {
    e.preventDefault();
    if (total > 0) {
      activeIndex.value = (activeIndex.value + 1) % total;
    }
    return;
  }

  if (e.key === 'ArrowUp') {
    e.preventDefault();
    if (total > 0) {
      activeIndex.value = (activeIndex.value - 1 + total) % total;
    }
    return;
  }

  if (e.key === 'Enter') {
    e.preventDefault();
    const target = flatItems.value[activeIndex.value];
    if (target) {
      target.run();
    }
    return;
  }

  if (e.key === 'Escape') {
    e.preventDefault();
    handleClose();
  }
}

function getNavIcon(id: string) {
  switch (id) {
    case 'nav-issues':
      return Kanban;
    case 'nav-cycles':
      return Repeat;
    case 'nav-telemetry':
      return Activity;
    default:
      return Building2;
  }
}
</script>

<template>
  <div
    v-if="isOpen"
    data-testid="command-palette-modal"
    class="fixed inset-0 z-50 flex items-start justify-center pt-10 sm:pt-16 pb-12 px-4 select-none"
    @keydown="handleModalKeydown"
  >
    <!-- Backdrop Scrim -->
    <div
      class="fixed inset-0 bg-surface-container-lowest/80 backdrop-blur-md transition-opacity"
      @click="handleClose"
    ></div>

    <!-- Command Palette Container -->
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Command Palette"
      class="relative z-10 w-full max-w-[670px] rounded-2xl bg-surface-container-low/95 backdrop-blur-xl shadow-2xl border border-outline-variant/30 flex flex-col overflow-hidden transition-all duration-200"
    >
      <!-- Search Input Header -->
      <div class="relative flex items-center px-4 py-3.5 bg-surface-container/60 border-b border-outline-variant/20">
        <Search class="w-5 h-5 text-outline mr-3 shrink-0" />
        <input
          ref="searchInputRef"
          v-model="searchQuery"
          data-testid="command-palette-input"
          class="w-full bg-transparent text-sm md:text-base text-on-surface placeholder:text-outline focus:outline-none tracking-tight"
          placeholder="Search issues, projects, navigation, or quick actions..."
          type="text"
        />
        <div class="flex items-center gap-2 shrink-0 ml-2">
          <LoadingSpinner v-if="isHydrating" size="xs" />
          <button
            type="button"
            @click="handleClose"
            class="px-2 py-0.5 rounded text-[11px] font-mono bg-surface-container-high text-on-surface-variant font-medium shadow-sm hover:bg-surface-container-highest transition-colors cursor-pointer"
          >
            ESC
          </button>
        </div>
      </div>

      <!-- Actionable Command List -->
      <div class="flex flex-col max-h-[440px] overflow-y-auto px-2 py-2 gap-3 divide-y divide-outline-variant/10">
        <div
          v-if="flatItems.length === 0"
          class="px-4 py-8 text-center text-xs text-outline"
        >
          No matching issues, projects, or commands for "{{ searchQuery }}".
        </div>

        <!-- Section: Issues -->
        <div v-if="issueItems.length > 0" class="flex flex-col gap-1">
          <div class="px-3 py-1 flex items-center justify-between">
            <span class="text-[11px] font-mono font-medium tracking-wider uppercase text-outline">Issues</span>
            <span class="text-[10px] font-mono text-outline-variant">{{ issueItems.length }} matches</span>
          </div>

          <button
            v-for="item in issueItems"
            :key="item.id"
            type="button"
            :data-active="getGlobalIndex(item.id) === activeIndex"
            @mouseenter="activeIndex = getGlobalIndex(item.id)"
            @click="item.run()"
            :class="[
              getGlobalIndex(item.id) === activeIndex
                ? 'bg-surface-container-high text-on-surface ring-1 ring-primary/30'
                : 'text-on-surface hover:bg-surface-container-high/60'
            ]"
            class="w-full flex items-center justify-between px-3 py-2 rounded-xl text-left cursor-pointer transition-all"
          >
            <div class="flex items-center gap-3 min-w-0 pr-3">
              <span class="px-2 py-0.5 rounded-md bg-primary-container/20 text-primary text-[11px] font-mono font-semibold tracking-tight shrink-0">
                {{ item.badge }}
              </span>
              <span class="text-xs sm:text-[13px] font-medium truncate tracking-tight">
                {{ item.label }}
              </span>
            </div>
            <div class="flex items-center gap-2 shrink-0">
              <span class="px-2 py-0.5 rounded-full text-[10px] font-medium bg-surface-container-highest text-on-surface-variant capitalize">
                {{ item.sublabel }}
              </span>
              <CornerDownLeft class="w-3.5 h-3.5 text-outline shrink-0" />
            </div>
          </button>
        </div>

        <!-- Section: Projects -->
        <div v-if="projectItems.length > 0" class="flex flex-col gap-1 pt-2">
          <div class="px-3 py-1 flex items-center justify-between">
            <span class="text-[11px] font-mono font-medium tracking-wider uppercase text-outline">Projects</span>
          </div>

          <button
            v-for="item in projectItems"
            :key="item.id"
            type="button"
            :data-active="getGlobalIndex(item.id) === activeIndex"
            @mouseenter="activeIndex = getGlobalIndex(item.id)"
            @click="item.run()"
            :class="[
              getGlobalIndex(item.id) === activeIndex
                ? 'bg-surface-container-high text-on-surface ring-1 ring-primary/30'
                : 'text-on-surface-variant hover:bg-surface-container-high/60 hover:text-on-surface'
            ]"
            class="w-full flex items-center justify-between px-3 py-2 rounded-xl text-left cursor-pointer transition-colors"
          >
            <div class="flex items-center gap-3 min-w-0">
              <div class="w-6 h-6 rounded-lg bg-surface-container-high text-primary flex items-center justify-center shrink-0">
                <FolderKanban class="w-3.5 h-3.5 shrink-0" />
              </div>
              <span class="text-xs font-medium truncate">{{ item.label }}</span>
            </div>
            <span class="text-[10px] font-mono px-1.5 py-0.5 rounded bg-surface-container-highest text-outline">
              {{ item.badge }}
            </span>
          </button>
        </div>

        <!-- Section: Navigation -->
        <div v-if="navigationItems.length > 0" class="flex flex-col gap-1 pt-2">
          <div class="px-3 py-1 flex items-center justify-between">
            <span class="text-[11px] font-mono font-medium tracking-wider uppercase text-outline">Navigation</span>
          </div>

          <button
            v-for="item in navigationItems"
            :key="item.id"
            type="button"
            :data-active="getGlobalIndex(item.id) === activeIndex"
            @mouseenter="activeIndex = getGlobalIndex(item.id)"
            @click="item.run()"
            :class="[
              getGlobalIndex(item.id) === activeIndex
                ? 'bg-surface-container-high text-on-surface ring-1 ring-primary/30'
                : 'text-on-surface-variant hover:bg-surface-container-high/60 hover:text-on-surface'
            ]"
            class="w-full flex items-center justify-between px-3 py-2 rounded-xl text-left cursor-pointer transition-colors"
          >
            <div class="flex items-center gap-3 min-w-0">
              <div class="w-6 h-6 rounded-lg bg-surface-container-high text-on-surface-variant flex items-center justify-center shrink-0">
                <component :is="getNavIcon(item.id)" class="w-3.5 h-3.5 shrink-0" />
              </div>
              <div class="flex flex-col min-w-0">
                <span class="text-xs font-medium truncate">{{ item.label }}</span>
                <span v-if="item.sublabel" class="text-[10px] text-outline truncate">{{ item.sublabel }}</span>
              </div>
            </div>
            <kbd v-if="item.shortcut" class="text-[10px] font-mono px-1.5 py-0.5 rounded bg-surface-container-highest text-outline">
              {{ item.shortcut }}
            </kbd>
          </button>
        </div>

        <!-- Section: Quick Actions -->
        <div v-if="actionItems.length > 0" class="flex flex-col gap-1 pt-2">
          <div class="px-3 py-1 flex items-center justify-between">
            <span class="text-[11px] font-mono font-medium tracking-wider uppercase text-outline">Quick Actions</span>
          </div>

          <button
            v-for="item in actionItems"
            :key="item.id"
            type="button"
            :data-active="getGlobalIndex(item.id) === activeIndex"
            @mouseenter="activeIndex = getGlobalIndex(item.id)"
            @click="item.run()"
            :class="[
              getGlobalIndex(item.id) === activeIndex
                ? 'bg-surface-container-high text-on-surface ring-1 ring-primary/30'
                : 'text-on-surface-variant hover:bg-surface-container-high/60 hover:text-on-surface'
            ]"
            class="w-full flex items-center justify-between px-3 py-2 rounded-xl text-left cursor-pointer transition-colors"
          >
            <div class="flex items-center gap-3 min-w-0">
              <div class="w-6 h-6 rounded-lg bg-surface-container-high text-on-surface-variant flex items-center justify-center shrink-0">
                <Plus v-if="item.id === 'act-create-issue' || item.id === 'act-create-project'" class="w-3.5 h-3.5 shrink-0" />
                <Building2 v-else-if="item.id === 'act-switch-workspace'" class="w-3.5 h-3.5 shrink-0" />
                <SunMoon v-else class="w-3.5 h-3.5 shrink-0" />
              </div>
              <div class="flex flex-col min-w-0">
                <span class="text-xs font-medium truncate">{{ item.label }}</span>
                <span v-if="item.sublabel" class="text-[10px] text-outline truncate">{{ item.sublabel }}</span>
              </div>
            </div>
            <kbd v-if="item.shortcut" class="text-[10px] font-mono px-1.5 py-0.5 rounded bg-surface-container-highest text-outline">
              {{ item.shortcut }}
            </kbd>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
