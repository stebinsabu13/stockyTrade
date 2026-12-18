CREATE TABLE IF NOT EXISTS stocks (
    id BIGSERIAL PRIMARY KEY,
    symbol TEXT NOT NULL,
    price DOUBLE PRECISION NOT NULL CHECK (price >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_stocks_symbol ON stocks (symbol);
