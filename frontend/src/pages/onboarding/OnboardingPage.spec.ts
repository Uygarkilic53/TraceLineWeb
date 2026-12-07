import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createMemoryHistory, createRouter } from 'vue-router';
import OnboardingPage from '@/pages/onboarding/OnboardingPage.vue';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { authApi } from '@/api/auth';
import { routes, router as appRouter } from '@/router';

vi.mock('@/api/auth', () => ({
  authApi: {
    getMe: vi.fn(),
    refreshToken: vi.fn(),
    logout: vi.fn(),
    login: vi.fn(),
    register: vi.fn(),
    oauthLogin: vi.fn(),
    forgotPassword: vi.fn(),
    resetPassword: vi.fn(),
    getProviders: vi.fn(),
    uploadAvatar: vi.fn(),
    deleteAvatar: vi.fn(),
  },
}));

vi.mock('@/api/workspace', () => ({
  createWorkspace: vi.fn(),
  getWorkspaces: vi.fn().mockResolvedValue([]),
  getWorkspace: vi.fn(),
  addWorkspaceMember: vi.fn(),
  updateWorkspaceMemberRole: vi.fn(),
  removeWorkspaceMember: vi.fn(),
  updateWorkspace: vi.fn(),
  leaveWorkspace: vi.fn(),
  deleteWorkspace: vi.fn(),
}));

describe('Onboarding skip flow', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    setActivePinia(createPinia());
    vi.mocked(authApi.getMe).mockResolvedValue({
      user: {
        id: 'usr-test',
        email: 'test@traceline.dev',
        fullName: 'Test User',
        full_name: 'Test User',
        avatarUrl: null,
        avatar_url: null,
        createdAt: '2026-11-24T00:00:00Z',
        updatedAt: '2026-11-24T00:00:00Z',
      },
    });
  });

  it('renders a Skip button on OnboardingPage that sets onboardingSkipped and routes to /board', async () => {
    const cookieConsentStore = useCookieConsentStore();
    cookieConsentStore.acceptAll();

    const testRouter = createRouter({
      history: createMemoryHistory(),
      routes,
    });
    await testRouter.push('/onboarding');
    await testRouter.isReady();

    const wrapper = mount(OnboardingPage, {
      global: {
        plugins: [testRouter],
      },
    });

    const skipButton = wrapper.findAll('button').find((btn) => btn.text().toLowerCase().includes('skip'));
    expect(skipButton).toBeDefined();

    await skipButton!.trigger('click');
    await new Promise((resolve) => setTimeout(resolve, 0));

    const workspaceStore = useWorkspaceStore();
    expect(workspaceStore.onboardingSkipped).toBe(true);
    expect(localStorage.getItem('traceline_onboarding_skipped')).toBe('true');
    expect(testRouter.currentRoute.value.path).toBe('/board');
  });

  it('keeps onboardingSkipped in memory without writing to localStorage when Essential Only consent is active', async () => {
    const cookieConsentStore = useCookieConsentStore();
    cookieConsentStore.acceptEssentialOnly();

    const testRouter = createRouter({
      history: createMemoryHistory(),
      routes,
    });
    await testRouter.push('/onboarding');
    await testRouter.isReady();

    const wrapper = mount(OnboardingPage, {
      global: {
        plugins: [testRouter],
      },
    });

    const skipButton = wrapper.findAll('button').find((btn) => btn.text().toLowerCase().includes('skip'));
    expect(skipButton).toBeDefined();

    await skipButton!.trigger('click');
    await new Promise((resolve) => setTimeout(resolve, 0));

    const workspaceStore = useWorkspaceStore();
    expect(workspaceStore.onboardingSkipped).toBe(true);
    expect(localStorage.getItem('traceline_onboarding_skipped')).toBeNull();
    expect(testRouter.currentRoute.value.path).toBe('/board');
  });

  it('router guard redirects 0-workspace users to /onboarding initially, and allows /board after skipping', async () => {
    localStorage.setItem('traceline_access_token', 'test-token');

    await appRouter.push('/board');
    expect(appRouter.currentRoute.value.path).toBe('/onboarding');

    const workspaceStore = useWorkspaceStore();
    workspaceStore.skipOnboarding();

    await appRouter.push('/board');
    expect(appRouter.currentRoute.value.path).toBe('/board');
  });
});
