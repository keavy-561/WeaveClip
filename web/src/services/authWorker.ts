/**
 * Cloudflare 统一身份认证微服务客户端（auth-worker）。
 *
 * - 官网与软件本体共用同一套 token（localStorage: weaveclip-token）
 * - 访问令牌 1 小时，刷新令牌 30 天；401 时由 api.ts 调用 refreshRemoteSession 自动续期
 * - 令牌签发后由 Go 后端用同一个 JWT_SECRET 验签（AUTH_MODE=cloudflare）
 */

import { getAuthApiBase } from '@/lib/utils';

export interface AuthUser {
  id: string;
  email: string;
  name?: string;
  avatar?: string | null;
  role?: string;
  provider?: string;
  createdAt?: string | number;
  updatedAt?: string | number;
}

export interface AuthSession {
  token: string;
  refreshToken: string;
  expiresIn: number;
  user: AuthUser;
}

export interface AuthPublicConfig {
  googleClientId: string;
  turnstileSiteKey: string;
  emailOtpEnabled: boolean;
}

export const TOKEN_KEY = 'weaveclip-token';
export const REFRESH_TOKEN_KEY = 'weaveclip-refresh-token';
export const AUTH_USER_KEY = 'weaveclip-auth-user';

export class AuthApiError extends Error {
  code: string;
  status: number;

  constructor(message: string, code: string, status: number) {
    super(message);
    this.name = 'AuthApiError';
    this.code = code;
    this.status = status;
  }
}

export function saveSession(session: AuthSession): void {
  try {
    localStorage.setItem(TOKEN_KEY, session.token);
    localStorage.setItem(REFRESH_TOKEN_KEY, session.refreshToken);
    localStorage.setItem(AUTH_USER_KEY, JSON.stringify(session.user));
  } catch {
    /* localStorage 不可用时仅保存在内存（受保护页面会跳回登录） */
  }
}

export function clearSession(): void {
  try {
    localStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(REFRESH_TOKEN_KEY);
    localStorage.removeItem(AUTH_USER_KEY);
  } catch {
    /* ignore */
  }
}

export function getStoredRefreshToken(): string | null {
  try {
    return localStorage.getItem(REFRESH_TOKEN_KEY);
  } catch {
    return null;
  }
}

export function getStoredAuthUser(): AuthUser | null {
  try {
    const raw = localStorage.getItem(AUTH_USER_KEY);
    return raw ? (JSON.parse(raw) as AuthUser) : null;
  } catch {
    return null;
  }
}

async function parseError(res: Response): Promise<AuthApiError> {
  let message = `请求失败（${res.status}）`;
  let code = 'request_failed';
  try {
    const data = (await res.json()) as { error?: { code?: string; message?: string } };
    if (data?.error?.message) message = data.error.message;
    if (data?.error?.code) code = data.error.code;
  } catch {
    /* 非 JSON 响应 */
  }
  return new AuthApiError(message, code, res.status);
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const base = getAuthApiBase();
  if (!base) {
    throw new AuthApiError('未配置认证服务地址（VITE_AUTH_API_BASE）', 'auth_not_configured', 0);
  }
  let res: Response;
  try {
    res = await fetch(`${base}${path}`, {
      ...init,
      headers: {
        Accept: 'application/json',
        ...(init.body ? { 'Content-Type': 'application/json' } : {}),
        ...(init.headers as Record<string, string> | undefined),
      },
    });
  } catch {
    throw new AuthApiError('无法连接认证服务，请检查网络后重试', 'network_error', 0);
  }
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as T;
}

let configPromise: Promise<AuthPublicConfig> | null = null;

/** GET /v1/auth/config：拿到 Google Client ID / Turnstile Site Key 等公开配置。 */
export function fetchAuthConfig(): Promise<AuthPublicConfig> {
  if (!configPromise) {
    configPromise = request<AuthPublicConfig>('/v1/auth/config')
      .then((cfg) => ({
        googleClientId: cfg.googleClientId || import.meta.env.VITE_GOOGLE_CLIENT_ID || '',
        turnstileSiteKey: cfg.turnstileSiteKey || import.meta.env.VITE_TURNSTILE_SITE_KEY || '',
        emailOtpEnabled: Boolean(cfg.emailOtpEnabled),
      }))
      .catch(() => {
        configPromise = null;
        return {
          googleClientId: import.meta.env.VITE_GOOGLE_CLIENT_ID || '',
          turnstileSiteKey: import.meta.env.VITE_TURNSTILE_SITE_KEY || '',
          emailOtpEnabled: false,
        };
      });
  }
  return configPromise;
}

export function loginWithGoogleRemote(credential: string, turnstileToken?: string): Promise<AuthSession> {
  return request<AuthSession>('/v1/auth/google', {
    method: 'POST',
    body: JSON.stringify({ credential, turnstileToken }),
  });
}

export function loginAsDemoRemote(turnstileToken?: string): Promise<AuthSession> {
  return request<AuthSession>('/v1/auth/demo', {
    method: 'POST',
    body: JSON.stringify({ turnstileToken }),
  });
}

export function requestEmailOtpRemote(email: string, turnstileToken?: string): Promise<{ ok: boolean; expiresIn: number }> {
  return request<{ ok: boolean; expiresIn: number }>('/v1/auth/email/otp', {
    method: 'POST',
    body: JSON.stringify({ email, turnstileToken }),
  });
}

export function verifyEmailOtpRemote(email: string, code: string, turnstileToken?: string): Promise<AuthSession> {
  return request<AuthSession>('/v1/auth/email/verify', {
    method: 'POST',
    body: JSON.stringify({ email, code, turnstileToken }),
  });
}

export function fetchMeRemote(token: string): Promise<{ user: AuthUser }> {
  return request<{ user: AuthUser }>('/v1/auth/me', {
    method: 'GET',
    headers: { Authorization: `Bearer ${token}` },
  });
}

export async function logoutRemote(refreshToken: string | null): Promise<void> {
  if (!refreshToken || !getAuthApiBase()) return;
  try {
    await request('/v1/auth/logout', {
      method: 'POST',
      body: JSON.stringify({ refreshToken }),
    });
  } catch {
    /* 退出登录失败不阻塞本地清理 */
  }
}

let refreshInFlight: Promise<AuthSession | null> | null = null;

/**
 * 用刷新令牌换新会话（单飞：并发 401 只触发一次刷新请求）。
 * 没有刷新令牌、未配置认证服务或刷新失败时返回 null 并清理本地会话。
 */
export function refreshRemoteSession(): Promise<AuthSession | null> {
  if (refreshInFlight) return refreshInFlight;
  const refreshToken = getStoredRefreshToken();
  if (!refreshToken || !getAuthApiBase()) return Promise.resolve(null);
  refreshInFlight = request<AuthSession>('/v1/auth/refresh', {
    method: 'POST',
    body: JSON.stringify({ refreshToken }),
  })
    .then((session) => {
      saveSession(session);
      return session;
    })
    .catch(() => {
      clearSession();
      return null;
    })
    .finally(() => {
      refreshInFlight = null;
    });
  return refreshInFlight;
}