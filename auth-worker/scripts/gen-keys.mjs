// 生成 ES256 密钥对：私钥写入 JWT_PRIVATE_KEY（wrangler secret put），公钥用于 Go / 桌面端验签。
// 用法：node scripts/gen-keys.mjs [--out ./.keys]
import fs from 'node:fs';
import path from 'node:path';

const outIdx = process.argv.indexOf('--out');
const outDir = outIdx > 0 ? process.argv[outIdx + 1] : '';
const pair = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, ['sign', 'verify']);
const b64 = (buf) => Buffer.from(buf).toString('base64').replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
const pem = (label, buf) => `-----BEGIN ${label}-----\n${Buffer.from(buf).toString('base64').match(/.{1,64}/g).join('\n')}\n-----END ${label}-----\n`;
const privatePem = pem('PRIVATE KEY', await crypto.subtle.exportKey('pkcs8', pair.privateKey));
const publicPem = pem('PUBLIC KEY', await crypto.subtle.exportKey('spki', pair.publicKey));
const pub = await crypto.subtle.exportKey('jwk', pair.publicKey);
const jwk = { kty: 'EC', crv: 'P-256', x: pub.x, y: pub.y, alg: 'ES256', use: 'sig' };

if (outDir) {
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, 'jwt-private.pem'), privatePem);
  fs.writeFileSync(path.join(outDir, 'jwt-public.pem'), publicPem);
  fs.writeFileSync(path.join(outDir, 'jwt-public.jwk.json'), JSON.stringify({ keys: [jwk] }, null, 2) + '\n');
  console.log(`written to ${outDir}`);
} else {
  console.log('# JWT_PRIVATE_KEY (wrangler secret put JWT_PRIVATE_KEY < jwt-private.pem)\n' + privatePem);
  console.log('# CF_AUTH_PUBLIC_KEY_PEM (Go / desktop)\n' + publicPem);
  console.log('# public JWK\n' + JSON.stringify(jwk));
}
void b64;
