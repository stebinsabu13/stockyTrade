# Stocky API Specifications

Base URL: `http://localhost:8080` (configured via `SERVER_PORT`).  
All JSON timestamps use RFC3339 (`APP_TIMEZONE`, defaulting to `Asia/Kolkata`). Share quantities are formatted to 6 decimal places and INR amounts to 4 decimal places.

---

## Common Headers & Error Format

### Optional Headers
- `X-Request-ID`: Correlation ID echoed in responses and logs (a UUID is generated if omitted).

### Error Response (`4xx` / `5xx`)
```json
{
  "error": "invalid_input",
  "message": "invalid input: shares must be greater than zero",
  "request_id": "8107c6b9-252f-4e42-af83-a3c3653f7fa6"
}
```

| HTTP Status | `error` Code | Cause |
| --- | --- | --- |
| `400` | `invalid_input` | Missing/malformed JSON fields, invalid `X-Request-Timestamp`, blank `userId`, non-positive `shares` |
| `400` | `replay_window_expired` | `X-Request-Timestamp` outside `±REPLAY_WINDOW_SECONDS` |
| `404` | `not_found` | Stock symbol does not exist in `stocks` |
| `409` | `idempotency_conflict` | `Idempotency-Key` reused with a different `user_id`, `stock_symbol`, `shares`, or `rewarded_at` |
| `503` | `price_unavailable` | Stock price missing or `<= 0` |
| `500` | `internal_error` / `internal_server_error` | Unexpected server/database error or recovered panic |

---

## 1. Record Stock Reward

**`POST /reward`**

Records a stock reward event, assigns shares to the user's holding, and writes balanced double-entry ledger entries.

### Headers
- `Content-Type: application/json`
- `Idempotency-Key` *(optional)*: Takes precedence over `idempotency_key` in the request body.
- `X-Request-Timestamp` *(optional)*: RFC3339 timestamp validated against `±REPLAY_WINDOW_SECONDS`.

### Request Payload
```json
{
  "idempotency_key": "reward-2026-12-18-001",
  "user_id": "user_42",
  "stock_symbol": "RELIANCE",
  "shares": "1.250000",
  "reward_type": "REFERRAL",
  "rewarded_at": "2026-12-18T10:15:00+05:30"
}
```

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `user_id` | `string` | Yes | Trimmed; must be non-empty |
| `stock_symbol` | `string` | Yes | Trimmed and normalized to uppercase |
| `shares` | `string` or `number` | Yes | Positive decimal; rounded to 6 decimal places (banker's rounding) |
| `idempotency_key` | `string` | No | Fallback if `Idempotency-Key` header is omitted |
| `reward_type` | `string` | No | Accepted by request DTO; optional metadata |
| `rewarded_at` | `string` (RFC3339) | No | Defaults to current time in `APP_TIMEZONE` |

### Response Payload
- **`201 Created`** on initial creation
- **`200 OK`** on safe retry with matching `Idempotency-Key` (`"idempotent_replay": true`)

```json
{
  "id": "5b7c1d64-3e2f-4c4b-9e6d-12a34f567890",
  "idempotency_key": "reward-2026-12-18-001",
  "user_id": "user_42",
  "shares": "1.250000",
  "stock_symbol": "RELIANCE",
  "created_at": "2026-12-18T10:15:01+05:30",
  "idempotent_replay": false
}
```

---

## 2. Get Today's Stock Rewards

**`GET /today-stocks/:userId`**

Returns all stock reward events granted to `:userId` during the current calendar day in `APP_TIMEZONE`.

### Path Parameters
- `userId` (`string`, required): User identifier.

### Response Payload (`200 OK`)
```json
{
  "user_id": "user_42",
  "date": "2026-12-18",
  "timezone": "Asia/Kolkata",
  "count": 1,
  "rewards": [
    {
      "id": "5b7c1d64-3e2f-4c4b-9e6d-12a34f567890",
      "idempotency_key": "reward-2026-12-18-001",
      "user_id": "user_42",
      "stock_symbol": "RELIANCE",
      "shares": "1.250000",
      "rewarded_at": "2026-12-18T10:15:00+05:30",
      "created_at": "2026-12-18T10:15:01+05:30"
    }
  ]
}
```
*(When no rewards exist for today, `count` is `0` and `rewards` is `[]`.)*

---

## 3. Get Historical INR Value

**`GET /historical-inr/:userId`**

Returns the INR value of the user's stock rewards for all past calendar days up to yesterday (`rewarded_at < startOfToday` in `APP_TIMEZONE`), sorted chronologically.

### Path Parameters
- `userId` (`string`, required): User identifier.

### Response Payload (`200 OK`)
```json
{
  "user_id": "user_42",
  "up_to_date": "2026-12-17",
  "timezone": "Asia/Kolkata",
  "total_inr_value": "11500.6250",
  "daily_values": [
    {
      "date": "2026-12-15",
      "inr_value": "750.2500",
      "reward_count": 1
    },
    {
      "date": "2026-12-17",
      "inr_value": "10750.3750",
      "reward_count": 2
    }
  ]
}
```
*(When no past rewards exist, `total_inr_value` is `"0.0000"` and `daily_values` is `[]`.)*

---

## 4. Get User Stats

**`GET /stats/:userId`**

Returns total shares rewarded today grouped by stock symbol (sorted alphabetically) and the current INR value of the user's entire portfolio.

### Path Parameters
- `userId` (`string`, required): User identifier.

### Response Payload (`200 OK`)
```json
{
  "user_id": "user_42",
  "date": "2026-12-18",
  "timezone": "Asia/Kolkata",
  "today_shares_by_symbol": [
    {
      "stock_symbol": "RELIANCE",
      "total_shares": "1.250000"
    },
    {
      "stock_symbol": "TCS",
      "total_shares": "3.375000"
    }
  ],
  "current_portfolio_inr": "15275.0000"
}
```
*(When no rewards were granted today, `today_shares_by_symbol` is `[]`.)*

---

## 5. Get User Portfolio

**`GET /portfolio/:userId`**

Returns the user's positive stock holdings per symbol along with current stock prices, per-holding INR values, and total portfolio INR value.

### Path Parameters
- `userId` (`string`, required): User identifier.

### Response Payload (`200 OK`)
```json
{
  "user_id": "user_42",
  "timezone": "Asia/Kolkata",
  "count": 2,
  "total_portfolio_inr": "15275.0000",
  "holdings": [
    {
      "stock_symbol": "RELIANCE",
      "shares": "1.250000",
      "current_price_inr": "2500.0000",
      "current_value_inr": "3125.0000",
      "updated_at": "2026-12-18T10:15:00+05:30"
    },
    {
      "stock_symbol": "TCS",
      "shares": "3.375000",
      "current_price_inr": "3600.0000",
      "current_value_inr": "12150.0000",
      "updated_at": "2026-12-17T15:30:00+05:30"
    }
  ]
}
```
*(When the user has no positive holdings, `count` is `0`, `total_portfolio_inr` is `"0.0000"`, and `holdings` is `[]`.)*
