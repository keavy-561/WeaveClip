-- BYOK：用户自定义模型服务配置（密钥仅服务端/本机可读，接口返回时脱敏）
CREATE TABLE IF NOT EXISTS ai_settings (
    user_id     BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    kind        VARCHAR(32)  NOT NULL DEFAULT 'openai',
    base_url    VARCHAR(512) NOT NULL DEFAULT '',
    api_key     TEXT         NOT NULL DEFAULT '',
    model       VARCHAR(128) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
