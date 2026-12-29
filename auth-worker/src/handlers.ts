/**
 * 认证微服务 HTTP 处理器（纯函数式依赖注入，便于用内存 Store 做单元测试）。
 *
 * 路由：
 *   GET  /health
 *   GET  /v1/auth/keys
 *   GET  /v1/auth/config
 *   POST /v1/auth/google          { credential, turnstileToken? }
 *   POST /v1/auth/demo            { turnstileToken? }
 *   POST /v1/auth/email/otp       { email, turnstileToken }
 *   POST /v1/auth/email/verify    { email, code, turnstileToken? }
 *   POST /v1/auth/refresh         { refreshToken }
 *   POST /v1/auth/logout          { refreshToken }
 *   GET  /v1/auth/me              Authorization: Bearer <token>
 */

import {
  b64urlEncode,
  randomBytes,
  randomId,
  randomOtpCode,
  sha256Hex,
  signToken,
  verifyToken,
  publicJwkFromPrivatePem,
} from './crypto.ts';
import { verifyGoogleIdToken, type GoogleIdentity, type JwksCache } from './google.ts';
import {
  ApiError,
  buildCorsHeaders,
  errorResponse,
  getClientIp,
  isValidEmail,
  jsonResponse,
  normalizeEmail,
  readJsonBody,
  readString,
} from './http.ts';
import { sendOtpEmail as defaultSendOtpEmail } from './resend.ts';
import { verifyTurnstile as defaultVerifyTurnstile } from './turnstile.ts';
import type { AuthConfig, AuthStore, UserRecord } from './types.ts';

export const DEMO_USER_ID = 'demo-user-0001';
export const DEMO_USER_EMAIL = 'demo@weaveclip.dev';

const OTP_TTL_MS = 10 * 60 * 1000;
const OTP_MAX_ATTEMPTS = 5;

export interface AuthAppDeps {
  store: AuthStore;
  config: AuthConfig;
  fetchFn?: typeof fetch;
  now?: () => number;
  googleCache?: { current: JwksCache | null };
  googleJwksUrl?: string;
  /** 测试可替换验证码发送实现；默认走 Resend。 */
  sendOtpEmail?: (to: string, code: string, ttlMinutes: number) => Promise<void>;
  /** 测试可替换 Turnstile 校验；默认请求 Cloudflare siteverify。 */
  verifyTurnstile?: (token: string, secret: string, remoteIp: string) => Promise<{ ok: boolean; skipped: boolean }>;
  /** 测试可替换 Google 校验；默认走 Google JWKS。 */
  verifyGoogle?: (credential: string, clientId: string) => Promise<GoogleIdentity>;
  logger?: Pick<Console, 'error' | 'warn'>;
}

export interface AuthApp {
  handle(request: Request): Promise<Response>;
}

export interface PublicUser {
  id: string;
  email: string;
  name: string;
  avatar: string | null;
  role: string;
  provider: string;
  createdAt: number;
  updatedAt: number;
}

interface TokenBundle {
  token: string;
  refreshToken: string;
  expiresIn: number;
  user: PublicUser;
}

function toPublicUser(user: UserRecord): PublicUser {
  return {
    id: user.id,
    email: user.email,
    name: user.name,
    avatar: user.avatar,
    role: user.role,
    provider: user.provider,
    createdAt: user.createdAt,
    updatedAt: user.updatedAt,
  };
}

export function createAuthApp(deps: AuthAppDeps): AuthApp {
  const { store, config } = deps;
  const fetchFn = deps.fetchFn ?? fetch;
  const now = deps.now ?? Date.now;
  const logger = deps.logger ?? console;
  const googleCache = deps.googleCache ?? { current: null as JwksCache | null };

  const verifyTurnstile = deps.verifyTurnstile ?? ((token, secret, ip) => defaultVerifyTurnstile(token, secret, ip, fetchFn));
  const verifyGoogle =
    deps.verifyGoogle ??
    ((credential, clientId) =>
      verifyGoogleIdToken(credential, clientId, { fetchFn, now, jwksUrl: deps.googleJwksUrl }, googleCache));
  const sendOtpEmail =
    deps.sendOtpEmail ??
    ((to, code, ttlMinutes) =>
      defaultSendOtpEmail(to, code, ttlMinutes, {
        apiKey: config.resendApiKey,
        from: config.resendFrom,
        appUrl: config.appUrl,
        fetchFn,
      }));

  async function consumeLimit(bucket: string, limit: number, windowSec: number): Promise<void> {
    const result = await store.consumeRateLimit(bucket, limit, windowSec, now());
    if (!result.allowed) {
      throw new ApiError(429, 'rate_limited', '操作过于频繁，请稍后再试', result.retryAfterSec);
    }
  }

  async function assertHuman(turnstileToken: string, remoteIp: string): Promise<void> {
    const result = await verifyTurnstile(turnstileToken, config.turnstileSecret, remoteIp);
    if (!result.ok) {
      throw new ApiError(403, 'turnstile_failed', '人机验证未通过，请刷新页面后重试');
    }
  }

  async function issueTokens(user: UserRecord): Promise<TokenBundle> {
    const nowMs = now();
    const nowSec = Math.floor(nowMs / 1000);
    const token = await signToken(
      {
        sub: user.id,
        email: user.email,
        name: user.name,
        avatar: user.avatar,
        role: user.role,
        provider: user.provider,
        iat: nowSec,
        exp: nowSec + config.accessTtlSec,
        jti: randomId('jti', 8),
      },
      { secret: config.jwtSecret, privateKeyPem: config.jwtPrivateKeyPem },
    );
    const refreshToken = `${randomId('rt', 12)}.${b64urlEncode(randomBytes(24))}`;
    await store.insertRefreshToken({
      id: randomId('ses', 10),
      userId: user.id,
      tokenHash: await sha256Hex(refreshToken),
      expiresAt: nowMs + config.refreshTtlSec * 1000,
      revokedAt: null,
      createdAt: nowMs,
    });
    return { token, refreshToken, expiresIn: config.accessTtlSec, user: toPublicUser(user) };
  }

  async function ensureDemoUser(): Promise<UserRecord> {
    const existing = await store.findUserById(DEMO_USER_ID);
    if (existing) {
      // 兼容旧数据：保证演示账号永远是 demo 角色
      if (existing.role !== 'demo' || existing.provider !== 'demo') {
        const upgraded: UserRecord = { ...existing, role: 'demo', provider: 'demo', updatedAt: now() };
        await store.updateUser(upgraded);
        return upgraded;
      }
      return existing;
    }
    const byEmail = await store.findUserByEmail(DEMO_USER_EMAIL);
    if (byEmail) {
      const upgraded: UserRecord = { ...byEmail, role: 'demo', provider: 'demo', updatedAt: now() };
      await store.updateUser(upgraded);
      return upgraded;
    }
    const ts = now();
    const demo: UserRecord = {
      id: DEMO_USER_ID,
      email: DEMO_USER_EMAIL,
      name: 'WeaveClip 演示用户',
      avatar: null,
      role: 'demo',
      provider: 'demo',
      googleSub: null,
      createdAt: ts,
      updatedAt: ts,
    };
    await store.insertUser(demo);
    return demo;
  }

  async function upsertExternalUser(identity: GoogleIdentity): Promise<UserRecord> {
    const ts = now();
    const bySub = await store.findUserByGoogleSub(identity.sub);
    if (bySub) {
      const updated: UserRecord = {
        ...bySub,
        email: identity.email,
        name: identity.name || bySub.name,
        avatar: identity.picture ?? bySub.avatar,
        updatedAt: ts,
      };
      await store.updateUser(updated);
      return updated;
    }
    const byEmail = await store.findUserByEmail(identity.email);
    if (byEmail) {
      const linked: UserRecord = {
        ...byEmail,
        googleSub: identity.sub,
        name: identity.name || byEmail.name,
        avatar: identity.picture ?? byEmail.avatar,
        updatedAt: ts,
      };
      await store.updateUser(linked);
      return linked;
    }
    const created: UserRecord = {
      id: randomId('usr', 12),
      email: identity.email,
      name: identity.name || identity.email.split('@')[0],
      avatar: identity.picture,
      role: 'user',
      provider: 'google',
      googleSub: identity.sub,
      createdAt: ts,
      updatedAt: ts,
    };
    try {
      await store.insertUser(created);
      return created;
    } catch (error) {
      // 并发首次登录：唯一索引冲突时回读已有账号
      const raced = (await store.findUserByGoogleSub(identity.sub)) ?? (await store.findUserByEmail(identity.email));
      if (raced) return raced;
      throw error;
    }
  }

  async function handleGoogle(request: Request, cors: Record<string, string>): Promise<Response> {
    const ip = getClientIp(request);
    await consumeLimit(`ip:${ip}:google`, 30, 600);
    const body = await readJsonBody(request);
    await assertHuman(readString(body, 'turnstileToken', 4096), ip);
    const credential = readString(body, 'credential', 8192);
    if (!credential) throw new ApiError(400, 'missing_credential', '缺少 Google 登录凭证');
    let identity: GoogleIdentity;
    try {
      identity = await verifyGoogle(credential, config.googleClientId);
    } catch (error) {
      logger.warn?.('[auth] google credential rejected', error instanceof Error ? error.message : String(error));
      throw new ApiError(401, 'google_invalid', 'Google 登录凭证无效或已过期，请重新登录');
    }
    const user = await upsertExternalUser(identity);
    const bundle = await issueTokens(user);
    return jsonResponse(bundle, 200, cors);
  }

  async function handleDemo(request: Request, cors: Record<string, string>): Promise<Response> {
    const ip = getClientIp(request);
    await consumeLimit(`ip:${ip}:demo`, 10, 600);
    const body = await readJsonBody(request);
    await assertHuman(readString(body, 'turnstileToken', 4096), ip);
    const user = await ensureDemoUser();
    const bundle = await issueTokens(user);
    return jsonResponse(bundle, 200, cors);
  }

  async function handleOtpRequest(request: Request, cors: Record<string, string>): Promise<Response> {
    if (!config.emailOtpEnabled) {
      throw new ApiError(403, 'email_otp_disabled', '邮箱验证码登录暂未开放，请使用 Google 登录或演示账号');
    }
    if (!config.resendApiKey || !config.resendFrom) {
      throw new ApiError(503, 'email_not_configured', '邮件服务尚未配置');
    }
    const ip = getClientIp(request);
    await consumeLimit(`ip:${ip}:otp`, 10, 3600);
    const body = await readJsonBody(request);
    await assertHuman(readString(body, 'turnstileToken', 4096), ip);
    const email = normalizeEmail(readString(body, 'email', 320));
    if (!isValidEmail(email)) throw new ApiError(400, 'invalid_email', '邮箱格式不正确');
    await consumeLimit(`email:${email}:otp:hour`, 5, 3600);
    const cooldown = await store.consumeRateLimit(`email:${email}:otp:cooldown`, 1, 60, now());
    if (!cooldown.allowed) {
      throw new ApiError(429, 'otp_cooldown', '验证码发送过于频繁，请稍后再试', cooldown.retryAfterSec);
    }
    const code = randomOtpCode();
    const nowMs = now();
    await store.insertOtp({
      email,
      codeHash: await sha256Hex(`${email}:${code}:${config.otpPepper}`),
      expiresAt: nowMs + OTP_TTL_MS,
      consumedAt: null,
      attempts: 0,
      createdAt: nowMs,
    });
    try {
      await sendOtpEmail(email, code, Math.round(OTP_TTL_MS / 60000));
    } catch (error) {
      logger.error('[auth] resend failed', error instanceof Error ? error.message : String(error));
      throw new ApiError(502, 'email_send_failed', '验证码邮件发送失败，请稍后重试');
    }
    return jsonResponse({ ok: true, expiresIn: Math.round(OTP_TTL_MS / 1000) }, 200, cors);
  }

  async function handleOtpVerify(request: Request, cors: Record<string, string>): Promise<Response> {
    if (!config.emailOtpEnabled) {
      throw new ApiError(403, 'email_otp_disabled', '邮箱验证码登录暂未开放，请使用 Google 登录或演示账号');
    }
    const ip = getClientIp(request);
    await consumeLimit(`ip:${ip}:verify`, 30, 600);
    const body = await readJsonBody(request);
    await assertHuman(readString(body, 'turnstileToken', 4096), ip);
    const email = normalizeEmail(readString(body, 'email', 320));
    const code = readString(body, 'code', 12);
    if (!isValidEmail(email)) throw new ApiError(400, 'invalid_email', '邮箱格式不正确');
    if (!/^\d{6}$/.test(code)) throw new ApiError(400, 'otp_invalid', '验证码不正确或已过期');
    await consumeLimit(`email:${email}:verify`, 15, 600);
    const nowMs = now();
    const otp = await store.findLatestActiveOtp(email, nowMs);
    if (!otp || otp.attempts >= OTP_MAX_ATTEMPTS) {
      throw new ApiError(400, 'otp_invalid', '验证码不正确或已过期');
    }
    const expected = await sha256Hex(`${email}:${code}:${config.otpPepper}`);
    if (expected !== otp.codeHash) {
      const nextAttempts = otp.attempts + 1;
      await store.updateOtp({
        ...otp,
        attempts: nextAttempts,
        consumedAt: nextAttempts >= OTP_MAX_ATTEMPTS ? nowMs : otp.consumedAt,
      });
      throw new ApiError(400, 'otp_invalid', '验证码不正确或已过期');
    }
    await store.updateOtp({ ...otp, consumedAt: nowMs });
    const ts = nowMs;
    const existing = await store.findUserByEmail(email);
    let user: UserRecord;
    if (existing) {
      user = { ...existing, updatedAt: ts };
      await store.updateUser(user);
    } else {
      user = {
        id: randomId('usr', 12),
        email,
        name: email.split('@')[0],
        avatar: null,
        role: 'user',
        provider: 'email',
        googleSub: null,
        createdAt: ts,
        updatedAt: ts,
      };
      await store.insertUser(user);
    }
    const bundle = await issueTokens(user);
    return jsonResponse(bundle, 200, cors);
  }

  async function handleRefresh(request: Request, cors: Record<string, string>): Promise<Response> {
    const ip = getClientIp(request);
    await consumeLimit(`ip:${ip}:refresh`, 120, 3600);
    const body = await readJsonBody(request);
    const refreshToken = readString(body, 'refreshToken', 512);
    if (!refreshToken) throw new ApiError(400, 'missing_refresh_token', '缺少刷新凭证');
    const hash = await sha256Hex(refreshToken);
    const record = await store.findRefreshTokenByHash(hash);
    const nowMs = now();
    if (!record) throw new ApiError(401, 'invalid_refresh_token', '登录状态已失效，请重新登录');
    if (record.revokedAt !== null) {
      // 复用已撤销的刷新令牌：视为泄露，撤销该用户全部会话
      await store.revokeAllRefreshTokensForUser(record.userId, nowMs);
      throw new ApiError(401, 'invalid_refresh_token', '登录状态已失效，请重新登录');
    }
    if (record.expiresAt <= nowMs) throw new ApiError(401, 'invalid_refresh_token', '登录状态已过期，请重新登录');
    const user = await store.findUserById(record.userId);
    if (!user) throw new ApiError(401, 'invalid_refresh_token', '账号不存在，请重新登录');
    await store.revokeRefreshToken(record.id, nowMs);
    const bundle = await issueTokens(user);
    return jsonResponse(bundle, 200, cors);
  }

  async function handleLogout(request: Request, cors: Record<string, string>): Promise<Response> {
    const body = await readJsonBody(request);
    const refreshToken = readString(body, 'refreshToken', 512);
    if (refreshToken) {
      const record = await store.findRefreshTokenByHash(await sha256Hex(refreshToken));
      if (record && record.revokedAt === null) await store.revokeRefreshToken(record.id, now());
    }
    return jsonResponse({ ok: true }, 200, cors);
  }

  async function handleMe(request: Request, cors: Record<string, string>): Promise<Response> {
    const auth = request.headers.get('Authorization') || '';
    const match = /^Bearer\s+(.+)$/i.exec(auth.trim());
    if (!match) throw new ApiError(401, 'unauthorized', '未登录');
    const result = await verifyToken(match[1], { secret: config.jwtSecret, privateKeyPem: config.jwtPrivateKeyPem }, Math.floor(now() / 1000));
    if (!result.ok) throw new ApiError(401, 'unauthorized', '登录状态已失效，请重新登录');
    const user = await store.findUserById(result.claims.sub);
    if (!user) throw new ApiError(401, 'unauthorized', '账号不存在，请重新登录');
    return jsonResponse({ user: toPublicUser(user) }, 200, cors);
  }

  async function route(request: Request): Promise<Response> {
    const url = new URL(request.url);
    const path = url.pathname.replace(/\/+$/, '') || '/';
    const method = request.method.toUpperCase();
    const origin = request.headers.get('Origin');
    const cors = buildCorsHeaders(origin, config.allowedOrigins);

    if (method === 'OPTIONS') {
      return new Response(null, { status: 204, headers: { ...cors } });
    }
    if (method === 'GET' && path === '/v1/auth/keys') {
      // JWKS：Go 后端 / 桌面端只持有公钥即可验签（配置了私钥时才有 ES256 公钥）
      if (!config.jwtPrivateKeyPem) return jsonResponse({ keys: [] }, 200, cors);
      const jwk = await publicJwkFromPrivatePem(config.jwtPrivateKeyPem);
      return jsonResponse({ keys: [jwk] }, 200, { ...cors, 'Cache-Control': 'public, max-age=3600' });
    }
    if (method === 'GET' && path === '/health') {
      return jsonResponse({ ok: true, service: 'weaveclip-auth', time: now() }, 200, cors);
    }
    if (method === 'GET' && path === '/v1/auth/config') {
      return jsonResponse(
        {
          googleClientId: config.googleClientId,
          turnstileSiteKey: config.turnstileSiteKey,
          emailOtpEnabled: config.emailOtpEnabled,
        },
        200,
        cors,
      );
    }
    if (method === 'POST' && path === '/v1/auth/google') return handleGoogle(request, cors);
    if (method === 'POST' && path === '/v1/auth/demo') return handleDemo(request, cors);
    if (method === 'POST' && path === '/v1/auth/email/otp') return handleOtpRequest(request, cors);
    if (method === 'POST' && path === '/v1/auth/email/verify') return handleOtpVerify(request, cors);
    if (method === 'POST' && path === '/v1/auth/refresh') return handleRefresh(request, cors);
    if (method === 'POST' && path === '/v1/auth/logout') return handleLogout(request, cors);
    if (method === 'GET' && path === '/v1/auth/me') return handleMe(request, cors);
    return errorResponse(404, 'not_found', '接口不存在', cors);
  }

  return {
    async handle(request: Request): Promise<Response> {
      const origin = request.headers.get('Origin');
      const cors = buildCorsHeaders(origin, config.allowedOrigins);
      try {
        return await route(request);
      } catch (error) {
        if (error instanceof ApiError) {
          const extra: Record<string, string> = {};
          if (error.retryAfterSec) extra['Retry-After'] = String(error.retryAfterSec);
          return errorResponse(error.status, error.code, error.message, cors, extra);
        }
        logger.error('[auth] unhandled error', error instanceof Error ? error.stack || error.message : String(error));
        return errorResponse(500, 'internal_error', '服务暂时不可用，请稍后重试', cors);
      }
    },
  };
}