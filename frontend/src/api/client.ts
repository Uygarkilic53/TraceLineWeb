/**
 * Traceline API Base HTTP Client
 */

import type { StandardErrorEnvelope } from '@/types/schema';

type RefreshSessionHandler = () => Promise<boolean>;
type UnauthorizedHandler = () => void;

let refreshSessionHandler: RefreshSessionHandler | null = null;
let unauthorizedHandler: UnauthorizedHandler | null = null;

export function setAuthHandlers(handlers: {
  refreshSession?: RefreshSessionHandler;
  onUnauthorized?: UnauthorizedHandler;
}): void {
  if (handlers.refreshSession) {
    refreshSessionHandler = handlers.refreshSession;
  }
  if (handlers.onUnauthorized) {
    unauthorizedHandler = handlers.onUnauthorized;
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
    let refreshed = false;
    if (refreshSessionHandler) {
      try {
        refreshed = await refreshSessionHandler();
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
    }

    if (res.status === 401) {
      unauthorizedHandler?.();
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
