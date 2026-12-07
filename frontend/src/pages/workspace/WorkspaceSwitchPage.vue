<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useToast } from '@/composables/useToast';
import AppLayout from '@/layouts/AppLayout.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import CreateWorkspaceModal from '@/components/CreateWorkspaceModal.vue';
import {
  Plus,
  Search,
  Layers,
  CheckCircle2,
  Kanban,
  Server,
  ShieldAlert,
  Settings,
} from 'lucide-vue-next';

const router = useRouter();
const workspaceStore = useWorkspaceStore();
const toast = useToast();

const filterQuery = ref('');
const showNewWorkspaceModal = ref(false);
const newWorkspaceName = ref('');
const newWorkspaceSlug = ref('');
const isSlugManuallyEdited = ref(false);
const createFormError = ref<string | null>(null);
const selectedTemplate = ref<'engineering' | 'devops' | 'incident'>('engineering');
const isCreating = ref(false);

function slugifyWorkspaceName(val: string): string {
  return val
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 50);
}

watch(newWorkspaceName, (val) => {
  if (!isSlugManuallyEdited.value) {
    newWorkspaceSlug.value = slugifyWorkspaceName(val);
  }
});

function handleSlugInput(): void {
  isSlugManuallyEdited.value = newWorkspaceSlug.value.trim().length > 0;
}

const filteredWorkspaces = computed(() => {
  const q = filterQuery.value.toLowerCase().trim();
  if (!q) return workspaceStore.workspaces;
  return workspaceStore.workspaces.filter(
    (w) => w.name.toLowerCase().includes(q) || w.slug.toLowerCase().includes(q)
  );
});

function handleSwitchWorkspace(slug: string): void {
  const success = workspaceStore.switchWorkspaceBySlug(slug);
  if (success) {
    void workspaceStore.syncWorkspaceDetails(slug);
    toast.success(`Switched to workspace ${workspaceStore.activeWorkspaceName}`);
    router.push(`/w/${slug}`);
  }
}

function handleOpenSettings(e: Event, slug: string): void {
  e.stopPropagation();
  workspaceStore.switchWorkspaceBySlug(slug);
  router.push(`/workspaces/${slug}/settings`);
}

function handleModalCreated(newSlug: string): void {
  router.push(`/w/${newSlug}`);
}

async function handleCreateWorkspace(): Promise<void> {
  createFormError.value = null;
  const name = newWorkspaceName.value.trim();
  const slug = newWorkspaceSlug.value.trim().toLowerCase();
  if (!name || name.length < 2) {
    createFormError.value = 'Workspace name must be at least 2 characters.';
    return;
  }
  if (!slug || !/^[a-z0-9-]+$/.test(slug)) {
    createFormError.value = 'Identifier slug may only contain lowercase letters, numbers, and hyphens.';
    return;
  }

  isCreating.value = true;
  try {
    const created = await workspaceStore.createWorkspace(name, slug);
    toast.success(`Workspace "${created.name}" provisioned successfully!`);
    newWorkspaceName.value = '';
    newWorkspaceSlug.value = '';
    isSlugManuallyEdited.value = false;
    router.push(`/w/${created.slug}`);
  } catch (err: unknown) {
    createFormError.value = err instanceof Error ? err.message : 'Failed to create workspace';
  } finally {
    isCreating.value = false;
  }
}
</script>

<template>
  <AppLayout>
    <CreateWorkspaceModal
      :is-open="showNewWorkspaceModal"
      @close="showNewWorkspaceModal = false"
      @created="handleModalCreated"
    />

    <div class="flex flex-col w-full pb-16">
      <!-- Breadcrumb & Workspace Session Bar -->
      <div class="relative z-10 flex flex-wrap items-center justify-between gap-4 py-4 mb-6">
        <div class="flex items-center gap-3">
          <div class="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-surface-container-low border border-outline-variant/15 shadow-sm">
            <span class="w-2 h-2 rounded-full bg-primary animate-pulse"></span>
            <span class="text-xs font-mono font-medium text-on-surface">
              TENANT: {{ workspaceStore.activeSlug || 'none' }}
            </span>
            <span class="text-xs text-outline-variant font-mono">/</span>
            <span class="text-xs text-on-surface-variant font-medium">Workspace Directory</span>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <button
            v-if="workspaceStore.activeSlug"
            type="button"
            @click="router.push(`/workspaces/${workspaceStore.activeSlug}/settings`)"
            class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-surface-container hover:bg-surface-container-high border border-outline-variant/20 text-on-surface text-xs font-medium transition-colors cursor-pointer"
          >
            <Settings class="w-3.5 h-3.5 shrink-0" />
            <span>Workspace Settings</span>
          </button>

          <button
            type="button"
            @click="showNewWorkspaceModal = true"
            class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 shadow-md transition-all cursor-pointer"
          >
            <Plus class="w-3.5 h-3.5 shrink-0" />
            <span>Create Workspace</span>
          </button>
        </div>
      </div>

      <!-- Main Canvas: Split Layer Architecture -->
      <div class="relative z-10 grid grid-cols-1 lg:grid-cols-12 gap-8 items-start">
        <!-- LEFT PANEL: Multi-tenant Workspace Switcher List (5 cols) -->
        <div class="lg:col-span-5 flex flex-col gap-4">
          <div class="w-full rounded-2xl bg-surface-container-lowest shadow-xl p-5 flex flex-col gap-4 border border-outline-variant/20">
            <!-- Header -->
            <div class="flex items-center justify-between pb-3 border-b border-outline-variant/15">
              <div class="flex items-center gap-3">
                <div class="w-9 h-9 rounded-xl bg-primary-container/20 flex items-center justify-center text-primary font-semibold text-xs shadow-inner">
                  TL
                </div>
                <div class="flex flex-col">
                  <span class="text-sm font-semibold tracking-tight text-on-surface flex items-center gap-1.5">
                    Your Organizations
                    <span class="text-[10px] px-1.5 py-0.5 rounded bg-surface-container-high text-on-surface-variant font-mono">
                      {{ workspaceStore.workspaces.length }} Active
                    </span>
                  </span>
                  <span class="text-[11px] text-outline font-mono truncate">Multi-tenant boundary</span>
                </div>
              </div>
            </div>

            <!-- Filter Input -->
            <div class="relative">
              <Search class="w-4 h-4 absolute left-3 top-2.5 text-outline pointer-events-none shrink-0" />
              <input
                v-model="filterQuery"
                class="w-full pl-9 pr-4 py-2 bg-surface-container-low text-xs text-on-surface placeholder:text-outline rounded-lg border border-outline-variant/15 focus:outline-none focus:bg-surface-container transition-all"
                placeholder="Filter workspaces..."
                type="text"
              />
            </div>

            <!-- Workspaces List -->
            <div class="flex flex-col gap-2 pt-1">
              <div
                v-for="ws in filteredWorkspaces"
                :key="ws.id"
                @click="handleSwitchWorkspace(ws.slug)"
                :class="[
                  ws.slug === workspaceStore.activeSlug
                    ? 'bg-surface-container border border-primary/30 shadow-sm'
                    : 'bg-surface-container-low border border-transparent hover:bg-surface-container'
                ]"
                class="group flex items-center justify-between p-3 rounded-xl cursor-pointer transition-all duration-150"
              >
                <div class="flex items-center gap-3 min-w-0">
                  <div class="w-8 h-8 rounded-lg bg-primary-container/20 text-primary flex items-center justify-center shrink-0">
                    <Layers class="w-4 h-4 shrink-0" />
                  </div>
                  <div class="flex flex-col min-w-0">
                    <div class="flex items-center gap-2">
                      <span class="text-xs font-semibold text-on-surface truncate group-hover:text-primary transition-colors">
                        {{ ws.name }}
                      </span>
                      <span
                        v-if="ws.slug === workspaceStore.activeSlug"
                        class="text-[9px] px-1.5 py-0.5 rounded-full bg-primary/20 text-primary font-medium tracking-tight"
                      >
                        Active
                      </span>
                    </div>
                    <span class="text-[11px] text-outline font-mono truncate mt-0.5">
                      /w/{{ ws.slug }} · {{ ws.role }}
                    </span>
                  </div>
                </div>

                <div class="flex items-center gap-1.5 shrink-0">
                  <button
                    type="button"
                    @click="handleOpenSettings($event, ws.slug)"
                    class="w-7 h-7 rounded-lg flex items-center justify-center text-outline hover:text-on-surface hover:bg-surface-container-high transition-colors cursor-pointer"
                    title="Workspace settings"
                    aria-label="Workspace settings"
                  >
                    <Settings class="w-3.5 h-3.5 shrink-0" />
                  </button>
                  <CheckCircle2
                    v-if="ws.slug === workspaceStore.activeSlug"
                    class="w-4 h-4 text-primary shrink-0"
                  />
                </div>
              </div>

              <div v-if="filteredWorkspaces.length === 0" class="py-6 text-center text-xs text-outline">
                No workspaces match "{{ filterQuery }}".
              </div>
            </div>
          </div>
        </div>

        <!-- RIGHT PANEL: Workspace Onboarding / Quick Provision (7 cols) -->
        <div class="lg:col-span-7 flex flex-col gap-6">
          <div class="rounded-2xl bg-surface-container-lowest p-6 shadow-xl border border-outline-variant/20 flex flex-col gap-6">
            <div class="flex items-start justify-between gap-4">
              <div>
                <h2 class="text-lg font-bold text-on-surface">Provision Workspace Pipeline</h2>
                <p class="text-xs text-on-surface-variant mt-1 leading-relaxed">
                  Every workspace operates as an isolated tenancy with scoped issue keys, fractional indexing, sprints, and Redis event channels.
                </p>
              </div>
              <span class="px-2.5 py-1 rounded-full bg-surface-container text-xs font-mono text-outline shrink-0">
                Multi-Tenant
              </span>
            </div>

            <!-- Workflow Highlights -->
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <button
                type="button"
                @click="selectedTemplate = 'engineering'"
                :class="selectedTemplate === 'engineering' ? 'border-primary ring-1 ring-primary/30' : 'border-outline-variant/20 hover:border-outline-variant/40'"
                class="p-4 rounded-xl bg-surface-container-low border flex flex-col gap-2 text-left transition-colors cursor-pointer"
              >
                <Kanban class="w-5 h-5 text-primary shrink-0" />
                <span class="text-xs font-semibold text-on-surface">Software Engineering</span>
                <p class="text-[11px] text-on-surface-variant leading-snug">
                  Backlog, Todo, In Progress, Done with OCC protection and cycles.
                </p>
              </button>

              <button
                type="button"
                @click="selectedTemplate = 'devops'"
                :class="selectedTemplate === 'devops' ? 'border-secondary ring-1 ring-secondary/30' : 'border-outline-variant/20 hover:border-outline-variant/40'"
                class="p-4 rounded-xl bg-surface-container-low border flex flex-col gap-2 text-left transition-colors cursor-pointer"
              >
                <Server class="w-5 h-5 text-secondary shrink-0" />
                <span class="text-xs font-semibold text-on-surface">Platform DevOps</span>
                <p class="text-[11px] text-on-surface-variant leading-snug">
                  Real-time board sync, WIP limits, and audit telemetry.
                </p>
              </button>

              <button
                type="button"
                @click="selectedTemplate = 'incident'"
                :class="selectedTemplate === 'incident' ? 'border-tertiary ring-1 ring-tertiary/30' : 'border-outline-variant/20 hover:border-outline-variant/40'"
                class="p-4 rounded-xl bg-surface-container-low border flex flex-col gap-2 text-left transition-colors cursor-pointer"
              >
                <ShieldAlert class="w-5 h-5 text-tertiary shrink-0" />
                <span class="text-xs font-semibold text-on-surface">Incident Response</span>
                <p class="text-[11px] text-on-surface-variant leading-snug">
                  Priority triage, immutable audit logs, and RBAC controls.
                </p>
              </button>
            </div>

            <!-- Fast Provision Form -->
            <form @submit.prevent="handleCreateWorkspace" class="p-5 rounded-xl bg-surface-container-low/60 border border-outline-variant/20 flex flex-col gap-4">
              <h3 class="text-xs font-semibold uppercase tracking-wider text-outline font-mono">
                Quick Setup Form
              </h3>

              <p
                v-if="createFormError"
                data-testid="switch-create-ws-error"
                class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
              >
                {{ createFormError }}
              </p>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label class="block text-xs font-medium text-on-surface mb-1.5">Workspace Name</label>
                  <input
                    v-model="newWorkspaceName"
                    :disabled="isCreating"
                    class="w-full bg-surface-container text-xs text-on-surface px-3 py-2 rounded-xl border border-outline-variant/20 focus:outline-none focus:ring-2 focus:ring-primary"
                    placeholder="e.g. Stripe Cloud"
                  />
                </div>
                <div>
                  <label class="block text-xs font-medium text-on-surface mb-1.5">Identifier Slug</label>
                  <input
                    v-model="newWorkspaceSlug"
                    @input="handleSlugInput"
                    :disabled="isCreating"
                    class="w-full bg-surface-container text-xs text-on-surface px-3 py-2 rounded-xl border border-outline-variant/20 focus:outline-none focus:ring-2 focus:ring-primary font-mono"
                    placeholder="e.g. stripe-cloud"
                  />
                </div>
              </div>

              <div class="flex justify-end pt-2">
                <button
                  type="submit"
                  :disabled="isCreating"
                  class="flex items-center gap-2 px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 shadow-md transition-all cursor-pointer disabled:opacity-60"
                >
                  <LoadingSpinner v-if="isCreating" size="xs" />
                  <Plus v-else class="w-3.5 h-3.5 shrink-0" />
                  <span>Launch Workspace Tenancy</span>
                </button>
              </div>
            </form>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>
