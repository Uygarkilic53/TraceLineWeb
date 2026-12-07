import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createMemoryHistory, createRouter } from 'vue-router';
import ContactWidget from './ContactWidget.vue';
import { useAuthStore } from '@/stores/authStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { useContactWidgetStore, CONTACT_DOCKED_STORAGE_KEY } from '@/stores/contactWidgetStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { ApiError } from '@/api/client';
import * as contactApi from '@/api/contact';
import type { User } from '@/types/schema';

vi.mock('@/api/contact', () => ({
  submitContactMessage: vi.fn(),
}));

const mockUser: User = {
  id: 'usr-1',
  email: 'alex@traceline.io',
  fullName: 'Alex Mercer',
  full_name: 'Alex Mercer',
  avatarUrl: null,
  avatar_url: null,
  authProvider: 'local',
  auth_provider: 'local',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div />' } },
      { path: '/w/acme/projects/p1', component: { template: '<div />' } },
    ],
  });
}

describe('ContactWidget', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    vi.clearAllMocks();
  });

  it('toggles open/close, docks to edge tab, undocks, and persists docked state only with preference consent', async () => {
    const cookieStore = useCookieConsentStore();
    cookieStore.acceptAll();

    const router = createTestRouter();
    await router.push('/');
    await router.isReady();

    const wrapper = mount(ContactWidget, {
      global: { plugins: [router] },
    });

    expect(wrapper.find('[data-testid="contact-widget-launcher"]').exists()).toBe(true);
    await wrapper.find('[data-testid="contact-widget-launcher"]').trigger('click');
    expect(wrapper.find('[data-testid="contact-widget-popover"]').exists()).toBe(true);

    // Dock to edge tab
    await wrapper.find('[data-testid="contact-widget-minimize"]').trigger('click');
    expect(wrapper.find('[data-testid="contact-widget-popover"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="contact-widget-docked-tab"]').exists()).toBe(true);
    expect(localStorage.getItem(CONTACT_DOCKED_STORAGE_KEY)).toBe('true');

    // Undock and open
    await wrapper.find('[data-testid="contact-widget-docked-tab"]').trigger('click');
    expect(wrapper.find('[data-testid="contact-widget-popover"]').exists()).toBe(true);
    expect(localStorage.getItem(CONTACT_DOCKED_STORAGE_KEY)).toBeNull();
  });

  it('preserves draft across close and reopen', async () => {
    const router = createTestRouter();
    await router.push('/');
    await router.isReady();

    const wrapper = mount(ContactWidget, {
      global: { plugins: [router] },
    });

    await wrapper.find('[data-testid="contact-widget-launcher"]').trigger('click');
    await wrapper.find('#contact-subject').setValue('Draft Subject');
    await wrapper.find('#contact-message').setValue('This is a saved draft message.');
    await wrapper.find('[data-testid="contact-widget-close"]').trigger('click');

    expect(wrapper.find('[data-testid="contact-widget-draft-dot"]').exists()).toBe(true);

    await wrapper.find('[data-testid="contact-widget-launcher"]').trigger('click');
    expect((wrapper.find('#contact-subject').element as HTMLInputElement).value).toBe('Draft Subject');
    expect((wrapper.find('#contact-message').element as HTMLTextAreaElement).value).toBe(
      'This is a saved draft message.',
    );
  });

  it('validates inline for guest users and submits valid payload with page context', async () => {
    vi.mocked(contactApi.submitContactMessage).mockResolvedValue({
      message: 'Your message has been sent to the Traceline team.',
    });

    const router = createTestRouter();
    await router.push('/w/acme/projects/p1');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    workspaceStore.currentWorkspace = {
      id: 'ws-1',
      name: 'Acme',
      slug: 'acme',
      ownerId: 'usr-1',
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-01-01T00:00:00Z',
    };

    const wrapper = mount(ContactWidget, {
      global: { plugins: [router] },
    });

    await wrapper.find('[data-testid="contact-widget-launcher"]').trigger('click');

    // Invalid submit shows inline field errors without calling API
    await wrapper.find('form').trigger('submit');
    expect(contactApi.submitContactMessage).not.toHaveBeenCalled();
    expect(wrapper.text()).toContain('Name must be between 2 and 100 characters.');
    expect(wrapper.text()).toContain('Please enter a valid reply email address.');

    // Fill valid guest fields
    await wrapper.find('[data-testid="contact-reason-bug_report"]').trigger('click');
    await wrapper.find('#contact-name').setValue('Jane Doe');
    await wrapper.find('#contact-email').setValue('jane@example.com');
    await wrapper.find('#contact-subject').setValue('Drag issue on board');
    await wrapper.find('#contact-message').setValue('Cards flicker when moving across columns.');

    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(contactApi.submitContactMessage).toHaveBeenCalledWith({
      reason: 'bug_report',
      name: 'Jane Doe',
      email: 'jane@example.com',
      subject: 'Drag issue on board',
      message: 'Cards flicker when moving across columns.',
      page_url: '/w/acme/projects/p1',
      workspace_slug: 'acme',
      website: '',
    });
    expect(wrapper.find('[data-testid="contact-widget-success"]').exists()).toBe(true);
    expect(wrapper.text()).toContain('jane@example.com');
  });

  it('prefills signed-in user identity and renders API errors cleanly', async () => {
    vi.mocked(contactApi.submitContactMessage).mockRejectedValue(
      new ApiError('Rate limit exceeded', 'RATE_LIMIT_EXCEEDED', 'req-1', {}, 429),
    );

    const authStore = useAuthStore();
    authStore.setSession('valid-jwt', mockUser);
    const contactStore = useContactWidgetStore();
    contactStore.open();

    const router = createTestRouter();
    await router.push('/');
    await router.isReady();

    const wrapper = mount(ContactWidget, {
      global: { plugins: [router] },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="contact-widget-signed-in-badge"]').text()).toContain(
      'Alex Mercer',
    );
    expect(wrapper.find('[data-testid="contact-widget-signed-in-badge"]').text()).toContain(
      'alex@traceline.io',
    );

    await wrapper.find('#contact-subject').setValue('Account access help');
    await wrapper.find('#contact-message').setValue('Need assistance verifying my workspace role.');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[data-testid="contact-widget-api-error"]').text()).toContain(
      'Rate limit exceeded',
    );
  });
});
