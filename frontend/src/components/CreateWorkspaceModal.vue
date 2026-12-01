<script setup lang="ts">
import { ref, watch } from 'vue';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useToast } from '@/composables/useToast';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import { Building2, X, Plus } from 'lucide-vue-next';

const props = defineProps<{
  isOpen: boolean;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
  (e: 'created', slug: string): void;
}>();

const workspaceStore = useWorkspaceStore();
const toast = useToast();

const name = ref('');
const slug = ref('');
const isSlugManuallyEdited = ref(false);
const isSubmitting = ref(false);
const errorMessage = ref<string | null>(null);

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

watch(
  () => props.isOpen,
  (open) => {
    if (open) {
      name.value = '';
      slug.value = '';
      isSlugManuallyEdited.value = false;
      errorMessage.value = null;
      isSubmitting.value = false;
    }
  }
);

function onSlugInput(): void {
  isSlugManuallyEdited.value = true;
  slug.value = slugify(slug.value);
}

function handleClose(): void {
  if (isSubmitting.value) return;
  emit('close');
}

async function handleSubmit(): Promise<void> {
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
    toast.success(`Workspace "${ws.name}" created!`);
    emit('created', ws.slug);
    emit('close');
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : 'Failed to create workspace';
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
      aria-label="Create Workspace"
      class="relative z-10 w-full max-w-md rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150 flex flex-col max-h-[90vh]"
    >
      <!-- Header -->
      <div class="px-5 sm:px-6 py-4 border-b border-outline-variant/15 flex items-center justify-between bg-surface-container shrink-0">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-8 h-8 rounded-lg bg-primary-container text-on-primary-container flex items-center justify-center shrink-0">
            <Building2 class="w-4 h-4 shrink-0" />
          </div>
          <div class="min-w-0">
            <h3 class="text-sm font-semibold text-on-surface truncate">Create Workspace</h3>
            <p class="text-[11px] text-on-surface-variant truncate">Set up a tenant workspace for your team</p>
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
          <label class="block text-xs font-medium text-on-surface mb-1.5">Workspace Name</label>
          <input
            v-model="name"
            :disabled="isSubmitting"
            type="text"
            required
            placeholder="e.g. Acme Engineering"
            class="w-full px-3 py-2 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/30 focus:outline-none focus:ring-1 focus:ring-primary focus:border-primary transition-all placeholder:text-outline"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-on-surface mb-1.5">Workspace URL Slug</label>
          <div class="flex items-center rounded-lg bg-surface border border-outline-variant/30 overflow-hidden focus-within:ring-1 focus-within:ring-primary focus-within:border-primary transition-all">
            <span class="px-3 py-2 text-xs text-outline font-mono bg-surface-container-high/50 border-r border-outline-variant/20 select-none">
              /w/
            </span>
            <input
              v-model="slug"
              @input="onSlugInput"
              :disabled="isSubmitting"
              type="text"
              required
              placeholder="acme-engineering"
              class="w-full px-3 py-2 bg-transparent text-xs text-on-surface font-mono focus:outline-none placeholder:text-outline"
            />
          </div>
          <span class="block text-[11px] text-outline mt-1 font-mono">
            Unique identifier for routing and API requests.
          </span>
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
            :disabled="isSubmitting || !name.trim() || !slug.trim()"
            class="flex items-center gap-2 px-4 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <LoadingSpinner v-if="isSubmitting" size="xs" />
            <Plus v-else class="w-3.5 h-3.5 shrink-0" />
            <span>Create Workspace</span>
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
