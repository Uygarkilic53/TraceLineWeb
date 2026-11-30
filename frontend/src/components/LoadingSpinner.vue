<script setup lang="ts">
import { computed } from 'vue';
import type { SpinnerSize } from '@/types/spinner';

interface Props {
  size?: SpinnerSize;
  label?: string;
  description?: string;
  layout?: 'horizontal' | 'vertical';
  overlay?: boolean;
  blur?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  size: 'md',
  label: '',
  description: '',
  layout: undefined,
  overlay: false,
  blur: true,
});

// Unique ID for SVG filters/gradients to prevent collision across multiple instances
const instanceId = Math.random().toString(36).substring(2, 9);
const glowFilterId = `trace-glow-${instanceId}`;
const gradientId = `trace-grad-${instanceId}`;

// Standardized secondary color token
const colorValue = 'var(--secondary, #4B5563)';
// Standardized fast speed profile (0.7s duration)
const durationSeconds = 0.7;

// Size dimension calculations
const sizePx = computed<number>(() => {
  if (typeof props.size === 'number') return props.size;
  switch (props.size) {
    case 'xs':
      return 16;
    case 'sm':
      return 24;
    case 'md':
      return 36;
    case 'lg':
      return 48;
    case 'xl':
      return 64;
    default: {
      const parsed = parseInt(props.size, 10);
      return isNaN(parsed) ? 36 : parsed;
    }
  }
});

// Effective layout determination
const effectiveLayout = computed<'horizontal' | 'vertical'>(() => {
  if (props.layout) return props.layout;
  return (props.size === 'xs' || props.size === 'sm') ? 'horizontal' : 'vertical';
});

// Typography size class mapping
const labelClass = computed<string>(() => {
  switch (props.size) {
    case 'xs':
      return 'text-[11px] font-medium';
    case 'sm':
      return 'text-xs font-medium';
    case 'lg':
      return 'text-base font-semibold';
    case 'xl':
      return 'text-lg font-semibold';
    case 'md':
    default:
      return 'text-sm font-medium';
  }
});
</script>

<template>
  <div
    :class="[
      overlay
        ? 'absolute inset-0 z-40 flex items-center justify-center bg-surface/75 dark:bg-surface/85'
        : 'inline-flex items-center justify-center',
      overlay && blur ? 'backdrop-blur-sm' : '',
    ]"
    role="status"
    aria-live="polite"
    :aria-label="label || 'Tracing and loading...'"
  >
    <div
      :class="[
        'flex items-center',
        effectiveLayout === 'vertical' ? 'flex-col text-center gap-2.5' : 'flex-row text-left gap-3',
      ]"
    >
      <!-- TRACING SPINNER GRAPHIC -->
      <div
        class="relative flex items-center justify-center flex-shrink-0"
        :style="{ width: `${sizePx}px`, height: `${sizePx}px` }"
      >
        <svg
          viewBox="0 0 50 50"
          class="w-full h-full select-none"
          :style="{ '--trace-duration': `${durationSeconds}s` }"
        >
          <defs>
            <filter :id="glowFilterId" x="-30%" y="-30%" width="160%" height="160%">
              <feGaussianBlur stdDeviation="1.5" result="blur" />
              <feMerge>
                <feMergeNode in="blur" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
            <linearGradient :id="gradientId" x1="0%" y1="0%" x2="100%" y2="100%">
              <stop offset="0%" :stop-color="colorValue" stop-opacity="0" />
              <stop offset="60%" :stop-color="colorValue" stop-opacity="0.5" />
              <stop offset="100%" :stop-color="colorValue" stop-opacity="1" />
            </linearGradient>
          </defs>

          <!-- Precision telemetry reticles / ticks -->
          <g class="text-secondary opacity-30">
            <circle cx="25" cy="4" r="1" fill="currentColor" />
            <circle cx="46" cy="25" r="1" fill="currentColor" />
            <circle cx="25" cy="46" r="1" fill="currentColor" />
            <circle cx="4" cy="25" r="1" fill="currentColor" />
          </g>

          <!-- Guide blueprint track -->
          <circle
            cx="25"
            cy="25"
            r="19"
            fill="none"
            stroke="currentColor"
            stroke-width="2.5"
            class="text-secondary opacity-15"
          />

          <!-- Active tracing vector stroke -->
          <circle
            cx="25"
            cy="25"
            r="19"
            fill="none"
            :stroke="`url(#${gradientId})`"
            stroke-width="3"
            stroke-linecap="round"
            class="origin-center animate-trace-orbit"
          />

          <!-- Leading laser spark (head particle) -->
          <g class="origin-center animate-trace-head">
            <circle
              cx="25"
              cy="6"
              r="2.5"
              :fill="colorValue"
              :filter="`url(#${glowFilterId})`"
            />
          </g>

          <!-- Center radar pulse point -->
          <circle
            cx="25"
            cy="25"
            r="2"
            :fill="colorValue"
            class="origin-center animate-trace-pulse opacity-75"
          />
        </svg>
      </div>

      <!-- TEXT LABELS (Optional) -->
      <div v-if="label || description" class="flex flex-col min-w-0">
        <span
          v-if="label"
          :class="[labelClass, 'text-on-surface tracking-tight font-medium']"
        >
          {{ label }}
        </span>
        <span
          v-if="description"
          class="text-xs text-on-surface-variant leading-relaxed opacity-80"
        >
          {{ description }}
        </span>
      </div>

      <!-- Screen reader fallback -->
      <span class="sr-only">{{ label || 'Loading content...' }}</span>
    </div>
  </div>
</template>

<style scoped>
@keyframes traceOrbitSpin {
  0% {
    transform: rotate(0deg);
  }
  100% {
    transform: rotate(360deg);
  }
}

@keyframes traceOrbitStroke {
  0% {
    stroke-dasharray: 12 110;
    stroke-dashoffset: 0;
  }
  50% {
    stroke-dasharray: 75 110;
    stroke-dashoffset: -20;
  }
  100% {
    stroke-dasharray: 12 110;
    stroke-dashoffset: -113;
  }
}

.animate-trace-orbit {
  animation:
    traceOrbitSpin var(--trace-duration, 0.7s) linear infinite,
    traceOrbitStroke var(--trace-duration, 0.7s) cubic-bezier(0.4, 0, 0.2, 1) infinite;
}

.animate-trace-head {
  animation: traceOrbitSpin var(--trace-duration, 0.7s) linear infinite;
}

@keyframes traceHeartbeat {
  0%, 100% {
    transform: scale(0.85);
    opacity: 0.5;
  }
  50% {
    transform: scale(1.25);
    opacity: 1;
  }
}

.animate-trace-pulse {
  animation: traceHeartbeat var(--trace-duration, 0.7s) ease-in-out infinite;
}
</style>
