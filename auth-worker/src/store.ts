/** D1 持久化实现（生产环境）。SQL 表结构见 migrations/0001_init.sql。 */

import type {
  AuthProvider,
  AuthStore,
  D1DatabaseLike,
  D1PreparedStatementLike,
  OtpRecord,
  RateLimitResult,
  RefreshTokenRecord,
  UserRecord,
  UserRole,
} from './types.ts';

interface UserRow {
  id: string;
  email: string;
  name: string;
  avatar: string | null;
  role: string;
  provider: string;
  google_sub: string | null;
  apple_sub: string | null;
  wechat_openid: string | null;
  wechat_unionid: string | null;
  created_at: number;
  updated_at: number;
}

interface RefreshRow {
  id: string;
  user_id: string;
  token_hash: string;
  expires_at: number;
  revoked_at: number | null;
  created_at: number;
}

interface OtpRow {
  id: number;
  email: string;
  code_hash: string;
  expires_at: number;
  consumed_at: number | null;
  attempts: number;
  created_at: number;
}

const AUTH_PROVIDERS: readonly AuthProvider[] = ['google', 'demo', 'email', 'apple', 'wechat'];

function mapProvider(value: string): AuthProvider {
  return (AUTH_PROVIDERS as readonly string[]).includes(value) ? (value as AuthProvider) : 'email';
}

function mapUser(row: UserRow): UserRecord {
  return {
    id: row.id,
    email: row.email,
    name: row.name || '',
    avatar: row.avatar ?? null,
    role: (row.role === 'demo' ? 'demo' : 'user') as UserRole,
    provider: mapProvider(row.provider),
    googleSub: row.google_sub ?? null,
    appleSub: row.apple_sub ?? null,
    wechatOpenid: row.wechat_openid ?? null,
    wechatUnionid: row.wechat_unionid ?? null,
    createdAt: Number(row.created_at),
    updatedAt: Number(row.updated_at),
  };
}

export function createD1Store(db: D1DatabaseLike): AuthStore {
  const first = async <T>(sql: string, ...params: unknown[]): Promise<T | null> => {
    const stmt: D1PreparedStatementLike = db.prepare(sql).bind(...params);
    return stmt.first<T>();
  };

  return {
    async findUserByGoogleSub(sub) {
      const row = await first<UserRow>('SELECT * FROM users WHERE google_sub = ?', sub);
      return row ? mapUser(row) : null;
    },
    async findUserByAppleSub(sub) {
      const row = await first<UserRow>('SELECT * FROM users WHERE apple_sub = ?', sub);
      return row ? mapUser(row) : null;
    },
    async findUserByWechatOpenid(openid) {
      const row = await first<UserRow>('SELECT * FROM users WHERE wechat_openid = ?', openid);
      return row ? mapUser(row) : null;
    },
    async findUserByEmail(email) {
      const row = await first<UserRow>('SELECT * FROM users WHERE email = ?', email);
      return row ? mapUser(row) : null;
    },
    async findUserById(id) {
      const row = await first<UserRow>('SELECT * FROM users WHERE id = ?', id);
      return row ? mapUser(row) : null;
    },
    async insertUser(user) {
      await db
        .prepare(
          `INSERT INTO users (id, email, name, avatar, role, provider, google_sub, apple_sub, wechat_openid, wechat_unionid, created_at, updated_at)
           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
        )
        .bind(
          user.id,
          user.email,
          user.name,
          user.avatar,
          user.role,
          user.provider,
          user.googleSub,
          user.appleSub,
          user.wechatOpenid,
          user.wechatUnionid,
          user.createdAt,
          user.updatedAt,
        )
        .run();
    },
    async updateUser(user) {
      await db
        .prepare(
          `UPDATE users SET email = ?, name = ?, avatar = ?, role = ?, provider = ?, google_sub = ?,
             apple_sub = ?, wechat_openid = ?, wechat_unionid = ?, updated_at = ?
           WHERE id = ?`,
        )
        .bind(
          user.email,
          user.name,
          user.avatar,
          user.role,
          user.provider,
          user.googleSub,
          user.appleSub,
          user.wechatOpenid,
          user.wechatUnionid,
          user.updatedAt,
          user.id,
        )
        .run();
    },

    async insertRefreshToken(token) {
      await db
        .prepare(
          `INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, revoked_at, created_at)
           VALUES (?, ?, ?, ?, ?, ?)`,
        )
        .bind(token.id, token.userId, token.tokenHash, token.expiresAt, token.revokedAt, token.createdAt)
        .run();
    },
    async findRefreshTokenByHash(hash) {
      const row = await first<RefreshRow>('SELECT * FROM refresh_tokens WHERE token_hash = ?', hash);
      if (!row) return null;
      return {
        id: row.id,
        userId: row.user_id,
        tokenHash: row.token_hash,
        expiresAt: Number(row.expires_at),
        revokedAt: row.revoked_at === null ? null : Number(row.revoked_at),
        createdAt: Number(row.created_at),
      };
    },
    async revokeRefreshToken(id, at) {
      await db.prepare('UPDATE refresh_tokens SET revoked_at = ? WHERE id = ?').bind(at, id).run();
    },
    async revokeAllRefreshTokensForUser(userId, at) {
      await db
        .prepare('UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL')
        .bind(at, userId)
        .run();
    },

    async insertOtp(otp) {
      await db
        .prepare(
          `INSERT INTO otp_codes (email, code_hash, expires_at, consumed_at, attempts, created_at)
           VALUES (?, ?, ?, ?, ?, ?)`,
        )
        .bind(otp.email, otp.codeHash, otp.expiresAt, otp.consumedAt, otp.attempts, otp.createdAt)
        .run();
    },
    async findLatestActiveOtp(email, now) {
      const row = await first<OtpRow>(
        `SELECT * FROM otp_codes
         WHERE email = ? AND consumed_at IS NULL AND expires_at > ?
         ORDER BY id DESC LIMIT 1`,
        email,
        now,
      );
      if (!row) return null;
      return {
        id: Number(row.id),
        email: row.email,
        codeHash: row.code_hash,
        expiresAt: Number(row.expires_at),
        consumedAt: row.consumed_at === null ? null : Number(row.consumed_at),
        attempts: Number(row.attempts),
        createdAt: Number(row.created_at),
      };
    },
    async updateOtp(otp) {
      await db
        .prepare('UPDATE otp_codes SET consumed_at = ?, attempts = ? WHERE id = ?')
        .bind(otp.consumedAt, otp.attempts, otp.id)
        .run();
    },

    async consumeRateLimit(bucket, limit, windowSec, now): Promise<RateLimitResult> {
      const nowSec = Math.floor(now / 1000);
      const windowStart = Math.floor(nowSec / windowSec) * windowSec;
      // 单条 upsert 原子完成「窗口内计数 +1」，并发请求不会互相覆盖计数
      const row = await first<{ window_start: number; count: number }>(
        `INSERT INTO rate_limits (bucket, window_start, count) VALUES (?, ?, 1)
         ON CONFLICT(bucket) DO UPDATE SET
           count = CASE WHEN rate_limits.window_start = excluded.window_start THEN rate_limits.count + 1 ELSE 1 END,
           window_start = CASE WHEN rate_limits.window_start = excluded.window_start THEN rate_limits.window_start ELSE excluded.window_start END
         RETURNING window_start, count`,
        bucket,
        windowStart,
      );
      const count = Number(row?.count ?? 1);
      const start = Number(row?.window_start ?? windowStart);
      const allowed = count <= limit;
      return {
        allowed,
        remaining: Math.max(0, limit - count),
        retryAfterSec: allowed ? 0 : Math.max(1, start + windowSec - nowSec),
      };
    },
  };
}

export type { OtpRecord, RefreshTokenRecord };