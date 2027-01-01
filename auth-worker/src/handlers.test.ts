import { test } from 'node:test';
import assert from 'node:assert/strict';
import { verifyJwt } from './crypto.ts';
import { createAuthApp, DEMO_USER_EMAIL, DEMO_USER_ID, type AuthAppDeps } from './handlers.ts';
import { createMemoryStore } from './memory-store.ts';
import type { AuthConfig, UserRecord } from './types.ts';

const JWT_SECRET = 'handler-test-secret-longer-than-thirty-two-chars!!';
const GOOGLE_CLIENT_ID = 'test-client.apps.googleusercontent.com';

function baseConfig(overrides: Partial<AuthConfig> = {}): AuthConfig {
  return {
    googleClientId: GOOGLE_CLIENT_ID,
    appleClientId: '',
    wechatAppId: '',
    wechatAppSecret: '',
    jwtSecret: JWT_SECRET,
    allowedOrigins: ['https://weaveclip.pages.dev', 'http://localhost:3000'],
    accessTtlSec: 3600,
    refreshTtlSec: 30 * 24 * 3600,
    turnstileSecret: '',
    turnstileSiteKey: '',
    resendApiKey: 're_test',
    resendFrom: 'WeaveClip <no-reply@test.dev>',
    emailOtpEnabled: false,
    appUrl: 'https://weaveclip.pages.dev',
    otpPepper: 'pepper',
    ...overrides,
  };
}

function makeApp(overrides: Partial<AuthAppDeps> = {}, configOverrides: Partial<AuthConfig> = {}) {
  const { store, state } = createMemoryStore();
  const clock = { now: 1767225600000 };
  const sent: Array<{ to: string; code: string }> = [];
  let googleIdentity = {
    sub: 'google-sub-1',
    email: 'alice@gmail.com',
    name: 'Alice',
    emailVerified: true,
    picture: null as string | null,
  };
  let googleError: Error | null = null;
  let turnstileOk = true;
  const app = createAuthApp({
    store,
    config: baseConfig(configOverrides),
    now: () => clock.now,
    verifyGoogle: async () => {
      if (googleError) throw googleError;
      return googleIdentity;
    },
    verifyTurnstile: async () => ({ ok: turnstileOk, skipped: false }),
    sendOtpEmail: async (to, code) => {
      sent.push({ to, code });
    },
    logger: { error: () => {}, warn: () => {} },
    ...overrides,
  });
  const call = async (method: string, path: string, body?: unknown, headers: Record<string, string> = {}) => {
    const init: RequestInit = { method, headers: { 'CF-Connecting-IP': '1.2.3.4', ...headers } };
    if (body !== undefined) {
      init.body = typeof body === 'string' ? body : JSON.stringify(body);
      init.headers = { 'Content-Type': 'application/json', ...(init.headers as Record<string, string>) };
    }
    const res = await app.handle(new Request(`https://auth.test${path}`, init));
    const text = await res.text();
    let json: any = null;
    try {
      json = text ? JSON.parse(text) : null;
    } catch {
      json = null;
    }
    return { res, json, text };
  };
  return {
    store,
    state,
    clock,
    sent,
    call,
    setGoogleIdentity: (v: typeof googleIdentity) => { googleIdentity = v; },
    setGoogleError: (e: Error | null) => { googleError = e; },
    setTurnstileOk: (v: boolean) => { turnstileOk = v; },
  };
}

async function expectTokenValid(token: string, nowMs: number) {
  const result = await verifyJwt(token, JWT_SECRET, Math.floor(nowMs / 1000));
  assert.equal(result.ok, true);
  return result.ok ? result.claims : null;
}

test('health + config + CORS headers', async () => {
  const h = makeApp();
  const health = await h.call('GET', '/health');
  assert.equal(health.res.status, 200);
  assert.equal(health.json.ok, true);

  const cfg = await h.call('GET', '/v1/auth/config', undefined, { Origin: 'https://weaveclip.pages.dev' });
  assert.equal(cfg.res.status, 200);
  assert.equal(cfg.json.googleClientId, GOOGLE_CLIENT_ID);
  assert.equal(cfg.json.emailOtpEnabled, false);
  assert.equal(cfg.res.headers.get('Access-Control-Allow-Origin'), 'https://weaveclip.pages.dev');
  assert.equal(cfg.res.headers.get('Cache-Control'), 'no-store');

  const evil = await h.call('GET', '/v1/auth/config', undefined, { Origin: 'https://evil.example' });
  assert.equal(evil.res.headers.get('Access-Control-Allow-Origin'), null);

  const preflight = await h.call('OPTIONS', '/v1/auth/demo', undefined, { Origin: 'http://localhost:3000' });
  assert.equal(preflight.res.status, 204);
  assert.equal(preflight.res.headers.get('Access-Control-Allow-Origin'), 'http://localhost:3000');
});

test('demo login seeds demo user and issues a verifiable JWT; demo role claim is set', async () => {
  const h = makeApp();
  const first = await h.call('POST', '/v1/auth/demo', {});
  assert.equal(first.res.status, 200);
  assert.equal(first.json.user.id, DEMO_USER_ID);
  assert.equal(first.json.user.email, DEMO_USER_EMAIL);
  assert.equal(first.json.user.role, 'demo');
  assert.equal(first.json.expiresIn, 3600);
  assert.ok(first.json.refreshToken.length > 20);
  const claims = await expectTokenValid(first.json.token, h.clock.now);
  assert.equal(claims?.sub, DEMO_USER_ID);
  assert.equal(claims?.role, 'demo');
  assert.equal(claims?.aud, 'weaveclip');

  const second = await h.call('POST', '/v1/auth/demo', {});
  assert.equal(second.res.status, 200);
  assert.equal(second.json.user.id, DEMO_USER_ID);
  assert.equal([...h.state.users.values()].filter((u) => u.role === 'demo').length, 1);
});

test('google login creates user once, reuses it on next login, and links by email', async () => {
  const h = makeApp();
  const first = await h.call('POST', '/v1/auth/google', { credential: 'google-cred' });
  assert.equal(first.res.status, 200);
  assert.equal(first.json.user.email, 'alice@gmail.com');
  assert.equal(first.json.user.provider, 'google');
  assert.equal(first.json.user.role, 'user');
  assert.match(first.json.user.id, /^usr_/);
  const claims = await expectTokenValid(first.json.token, h.clock.now);
  assert.equal(claims?.email, 'alice@gmail.com');

  const second = await h.call('POST', '/v1/auth/google', { credential: 'google-cred' });
  assert.equal(second.json.user.id, first.json.user.id);
  assert.equal(h.state.users.size, 1);

  // 换 sub 但同邮箱：应关联到已有账号而不是新建重复邮箱
  h.setGoogleIdentity({ sub: 'google-sub-2', email: 'alice@gmail.com', name: 'Alice B', emailVerified: true, picture: 'https://x/y.png' });
  const third = await h.call('POST', '/v1/auth/google', { credential: 'google-cred' });
  assert.equal(third.json.user.id, first.json.user.id);
  assert.equal(third.json.user.avatar, 'https://x/y.png');
  assert.equal(h.state.users.size, 1);
  assert.equal((h.state.users.get(first.json.user.id) as UserRecord).googleSub, 'google-sub-2');
});

test('google errors: missing credential 400, invalid credential 401, turnstile 403', async () => {
  const h = makeApp();
  const missing = await h.call('POST', '/v1/auth/google', {});
  assert.equal(missing.res.status, 400);
  assert.equal(missing.json.error.code, 'missing_credential');

  h.setGoogleError(new Error('bad signature'));
  const invalid = await h.call('POST', '/v1/auth/google', { credential: 'x.y.z' });
  assert.equal(invalid.res.status, 401);
  assert.equal(invalid.json.error.code, 'google_invalid');

  h.setGoogleIdentity({ sub: 's', email: 'ok@gmail.com', name: 'Ok', emailVerified: true, picture: null });
  h.setTurnstileOk(false);
  const blocked = await h.call('POST', '/v1/auth/google', { credential: 'x.y.z', turnstileToken: 'tok' });
  assert.equal(blocked.res.status, 403);
  assert.equal(blocked.json.error.code, 'turnstile_failed');
});

test('demo endpoint enforces turnstile and per-IP rate limit', async () => {
  const h = makeApp({}, { turnstileSecret: 'turnstile-secret' });
  h.setTurnstileOk(false);
  const blocked = await h.call('POST', '/v1/auth/demo', {});
  assert.equal(blocked.res.status, 403);
  h.setTurnstileOk(true);

  // 上面被 Turnstile 拦截的那次也计入窗口（失败尝试同样消耗配额），剩余 9 次
  for (let i = 0; i < 9; i += 1) {
    const ok = await h.call('POST', '/v1/auth/demo', { turnstileToken: 'tok' });
    assert.equal(ok.res.status, 200, `request ${i} should pass`);
  }
  const limited = await h.call('POST', '/v1/auth/demo', { turnstileToken: 'tok' });
  assert.equal(limited.res.status, 429);
  assert.equal(limited.json.error.code, 'rate_limited');
  assert.ok(Number(limited.res.headers.get('Retry-After')) > 0);

  // 换 IP 不受影响
  const otherIp = await h.call('POST', '/v1/auth/demo', { turnstileToken: 'tok' }, { 'X-Forwarded-For': '9.9.9.9' });
  // CF-Connecting-IP 优先于 X-Forwarded-For，因此这里仍应被限流（说明代理头无法绕过）
  assert.equal(otherIp.res.status, 429);
});

test('email otp is disabled by default; when enabled it sends a code, verifies it and blocks reuse', async () => {
  const h = makeApp();
  const disabled = await h.call('POST', '/v1/auth/email/otp', { email: 'bob@example.com' });
  assert.equal(disabled.res.status, 403);
  assert.equal(disabled.json.error.code, 'email_otp_disabled');

  const h2 = makeApp({}, { emailOtpEnabled: true });
  const badEmail = await h2.call('POST', '/v1/auth/email/otp', { email: 'not-an-email' });
  assert.equal(badEmail.res.status, 400);

  const sent = await h2.call('POST', '/v1/auth/email/otp', { email: 'Bob@Example.com' });
  assert.equal(sent.res.status, 200);
  assert.equal(sent.json.ok, true);
  assert.equal(h2.sent.length, 1);
  assert.equal(h2.sent[0].to, 'bob@example.com');
  const code = h2.sent[0].code;
  assert.match(code, /^\d{6}$/);

  // 60 秒冷却
  const cooldown = await h2.call('POST', '/v1/auth/email/otp', { email: 'bob@example.com' });
  assert.equal(cooldown.res.status, 429);
  assert.equal(cooldown.json.error.code, 'otp_cooldown');

  const wrongCode = code === '000000' ? '000001' : '000000';
  const wrong = await h2.call('POST', '/v1/auth/email/verify', { email: 'bob@example.com', code: wrongCode });
  assert.equal(wrong.res.status, 400);
  assert.equal(wrong.json.error.code, 'otp_invalid');
  assert.equal(h2.state.otps[0].attempts, 1);

  const verify = await h2.call('POST', '/v1/auth/email/verify', { email: 'bob@example.com', code });
  assert.equal(verify.res.status, 200);
  assert.equal(verify.json.user.email, 'bob@example.com');
  assert.equal(verify.json.user.provider, 'email');
  await expectTokenValid(verify.json.token, h2.clock.now);

  // 验证码一次性
  const reuse = await h2.call('POST', '/v1/auth/email/verify', { email: 'bob@example.com', code });
  assert.equal(reuse.res.status, 400);
});

test('otp becomes invalid after 5 failed attempts and resend failure returns 502', async () => {
  const h = makeApp({ sendOtpEmail: async () => { throw new Error('resend down'); } }, { emailOtpEnabled: true });
  const failed = await h.call('POST', '/v1/auth/email/otp', { email: 'c@example.com' });
  assert.equal(failed.res.status, 502);
  assert.equal(failed.json.error.code, 'email_send_failed');

  const h2 = makeApp({}, { emailOtpEnabled: true });
  await h2.call('POST', '/v1/auth/email/otp', { email: 'c@example.com' });
  const code = h2.sent[0].code;
  for (let i = 0; i < 5; i += 1) {
    const wrong = code === '111111' ? '222222' : '111111';
    const r = await h2.call('POST', '/v1/auth/email/verify', { email: 'c@example.com', code: wrong });
    assert.equal(r.res.status, 400);
  }
  const afterLock = await h2.call('POST', '/v1/auth/email/verify', { email: 'c@example.com', code });
  assert.equal(afterLock.res.status, 400);
  assert.equal(h2.state.otps[0].consumedAt !== null, true);
});

test('refresh rotates tokens; reusing a revoked refresh token revokes every session', async () => {
  const h = makeApp();
  const login = await h.call('POST', '/v1/auth/google', { credential: 'c' });
  const firstRefresh = login.json.refreshToken;

  h.clock.now += 60_000;
  const refreshed = await h.call('POST', '/v1/auth/refresh', { refreshToken: firstRefresh });
  assert.equal(refreshed.res.status, 200);
  assert.notEqual(refreshed.json.refreshToken, firstRefresh);
  await expectTokenValid(refreshed.json.token, h.clock.now);

  // 旧 refresh token 再次使用 → 401 且撤销该用户全部会话（包括刚签发的新会话）
  const replay = await h.call('POST', '/v1/auth/refresh', { refreshToken: firstRefresh });
  assert.equal(replay.res.status, 401);
  const afterReplay = await h.call('POST', '/v1/auth/refresh', { refreshToken: refreshed.json.refreshToken });
  assert.equal(afterReplay.res.status, 401);

  // 过期 refresh token
  const relogin = await h.call('POST', '/v1/auth/google', { credential: 'c' });
  h.clock.now += 31 * 24 * 3600 * 1000;
  const expired = await h.call('POST', '/v1/auth/refresh', { refreshToken: relogin.json.refreshToken });
  assert.equal(expired.res.status, 401);

  // logout 撤销
  const relogin2 = await h.call('POST', '/v1/auth/google', { credential: 'c' });
  const out = await h.call('POST', '/v1/auth/logout', { refreshToken: relogin2.json.refreshToken });
  assert.equal(out.res.status, 200);
  const afterLogout = await h.call('POST', '/v1/auth/refresh', { refreshToken: relogin2.json.refreshToken });
  assert.equal(afterLogout.res.status, 401);
});

test('me returns current user for valid bearer token and 401 otherwise', async () => {
  const h = makeApp();
  const login = await h.call('POST', '/v1/auth/google', { credential: 'c' });
  const me = await h.call('GET', '/v1/auth/me', undefined, { Authorization: `Bearer ${login.json.token}` });
  assert.equal(me.res.status, 200);
  assert.equal(me.json.user.email, 'alice@gmail.com');

  const noAuth = await h.call('GET', '/v1/auth/me');
  assert.equal(noAuth.res.status, 401);
  const bad = await h.call('GET', '/v1/auth/me', undefined, { Authorization: 'Bearer abc.def.ghi' });
  assert.equal(bad.res.status, 401);
});

test('rejects oversized body and malformed json; unknown route is 404', async () => {
  const h = makeApp();
  const big = await h.call('POST', '/v1/auth/demo', JSON.stringify({ pad: 'x'.repeat(20_000) }));
  assert.equal(big.res.status, 413);
  const malformed = await h.call('POST', '/v1/auth/demo', '{not json');
  assert.equal(malformed.res.status, 400);
  assert.equal(malformed.json.error.code, 'invalid_json');
  const missing = await h.call('GET', '/v1/nope');
  assert.equal(missing.res.status, 404);
});