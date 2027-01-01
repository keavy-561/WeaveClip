/**
 * Cloudflare Worker 入口：WeaveClip 统一身份认证微服务。
 *
 * 部署：
 *   cd auth-worker
 *   pnpm install
 *   npx wrangler d1 create weaveclip-auth          # 把输出的 database_id 填进 wrangler.toml
 *   npx wrangler d1 migrations apply weaveclip-auth --remote
 *   node scripts/gen-keys.mjs --out ./.keys         # 生成 ES256 密钥对
 *   npx wrangler secret put JWT_PRIVATE_KEY < ./.keys/jwt-private.pem
 *   # 公钥 jwt-public.pem 配置到 Go 后端 CF_AUTH_PUBLIC_KEY_PEM（桌面端内置同一公钥）
 *   npx wrangler secret put JWT_SECRET             # 可选：仅 HS256 回退模式需要
 *   npx wrangler secret put GOOGLE_CLIENT_ID       # 也可写在 [vars]
 *   npx wrangler secret put TURNSTILE_SECRET
 *   npx wrangler secret put RESEND_API_KEY
 *   npx wrangler deploy
 */

import { createAuthApp } from './handlers.ts';
import { errorResponse } from './http.ts';
import { createD1Store } from './store.ts';
import type { AuthConfig, Env } from './types.ts';

function parseNumber(value: string | undefined, fallback: number): number {
  const n = Number(value);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : fallback;
}

export function buildConfig(env: Env): AuthConfig {
  return {
    googleClientId: (env.GOOGLE_CLIENT_ID || '').trim(),
    appleClientId: (env.APPLE_CLIENT_ID || '').trim(),
    wechatAppId: (env.WECHAT_APP_ID || '').trim(),
    wechatAppSecret: (env.WECHAT_APP_SECRET || '').trim(),
    jwtSecret: (env.JWT_SECRET || '').trim(),
    jwtPrivateKeyPem: (env.JWT_PRIVATE_KEY || '').trim() || undefined,
    allowedOrigins: (env.ALLOWED_ORIGINS || 'http://localhost:3000,http://localhost:4173')
      .split(',')
      .map((o) => o.trim())
      .filter(Boolean),
    accessTtlSec: parseNumber(env.ACCESS_TTL_SECONDS, 3600),
    refreshTtlSec: parseNumber(env.REFRESH_TTL_SECONDS, 30 * 24 * 3600),
    turnstileSecret: (env.TURNSTILE_SECRET || '').trim(),
    turnstileSiteKey: (env.TURNSTILE_SITE_KEY || '').trim(),
    resendApiKey: (env.RESEND_API_KEY || '').trim(),
    resendFrom: (env.RESEND_FROM || '').trim(),
    emailOtpEnabled: (env.ENABLE_EMAIL_OTP || '').trim() === 'true',
    appUrl: (env.APP_URL || 'https://weaveclip.pages.dev').trim(),
    otpPepper: (env.OTP_PEPPER || env.JWT_SECRET || env.JWT_PRIVATE_KEY || '').trim(),
  };
}

const worker = {
  async fetch(request: Request, env: Env): Promise<Response> {
    const config = buildConfig(env);
    if (!config.jwtPrivateKeyPem && (!config.jwtSecret || config.jwtSecret.length < 32)) {
      return errorResponse(500, 'misconfigured', 'JWT_PRIVATE_KEY（推荐，ES256）或 JWT_SECRET（>=32 位）未配置');
    }
    if (!env.DB) {
      return errorResponse(500, 'misconfigured', 'D1 数据库绑定 DB 缺失');
    }
    const app = createAuthApp({ store: createD1Store(env.DB), config });
    return app.handle(request);
  },
};

export default worker;