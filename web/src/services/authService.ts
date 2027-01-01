import api from './api';
import { isRealApiMode, isRemoteAuthEnabled } from '@/lib/utils';
import {
  clearSession,
  fetchMeRemote,
  getStoredRefreshToken,
  loginAsDemoRemote,
  loginWithAppleRemote,
  loginWithGoogleRemote,
  loginWithWechatRemote,
  logoutRemote,
  refreshRemoteSession,
  requestEmailOtpRemote,
  saveSession,
  TOKEN_KEY,
  verifyEmailOtpRemote,
  type AuthSession,
  type AuthUser,
} from './authWorker';

export interface User {
  id: string;
  email: string;
  name?: string;
  avatar?: string | null;
  role?: string;
  provider?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AuthResponse {
  token: string;
  user: User;
}

const isMockMode = () => !isRealApiMode();

const normalizeUser = (u: User): User => ({
  ...u,
  id: String(u.id),
  createdAt: String(u.createdAt ?? ''),
  updatedAt: String(u.updatedAt ?? ''),
});

const fromRemoteUser = (u: AuthUser): User =>
  normalizeUser({
    id: String(u.id),
    email: u.email,
    name: u.name,
    avatar: u.avatar ?? null,
    role: u.role,
    provider: u.provider,
    createdAt: String(u.createdAt ?? ''),
    updatedAt: String(u.updatedAt ?? ''),
  });

const sessionToResponse = (s: AuthSession): AuthResponse => ({
  token: s.token,
  user: fromRemoteUser(s.user),
});

export const mockAccount = {
  email: 'demo@weaveclip.dev',
  password: 'demo1234',
  user: {
    id: 'user_demo_1',
    email: 'demo@weaveclip.dev',
    name: 'Demo',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  } as User,
};

const delay = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
const MOCK_USERS_KEY = 'weaveclip-mock-accounts';

interface MockAccountRecord { email: string; password: string; user: User }

function loadMockAccounts(): MockAccountRecord[] {
  try {
    const raw = localStorage.getItem(MOCK_USERS_KEY);
    return raw ? (JSON.parse(raw) as MockAccountRecord[]) : [];
  } catch {
    return [];
  }
}

function saveMockAccounts(list: MockAccountRecord[]): void {
  try { localStorage.setItem(MOCK_USERS_KEY, JSON.stringify(list)); } catch { /* ignore */ }
}

export const authService = {
  /** 旧的邮箱密码注册（仅本地 mock 模式保留；真实环境账号统一由认证微服务管理） */
  async register(email: string, password: string, name?: string): Promise<User> {
    if (isMockMode()) {
      await delay(300);
      if (password.length < 8) throw new Error('password must be at least 8 characters');
      const list = loadMockAccounts();
      const user: User = {
        ...mockAccount.user,
        id: `user_mock_${list.length + 1}_${Date.now()}`,
        email,
        name: name || email.split('@')[0] || mockAccount.user.name,
      };
      list.push({ email, password, user });
      saveMockAccounts(list);
      return user;
    }
    const { data } = await api.post<{ user: User }>('/auth/register', { email, password, name });
    return normalizeUser(data.user);
  },

  /** 旧的邮箱密码登录（仅本地 mock / AUTH_MODE=local 开发时保留） */
  async login(email: string, password: string): Promise<AuthResponse> {
    if (isMockMode()) {
      await delay(300);
      if (email === mockAccount.email && password === mockAccount.password) {
        return { token: 'mock-token-demo', user: mockAccount.user };
      }
      const found = loadMockAccounts().find((a) => a.email === email && a.password === password);
      if (found) {
        return { token: `mock-token-${found.user.id}`, user: found.user };
      }
      throw new Error('Invalid email or password');
    }
    const { data } = await api.post<AuthResponse>('/auth/login', { email, password });
    return { token: data.token, user: normalizeUser(data.user) };
  },

  /**
   * Google 统一登录（官网 + 软件本体共用）：把 GIS 返回的 ID Token credential 交给
   * Cloudflare 认证微服务校验并换取 access/refresh token。
   */
  async loginWithGoogle(credential: string, turnstileToken?: string): Promise<AuthResponse> {
    if (!isRemoteAuthEnabled()) {
      return this.login(mockAccount.email, mockAccount.password);
    }
    const session = await loginWithGoogleRemote(credential, turnstileToken);
    saveSession(session);
    return sessionToResponse(session);
  },

  /** Apple 登录：认证微服务校验 id_token（Apple JWKS）并签发会话；未启用远程认证时回退 mock 登录。 */
  async loginWithApple(idToken: string, name?: string, turnstileToken?: string): Promise<AuthResponse> {
    if (!isRemoteAuthEnabled()) {
      return this.login(mockAccount.email, mockAccount.password);
    }
    const session = await loginWithAppleRemote(idToken, name, turnstileToken);
    saveSession(session);
    return sessionToResponse(session);
  },

  /** 微信扫码登录：认证微服务用 code 换取 openid 并签发会话；未启用远程认证时回退 mock 登录。 */
  async loginWithWechat(code: string, turnstileToken?: string): Promise<AuthResponse> {
    if (!isRemoteAuthEnabled()) {
      return this.login(mockAccount.email, mockAccount.password);
    }
    const session = await loginWithWechatRemote(code, turnstileToken);
    saveSession(session);
    return sessionToResponse(session);
  },

  /** 演示账号一键登录（网页演示版默认入口，同样由认证微服务签发 JWT，role=demo） */
  async loginAsDemo(turnstileToken?: string): Promise<AuthResponse> {
    if (!isRemoteAuthEnabled()) {
      return this.login(mockAccount.email, mockAccount.password);
    }
    const session = await loginAsDemoRemote(turnstileToken);
    saveSession(session);
    return sessionToResponse(session);
  },

  /** 发送邮箱验证码（Resend）。当前登录页按钮保持关闭，接口已就绪，配置 ENABLE_EMAIL_OTP=true 即可启用。 */
  async requestEmailOtp(email: string, turnstileToken?: string): Promise<{ ok: boolean; expiresIn: number }> {
    return requestEmailOtpRemote(email, turnstileToken);
  },

  /** 校验邮箱验证码并登录。 */
  async verifyEmailOtp(email: string, code: string, turnstileToken?: string): Promise<AuthResponse> {
    const session = await verifyEmailOtpRemote(email, code, turnstileToken);
    saveSession(session);
    return sessionToResponse(session);
  },

  /** GET /auth/me —— 校验 token 有效性并返回当前用户；远程模式过期时自动用 refresh token 续期一次 */
  async me(): Promise<User> {
    if (!isRemoteAuthEnabled()) {
      await delay(150);
      return mockAccount.user;
    }
    const token = localStorage.getItem(TOKEN_KEY);
    if (!token) throw new Error('未登录');
    try {
      const { user } = await fetchMeRemote(token);
      return fromRemoteUser(user);
    } catch (err) {
      const refreshed = await refreshRemoteSession();
      if (!refreshed) throw err;
      return fromRemoteUser(refreshed.user);
    }
  },

  /** 退出登录：撤销认证微服务上的刷新令牌并清理本地会话 */
  async logout(): Promise<void> {
    if (isRemoteAuthEnabled()) {
      await logoutRemote(getStoredRefreshToken());
    }
    clearSession();
  },
};