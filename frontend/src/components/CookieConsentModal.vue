<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted } from 'vue';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { PRIVACY_POLICY } from '@/terms/legalContent';
import {
  Cookie,
  ShieldCheck,
  SlidersHorizontal,
  ChevronDown,
  ChevronUp,
  X,
  Lock,
  FileText,
  ArrowLeft,
} from 'lucide-vue-next';

const cookieConsentStore = useCookieConsentStore();

const preferencesDraft = ref(false);
const hasCustomToggled = ref(false);
const showDetails = ref(false);
const showPrivacyPolicy = ref(false);

let previousBodyOverflow: string | null = null;

function syncBodyOverflow(isOpen: boolean): void {
  if (typeof document === 'undefined') return;
  if (isOpen) {
    if (previousBodyOverflow === null) {
      previousBodyOverflow = document.body.style.overflow;
    }
    document.body.style.overflow = 'hidden';
  } else if (previousBodyOverflow !== null) {
    document.body.style.overflow = previousBodyOverflow;
    previousBodyOverflow = null;
  }
}

watch(
  () => cookieConsentStore.isModalOpen,
  (isOpen) => {
    if (isOpen) {
      preferencesDraft.value = cookieConsentStore.hasDecided
        ? cookieConsentStore.preferences
        : false;
      hasCustomToggled.value = false;
      showDetails.value = false;
      showPrivacyPolicy.value = false;
    }
    syncBodyOverflow(isOpen);
  },
  { immediate: true }
);

function togglePreferencesDraft(): void {
  preferencesDraft.value = !preferencesDraft.value;
  hasCustomToggled.value = true;
}

function handleBackdropClick(): void {
  if (!cookieConsentStore.isBlocking) {
    cookieConsentStore.closePreferencesModal();
  }
}

function handleKeyDown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && cookieConsentStore.isModalOpen && !cookieConsentStore.isBlocking) {
    cookieConsentStore.closePreferencesModal();
  }
}

onMounted(() => {
  if (typeof window !== 'undefined') {
    window.addEventListener('keydown', handleKeyDown);
  }
});

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleKeyDown);
  }
  syncBodyOverflow(false);
});
</script>

<template>
  <div
    v-if="cookieConsentStore.isModalOpen"
    data-testid="cookie-consent-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="cookie-consent-title"
    @click.self="handleBackdropClick"
    class="fixed inset-0 z-[100] bg-black/70 backdrop-blur-sm flex items-center justify-center p-4"
  >
    <div class="bg-surface-container-low border border-outline-variant/30 rounded-2xl max-w-lg w-full shadow-2xl flex flex-col max-h-[90vh] overflow-hidden">
      <!-- Header -->
      <div class="px-6 py-4 border-b border-outline-variant/20 flex items-start justify-between gap-3">
        <div class="flex items-start gap-3 min-w-0">
          <div class="w-9 h-9 rounded-xl bg-primary/10 border border-primary/20 flex items-center justify-center text-primary shrink-0 mt-0.5">
            <Cookie class="w-5 h-5 shrink-0" />
          </div>
          <div class="min-w-0">
            <div class="flex items-center gap-2 flex-wrap">
              <h2 id="cookie-consent-title" class="text-sm font-bold text-on-surface">
                Cookie &amp; Storage Preferences
              </h2>
              <span
                v-if="cookieConsentStore.hasDecided"
                class="px-2 py-0.5 rounded-full text-[10px] font-mono font-semibold bg-surface-container text-on-surface-variant border border-outline-variant/20"
              >
                Current: {{ cookieConsentStore.summaryLabel }}
              </span>
            </div>
            <p class="text-[11px] text-on-surface-variant mt-0.5 leading-relaxed">
              Traceline uses zero tracking or advertising cookies. Choose your storage preferences to continue.
            </p>
          </div>
        </div>

        <button
          v-if="cookieConsentStore.hasDecided"
          type="button"
          data-testid="cookie-close-btn"
          @click="cookieConsentStore.closePreferencesModal()"
          title="Close cookie preferences"
          :aria-label="'Close cookie preferences'"
          class="text-outline hover:text-on-surface hover:bg-surface-container rounded-lg p-1.5 transition-colors cursor-pointer shrink-0"
        >
          <X class="w-4 h-4 shrink-0" />
        </button>
      </div>

      <!-- Scrollable Body -->
      <div class="overflow-y-auto px-6 py-4 space-y-3 text-xs">
        <template v-if="!showPrivacyPolicy">
          <!-- Category 1: Strictly Necessary -->
          <div class="p-3.5 rounded-xl bg-surface-container border border-outline-variant/20 space-y-1.5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <ShieldCheck class="w-4 h-4 text-primary shrink-0" />
                <span class="font-semibold text-on-surface">Strictly Necessary</span>
              </div>
              <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-primary/10 text-primary border border-primary/20 shrink-0">
                <Lock class="w-3 h-3 shrink-0" />
                <span>Always Active</span>
              </span>
            </div>
            <p class="text-[11px] text-on-surface-variant leading-relaxed">
              Required for authentication, 14-day session refresh, OAuth CSRF protection, cross-tab logout security, and saving your cookie consent choice.
            </p>
          </div>

          <!-- Category 2: Preferences & Functional -->
          <div class="p-3.5 rounded-xl bg-surface-container border border-outline-variant/20 space-y-1.5">
            <div class="flex items-center justify-between gap-3">
              <div class="flex items-center gap-2">
                <SlidersHorizontal class="w-4 h-4 text-on-surface-variant shrink-0" />
                <span class="font-semibold text-on-surface">Preferences &amp; Functional</span>
              </div>
              <button
                type="button"
                role="switch"
                :aria-checked="preferencesDraft"
                data-testid="cookie-preferences-toggle"
                @click="togglePreferencesDraft"
                :aria-label="'Toggle preference storage'"
                :class="[
                  'relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 focus:outline-none focus:ring-2 focus:ring-primary/50',
                  preferencesDraft ? 'bg-primary' : 'bg-surface-container-highest',
                ]"
              >
                <span
                  :class="[
                    'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow transition duration-200',
                    preferencesDraft ? 'translate-x-4' : 'translate-x-0',
                  ]"
                />
              </button>
            </div>
            <p class="text-[11px] text-on-surface-variant leading-relaxed">
              Remembers your dark/light theme (<code class="font-mono text-[10px]">traceline-theme</code>) and dismissed onboarding state (<code class="font-mono text-[10px]">traceline_onboarding_skipped</code>). If declined, these stay in memory for your current session only.
            </p>
          </div>

          <!-- Technical Details Accordion -->
          <div class="rounded-xl border border-outline-variant/20 overflow-hidden">
            <button
              type="button"
              data-testid="cookie-details-toggle"
              @click="showDetails = !showDetails"
              class="w-full px-3.5 py-2.5 bg-surface-container-lowest hover:bg-surface-container flex items-center justify-between text-[11px] font-medium text-on-surface transition-colors cursor-pointer"
            >
              <span>View technical cookie &amp; storage details</span>
              <ChevronUp v-if="showDetails" class="w-4 h-4 text-outline shrink-0" />
              <ChevronDown v-else class="w-4 h-4 text-outline shrink-0" />
            </button>

            <div
              v-if="showDetails"
              data-testid="cookie-technical-details"
              class="px-3.5 py-3 bg-surface-container-lowest border-t border-outline-variant/15 space-y-2.5 text-[11px] text-on-surface-variant"
            >
              <div>
                <p class="font-semibold text-on-surface mb-1">Strictly Necessary Cookies &amp; Storage</p>
                <ul class="space-y-1 font-mono text-[10px]">
                  <li><span class="text-on-surface">refresh_token</span> — HttpOnly cookie (14d or session), session rotation</li>
                  <li><span class="text-on-surface">access_token</span> — HttpOnly cookie (15m), API session authentication</li>
                  <li><span class="text-on-surface">oauth_state</span> — HttpOnly cookie (10m), OAuth CSRF validation</li>
                  <li><span class="text-on-surface">traceline_access_token</span> — localStorage, API Bearer token</li>
                  <li><span class="text-on-surface">traceline_user</span> — localStorage, cached signed-in user profile</li>
                  <li><span class="text-on-surface">traceline_cookie_consent</span> — localStorage, remembers your consent choice</li>
                </ul>
              </div>
              <div>
                <p class="font-semibold text-on-surface mb-1">Optional Preference Storage</p>
                <ul class="space-y-1 font-mono text-[10px]">
                  <li><span class="text-on-surface">traceline-theme</span> — localStorage, dark/light theme preference</li>
                  <li><span class="text-on-surface">traceline_onboarding_skipped</span> — localStorage, dismissed onboarding prompt</li>
                </ul>
              </div>
            </div>
          </div>

          <!-- Inline Privacy Policy Link -->
          <div class="pt-1 flex items-center justify-between text-[11px] text-on-surface-variant">
            <button
              type="button"
              data-testid="cookie-privacy-link"
              @click="showPrivacyPolicy = true"
              class="inline-flex items-center gap-1.5 text-primary hover:underline cursor-pointer font-medium"
            >
              <FileText class="w-3.5 h-3.5 shrink-0" />
              <span>Read our full Privacy Policy</span>
            </button>
          </div>
        </template>

        <!-- Inline Privacy Policy View -->
        <template v-else>
          <div data-testid="cookie-privacy-view" class="space-y-4">
            <button
              type="button"
              data-testid="cookie-privacy-back"
              @click="showPrivacyPolicy = false"
              class="inline-flex items-center gap-1.5 text-[11px] font-medium text-primary hover:underline cursor-pointer"
            >
              <ArrowLeft class="w-3.5 h-3.5 shrink-0" />
              <span>Back to Cookie Preferences</span>
            </button>

            <div class="pb-2 border-b border-outline-variant/20">
              <h3 class="text-sm font-bold text-on-surface">{{ PRIVACY_POLICY.title }}</h3>
              <p class="text-[11px] text-on-surface-variant mt-0.5">{{ PRIVACY_POLICY.subtitle }}</p>
            </div>

            <div class="space-y-3 text-on-surface-variant leading-relaxed">
              <div v-for="sec in PRIVACY_POLICY.sections" :key="sec.title">
                <h4 class="font-semibold text-on-surface mb-1">{{ sec.title }}</h4>
                <p class="text-[11px]">{{ sec.content }}</p>
              </div>
            </div>
          </div>
        </template>
      </div>

      <!-- Footer Actions -->
      <div class="px-6 py-4 border-t border-outline-variant/20 bg-surface-container-lowest flex flex-wrap items-center justify-end gap-2">
        <button
          type="button"
          data-testid="cookie-essential-btn"
          @click="cookieConsentStore.acceptEssentialOnly()"
          class="px-3.5 py-2 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-on-surface text-xs font-semibold transition-colors cursor-pointer"
        >
          Essential Only
        </button>
        <button
          v-if="hasCustomToggled || cookieConsentStore.hasDecided"
          type="button"
          data-testid="cookie-save-btn"
          @click="cookieConsentStore.saveConsent(preferencesDraft)"
          class="px-3.5 py-2 rounded-xl border border-primary/40 bg-primary/10 hover:bg-primary/20 text-primary text-xs font-semibold transition-colors cursor-pointer"
        >
          Save Preferences
        </button>
        <button
          type="button"
          data-testid="cookie-accept-all-btn"
          @click="cookieConsentStore.acceptAll()"
          class="px-4 py-2 rounded-xl bg-primary hover:bg-primary/90 text-on-primary text-xs font-semibold shadow-sm transition-colors cursor-pointer"
        >
          Accept All
        </button>
      </div>
    </div>
  </div>
</template>
