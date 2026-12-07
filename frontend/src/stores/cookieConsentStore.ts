/**
 * Traceline Cookie & Storage Consent Store (Pinia)
 * Manages first-visit consent and enforces optional preference persistence.
 */

import { defineStore } from 'pinia';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useContactWidgetStore } from '@/stores/contactWidgetStore';

export const COOKIE_CONSENT_STORAGE_KEY = 'traceline_cookie_consent';
export const COOKIE_CONSENT_VERSION = '1.0';
export const PREFERENCE_STORAGE_KEYS = [
  'traceline-theme',
  'traceline_onboarding_skipped',
  'traceline_contact_docked',
] as const;

export interface CookieConsentRecord {
  version: string;
  essential: true;
  preferences: boolean;
  updatedAt: string;
}

export interface CookieConsentState {
  hasDecided: boolean;
  essential: true;
  preferences: boolean;
  updatedAt: string | null;
  isModalOpen: boolean;
}

export function readStoredCookieConsent(): CookieConsentRecord | null {
  if (typeof localStorage === 'undefined') {
    return null;
  }

  const raw = localStorage.getItem(COOKIE_CONSENT_STORAGE_KEY);
  if (!raw) {
    return null;
  }

  try {
    const parsed: unknown = JSON.parse(raw);
    if (
      typeof parsed === 'object' &&
      parsed !== null &&
      'version' in parsed &&
      'essential' in parsed &&
      'preferences' in parsed &&
      'updatedAt' in parsed
    ) {
      const candidate = parsed as Record<string, unknown>;
      if (
        candidate.version === COOKIE_CONSENT_VERSION &&
        candidate.essential === true &&
        typeof candidate.preferences === 'boolean' &&
        typeof candidate.updatedAt === 'string'
      ) {
        return {
          version: candidate.version,
          essential: true,
          preferences: candidate.preferences,
          updatedAt: candidate.updatedAt,
        };
      }
    }
  } catch {
    return null;
  }

  return null;
}

export function hasStoredPreferenceConsent(): boolean {
  return readStoredCookieConsent()?.preferences === true;
}

export const useCookieConsentStore = defineStore('cookieConsent', {
  state: (): CookieConsentState => {
    const stored = readStoredCookieConsent();
    return {
      hasDecided: Boolean(stored),
      essential: true,
      preferences: stored?.preferences ?? false,
      updatedAt: stored?.updatedAt ?? null,
      isModalOpen: !stored,
    };
  },

  getters: {
    canPersistPreferences(): boolean {
      return this.hasDecided && this.preferences;
    },

    isBlocking(): boolean {
      return !this.hasDecided;
    },

    summaryLabel(): string {
      if (!this.hasDecided) return 'Not configured';
      return this.preferences ? 'All Accepted' : 'Essential Only';
    },
  },

  actions: {
    hydrateFromStorage(): void {
      const stored = readStoredCookieConsent();
      this.hasDecided = Boolean(stored);
      this.preferences = stored?.preferences ?? false;
      this.updatedAt = stored?.updatedAt ?? null;
      this.isModalOpen = !stored;
    },

    saveConsent(allowPreferences: boolean): void {
      const now = new Date().toISOString();
      this.hasDecided = true;
      this.preferences = allowPreferences;
      this.updatedAt = now;
      this.isModalOpen = false;

      if (typeof localStorage !== 'undefined') {
        const record: CookieConsentRecord = {
          version: COOKIE_CONSENT_VERSION,
          essential: true,
          preferences: allowPreferences,
          updatedAt: now,
        };
        localStorage.setItem(COOKIE_CONSENT_STORAGE_KEY, JSON.stringify(record));

        if (!allowPreferences) {
          for (const key of PREFERENCE_STORAGE_KEYS) {
            localStorage.removeItem(key);
          }
        } else {
          const boardStore = useBoardStore();
          localStorage.setItem('traceline-theme', boardStore.currentTheme);

          const workspaceStore = useWorkspaceStore();
          if (workspaceStore.onboardingSkipped) {
            localStorage.setItem('traceline_onboarding_skipped', 'true');
          }
          const contactWidgetStore = useContactWidgetStore();
          if (contactWidgetStore.isDocked) {
            localStorage.setItem('traceline_contact_docked', 'true');
          }
        }
      }
    },

    acceptAll(): void {
      this.saveConsent(true);
    },

    acceptEssentialOnly(): void {
      this.saveConsent(false);
    },

    openPreferencesModal(): void {
      this.isModalOpen = true;
    },

    closePreferencesModal(): void {
      if (!this.hasDecided) {
        return;
      }
      this.isModalOpen = false;
    },
  },
});
