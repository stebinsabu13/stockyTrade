# stockyTrade

Stocky is a Go backend service for rewarding users with fractional shares of Indian stocks, recording immutable double-entry ledger entries (including brokerage, STT, and GST fees), and serving portfolio valuations in INR.

## Code Overview

The codebase follows a layered architecture backed by PostgreSQL and GORM:

- **[cmd/main.go](cmd/main.go)** — Application entrypoint: loads configuration, initializes logging and DB seeding, starts the HTTP server and hourly stock-price sync worker, and coordinates graceful shutdown.
- **[internal/config](internal/config/config.go)** — Loads typed settings from `.env` / environment variables (`.env.sample` provides defaults for DB pool limits, `APP_TIMEZONE`, replay window, fee rates, and price sync intervals).
- **[internal/db](internal/db/db.go)** — Opens the PostgreSQL connection pool and seeds default Indian stocks (`RELIANCE`, `TCS`, `INFY`, `HDFCBANK`, `ICICIBANK`) via `SeedSampleStocks` if `stocks` is empty.
- **[internal/models](internal/models/reward.go)** — Domain structs (`Stock`, `RewardEvent`, `DoubleEntryLedger`, `UserHolding`) and decimal rounding/formatting helpers (`ShareScale = 6`, `INRScale = 4`).
- **[internal/repository](internal/repository)** — Data access layer (`RewardRepo`, `HoldingRepo`, `LedgerRepo`, `StockRepo`) executing transactional and indexed queries.
- **[internal/service](internal/service)** — Business logic:
  - `RewardService`: validates requests, checks replay window & idempotency, and atomically records the reward event, updates user holdings, and writes ledger rows.
  - `LedgerService`: generates and validates balanced double-entry rows for stock units, share cost, brokerage, STT, and GST.
  - `PortfolioService`: computes today's rewards, historical daily INR totals, stats, and live portfolio valuations.
  - `PriceSyncService` & `RandomPriceProvider`: fetches simulated stock quotes and updates `stocks.price` atomically.
- **[internal/worker](internal/worker/price_sync.go)** — Background ticker running `PriceSyncService` on startup and every `PRICE_REFRESH_INTERVAL` (`1h` default).
- **[internal/handler](internal/handler)** — Gin HTTP router, request/response DTOs, structured logging middleware, and centralized error mapping (`internal/logger`); 
- **API_SPEC.md for full request/response payloads:**
  - `POST /reward`
  - `GET /today-stocks/:userId`
  - `GET /historical-inr/:userId`
  - `GET /stats/:userId`
  - `GET /portfolio/:userId`
- **[migrations](migrations)** — Ordered PostgreSQL `.up.sql` / `.down.sql` DDL scripts (`000001`–`000005`).

### Quick Start

1. Copy `.env.sample` to `.env` and set your PostgreSQL credentials.
2. Apply migrations in order (`migrations/000001_*.up.sql` through `000005_*.up.sql`).
   ```bash
   go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
   migrate -path ./migrations   -database "postgres://your_username:your_password@your_host:5432/assignment?sslmode=disable" up
   ```
3. Run the service:
   ```bash
   go run ./cmd
   ```

---

## Edge Cases Handled

- **Duplicate Retries & Concurrent Races (`Idempotency-Key`)**:
  `RecordReward` checks `idempotency_key` inside the transaction and also recovers from `UNIQUE` constraint races (`SQLSTATE 23505` / `gorm.ErrDuplicatedKey`) after rollback. Matching payloads return `200 OK` with `idempotent_replay: true`; mismatched payloads (`user_id`, `stock_symbol`, `shares`, or `rewarded_at`) return `409 Conflict` (`idempotency_conflict`).
- **Replay Window & Clock Skew**:
  When `X-Request-Timestamp` is supplied, `validateReplayWindow` rejects zero timestamps (`400 invalid_input`) and timestamps outside `±REPLAY_WINDOW_SECONDS` (`400 replay_window_expired`).
- **Fractional Precision & Integer Overflow**:
  Share quantities use `NUMERIC(18, 6)` and INR amounts use `NUMERIC(18, 4)` with banker's rounding (`RoundBank`). Ledger entries scale decimals to `int64` via `BigInt().IsInt64()` bounds checks to avoid floating-point drift or silent integer overflow.
- **Double-Entry Accounting Integrity**:
  `BuildRewardLedgerEntries` verifies that `sum(Debit) == sum(Credit)` per asset before writing, and PostgreSQL enforces single-sided positive entries via `chk_double_entry_single_sided` (`debit > 0 XOR credit > 0`).
- **Concurrent Holding Updates**:
  `HoldingRepo.AddShares` locks the user-stock row with `SELECT ... FOR UPDATE` inside the reward transaction so parallel rewards for the same user/stock never lose updates.
- **Timezone Day Boundaries**:
  "Today" and "up to yesterday" queries compute `[00:00:00, next-day 00:00:00)` in `APP_TIMEZONE` (`Asia/Kolkata` by default), preventing UTC-midnight misbucketing.
- **Invalid Prices & Background Sync Faults**:
  Zero/negative/`NaN`/`Inf` quotes are rejected (`ErrPriceUnavailable`), missing stock prices surface `503 price_unavailable` instead of returning inaccurate `0` valuations, and `PriceSyncWorker` recovers from panics/errors per tick so one failure never stops the HTTP server or future ticks.

---

## Scaling Strategy

### Built-In Foundations
- **O(stocks) Hourly Price Updates**: Because live INR valuations are derived from `stocks.price` on read, hourly refreshes update only the `stocks` table rather than rewriting every `user_holdings` row across all users.
- **Bounded Connection Pooling & Graceful Shutdown**: PostgreSQL connections are bounded via `DB_MAX_CONNS`/`DB_MIN_CONNS`, and `SIGINT`/`SIGTERM` drains both HTTP requests and in-flight worker syncs cleanly.

### Future Scaling Extensions
- **Read Caching**: Cache `stocks` prices and short-TTL portfolio/stats responses in Redis (invalidated on reward writes and price-sync runs) to offload read-heavy portfolio traffic.
- **Pre-Aggregated Daily Valuations & Point-in-Time Price History**: Persist daily closing price snapshots and pre-computed daily INR rollups so `/historical-inr/:userId` remains $O(1)$ per day rather than scanning raw `reward_events`.
- **Read Replicas & Table Partitioning**: Route read endpoints (`/today-stocks`, `/historical-inr`, `/stats`, `/portfolio`) to PostgreSQL read replicas, and range-partition append-only `reward_events` and `double_entry_ledgers` by month/quarter as event volume grows.
