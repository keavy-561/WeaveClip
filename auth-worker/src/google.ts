/**
 * Google ID Token 校验（GIS「Sign in with Google」返回的 credential）。
 *
 * 流程：拉取 Google JWKS（带 in-memory 缓存）→ 按 kid 找公钥 → 用 Web Crypto
 * 验 RS256 签名 → 校验 iss / aud / exp / nbf / email_verified。
 * 不依赖 google-auth-library，可在 Workers 中直接运行。
 */

import { b64urlDecode, b64urlDecodeString } from './crypto.ts';

export interface GoogleIdentity {
  sub: string;
  email: string;
  name: string;
  emailVerified: boolean;
  picture: string | null;
}

export interface GoogleVerifierDeps {
  fetchFn?: typeof fetch;
  now?: () => number;
  /** 测试可注入自有 JWKS 地址；默认使用 Google 官方证书端点。 */
  jwksUrl?: string;
}

interface JwksResponse {
  keys?: Array<JsonWebKey & { kid?: string; alg?: string; use?: string }>;
}

export interface JwksCache {
  keys: Map<string, JsonWebKey>;
  expiresAt: number;
}

const DEFAULT_JWKS_URL = 'https://www.googleapis.com/oauth2/v3/certs';
const JWKS_TTL_MS = 60 * 60 * 1000;
const JWKS_MIN_REFRESH_MS = 30 * 1000;

export const GOOGLE_ISSUERS = new Set(['accounts.google.com', 'https://accounts.google.com']);

function getCache(cacheRef: { current: JwksCache | null }, nowMs: number): JwksCache | null {
  const cache = cacheRef.current;
  if (cache && cache.expiresAt > nowMs) return cache;
  return null;
}

async function loadJwks(
  cacheRef: { current: JwksCache | null },
  fetchFn: typeof fetch,
  nowMs: number,
  jwksUrl: string,
  forceRefresh: boolean,
): Promise<JwksCache> {
  if (!forceRefresh) {
    const cached = getCache(cacheRef, nowMs);
    if (cached) return cached;
  }
  if (forceRefresh && cacheRef.current && nowMs - cacheRef.current.expiresAt < JWKS_MIN_REFRESH_MS) {
    // 刚刷新过仍找不到 kid，避免被伪造 kid 打爆 Google 证书端点
    return cacheRef.current;
  }
  const res = await fetchFn(jwksUrl, { headers: { Accept: 'application/json' } });
  if (!res.ok) throw new Error(`google jwks http ${res.status}`);
  const data = (await res.json()) as JwksResponse;
  const keys = new Map<string, JsonWebKey>();
  for (const key of data.keys || []) {
    if (key.kid) keys.set(key.kid, key);
  }
  const cache: JwksCache = { keys, expiresAt: nowMs + JWKS_TTL_MS };
  cacheRef.current = cache;
  return cache;
}

export async function verifyGoogleIdToken(
  credential: string,
  clientId: string,
  deps: GoogleVerifierDeps = {},
  cacheRef: { current: JwksCache | null } = { current: null },
): Promise<GoogleIdentity> {
  if (!clientId) throw new Error('google client id not configured');
  const parts = credential.split('.');
  if (parts.length !== 3) throw new Error('malformed credential');
  const [headerPart, payloadPart, sigPart] = parts;
  let header: { alg?: string; kid?: string };
  let payload: Record<string, unknown>;
  try {
    header = JSON.parse(b64urlDecodeString(headerPart)) as { alg?: string; kid?: string };
    payload = JSON.parse(b64urlDecodeString(payloadPart)) as Record<string, unknown>;
  } catch {
    throw new Error('malformed credential');
  }
  if (header.alg !== 'RS256' || !header.kid) throw new Error('unsupported credential alg');

  const fetchFn = deps.fetchFn ?? fetch;
  const nowMs = (deps.now ?? Date.now)();
  const jwksUrl = deps.jwksUrl ?? DEFAULT_JWKS_URL;

  let jwk = (await loadJwks(cacheRef, fetchFn, nowMs, jwksUrl, false)).keys.get(header.kid);
  if (!jwk) {
    jwk = (await loadJwks(cacheRef, fetchFn, nowMs, jwksUrl, true)).keys.get(header.kid);
  }
  if (!jwk) throw new Error('unknown signing key');

  const cryptoKey = await crypto.subtle.importKey(
    'jwk',
    { ...jwk, alg: 'RS256', ext: true },
    { name: 'RSASSA-PKCS1-v1_5', hash: 'SHA-256' },
    false,
    ['verify'],
  );
  const signature = b64urlDecode(sigPart);
  const verified = await crypto.subtle.verify(
    'RSASSA-PKCS1-v1_5',
    cryptoKey,
    signature as unknown as ArrayBuffer,
    new TextEncoder().encode(`${headerPart}.${payloadPart}`),
  );
  if (!verified) throw new Error('invalid credential signature');

  const nowSec = Math.floor(nowMs / 1000);
  const iss = payload.iss;
  if (typeof iss !== 'string' || !GOOGLE_ISSUERS.has(iss)) throw new Error('invalid credential issuer');
  const aud = payload.aud;
  const audOk = aud === clientId || (Array.isArray(aud) && aud.includes(clientId));
  if (!audOk) throw new Error('invalid credential audience');
  if (typeof payload.exp !== 'number' || payload.exp < nowSec - 30) throw new Error('credential expired');
  if (typeof payload.nbf === 'number' && payload.nbf > nowSec + 30) throw new Error('credential not yet valid');

  const sub = payload.sub;
  const email = payload.email;
  const emailVerified = payload.email_verified === true || payload.email_verified === 'true';
  if (typeof sub !== 'string' || !sub || typeof email !== 'string' || !email) {
    throw new Error('credential missing identity claims');
  }
  if (!emailVerified) throw new Error('google email not verified');

  return {
    sub,
    email: email.toLowerCase(),
    name: typeof payload.name === 'string' && payload.name ? payload.name : email.split('@')[0],
    emailVerified,
    picture: typeof payload.picture === 'string' && payload.picture ? payload.picture : null,
  };
}