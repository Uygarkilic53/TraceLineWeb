<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useQueryClient } from '@tanstack/vue-query';
import {
  createColumn as apiCreateColumn,
  updateColumn as apiUpdateColumn,
  deleteColumn as apiDeleteColumn,
} from '@/api/project';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { generateClientMutationId } from '@/composables/useOptimisticMove';
import { useToast, getErrorMessage } from '@/composables/useToast';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { Column, ColumnCategory, Project } from '@/types/schema';
import {
  X,
  Save,
  Trash2,
  Plus,
  ChevronUp,
  ChevronDown,
  ShieldAlert,
  Settings,
  Columns3,
} from 'lucide-vue-next';

interface ColumnDraft {
  name: string;
  category: ColumnCategory;
  wipLimit: number;
}

const props = defineProps<{
  isOpen: boolean;
  slug: string;
  project: Project | null;
}>();

const emit = defineEmits<{
  close: [];
  deleted: [];
}>();

const queryClient = useQueryClient();
const boardStore = useBoardStore();
const workspaceStore = useWorkspaceStore();
const toast = useToast();

const activeTab = ref<'general' | 'columns'>('general');
const isOwner = computed(() => workspaceStore.currentRole === 'owner');

// General tab state
const projectName = ref('');
const projectDescription = ref('');
const generalError = ref<string | null>(null);
const isSavingGeneral = ref(false);

// Delete project state
const deleteConfirmKey = ref('');
const deleteProjectError = ref<string | null>(null);
const isDeletingProject = ref(false);

// Columns tab state
const draftsByColumnId = ref<Record<string, ColumnDraft>>({});
const newColName = ref('');
const newColCategory = ref<ColumnCategory>('started');
const isCreatingColumn = ref(false);
const busyColumnId = ref<string | null>(null);
const columnsError = ref<string | null>(null);

const categoryOptions: Array<{ value: ColumnCategory; label: string }> = [
  { value: 'backlog', label: 'Backlog' },
  { value: 'unstarted', label: 'Unstarted' },
  { value: 'started', label: 'Started' },
  { value: 'completed', label: 'Completed' },
  { value: 'canceled', label: 'Canceled' },
];

function syncDrafts(): void {
  const next: Record<string, ColumnDraft> = {};
  for (const col of boardStore.columns) {
    next[col.id] = {
      name: col.name,
      category: col.category,
      wipLimit: col.wipLimit ?? col.wip_limit ?? 0,
    };
  }
  draftsByColumnId.value = next;
}

watch(
  () => [props.isOpen, props.project] as const,
  ([open, proj]) => {
    if (!open) return;
    activeTab.value = 'general';
    generalError.value = null;
    deleteProjectError.value = null;
    deleteConfirmKey.value = '';
    columnsError.value = null;
    if (proj) {
      projectName.value = proj.name || '';
      projectDescription.value = proj.description || '';
    }
    syncDrafts();
  },
  { immediate: true }
);

watch(
  () => boardStore.columns,
  () => {
    if (props.isOpen) {
      syncDrafts();
    }
  }
);

function invalidateBoardQueries(): void {
  if (props.slug && props.project?.id) {
    void queryClient.invalidateQueries({ queryKey: ['board', props.slug, props.project.id] });
  }
}

async function handleSaveGeneral(): Promise<void> {
  generalError.value = null;
  if (!props.slug || !props.project) return;
  const trimmedName = projectName.value.trim();
  if (!trimmedName || trimmedName.length > 100) {
    generalError.value = 'Project name must be between 1 and 100 characters.';
    return;
  }

  const trimmedDesc = projectDescription.value.trim();
  isSavingGeneral.value = true;
  try {
    await workspaceStore.updateProject(props.slug, props.project.id, {
      name: trimmedName,
      description: trimmedDesc === '' ? null : projectDescription.value,
    });
    invalidateBoardQueries();
    toast.success('Project settings updated.');
  } catch (err: unknown) {
    generalError.value = getErrorMessage(err, 'Failed to update project settings.');
  } finally {
    isSavingGeneral.value = false;
  }
}

async function handleDeleteProject(): Promise<void> {
  deleteProjectError.value = null;
  if (!props.slug || !props.project) return;
  if (deleteConfirmKey.value.trim().toUpperCase() !== props.project.key.toUpperCase()) {
    deleteProjectError.value = `Type "${props.project.key}" to confirm permanent deletion.`;
    return;
  }

  isDeletingProject.value = true;
  try {
    await workspaceStore.deleteProject(props.slug, props.project.id);
    toast.success(`Deleted project ${props.project.name}.`);
    emit('deleted');
    emit('close');
  } catch (err: unknown) {
    deleteProjectError.value = getErrorMessage(err, 'Failed to delete project.');
  } finally {
    isDeletingProject.value = false;
  }
}

async function handleAddColumn(): Promise<void> {
  columnsError.value = null;
  if (!props.slug || !props.project) return;
  const trimmed = newColName.value.trim();
  if (!trimmed || trimmed.length > 100) {
    columnsError.value = 'Column name must be between 1 and 100 characters.';
    return;
  }

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isCreatingColumn.value = true;
  try {
    const created = await apiCreateColumn(props.slug, props.project.id, {
      name: trimmed,
      category: newColCategory.value,
      client_mutation_id: mutId,
    });
    boardStore.updateColumn(created);
    newColName.value = '';
    invalidateBoardQueries();
    toast.success(`Added column "${created.name}".`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    columnsError.value = getErrorMessage(err, 'Failed to create column.');
  } finally {
    isCreatingColumn.value = false;
  }
}

async function handleSaveColumn(col: Column): Promise<void> {
  columnsError.value = null;
  if (!props.slug || !props.project) return;
  const draft = draftsByColumnId.value[col.id];
  if (!draft) return;

  const trimmedName = draft.name.trim();
  if (!trimmedName || trimmedName.length > 100) {
    columnsError.value = 'Column name must be between 1 and 100 characters.';
    return;
  }
  const currentWip = col.wipLimit ?? col.wip_limit ?? 0;
  const wipChanged = isOwner.value && draft.wipLimit !== currentWip;
  if (wipChanged && (!Number.isInteger(draft.wipLimit) || draft.wipLimit < 0)) {
    columnsError.value = 'WIP limit must be a non-negative integer.';
    return;
  }

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  busyColumnId.value = col.id;
  try {
    const updated = await apiUpdateColumn(props.slug, props.project.id, col.id, {
      name: trimmedName,
      category: draft.category,
      ...(wipChanged ? { wip_limit: draft.wipLimit } : {}),
      client_mutation_id: mutId,
    });
    boardStore.updateColumn(updated);
    invalidateBoardQueries();
    toast.success(`Updated column "${updated.name}".`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    columnsError.value = getErrorMessage(err, 'Failed to update column.');
  } finally {
    busyColumnId.value = null;
  }
}

async function handleMoveColumn(index: number, direction: -1 | 1): Promise<void> {
  columnsError.value = null;
  if (!props.slug || !props.project) return;
  const cols = boardStore.columns;
  const targetIdx = index + direction;
  if (targetIdx < 0 || targetIdx >= cols.length) return;

  const current = cols[index];
  const neighbor = cols[targetIdx];
  const currentPos = current.position;
  const neighborPos = neighbor.position;

  const mutA = generateClientMutationId();
  const mutB = generateClientMutationId();
  boardStore.trackMutation(mutA);
  boardStore.trackMutation(mutB);
  busyColumnId.value = current.id;
  try {
    const [updA, updB] = await Promise.all([
      apiUpdateColumn(props.slug, props.project.id, current.id, {
        position: neighborPos,
        client_mutation_id: mutA,
      }),
      apiUpdateColumn(props.slug, props.project.id, neighbor.id, {
        position: currentPos,
        client_mutation_id: mutB,
      }),
    ]);
    boardStore.updateColumn(updA);
    boardStore.updateColumn(updB);
    invalidateBoardQueries();
  } catch (err: unknown) {
    boardStore.clearMutation(mutA);
    boardStore.clearMutation(mutB);
    columnsError.value = getErrorMessage(err, 'Failed to reorder column.');
  } finally {
    busyColumnId.value = null;
  }
}

async function handleDeleteColumn(col: Column): Promise<void> {
  columnsError.value = null;
  if (!props.slug || !props.project) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  busyColumnId.value = col.id;
  try {
    await apiDeleteColumn(props.slug, props.project.id, col.id, mutId);
    boardStore.removeColumn(col.id);
    invalidateBoardQueries();
    toast.success(`Deleted column "${col.name}".`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    columnsError.value = getErrorMessage(err, 'Failed to delete column.');
  } finally {
    busyColumnId.value = null;
  }
}
</script>

<template>
  <div
    v-if="isOpen && project"
    class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
  >
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Project Settings"
      data-testid="project-settings-modal"
      class="bg-surface-container-low border border-outline-variant/30 rounded-2xl w-full max-w-2xl max-h-[88vh] shadow-2xl flex flex-col overflow-hidden"
    >
      <!-- Header -->
      <div class="px-6 py-4 border-b border-outline-variant/15 flex items-center justify-between gap-3 shrink-0">
        <div>
          <h2 class="text-sm font-bold text-on-surface flex items-center gap-2">
            <span class="font-mono text-primary">{{ project.key }}</span>
            <span>· Project Settings</span>
          </h2>
          <p class="text-[11px] text-on-surface-variant mt-0.5">
            Configure project metadata, workflow columns, and danger-zone controls.
          </p>
        </div>

        <button
          type="button"
          @click="emit('close')"
          class="p-1.5 rounded-lg text-outline hover:text-on-surface hover:bg-surface-container transition-colors cursor-pointer"
          title="Close project settings"
          aria-label="Close project settings"
        >
          <X class="w-4 h-4 shrink-0" />
        </button>
      </div>

      <!-- Tabs -->
      <div class="px-6 pt-3 border-b border-outline-variant/15 flex items-center gap-2 shrink-0 bg-surface-container-lowest/60">
        <button
          type="button"
          data-testid="project-settings-tab-general"
          @click="activeTab = 'general'"
          :class="[
            activeTab === 'general'
              ? 'border-primary text-primary'
              : 'border-transparent text-on-surface-variant hover:text-on-surface'
          ]"
          class="inline-flex items-center gap-1.5 px-3 py-2 text-xs font-semibold border-b-2 transition-colors cursor-pointer"
        >
          <Settings class="w-3.5 h-3.5 shrink-0" />
          <span>General</span>
        </button>

        <button
          type="button"
          data-testid="project-settings-tab-columns"
          @click="activeTab = 'columns'"
          :class="[
            activeTab === 'columns'
              ? 'border-primary text-primary'
              : 'border-transparent text-on-surface-variant hover:text-on-surface'
          ]"
          class="inline-flex items-center gap-1.5 px-3 py-2 text-xs font-semibold border-b-2 transition-colors cursor-pointer"
        >
          <Columns3 class="w-3.5 h-3.5 shrink-0" />
          <span>Board Columns ({{ boardStore.columns.length }})</span>
        </button>
      </div>

      <!-- Body -->
      <div class="p-6 overflow-y-auto space-y-6 flex-1 text-xs">
        <!-- GENERAL TAB -->
        <div v-if="activeTab === 'general'" class="space-y-6">
          <form @submit.prevent="handleSaveGeneral" class="space-y-4">
            <p
              v-if="generalError"
              data-testid="project-settings-general-error"
              class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
            >
              {{ generalError }}
            </p>

            <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div class="sm:col-span-2">
                <label for="proj-settings-name" class="block text-outline mb-1 font-medium">Project Name</label>
                <input
                  id="proj-settings-name"
                  v-model="projectName"
                  data-testid="project-settings-name-input"
                  type="text"
                  maxlength="100"
                  :disabled="isSavingGeneral"
                  class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary"
                />
              </div>
              <div>
                <label for="proj-settings-key" class="block text-outline mb-1 font-medium">Project Key</label>
                <input
                  id="proj-settings-key"
                  :value="project.key"
                  disabled
                  class="w-full bg-surface-container-highest/40 text-outline font-mono px-3 py-2 rounded-xl border border-outline-variant/20 cursor-not-allowed"
                />
              </div>
            </div>

            <div>
              <label for="proj-settings-desc" class="block text-outline mb-1 font-medium">Description</label>
              <textarea
                id="proj-settings-desc"
                v-model="projectDescription"
                rows="3"
                :disabled="isSavingGeneral"
                placeholder="Describe this project's scope and ownership..."
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary resize-none"
              />
            </div>

            <div class="flex justify-end">
              <button
                type="submit"
                data-testid="project-settings-save-btn"
                :disabled="isSavingGeneral"
                class="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-primary text-on-primary font-semibold hover:bg-primary/90 cursor-pointer disabled:opacity-60"
              >
                <LoadingSpinner v-if="isSavingGeneral" size="xs" />
                <Save v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Save Project</span>
              </button>
            </div>
          </form>

          <!-- Danger Zone -->
          <div class="p-4 rounded-xl bg-error-container/10 border border-error/30 space-y-3">
            <div class="flex items-center gap-2 text-error font-semibold">
              <ShieldAlert class="w-4 h-4 shrink-0" />
              <span>Delete Project</span>
            </div>
            <p class="text-[11px] text-on-surface-variant">
              Deleting <span class="font-semibold text-on-surface">{{ project.name }}</span> permanently removes all board columns, cycles, and issues inside this project. Type <span class="font-mono font-bold text-on-surface">{{ project.key }}</span> to confirm.
            </p>

            <p
              v-if="deleteProjectError"
              data-testid="project-settings-delete-error"
              class="text-xs text-error bg-error-container/20 border border-error/30 rounded-lg px-3 py-1.5"
            >
              {{ deleteProjectError }}
            </p>

            <div class="flex flex-col sm:flex-row gap-2">
              <input
                v-model="deleteConfirmKey"
                data-testid="delete-project-confirm-input"
                type="text"
                :placeholder="`Type ${project.key}`"
                :disabled="isDeletingProject"
                class="flex-1 bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-error font-mono"
              />
              <button
                type="button"
                data-testid="delete-project-confirm-btn"
                :disabled="isDeletingProject || deleteConfirmKey.trim().toUpperCase() !== project.key.toUpperCase()"
                @click="handleDeleteProject"
                class="inline-flex items-center justify-center gap-1.5 px-4 py-2 rounded-xl bg-error text-on-error font-semibold hover:bg-error/90 cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="isDeletingProject" size="xs" />
                <Trash2 v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Delete Project</span>
              </button>
            </div>
          </div>
        </div>

        <!-- COLUMNS TAB -->
        <div v-else class="space-y-4">
          <p
            v-if="columnsError"
            data-testid="project-columns-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ columnsError }}
          </p>

          <div class="space-y-2">
            <div
              v-for="(col, idx) in boardStore.columns"
              :key="col.id"
              data-testid="project-column-row"
              class="p-3 rounded-xl bg-surface-container border border-outline-variant/20 flex flex-wrap items-center gap-2"
            >
              <div class="flex flex-col gap-0.5">
                <button
                  type="button"
                  :disabled="idx === 0 || busyColumnId === col.id"
                  @click="handleMoveColumn(idx, -1)"
                  title="Move column left"
                  aria-label="Move column left"
                  class="p-0.5 rounded text-outline hover:text-on-surface disabled:opacity-30 cursor-pointer"
                >
                  <ChevronUp class="w-3.5 h-3.5" />
                </button>
                <button
                  type="button"
                  :disabled="idx === boardStore.columns.length - 1 || busyColumnId === col.id"
                  @click="handleMoveColumn(idx, 1)"
                  title="Move column right"
                  aria-label="Move column right"
                  class="p-0.5 rounded text-outline hover:text-on-surface disabled:opacity-30 cursor-pointer"
                >
                  <ChevronDown class="w-3.5 h-3.5" />
                </button>
              </div>

              <input
                v-if="draftsByColumnId[col.id]"
                v-model="draftsByColumnId[col.id].name"
                type="text"
                maxlength="100"
                :disabled="busyColumnId === col.id"
                aria-label="Column name"
                class="flex-1 min-w-[130px] bg-surface-container-low text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/25 focus:outline-none focus:border-primary"
              />

              <select
                v-if="draftsByColumnId[col.id]"
                v-model="draftsByColumnId[col.id].category"
                :disabled="busyColumnId === col.id"
                aria-label="Column category"
                class="bg-surface-container-low text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/25 focus:outline-none cursor-pointer"
              >
                <option v-for="opt in categoryOptions" :key="opt.value" :value="opt.value">
                  {{ opt.label }}
                </option>
              </select>

              <div class="flex items-center gap-1">
                <label class="text-[10px] font-mono text-outline">WIP</label>
                <input
                  v-if="draftsByColumnId[col.id]"
                  v-model.number="draftsByColumnId[col.id].wipLimit"
                  type="number"
                  min="0"
                  :disabled="!isOwner || busyColumnId === col.id"
                  :title="isOwner ? 'WIP limit (0 = unlimited)' : 'Only workspace owners can update WIP limits'"
                  aria-label="Column WIP limit"
                  data-testid="column-wip-input"
                  class="w-16 bg-surface-container-low text-on-surface px-2 py-1.5 rounded-lg border border-outline-variant/25 font-mono text-center disabled:opacity-50 disabled:cursor-not-allowed"
                />
              </div>

              <button
                type="button"
                data-testid="save-column-row-btn"
                :disabled="busyColumnId === col.id"
                @click="handleSaveColumn(col)"
                class="px-2.5 py-1.5 rounded-lg bg-primary/15 text-primary hover:bg-primary hover:text-on-primary font-semibold transition-colors cursor-pointer disabled:opacity-50"
              >
                Save
              </button>

              <button
                type="button"
                data-testid="delete-column-row-btn"
                :disabled="busyColumnId === col.id"
                @click="handleDeleteColumn(col)"
                title="Delete column"
                aria-label="Delete column"
                class="p-1.5 rounded-lg text-outline hover:text-error hover:bg-error-container/20 transition-colors cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="busyColumnId === col.id" size="xs" />
                <Trash2 v-else class="w-3.5 h-3.5 shrink-0" />
              </button>
            </div>
          </div>

          <!-- Add Column -->
          <form
            data-testid="add-column-form"
            @submit.prevent="handleAddColumn"
            class="p-3.5 rounded-xl bg-surface-container-low border border-dashed border-outline-variant/30 flex flex-wrap items-center gap-2"
          >
            <input
              v-model="newColName"
              data-testid="new-column-name-input"
              type="text"
              maxlength="100"
              :disabled="isCreatingColumn"
              placeholder="New column name (e.g. In Review)"
              class="flex-1 min-w-[160px] bg-surface-container text-on-surface px-3 py-1.5 rounded-lg border border-outline-variant/25 focus:outline-none focus:border-primary"
            />
            <select
              v-model="newColCategory"
              :disabled="isCreatingColumn"
              aria-label="New column category"
              class="bg-surface-container text-on-surface px-2.5 py-1.5 rounded-lg border border-outline-variant/25 focus:outline-none cursor-pointer"
            >
              <option v-for="opt in categoryOptions" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </option>
            </select>
            <button
              type="submit"
              data-testid="add-column-submit-btn"
              :disabled="isCreatingColumn || !newColName.trim()"
              class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-primary text-on-primary font-semibold hover:bg-primary/90 cursor-pointer disabled:opacity-50"
            >
              <LoadingSpinner v-if="isCreatingColumn" size="xs" />
              <Plus v-else class="w-3.5 h-3.5 shrink-0" />
              <span>Add Column</span>
            </button>
          </form>
        </div>
      </div>
    </div>
  </div>
</template>
