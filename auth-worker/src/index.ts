/**
 * Cloudflare Worker 入口：WeaveClip 统一身份认证微服务。
 *
 * 部署：
 *   cd auth-worker
 *   pnpm install
 *   npx wrangler d1 create weaveclip-auth          # 把输出的 database_id 填进 wrangler.toml
 *   npx wrangler d1 migrations apply weaveclip-auth --remote
 *   npx wrangler secret put JWT_SECRET             # 同时配置到 Go 后端的 JWT_SECRET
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
    jwtSecret: (env.JWT_SECRET || '').trim(),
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
    otpPepper: (env.OTP_PEPPER || env.JWT_SECRET || '').trim(),
  };
}

const worker = {
  async fetch(request: Request, env: Env): Promise<Response> {
    const config = buildConfig(env);
    if (!config.jwtSecret || config.jwtSecret.length < 32) {
      return errorResponse(500, 'misconfigured', 'JWT_SECRET 未配置或长度不足 32 位');
    }
    if (!env.DB) {
      return errorResponse(500, 'misconfigured', 'D1 数据库绑定 DB 缺失');
    }
    const app = createAuthApp({ store: createD1Store(env.DB), config });
    return app.handle(request);
  },
};

export default worker;