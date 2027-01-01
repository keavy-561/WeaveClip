/** 内存版 AuthStore：用于单元测试与本地（无 D1）逻辑验证，语义与 D1 实现一致。 */

import type {
  AuthStore,
  OtpRecord,
  RateLimitResult,
  RefreshTokenRecord,
  UserRecord,
} from './types.ts';

export interface MemoryStoreState {
  users: Map<string, UserRecord>;
  refreshTokens: Map<string, RefreshTokenRecord>;
  otps: OtpRecord[];
  rateLimits: Map<string, { windowStart: number; count: number }>;
  nextOtpId: number;
}

export function createMemoryStore(initial?: Partial<{ users: UserRecord[] }>): {
  store: AuthStore;
  state: MemoryStoreState;
} {
  const state: MemoryStoreState = {
    users: new Map(
      (initial?.users ?? []).map((u) => [
        u.id,
        { appleSub: null, wechatOpenid: null, wechatUnionid: null, ...u },
      ]),
    ),
    refreshTokens: new Map(),
    otps: [],
    rateLimits: new Map(),
    nextOtpId: 1,
  };

  const store: AuthStore = {
    async findUserByGoogleSub(sub) {
      for (const u of state.users.values()) if (u.googleSub === sub) return { ...u };
      return null;
    },
    async findUserByAppleSub(sub) {
      for (const u of state.users.values()) if (u.appleSub === sub) return { ...u };
      return null;
    },
    async findUserByWechatOpenid(openid) {
      for (const u of state.users.values()) if (u.wechatOpenid === openid) return { ...u };
      return null;
    },
    async findUserByEmail(email) {
      for (const u of state.users.values()) if (u.email === email) return { ...u };
      return null;
    },
    async findUserById(id) {
      const u = state.users.get(id);
      return u ? { ...u } : null;
    },
    async insertUser(user) {
      state.users.set(user.id, { ...user });
    },
    async updateUser(user) {
      state.users.set(user.id, { ...user });
    },
    async insertRefreshToken(token) {
      state.refreshTokens.set(token.id, { ...token });
    },
    async findRefreshTokenByHash(hash) {
      for (const t of state.refreshTokens.values()) if (t.tokenHash === hash) return { ...t };
      return null;
    },
    async revokeRefreshToken(id, at) {
      const t = state.refreshTokens.get(id);
      if (t) t.revokedAt = at;
    },
    async revokeAllRefreshTokensForUser(userId, at) {
      for (const t of state.refreshTokens.values()) {
        if (t.userId === userId && t.revokedAt === null) t.revokedAt = at;
      }
    },
    async insertOtp(otp) {
      state.otps.push({ ...otp, id: state.nextOtpId++ });
    },
    async findLatestActiveOtp(email, now) {
      for (let i = state.otps.length - 1; i >= 0; i -= 1) {
        const o = state.otps[i];
        if (o.email === email && o.consumedAt === null && o.expiresAt > now) return { ...o };
      }
      return null;
    },
    async updateOtp(otp) {
      const idx = state.otps.findIndex((o) => o.id === otp.id);
      if (idx >= 0) state.otps[idx] = { ...otp };
    },
    async consumeRateLimit(bucket, limit, windowSec, now): Promise<RateLimitResult> {
      const nowSec = Math.floor(now / 1000);
      const windowStart = Math.floor(nowSec / windowSec) * windowSec;
      const cur = state.rateLimits.get(bucket);
      const entry = cur && cur.windowStart === windowStart ? { windowStart, count: cur.count + 1 } : { windowStart, count: 1 };
      state.rateLimits.set(bucket, entry);
      const allowed = entry.count <= limit;
      return {
        allowed,
        remaining: Math.max(0, limit - entry.count),
        retryAfterSec: allowed ? 0 : Math.max(1, entry.windowStart + windowSec - nowSec),
      };
    },
  };
  return { store, state };
}