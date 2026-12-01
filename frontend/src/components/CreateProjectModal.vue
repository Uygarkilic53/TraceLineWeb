<script setup lang="ts">
import { ref, watch } from 'vue';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useToast } from '@/composables/useToast';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import { FolderPlus, X, Plus } from 'lucide-vue-next';

const props = defineProps<{
  isOpen: boolean;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
  (e: 'created', projectId: string): void;
}>();

const workspaceStore = useWorkspaceStore();
const toast = useToast();

const name = ref('');
const key = ref('');
const description = ref('');
const isKeyManuallyEdited = ref(false);
const isSubmitting = ref(false);
const errorMessage = ref<string | null>(null);

function suggestKey(text: string): string {
  const words = text
    .trim()
    .replace(/[^a-zA-Z0-9\s]/g, '')
    .split(/\s+/)
    .filter(Boolean);

  if (words.length === 0) return '';
  if (words.length === 1) {
    return words[0].substring(0, 4).toUpperCase();
  }
  return words.map((w) => w[0]).join('').substring(0, 6).toUpperCase();
}

watch(
  () => name.value,
  (val) => {
    if (!isKeyManuallyEdited.value) {
      key.value = suggestKey(val);
    }
  }
);

watch(
  () => props.isOpen,
  (open) => {
    if (open) {
      name.value = '';
      key.value = '';
      description.value = '';
      isKeyManuallyEdited.value = false;
      errorMessage.value = null;
      isSubmitting.value = false;
    }
  }
);

function onKeyInput(): void {
  isKeyManuallyEdited.value = true;
  key.value = key.value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 10);
}

function handleClose(): void {
  if (isSubmitting.value) return;
  emit('close');
}

async function handleSubmit(): Promise<void> {
  const trimmedName = name.value.trim();
  const trimmedKey = key.value.trim().toUpperCase();
  const trimmedDesc = description.value.trim();

  if (!trimmedName) {
    errorMessage.value = 'Project name is required.';
    return;
  }

  const keyRegex = /^[A-Z0-9]{2,10}$/;
  if (!keyRegex.test(trimmedKey)) {
    errorMessage.value = 'Project key must be 2 to 10 uppercase letters or numbers (e.g. ENG, WEB).';
    return;
  }

  const slug = workspaceStore.activeSlug;
  if (!slug) {
    errorMessage.value = 'No active workspace selected.';
    return;
  }

  errorMessage.value = null;
  isSubmitting.value = true;

  try {
    const proj = await workspaceStore.createProject(slug, {
      name: trimmedName,
      key: trimmedKey,
      description: trimmedDesc || undefined,
    });
    toast.success(`Project "${proj.name}" (${proj.key}) created!`);
    emit('created', proj.id);
    emit('close');
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : 'Failed to create project';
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
      aria-label="Create Project"
      class="relative z-10 w-full max-w-md rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150 flex flex-col max-h-[90vh]"
    >
      <!-- Header -->
      <div class="px-5 sm:px-6 py-4 border-b border-outline-variant/15 flex items-center justify-between bg-surface-container shrink-0">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-8 h-8 rounded-lg bg-primary-container text-on-primary-container flex items-center justify-center shrink-0">
            <FolderPlus class="w-4 h-4 shrink-0" />
          </div>
          <div class="min-w-0">
            <h3 class="text-sm font-semibold text-on-surface truncate">Create Project</h3>
            <p class="text-[11px] text-on-surface-variant truncate">Set up a Kanban board and issue queue</p>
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
          <label class="block text-xs font-medium text-on-surface mb-1.5">Project Name</label>
          <input
            v-model="name"
            :disabled="isSubmitting"
            type="text"
            required
            placeholder="e.g. Core Engine"
            class="w-full px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-on-surface mb-1.5">Ticket Key Prefix</label>
          <input
            v-model="key"
            @input="onKeyInput"
            :disabled="isSubmitting"
            type="text"
            required
            maxlength="10"
            placeholder="ENG"
            class="w-full px-3 py-2 rounded-lg bg-surface text-xs text-on-surface font-mono uppercase border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline"
          />
          <span class="block text-[11px] text-outline mt-1 font-mono">
            Used as the issue identifier (e.g. {{ key || 'ENG' }}-1, {{ key || 'ENG' }}-42).
          </span>
        </div>

        <div>
          <label class="block text-xs font-medium text-on-surface mb-1.5">Description (Optional)</label>
          <textarea
            v-model="description"
            :disabled="isSubmitting"
            rows="3"
            placeholder="Scope, architecture goals, or deliverables..."
            class="w-full px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline resize-none"
          ></textarea>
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
            :disabled="isSubmitting || !name.trim() || !key.trim()"
            class="flex items-center gap-2 px-4 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <LoadingSpinner v-if="isSubmitting" size="xs" />
            <Plus v-else class="w-3.5 h-3.5 shrink-0" />
            <span>Create Project</span>
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
