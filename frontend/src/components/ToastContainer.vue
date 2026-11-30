<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue';
import { useToast, type ToastItem } from '@/composables/useToast';
import {
  CheckCircle2,
  AlertCircle,
  AlertTriangle,
  Info,
  X,
} from 'lucide-vue-next';

const toastService = useToast();
const toasts = ref<ToastItem[]>([]);

let unsubscribe: (() => void) | null = null;

onMounted(() => {
  unsubscribe = toastService.subscribe((updatedToasts) => {
    toasts.value = updatedToasts;
  });
});

onUnmounted(() => {
  if (unsubscribe) {
    unsubscribe();
  }
});

function handleDismiss(id: string): void {
  toastService.dismiss(id);
}

function getBorderAndColor(type: ToastItem['type']): string {
  switch (type) {
    case 'success':
      return 'border-emerald-500/40 text-emerald-400 bg-surface-container-high';
    case 'error':
      return 'border-rose-500/40 text-rose-400 bg-surface-container-high';
    case 'warning':
      return 'border-amber-500/40 text-amber-400 bg-surface-container-high';
    case 'info':
    default:
      return 'border-primary/40 text-primary bg-surface-container-high';
  }
}

function getIconComponent(type: ToastItem['type']) {
  switch (type) {
    case 'success':
      return CheckCircle2;
    case 'error':
      return AlertCircle;
    case 'warning':
      return AlertTriangle;
    case 'info':
    default:
      return Info;
  }
}
</script>

<template>
  <div
    id="toast-container"
    class="fixed top-4 right-4 z-50 flex flex-col gap-2.5 max-w-sm w-full pointer-events-none px-3 sm:px-0"
  >
    <div
      v-for="toast in toasts"
      :key="toast.id"
      :data-toast-msg="toast.message"
      :data-toast-type="toast.type"
      class="pointer-events-auto flex items-start gap-3 p-3.5 rounded-xl shadow-xl border text-xs transition-all duration-200"
      :class="getBorderAndColor(toast.type)"
      :role="toast.type === 'error' ? 'alert' : 'status'"
    >
      <component
        :is="getIconComponent(toast.type)"
        class="w-4 h-4 shrink-0 mt-0.5"
      />
      <div class="flex-1 pr-2">
        <strong v-if="toast.title" class="block text-on-surface font-semibold mb-0.5">
          {{ toast.title }}
        </strong>
        <span class="text-on-surface-variant leading-relaxed">{{ toast.message }}</span>
        <button
          v-if="toast.action"
          @click="toast.action.onClick"
          class="mt-1.5 inline-flex items-center gap-1 px-2 py-0.5 rounded bg-surface-container-highest text-on-surface text-[11px] font-medium hover:bg-surface-bright transition-colors"
        >
          {{ toast.action.label }}
        </button>
      </div>
      <button
        v-if="toast.dismissible"
        @click="handleDismiss(toast.id)"
        class="text-outline hover:text-on-surface p-0.5 -mr-1 transition-colors"
        aria-label="Dismiss notification"
      >
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  </div>
</template>
