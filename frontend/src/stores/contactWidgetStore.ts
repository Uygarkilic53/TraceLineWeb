import { defineStore } from 'pinia';
import type { ContactReason } from '@/types/schema';
import {
  hasStoredPreferenceConsent,
  useCookieConsentStore,
} from '@/stores/cookieConsentStore';

export const CONTACT_DOCKED_STORAGE_KEY = 'traceline_contact_docked';

export interface ContactDraft {
  reason: ContactReason;
  name: string;
  email: string;
  subject: string;
  message: string;
  includeContext: boolean;
}

export interface ContactWidgetState {
  isOpen: boolean;
  isDocked: boolean;
  draft: ContactDraft;
  contextNote: string | null;
}

function createDefaultDraft(): ContactDraft {
  return {
    reason: 'general',
    name: '',
    email: '',
    subject: '',
    message: '',
    includeContext: true,
  };
}

function readStoredDockedPreference(): boolean {
  if (typeof localStorage === 'undefined' || !hasStoredPreferenceConsent()) {
    return false;
  }
  return localStorage.getItem(CONTACT_DOCKED_STORAGE_KEY) === 'true';
}

function persistDockedPreference(isDocked: boolean): void {
  if (typeof localStorage === 'undefined') {
    return;
  }
  const consentStore = useCookieConsentStore();
  if (!consentStore.canPersistPreferences) {
    return;
  }
  if (isDocked) {
    localStorage.setItem(CONTACT_DOCKED_STORAGE_KEY, 'true');
  } else {
    localStorage.removeItem(CONTACT_DOCKED_STORAGE_KEY);
  }
}

export const useContactWidgetStore = defineStore('contactWidget', {
  state: (): ContactWidgetState => ({
    isOpen: false,
    isDocked: readStoredDockedPreference(),
    draft: createDefaultDraft(),
    contextNote: null,
  }),

  getters: {
    hasDraftContent(state): boolean {
      return (
        state.draft.subject.trim().length > 0 ||
        state.draft.message.trim().length > 0
      );
    },
  },

  actions: {
    toggle(): void {
      if (this.isOpen) {
        this.close();
      } else {
        this.open();
      }
    },

    open(): void {
      this.isDocked = false;
      this.isOpen = true;
      persistDockedPreference(false);
    },

    close(): void {
      this.isOpen = false;
    },

    dock(): void {
      this.isOpen = false;
      this.isDocked = true;
      persistDockedPreference(true);
    },

    undock(): void {
      this.isDocked = false;
      persistDockedPreference(false);
    },

    openWithReason(reason: ContactReason, prefillSubject?: string): void {
      this.draft.reason = reason;
      if (reason === 'bug_report') {
        this.draft.includeContext = true;
      }
      if (prefillSubject !== undefined) {
        this.draft.subject = prefillSubject.slice(0, 150);
      }
      this.contextNote = prefillSubject ?? null;
      this.isDocked = false;
      this.isOpen = true;
      persistDockedPreference(false);
    },

    resetDraft(): void {
      this.draft = createDefaultDraft();
      this.contextNote = null;
    },
  },
});
