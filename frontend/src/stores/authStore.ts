/**
 * Traceline Auth Store (Pinia)
 * Implements Argon2id + JWT + Refresh Token Rotation state management.
 */

import { defineStore } from 'pinia';
import { authApi } from '@/api/auth';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import { isJwtExpiringSoon, parseJwtExpiryMs, parseJwtSubject } from '@/utils/jwt';
import type {
  User,
  LoginRequest,
  RegisterRequest,
  ResetPasswordRequest,
  OAuthLoginRequest,
  UpdateProfileRequest,
  ChangePasswordRequest,
  DeleteAccountRequest,
} from '@/types/schema';

function normalizeUserFields(user: User): User {
  const fullName = user.fullName || user.full_name || '';
  const roleTitle = user.roleTitle ?? user.role_title ?? '';
  const timezone = user.timezone || 'UTC';
  const hasPassword = user.hasPassword ?? user.has_password;
  const avatarUrl = user.avatarUrl ?? user.avatar_url ?? null;
  return {
    ...user,
    fullName,
    full_name: fullName,
    roleTitle,
    role_title: roleTitle,
    timezone,
    ...(hasPassword !== undefined ? { hasPassword, has_password: hasPassword } : {}),
    avatarUrl,
    avatar_url: avatarUrl,
  };
}

interface AuthStoreRuntimeState {
  initAuthInFlight: WeakMap<object, Promise<boolean>>;
  refreshInFlight: WeakMap<object, Promise<boolean>>;
  proactiveRefreshTimers: WeakMap<object, ReturnType<typeof globalThis.setTimeout>>;
  lastRefreshTransient: WeakMap<object, boolean>;
}

const AUTH_STORE_RUNTIME_KEY = '__tracelineAuthStoreRuntime__';

function getAuthStoreRuntime(): AuthStoreRuntimeState {
  const g = globalThis as typeof globalThis & {
    [AUTH_STORE_RUNTIME_KEY]?: AuthStoreRuntimeState;
  };
  if (!g[AUTH_STORE_RUNTIME_KEY]) {
    g[AUTH_STORE_RUNTIME_KEY] = {
      initAuthInFlight: new WeakMap<object, Promise<boolean>>(),
      refreshInFlight: new WeakMap<object, Promise<boolean>>(),
      proactiveRefreshTimers: new WeakMap<object, ReturnType<typeof globalThis.setTimeout>>(),
      lastRefreshTransient: new WeakMap<object, boolean>(),
    };
  }
  return g[AUTH_STORE_RUNTIME_KEY];
}

const REFRESH_BUFFER_MS = 60_000;
const MIN_PROACTIVE_DELAY_MS = 10_000;
const TRANSIENT_RETRY_DELAY_MS = 15_000;
const MAX_TIMEOUT_MS = 2_147_483_647;

function readStoredUser(): User | null {
  const storedUser = typeof localStorage !== 'undefined' ? localStorage.getItem('traceline_user') : null;
  if (!storedUser) return null;
  try {
    return JSON.parse(storedUser) as User;
  } catch {
    return null;
  }
}

function isTransientRefreshError(err: unknown): boolean {
  if (err && typeof err === 'object' && 'name' in err && (err as { name?: unknown }).name === 'AuthApiError') {
    const status = (err as { status?: unknown }).status;
    if (typeof status === 'number') {
      return status === 0 || status === 429 || status >= 500;
    }
  }
  if (err instanceof TypeError) {
    return /failed to fetch|fetch failed|network|load failed/i.test(err.message);
  }
  if (err instanceof Error && (err.name === 'AbortError' || err.name === 'TimeoutError')) {
    return true;
  }
  return false;
}

async function withCrossTabRefreshLock(fn: () => Promise<boolean>): Promise<boolean> {
  if (
    typeof navigator !== 'undefined' &&
    'locks' in navigator &&
    navigator.locks &&
    typeof navigator.locks.request === 'function'
  ) {
    return navigator.locks.request('traceline_auth_refresh', fn);
  }
  return fn();
}

function clearProactiveRefreshTimer(store: object): void {
  const { proactiveRefreshTimers } = getAuthStoreRuntime();
  const timer = proactiveRefreshTimers.get(store);
  if (timer !== undefined) {
    globalThis.clearTimeout(timer);
    proactiveRefreshTimers.delete(store);
  }
}

function scheduleProactiveRefreshDelay(
  store: { refreshSession: () => Promise<boolean>; isAuthenticated: boolean },
  delayMs: number
): void {
  const { proactiveRefreshTimers, lastRefreshTransient } = getAuthStoreRuntime();
  clearProactiveRefreshTimer(store);
  const timer = globalThis.setTimeout(async () => {
    proactiveRefreshTimers.delete(store);
    if (!store.isAuthenticated) {
      return;
    }
    const ok = await store.refreshSession();
    if (!ok && store.isAuthenticated && lastRefreshTransient.get(store) && !proactiveRefreshTimers.has(store)) {
      scheduleProactiveRefreshDelay(store, TRANSIENT_RETRY_DELAY_MS);
    }
  }, delayMs);
  proactiveRefreshTimers.set(store, timer);
}

function scheduleProactiveRefresh(
  store: { refreshSession: () => Promise<boolean>; isAuthenticated: boolean },
  accessToken: string
): void {
  clearProactiveRefreshTimer(store);
  const expMs = parseJwtExpiryMs(accessToken);
  if (expMs === null) {
    return;
  }
  const remainingMs = expMs - Date.now();
  if (remainingMs <= 0) {
    return;
  }
  const delayMs =
    remainingMs <= REFRESH_BUFFER_MS
      ? Math.max(1_000, remainingMs - 5_000)
      : Math.min(
          MAX_TIMEOUT_MS,
          Math.max(MIN_PROACTIVE_DELAY_MS, remainingMs - REFRESH_BUFFER_MS)
        );
  scheduleProactiveRefreshDelay(store, delayMs);
}

function resetTenantStores(): void {
  try {
    useWorkspaceStore().$reset();
  } catch {
    // Workspace store accessed before Pinia was active
  }
  try {
    useBoardStore().$reset();
  } catch {
    // Board store accessed before Pinia was active
  }
}

export interface AuthState {
  user: User | null;
  accessToken: string | null;
  isLoading: boolean;
  isSessionVerified: boolean;
  hasAttemptedInit: boolean;
  errorMessage: string | null;
  configuredProviders: {
    google: boolean;
    github: boolean;
  };
}

export const useAuthStore = defineStore('auth', {
  state: (): AuthState => {
    let initialUser: User | null = null;
    const storedUser = typeof localStorage !== 'undefined' ? localStorage.getItem('traceline_user') : null;
    if (storedUser) {
      try {
        initialUser = JSON.parse(storedUser);
      } catch {
        // invalid JSON in storage
      }
    }

    return {
      user: initialUser,
      accessToken: typeof localStorage !== 'undefined' ? localStorage.getItem('traceline_access_token') || null : null,
      isLoading: false,
      isSessionVerified: false,
      hasAttemptedInit: false,
      errorMessage: null,
      configuredProviders: {
        google: false,
        github: false,
      },
    };
  },

  getters: {
    isAuthenticated(): boolean {
      return !!this.accessToken && !!this.user;
    },

    userInitials(): string {
      const name = this.user?.fullName || this.user?.full_name || '';
      if (!name) return 'TL';
      const parts = name.trim().split(/\s+/);
      if (parts.length === 1) return parts[0].substring(0, 2).toUpperCase();
      return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
    },

    displayName(): string {
      return this.user?.fullName || this.user?.full_name || 'Anonymous User';
    },

    userEmail(): string {
      return this.user?.email || '';
    },

    userAvatar(): string | null {
      return this.user?.avatarUrl || this.user?.avatar_url || null;
    },
  },

  actions: {
    clearError(): void {
      this.errorMessage = null;
    },

    setSession(accessToken: string, user: User): void {
      if (!accessToken || !user) {
        this.clearSession();
        return;
      }
      if (this.user && this.user.id !== user.id) {
        resetTenantStores();
      }
      const runtime = getAuthStoreRuntime();
      runtime.lastRefreshTransient.set(this, false);
      const normalized = normalizeUserFields(user);
      this.accessToken = accessToken;
      this.user = normalized;
      this.errorMessage = null;
      this.isSessionVerified = true;
      this.hasAttemptedInit = true;
      if (typeof localStorage !== 'undefined') {
        localStorage.setItem('traceline_user', JSON.stringify(normalized));
        localStorage.setItem('traceline_access_token', accessToken);
      }
      scheduleProactiveRefresh(this, accessToken);
    },

    clearSession(): void {
      const runtime = getAuthStoreRuntime();
      runtime.lastRefreshTransient.set(this, false);
      clearProactiveRefreshTimer(this);
      this.user = null;
      this.accessToken = null;
      this.errorMessage = null;
      this.isSessionVerified = false;
      this.hasAttemptedInit = true;
      if (typeof localStorage !== 'undefined') {
        localStorage.removeItem('traceline_access_token');
        localStorage.removeItem('traceline_user');
        localStorage.removeItem('traceline_onboarding_skipped');
      }
      resetTenantStores();
    },

    async fetchConfiguredProviders(): Promise<void> {
      try {
        const providers = await authApi.getProviders();
        this.configuredProviders = providers;
      } catch {
        // Keep default unconfigured state
      }
    },

    async refreshSession(options?: { forceRefresh?: boolean }): Promise<boolean> {
      const runtime = getAuthStoreRuntime();
      const existing = runtime.refreshInFlight.get(this);
      if (existing) {
        return existing;
      }

      runtime.lastRefreshTransient.set(this, false);
      const tokenBeforeRefresh =
        this.accessToken ||
        (typeof localStorage !== 'undefined' ? localStorage.getItem('traceline_access_token') : null);

      const promise = (async () => {
        try {
          return await withCrossTabRefreshLock(async () => {
            if (!options?.forceRefresh) {
              const latestStoredToken =
                typeof localStorage !== 'undefined' ? localStorage.getItem('traceline_access_token') : null;
              const adoptedFromOtherTab =
                !!latestStoredToken &&
                latestStoredToken !== tokenBeforeRefresh &&
                !isJwtExpiringSoon(latestStoredToken, 10_000);
              if (adoptedFromOtherTab) {
                const latestStoredUser = readStoredUser();
                if (latestStoredUser) {
                  this.setSession(latestStoredToken, latestStoredUser);
                  return true;
                }
              }
            }

            const res = await authApi.refreshToken();
            const token = res.accessToken || res.access_token || '';
            if (!token || !res.user) {
              this.clearSession();
              return false;
            }
            this.setSession(token, res.user);
            return true;
          });
        } catch (err: unknown) {
          if (isTransientRefreshError(err)) {
            runtime.lastRefreshTransient.set(this, true);
            if (this.isAuthenticated) {
              scheduleProactiveRefreshDelay(this, TRANSIENT_RETRY_DELAY_MS);
            }
            return false;
          }
          this.clearSession();
          return false;
        } finally {
          runtime.refreshInFlight.delete(this);
        }
      })();

      runtime.refreshInFlight.set(this, promise);
      return promise;
    },

    async ensureAuthenticated(): Promise<boolean> {
      const storedToken =
        typeof localStorage !== 'undefined'
          ? localStorage.getItem('traceline_access_token')
          : null;

      if (!storedToken && (this.isSessionVerified || this.accessToken)) {
        this.clearSession();
        return false;
      }

      if (storedToken && storedToken !== this.accessToken) {
        const tokenSubject = parseJwtSubject(storedToken);
        const isSameUser =
          !!this.user &&
          tokenSubject !== null &&
          tokenSubject === this.user.id;

        if (isSameUser && this.user) {
          this.accessToken = storedToken;
          const storedUser = readStoredUser();
          if (storedUser && storedUser.id === this.user.id) {
            this.user = storedUser;
          }
          if (this.isSessionVerified && !isJwtExpiringSoon(storedToken, 5_000)) {
            scheduleProactiveRefresh(this, storedToken);
            return true;
          }
          this.isSessionVerified = false;
          this.hasAttemptedInit = false;
        } else {
          const hadSession = this.isSessionVerified || this.user !== null;
          const storedUser = readStoredUser();
          this.accessToken = storedToken;
          this.user =
            tokenSubject !== null && storedUser && storedUser.id === tokenSubject
              ? storedUser
              : null;
          this.isSessionVerified = false;
          this.hasAttemptedInit = false;
          if (hadSession) {
            resetTenantStores();
          }
        }
      }

      if (this.isSessionVerified && !!this.accessToken) {
        if (isJwtExpiringSoon(this.accessToken, 5_000)) {
          return this.refreshSession();
        }
        return true;
      }

      if (this.hasAttemptedInit && !this.accessToken) {
        return false;
      }

      return this.initAuth();
    },

    async initAuth(): Promise<boolean> {
      const runtime = getAuthStoreRuntime();
      const existing = runtime.initAuthInFlight.get(this);
      if (existing) {
        return existing;
      }

      const promise = (async () => {
        this.isLoading = true;
        let transientFailure = false;
        try {
          if (this.accessToken && !isJwtExpiringSoon(this.accessToken, 5_000)) {
            try {
              const { user } = await authApi.getMe(this.accessToken);
              this.user = user;
              this.isSessionVerified = true;
              this.hasAttemptedInit = true;
              if (typeof localStorage !== 'undefined') {
                localStorage.setItem('traceline_user', JSON.stringify(user));
              }
              scheduleProactiveRefresh(this, this.accessToken);
              return true;
            } catch {
              // Access token expired or invalid, attempt refresh token rotation below
            }
          }

          const refreshed = await this.refreshSession();
          if (!refreshed && runtime.lastRefreshTransient.get(this)) {
            transientFailure = true;
          }
          return refreshed;
        } finally {
          if (!transientFailure) {
            this.hasAttemptedInit = true;
          }
          this.isLoading = false;
          runtime.initAuthInFlight.delete(this);
        }
      })();

      runtime.initAuthInFlight.set(this, promise);
      return promise;
    },

    async login(req: LoginRequest): Promise<void> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.login(req);
        const token = res.accessToken || res.access_token || '';
        if (!token || !res.user) {
          throw new Error('Authentication response missing access token or user profile.');
        }
        this.setSession(token, res.user);
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Invalid login credentials';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async register(req: RegisterRequest): Promise<void> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.register(req);
        const token = res.accessToken || res.access_token || '';
        if (!token || !res.user) {
          throw new Error('Registration response missing access token or user profile.');
        }
        this.setSession(token, res.user);
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Registration failed';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async oauthLogin(req: OAuthLoginRequest): Promise<void> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.oauthLogin(req);
        const token = res.accessToken || res.access_token || '';
        if (!token || !res.user) {
          throw new Error('OAuth response missing access token or user profile.');
        }
        this.setSession(token, res.user);
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'OAuth authentication failed';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async forgotPassword(email: string): Promise<string> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.forgotPassword({ email });
        return res.message;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to dispatch password recovery';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async resetPassword(req: ResetPasswordRequest): Promise<string> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.resetPassword(req);
        return res.message;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to reset password';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async logout(): Promise<void> {
      try {
        await authApi.logout();
      } catch {
        // Ignore API failures during logout
      } finally {
        this.clearSession();
        localStorage.removeItem('traceline_onboarding_skipped');
        try {
          useWorkspaceStore().$reset();
        } catch {
          // Workspace store accessed before Pinia was active
        }
      }
    },

    async uploadAvatar(file: File): Promise<string> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.uploadAvatar(file, this.accessToken || undefined);
        const newAvatarUrl = res.avatarUrl || res.avatar_url || res.user?.avatarUrl || res.user?.avatar_url || null;

        if (this.user) {
          if (res.user) {
            this.user = {
              ...this.user,
              ...res.user,
              fullName: res.user.fullName || res.user.full_name || this.user.fullName,
              full_name: res.user.full_name || res.user.fullName || this.user.full_name,
              avatarUrl: res.user.avatarUrl || res.user.avatar_url || newAvatarUrl,
              avatar_url: res.user.avatar_url || res.user.avatarUrl || newAvatarUrl,
            };
          } else if (newAvatarUrl) {
            this.user.avatarUrl = newAvatarUrl;
            this.user.avatar_url = newAvatarUrl;
          }
          localStorage.setItem('traceline_user', JSON.stringify(this.user));
        }
        return newAvatarUrl || '';
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to upload avatar';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async deleteAvatar(): Promise<void> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        await authApi.deleteAvatar(this.accessToken || undefined);
        if (this.user) {
          this.user.avatarUrl = null;
          this.user.avatar_url = null;
          localStorage.setItem('traceline_user', JSON.stringify(this.user));
        }
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to delete avatar';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async updateProfile(payload: UpdateProfileRequest): Promise<User> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.updateProfile(payload);
        const normalized = normalizeUserFields(res.user);
        this.user = normalized;
        if (typeof localStorage !== 'undefined') {
          localStorage.setItem('traceline_user', JSON.stringify(normalized));
        }
        return normalized;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to update profile';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async changePassword(payload: ChangePasswordRequest): Promise<string> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const res = await authApi.changePassword(payload);
        if (this.user) {
          this.user = normalizeUserFields({
            ...this.user,
            hasPassword: true,
            has_password: true,
          });
          if (typeof localStorage !== 'undefined') {
            localStorage.setItem('traceline_user', JSON.stringify(this.user));
          }
        }
        return res.message;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to update password';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async deleteAccount(payload: DeleteAccountRequest): Promise<void> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        await authApi.deleteAccount(payload);
        this.clearSession();
        localStorage.removeItem('traceline_onboarding_skipped');
        try {
          useWorkspaceStore().$reset();
        } catch {
          // Workspace store accessed before Pinia was active
        }
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to delete account';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },
  },
});
