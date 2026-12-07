import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createMemoryHistory, createRouter } from 'vue-router';
import { VueQueryPlugin, QueryClient } from '@tanstack/vue-query';
import UserProfilePage from '@/pages/profile/UserProfilePage.vue';
import { useAuthStore } from '@/stores/authStore';
import { authApi } from '@/api/auth';
import type { SessionSummary, User } from '@/types/schema';

vi.mock('@/api/auth', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/auth')>();
  return {
    ...actual,
    authApi: {
      ...actual.authApi,
      updateProfile: vi.fn(),
      changePassword: vi.fn(),
      listSessions: vi.fn(),
      revokeSession: vi.fn(),
      revokeOtherSessions: vi.fn(),
      deleteAccount: vi.fn(),
    },
  };
});

const baseUser: User = {
  id: 'usr-1',
  email: 'alex@traceline.dev',
  fullName: 'Alex Mercer',
  full_name: 'Alex Mercer',
  roleTitle: 'Engineer',
  role_title: 'Engineer',
  timezone: 'UTC',
  hasPassword: true,
  has_password: true,
  avatarUrl: null,
  avatar_url: null,
  createdAt: '2026-11-24T00:00:00Z',
  updatedAt: '2026-11-24T00:00:00Z',
};

const mockSessions: SessionSummary[] = [
  {
    id: 'sess-current',
    family_id: 'fam-1',
    user_agent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X) Chrome/122.0',
    ip_address: '10.0.0.1',
    created_at: '2026-12-07T10:00:00Z',
    expires_at: '2026-12-21T10:00:00Z',
    is_current: true,
  },
  {
    id: 'sess-mobile',
    family_id: 'fam-2',
    user_agent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_4) Safari/604.1',
    ip_address: '172.16.0.4',
    created_at: '2026-12-06T08:00:00Z',
    expires_at: '2026-12-20T08:00:00Z',
    is_current: false,
  },
];

describe('UserProfilePage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    setActivePinia(createPinia());
  });

  function mountPage() {
    const queryClient = new QueryClient();
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', component: { template: '<div>Home</div>' } },
        { path: '/profile', component: UserProfilePage },
      ],
    });
    return {
      router,
      wrapper: mount(UserProfilePage, {
        global: {
          plugins: [router, [VueQueryPlugin, { queryClient }]],
          stubs: {
            AppLayout: { template: '<div><slot /></div>' },
          },
        },
      }),
    };
  }

  it('loads real sessions, updates profile, and revokes another session', async () => {
    const authStore = useAuthStore();
    authStore.setSession('tok-123', baseUser);
    vi.mocked(authApi.listSessions).mockResolvedValue(mockSessions);
    vi.mocked(authApi.updateProfile).mockResolvedValue({
      user: {
        ...baseUser,
        fullName: 'Alex Cooper',
        full_name: 'Alex Cooper',
        roleTitle: 'Staff Engineer',
        role_title: 'Staff Engineer',
        timezone: 'America/New_York',
      },
    });
    vi.mocked(authApi.revokeSession).mockResolvedValue({ message: 'Revoked' });

    const { wrapper } = mountPage();
    await flushPromises();

    // Active sessions rendered
    expect(wrapper.findAll('[data-testid="session-row"]').length).toBe(2);
    expect(wrapper.text()).toContain('CURRENT DEVICE');

    // Update profile fields
    await wrapper.find('#profile-full-name').setValue('Alex Cooper');
    await wrapper.find('#profile-role-title').setValue('Staff Engineer');
    await wrapper.find('#profile-timezone').setValue('America/New_York');
    await wrapper.find('[data-testid="save-profile-btn"]').trigger('click');
    await flushPromises();

    expect(authApi.updateProfile).toHaveBeenCalledWith({
      full_name: 'Alex Cooper',
      role_title: 'Staff Engineer',
      timezone: 'America/New_York',
    });

    // Revoke non-current session
    await wrapper.find('[data-testid="revoke-session-btn"]').trigger('click');
    await flushPromises();
    expect(authApi.revokeSession).toHaveBeenCalledWith('sess-mobile');
    expect(wrapper.findAll('[data-testid="session-row"]').length).toBe(1);
  });

  it('hides current password input for OAuth-only users and submits password setup', async () => {
    const authStore = useAuthStore();
    authStore.setSession('tok-oauth', {
      ...baseUser,
      hasPassword: false,
      has_password: false,
      authProvider: 'google',
    });
    vi.mocked(authApi.listSessions).mockResolvedValue([]);
    vi.mocked(authApi.changePassword).mockResolvedValue({ message: 'Password updated' });

    const { wrapper } = mountPage();
    await flushPromises();

    expect(wrapper.find('#pwd-current').exists()).toBe(false);
    await wrapper.find('#pwd-new').setValue('StrongPass123!');
    await wrapper.find('#pwd-confirm').setValue('StrongPass123!');
    await wrapper.find('[data-testid="change-password-form"]').trigger('submit.prevent');
    await flushPromises();

    expect(authApi.changePassword).toHaveBeenCalledWith({
      new_password: 'StrongPass123!',
    });
  });

  it('renders sole-owner error inline and redirects home on successful account deletion', async () => {
    const authStore = useAuthStore();
    authStore.setSession('tok-123', baseUser);
    vi.mocked(authApi.listSessions).mockResolvedValue([]);
    vi.mocked(authApi.deleteAccount)
      .mockRejectedValueOnce(new Error('Cannot delete account while sole owner of one or more workspaces'))
      .mockResolvedValueOnce({ message: 'Deleted' });

    const { wrapper, router } = mountPage();
    await router.push('/profile');
    await flushPromises();

    await wrapper.find('[data-testid="delete-account-open-btn"]').trigger('click');
    expect(wrapper.find('[data-testid="delete-account-modal"]').exists()).toBe(true);

    await wrapper.find('#delete-account-pwd').setValue('Secret123!');
    await wrapper.find('#delete-account-confirm').setValue('DELETE');
    await wrapper.find('[data-testid="delete-account-modal"] form').trigger('submit.prevent');
    await flushPromises();

    expect(wrapper.find('[data-testid="delete-account-error"]').text()).toContain('sole owner');

    await wrapper.find('[data-testid="delete-account-modal"] form').trigger('submit.prevent');
    await flushPromises();

    expect(authStore.isAuthenticated).toBe(false);
    expect(router.currentRoute.value.path).toBe('/');
  });
});
