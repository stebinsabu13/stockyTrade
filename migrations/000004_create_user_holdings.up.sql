CREATE TABLE IF NOT EXISTS user_holdings (
    user_id TEXT NOT NULL,
    stock_symbol TEXT NOT NULL,
    shares NUMERIC(18, 6) NOT NULL CHECK (shares >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, stock_symbol)
);

CREATE INDEX IF NOT EXISTS idx_user_holdings_stock_symbol ON user_holdings (stock_symbol);
