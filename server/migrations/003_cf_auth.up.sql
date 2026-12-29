-- Cloudflare 统一身份认证桥接：外部账号字段 + 角色
ALTER TABLE users ADD COLUMN IF NOT EXISTS cf_sub VARCHAR(128);
ALTER TABLE users ADD COLUMN IF NOT EXISTS role VARCHAR(32) NOT NULL DEFAULT 'user';
ALTER TABLE users ALTER COLUMN password_hash SET DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_cf_sub ON users (cf_sub) WHERE cf_sub IS NOT NULL;
