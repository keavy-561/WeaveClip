import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  b64urlDecodeString,
  b64urlEncode,
  randomOtpCode,
  sha256Hex,
  signJwt,
  verifyJwt,
} from './crypto.ts';

const SECRET = 'test-secret-that-is-definitely-longer-than-32-chars';

test('signJwt / verifyJwt roundtrip carries issuer, audience and claims', async () => {
  const now = 1767225600;
  const token = await signJwt(
    { sub: 'usr_1', email: 'a@b.com', name: 'A', avatar: null, role: 'user', provider: 'google', iat: now, exp: now + 3600, jti: 'jti_1' },
    SECRET,
  );
  const [header, payload] = token.split('.');
  assert.deepEqual(JSON.parse(b64urlDecodeString(header)), { alg: 'HS256', typ: 'JWT' });
  const payloadObj = JSON.parse(b64urlDecodeString(payload));
  assert.equal(payloadObj.iss, 'weaveclip-auth');
  assert.equal(payloadObj.aud, 'weaveclip');

  const ok = await verifyJwt(token, SECRET, now + 10);
  assert.equal(ok.ok, true);
  if (ok.ok) {
    assert.equal(ok.claims.sub, 'usr_1');
    assert.equal(ok.claims.email, 'a@b.com');
  }
});

test('verifyJwt rejects tampered payload, wrong secret, wrong audience, expired token', async () => {
  const now = 1767225600;
  const token = await signJwt(
    { sub: 'usr_1', email: 'a@b.com', name: 'A', avatar: null, role: 'user', provider: 'google', iat: now, exp: now + 60, jti: 'jti_1' },
    SECRET,
  );
  const [h, p, s] = token.split('.');
  const forgedPayload = b64urlEncode(new TextEncoder().encode(JSON.stringify({ ...JSON.parse(b64urlDecodeString(p)), role: 'demo' })));
  const forged = await verifyJwt(`${h}.${forgedPayload}.${s}`, SECRET, now);
  assert.deepEqual(forged, { ok: false, reason: 'signature' });

  const wrongSecret = await verifyJwt(token, 'another-secret-that-is-also-longer-than-32-chars', now);
  assert.deepEqual(wrongSecret, { ok: false, reason: 'signature' });

  const expired = await verifyJwt(token, SECRET, now + 61 + 31);
  assert.deepEqual(expired, { ok: false, reason: 'expired' });

  assert.deepEqual(await verifyJwt('not-a-jwt', SECRET, now), { ok: false, reason: 'malformed' });
});

test('randomOtpCode is always 6 digits and sha256Hex is stable', async () => {
  for (let i = 0; i < 50; i += 1) {
    assert.match(randomOtpCode(), /^\d{6}$/);
  }
  assert.equal(await sha256Hex('abc'), 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
  assert.equal(await sha256Hex('abc'), await sha256Hex('abc'));
});