CREATE TABLE IF NOT EXISTS double_entry_ledgers (
    id BIGSERIAL PRIMARY KEY,
    account TEXT NOT NULL,
    type TEXT NOT NULL,
    asset TEXT NOT NULL,
    debit BIGINT NOT NULL DEFAULT 0 CHECK (debit >= 0),
    credit BIGINT NOT NULL DEFAULT 0 CHECK (credit >= 0),
    timestamp TIMESTAMPTZ NOT NULL,
    txn_id TEXT NOT NULL,
    CONSTRAINT chk_double_entry_single_sided CHECK (
        (debit > 0 AND credit = 0) OR (credit > 0 AND debit = 0)
    )
);

CREATE INDEX IF NOT EXISTS idx_double_entry_ledgers_account ON double_entry_ledgers (account);
CREATE INDEX IF NOT EXISTS idx_double_entry_ledgers_asset ON double_entry_ledgers (asset);
CREATE INDEX IF NOT EXISTS idx_double_entry_ledgers_timestamp ON double_entry_ledgers (timestamp);
CREATE INDEX IF NOT EXISTS idx_double_entry_ledgers_txn_id ON double_entry_ledgers (txn_id);
