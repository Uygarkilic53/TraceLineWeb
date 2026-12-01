/**
 * Traceline API Base HTTP Client
 */

import type { StandardErrorEnvelope } from '@/types/schema';
import { isJwtExpiringSoon } from '@/utils/jwt';

type RefreshSessionHandler = (options?: { forceRefresh?: boolean }) => Promise<boolean>;
type UnauthorizedHandler = () => void;

interface AuthHandlerRegistry {
  refreshSessionHandler: RefreshSessionHandler | null;
  unauthorizedHandler: UnauthorizedHandler | null;
}

const AUTH_HANDLER_KEY = '__tracelineAuthHandlers__';

function getAuthRegistry(): AuthHandlerRegistry {
  const g = globalThis as typeof globalThis & {
    [AUTH_HANDLER_KEY]?: AuthHandlerRegistry;
  };
  if (!g[AUTH_HANDLER_KEY]) {
    g[AUTH_HANDLER_KEY] = {
      refreshSessionHandler: null,
      unauthorizedHandler: null,
    };
  }
  return g[AUTH_HANDLER_KEY];
}

export function setAuthHandlers(handlers: {
  refreshSession?: RefreshSessionHandler;
  onUnauthorized?: UnauthorizedHandler;
}): void {
  const registry = getAuthRegistry();
  if (handlers.refreshSession) {
    registry.refreshSessionHandler = handlers.refreshSession;
  }
  if (handlers.onUnauthorized) {
    registry.unauthorizedHandler = handlers.onUnauthorized;
  }
}

export class ApiError extends Error {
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
    this.name = 'ApiError';
    this.code = code;
    this.requestId = requestId;
    this.details = details;
    this.status = status;
  }
}

function buildHeaders(
  optionHeaders: HeadersInit | undefined,
  body: BodyInit | null | undefined,
  token: string | null,
): Record<string, string> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...(optionHeaders as Record<string, string> | undefined),
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const isFormData = typeof FormData !== 'undefined' && body instanceof FormData;
  if (isFormData) {
    delete headers['Content-Type'];
  } else if (body && typeof body === 'string' && !headers['Content-Type']) {
    headers['Content-Type'] = 'application/json';
  }

  return headers;
}

export async function request<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const token = typeof localStorage !== 'undefined'
    ? localStorage.getItem('traceline_access_token')
    : null;

  const url = endpoint.startsWith('/') ? endpoint : `/${endpoint}`;

  let res = await fetch(url, {
    ...options,
    headers: buildHeaders(options.headers, options.body, token),
    credentials: 'include',
  });

  if (res.status === 401) {
    const registry = getAuthRegistry();
    let refreshed = false;
    let usedAdoptedToken = false;
    const latestToken = typeof localStorage !== 'undefined'
      ? localStorage.getItem('traceline_access_token')
      : null;

    if (latestToken && latestToken !== token && !isJwtExpiringSoon(latestToken, 10_000)) {
      refreshed = true;
      usedAdoptedToken = true;
    } else if (registry.refreshSessionHandler) {
      try {
        refreshed = await registry.refreshSessionHandler();
      } catch {
        refreshed = false;
      }
    }

    if (refreshed) {
      const freshToken = typeof localStorage !== 'undefined'
        ? localStorage.getItem('traceline_access_token')
        : null;
      res = await fetch(url, {
        ...options,
        headers: buildHeaders(options.headers, options.body, freshToken),
        credentials: 'include',
      });

      if (res.status === 401 && usedAdoptedToken && registry.refreshSessionHandler) {
        let hardRefreshed = false;
        try {
          hardRefreshed = await registry.refreshSessionHandler({ forceRefresh: true });
        } catch {
          hardRefreshed = false;
        }
        refreshed = hardRefreshed;
        if (hardRefreshed) {
          const rotatedToken = typeof localStorage !== 'undefined'
            ? localStorage.getItem('traceline_access_token')
            : null;
          res = await fetch(url, {
            ...options,
            headers: buildHeaders(options.headers, options.body, rotatedToken),
            credentials: 'include',
          });
        }
      }
    }

    if (res.status === 401) {
      const stillHasToken = typeof localStorage !== 'undefined'
        ? !!localStorage.getItem('traceline_access_token')
        : false;
      if (refreshed || !stillHasToken || !registry.refreshSessionHandler) {
        registry.unauthorizedHandler?.();
      }
    }
  }

  if (!res.ok) {
    let envelope: StandardErrorEnvelope | null = null;
    try {
      envelope = (await res.json()) as StandardErrorEnvelope;
    } catch {
      // response was not json
    }

    if (envelope?.error?.message) {
      throw new ApiError(
        envelope.error.message,
        envelope.error.code,
        envelope.error.requestId || envelope.error.request_id || res.headers.get('X-Request-ID') || '',
        envelope.error.details || {},
        res.status,
      );
    }

    throw new ApiError(
      `Request failed with HTTP status ${res.status}`,
      'HTTP_ERROR',
      res.headers.get('X-Request-ID') || '',
      {},
      res.status,
    );
  }

  if (res.status === 204) {
    return {} as T;
  }

  return (await res.json()) as T;
}
