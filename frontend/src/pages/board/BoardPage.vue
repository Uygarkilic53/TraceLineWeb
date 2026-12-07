<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useQuery, useQueryClient } from '@tanstack/vue-query';
import { ApiError } from '@/api/client';
import { getBoard, updateColumnWipLimit } from '@/api/project';
import { listCycles } from '@/api/cycle';
import {
  listArchivedIssues,
  restoreIssue as apiRestoreIssue,
  deleteIssue as apiDeleteIssue,
} from '@/api/issue';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import {
  useOptimisticMove,
  calculateMovePosition,
  generateClientMutationId,
} from '@/composables/useOptimisticMove';
import { useWebSocket } from '@/composables/useWebSocket';
import { useToast, getErrorMessage } from '@/composables/useToast';
import AppLayout from '@/layouts/AppLayout.vue';
import IssueDetailDrawer from '@/components/IssueDetailDrawer.vue';
import CreateIssueModal from '@/components/CreateIssueModal.vue';
import CreateWorkspaceModal from '@/components/CreateWorkspaceModal.vue';
import ProjectSettingsModal from '@/components/ProjectSettingsModal.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { Column, CycleWithStats, Issue, Priority } from '@/types/schema';
import {
  Plus,
  RefreshCw,
  AlertCircle,
  Layers,
  LayoutGrid,
  List,
  Archive,
  ArchiveRestore,
  Trash2,
  SlidersHorizontal,
  ChevronLeft,
  ChevronRight,
  ArrowLeft,
  ShieldAlert,
  Calendar,
  Settings,
} from 'lucide-vue-next';

const COLUMN_PAGE_SIZE = 6;

const route = useRoute();
const router = useRouter();
const queryClient = useQueryClient();
const boardStore = useBoardStore();
const workspaceStore = useWorkspaceStore();
const toast = useToast();
const { moveIssue } = useOptimisticMove();

const selectedIssueId = ref<string | null>(null);
const isCreateIssueOpen = ref(false);
const isCreateWorkspaceOpen = ref(false);
const isProjectSettingsOpen = ref(false);
const targetColumnId = ref<string | undefined>(undefined);

const draggingIssueId = ref<string | null>(null);
const draggingFromColumnId = ref<string | null>(null);
const dragOverColumnId = ref<string | null>(null);
const dropIndicator = ref<{ columnId: string; index: number } | null>(null);

const columnPageById = ref<Record<string, number>>({});
const editingWipColumnId = ref<string | null>(null);
const wipDraftValue = ref<number>(0);
const wipDraftError = ref<string | null>(null);
const savingWipColumnId = ref<string | null>(null);
const wipInputRefs = new Map<string, HTMLInputElement>();

const isOwner = computed(() => workspaceStore.currentRole === 'owner');
const isViewer = computed(() => workspaceStore.currentRole === 'viewer');

const slugParam = computed(() => {
  const p = route.params.slug;
  return Array.isArray(p) ? p[0] : (p || workspaceStore.activeSlug);
});

const projectIdParam = computed(() => {
  const p = route.params.projectId;
  return Array.isArray(p) ? p[0] : (p || workspaceStore.currentProject?.id || '');
});

const loadedWorkspaceSlug = ref<string | null>(null);
const isWorkspaceSyncing = ref(false);

// Reactively sync workspace & project stores if URL params change
watch(
  [slugParam, projectIdParam],
  async ([slug, projectId]) => {
    if (
      slug &&
      (slug !== workspaceStore.activeSlug ||
        (loadedWorkspaceSlug.value !== slug && workspaceStore.projects.length === 0))
    ) {
      loadedWorkspaceSlug.value = slug;
      isWorkspaceSyncing.value = true;
      if (slug !== workspaceStore.activeSlug) {
        workspaceStore.switchWorkspaceBySlug(slug);
      }
      try {
        await workspaceStore.fetchWorkspaceDetails(slug);
        await workspaceStore.fetchProjects(slug);
      } catch {
        // Handled by query
      } finally {
        isWorkspaceSyncing.value = false;
      }
    }
    if (projectId && (!workspaceStore.currentProject || workspaceStore.currentProject.id !== projectId)) {
      const match = workspaceStore.projects.find((p) => p.id === projectId);
      if (match) {
        workspaceStore.setCurrentProject(match);
      }
    }
  },
  { immediate: true }
);

// TanStack Query for Board snapshot
const {
  data: boardResponse,
  isLoading,
  isError,
  error,
  refetch,
} = useQuery({
  queryKey: computed(() => ['board', slugParam.value, projectIdParam.value]),
  queryFn: async () => {
    if (!slugParam.value || !projectIdParam.value) return null;
    const res = await getBoard(slugParam.value, projectIdParam.value);
    boardStore.hydrateBoard(res);
    return res;
  },
  enabled: computed(() => !!slugParam.value && !!projectIdParam.value),
});

// Watch data to ensure hydration
watch(
  () => boardResponse.value,
  (val) => {
    if (val) {
      boardStore.hydrateBoard(val);
      if (val.project) {
        workspaceStore.setCurrentProject(val.project);
      }
    }
  }
);

// Real-time WebSocket synchronization for active project board
useWebSocket({
  slug: slugParam,
  projectId: projectIdParam,
  onReconnected: () => {
    void refetch();
  },
});

const { data: projectCycles } = useQuery({
  queryKey: computed(() => ['cycles', slugParam.value, projectIdParam.value]),
  queryFn: () => listCycles(slugParam.value, projectIdParam.value),
  enabled: computed(() => !!slugParam.value && !!projectIdParam.value),
});

const cycleNameById = computed<Record<string, string>>(() => {
  const map: Record<string, string> = {};
  for (const cyc of (projectCycles.value || []) as CycleWithStats[]) {
    map[cyc.id] = cyc.name;
  }
  return map;
});

const archivedSearch = ref('');
const restoringArchivedId = ref<string | null>(null);
const archivedDeleteTarget = ref<Issue | null>(null);
const isDeletingArchived = ref(false);

const {
  data: archivedIssuesData,
  isLoading: isArchivedLoading,
  refetch: refetchArchived,
} = useQuery({
  queryKey: computed(() => ['archived-issues', slugParam.value, projectIdParam.value]),
  queryFn: () => listArchivedIssues(slugParam.value, projectIdParam.value),
  enabled: computed(
    () => boardStore.viewMode === 'archived' && !!slugParam.value && !!projectIdParam.value
  ),
});

const filteredArchivedIssues = computed<Issue[]>(() => {
  const list = (archivedIssuesData.value || []) as Issue[];
  const q = archivedSearch.value.trim().toLowerCase();
  if (!q) return list;
  return list.filter(
    (item) =>
      item.title.toLowerCase().includes(q) ||
      getIssueKey(item).toLowerCase().includes(q)
  );
});

async function handleRestoreArchivedIssue(item: Issue): Promise<void> {
  const slug = slugParam.value;
  if (!slug || restoringArchivedId.value) return;
  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  restoringArchivedId.value = item.id;
  try {
    const restored = await apiRestoreIssue(slug, item.id, {
      version: item.version,
      client_mutation_id: mutId,
    });
    boardStore.upsertIssue(restored);
    await refetchArchived();
    void queryClient.invalidateQueries({ queryKey: ['board', slug, projectIdParam.value] });
    void queryClient.invalidateQueries({ queryKey: ['cycles', slug, projectIdParam.value] });
    toast.success(`Restored ${getIssueKey(item)}`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(getErrorMessage(err, 'Failed to restore issue'));
  } finally {
    restoringArchivedId.value = null;
  }
}

async function handleConfirmDeleteArchived(): Promise<void> {
  const slug = slugParam.value;
  const target = archivedDeleteTarget.value;
  if (!slug || !target || isDeletingArchived.value) return;
  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isDeletingArchived.value = true;
  try {
    await apiDeleteIssue(slug, target.id, mutId);
    boardStore.removeIssue(target.id);
    archivedDeleteTarget.value = null;
    await refetchArchived();
    toast.success(`Permanently deleted ${getIssueKey(target)}`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(getErrorMessage(err, 'Failed to delete issue'));
  } finally {
    isDeletingArchived.value = false;
  }
}

watch(
  () => route.query.issue,
  (issueQuery) => {
    const q = Array.isArray(issueQuery) ? issueQuery[0] : issueQuery;
    if (q && typeof q === 'string') {
      selectedIssueId.value = q;
      boardStore.setActiveIssue(q);
    }
  },
  { immediate: true }
);

watch(
  () => boardStore.activeIssueId,
  (activeId) => {
    if (activeId && activeId !== selectedIssueId.value) {
      selectedIssueId.value = activeId;
    }
  }
);

const columns = computed<Column[]>(() => {
  return boardStore.columnOrder.map((id) => boardStore.columnsById[id]).filter(Boolean);
});

const filteredListIssues = computed<Issue[]>(() => boardStore.filteredIssues);

function getColumnIssues(colId: string): Issue[] {
  return boardStore.getIssuesByColumn(colId);
}

function getColumnTotalPages(colId: string): number {
  const total = getColumnIssues(colId).length;
  return Math.max(1, Math.ceil(total / COLUMN_PAGE_SIZE));
}

function getColumnPage(colId: string): number {
  const rawPage = columnPageById.value[colId] ?? 1;
  const totalPages = getColumnTotalPages(colId);
  return Math.max(1, Math.min(rawPage, totalPages));
}

function setColumnPage(colId: string, page: number): void {
  const totalPages = getColumnTotalPages(colId);
  columnPageById.value = {
    ...columnPageById.value,
    [colId]: Math.max(1, Math.min(page, totalPages)),
  };
}

function getPaginatedColumnIssues(colId: string): Issue[] {
  const all = getColumnIssues(colId);
  const page = getColumnPage(colId);
  const start = (page - 1) * COLUMN_PAGE_SIZE;
  return all.slice(start, start + COLUMN_PAGE_SIZE);
}

watch(
  [() => boardStore.activeFilters, projectIdParam],
  () => {
    columnPageById.value = {};
  },
  { deep: true }
);

watch(
  () =>
    columns.value.map((col) => ({
      id: col.id,
      totalPages: getColumnTotalPages(col.id),
    })),
  (entries) => {
    let changed = false;
    const next = { ...columnPageById.value };
    for (const { id, totalPages } of entries) {
      const current = next[id];
      if (current !== undefined && current > totalPages) {
        next[id] = Math.max(1, totalPages);
        changed = true;
      }
    }
    if (changed) {
      columnPageById.value = next;
    }
  }
);

watch(isOwner, (owner) => {
  if (!owner) {
    closeWipPopover();
  }
});

watch(projectIdParam, () => {
  closeWipPopover();
});

function getColumnWipLimit(col: Column): number {
  return col.wipLimit ?? col.wip_limit ?? 0;
}

function setWipInputRef(colId: string, el: HTMLInputElement | null): void {
  if (el) {
    wipInputRefs.set(colId, el);
  } else {
    wipInputRefs.delete(colId);
  }
}

function openWipPopover(col: Column): void {
  if (!isOwner.value) return;
  if (editingWipColumnId.value === col.id) {
    closeWipPopover();
    return;
  }
  editingWipColumnId.value = col.id;
  wipDraftValue.value = getColumnWipLimit(col);
  wipDraftError.value = null;
  void nextTick(() => {
    const input = wipInputRefs.get(col.id);
    if (input) {
      input.focus();
      input.select();
    }
  });
}

function closeWipPopover(): void {
  editingWipColumnId.value = null;
  wipDraftError.value = null;
}

async function saveWipLimit(col: Column): Promise<void> {
  if (!isOwner.value || !slugParam.value || !projectIdParam.value) return;
  if (savingWipColumnId.value === col.id) return;

  const parsed = Number(wipDraftValue.value);
  if (!Number.isFinite(parsed) || !Number.isInteger(parsed) || parsed < 0) {
    wipDraftError.value = 'Enter a whole number 0 or greater.';
    return;
  }

  wipDraftError.value = null;
  const clientMutationId = generateClientMutationId();
  boardStore.trackMutation(clientMutationId);
  savingWipColumnId.value = col.id;

  try {
    const updatedColumn = await updateColumnWipLimit(
      slugParam.value,
      projectIdParam.value,
      col.id,
      parsed,
      clientMutationId
    );
    boardStore.updateColumn(updatedColumn);
    editingWipColumnId.value = null;
    void queryClient.invalidateQueries({ queryKey: ['telemetry'] });
    void queryClient.invalidateQueries({ queryKey: ['activity'] });
    const limitLabel = parsed === 0 ? 'unlimited' : String(parsed);
    toast.success(`Updated ${col.name} column limit to ${limitLabel}`);
  } catch (err: unknown) {
    boardStore.clearMutation(clientMutationId);
    toast.error(getErrorMessage(err, 'Failed to update column limit'));
  } finally {
    savingWipColumnId.value = null;
  }
}

function getFilteredColumnIssues(colId: string): Issue[] {
  return getColumnIssues(colId).filter((card) => card.id !== draggingIssueId.value);
}

function getCardFilteredIndex(colId: string, cardId: string): number {
  return getFilteredColumnIssues(colId).findIndex((card) => card.id === cardId);
}

function shouldShowInsertBefore(colId: string, cardId: string): boolean {
  if (!draggingIssueId.value || !dropIndicator.value) return false;
  if (dropIndicator.value.columnId !== colId) return false;
  if (cardId === draggingIssueId.value) return false;
  const idx = getCardFilteredIndex(colId, cardId);
  return idx !== -1 && dropIndicator.value.index === idx;
}

function shouldShowInsertAtEnd(colId: string): boolean {
  if (!draggingIssueId.value || !dropIndicator.value) return false;
  if (dropIndicator.value.columnId !== colId) return false;
  const filtered = getFilteredColumnIssues(colId);
  return filtered.length > 0 && dropIndicator.value.index >= filtered.length;
}

function clearDragState(): void {
  draggingIssueId.value = null;
  draggingFromColumnId.value = null;
  dragOverColumnId.value = null;
  dropIndicator.value = null;
}

function onDragStart(event: DragEvent, card: Issue): void {
  if (isViewer.value) {
    event.preventDefault();
    return;
  }

  draggingIssueId.value = card.id;
  draggingFromColumnId.value = card.columnId || card.column_id || null;

  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', card.id);
  }
}

function onDragEnd(): void {
  clearDragState();
}

function onCardDragOver(event: DragEvent, colId: string, cardId: string): void {
  if (isViewer.value || !draggingIssueId.value) return;

  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'move';
  }
  dragOverColumnId.value = colId;

  if (cardId === draggingIssueId.value) {
    return;
  }

  const filtered = getFilteredColumnIssues(colId);
  const filteredIdx = filtered.findIndex((c) => c.id === cardId);
  if (filteredIdx === -1) return;

  const targetEl = event.currentTarget as HTMLElement | null;
  if (!targetEl) return;

  const rect = targetEl.getBoundingClientRect();
  const isAfter = event.clientY - rect.top > rect.height / 2;
  const insertIndex = isAfter ? filteredIdx + 1 : filteredIdx;

  dropIndicator.value = { columnId: colId, index: insertIndex };
}

function onColumnDragOver(event: DragEvent, colId: string): void {
  if (isViewer.value || !draggingIssueId.value) return;

  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'move';
  }
  dragOverColumnId.value = colId;

  if (dropIndicator.value?.columnId !== colId) {
    dropIndicator.value = {
      columnId: colId,
      index: getFilteredColumnIssues(colId).length,
    };
  }
}

function onColumnDragLeave(event: DragEvent, colId: string): void {
  const currentTarget = event.currentTarget as HTMLElement | null;
  const related = event.relatedTarget as Node | null;
  if (currentTarget && related && currentTarget.contains(related)) {
    return;
  }

  if (dragOverColumnId.value === colId) {
    dragOverColumnId.value = null;
  }
  if (dropIndicator.value?.columnId === colId) {
    dropIndicator.value = null;
  }
}

async function onColumnDrop(event: DragEvent, colId: string): Promise<void> {
  if (isViewer.value) return;

  const issueId = draggingIssueId.value || event.dataTransfer?.getData('text/plain') || '';
  const sourceColId = draggingFromColumnId.value;
  const targetIndex =
    dropIndicator.value?.columnId === colId
      ? dropIndicator.value.index
      : getFilteredColumnIssues(colId).length;

  clearDragState();

  if (!issueId || !slugParam.value) return;

  const columnIssues = getColumnIssues(colId);
  if (sourceColId === colId) {
    const currentIdx = columnIssues.findIndex((c) => c.id === issueId);
    if (currentIdx !== -1 && targetIndex === currentIdx) {
      return;
    }
  }

  const newPosition = calculateMovePosition(columnIssues, targetIndex, issueId);
  await moveIssue(slugParam.value, issueId, colId, newPosition);
}

function handleOpenIssue(issueId: string): void {
  if (draggingIssueId.value) return;
  selectedIssueId.value = issueId;
  boardStore.setActiveIssue(issueId);
  if (route.query.issue !== issueId) {
    void router.replace({ query: { ...route.query, issue: issueId } });
  }
}

function handleCloseIssue(): void {
  selectedIssueId.value = null;
  boardStore.setActiveIssue(null);
  if (route.query.issue) {
    const nextQuery = { ...route.query };
    delete nextQuery.issue;
    void router.replace({ query: nextQuery });
  }
}

function getIssueCycleName(issue: Issue): string | null {
  const cid = issue.cycleId ?? issue.cycle_id;
  if (!cid) return null;
  return cycleNameById.value[cid] || null;
}

function getIssueColumnName(issue: Issue): string {
  const colId = issue.columnId || issue.column_id || '';
  return boardStore.columnsById[colId]?.name || issue.columnName || issue.column_name || '—';
}

function handleCreateInColumn(colId: string): void {
  targetColumnId.value = colId;
  isCreateIssueOpen.value = true;
}

function handleWorkspaceCreated(newSlug: string): void {
  router.push(`/w/${newSlug}`);
}

function handleProjectDeleted(): void {
  isProjectSettingsOpen.value = false;
  if (slugParam.value) {
    void router.push(`/w/${slugParam.value}`);
  } else {
    void router.push('/workspaces');
  }
}

function getIssueKey(card: Issue): string {
  if (card.key) return card.key;
  const projectKey = workspaceStore.activeProjectKey || 'ENG';
  return `${projectKey}-${card.number}`;
}

function getPriorityBadgeClass(priority: Priority): string {
  switch (priority) {
    case 'urgent':
      return 'bg-error-container/20 text-error border-error/30';
    case 'high':
      return 'bg-amber-400/10 text-amber-400 border-amber-400/30';
    case 'medium':
      return 'bg-primary-container/20 text-primary border-primary/30';
    case 'low':
      return 'bg-secondary/10 text-secondary border-secondary/30';
    default:
      return 'bg-surface-container text-outline border-outline/30';
  }
}

function getColumnCategoryDotClass(category: string): string {
  switch (category) {
    case 'backlog':
      return 'bg-outline';
    case 'unstarted':
      return 'bg-secondary';
    case 'started':
      return 'bg-tertiary';
    case 'completed':
      return 'bg-primary';
    case 'canceled':
      return 'bg-error';
    default:
      return 'bg-outline';
  }
}

function getIssuePoints(issue: Issue): number | null {
  const pts = issue.estimatePoints ?? issue.estimate_points;
  return typeof pts === 'number' ? pts : null;
}

function getIssueDueDateRaw(issue: Issue): string | null {
  const raw = issue.dueDate ?? issue.due_date ?? null;
  if (!raw) return null;
  return raw.slice(0, 10);
}

function isIssueOverdue(issue: Issue): boolean {
  const isoDate = getIssueDueDateRaw(issue);
  if (!isoDate) return false;
  const colId = issue.columnId || issue.column_id || '';
  const colCategory = boardStore.columnsById[colId]?.category;
  if (colCategory === 'completed' || colCategory === 'canceled') return false;
  const now = new Date();
  const todayIso = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
  return isoDate < todayIso;
}

function formatShortDueDate(issue: Issue): string {
  const isoDate = getIssueDueDateRaw(issue);
  if (!isoDate) return '';
  const [y, m, d] = isoDate.split('-').map(Number);
  if (!y || !m || !d) return isoDate;
  const dt = new Date(y, m - 1, d);
  return dt.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
}
</script>

<template>
  <AppLayout>
    <!-- Slide-over Drawer for Issue Details -->
    <IssueDetailDrawer
      :issue-id="selectedIssueId"
      @close="handleCloseIssue"
    />

    <!-- Create Issue Modal -->
    <CreateIssueModal
      :is-open="isCreateIssueOpen"
      :default-column-id="targetColumnId"
      @close="isCreateIssueOpen = false"
    />

    <!-- Create Workspace Modal -->
    <CreateWorkspaceModal
      :is-open="isCreateWorkspaceOpen"
      @close="isCreateWorkspaceOpen = false"
      @created="handleWorkspaceCreated"
    />

    <!-- Project Settings Modal -->
    <ProjectSettingsModal
      :is-open="isProjectSettingsOpen"
      :slug="slugParam"
      :project="workspaceStore.currentProject"
      @close="isProjectSettingsOpen = false"
      @deleted="handleProjectDeleted"
    />

    <!-- Main Board Area with Comfortable Framing and No Desktop Overflow -->
    <div class="relative w-full max-w-[1600px] mx-auto pb-8">
      <!-- Loading State -->
      <div v-if="(isLoading || isWorkspaceSyncing) && columns.length === 0" class="min-h-[400px] flex items-center justify-center">
        <LoadingSpinner size="lg" label="Loading Kanban board..." />
      </div>

      <!-- Error State -->
      <div
        v-else-if="isError"
        class="min-h-[350px] flex flex-col items-center justify-center gap-3 p-8 rounded-2xl bg-surface-container-low border border-outline-variant/20 max-w-lg mx-auto text-center"
      >
        <ShieldAlert
          v-if="error instanceof ApiError && (error.status === 403 || error.status === 404)"
          class="w-8 h-8 text-error shrink-0"
        />
        <AlertCircle v-else class="w-8 h-8 text-error shrink-0" />
        <h3 class="text-sm font-semibold text-on-surface">
          {{
            error instanceof ApiError && error.status === 404
              ? 'Project or workspace not found'
              : error instanceof ApiError && error.status === 403
                ? 'Access denied'
                : 'Failed to load board'
          }}
        </h3>
        <p class="text-xs text-on-surface-variant">
          {{
            error instanceof ApiError && error.status === 404
              ? 'The requested project or workspace could not be found.'
              : error instanceof ApiError && error.status === 403
                ? 'You do not have permission to view this project.'
                : error instanceof Error
                  ? error.message
                  : 'Unknown network error'
          }}
        </p>
        <div class="flex items-center gap-2 pt-1">
          <router-link
            v-if="error instanceof ApiError && (error.status === 403 || error.status === 404)"
            to="/workspaces"
            class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-surface-container-high border border-outline-variant/25 text-xs font-medium text-on-surface hover:bg-surface-container-highest transition-colors"
          >
            <ArrowLeft class="w-3.5 h-3.5 shrink-0" />
            <span>Back to Workspaces</span>
          </router-link>
          <button
            @click="refetch()"
            class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-medium hover:bg-primary/90 transition-colors cursor-pointer"
          >
            <RefreshCw class="w-3.5 h-3.5" />
            <span>Retry</span>
          </button>
        </div>
      </div>

      <!-- Empty State: No Workspace Yet (e.g. skipped onboarding) -->
      <div
        v-else-if="workspaceStore.workspaces.length === 0"
        class="min-h-[400px] flex flex-col items-center justify-center gap-4 p-8 rounded-2xl bg-surface-container-low border border-outline-variant/20 max-w-md mx-auto text-center mt-8"
      >
        <div class="w-12 h-12 rounded-2xl bg-primary-container text-on-primary-container flex items-center justify-center shadow-sm">
          <Layers class="w-6 h-6 shrink-0" />
        </div>
        <div class="flex flex-col gap-1">
          <h3 class="text-base font-semibold text-on-surface">No workspace yet</h3>
          <p class="text-xs text-on-surface-variant leading-relaxed">
            You skipped workspace setup. Create a workspace whenever you're ready to organize projects and track issues on a Kanban board.
          </p>
        </div>
        <button
          @click="isCreateWorkspaceOpen = true"
          class="flex items-center gap-2 px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow cursor-pointer"
        >
          <Plus class="w-4 h-4 shrink-0" />
          <span>Create Workspace</span>
        </button>
      </div>

      <!-- Board / List View Toolbar -->
      <div
        v-else
        class="flex flex-col gap-4 w-full"
      >
        <div class="flex items-center justify-between gap-3">
          <div class="flex items-center gap-2 text-xs text-on-surface-variant font-mono">
            <span>{{ filteredListIssues.length }} issues</span>
          </div>

          <div class="flex items-center gap-2">
            <button
              v-if="workspaceStore.isOwnerOrAdmin && workspaceStore.currentProject"
              type="button"
              data-testid="board-project-settings-btn"
              @click="isProjectSettingsOpen = true"
              title="Project settings"
              aria-label="Project settings"
              class="p-1.5 rounded-lg bg-surface-container hover:bg-surface-container-high border border-outline-variant/20 text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer"
            >
              <Settings class="w-4 h-4 shrink-0" />
            </button>

            <div class="inline-flex items-center p-0.5 rounded-lg bg-surface-container border border-outline-variant/20">
            <button
              type="button"
              data-testid="view-mode-board"
              @click="boardStore.setViewMode('board')"
              :class="[
                boardStore.viewMode === 'board'
                  ? 'bg-primary text-on-primary shadow-sm'
                  : 'text-on-surface-variant hover:text-on-surface'
              ]"
              class="flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer"
            >
              <LayoutGrid class="w-3.5 h-3.5 shrink-0" />
              <span>Board</span>
            </button>
            <button
              type="button"
              data-testid="view-mode-list"
              @click="boardStore.setViewMode('list')"
              :class="[
                boardStore.viewMode === 'list'
                  ? 'bg-primary text-on-primary shadow-sm'
                  : 'text-on-surface-variant hover:text-on-surface'
              ]"
              class="flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer"
            >
              <List class="w-3.5 h-3.5 shrink-0" />
              <span>List</span>
            </button>
            <button
              type="button"
              data-testid="view-mode-archived"
              @click="boardStore.setViewMode('archived')"
              :class="[
                boardStore.viewMode === 'archived'
                  ? 'bg-primary text-on-primary shadow-sm'
                  : 'text-on-surface-variant hover:text-on-surface'
              ]"
              class="flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer"
            >
              <Archive class="w-3.5 h-3.5 shrink-0" />
              <span>Archived</span>
            </button>
          </div>
          </div>
        </div>

        <!-- Archived Issues View -->
        <div
          v-if="boardStore.viewMode === 'archived'"
          data-testid="archived-issues-view"
          class="rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm overflow-hidden"
        >
          <div class="px-4 py-3 border-b border-outline-variant/15 bg-surface-container-low/60 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
            <div class="flex items-center gap-2 text-xs text-on-surface-variant">
              <Archive class="w-4 h-4 text-primary shrink-0" />
              <span class="font-semibold text-on-surface">Archived Issues</span>
              <span class="font-mono text-[11px] text-outline">({{ filteredArchivedIssues.length }})</span>
            </div>
            <input
              v-model="archivedSearch"
              type="search"
              placeholder="Filter archived by key or title..."
              class="px-3 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface placeholder:text-on-surface-variant/60 focus:outline-none focus:border-primary w-full sm:w-64"
            />
          </div>

          <div v-if="isArchivedLoading" class="py-12 flex items-center justify-center">
            <LoadingSpinner size="md" label="Loading archived issues..." />
          </div>

          <div v-else class="overflow-x-auto">
            <table data-testid="archived-issues-table" class="w-full text-left text-xs">
              <thead>
                <tr class="border-b border-outline-variant/15 text-outline text-[11px] font-mono uppercase tracking-wider bg-surface-container-low/40">
                  <th class="py-2.5 px-4">Key</th>
                  <th class="py-2.5 px-4">Title</th>
                  <th class="py-2.5 px-4">Column</th>
                  <th class="py-2.5 px-4">Archived</th>
                  <th class="py-2.5 px-4 text-right">Actions</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-outline-variant/10">
                <tr
                  v-for="item in filteredArchivedIssues"
                  :key="item.id"
                  class="hover:bg-surface-container-low transition-colors"
                >
                  <td
                    @click="handleOpenIssue(item.id)"
                    class="py-3 px-4 font-mono font-semibold text-primary whitespace-nowrap cursor-pointer"
                  >
                    {{ getIssueKey(item) }}
                  </td>
                  <td
                    @click="handleOpenIssue(item.id)"
                    class="py-3 px-4 font-medium text-on-surface max-w-md truncate cursor-pointer"
                  >
                    {{ item.title }}
                  </td>
                  <td class="py-3 px-4 whitespace-nowrap text-on-surface-variant">
                    {{ getIssueColumnName(item) }}
                  </td>
                  <td class="py-3 px-4 whitespace-nowrap font-mono text-[11px] text-outline">
                    {{ (item.archivedAt || item.archived_at) ? new Date((item.archivedAt || item.archived_at)!).toLocaleDateString() : '—' }}
                  </td>
                  <td class="py-3 px-4 whitespace-nowrap text-right">
                    <div class="inline-flex items-center gap-2">
                      <button
                        v-if="workspaceStore.canCreateIssue"
                        type="button"
                        :data-testid="`restore-archived-${item.id}`"
                        :disabled="restoringArchivedId === item.id"
                        @click="handleRestoreArchivedIssue(item)"
                        class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-primary/15 hover:bg-primary/25 text-primary text-[11px] font-semibold transition-colors cursor-pointer disabled:opacity-50"
                      >
                        <LoadingSpinner v-if="restoringArchivedId === item.id" size="xs" />
                        <ArchiveRestore v-else class="w-3.5 h-3.5 shrink-0" />
                        <span>Restore</span>
                      </button>
                      <button
                        v-if="workspaceStore.isOwnerOrAdmin"
                        type="button"
                        :data-testid="`delete-archived-${item.id}`"
                        @click="archivedDeleteTarget = item"
                        title="Delete permanently"
                        :aria-label="`Delete ${getIssueKey(item)} permanently`"
                        class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-error/10 hover:bg-error/20 text-error text-[11px] font-semibold transition-colors cursor-pointer"
                      >
                        <Trash2 class="w-3.5 h-3.5 shrink-0" />
                        <span>Delete</span>
                      </button>
                    </div>
                  </td>
                </tr>
                <tr v-if="filteredArchivedIssues.length === 0">
                  <td colspan="5" class="py-10 text-center text-outline">
                    No archived issues in this project.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- Accessible Issues List / Table View -->
        <div
          v-else-if="boardStore.viewMode === 'list'"
          class="rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm overflow-x-auto"
        >
          <table data-testid="issues-list-table" class="w-full text-left text-xs">
            <thead>
              <tr class="border-b border-outline-variant/15 text-outline text-[11px] font-mono uppercase tracking-wider bg-surface-container-low/60">
                <th class="py-2.5 px-4">Key</th>
                <th class="py-2.5 px-4">Title</th>
                <th class="py-2.5 px-4">Status</th>
                <th class="py-2.5 px-4">Priority</th>
                <th class="py-2.5 px-4">Points</th>
                <th class="py-2.5 px-4">Due</th>
                <th class="py-2.5 px-4">Cycle</th>
                <th class="py-2.5 px-4">Assignee</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-outline-variant/10">
              <tr
                v-for="card in filteredListIssues"
                :key="card.id"
                @click="handleOpenIssue(card.id)"
                class="hover:bg-surface-container-low cursor-pointer transition-colors"
              >
                <td class="py-3 px-4 font-mono font-semibold text-primary whitespace-nowrap">
                  {{ getIssueKey(card) }}
                </td>
                <td class="py-3 px-4 font-medium text-on-surface max-w-md">
                  <div class="flex flex-col gap-1">
                    <span class="truncate">{{ card.title }}</span>
                    <div
                      v-if="(card.labels || []).length > 0"
                      class="flex items-center gap-1 flex-wrap"
                    >
                      <span
                        v-for="lbl in (card.labels || [])"
                        :key="lbl.id"
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-mono bg-surface-container-lowest text-on-surface-variant border border-outline-variant/15"
                      >
                        <span
                          class="w-1.5 h-1.5 rounded-full shrink-0"
                          :style="{ backgroundColor: lbl.colorHex || lbl.color_hex || '#64748b' }"
                        ></span>
                        {{ lbl.name }}
                      </span>
                    </div>
                  </div>
                </td>
                <td class="py-3 px-4 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded-full bg-surface-container text-on-surface-variant text-[11px]">
                    {{ getIssueColumnName(card) }}
                  </span>
                </td>
                <td class="py-3 px-4 whitespace-nowrap">
                  <span
                    class="px-1.5 py-0.5 rounded border text-[10px] font-mono uppercase tracking-wider"
                    :class="getPriorityBadgeClass(card.priority)"
                  >
                    {{ card.priority }}
                  </span>
                </td>
                <td class="py-3 px-4 whitespace-nowrap font-mono text-on-surface-variant">
                  <span
                    v-if="getIssuePoints(card) !== null"
                    class="px-1.5 py-0.5 rounded bg-surface-container text-on-surface text-[11px]"
                  >
                    {{ getIssuePoints(card) }} pts
                  </span>
                  <span v-else class="text-outline">—</span>
                </td>
                <td class="py-3 px-4 whitespace-nowrap font-mono">
                  <span
                    v-if="getIssueDueDateRaw(card)"
                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[11px]"
                    :class="isIssueOverdue(card) ? 'bg-error-container/20 text-error' : 'bg-surface-container text-on-surface-variant'"
                  >
                    <Calendar class="w-3 h-3 shrink-0" />
                    {{ formatShortDueDate(card) }}
                  </span>
                  <span v-else class="text-outline">—</span>
                </td>
                <td class="py-3 px-4 whitespace-nowrap text-on-surface-variant">
                  <span
                    v-if="getIssueCycleName(card)"
                    class="px-2 py-0.5 rounded-md bg-primary-container/20 text-primary text-[11px] font-mono"
                  >
                    {{ getIssueCycleName(card) }}
                  </span>
                  <span v-else class="text-outline">—</span>
                </td>
                <td class="py-3 px-4 whitespace-nowrap text-on-surface-variant">
                  {{ card.assignee?.fullName || card.assignee?.full_name || 'Unassigned' }}
                </td>
              </tr>
              <tr v-if="filteredListIssues.length === 0">
                <td colspan="6" class="py-8 text-center text-outline">
                  No issues match the current filters.
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Responsive Kanban Columns Grid -->
        <div
          v-else
          class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 items-start w-full"
        >
        <div
          v-for="col in columns"
          :key="col.id"
          :data-testid="`board-column-${col.id}`"
          @dragover.prevent="onColumnDragOver($event, col.id)"
          @dragleave="onColumnDragLeave($event, col.id)"
          @drop.prevent="onColumnDrop($event, col.id)"
          :class="[
            dragOverColumnId === col.id && draggingIssueId
              ? 'ring-2 ring-primary/50 bg-primary/5 border-primary/40'
              : 'bg-surface-container-low/60 border-outline-variant/15'
          ]"
          class="flex flex-col min-w-0 rounded-2xl p-3 sm:p-3.5 border shadow-sm min-h-[160px] lg:min-h-[calc(100vh-11rem)] transition-all"
        >
          <!-- Column Header -->
          <div class="flex items-center justify-between pb-2.5 px-1 border-b border-outline-variant/10 min-w-0">
            <div class="flex items-center gap-2 min-w-0">
              <span
                class="w-2.5 h-2.5 rounded-full shrink-0"
                :class="getColumnCategoryDotClass(col.category)"
              ></span>
              <span class="text-xs font-semibold uppercase tracking-wider text-on-surface font-mono truncate">
                {{ col.name }}
              </span>
              <span
                :data-testid="`column-issue-count-${col.id}`"
                class="text-xs text-outline font-mono shrink-0"
              >
                {{ getColumnIssues(col.id).length }}
              </span>
            </div>

            <div class="relative flex items-center gap-1.5 shrink-0">
              <!-- Owner-Only Editable Column Limit Pill -->
              <button
                v-if="isOwner"
                type="button"
                :data-testid="`wip-limit-trigger-${col.id}`"
                :aria-label="`Edit column limit for ${col.name}`"
                :title="`Edit column limit for ${col.name}`"
                :aria-expanded="editingWipColumnId === col.id"
                @click.stop="openWipPopover(col)"
                :class="[
                  getColumnWipLimit(col) > 0 && getColumnIssues(col.id).length > getColumnWipLimit(col)
                    ? 'bg-error-container text-error font-bold border-error/30'
                    : getColumnWipLimit(col) > 0
                      ? 'bg-surface-container text-on-surface-variant border-outline-variant/30 hover:border-primary/50 hover:text-primary'
                      : 'bg-surface-container/60 text-outline border-outline-variant/20 hover:border-primary/40 hover:text-on-surface'
                ]"
                class="inline-flex items-center gap-1 text-[10px] font-mono px-1.5 py-0.5 rounded border transition-colors shrink-0 cursor-pointer"
              >
                <SlidersHorizontal class="w-3 h-3 shrink-0" />
                <span>{{ getColumnWipLimit(col) > 0 ? `Limit: ${getColumnWipLimit(col)}` : 'Limit' }}</span>
              </button>

              <!-- Read-Only Column Limit Badge for Non-Owners -->
              <span
                v-else-if="getColumnWipLimit(col) > 0"
                :data-testid="`wip-limit-badge-${col.id}`"
                :class="[
                  getColumnIssues(col.id).length > getColumnWipLimit(col)
                    ? 'bg-error-container text-error font-bold border border-error/30'
                    : 'bg-surface-container text-outline'
                ]"
                class="text-[10px] font-mono px-1.5 py-0.5 rounded shrink-0"
                title="Column Limit"
              >
                Limit: {{ getColumnWipLimit(col) }}
              </span>

              <!-- Inline Column Limit Popover (Owner Only) -->
              <div
                v-if="isOwner && editingWipColumnId === col.id"
                :data-testid="`wip-limit-popover-${col.id}`"
                role="dialog"
                :aria-label="`Edit column limit for ${col.name}`"
                @click.stop
                @keydown.escape.prevent="closeWipPopover()"
                class="absolute right-0 top-full mt-1.5 z-30 w-56 rounded-xl bg-surface-container-high border border-outline-variant/30 shadow-lg p-3 flex flex-col gap-2"
              >
                <div class="flex items-center justify-between">
                  <span class="text-[11px] font-semibold text-on-surface font-mono truncate">
                    {{ col.name }} Column Limit
                  </span>
                </div>

                <input
                  :ref="(el) => setWipInputRef(col.id, el as HTMLInputElement | null)"
                  v-model.number="wipDraftValue"
                  :data-testid="`wip-limit-input-${col.id}`"
                  :aria-label="`Column limit for ${col.name}`"
                  type="number"
                  min="0"
                  step="1"
                  @keydown.enter.prevent="saveWipLimit(col)"
                  @keydown.escape.prevent="closeWipPopover()"
                  class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container text-xs font-mono text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary"
                />

                <p v-if="wipDraftError" class="text-[11px] text-error leading-tight">
                  {{ wipDraftError }}
                </p>
                <p v-else class="text-[10px] text-outline leading-tight">
                  0 = unlimited issues in column
                </p>

                <div class="flex items-center justify-end gap-1.5 pt-1">
                  <button
                    type="button"
                    :data-testid="`wip-limit-cancel-${col.id}`"
                    :disabled="savingWipColumnId === col.id"
                    @click="closeWipPopover()"
                    class="px-2 py-1 rounded-md text-[11px] font-medium text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-colors disabled:opacity-50 cursor-pointer"
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    :data-testid="`wip-limit-save-${col.id}`"
                    :disabled="savingWipColumnId === col.id"
                    @click="saveWipLimit(col)"
                    class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-medium bg-primary text-on-primary hover:bg-primary/90 transition-colors disabled:opacity-60 cursor-pointer"
                  >
                    <LoadingSpinner v-if="savingWipColumnId === col.id" size="xs" />
                    <span>Save</span>
                  </button>
                </div>
              </div>

              <!-- + Add Card Button in Column -->
              <button
                v-if="!isViewer"
                @click="handleCreateInColumn(col.id)"
                class="w-6 h-6 rounded flex items-center justify-center text-outline hover:text-on-surface hover:bg-surface-container transition-colors cursor-pointer"
                title="Add issue to column"
                aria-label="Add issue to column"
              >
                <Plus class="w-3.5 h-3.5" />
              </button>
            </div>
          </div>

          <!-- Cards Stack -->
          <div class="relative flex flex-col gap-2.5 pt-3 flex-1 min-w-0">
            <div
              v-for="card in getPaginatedColumnIssues(col.id)"
              :key="card.id"
              :data-testid="`issue-card-${card.id}`"
              :draggable="!isViewer"
              @dragstart="onDragStart($event, card)"
              @dragend="onDragEnd"
              @dragover.prevent.stop="onCardDragOver($event, col.id, card.id)"
              @click="handleOpenIssue(card.id)"
              :class="[
                draggingIssueId === card.id
                  ? 'opacity-40 scale-[0.98] border-primary/50'
                  : 'hover:bg-surface-container-high hover:border-primary/40 border-outline-variant/15',
                isViewer ? 'cursor-pointer' : 'cursor-grab active:cursor-grabbing'
              ]"
              class="group relative p-3 rounded-xl bg-surface-container transition-all duration-150 shadow-sm border flex flex-col gap-2 min-w-0"
            >
              <!-- Visual Insertion Indicator (Before Card) -->
              <div
                v-if="shouldShowInsertBefore(col.id, card.id)"
                class="pointer-events-none absolute -top-1.5 left-1 right-1 h-0.5 rounded-full bg-primary shadow-[0_0_8px_var(--primary)] z-10"
              ></div>

              <!-- Card Top: Ticket Key + Points + Priority Badge -->
              <div class="flex items-center justify-between gap-2 min-w-0">
                <span class="text-xs font-mono font-semibold text-primary truncate">
                  {{ getIssueKey(card) }}
                </span>

                <div class="flex items-center gap-1.5 shrink-0">
                  <span
                    v-if="getIssuePoints(card) !== null"
                    class="px-1.5 py-0.2 rounded bg-surface-container-highest text-on-surface-variant text-[10px] font-mono"
                    :title="`${getIssuePoints(card)} story points`"
                  >
                    {{ getIssuePoints(card) }} pts
                  </span>
                  <span
                    class="px-1.5 py-0.2 rounded border text-[10px] font-mono uppercase tracking-wider"
                    :class="getPriorityBadgeClass(card.priority)"
                  >
                    {{ card.priority }}
                  </span>
                </div>
              </div>

              <!-- Card Title -->
              <p class="text-xs font-medium text-on-surface leading-snug line-clamp-2 break-words">
                {{ card.title }}
              </p>

              <!-- Card Footer: Labels, Due Date & Assignee -->
              <div class="flex items-center justify-between gap-2 pt-1 text-[11px] text-outline min-w-0">
                <!-- Labels & Due Date -->
                <div class="flex items-center gap-1 flex-wrap min-w-0">
                  <span
                    v-for="lbl in (card.labels || [])"
                    :key="lbl.id"
                    class="inline-flex items-center gap-1 px-1.5 py-0.2 rounded text-[10px] font-mono bg-surface-container-lowest text-on-surface-variant border border-outline-variant/15 truncate max-w-[120px]"
                  >
                    <span
                      class="w-1.5 h-1.5 rounded-full shrink-0"
                      :style="{ backgroundColor: lbl.colorHex || lbl.color_hex || '#64748b' }"
                    ></span>
                    <span class="truncate">{{ lbl.name }}</span>
                  </span>
                  <span
                    v-if="getIssueDueDateRaw(card)"
                    class="inline-flex items-center gap-1 px-1.5 py-0.2 rounded text-[10px] font-mono border shrink-0"
                    :class="isIssueOverdue(card)
                      ? 'bg-error-container/20 text-error border-error/30'
                      : 'bg-surface-container text-on-surface-variant border-outline-variant/15'"
                    :title="isIssueOverdue(card) ? 'Overdue' : 'Due date'"
                  >
                    <Calendar class="w-2.5 h-2.5 shrink-0" />
                    {{ formatShortDueDate(card) }}
                  </span>
                </div>

                <!-- Assignee Avatar -->
                <div
                  v-if="card.assignee"
                  class="w-5 h-5 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[10px] shrink-0 ml-auto overflow-hidden"
                  :title="card.assignee.fullName || card.assignee.full_name || card.assignee.email"
                >
                  <img
                    v-if="card.assignee.avatarUrl || card.assignee.avatar_url"
                    :src="(card.assignee.avatarUrl || card.assignee.avatar_url)!"
                    class="w-full h-full object-cover"
                  />
                  <span v-else>{{ (card.assignee.fullName || card.assignee.full_name || 'U')[0] }}</span>
                </div>
              </div>
            </div>

            <!-- Visual Insertion Indicator (End of Column) -->
            <div
              v-if="shouldShowInsertAtEnd(col.id)"
              class="pointer-events-none h-0.5 mx-1 rounded-full bg-primary shadow-[0_0_8px_var(--primary)]"
            ></div>

            <!-- Empty Column Drop Zone Placeholder -->
            <div
              v-if="getColumnIssues(col.id).length === 0"
              :class="[
                dragOverColumnId === col.id && draggingIssueId
                  ? 'border-primary/60 bg-primary/10 text-primary'
                  : 'border-outline-variant/20 text-outline'
              ]"
              class="flex-1 flex flex-col items-center justify-center p-4 rounded-xl border border-dashed text-center text-xs min-h-[60px] lg:min-h-[100px] transition-colors"
            >
              <span>{{ dragOverColumnId === col.id && draggingIssueId ? 'Drop issue here' : 'No issues' }}</span>
            </div>
          </div>

          <!-- Compact Column Pagination Bar -->
          <div
            v-if="getColumnIssues(col.id).length > COLUMN_PAGE_SIZE"
            :data-testid="`column-pagination-${col.id}`"
            class="flex items-center justify-between pt-2.5 mt-2.5 border-t border-outline-variant/10 text-[11px] font-mono text-on-surface-variant"
          >
            <button
              type="button"
              :data-testid="`col-page-prev-${col.id}`"
              :aria-label="`Previous page for ${col.name}`"
              :disabled="getColumnPage(col.id) <= 1"
              @click.stop="setColumnPage(col.id, getColumnPage(col.id) - 1)"
              class="inline-flex items-center gap-0.5 px-2 py-1 rounded-md bg-surface-container hover:bg-surface-container-high disabled:opacity-40 disabled:pointer-events-none transition-colors cursor-pointer"
            >
              <ChevronLeft class="w-3.5 h-3.5 shrink-0" />
              <span>Prev</span>
            </button>

            <span :data-testid="`col-page-indicator-${col.id}`" class="text-outline">
              Page {{ getColumnPage(col.id) }} / {{ getColumnTotalPages(col.id) }}
            </span>

            <button
              type="button"
              :data-testid="`col-page-next-${col.id}`"
              :aria-label="`Next page for ${col.name}`"
              :disabled="getColumnPage(col.id) >= getColumnTotalPages(col.id)"
              @click.stop="setColumnPage(col.id, getColumnPage(col.id) + 1)"
              class="inline-flex items-center gap-0.5 px-2 py-1 rounded-md bg-surface-container hover:bg-surface-container-high disabled:opacity-40 disabled:pointer-events-none transition-colors cursor-pointer"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 shrink-0" />
            </button>
          </div>
        </div>
        </div>
      </div>
    </div>

    <!-- Permanent Delete Archived Issue Modal -->
    <div
      v-if="archivedDeleteTarget"
      role="dialog"
      aria-modal="true"
      aria-label="Delete Archived Issue Permanently"
      data-testid="archived-delete-confirm-modal"
      class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
      @click.self="archivedDeleteTarget = null"
    >
      <div class="w-full max-w-md rounded-2xl bg-surface-container-low border border-error/30 shadow-2xl p-6 space-y-4">
        <div class="flex items-start gap-3">
          <div class="w-10 h-10 rounded-xl bg-error/15 text-error flex items-center justify-center shrink-0">
            <Trash2 class="w-5 h-5 shrink-0" />
          </div>
          <div class="space-y-1">
            <h3 class="text-sm font-bold text-on-surface">
              Delete {{ getIssueKey(archivedDeleteTarget) }} permanently?
            </h3>
            <p class="text-xs text-on-surface-variant leading-relaxed">
              This permanently removes <span class="font-mono font-semibold text-on-surface">{{ getIssueKey(archivedDeleteTarget) }}</span>
              and all of its comments. This action cannot be undone.
            </p>
          </div>
        </div>

        <div class="flex items-center justify-end gap-2 pt-2">
          <button
            type="button"
            :disabled="isDeletingArchived"
            @click="archivedDeleteTarget = null"
            class="px-3.5 py-2 rounded-lg bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-colors cursor-pointer disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="button"
            data-testid="archived-confirm-delete-btn"
            :disabled="isDeletingArchived"
            @click="handleConfirmDeleteArchived"
            class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-error text-on-error text-xs font-semibold hover:bg-error/90 transition-colors cursor-pointer disabled:opacity-60"
          >
            <LoadingSpinner v-if="isDeletingArchived" size="xs" />
            <Trash2 v-else class="w-3.5 h-3.5 shrink-0" />
            <span>Delete Permanently</span>
          </button>
        </div>
      </div>
    </div>
  </AppLayout>
</template>
