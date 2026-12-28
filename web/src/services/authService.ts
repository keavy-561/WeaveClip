import api from './api';
import { isRealApiMode } from '@/lib/utils';

export interface User {
  id: string;
  email: string;
  name?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AuthResponse {
  token: string;
  user: User;
}

const isMockMode = () => !isRealApiMode();
const normalizeUser = (u: User): User => ({ ...u, id: String(u.id) });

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

  /** GET /auth/me —— 校验 token 有效性并返回当前用户（工单 WO2-07） */
  async me(): Promise<User> {
    if (isMockMode()) {
      await delay(150);
      return mockAccount.user;
    }
    // 兼容两种返回结构：直接返回用户对象，或包裹在 { user } 中（与 login 响应一致）
    const { data } = await api.get<{ user?: User } | User>('/auth/me');
    if ('user' in data && data.user) {
      return normalizeUser(data.user);
    }
    return normalizeUser(data as User);
  },
};