import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  b64urlDecodeString,
  b64urlEncode,
  JWT_AUDIENCE,
  JWT_ISSUER,
  publicJwkFromPrivatePem,
  signJwt,
  signToken,
  verifyToken,
} from './crypto.ts';

const SECRET = 'es-test-secret-longer-than-thirty-two-chars!!';
const now = Math.floor(Date.now() / 1000);
const claims = { sub: 'usr_1', email: 'a@b.c', name: 'A', avatar: null, role: 'user', provider: 'google', iat: now, exp: now + 60, jti: 'jti_1' };

let privateKeyPem = '';

test('ES256: generate a P-256 key in-process, sign with signToken and verify with verifyToken', async () => {
  const pair = (await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, ['sign', 'verify'])) as CryptoKeyPair;
  const der = new Uint8Array(await crypto.subtle.exportKey("pkcs8", pair.privateKey));
  let pkcs8 = "";
  for (const b of der) pkcs8 += String.fromCharCode(b);
  pkcs8 = btoa(pkcs8);
  privateKeyPem = `-----BEGIN PRIVATE KEY-----\n${(pkcs8.match(/.{1,64}/g) ?? []).join('\n')}\n-----END PRIVATE KEY-----\n`;

  const jwk = await publicJwkFromPrivatePem(privateKeyPem);
  assert.equal(jwk.alg, 'ES256');
  assert.equal(jwk.crv, 'P-256');

  const token = await signToken(claims, { secret: SECRET, privateKeyPem });
  const [h, p, sig] = token.split('.');
  assert.equal(JSON.parse(b64urlDecodeString(h)).alg, 'ES256');
  assert.equal(JSON.parse(b64urlDecodeString(p)).aud, JWT_AUDIENCE);
  assert.equal(JSON.parse(b64urlDecodeString(p)).iss, JWT_ISSUER);
  // raw r||s = 64 bytes
  assert.equal(sig.length, 86); // 64 字节 base64url 无填充

  const ok = await verifyToken(token, { secret: SECRET, privateKeyPem }, now + 10);
  assert.equal(ok.ok, true);
  const tampered = `${h}.${b64urlEncode(new TextEncoder().encode(JSON.stringify({ ...claims, sub: 'usr_2' })))}.${sig}`;
  assert.deepEqual(await verifyToken(tampered, { secret: SECRET, privateKeyPem }, now + 10), { ok: false, reason: 'signature' });
});

test('no downgrade: with a private key configured, HS256 tokens are rejected; without it, ES256 tokens are rejected', async () => {
  const hs = await signJwt(claims, SECRET);
  assert.deepEqual(await verifyToken(hs, { secret: SECRET, privateKeyPem }, now + 10), { ok: false, reason: 'signature' });
  const es = await signToken(claims, { secret: SECRET, privateKeyPem });
  assert.deepEqual(await verifyToken(es, { secret: SECRET }, now + 10), { ok: false, reason: 'signature' });
  // HS256 回退模式本身仍可用（仅本地开发）
  assert.equal((await verifyToken(hs, { secret: SECRET }, now + 10)).ok, true);
});
