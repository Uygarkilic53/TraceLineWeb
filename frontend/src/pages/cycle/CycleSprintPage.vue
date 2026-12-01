<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useRoute } from 'vue-router';
import { useQuery, useQueryClient } from '@tanstack/vue-query';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import { useToast } from '@/composables/useToast';
import { listCycles, createCycle, getCycle, updateCycle, deleteCycle } from '@/api/cycle';
import { getBoard } from '@/api/project';
import { updateIssue } from '@/api/issue';
import { generateClientMutationId } from '@/composables/useOptimisticMove';
import AppLayout from '@/layouts/AppLayout.vue';
import IssueDetailDrawer from '@/components/IssueDetailDrawer.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { CycleStatus, CycleWithStats, Issue, IssueDetail } from '@/types/schema';
import {
  Plus,
  Repeat,
  Play,
  CheckCircle2,
  Trash2,
  Pencil,
  Calendar,
  X,
  Unlink,
  Link2,
} from 'lucide-vue-next';

const route = useRoute();
const queryClient = useQueryClient();
const workspaceStore = useWorkspaceStore();
const boardStore = useBoardStore();
const toast = useToast();

const statusFilter = ref<CycleStatus | ''>('');
const selectedCycleId = ref<string | null>(null);
const selectedIssueId = ref<string | null>(null);

const isModalOpen = ref(false);
const editingCycle = ref<CycleWithStats | null>(null);
const formName = ref('');
const formStartDate = ref('');
const formEndDate = ref('');
const formStatus = ref<'upcoming' | 'active'>('upcoming');
const formError = ref<string | null>(null);
const isSubmitting = ref(false);
const isMutatingCycle = ref(false);
const issueToAssignId = ref('');
const isAssigningIssue = ref(false);

const activeSlug = computed(() => {
  const paramSlug = route.params.slug;
  const resolved = Array.isArray(paramSlug) ? paramSlug[0] : paramSlug;
  return resolved || workspaceStore.activeSlug;
});

const activeProjectId = computed(() => workspaceStore.currentProject?.id || '');
const canMutate = computed(() => workspaceStore.canCreateIssue);

watch(
  activeSlug,
  async (slug) => {
    if (!slug) return;
    if (slug !== workspaceStore.activeSlug) {
      workspaceStore.switchWorkspaceBySlug(slug);
    }
    if (workspaceStore.projects.length === 0) {
      try {
        await workspaceStore.fetchProjects(slug);
      } catch {
        // Handled by empty state
      }
    }
  },
  { immediate: true }
);

const {
  data: cyclesData,
  isLoading: isCyclesLoading,
  refetch: refetchCycles,
} = useQuery({
  queryKey: computed(() => ['cycles', activeSlug.value, activeProjectId.value, statusFilter.value]),
  queryFn: () => listCycles(activeSlug.value, activeProjectId.value, statusFilter.value || undefined),
  enabled: computed(() => !!activeSlug.value && !!activeProjectId.value),
});

const cycles = computed<CycleWithStats[]>(() => cyclesData.value || []);

watch(
  cycles,
  (list) => {
    if (list.length === 0) {
      selectedCycleId.value = null;
      return;
    }
    if (!selectedCycleId.value || !list.some((c) => c.id === selectedCycleId.value)) {
      const active = list.find((c) => c.status === 'active');
      selectedCycleId.value = active ? active.id : list[0].id;
    }
  },
  { immediate: true }
);

const {
  data: cycleDetailData,
  isLoading: isDetailLoading,
  refetch: refetchCycleDetail,
} = useQuery({
  queryKey: computed(() => ['cycle', activeSlug.value, selectedCycleId.value || '']),
  queryFn: () => getCycle(activeSlug.value, selectedCycleId.value!),
  enabled: computed(() => !!activeSlug.value && !!selectedCycleId.value),
});

// Lazy-load project issues when user is on Cycles page so they can assign issues to cycles
const { data: projectBoardData } = useQuery({
  queryKey: computed(() => ['board', activeSlug.value, activeProjectId.value]),
  queryFn: async () => {
    const res = await getBoard(activeSlug.value, activeProjectId.value);
    boardStore.hydrateBoard(res);
    return res;
  },
  enabled: computed(() => canMutate.value && !!activeSlug.value && !!activeProjectId.value),
});

const selectedCycle = computed<CycleWithStats | null>(() => {
  if (cycleDetailData.value?.cycle && cycleDetailData.value.cycle.id === selectedCycleId.value) {
    return cycleDetailData.value.cycle;
  }
  return cycles.value.find((c) => c.id === selectedCycleId.value) || null;
});

const cycleIssues = computed<IssueDetail[]>(() => cycleDetailData.value?.issues || []);

const unassignedProjectIssues = computed<Issue[]>(() => {
  const targetId = selectedCycle.value?.id;
  if (!targetId) return [];
  const all = projectBoardData.value?.issues || Object.values(boardStore.issuesById);
  return all.filter((iss) => (iss.cycleId ?? iss.cycle_id ?? null) !== targetId);
});

function formatDateInput(iso?: string | null): string {
  if (!iso) return '';
  return iso.slice(0, 10);
}

function formatDateLabel(iso?: string | null): string {
  if (!iso) return 'Unscheduled';
  try {
    return new Date(iso).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
  } catch {
    return iso;
  }
}

function openCreateModal(): void {
  editingCycle.value = null;
  formName.value = '';
  formStartDate.value = '';
  formEndDate.value = '';
  formStatus.value = 'upcoming';
  formError.value = null;
  isModalOpen.value = true;
}

function openEditModal(cyc: CycleWithStats): void {
  editingCycle.value = cyc;
  formName.value = cyc.name;
  formStartDate.value = formatDateInput(cyc.startDate ?? cyc.start_date);
  formEndDate.value = formatDateInput(cyc.endDate ?? cyc.end_date);
  formError.value = null;
  isModalOpen.value = true;
}

async function invalidateCycleQueries(): Promise<void> {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ['cycles', activeSlug.value, activeProjectId.value] }),
    queryClient.invalidateQueries({ queryKey: ['cycle', activeSlug.value] }),
    queryClient.invalidateQueries({ queryKey: ['board', activeSlug.value, activeProjectId.value] }),
  ]);
}

async function handleSaveCycle(): Promise<void> {
  const slug = activeSlug.value;
  const projId = activeProjectId.value;
  if (!slug || !projId) return;

  const trimmed = formName.value.trim();
  if (!trimmed) {
    formError.value = 'Cycle name is required.';
    return;
  }

  formError.value = null;
  isSubmitting.value = true;
  try {
    if (editingCycle.value) {
      await updateCycle(slug, editingCycle.value.id, {
        name: trimmed,
        start_date: formStartDate.value || null,
        end_date: formEndDate.value || null,
      });
      toast.success(`Updated cycle "${trimmed}".`);
    } else {
      const created = await createCycle(slug, projId, {
        name: trimmed,
        start_date: formStartDate.value || null,
        end_date: formEndDate.value || null,
        status: formStatus.value,
      });
      selectedCycleId.value = created.id;
      toast.success(`Created cycle "${created.name}".`);
    }
    isModalOpen.value = false;
    await invalidateCycleQueries();
  } catch (err: unknown) {
    formError.value = err instanceof Error ? err.message : 'Failed to save cycle';
  } finally {
    isSubmitting.value = false;
  }
}

async function handleTransitionStatus(cyc: CycleWithStats, nextStatus: 'active' | 'completed'): Promise<void> {
  const slug = activeSlug.value;
  if (!slug || !canMutate.value) return;

  isMutatingCycle.value = true;
  try {
    await updateCycle(slug, cyc.id, { status: nextStatus });
    toast.success(nextStatus === 'active' ? `Started "${cyc.name}".` : `Completed "${cyc.name}".`);
    await invalidateCycleQueries();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to update cycle status');
  } finally {
    isMutatingCycle.value = false;
  }
}

async function handleDeleteCycle(cyc: CycleWithStats): Promise<void> {
  const slug = activeSlug.value;
  if (!slug || !canMutate.value) return;

  isMutatingCycle.value = true;
  try {
    await deleteCycle(slug, cyc.id);
    toast.info(`Deleted cycle "${cyc.name}".`);
    if (selectedCycleId.value === cyc.id) {
      selectedCycleId.value = null;
    }
    await invalidateCycleQueries();
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to delete cycle');
  } finally {
    isMutatingCycle.value = false;
  }
}

async function handleAssignIssue(): Promise<void> {
  const slug = activeSlug.value;
  const cyc = selectedCycle.value;
  if (!slug || !cyc || !issueToAssignId.value || cyc.status === 'completed') return;

  const targetIssue = unassignedProjectIssues.value.find((i) => i.id === issueToAssignId.value);
  if (!targetIssue) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isAssigningIssue.value = true;
  try {
    const updated = await updateIssue(slug, targetIssue.id, {
      cycle_id: cyc.id,
      version: targetIssue.version,
      client_mutation_id: mutId,
    });
    boardStore.upsertIssue(updated);
    issueToAssignId.value = '';
    toast.success(`Assigned ${updated.key} to ${cyc.name}.`);
    await invalidateCycleQueries();
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(err instanceof Error ? err.message : 'Failed to assign issue');
  } finally {
    isAssigningIssue.value = false;
  }
}

async function handleUnassignIssue(iss: IssueDetail): Promise<void> {
  const slug = activeSlug.value;
  if (!slug || !canMutate.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isAssigningIssue.value = true;
  try {
    const updated = await updateIssue(slug, iss.id, {
      cycle_id: null,
      version: iss.version,
      client_mutation_id: mutId,
    });
    boardStore.upsertIssue(updated);
    toast.info(`Removed ${updated.key} from cycle.`);
    await invalidateCycleQueries();
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(err instanceof Error ? err.message : 'Failed to unassign issue');
  } finally {
    isAssigningIssue.value = false;
  }
}

function openIssueDrawer(issueId: string): void {
  selectedIssueId.value = issueId;
  boardStore.setActiveIssue(issueId);
}

function closeIssueDrawer(): void {
  selectedIssueId.value = null;
  boardStore.setActiveIssue(null);
  void refetchCycleDetail();
  void refetchCycles();
}

function statusBadgeClass(status: CycleStatus): string {
  switch (status) {
    case 'active':
      return 'bg-emerald-500/15 text-emerald-400 border-emerald-500/30';
    case 'upcoming':
      return 'bg-primary-container/25 text-primary border-primary/30';
    case 'completed':
      return 'bg-surface-container-high text-outline border-outline-variant/30';
  }
}
</script>

<template>
  <AppLayout>
    <IssueDetailDrawer
      :issue-id="selectedIssueId"
      @close="closeIssueDrawer"
    />

    <div class="flex flex-col w-full pb-16 gap-6">
      <!-- Page Header -->
      <div class="py-4 border-b border-outline-variant/10 flex flex-wrap items-center justify-between gap-4">
        <div>
          <div class="flex items-center gap-2 text-xs text-on-surface-variant font-mono mb-1">
            <span>{{ workspaceStore.activeWorkspaceName }}</span>
            <span>/</span>
            <span>{{ workspaceStore.activeProjectName }}</span>
            <span>/</span>
            <span>Cycles</span>
          </div>
          <h1 class="text-xl font-bold text-on-surface flex items-center gap-2">
            <Repeat class="w-5 h-5 text-primary shrink-0" />
            <span>Sprint Cycles</span>
          </h1>
        </div>

        <div class="flex items-center gap-2.5 flex-wrap">
          <!-- Status Filter Pills -->
          <div class="inline-flex items-center p-0.5 rounded-lg bg-surface-container border border-outline-variant/20 text-xs">
            <button
              v-for="opt in [
                { label: 'All', value: '' },
                { label: 'Active', value: 'active' },
                { label: 'Upcoming', value: 'upcoming' },
                { label: 'Completed', value: 'completed' },
              ]"
              :key="opt.label"
              type="button"
              @click="statusFilter = opt.value as CycleStatus | ''"
              :class="[
                statusFilter === opt.value
                  ? 'bg-primary text-on-primary shadow-sm'
                  : 'text-on-surface-variant hover:text-on-surface'
              ]"
              class="px-2.5 py-1 rounded-md font-medium transition-colors cursor-pointer"
            >
              {{ opt.label }}
            </button>
          </div>

          <button
            v-if="canMutate && activeProjectId"
            type="button"
            data-testid="create-cycle-btn"
            @click="openCreateModal"
            class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 shadow transition-colors cursor-pointer"
          >
            <Plus class="w-3.5 h-3.5 shrink-0" />
            <span>New Cycle</span>
          </button>
        </div>
      </div>

      <!-- No Project Empty State -->
      <div
        v-if="!activeProjectId"
        class="p-8 rounded-2xl bg-surface-container-low border border-outline-variant/20 text-center text-xs text-outline"
      >
        Select or create a project in the sidebar to manage sprint cycles.
      </div>

      <!-- Loading -->
      <div v-else-if="isCyclesLoading && cycles.length === 0" class="min-h-[260px] flex items-center justify-center">
        <LoadingSpinner size="lg" label="Loading project cycles..." />
      </div>

      <!-- Main Split Layout -->
      <div v-else class="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        <!-- Left Column: Cycles Directory -->
        <div class="lg:col-span-4 flex flex-col gap-2.5">
          <div
            v-if="cycles.length === 0"
            class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 text-center text-xs text-outline"
          >
            No cycles found for this filter.
          </div>

          <button
            v-for="cyc in cycles"
            :key="cyc.id"
            type="button"
            @click="selectedCycleId = cyc.id"
            :class="[
              selectedCycleId === cyc.id
                ? 'bg-surface-container border-primary/50 shadow-sm'
                : 'bg-surface-container-lowest border-outline-variant/20 hover:bg-surface-container-low'
            ]"
            class="w-full text-left p-4 rounded-2xl border transition-all cursor-pointer flex flex-col gap-2.5"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-sm font-semibold text-on-surface truncate">{{ cyc.name }}</span>
              <span
                :class="statusBadgeClass(cyc.status)"
                class="px-2 py-0.5 rounded-full border text-[10px] font-mono uppercase tracking-wider shrink-0"
              >
                {{ cyc.status }}
              </span>
            </div>

            <div class="flex items-center justify-between text-[11px] font-mono text-outline">
              <span class="flex items-center gap-1">
                <Calendar class="w-3 h-3 shrink-0" />
                {{ formatDateLabel(cyc.startDate ?? cyc.start_date) }} → {{ formatDateLabel(cyc.endDate ?? cyc.end_date) }}
              </span>
              <span>{{ cyc.stats.completed_issues }}/{{ cyc.stats.total_issues }}</span>
            </div>

            <div class="w-full h-1.5 rounded-full bg-surface-container-high overflow-hidden">
              <div
                class="h-full bg-primary rounded-full transition-all duration-300"
                :style="{ width: `${cyc.stats.completion_rate}%` }"
              ></div>
            </div>
          </button>
        </div>

        <!-- Right Column: Selected Cycle Workspace -->
        <div class="lg:col-span-8 flex flex-col gap-5">
          <div
            v-if="!selectedCycle"
            class="p-8 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 text-center text-xs text-outline"
          >
            Select a cycle to inspect scope, completion metrics, and assigned issues.
          </div>

          <template v-else>
            <!-- Cycle Header & Lifecycle Actions -->
            <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
              <div class="flex flex-wrap items-start justify-between gap-4">
                <div class="flex flex-col gap-1">
                  <div class="flex items-center gap-2.5">
                    <h2 class="text-lg font-bold text-on-surface">{{ selectedCycle.name }}</h2>
                    <span
                      :class="statusBadgeClass(selectedCycle.status)"
                      class="px-2.5 py-0.5 rounded-full border text-[10px] font-mono uppercase tracking-wider"
                    >
                      {{ selectedCycle.status }}
                    </span>
                  </div>
                  <p class="text-xs font-mono text-outline">
                    {{ formatDateLabel(selectedCycle.startDate ?? selectedCycle.start_date) }} —
                    {{ formatDateLabel(selectedCycle.endDate ?? selectedCycle.end_date) }}
                  </p>
                </div>

                <div v-if="canMutate" class="flex items-center gap-2 flex-wrap">
                  <button
                    v-if="selectedCycle.status === 'upcoming'"
                    type="button"
                    data-testid="start-cycle-btn"
                    :disabled="isMutatingCycle"
                    @click="handleTransitionStatus(selectedCycle, 'active')"
                    class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-500/20 text-emerald-400 border border-emerald-500/30 hover:bg-emerald-500/30 text-xs font-semibold transition-colors cursor-pointer disabled:opacity-50"
                  >
                    <Play class="w-3.5 h-3.5 shrink-0" />
                    <span>Start Cycle</span>
                  </button>

                  <button
                    v-if="selectedCycle.status === 'active'"
                    type="button"
                    data-testid="complete-cycle-btn"
                    :disabled="isMutatingCycle"
                    @click="handleTransitionStatus(selectedCycle, 'completed')"
                    class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary hover:bg-primary/90 text-xs font-semibold transition-colors cursor-pointer disabled:opacity-50"
                  >
                    <CheckCircle2 class="w-3.5 h-3.5 shrink-0" />
                    <span>Complete Cycle</span>
                  </button>

                  <button
                    type="button"
                    @click="openEditModal(selectedCycle)"
                    class="p-1.5 rounded-lg bg-surface-container hover:bg-surface-container-high text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer"
                    title="Edit cycle"
                    aria-label="Edit cycle"
                  >
                    <Pencil class="w-3.5 h-3.5 shrink-0" />
                  </button>

                  <button
                    type="button"
                    :disabled="isMutatingCycle"
                    @click="handleDeleteCycle(selectedCycle)"
                    class="p-1.5 rounded-lg bg-surface-container hover:bg-error-container/20 text-outline hover:text-error transition-colors cursor-pointer disabled:opacity-50"
                    title="Delete cycle"
                    aria-label="Delete cycle"
                  >
                    <Trash2 class="w-3.5 h-3.5 shrink-0" />
                  </button>
                </div>
              </div>

              <!-- Progress Bar -->
              <div class="flex flex-col gap-1.5">
                <div class="flex items-center justify-between text-xs font-mono">
                  <span class="text-on-surface-variant">Completion Rate</span>
                  <span class="font-bold text-primary">{{ selectedCycle.stats.completion_rate }}%</span>
                </div>
                <div class="w-full h-2 bg-surface-container-high rounded-full overflow-hidden">
                  <div
                    class="h-full bg-primary rounded-full transition-all duration-300"
                    :style="{ width: `${selectedCycle.stats.completion_rate}%` }"
                  ></div>
                </div>
              </div>

              <!-- Stats Grid -->
              <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-1">
                <div class="p-3 rounded-xl bg-surface-container-low border border-outline-variant/15">
                  <span class="text-[10px] font-mono text-outline uppercase">Total Issues</span>
                  <p class="text-lg font-bold font-mono text-on-surface mt-0.5">{{ selectedCycle.stats.total_issues }}</p>
                </div>
                <div class="p-3 rounded-xl bg-surface-container-low border border-outline-variant/15">
                  <span class="text-[10px] font-mono text-outline uppercase">Completed</span>
                  <p class="text-lg font-bold font-mono text-emerald-400 mt-0.5">{{ selectedCycle.stats.completed_issues }}</p>
                </div>
                <div class="p-3 rounded-xl bg-surface-container-low border border-outline-variant/15">
                  <span class="text-[10px] font-mono text-outline uppercase">In Progress</span>
                  <p class="text-lg font-bold font-mono text-primary mt-0.5">{{ selectedCycle.stats.started_issues }}</p>
                </div>
                <div class="p-3 rounded-xl bg-surface-container-low border border-outline-variant/15">
                  <span class="text-[10px] font-mono text-outline uppercase">Story Points</span>
                  <p class="text-lg font-bold font-mono text-on-surface mt-0.5">
                    {{ selectedCycle.stats.completed_points }} / {{ selectedCycle.stats.total_points }}
                  </p>
                </div>
              </div>
            </div>

            <!-- Assign Issue Bar -->
            <div
              v-if="canMutate"
              class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 flex flex-wrap items-center justify-between gap-3 text-xs"
            >
              <div class="flex items-center gap-2 flex-1 min-w-[220px]">
                <Link2 class="w-4 h-4 text-outline shrink-0" />
                <select
                  v-model="issueToAssignId"
                  :disabled="selectedCycle.status === 'completed' || isAssigningIssue"
                  class="flex-1 bg-surface-container text-on-surface px-3 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none disabled:opacity-50"
                >
                  <option value="">
                    {{
                      selectedCycle.status === 'completed'
                        ? 'Completed cycles are read-only for new assignments'
                        : 'Select a project issue to assign...'
                    }}
                  </option>
                  <option v-for="iss in unassignedProjectIssues" :key="iss.id" :value="iss.id">
                    {{ iss.key || `ENG-${iss.number}` }} — {{ iss.title }}
                  </option>
                </select>
              </div>
              <button
                type="button"
                :disabled="!issueToAssignId || selectedCycle.status === 'completed' || isAssigningIssue"
                @click="handleAssignIssue"
                class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary font-semibold hover:bg-primary/90 transition-colors cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="isAssigningIssue" size="xs" />
                <span>Assign to Cycle</span>
              </button>
            </div>

            <!-- Cycle Issues List -->
            <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant/20 p-5 flex flex-col gap-3">
              <div class="flex items-center justify-between">
                <h3 class="text-sm font-semibold text-on-surface">
                  Cycle Issues ({{ cycleIssues.length }})
                </h3>
                <LoadingSpinner v-if="isDetailLoading" size="xs" />
              </div>

              <div v-if="cycleIssues.length === 0" class="py-8 text-center text-xs text-outline">
                No issues assigned to this cycle yet.
              </div>

              <div v-else class="flex flex-col gap-2">
                <div
                  v-for="iss in cycleIssues"
                  :key="iss.id"
                  @click="openIssueDrawer(iss.id)"
                  class="p-3.5 rounded-xl bg-surface-container hover:bg-surface-container-high transition-colors cursor-pointer border border-outline-variant/15 flex items-center justify-between gap-3"
                >
                  <div class="flex items-center gap-3 min-w-0">
                    <span class="px-2 py-0.5 rounded font-mono text-xs font-semibold text-primary bg-primary-container/20 shrink-0">
                      {{ iss.key }}
                    </span>
                    <span class="text-xs font-medium text-on-surface truncate">
                      {{ iss.title }}
                    </span>
                  </div>

                  <div class="flex items-center gap-2.5 shrink-0">
                    <span class="px-2 py-0.5 rounded-full bg-surface-container-lowest text-[10px] font-mono text-on-surface-variant">
                      {{ iss.columnName || iss.column_name }}
                    </span>
                    <span class="text-[11px] font-mono px-2 py-0.5 rounded bg-surface-container-lowest text-outline capitalize">
                      {{ iss.priority }}
                    </span>
                    <button
                      v-if="canMutate"
                      type="button"
                      @click.stop="handleUnassignIssue(iss)"
                      class="p-1 rounded hover:bg-error-container/20 text-outline hover:text-error transition-colors cursor-pointer"
                      title="Remove from cycle"
                      aria-label="Remove from cycle"
                    >
                      <Unlink class="w-3.5 h-3.5 shrink-0" />
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </template>
        </div>
      </div>
    </div>

    <!-- Create / Edit Cycle Modal -->
    <div v-if="isModalOpen" class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4">
      <div
        role="dialog"
        aria-modal="true"
        :aria-label="editingCycle ? 'Edit Cycle' : 'Create Sprint Cycle'"
        class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4"
      >
        <div class="flex items-start justify-between">
          <div>
            <h3 class="text-sm font-semibold text-on-surface">
              {{ editingCycle ? 'Edit Cycle' : 'Create Sprint Cycle' }}
            </h3>
            <p class="text-[11px] text-on-surface-variant">
              {{ editingCycle ? 'Update cycle name or dates' : 'Schedule an upcoming or active sprint' }}
            </p>
          </div>
          <button
            type="button"
            @click="isModalOpen = false"
            class="text-outline hover:text-on-surface p-1 cursor-pointer"
            aria-label="Close modal"
            title="Close modal"
          >
            <X class="w-4 h-4 shrink-0" />
          </button>
        </div>

        <div v-if="formError" class="p-3 rounded-xl bg-error-container/20 border border-error/30 text-xs text-error">
          {{ formError }}
        </div>

        <form @submit.prevent="handleSaveCycle" class="space-y-3.5 text-xs">
          <div>
            <label class="block text-outline mb-1">Cycle Name</label>
            <input
              v-model="formName"
              type="text"
              required
              :disabled="isSubmitting"
              placeholder="e.g. Sprint 25"
              class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary"
            />
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-outline mb-1">Start Date</label>
              <input
                v-model="formStartDate"
                type="date"
                :disabled="isSubmitting"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none"
              />
            </div>
            <div>
              <label class="block text-outline mb-1">End Date</label>
              <input
                v-model="formEndDate"
                type="date"
                :disabled="isSubmitting"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none"
              />
            </div>
          </div>

          <div v-if="!editingCycle">
            <label class="block text-outline mb-1">Initial Status</label>
            <select
              v-model="formStatus"
              :disabled="isSubmitting"
              class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none capitalize"
            >
              <option value="upcoming">Upcoming</option>
              <option value="active">Active (only 1 active cycle per project)</option>
            </select>
          </div>

          <div class="flex gap-2 pt-2">
            <button
              type="button"
              @click="isModalOpen = false"
              :disabled="isSubmitting"
              class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-all cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="submit"
              :disabled="isSubmitting"
              class="flex-1 flex items-center justify-center gap-1.5 py-2 px-3 rounded-xl bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all cursor-pointer disabled:opacity-60"
            >
              <LoadingSpinner v-if="isSubmitting" size="xs" />
              <span>{{ editingCycle ? 'Save Changes' : 'Create Cycle' }}</span>
            </button>
          </div>
        </form>
      </div>
    </div>
  </AppLayout>
</template>
