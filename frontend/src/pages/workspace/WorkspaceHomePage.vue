<script setup lang="ts">
import { ref, onMounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import AppLayout from '@/layouts/AppLayout.vue';
import CreateProjectModal from '@/components/CreateProjectModal.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import { FolderPlus, Plus } from 'lucide-vue-next';

const route = useRoute();
const router = useRouter();
const workspaceStore = useWorkspaceStore();

const isLoading = ref(true);
const isCreateProjectOpen = ref(false);

async function loadWorkspaceAndProjects(): Promise<void> {
  const slug = (Array.isArray(route.params.slug) ? route.params.slug[0] : route.params.slug) || workspaceStore.activeSlug;
  if (!slug) {
    router.push('/workspaces');
    return;
  }

  isLoading.value = true;
  try {
    workspaceStore.switchWorkspaceBySlug(slug);
    await workspaceStore.fetchWorkspaceDetails(slug);
    const projects = await workspaceStore.fetchProjects(slug);

    // If projects exist, redirect immediately to the first project's board
    if (projects.length > 0) {
      router.replace(`/w/${slug}/projects/${projects[0].id}`);
      return;
    }
  } catch {
    // Show empty state
  } finally {
    isLoading.value = false;
  }
}

watch(
  () => route.params.slug,
  () => {
    loadWorkspaceAndProjects();
  }
);

onMounted(() => {
  loadWorkspaceAndProjects();
});

function handleProjectCreated(projectId: string): void {
  const slug = workspaceStore.activeSlug;
  router.push(`/w/${slug}/projects/${projectId}`);
}
</script>

<template>
  <AppLayout>
    <CreateProjectModal
      :is-open="isCreateProjectOpen"
      @close="isCreateProjectOpen = false"
      @created="handleProjectCreated"
    />

    <div class="min-h-[500px] flex items-center justify-center p-6">
      <LoadingSpinner v-if="isLoading" size="lg" label="Loading workspace..." />

      <!-- Clean Empty State if no projects yet -->
      <div
        v-else
        class="max-w-md w-full p-8 rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-lg text-center flex flex-col items-center gap-4"
      >
        <div class="w-12 h-12 rounded-2xl bg-primary-container text-on-primary-container flex items-center justify-center shadow-sm">
          <FolderPlus class="w-6 h-6 shrink-0" />
        </div>

        <div class="flex flex-col gap-1">
          <h2 class="text-base font-semibold text-on-surface">No projects yet</h2>
          <p class="text-xs text-on-surface-variant leading-relaxed">
            Create your first project in <span class="font-medium text-on-surface">{{ workspaceStore.activeWorkspaceName }}</span> to start organizing issues on a Kanban board.
          </p>
        </div>

        <button
          v-if="workspaceStore.isOwnerOrAdmin"
          @click="isCreateProjectOpen = true"
          class="flex items-center gap-2 px-4 py-2 mt-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-all shadow cursor-pointer"
        >
          <Plus class="w-4 h-4 shrink-0" />
          <span>Create Project</span>
        </button>
      </div>
    </div>
  </AppLayout>
</template>
