/**
 * Lightweight client-side JWT payload helpers (expiry & subject inspection without signature verification).
 */

export function parseJwtPayload(token: string): { exp?: unknown; sub?: unknown } | null {
  const parts = token.split('.');
  if (parts.length !== 3 || !parts[1]) {
    return null;
  }
  try {
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
    const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '=');
    const json =
      typeof atob === 'function'
        ? atob(padded)
        : Buffer.from(padded, 'base64').toString('utf8');
    return JSON.parse(json) as { exp?: unknown; sub?: unknown };
  } catch {
    return null;
  }
}

export function parseJwtExpiryMs(token: string): number | null {
  const payload = parseJwtPayload(token);
  if (payload && typeof payload.exp === 'number' && Number.isFinite(payload.exp)) {
    return payload.exp * 1000;
  }
  return null;
}

export function parseJwtSubject(token: string): string | null {
  const payload = parseJwtPayload(token);
  if (payload && typeof payload.sub === 'string' && payload.sub.length > 0) {
    return payload.sub;
  }
  return null;
}

export function isJwtExpiringSoon(token: string, bufferMs: number = 5_000): boolean {
  const expMs = parseJwtExpiryMs(token);
  if (expMs === null) {
    return false;
  }
  return Date.now() >= expMs - bufferMs;
}
