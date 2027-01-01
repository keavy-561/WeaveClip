import { test } from 'node:test';
import assert from 'node:assert/strict';
import { b64urlEncode, b64urlEncodeString, verifyJwt } from './crypto.ts';
import { verifyAppleIdToken, APPLE_ISSUER } from './apple.ts';
import { exchangeWechatCode } from './wechat.ts';
import { createAuthApp, type AuthAppDeps } from './handlers.ts';
import { createMemoryStore } from './memory-store.ts';
import type { AuthConfig } from './types.ts';

const JWT_SECRET = 'provider-test-secret-longer-than-thirty-two-chars!!';
const APPLE_CLIENT_ID = 'com.weaveclip.web';
const WECHAT_APP_ID = 'wx-test-app';
const WECHAT_APP_SECRET = 'wx-test-secret';
const FIXED_NOW = 1767225600000; // 2026-01-01T00:00:00Z

function baseConfig(overrides: Partial<AuthConfig> = {}): AuthConfig {
  return {
    googleClientId: '',
    appleClientId: APPLE_CLIENT_ID,
    wechatAppId: WECHAT_APP_ID,
    wechatAppSecret: WECHAT_APP_SECRET,
    jwtSecret: JWT_SECRET,
    allowedOrigins: ['https://weaveclip.pages.dev'],
    accessTtlSec: 3600,
    refreshTtlSec: 3600,
    turnstileSecret: '',
    turnstileSiteKey: '',
    resendApiKey: '',
    resendFrom: '',
    emailOtpEnabled: false,
    appUrl: 'https://weaveclip.pages.dev',
    otpPepper: 'pepper',
    ...overrides,
  };
}

let cachedKey: { privateKey: CryptoKey; jwk: JsonWebKey } | null = null;

async function appleKeyPair() {
  if (cachedKey) return cachedKey;
  const pair = (await crypto.subtle.generateKey(
    { name: 'RSASSA-PKCS1-v1_5', modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: 'SHA-256' },
    true,
    ['sign', 'verify'],
  )) as CryptoKeyPair;
  const jwk = (await crypto.subtle.exportKey('jwk', pair.publicKey)) as JsonWebKey;
  cachedKey = { privateKey: pair.privateKey, jwk: { ...jwk, kid: 'apple-k1', alg: 'RS256', use: 'sig' } };
  return cachedKey;
}

async function signAppleToken(
  payloadOverrides: Record<string, unknown> = {},
  opts: { kid?: string; privateKey?: CryptoKey } = {},
): Promise<string> {
  const { privateKey, jwk } = await appleKeyPair();
  const header = b64urlEncodeString(JSON.stringify({ alg: 'RS256', kid: opts.kid ?? 'apple-k1', typ: 'JWT' }));
  const payload = b64urlEncodeString(
    JSON.stringify({
      iss: APPLE_ISSUER,
      aud: APPLE_CLIENT_ID,
      sub: 'apple-sub-1',
      email: 'relay@privaterelay.appleid.com',
      email_verified: 'true',
      exp: Math.floor(FIXED_NOW / 1000) + 600,
      iat: Math.floor(FIXED_NOW / 1000),
      ...payloadOverrides,
    }),
  );
  const sigBuf = await crypto.subtle.sign(
    'RSASSA-PKCS1-v1_5',
    opts.privateKey ?? privateKey,
    new TextEncoder().encode(`${header}.${payload}`),
  );
  assert.ok(jwk.kid);
  return `${header}.${payload}.${b64urlEncode(new Uint8Array(sigBuf))}`;
}

function makeFetchStub(wechat: { token: Record<string, unknown>; info: Record<string, unknown> }) {
  const calls: string[] = [];
  const fetchFn = (async (input: RequestInfo | URL) => {
    const url = String(input);
    calls.push(url);
    if (url.startsWith('https://appleid.apple.com/auth/keys')) {
      const { jwk } = await appleKeyPair();
      return new Response(JSON.stringify({ keys: [jwk] }), { status: 200 });
    }
    if (url.startsWith('https://api.weixin.qq.com/sns/oauth2/access_token')) {
      return new Response(JSON.stringify(wechat.token), { status: 200 });
    }
    if (url.startsWith('https://api.weixin.qq.com/sns/userinfo')) {
      return new Response(JSON.stringify(wechat.info), { status: 200 });
    }
    return new Response('not found', { status: 404 });
  }) as typeof fetch;
  return { fetchFn, calls };
}

function makeApp(configOverrides: Partial<AuthConfig> = {}, depsOverrides: Partial<AuthAppDeps> = {}) {
  const { store, state } = createMemoryStore();
  const stub = makeFetchStub({
    token: { access_token: 'wx-token-1', openid: 'wx-openid-1', unionid: 'wx-unionid-1', scope: 'snsapi_login' },
    info: { openid: 'wx-openid-1', nickname: '织影用户', headimgurl: 'https://wx.qlogo.cn/avatar.png' },
  });
  const app = createAuthApp({
    store,
    config: baseConfig(configOverrides),
    fetchFn: stub.fetchFn,
    now: () => FIXED_NOW,
    verifyTurnstile: async () => ({ ok: true, skipped: false }),
    logger: { error: () => {}, warn: () => {} },
    ...depsOverrides,
  });
  const call = async (method: string, path: string, body?: unknown) => {
    const init: RequestInit = {
      method,
      headers: { 'CF-Connecting-IP': '1.2.3.4', 'Content-Type': 'application/json' },
    };
    if (body !== undefined) init.body = JSON.stringify(body);
    const res = await app.handle(new Request(`https://auth.test${path}`, init));
    const text = await res.text();
    return { res, json: text ? JSON.parse(text) : null };
  };
  return { call, state, store, calls: stub.calls };
}

test('apple login verifies RS256 id_token, creates user and is idempotent', async () => {
  const app = makeApp();
  const idToken = await signAppleToken();
  const first = await app.call('POST', '/v1/auth/apple', { idToken, name: '林小满' });
  assert.equal(first.res.status, 200);
  assert.equal(first.json.user.provider, 'apple');
  assert.equal(first.json.user.email, 'relay@privaterelay.appleid.com');
  assert.equal(first.json.user.name, '林小满');
  const claims = await verifyJwt(first.json.token, JWT_SECRET, Math.floor(FIXED_NOW / 1000) + 10);
  assert.equal(claims.ok, true);
  assert.equal(claims.ok ? claims.claims.provider : null, 'apple');

  // 再次登录（同一 apple sub，Apple 不再下发 name）：复用同一账号
  const second = await app.call('POST', '/v1/auth/apple', { idToken });
  assert.equal(second.res.status, 200);
  assert.equal(second.json.user.id, first.json.user.id);
  assert.equal(second.json.user.name, '林小满');
  assert.equal(app.state.users.size, 1);
  const stored = app.state.users.get(first.json.user.id);
  assert.equal(stored?.appleSub, 'apple-sub-1');
  assert.ok(app.calls.includes('https://appleid.apple.com/auth/keys'));
});

test('apple login without email claim falls back to synthetic email', async () => {
  const app = makeApp();
  const idToken = await signAppleToken({ sub: 'apple-sub-no-email', email: undefined, email_verified: undefined });
  const res = await app.call('POST', '/v1/auth/apple', { idToken });
  assert.equal(res.res.status, 200);
  assert.match(res.json.user.email, /^apple-[a-z0-9-]+@appleid\.weaveclip\.local$/);
  assert.equal(res.json.user.name, res.json.user.email.split('@')[0]);
});

test('apple login rejects bad audience, issuer, expiry and signature; 503 when unconfigured', async () => {
  const app = makeApp();
  const wrongAud = await app.call('POST', '/v1/auth/apple', { idToken: await signAppleToken({ aud: 'com.other.app' }) });
  assert.equal(wrongAud.res.status, 401);
  assert.equal(wrongAud.json.error.code, 'apple_invalid');

  const wrongIss = await app.call('POST', '/v1/auth/apple', { idToken: await signAppleToken({ iss: 'https://evil.example' }) });
  assert.equal(wrongIss.res.status, 401);

  const expired = await app.call('POST', '/v1/auth/apple', {
    idToken: await signAppleToken({ exp: Math.floor(FIXED_NOW / 1000) - 120 }),
  });
  assert.equal(expired.res.status, 401);

  // 用另一把 RSA 私钥签名 → 验签失败
  const otherPair = (await crypto.subtle.generateKey(
    { name: 'RSASSA-PKCS1-v1_5', modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: 'SHA-256' },
    true,
    ['sign', 'verify'],
  )) as CryptoKeyPair;
  const forged = await app.call('POST', '/v1/auth/apple', { idToken: await signAppleToken({}, { privateKey: otherPair.privateKey }) });
  assert.equal(forged.res.status, 401);

  const missing = await app.call('POST', '/v1/auth/apple', {});
  assert.equal(missing.res.status, 400);
  assert.equal(missing.json.error.code, 'missing_id_token');
  assert.equal(app.state.users.size, 0);

  const disabled = makeApp({ appleClientId: '' });
  const res = await disabled.call('POST', '/v1/auth/apple', { idToken: await signAppleToken() });
  assert.equal(res.res.status, 503);
  assert.equal(res.json.error.code, 'apple_not_configured');
});

test('verifyAppleIdToken directly validates claims', async () => {
  const { fetchFn } = makeFetchStub({ token: {}, info: {} });
  const ok = await verifyAppleIdToken(await signAppleToken(), APPLE_CLIENT_ID, { fetchFn, now: () => FIXED_NOW });
  assert.equal(ok.sub, 'apple-sub-1');
  assert.equal(ok.emailVerified, true);
  const noSub = await signAppleToken({ sub: undefined });
  await assert.rejects(() => verifyAppleIdToken(noSub, APPLE_CLIENT_ID, { fetchFn, now: () => FIXED_NOW }), /missing subject/);
  await assert.rejects(
    () => verifyAppleIdToken('not-a-jwt', APPLE_CLIENT_ID, { fetchFn, now: () => FIXED_NOW }),
    /malformed/,
  );
  const validForEmptyClient = await signAppleToken();
  await assert.rejects(
    () => verifyAppleIdToken(validForEmptyClient, '', { fetchFn, now: () => FIXED_NOW }),
    /not configured/,
  );
});

test('wechat login exchanges code for openid, loads profile and is idempotent', async () => {
  const app = makeApp();
  const first = await app.call('POST', '/v1/auth/wechat', { code: 'good-code' });
  assert.equal(first.res.status, 200);
  assert.equal(first.json.user.provider, 'wechat');
  assert.equal(first.json.user.name, '织影用户');
  assert.equal(first.json.user.avatar, 'https://wx.qlogo.cn/avatar.png');
  assert.equal(first.json.user.email, 'wechat-wx-openid-1@wechat.weaveclip.local');
  const stored = app.state.users.get(first.json.user.id);
  assert.equal(stored?.wechatOpenid, 'wx-openid-1');
  assert.equal(stored?.wechatUnionid, 'wx-unionid-1');
  // 确认请求里带了 appid/code 与 secret，且 userinfo 也带上了 access_token
  const tokenCall = app.calls.find((u) => u.includes('/sns/oauth2/access_token'));
  assert.ok(tokenCall?.includes(`appid=${WECHAT_APP_ID}`));
  assert.ok(tokenCall?.includes('code=good-code'));
  assert.ok(tokenCall?.includes(`secret=${WECHAT_APP_SECRET}`));
  assert.ok(app.calls.some((u) => u.includes('/sns/userinfo') && u.includes('access_token=wx-token-1')));

  const second = await app.call('POST', '/v1/auth/wechat', { code: 'good-code-2' });
  assert.equal(second.json.user.id, first.json.user.id);
  assert.equal(app.state.users.size, 1);
});

test('wechat login errors: invalid code, missing code, unconfigured', async () => {
  const { store } = createMemoryStore();
  const stub = makeFetchStub({
    token: { errcode: 40029, errmsg: 'invalid code' },
    info: {},
  });
  const app = createAuthApp({
    store,
    config: baseConfig(),
    fetchFn: stub.fetchFn,
    now: () => FIXED_NOW,
    verifyTurnstile: async () => ({ ok: true, skipped: false }),
    logger: { error: () => {}, warn: () => {} },
  });
  const post = (body: unknown) =>
    app.handle(
      new Request('https://auth.test/v1/auth/wechat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'CF-Connecting-IP': '1.2.3.4' },
        body: JSON.stringify(body),
      }),
    );
  const bad = await post({ code: 'expired-code' });
  assert.equal(bad.status, 401);
  assert.equal(((await bad.json()) as { error: { code: string } }).error.code, 'wechat_invalid');

  const missing = await post({});
  assert.equal(missing.status, 400);

  const disabled = makeApp({ wechatAppSecret: '' });
  const res = await disabled.call('POST', '/v1/auth/wechat', { code: 'good-code' });
  assert.equal(res.res.status, 503);
  assert.equal(res.json.error.code, 'wechat_not_configured');
});

test('exchangeWechatCode tolerates userinfo failure and surfaces token errors', async () => {
  const okToken = (async (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.includes('/sns/oauth2/access_token')) {
      return new Response(JSON.stringify({ access_token: 't', openid: 'o1' }), { status: 200 });
    }
    return new Response(JSON.stringify({ errcode: 50001, errmsg: 'no permission' }), { status: 200 });
  }) as typeof fetch;
  const id = await exchangeWechatCode('c1', 'app', 'secret', { fetchFn: okToken });
  assert.equal(id.openid, 'o1');
  assert.equal(id.profileLoaded, false);
  assert.equal(id.nickname, null);

  const tokenFail = (async () => new Response(JSON.stringify({ errcode: 40163, errmsg: 'code been used' }), { status: 200 })) as typeof fetch;
  await assert.rejects(() => exchangeWechatCode('c2', 'app', 'secret', { fetchFn: tokenFail }), /wechat oauth error 40163/);
  await assert.rejects(() => exchangeWechatCode('c3', '', '', {}), /not configured/);
});

test('auth config exposes provider flags based on configured credentials', async () => {
  const app = makeApp({ googleClientId: 'g.apps.googleusercontent.com' });
  const res = await app.call('GET', '/v1/auth/config');
  assert.equal(res.res.status, 200);
  assert.equal(res.json.appleClientId, APPLE_CLIENT_ID);
  assert.equal(res.json.wechatAppId, WECHAT_APP_ID);
  assert.deepEqual(res.json.providers, { google: true, apple: true, wechat: true, emailOtp: false, demo: true });

  const bare = makeApp({ appleClientId: '', wechatAppId: '', wechatAppSecret: '', googleClientId: '' });
  const bareRes = await bare.call('GET', '/v1/auth/config');
  assert.deepEqual(bareRes.json.providers, { google: false, apple: false, wechat: false, emailOtp: false, demo: true });
});
