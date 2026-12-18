CREATE TABLE IF NOT EXISTS reward_events (
    id UUID PRIMARY KEY,
    idempotency_key TEXT NOT NULL,
    user_id TEXT NOT NULL,
    stock_id BIGINT NOT NULL REFERENCES stocks(id) ON UPDATE CASCADE ON DELETE RESTRICT,
    stock_symbol TEXT NOT NULL,
    shares NUMERIC(18, 6) NOT NULL CHECK (shares > 0),
    rewarded_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_reward_events_idempotency_key ON reward_events (idempotency_key);
CREATE INDEX IF NOT EXISTS idx_reward_events_user_id ON reward_events (user_id);
CREATE INDEX IF NOT EXISTS idx_reward_events_stock_id ON reward_events (stock_id);
CREATE INDEX IF NOT EXISTS idx_reward_events_stock_symbol ON reward_events (stock_symbol);
CREATE INDEX IF NOT EXISTS idx_reward_events_user_rewarded_at ON reward_events (user_id, rewarded_at);
