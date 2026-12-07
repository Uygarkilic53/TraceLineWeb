<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import {
  AlertCircle,
  CheckCircle2,
  ChevronLeft,
  MessageSquare,
  PanelRightClose,
  Pencil,
  Send,
  X,
} from 'lucide-vue-next';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import { submitContactMessage } from '@/api/contact';
import { ApiError } from '@/api/client';
import { useAuthStore } from '@/stores/authStore';
import { useContactWidgetStore } from '@/stores/contactWidgetStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import type { ContactReason } from '@/types/schema';

const route = useRoute();
const authStore = useAuthStore();
const workspaceStore = useWorkspaceStore();
const widgetStore = useContactWidgetStore();

const reasonOptions: ReadonlyArray<{ value: ContactReason; label: string }> = [
  { value: 'bug_report', label: 'Report a Bug' },
  { value: 'account_issue', label: 'Account / Access' },
  { value: 'feature_request', label: 'Feature Request' },
  { value: 'security_abuse', label: 'Security / Abuse' },
  { value: 'general', label: 'General Inquiry' },
];

const websiteHoneypot = ref('');
const isEditingReplyEmail = ref(false);
const isSubmitting = ref(false);
const submittedSuccess = ref(false);
const lastSubmittedReplyEmail = ref('');
const apiError = ref<string | null>(null);

const fieldErrors = reactive<{
  reason?: string;
  name?: string;
  email?: string;
  subject?: string;
  message?: string;
}>({});

const isSignedIn = computed(() => authStore.isAuthenticated);
const currentPath = computed(() => route.fullPath || '/');

const effectiveName = computed(() => {
  if (isSignedIn.value) {
    return widgetStore.draft.name.trim() || authStore.displayName || 'Traceline User';
  }
  return widgetStore.draft.name;
});

const effectiveEmail = computed(() => {
  if (isSignedIn.value && !isEditingReplyEmail.value) {
    return authStore.userEmail || widgetStore.draft.email;
  }
  return widgetStore.draft.email || authStore.userEmail || '';
});

watch(
  () => widgetStore.isOpen,
  (open) => {
    if (open) {
      apiError.value = null;
      if (isSignedIn.value && !widgetStore.draft.email && authStore.userEmail) {
        widgetStore.draft.email = authStore.userEmail;
      }
      if (isSignedIn.value && !widgetStore.draft.name && authStore.displayName) {
        widgetStore.draft.name = authStore.displayName;
      }
    }
  },
);

function handleKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && widgetStore.isOpen) {
    widgetStore.close();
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

function clearFieldErrors(): void {
  fieldErrors.reason = undefined;
  fieldErrors.name = undefined;
  fieldErrors.email = undefined;
  fieldErrors.subject = undefined;
  fieldErrors.message = undefined;
  apiError.value = null;
}

function validateForm(): boolean {
  clearFieldErrors();
  let valid = true;

  const name = effectiveName.value.trim();
  const email = effectiveEmail.value.trim();
  const subject = widgetStore.draft.subject.trim();
  const message = widgetStore.draft.message.trim();

  if (name.length < 2 || name.length > 100) {
    fieldErrors.name = 'Name must be between 2 and 100 characters.';
    valid = false;
  }

  if (!email || email.length > 255 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    fieldErrors.email = 'Please enter a valid reply email address.';
    valid = false;
  }

  if (subject.length < 3 || subject.length > 150) {
    fieldErrors.subject = 'Subject must be between 3 and 150 characters.';
    valid = false;
  }

  if (message.length < 10 || message.length > 3000) {
    fieldErrors.message = 'Message must be between 10 and 3000 characters.';
    valid = false;
  }

  return valid;
}

async function handleSubmit(): Promise<void> {
  if (isSubmitting.value) return;
  if (!validateForm()) return;

  isSubmitting.value = true;
  apiError.value = null;

  const replyEmail = effectiveEmail.value.trim();
  const senderName = effectiveName.value.trim();

  try {
    await submitContactMessage({
      reason: widgetStore.draft.reason,
      name: senderName,
      email: replyEmail,
      subject: widgetStore.draft.subject.trim(),
      message: widgetStore.draft.message.trim(),
      page_url: widgetStore.draft.includeContext ? currentPath.value.slice(0, 300) : undefined,
      workspace_slug:
        widgetStore.draft.includeContext && workspaceStore.activeSlug
          ? workspaceStore.activeSlug
          : undefined,
      website: websiteHoneypot.value,
    });

    lastSubmittedReplyEmail.value = replyEmail;
    submittedSuccess.value = true;
    widgetStore.resetDraft();
    websiteHoneypot.value = '';
    isEditingReplyEmail.value = false;
  } catch (err: unknown) {
    if (err instanceof ApiError) {
      const details = err.details ?? {};
      if (typeof details.reason === 'string') fieldErrors.reason = details.reason;
      if (typeof details.name === 'string') fieldErrors.name = details.name;
      if (typeof details.email === 'string') fieldErrors.email = details.email;
      if (typeof details.subject === 'string') fieldErrors.subject = details.subject;
      if (typeof details.message === 'string') fieldErrors.message = details.message;
      apiError.value = err.message;
    } else if (err instanceof Error) {
      apiError.value = err.message;
    } else {
      apiError.value = 'Unable to send your message right now. Please try again.';
    }
  } finally {
    isSubmitting.value = false;
  }
}

function handleSendAnother(): void {
  submittedSuccess.value = false;
  apiError.value = null;
}

function handleClose(): void {
  submittedSuccess.value = false;
  widgetStore.close();
}

function handleDock(): void {
  submittedSuccess.value = false;
  widgetStore.dock();
}

function handleUndockAndOpen(): void {
  widgetStore.undock();
  widgetStore.open();
}
</script>

<template>
  <!-- State 1: Docked edge tab -->
  <button
    v-if="widgetStore.isDocked && !widgetStore.isOpen"
    type="button"
    data-testid="contact-widget-docked-tab"
    title="Show Contact Support"
    :aria-label="'Show Contact Support'"
    @click="handleUndockAndOpen"
    class="fixed bottom-6 right-0 z-40 flex items-center gap-1 px-2 py-2.5 rounded-l-xl bg-surface-container-high/80 opacity-65 hover:opacity-100 border border-r-0 border-outline-variant/25 shadow-md text-on-surface transition-all cursor-pointer backdrop-blur-sm"
  >
    <ChevronLeft class="w-3.5 h-3.5 shrink-0 text-on-surface-variant" />
    <MessageSquare class="w-4 h-4 shrink-0 text-primary" />
  </button>

  <!-- State 2: Compact bottom-right launcher -->
  <div
    v-else-if="!widgetStore.isOpen"
    data-testid="contact-widget-launcher-wrap"
    class="fixed bottom-5 right-5 z-40 group flex items-center gap-1.5"
  >
    <button
      type="button"
      data-testid="contact-widget-dock-btn"
      title="Minimize to edge"
      :aria-label="'Minimize contact launcher to edge'"
      @click="handleDock"
      class="opacity-0 group-hover:opacity-100 focus:opacity-100 w-7 h-7 rounded-full bg-surface-container-high border border-outline-variant/25 shadow-md flex items-center justify-center text-on-surface-variant hover:text-on-surface hover:border-outline-variant/50 transition-all cursor-pointer"
    >
      <PanelRightClose class="w-3.5 h-3.5 shrink-0" />
    </button>

    <button
      type="button"
      data-testid="contact-widget-launcher"
      title="Contact Support"
      :aria-label="'Open Contact Support'"
      @click="widgetStore.open()"
      class="relative w-11 h-11 rounded-full bg-surface-container-high hover:bg-surface-container-highest border border-outline-variant/30 shadow-xl text-on-surface hover:border-primary/50 flex items-center justify-center transition-all cursor-pointer"
    >
      <MessageSquare class="w-5 h-5 shrink-0 text-primary" />
      <span
        v-if="widgetStore.hasDraftContent"
        data-testid="contact-widget-draft-dot"
        class="absolute top-1.5 right-1.5 w-2 h-2 rounded-full bg-primary ring-2 ring-surface-container-high"
      />
    </button>
  </div>

  <!-- State 3: Expanded Assistant Popover -->
  <div
    v-else
    role="dialog"
    aria-modal="false"
    aria-label="Contact Support"
    data-testid="contact-widget-popover"
    class="fixed bottom-5 right-5 z-40 w-[370px] max-w-[calc(100vw-2rem)] max-h-[min(620px,calc(100vh-5.5rem))] rounded-2xl bg-surface-container-low border border-outline-variant/25 shadow-2xl flex flex-col overflow-hidden"
  >
    <!-- Header -->
    <div class="flex items-start justify-between gap-3 px-4 py-3.5 border-b border-outline-variant/20 bg-surface-container">
      <div class="flex items-center gap-2.5 min-w-0">
        <div class="w-8 h-8 rounded-lg bg-primary/15 border border-primary/25 flex items-center justify-center shrink-0">
          <MessageSquare class="w-4 h-4 shrink-0 text-primary" />
        </div>
        <div class="min-w-0">
          <h2 class="text-sm font-semibold text-on-surface truncate">Contact Traceline Admins</h2>
          <p class="text-[11px] text-on-surface-variant truncate">
            One-way message · We'll reply via email if needed
          </p>
        </div>
      </div>

      <div class="flex items-center gap-1 shrink-0">
        <button
          type="button"
          data-testid="contact-widget-minimize"
          title="Minimize to edge"
          :aria-label="'Minimize contact support to edge'"
          @click="handleDock"
          class="p-1.5 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container-high transition-colors cursor-pointer"
        >
          <PanelRightClose class="w-4 h-4 shrink-0" />
        </button>
        <button
          type="button"
          data-testid="contact-widget-close"
          title="Close"
          :aria-label="'Close contact support'"
          @click="handleClose"
          class="p-1.5 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container-high transition-colors cursor-pointer"
        >
          <X class="w-4 h-4 shrink-0" />
        </button>
      </div>
    </div>

    <!-- Confirmation State -->
    <div
      v-if="submittedSuccess"
      data-testid="contact-widget-success"
      class="p-6 flex flex-col items-center text-center gap-3 overflow-y-auto"
    >
      <div class="w-11 h-11 rounded-full bg-emerald-500/15 border border-emerald-500/30 flex items-center justify-center">
        <CheckCircle2 class="w-6 h-6 shrink-0 text-emerald-400" />
      </div>
      <div class="space-y-1">
        <h3 class="text-sm font-semibold text-on-surface">Message received</h3>
        <p class="text-xs text-on-surface-variant leading-relaxed">
          Your note has been delivered to the Traceline team. If a follow-up is needed, we will reply to
          <span class="font-medium text-on-surface">{{ lastSubmittedReplyEmail }}</span>.
        </p>
      </div>
      <div class="flex items-center gap-2 pt-2 w-full">
        <button
          type="button"
          data-testid="contact-widget-send-another"
          @click="handleSendAnother"
          class="flex-1 px-3 py-2 rounded-lg bg-surface-container-high hover:bg-surface-container-highest border border-outline-variant/25 text-xs font-medium text-on-surface transition-colors cursor-pointer"
        >
          Send another message
        </button>
        <button
          type="button"
          @click="handleClose"
          class="px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors cursor-pointer"
        >
          Close
        </button>
      </div>
    </div>

    <!-- Form Body -->
    <form
      v-else
      @submit.prevent="handleSubmit"
      novalidate
      class="p-4 space-y-3.5 overflow-y-auto flex-1"
    >
      <!-- Honeypot field -->
      <div class="sr-only" aria-hidden="true">
        <label for="contact-website">Website</label>
        <input
          id="contact-website"
          v-model="websiteHoneypot"
          type="text"
          name="website"
          tabindex="-1"
          autocomplete="off"
        />
      </div>

      <!-- API Error Banner -->
      <div
        v-if="apiError"
        data-testid="contact-widget-api-error"
        class="flex items-start gap-2 p-2.5 rounded-lg bg-error/10 border border-error/25 text-xs text-error"
      >
        <AlertCircle class="w-4 h-4 shrink-0 mt-0.5" />
        <span>{{ apiError }}</span>
      </div>

      <!-- Reason Selector -->
      <div class="space-y-1.5">
        <span class="block text-[11px] font-medium text-on-surface-variant">Topic</span>
        <div class="flex flex-wrap gap-1.5">
          <button
            v-for="opt in reasonOptions"
            :key="opt.value"
            type="button"
            :data-testid="`contact-reason-${opt.value}`"
            @click="widgetStore.draft.reason = opt.value"
            :class="[
              'px-2.5 py-1 rounded-full text-[11px] font-medium border transition-colors cursor-pointer',
              widgetStore.draft.reason === opt.value
                ? 'bg-primary/15 border-primary/50 text-primary'
                : 'bg-surface-container border-outline-variant/25 text-on-surface-variant hover:text-on-surface hover:border-outline-variant/50',
            ]"
          >
            {{ opt.label }}
          </button>
        </div>
        <p v-if="fieldErrors.reason" class="text-[11px] text-error">{{ fieldErrors.reason }}</p>
      </div>

      <!-- Identity Section -->
      <div
        v-if="isSignedIn && !isEditingReplyEmail"
        data-testid="contact-widget-signed-in-badge"
        class="flex items-center justify-between gap-2 px-3 py-2 rounded-lg bg-surface-container border border-outline-variant/20 text-xs"
      >
        <div class="min-w-0">
          <span class="text-on-surface-variant">Sending as </span>
          <span class="font-medium text-on-surface">{{ authStore.displayName }}</span>
          <span class="text-on-surface-variant"> ({{ authStore.userEmail }})</span>
        </div>
        <button
          type="button"
          data-testid="contact-widget-edit-identity"
          title="Edit reply email"
          :aria-label="'Edit reply email'"
          @click="isEditingReplyEmail = true"
          class="p-1 rounded text-on-surface-variant hover:text-on-surface hover:bg-surface-container-high transition-colors shrink-0 cursor-pointer"
        >
          <Pencil class="w-3.5 h-3.5 shrink-0" />
        </button>
      </div>

      <div v-else class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
        <div class="space-y-1">
          <label for="contact-name" class="block text-[11px] font-medium text-on-surface-variant">
            Full Name
          </label>
          <input
            id="contact-name"
            v-model="widgetStore.draft.name"
            type="text"
            maxlength="100"
            placeholder="Jane Doe"
            class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/30 text-xs text-on-surface placeholder:text-on-surface-variant/60 focus:outline-none focus:border-primary"
          />
          <p v-if="fieldErrors.name" class="text-[11px] text-error">{{ fieldErrors.name }}</p>
        </div>

        <div class="space-y-1">
          <label for="contact-email" class="block text-[11px] font-medium text-on-surface-variant">
            Reply Email
          </label>
          <input
            id="contact-email"
            v-model="widgetStore.draft.email"
            type="email"
            maxlength="255"
            placeholder="jane@example.com"
            class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/30 text-xs text-on-surface placeholder:text-on-surface-variant/60 focus:outline-none focus:border-primary"
          />
          <p v-if="fieldErrors.email" class="text-[11px] text-error">{{ fieldErrors.email }}</p>
        </div>
      </div>

      <!-- Subject -->
      <div class="space-y-1">
        <label for="contact-subject" class="block text-[11px] font-medium text-on-surface-variant">
          Subject
        </label>
        <input
          id="contact-subject"
          v-model="widgetStore.draft.subject"
          type="text"
          maxlength="150"
          placeholder="Brief summary of your request"
          class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/30 text-xs text-on-surface placeholder:text-on-surface-variant/60 focus:outline-none focus:border-primary"
        />
        <p v-if="fieldErrors.subject" class="text-[11px] text-error">{{ fieldErrors.subject }}</p>
      </div>

      <!-- Message -->
      <div class="space-y-1">
        <div class="flex items-center justify-between">
          <label for="contact-message" class="block text-[11px] font-medium text-on-surface-variant">
            Message
          </label>
          <span class="text-[10px] text-on-surface-variant tabular-nums">
            {{ widgetStore.draft.message.length }} / 3000
          </span>
        </div>
        <textarea
          id="contact-message"
          v-model="widgetStore.draft.message"
          rows="4"
          maxlength="3000"
          placeholder="Describe the issue, question, or feedback in detail..."
          class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/30 text-xs text-on-surface placeholder:text-on-surface-variant/60 focus:outline-none focus:border-primary resize-none"
        />
        <p v-if="fieldErrors.message" class="text-[11px] text-error">{{ fieldErrors.message }}</p>
      </div>

      <!-- Page Context Checkbox -->
      <label class="flex items-start gap-2 text-[11px] text-on-surface-variant cursor-pointer select-none">
        <input
          v-model="widgetStore.draft.includeContext"
          type="checkbox"
          class="mt-0.5 rounded border-outline-variant/40 bg-surface-container text-primary focus:ring-primary"
        />
        <span class="leading-snug">
          Include current page context (<code class="font-mono text-[10px] text-on-surface">{{ currentPath }}</code>)
        </span>
      </label>

      <!-- Submit -->
      <button
        type="submit"
        data-testid="contact-widget-submit"
        :disabled="isSubmitting"
        class="w-full flex items-center justify-center gap-2 px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 disabled:opacity-60 transition-colors shadow cursor-pointer"
      >
        <LoadingSpinner v-if="isSubmitting" size="xs" />
        <Send v-else class="w-3.5 h-3.5 shrink-0" />
        <span>{{ isSubmitting ? 'Sending...' : 'Send Message' }}</span>
      </button>
    </form>
  </div>
</template>
