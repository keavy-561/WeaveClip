-- 支付：订单表 + 用户套餐字段
CREATE TABLE IF NOT EXISTS orders (
    id                  BIGSERIAL PRIMARY KEY,
    order_no            VARCHAR(64)  NOT NULL UNIQUE,
    user_id             BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_id             VARCHAR(32)  NOT NULL,
    amount_cents        BIGINT       NOT NULL,
    currency            VARCHAR(8)   NOT NULL DEFAULT 'cny',
    status              VARCHAR(16)  NOT NULL DEFAULT 'pending',
    provider            VARCHAR(16)  NOT NULL DEFAULT 'stripe',
    provider_session_id VARCHAR(255) NOT NULL DEFAULT '',
    provider_event_id   VARCHAR(255) NOT NULL DEFAULT '',
    checkout_url        VARCHAR(1024) NOT NULL DEFAULT '',
    paid_at             TIMESTAMPTZ,
    granted_until       TIMESTAMPTZ,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_orders_user_id ON orders (user_id);
CREATE INDEX IF NOT EXISTS idx_orders_status ON orders (status);
CREATE INDEX IF NOT EXISTS idx_orders_provider_session_id ON orders (provider_session_id);

ALTER TABLE users ADD COLUMN IF NOT EXISTS plan VARCHAR(32) NOT NULL DEFAULT 'free';
ALTER TABLE users ADD COLUMN IF NOT EXISTS plan_expires_at TIMESTAMPTZ;
