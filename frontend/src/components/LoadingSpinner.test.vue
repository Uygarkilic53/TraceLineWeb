<script setup lang="ts">
import { ref } from 'vue';
import {
  Sun,
  Moon,
  SlidersHorizontal,
  Scaling,
  LayoutGrid,
  MousePointerClick,
  Layers,
  Calendar,
  Maximize,
  Maximize2,
} from 'lucide-vue-next';
import LoadingSpinner from './LoadingSpinner.vue';
import type { SpinnerSize } from '@/types/spinner';

// Interactive Playground Controls
const selectedSize = ref<SpinnerSize>('md');
const customLabel = ref('Tracing workspace telemetry...');
const customDescription = ref('Syncing live issue nodes and cycle progress');
const isDark = ref(true);

// Action simulation states
const isButtonLoading = ref(false);
const isCardLoading = ref(false);
const isFullscreenLoading = ref(false);

function toggleTheme(): void {
  isDark.value = !isDark.value;
  if (isDark.value) {
    document.documentElement.classList.add('dark');
  } else {
    document.documentElement.classList.remove('dark');
  }
}

function simulateButtonClick(): void {
  isButtonLoading.value = true;
  setTimeout(() => {
    isButtonLoading.value = false;
  }, 2000);
}

function simulateCardFetch(): void {
  isCardLoading.value = true;
  setTimeout(() => {
    isCardLoading.value = false;
  }, 2500);
}

function simulateFullscreen(): void {
  isFullscreenLoading.value = true;
  setTimeout(() => {
    isFullscreenLoading.value = false;
  }, 3000);
}

const sizes: { key: SpinnerSize; label: string; desc: string }[] = [
  { key: 'xs', label: 'Extra Small (xs)', desc: '16px — Inline buttons & input adornments' },
  { key: 'sm', label: 'Small (sm)', desc: '24px — Compact cards & table rows' },
  { key: 'md', label: 'Medium (md)', desc: '36px — Default content & widgets' },
  { key: 'lg', label: 'Large (lg)', desc: '48px — Modals & drawer panels' },
  { key: 'xl', label: 'Extra Large (xl)', desc: '64px — Fullscreen transitions' },
];
</script>

<template>
  <div class="min-h-screen p-6 sm:p-10 transition-colors duration-200 bg-surface text-on-surface">
    <!-- Header / Branding -->
    <div class="max-w-6xl mx-auto mb-10 flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 border-b border-outline-variant/30 pb-6">
      <div>
        <div class="flex items-center gap-3 mb-2">
          <LoadingSpinner size="sm" />
          <h1 class="text-2xl font-bold tracking-tight text-on-surface">
            TraceLine LoadingSpinner
          </h1>
          <span class="px-2.5 py-0.5 rounded-full text-xs font-semibold bg-secondary/10 text-secondary border border-secondary/20">
            Standard: Tracing • Secondary • Fast (0.7s)
          </span>
        </div>
        <p class="text-sm text-on-surface-variant max-w-2xl">
          Visual test harness and verification workbench for TraceLine's standardized vector tracing loading indicator.
          Configured with the Tracing variant, secondary color palette, and high-velocity fast speed profile.
        </p>
      </div>

      <div class="flex items-center gap-3">
        <button
          @click="toggleTheme"
          class="flex items-center gap-2 px-3 py-2 text-xs font-medium rounded-lg border border-outline-variant hover:bg-surface-container-high transition-colors text-on-surface"
        >
          <Sun v-if="isDark" class="w-4 h-4 shrink-0" />
          <Moon v-else class="w-4 h-4 shrink-0" />
          {{ isDark ? 'Light Theme' : 'Dark Theme' }}
        </button>
      </div>
    </div>

    <div class="max-w-6xl mx-auto space-y-12">
      <!-- 1. INTERACTIVE COMPONENT PLAYGROUND -->
      <section class="rounded-2xl border border-outline-variant/40 bg-surface-container-low p-6 sm:p-8 shadow-sm">
        <h2 class="text-lg font-semibold mb-6 flex items-center gap-2 text-on-surface">
          <SlidersHorizontal class="w-5 h-5 shrink-0 text-secondary" />
          Component Sandbox
        </h2>

        <div class="grid grid-cols-1 lg:grid-cols-12 gap-8 items-start">
          <!-- Controls Column -->
          <div class="lg:col-span-5 space-y-5 bg-surface-container p-5 rounded-xl border border-outline-variant/30 text-xs">
            <!-- Specification Summary -->
            <div class="p-3 rounded-lg bg-surface border border-outline-variant/30 space-y-1.5">
              <div class="font-semibold text-on-surface">Locked Standards:</div>
              <div class="flex items-center justify-between text-on-surface-variant">
                <span>Design:</span>
                <span class="font-medium text-on-surface">Vector Tracing Line + Spark</span>
              </div>
              <div class="flex items-center justify-between text-on-surface-variant">
                <span>Color Palette:</span>
                <span class="font-medium text-secondary">var(--secondary)</span>
              </div>
              <div class="flex items-center justify-between text-on-surface-variant">
                <span>Speed Profile:</span>
                <span class="font-medium text-on-surface">Fast (0.7s)</span>
              </div>
            </div>

            <!-- Size Selector -->
            <div>
              <label class="block font-semibold text-on-surface mb-2">Select Size</label>
              <div class="flex flex-wrap gap-2">
                <button
                  v-for="s in sizes"
                  :key="s.key"
                  @click="selectedSize = s.key"
                  class="px-3 py-1.5 rounded-lg border text-xs font-medium transition-all"
                  :class="[
                    selectedSize === s.key
                      ? 'border-secondary bg-secondary/15 text-secondary font-semibold ring-1 ring-secondary'
                      : 'border-outline-variant/40 hover:bg-surface-container-high text-on-surface-variant',
                  ]"
                >
                  {{ s.key.toString().toUpperCase() }}
                </button>
              </div>
            </div>

            <!-- Label Inputs -->
            <div>
              <label class="block font-semibold text-on-surface mb-1.5">Label Text (Optional)</label>
              <input
                v-model="customLabel"
                type="text"
                class="w-full px-3 py-2 rounded-lg bg-surface border border-outline-variant text-on-surface focus:outline-none focus:border-secondary text-xs"
                placeholder="Optional status label..."
              />
            </div>
            <div>
              <label class="block font-semibold text-on-surface mb-1.5">Description (Optional)</label>
              <input
                v-model="customDescription"
                type="text"
                class="w-full px-3 py-2 rounded-lg bg-surface border border-outline-variant text-on-surface focus:outline-none focus:border-secondary text-xs"
                placeholder="Optional secondary description..."
              />
            </div>
          </div>

          <!-- Preview Stage -->
          <div class="lg:col-span-7 flex flex-col items-center justify-center min-h-[340px] p-8 rounded-xl border border-outline-variant/30 bg-surface relative overflow-hidden">
            <!-- Subtle background grid -->
            <div class="absolute inset-0 opacity-[0.03] dark:opacity-[0.05] pointer-events-none bg-[radial-gradient(#888_1px,transparent_1px)] [background-size:16px_16px]"></div>

            <LoadingSpinner
              :size="selectedSize"
              :label="customLabel"
              :description="customDescription"
            />

            <!-- Code snippet generator -->
            <div class="w-full mt-8 pt-4 border-t border-outline-variant/20">
              <div class="text-[11px] font-mono text-on-surface-variant/70 mb-1">Standard Agent Usage:</div>
              <pre class="p-3 rounded-lg bg-surface-container-highest/60 font-mono text-[11px] text-secondary overflow-x-auto leading-relaxed select-all"><code>&lt;LoadingSpinner<template v-if="selectedSize !== 'md'"> size="{{ selectedSize }}"</template><template v-if="customLabel"> label="{{ customLabel }}"</template><template v-if="customDescription"> description="{{ customDescription }}"</template> /&gt;</code></pre>
            </div>
          </div>
        </div>
      </section>

      <!-- 2. ALL SIZES HIERARCHY -->
      <section class="space-y-4">
        <div>
          <h2 class="text-lg font-semibold text-on-surface flex items-center gap-2">
            <Scaling class="w-5 h-5 shrink-0 text-secondary" />
            Size Hierarchy Matrix
          </h2>
          <p class="text-xs text-on-surface-variant mt-0.5">
            Every standard size preset running the fast Tracing animation in the secondary color palette.
          </p>
        </div>

        <div class="p-6 rounded-xl border border-outline-variant/30 bg-surface-container-low flex flex-wrap items-center justify-around gap-8">
          <div
            v-for="s in sizes"
            :key="s.key"
            class="flex flex-col items-center gap-3 text-center"
          >
            <div class="h-20 flex items-center justify-center">
              <LoadingSpinner :size="s.key" />
            </div>
            <div class="text-xs">
              <span class="font-bold text-on-surface uppercase">{{ s.key }}</span>
              <span class="block text-[11px] text-on-surface-variant">{{ s.desc }}</span>
            </div>
          </div>
        </div>
      </section>

      <!-- 3. REAL-WORLD UI APPLICATION EXAMPLES -->
      <section class="space-y-4">
        <div>
          <h2 class="text-lg font-semibold text-on-surface flex items-center gap-2">
            <LayoutGrid class="w-5 h-5 shrink-0 text-secondary" />
            Real-World Application Scenarios
          </h2>
          <p class="text-xs text-on-surface-variant mt-0.5">
            How agents and views incorporate LoadingSpinner in buttons, card states, and overlays.
          </p>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-6">
          <!-- A. Inline in Buttons -->
          <div class="p-5 rounded-xl border border-outline-variant/30 bg-surface-container-low flex flex-col justify-between space-y-4">
            <div>
              <h3 class="text-sm font-semibold text-on-surface mb-1 flex items-center gap-2">
                <MousePointerClick class="w-4 h-4 shrink-0" />
                Inline Action Buttons
              </h3>
              <p class="text-xs text-on-surface-variant mb-4">
                Use `size="xs"` for buttons with active asynchronous actions.
              </p>

              <div class="space-y-2.5">
                <button
                  @click="simulateButtonClick"
                  :disabled="isButtonLoading"
                  class="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg border border-outline-variant bg-surface-container font-medium text-xs text-on-surface hover:bg-surface-container-high disabled:opacity-75 transition-all shadow-sm"
                >
                  <LoadingSpinner
                    v-if="isButtonLoading"
                    size="xs"
                  />
                  <span>{{ isButtonLoading ? 'Tracing dependencies...' : 'Trigger Async Action' }}</span>
                </button>

                <button
                  disabled
                  class="w-full flex items-center justify-center gap-2 px-4 py-2 rounded-lg border border-outline-variant bg-surface-container font-medium text-xs text-on-surface opacity-80"
                >
                  <LoadingSpinner size="xs" />
                  <span>Syncing cycle issues...</span>
                </button>
              </div>
            </div>
            <div class="text-[10px] text-on-surface-variant font-mono bg-surface p-2 rounded border border-outline-variant/20">
              &lt;LoadingSpinner v-if="isLoading" size="xs" /&gt;
            </div>
          </div>

          <!-- B. Card Container Overlay -->
          <div class="p-5 rounded-xl border border-outline-variant/30 bg-surface-container-low flex flex-col justify-between space-y-4 relative overflow-hidden">
            <div>
              <div class="flex items-center justify-between mb-2">
                <h3 class="text-sm font-semibold text-on-surface flex items-center gap-2">
                  <Layers class="w-4 h-4 shrink-0" />
                  Card Overlay State
                </h3>
                <button
                  @click="simulateCardFetch"
                  class="text-[11px] text-secondary hover:underline font-medium"
                >
                  Simulate Refresh
                </button>
              </div>
              <p class="text-xs text-on-surface-variant mb-3">
                Use `overlay: true` to freeze a specific card while keeping context visible.
              </p>

              <!-- Mock Issue Card -->
              <div class="p-3.5 rounded-lg border border-outline-variant bg-surface relative min-h-[120px] flex flex-col justify-between">
                <div>
                  <div class="flex items-center justify-between text-[11px] text-on-surface-variant mb-1">
                    <span class="font-mono">ENG-104</span>
                    <span class="px-1.5 py-0.5 rounded bg-secondary/15 text-secondary text-[10px] font-semibold">In Progress</span>
                  </div>
                  <div class="text-xs font-medium text-on-surface">Implement WebSocket trace subscriptions</div>
                </div>

                <div class="flex items-center gap-2 text-[11px] text-on-surface-variant mt-2 pt-2 border-t border-outline-variant/30">
                  <Calendar class="w-3.5 h-3.5 shrink-0" />
                  <span>Sprint Cycle 12</span>
                </div>

                <!-- OVERLAY SPINNER -->
                <LoadingSpinner
                  v-if="isCardLoading"
                  size="md"
                  overlay
                  label="Tracing live card..."
                />
              </div>
            </div>

            <div class="text-[10px] text-on-surface-variant font-mono bg-surface p-2 rounded border border-outline-variant/20">
              &lt;LoadingSpinner v-if="isCardLoading" overlay label="..." /&gt;
            </div>
          </div>

          <!-- C. Fullscreen / Modal Loading -->
          <div class="p-5 rounded-xl border border-outline-variant/30 bg-surface-container-low flex flex-col justify-between space-y-4">
            <div>
              <h3 class="text-sm font-semibold text-on-surface mb-1 flex items-center gap-2">
                <Maximize class="w-4 h-4 shrink-0" />
                Modal / Fullscreen Guard
              </h3>
              <p class="text-xs text-on-surface-variant mb-4">
                Use `size="xl"` with `overlay: true` for blocking page transitions.
              </p>

              <button
                @click="simulateFullscreen"
                class="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg border border-secondary/40 bg-secondary/10 text-secondary font-medium text-xs hover:bg-secondary/20 transition-all"
              >
                <Maximize2 class="w-4 h-4 shrink-0" />
                Preview Fullscreen Overlay (3s)
              </button>
            </div>

            <div class="text-[10px] text-on-surface-variant font-mono bg-surface p-2 rounded border border-outline-variant/20">
              &lt;LoadingSpinner size="xl" overlay label="..." /&gt;
            </div>
          </div>
        </div>
      </section>
    </div>

    <!-- FULLSCREEN OVERLAY DEMO -->
    <Teleport to="body">
      <div
        v-if="isFullscreenLoading"
        class="fixed inset-0 z-50 flex items-center justify-center bg-surface/85 backdrop-blur-md"
      >
        <div class="p-8 rounded-2xl bg-surface-container border border-outline-variant/40 shadow-2xl flex flex-col items-center">
          <LoadingSpinner
            size="xl"
            label="Tracing and synchronizing workspace..."
            description="Re-indexing issue graphs and telemetry nodes"
          />
          <button
            @click="isFullscreenLoading = false"
            class="mt-6 px-3 py-1 rounded text-[11px] text-on-surface-variant hover:text-on-surface border border-outline-variant/40 transition-colors"
          >
            Dismiss Early
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>
