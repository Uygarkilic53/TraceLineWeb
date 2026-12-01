<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useQuery, useQueryClient } from '@tanstack/vue-query';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import { useToast } from '@/composables/useToast';
import { createIssue as apiCreateIssue } from '@/api/issue';
import { listCycles } from '@/api/cycle';
import { generateClientMutationId } from '@/composables/useOptimisticMove';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { CycleWithStats, Priority } from '@/types/schema';
import { PlusCircle, X, Plus } from 'lucide-vue-next';

const props = defineProps<{
  isOpen: boolean;
  defaultColumnId?: string;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
  (e: 'created', issueId: string): void;
}>();

const workspaceStore = useWorkspaceStore();
const boardStore = useBoardStore();
const toast = useToast();
const queryClient = useQueryClient();

const title = ref('');
const description = ref('');
const columnId = ref('');
const cycleId = ref('');
const priority = ref<Priority>('medium');
const assigneeId = ref<string>('');

const isSubmitting = ref(false);
const errorMessage = ref<string | null>(null);

const columns = computed(() => boardStore.columns);
const members = computed(() => workspaceStore.members);

const { data: projectCycles } = useQuery({
  queryKey: computed(() => ['cycles', workspaceStore.activeSlug, workspaceStore.currentProject?.id || '']),
  queryFn: () => listCycles(workspaceStore.activeSlug, workspaceStore.currentProject!.id),
  enabled: computed(() => props.isOpen && !!workspaceStore.activeSlug && !!workspaceStore.currentProject?.id),
});

const assignableCycles = computed<CycleWithStats[]>(() =>
  (projectCycles.value || []).filter((c) => c.status !== 'completed')
);

function resolveDefaultColumnId(): string {
  if (props.defaultColumnId && boardStore.columnsById[props.defaultColumnId]) {
    return props.defaultColumnId;
  }
  const unstartedCol = columns.value.find((c) => c.category === 'unstarted');
  return unstartedCol ? unstartedCol.id : (columns.value[0]?.id || '');
}

watch(
  () => props.isOpen,
  (open) => {
    if (open) {
      title.value = '';
      description.value = '';
      errorMessage.value = null;
      isSubmitting.value = false;
      priority.value = 'medium';
      assigneeId.value = '';
      cycleId.value = '';
      columnId.value = resolveDefaultColumnId();
    }
  }
);

watch(columns, () => {
  if (props.isOpen && !columnId.value) {
    columnId.value = resolveDefaultColumnId();
  }
});

function handleClose(): void {
  if (isSubmitting.value) return;
  emit('close');
}

async function handleSubmit(): Promise<void> {
  const trimmedTitle = title.value.trim();
  if (!trimmedTitle) {
    errorMessage.value = 'Issue title is required.';
    return;
  }

  if (!columnId.value) {
    errorMessage.value = 'Please select a column.';
    return;
  }

  const slug = workspaceStore.activeSlug;
  const projectId = workspaceStore.currentProject?.id;
  if (!slug || !projectId) {
    errorMessage.value = 'Active workspace and project are required.';
    return;
  }

  errorMessage.value = null;
  isSubmitting.value = true;
  const clientMutationId = generateClientMutationId();
  boardStore.trackMutation(clientMutationId);

  try {
    const created = await apiCreateIssue(slug, projectId, {
      title: trimmedTitle,
      description: description.value.trim() || undefined,
      column_id: columnId.value,
      cycle_id: cycleId.value || null,
      priority: priority.value,
      assignee_id: assigneeId.value || null,
      client_mutation_id: clientMutationId,
    });

    boardStore.upsertIssue(created);
    if (cycleId.value) {
      void queryClient.invalidateQueries({ queryKey: ['cycles', slug, projectId] });
      void queryClient.invalidateQueries({ queryKey: ['cycle', slug, cycleId.value] });
    }
    toast.success(`Created issue ${created.key || `ENG-${created.number}`}`);
    emit('created', created.id);
    emit('close');
  } catch (err: unknown) {
    boardStore.clearMutation(clientMutationId);
    errorMessage.value = err instanceof Error ? err.message : 'Failed to create issue';
  } finally {
    isSubmitting.value = false;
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
      role="dialog"
      aria-modal="true"
      aria-label="New Issue"
      class="relative z-10 w-full max-w-lg rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150 flex flex-col max-h-[90vh]"
    >
      <!-- Header -->
      <div class="px-5 sm:px-6 py-4 border-b border-outline-variant/15 flex items-center justify-between bg-surface-container shrink-0">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-8 h-8 rounded-lg bg-primary-container text-on-primary-container flex items-center justify-center shrink-0">
            <PlusCircle class="w-4 h-4 shrink-0" />
          </div>
          <div class="min-w-0">
            <h3 class="text-sm font-semibold text-on-surface truncate">New Issue</h3>
            <p class="text-[11px] text-on-surface-variant font-mono truncate">
              {{ workspaceStore.activeProjectName }} ({{ workspaceStore.activeProjectKey }})
            </p>
          </div>
        </div>
        <button
          @click="handleClose"
          :disabled="isSubmitting"
          aria-label="Close modal"
          title="Close modal"
          class="w-7 h-7 rounded-lg flex items-center justify-center text-outline hover:text-on-surface hover:bg-surface-container-high transition-colors shrink-0"
        >
          <X class="w-4 h-4 shrink-0" />
        </button>
      </div>

      <!-- Body Form -->
      <form @submit.prevent="handleSubmit" class="p-5 sm:p-6 flex flex-col gap-4 overflow-y-auto flex-1">
        <!-- Error Banner -->
        <div
          v-if="errorMessage"
          class="p-3 rounded-lg bg-error-container/20 border border-error/30 text-error text-xs"
        >
          {{ errorMessage }}
        </div>

        <div>
          <label class="block text-xs font-medium text-on-surface mb-1.5">Title</label>
          <input
            v-model="title"
            :disabled="isSubmitting"
            type="text"
            required
            placeholder="Issue summary..."
            class="w-full px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-on-surface mb-1.5">Description (Optional)</label>
          <textarea
            v-model="description"
            :disabled="isSubmitting"
            rows="4"
            placeholder="Detailed description, reproduction steps, or context..."
            class="w-full px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline resize-none leading-relaxed"
          ></textarea>
        </div>

        <!-- Select Group -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <!-- Column select -->
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5">Status Column</label>
            <select
              v-model="columnId"
              :disabled="isSubmitting"
              class="w-full px-2.5 py-1.5 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option v-for="col in columns" :key="col.id" :value="col.id">
                {{ col.name }}
              </option>
            </select>
          </div>

          <!-- Priority select -->
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5">Priority</label>
            <select
              v-model="priority"
              :disabled="isSubmitting"
              class="w-full px-2.5 py-1.5 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary capitalize"
            >
              <option value="urgent">Urgent</option>
              <option value="high">High</option>
              <option value="medium">Medium</option>
              <option value="low">Low</option>
              <option value="none">None</option>
            </select>
          </div>

          <!-- Assignee select -->
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5">Assignee</label>
            <select
              v-model="assigneeId"
              :disabled="isSubmitting"
              class="w-full px-2.5 py-1.5 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="">Unassigned</option>
              <option v-for="mem in members" :key="mem.id" :value="mem.id">
                {{ mem.fullName || mem.full_name || mem.email }}
              </option>
            </select>
          </div>

          <!-- Cycle select -->
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5">Cycle (Optional)</label>
            <select
              v-model="cycleId"
              :disabled="isSubmitting"
              class="w-full px-2.5 py-1.5 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary"
            >
              <option value="">No Cycle</option>
              <option v-for="cyc in assignableCycles" :key="cyc.id" :value="cyc.id">
                {{ cyc.name }} ({{ cyc.status }})
              </option>
            </select>
          </div>
        </div>

        <!-- Footer Actions -->
        <div class="flex items-center justify-end gap-2.5 pt-3 border-t border-outline-variant/15">
          <button
            type="button"
            @click="handleClose"
            :disabled="isSubmitting"
            class="px-3.5 py-1.5 rounded-lg text-xs font-medium text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-colors"
          >
            Cancel
          </button>
          <button
            type="submit"
            :disabled="isSubmitting || !title.trim() || !columnId"
            class="flex items-center gap-2 px-4 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <LoadingSpinner v-if="isSubmitting" size="xs" />
            <Plus v-else class="w-3.5 h-3.5 shrink-0" />
            <span>Create Issue</span>
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
