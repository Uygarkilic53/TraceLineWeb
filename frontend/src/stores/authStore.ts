/**
 * Traceline Auth Store (Pinia)
 * Implements Argon2id + JWT + Refresh Token Rotation state management.
 */

import { defineStore } from 'pinia';
import { authApi } from '@/api/auth';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import type { User, LoginRequest, RegisterRequest, ResetPasswordRequest, OAuthLoginRequest } from '@/types/schema';

const initAuthInFlight = new WeakMap<object, Promise<boolean>>();
const refreshInFlight = new WeakMap<object, Promise<boolean>>();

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
      this.accessToken = accessToken;
      this.user = user;
      this.errorMessage = null;
      this.isSessionVerified = true;
      this.hasAttemptedInit = true;
      if (typeof localStorage !== 'undefined') {
        localStorage.setItem('traceline_access_token', accessToken);
        localStorage.setItem('traceline_user', JSON.stringify(user));
      }
    },

    clearSession(): void {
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

    async refreshSession(): Promise<boolean> {
      const existing = refreshInFlight.get(this);
      if (existing) {
        return existing;
      }

      const promise = (async () => {
        try {
          const res = await authApi.refreshToken();
          const token = res.accessToken || res.access_token || '';
          if (!token || !res.user) {
            this.clearSession();
            return false;
          }
          this.setSession(token, res.user);
          return true;
        } catch {
          this.clearSession();
          return false;
        } finally {
          refreshInFlight.delete(this);
        }
      })();

      refreshInFlight.set(this, promise);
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
        this.accessToken = storedToken;
        this.user = null;
        this.isSessionVerified = false;
        this.hasAttemptedInit = false;
        resetTenantStores();
      }

      if (this.isSessionVerified && !!this.accessToken) {
        return true;
      }

      if (this.hasAttemptedInit && !this.accessToken) {
        return false;
      }

      return this.initAuth();
    },

    async initAuth(): Promise<boolean> {
      const existing = initAuthInFlight.get(this);
      if (existing) {
        return existing;
      }

      const promise = (async () => {
        this.isLoading = true;
        try {
          if (this.accessToken) {
            try {
              const { user } = await authApi.getMe(this.accessToken);
              this.user = user;
              this.isSessionVerified = true;
              this.hasAttemptedInit = true;
              if (typeof localStorage !== 'undefined') {
                localStorage.setItem('traceline_user', JSON.stringify(user));
              }
              return true;
            } catch {
              // Access token expired or invalid, attempt refresh token rotation below
            }
          }

          return await this.refreshSession();
        } finally {
          this.hasAttemptedInit = true;
          this.isLoading = false;
          initAuthInFlight.delete(this);
        }
      })();

      initAuthInFlight.set(this, promise);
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
  },
});
