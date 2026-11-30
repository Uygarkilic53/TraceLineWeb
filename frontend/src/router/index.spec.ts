import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { VueQueryPlugin } from '@tanstack/vue-query';
import { router } from '@/router';
import { useAuthStore } from '@/stores/authStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import { authApi } from '@/api/auth';
import * as workspaceApi from '@/api/workspace';
import { request, ApiError } from '@/api/client';
import App from '@/App.vue';
import LandingPage from '@/pages/landing/LandingPage.vue';
import AuthPage from '@/pages/auth/AuthPage.vue';
import type { User, WorkspaceWithRole } from '@/types/schema';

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
  getWorkspaces: vi.fn(),
  getWorkspace: vi.fn(),
  createWorkspace: vi.fn(),
  addWorkspaceMember: vi.fn(),
  updateWorkspaceMemberRole: vi.fn(),
  removeWorkspaceMember: vi.fn(),
}));

const mockUser: User = {
  id: 'usr-1',
  email: 'alex@traceline.dev',
  fullName: 'Alex Mercer',
  full_name: 'Alex Mercer',
  avatarUrl: null,
  avatar_url: null,
  createdAt: '2026-11-24T00:00:00Z',
  updatedAt: '2026-11-24T00:00:00Z',
};

const mockWorkspace: WorkspaceWithRole = {
  id: 'ws-1',
  name: 'Acme Engineering',
  slug: 'acme',
  role: 'owner',
  createdAt: '2026-11-24T00:00:00Z',
  updatedAt: '2026-11-24T00:00:00Z',
};

describe('Router Authentication & Redirect Guards', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    localStorage.clear();
    setActivePinia(createPinia());

    vi.mocked(authApi.getMe).mockRejectedValue(new Error('Unauthorized'));
    vi.mocked(authApi.refreshToken).mockRejectedValue(new Error('Unauthorized'));
    vi.mocked(authApi.logout).mockResolvedValue({ message: 'Logged out' });
    vi.mocked(workspaceApi.getWorkspaces).mockResolvedValue([mockWorkspace]);

    // Ensure router starts from a clean known guest route
    window.history.replaceState({}, '', '/auth');
    await router.push('/auth');
    await router.isReady();

    // Reset Pinia & mock call counts so each test starts with a clean authStore/workspaceStore state
    setActivePinia(createPinia());
    vi.clearAllMocks();
    vi.mocked(authApi.getMe).mockRejectedValue(new Error('Unauthorized'));
    vi.mocked(authApi.refreshToken).mockRejectedValue(new Error('Unauthorized'));
    vi.mocked(authApi.logout).mockResolvedValue({ message: 'Logged out' });
    vi.mocked(workspaceApi.getWorkspaces).mockResolvedValue([mockWorkspace]);
  });

  describe('Unauthorized users', () => {
    it('allows access to landing page / and auth routes /auth, /login, /register', async () => {
      await router.push('/');
      expect(router.currentRoute.value.path).toBe('/');
      expect(router.currentRoute.value.name).toBe('Landing');

      await router.push('/auth');
      expect(router.currentRoute.value.path).toBe('/auth');

      await router.push('/login');
      expect(router.currentRoute.value.path).toBe('/auth');
      expect(router.currentRoute.value.query.mode).toBe('login');

      await router.push('/register');
      expect(router.currentRoute.value.path).toBe('/auth');
      expect(router.currentRoute.value.query.mode).toBe('register');
    });

    it.each([
      '/board',
      '/w/acme',
      '/w/acme/projects/proj-1',
      '/workspaces',
      '/workspaces/settings',
      '/workspaces/acme/settings',
      '/workspaces/acme/board',
      '/cycles',
      '/workspaces/acme/cycles',
      '/telemetry',
      '/workspaces/acme/telemetry',
      '/profile',
      '/onboarding',
      '/test/spinner',
      '/some-unknown-route',
    ])('redirects unauthorized user from %s to /auth', async (targetPath) => {
      await router.push(targetPath);
      expect(router.currentRoute.value.path).toBe('/auth');
      expect(router.currentRoute.value.name).toBe('Auth');
    });

    it('rejects forged or expired localStorage access tokens and redirects to /auth', async () => {
      localStorage.setItem('traceline_access_token', 'forged-or-expired-token');
      localStorage.setItem('traceline_user', JSON.stringify(mockUser));
      setActivePinia(createPinia());

      await router.push('/board');

      expect(authApi.getMe).toHaveBeenCalledWith('forged-or-expired-token');
      expect(authApi.refreshToken).toHaveBeenCalledTimes(1);
      expect(router.currentRoute.value.path).toBe('/auth');
      expect(localStorage.getItem('traceline_access_token')).toBeNull();
      expect(localStorage.getItem('traceline_user')).toBeNull();
    });

    it('clears forged/expired token on / and still renders landing page', async () => {
      localStorage.setItem('traceline_access_token', 'expired-token');
      setActivePinia(createPinia());

      await router.push('/');

      expect(router.currentRoute.value.path).toBe('/');
      expect(localStorage.getItem('traceline_access_token')).toBeNull();
    });
  });

  describe('Already signed-in users', () => {
    it('redirects signed-in user away from landing page / to /board', async () => {
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);

      await router.push('/');

      expect(router.currentRoute.value.path).toBe('/board');
      expect(router.currentRoute.value.name).toBe('Board');
    });

    it('redirects signed-in user verified via getMe away from / to /board', async () => {
      localStorage.setItem('traceline_access_token', 'persisted-valid-jwt');
      setActivePinia(createPinia());
      vi.mocked(authApi.getMe).mockResolvedValue({ user: mockUser });

      await router.push('/');

      expect(authApi.getMe).toHaveBeenCalledWith('persisted-valid-jwt');
      expect(router.currentRoute.value.path).toBe('/board');
    });

    it('redirects signed-in user restored via HttpOnly refresh cookie away from / to /board', async () => {
      vi.mocked(authApi.refreshToken).mockResolvedValue({
        accessToken: 'refreshed-jwt',
        access_token: 'refreshed-jwt',
        user: mockUser,
      });

      await router.push('/');

      expect(authApi.refreshToken).toHaveBeenCalledTimes(1);
      expect(router.currentRoute.value.path).toBe('/board');
    });

    it('redirects signed-in user visiting /auth, /login, /register, or unknown route to /board', async () => {
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);

      await router.push('/board');
      expect(router.currentRoute.value.path).toBe('/board');

      await router.push('/auth');
      expect(router.currentRoute.value.path).toBe('/board');

      await router.push('/login');
      expect(router.currentRoute.value.path).toBe('/board');

      await router.push('/register');
      expect(router.currentRoute.value.path).toBe('/board');

      await router.push('/non-existent-path');
      expect(router.currentRoute.value.path).toBe('/board');
    });

    it('allows signed-in user to access /board and other authenticated routes, and /modules falls through to /board', async () => {
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);

      await router.push('/board');
      expect(router.currentRoute.value.path).toBe('/board');

      await router.push('/cycles');
      expect(router.currentRoute.value.path).toBe('/cycles');

      await router.push('/telemetry');
      expect(router.currentRoute.value.path).toBe('/telemetry');

      await router.push('/workspaces');
      expect(router.currentRoute.value.path).toBe('/workspaces');

      await router.push('/profile');
      expect(router.currentRoute.value.path).toBe('/profile');

      await router.push('/modules');
      expect(router.currentRoute.value.path).toBe('/board');

      await router.push('/workspaces/acme/modules');
      expect(router.currentRoute.value.path).toBe('/board');
    });

    it('redirects signed-in user with 0 workspaces from / through /board to /onboarding', async () => {
      vi.mocked(workspaceApi.getWorkspaces).mockResolvedValue([]);
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);

      await router.push('/');

      expect(router.currentRoute.value.path).toBe('/onboarding');
    });

    it('redirects to /auth if getWorkspaces returns 401 Unauthorized', async () => {
      vi.mocked(workspaceApi.getWorkspaces).mockRejectedValue(
        new ApiError('Unauthorized', 'UNAUTHORIZED', 'req-1', {}, 401),
      );
      const authStore = useAuthStore();
      authStore.setSession('revoked-jwt', mockUser);

      await router.push('/board');

      expect(router.currentRoute.value.path).toBe('/auth');
      expect(authStore.isAuthenticated).toBe(false);
    });
  });

  describe('Session lifecycle & API 401 handling', () => {
    it('deduplicates concurrent initAuth / ensureAuthenticated calls', async () => {
      localStorage.setItem('traceline_access_token', 'valid-jwt');
      setActivePinia(createPinia());
      vi.mocked(authApi.getMe).mockResolvedValue({ user: mockUser });

      const authStore = useAuthStore();
      const [r1, r2, r3] = await Promise.all([
        authStore.ensureAuthenticated(),
        authStore.initAuth(),
        authStore.ensureAuthenticated(),
      ]);

      expect(r1).toBe(true);
      expect(r2).toBe(true);
      expect(r3).toBe(true);
      expect(authApi.getMe).toHaveBeenCalledTimes(1);
    });

    it('resets workspaceStore on logout', async () => {
      const authStore = useAuthStore();
      const workspaceStore = useWorkspaceStore();
      authStore.setSession('valid-jwt', mockUser);
      workspaceStore.setWorkspaces([mockWorkspace]);
      workspaceStore.setCurrentWorkspace(mockWorkspace);

      await authStore.logout();

      expect(authStore.isAuthenticated).toBe(false);
      expect(workspaceStore.workspaces).toEqual([]);
      expect(workspaceStore.currentWorkspace).toBeNull();
    });

    it('retries request once when API returns 401 and refresh succeeds', async () => {
      const authStore = useAuthStore();
      authStore.setSession('old-jwt', mockUser);

      vi.mocked(authApi.refreshToken).mockResolvedValue({
        accessToken: 'new-jwt',
        access_token: 'new-jwt',
        user: mockUser,
      });

      const fetchSpy = vi
        .spyOn(globalThis, 'fetch')
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ error: { code: 'UNAUTHORIZED', message: 'Expired' } }), {
            status: 401,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ ok: true }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        );

      const data = await request<{ ok: boolean }>('/api/v1/workspaces');
      expect(data).toEqual({ ok: true });
      expect(fetchSpy).toHaveBeenCalledTimes(2);
      expect(localStorage.getItem('traceline_access_token')).toBe('new-jwt');

      fetchSpy.mockRestore();
    });

    it('clears session and redirects to /auth when API returns 401 and refresh fails', async () => {
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);
      await router.push('/board');
      expect(router.currentRoute.value.path).toBe('/board');

      vi.mocked(authApi.refreshToken).mockRejectedValue(new Error('Refresh expired'));
      const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
        new Response(JSON.stringify({ error: { code: 'UNAUTHORIZED', message: 'Expired' } }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' },
        }),
      );

      await expect(request('/api/v1/workspaces')).rejects.toThrow('Expired');
      expect(authStore.isAuthenticated).toBe(false);

      // Wait for async router.replace('/auth') triggered by unauthorizedHandler
      await vi.waitFor(() => {
        expect(router.currentRoute.value.path).toBe('/auth');
      });

      fetchSpy.mockRestore();
    });

    it('rejects TypeError("Failed to parse URL") from getMe instead of marking session verified', async () => {
      localStorage.setItem('traceline_access_token', 'forged-token');
      setActivePinia(createPinia());
      vi.mocked(authApi.getMe).mockRejectedValue(new TypeError('Failed to parse URL from /api/v1/auth/me'));
      vi.mocked(authApi.refreshToken).mockRejectedValue(new Error('No refresh cookie'));

      await router.push('/board');

      expect(router.currentRoute.value.path).toBe('/auth');
      expect(useAuthStore().isSessionVerified).toBe(false);
      expect(localStorage.getItem('traceline_access_token')).toBeNull();
    });

    it('clears stale in-memory accessToken when localStorage token is removed before verification', async () => {
      localStorage.setItem('traceline_access_token', 'stale-token');
      setActivePinia(createPinia());
      const authStore = useAuthStore();
      expect(authStore.accessToken).toBe('stale-token');

      localStorage.removeItem('traceline_access_token');
      const ok = await authStore.ensureAuthenticated();

      expect(ok).toBe(false);
      expect(authStore.accessToken).toBeNull();
      expect(authApi.getMe).not.toHaveBeenCalled();
    });

    it('resets boardStore on clearSession so previous user data is not leaked in memory', () => {
      const authStore = useAuthStore();
      const boardStore = useBoardStore();
      authStore.setSession('valid-jwt', mockUser);
      boardStore.hydrateBoard({
        project: { id: 'p1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: '', createdAt: '', updatedAt: '' },
        columns: [{ id: 'c1', projectId: 'p1', name: 'Todo', category: 'unstarted', position: 1 }],
        issues: [],
        labels: [],
      });
      expect(boardStore.columnOrder).toEqual(['c1']);

      authStore.clearSession();
      expect(boardStore.columnOrder).toEqual([]);
      expect(boardStore.columnsById).toEqual({});
      expect(boardStore.issuesById).toEqual({});
    });
  });

  describe('Mounted component guards & cross-tab synchronization', () => {
    it('LandingPage hides landing content and redirects to /board when session is verified', async () => {
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);

      const wrapper = mount(LandingPage, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });
      await flushPromises();

      expect(wrapper.find('h1').exists()).toBe(false);
      expect(router.currentRoute.value.path).toBe('/board');
      wrapper.unmount();
    });

    it('AuthPage OAuth callback exchanges refresh cookie via refreshSession even with stale localStorage token and lands on /board', async () => {
      localStorage.setItem('traceline_access_token', 'stale-user-a-token');
      setActivePinia(createPinia());

      vi.mocked(authApi.getProviders).mockResolvedValue({ google: true, github: true });
      vi.mocked(authApi.refreshToken).mockResolvedValue({
        accessToken: 'oauth-user-b-jwt',
        access_token: 'oauth-user-b-jwt',
        user: { ...mockUser, email: 'oauth@traceline.dev' },
      });

      await router.push('/auth?oauth_success=true');
      const wrapper = mount(AuthPage, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });

      await vi.waitFor(() => {
        expect(router.currentRoute.value.path).toBe('/board');
      });

      expect(authApi.refreshToken).toHaveBeenCalledTimes(1);
      expect(authApi.getMe).not.toHaveBeenCalled();
      expect(localStorage.getItem('traceline_access_token')).toBe('oauth-user-b-jwt');
      wrapper.unmount();
    });

    it('AuthPage login submits, avoids #auth-success-card flash, and navigates to /board', async () => {
      vi.mocked(authApi.getProviders).mockResolvedValue({ google: false, github: false });
      vi.mocked(authApi.login).mockResolvedValue({
        accessToken: 'fresh-login-jwt',
        access_token: 'fresh-login-jwt',
        user: mockUser,
      });

      await router.push('/auth');
      const wrapper = mount(AuthPage, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });
      await flushPromises();

      await wrapper.find('#email').setValue('alex@traceline.dev');
      await wrapper.find('#password').setValue('Password123!');
      await wrapper.find('#auth-form').trigger('submit');
      await flushPromises();

      expect(wrapper.find('#auth-success-card').exists()).toBe(false);
      expect(router.currentRoute.value.path).toBe('/board');
      wrapper.unmount();
    });

    it('App.vue logs out across tabs on localStorage.clear() (StorageEvent with key=null) and redirects to /auth', async () => {
      const authStore = useAuthStore();
      authStore.setSession('valid-jwt', mockUser);
      await router.push('/cycles');
      expect(router.currentRoute.value.path).toBe('/cycles');

      const wrapper = mount(App, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });
      await flushPromises();

      localStorage.clear();
      window.dispatchEvent(new StorageEvent('storage', { key: null, newValue: null }));
      await flushPromises();

      expect(authStore.isAuthenticated).toBe(false);
      expect(router.currentRoute.value.path).toBe('/auth');
      wrapper.unmount();
    });

    it('App.vue redirects from / to /board when another tab logs in via storage event', async () => {
      await router.push('/');
      expect(router.currentRoute.value.path).toBe('/');

      const wrapper = mount(App, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });
      await flushPromises();

      vi.mocked(authApi.getMe).mockResolvedValue({ user: mockUser });
      localStorage.setItem('traceline_access_token', 'other-tab-jwt');
      window.dispatchEvent(
        new StorageEvent('storage', {
          key: 'traceline_access_token',
          newValue: 'other-tab-jwt',
        }),
      );
      await flushPromises();

      expect(router.currentRoute.value.path).toBe('/board');
      wrapper.unmount();
    });

    it('App.vue + AuthPage.vue on /auth?oauth_success=true skips getMe on stale localStorage token and lands User B on /board', async () => {
      localStorage.setItem('traceline_access_token', 'stale-user-a-token');
      localStorage.setItem('traceline_user', JSON.stringify(mockUser));
      setActivePinia(createPinia());

      const userB: User = {
        ...mockUser,
        id: 'usr-2',
        email: 'oauth-b@traceline.dev',
        fullName: 'OAuth User B',
        full_name: 'OAuth User B',
      };

      vi.mocked(authApi.getProviders).mockResolvedValue({ google: true, github: true });
      vi.mocked(authApi.getMe).mockResolvedValue({ user: mockUser });
      vi.mocked(authApi.refreshToken).mockResolvedValue({
        accessToken: 'oauth-user-b-jwt',
        access_token: 'oauth-user-b-jwt',
        user: userB,
      });

      await router.push('/auth?oauth_success=true');
      const wrapper = mount(App, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });

      await vi.waitFor(() => {
        expect(router.currentRoute.value.path).toBe('/board');
      });

      expect(authApi.getMe).not.toHaveBeenCalled();
      expect(authApi.refreshToken).toHaveBeenCalledTimes(1);
      expect(useAuthStore().user?.email).toBe('oauth-b@traceline.dev');
      expect(localStorage.getItem('traceline_access_token')).toBe('oauth-user-b-jwt');
      wrapper.unmount();
    });

    it('AuthPage does not flash #auth-form during OAuth callback loading and hides #auth-redirecting-state when localStorage token is unverified', async () => {
      vi.mocked(authApi.getProviders).mockResolvedValue({ google: false, github: false });

      let resolveRefresh!: (value: { accessToken: string; access_token: string; user: User }) => void;
      vi.mocked(authApi.refreshToken).mockImplementation(
        () =>
          new Promise((resolve) => {
            resolveRefresh = resolve;
          }),
      );

      await router.push('/auth?oauth_success=true');
      const oauthWrapper = mount(AuthPage, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });

      expect(oauthWrapper.find('#oauth-loading-state').exists()).toBe(true);
      expect(oauthWrapper.find('#auth-form').exists()).toBe(false);
      expect(oauthWrapper.find('#oauth-buttons').exists()).toBe(false);
      expect(oauthWrapper.find('#auth-redirecting-state').exists()).toBe(false);

      resolveRefresh({
        accessToken: 'oauth-jwt',
        access_token: 'oauth-jwt',
        user: mockUser,
      });
      await vi.waitFor(() => {
        expect(router.currentRoute.value.path).toBe('/board');
      });
      oauthWrapper.unmount();

      // Now verify unverified localStorage data on /auth does not falsely display #auth-redirecting-state
      await router.push('/auth');
      localStorage.setItem('traceline_access_token', 'unverified-token');
      localStorage.setItem('traceline_user', JSON.stringify(mockUser));
      setActivePinia(createPinia());

      let rejectGetMe!: (err: Error) => void;
      vi.mocked(authApi.getMe).mockImplementation(
        () =>
          new Promise((_, reject) => {
            rejectGetMe = reject;
          }),
      );

      const authStore = useAuthStore();
      expect(authStore.isAuthenticated).toBe(true);
      expect(authStore.isSessionVerified).toBe(false);

      const unverifiedWrapper = mount(AuthPage, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });

      expect(unverifiedWrapper.find('#auth-redirecting-state').exists()).toBe(false);

      rejectGetMe(new Error('Unauthorized'));
      await flushPromises();
      unverifiedWrapper.unmount();
    });

    it('App.vue resets workspaceStore and boardStore on cross-tab account switch via StorageEvent', async () => {
      const authStore = useAuthStore();
      const workspaceStore = useWorkspaceStore();
      const boardStore = useBoardStore();

      authStore.setSession('user-a-jwt', mockUser);
      workspaceStore.setWorkspaces([mockWorkspace]);
      workspaceStore.setCurrentWorkspace(mockWorkspace);
      boardStore.hydrateBoard({
        project: { id: 'p1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: '', createdAt: '', updatedAt: '' },
        columns: [{ id: 'c1', projectId: 'p1', name: 'Todo', category: 'unstarted', position: 1 }],
        issues: [],
        labels: [],
      });

      await router.push('/cycles');
      const wrapper = mount(App, {
        global: {
          plugins: [router, VueQueryPlugin],
        },
      });
      await flushPromises();

      const userB: User = {
        ...mockUser,
        id: 'usr-b',
        email: 'userb@traceline.dev',
        fullName: 'User B',
        full_name: 'User B',
      };
      vi.mocked(authApi.getMe).mockResolvedValue({ user: userB });

      localStorage.setItem('traceline_access_token', 'user-b-jwt');
      window.dispatchEvent(
        new StorageEvent('storage', {
          key: 'traceline_access_token',
          newValue: 'user-b-jwt',
        }),
      );

      await vi.waitFor(() => {
        expect(authStore.user?.id).toBe('usr-b');
      });

      expect(authStore.user?.email).toBe('userb@traceline.dev');
      expect(workspaceStore.workspaces).toEqual([]);
      expect(workspaceStore.currentWorkspace).toBeNull();
      expect(boardStore.columnOrder).toEqual([]);
      expect(boardStore.columnsById).toEqual({});
      expect(boardStore.issuesById).toEqual({});
      wrapper.unmount();
    });

    it('uploadAvatar and deleteAvatar handle 401 via refresh retry and onUnauthorized redirect to /auth', async () => {
      const { authApi: realAuthApi } = await vi.importActual<typeof import('@/api/auth')>('@/api/auth');

      const authStore = useAuthStore();
      authStore.setSession('old-jwt', mockUser);

      vi.mocked(authApi.refreshToken).mockResolvedValue({
        accessToken: 'new-jwt',
        access_token: 'new-jwt',
        user: mockUser,
      });

      const fetchSpy = vi
        .spyOn(globalThis, 'fetch')
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ error: { code: 'UNAUTHORIZED', message: 'Expired' } }), {
            status: 401,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ avatarUrl: '/uploads/a.png' }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        );

      const file = new File(['img'], 'a.png', { type: 'image/png' });
      const uploadRes = await realAuthApi.uploadAvatar(file, 'old-jwt');

      expect(uploadRes.avatarUrl).toBe('/uploads/a.png');
      expect(fetchSpy).toHaveBeenCalledTimes(2);
      expect(localStorage.getItem('traceline_access_token')).toBe('new-jwt');
      const retryInit = fetchSpy.mock.calls[1]?.[1];
      const retryHeaders = (retryInit?.headers ?? {}) as Record<string, string>;
      expect(retryHeaders['Authorization']).toBe('Bearer new-jwt');
      expect(retryHeaders['Content-Type']).toBeUndefined();

      fetchSpy.mockReset();

      await router.push('/profile');
      expect(router.currentRoute.value.path).toBe('/profile');

      vi.mocked(authApi.refreshToken).mockRejectedValue(new Error('Refresh expired'));
      fetchSpy.mockResolvedValueOnce(
        new Response(JSON.stringify({ error: { code: 'UNAUTHORIZED', message: 'Expired' } }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' },
        }),
      );

      await expect(realAuthApi.deleteAvatar('new-jwt')).rejects.toThrow('Expired');
      expect(authStore.isAuthenticated).toBe(false);

      await vi.waitFor(() => {
        expect(router.currentRoute.value.path).toBe('/auth');
      });

      fetchSpy.mockRestore();
    });
  });
});
