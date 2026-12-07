import { describe, it, expect, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createMemoryHistory, createRouter } from 'vue-router';
import NotFoundPage from './NotFoundPage.vue';
import { useAuthStore } from '@/stores/authStore';
import { useContactWidgetStore } from '@/stores/contactWidgetStore';
import type { User } from '@/types/schema';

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
      { path: '/auth', component: { template: '<div />' } },
      { path: '/board', component: { template: '<div />' } },
      { path: '/workspaces', component: { template: '<div />' } },
      { path: '/:pathMatch(.*)*', name: 'NotFound', component: NotFoundPage },
    ],
  });
}

describe('NotFoundPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
  });

  it('shows guest CTAs and requested path when unauthenticated', async () => {
    const router = createTestRouter();
    await router.push('/missing/page?ref=1');
    await router.isReady();

    const wrapper = mount(NotFoundPage, {
      global: { plugins: [router] },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="not-found-path"]').text()).toBe('/missing/page?ref=1');
    expect(wrapper.find('[data-testid="not-found-guest-actions"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="not-found-auth-actions"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('Return Home');
    expect(wrapper.text()).toContain('Sign In');
  });

  it('shows authenticated CTAs when signed in', async () => {
    const authStore = useAuthStore();
    authStore.setSession('valid-token', mockUser);

    const router = createTestRouter();
    await router.push('/w/acme/nope');
    await router.isReady();

    const wrapper = mount(NotFoundPage, {
      global: { plugins: [router] },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="not-found-auth-actions"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="not-found-guest-actions"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('Back to Board');
    expect(wrapper.text()).toContain('Switch Workspace');
  });

  it('opens ContactWidget with bug_report and prefilled broken URL when clicking Report a broken link', async () => {
    const router = createTestRouter();
    await router.push('/broken/deep/link');
    await router.isReady();

    const wrapper = mount(NotFoundPage, {
      global: { plugins: [router] },
    });
    await flushPromises();

    const contactWidgetStore = useContactWidgetStore();
    await wrapper.find('[data-testid="not-found-report-btn"]').trigger('click');

    expect(contactWidgetStore.isOpen).toBe(true);
    expect(contactWidgetStore.draft.reason).toBe('bug_report');
    expect(contactWidgetStore.draft.subject).toBe('Broken URL: /broken/deep/link');
  });
});
