/**
 * Apple ID Token 校验（「Sign in with Apple」网页端返回的 id_token）。
 *
 * 流程与 Google 一致：拉取 Apple JWKS（缓存）→ 按 kid 找公钥 → Web Crypto 验 RS256 →
 * 校验 iss (https://appleid.apple.com) / aud / exp / nbf。
 * 说明：Apple 仅在首次授权时通过前端 `user` 字段返回姓名，id_token 本身不含 name。
 */

import { b64urlDecode, b64urlDecodeString } from './crypto.ts';
import type { JwksCache } from './google.ts';

export interface AppleIdentity {
  sub: string;
  email: string | null;
  emailVerified: boolean;
}

export interface AppleVerifierDeps {
  fetchFn?: typeof fetch;
  now?: () => number;
  /** 测试可注入自有 JWKS 地址；默认使用 Apple 官方证书端点。 */
  jwksUrl?: string;
}

interface JwksResponse {
  keys?: Array<JsonWebKey & { kid?: string; alg?: string; use?: string }>;
}

export const APPLE_ISSUER = 'https://appleid.apple.com';
const DEFAULT_APPLE_JWKS_URL = 'https://appleid.apple.com/auth/keys';
const APPLE_JWKS_TTL_MS = 60 * 60 * 1000;
const APPLE_JWKS_MIN_REFRESH_MS = 30 * 1000;

async function loadAppleJwks(
  cacheRef: { current: JwksCache | null },
  fetchFn: typeof fetch,
  nowMs: number,
  jwksUrl: string,
  forceRefresh: boolean,
): Promise<JwksCache> {
  if (!forceRefresh && cacheRef.current && cacheRef.current.expiresAt > nowMs) return cacheRef.current;
  if (forceRefresh && cacheRef.current && nowMs - cacheRef.current.expiresAt < APPLE_JWKS_MIN_REFRESH_MS) {
    return cacheRef.current;
  }
  const res = await fetchFn(jwksUrl, { headers: { Accept: 'application/json' } });
  if (!res.ok) throw new Error(`apple jwks http ${res.status}`);
  const data = (await res.json()) as JwksResponse;
  const keys = new Map<string, JsonWebKey>();
  for (const key of data.keys || []) {
    if (key.kid) keys.set(key.kid, key);
  }
  const cache: JwksCache = { keys, expiresAt: nowMs + APPLE_JWKS_TTL_MS };
  cacheRef.current = cache;
  return cache;
}

export async function verifyAppleIdToken(
  idToken: string,
  clientId: string,
  deps: AppleVerifierDeps = {},
  cacheRef: { current: JwksCache | null } = { current: null },
): Promise<AppleIdentity> {
  if (!clientId) throw new Error('apple client id not configured');
  const parts = idToken.split('.');
  if (parts.length !== 3) throw new Error('malformed apple token');
  const [headerPart, payloadPart, sigPart] = parts;
  let header: { alg?: string; kid?: string };
  let payload: Record<string, unknown>;
  try {
    header = JSON.parse(b64urlDecodeString(headerPart)) as { alg?: string; kid?: string };
    payload = JSON.parse(b64urlDecodeString(payloadPart)) as Record<string, unknown>;
  } catch {
    throw new Error('malformed apple token');
  }
  if (header.alg !== 'RS256' || !header.kid) throw new Error('unsupported apple token alg');

  const fetchFn = deps.fetchFn ?? fetch;
  const nowMs = (deps.now ?? Date.now)();
  const jwksUrl = deps.jwksUrl ?? DEFAULT_APPLE_JWKS_URL;

  let jwk = (await loadAppleJwks(cacheRef, fetchFn, nowMs, jwksUrl, false)).keys.get(header.kid);
  if (!jwk) {
    jwk = (await loadAppleJwks(cacheRef, fetchFn, nowMs, jwksUrl, true)).keys.get(header.kid);
  }
  if (!jwk) throw new Error('unknown apple signing key');

  const cryptoKey = await crypto.subtle.importKey(
    'jwk',
    { ...jwk, alg: 'RS256', ext: true },
    { name: 'RSASSA-PKCS1-v1_5', hash: 'SHA-256' },
    false,
    ['verify'],
  );
  const verified = await crypto.subtle.verify(
    'RSASSA-PKCS1-v1_5',
    cryptoKey,
    b64urlDecode(sigPart) as unknown as ArrayBuffer,
    new TextEncoder().encode(`${headerPart}.${payloadPart}`),
  );
  if (!verified) throw new Error('invalid apple token signature');

  const nowSec = Math.floor(nowMs / 1000);
  if (payload.iss !== APPLE_ISSUER) throw new Error('invalid apple token issuer');
  const aud = payload.aud;
  const audOk = aud === clientId || (Array.isArray(aud) && aud.includes(clientId));
  if (!audOk) throw new Error('invalid apple token audience');
  if (typeof payload.exp !== 'number' || payload.exp < nowSec - 30) throw new Error('apple token expired');
  if (typeof payload.nbf === 'number' && payload.nbf > nowSec + 30) throw new Error('apple token not yet valid');

  const sub = payload.sub;
  if (typeof sub !== 'string' || !sub) throw new Error('apple token missing subject');
  const rawEmail = typeof payload.email === 'string' && payload.email ? payload.email.toLowerCase() : null;
  const emailVerified = payload.email_verified === true || payload.email_verified === 'true';
  // 隐藏邮箱（private relay）同样由 Apple 验证，可作为账号邮箱使用
  return { sub, email: rawEmail, emailVerified };
}
