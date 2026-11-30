import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import CookieConsentModal from '@/components/CookieConsentModal.vue';
import {
  useCookieConsentStore,
  COOKIE_CONSENT_STORAGE_KEY,
  COOKIE_CONSENT_VERSION,
  type CookieConsentRecord,
} from '@/stores/cookieConsentStore';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { PRIVACY_POLICY } from '@/terms/legalContent';

describe('CookieConsentModal & cookieConsentStore', () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.classList.remove('dark');
    document.body.style.overflow = '';
    setActivePinia(createPinia());
  });

  afterEach(() => {
    document.body.style.overflow = '';
  });

  it('blocks on first visit: renders modal without close button and ignores Escape and backdrop click', async () => {
    const wrapper = mount(CookieConsentModal);

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="cookie-close-btn"]').exists()).toBe(false);
    expect(document.body.style.overflow).toBe('hidden');

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await wrapper.find('[data-testid="cookie-consent-modal"]').trigger('click');

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(true);
    expect(localStorage.getItem(COOKIE_CONSENT_STORAGE_KEY)).toBeNull();

    wrapper.unmount();
    expect(document.body.style.overflow).toBe('');
  });

  it('Accept All saves consent with preferences=true, closes modal, and allows preference persistence', async () => {
    const wrapper = mount(CookieConsentModal);
    const cookieStore = useCookieConsentStore();
    const boardStore = useBoardStore();
    const workspaceStore = useWorkspaceStore();

    await wrapper.find('[data-testid="cookie-accept-all-btn"]').trigger('click');

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(false);
    expect(cookieStore.hasDecided).toBe(true);
    expect(cookieStore.preferences).toBe(true);
    expect(document.body.style.overflow).toBe('');

    const raw = localStorage.getItem(COOKIE_CONSENT_STORAGE_KEY);
    expect(raw).not.toBeNull();
    const stored = JSON.parse(raw!) as CookieConsentRecord;
    expect(stored.version).toBe(COOKIE_CONSENT_VERSION);
    expect(stored.essential).toBe(true);
    expect(stored.preferences).toBe(true);

    boardStore.setTheme('light');
    workspaceStore.skipOnboarding();
    expect(localStorage.getItem('traceline-theme')).toBe('light');
    expect(localStorage.getItem('traceline_onboarding_skipped')).toBe('true');

    wrapper.unmount();
  });

  it('Essential Only saves preferences=false, removes existing preference keys, and prevents writing new ones', async () => {
    localStorage.setItem('traceline-theme', 'light');
    localStorage.setItem('traceline_onboarding_skipped', 'true');

    const wrapper = mount(CookieConsentModal);
    const cookieStore = useCookieConsentStore();
    const boardStore = useBoardStore();

    await wrapper.find('[data-testid="cookie-essential-btn"]').trigger('click');

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(false);
    expect(cookieStore.hasDecided).toBe(true);
    expect(cookieStore.preferences).toBe(false);
    expect(localStorage.getItem('traceline-theme')).toBeNull();
    expect(localStorage.getItem('traceline_onboarding_skipped')).toBeNull();

    boardStore.setTheme('light');
    expect(boardStore.currentTheme).toBe('light');
    expect(document.documentElement.classList.contains('dark')).toBe(false);
    expect(localStorage.getItem('traceline-theme')).toBeNull();

    wrapper.unmount();
  });

  it('allows reopening preferences, dismissing without saving via Escape/backdrop, and updating via toggle + Save Preferences', async () => {
    localStorage.setItem(
      COOKIE_CONSENT_STORAGE_KEY,
      JSON.stringify({
        version: COOKIE_CONSENT_VERSION,
        essential: true,
        preferences: false,
        updatedAt: '2026-11-28T00:00:00.000Z',
      })
    );
    setActivePinia(createPinia());

    const wrapper = mount(CookieConsentModal);
    const cookieStore = useCookieConsentStore();

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(false);

    cookieStore.openPreferencesModal();
    await wrapper.vm.$nextTick();

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="cookie-close-btn"]').exists()).toBe(true);

    // Dismissing via Escape preserves existing false preference
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await wrapper.vm.$nextTick();
    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(false);
    expect(cookieStore.preferences).toBe(false);

    // Reopen, toggle Preferences ON, and Save Preferences
    cookieStore.openPreferencesModal();
    await wrapper.vm.$nextTick();
    await wrapper.find('[data-testid="cookie-preferences-toggle"]').trigger('click');
    await wrapper.find('[data-testid="cookie-save-btn"]').trigger('click');

    expect(wrapper.find('[data-testid="cookie-consent-modal"]').exists()).toBe(false);
    expect(cookieStore.preferences).toBe(true);
    const stored = JSON.parse(localStorage.getItem(COOKIE_CONSENT_STORAGE_KEY)!) as CookieConsentRecord;
    expect(stored.preferences).toBe(true);

    wrapper.unmount();
  });

  it('toggles inline Privacy Policy view and back to Cookie Preferences', async () => {
    const wrapper = mount(CookieConsentModal);

    await wrapper.find('[data-testid="cookie-privacy-link"]').trigger('click');
    expect(wrapper.find('[data-testid="cookie-privacy-view"]').exists()).toBe(true);
    expect(wrapper.text()).toContain(PRIVACY_POLICY.title);

    await wrapper.find('[data-testid="cookie-privacy-back"]').trigger('click');
    expect(wrapper.find('[data-testid="cookie-privacy-view"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="cookie-accept-all-btn"]').exists()).toBe(true);

    wrapper.unmount();
  });
});
