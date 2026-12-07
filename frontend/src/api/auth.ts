/**
 * Authentication API Client
 * Interacts with Echo Auth REST endpoints: /api/v1/auth/...
 */

import { request } from './client';
import type {
  RegisterRequest,
  LoginRequest,
  ForgotPasswordRequest,
  ResetPasswordRequest,
  OAuthLoginRequest,
  AuthResponse,
  AvatarResponse,
  MessageResponse,
  StandardErrorEnvelope,
  User,
  SessionSummary,
  UpdateProfileRequest,
  ChangePasswordRequest,
  DeleteAccountRequest,
} from '@/types/schema';

export class AuthApiError extends Error {
  public code: string;
  public requestId: string;
  public details: Record<string, unknown>;
  public status: number;

  constructor(
    message: string,
    code: string = 'UNKNOWN_ERROR',
    requestId: string = '',
    details: Record<string, unknown> = {},
    status: number = 500,
  ) {
    super(message);
    this.name = 'AuthApiError';
    this.code = code;
    this.requestId = requestId;
    this.details = details;
    this.status = status;
  }
}

export class AuthApiClient {
  private baseURL: string;

  constructor(baseURL: string = '/api/v1/auth') {
    this.baseURL = baseURL.replace(/\/$/, '');
  }

  public setBaseURL(url: string): void {
    this.baseURL = url.replace(/\/$/, '');
  }

  public async register(req: RegisterRequest): Promise<AuthResponse> {
    const payload = {
      email: req.email,
      password: req.password,
      full_name: req.fullName || req.full_name || '',
      remember_me: req.rememberMe ?? req.remember_me ?? true,
    };
    const res = await this.post<AuthResponse>('/register', payload);
    return {
      accessToken: res.accessToken || res.access_token || '',
      access_token: res.access_token || res.accessToken || '',
      user: {
        ...res.user,
        fullName: res.user.fullName || res.user.full_name || '',
        full_name: res.user.full_name || res.user.fullName || '',
      },
    };
  }

  public async login(req: LoginRequest): Promise<AuthResponse> {
    const payload = {
      email: req.email,
      password: req.password,
      remember_me: req.rememberMe ?? req.remember_me ?? true,
    };
    const res = await this.post<AuthResponse>('/login', payload);
    return {
      accessToken: res.accessToken || res.access_token || '',
      access_token: res.access_token || res.accessToken || '',
      user: {
        ...res.user,
        fullName: res.user.fullName || res.user.full_name || '',
        full_name: res.user.full_name || res.user.fullName || '',
      },
    };
  }

  public async forgotPassword(req: ForgotPasswordRequest): Promise<MessageResponse> {
    return this.post<MessageResponse>('/forgot-password', req);
  }

  public async resetPassword(req: ResetPasswordRequest): Promise<MessageResponse> {
    const payload = {
      token: req.token,
      new_password: req.newPassword || req.new_password || '',
    };
    return this.post<MessageResponse>('/reset-password', payload);
  }

  public async refreshToken(): Promise<AuthResponse> {
    const res = await this.post<AuthResponse>('/refresh', {});
    return {
      accessToken: res.accessToken || res.access_token || '',
      access_token: res.access_token || res.accessToken || '',
      user: {
        ...res.user,
        fullName: res.user.fullName || res.user.full_name || '',
        full_name: res.user.full_name || res.user.fullName || '',
      },
    };
  }

  public async logout(): Promise<MessageResponse> {
    return this.post<MessageResponse>('/logout', {});
  }

  public async getMe(accessToken: string): Promise<{ user: User }> {
    const res = await fetch(`${this.baseURL}/me`, {
      method: 'GET',
      headers: {
        Authorization: `Bearer ${accessToken}`,
        Accept: 'application/json',
      },
      credentials: 'include',
    });

    if (!res.ok) {
      await this.throwParsedError(res);
    }

    const data = (await res.json()) as { user: User };
    return {
      user: {
        ...data.user,
        fullName: data.user.fullName || data.user.full_name || '',
        full_name: data.user.full_name || data.user.fullName || '',
      },
    };
  }

  public async oauthLogin(req: OAuthLoginRequest): Promise<AuthResponse> {
    const payload = {
      code: req.code,
      email: req.email,
      full_name: req.fullName || req.full_name,
      avatar_url: req.avatarUrl || req.avatar_url,
    };
    const res = await this.post<AuthResponse>(`/oauth/${req.provider}`, payload);
    return {
      accessToken: res.accessToken || res.access_token || '',
      access_token: res.access_token || res.accessToken || '',
      user: {
        ...res.user,
        fullName: res.user.fullName || res.user.full_name || '',
        full_name: res.user.full_name || res.user.fullName || '',
      },
    };
  }

  public async getProviders(): Promise<{ google: boolean; github: boolean }> {
    return this.get<{ google: boolean; github: boolean }>('/providers');
  }

  public async uploadAvatar(file: File, accessToken?: string): Promise<AvatarResponse> {
    const formData = new FormData();
    formData.append('avatar', file);

    const headers: Record<string, string> = {};
    if (accessToken) {
      headers['Authorization'] = `Bearer ${accessToken}`;
    }

    return request<AvatarResponse>(`${this.baseURL}/avatar`, {
      method: 'POST',
      headers,
      body: formData,
    });
  }

  public async deleteAvatar(accessToken?: string): Promise<MessageResponse> {
    const headers: Record<string, string> = {};
    if (accessToken) {
      headers['Authorization'] = `Bearer ${accessToken}`;
    }

    return request<MessageResponse>(`${this.baseURL}/avatar`, {
      method: 'DELETE',
      headers,
    });
  }

  public async updateProfile(payload: UpdateProfileRequest): Promise<{ user: User }> {
    return request<{ user: User }>(`${this.baseURL}/me`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  }

  public async changePassword(payload: ChangePasswordRequest): Promise<MessageResponse> {
    return request<MessageResponse>(`${this.baseURL}/change-password`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  public async listSessions(): Promise<SessionSummary[]> {
    const res = await request<{ sessions: SessionSummary[] }>(`${this.baseURL}/sessions`, {
      method: 'GET',
    });
    return res.sessions || [];
  }

  public async revokeSession(sessionId: string): Promise<MessageResponse> {
    return request<MessageResponse>(`${this.baseURL}/sessions/${encodeURIComponent(sessionId)}`, {
      method: 'DELETE',
    });
  }

  public async revokeOtherSessions(): Promise<MessageResponse> {
    return request<MessageResponse>(`${this.baseURL}/sessions`, {
      method: 'DELETE',
    });
  }

  public async deleteAccount(payload: DeleteAccountRequest): Promise<MessageResponse> {
    return request<MessageResponse>(`${this.baseURL}/me`, {
      method: 'DELETE',
      body: JSON.stringify(payload),
    });
  }

  private async get<T>(endpoint: string): Promise<T> {
    const res = await fetch(`${this.baseURL}${endpoint}`, {
      method: 'GET',
      headers: {
        Accept: 'application/json',
      },
      credentials: 'include',
    });

    if (!res.ok) {
      await this.throwParsedError(res);
    }

    return (await res.json()) as T;
  }

  private async post<T>(endpoint: string, body: unknown): Promise<T> {
    const res = await fetch(`${this.baseURL}${endpoint}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      credentials: 'include', // Includes HttpOnly refresh_token cookie
      body: JSON.stringify(body),
    });

    if (!res.ok) {
      await this.throwParsedError(res);
    }

    return (await res.json()) as T;
  }

  private async throwParsedError(res: Response): Promise<never> {
    let envelope: StandardErrorEnvelope | null = null;
    try {
      envelope = (await res.json()) as StandardErrorEnvelope;
    } catch {
      // response was not JSON
    }

    if (envelope?.error?.message) {
      throw new AuthApiError(
        envelope.error.message,
        envelope.error.code,
        envelope.error.requestId || envelope.error.request_id || res.headers.get('X-Request-ID') || '',
        envelope.error.details || {},
        res.status,
      );
    }

    throw new AuthApiError(
      `Request failed with HTTP status ${res.status}`,
      'HTTP_ERROR',
      res.headers.get('X-Request-ID') || '',
      {},
      res.status,
    );
  }
}

export const authApi = new AuthApiClient();
