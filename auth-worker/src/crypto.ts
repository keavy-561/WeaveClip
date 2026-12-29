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
// ───────────────────────── 非对称签名（ES256，推荐用于生产） ─────────────────────────
//
// 为什么：桌面端 / 客户端只应持有验签公钥。HS256 的对称密钥一旦随安装包分发，
// 任何人都能伪造 access token。配置 JWT_PRIVATE_KEY（PKCS#8 PEM，EC P-256）后，
// Worker 改用 ES256 签名，并通过 GET /v1/auth/keys 下发公钥 JWK；未配置时回退 HS256（仅限本地开发）。

export interface JwtKeys {
  secret: string;
  /** PKCS#8 PEM（EC P-256）。存在则使用 ES256。 */
  privateKeyPem?: string;
}

export interface PublicJwk {
  kty: 'EC';
  crv: 'P-256';
  x: string;
  y: string;
  alg: 'ES256';
  use: 'sig';
  kid: string;
}

let cachedPrivateCryptoKey: CryptoKey | null = null;
let cachedPrivatePem = '';

function pemBody(pem: string): string {
  return pem
    .replace(/-----BEGIN [^-]+-----/g, '')
    .replace(/-----END [^-]+-----/g, '')
    .replace(/\s+/g, '');
}

async function importPrivateKeyPem(pem: string): Promise<CryptoKey> {
  if (cachedPrivateCryptoKey && cachedPrivatePem === pem) return cachedPrivateCryptoKey;
  const key = await crypto.subtle.importKey(
    'pkcs8',
    b64urlDecode(pemBody(pem)) as unknown as ArrayBuffer,
    { name: 'ECDSA', namedCurve: 'P-256' },
    true, // 需要导出 JWK 以推导公钥坐标
    ['sign'],
  );
  cachedPrivateCryptoKey = key;
  cachedPrivatePem = pem;
  return key;
}

async function importPublicJwk(jwk: PublicJwk): Promise<CryptoKey> {
  return crypto.subtle.importKey('jwk', jwk as unknown as JsonWebKey, { name: 'ECDSA', namedCurve: 'P-256' }, false, ['verify']);
}

/** 由 PKCS#8 私钥推导公钥 JWK（用于 /v1/auth/keys 与本地验签）。 */
export async function publicJwkFromPrivatePem(pem: string): Promise<PublicJwk> {
  const key = await importPrivateKeyPem(pem);
  // 私钥 JWK 自带公钥坐标 x/y；再去掉 d 导入为公钥
  const priv = (await crypto.subtle.exportKey('jwk', key)) as JsonWebKey;
  if (priv.kty !== 'EC' || priv.crv !== 'P-256' || !priv.x || !priv.y) {
    throw new Error('unsupported private key curve (expected P-256)');
  }
  const pub = await crypto.subtle.importKey('jwk', { kty: 'EC', crv: 'P-256', x: priv.x, y: priv.y }, { name: 'ECDSA', namedCurve: 'P-256' }, true, ['verify']);
  const raw = new Uint8Array(await crypto.subtle.exportKey('raw', pub) as ArrayBuffer); // 未压缩点 0x04||X||Y
  const x = priv.x;
  const y = priv.y;
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', raw.slice(1)));
  return { kty: 'EC', crv: 'P-256', x, y, alg: 'ES256', use: 'sig', kid: hexEncode(digest.slice(0, 8)) };
}

/** ES256 签名（WebCrypto 输出即 IEEE P1363 的 r||s，正好是 JWS 要求的格式）。 */
export async function signJwtEs(claims: Omit<JwtClaims, 'iss' | 'aud'>, privateKeyPem: string): Promise<string> {
  const jwk = await publicJwkFromPrivatePem(privateKeyPem);
  const header = b64urlEncodeString(JSON.stringify({ alg: 'ES256', typ: 'JWT', kid: jwk.kid }));
  const payload = b64urlEncodeString(JSON.stringify({ iss: JWT_ISSUER, aud: JWT_AUDIENCE, ...claims }));
  const data = `${header}.${payload}`;
  const key = await importPrivateKeyPem(privateKeyPem);
  const sig = await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, key, encoder.encode(data));
  return `${data}.${b64urlEncode(new Uint8Array(sig))}`;
}

export async function verifyJwtEs(token: string, publicJwk: PublicJwk, nowSec: number): Promise<JwtVerifyResult> {
  const parts = token.split('.');
  if (parts.length !== 3) return { ok: false, reason: 'malformed' };
  const [headerPart, payloadPart, sigPart] = parts;
  let header: { alg?: string; kid?: string };
  let payload: Partial<JwtClaims>;
  try {
    header = JSON.parse(b64urlDecodeString(headerPart)) as { alg?: string };
    payload = JSON.parse(b64urlDecodeString(payloadPart)) as Partial<JwtClaims>;
  } catch {
    return { ok: false, reason: 'malformed' };
  }
  if (header.alg !== 'ES256') return { ok: false, reason: 'signature' };
  if (header.kid && header.kid !== publicJwk.kid) return { ok: false, reason: 'signature' };
  let valid = false;
  try {
    const key = await importPublicJwk(publicJwk);
    valid = await crypto.subtle.verify({ name: 'ECDSA', hash: 'SHA-256' }, key, b64urlDecode(sigPart) as unknown as ArrayBuffer, encoder.encode(`${headerPart}.${payloadPart}`));
  } catch {
    return { ok: false, reason: 'malformed' };
  }
  if (!valid) return { ok: false, reason: 'signature' };
  if (payload.iss !== JWT_ISSUER) return { ok: false, reason: 'issuer' };
  if (payload.aud !== JWT_AUDIENCE) return { ok: false, reason: 'audience' };
  if (typeof payload.exp !== 'number' || payload.exp + 30 < nowSec) return { ok: false, reason: 'expired' };
  if (typeof payload.sub !== 'string' || typeof payload.email !== 'string') return { ok: false, reason: 'malformed' };
  return { ok: true, claims: payload as JwtClaims };
}

/** 按配置选择算法签发：有私钥 → ES256，否则 HS256。 */
export async function signToken(claims: Omit<JwtClaims, 'iss' | 'aud'>, keys: JwtKeys): Promise<string> {
  return keys.privateKeyPem ? signJwtEs(claims, keys.privateKeyPem) : signJwt(claims, keys.secret);
}

/** 按令牌 header 的 alg 选择验签方式；HS256 仅在未配置私钥时允许（防止降级攻击）。 */
export async function verifyToken(token: string, keys: JwtKeys, nowSec: number): Promise<JwtVerifyResult> {
  const headerPart = token.split('.')[0];
  let alg = '';
  try {
    alg = (JSON.parse(b64urlDecodeString(headerPart)) as { alg?: string }).alg || '';
  } catch {
    return { ok: false, reason: 'malformed' };
  }
  if (alg === 'ES256') {
    if (!keys.privateKeyPem) return { ok: false, reason: 'signature' };
    return verifyJwtEs(token, await publicJwkFromPrivatePem(keys.privateKeyPem), nowSec);
  }
  if (keys.privateKeyPem) return { ok: false, reason: 'signature' };
  return verifyJwt(token, keys.secret, nowSec);
}
