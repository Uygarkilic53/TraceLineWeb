<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue';
import { X } from 'lucide-vue-next';
import type { LegalDocument } from '@/terms/legalContent';

const props = defineProps<{
  isOpen: boolean;
  document: LegalDocument;
  confirmLabel?: string;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

function handleKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && props.isOpen) {
    emit('close');
  }
}

onMounted(() => {
  if (typeof window !== 'undefined') {
    window.addEventListener('keydown', handleKeydown);
  }
});

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleKeydown);
  }
});
</script>

<template>
  <div
    v-if="isOpen"
    role="dialog"
    aria-modal="true"
    :aria-label="document.title"
    class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
    @click.self="emit('close')"
  >
    <div class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-lg w-full shadow-2xl flex flex-col max-h-[85vh]">
      <div class="flex items-center justify-between pb-3 border-b border-outline-variant/20">
        <div>
          <h3 class="text-sm font-bold text-on-surface">{{ document.title }}</h3>
          <p class="text-[11px] text-on-surface-variant">{{ document.subtitle }}</p>
        </div>
        <button
          type="button"
          @click="emit('close')"
          :title="`Close ${document.title}`"
          :aria-label="`Close ${document.title}`"
          class="text-outline hover:text-on-surface p-1 cursor-pointer"
        >
          <X class="w-5 h-5 shrink-0" />
        </button>
      </div>
      <div class="overflow-y-auto py-4 space-y-4 text-xs text-on-surface-variant pr-2 leading-relaxed">
        <div v-for="sec in document.sections" :key="sec.title">
          <h4 class="font-semibold text-on-surface mb-1">{{ sec.title }}</h4>
          <p>{{ sec.content }}</p>
        </div>
      </div>
      <div class="pt-3 border-t border-outline-variant/20 flex justify-end">
        <button
          type="button"
          @click="emit('close')"
          class="py-2 px-4 rounded-xl bg-primary-container text-on-primary-container text-xs font-semibold hover:bg-primary transition-all cursor-pointer"
        >
          {{ confirmLabel || 'Close' }}
        </button>
      </div>
    </div>
  </div>
</template>
