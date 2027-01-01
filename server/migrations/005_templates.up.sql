-- 云端模板：内置模板（builtin=true，user_id 为空）+ 用户自建模板（user_id 归属创建者）
CREATE TABLE IF NOT EXISTS templates (
    id           BIGSERIAL PRIMARY KEY,
    key          VARCHAR(64)  UNIQUE,
    title        VARCHAR(120) NOT NULL,
    description  VARCHAR(500) NOT NULL DEFAULT '',
    prompt       TEXT         NOT NULL,
    category     VARCHAR(32)  NOT NULL DEFAULT '',
    aspect_ratio VARCHAR(8)   NOT NULL DEFAULT '16:9',
    duration_sec DOUBLE PRECISION NOT NULL DEFAULT 15,
    cover_url    VARCHAR(512) NOT NULL DEFAULT '',
    uses_count   INTEGER      NOT NULL DEFAULT 0,
    builtin      BOOLEAN      NOT NULL DEFAULT false,
    user_id      BIGINT       REFERENCES users(id) ON DELETE CASCADE,
    sort_order   INTEGER      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_templates_builtin ON templates (builtin);
CREATE INDEX IF NOT EXISTS idx_templates_user_id ON templates (user_id);
