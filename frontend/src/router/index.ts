/**
 * Traceline Vue Router Configuration
 * Maps application routes with authentication & workspace navigation guards.
 */

import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router';
import { useAuthStore } from '@/stores/authStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { ApiError, setAuthHandlers } from '@/api/client';
import AuthPage from '@/pages/auth/AuthPage.vue';
import OnboardingPage from '@/pages/onboarding/OnboardingPage.vue';
import WorkspaceHomePage from '@/pages/workspace/WorkspaceHomePage.vue';
import WorkspaceSwitchPage from '@/pages/workspace/WorkspaceSwitchPage.vue';
import WorkspaceSettingsPage from '@/pages/workspace/WorkspaceSettingsPage.vue';
import BoardPage from '@/pages/board/BoardPage.vue';
import CycleSprintPage from '@/pages/cycle/CycleSprintPage.vue';
import TelemetryPage from '@/pages/telemetry/TelemetryPage.vue';
import UserProfilePage from '@/pages/profile/UserProfilePage.vue';
import LandingPage from '@/pages/landing/LandingPage.vue';
import NotFoundPage from '@/pages/error/NotFoundPage.vue';

export const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'Landing',
    component: LandingPage,
    meta: { guestOnly: true, requiresAuth: false, title: 'Traceline — Issue Tracking at the Speed of Thought' },
  },
  {
    path: '/auth',
    name: 'Auth',
    component: AuthPage,
    meta: { guestOnly: true, requiresAuth: false, title: 'Traceline — Authentication' },
  },
  {
    path: '/login',
    redirect: '/auth?mode=login',
  },
  {
    path: '/register',
    redirect: '/auth?mode=register',
  },
  {
    path: '/onboarding',
    name: 'Onboarding',
    component: OnboardingPage,
    meta: { requiresAuth: true, title: 'Traceline — Onboarding' },
  },
  {
    path: '/w/:slug',
    name: 'WorkspaceHome',
    component: WorkspaceHomePage,
    meta: { requiresAuth: true, title: 'Traceline — Workspace' },
  },
  {
    path: '/w/:slug/projects/:projectId',
    name: 'ProjectBoard',
    component: BoardPage,
    meta: { requiresAuth: true, title: 'Traceline — Kanban Board' },
  },
  {
    path: '/workspaces',
    name: 'WorkspaceSwitch',
    component: WorkspaceSwitchPage,
    meta: { requiresAuth: true, title: 'Traceline — Workspaces' },
  },
  {
    path: '/workspaces/settings',
    name: 'WorkspaceSettings',
    component: WorkspaceSettingsPage,
    meta: { requiresAuth: true, title: 'Traceline — Workspace Settings' },
  },
  {
    path: '/workspaces/:slug/settings',
    name: 'WorkspaceSettingsBySlug',
    component: WorkspaceSettingsPage,
    meta: { requiresAuth: true, title: 'Traceline — Workspace Settings' },
  },
  {
    path: '/board',
    name: 'Board',
    component: BoardPage,
    meta: { requiresAuth: true, title: 'Traceline — Kanban Board' },
  },
  {
    path: '/workspaces/:slug/board',
    name: 'BoardBySlug',
    component: BoardPage,
    meta: { requiresAuth: true, title: 'Traceline — Kanban Board' },
  },
  {
    path: '/cycles',
    name: 'Cycles',
    component: CycleSprintPage,
    meta: { requiresAuth: true, title: 'Traceline — Cycle Sprint View' },
  },
  {
    path: '/workspaces/:slug/cycles',
    name: 'CyclesBySlug',
    component: CycleSprintPage,
    meta: { requiresAuth: true, title: 'Traceline — Cycle Sprint View' },
  },
  {
    path: '/telemetry',
    name: 'Telemetry',
    component: TelemetryPage,
    meta: { requiresAuth: true, title: 'Traceline — Telemetry Dashboard' },
  },
  {
    path: '/workspaces/:slug/telemetry',
    name: 'TelemetryBySlug',
    component: TelemetryPage,
    meta: { requiresAuth: true, title: 'Traceline — Telemetry Dashboard' },
  },
  {
    path: '/profile',
    name: 'UserProfile',
    component: UserProfilePage,
    meta: { requiresAuth: true, title: 'Traceline — User Profile' },
  },
  ...(import.meta.env.DEV
    ? [
        {
          path: '/test/spinner',
          name: 'LoadingSpinnerTest',
          component: () => import('@/components/LoadingSpinner.test.vue'),
          meta: { requiresAuth: true, title: 'Traceline — LoadingSpinner Showcase & Test' },
        },
      ]
    : []),
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: NotFoundPage,
    meta: { requiresAuth: false, title: 'Traceline — Page Not Found' },
  },
];

export const router = createRouter({
  history: createWebHistory(),
  routes,
});

setAuthHandlers({
  refreshSession: async (options?: { forceRefresh?: boolean }) => {
    try {
      return await useAuthStore().refreshSession(options);
    } catch {
      return false;
    }
  },
  onUnauthorized: () => {
    try {
      useAuthStore().clearSession();
    } catch {
      // Auth store accessed before Pinia was active
    }
    const currentRoute = router.currentRoute.value;
    if (currentRoute.meta?.requiresAuth !== false) {
      router.replace('/auth');
    }
  },
});

router.beforeEach(async (to) => {
  if (to.meta?.title && typeof to.meta.title === 'string') {
    document.title = to.meta.title;
  }

  let authStore: ReturnType<typeof useAuthStore> | null = null;
  let isAuthenticated = false;
  const isOAuthCallback = to.path === '/auth' && to.query?.oauth_success === 'true';

  try {
    authStore = useAuthStore();
    if (isOAuthCallback) {
      isAuthenticated = authStore.isAuthenticated && authStore.isSessionVerified;
    } else {
      isAuthenticated = await authStore.ensureAuthenticated();
    }
  } catch {
    // Fail closed if auth verification cannot execute
    isAuthenticated = false;
  }

  const isGuestOnly = to.meta?.guestOnly === true;
  const requiresAuth = to.meta?.requiresAuth !== false && !isGuestOnly;

  // Protect all application routes from unauthorized users; preserve route on transient verification failure
  if (requiresAuth && !isAuthenticated && !authStore?.isAuthenticated) {
    return { path: '/auth' };
  }

  // Redirect already signed-in users away from landing page (/) and auth pages to /board
  if (isGuestOnly && isAuthenticated) {
    return { path: '/board' };
  }

  // Check workspaces for authenticated users
  if (isAuthenticated && requiresAuth) {
    try {
      const workspaceStore = useWorkspaceStore();
      if (workspaceStore.workspaces.length === 0 && !workspaceStore.isLoading) {
        await workspaceStore.fetchWorkspaces();
      }

      // If user has 0 workspaces and hasn't skipped onboarding, redirect to /onboarding
      if (
        workspaceStore.workspaces.length === 0 &&
        !workspaceStore.onboardingSkipped &&
        to.path !== '/onboarding'
      ) {
        return { path: '/onboarding' };
      }

      // If user has workspaces and tries to visit /onboarding, redirect to first workspace
      if (workspaceStore.workspaces.length > 0 && to.path === '/onboarding') {
        const targetSlug = workspaceStore.activeSlug || workspaceStore.workspaces[0].slug;
        return { path: `/w/${targetSlug}` };
      }
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 401) {
        if (authStore?.isAuthenticated) {
          const refreshed = await authStore.refreshSession();
          if (refreshed) {
            try {
              const workspaceStore = useWorkspaceStore();
              await workspaceStore.fetchWorkspaces();
              if (
                workspaceStore.workspaces.length === 0 &&
                !workspaceStore.onboardingSkipped &&
                to.path !== '/onboarding'
              ) {
                return { path: '/onboarding' };
              }
              if (workspaceStore.workspaces.length > 0 && to.path === '/onboarding') {
                const targetSlug = workspaceStore.activeSlug || workspaceStore.workspaces[0].slug;
                return { path: `/w/${targetSlug}` };
              }
              return true;
            } catch {
              // Continue navigation on non-auth retry error
              return true;
            }
          }
          if (authStore.isAuthenticated) {
            // Transient refresh failure (e.g. backend restarting); keep session intact
            return true;
          }
          return { path: '/auth' };
        }
        authStore?.clearSession();
        return { path: '/auth' };
      }
      // Continue navigation on non-auth network error
    }
  }

  // Synchronize workspace slug if present in route params
  if (to.params?.slug) {
    const slug = Array.isArray(to.params.slug) ? to.params.slug[0] : to.params.slug;
    if (slug) {
      try {
        const workspaceStore = useWorkspaceStore();
        workspaceStore.switchWorkspaceBySlug(slug);
      } catch {
        // Workspace store accessed before Pinia was active
      }
    }
  }

  return true;
});

export default router;
