<script setup lang="ts">
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import {
  ArrowLeft,
  Bug,
  Compass,
  FolderKanban,
  Home,
  LogIn,
} from 'lucide-vue-next';
import TracelineIcon from '@/components/TracelineIcon.vue';
import { useAuthStore } from '@/stores/authStore';
import { useContactWidgetStore } from '@/stores/contactWidgetStore';

const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();
const contactWidgetStore = useContactWidgetStore();

const isAuthenticated = computed(() => authStore.isAuthenticated);
const requestedPath = computed(() => route.fullPath || '/');

function handleGoBack(): void {
  if (typeof window !== 'undefined' && window.history.length > 1) {
    router.back();
  } else if (isAuthenticated.value) {
    router.push('/board');
  } else {
    router.push('/');
  }
}

function handleReportBrokenLink(): void {
  contactWidgetStore.openWithReason('bug_report', `Broken URL: ${requestedPath.value}`);
}
</script>

<template>
  <div class="min-h-screen bg-surface text-on-surface flex flex-col items-center justify-center p-6">
    <div class="max-w-lg w-full p-8 rounded-2xl bg-surface-container-low border border-outline-variant/20 shadow-2xl flex flex-col items-center text-center gap-6">
      <div class="flex items-center gap-2.5">
        <TracelineIcon class="w-7 h-7 shrink-0" />
        <span class="text-lg font-bold tracking-tight text-on-surface">Traceline</span>
      </div>

      <div class="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-surface-container-high border border-outline-variant/25 text-xs font-mono font-semibold text-primary">
        <Compass class="w-3.5 h-3.5 shrink-0" />
        <span>404 · NOT FOUND</span>
      </div>

      <div class="space-y-2">
        <h1 class="text-xl font-bold text-on-surface">We couldn't find that page</h1>
        <p class="text-xs text-on-surface-variant leading-relaxed">
          The route
          <code
            data-testid="not-found-path"
            class="px-1.5 py-0.5 rounded bg-surface-container-high border border-outline-variant/20 font-mono text-[11px] text-on-surface break-all"
          >
            {{ requestedPath }}
          </code>
          doesn't exist or may have moved.
        </p>
      </div>

      <!-- Authenticated CTAs -->
      <div
        v-if="isAuthenticated"
        data-testid="not-found-auth-actions"
        class="flex flex-wrap items-center justify-center gap-2.5 w-full"
      >
        <router-link
          to="/board"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors shadow"
        >
          <FolderKanban class="w-4 h-4 shrink-0" />
          <span>Back to Board</span>
        </router-link>
        <button
          type="button"
          @click="handleGoBack"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-surface-container-high hover:bg-surface-container-highest border border-outline-variant/25 text-xs font-medium text-on-surface transition-colors cursor-pointer"
        >
          <ArrowLeft class="w-4 h-4 shrink-0" />
          <span>Go Back</span>
        </button>
        <router-link
          to="/workspaces"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-surface-container-high hover:bg-surface-container-highest border border-outline-variant/25 text-xs font-medium text-on-surface transition-colors"
        >
          <span>Switch Workspace</span>
        </router-link>
      </div>

      <!-- Guest CTAs -->
      <div
        v-else
        data-testid="not-found-guest-actions"
        class="flex flex-wrap items-center justify-center gap-2.5 w-full"
      >
        <router-link
          to="/"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors shadow"
        >
          <Home class="w-4 h-4 shrink-0" />
          <span>Return Home</span>
        </router-link>
        <router-link
          to="/auth?mode=login"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-surface-container-high hover:bg-surface-container-highest border border-outline-variant/25 text-xs font-medium text-on-surface transition-colors"
        >
          <LogIn class="w-4 h-4 shrink-0" />
          <span>Sign In</span>
        </router-link>
      </div>

      <div class="pt-3 border-t border-outline-variant/20 w-full flex justify-center">
        <button
          type="button"
          data-testid="not-found-report-btn"
          @click="handleReportBrokenLink"
          class="inline-flex items-center gap-1.5 text-xs text-on-surface-variant hover:text-primary transition-colors cursor-pointer"
        >
          <Bug class="w-3.5 h-3.5 shrink-0" />
          <span>Report a broken link</span>
        </button>
      </div>
    </div>
  </div>
</template>
