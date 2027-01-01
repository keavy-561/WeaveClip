-- 第三方登录扩展：Apple / 微信（SQLite 无法直接修改 CHECK 约束，采用重建 users 表的 12 步法）
-- 注意：DROP TABLE users 在 D1（启用外键）下会级联删除 refresh_tokens，因此先备份、重建后再恢复。

CREATE TABLE refresh_tokens_backup AS SELECT * FROM refresh_tokens;

CREATE TABLE users_new (
  id TEXT PRIMARY KEY,
  email TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL DEFAULT '',
  avatar TEXT,
  role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'demo')),
  provider TEXT NOT NULL DEFAULT 'email' CHECK (provider IN ('google', 'demo', 'email', 'apple', 'wechat')),
  google_sub TEXT UNIQUE,
  apple_sub TEXT UNIQUE,
  wechat_openid TEXT UNIQUE,
  wechat_unionid TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

INSERT INTO users_new (id, email, name, avatar, role, provider, google_sub, apple_sub, wechat_openid, wechat_unionid, created_at, updated_at)
SELECT id, email, name, avatar, role, provider, google_sub, NULL, NULL, NULL, created_at, updated_at FROM users;

DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

INSERT OR IGNORE INTO refresh_tokens (id, user_id, token_hash, expires_at, revoked_at, created_at)
SELECT id, user_id, token_hash, expires_at, revoked_at, created_at FROM refresh_tokens_backup;
DROP TABLE refresh_tokens_backup;

CREATE INDEX IF NOT EXISTS idx_users_wechat_unionid ON users(wechat_unionid);
