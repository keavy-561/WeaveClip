import { test } from 'node:test';
import assert from 'node:assert/strict';
import { b64urlEncode, b64urlEncodeString } from './crypto.ts';
import { verifyGoogleIdToken } from './google.ts';

const CLIENT_ID = 'test-client-id.apps.googleusercontent.com';
const NOW_MS = 1767225600000;
const NOW_SEC = Math.floor(NOW_MS / 1000);

interface TestKeyPair {
  privateKey: CryptoKey;
  jwk: JsonWebKey & { kid: string };
}

async function makeKeyPair(kid: string): Promise<TestKeyPair> {
  const pair = (await crypto.subtle.generateKey(
    { name: 'RSASSA-PKCS1-v1_5', modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: 'SHA-256' },
    true,
    ['sign', 'verify'],
  )) as CryptoKeyPair;
  const jwk = (await crypto.subtle.exportKey('jwk', pair.publicKey)) as JsonWebKey & { kid: string };
  jwk.kid = kid;
  jwk.alg = 'RS256';
  jwk.use = 'sig';
  return { privateKey: pair.privateKey, jwk };
}

async function signCredential(key: TestKeyPair, claims: Record<string, unknown>): Promise<string> {
  const header = b64urlEncodeString(JSON.stringify({ alg: 'RS256', kid: key.jwk.kid, typ: 'JWT' }));
  const payload = b64urlEncodeString(JSON.stringify(claims));
  const sig = await crypto.subtle.sign('RSASSA-PKCS1-v1_5', key.privateKey, new TextEncoder().encode(`${header}.${payload}`));
  return `${header}.${payload}.${b64urlEncode(new Uint8Array(sig))}`;
}

function baseClaims(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    iss: 'https://accounts.google.com',
    aud: CLIENT_ID,
    sub: 'google-sub-123',
    email: 'User@Example.com',
    email_verified: true,
    name: 'Test User',
    picture: 'https://example.com/a.png',
    iat: NOW_SEC,
    exp: NOW_SEC + 3600,
    ...overrides,
  };
}

function jwksFetch(keys: JsonWebKey[]) {
  let calls = 0;
  const fetchFn = (async (_url: RequestInfo | URL) => {
    calls += 1;
    return new Response(JSON.stringify({ keys }), { status: 200, headers: { 'Content-Type': 'application/json' } });
  }) as typeof fetch;
  return { fetchFn, calls: () => calls };
}

test('verifies a valid Google ID token and caches JWKS', async () => {
  const key = await makeKeyPair('kid-1');
  const { fetchFn, calls } = jwksFetch([key.jwk]);
  const cache = { current: null };
  const credential = await signCredential(key, baseClaims());
  const identity = await verifyGoogleIdToken(credential, CLIENT_ID, { fetchFn, now: () => NOW_MS }, cache);
  assert.equal(identity.sub, 'google-sub-123');
  assert.equal(identity.email, 'user@example.com');
  assert.equal(identity.name, 'Test User');
  assert.equal(identity.picture, 'https://example.com/a.png');

  const again = await verifyGoogleIdToken(credential, CLIENT_ID, { fetchFn, now: () => NOW_MS }, cache);
  assert.equal(again.email, 'user@example.com');
  assert.equal(calls(), 1, 'JWKS should be fetched once thanks to cache');
});

test('rejects wrong audience, expired token, unverified email and bad signature', async () => {
  const key = await makeKeyPair('kid-1');
  const { fetchFn } = jwksFetch([key.jwk]);
  const deps = { fetchFn, now: () => NOW_MS };

  await assert.rejects(
    verifyGoogleIdToken(await signCredential(key, baseClaims({ aud: 'other-client' })), CLIENT_ID, deps),
    /audience/,
  );
  await assert.rejects(
    verifyGoogleIdToken(await signCredential(key, baseClaims({ exp: NOW_SEC - 120 })), CLIENT_ID, deps),
    /expired/,
  );
  await assert.rejects(
    verifyGoogleIdToken(await signCredential(key, baseClaims({ email_verified: false })), CLIENT_ID, deps),
    /not verified/,
  );
  await assert.rejects(
    verifyGoogleIdToken(await signCredential(key, baseClaims({ iss: 'https://evil.example' })), CLIENT_ID, deps),
    /issuer/,
  );

  const otherKey = await makeKeyPair('kid-1');
  const bad = await signCredential(otherKey, baseClaims());
  await assert.rejects(verifyGoogleIdToken(bad, CLIENT_ID, { fetchFn, now: () => NOW_MS }, { current: null }), /signature/);

  await assert.rejects(verifyGoogleIdToken('x.y', CLIENT_ID, deps), /malformed/);
});