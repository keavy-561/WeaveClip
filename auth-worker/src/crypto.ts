/** Web Crypto 工具：base64url、HMAC-SHA256 JWT、SHA-256 哈希与随机 ID。 */

export interface JwtClaims {
  iss: string;
  aud: string;
  sub: string;
  email: string;
  name: string;
  avatar: string | null;
  role: string;
  provider: string;
  iat: number;
  exp: number;
  jti: string;
}

export const JWT_ISSUER = 'weaveclip-auth';
export const JWT_AUDIENCE = 'weaveclip';

const encoder = new TextEncoder();
const decoder = new TextDecoder();

export function b64urlEncode(bytes: Uint8Array): string {
  let bin = '';
  for (let i = 0; i < bytes.length; i += 1) bin += String.fromCharCode(bytes[i]);
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

export function b64urlEncodeString(input: string): string {
  return b64urlEncode(encoder.encode(input));
}

export function b64urlDecode(input: string): Uint8Array {
  const pad = input.length % 4 === 0 ? '' : '='.repeat(4 - (input.length % 4));
  const b64 = input.replace(/-/g, '+').replace(/_/g, '/') + pad;
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i += 1) out[i] = bin.charCodeAt(i);
  return out;
}

export function b64urlDecodeString(input: string): string {
  return decoder.decode(b64urlDecode(input));
}

export function hexEncode(bytes: Uint8Array): string {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export function randomBytes(length: number): Uint8Array {
  const bytes = new Uint8Array(length);
  crypto.getRandomValues(bytes);
  return bytes;
}

export function randomId(prefix: string, bytes = 12): string {
  return `${prefix}_${hexEncode(randomBytes(bytes))}`;
}

export function randomOtpCode(): string {
  // 6 位数字，拒绝采样避免模偏差
  const buf = new Uint32Array(1);
  const limit = 0xffffffff - (0xffffffff % 1_000_000);
  let value = 0;
  do {
    crypto.getRandomValues(buf);
    value = buf[0];
  } while (value >= limit);
  return String(value % 1_000_000).padStart(6, '0');
}

export async function sha256Hex(input: string): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', encoder.encode(input));
  return hexEncode(new Uint8Array(digest));
}

async function hmacKey(secret: string): Promise<CryptoKey> {
  return crypto.subtle.importKey('raw', encoder.encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign', 'verify']);
}

/** 签发 HS256 JWT。字段顺序固定，方便 Go 端与前端调试。 */
export async function signJwt(
  claims: Omit<JwtClaims, 'iss' | 'aud'>,
  secret: string,
): Promise<string> {
  const header = b64urlEncodeString(JSON.stringify({ alg: 'HS256', typ: 'JWT' }));
  const payload = b64urlEncodeString(
    JSON.stringify({ iss: JWT_ISSUER, aud: JWT_AUDIENCE, ...claims }),
  );
  const data = `${header}.${payload}`;
  const key = await hmacKey(secret);
  const sig = await crypto.subtle.sign('HMAC', key, encoder.encode(data));
  return `${data}.${b64urlEncode(new Uint8Array(sig))}`;
}

export type JwtVerifyResult =
  | { ok: true; claims: JwtClaims }
  | { ok: false; reason: 'malformed' | 'signature' | 'expired' | 'issuer' | 'audience' };

/** 校验 HS256 JWT：签名、iss、aud、exp（允许 30 秒时钟偏差）。 */
export async function verifyJwt(token: string, secret: string, nowSec: number): Promise<JwtVerifyResult> {
  const parts = token.split('.');
  if (parts.length !== 3) return { ok: false, reason: 'malformed' };
  const [headerPart, payloadPart, sigPart] = parts;
  let header: { alg?: string };
  let payload: Partial<JwtClaims>;
  try {
    header = JSON.parse(b64urlDecodeString(headerPart)) as { alg?: string };
    payload = JSON.parse(b64urlDecodeString(payloadPart)) as Partial<JwtClaims>;
  } catch {
    return { ok: false, reason: 'malformed' };
  }
  if (header.alg !== 'HS256') return { ok: false, reason: 'signature' };
  let valid = false;
  try {
    const key = await hmacKey(secret);
    valid = await crypto.subtle.verify(
      'HMAC',
      key,
      b64urlDecode(sigPart) as unknown as ArrayBuffer,
      encoder.encode(`${headerPart}.${payloadPart}`),
    );
  } catch {
    return { ok: false, reason: 'malformed' };
  }
  if (!valid) return { ok: false, reason: 'signature' };
  if (payload.iss !== JWT_ISSUER) return { ok: false, reason: 'issuer' };
  if (payload.aud !== JWT_AUDIENCE) return { ok: false, reason: 'audience' };
  if (typeof payload.exp !== 'number' || payload.exp + 30 < nowSec) return { ok: false, reason: 'expired' };
  if (typeof payload.sub !== 'string' || typeof payload.email !== 'string') {
    return { ok: false, reason: 'malformed' };
  }
  return { ok: true, claims: payload as JwtClaims };
}